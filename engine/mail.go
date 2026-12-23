package engine

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

type (
	Message    = base.Message
	Attachment = base.Attachment
)

var Carried = base.Carried

// A support mailbox's mail: each message a case, a reply on one, or held back. The mailboxes
// themselves, and every mail that goes out, are the foundation's.

// linkKey is what the links a customer is sent are signed with: worked out from the sealing
// key, which is never in the data folder, so neither the database nor a copy of it signs anything.
func (e *Engine) linkKey() ([]byte, error) {
	return e.KeyFor("crm links")
}

func (e *Engine) sign(purpose string, id int64) (string, error) {
	key, err := e.linkKey()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s:%d", purpose, id)
	return fmt.Sprintf("%d-%s", id, hex.EncodeToString(mac.Sum(nil)[:16])), nil
}

// signed reads a token a customer brings: the id it names, if it was signed for this purpose.
// The signature is compared in constant time; anything else is no id.
func (e *Engine) signed(purpose, token string) int64 {
	head, _, ok := strings.Cut(token, "-")
	id, err := strconv.ParseInt(head, 10, 64)
	if !ok || err != nil || id <= 0 || len(token) > 64 {
		return 0
	}
	want, err := e.sign(purpose, id)
	if err != nil || !hmac.Equal([]byte(want), []byte(token)) {
		return 0
	}
	return id
}

// link is the address of a customer's page: their request, or their rating of it.
func (e *Engine) link(purpose string, id int64) (string, error) {
	token, err := e.sign(purpose, id)
	path := map[string]string{"request": "/help/requests/", "rate": "/help/rate/", "quote": "/quotes/"}[purpose]
	return strings.TrimSuffix(e.URL, "/") + path + token, err
}

// CustomerLinks are the pages a case's customer is sent, for someone who may change it: to
// see what the customer sees, or send it by hand. With them, the address a reply would be
// mailed from and the system it goes through (mail, mail_system), absent when a reply would
// only be kept on the case and their page.
func (e *Engine) CustomerLinks(ctx context.Context, v *base.Viewer, id int64) (map[string]string, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	if mine, err := e.ListIn(ctx, e.DB(), e.Catalog(), v, base.Query{Object: "case", Fields: []string{"id"}, ID: id, Sort: []string{"id"}, Change: true}); err != nil {
		return nil, err
	} else if len(mine.Records) == 0 {
		return nil, refuse(403, "Only someone who may change this case has its customer's links.")
	}
	out := map[string]string{}
	var err error
	if out["request"], err = e.link("request", id); err != nil {
		return nil, err
	}
	k, err := e.kase(ctx, e.DB(), id)
	if err != nil {
		return nil, err
	}
	if box, address, err := e.mailboxFor(ctx, e.DB(), k); err != nil {
		return nil, err
	} else if box != 0 && k.email != "" {
		var system string
		if err := e.DB().QueryRowContext(ctx, `SELECT g.kind FROM mailbox b JOIN connection n ON n.id = b.connection_id JOIN integration g ON g.id = n.integration_id WHERE b.ID = ?`, box).Scan(&system); err != nil {
			return nil, err
		}
		out["mail"], out["mail_system"] = address, system
	}
	var rating int64
	if err := e.DB().QueryRowContext(ctx, `SELECT id FROM csat WHERE case_id = ? AND answered_at IS NULL ORDER BY id DESC LIMIT 1`, id).Scan(&rating); err == nil {
		out["rating"], err = e.link("rate", rating)
		return out, err
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	return out, nil
}

// askRating asks a case's customer how it went, when it is solved: a row to answer, shown on
// their page, and where a mailbox can send it, a mail with Good and Bad.
func (e *Engine) askRating(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	var email string
	var team, box sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT nullif(email, '') FROM person WHERE id = ?), ?, ''), (SELECT owner_team_id FROM record WHERE id = ?3),
		(SELECT mailbox_id FROM support_case WHERE id = ?3)`, ch.Values["contact_id"], ch.Values["supplied_email"], ch.ID).Scan(&email, &team, &box); err != nil {
		return err
	}
	if email == "" {
		return nil
	}
	var rating int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO csat (case_id, person_id, asked_at) VALUES (?, ?, ?) RETURNING id`, ch.ID, ch.Values["contact_id"], e.Stamp()).Scan(&rating); err != nil {
		return err
	}
	mailbox, _, err := e.mailboxFor(ctx, tx, &kase{id: ch.ID, team: team, mailbox: box})
	if err != nil || mailbox == 0 {
		return err
	}
	stranger, allowed, err := e.automatic(ctx, tx, email)
	if err != nil || !allowed {
		return err
	}
	if opted, err := e.optedOut(ctx, tx, email); err != nil || opted {
		return err
	}
	rate, err := e.link("rate", rating)
	if err != nil {
		return err
	}
	request, err := e.link("request", ch.ID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO outbox (purpose, mailbox_id, to_addresses, subject, body, created_at, send_at) VALUES ('csat', ?, json_array(?), ?, ?, ?, ?)`,
		mailbox, email, fmt.Sprintf("How did we do? [#%s]", base.Str(ch.Values["number"])),
		fmt.Sprintf("Your request %s is solved. How did we do?\n\nGood: %s?score=good\nBad: %s?score=bad\n\n--\nView this request online: %s",
			map[bool]string{true: "#" + base.Str(ch.Values["number"]), false: fmt.Sprintf("%q", base.Str(ch.Values["subject"]))}[stranger], rate, rate, request),
		e.Stamp(), e.Stamp())
	return err
}

// automatic says how an automatic mail (a flow's reply, a rating asked) may go to an address:
// to a stranger, one that has never written to the company but was typed into a form, it
// carries none of their words; and no stranger is sent more than one a day. Writing in by mail,
// or from their page, makes them no stranger.
func (e *Engine) automatic(ctx context.Context, q base.Queryer, address string) (stranger, allowed bool, err error) {
	var wrote, sent int
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM endpoint ep JOIN participant p ON p.endpoint_id = ep.id AND p.role = 'from' JOIN item i ON i.id = p.item_id
		WHERE ep.kind = 'email' AND ep.address = ?1 AND i.direction = 'in' AND (i.kind = 'email' OR i.created_through = 'customer')),
		(SELECT count(*) FROM outbox WHERE purpose IN ('flow', 'csat') AND to_addresses = json_array(?1) AND created_at > ?2)`,
		strings.ToLower(address), e.Now().AddDate(0, 0, -1).UTC().Format(base.Stamp)).Scan(&wrote, &sent)
	return wrote == 0, wrote > 0 || sent == 0, err
}

