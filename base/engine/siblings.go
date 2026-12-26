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

type Sibling struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Address string `json:"address"`
	number  int64  // ours for it, in linked_app
}

// Siblings is the way to the linked apps' tools: AsThem as v, whose own request ctx must be of, AsUs as this app with nobody
// there. What comes to nothing is an *Error with the host's status, or AnsweredNo where the app itself refused.
type Siblings interface {
	Linked(ctx context.Context) ([]Sibling, error)
	AsThem(ctx context.Context, v *Viewer, app, tool string, args any) (string, error)
	AsUs(ctx context.Context, app, tool string, args any) (string, error)
}

const AnsweredNo = http.StatusUnprocessableEntity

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

func (e *Engine) LinkedTo(app string) error {
	if e.sibling(app) == nil {
		return notLinked()
	}
	return nil
}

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
	if slices.EqualFunc(e.LinkedApps(), all, func(a, b Sibling) bool { return a.Slug == b.Slug && a.Name == b.Name && a.Address == b.Address }) {
		return nil
	}
	if err := e.Write(ctx, nil, func(w *Work) error {
		for i, s := range all {
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO linked_app (slug, name) VALUES (?, ?) ON CONFLICT (slug) DO UPDATE SET name = excluded.name RETURNING id`, s.Slug, s.Name).Scan(&all[i].number); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	e.linked.Store(&all)
	if err := CmpErr(e.Load(ctx), e.layFlows(ctx)); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	// One that is back is told now what it was still to be told.
	return e.Write(ctx, nil, func(w *Work) error {
		apps, _ := json.Marshal(slugs(all))
		for _, news := range []string{"bond_news", "card_news"} {
			const those = ` IN (SELECT value FROM json_each(?))`
			if err := CmpErr(w.Exec(`UPDATE `+news+` SET wait_until = NULL WHERE app`+those, string(apps)),
				w.Exec(`UPDATE job SET run_at = min(run_at, ?), progress = '{}' WHERE kind = ? AND about`+those, w.Now, news, string(apps))); err != nil {
				return err
			}
		}
		return nil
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

func turnedAway(err error) bool {
	var no *Error
	return errors.As(err, &no) && no.Status == http.StatusForbidden
}
