package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// FlowPlaces lets a flow be kept to records of one object, as to a project. Whoever Keeps those records looks after it,
// it starts only on what is Of one of them, and it acts as the viewer Acts gives, never as the app.
type FlowPlaces struct {
	Object string
	Of     func(o *Object, row map[string]any) int64
	Keeps  func(ctx context.Context, q Queryer, v *Viewer, place int64) (bool, error)
	// Acts gives the viewer it acts as: starter is who set it off, where it is to act as them, and nil where it acts by itself.
	Acts func(ctx context.Context, q Queryer, f FlowSpec, starter *Viewer) (*Viewer, error)
	// People are who works there, whom work may be handed round.
	People func(ctx context.Context, q Queryer, place int64) ([]int64, error)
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
		v, err := e.flowPlaces.Acts(ctx, q, s, starter)
		if err != nil {
			return nil, err
		}
		v.Through, v.Doing = own.Through, own.Doing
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

func notThere() error { return Refusing(404, i18n.T("flow.not_there", "There's no such flow.")) }

// keepsFlows refuses whoever doesn't look after the flows kept to these records: the company's are an Admin's.
func (e *Engine) keepsFlows(ctx context.Context, q Queryer, v *Viewer, within []int64) error {
	if v != nil && v.Admin || v == nil || len(within) == 0 {
		return OnlyAdmin(v)
	}
	for _, place := range within {
		if may, err := e.flowPlaces.Keeps(ctx, q, v, place); err != nil || !may {
			return CmpErr(err, Refusing(403, i18n.T("flow.not_yours", "Its flows are for whoever looks after it.")))
		}
	}
	return nil
}

func (e *Engine) flowKept(ctx context.Context, q Queryer, v *Viewer, flow int64) (within []int64, err error) {
	var kept string
	if err = q.QueryRowContext(ctx, `SELECT within FROM flow WHERE id = ?`, flow).Scan(&kept); err == nil {
		err = json.Unmarshal([]byte(kept), &within)
	}
	if v == nil || !v.Admin && e.flowPlaces == nil {
		return nil, OnlyAdmin(v)
	} else if err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), notThere())
	}
	if err = e.keepsFlows(ctx, q, v, within); err != nil && !v.Admin {
		err = CmpErr(turnedDown(err), notThere())
	}
	return within, err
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
	} else if err := w.e.keepsFlows(w.Ctx, w.Tx, w.V, spec.Within); err != nil {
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

// letOut refuses a flow that would call an outside address no Admin has let it call.
func (w *Work) letOut(spec *FlowSpec) error {
	if w.V.Admin {
		return nil
	}
	return eachStep(spec.Steps, func(s *Step) error {
		if s.Do == "elsewhere" {
			if w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM flow_version v, json_tree(v.steps) t WHERE v.flow_id = ?1 AND v.number = (SELECT max(number) FROM flow_version WHERE flow_id = ?1) AND t.type = 'object' AND t.value ->> 'app' || ' ' || (t.value ->> 'tool') = ?2`,
				spec.ID, s.beyond()) == nil {
				return nil
			}
			return RefusingOn("steps", i18n.T("flow.beyond_admin", "Only an Admin lets a flow act in a linked app. Ask one to add that step."))
		}
		if s.Do != "call" || w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM flow_version v, json_tree(v.steps) t WHERE v.flow_id = ?1 AND v.number = (SELECT max(number) FROM flow_version WHERE flow_id = ?1) AND t.key = 'webhook' AND t.atom = ?2`,
			spec.ID, s.Webhook) == nil {
			return nil
		}
		return RefusingOn("steps", i18n.T("flow.call_admin", "Only an Admin lets a flow call an outside address. Ask one to add that step."))
	})
}

// lookAfter are those told that a flow failed: whoever last saved one kept to a place, and otherwise the Admins.
func (w *Work) lookAfter(f *flow) ([]int64, error) {
	if f.kept() {
		if saved, err := w.IDs(`SELECT u.id FROM flow_version v JOIN _user u ON u.id = v.created_by WHERE v.id = ? AND u.gone_at IS NULL`, f.version); err != nil || len(saved) > 0 {
			return saved, err
		}
	}
	return w.IDs(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
}
