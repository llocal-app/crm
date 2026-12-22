package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Sibling is an app linked to this one, Slug what its host links it by.
type Sibling struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Siblings are the apps linked to this one and the way to their tools. AsThem calls one as v, whose own request ctx must be
// of, and AsUs as this app, with nobody there. What comes to nothing is an *Error with the host's status, or
// AnsweredNo where the app itself refused.
type Siblings interface {
	Linked(ctx context.Context) ([]Sibling, error)
	AsThem(ctx context.Context, v *Viewer, app, tool string, args any) (string, error)
	AsUs(ctx context.Context, app, tool string, args any) (string, error)
}

const AnsweredNo = http.StatusUnprocessableEntity

// LinkedApps are the apps linked to this one, as last asked.
func (e *Engine) LinkedApps() []Sibling {
	if all := e.linked.Load(); all != nil {
		return *all
	}
	return nil
}

func (e *Engine) sibling(app string) *Sibling {
	all := e.LinkedApps()
	if i := slices.IndexFunc(all, func(s Sibling) bool { return s.Slug == app }); i >= 0 {
		return &all[i]
	}
	return nil
}

// LinkedTo refuses what needs an app that isn't linked.
func (e *Engine) LinkedTo(app string) error {
	if e.sibling(app) == nil {
		return notLinked()
	}
	return nil
}

// AskLinked learns which apps are linked now, once a minute at most. What rests on one that came or went comes and goes with it.
func (e *Engine) AskLinked(ctx context.Context) error {
	// While one asks, the others go on with what was known.
	if e.Siblings == nil || !e.linking.TryLock() {
		return nil
	}
	defer e.linking.Unlock()
	if time.Since(e.linkedAt) < time.Minute {
		return nil
	}
	e.linkedAt = time.Now()
	soon, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	all, err := e.Siblings.Linked(soon)
	if err != nil {
		return err
	}
	was := slugs(e.LinkedApps())
	if e.linked.Store(&all); slices.Equal(was, slugs(all)) {
		return nil
	}
	if err := CmpErr(e.Load(ctx), e.layFlows(ctx)); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	// One that is back is told now what it was still to be told.
	return e.Write(ctx, nil, func(w *Work) error {
		apps, _ := json.Marshal(slugs(all))
		return w.Exec(`UPDATE job SET run_at = ? WHERE kind = 'bond_news' AND run_at > ?1 AND about IN (SELECT value FROM json_each(?))`, w.Now, string(apps))
	})
}

func slugs(all []Sibling) []string {
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = s.Slug
	}
	return out
}

func notLinked() error {
	return Refusing(http.StatusNotFound, i18n.T("bond.no_app", "No such app is linked to {app}."))
}

// opens refuses whoever may not open a linked app themselves what would tell them of it.
func (e *Engine) opens(ctx context.Context, v *Viewer, app string) error {
	s := e.sibling(app)
	if s == nil {
		return notLinked()
	}
	no := Refusing(http.StatusForbidden, i18n.T("bond.opens", "Only someone who may open {name} does this: it tells of what is there.", "name", s.Name))
	if v.Self() == 0 {
		return no
	}
	_, err := e.Siblings.AsThem(ctx, v, app, "read_bound", map[string]any{"ids": []int64{}})
	if turnedAway(err) {
		return no
	}
	return err
}

// turnedAway is whether the host says that a person may not open the app they were asked for in.
func turnedAway(err error) bool {
	var no *Error
	return errors.As(err, &no) && no.Status == http.StatusForbidden
}
