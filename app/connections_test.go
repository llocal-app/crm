package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Mail and calendar against stand-ins for Google's and Microsoft's servers: an Admin sets up
// the company's app, a person connects their mailbox, its first sync reads 1,000 messages
// back in slices and keeps those with someone the CRM knows, holding a fortnight's strangers,
// new mail comes in, a reply
// threads, an event goes both ways, and tokens are refreshed, revoked and asked to wait.

const googleClient = `{"web":{"client_id":"1043-test.apps.googleusercontent.com","project_id":"crm-test","auth_uri":"https://accounts.google.com/o/oauth2/auth",` +
	`"token_uri":"https://oauth2.googleapis.com/token","client_secret":"GOCSPX-test-secret","redirect_uris":["https://crm.example.llocal.app/api/connect/return"]}}`

// connect is a person's whole sign-in at a provider: started here, consented there, and
// finished at the return address. It answers where the return sent the browser.
func (c *crm) connect(who signed, kind, mailbox string, team any) string {
	c.t.Helper()
	start := c.get(who, "POST", "/api/connections/"+kind+"/start", map[string]any{"mailbox": mailbox, "team_id": team})
	consent, err := url.Parse(start["url"].(string))
	if err != nil {
		c.t.Fatal(err)
	}
	return c.finish(who, consent.Query().Get("state"), "good-code")
}

// finish is the provider sending a browser back with a state and a code.
func (c *crm) finish(who signed, state, code string) string {
	c.t.Helper()
	r := httptest.NewRequest("GET", "/api/connect/return?"+url.Values{"state": {state}, "code": {code}}.Encode(), nil)
	c.sign(r, who)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 303 {
		c.t.Fatalf("the return answered %d %s", w.Code, w.Body)
	}
	return w.Header().Get("Location")
}

