package engine

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Zoom, through the company's own Server-to-Server OAuth app: an account id, a client id and a
// secret, the secret sealed. Meeting links on events and on booking pages, each meeting moved,
// renamed and deleted with its event; and every fifteen minutes, in the tick's own slices, the
// finished meetings of the people here who are Zoom users in the account, each matched to its
// event and to the people who came: an item on their timelines with who came and for how long,
// the recording's link and the transcript's words where the plan has them. Nothing has to call
// the CRM. docs/integrations/ZOOM.md says what Zoom's documents say, and what a real account answered.

// zoomScopes are what the app is given in Zoom's Marketplace.
var zoomScopes = []string{"user:read:list_users:admin", "user:read:user:admin", "meeting:write:meeting:admin", "meeting:update:meeting:admin",
	"meeting:delete:meeting:admin", "report:read:user:admin", "meeting:read:list_past_participants:admin", "cloud_recording:read:list_recording_files:admin"}

const zoomAPI = "https://api.zoom.us/v2"

// zoomEvery is how often the CRM reads Zoom's finished meetings.
const zoomEvery = 15 * time.Minute

// errZoomGone is an app Zoom no longer accepts.
var errZoomGone = refuse(409, "Zoom no longer accepts the app's credentials: the app was deactivated or its secret changed. Paste them again in Connections.")

var zoomID = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)

// saveZoom keeps the app's account id, client id and secret, the secret sealed.
func (e *Engine) saveZoom(ctx context.Context, v *base.Viewer, a AppSpec) error {
	account, client, secret := strings.TrimSpace(a.Account), strings.TrimSpace(a.ClientID), strings.TrimSpace(a.Secret)
	var bad []base.FieldError
	if !zoomID.MatchString(account) {
		bad = append(bad, base.FieldError{Field: "account_id", Text: "The Account ID is on the app's App Credentials page in Zoom's Marketplace."})
	}
	if !zoomID.MatchString(client) {
		bad = append(bad, base.FieldError{Field: "client_id", Text: "The Client ID is on the app's App Credentials page."})
	}
	if len(secret) < 16 || len(secret) > 128 || strings.ContainsAny(secret, " \t\r\n") {
		bad = append(bad, base.FieldError{Field: "client_secret", Text: "The Client Secret is on the app's App Credentials page, beside the Client ID."})
	}
	if len(bad) > 0 {
		return &base.Error{Status: 400, Fields: bad}
	}
	sealed, err := e.Seal([]byte(secret), "integration zoom")
	if err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`INSERT INTO integration (kind, client_id, tenant, secret, state, created_by, created_at, updated_at) VALUES ('zoom', ?, ?, ?, 'draft', ?, ?5, ?5)
			ON CONFLICT (kind) DO UPDATE SET client_id = excluded.client_id, tenant = excluded.tenant, secret = excluded.secret, state = 'draft', tested_at = NULL, tested_as = NULL,
			updated_at = excluded.updated_at`, client, account, sealed, w.Me(), w.Now); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE connection SET token = NULL WHERE integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", "zoom app", map[string]string{"account_id": account, "client_id": client})
	})
}

