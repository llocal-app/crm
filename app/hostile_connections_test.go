package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Mail and calendar driven by someone out to break them: the sign-in's return address replayed,
// finished by another person, sent somewhere else or kept waiting; a client file that is not
// one; a provider answering too much, nonsense, or an address of someone else's; and a
// colleague reaching for another's private thread or a mailbox they did not connect.

func (c *crm) started(who signed, kind, mailbox string) string {
	c.t.Helper()
	u, _ := url.Parse(c.get(who, "POST", "/api/connections/"+kind+"/start", map[string]any{"mailbox": mailbox})["url"].(string))
	return u.Query().Get("state")
}

func TestTheReturnAddressCantBeTurned(t *testing.T) {
	c, f := google(t)
	connected := c.count(`SELECT count(*) FROM connection`)
	// Replayed: a state is good once.
	state := c.started(ana, "google", "personal")
	c.finish(ana, state, "good-code")
	if to := c.finish(ana, state, "good-code"); !strings.Contains(to, "refused=") {
		t.Errorf("a state used twice went to %s", to)
	}
	// Another person brings Ana's state: refused, and Ana's sign-in still finishes.
	state = c.started(ana, "google", "personal")
	if to := c.finish(ben, state, "good-code"); !strings.Contains(to, "refused=") || !strings.Contains(c.refused(ben, to), "Someone else") {
		t.Errorf("Ben finishing Ana's sign-in went to %s", to)
	}
	if to := c.finish(ana, state, "good-code"); strings.Contains(to, "refused=") {
		t.Errorf("Ana's own sign-in after Ben's try: %s", to)
	}
	if n := c.count(`SELECT count(*) FROM mailbox WHERE user_id = (SELECT id FROM _user WHERE email = ?)`, ben.Email); n != 0 {
		t.Error("Ben's try connected a mailbox")
	}
	// Somewhere else: the return goes only to the CRM's own page, whatever it is asked.
	state = c.started(ana, "google", "personal")
	r := httptest.NewRequest("GET", "/api/connect/return?"+url.Values{"state": {state}, "code": {"good-code"}, "next": {"https://evil.example/"}, "redirect_uri": {"//evil.example"}}.Encode(), nil)
	c.sign(r, ana)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if to := w.Header().Get("Location"); !strings.HasPrefix(to, "/connections?") {
		t.Errorf("the return went to %s", to)
	}
	// Too slow, refused at Google, made up, or with a code Google won't take.
	state = c.started(ana, "google", "personal")
	c.DB.Exec(`UPDATE connect_state SET created_at = ? WHERE used_at IS NULL`, time.Now().Add(-11*time.Minute).UTC().Format(time.RFC3339))
	if to := c.finish(ana, state, "good-code"); !strings.Contains(c.refused(ana, to), "ten minutes") {
		t.Errorf("a sign-in of eleven minutes went to %s", to)
	}
	state = c.started(ana, "google", "personal")
	if to := c.finish(ana, state, ""); !strings.Contains(to, "refused=") {
		t.Errorf("a refusal at Google went to %s", to)
	}
	for _, s := range []string{"", "made-up", strings.Repeat("x", 5000)} {
		if to := c.finish(ana, s, "good-code"); !strings.Contains(to, "refused=") {
			t.Errorf("state %.20q went to %s", s, to)
		}
	}
	state = c.started(ana, "google", "personal")
	if to := c.finish(ana, state, "stolen-code"); !strings.Contains(to, "refused") {
		t.Errorf("a code Google refuses went to %s", to)
	}
	// Signed out, nothing is finished.
	if status, _, _ := c.ask(signed{}, "GET", "/api/connect/return?state=x&code=good-code", nil); status != 303 && status != 401 {
		t.Errorf("signed out: %d", status)
	}
	if n := c.count(`SELECT count(*) FROM connection`); n != connected {
		t.Errorf("%d connections were made by the tries", n-connected)
	}
	// Only an Admin connects a support mailbox or tests the app.
	for _, mailbox := range []string{"support", "test"} {
		if status, _, _ := c.ask(ben, "POST", "/api/connections/google/start", map[string]any{"mailbox": mailbox}); status != 403 {
			t.Errorf("Ben starting a %s connection: %d", mailbox, status)
		}
	}
	_ = f
}