// google is a CRM with the company's Google app set up and Ana's mailbox connected.
func google(t *testing.T) (*crm, *fakeProvider) {
	c := start(t)
	c.roster(ana, ben)
	f := newFake(t, "google", "ana@northwind.example")
	c.e.Hosts = f.hosts()
	c.get(ana, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
	if to := c.connect(ana, "google", "test", nil); !strings.Contains(to, "connected=0") {
		t.Fatalf("Test went to %s", to)
	}
	if to := c.connect(ana, "google", "personal", nil); !strings.Contains(to, "connected=") || strings.Contains(to, "connected=0") {
		t.Fatalf("connecting went to %s", to)
	}
	return c, f
}

// A mailbox at a Gmail address, read back newest first: mail its person wrote from it to
// strangers is theirs and two-way, however old, and so is a stranger's answer to it, read before
// the mail it answers. A stranger's old answer to someone else's mail is still not kept.
func TestMailAPersonWroteFromTheirOwnGmailIsTwoWay(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	f := newFake(t, "google", "ana.diaz@gmail.com")
	c.e.Hosts = f.hosts()
	c.get(ana, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
	c.connect(ana, "google", "personal", nil)
	ago := func(days int) time.Time { return time.Now().UTC().AddDate(0, 0, -days) }
	mail := func(id string, at time.Time, from, to, subject, text, answers string) {
		h := map[string]string{"Message-ID": id, "From": from, "To": to, "Subject": subject}
		if answers != "" {
			h["In-Reply-To"] = answers
		}
		labels := []string{"INBOX", "CATEGORY_PERSONAL"}
		if strings.Contains(from, "ana.diaz@gmail.com") {
			labels = []string{"SENT"}
		}
		f.add(&fakeMessage{Date: at, Labels: labels, Headers: h, Text: text, Thread: "t-" + strings.TrimPrefix(subject, "Re: ")})
	}
	mail("<o1@gmail.example>", ago(30), "Ana Diaz <ana.diaz@gmail.com>", "Lottie Ames <lottie@insure.example>", "Coverage", "Outreachmark", "")
	mail("<r1@insure.example>", ago(29), "Lottie Ames <lottie@insure.example>", "ana.diaz@gmail.com", "Re: Coverage", "Answermark old", "<o1@gmail.example>")
	mail("<o2@gmail.example>", ago(20), "ana.diaz@gmail.com", "dcrawford@allies.example", "Intro", "Outreachmark two", "")
	mail("<r2@allies.example>", ago(10), "dcrawford@allies.example", "ana.diaz@gmail.com", "Re: Intro", "Answermark new", "<o2@gmail.example>")
	mail("<x1@else.example>", ago(40), "someone@else.example", "pat@else.example", "Party", "Not hers", "")
	mail("<x2@stranger.example>", ago(39), "kim@stranger.example", "ana.diaz@gmail.com, pat@else.example", "Re: Party", "Strangermark", "<x1@else.example>")
	c.sync()
	for _, mark := range []string{"Outreachmark", "Answermark old", "Outreachmark two", "Answermark new"} {
		if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.body = ? AND c.held_until IS NULL
			AND c.private_user_id = (SELECT id FROM _user WHERE email = ?)`, mark, ana.Email); n != 1 {
			t.Errorf("%q is not kept as Ana's alone, two-way", mark)
		}
	}
	if n := c.count(`SELECT count(DISTINCT conversation_id) FROM item WHERE body IN ('Outreachmark', 'Answermark old')`); n != 1 {
		t.Errorf("Ana's mail and its answer are in %d threads", n)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body IN ('Not hers', 'Strangermark')`) + c.count(`SELECT count(*) FROM endpoint WHERE address = 'kim@stranger.example'`); n != 0 {
		t.Error("a stranger's old answer to someone else's mail was kept")
	}
	for _, x := range c.get(ana, "GET", "/api/unfiled", nil)["items"].([]any) {
		if x.(map[string]any)["held_until"] != nil {
			t.Errorf("held on Ana's list as a stranger who wrote first: %v", x)
		}
	}
}

// Google is told no address: given one it offers only that account, so a mailbox under another
// address (a personal Gmail, an alias) could not be picked from the accounts already signed in.
func TestGoogleAlwaysAsksWhichAccount(t *testing.T) {
	c, _ := google(t)
	start := c.get(ben, "POST", "/api/connections/google/start", map[string]any{"mailbox": "personal"})
	consent, err := url.Parse(start["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if q := consent.Query(); q.Has("login_hint") || q.Get("prompt") != "consent select_account" {
		t.Fatalf("Google was sent %s", consent.RawQuery)
	}
}

// Google asks for each permission with a box of its own. One left unticked is said by its name
// with what to do, and nothing is connected; the client file's project is kept, for the guide's
// links straight to the client's pages.
func TestAPermissionLeftUntickedIsSaid(t *testing.T) {
	c, f := google(t)
	if app := c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[0].(map[string]any); app["tenant"] != "crm-test" || app["client_id"] != "1043-test.apps.googleusercontent.com" {
		t.Errorf("Google's app: %v", app)
	}
	f.mu.Lock()
	f.withheld = "https://www.googleapis.com/auth/gmail.send"
	f.mu.Unlock()
	before := c.count(`SELECT count(*) FROM connection`)
	to := c.connect(ben, "google", "personal", nil)
	if said, _ := url.QueryUnescape(to); !strings.Contains(said, "refused=") || !strings.Contains(said, "(gmail.send)") || !strings.Contains(said, "tick Select all") {
		t.Errorf("an unticked permission went to %s", said)
	}
	if n := c.count(`SELECT count(*) FROM connection`); n != before {
		t.Errorf("%d connections kept without a permission", n-before)
	}
	if to := c.connect(ana, "google", "test", nil); !strings.Contains(to, "refused=") {
		t.Errorf("Test passed without a permission: %s", to)
	}
}

// sync works the mailbox's jobs until nothing is due, as ticks would, and answers the longest
// slice and how many there were.
func (c *crm) sync() (time.Duration, int) {
	c.t.Helper()
	var longest time.Duration
	slices := 0
	for round := range 200 {
		if _, err := c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind IN ('sync_mail', 'sync_calendar', 'send_mail', 'push_event', 'sequence') AND failed_at IS NULL`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			c.t.Fatal(err)
		}
		began := time.Now()
		worked, more, err := c.e.WorkFor(context.Background(), 4*time.Minute)
		if err != nil {
			c.t.Fatal(err)
		}
		if took := time.Since(began) / time.Duration(max(worked, 1)); took > longest {
			longest = took
		}
		slices += worked
		var due int
		c.DB.QueryRow(`SELECT count(*) FROM mailbox WHERE kind = 'personal' AND is_active = 1 AND filled_back_to_at > fill_back_to_at`).Scan(&due)
		if !more && due == 0 && round >= 3 {
			break
		}
	}
	return longest, slices
}

func TestAMailboxConnectsAndKeepsOnlyWhatTheCRMKnows(t *testing.T) {
	c, f := google(t)
	setup := c.get(ana, "GET", "/api/setup/connections", nil)
	apps := setup["apps"].([]any)
	g := apps[0].(map[string]any)
	if g["state"] != "ready" || g["tested_as"] != "ana@northwind.example" || g["return_address"] != "https://crm.example.llocal.app/api/connect/return" || setup["sealing"] != true {
		t.Errorf("the Google app after Test: %v", g)
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme", "website": "https://acme.example"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "first_name": "Dana", "email": "dana@acme.example", "account_id": acme["id"]}})
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Ovens", "account_id": acme["id"], "close_date": "2027-01-31", "stage_id": "Prospecting"}})
	c.DB.Exec(`INSERT INTO account_domain (account_id, domain) VALUES (?, 'acme.example') ON CONFLICT DO NOTHING`, acme["id"])
	// 1,000 messages over the 90 days before: half with Dana, half with strangers.
	now := time.Now().UTC()
	for i := range 1000 {
		m := &fakeMessage{Date: now.Add(-time.Duration(i) * 129 * time.Minute), Labels: []string{"INBOX"}, Headers: map[string]string{"Message-ID": fmt.Sprintf("<b%d@mail.example>", i),
			"To": "ana@northwind.example", "Subject": fmt.Sprintf("Thread %d", i)}}
		if i%2 == 0 {
			m.Headers["From"], m.Text = "Dana Diaz <dana@acme.example>", fmt.Sprintf("Danamark %d about ovens.\n\nOn Monday Ana wrote:\n> earlier words", i)
		} else {
			m.Headers["From"], m.Text = fmt.Sprintf("someone%d@stranger.example", i), fmt.Sprintf("Strangermark %d", i)
		}
		f.add(m)
	}
	// They arrived before the connection: the first sync reads them back, not the history.
	f.mu.Lock()
	f.history = nil
	f.mu.Unlock()
	c.DB.Exec(`UPDATE mailbox SET mail_position = '' WHERE kind = 'personal'`)
	before := c.disk()
	longest, slices := c.sync()
	if longest > 4*time.Minute || slices < 2 {
		t.Errorf("1,000 messages took %d slices, the longest %s", slices, longest)
	}
	if kept := c.count(`SELECT count(*) FROM item WHERE body LIKE 'Danamark%'`); kept != 500 {
		t.Errorf("%d of Dana's 500 messages were kept", kept)
	}
	// A stranger who wrote in the last fortnight is held for Ana alone, on nothing; one who wrote before is never written, not even their address.
	recent := (14*24*60/129 + 1) / 2
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.body LIKE 'Strangermark%' AND c.held_until IS NOT NULL
		AND c.private_user_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id)`); n != recent || c.count(`SELECT count(*) FROM item WHERE body LIKE 'Strangermark%'`) != recent {
		t.Errorf("%d strangers' messages are held, not the %d of the last fortnight", n, recent)
	}
	if n := c.count(`SELECT count(*) FROM endpoint WHERE address LIKE '%stranger.example'`) + c.count(`SELECT count(*) FROM conversation WHERE subject LIKE 'Thread %' AND id NOT IN (SELECT conversation_id FROM item)`); n != recent {
		t.Errorf("the strangers left %d addresses and empty threads, not the %d held", n, recent)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body LIKE '%earlier words%'`); n != 0 {
		t.Errorf("%d messages kept the thread they quote", n)
	}
	_ = before
	// Each is on Dana, on Acme through her, and on Acme's open deal, with the reason.
	if n := c.count(`SELECT count(DISTINCT l.reason || l.record_id) FROM conversation_link l WHERE l.record_id IN (?, ?, ?)`, dana["id"], acme["id"], deal["id"]); n != 3 {
		t.Errorf("the threads are linked %d ways, not participant, account and opportunity", n)
	}
	// Until an Admin chooses, mail from a person's mailbox is theirs alone.
	if status, said, _ := c.ask(ben, "GET", fmt.Sprintf("/api/records/contact/%.0f/timeline", dana["id"]), nil); status == 200 && strings.Contains(said, "Danamark") {
		t.Error("Ben reads Ana's mail before the company chose to share it")
	}

	// New mail comes in by the next slice.
	f.add(&fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Headers: map[string]string{"Message-ID": "<new@acme.example>", "From": "dana@acme.example", "To": "ana@northwind.example",
		"Subject": "Thread 0", "In-Reply-To": "<b0@mail.example>"}, Text: "Newmark: can we talk Tuesday?"})
	c.sync()
	var newItem int64
	if err := c.DB.QueryRow(`SELECT id FROM item WHERE body LIKE 'Newmark%'`).Scan(&newItem); err != nil {
		t.Fatalf("new mail did not arrive: %v", err)
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN item first ON first.conversation_id = i.conversation_id WHERE i.id = ? AND first.ref = 'rfc822:<b0@mail.example>'`, newItem); n != 1 {
		t.Error("a reply did not join its thread")
	}

	// A reply from the CRM goes through Gmail in the thread, and is logged at once.
	sent := c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "Re: Thread 0", "body": "Tuesday at ten works.", "reply_to": newItem})
	if n := c.count(`SELECT count(*) FROM item WHERE id = ? AND delivery = 'waiting'`, sent["id"]); n != 1 {
		t.Error("a sent message is not logged at once")
	}
	c.sync()
	out := f.sent()
	if len(out) != 1 || out[0].Thread != f.find("m0001").Thread && out[0].Headers["In-Reply-To"] != "<new@acme.example>" {
		t.Fatalf("Gmail was sent %d messages: %+v", len(out), out)
	}
	if strings.Contains(string(out[0].Raw), "<img") || strings.Contains(string(out[0].Raw), "track") {
		t.Error("a sent message carries a pixel or a rewritten link")
	}
	if n := c.count(`SELECT count(*) FROM item WHERE id = ? AND delivery = 'sent'`, sent["id"]); n != 1 {
		t.Error("the sent message is not marked sent")
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body = 'Tuesday at ten works.'`); n != 1 {
		t.Errorf("Gmail's copy of the sent mail was kept again: %d", n)
	}
}

// disk is the size of the CRM's database and its journal.
func (c *crm) disk() int64 {
	var n int64
	for _, name := range []string{"app.db", "app.db-wal"} {
		if info, err := os.Stat(filepath.Join(c.data, name)); err == nil {
			n += info.Size()
		}
	}
	c.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	if info, err := os.Stat(filepath.Join(c.data, "app.db")); err == nil {
		n = info.Size()
	}
	return n
}

func TestTokensRefreshRevokeAndWait(t *testing.T) {
	c, f := google(t)
	c.sync()
	// An access token the provider stops taking is refreshed once, and the call goes on.
	f.mu.Lock()
	f.access = "rotated"
	f.mu.Unlock()
	f.add(&fakeMessage{Date: time.Now(), Headers: map[string]string{"Message-ID": "<r1@x.example>", "From": "x@x.example", "To": "ana@northwind.example"}, Text: "x"})
	c.sync()
	if state := c.text(`SELECT state FROM connection WHERE account = 'ana@northwind.example' AND state <> 'disconnected'`); state != "connected" {
		t.Errorf("after a refresh the connection is %s", state)
	}
	// Asked to wait, a slice stops and comes back later; nothing is a failure.
	f.mu.Lock()
	f.limited = 3
	f.mu.Unlock()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'sync_mail'`, time.Now().UTC().Format(time.RFC3339))
	c.e.WorkFor(context.Background(), time.Second)
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'sync_mail' AND run_at > ? AND failed_at IS NULL AND tries = 0`, time.Now().UTC().Format(time.RFC3339)); n != 1 {
		t.Error("a request to wait did not move the slice later")
	}
	if n := c.count(`SELECT count(*) FROM sync_failure`) + c.count(`SELECT count(*) FROM mailbox WHERE error <> ''`); n != 0 {
		t.Error("a request to wait was taken as a failure")
	}
	// A revoked token asks the person to connect again, in words.
	f.mu.Lock()
	f.revoked, f.limited, f.access = true, 0, "gone"
	f.mu.Unlock()
	c.sync()
	conns := c.get(ana, "GET", "/api/connections", nil)["connections"].([]any)
	if got := conns[0].(map[string]any); got["state"] != "reconnect" || !strings.Contains(got["error"].(string), "connect it again") {
		t.Errorf("after a revoked token: %v", got)
	}
	// Disconnecting forgets the token, revokes it at Google, and keeps what came in.
	f.mu.Lock()
	f.revoked = false
	f.mu.Unlock()
	c.connect(ana, "google", "personal", nil)
	id := conns[0].(map[string]any)["id"]
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/connections/%.0f", id), nil); status != 204 {
		t.Fatalf("disconnect: %d %s", status, said)
	}
	if !f.revoked || c.count(`SELECT count(*) FROM connection WHERE token IS NOT NULL`) != 0 {
		t.Error("disconnecting left a token")
	}
}

func TestAFailedWeekIsRetried(t *testing.T) {
	c, f := google(t)
	acme := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	_ = acme
	for i := range 40 {
		f.add(&fakeMessage{Date: time.Now().AddDate(0, 0, -i*2), Headers: map[string]string{"Message-ID": fmt.Sprintf("<w%d@acme.example>", i), "From": "dana@acme.example", "To": "ana@northwind.example",
			"Subject": "Week"}, Text: fmt.Sprintf("Weekmark %d", i)})
	}
	f.mu.Lock()
	f.history, f.failing = nil, 1
	f.mu.Unlock()
	c.DB.Exec(`UPDATE mailbox SET mail_position = '' WHERE kind = 'personal'`)
	c.sync()
	failures := c.get(ana, "GET", "/api/connections", nil)["connections"].([]any)[0].(map[string]any)["failures"].([]any)
	if len(failures) != 1 {
		t.Fatalf("failed slices: %v", failures)
	}
	// Why, as Google said it, in words a person reads: never the system's name in lower case or a bare status.
	if why := failures[0].(map[string]any)["error"].(string); why != "Google had a problem on its side: Backend Error." {
		t.Errorf("a failed week says %q", why)
	}
	kept := c.count(`SELECT count(*) FROM item WHERE body LIKE 'Weekmark%'`)
	if kept >= 40 {
		t.Fatalf("a failed week was kept anyway: %d", kept)
	}
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/connections/failures/%.0f/retry", failures[0].(map[string]any)["id"]), nil); status != 204 {
		t.Fatalf("retry: %d %s", status, said)
	}
	c.sync()
	if kept := c.count(`SELECT count(*) FROM item WHERE body LIKE 'Weekmark%'`); kept != 40 || c.count(`SELECT count(*) FROM sync_failure`) != 0 {
		t.Errorf("after the retry %d of 40 are kept and %d slices still failed", kept, c.count(`SELECT count(*) FROM sync_failure`))
	}
}

func TestAnEventGoesBothWays(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	start := time.Now().Add(48 * time.Hour).Truncate(time.Hour)
	f.schedule("Ovens demo", start, 30, "dana@acme.example", "ana@northwind.example")
	f.schedule("Dentist", start.Add(3*time.Hour), 60)
	c.sync()
	if n := c.count(`SELECT count(*) FROM event WHERE subject = 'Ovens demo' AND who_id = ?`, dana["id"]); n != 1 {
		t.Error("an event with a contact at the calendar did not come in")
	}
	if n := c.count(`SELECT count(*) FROM event WHERE subject = 'Dentist'`); n != 0 {
		t.Error("an event about nobody in the CRM was kept")
	}
	made := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Contract call", "type": "Meeting", "who_id": dana["id"],
		"start_at": start.Add(24 * time.Hour).Format(time.RFC3339), "end_at": start.Add(25 * time.Hour).Format(time.RFC3339)}})
	c.sync()
	var ev *fakeEvent
	for _, x := range f.events {
		if x.Summary == "Contract call" {
			ev = x
		}
	}
	if ev == nil || ev.Summary != "Contract call" || ev.Link == "" || !strings.Contains(strings.Join(ev.Attendees, ","), "dana@acme.example") {
		t.Fatalf("Google's calendar has %+v", ev)
	}
	if url := c.text(`SELECT meeting_url FROM event WHERE id = ?`, made["id"]); url != ev.Link {
		t.Errorf("the Meet link came back as %q", url)
	}
	// Free time leaves out what the calendar has taken.
	free := c.get(ana, "GET", "/api/calendar/free?days=3&minutes=30", nil)["list"].([]any)
	for _, s := range free {
		at, _ := time.Parse(time.RFC3339, s.(string))
		if at.Before(start.Add(4*time.Hour)) && at.Add(30*time.Minute).After(start.Add(3*time.Hour)) {
			t.Errorf("free time %s falls on the dentist", at)
		}
	}
}

func TestMicrosoftConnectsWithACertificate(t *testing.T) {
	c := start(t)
	c.roster(ana)
	f := newFake(t, "microsoft", "ana@northwind.example")
	c.e.Hosts = f.hosts()
	c.get(ana, "PUT", "/api/setup/connections/microsoft", map[string]any{"tenant": "72f988bf-86f1-41af-91ab-2d7cd011db47", "client_id": "8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"})
	ms := c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[1].(map[string]any)
	if !strings.HasPrefix(ms["certificate"].(string), "-----BEGIN CERTIFICATE-----") {
		t.Fatalf("no certificate to upload: %v", ms)
	}
	if strings.Contains(c.raw(ana, "/api/setup/connections"), "PRIVATE KEY") {
		t.Fatal("the private key was shown")
	}
	start := c.get(ana, "POST", "/api/connections/microsoft/start", map[string]any{"mailbox": "personal"})
	consent, _ := url.Parse(start["url"].(string))
	if consent.Host != "login.microsoftonline.com" || consent.Query().Get("code_challenge_method") != "S256" {
		t.Errorf("Microsoft's consent: %s", consent)
	}
	f.upload(ms["certificate"].(string))
	if to := c.finish(ana, consent.Query().Get("state"), "good-code"); strings.Contains(to, "refused") {
		t.Fatalf("connecting: %s", to)
	}
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	c.sync()
	f.add(&fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Headers: map[string]string{"Message-ID": "<o1@acme.example>", "From": "Dana <dana@acme.example>", "To": "ana@northwind.example",
		"Subject": "Outlook"}, Text: "Outlookmark"})
	c.sync()
	var item int64
	if err := c.DB.QueryRow(`SELECT id FROM item WHERE body = 'Outlookmark'`).Scan(&item); err != nil {
		t.Fatalf("Graph's delta brought nothing: %v", err)
	}
	c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "Re: Outlook", "body": "Answered.", "reply_to": item})
	c.sync()
	if sent := f.sent(); len(sent) != 1 || sent[0].Headers["In-Reply-To"] != "<o1@acme.example>" {
		t.Errorf("Outlook sent %+v", sent)
	}
	c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Teams call", "type": "Meeting", "who_id": dana["id"],
		"start_at": time.Now().Add(72 * time.Hour).UTC().Truncate(time.Hour).Format(time.RFC3339), "end_at": time.Now().Add(73 * time.Hour).UTC().Truncate(time.Hour).Format(time.RFC3339)}})
	c.sync()
	if url := c.text(`SELECT meeting_url FROM event WHERE subject = 'Teams call'`); !strings.HasPrefix(url, "https://teams.microsoft.com/") {
		t.Errorf("the Teams link came back as %q", url)
	}
}

// A copy of the whole data folder, taken after a mailbox is connected and a flow's address
// has a secret, holds no token, client secret, signing secret or key in the clear, nor the
// address itself, which for many services is as good as a password. The address is shown
// only by where it goes.
func TestACopyOfTheDataHoldsNoSecret(t *testing.T) {
	c, f := google(t)
	hook := c.get(ana, "POST", "/api/setup/webhooks", map[string]any{"name": "Billing", "url": "https://93.184.215.14/hooks/catch/40213/bx7qz9wk"})
	c.sync()
	c.DB.Exec(`PRAGMA wal_checkpoint(PASSIVE)`)
	f.mu.Lock()
	access, refresh := f.access, f.refresh
	f.mu.Unlock()
	key := engineKey(testKey)
	if found := c.inTheClear(access, refresh, "GOCSPX-test-secret", hook["secret"].(string), "40213/bx7qz9wk", testKey, string(key)); len(found) > 0 {
		t.Errorf("the data folder gives away: %v", found)
	}
	if _, said, _ := c.ask(ana, "GET", "/api/setup/webhooks", nil); strings.Contains(said, "bx7qz9wk") || !strings.Contains(said, `"url":"https://93.184.215.14"`) {
		t.Errorf("the addresses to call: %s", said)
	}
	if n := c.count(`SELECT count(*) FROM connection WHERE token IS NOT NULL`); n == 0 {
		t.Error("no token was kept to look for")
	}
}

func (c *crm) text(query string, args ...any) string {
	var s string
	c.DB.QueryRow(query, args...).Scan(&s)
	return s
}

// engineKey is the key the engine seals with, from CRM_SEAL_KEY.
func engineKey(secret string) []byte {
	sum := sha256.Sum256([]byte("crm seal\x00" + secret))
	return sum[:]
}

// The disk 1,000 kept messages take, each with a new part of the length of an ordinary
// business mail (about 1,200 characters), on threads of five, with their links and search:
// what Storage's help says. CRM_MEASURE=1 go test -v -run TestTheDiskOfAThousandMessages .
func TestTheDiskOfAThousandMessages(t *testing.T) {
	if os.Getenv("CRM_MEASURE") == "" {
		t.Skip("set CRM_MEASURE to measure")
	}
	c, f := google(t)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Ovens", "account_id": acme["id"], "close_date": "2027-01-31", "stage_id": "Prospecting"}})
	words := strings.Fields("the oven order for our three kitchens needs a second look before Friday because the install team asked about power and venting and the quote")
	for i := range 1000 {
		var b strings.Builder
		for j := 0; b.Len() < 1200; j++ {
			b.WriteString(words[(i*7+j*3)%len(words)] + " ")
		}
		f.add(&fakeMessage{Date: time.Now().Add(-time.Duration(i) * 2 * time.Hour), Labels: []string{"INBOX"}, Thread: fmt.Sprintf("t%d", i/5),
			Headers: map[string]string{"Message-ID": fmt.Sprintf("<d%d@acme.example>", i), "From": "dana@acme.example", "To": "ana@northwind.example", "Subject": fmt.Sprintf("Order %d", i/5)}, Text: b.String()})
	}
	f.mu.Lock()
	f.history = nil
	f.mu.Unlock()
	c.DB.Exec(`UPDATE mailbox SET mail_position = '' WHERE kind = 'personal'`)
	before := c.disk()
	c.sync()
	t.Logf("%d messages kept: %d bytes more on disk", c.count(`SELECT count(*) FROM item WHERE kind = 'email'`), c.disk()-before)
}

// A person with no mail to write from asks for it in one press: each Admin hears, in the bell
// and by mail, once a day however often they press.
func TestAPersonAsksTheirAdminForMail(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if at := c.get(ben, "GET", "/api/connections", nil)["mail_asked_at"]; at != nil {
		t.Fatalf("asked before asking: %v", at)
	}
	first := c.get(ben, "POST", "/api/connections/ask", nil)["asked_at"]
	again := c.get(ben, "POST", "/api/connections/ask", nil)["asked_at"]
	if first == "" || first != again || c.get(ben, "GET", "/api/connections", nil)["mail_asked_at"] != first {
		t.Errorf("asked at %v, then %v", first, again)
	}
	if n := c.count(`SELECT count(*) FROM notification n JOIN _user u ON u.id = n.user_id WHERE n.kind = 'mail_asked' AND u.email = 'ana@northwind.example' AND n.actor_id = (SELECT id FROM _user WHERE email = 'ben@northwind.example')`); n != 1 {
		t.Errorf("the Admin's bell has %d lines for it", n)
	}
	if n := c.count(`SELECT count(*) FROM outbox WHERE purpose = 'notice' AND to_addresses LIKE '%ana@northwind.example%' AND body LIKE '%/setup/connections%'`); n != 1 {
		t.Errorf("the Admin was mailed %d times", n)
	}
	if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'mail_asked' AND user_id = (SELECT id FROM _user WHERE email = 'ben@northwind.example')`); n != 0 {
		t.Error("the person who asked was told of it themselves")
	}
}