// zoomToken is an access token for the account: the one kept while it is good for a minute
// more, else a new one, kept sealed on the connection. Zoom gives no refresh token: an hour's
// token is asked for again.
func (e *Engine) zoomToken(ctx context.Context, fresh bool) (string, string, error) {
	var client, account string
	var sealed, kept []byte
	err := e.DB().QueryRowContext(ctx, `SELECT g.client_id, g.tenant, g.secret, (SELECT token FROM connection WHERE integration_id = g.id AND state <> 'disconnected')
		FROM integration g WHERE g.kind = 'zoom' AND g.secret IS NOT NULL`).Scan(&client, &account, &sealed, &kept)
	if err == sql.ErrNoRows {
		return "", "", refuse(409, "Zoom isn't connected: an Admin connects it in Connections.")
	} else if err != nil {
		return "", "", err
	}
	if len(kept) > 0 && !fresh {
		var t base.Grant
		if plain, err := e.Unseal(kept, "connection zoom"); err == nil && json.Unmarshal(plain, &t) == nil && e.Now().Add(time.Minute).Unix() < t.Expiry {
			return t.Access, t.Scope, nil
		}
	}
	secret, err := e.Unseal(sealed, "integration zoom")
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://zoom.us/oauth/token", strings.NewReader(url.Values{"grant_type": {"account_credentials"}, "account_id": {account}}.Encode()))
	if err != nil {
		return "", "", err
	}
	req.SetBasicAuth(client, string(secret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := e.Provider("zoom").Do(req)
	if err != nil {
		return "", "", refuse(400, "Zoom could not be reached.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		return "", "", &base.RateLimited{After: zoomWait(resp.Header, e.Now())}
	}
	var got struct {
		Access    string `json:"access_token"`
		ExpiresIn int64  `json:"expires_in"`
		Scope     string `json:"scope"`
		Error     string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&got) != nil || resp.StatusCode != 200 || got.Access == "" {
		if got.Error == "invalid_client" || got.Error == "invalid_request" || resp.StatusCode == 400 || resp.StatusCode == 401 || resp.StatusCode == 404 {
			e.zoomFailed(ctx, errZoomGone.Text)
			return "", "", errZoomGone
		}
		return "", "", refuse(400, "Zoom answered %d with no token.", resp.StatusCode)
	}
	raw, _ := json.Marshal(base.Grant{Access: got.Access, Expiry: e.Now().Add(time.Duration(got.ExpiresIn) * time.Second).Unix(), Scope: got.Scope})
	if again, err := e.Seal(raw, "connection zoom"); err == nil {
		e.DB().ExecContext(ctx, `UPDATE connection SET token = ? WHERE state <> 'disconnected' AND integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`, again)
	}
	return got.Access, got.Scope, nil
}

// zoomWait is how long Zoom asks to be left: Retry-After in seconds or as a time, a minute
// when it says neither.
func zoomWait(h http.Header, now time.Time) time.Duration {
	after := h.Get("Retry-After")
	if n, err := strconv.Atoi(after); err == nil {
		return time.Duration(max(n, 1)) * time.Second
	}
	if t, err := time.Parse(time.RFC3339, after); err == nil && t.After(now) {
		return min(t.Sub(now), 24*time.Hour)
	}
	return time.Minute
}

// zoomFailed marks the Zoom connection failing, saying why.
func (e *Engine) zoomFailed(ctx context.Context, why string) {
	e.DB().ExecContext(ctx, `UPDATE connection SET state = CASE WHEN ? THEN 'reconnect' ELSE 'failing' END, error = ? WHERE state <> 'disconnected'
		AND integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`, why == errZoomGone.Text, why)
	e.DB().ExecContext(ctx, `UPDATE integration SET state = 'failing' WHERE kind = 'zoom'`)
	e.Changed(base.Event{Object: "connection", ID: 0})
}

// zoomCall is one call to Zoom's API: JSON in, JSON out. A token Zoom refuses is asked for
// again once; Zoom asking to wait is a rateLimited; any other refusal is Zoom's sentence.
func (e *Engine) zoomCall(ctx context.Context, method, address string, in, out any) error {
	for try := 0; ; try++ {
		token, _, err := e.zoomToken(ctx, try > 0)
		if err != nil {
			return err
		}
		var body io.Reader
		if in != nil {
			raw, _ := json.Marshal(in)
			body = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, address, body)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := e.Provider("zoom").Do(req)
		if err != nil {
			return refuse(400, "Zoom could not be reached.")
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, base.AnswerMost))
		resp.Body.Close()
		if err != nil {
			return err
		}
		var said struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		json.Unmarshal(raw, &said)
		switch {
		// A token kept from before a scope was added lacks it (400, code 4711): a new one has it.
		case (resp.StatusCode == 401 || said.Code == 4711) && try == 0:
			continue
		case resp.StatusCode == 401:
			e.zoomFailed(ctx, errZoomGone.Text)
			return errZoomGone
		case resp.StatusCode == 429:
			return &base.RateLimited{After: zoomWait(resp.Header, e.Now())}
		case said.Code == 200 && strings.Contains(strings.ToLower(said.Message), "paid"):
			return errZoomPlan
		case said.Code == 4711:
			// Zoom names each scope twice, a user's app's and an admin's: this kind of app takes the admin's.
			named := strings.Split(strings.Trim(zoomScopeList.FindString(said.Message), "[]"), ", ")
			return zoomLacks(slices.DeleteFunc(named, func(s string) bool { return !strings.HasSuffix(s, ":admin") }))
		case resp.StatusCode == 404:
			return base.ErrGone
		case resp.StatusCode >= 500:
			return base.ProviderSaid("Zoom", resp.StatusCode, cmp.Or(said.Message, http.StatusText(resp.StatusCode)))
		case resp.StatusCode > 299:
			// Zoom refusing what was asked is said to whoever asked, in Zoom's words.
			return refuse(400, "%s", base.ProviderSaid("Zoom", resp.StatusCode, cmp.Or(said.Message, http.StatusText(resp.StatusCode))))
		}
		if out == nil || len(raw) == 0 {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("zoom's answer could not be read: %w", err)
		}
		return nil
	}
}

// zoomScopeList is the list of scopes in Zoom's refusal of a token that lacks one.
var zoomScopeList = regexp.MustCompile(`\[[^\]]*\]`)

// zoomLacks says which scopes the company's app in Zoom lacks, and where they are added.
func zoomLacks(scopes []string) error {
	return refuse(400, "The app in Zoom lacks these scopes: %s. Add them on its Scopes page in Zoom's Marketplace, then Test again.", strings.Join(scopes, ", "))
}

// errZoomPlan is Zoom saying what was asked is for paid accounts.
var errZoomPlan = refuse(400, "Zoom gives who came, recordings and transcripts only on a Pro plan or higher. Meeting links work on every plan.")

// testZoom gets a token and lists the account's users: the account, kept as the connection,
// tested as its owner's address, which says which account it is. An account whose every user is
// on Basic has no reports, so who came is said to need Pro at once.
func (e *Engine) testZoom(ctx context.Context, v *base.Viewer) error {
	_, scope, err := e.zoomToken(ctx, true)
	if err != nil {
		return err
	}
	if missing := slices.DeleteFunc(slices.Clone(zoomScopes), func(s string) bool { return slices.Contains(strings.Fields(scope), s) }); len(missing) > 0 {
		return zoomLacks(missing)
	}
	users, err := e.zoomUsers(ctx)
	if err != nil {
		return err
	}
	var account string
	if err := e.DB().QueryRowContext(ctx, `SELECT tenant FROM integration WHERE kind = 'zoom'`).Scan(&account); err != nil {
		return err
	}
	if err := e.connected(ctx, v, "zoom", account, account, zoomOwner(users), scope, nil); err != nil {
		return err
	}
	if zoomBasicOnly(users) {
		_, err = e.DB().ExecContext(ctx, `UPDATE connection SET error = ? WHERE state = 'connected' AND integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`, errZoomPlan.Text)
	}
	return err
}

// zoomOwner is the address the account is known by: its owner's, else its first user's.
func zoomOwner(users map[string]zoomUser) string {
	emails := slices.Sorted(maps.Keys(users))
	if i := slices.IndexFunc(emails, func(m string) bool { return users[m].owner }); i >= 0 {
		return emails[i]
	}
	if len(emails) == 0 {
		return ""
	}
	return emails[0]
}

// zoomBasicOnly says no user of the account has a paid plan: Zoom keeps no reports of who came.
func zoomBasicOnly(users map[string]zoomUser) bool {
	for _, u := range users {
		if !u.Basic {
			return false
		}
	}
	return len(users) > 0
}

// ZoomLink makes a Zoom meeting for an event, hosted by its owner (who must be a Zoom user in
// the account, by their email), and puts its link on the event. For whoever may change it.
func (e *Engine) ZoomLink(ctx context.Context, v *base.Viewer, id int64) (string, error) {
	row, err := e.Get(ctx, v, "event", id, []string{"subject", "start_at", "end_at", "owner_id", "meeting_url"})
	if err != nil {
		return "", err
	}
	if !e.MayChange(ctx, v, "event", id) {
		return "", refuse(403, "You can't change this event, so you can't give it a link.")
	}
	if link := base.Str(row["meeting_url"]); link != "" {
		return "", refuse(409, "This event has a meeting link already: empty it first to make a Zoom one.")
	}
	link, err := e.zoomMeeting(ctx, id)
	if err != nil {
		return "", err
	}
	return link, e.Update(ctx, v, "event", id, map[string]any{"meeting_url": link}, nil)
}

// zoomMeeting makes the Zoom meeting of an event, for its owner, and keeps which meeting it is,
// so the meeting is matched to the event once it ends. It answers the link to join.
func (e *Engine) zoomMeeting(ctx context.Context, id int64) (string, error) {
	var subject, start, end string
	var email, name sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT x.subject, x.start_at, x.end_at, coalesce(z.zoom_email, u.email), u.name FROM event x JOIN record r ON r.id = x.id
		LEFT JOIN _user u ON u.id = r.owner_id LEFT JOIN zoom_host z ON z.user_id = u.id WHERE x.id = ?`, id).Scan(&subject, &start, &end, &email, &name); err != nil {
		return "", err
	}
	if !email.Valid || email.String == "" {
		return "", refuse(400, "The event has no owner with an email address to host it in Zoom.")
	}
	var got struct {
		ID      int64  `json:"id"`
		JoinURL string `json:"join_url"`
	}
	in := zoomTimes(subject, start, end)
	in["type"], in["settings"] = 2, map[string]any{"join_before_host": false, "waiting_room": true}
	err := e.zoomCall(ctx, "POST", zoomAPI+"/users/"+url.PathEscape(email.String)+"/meetings", in, &got)
	if err == base.ErrGone {
		// Said by name: an address is one long word, which a toast on a phone can't wrap.
		return "", refuse(400, "%s isn't a Zoom user in the company's account, so Zoom can't host it for them. An Admin links them to one of its users in Connections.", cmp.Or(name.String, email.String))
	} else if err != nil {
		return "", err
	}
	link, err := url.Parse(got.JoinURL)
	if err != nil || link.Scheme != "https" || !e.OwnHost("zoom", link.Hostname()) || got.ID == 0 {
		return "", refuse(400, "Zoom's answer had no link to its meeting.")
	}
	_, err = e.DB().ExecContext(ctx, `INSERT INTO external_ref (ref, record_id, url, seen_at) VALUES (?, ?, ?, ?) ON CONFLICT (ref) DO UPDATE SET record_id = excluded.record_id, url = excluded.url`,
		fmt.Sprintf("zoom:meeting:%d", got.ID), id, base.Cut(got.JoinURL, 2000), e.Stamp())
	return base.Cut(got.JoinURL, 2000), err
}

// zoomBasic is how long, in minutes, Zoom lets a Basic user's meeting run (a user of type 1):
// it ends it then. Nothing is refused over it; it is said where a length is chosen.
const zoomBasic = 40

// zoomUser is one of the account's active users.
type zoomUser struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Basic bool   `json:"basic"` // on Zoom's Basic plan (type 1): their meetings end after zoomBasic minutes
	owner bool
}

// zoomUsers are the account's active users, by email in lower case.
func (e *Engine) zoomUsers(ctx context.Context) (map[string]zoomUser, error) {
	users := map[string]zoomUser{}
	page := ""
	for range 50 {
		var got struct {
			Next  string `json:"next_page_token"`
			Users []struct {
				Email   string `json:"email"`
				Type    int    `json:"type"`
				First   string `json:"first_name"`
				Last    string `json:"last_name"`
				Display string `json:"display_name"`
				Role    string `json:"role_id"`
			} `json:"users"`
		}
		if err := e.zoomCall(ctx, "GET", zoomAPI+"/users?"+url.Values{"status": {"active"}, "page_size": {"100"}, "next_page_token": {page}}.Encode(), nil, &got); err != nil {
			return nil, err
		}
		for _, u := range got.Users {
			email := strings.ToLower(u.Email)
			users[email] = zoomUser{Email: email, Name: base.Cut(cmp.Or(u.Display, strings.TrimSpace(u.First+" "+u.Last)), 200), Basic: u.Type == 1, owner: u.Role == "0"}
		}
		if page = got.Next; page == "" {
			break
		}
	}
	return users, nil
}

// zoomAs is a person here as Zoom knows them: their name, and the address of the Zoom user who
// hosts their meetings, the one an Admin linked them to or else their own.
func (e *Engine) zoomAs(ctx context.Context, user int64) (name, email string, err error) {
	err = e.DB().QueryRowContext(ctx, `SELECT u.name, coalesce(z.zoom_email, lower(u.email)) FROM _user u LEFT JOIN zoom_host z ON z.user_id = u.id WHERE u.id = ?`, user).Scan(&name, &email)
	return
}

// notHost says someone isn't a user Zoom can host for, in the company's account, and what fixes it.
func notHost(name string) string {
	return fmt.Sprintf("%s isn't a Zoom user in the company's account, so Zoom can't host their bookings. An Admin links them to one of its users in Connections.", name)
}

// zoomHosts refuses Zoom as a booking page's way to meet while someone it books isn't a Zoom
// user in the company's account: Zoom could host none of their bookings, and the page would
// promise a call nothing makes.
func (e *Engine) zoomHosts(ctx context.Context, p *BookingPage) error {
	hosts, err := e.pageHosts(ctx, p)
	if err != nil {
		return err
	}
	users, err := e.zoomUsers(ctx)
	if err != nil {
		return err
	}
	for _, h := range hosts {
		name, email, err := e.zoomAs(ctx, h)
		if err != nil {
			return err
		}
		if _, ok := users[email]; !ok {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "meeting", Text: notHost(name)}}}
		}
	}
	return nil
}

// zoomAdvice marks, on each page whose bookings would get Zoom links, Zoom as no way to meet
// when it can't host someone the page books, and the minutes a Basic user's meeting runs. Zoom
// is asked once, and only here, where pages are set up: a stranger's page never calls it. Zoom
// not answering leaves the pages as they were, since this only advises.
func (e *Engine) zoomAdvice(ctx context.Context, pages []BookingPage) error {
	var users map[string]zoomUser
	for i := range pages {
		p := &pages[i]
		at := slices.IndexFunc(p.Links, func(l MeetingLink) bool { return l.Kind == "zoom" && l.State == "ready" })
		if at < 0 {
			continue
		}
		if users == nil {
			var err error
			if users, err = e.zoomUsers(ctx); err != nil {
				return nil
			}
		}
		hosts, err := e.pageHosts(ctx, p)
		if err != nil {
			return err
		}
		for _, h := range hosts {
			name, email, err := e.zoomAs(ctx, h)
			if err != nil {
				return err
			}
			switch u, ok := users[email]; {
			case !ok:
				p.Links[at] = MeetingLink{Kind: "zoom", State: "off", Why: notHost(name)}
			case u.Basic && p.Links[at].State == "ready":
				p.Links[at].Longest = zoomBasic
			}
		}
	}
	return nil
}

// ZoomHosting is what the company's Zoom does for the person asking.
type ZoomHosting struct {
	Host    bool   `json:"host"`              // a user in the company's Zoom account hosts their meetings
	As      string `json:"as,omitempty"`      // that user, when an Admin linked them to one with another address
	Longest int    `json:"longest,omitempty"` // the minutes Zoom lets their meetings run: 40 on Basic, else no end
	Why     string `json:"why,omitempty"`     // why Zoom can't host their meetings, and what fixes it
	// To an Admin Zoom can't host for, on an account of one user: that user, to host as in one press.
	Only string `json:"only,omitempty"`
}

// ZoomHost says whether the company's Zoom hosts the person's meetings, and for how long; it is
// refused while Zoom isn't connected.
func (e *Engine) ZoomHost(ctx context.Context, v *base.Viewer) (*ZoomHosting, error) {
	if v == nil || v.ID == 0 {
		return nil, refuse(403, "Sign in to make Zoom links.")
	}
	users, err := e.zoomUsers(ctx)
	if err != nil {
		return nil, err
	}
	_, email, err := e.zoomAs(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	u, ok := users[email]
	h := &ZoomHosting{Host: ok}
	switch {
	case !ok:
		h.Why = "You aren't a Zoom user in the company's account, so Zoom can't host your meetings. An Admin links you to one of its users in Connections."
		if v.Admin && len(users) == 1 {
			h.Only = slices.Collect(maps.Keys(users))[0]
		}
	case u.Basic:
		h.Longest = zoomBasic
	}
	if ok && e.Exists(ctx, e.DB(), `SELECT 1 FROM zoom_host WHERE user_id = ?`, v.ID) == nil {
		h.As = email
	}
	return h, nil
}

// ZoomPeople is who the company's Zoom hosts for: the account's users, and each person here with
// the Zoom user who hosts their meetings.
type ZoomPeople struct {
	Users  []zoomUser   `json:"users"`
	People []ZoomPerson `json:"people"`
}

// ZoomPerson is a person here, and the Zoom user who hosts their meetings: empty when none does.
type ZoomPerson struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Host   string `json:"host"`
	Linked bool   `json:"linked"` // an Admin linked them; else Zoom knows them by their own address
}

// ZoomHosts lists the account's users and who each person here is at Zoom. For an Admin.
func (e *Engine) ZoomHosts(ctx context.Context, v *base.Viewer) (*ZoomPeople, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	users, err := e.zoomUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := &ZoomPeople{Users: slices.SortedFunc(maps.Values(users), func(a, b zoomUser) int { return cmp.Compare(a.Email, b.Email) }), People: []ZoomPerson{}}
	err = base.Each(ctx, e.DB(), `SELECT u.id, u.name, lower(u.email), coalesce(z.zoom_email, '') FROM _user u LEFT JOIN zoom_host z ON z.user_id = u.id WHERE u.gone_at IS NULL ORDER BY u.name, u.id`, nil, func(rows *sql.Rows) error {
		var p ZoomPerson
		var linked string
		if err := rows.Scan(&p.ID, &p.Name, &p.Email, &linked); err != nil {
			return err
		}
		p.Linked = linked != ""
		if _, ok := users[cmp.Or(linked, p.Email)]; ok {
			p.Host = cmp.Or(linked, p.Email)
		}
		out.People = append(out.People, p)
		return nil
	})
	return out, err
}

// LinkZoomHost has a person's Zoom meetings hosted by one of the account's users, whatever
// their own address; an empty address takes the link off, and Zoom knows them by their own
// again. For an Admin.
func (e *Engine) LinkZoomHost(ctx context.Context, v *base.Viewer, user int64, zoomEmail string) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	if err := e.Exists(ctx, e.DB(), `SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, user); err != nil {
		return refuse(404, "There's no such person here.")
	}
	zoomEmail = strings.ToLower(strings.TrimSpace(zoomEmail))
	if zoomEmail != "" {
		users, err := e.zoomUsers(ctx)
		if err != nil {
			return err
		}
		if _, ok := users[zoomEmail]; !ok {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "zoom_email", Text: "No active user in the company's Zoom account has that address."}}}
		}
	}
	return e.write(ctx, v, func(w *work) error {
		if zoomEmail == "" {
			if err := w.Exec(`DELETE FROM zoom_host WHERE user_id = ?`, user); err != nil {
				return err
			}
		} else if err := w.Exec(`INSERT INTO zoom_host (user_id, zoom_email, linked_by, linked_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET zoom_email = excluded.zoom_email, linked_by = excluded.linked_by, linked_at = excluded.linked_at`, user, zoomEmail, w.Me(), w.Now); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", "zoom host", map[string]any{"user_id": user, "zoom_email": zoomEmail})
	})
}

