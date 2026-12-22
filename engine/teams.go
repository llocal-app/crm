package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Teams channels a flow tells: each the address of a workflow a company makes in Teams for one
// channel, from the Workflows app's "Send webhook alerts to a channel", which posts the card it
// is sent there. The address carries its own signature, so it is kept sealed like a secret and
// never shown again. Commands inside Teams are for a later set. docs/integrations/MICROSOFT.md says what
// Microsoft's documents say.

// teamsHosts are where Microsoft's workflow addresses are now. Those at logic.azure.com stopped
// working at the end of November 2025, so one pasted from there is refused.
var teamsHosts = []string{".environment.api.powerplatform.com"}

// TeamsChannel is a Teams channel a flow may tell, without its address.
type TeamsChannel struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"` // where its workflow is, for telling channels apart; the rest of the address is a secret
	CreatedAt string `json:"created_at"`
	UsedBy    int    `json:"used_by"` // flows whose running or newest version tells it
}

// TeamsChannels are the Teams channels flows may tell. For an Admin.
func (e *Engine) TeamsChannels(ctx context.Context, v *base.Viewer) ([]TeamsChannel, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []TeamsChannel{}
	err := base.Each(ctx, e.DB(), `SELECT h.id, h.name, h.created_at, (SELECT count(DISTINCT f.id) FROM flow f JOIN flow_version fv ON fv.flow_id = f.id
		AND (fv.id = f.version_id OR fv.number = (SELECT max(number) FROM flow_version WHERE flow_id = f.id)), json_each(fv.steps) s
		WHERE s.value->>'do' = 'tell' AND s.value->>'teams' = h.id), h.secret FROM webhook h WHERE h.kind = 'teams' AND h.is_active = 1 ORDER BY h.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var c TeamsChannel
		var sealed []byte
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UsedBy, &sealed); err != nil {
			return err
		}
		if plain, err := e.Unseal(sealed, "teams"); err == nil {
			if u, err := url.Parse(string(plain)); err == nil {
				c.Host = u.Hostname()
			}
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

// SaveTeamsChannel keeps a channel's workflow address, sealed. For an Admin.
func (e *Engine) SaveTeamsChannel(ctx context.Context, v *base.Viewer, name, address string) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	var bad []base.FieldError
	if name = strings.TrimSpace(name); name == "" || len(name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: "A channel needs a name, of 120 characters at most."})
	}
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" || !ownHost("teams", u.Hostname()) || len(address) > 2000 {
		bad = append(bad, base.FieldError{Field: "url", Text: "That isn’t a link from a Teams workflow. Make one with Send webhook alerts to a channel, and paste its link."})
	}
	if len(bad) > 0 {
		return 0, &base.Error{Status: 400, Fields: bad}
	}
	sealed, err := e.Seal([]byte(u.String()), "teams")
	if err != nil {
		return 0, err
	}
	var id int64
	err = e.write(ctx, v, func(w *work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO webhook (kind, name, secret, created_at, created_by) VALUES ('teams', ?, ?, ?, ?)`, name, sealed, w.Now, w.Me())
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "name", Text: "Another channel or address has this name."}}}
		} else if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "made", "teams "+name, map[string]any{"host": u.Hostname()})
	})
	return id, err
}

// RemoveTeamsChannel forgets a channel's address; a flow that tells it then fails with a
// sentence. For an Admin.
func (e *Engine) RemoveTeamsChannel(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE webhook SET is_active = 0, secret = x'', name = name || ' (removed ' || id || ')' WHERE id = ? AND kind = 'teams' AND is_active = 1 RETURNING name`, id).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(404, "There's no such Teams channel."))
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "removed", "teams "+name, map[string]any{})
	})
}

// TestTeamsChannel posts a card that says so to the channel. For an Admin.
func (e *Engine) TestTeamsChannel(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.teamsPost(ctx, id, "The CRM can reach this channel.", "", "")
}

// teamsPost sends an Adaptive Card to a Teams channel: the words, and the record's name
// linking back when there is one.
func (e *Engine) teamsPost(ctx context.Context, id int64, words, title, link string) error {
	var name string
	var sealed []byte
	if err := e.DB().QueryRowContext(ctx, `SELECT name, secret FROM webhook WHERE id = ? AND kind = 'teams' AND is_active = 1`, id).Scan(&name, &sealed); err == sql.ErrNoRows {
		return base.Refuse(400, "The Teams channel it tells was removed from Connections.")
	} else if err != nil {
		return err
	}
	address, err := e.Unseal(sealed, "teams")
	if err != nil {
		return err
	}
	body := []any{}
	if title != "" {
		body = append(body, map[string]any{"type": "TextBlock", "text": cut(title, 200), "weight": "Bolder", "size": "Medium", "wrap": true})
	}
	body = append(body, map[string]any{"type": "TextBlock", "text": cut(words, 3000), "wrap": true})
	card := map[string]any{"$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "type": "AdaptiveCard", "version": "1.4", "body": body}
	if link != "" {
		card["actions"] = []any{map[string]any{"type": "Action.OpenUrl", "title": "Open in the CRM", "url": link}}
	}
	raw, _ := json.Marshal(map[string]any{"type": "message", "attachments": []any{map[string]any{"contentType": "application/vnd.microsoft.card.adaptive", "contentUrl": nil, "content": card}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, string(address), strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.provider("teams").Do(req)
	if err != nil {
		return base.Refuse(400, "The Teams channel %s could not be reached.", name)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == 429:
		wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &base.RateLimited{After: time.Duration(max(wait, 1)) * time.Second}
	case resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404:
		return base.Refuse(400, "The Teams channel %s no longer takes cards: its workflow was turned off or removed. Make it again and paste its new address.", name)
	case resp.StatusCode > 299:
		return base.Refuse(400, "The Teams channel %s answered %d, not a success.", name, resp.StatusCode)
	}
	return nil
}