// Mailboxes ------------------------------------------------------------------------------

// SupportMailbox is a support address, the team its cases go to, how it gives them out there
// (turn, fewest, or nil: the team holds them until someone takes one), and its state.
type SupportMailbox struct {
	ID       int64  `json:"id"`
	Address  string `json:"address"`
	Team     any    `json:"team_id"`
	TeamName any    `json:"team_id.name"`
	GiveOut  any    `json:"give_out"`
	System   string `json:"system"` // google, microsoft, imap, standin
	State    string `json:"state"`  // connected, failing, reconnect, disconnected
	Active   bool   `json:"is_active"`
	Error    string `json:"error"`
	SyncedAt any    `json:"synced_at"`
}

// Mailboxes are the support mailboxes, for an Admin.
func (e *Engine) Mailboxes(ctx context.Context, v *base.Viewer) ([]SupportMailbox, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []SupportMailbox{}
	err := base.Each(ctx, e.DB(), `SELECT m.id, m.address, m.team_id, g.name, m.give_out, i.kind, n.state, m.is_active, m.error, m.synced_at FROM mailbox m JOIN connection n ON n.id = m.connection_id
		JOIN integration i ON i.id = n.integration_id LEFT JOIN _group g ON g.id = m.team_id WHERE m.kind = 'support' ORDER BY m.address`, nil, func(rows *sql.Rows) error {
		var m SupportMailbox
		err := rows.Scan(&m.ID, &m.Address, &m.Team, &m.TeamName, &m.GiveOut, &m.System, &m.State, &m.Active, &m.Error, &m.SyncedAt)
		out = append(out, m)
		return err
	})
	return out, err
}

// MailboxSpec is a support mailbox as Setup sends it: its address and team, how it gives
// cases out there ("" for not at all; left out, as it was), whether it is on, and for a new one
// the system it is connected through. Only the stand-in connects here yet.
type MailboxSpec struct {
	ID      int64   `json:"id"`
	Address string  `json:"address"`
	Team    *int64  `json:"team_id"`
	GiveOut *string `json:"give_out"`
	System  string  `json:"system"`
	Active  *bool   `json:"is_active"`
}