// zoomTimes are an event's subject and time as a Zoom meeting takes them: its start in UTC, and
// its length in minutes, 15 at least.
func zoomTimes(subject, start, end string) map[string]any {
	return map[string]any{"topic": base.Cut(subject, 200), "start_time": start, "duration": max(int(instant(end).Sub(instant(start)).Minutes()), 15), "timezone": "UTC"}
}

// zoomSteps has an event's Zoom meeting follow it when its time or subject changes, whoever
// changed it: here, a booker, or the owner's calendar.
func (e *Engine) zoomSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	if ch.New || !ch.Changed("start_at") && !ch.Changed("end_at") && !ch.Changed("subject") {
		return nil
	}
	return e.followZoom(ctx, tx, ch.ID)
}

// followZoom asks for each Zoom meeting the CRM made for an event to follow it, at the next
// tick: moved and renamed, or deleted when the event is.
func (e *Engine) followZoom(ctx context.Context, q base.Queryer, id int64) error {
	var meetings []string
	if err := base.Each(ctx, q, `SELECT substr(ref, 14) FROM external_ref WHERE record_id = ? AND ref LIKE 'zoom:meeting:%'`, []any{id}, func(rows *sql.Rows) error {
		var m string
		err := rows.Scan(&m)
		meetings = append(meetings, m)
		return err
	}); err != nil {
		return err
	}
	for _, m := range meetings {
		if err := e.Queue(ctx, q, "zoom_event", m, e.Now()); err != nil {
			return err
		}
	}
	return nil
}

