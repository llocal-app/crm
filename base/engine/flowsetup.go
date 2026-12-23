package engine

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/llocal-app/crm/base/i18n"
)

// setUp starts a flow on what is no record: the company's settings, and what an app names beside them.
const setUp = "set_up"

type settling struct {
	What string `json:"what"`
	Did  string `json:"did"`
	Name string `json:"name"`
	ID   int64  `json:"id,omitempty"`
	By   int64  `json:"by,omitempty"`
	At   string `json:"at"`
	// Changed names which settings, and never what they were or are.
	Changed []string `json:"changed,omitempty"`
}

// StartsOn names what else flows may start on that is no record. The app says so with Arranged as it happens.
func (e *Engine) StartsOn(what ...string) { e.settles = append(e.settles, what...) }

// Arranged has the flows that start on it do so once this write is done. What someone keeps to themselves is never said here.
func (w *Work) Arranged(what, did, name string, id int64) error {
	return w.e.settled(w.Ctx, w.Tx, w.V, settling{What: what, Did: did, Name: name, ID: id})
}

func (e *Engine) settled(ctx context.Context, q Queryer, v *Viewer, s settling) error {
	if !slices.Contains(e.settles, s.What) {
		return nil
	} else if set, err := e.live(ctx); err != nil || len(set.called[setUp]) == 0 {
		return err
	}
	s.By, s.At = v.Self(), e.Stamp()
	about, _ := json.Marshal(s)
	return e.Queue(ctx, q, setUp, string(about), e.Now())
}

// audited has flows hear of the company's settings, which the audit trail is told of wherever they are changed.
func (e *Engine) audited(ctx context.Context, q Queryer, v *Viewer, area, did, name string, detail []byte) error {
	if area != "company" {
		return nil
	}
	var sides struct{ Was, Now map[string]any }
	json.Unmarshal(detail, &sides)
	s := settling{What: area, Did: did, Name: name}
	for _, setting := range slices.Sorted(maps.Keys(sides.Now)) {
		if !reflect.DeepEqual(sides.Was[setting], sides.Now[setting]) {
			s.Changed = append(s.Changed, setting)
		}
	}
	return e.settled(ctx, q, v, s)
}

func (e *Engine) setsUp(ctx context.Context, j *Job) error {
	var s settling
	if err := json.Unmarshal([]byte(j.About), &s); err != nil {
		return err
	}
	set, err := e.live(ctx)
	if err != nil {
		return err
	}
	j.Done = true
	return e.Write(ctx, nil, func(w *Work) error {
		for _, f := range set.called[setUp] {
			if kinds := f.detail.Kinds; len(kinds) > 0 && !slices.Contains(kinds, s.What) {
				continue
			}
			if _, err := w.setOff(f, 0, begun{by: NullID(s.By), cause: map[string]any{"setup": s}}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (k *Checking) settles() {
	if k.f.kept() {
		k.bad("trigger", Refusing(400, i18n.T("flow.setup_kept", "Only a flow of the whole company’s hears of its settings.")))
	}
	if slices.ContainsFunc(k.f.detail.Kinds, func(kind string) bool { return !slices.Contains(k.e.settles, kind) }) {
		k.bad("trigger_detail.kinds", Refusing(400, i18n.T("flow.setup_kinds", "What it hears of is one of: {kinds}.", "kinds", either(k.e.settles))))
	}
}