func TestAClientFileThatIsNotOne(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	for name, file := range map[string]string{
		"empty": "", "not JSON": "client_secret=abc", "an installed app's": `{"installed":{"client_id":"1-a.apps.googleusercontent.com","client_secret":"s"}}`,
		"a service account": `{"type":"service_account","private_key":"-----BEGIN PRIVATE KEY-----","client_email":"x@y.iam.gserviceaccount.com"}`,
		"no secret":         `{"web":{"client_id":"1-a.apps.googleusercontent.com","redirect_uris":["https://crm.example.llocal.app/api/connect/return"]}}`,
		"another's return":  `{"web":{"client_id":"1-a.apps.googleusercontent.com","client_secret":"s","redirect_uris":["https://evil.example/cb"]}}`,
		"not Google's":      `{"web":{"client_id":"1-a.example.com","client_secret":"s","redirect_uris":["https://crm.example.llocal.app/api/connect/return"]}}`,
		"huge":              `{"web":{"client_id":"` + strings.Repeat("a", 70<<10) + `"}}`,
	} {
		if status, said, fields := c.ask(ana, "PUT", "/api/setup/connections/google", map[string]any{"client_file": file}); status != 400 || fields != "client_file" {
			t.Errorf("a client file that is %s: %d %s", name, status, said)
		}
	}
	if status, _, _ := c.ask(ben, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient}); status != 403 {
		t.Errorf("Ben setting up the company's app: %d", status)
	}
	for _, bad := range []map[string]any{{"tenant": "common", "client_id": "8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"}, {"tenant": "72f988bf-86f1-41af-91ab-2d7cd011db47", "client_id": "x"}} {
		if status, _, _ := c.ask(ana, "PUT", "/api/setup/connections/microsoft", bad); status != 400 {
			t.Errorf("a Microsoft app %v: %d", bad, status)
		}
	}
	if n := c.count(`SELECT count(*) FROM integration WHERE kind IN ('google', 'microsoft')`); n != 0 {
		t.Errorf("%d apps were kept", n)
	}
}

// A provider that answers far too much, nonsense, or with a link to another host gets a
// sentence on the mailbox, and the CRM goes on.
func TestAProviderIsHostileToo(t *testing.T) {
	for _, how := range []string{"huge", "malformed"} {
		t.Run(how, func(t *testing.T) {
			c, f := google(t)
			c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
			f.add(&fakeMessage{Date: time.Now().Add(-time.Hour), Headers: map[string]string{"Message-ID": "<h@acme.example>", "From": "dana@acme.example"}, Text: "x"})
			f.mu.Lock()
			f.history, f.hostile = nil, how
			f.mu.Unlock()
			c.DB.Exec(`UPDATE mailbox SET mail_position = '' WHERE kind = 'personal'`)
			c.sync()
			if n := c.count(`SELECT count(*) FROM sync_failure WHERE error <> ''`); n == 0 {
				t.Errorf("a %s answer left no failed slice", how)
			}
			if status, _, _ := c.ask(ana, "GET", "/api/connections", nil); status != 200 {
				t.Error("Connections fails after a hostile answer")
			}
		})
	}
	c := start(t)
	c.roster(ana)
	f := newFake(t, "microsoft", "ana@northwind.example")
	c.e.Hosts = f.hosts()
	c.get(ana, "PUT", "/api/setup/connections/microsoft", map[string]any{"tenant": "72f988bf-86f1-41af-91ab-2d7cd011db47", "client_id": "8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"})
	f.upload(c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[1].(map[string]any)["certificate"].(string))
	f.mu.Lock()
	f.hostile = "elsewhere"
	f.mu.Unlock()
	c.connect(ana, "microsoft", "personal", nil)
	c.sync()
	f.mu.Lock()
	calls := f.calls
	f.mu.Unlock()
	c.sync()
	if errs := c.text(`SELECT error FROM mailbox`); !strings.Contains(errs, "not its own") {
		t.Errorf("a delta link to another host: %q", errs)
	}
	_ = calls
}