// zoomFollow brings a Zoom meeting the CRM made in line with its event: the event's subject and
// time, or, once the event is in the Recycle Bin or gone, the meeting deleted at Zoom and its
// link taken off the event, so one brought back from the bin has no link that leads nowhere.
func (e *Engine) zoomFollow(ctx context.Context, j *base.Job) error {
	ref := "zoom:meeting:" + j.About
	var id int64
	var subject, start, end string
	var binned sql.NullString
	err := e.DB().QueryRowContext(ctx, `SELECT x.id, x.subject, x.start_at, x.end_at, r.deleted_at FROM external_ref f JOIN event x ON x.id = f.record_id JOIN record r ON r.id = x.id
		WHERE f.ref = ?`, ref).Scan(&id, &subject, &start, &end, &binned)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	gone := err == sql.ErrNoRows || binned.Valid
	meeting := zoomAPI + "/meetings/" + url.PathEscape(j.About)
	if gone {
		err = e.zoomCall(ctx, "DELETE", meeting, nil, nil)
	} else {
		err = e.zoomCall(ctx, "PATCH", meeting, zoomTimes(subject, start, end), nil)
	}
	var wait *base.RateLimited
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.After)
		return nil
	case err != nil && err != base.ErrGone:
		return err
	}
	j.Done = true
	if !gone || id == 0 {
		return nil
	}
	if _, err := e.DB().ExecContext(ctx, `UPDATE event SET meeting_url = NULL WHERE id = ? AND meeting_url = (SELECT url FROM external_ref WHERE ref = ?)`, id, ref); err != nil {
		return err
	}
	_, err = e.DB().ExecContext(ctx, `DELETE FROM external_ref WHERE ref = ?`, ref)
	return err
}

