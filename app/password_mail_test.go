package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

// A mailbox opened with its address and a password: Gmail with one, and any other provider's. Its
// mail lands on records, answers find their thread, a file opens through the CRM for its person
// alone, moving to Google's own road doubles nothing, and no copy of the data holds the password.
func TestAMailboxByItsPassword(t *testing.T) {
	ada, ben := signed{ID: "7d1e0b42", Name: "Ada Pine", Email: "ada@pine.example", Owner: true}, signed{ID: "91f3c2aa", Name: "Ben Moss", Email: "ben@moss.example"}
	const password = "correct horse battery"
	for _, gmail := range []bool{false, true} {
		t.Run(map[bool]string{false: "any", true: "gmail"}[gmail], func(t *testing.T) {
			address, imap, smtp := "ada@pine.example", "imap.pine.example", "smtp.pine.example"
			if gmail {
				address, imap, smtp = "ada.pine@gmail.com", "imap.gmail.com", "smtp.gmail.com"
			}
			c := start(t)
			c.roster(ada, ben)
			host, err := mailtest.New(t.TempDir(), address, password, gmail)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Close)
			c.e.Hosts = host.Stands(imap, smtp)
			carol := c.get(ada, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Reed", "company": "Reed Shelves", "email": "carol@shop.example"}})["id"]
			arrive := func(id, more, text string) {
				host.Arrive(fmt.Sprintf("From: Carol Reed <carol@shop.example>\nTo: %s\nSubject: Shelves\nMessage-ID: <%s@shop.example>\n%sMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\n%s\n--b\nContent-Type: text/html; name=plan.html\nContent-Disposition: attachment; filename=plan.html\n\n<script>1</script>\n--b--\n", address, id, more, text), time.Now())
			}
			form := map[string]any{"address": address, "mailbox": "personal", "password": password, "imap": imap, "smtp": smtp}
			arrive("before", "", "From before")

			if status, _, field := c.ask(ada, "POST", "/api/connections/password", map[string]any{"address": "carol@shop.example", "mailbox": "personal", "password": password, "imap": imap, "smtp": smtp}); status != 400 || field != "address" {
				t.Errorf("a lead's address was taken: %d %s", status, field)
			}
			if c.get(ada, "GET", "/api/connections", nil)["passwords"] != true {
				t.Error("nobody is told that a mailbox may be connected by password")
			}
			c.get(ada, "POST", "/api/connections/password", form)
			if status, _, field := c.ask(ben, "POST", "/api/connections/password", form); status != 400 || field != "address" {
				t.Errorf("a colleague's address was taken: %d %s", status, field)
			}
			c.sync()
			kept := func(text string) int { return c.count(`SELECT count(*) FROM item WHERE body = ?`, text) }
			thread := func(text string) int {
				return c.count(`SELECT coalesce(max(conversation_id), 0) FROM item WHERE body = ?`, text)
			}
			if kept("From before") != 1 || c.count(`SELECT count(*) FROM job WHERE kind = 'sync_calendar'`) != 0 {
				t.Errorf("read back %d times, or a calendar was looked for", kept("From before"))
			}

			c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "subject": "Oak", "body": "Six shelves"})
			c.sync()
			c.sync()
			letters := host.Letters()
			if len(letters) != 1 || letters[0].To[0] != "carol@shop.example" || kept("Six shelves") != 1 {
				t.Fatalf("a mail written here: %+v, kept %d times", letters, kept("Six shelves"))
			}
			arrive("answer", "In-Reply-To: "+letters[0].Header("Message-Id")+"\n", "Seven please")
			c.sync()
			if kept("Seven please") != 1 || thread("Seven please") != thread("Six shelves") {
				t.Errorf("her answer is kept %d times, in thread %d and not %d", kept("Seven please"), thread("Seven please"), thread("Six shelves"))
			}

			item := c.count(`SELECT id FROM item WHERE body = 'Seven please'`)
			at := fmt.Sprintf("/api/mail/%d/files/0", item)
			if got := c.upload(ada, "GET", at, nil); got.Code != 200 || !strings.Contains(got.Body.String(), "<script>") || got.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(got.Header().Get("Content-Disposition"), "attachment") {
				t.Errorf("its file: %d %v %q", got.Code, got.Header(), got.Body)
			}
			if got := c.upload(ben, "GET", at, nil); got.Code != 404 {
				t.Errorf("a colleague opened it: %d", got.Code)
			}
			if shown := c.raw(ada, "/api/connections"); strings.Contains(shown, password) || c.count(`SELECT count(*) FROM connection WHERE instr(token, CAST(? AS BLOB)) > 0`, password) != 0 {
				t.Error("the password is shown, or kept in the clear")
			}
			if !gmail {
				return
			}
			f := newFake(t, "google", address)
			for id, text := range map[string]string{"before": "From before", "answer": "Seven please"} {
				f.add(&fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Text: text, Headers: map[string]string{"Message-ID": "<" + id + "@shop.example>", "From": "carol@shop.example", "To": address, "Subject": "Shelves"}})
			}
			c.e.Hosts = f.hosts()
			c.get(ada, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
			c.connect(ada, "google", "personal", nil)
			c.sync()
			if kept("From before") != 1 || kept("Seven please") != 1 || c.count(`SELECT count(*) FROM mailbox WHERE is_active = 1`) != 1 || c.count(`SELECT count(*) FROM connection WHERE token IS NOT NULL`) != 1 {
				t.Errorf("by Google's own road: %d and %d kept", kept("From before"), kept("Seven please"))
			}
		})
	}
}
