package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type heldKey struct{}

type applying struct{}

func Holding(ctx context.Context) (context.Context, *[]string) {
	held := &[]string{}
	return context.WithValue(ctx, heldKey{}, held), held
}

func (w *Work) holds(ch *Change, input map[string]any) (bool, error) {
	if ch.New || input == nil || w.Ctx.Value(running{}) != nil || w.Ctx.Value(applying{}) != nil || w.V == nil || w.V.ID == 0 && w.V.Machine == "" {
		return false, nil
	}
	set, err := w.e.live(w.Ctx)
	if err != nil {
		return false, err
	}
	b := begun{by: NullID(w.V.Self()), who: w.V, values: ch.Values, old: ch.Old}
	asks := func(f *flow) (bool, error) {
		if held, err := w.wants(f, ch.ID, b); err != nil || !held || f.steps[0].cond == nil {
			return held, err
		}
		d, err := w.before(f, ch.ID, b)
		if err != nil {
			return false, err
		}
		yes, err := f.steps[0].cond.Eval(d.when(b))
		return yes == true, err
	}
	for _, f := range set.on[ch.Object.Name] {
		if !changes(f.trigger) || len(f.steps) == 0 || f.steps[0].Do != "ask" ||
			f.trigger == "changed" && !f.starts(ch, "changed") || f.trigger == "field_becomes" && !f.became(ch) {
			continue
		}
		if key := f.once(ch.ID, w.e.Now(), w.C.zone); key != nil && w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM flow_run WHERE once = ?`, key) == nil {
			continue
		}
		if ok, err := asks(f); err != nil {
			return false, err
		} else if ok {
			return w.hold(ch, input, f)
		}
	}
	return false, nil
}

func (w *Work) hold(ch *Change, input map[string]any, f *flow) (bool, error) {
	st := f.steps[0]
	approver, team := st.User, st.Team
	if st.Owner || st.Manager {
		approver = Num(ch.Old["owner_id"])
		if approver == 0 {
			return false, Refusing(400, i18n.T("flow.no_owner", "The {object} has no owner to ask.", "object", strings.ToLower(ch.Object.Label)))
		}
	}
	if st.Manager {
		boss, err := ManagerOf(w.Ctx, w.Tx, approver)
		if err != nil {
			return false, err
		} else if boss == 0 {
			var owner string
			w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ?`, approver).Scan(&owner)
			return false, Refusing(400, i18n.T("flow.no_manager", "{owner} has no Manager in a team of theirs to ask.", "owner", owner))
		}
		approver = boss
	}
	if approver != 0 && approver == w.V.Self() || team != 0 && slices.Contains(w.V.Teams, team) {
		w.self = append(w.self, f.id)
		return false, nil
	}
	whom := ""
	if team != 0 {
		w.Tx.QueryRowContext(w.Ctx, `SELECT 'someone in ' || name FROM _group WHERE id = ?`, team).Scan(&whom)
	} else {
		w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ?`, approver).Scan(&whom)
	}
	d, err := w.before(f, ch.ID, begun{values: ch.Values})
	if err != nil {
		return false, err
	}
	request, err := d.Render(st.message)
	if err != nil && err != errIf {
		return false, err
	}
	asked := *ch
	asked.Values = maps.Clone(ch.Old)
	for name := range input {
		asked.Values[name] = ch.Values[name]
	}
	changed, err := w.changed(&asked)
	if err != nil {
		return false, err
	}
	line, _ := json.Marshal([]Done{{Step: 0, At: w.Now, Did: "Asked " + whom + " to approve, holding the change until they answer", Waiting: "approval"}})
	cause, _ := json.Marshal(w.V.came())
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO flow_run (flow_version_id, record_id, depth, started_by, once, started_at, changed, state, step, steps_done, cause) VALUES (?, ?, 0, ?, ?, ?, ?, 'waiting', 1, ?, ?)`,
		f.version, ch.ID, NullID(w.V.Self()), f.once(ch.ID, w.e.Now(), w.C.zone), w.Now, changed, string(line), string(cause))
	if err != nil {
		return false, err
	}
	run, _ := res.LastInsertId()
	sent, _ := json.Marshal(input)
	res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO approval (record_id, flow_run_id, requested_by, approver_id, approver_team_id, request, requested_at, held) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ch.ID, run, NullID(w.V.Self()), NullID(approver), NullID(team), request, w.Now, string(sent))
	if err != nil {
		return false, err
	}
	id, _ := res.LastInsertId()
	people := []int64{approver}
	if team != 0 {
		if people, err = w.IDs(`SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, team); err != nil {
			return false, err
		}
	}
	for _, p := range people {
		if err := w.Tell(p, "approval", ch.ID, request, fmt.Sprint("approval:", id)); err != nil {
			return false, err
		}
	}
	w.held = append(w.held, fmt.Sprintf("Sent to %s to approve.", whom))
	w.Events = append(w.Events, Event{Object: ch.Object.Name, ID: ch.ID})
	return true, nil
}

func (w *Work) ownAnswer(run, record int64) error {
	lines, _ := json.Marshal([]Done{{Step: 0, At: w.Now, Did: "Asked " + w.V.Name + " to approve"},
		{Step: 0, At: w.Now, Did: "Approved: " + w.V.Name + " made the change and is the one asked", Answer: "approved"}})
	if err := w.Exec(`UPDATE flow_run SET step = 1, steps_done = ? WHERE id = ?`, string(lines), run); err != nil {
		return err
	}
	return w.Exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by, through) VALUES (?, 'approval', 'approved', ?, ?, ?, ?)`,
		record, "Their own change, so nobody else was asked", w.Now, w.Me(), w.Through())
}

func (w *Work) apply(approval, record, flowID, by, run int64, machine, held string) (bool, error) {
	o, err := w.Kind(record)
	if err != nil {
		return false, err
	}
	input := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(held))
	dec.UseNumber()
	if err := dec.Decode(&input); err != nil {
		return false, err
	}
	approver := w.V
	asker, err := w.e.whoever(context.WithValue(w.Ctx, joined{}, w), w.Tx, by, machine)
	if err == nil {
		err = w.within(context.WithValue(w.Ctx, applying{}, flowID), asker, func(w *Work) error { return w.Update(o.Name, record, input, nil) })
	}
	refused, ok := err.(*Error)
	if !ok {
		return err == nil, err
	}
	why := fmt.Sprintf("Approved, but the change couldn't be made: %s", strings.ReplaceAll(refused.Error(), "\n", " "))
	for _, p := range slices.DeleteFunc([]int64{by, approver.ID}, func(id int64) bool { return id == 0 }) {
		if err := w.Tell(p, "approval", record, why, fmt.Sprintf("approval:%d:unmade:%d", approval, p)); err != nil {
			return false, err
		}
	}
	line, _ := json.Marshal(Done{Step: 0, At: w.Now, Error: why})
	return false, w.Exec(`UPDATE flow_run SET state = 'failed', error = ?, ended_at = ?, `+unsaid+`, steps_done = json_insert(steps_done, '$[#]', json(?)) WHERE id = ?`, why, w.Now, string(line), run)
}