// Finished meetings ----------------------------------------------------------------------------

// zoomMeetings reads the finished meetings of the people here who are Zoom users in the
// account, a person at a time, from the day the last whole pass reached. A pass that read
// everyone moves that day on; one that failed for someone keeps it, and the failure is shown.
func (e *Engine) zoomMeetings(ctx context.Context, j *base.Job) error {
	var position string
	var connection int64
	err := e.DB().QueryRowContext(ctx, `SELECT n.id, n.sync_position FROM connection n JOIN integration g ON g.id = n.integration_id WHERE g.kind = 'zoom' AND n.state <> 'disconnected'
		AND g.secret IS NOT NULL`).Scan(&connection, &position)
	if err == sql.ErrNoRows {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	now := e.Now().UTC()
	from := now.AddDate(0, 0, -2)
	if p, err := time.Parse(time.DateOnly, position); err == nil && p.Before(now) && p.After(now.AddDate(0, 0, -28)) {
		from = p.AddDate(0, 0, -1)
	}
	window := [2]string{from.Format(time.DateOnly), now.Format(time.DateOnly)}
	people, basic, err := e.zoomPeople(ctx)
	var wait *base.RateLimited
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.After)
		return nil
	case err == errZoomGone:
		j.Next = e.Now().Add(zoomEvery)
		return nil
	case err != nil:
		return err
	case basic:
		// No user has a paid plan, so Zoom keeps no report of who came, whatever it lets the app ask.
		j.Progress["limited"] = 1
	}
	for until := time.Now().Add(fetchFor); ; {
		i := slices.IndexFunc(people, func(p zoomPerson) bool { return p.id > j.Progress["after"] })
		if i < 0 {
			break
		}
		if time.Now().After(until) {
			j.Next = e.Now()
			return nil
		}
		p := people[i]
		err := e.meetingsOf(ctx, connection, p, window)
		switch {
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
			return nil
		case err == errZoomGone:
			j.Next = e.Now().Add(zoomEvery)
			return nil
		case err == base.ErrGone:
		case err == errZoomPlan:
			// Not a failure: the plan has no who came, and trying again can't change that. Links still work.
			j.Progress["limited"] = 1
		case err != nil:
			j.Progress["failed"] = 1
			// Every read takes the days again, so a stretch that failed is tried again at the next.
			if _, err := e.DB().ExecContext(ctx, `INSERT INTO sync_failure (connection_id, stream, slice_from, slice_to, error, failed_at, retry_at) VALUES (?, 'meetings', ?, ?, ?, ?, ?)
				ON CONFLICT DO UPDATE SET tries = tries + 1, error = excluded.error, failed_at = excluded.failed_at, retry_at = excluded.retry_at`, connection, window[0], window[1], base.Cut(p.email+": "+err.Error(), 500), e.Stamp(),
				e.Now().Add(zoomEvery).UTC().Format(base.Stamp)); err != nil {
				return err
			}
			e.Changed(base.Event{Object: "connection", ID: 0})
		}
		j.Progress["after"] = p.id
	}
	if j.Progress["failed"] == 0 {
		// A pass that read everyone is an app Zoom takes; on a plan without who came, the place it read from is kept for when it has.
		update, args := `UPDATE connection SET sync_position = ?, synced_at = ?, state = 'connected', error = '' WHERE id = ?`, []any{window[1], e.Stamp(), connection}
		if j.Progress["limited"] == 1 {
			update, args = `UPDATE connection SET synced_at = ?, state = 'connected', error = ? WHERE id = ?`, []any{e.Stamp(), errZoomPlan.Text, connection}
		}
		if _, err := e.DB().ExecContext(ctx, update, args...); err != nil {
			return err
		}
		if _, err := e.DB().ExecContext(ctx, `UPDATE integration SET state = 'ready' WHERE kind = 'zoom' AND state = 'failing'`); err != nil {
			return err
		}
		if _, err := e.DB().ExecContext(ctx, `DELETE FROM sync_failure WHERE connection_id = ? AND stream = 'meetings'`, connection); err != nil {
			return err
		}
		e.Changed(base.Event{Object: "connection", ID: 0})
	}
	j.Progress = map[string]int64{}
	j.Next = e.Now().Add(zoomEvery)
	return nil
}

