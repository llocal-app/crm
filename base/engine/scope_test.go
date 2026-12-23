package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/llocal-app/crm/base/i18n"
)

// Bo leads a chore to read it, makes and changes what is under way, and deletes nothing; only the boat Tern is Bo's.
func TestAnObjectsOwnScope(t *testing.T) {
	y := newYard(t)
	admin := func(scope Scope) Scope {
		return func(s *Select, rec string, act Act) string {
			if s.Viewer().Admin {
				return ""
			}
			return scope(s, rec, act)
		}
	}
	y.Scope("chore", admin(func(s *Select, rec string, act Act) string {
		doing := " AND x.state = 'Doing'"
		if act == ToRead {
			doing = ""
		} else if act == ToDelete {
			return "0"
		}
		return fmt.Sprintf("EXISTS (SELECT 1 FROM chore x WHERE x.id = %s.id AND x.lead = %d%s)", rec, s.Viewer().ID, doing)
	}))
	y.Scope("boat", admin(func(s *Select, rec string, act Act) string { return fmt.Sprint(rec, ".id = ", y.ids["Tern"]) }))
	y.Scope("follower", admin(func(s *Select, rec string, act Act) string { return fmt.Sprintf("%s.user_id = %d", rec, s.Viewer().ID) }))
	y.Scope("item", admin(func(s *Select, rec string, act Act) string { return "0" }))
	y.Scope("file", admin(func(s *Select, rec string, act Act) string {
		return fmt.Sprintf("%s.record_id = %d", rec, y.ids["Sand"])
	}))
	y.Before("chore", func(_ context.Context, _ *sql.Tx, ch *Change) error {
		if ch.Changed("boat") && ch.Values["boat"] == y.ids["Gull"] && !ch.Viewer.Admin {
			return Refusing(400, i18n.T("app.name", "Gull is sold"))
		}
		return nil
	})
	bo := y.readers[1]
	if err := y.Update(y.ctx, y.readers[0], "chore", y.ids["Sand"], map[string]any{"boat": y.ids["Gull"]}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := y.db.Exec(y.named(`INSERT INTO follower (record_id, user_id) VALUES (#Sand, 2), (#Sand, 3)`)); err != nil {
		t.Fatal(err)
	}
	for filters, want := range map[string]string{
		`[]`: "Hull Sand",
		`[{"field": "boat", "op": "=", "value": #Tern}]`:         "Hull",
		`[{"field": "boat", "op": "=", "value": #Gull}]`:         "",
		`[{"field": "boat", "op": "!=", "value": #Tern}]`:        "Sand",
		`[{"field": "boat", "op": "blank"}]`:                     "Sand",
		`[{"field": "boat.blank", "op": "=", "value": 1}]`:       "Sand",
		`[{"field": "under", "op": "not_blank"}]`:                "Sand",
		`[{"field": "chore:under", "op": "some", "value": []}]`:  "Hull",
		`[{"field": "followers.count", "op": "=", "value": 1}]`:  "Sand",
		`[{"field": "followers", "op": "includes", "value": 3}]`: "",
	} {
		y.finds(t, filters, "", "*", want)
	}
	page, err := y.List(y.ctx, bo, Query{Object: "chore", Fields: []string{"boat", "under"}, Sort: []string{"name"}})
	if err != nil || fmt.Sprint(page.Records) != fmt.Sprintf("[map[_may:map[change:true delete:false] boat:%d boat.name:Tern id:%d under:<nil> under.name:<nil>] map[_may:map[change:false delete:false] boat:<nil> boat.name:<nil> id:%d under:%d under.name:Hull]]",
		y.ids["Tern"], y.ids["Hull"], y.ids["Sand"], y.ids["Hull"]) {
		t.Errorf("Bo's chores: %v, %v", page.Records, err)
	}
	y.Approved("berth", func(*Work, Decision) error { return nil })
	if err := y.Write(y.ctx, y.readers[0], func(w *Work) error {
		return w.Ask("berth", y.ids["Sand"], 1, "", map[string][2]any{"boat": {"Tern", "Gull"}}, bo.ID)
	}); err != nil {
		t.Fatal(err)
	}
	if asked, err := y.Approvals(y.ctx, bo); err != nil || len(asked) != 1 || fmt.Sprint(asked[0].Changed["boat"]) != "[Tern <nil>]" {
		t.Errorf("Bo is asked, of a boat unseen: %+v, %v", asked, err)
	}
	if _, err := y.db.Exec(y.named(`INSERT INTO file (id, record_id, name, sha256, size, media_type, created_at, created_by) VALUES (1, #Hull, 'a', 'a', 1, 'text/plain', '2026-03-01T12:00:00Z', 2), (2, #Refit, 'b', 'b', 1, 'text/plain', '2026-03-01T12:00:00Z', 2);
		INSERT INTO conversation (id, kind, created_at) VALUES (91, 'note', '2026-03-01T12:00:00Z'), (92, 'note', '2026-03-01T12:00:00Z');
		INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) VALUES (91, #Hull, 'put', '2026-03-01T12:00:00Z'), (92, #Refit, 'put', '2026-03-01T12:00:00Z');
		INSERT INTO item (id, conversation_id, kind, body, occurred_at, created_at, created_by) VALUES (91, 91, 'note', 'Mine', '2026-03-01T12:00:00Z', '2026-03-01T12:00:00Z', 2), (92, 92, 'note', 'Once mine', '2026-03-01T12:00:00Z', '2026-03-01T12:00:00Z', 2)`)); err != nil {
		t.Fatal(err)
	}
	for _, item := range []int64{91, 92} {
		if err := y.DeleteActivity(y.ctx, y.readers[0], item); err != nil {
			t.Fatal(err)
		}
	}
	noFile, noItem := y.RemoveFile(y.ctx, bo, 99).Error(), y.RestoreActivity(y.ctx, bo, 99).Error()
	for _, x := range []struct {
		does   string
		do     func() error
		status int
		says   string
	}{
		{"reads another's", func() error { _, err := y.Get(y.ctx, bo, "chore", y.ids["Refit"], nil); return err }, 404, ""},
		{"reads nothing named", func() error { _, err := y.Get(y.ctx, bo, "chore", 0, nil); return err }, 404, ""},
		{"changes another's", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Refit"], map[string]any{"notes": "x"}, nil) }, 404, ""},
		{"changes their own", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Hull"], map[string]any{"notes": "x"}, nil) }, 0, ""},
		{"changes one that is over", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Sand"], map[string]any{"notes": "x"}, nil) }, 403, ""},
		{"moves one that is over", func() error { return y.Rank(y.ctx, bo, "chore", []int64{y.ids["Sand"]}, Beside{After: y.ids["Hull"]}) }, 403, ""},
		{"deletes their own", func() error { return y.Delete(y.ctx, bo, "chore", y.ids["Hull"]) }, 403, ""},
		{"makes one", func() error {
			_, err := y.Create(y.ctx, bo, "chore", map[string]any{"name": "Oil", "lead": 2, "state": "Doing"})
			return err
		}, 0, ""},
		{"makes one out of reach", func() error {
			_, err := y.Create(y.ctx, bo, "chore", map[string]any{"name": "Oil", "lead": 1, "state": "Doing"})
			return err
		}, 403, ""},
		{"points at a boat unseen", func() error {
			return y.Update(y.ctx, bo, "chore", y.ids["Hull"], map[string]any{"boat": y.ids["Gull"]}, nil)
		}, 400, "Boat: there's no such boat, or it isn't yours to see."},
		{"makes one with a boat unseen", func() error {
			_, err := y.Create(y.ctx, bo, "chore", map[string]any{"name": "Oil", "lead": 2, "state": "Doing", "boat": y.ids["Gull"]})
			return err
		}, 400, "Boat: there's no such boat, or it isn't yours to see."},
		{"removes a file they may not", func() error { return y.RemoveFile(y.ctx, bo, 1) }, 403, ""},
		{"removes a file unseen", func() error { return y.RemoveFile(y.ctx, bo, 2) }, 404, noFile},
		{"puts back a note where they write none", func() error { return y.RestoreActivity(y.ctx, bo, 91) }, 403, ""},
		{"puts back a note of theirs, unseen", func() error { return y.RestoreActivity(y.ctx, bo, 92) }, 404, noItem},
		{"writes a note", func() error {
			_, err := y.WriteNote(y.ctx, bo, Note{Records: []int64{y.ids["Hull"]}, Body: "x"})
			return err
		}, 403, ""},
	} {
		var refused *Error
		if err := x.do(); err == nil && x.status != 0 || err != nil && (!errors.As(err, &refused) || refused.Status != x.status || x.says != "" && err.Error() != x.says) {
			t.Errorf("Bo %s: %v; want %d %s", x.does, err, x.status, x.says)
		}
	}
	if binned, err := y.BinnedActivities(y.ctx, bo); err != nil || len(binned) != 1 || binned[0]["said"] != "Mine" {
		t.Errorf("Bo's notes in the bin: %v, %v", binned, err)
	}
	for name, want := range map[string]bool{"Sand": true, "Hull": false} {
		if may, err := y.addsFiles(y.ctx, y.db, bo, y.ids[name]); may != want || err != nil {
			t.Errorf("Bo mails a file to %s: %v, %v", name, may, err)
		}
	}
	y.ByMail("followed")
	y.People = func(context.Context, int64) (*Viewer, error) { return bo, nil }
	for name, letters := range map[string]int{"Hull": 1, "Refit": 0} {
		sent := 0
		if err := y.Write(y.ctx, y.readers[0], func(w *Work) error {
			if err := w.Notify(2, "followed", y.ids[name], ""); err != nil {
				return err
			}
			return w.Tx.QueryRow(`SELECT count(*) FROM outbox WHERE subject LIKE '%' || ?`, name).Scan(&sent)
		}); err != nil || sent != letters {
			t.Errorf("%d letters to Bo about %s, %v; want %d", sent, name, err, letters)
		}
	}
	if n, err := y.Totals(y.ctx, bo, Query{Object: "chore"}, nil, ""); err != nil || n.Count != 3 {
		t.Errorf("Bo counts %v, %v", n, err)
	}
	// What an agent calls itself doesn't make it the app's own work.
	y.Untold("import")
	for rings, by := range []*Viewer{{ID: 1, Admin: true, Through: "import", Doing: "import"}, {ID: 1, Admin: true, Through: "import"}} {
		var told int
		id, err := y.Create(y.ctx, by, "chore", map[string]any{"name": "Oil", "lead": 2, "owner_id": 2})
		if y.db.QueryRow(`SELECT count(*) FROM notification WHERE kind = 'assigned' AND record_id = ?`, id).Scan(&told); told != rings || err != nil {
			t.Errorf("%d notices from %+v, %v; want %d", told, by, err, rings)
		}
	}
}