// SaveMailbox connects a support mailbox, or with an id changes its team or switches it off.
// For an Admin.
func (e *Engine) SaveMailbox(ctx context.Context, v *base.Viewer, m MailboxSpec) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	m.Address = strings.ToLower(strings.TrimSpace(m.Address))
	if m.ID == 0 && !base.EmailForm.MatchString(m.Address) {
		return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "address", Text: "A mailbox's address is an email address, like support@example.com."}}}
	}
	if m.ID == 0 && cmp.Or(m.System, "standin") != "standin" {
		return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "system", Text: "Google and Microsoft mailboxes are connected in Connections, once they are here; the stand-in connects now."}}}
	}
	if m.GiveOut != nil && !slices.Contains([]string{"", "turn", "fewest"}, *m.GiveOut) || m.GiveOut != nil && *m.GiveOut != "" && m.Team == nil {
		return 0, base.RefusingOn("give_out", i18n.T("mailbox.give_out", "A mailbox gives its cases out to its team, in turn or to whoever has fewest open: choose the team first."))
	}
	id := m.ID
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	err := e.write(ctx, v, func(w *work) error {
		if m.Team != nil {
			var one int
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM _group WHERE id = ?`, *m.Team).Scan(&one); err != nil {
				return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "team_id", Text: "There's no such team."}}})
			}
			if err := w.deskTeam(*m.Team); err != nil {
				return err
			}
		}
		if id != 0 {
			res, err := w.Tx.ExecContext(w.Ctx, `UPDATE mailbox SET team_id = ?1, give_out = iif(?1 IS NULL, NULL, nullif(coalesce(?2, give_out), '')), is_active = coalesce(?3, is_active)
				WHERE id = ?4 AND kind = 'support'`, m.Team, m.GiveOut, m.Active, id)
			if n, _ := res.RowsAffected(); err == nil && n == 0 {
				return refuse(404, "There's no such mailbox.")
			} else if err != nil {
				return err
			}
			return w.Audit("connection", "changed", fmt.Sprint("mailbox ", id), m)
		}
		var integration int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO integration (kind, state, created_at, created_by, updated_at) VALUES ('standin', 'ready', ?1, ?2, ?1)
			ON CONFLICT (kind) DO UPDATE SET updated_at = excluded.updated_at RETURNING id`, w.Now, w.Me()).Scan(&integration); err != nil {
			return err
		}
		var connection int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO connection (integration_id, user_id, account, connected_at) VALUES (?, ?, ?, ?) RETURNING id`,
			integration, w.Me(), m.Address, w.Now).Scan(&connection); err != nil {
			return base.CmpErr(nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "address", Text: "That address is connected already."}}})
		}
		err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO mailbox (connection_id, address, kind, team_id, give_out, user_id) VALUES (?, ?, 'support', ?, nullif(?, ''), ?) RETURNING id`,
			connection, m.Address, m.Team, m.GiveOut, w.Me()).Scan(&id)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "address", Text: "That address is connected already."}}}
		} else if err != nil {
			return err
		}
		// Mail between the company's own addresses is never a customer's.
		_, domain, _ := strings.Cut(m.Address, "@")
		if err := w.Exec(`INSERT INTO company_domain (domain) SELECT ? WHERE ? = 1 ON CONFLICT DO NOTHING`, domain, !slices.Contains(base.FreeMailDomains, domain)); err != nil {
			return err
		}
		if err := e.Queue(w.Ctx, w.Tx, "fetch_mail", fmt.Sprint(id), e.Now()); err != nil {
			return err
		}
		return w.Audit("connection", "made", m.Address, map[string]any{"team_id": m.Team, "give_out": m.GiveOut, "system": "standin"})
	})
	if err != nil {
		return 0, err
	}
	return id, e.Load(ctx)
}

// The way in ---------------------------------------------------------------------------

type supportBox struct {
	*base.Box
	give    sql.NullString // how its cases are given out in its team, if they are
	capture *capturer      // what a personal mailbox's mail is judged by, read once a slice
	only    []string       // the addresses and domains a stranger's mail is kept for; nil: all of it is
}

func (e *Engine) supportBox(ctx context.Context, id int64) (*supportBox, error) {
	b, err := e.BoxOf(ctx, id, "support")
	if err != nil || b == nil {
		return nil, err
	}
	return e.desk(ctx, b)
}

func (e *Engine) desk(ctx context.Context, b *base.Box) (*supportBox, error) {
	box := &supportBox{Box: b}
	return box, e.DB().QueryRowContext(ctx, `SELECT give_out FROM mailbox WHERE id = ?`, b.ID).Scan(&box.give)
}