type zoomPerson struct {
	id    int64
	email string
}

// zoomPeople are the people here, not gone, whose Zoom user is an active one in the account,
// each Zoom user read once, for the first person it hosts for; and whether every user of the
// account is on Basic.
func (e *Engine) zoomPeople(ctx context.Context) ([]zoomPerson, bool, error) {
	users, err := e.zoomUsers(ctx)
	if err != nil {
		return nil, false, err
	}
	var out []zoomPerson
	err = base.Each(ctx, e.DB(), `SELECT u.id, coalesce(z.zoom_email, lower(u.email)) FROM _user u LEFT JOIN zoom_host z ON z.user_id = u.id WHERE u.gone_at IS NULL ORDER BY u.id`, nil, func(rows *sql.Rows) error {
		var p zoomPerson
		if err := rows.Scan(&p.id, &p.email); err != nil {
			return err
		}
		if _, ok := users[p.email]; ok && !slices.ContainsFunc(out, func(q zoomPerson) bool { return q.email == p.email }) {
			out = append(out, p)
		}
		return nil
	})
	return out, zoomBasicOnly(users), err
}

// zoomMeeting is one finished meeting as Zoom's report lists it.
type finished struct {
	UUID     string `json:"uuid"`
	ID       int64  `json:"id"`
	Topic    string `json:"topic"`
	Start    string `json:"start_time"`
	Duration int64  `json:"duration"` // minutes
}

// meetingsOf keeps a person's finished meetings in a window of days, those not kept already.
func (e *Engine) meetingsOf(ctx context.Context, connection int64, p zoomPerson, window [2]string) error {
	page := ""
	for range 20 {
		var got struct {
			Next     string     `json:"next_page_token"`
			Meetings []finished `json:"meetings"`
		}
		q := url.Values{"from": {window[0]}, "to": {window[1]}, "type": {"past"}, "page_size": {"100"}, "next_page_token": {page}}
		if err := e.zoomCall(ctx, "GET", zoomAPI+"/report/users/"+url.PathEscape(p.email)+"/meetings?"+q.Encode(), nil, &got); err != nil {
			return err
		}
		for _, m := range got.Meetings {
			if err := e.keepMeeting(ctx, p, m); err != nil {
				return err
			}
		}
		if page = got.Next; page == "" {
			return nil
		}
	}
	return nil
}

// zoomUUID is a meeting's UUID as a path takes it: encoded twice when it holds a slash.
func zoomUUID(uuid string) string {
	if strings.Contains(uuid, "/") {
		return url.PathEscape(url.PathEscape(uuid))
	}
	return url.PathEscape(uuid)
}

// came is someone who came to a Zoom meeting: the name they joined with, their address where
// Zoom or the meeting's invite has one, and how long they stayed.
type came struct {
	Name    string `json:"name"`
	Email   string `json:"email,omitempty"`
	Seconds int64  `json:"seconds"`
	person  int64  // a lead or contact matched by the number they dialled in from
	guess   int64  // a contact their whole name alone suggests: shown with a question mark
}

// met is what a finished meeting is kept on: its event, the leads and contacts who came, and
// whether only its host reads it.
type met struct {
	event, who, what int64
	people           map[int64]sql.NullInt64 // each lead or contact, with their account
	private          bool
}

