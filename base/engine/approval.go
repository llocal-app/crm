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

type Approval struct {
	ID          int64             `json:"id"`
	Record      int64             `json:"record_id"`
	Object      string            `json:"object"`
	Name        string            `json:"name,omitempty"`
	Subject     string            `json:"subject,omitempty"`
	Request     string            `json:"request"`
	RequestedBy *int64            `json:"requested_by"`
	ByName      *string           `json:"requested_by.name"`
	RequestedAt string            `json:"requested_at"`
	Approver    *int64            `json:"approver_id"`
	Team        *int64            `json:"approver_team_id"`
	TeamName    *string           `json:"approver_team_id.name"`
	Flow        *string           `json:"flow"`
	Changed     map[string][2]any `json:"changed,omitempty"`
	FigureField string            `json:"figure_field,omitempty"`
	Figure      any               `json:"figure,omitempty"`
}

func (e *Engine) shown(ctx context.Context, v *Viewer, a *Approval, changed sql.NullString) error {
	if a.Name == "" {
		return nil
	}
	o := e.Catalog().ByName[a.Object]
	if o.title != nil && e.Access.Field(v, o.title) != "hidden" {
		got, err := e.Get(ctx, v, a.Object, a.Record, []string{o.title.Name})
		if err != nil {
			return err
		}
		a.Subject = Str(got[o.title.Name])
	}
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
			read, err := e.AsRead(ctx, e.db, e.Catalog(), v, f, was)
			if err != nil {
				return err
			}
			a.Changed[name] = read
		}
	}
	for _, f := range o.Fields {
		if e.Catalog().money(f) && f.RemovedAt == "" && e.Access.Field(v, f) != "hidden" {
			got, err := e.Get(ctx, v, a.Object, a.Record, []string{f.Name})
			if err != nil {
				return err
			}
			a.FigureField, a.Figure = f.Name, got[f.Name]
			break
		}
	}
	return nil
}

func (c *Catalog) money(f *Field) bool {
	switch f.Type {
	case "formula":
		return f.FormulaType == "currency"
	case "rollup":
		of := c.ByName[f.Rollup.Object]
		return f.Rollup.Field != "" && of != nil && of.byName[f.Rollup.Field] != nil && c.money(of.byName[f.Rollup.Field])
	}
	return f.Type == "currency"
}