// A colleague never reads another's private thread, nor anything of a mailbox they did not
// connect: not its connection, its failed slices, its whole messages or its privacy.
func TestAnotherPersonsMailStaysTheirs(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	f.add(&fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Headers: map[string]string{"Message-ID": "<p1@acme.example>", "From": "dana@acme.example", "To": "ana@northwind.example",
		"Subject": "Personal"}, Text: "Privatemark: my salary is 90k."})
	c.sync()
	var item int64
	if err := c.DB.QueryRow(`SELECT id FROM item WHERE body LIKE 'Privatemark%'`).Scan(&item); err != nil {
		t.Fatal(err)
	}
	timeline := fmt.Sprintf("/api/records/contact/%.0f/timeline", dana["id"])
	if strings.Contains(c.raw(ben, timeline), "Privatemark") {
		t.Error("Ben reads Ana's mail before the company shares personal mail")
	}
	c.ask(ana, "PUT", "/api/setup/mail", map[string]any{"mail_days": 90, "sequence_daily_limit": 100, "personal_mail": "shared"})
	c.DB.Exec(`UPDATE conversation SET private_user_id = NULL`)
	if !strings.Contains(c.raw(ben, timeline), "Privatemark") {
		t.Fatal("with personal mail shared, Ben doesn't read the thread on Dana: the test proves nothing")
	}
	if status, _, _ := c.ask(ben, "POST", fmt.Sprintf("/api/mail/%d/private", item), map[string]any{"private": true}); status != 404 {
		t.Errorf("Ben making Ana's thread private: %d", status)
	}
	if status, _, _ := c.ask(ana, "POST", fmt.Sprintf("/api/mail/%d/private", item), map[string]any{"private": true}); status != 204 {
		t.Errorf("Ana making her thread private: %d", status)
	}
	if strings.Contains(c.raw(ben, timeline), "Privatemark") {
		t.Error("Ben reads Ana's private thread")
	}
	if status, _, _ := c.ask(ben, "POST", fmt.Sprintf("/api/mail/%d/private", item), map[string]any{"private": false}); status != 404 {
		t.Errorf("Ben making Ana's private thread public: %d", status)
	}
	if status, said, _ := c.ask(ben, "POST", fmt.Sprintf("/api/mail/%d/save", item), map[string]any{"record_id": dana["id"]}); status != 404 || strings.Contains(said, "salary") {
		t.Errorf("Ben saving Ana's message: %d %s", status, said)
	}
	if status, said, _ := c.ask(ben, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "x", "body": "x", "reply_to": item}); status != 400 && status != 409 || strings.Contains(said, "salary") {
		t.Errorf("Ben answering Ana's private message: %d %s", status, said)
	}
	conns := c.get(ben, "GET", "/api/connections", nil)
	if len(conns["connections"].([]any)) != 0 || conns["apps"] != nil {
		t.Errorf("Ben sees connections: %v", conns)
	}
	var id int64
	c.DB.QueryRow(`SELECT id FROM connection WHERE state = 'connected'`).Scan(&id)
	c.DB.Exec(`INSERT INTO sync_failure (connection_id, stream, slice_from, slice_to, error) VALUES (?, 'mail', 'a', 'b', 'x')`, id)
	for _, try := range []struct{ method, path string }{{"DELETE", fmt.Sprintf("/api/connections/%d", id)}, {"POST", "/api/connections/failures/1/retry"}} {
		if status, _, _ := c.ask(ben, try.method, try.path, nil); status != 404 {
			t.Errorf("Ben's %s %s: %d", try.method, try.path, status)
		}
	}
	if n := c.count(`SELECT count(*) FROM connection WHERE state = 'connected'`); n != 1 {
		t.Error("Ben's tries disconnected Ana")
	}
	// Ana keeps the whole message on the record, from her own mailbox.
	if file := c.get(ana, "POST", fmt.Sprintf("/api/mail/%d/save", item), map[string]any{"record_id": dana["id"]}); !strings.HasSuffix(file["name"].(string), ".eml") {
		t.Errorf("saved to the record: %v", file)
	}
}