// keepMeeting keeps a finished meeting if capture's decision keeps it (capture.go). Who came
// is matched by address; a guest Zoom names without one, by the same name on its event's
// invite, or by the number they dialled in from. A meeting with someone the CRM knows is kept
// on its event and on them; one with strangers only, as its host's alone; one with only guests
// known by name and no invite asks its host, and nothing more is read until they answer.
func (e *Engine) keepMeeting(ctx context.Context, host zoomPerson, m finished) error {
	if m.UUID == "" || len(m.UUID) > 100 {
		return nil
	}
	ref := "zoom:" + m.UUID
	if e.Exists(ctx, e.DB(), `SELECT 1 FROM item WHERE ref_key = ? AND ref = ? UNION ALL SELECT 1 FROM zoom_ask WHERE uuid = ?`, base.RefKey(ref), ref, m.UUID) == nil {
		return nil
	}
	if gone, err := e.gone(ctx, ref, zoomRef(m.ID)); err != nil || gone {
		return err
	}
	var all []came
	page := ""
	for range 20 {
		var got struct {
			Next         string `json:"next_page_token"`
			Participants []struct {
				Name     string `json:"name"`
				Email    string `json:"user_email"`
				Duration int64  `json:"duration"`
			} `json:"participants"`
		}
		if err := e.zoomCall(ctx, "GET", zoomAPI+"/past_meetings/"+zoomUUID(m.UUID)+"/participants?"+url.Values{"page_size": {"100"}, "next_page_token": {page}}.Encode(), nil, &got); err != nil {
			return err
		}
		for _, p := range got.Participants {
			all = cameAgain(all, came{Name: base.Cut(strings.TrimSpace(p.Name), 120), Email: strings.ToLower(strings.TrimSpace(p.Email)), Seconds: max(p.Duration, 0)})
		}
		if page = got.Next; page == "" || len(all) > 300 {
			break
		}
	}
	var on met
	var account sql.NullInt64
	var private bool
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT x.id, coalesce(x.who_id, 0), coalesce(x.what_id, 0), x.account_id, x.is_private FROM external_ref f JOIN event x ON x.id = f.record_id JOIN record r ON r.id = x.id
		WHERE f.ref = ? AND r.deleted_at IS NULL`, zoomRef(m.ID)).Scan(&on.event, &on.who, &on.what, &account, &private), sql.ErrNoRows); err != nil {
		return err
	}
	// A guest with no address is who the invite names by the same name, or a lead or contact by their number.
	invited := map[string]string{}
	if on.event != 0 {
		if err := base.Each(ctx, e.DB(), `SELECT ep.address, ep.name FROM event_attendee a JOIN endpoint ep ON ep.id = a.endpoint_id WHERE a.event_id = ? AND ep.kind = 'email' AND ep.name <> ''`, []any{on.event}, func(rows *sql.Rows) error {
			var address, name string
			err := rows.Scan(&address, &name)
			invited[base.NormalName(name, false)] = address
			return err
		}); err != nil {
			return err
		}
	}
	var guests []came
	for _, c := range all {
		if c.Email == "" {
			if address := invited[base.NormalName(c.Name, false)]; address != "" && c.Name != "" {
				c.Email = address
			} else if p, ok, err := e.byPhone(ctx, c.Name); err != nil {
				return err
			} else if ok {
				if p.off {
					return nil
				}
				c.person = p.id
			}
		}
		guests = cameAgain(guests, c)
	}
	if len(guests) > crowd {
		return nil
	}
	k, err := e.capturing(ctx, host.id)
	if err != nil {
		return err
	}
	people := map[int64]sql.NullInt64{}
	var outside []string
	unmatched := 0
	for _, c := range guests {
		switch {
		case c.person != 0:
			var acct sql.NullInt64
			if err := e.DB().QueryRowContext(ctx, `SELECT account_id FROM person WHERE id = ?`, c.person).Scan(&acct); err != nil {
				return err
			}
			people[c.person] = acct
		case c.Email == "":
			unmatched++
		case c.Email != host.email && !k.inside(c.Email) && !k.self(c.Email, c.Name):
			outside = append(outside, c.Email)
		}
	}
	listed, _ := json.Marshal(outside)
	if slices.ContainsFunc(outside, k.shut) || slices.ContainsFunc(outside, k.noisy) ||
		e.Exists(ctx, e.DB(), `SELECT 1 FROM endpoint WHERE kind = 'email' AND is_ignored = 1 AND address IN (SELECT value FROM json_each(?))`, string(listed)) == nil {
		return nil
	}
	knows := len(people) > 0
	for _, a := range outside {
		p, ok, err := e.whose(ctx, a)
		if err != nil {
			return err
		}
		if !ok {
			acct, open, err := e.accountAt(ctx, a)
			if err != nil || !open {
				return err
			}
			knows = knows || acct != 0
			continue
		}
		if p.off {
			return nil
		}
		people[p.id], knows = p.account, true
	}
	switch {
	case len(outside) == 0 && len(people) == 0 && unmatched == 0:
		// Colleagues alone, on an event made here or not: nothing is kept.
		return nil
	case len(outside) == 0 && len(people) == 0 && on.event == 0:
		// Only guests known by name, and no invite to say who they are: its host is asked.
		names, _ := json.Marshal(guests)
		at := m.Start
		if t, err := time.Parse(time.RFC3339, m.Start); err == nil {
			at = t.UTC().Format(base.Stamp)
		} else {
			at = e.Stamp()
		}
		if _, err := e.DB().ExecContext(ctx, `INSERT INTO zoom_ask (uuid, meeting, user_id, topic, start_at, minutes, guests, asked_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			m.UUID, m.ID, host.id, base.Cut(strings.TrimSpace(m.Topic), 255), at, max(m.Duration, 0), string(names), e.Stamp()); err != nil {
			return err
		}
		e.Changed(base.Event{Object: "unfiled", ID: host.id})
		return nil
	}
	on.people, on.private = people, !knows && (on.event == 0 || private)
	// A guest known by name alone may be the one contact of that whole name at the meeting's account: a guess, never more.
	if !account.Valid && len(people) > 0 {
		for _, a := range people {
			if account.Valid && a != account {
				account = sql.NullInt64{}
				break
			}
			account = a
		}
	}
	for i, c := range guests {
		if c.Email != "" || c.person != 0 || !account.Valid || base.NormalName(c.Name, false) == "" {
			continue
		}
		var ids []int64
		if err := base.Each(ctx, e.DB(), `SELECT p.id, coalesce(r.name, '') FROM person p JOIN record r ON r.id = p.id WHERE p.account_id = ? AND r.deleted_at IS NULL LIMIT 500`, []any{account.Int64}, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			if base.NormalName(name, false) == base.NormalName(c.Name, false) {
				ids = append(ids, id)
			}
			return err
		}); err != nil {
			return err
		}
		if len(ids) == 1 {
			guests[i].guess = ids[0]
		}
	}
	recording, transcript, err := e.recordingOf(ctx, m.UUID)
	if err != nil {
		return err
	}
	return e.writeMeeting(ctx, host, m, guests, on, recording, transcript)
}

// cameAgain adds who came to a list, or adds their time to theirs when they joined again: by
// their address, else by the name they came with.
func cameAgain(all []came, c came) []came {
	i := slices.IndexFunc(all, func(x came) bool {
		return c.Email != "" && x.Email == c.Email || c.Email == "" && x.Email == "" && x.Name == c.Name && x.person == c.person
	})
	if i < 0 {
		return append(all, c)
	}
	all[i].Seconds += c.Seconds
	all[i].Name = cmp.Or(all[i].Name, c.Name)
	return all
}

// byPhone is the lead or contact whose phone or mobile is the number a guest dialled in from,
// which Zoom gives as their name; ok false when none, or the name is no number.
func (e *Engine) byPhone(ctx context.Context, typed string) (known, bool, error) {
	number := base.NormalPhone(typed)
	if number == "" || strings.Trim(dialable(typed), "+") == "" || len(dialable(typed)) < len(typed)/2 {
		return known{}, false, nil
	}
	var found []known
	err := base.Each(ctx, e.DB(), `SELECT p.id, p.account_id, coalesce(a.can_capture, 1) = 0, coalesce(p.phone, ''), coalesce(p.mobile, '') FROM person p JOIN record r ON r.id = p.id LEFT JOIN account a ON a.id = p.account_id
		WHERE r.deleted_at IS NULL AND (p.phone LIKE '%' || ?1 OR p.mobile LIKE '%' || ?1) LIMIT 50`, []any{number[len(number)-4:]}, func(rows *sql.Rows) error {
		var p known
		var phone, mobile string
		err := rows.Scan(&p.id, &p.account, &p.off, &phone, &mobile)
		if base.NormalPhone(phone) == number || base.NormalPhone(mobile) == number {
			found = append(found, p)
		}
		return err
	})
	if err != nil || len(found) != 1 {
		return known{}, false, err
	}
	return found[0], true, nil
}