func (w *Work) pending(o *Object, id int64) error {
	var person, team sql.NullString
	var asked string
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT u.name, g.name, a.requested_at FROM approval a LEFT JOIN _user u ON u.id = a.approver_id LEFT JOIN _group g ON g.id = a.approver_team_id
		WHERE a.record_id = ? AND a.state = 'pending' AND a.kind IS NULL`, id).Scan(&person, &team, &asked)
	if err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return err
	}
	from, _ := time.Parse(Stamp, asked)
	now, _ := time.Parse(Stamp, w.Now)
	return Refusing(400, i18n.T("approval.waits",
		"{days, plural, =0 {This {object, lower} waits} one {This {object, lower} has waited # day} other {This {object, lower} has waited # days}} for {team, select, yes {someone in {whom}} other {{whom}}} to approve it, and can't be changed until they answer.",
		"object", o.Label, "whom", cmp.Or(team.String, person.String), "team", map[bool]string{true: "yes", false: "no"}[team.Valid], "days", int(now.Sub(from).Hours()/24)))
}

func (e *Engine) Approvals(ctx context.Context, v *Viewer) ([]Approval, error) {
	out := []Approval{}
	if v.Self() == 0 {
		return out, nil
	}
	teams, _ := json.Marshal(append([]int64{}, v.Teams...))
	c := e.Catalog()
	var changes []sql.NullString
	err := Each(ctx, e.db, `SELECT a.id, a.record_id, r.object_id, r.name, a.request, a.requested_by, coalesce(u.name, fr.cause->>'by_name'), a.requested_at, a.approver_id, a.approver_team_id, g.name, f.name, coalesce(fr.changed, CASE WHEN a.kind IS NOT NULL THEN a.held END)
		FROM approval a JOIN record r ON r.id = a.record_id LEFT JOIN _user u ON u.id = a.requested_by LEFT JOIN _group g ON g.id = a.approver_team_id
		LEFT JOIN flow_run fr ON fr.id = a.flow_run_id LEFT JOIN flow_version fv ON fv.id = fr.flow_version_id LEFT JOIN flow f ON f.id = fv.flow_id
		WHERE a.state = 'pending' AND r.deleted_at IS NULL AND (a.approver_id = ? OR a.approver_team_id IN (SELECT value FROM json_each(?))) ORDER BY a.requested_by IS NULL, a.id`, []any{v.ID, string(teams)}, func(rows *sql.Rows) error {
		var a Approval
		var kind int64
		var changed sql.NullString
		if err := rows.Scan(&a.ID, &a.Record, &kind, &a.Name, &a.Request, &a.RequestedBy, &a.ByName, &a.RequestedAt, &a.Approver, &a.Team, &a.TeamName, &a.Flow, &changed); err != nil {
			return err
		}
		a.Object = c.ByID[kind].Name
		out, changes = append(out, a), append(changes, changed)
		return nil
	})
	yours := []Approval{}
	for i, a := range out {
		sees := err == nil && e.Sees(ctx, v, Event{Object: a.Object, ID: a.Record})
		if err != nil || !sees && e.scoped[a.Object] != nil {
			continue
		} else if a.Name = e.Called(v, c.ByName[a.Object], a.Name); !sees {
			a.Name = ""
		}
		err = e.shown(ctx, v, &a, changes[i])
		yours = append(yours, a)
	}
	return yours, err
}

type Asked struct {
	Approval
	ApproverName *string `json:"approver_id.name"`
	Yours        bool    `json:"is_yours"`
}

func (e *Engine) Pending(ctx context.Context, v *Viewer, object string, id int64) (*Asked, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	w := &Asked{}
	w.Record, w.Object = id, object
	var changed sql.NullString
	err := e.db.QueryRowContext(ctx, `SELECT a.id, a.request, a.requested_by, coalesce(u.name, fr.cause->>'by_name'), a.requested_at, a.approver_id, p.name, a.approver_team_id, g.name, f.name, fr.changed, r.name
		FROM approval a LEFT JOIN _user u ON u.id = a.requested_by LEFT JOIN _user p ON p.id = a.approver_id LEFT JOIN _group g ON g.id = a.approver_team_id
		LEFT JOIN flow_run fr ON fr.id = a.flow_run_id LEFT JOIN flow_version fv ON fv.id = fr.flow_version_id LEFT JOIN flow f ON f.id = fv.flow_id
		JOIN record r ON r.id = a.record_id
		WHERE a.record_id = ? AND a.state = 'pending' AND a.kind IS NULL`, id).Scan(&w.ID, &w.Request, &w.RequestedBy, &w.ByName, &w.RequestedAt, &w.Approver, &w.ApproverName, &w.Team, &w.TeamName, &w.Flow, &changed, &w.Name)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	w.Name = e.Called(v, e.Catalog().ByName[object], w.Name)
	w.Yours = v.Admin || w.Approver != nil && *w.Approver == v.ID || w.Team != nil && slices.Contains(v.Teams, *w.Team)
	return w, e.shown(ctx, v, &w.Approval, changed)
}

func (e *Engine) Decide(ctx context.Context, v *Viewer, id int64, approve bool, comment string) error {
	if v.Self() == 0 {
		return Refusing(404, i18n.T("approval.none", "There's no such approval waiting for you."))
	}
	if len(comment) > 4000 {
		return Refusing(400, i18n.T("approval.comment", "A comment is 4,000 characters at most."))
	}
	answer := map[bool]string{true: "approved", false: "rejected"}[approve]
	return e.Write(ctx, v, func(w *Work) error {
		var record int64
		var run, by, approver, team, flowID, round sql.NullInt64
		var state, machine string
		var held, kind sql.NullString
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT a.record_id, a.flow_run_id, a.requested_by, a.approver_id, a.approver_team_id, a.state, a.held, v.flow_id, coalesce(r.cause->>'by', ''), a.kind, a.round
			FROM approval a LEFT JOIN flow_run r ON r.id = a.flow_run_id LEFT JOIN flow_version v ON v.id = r.flow_version_id WHERE a.id = ?`, id).
			Scan(&record, &run, &by, &approver, &team, &state, &held, &flowID, &machine, &kind, &round)
		none := Refusing(404, i18n.T("approval.none", "There's no such approval waiting for you."))
		if err == sql.ErrNoRows || err == nil && (!v.Admin || kind.Valid) && approver.Int64 != v.ID && !(team.Valid && slices.Contains(v.Teams, team.Int64)) {
			return none
		} else if err != nil {
			return err
		}
		o, err := w.Kind(record)
		if err != nil {
			return err
		}
		// Where a scope says whose a record is, who can't see it any more has no say in it.
		if w.e.scoped[o.Name] != nil {
			if _, err := w.Readable(record); err != nil {
				return CmpErr(turnedDown(err), none)
			}
		}
		if state != "pending" {
			return Refusing(409, i18n.T("approval.answered", "This was answered already."))
		}
		if err := w.Exec(`UPDATE approval SET state = ?, answer = ?, decided_at = ?, decided_by = ? WHERE id = ?`, answer, strings.TrimSpace(comment), w.Now, v.ID, id); err != nil {
			return err
		}
		said := Nullable(strings.TrimSpace(comment))
		if err := w.Exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by, through) VALUES (?, 'approval', ?, ?, ?, ?, ?)`,
			record, answer, said, w.Now, v.ID, w.Through()); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: o.Name, ID: record})
		if kind.Valid {
			if err := w.hush("?", fmt.Sprint("approval:", id)); err != nil {
				return err
			}
			return w.e.approved[kind.String](w, Decision{Record: record, Round: round.Int64, Approves: approve, Comment: strings.TrimSpace(comment)})
		}
		if by.Valid && by.Int64 != v.ID {
			if err := w.Tell(by.Int64, "approval", record, fmt.Sprintf("%s %s it. %s", v.Name, answer, strings.TrimSpace(comment)), fmt.Sprintf("approval:%d:%s", id, answer)); err != nil {
				return err
			}
		}
		if approve && held.Valid {
			if made, err := w.apply(id, record, flowID.Int64, by.Int64, run.Int64, machine, held.String); err != nil || !made {
				return err
			}
		}
		if !run.Valid {
			return nil
		}
		did := map[string]string{"approved": "Approved", "rejected": "Declined"}[answer] + " by " + v.Name
		if held.Valid {
			did += map[string]string{"approved": ", and the change was made", "rejected": ": the record stays as it was"}[answer]
		}
		line, _ := json.Marshal(Done{At: w.Now, Did: did, Answer: answer})
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET state = 'running', steps_done = json_insert(steps_done, '$[#]', json_set(json(?), '$.step', json_extract(steps_done, '$[#-1].step')))
			WHERE id = ? AND state = 'waiting' AND wake_at IS NULL`, string(line), run.Int64)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return w.e.Queue(w.Ctx, w.Tx, "flow_run", fmt.Sprint(run.Int64), w.e.Now())
	})
}

