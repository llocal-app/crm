package engine

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A letter of what another app rings for waits until that says it has it, and then never leaves. Where it says nothing, the
// letter leaves as if there were no such app.
func TestANoticeRingsOnce(t *testing.T) {
	const loft, atOnce, late, never = "loft", "1 1", "0 1", "0 0"
	for _, gathers := range []bool{false, true} {
		t.Run(fmt.Sprint("gathered ", gathers), func(t *testing.T) {
			e, k, at := newKin(t)
			ctx, mail := t.Context(), &hostMail{}
			e.Host = mail
			e.ByMail("mentioned", "followed")
			e.Apart("followed")
			e.Roads("notice", ByHost)
			if gathers {
				e.Gathers(Gathering{AtOnce: []string{"mentioned", "followed"}, Write: func(_ context.Context, _ *Viewer, all []Notice, _ bool) (*Letter, error) {
					return &Letter{Subject: all[0].Kind, Body: "x"}, nil
				}})
			}
			ok := func(err error) {
				if t.Helper(); err != nil {
					t.Fatal(err)
				}
			}
			for _, x := range []struct {
				what, kind, how string
				people          []string
				linked, took    bool
				want            string
			}{
				{"nobody rings for Bo", "mentioned", "", nil, true, false, atOnce},
				{"the loft rings for Ada alone", "mentioned", "", []string{"a"}, true, false, atOnce},
				{"the loft rings for Bo, and has it", "mentioned", "", []string{"b"}, true, true, never},
				{"the loft rings for Bo, and says nothing", "mentioned", "", []string{"b"}, true, false, late},
				{"Bo wants it by mail alone", "mentioned", "mail", []string{"b"}, true, true, atOnce},
				{"the bell keeps it apart, so the loft never hears of it", "followed", "", []string{"b"}, true, true, atOnce},
				{"the loft is linked no more", "mentioned", "", []string{"b"}, false, false, atOnce},
			} {
				ok(e.Write(ctx, nil, func(w *Work) error {
					return CmpErr(CmpErr(w.Exec(`DELETE FROM outbox`), w.Exec(`DELETE FROM notification`)),
						CmpErr(w.Exec(`DELETE FROM notice_carrier`), w.Exec(`INSERT INTO user_setting (user_id, notify) VALUES (2, ?1) ON CONFLICT (user_id) DO UPDATE SET notify = ?1`, map[bool]string{true: `{"mentioned": "` + x.how + `"}`, false: "{}"}[x.how != ""])))
				}))
				ok(e.CarriedBy(ctx, nil, loft, x.people, true))
				linked := e.LinkedApps()
				if !x.linked {
					e.linked.Store(&[]Sibling{})
				}
				mail.sent = nil
				ok(e.Write(ctx, nil, func(w *Work) error { return w.Ring(2, x.kind, nil, 1, "", "") }))
				*at = at.Add(2 * time.Second)
				workOff(t, e)
				got := fmt.Sprint(len(mail.sent))
				if x.took {
					ok(e.CarriedBy(ctx, nil, loft, x.people, true))
				}
				*at = at.Add(carriedWithin)
				workOff(t, e)
				if got += fmt.Sprint(" ", len(mail.sent)); got != x.want {
					t.Errorf("%s: letters at once and in the end %s, want %s", x.what, got, x.want)
				}
				e.linked.Store(&linked)
			}

			ok(e.CarriedBy(ctx, nil, loft, []string{"b"}, true))
			ok(e.CarriedBy(ctx, nil, loft, []string{"b"}, false))
			if n := 0; e.db.QueryRow(`SELECT count(*) FROM notice_carrier`).Scan(&n) != nil || n != 0 {
				t.Errorf("the loft rings for %d still, once it has said it does no more", n)
			}
			if err := e.CarriedBy(ctx, nil, "sauna", []string{"b"}, true); !TurnedDown(err) {
				t.Errorf("an app that isn't linked says it rings for Bo: %v", err)
			}
			var told []string
			k.answer = func(app, tool string, sent map[string]any) (any, error) {
				told = append(told, fmt.Sprint(app, " ", tool, " ", sent["people"], " ", sent["on"]))
				return nil, map[string]error{"yard": noCard()}[app]
			}
			ok(e.Carry(ctx, []int64{1, 2}, true))
			if got := fmt.Sprint(told); got != "[yard carry_notices [a b] true loft carry_notices [a b] true]" {
				t.Errorf("an app that rings for Ada and Bo tells the others: %s", got)
			}
		})
	}
}
