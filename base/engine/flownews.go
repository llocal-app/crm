package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// FlowNews is what whoever looks after a flow is told of it: that it failed at a step, that it can't run any more, that it
// was held back or stopped.
type FlowNews struct {
	Flow int64     `json:"id"`
	Name string    `json:"name"`
	Page string    `json:"page"`
	Did  string    `json:"did"`            // failed, broken, held or stopped, or work that keeps failing
	Step int       `json:"step,omitempty"` // counted from one, where it is of one
	Why  string    `json:"why"`
	Said *i18n.Msg `json:"said,omitempty"`
}

// Line says it in a few words.
func (n FlowNews) Line() i18n.Msg {
	switch n.Did {
	case "failed":
		return i18n.T("news.failed", "“{flow}” failed at step {n}", "flow", n.Name, "n", n.Step)
	case "broken":
		return i18n.T("news.broken", "“{flow}” can’t run any more", "flow", n.Name)
	case "held":
		return i18n.T("news.held", "“{flow}” is held back until tomorrow", "flow", n.Name)
	case "work":
		return i18n.T("news.work", "“{flow}” keeps failing", "flow", n.Name)
	}
	return i18n.T("news.stopped", "“{flow}” is switched off", "flow", n.Name)
}

// Problem is what is wrong with a flow, and where in it.
type Problem struct {
	At   string `json:"at"`
	Text string `json:"text"`
}

func problemsOf(all []FieldError) (out []Problem) {
	for _, p := range all {
		out = append(out, Problem{p.Field, p.Text})
	}
	return out
}

// news tells whoever looks after a flow what became of it: once a day at most, and no more while they haven't read it.
func (w *Work) news(f *flow, n FlowNews) error {
	people, err := w.lookAfter(f)
	if err != nil {
		return err
	}
	n.Flow, n.Name = f.id, f.name
	if n.Page, err = w.e.flowPage(w.Ctx, w.Tx, f.id, f.spec.Within, n.Step); err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"flow": n})
	about := fmt.Sprintf("flow_news:%d:%s:", f.id, n.Did)
	for _, p := range people {
		if w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM notification WHERE user_id = ? AND once LIKE ? || '%' AND read_at IS NULL`, p, about) == nil {
			continue
		}
		if err := w.ring(p, "flow", nil, nil, fmt.Sprint(about, f.version, ":", w.e.today()), string(body), true); err != nil {
			return err
		}
	}
	return nil
}

func newsIn(body string) *FlowNews {
	var in struct{ Flow *FlowNews }
	if strings.HasPrefix(body, `{"flow":`) {
		json.Unmarshal([]byte(body), &in)
	}
	return in.Flow
}

// flowPage is where a flow is read, at one of its steps where that is given, by whoever looks after it.
func (e *Engine) flowPage(ctx context.Context, q Queryer, flow int64, within []int64, step int) (page string, err error) {
	page = "/setup/flows"
	if len(within) > 0 {
		if page, err = e.flowPlaces.Page(ctx, q, within[0]); err != nil {
			return "", err
		}
	}
	if page = fmt.Sprint(page, "/", flow); step > 0 {
		page = fmt.Sprint(page, "?step=", step-1)
	}
	return page, nil
}

type brokenFlow struct {
	f        *flow
	problems []FieldError
}

// checkFlows tells of each flow that is on and can't run any more, as once a field it reads is gone.
func (e *Engine) checkFlows(ctx context.Context, j *Job) error {
	j.Next = e.Tonight()
	e.flows.Store(nil)
	set, err := e.live(ctx)
	if err != nil {
		return err
	}
	return e.Write(ctx, nil, func(w *Work) error {
		for _, id := range slices.Sorted(maps.Keys(set.broken)) {
			b := set.broken[id]
			if err := w.news(b.f, FlowNews{Did: "broken", Step: stepIn(b.problems[0].Field), Why: b.problems[0].Text, Said: b.problems[0].Msg}); err != nil {
				return err
			}
		}
		return nil
	})
}

// stepIn is the step a problem is at, counted from one.
func stepIn(at string) int {
	n, step := strings.CutPrefix(at, "steps.")
	if !step {
		return 0
	}
	n, _, _ = strings.Cut(n, ".")
	i, _ := strconv.Atoi(n)
	return i + 1
}

// FlowsWithout are the flows that use a field, whether they are on or off: those with something wrong without it that isn't now.
func (e *Engine) FlowsWithout(ctx context.Context, v *Viewer, object, field string) ([]Named, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	out, f := []Named{}, o.byName[field]
	if f == nil {
		return out, nil
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE _field SET removed_at = ? WHERE id = ?`, e.Stamp(), f.ID); err != nil {
		return nil, err
	}
	without, err := e.read(ctx, tx)
	if err != nil {
		return nil, err
	}
	flows, err := Table(ctx, tx, `SELECT f.id, f.name, coalesce(v.number, 0) AS number FROM flow f LEFT JOIN flow_version v ON v.id = f.version_id AND f.is_active ORDER BY f.name COLLATE NOCASE, f.id`)
	if err != nil {
		return nil, err
	}
	for _, one := range flows {
		_, now, err := e.version(ctx, tx, c, Num(one["id"]), int(Num(one["number"])))
		if err != nil {
			return nil, err
		}
		_, then, err := e.version(ctx, tx, without, Num(one["id"]), int(Num(one["number"])))
		if err != nil {
			return nil, err
		} else if len(then) > len(now) {
			out = append(out, Named{Num(one["id"]), Str(one["name"])})
		}
	}
	return out, nil
}