// fetchMail reads what is new in a support mailbox, a message at a time, and moves its
// position past each one taken; then waits a minute. A support mailbox's first read starts
// from now: mail that arrived before it was connected is never made into cases.
func (e *Engine) fetchMail(ctx context.Context, j *base.Job) error {
	b, box, err := e.JobBox(ctx, j, "support")
	if err != nil || b == nil {
		return err
	}
	desk, err := e.desk(ctx, b)
	if err != nil {
		return err
	}
	_, err = e.ReadNew(ctx, j, b, box, time.Now().Add(base.Slice), func(m Message) error { return e.takeOrHold(ctx, desk, m) })
	return err
}

var (
	marker  = regexp.MustCompile(`\[#([0-9A-Za-z-]{1,20})\]`)
	replied = regexp.MustCompile(`(?i)^\s*((re|fwd?|aw|sv)\s*:\s*)+`)
	quoted  = regexp.MustCompile(`(?m)^(On .+ wrote:|-----Original Message-----|From: .+ <[^>]+>)\s*$`)
)

// newPart is what a message added: its text above the thread it quotes.
func newPart(text string) string {
	if at := quoted.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), ">") {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// guard says why a message waits in the suspended list rather than becoming a case: from a
// blocked sender, an automatic reply, a loop of our own mail, or too many in an hour, from one
// sender or new cases at one address. "" lets it in.
func (e *Engine) guard(ctx context.Context, b *supportBox, m Message) (string, error) {
	from := strings.ToLower(m.From)
	var ours, blocked, lately, made int
	if err := e.DB().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mailbox WHERE address IN (?1, ?2)), coalesce((SELECT is_blocked FROM endpoint WHERE kind = 'email' AND address = ?1), 0),
		(SELECT count(*) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id JOIN item i ON i.id = p.item_id WHERE ep.kind = 'email' AND ep.address = ?1 AND p.role = 'from' AND coalesce(i.created_at, i.occurred_at) > ?3)
		+ (SELECT count(*) FROM suspended_mail WHERE from_address = ?1 AND received_at > ?3),
		(SELECT count(*) FROM record r JOIN support_case s ON s.id = r.id WHERE r.object_id = ?4 AND r.deleted_at IS NULL AND r.created_at > ?3 AND s.mailbox_id = ?5)`,
		from, m.Header("X-Loop"), e.Now().Add(-time.Hour).UTC().Format(base.Stamp), e.Catalog().ByName["case"].ID, b.ID).Scan(&ours, &blocked, &lately, &made); err != nil {
		return "", err
	}
	switch {
	case ours > 0:
		return "loop", nil
	case blocked == 1:
		return "blocked", nil
	case m.Automatic():
		return "automatic", nil
	case lately >= 20, made >= 200: // by one sender, or a storm that changes its address
		return "too_many", nil
	}
	return "", nil
}

// takeOrHold takes a message, and holds one it can't take as unreadable, with why, so that no
// message ever stops its mailbox.
func (e *Engine) takeOrHold(ctx context.Context, b *supportBox, m Message) (err error) {
	if report(m) {
		return e.undelivered(ctx, b, m)
	}
	defer func() {
		if failed := recover(); failed != nil {
			err = fmt.Errorf("%v", failed)
		}
		if err != nil && ctx.Err() == nil {
			why := "The desk could not read it."
			var refusal *base.Error
			if errors.As(err, &refusal) {
				why = refusal.Error()
			}
			err = e.hold(ctx, b, m, "unreadable", why)
		}
	}()
	return e.take(ctx, b, m, true)
}

// heldMost is how many held mails a mailbox keeps the words of in a day; past it, a held mail
// keeps who sent it, when, its subject and why.
const heldMost = 500

// hold puts a message in the suspended list, for a cause.
func (e *Engine) hold(ctx context.Context, b *supportBox, m Message, cause, reason string) error {
	var today int
	if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM suspended_mail WHERE mailbox_id = ? AND received_at > ?`, b.ID, e.Now().AddDate(0, 0, -1).UTC().Format(base.Stamp)).Scan(&today); err != nil {
		return err
	}
	body, isCut := base.Cut(newPart(m.Text), 32<<10), today >= heldMost
	if isCut {
		body = ""
	}
	var names []string
	for _, a := range m.Files {
		names = append(names, base.Cut(strings.Join(strings.Fields(a.Name), " "), 255))
	}
	_, err := e.DB().ExecContext(ctx, `INSERT INTO suspended_mail (mailbox_id, cause, reason, from_address, from_name, subject, body, is_cut, dropped, ref, reply_to_ref, received_at)
		SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, nullif(?10, ''), nullif(?11, ''), ?12 WHERE NOT EXISTS (SELECT 1 FROM suspended_mail WHERE mailbox_id = ?1 AND ref = ?10)`, b.ID, cause, base.Cut(reason, 1000), base.Cut(m.From, 320), base.Cut(m.Name, 255), base.Cut(m.Subject, 255), body, isCut,
		base.Cut(strings.Join(names, "\n"), 4000), base.Cut(base.MailRef(m.ID), 1000), base.Cut(base.MailRef(m.InReplyTo), 1000), e.Stamp())
	return err
}

