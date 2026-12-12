package app

import (
	"fmt"
	"strings"
	"testing"
)

// Someone with a login who reads the network tab, as a Viewer and as a rep in another team,
// goes after a private deal's notes: through its account's timeline, search, the bell, a
// mention, the follower list, a file's address guessed from its hash, a tag filter and the
// tools, and changing, deleting and restoring them, before and after they are in the bin.
// Nothing they are given carries a word of it.
func TestNobodyReadsAPrivateDealsNotesAnotherWay(t *testing.T) {
	c := start(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	rival := signed{ID: "r1v", Name: "Rae Voss", Email: "rae@northwind.example", Groups: []string{"East"}, Roles: []string{"sales"}}
	c.roster(ana, rep, vic, rival)
	number := func(who signed) (n float64) {
		c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, who.ID).Scan(&n)
		return
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Privmark deal", "close_date": "2027-01-31", "account_id": acme["id"]}})
	on := func(rest string) string { return fmt.Sprintf("/api/records/opportunity/%.0f%s", deal["id"], rest) }
	note := c.get(rep, "POST", on("/activities"), map[string]any{"kind": "note", "body": "privmark note", "subject": "privmark subject", "mentions": []any{number(ana)}})
	noted := fmt.Sprintf("/api/activities/%.0f", note["id"])
	c.get(rep, "POST", on("/activities"), map[string]any{"kind": "call", "who": []any{dana["id"]}, "body": "privmark call"})
	c.get(rep, "POST", on("/tags"), map[string]any{"name": "privmark"})
	c.get(ana, "POST", on("/follow"), nil)
	file := c.upload(rep, "POST", on("/files?name=privmark.txt"), []byte("privmark bytes"))
	var fileID float64
	var sha string
	fmt.Sscanf(file.Body.String()[strings.Index(file.Body.String(), `"id":`)+5:], "%f", &fileID)
	c.DB.QueryRow(`SELECT sha256 FROM file WHERE id = ?`, fileID).Scan(&sha)
	c.get(rep, "PATCH", on(""), map[string]any{"values": map[string]any{"stage_id": "Qualification"}})
	c.DB.Exec(`INSERT INTO notification (user_id, kind, record_id, actor_id) VALUES (?, 'mentioned', ?, 1), (?, 'followed', ?, 1)`, number(vic), deal["id"], number(rival), deal["id"])

	acmePath := fmt.Sprintf("/api/records/account/%.0f", acme["id"])
	danaPath := fmt.Sprintf("/api/records/contact/%.0f", dana["id"])
	for _, who := range []signed{vic, rival} {
		for _, path := range []string{acmePath + "/timeline", acmePath + "/timeline?kind=note,call", danaPath + "/timeline", "/api/search?q=privmark", "/api/search?q=privmark&object=opportunity",
			"/api/notifications", "/api/notifications/count", "/api/records/opportunity?tag=privmark", "/api/records/opportunity?q=privmark", acmePath + "/related",
			"/api/tags?q=", "/api/tasks?view=today&whose=team", "/api/calendar?view=month&whose=team"} {
			status, said, _ := c.ask(who, "GET", path, nil)
			if strings.Contains(strings.ToLower(said), "privmark note") || strings.Contains(said, "privmark call") || strings.Contains(said, "privmark subject") ||
				strings.Contains(said, "privmark.txt") || strings.Contains(said, "Privmark deal") || status >= 500 {
				t.Errorf("%s, GET %s (%d): %.300s", who.Name, path, status, said)
			}
		}
		for _, path := range []string{on("/timeline"), on("/followers"), on("/files"), on("/tags"), fmt.Sprintf("/api/files/%.0f", fileID), "/api/files/" + sha,
			"/files/crm/" + sha[:2] + "/" + sha, "/api/files/" + sha[:2] + "/" + sha} {
			if status, said, _ := c.ask(who, "GET", path, nil); status != 404 || strings.Contains(strings.ToLower(said), "privmark") {
				t.Errorf("%s, GET %s: %d %s", who.Name, path, status, said)
			}
		}
		for _, w := range []struct{ method, path string }{{"POST", on("/activities")}, {"POST", on("/follow")}, {"POST", on("/tags")}, {"DELETE", on("/tags/privmark")},
			{"POST", on("/files?name=x")}, {"DELETE", fmt.Sprintf("/api/files/%.0f", fileID)}, {"POST", on("/history/1/undo")}} {
			if status, said, _ := c.ask(who, w.method, w.path, map[string]any{"kind": "note", "body": "x", "name": "x"}); status != 404 || strings.Contains(strings.ToLower(said), "privmark") {
				t.Errorf("%s, %s %s: %d %s", who.Name, w.method, w.path, status, said)
			}
		}
		if status, said, _ := c.ask(rep, "POST", on("/activities"), map[string]any{"kind": "note", "body": "x", "mentions": []any{number(who)}}); status != 400 || !strings.Contains(said, "can't see this record") {
			t.Errorf("Bo mentioning %s on his deal: %d %s", who.Name, status, said)
		}
		for tool, arguments := range map[string]map[string]any{
			"timeline":     {"object": "account", "id": acme["id"]},
			"log_activity": {"object": "opportunity", "id": deal["id"], "kind": "note", "body": "x"},
		} {
			text, _ := c.call(who, tool, arguments)
			if strings.Contains(strings.ToLower(text), "privmark") {
				t.Errorf("%s's agent, through %s: %s", who.Name, tool, text)
			}
		}
		if text, failed := c.call(who, "timeline", map[string]any{"object": "opportunity", "id": deal["id"]}); !failed || strings.Contains(strings.ToLower(text), "privmark") {
			t.Errorf("%s's agent reads the deal's timeline: %s", who.Name, text)
		}
	}
	// The note itself: nobody else changes, deletes or restores it, and its words are in nobody's bin but Bo's and an Admin's.
	untouched := func(stage string) {
		for _, who := range []signed{vic, rival} {
			for _, w := range []struct{ method, path string }{{"PATCH", noted}, {"DELETE", noted}, {"POST", noted + "/restore"}} {
				if status, said, _ := c.ask(who, w.method, w.path, map[string]any{"body": "x"}); status != 404 || strings.Contains(strings.ToLower(said), "privmark") {
					t.Errorf("%s, %s, %s %s: %d %s", stage, who.Name, w.method, w.path, status, said)
				}
			}
			if status, said, _ := c.ask(who, "GET", "/api/activities/bin", nil); status != 200 || strings.Contains(strings.ToLower(said), "privmark") {
				t.Errorf("%s, %s's bin of notes: %d %.300s", stage, who.Name, status, said)
			}
			for tool, arguments := range map[string]map[string]any{
				"change_activity": {"id": note["id"], "body": "x"}, "delete_activity": {"id": note["id"]}, "list_activity_bin": {}, "restore_activity": {"id": note["id"]},
			} {
				if text, _ := c.call(who, tool, arguments); strings.Contains(strings.ToLower(text), "privmark") {
					t.Errorf("%s, %s's agent, through %s: %s", stage, who.Name, tool, text)
				}
			}
		}
	}
	untouched("on the deal")
	if status, said, _ := c.ask(rep, "DELETE", noted, nil); status != 204 {
		t.Fatalf("Bo deletes his note: %d %s", status, said)
	}
	untouched("in the bin")
	if status, said, _ := c.ask(rep, "GET", "/api/activities/bin", nil); status != 200 || !strings.Contains(said, "privmark") {
		t.Errorf("Bo's own bin: %d %s", status, said)
	}
	if status, said, _ := c.ask(rep, "POST", noted+"/restore", nil); status != 204 {
		t.Fatalf("Bo restores his note: %d %s", status, said)
	}
	if line := c.get(ana, "GET", acmePath+"/timeline", nil)["past"].([]any); len(line) != 2 {
		t.Errorf("Ana, who may read the deal, reads %d of its activities on the account", len(line))
	}
}
