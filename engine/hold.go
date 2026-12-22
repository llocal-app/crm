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

// An Ask holds the change that set its flow off. When a change to a record would start a
// flow whose first act is an Ask, the change is not made: the record keeps its values, an
// approval holds what was sent, and the record waits, locked, for the answer. Approve makes
// the change as the person who asked, every rule checked again then; decline leaves the
// record as it was. Someone who would be asked about their own change is not: it is made,
// and the timeline says so.

// heldKey carries, into a write, where to say the changes it held.
type heldKey struct{}

// applying rides on the context of a held change being made at last: the flow that held it,
// which neither holds it again nor starts again.
type applying struct{}

// Holding is a context under which a write reports each change an approval held, as the
// sentence to tell the person who made it: "Sent to Tom Lindqvist to approve."
func Holding(ctx context.Context) (context.Context, *[]string) {
	held := &[]string{}
	return context.WithValue(ctx, heldKey{}, held), held
}

// holds finds the flow switched on that would hold this change, and holds it: true when the
// change is to wait. A flow's own writes, a held change being made, and a new record are
// never held. A change its own approver makes is made, and noted as theirs to make.
func (w *work) holds(ch *Change, input map[string]any) (bool, error) {
	if ch.New || input == nil || w.ctx.Value(running{}) != nil || w.ctx.Value(applying{}) != nil || w.v == nil || w.v.ID == 0 {
		return false, nil
	}
	set, err := w.e.live(w.ctx)
	if err != nil {
		return false, err
	}
	on := w.e.on(w.ctx, w.tx, w.c, w.v, ch.Object, ch.Values, ch.Old)
	meets := func(conds ...*Formula) (bool, error) {
		for _, cond := range conds {
			if cond == nil {
				continue
			}
			if yes, err := cond.Eval(on); err != nil || yes != true {
				return false, err
			}
		}
		return true, nil
	}
	for _, f := range set.on[ch.Object.Name] {
		if !changes(f.trigger) || len(f.steps) == 0 || f.steps[0].Do != "ask" ||
			f.trigger == "field_becomes" && !(ch.Changed(f.detail.Field) && same(ch.Values[f.detail.Field], f.becomes)) {
			continue
		}
		if key := f.once(ch.ID, w.e.Now(), w.c.zone); key != nil && w.e.exists(w.ctx, w.tx, `SELECT 1 FROM flow_run WHERE once = ?`, key) == nil {
			continue
		}
		if ok, err := meets(f.criteria, f.steps[0].cond); err != nil {
			return false, err
		} else if ok {
			return w.hold(ch, input, f)
		}
	}
	return false, nil
}

