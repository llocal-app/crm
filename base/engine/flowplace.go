package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// FlowPlaces lets a flow be kept to records of one object, as to a project. Whoever Keeps those records looks after it,
// it starts only on what is Of one of them, and it acts as the viewer Acts gives, never as the app. Where it is to act as
// whoever set it off, it does what they and that viewer both may.
type FlowPlaces struct {
	Object string
	Of     func(o *Object, row map[string]any) int64
	Keeps  func(ctx context.Context, q Queryer, v *Viewer, place int64) (bool, error)
	// Keepers are who look after a place, to be told what becomes of its flows.
	Keepers func(ctx context.Context, q Queryer, place int64) ([]int64, error)
	Acts    func(ctx context.Context, q Queryer, f FlowSpec) (*Viewer, error)
	// Page is where a place's flows are, for whoever looks after them.
	Page func(ctx context.Context, q Queryer, place int64) (string, error)
	// People are who works there, whom work may be handed round.
	People func(ctx context.Context, q Queryer, place int64) ([]int64, error)
	// Suits says whether a ready-made flow can do what it says in a place.
	Suits func(ctx context.Context, q Queryer, place int64, f FlowSpec) (bool, error)
}

func (e *Engine) FlowsKeptTo(p FlowPlaces) { e.flowPlaces = &p }

func (f *flow) kept() bool { return len(f.spec.Within) > 0 }

func placed(within []int64) string {
	ids := slices.Compact(slices.Sorted(slices.Values(within)))
	said, _ := json.Marshal(append([]int64{}, ids...))
	return string(said)
}

func (e *Engine) actor(ctx context.Context, q Queryer, s FlowSpec, starter *Viewer) (*Viewer, error) {
	own := FlowViewer(strings.TrimSpace(s.Name))
	switch {
	case len(s.Within) > 0:
		v, err := e.flowPlaces.Acts(ctx, q, s)
		if err != nil {
			return nil, err
		}
		if v.Through, v.Doing = own.Through, own.Doing; starter != nil {
			v = together(v, starter)
		}
		return v, nil
	case starter != nil:
		as := *starter
		as.Through, as.Doing = own.Through, own.Doing
		return &as, nil
	case len(s.Roles) > 0 && !slices.Contains(s.Roles, "admin"):
		own.Roles, own.Admin = s.Roles, false
	}
	return own, nil
}

// together is someone, held to what a flow may too.
func together(flow, them *Viewer) *Viewer {
	as := *them
	as.Through, as.Doing, as.Bound, as.Both = flow.Through, flow.Doing, flow.Bound, []*Viewer{flow, them}
	if as.Admin {
		as.Admin, as.Roles = false, flow.Roles
	}
	return &as
}

func notThere() error { return Refusing(404, i18n.T("flow.not_there", "There's no such flow.")) }

// keepsFlows refuses whoever doesn't look after all of the records flows are kept to, or some of them where that is enough:
// the company's flows are an Admin's.
func (e *Engine) keepsFlows(ctx context.Context, q Queryer, v *Viewer, within []int64, some bool) error {
	if v == nil || v.Admin || len(within) == 0 {
		return OnlyAdmin(v)
	}
	yes := !some
	for _, place := range within {
		may, err := e.flowPlaces.Keeps(ctx, q, v, place)
		if err != nil {
			return err
		}
		if may == some {
			yes = some
			break
		}
	}
	if !yes {
		return Refusing(403, i18n.T("flow.not_yours", "Its flows are for whoever looks after it."))
	}
	return nil
}

func (e *Engine) keepsAll(ctx context.Context, v *Viewer, within []int64) (bool, error) {
	err := e.keepsFlows(ctx, e.db, v, within, false)
	return err == nil, turnedDown(err)
}

func (e *Engine) flowKept(ctx context.Context, q Queryer, v *Viewer, flow int64) ([]int64, error) {
	return e.flowOf(ctx, q, v, flow, false)
}

