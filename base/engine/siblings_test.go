package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
)

// kin stands in for the apps linked to one that has boats: `told` is what each heard, by its name.
type kin struct {
	mu     sync.Mutex
	told   []string
	answer func(app, tool string, sent map[string]any) (any, error)
}

func (k *kin) Linked(context.Context) ([]Sibling, error) {
	return []Sibling{{Slug: "yard", Name: "Yard", Address: "https://yard.example"}, {Slug: "loft", Name: "Loft", Address: "https://loft.example"}}, nil
}

func (k *kin) AsThem(ctx context.Context, v *Viewer, app, tool string, args any) (string, error) {
	return k.AsUs(ctx, app, tool, args)
}

func (k *kin) AsUs(_ context.Context, app, tool string, args any) (string, error) {
	raw, _ := json.Marshal(args)
	var sent map[string]any
	json.Unmarshal(raw, &sent)
	var out any
	var err error
	if k.answer != nil {
		out, err = k.answer(app, tool, sent)
	}
	switch {
	case err != nil:
		return "", err
	case tool == "hear_bound":
		k.mu.Lock()
		k.told = append(k.told, strings.TrimSpace(fmt.Sprint(app, " ", sent["did"], " ", sent["id"], " ", cmpAny(sent["words"], ""))))
		k.mu.Unlock()
		if out == nil {
			out = map[string]bool{"is_bound": true, "is_known": true}
		}
	case tool == "read_bound" && out == nil:
		records := []LinkedRecord{}
		for _, id := range sent["ids"].([]any) {
			records = append(records, LinkedRecord{ID: int64(id.(float64)), Title: fmt.Sprint(app, " ", id)})
		}
		out = map[string]any{"records": records}
	case out == nil:
		out = Taken{}
	}
	said, _ := json.Marshal(out)
	return string(said), nil
}

func (k *kin) heard() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	slices.Sort(k.told)
	said := strings.Join(k.told, ", ")
	k.told = nil
	return said
}

// newKin has boats bound to a chore in the yard and a sail in the loft.
func newKin(t *testing.T) (*Engine, *kin, *time.Time) {
	t.Parallel()
	at := time.Now().UTC().Truncate(time.Second)
	e := newApp(t)(define.App{Roles: []define.Role{{Name: "hand", May: "create read edit delete"}}, Objects: []define.Object{{Name: "boat", Label: "Boat", Fields: []define.Field{define.Text("name", "Name")}}}}, func(e *Engine) {
		e.Introduces("boat", Introduction{Reads: []string{"name"}, Says: func(row map[string]any, _ string) LinkedRecord { return LinkedRecord{Title: Str(row["name"])} }})
		e.Bonds(Bond{Object: "boat", App: "yard", Kind: "chore"})
		e.Bonds(Bond{Object: "boat", App: "loft", Kind: "sail"})
	})
	k := &kin{}
	e.Siblings, e.Now = k, func() time.Time { return at }
	if err := e.AskLinked(t.Context()); err != nil {
		t.Fatal(err)
	}
	return e, k, &at
}

