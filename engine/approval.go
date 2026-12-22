package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Approvals: a flow's Ask. While a record has one pending, every write that changes it is
// refused with who is asked; the answer goes on its timeline and to the asker's bell, and the
// run that asked goes on down the step marked for that answer.

// Approval is one waiting for an answer, as the approver's list shows it.
type Approval struct {
	ID          int64   `json:"id"`
	Record      int64   `json:"record_id"`
	Object      string  `json:"object"`
	Name        string  `json:"name,omitempty"` // empty where the approver may not read the record's name
	Request     string  `json:"request"`
	RequestedBy *int64  `json:"requested_by"`
	ByName      *string `json:"requested_by.name"`
	RequestedAt string  `json:"requested_at"`
	Approver    *int64  `json:"approver_id"`
	Team        *int64  `json:"approver_team_id"`
	TeamName    *string `json:"approver_team_id.name"`
	Flow        *string `json:"flow"`
	// Changed is the change that started the flow that asks, field by field, before and
	// after; Figure the record's money, by its field: together what is being approved.
	Changed     map[string][2]any `json:"changed,omitempty"`
	FigureField string            `json:"figure_field,omitempty"`
	Figure      any               `json:"figure,omitempty"`
}

// shown fills what an approval shows of its record, to a viewer who may read it: the fields
// of the change they may see, and the record's money.
func (e *Engine) shown(ctx context.Context, v *Viewer, a *Approval, changed sql.NullString) error {
	if a.Name == "" {
		return nil
	}
	o := e.Catalog().objects[a.Object]
	all := map[string][2]any{}
	if changed.Valid {
		if err := json.Unmarshal([]byte(changed.String), &all); err != nil {
			return err
		}
	}
	for name, was := range all {
		if f := o.byName[name]; f != nil && e.Access.Field(v, f) != "hidden" {
			if a.Changed == nil {
				a.Changed = map[string][2]any{}
			}
			a.Changed[name] = was
		}
	}
	for _, f := range o.Fields {
		if e.Catalog().money(f) && f.RemovedAt == "" && e.Access.Field(v, f) != "hidden" {
			got, err := e.get(ctx, v, a.Object, a.Record, []string{f.Name})
			if err != nil {
				return err
			}
			a.FigureField, a.Figure = f.Name, got[f.Name]
			break
		}
	}
	return nil
}

// money says a field's value is money, whatever works it out.
func (c *Catalog) money(f *Field) bool {
	switch f.Type {
	case "formula":
		return f.FormulaType == "currency"
	case "rollup":
		of := c.objects[f.Rollup.Object]
		return f.Rollup.Field != "" && of != nil && of.byName[f.Rollup.Field] != nil && c.money(of.byName[f.Rollup.Field])
	}
	return f.Type == "currency"
}

// pending refuses a change to a record that waits for an approval, saying whom it waits for
// and, from the day after it was asked, for how many days.
func (w *work) pending(o *Object, id int64) error {
	var person, team sql.NullString
	var asked string
	err := w.tx.QueryRowContext(w.ctx, `SELECT u.name, g.name, a.requested_at FROM approval a LEFT JOIN _user u ON u.id = a.approver_id LEFT JOIN _group g ON g.id = a.approver_team_id
		WHERE a.record_id = ? AND a.state = 'pending'`, id).Scan(&person, &team, &asked)
	if err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return err
	}
	from, _ := time.Parse(stamp, asked)
	now, _ := time.Parse(stamp, w.now)
	return refusing(400, i18n.T("approval.waits",
		"{days, plural, =0 {This {object, lower} waits} one {This {object, lower} has waited # day} other {This {object, lower} has waited # days}} for {team, select, yes {someone in {whom}} other {{whom}}} to approve it, and can't be changed until they answer.",
		"object", o.Label, "whom", cmp.Or(team.String, person.String), "team", map[bool]string{true: "yes", false: "no"}[team.Valid], "days", int(now.Sub(from).Hours()/24)))
}

// Approvals are those waiting for the viewer's answer, oldest first: asked of them, or of a
// team they are in. One read for Home and the bell.
func (e *Engine) Approvals(ctx context.Context, v *Viewer) ([]Approval, error) {
	out := []Approval{}
	if v == nil || v.ID == 0 {
		return out, nil
	}
	teams, _ := json.Marshal(append([]int64{}, v.Teams...))
	c := e.Catalog()
	var changes []sql.NullString
	err := each(ctx, e.db, `SELECT a.id, a.record_id, r.object_id, r.name, a.request, a.requested_by, u.name, a.requested_at, a.approver_id, a.approver_team_id, g.name, f.name, fr.changed
		FROM approval a JOIN record r ON r.id = a.record_id LEFT JOIN _user u ON u.id = a.requested_by LEFT JOIN _group g ON g.id = a.approver_team_id
		LEFT JOIN flow_run fr ON fr.id = a.flow_run_id LEFT JOIN flow_version fv ON fv.id = fr.flow_version_id LEFT JOIN flow f ON f.id = fv.flow_id
		WHERE a.state = 'pending' AND (a.approver_id = ? OR a.approver_team_id IN (SELECT value FROM json_each(?))) ORDER BY a.id`, []any{v.ID, string(teams)}, func(rows *sql.Rows) error {
		var a Approval
		var kind int64
		var changed sql.NullString
		if err := rows.Scan(&a.ID, &a.Record, &kind, &a.Name, &a.Request, &a.RequestedBy, &a.ByName, &a.RequestedAt, &a.Approver, &a.Team, &a.TeamName, &a.Flow, &changed); err != nil {
			return err
		}
		a.Object = c.byID[kind].Name
		out, changes = append(out, a), append(changes, changed)
		return nil
	})
	for i := range out {
		if err == nil && !e.Sees(ctx, v, Event{out[i].Object, out[i].Record}) {
			out[i].Name = ""
		} else if err == nil {
			out[i].Name = e.called(v, c.objects[out[i].Object], out[i].Name)
		}
		if err == nil {
			err = e.shown(ctx, v, &out[i], changes[i])
		}
	}
	return out, err
}