// Capture, message by message: mail with someone outside the company who matters is kept; mail
// among colleagues, mail never captured and noise leave nothing at all, not even an address,
// even inside a thread that is kept; a stranger the person wrote to is kept for them alone and
// offered as a lead, one who wrote first is held a fortnight and then gone; and what the person
// says is not sales is gone for good, whatever a sync reads again.
func TestCaptureKeepsWhatIsSalesAndNothingElse(t *testing.T) {
	c, f := google(t)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.get(ana, "PUT", fmt.Sprintf("/api/accounts/%.0f/domains", acme["id"]), map[string]any{"domains": []string{"acme.example"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	parts := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Parts Depot", "type": "Vendor"}})
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f", parts["id"]), nil); got["can_capture"] != false {
		t.Errorf("a vendor is captured unless switched on: %v", got["can_capture"])
	}
	c.get(ana, "PUT", fmt.Sprintf("/api/accounts/%.0f/domains", parts["id"]), map[string]any{"domains": []string{"partsdepot.example"}})
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Vale", "email": "vic@partsdepot.example", "account_id": parts["id"]}})
	said, failed := c.call(ana, "set_capture_rules", map[string]any{"domains": []string{"northwind.example"}, "never": []string{"never.example"}, "roles": []string{"jobs"}})
	var rules map[string]any
	json.Unmarshal([]byte(said), &rules)
	if failed || rules["never"].([]any)[0] != "*@never.example" || !strings.HasSuffix(rules["url"].(string), "/setup/capture") {
		t.Errorf("the company's rules: %s", said)
	}
	c.get(ana, "PUT", "/api/capture/mine", map[string]any{"never": []string{"pat@solo.example"}})

	now := time.Now().UTC().Add(-time.Hour)
	n := 0
	mail := func(from, to, subject, text string, headers map[string]string, thread ...string) string {
		n++
		id := fmt.Sprintf("<c%d@mail.example>", n)
		h := map[string]string{"Message-ID": id, "From": from, "To": to, "Subject": subject}
		for k, v := range headers {
			h[k] = v
		}
		m := &fakeMessage{Date: now.Add(time.Duration(n) * time.Minute), Labels: []string{"INBOX"}, Headers: h, Text: text}
		if len(thread) > 0 {
			m.Thread = thread[0]
		}
		f.add(m)
		return id
	}
	mail("Dana Diaz <dana@acme.example>", "ana@northwind.example", "Ovens", "Keptmark 1", nil, "t-ovens")
	// A colleague's answer inside that thread, to Ana alone, says nothing to a customer: never written.
	mail("Ben Hale <ben@northwind.example>", "ana@northwind.example", "Re: Ovens", "Internalmark inside the thread", map[string]string{"In-Reply-To": "<c1@mail.example>"}, "t-ovens")
	mail("ben@northwind.example", "ana@northwind.example", "Lunch", "Internalmark alone", nil)
	// Each kind of noise, from a contact where it can be: nothing of any of it.
	for _, h := range []map[string]string{{"Auto-Submitted": "auto-replied"}, {"Precedence": "bulk"}, {"X-Autoreply": "yes"}, {"List-Id": "<news.acme.example>"},
		{"List-Unsubscribe": "<https://acme.example/unsubscribe>"}} {
		mail("dana@acme.example", "ana@northwind.example", "Out of office", "Noisemark headers", h)
	}
	// A service's own name before it, as Google's are (payments-noreply@google.com), is a machine's too.
	for _, from := range []string{"noreply@acme.example", "no-reply@shop.example", "donotreply@shop.example", "notifications@tool.example", "bounce@list.example",
		"payments-noreply@cloud.example", "drive-shares-dm-noreply@cloud.example"} {
		mail(from, "ana@northwind.example", "Your receipt", "Noisemark sender", nil)
	}
	mail("Applicant <applicant@gmail.com>", "jobs@northwind.example, ana@northwind.example", "My application", "Noisemark role", nil)
	mail("Ana Ortiz <ana.ortiz@gmail.com>", "ana@northwind.example", "Note to self", "Noisemark self", nil)
	// Never: a vendor, a domain the company never captures, an address Ana never does.
	mail("vic@partsdepot.example", "ana@northwind.example", "Your parts", "Nevermark vendor", nil)
	mail("someone@partsdepot.example", "ana@northwind.example", "Your parts", "Nevermark vendor's domain", nil)
	mail("x@never.example", "ana@northwind.example", "Hello", "Nevermark domain", nil)
	mail("pat@solo.example", "ana@northwind.example", "Hello", "Nevermark personal", nil)
	// A stranger's first mail that Gmail filed under Updates, Promotions, Social or Forums is no person's, whatever its sender is called.
	for i, label := range []string{"CATEGORY_UPDATES", "CATEGORY_PROMOTIONS", "CATEGORY_SOCIAL", "CATEGORY_FORUMS"} {
		n++
		f.add(&fakeMessage{Date: now.Add(time.Duration(n) * time.Minute), Labels: []string{"INBOX", label}, Text: "Noisemark filed",
			Headers: map[string]string{"Message-ID": fmt.Sprintf("<f%d@mail.example>", i), "From": fmt.Sprintf("alerts%d@bank.example", i), "To": "ana@northwind.example", "Subject": "Your statement"}})
	}
	// Strangers: one Ana wrote to, one who wrote first.
	mail("Ana Ortiz <ana@northwind.example>", "Ivy Chen <ivy@chen.example>", "Trade show", "Twowaymark", nil)
	mail("Jordan Pike <jordan@pike.example>", "ana@northwind.example", "A quote, please", "Heldmark", nil)
	// Events with strangers alone: one Ana made is hers alone; one a stranger sent that she hasn't answered waits at her calendar.
	f.mu.Lock()
	at := now.Add(48 * time.Hour).Format(time.RFC3339)
	f.events = append(f.events, &fakeEvent{ID: "tour", Summary: "Kitchen tour", Start: at, End: at, Attendees: []string{"ivy@chen.example"}, Busy: true},
		&fakeEvent{ID: "pitch", Summary: "A pitch", Start: at, End: at, Organizer: "pitch@spam.example", Attendees: []string{"ana@northwind.example"}, Busy: true})
	f.eventLog = append(f.eventLog, "tour", "pitch")
	f.mu.Unlock()
	c.sync()
	if n := c.count(`SELECT count(*) FROM event x JOIN record r ON r.id = x.id WHERE x.subject = 'Kitchen tour' AND x.is_private = 1 AND x.who_id IS NULL AND r.owner_id = (SELECT id FROM _user WHERE email = ?)`, ana.Email); n != 1 {
		t.Error("the event Ana made with a stranger is not hers alone")
	}
	if n := c.count(`SELECT count(*) FROM event WHERE subject = 'A pitch'`) + c.count(`SELECT count(*) FROM endpoint WHERE address = 'pitch@spam.example'`); n != 0 {
		t.Error("a stranger's invitation Ana never answered was written")
	}

	if kept := c.count(`SELECT count(*) FROM item WHERE body = 'Keptmark 1'`); kept != 1 {
		t.Errorf("Dana's mail was kept %d times", kept)
	}
	for _, mark := range []string{"Internalmark%", "Noisemark%", "Nevermark%"} {
		if n := c.count(`SELECT count(*) FROM item WHERE body LIKE ?`, mark); n != 0 {
			t.Errorf("%d messages like %s were written", n, mark)
		}
	}
	for _, a := range []string{"alerts0@bank.example", "alerts3@bank.example", "noreply@acme.example", "payments-noreply@cloud.example", "drive-shares-dm-noreply@cloud.example", "applicant@gmail.com", "ana.ortiz@gmail.com", "someone@partsdepot.example", "x@never.example", "pat@solo.example", "bounce@list.example"} {
		if n := c.count(`SELECT count(*) FROM endpoint WHERE address = ?`, a); n != 0 {
			t.Errorf("%s was written, though nothing from it is kept", a)
		}
	}
	if n := c.count(`SELECT count(*) FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id JOIN item i ON i.conversation_id = c.id WHERE i.body = 'Keptmark 1' AND l.record_id = ?`, dana["id"]); n != 1 {
		t.Error("Dana's mail is not on her")
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.body IN ('Twowaymark', 'Heldmark') AND c.private_user_id = (SELECT id FROM _user WHERE email = ?)
		AND NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id)`, ana.Email); n != 2 {
		t.Errorf("%d of the strangers' two threads are Ana's alone and on nothing", n)
	}
	list := c.get(ana, "GET", "/api/unfiled", nil)
	items := list["items"].([]any)
	held := map[string]any{}
	for _, x := range items {
		held[x.(map[string]any)["address"].(string)] = x.(map[string]any)["held_until"]
	}
	if len(items) != 3 || held["ivy@chen.example"] != nil || held["jordan@pike.example"] == nil || items[0].(map[string]any)["kind"] != "event" {
		t.Errorf("Ana's From outside list: %v", list)
	}
	if theirs := c.get(ben, "GET", "/api/unfiled", nil)["items"].([]any); len(theirs) != 0 {
		t.Errorf("Ben is given Ana's list: %v", theirs)
	}

	// A fortnight on, the stranger who wrote first is gone for good, with their address; the one Ana wrote to stays.
	c.e.Now = func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'capture_upkeep'`, time.Now().UTC().Format(time.RFC3339))
	for more := true; more; {
		var err error
		if _, more, err = c.e.WorkFor(context.Background(), time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	c.e.Now = time.Now
	if n := c.count(`SELECT count(*) FROM item WHERE body = 'Heldmark'`) + c.count(`SELECT count(*) FROM endpoint WHERE address = 'jordan@pike.example'`); n != 0 {
		t.Error("what was held a fortnight is still there")
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body = 'Twowaymark'`); n != 1 {
		t.Error("the stranger Ana wrote to went with the held one")
	}

	// The company's agent makes Ivy a lead on Ana's asking: as Ana, in the audit trail, with where to see it.
	review, failed := c.call(ana, "review_list", nil)
	if failed || !strings.Contains(review, "Twowaymark") || !strings.Contains(review, "/unfiled") {
		t.Fatalf("review_list: %s", review)
	}
	var thread float64
	c.DB.QueryRow(`SELECT conversation_id FROM item WHERE body = 'Twowaymark'`).Scan(&thread)
	if status, _, _ := c.ask(ben, "POST", fmt.Sprintf("/api/unfiled/thread/%.0f", thread), map[string]any{"act": "not_sales"}); status != 404 || c.count(`SELECT count(*) FROM item WHERE body = 'Twowaymark'`) != 1 {
		t.Errorf("Ben acted on Ana's list: %d", status)
	}
	decided, failed := c.call(ana, "review_decide", map[string]any{"kind": "thread", "id": thread, "act": "lead", "reason": "Met at the trade show; asked about the induction line."})
	var lead struct {
		ID  int64  `json:"record_id"`
		URL string `json:"url"`
	}
	json.Unmarshal([]byte(decided), &lead)
	if failed || lead.ID == 0 || !strings.HasSuffix(lead.URL, fmt.Sprintf("/o/lead/%d", lead.ID)) {
		t.Fatalf("review_decide: %s", decided)
	}
	if n := c.count(`SELECT count(*) FROM conversation_link WHERE conversation_id = ? AND record_id = ?`, thread, lead.ID) + c.count(`SELECT count(*) FROM setup_audit WHERE area = 'capture' AND through IS NOT NULL AND detail LIKE '%trade show%'`); n != 2 {
		t.Error("the lead made is not on the thread, or not in the audit trail with its reason and its agent")
	}

	// Not sales, from Dana's timeline: gone for good, and a sync that reads everything again brings nothing back.
	var item int64
	c.DB.QueryRow(`SELECT id FROM item WHERE body = 'Keptmark 1'`).Scan(&item)
	if status, said, _ := c.ask(ben, "POST", fmt.Sprintf("/api/mail/%d/not-sales", item), map[string]any{}); status < 400 {
		t.Errorf("Ben took Ana's mail out: %d %s", status, said)
	}
	if gone, failed := c.call(ana, "not_sales", map[string]any{"item": item, "never": "address"}); failed || !strings.Contains(gone, `"url":"`+crmAt+"/o/") {
		t.Errorf("not sales says where: %s", gone)
	}
	f.mu.Lock()
	f.history = nil
	f.mu.Unlock()
	c.DB.Exec(`UPDATE mailbox SET mail_position = '' WHERE kind = 'personal'`)
	c.sync()
	if n := c.count(`SELECT count(*) FROM item WHERE body LIKE 'Keptmark%'`); n != 0 {
		t.Errorf("mail said to be not sales came back %d times", n)
	}
	if mine := c.get(ana, "GET", "/api/capture/mine", nil); fmt.Sprint(mine["never"]) != "[dana@acme.example pat@solo.example]" {
		t.Errorf("Ana's own never list after Not sales with its address: %v", mine["never"])
	}
}