// Decision is what one person said to a step of the app's own that waits for approval.
type Decision struct {
	Record, Round int64
	Approves      bool
	Comment       string
}

// Approved is told of each decision on what the app asked with Ask, and says what comes of it.
func (e *Engine) Approved(kind string, decided func(*Work, Decision) error) {
	e.approved[kind] = decided
}

// Ask has people approve a step of the app's own, each apart. The record can still be changed while they do. changed is what
// became of it since they were asked last, by field, to be shown beside the question.
func (w *Work) Ask(kind string, record, round int64, request string, changed map[string][2]any, whom ...int64) error {
	var held any
	if len(changed) > 0 {
		raw, err := json.Marshal(changed)
		if err != nil {
			return err
		}
		held = string(raw)
	}
	for _, id := range whom {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO approval (record_id, requested_by, approver_id, request, requested_at, kind, round, held) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			record, NullID(w.V.Self()), id, request, w.Now, kind, round, held)
		if err != nil {
			return err
		}
		asked, _ := res.LastInsertId()
		if err := w.Ring(id, "approval", record, NullID(w.V.Self()), fmt.Sprint("approval:", asked), request); err != nil {
			return err
		}
	}
	return nil
}

// Unask takes back what the app asked of some, or of everyone when nobody is named, and the notices that said so.
func (w *Work) Unask(kind string, record int64, whom ...int64) error {
	which := `kind = ? AND record_id = ? AND state = 'pending'`
	if len(whom) > 0 {
		which += ` AND approver_id IN (` + Ints(whom) + `)`
	}
	if err := w.hush(`SELECT 'approval:' || id FROM approval WHERE `+which, kind, record); err != nil {
		return err
	}
	return w.Exec(`UPDATE approval SET state = 'withdrawn' WHERE `+which, kind, record)
}

// hush takes the notices of questions that wait no more out of the bells that count them.
func (w *Work) hush(questions string, args ...any) error {
	rung, err := w.IDs(`DELETE FROM notification WHERE kind = 'approval' AND once IN (`+questions+`) RETURNING user_id`, args...)
	for _, user := range rung {
		w.Events = append(w.Events, Event{Object: "notification", ID: user})
	}
	return err
}