func workOff(t *testing.T, e *Engine) {
	t.Helper()
	for more := true; more; {
		var err error
		if more, err = e.Work(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWhatIsSaidForOneLinkedAppGoesToNoOther(t *testing.T) {
	e, k, _ := newKin(t)
	ctx, ada := t.Context(), &Viewer{ID: 1, Name: "Ada", Admin: true}
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	made := map[string]int64{}
	for name, bound := range map[string]map[string]int64{"Tern": {"yard": 5, "loft": 7}, "Gull": {"loft": 8}} {
		id, err := e.Create(ctx, ada, "boat", map[string]any{"name": name})
		ok(err)
		for app, there := range bound {
			_, err := e.Bind(ctx, ada, "boat", id, app, map[string]string{"yard": "chore", "loft": "sail"}[app], there)
			ok(err)
		}
		made[name] = id
	}
	tern := made["Tern"]
	for _, x := range []struct {
		does string
		do   func() error
		want string
	}{
		{"a note for the yard", func() error {
			_, err := e.WriteNote(ctx, ada, Note{Records: []int64{tern}, Body: "The owner is late to pay", Passes: "yard"})
			return err
		}, "yard said 5 The owner is late to pay"},
		{"a word for the loft", func() error {
			return e.Write(ctx, ada, func(w *Work) error { return w.Relay("loft", "shipped", tern) })
		}, "loft shipped 7"},
		{"a note for nobody else", func() error {
			_, err := e.WriteNote(ctx, ada, Note{Records: []int64{tern}, Body: "Between us"})
			return err
		}, ""},
		{"a change", func() error { return e.Update(ctx, ada, "boat", tern, map[string]any{"name": "Terns"}, nil) }, "loft changed 7, yard changed 5"},
	} {
		ok(x.do())
		workOff(t, e)
		if got := k.heard(); got != x.want {
			t.Errorf("%s: the linked apps heard %q; want %q", x.does, got, x.want)
		}
	}
	bound, err := e.BoundTo(ctx, ada, "boat", tern)
	ok(err)
	if len(bound[0].Sent) != 1 || len(bound[1].Sent) != 0 {
		t.Errorf("the note is marked as sent to the yard %d times and to the loft %d", len(bound[0].Sent), len(bound[1].Sent))
	}
	for app, record := range map[string]int64{"yard": made["Gull"], "sauna": tern} {
		if _, err := e.WriteNote(ctx, ada, Note{Records: []int64{record}, Body: "For whom?", Passes: app}); !TurnedDown(err) {
			t.Errorf("a note for the %s, where nothing is linked to its record: %v", app, err)
		}
	}
	workOff(t, e)
	if got := k.heard(); got != "" {
		t.Errorf("of notes that were refused the linked apps heard %q", got)
	}
}

func TestWhatOneAppRefusesHoldsUpNothingElse(t *testing.T) {
	e, k, at := newKin(t)
	ctx, ada := t.Context(), &Viewer{ID: 1, Name: "Ada", Admin: true}
	var boats []int64
	for there := range int64(6) {
		id, err := e.Create(ctx, ada, "boat", map[string]any{"name": fmt.Sprint("Boat ", there)})
		if err == nil {
			_, err = e.Bind(ctx, ada, "boat", id, "yard", "chore", there)
		}
		if err != nil {
			t.Fatal(err)
		}
		boats = append(boats, id)
	}
	refuses := func(status int, only ...float64) func(string, string, map[string]any) (any, error) {
		return func(_, tool string, sent map[string]any) (any, error) {
			if tool == "hear_bound" && (len(only) == 0 || slices.Contains(only, sent["id"].(float64))) {
				return nil, &Error{Status: status, Text: "no"}
			}
			return nil, nil
		}
	}
	gone := func() (n int) {
		if err := e.db.QueryRow(`SELECT count(*) FROM bond WHERE gone_at IS NOT NULL`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, x := range []struct {
		does   string
		answer func(app, tool string, sent map[string]any) (any, error)
		after  time.Duration
		want   string
	}{
		{"one too many", refuses(429, 1), 0, "yard changed 0, yard changed 2, yard changed 3, yard changed 4, yard changed 5"},
		{"and soon after", nil, 3 * time.Minute, "yard changed 1"},
		{"one it won't take", refuses(AnsweredNo, 0), 0, "yard changed 1, yard changed 2, yard changed 3, yard changed 4, yard changed 5"},
		{"and once it does", nil, 3 * time.Minute, "yard changed 0"},
		{"all too many", refuses(429), 0, ""},
		{"and a minute on", nil, time.Minute, "yard changed 3, yard changed 4, yard changed 5"},
		{"and the first of them", nil, time.Minute, "yard changed 0, yard changed 1, yard changed 2"},
		{"an app that is away", refuses(502), 0, ""},
		{"and back", nil, 5 * time.Minute, "yard changed 0, yard changed 1, yard changed 2, yard changed 3, yard changed 4, yard changed 5"},
		{"one from before it knew of these", func(_, tool string, sent map[string]any) (any, error) {
			if tool == "hear_bound" {
				return map[string]bool{"is_bound": false}, nil
			}
			return nil, nil
		}, 0, "yard changed 0, yard changed 1, yard changed 2, yard changed 3, yard changed 4, yard changed 5"},
	} {
		if k.answer = x.answer; x.after == 0 {
			for _, id := range boats {
				if err := e.Update(ctx, ada, "boat", id, map[string]any{"name": x.does}, nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		*at = at.Add(x.after)
		workOff(t, e)
		if got := k.heard(); got != x.want {
			t.Errorf("%s: it heard %q; want %q", x.does, got, x.want)
		}
		if n := gone(); n != 0 {
			t.Errorf("%s: %d bonds are taken to be gone", x.does, n)
		}
	}
	k.answer = func(_, tool string, _ map[string]any) (any, error) {
		return map[string]bool{"is_bound": false, "is_known": true}, nil
	}
	*at = at.Add(time.Hour)
	workOff(t, e)
	if n := gone(); n != 6 {
		t.Errorf("told that none is bound there any more, %d of 6 bonds are gone", n)
	}
}