// Asked is the approval a record waits for, to whoever may read the record: who is asked,
// by whom, since when, and whether the answer is the viewer's to give.
type Asked struct {
	Approval
	ApproverName *string `json:"approver_id.name"`
	Yours        bool    `json:"is_yours"`
}

// Pending is the approval a record waits for, or nil when it waits for none.
func (e *Engine) Pending(ctx context.Context, v *Viewer, object string, id int64) (*Asked, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	w := &Asked{}
	w.Record, w.Object = id, object
	var changed sql.NullString
	err := e.db.QueryRowContext(ctx, `SELECT a.id, a.request, a.requested_by, u.name, a.requested_at, a.approver_id, p.name, a.approver_team_id, g.name, f.name, fr.changed, r.name
		FROM approval a LEFT JOIN _user u ON u.id = a.requested_by LEFT JOIN _user p ON p.id = a.approver_id LEFT JOIN _group g ON g.id = a.approver_team_id
		LEFT JOIN flow_run fr ON fr.id = a.flow_run_id LEFT JOIN flow_version fv ON fv.id = fr.flow_version_id LEFT JOIN flow f ON f.id = fv.flow_id
		JOIN record r ON r.id = a.record_id
		WHERE a.record_id = ? AND a.state = 'pending'`, id).Scan(&w.ID, &w.Request, &w.RequestedBy, &w.ByName, &w.RequestedAt, &w.Approver, &w.ApproverName, &w.Team, &w.TeamName, &w.Flow, &changed, &w.Name)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	w.Name = e.called(v, e.Catalog().objects[object], w.Name)
	w.Yours = v.Admin || w.Approver != nil && *w.Approver == v.ID || w.Team != nil && slices.Contains(v.Teams, *w.Team)
	return w, e.shown(ctx, v, &w.Approval, changed)
}

// Decide answers an approval asked of the viewer, or of a team they are in: approved, or
// not, with a comment. An Admin may answer any, so none waits on someone gone. Another's
// approval is, to them, not there.
func (e *Engine) Decide(ctx context.Context, v *Viewer, id int64, approve bool, comment string) error {
	if v == nil || v.ID == 0 {
		return refuse(404, "There's no such approval waiting for you.")
	}
	if len(comment) > 4000 {
		return refuse(400, "A comment is 4,000 characters at most.")
	}
	answer := map[bool]string{true: "approved", false: "rejected"}[approve]
	return e.write(ctx, v, func(w *work) error {
		var record int64
		var run, by, approver, team, flowID sql.NullInt64
		var state string
		var held sql.NullString
		err := w.tx.QueryRowContext(w.ctx, `SELECT a.record_id, a.flow_run_id, a.requested_by, a.approver_id, a.approver_team_id, a.state, a.held, v.flow_id
			FROM approval a LEFT JOIN flow_run r ON r.id = a.flow_run_id LEFT JOIN flow_version v ON v.id = r.flow_version_id WHERE a.id = ?`, id).
			Scan(&record, &run, &by, &approver, &team, &state, &held, &flowID)
		if err == sql.ErrNoRows || err == nil && !v.Admin && approver.Int64 != v.ID && !(team.Valid && slices.Contains(v.Teams, team.Int64)) {
			return refuse(404, "There's no such approval waiting for you.")
		} else if err != nil {
			return err
		}
		if state != "pending" {
			return refuse(409, "This was answered already.")
		}
		if err := w.exec(`UPDATE approval SET state = ?, answer = ?, decided_at = ?, decided_by = ? WHERE id = ?`, answer, strings.TrimSpace(comment), w.now, v.ID, id); err != nil {
			return err
		}
		if err := w.exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by, through) VALUES (?, 'approval', ?, ?, ?, ?, ?)`,
			record, answer, nullable(strings.TrimSpace(comment)), w.now, v.ID, w.through()); err != nil {
			return err
		}
		if o, err := w.kind(record); err != nil {
			return err
		} else {
			w.events = append(w.events, Event{o.Name, record})
		}
		if by.Valid && by.Int64 != v.ID {
			if err := w.tell(by.Int64, "approval", record, fmt.Sprintf("%s %s it. %s", v.Name, answer, strings.TrimSpace(comment)), fmt.Sprintf("approval:%d:%s", id, answer)); err != nil {
				return err
			}
		}
		if approve && held.Valid {
			if made, err := w.apply(id, record, flowID.Int64, by.Int64, run.Int64, held.String); err != nil || !made {
				return err
			}
		}
		if !run.Valid {
			return nil
		}
		said := map[string]string{"approved": "Approved", "rejected": "Declined"}[answer] + " by " + v.Name
		if held.Valid {
			said += map[string]string{"approved": ", and the change was made", "rejected": ": the record stays as it was"}[answer]
		}
		line, _ := json.Marshal(Done{At: w.now, Did: said, Answer: answer})
		res, err := w.tx.ExecContext(w.ctx, `UPDATE flow_run SET state = 'running', steps_done = json_insert(steps_done, '$[#]', json_set(json(?), '$.step', step - 1))
			WHERE id = ? AND state = 'waiting' AND wake_at IS NULL`, string(line), run.Int64)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return w.e.Queue(w.ctx, w.tx, "flow_run", fmt.Sprint(run.Int64), w.e.Now())
	})
}