// flowOf gives the records a flow is kept to, to whoever looks after them all. To read it and to switch it off, some are enough.
func (e *Engine) flowOf(ctx context.Context, q Queryer, v *Viewer, flow int64, some bool) (within []int64, err error) {
	var kept string
	if err = q.QueryRowContext(ctx, `SELECT within FROM flow WHERE id = ?`, flow).Scan(&kept); err == nil {
		err = json.Unmarshal([]byte(kept), &within)
	}
	if v == nil || !v.Admin && e.flowPlaces == nil {
		return nil, OnlyAdmin(v)
	} else if err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), notThere())
	}
	if err = e.keepsFlows(ctx, q, v, within, some); err != nil && !v.Admin {
		err = CmpErr(turnedDown(err), notThere())
	}
	return within, err
}

// vouched is whether whoever last saved a flow is here and still looks after all it is kept to.
func (e *Engine) vouched(ctx context.Context, q Queryer, f *flow) (bool, error) {
	if f.maker == 0 {
		return true, nil
	} else if err := e.Exists(ctx, q, `SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, f.maker); err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	them, err := e.People(ctx, f.maker)
	if err == nil {
		err = e.keepsFlows(ctx, q, them, f.spec.Within, false)
	}
	return err == nil, turnedDown(err)
}

// letGo switches off a flow kept to several places that nobody vouches for any more.
func (e *Engine) letGo(ctx context.Context, r *flowRun) error {
	err := e.Write(ctx, nil, func(w *Work) error {
		said := i18n.T("flow.did.let_go", "Switched off: whoever last saved it no longer looks after everything it is kept to. Whoever does may save it again")
		if err := w.halt(r, "stopped", said, true); err != nil {
			return err
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow SET is_active = 0 WHERE id = ? AND is_active = 1`, r.f.id)
		if err != nil {
			return err
		} else if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return w.Audit("flow", "changed", r.f.name, map[string]any{"id": r.f.id, "is_active": false})
	})
	e.flows.Store(nil)
	return err
}

// underWay refuses a run whose flow someone doesn't look after.
func (e *Engine) underWay(ctx context.Context, v *Viewer, run int64) error {
	var flow int64
	err := e.db.QueryRowContext(ctx, `SELECT v.flow_id FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE r.id = ?`, run).Scan(&flow)
	if err == sql.ErrNoRows && v != nil && v.Admin {
		return Refusing(404, i18n.T("flow.no_run", "There's no such run."))
	} else if Ignore(err, sql.ErrNoRows) != nil {
		return err
	}
	_, err = e.flowKept(ctx, e.db, v, flow)
	return err
}

