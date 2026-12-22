package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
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
	for _, x := range []struct {
		does   string
		do     func() error
		status int
	}{
		{"reads another's", func() error { _, err := y.Get(y.ctx, bo, "chore", y.ids["Refit"], nil); return err }, 404},
		{"changes another's", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Refit"], map[string]any{"notes": "x"}, nil) }, 404},
		{"changes their own", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Hull"], map[string]any{"notes": "x"}, nil) }, 0},
		{"changes one that is over", func() error { return y.Update(y.ctx, bo, "chore", y.ids["Sand"], map[string]any{"notes": "x"}, nil) }, 403},
		{"moves one that is over", func() error { return y.Rank(y.ctx, bo, "chore", []int64{y.ids["Sand"]}, Beside{After: y.ids["Hull"]}) }, 403},
		{"deletes their own", func() error { return y.Delete(y.ctx, bo, "chore", y.ids["Hull"]) }, 403},
		{"makes one", func() error {
			_, err := y.Create(y.ctx, bo, "chore", map[string]any{"name": "Oil", "lead": 2, "state": "Doing"})
			return err
		}, 0},
		{"makes one out of reach", func() error {
			_, err := y.Create(y.ctx, bo, "chore", map[string]any{"name": "Oil", "lead": 1, "state": "Doing"})
			return err
		}, 403},
		{"points at a boat unseen", func() error {
			return y.Update(y.ctx, bo, "chore", y.ids["Hull"], map[string]any{"boat": y.ids["Gull"]}, nil)
		}, 400},
		{"writes a note", func() error {
			_, err := y.WriteNote(y.ctx, bo, Note{Records: []int64{y.ids["Hull"]}, Body: "x"})
			return err
		}, 403},
	} {
		var refused *Error
		if err := x.do(); err == nil && x.status != 0 || err != nil && (!errors.As(err, &refused) || refused.Status != x.status) {
			t.Errorf("Bo %s: %v; want %d", x.does, err, x.status)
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
}