// answers is the case a person answered from the mailbox itself, in Gmail or Outlook: the one
// a message it sent names, when it went to that case's customer. 0 for any other mail it sent:
// the CRM's own, which says X-Loop or is on its case already, an automatic reply, or mail to
// someone else.
func (e *Engine) answers(ctx context.Context, m Message) (id int64, err error) {
	if bulk(m) || m.Header("X-Loop") != "" {
		return 0, nil
	}
	to, _ := json.Marshal(slices.Concat(m.To, m.Cc))
	err = e.DB().QueryRowContext(ctx, `SELECT s.id FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id JOIN record r ON r.id = s.id LEFT JOIN person p ON p.id = s.contact_id
		WHERE (i.ref_key IN (SELECT value FROM json_each(?1)) OR i.first_key IN (SELECT value FROM json_each(?1))) AND r.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM item WHERE ref_key = ?2)
		AND EXISTS (SELECT 1 FROM endpoint ep WHERE ep.kind = 'email' AND ep.address IN (SELECT value FROM json_each(?3)) AND (ep.person_id = s.contact_id OR ep.address = coalesce(nullif(p.email, ''), s.supplied_email)))
		ORDER BY i.id DESC LIMIT 1`, refKeys(m), base.RefKey(base.MailRef(m.ID)), string(to)).Scan(&id)
	return id, base.Ignore(err, sql.ErrNoRows)
}