// placing checks where a flow is to be kept, and gives where that is: only an Admin moves one.
func (w *Work) placing(spec *FlowSpec) error {
	if spec.ID != 0 {
		was, err := w.e.flowKept(w.Ctx, w.Tx, w.V, spec.ID)
		if err != nil {
			return err
		}
		if !w.V.Admin {
			spec.Within = was
		}
	} else if err := w.e.keepsFlows(w.Ctx, w.Tx, w.V, spec.Within, false); err != nil {
		return err
	}
	if len(spec.Within) == 0 {
		return nil
	}
	if w.e.flowPlaces == nil {
		return RefusingOn("within", i18n.T("flow.kept_to_none", "A flow here is the whole company’s."))
	}
	var there int
	err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT count(*) FROM record WHERE deleted_at IS NULL AND object_id = ? AND id IN (%s)`, Ints(spec.Within)), w.C.ByName[w.e.flowPlaces.Object].ID).Scan(&there)
	if err == nil && there != len(slices.Compact(slices.Sorted(slices.Values(spec.Within)))) {
		err = RefusingOn("within", i18n.T("flow.place_gone", "One of those it is kept to isn’t there any more."))
	}
	return err
}

// letOut holds what a flow kept to a place sends out of the company. Its letters go to addresses an Admin allows, and a call
// is an Admin's whole step: anyone else may move one their last version has, or take it out.
func (e *Engine) letOut(ctx context.Context, q Queryer, v *Viewer, flow int64, spec *FlowSpec) error {
	if len(spec.Within) == 0 {
		return nil
	}
	var kept string
	var theirs []Step
	err := q.QueryRowContext(ctx, `SELECT steps FROM flow_version WHERE flow_id = ? AND by_admin = 1 ORDER BY number DESC LIMIT 1`, flow).Scan(&kept)
	if err == nil {
		err = CmpErr(decode(kept, &theirs), e.owned(&FlowSpec{Steps: theirs}))
	}
	if Ignore(err, sql.ErrNoRows) != nil {
		return err
	}
	calls := map[string]int{}
	whole := func(s *Step) string {
		said, _ := json.Marshal(s)
		return string(said)
	}
	eachStep(theirs, func(s *Step) error { calls[whole(s)]++; return nil })
	n := -1
	return eachStep(spec.Steps, func(s *Step) error {
		if n++; s.Off {
			return nil
		}
		switch s.Do {
		case "call":
			if calls[whole(s)]--; calls[whole(s)] < 0 && !v.Admin {
				refusal := RefusingOn(fmt.Sprintf("steps.%d.webhook", n), i18n.T("flow.call_admin", "Only an Admin has a flow call an outside address, or changes what it says there."))
				refusal.Ask = AskCall
				return refusal
			}
		case "elsewhere":
			if calls[whole(s)]--; calls[whole(s)] < 0 && !v.Admin {
				return RefusingOn(fmt.Sprintf("steps.%d.tool", n), i18n.T("flow.beyond_admin", "Only an Admin has a flow act in a linked app, or changes what it does there."))
			}
		case "mail":
			written := strings.FieldsFunc(s.Address, apart)
			return e.Letters(ctx, q, fmt.Sprintf("steps.%d.address", n), slices.DeleteFunc(written, func(one string) bool {
				return strings.Contains(s.Address, "{{") && !EmailForm.MatchString(strings.TrimSpace(one))
			}))
		}
		return nil
	})
}

// lookAfter are those told what became of a flow. For one kept to a place that is whoever last saved it, or once they no
// longer look after it all whoever does look after each place, and otherwise the Admins.
func (w *Work) lookAfter(f *flow) (people []int64, err error) {
	if f.kept() {
		if on, err := w.e.vouched(w.Ctx, w.Tx, f); err != nil || on && f.maker != 0 {
			return []int64{f.maker}, err
		}
		for _, place := range f.spec.Within {
			keepers, err := w.e.flowPlaces.Keepers(w.Ctx, w.Tx, place)
			if err != nil {
				return nil, err
			}
			people = append(people, keepers...)
		}
		if len(people) > 0 {
			slices.Sort(people)
			return slices.Compact(people), nil
		}
	}
	return w.admins()
}

func (w *Work) admins() ([]int64, error) {
	return w.IDs(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
}

// dayMost is how much a flow kept to a place makes and sends in a day.
const dayMost = 500

var errSpent = errors.New("it has made and sent all it may today")

// counts takes one from what a flow kept to a place may make and send in a day.
func (w *Work) counts() error {
	in, _ := w.Ctx.Value(running{}).(*inRun)
	if in == nil || !in.kept {
		return nil
	}
	var did int
	err := w.Tx.QueryRowContext(w.Ctx, `UPDATE flow SET day_did = CASE WHEN day = ?1 THEN day_did ELSE 0 END + 1, day = ?1 WHERE id = ?2 RETURNING day_did`, w.e.today(), in.flow).Scan(&did)
	if err == nil && did > dayMost {
		err = errSpent
	}
	return err
}

func (d *Doing) spent() bool {
	return d.r.f.kept() && d.e.Exists(d.Ctx, d.Q, `SELECT 1 FROM flow WHERE id = ? AND day = ? AND day_did >= ?`, d.r.f.id, d.e.today(), dayMost) == nil
}

func (e *Engine) today() string { return e.Now().In(e.Catalog().zone).Format(time.DateOnly) }