// hold asks the flow's approver about the change instead of making it, or, when the person
// making it is the one who would be asked, marks the run their own to answer.
func (w *work) hold(ch *Change, input map[string]any, f *flow) (bool, error) {
	st := f.steps[0]
	approver, team := st.User, st.Team
	if st.Owner || st.Manager {
		approver = num(ch.Old["owner_id"])
		if approver == 0 {
			return false, refuse(400, "The %s has no owner to ask.", strings.ToLower(ch.Object.Label))
		}
	}
	if st.Manager {
		boss, err := managerOf(w.ctx, w.tx, approver)
		if err != nil {
			return false, err
		} else if boss == 0 {
			var owner string
			w.tx.QueryRowContext(w.ctx, `SELECT name FROM _user WHERE id = ?`, approver).Scan(&owner)
			return false, refusing(400, i18n.T("flow.no_manager", "{owner} has no Manager in a team of theirs to ask.", "owner", owner))
		}
		approver = boss
	}
	if approver == w.v.ID || team != 0 && slices.Contains(w.v.Teams, team) {
		w.self = append(w.self, f.id)
		return false, nil
	}
	whom := ""
	if team != 0 {
		w.tx.QueryRowContext(w.ctx, `SELECT 'someone in ' || name FROM _group WHERE id = ?`, team).Scan(&whom)
	} else {
		w.tx.QueryRowContext(w.ctx, `SELECT name FROM _user WHERE id = ?`, approver).Scan(&whom)
	}
	x := &exec{e: w.e, c: w.c, r: &flowRun{record: ch.ID, f: f}}
	request, err := x.render(w.ctx, w.tx, st.message, ch.Values)
	if err != nil {
		return false, err
	}
	// What the card shows is what was asked for, not what follows from it (a stage's chance).
	asked := *ch
	asked.Values = maps.Clone(ch.Old)
	for name := range input {
		asked.Values[name] = ch.Values[name]
	}
	changed, err := w.changed(&asked)
	if err != nil {
		return false, err
	}
	line, _ := json.Marshal([]Done{{Step: 0, At: w.now, Did: "Asked " + whom + " to approve, holding the change until they answer", Waiting: "approval"}})
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO flow_run (flow_version_id, record_id, depth, started_by, once, started_at, changed, state, step, steps_done) VALUES (?, ?, 0, ?, ?, ?, ?, 'waiting', 1, ?)`,
		f.version, ch.ID, w.v.ID, f.once(ch.ID, w.e.Now(), w.c.zone), w.now, changed, string(line))
	if err != nil {
		return false, err
	}
	run, _ := res.LastInsertId()
	sent, _ := json.Marshal(input)
	res, err = w.tx.ExecContext(w.ctx, `INSERT INTO approval (record_id, flow_run_id, requested_by, approver_id, approver_team_id, request, requested_at, held) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ch.ID, run, w.v.ID, nullID(approver), nullID(team), request, w.now, string(sent))
	if err != nil {
		return false, err
	}
	id, _ := res.LastInsertId()
	people := []int64{approver}
	if team != 0 {
		if people, err = w.ids(`SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, team); err != nil {
			return false, err
		}
	}
	for _, p := range people {
		if err := w.tell(p, "approval", ch.ID, request, fmt.Sprint("approval:", id)); err != nil {
			return false, err
		}
	}
	w.held = append(w.held, fmt.Sprintf("Sent to %s to approve.", whom))
	w.events = append(w.events, Event{ch.Object.Name, ch.ID})
	return true, nil
}

// ownAnswer marks a run its starter's to answer: the Ask is answered yes at once, as theirs,
// and the timeline says so.
func (w *work) ownAnswer(run, record int64) error {
	lines, _ := json.Marshal([]Done{{Step: 0, At: w.now, Did: "Asked " + w.v.Name + " to approve"},
		{Step: 0, At: w.now, Did: "Approved: " + w.v.Name + " made the change and is the one asked", Answer: "approved"}})
	if err := w.exec(`UPDATE flow_run SET step = 1, steps_done = ? WHERE id = ?`, string(lines), run); err != nil {
		return err
	}
	return w.exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by, through) VALUES (?, 'approval', 'approved', ?, ?, ?, ?)`,
		record, "Their own change, so nobody else was asked", w.now, w.me(), w.through())
}

// apply makes a held change as the person who asked for it, once approved. Every rule is
// checked again: a change that can no longer be made is not, and both people are told why.
func (w *work) apply(approval, record, flowID, by, run int64, held string) (bool, error) {
	o, err := w.kind(record)
	if err != nil {
		return false, err
	}
	asker, err := w.e.People(w.ctx, by)
	if err != nil {
		return false, err
	}
	input := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(held))
	dec.UseNumber()
	if err := dec.Decode(&input); err != nil {
		return false, err
	}
	approver := w.v
	err = w.within(context.WithValue(w.ctx, applying{}, flowID), asker, func(w *work) error { return w.update(o.Name, record, input, nil) })
	refused, ok := err.(*Error)
	if !ok {
		return err == nil, err
	}
	why := fmt.Sprintf("Approved, but the change couldn't be made: %s", strings.ReplaceAll(refused.Error(), "\n", " "))
	for _, p := range []int64{by, approver.ID} {
		if err := w.tell(p, "approval", record, why, fmt.Sprintf("approval:%d:unmade:%d", approval, p)); err != nil {
			return false, err
		}
	}
	line, _ := json.Marshal(Done{Step: 0, At: w.now, Error: why})
	return false, w.exec(`UPDATE flow_run SET state = 'failed', error = ?, ended_at = ?, steps_done = json_insert(steps_done, '$[#]', json(?)) WHERE id = ?`, why, w.now, string(line), run)
}
