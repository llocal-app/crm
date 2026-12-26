package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
	"llocal.app/kit/link"
)

const (
	toldMost  = 20
	wordsMost = 160
	waitsMost = 5
)

// Due is a record that waits for somebody, and what it waits for. Tool is one its card offers, where one press of it is all there is to do.
type Due struct {
	Object string
	ID     int64
	Line   string
	Tool   string
}

type dueSaid struct {
	Address string          `json:"address"`
	Title   string          `json:"title"`
	Line    string          `json:"line"`
	Act     *engine.CardAct `json:"act,omitempty"`
}

// WaitsFor says what waits for somebody today, the most pressing first, after what they are asked to approve.
func (a *App) WaitsFor(due func(ctx context.Context, v *engine.Viewer, lang string) ([]Due, error)) {
	a.waitsFor = due
}

// Carries is for an app that says carries_notices in its llocal.json: rings is told who has something new, or nothing any more,
// in a linked app, and gives back those it rings for. The linked apps leave these to it.
func (a *App) Carries(rings func(ctx context.Context, people []int64) ([]int64, error)) {
	a.OnRang(func(ctx context.Context, ids []string) error {
		people, err := a.E.PeopleAt(ctx, ids)
		if err != nil {
			return err
		}
		if people, err = rings(ctx, people); err != nil {
			return err
		}
		return a.E.Carry(ctx, people, true)
	})
}

// DueWords say when something is due, by the reader's own day.
func (a *App) DueWords(ctx context.Context, v *engine.Viewer, lang, day string) (string, error) {
	today, err := a.E.Today(ctx, v)
	how := "later"
	if day == today {
		how = "today"
	} else if day < today {
		how = "late"
	}
	return i18n.T("day.due", "{how, select, today {Due today} late {Late since {day}} other {Due {day}}}", "how", how, "day", i18n.Day(lang, day)).In(lang), err
}

func (a *App) bellRoutes(on shared) {
	on.Get("/api/bell", a.As(a.bellElsewhere))
	on.Get("/api/day", a.As(a.day))
	on.Post("/api/bell/carried", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		in := struct {
			People []string `json:"people"`
			On     bool     `json:"on"`
		}{}
		m := kit.CurrentMachine(r)
		if m == nil {
			return nil, forLinked()
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.CarriedBy(r.Context(), v, m.App, in.People, in.On)
	}))
	on.Tool("GET /api/bell", kit.Tool{Name: "bell", Title: "Read the bell in words",
		Description: "What the person's other apps show of their bell here: count, how many wait for them, and the newest of them in words, each with its id for mark_read and the address it opens."})
	on.Tool("GET /api/day", kit.Tool{Name: "day", Title: "Read what waits today",
		Description: "What waits for the person here now, five at most, the most pressing first: each a title, a line that says what to do, its address, and act where one press does it."})
	on.Tool("POST /api/bell/carried", kit.Tool{Name: "carry_notices", Title: "Ring for people",
		Description: "For a linked app, never an agent: says that it rings for these people, by their llocal ids, and has what is new here for them; or with on false that it does no more.",
		Input:       Args("people strings", "on boolean")})
}

func (a *App) bellElsewhere(v *engine.Viewer, r *http.Request) (any, error) {
	notices, err := a.E.Rang(r.Context(), v, engine.Rung{Part: "direct", Limit: toldMost})
	if err != nil {
		return nil, err
	}
	count, _, err := a.waiting(r.Context(), v)
	if err != nil {
		return nil, err
	}
	to := engine.Reader{Lang: a.Lang(r, v)}
	to.Zone, err = a.E.ZoneOf(r.Context(), v.ID)
	if err != nil {
		return nil, err
	}
	out := link.Bell{Count: int(count), Notices: []link.Notice{}}
	for _, n := range notices {
		t := a.E.InWords(n, to)
		out.Notices = append(out.Notices, link.Notice{ID: json.RawMessage(strconv.FormatInt(n.ID, 10)), Address: a.E.Address(t.Page),
			Title: engine.ClipTo(t.Title.In(to.Lang), wordsMost), Line: engine.ClipTo(t.Line, wordsMost), At: n.At, Read: n.Read != nil})
	}
	return out, nil
}

func (a *App) day(v *engine.Viewer, r *http.Request) (any, error) {
	ctx, lang := r.Context(), a.Lang(r, v)
	asked, err := a.E.Approvals(ctx, v)
	if err != nil {
		return nil, err
	}
	var due []Due
	for _, one := range asked {
		due = append(due, Due{Object: one.Object, ID: one.Record, Tool: "approve", Line: engine.ClipTo(strings.TrimSuffix(i18n.Shown("approval.waits_you").In(lang)+": "+one.Request, ": "), wordsMost)})
	}
	if a.waitsFor != nil && v.Self() != 0 {
		more, err := a.waitsFor(ctx, v, lang)
		if err != nil {
			return nil, err
		}
		due = append(due, more...)
	}
	out, had := []dueSaid{}, map[int64]bool{}
	for _, one := range due {
		if len(out) == waitsMost || had[one.ID] {
			continue
		}
		had[one.ID] = true
		cards, err := a.E.CardsAt(ctx, v, []string{fmt.Sprint("/o/", one.Object, "/", one.ID)}, lang)
		if err != nil {
			return nil, err
		}
		card := cards[0]
		if card == nil {
			continue
		}
		is := dueSaid{Address: card.Address, Title: engine.ClipTo(strings.TrimSpace(card.Key+" "+card.Title), wordsMost), Line: one.Line}
		if one.Tool != "" {
			acts, err := a.actsOn(ctx, v, card)
			if err != nil {
				return nil, err
			}
			if i := slices.IndexFunc(acts, func(act engine.CardAct) bool { return act.Tool == one.Tool }); i >= 0 {
				is.Act = &acts[i]
			}
		}
		out = append(out, is)
	}
	return out, nil
}

// bells are those whose notices changed, until the host has it for their other apps: beside the write, which waits for nobody,
// and what comes meanwhile is told together.
type bells struct {
	mu      sync.Mutex
	of      map[int64]bool
	ringing bool
}

func (b *bells) changed(a *App, events []engine.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, on := range events {
		if on.Object == "notification" && on.ID != 0 {
			if b.of == nil {
				b.of = map[int64]bool{}
			}
			b.of[on.ID] = true
		}
	}
	if len(b.of) > 0 && !b.ringing {
		b.ringing = true
		go b.ring(a)
	}
}

func (b *bells) ring(a *App) {
	for {
		b.mu.Lock()
		people := slices.Collect(maps.Keys(b.of))
		if b.of = nil; len(people) == 0 {
			b.ringing = false
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		if err := a.rang(people); err != nil && !errors.Is(err, kit.NotHere) {
			log.Printf("telling people's other apps of their notices: %v", err)
		}
	}
}

func (a *App) rang(people []int64) error {
	ctx, over := context.WithTimeout(context.Background(), time.Minute)
	defer over()
	ids, err := a.E.LlocalIDs(ctx, people)
	if err != nil || len(ids) == 0 {
		return err
	}
	return a.Rang(ctx, ids...)
}