// take turns one message to a support mailbox into what it is: held back, a new case, or a
// reply on its case; one it sent is our reply on its case, or nothing. With guarded false it
// was released from the suspended list, and lost names the attachments that were not kept while
// it was held.
func (e *Engine) take(ctx context.Context, b *supportBox, m Message, guarded bool, lost ...string) error {
	// A sender is an address, or with a name around it the address in it; anything else is
	// no one, whose mail makes a case of no one's.
	if a, err := base.Addresses.Parse(m.From); err == nil {
		m.From, m.Name = a.Address, cmp.Or(m.Name, a.Name)
	}
	m.Name = base.Cut(strings.TrimSpace(m.Name), 255)
	if m.From = strings.ToLower(strings.TrimSpace(m.From)); !base.EmailForm.MatchString(m.From) {
		m.From = ""
	}
	if m.Date.IsZero() || m.Date.After(e.Now()) {
		m.Date = e.Now()
	}
	text := newPart(m.Text)
	var answered int64
	if m.Sent {
		var err error
		if answered, err = e.answers(ctx, m); err != nil || answered == 0 {
			return err
		}
	} else if guarded {
		cause, err := e.guard(ctx, b, m)
		if err != nil || cause != "" {
			return base.CmpErr(err, e.hold(ctx, b, m, cause, ""))
		}
	}
	files, dropped, err := e.Arriving(ctx, m.Files)
	defer e.Unstage(files)
	if err != nil {
		return err
	}
	if len(lost) > 0 {
		dropped = append([]string{"These attachments were not kept while this mail was held: " + strings.Join(lost, ", ") + "."}, dropped...)
	}
	if len(dropped) > 0 {
		text = strings.TrimSpace(text + "\n\n" + strings.Join(dropped, "\n"))
	}
	base.Filing.Lock()
	defer base.Filing.Unlock()
	if err := e.KeepArrived(files); err != nil {
		return err
	}
	system := &base.Viewer{Admin: true, Through: "mail"}
	return e.write(ctx, system, func(w *work) error {
		w.Join()
		if m.ID != "" {
			var seen int
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM item WHERE ref_key = ? AND ref = ?`, base.RefKey(base.MailRef(m.ID)), base.MailRef(m.ID)).Scan(&seen); err != nil || seen > 0 {
				return err
			}
		}
		var from int64
		var person sql.NullInt64
		var contact any
		var err error
		if m.From != "" {
			if from, person, _, err = w.address(m.From, m.Name); err != nil {
				return err
			}
		}
		var found *kase
		if m.Sent {
			found, err = w.e.kase(w.Ctx, w.Tx, answered)
		} else {
			found, err = w.threadOf(m, from)
		}
		if err != nil {
			return err
		}
		k, err := w.e.survivor(w.Ctx, w.Tx, found)
		if err != nil {
			return err
		}
		if m.From != "" && !m.Sent {
			if contact, err = w.customer(m.From, m.Name, person); err != nil {
				return err
			}
		}
		var parent any
		if k != nil && !m.Sent && category(stageFor(w.C, k.stage)) == "closed" {
			parent, k = k.id, nil
		}
		made := k == nil
		if made {
			subject := strings.TrimSpace(marker.ReplaceAllString(replied.ReplaceAllString(m.Subject, ""), ""))
			values := map[string]any{"subject": base.Cut(cmp.Or(subject, "(no subject)"), 255), "description": base.Cut(text, 32<<10), "origin": "Email", "contact_id": contact, "parent_id": parent}
			if values["account_id"], err = w.accountOf(contact); err != nil {
				return err
			}
			if b.Team.Valid {
				values["owner_team_id"] = b.Team.Int64
			} else if b.User.Valid {
				values["owner_id"] = b.User.Int64
			}
			if contact == nil {
				values["supplied_email"], values["supplied_name"] = base.Nullable(m.From), base.Cut(m.Name, 255)
			}
			id, err := w.Create("case", values)
			if err != nil {
				return err
			}
			if err := w.Exec(`UPDATE support_case SET mailbox_id = ?, customer_replied_at = ? WHERE id = ?`, b.ID, m.Date.UTC().Format(base.Stamp), id); err != nil {
				return err
			}
			if b.Team.Valid && b.give.Valid {
				if _, _, err := w.give(id, b.Team.Int64, b.give.String, turn{mailbox: b.ID}); err != nil {
					return err
				}
			}
			if k, err = w.e.kase(w.Ctx, w.Tx, id); err != nil {
				return err
			}
		}
		into := k.conversation
		if !made && apart(found, k) {
			into = found.conversation
		}
		var to, cc []int64
		for _, list := range []struct {
			in  []string
			out *[]int64
		}{{m.To, &to}, {m.Cc, &cc}} {
			for _, a := range list.in {
				if base.EmailForm.MatchString(strings.ToLower(strings.TrimSpace(a))) {
					end, _, _, err := w.address(a, "")
					if err != nil {
						return err
					}
					*list.out = append(*list.out, end)
				}
			}
		}
		subject := m.Subject
		if strings.EqualFold(strings.TrimSpace(replied.ReplaceAllString(marker.ReplaceAllString(subject, ""), "")), k.subject) {
			subject = ""
		}
		direction, delivery := "in", any(nil)
		if m.Sent {
			direction, delivery = "out", "sent"
		}
		item, err := w.say(into, said{kind: "email", direction: direction, public: true, at: m.Date.UTC().Format(base.Stamp), subject: base.Cut(subject, 255), ref: base.MailRef(m.ID),
			replyTo: base.MailRef(m.InReplyTo), mailbox: b.ID, delivery: delivery, files: len(files) > 0, body: text, from: from, to: to, cc: cc})
		if err != nil {
			return err
		}
		for _, f := range files {
			f.Record = k.id
			if err := w.File(f.FileInfo, item); err != nil {
				return err
			}
		}
		if contact != nil {
			if err := w.Exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) VALUES (?, ?, 'participant', ?) ON CONFLICT DO NOTHING`, into, contact, w.Now); err != nil {
				return err
			}
		}
		if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, w.Now, k.id); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: k.id})
		if made {
			return nil
		}
		if m.Sent {
			return w.answeredThere(k)
		}
		return w.customerWrote(k)
	})
}

