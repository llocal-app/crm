package app

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

// Anyone here may type an address and name the server it is at, their own machine included. What
// they say of themselves shuts nobody else's mail out, and what that server says holds nothing up.
func TestAMailboxAtAServerOfOnesOwn(t *testing.T) {
	ada, cy, ben := signed{ID: "7d1e0b42", Name: "Ada Pine", Email: "ada@pine.example", Owner: true}, signed{ID: "91f3c2ab", Name: "Cy Low", Email: "cy@pine.example", Roles: []string{"sales"}},
		signed{ID: "91f3c2aa", Name: "Ben Moss", Email: "ben@pine.example", Roles: []string{"viewer"}}
	c := start(t)
	c.roster(ada, cy, ben)
	host, err := mailtest.New(t.TempDir(), "any", "practice only", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	c.e.Hosts = host.Stands("imap.pine.example", "smtp.pine.example")
	connect := func(who signed, address string) (int, string) {
		status, said, _ := c.ask(who, "POST", "/api/connections/password", map[string]any{"address": address, "user": "any", "mailbox": "personal", "password": "practice only", "imap": "imap.pine.example", "smtp": "smtp.pine.example"})
		return status, said
	}
	arrive := func(id, from string, at time.Time) {
		host.Arrive(fmt.Sprintf("From: %s\nTo: cy@pine.example\nSubject: Shelves\nMessage-ID: <%s@shop.example>\n\n%s\n", from, id, id), at)
	}
	kept := func(id string) int { return c.count(`SELECT count(*) FROM item WHERE body = ?`, id) }

	// A customer's domain is not the company's because somebody says they write from it.
	c.get(ada, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Big", "company": "Big", "email": "dana@bigcustomer.example"}})
	if status, said := connect(ben, "anything@bigcustomer.example"); status != 200 {
		t.Fatalf("Ben's own: %d %s", status, said)
	}
	c.ask(ben, "DELETE", fmt.Sprintf("/api/connections/%d", c.count(`SELECT max(id) FROM connection`)), nil)
	if status, said := connect(cy, "cy@pine.example"); status != 200 {
		t.Fatalf("Cy's own: %d %s", status, said)
	}
	box := c.count(`SELECT id FROM mailbox WHERE address = 'cy@pine.example'`)
	arrive("order", "dana@bigcustomer.example", time.Now())
	c.sync()
	if kept("order") != 1 {
		t.Error("a customer's order is not kept, since a colleague said their domain is his")
	}

	// A week that couldn't be read is read again once its time comes, and one with always another page is not read for ever.
	now := time.Now()
	c.e.Now = func() time.Time { return now }
	arrive("missed", "dana@bigcustomer.example", now.AddDate(0, 0, -20))
	failed := func() int {
		return c.count(`SELECT count(*) FROM sync_failure WHERE mailbox_id = ?`, box)
	}
	look := func(after time.Duration) {
		t.Helper()
		now = now.Add(after)
		if _, _, err := c.e.WorkFor(context.Background(), 3*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	c.DB.Exec(`INSERT INTO sync_failure (connection_id, mailbox_id, stream, slice_from, slice_to, error, failed_at, retry_at) SELECT connection_id, id, 'mail', ?, ?, 'x', ?3, ?3 FROM mailbox WHERE id = ?4`,
		now.AddDate(0, 0, -21).UTC().Format(time.RFC3339), now.AddDate(0, 0, -14).UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339), box)
	if failed() != 1 {
		t.Fatal("no week is waiting")
	}
	look(4 * time.Minute)
	if failed() != 0 || kept("missed") != 1 {
		t.Errorf("a week that failed: %d still wait, and its mail is kept %d times", failed(), kept("missed"))
	}

	pages := 0
	host.Custom = func(w io.Writer, tag, verb, _ string) bool {
		if verb != "UIDSEARCH" {
			return false
		}
		fmt.Fprint(w, "* SEARCH")
		for i := range 21 {
			fmt.Fprintf(w, " %d", 4_000_000_000-pages*20-i)
		}
		pages++
		fmt.Fprintf(w, "\r\n%s OK done\r\n", tag)
		return true
	}
	c.DB.Exec(`INSERT INTO sync_failure (connection_id, mailbox_id, stream, slice_from, slice_to, error, failed_at, retry_at) SELECT connection_id, id, 'mail', ?, ?, 'x', ?3, ?3 FROM mailbox WHERE id = ?4`,
		now.AddDate(0, 0, -21).UTC().Format(time.RFC3339), now.AddDate(0, 0, -14).UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339), box)
	look(4 * time.Minute)
	if tries := c.count(`SELECT max(tries) FROM sync_failure WHERE mailbox_id = ?`, box); tries != 2 || pages > 1100 {
		t.Errorf("a week with always another page was read to page %d, and has been tried %d times", pages, tries)
	}

	// A line with nothing on it is nothing, and no job is stuck on it.
	host.Custom = func(w io.Writer, tag, verb, _ string) bool {
		if verb != "UIDSEARCH" {
			return false
		}
		fmt.Fprintf(w, "* \r\n%s OK done\r\n", tag)
		return true
	}
	arrive("late", "dana@bigcustomer.example", now)
	look(4 * time.Minute)
	if stuck := c.count(`SELECT count(*) FROM job WHERE error <> '' OR tries > 0`); stuck != 0 {
		t.Errorf("%d jobs failed on a bare line", stuck)
	}

	// Once Cy is no longer among this CRM's people, nothing opens their mailbox.
	c.roster(ada, ben)
	if left := c.count(`SELECT count(*) FROM connection WHERE token IS NOT NULL OR state <> 'disconnected'`); left != 0 {
		t.Errorf("Cy left, and %d mailboxes can still be opened", left)
	}
}
