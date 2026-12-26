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