// writeMeeting keeps a finished meeting: an item with who came and for how long, the recording's
// link and the transcript's words, on what met names.
func (e *Engine) writeMeeting(ctx context.Context, host zoomPerson, m finished, guests []came, on met, recording, transcript string) error {
	lines := []string{"Who came"}
	for _, c := range guests {
		lines = append(lines, fmt.Sprintf("%s · %d min", cmp.Or(c.Name, c.Email, "Someone"), (c.Seconds+30)/60))
	}
	body := strings.Join(lines, "\n")
	if transcript != "" {
		body += "\n\nTranscript\n" + transcript
	}
	at := m.Start
	if t, err := time.Parse(time.RFC3339, m.Start); err == nil {
		at = t.UTC().Format(base.Stamp)
	} else {
		at = e.Stamp()
	}
	return e.write(ctx, &base.Viewer{Admin: true, Through: "zoom"}, func(w *work) error {
		var private any
		if on.private {
			private = host.id
		}
		var conversation int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, private_user_id, created_at) VALUES ('meeting', ?, ?, ?) RETURNING id`,
			base.Cut(cmp.Or(strings.TrimSpace(m.Topic), "Zoom meeting"), 255), private, w.Now).Scan(&conversation); err != nil {
			return err
		}
		item, err := w.say(conversation, said{kind: "meeting", at: at, ref: "zoom:" + m.UUID, body: base.Cut(body, 32<<10)})
		if err != nil || item == 0 {
			return err
		}
		if err := w.Exec(`UPDATE item SET duration_seconds = ?, url = nullif(?, '') WHERE id = ?`, max(m.Duration, 0)*60, recording, item); err != nil {
			return err
		}
		for i, c := range guests {
			var end int64
			var err error
			switch {
			case base.EmailForm.MatchString(c.Email):
				end, _, _, err = w.address(c.Email, c.Name)
				if err == nil && c.Email == host.email {
					err = w.Exec(`UPDATE endpoint SET user_id = ? WHERE id = ? AND person_id IS NULL AND user_id IS NULL`, host.id, end)
				}
			case c.person != 0:
				var row map[string]any
				if row, err = w.Row(w.C.ByName["person"], c.person, ""); err == nil {
					end, err = w.endpoint(c.person, row)
				}
			default:
				// Known only by name: an address of this meeting's own, so who they were can be said later.
				err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, created_at) VALUES ('other', ?, ?, ?) ON CONFLICT (kind, address) DO UPDATE SET name = excluded.name RETURNING id`,
					fmt.Sprintf("zoom:guest:%s:%d", m.UUID, i), c.Name, w.Now).Scan(&end)
			}
			if err != nil {
				return err
			}
			if end == 0 {
				continue
			}
			if err := w.Exec(`INSERT INTO participant (item_id, endpoint_id, role, seconds, guess_person_id) VALUES (?, ?, 'attendee', ?, nullif(?, 0)) ON CONFLICT DO NOTHING`, item, end, c.Seconds, c.guess); err != nil {
				return err
			}
		}
		linked := []int64{}
		place := func(record int64, reason string, via any) error {
			linked = append(linked, record)
			return w.link(conversation, record, reason, via)
		}
		if on.event != 0 {
			if err := place(on.event, "source", nil); err != nil {
				return err
			}
			if on.what != 0 {
				if err := place(on.what, "source", on.event); err != nil {
					return err
				}
			}
			if on.who != 0 {
				if err := place(on.who, "participant", on.event); err != nil {
					return err
				}
			}
		}
		for id, account := range on.people {
			if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE kind = 'email' AND address = (SELECT email FROM person WHERE id = ?1) AND person_id IS NULL AND user_id IS NULL`, id); err != nil {
				return err
			}
			if err := place(id, "participant", nil); err != nil {
				return err
			}
			if account.Valid {
				if err := place(account.Int64, "account", id); err != nil {
					return err
				}
			}
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: item})
		if len(linked) == 0 {
			w.Events = append(w.Events, base.Event{Object: "unfiled", ID: host.id})
			return nil
		}
		return w.Exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, base.Ints(linked)), at, at)
	})
}

// recordingOf is a meeting's recording, to watch at Zoom, and its transcript's words: empty when
// it has none, or the plan keeps no recordings in Zoom's cloud.
func (e *Engine) recordingOf(ctx context.Context, uuid string) (string, string, error) {
	var got struct {
		Share string `json:"share_url"`
		Files []struct {
			Type     string `json:"file_type"`
			Download string `json:"download_url"`
			Play     string `json:"play_url"`
		} `json:"recording_files"`
	}
	err := e.zoomCall(ctx, "GET", zoomAPI+"/meetings/"+zoomUUID(uuid)+"/recordings", nil, &got)
	var refusal *base.Error
	if err == base.ErrGone || err == errZoomPlan || errors.As(err, &refusal) && refusal != errZoomGone {
		return "", "", nil
	} else if err != nil {
		return "", "", err
	}
	zoom := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || !e.OwnHost("zoom", u.Hostname()) {
			return ""
		}
		return base.Cut(raw, 2000)
	}
	watch := zoom(got.Share)
	transcript := ""
	for _, f := range got.Files {
		if watch == "" && f.Type == "MP4" {
			watch = zoom(f.Play)
		}
		if f.Type == "TRANSCRIPT" && transcript == "" {
			if address := zoom(f.Download); address != "" {
				if transcript, err = e.zoomTranscript(ctx, address); err != nil {
					return "", "", err
				}
			}
		}
	}
	return watch, transcript, nil
}

// zoomTranscript is a transcript's words, from its WebVTT file: each line said, without its
// numbers and times. Zoom answers a download with a redirect, followed only to Zoom's own hosts.
func (e *Engine) zoomTranscript(ctx context.Context, address string) (string, error) {
	token, _, err := e.zoomToken(ctx, false)
	if err != nil {
		return "", err
	}
	for range 3 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := e.Provider("zoom").Do(req)
		if err != nil {
			return "", nil
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			resp.Body.Close()
			next, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
			if err != nil || next.Scheme != "https" || !e.OwnHost("zoom", next.Hostname()) {
				return "", nil
			}
			address = next.String()
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return "", nil
		}
		var said []string
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line == "WEBVTT" || strings.Contains(line, "-->") || regexp.MustCompile(`^\d+$`).MatchString(line) {
				continue
			}
			said = append(said, line)
		}
		return base.Cut(strings.Join(said, "\n"), 24<<10), nil
	}
	return "", nil
}