// threadOf is the case a message answers: by the mail's own headers, then by the marker in
// its subject. A reply joins only a case its sender is already on (the customer, or someone on
// its mail), so a forged header joins nothing.
func (w *work) threadOf(m Message, from int64) (*kase, error) {
	var found *kase
	ids := []string{m.InReplyTo}
	for i := len(m.References) - 1; i >= 0; i-- {
		ids = append(ids, m.References[i])
	}
	for _, id := range ids {
		r := base.MailRef(id)
		if r == "" {
			continue
		}
		var c int64
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT s.id FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE i.ref_key = ?1 AND i.ref = ?2 OR i.first_key = ?1`, base.RefKey(r), r).Scan(&c)
		if err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return nil, err
		}
		if found, err = w.e.kase(w.Ctx, w.Tx, c); err != nil {
			return nil, err
		}
		break
	}
	if found == nil {
		if mk := marker.FindStringSubmatch(m.Subject); mk != nil {
			var c int64
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM support_case WHERE number = ?`, mk[1]).Scan(&c); err != nil && err != sql.ErrNoRows {
				return nil, err
			} else if err == nil {
				if found, err = w.e.kase(w.Ctx, w.Tx, c); err != nil {
					return nil, err
				}
			}
		}
	}
	if found == nil || found.deleted {
		return nil, nil
	}
	var on int
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM endpoint ep WHERE ep.id = ?1 AND (ep.person_id IS ?2 AND ?2 IS NOT NULL OR ep.address = ?3
		OR EXISTS (SELECT 1 FROM participant p JOIN item i ON i.id = p.item_id WHERE p.endpoint_id = ?1 AND i.conversation_id = ?4))`,
		from, found.contact, found.email, found.conversation).Scan(&on); err != nil || on == 0 {
		return nil, err
	}
	return found, nil
}

// accountOf is the account a customer belongs to, which their case is filed under too.
func (w *work) accountOf(contact any) (any, error) {
	var account any
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT account_id FROM person WHERE id = ?`, contact).Scan(&account)
	return account, base.Ignore(err, sql.ErrNoRows)
}

// customer is the contact a sender is: the person their address already belongs to if that
// is a contact, else a contact with that email, else one made for them, at the account whose
// domain they write from. nil for an address at the company's own domain.
func (w *work) customer(address, name string, person sql.NullInt64) (any, error) {
	_, domain, _ := strings.Cut(address, "@")
	var own int
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM company_domain WHERE domain = ?`, domain).Scan(&own); err != nil || own > 0 {
		return nil, err
	}
	contact := w.C.ByName["contact"]
	if person.Valid {
		if o, err := w.Readable(person.Int64); err == nil && o == contact {
			return person.Int64, nil
		}
	}
	found, err := w.e.ListIn(w.Ctx, w.Tx, w.C, nil, base.Query{Object: "contact", Fields: []string{"id"}, Filters: []base.Filter{{Field: "email", Op: "=", Value: address}}, Sort: []string{"id"}, Limit: 1, Free: true})
	if err != nil {
		return nil, err
	}
	var id int64
	if len(found.Records) == 1 {
		id = found.Records[0]["id"].(int64)
	} else {
		first, last, _ := strings.Cut(strings.TrimSpace(name), " ")
		if last == "" {
			first, last = "", cmp.Or(first, strings.SplitN(address, "@", 2)[0])
		}
		values := map[string]any{"first_name": base.Nullable(first), "last_name": base.Cut(last, 80), "email": address, "source": nil}
		var account int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT account_id FROM account_domain WHERE domain = ?`, domain).Scan(&account); err == nil {
			values["account_id"] = account
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		delete(values, "source")
		if id, err = w.Create("contact", values); err != nil {
			return nil, err
		}
	}
	return id, w.Exec(`UPDATE endpoint SET person_id = ? WHERE kind = 'email' AND address = ? AND user_id IS NULL`, id, address)
}

// Held back ---------------------------------------------------------------------------

