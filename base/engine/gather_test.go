package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type hostMail struct{ sent []Message }

func (h *hostMail) Send(_ context.Context, m Message) (string, error) {
	h.sent = append(h.sent, m)
	return "", nil
}

func TestWhatIsToldGathersIntoOneLetter(t *testing.T) {
	ctx := t.Context()
	e := newApp(t)(harbor, func(e *Engine) {
		e.ByMail("followed", "mentioned", "assigned")
		e.Apart("followed")
		e.Roads("notice", ByNoticeBox, BySharedBox, ByHost)
		e.Answers(func(w *Work, a Reply) (int64, error) {
			return w.Note(Note{Records: []int64{a.Record}, Body: a.Text, Audience: a.Audience}, Manner{Kind: "note"})
		})
		e.Gathers(Gathering{Wait: 10 * time.Minute, AtOnce: []string{"mentioned"}, Write: func(_ context.Context, v *Viewer, all []Notice, answers bool) (*Letter, error) {
			var kinds []string
			for _, n := range all {
				kinds = append(kinds, n.Kind)
			}
			return &Letter{Subject: all[0].Name, Body: fmt.Sprint(v.Name, " ", strings.Join(kinds, " "), " ", answers), HTML: "<p>" + v.Name}, nil
		}})
	})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	e.Now = func() time.Time { return now }
	after := func(d time.Duration) {
		t.Helper()
		for now = now.Add(d); ; {
			more, err := e.Work(ctx)
			if must(err); !more {
				return
			}
		}
	}
	ada, _ := e.People(ctx, 1)
	boat, err := e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8})
	must(err)
	ring := func(user int64, kind string) {
		t.Helper()
		must(e.Write(ctx, ada, func(w *Work) error { return w.Notify(user, kind, boat, "") }))
	}
	ring(2, "followed")
	if after(time.Hour); e.Exists(ctx, e.db, `SELECT 1 FROM outbox`) == nil {
		t.Error("with nowhere to send from, a letter waits all the same")
	}
	_, err = e.db.Exec(`DELETE FROM notification`)
	must(err)

	host := &hostMail{}
	e.Host = host
	ring(2, "followed")
	must(e.Post(ctx, e.db, "notice", Letter{To: "eve@outside.example", Subject: "x", Body: "y"}))
	after(5 * time.Minute)
	ring(2, "assigned")
	if after(time.Minute); len(host.sent) != 0 {
		t.Errorf("a letter left before the ten minutes were up, or to a stranger: %+v", host.sent)
	}
	after(6 * time.Minute)
	if len(host.sent) != 1 || host.sent[0].Text != "Bo followed assigned false" {
		t.Errorf("two notices by the host's road: %+v", host.sent)
	}
	state, err := e.MailState(ctx, ada)
	if err != nil || state.By != "host" || state.Answers || len(state.Failed) != 1 || state.Failed[0].To != "eve@outside.example" {
		t.Errorf("how mail stands: %+v, %v", state, err)
	}

	const yard = "yard@harbor.example"
	_, err = e.Practice(ctx, ada, "support", yard)
	must(err)
	ring(2, "followed")
	ring(3, "followed")
	ring(2, "mentioned")
	after(time.Minute)
	sent := e.StandIn.Sent(yard)
	if len(sent) != 1 || sent[0].Text != "Bo followed mentioned true" || sent[0].HTML != "<p>Bo" || len(sent[0].References) != 1 {
		t.Errorf("a mention takes along what waited: %+v", sent)
	}
	// Cal has the boat taken from them, and turns the kind off: neither is told any more.
	_, err = e.db.Exec(`INSERT INTO user_setting (user_id, notify) VALUES (3, '{"followed": "bell"}')`)
	must(err)
	if after(10 * time.Minute); len(e.StandIn.Sent(yard)) != 1 {
		t.Errorf("someone who no longer wants them was written to: %+v", e.StandIn.Sent(yard))
	}
	bo, _ := e.People(ctx, 2)
	apart, err := e.Rang(ctx, bo, Rung{Part: "apart"})
	must(err)
	direct, err := e.Rang(ctx, bo, Rung{Part: "direct"})
	must(err)
	if state, err := e.MailState(ctx, ada); err != nil || state.By != "practice" || len(state.Kept) != 1 || state.Kept[0].To != "bo@harbor.example" {
		t.Errorf("a practice mailbox keeps what it was given: %+v, %v", state, err)
	}
	n, err := e.UnreadApart(ctx, bo)
	if err != nil || len(apart) != 2 || len(direct) != 2 || n != 2 {
		t.Errorf("Bo's bell: %+v apart, %+v for Bo, %d unread apart, %v", apart, direct, n, err)
	}

	e.StandIn.Unhealthy = errors.New("down")
	if err := e.TestMail(ctx, ada); err == nil || !strings.Contains(err.Error(), "down") {
		t.Errorf("a test letter that could not be sent: %v", err)
	}
}