// Held is mail a support mailbox received and did not make a case of, and why.
type Held struct {
	ID       int64  `json:"id"`
	Mailbox  string `json:"mailbox"`
	Cause    string `json:"cause"`  // blocked, automatic, loop, too_many, unreadable
	Reason   string `json:"reason"` // unreadable: why the desk could not take it
	From     string `json:"from_address"`
	Name     string `json:"from_name"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	Cut      bool   `json:"is_cut"`  // held past the mailbox's share for a day: its words were not kept
	Dropped  string `json:"dropped"` // the attachments it came with, one a line, which held mail does not keep
	Received string `json:"received_at"`
}

// handles says the viewer handles a support desk's mail: an Admin, or a role that makes cases.
// Answered with the condition on a held mail's mailbox (aliased m) that it is theirs: any for
// an Admin, else one of their teams' or one with no team, while it is still a desk's.
func (e *Engine) handles(v *base.Viewer) (string, error) {
	if v == nil || !e.Access.May(v, e.Catalog().ByName["case"], "create") {
		return "", refuse(403, "Only someone who makes cases sees held mail.")
	}
	if v.Admin {
		return "1", nil
	}
	return fmt.Sprintf("(m.kind = 'support' AND (m.team_id IS NULL OR m.team_id IN (%s)))", base.Ints(append([]int64{0}, v.Teams...))), nil
}

// Suspended is the mail held back, newest first.
func (e *Engine) Suspended(ctx context.Context, v *base.Viewer) ([]Held, error) {
	theirs, err := e.handles(v)
	if err != nil {
		return nil, err
	}
	out := []Held{}
	err = base.Each(ctx, e.DB(), `SELECT s.id, m.address, s.cause, s.reason, s.from_address, s.from_name, s.subject, s.body, s.is_cut, s.dropped, s.received_at FROM suspended_mail s JOIN mailbox m ON m.id = s.mailbox_id
		WHERE `+theirs+` ORDER BY s.received_at DESC, s.id DESC LIMIT 200`, nil, func(rows *sql.Rows) error {
		var h Held
		err := rows.Scan(&h.ID, &h.Mailbox, &h.Cause, &h.Reason, &h.From, &h.Name, &h.Subject, &h.Body, &h.Cut, &h.Dropped, &h.Received)
		out = append(out, h)
		return err
	})
	return out, err
}

// Release makes held mail what it would have been, a case or a reply on one, and lets its
// sender in again if they were blocked.
func (e *Engine) Release(ctx context.Context, v *base.Viewer, id int64) error {
	theirs, err := e.handles(v)
	if err != nil {
		return err
	}
	var m Message
	var box int64
	var received string
	var replyTo, refText sql.NullString
	var dropped string
	if err := e.DB().QueryRowContext(ctx, `SELECT s.mailbox_id, s.from_address, s.from_name, s.subject, s.body, s.dropped, s.ref, s.reply_to_ref, s.received_at FROM suspended_mail s
		JOIN mailbox m ON m.id = s.mailbox_id WHERE s.id = ? AND `+theirs, id).Scan(
		&box, &m.From, &m.Name, &m.Subject, &m.Text, &dropped, &refText, &replyTo, &received); err != nil {
		return base.CmpErr(base.Ignore(err, sql.ErrNoRows), refuse(404, "There's no such held mail."))
	}
	m.ID, m.InReplyTo, m.Date = strings.TrimPrefix(refText.String, "rfc822:"), strings.TrimPrefix(replyTo.String, "rfc822:"), instant(received)
	var lost []string
	if dropped != "" {
		lost = strings.Split(dropped, "\n")
	}
	b, err := e.supportBox(ctx, box)
	if err != nil {
		return err
	}
	if b == nil {
		return refuse(409, "Its mailbox is switched off: switch it on to release its mail.")
	}
	if _, err := e.DB().ExecContext(ctx, `UPDATE endpoint SET is_blocked = 0 WHERE kind = 'email' AND address = ?`, m.From); err != nil {
		return err
	}
	if err := e.take(ctx, b, m, false, lost...); err != nil {
		return err
	}
	_, err = e.DB().ExecContext(ctx, `DELETE FROM suspended_mail WHERE id = ?`, id)
	return err
}

// Discard deletes held mail, and with block, keeps its sender's mail held from now on.
func (e *Engine) Discard(ctx context.Context, v *base.Viewer, id int64, block bool) error {
	theirs, err := e.handles(v)
	if err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var from string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM suspended_mail WHERE id = ? AND mailbox_id IN (SELECT id FROM mailbox m WHERE `+theirs+`) RETURNING from_address`, id).Scan(&from); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), refuse(404, "There's no such held mail."))
		}
		if !block {
			return nil
		}
		_, _, _, err := w.address(from, "")
		if err == nil {
			err = w.Exec(`UPDATE endpoint SET is_blocked = 1 WHERE kind = 'email' AND address = ?`, from)
		}
		return err
	})
}

// Resend puts a reply that did not reach its customer (it failed, or came back) in the outbox
// again, to the address the case has now, for someone who may change the case.
func (e *Engine) Resend(ctx context.Context, v *base.Viewer, id, item int64) error {
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine("case", id); err != nil {
			return err
		}
		k, err := e.kase(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		if k.email == "" {
			return refuse(409, "The customer has no address: add one, then try again.")
		}
		var outbox int64
		err = w.Tx.QueryRowContext(w.Ctx, `SELECT o.id FROM outbox o JOIN item i ON i.id = o.item_id WHERE i.id = ? AND i.conversation_id = ? AND i.delivery IN ('failed', 'bounced')`,
			item, k.conversation).Scan(&outbox)
		if err == sql.ErrNoRows {
			return refuse(409, "Only a reply that did not reach the customer is sent again.")
		} else if err != nil {
			return err
		}
		if err := w.Exec(`UPDATE outbox SET state = 'waiting', tries = 0, error = '', send_at = ?, to_addresses = json_array(?) WHERE id = ?`, w.Now, k.email, outbox); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: id})
		return w.Exec(`UPDATE item SET delivery = 'waiting' WHERE id = ?`, item)
	})
}
