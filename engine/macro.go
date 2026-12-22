package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
)

// Saved replies (macros): named steps an agent applies to a case in one press: text to
// insert, with merge fields; fields to set; a tag; whom to give it to. A person's own, a
// team's, or everyone's.

// MacroAction is one step: do is text, set, tag or assign.
type MacroAction struct {
	Do     string         `json:"do"`
	Text   string         `json:"text,omitempty"`
	Values map[string]any `json:"values,omitempty"`
	Tag    string         `json:"tag,omitempty"`
	User   *int64         `json:"user,omitempty"`
	Team   *int64         `json:"team,omitempty"`
	// Template inserts an email template's words, the one home of words written to be sent.
	Template *int64 `json:"template,omitempty"`
}

// Macro is a saved reply. Whose is mine, team (with Team) or everyone.
type Macro struct {
	ID      int64         `json:"id"`
	Name    string        `json:"name"`
	Whose   string        `json:"whose"`
	Team    *int64        `json:"team_id"`
	Actions []MacroAction `json:"actions"`
	Active  bool          `json:"is_active"`
	Updated string        `json:"updated_at"`
}

const macroSQL = `SELECT id, name, user_id, team_id, actions, is_active, updated_at FROM macro`

func scanMacro(rows interface{ Scan(...any) error }) (*Macro, error) {
	var m Macro
	var user sql.NullInt64
	var actions string
	if err := rows.Scan(&m.ID, &m.Name, &user, &m.Team, &actions, &m.Active, &m.Updated); err != nil {
		return nil, err
	}
	m.Whose = map[bool]string{true: "mine", false: "everyone"}[user.Valid]
	if m.Team != nil {
		m.Whose = "team"
	}
	return &m, json.Unmarshal([]byte(actions), &m.Actions)
}

// whose is the condition that a saved reply is the viewer's to use.
func whose(v *base.Viewer) string {
	return fmt.Sprintf("(user_id = %d OR team_id IN (%s) OR user_id IS NULL AND team_id IS NULL)", v.ID, base.Ints(append([]int64{0}, v.Teams...)))
}

// Macros are the saved replies the viewer may use, by name.
func (e *Engine) Macros(ctx context.Context, v *base.Viewer) ([]Macro, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Only someone signed in has saved replies.")
	}
	out := []Macro{}
	err := base.Each(ctx, e.DB(), macroSQL+` WHERE is_active = 1 AND `+whose(v)+` ORDER BY name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		m, err := scanMacro(rows)
		if err == nil {
			out = append(out, *m)
		}
		return err
	})
	return out, err
}

func (e *Engine) macro(ctx context.Context, q base.Queryer, v *base.Viewer, id int64) (*Macro, error) {
	m, err := scanMacro(q.QueryRowContext(ctx, macroSQL+` WHERE id = ? AND is_active = 1 AND `+whose(v), id))
	if err == sql.ErrNoRows {
		return nil, base.Refuse(404, "There's no such saved reply.")
	}
	return m, err
}

// SaveMacro makes a saved reply, or with an id changes one. Anyone keeps their own; a team's
// and everyone's are an Admin's to make and change.
func (e *Engine) SaveMacro(ctx context.Context, v *base.Viewer, m Macro) (int64, error) {
	if v == nil || v.ID == 0 {
		return 0, base.Refuse(403, "Only someone signed in saves replies.")
	}
	if m.Whose != "mine" && !v.Admin {
		return 0, base.Refuse(403, "Only an Admin saves a reply for a team or for everyone: save it as your own.")
	}
	c := e.Catalog()
	o := c.ByName["case"]
	var problems []base.FieldError
	if m.Name = strings.TrimSpace(m.Name); m.Name == "" || len(m.Name) > 120 {
		problems = append(problems, base.FieldError{Field: "name", Text: "A saved reply has a name, of 120 characters at most."})
	}
	if len(m.Actions) == 0 || len(m.Actions) > 20 {
		problems = append(problems, base.FieldError{Field: "actions", Text: "A saved reply does 1 to 20 things."})
	}
	for i, a := range m.Actions {
		at := fmt.Sprintf("actions.%d", i)
		switch a.Do {
		case "text":
			if strings.TrimSpace(a.Text) == "" || len(a.Text) > 32<<10 {
				problems = append(problems, base.FieldError{Field: at, Text: "Its text has words, under 32 KB."})
			} else if _, err := e.MergeParts(c, o, a.Text); err != nil {
				problems = append(problems, base.FieldError{Field: at, Text: err.Error()})
			}
		case "set":
			if len(a.Values) == 0 {
				problems = append(problems, base.FieldError{Field: at, Text: "Say which fields it sets."})
			}
			for name, value := range a.Values {
				f := o.Field(name)
				if f == nil || f.Column == "" || f.ReadOnly || name == "owner_id" || name == "owner_team_id" {
					problems = append(problems, base.FieldError{Field: at, Text: fmt.Sprintf("Cases have no field called %s that a saved reply sets.", name)})
				} else if _, err := c.Value(f, value, true); err != nil {
					problems = append(problems, base.FieldError{Field: at, Text: f.Label + ": " + err.Error()})
				}
			}
		case "tag":
			if strings.TrimSpace(a.Tag) == "" {
				problems = append(problems, base.FieldError{Field: at, Text: "Name the tag."})
			}
		case "assign":
			if a.User == nil && a.Team == nil {
				problems = append(problems, base.FieldError{Field: at, Text: "Say whom it gives the case to: a person, a team, or both."})
			}
		case "template":
			if a.Template == nil || e.Exists(ctx, e.DB(), `SELECT 1 FROM email_template WHERE id = ? AND (user_id = ? OR user_id IS NULL OR folder_id IS NOT NULL)`, *a.Template, v.ID) != nil {
				problems = append(problems, base.FieldError{Field: at, Text: "Pick one of your templates or a shared one."})
			}
		default:
			problems = append(problems, base.FieldError{Field: at, Text: "A step inserts text or a template, sets fields, tags or assigns."})
		}
	}
	if m.Whose == "team" && (m.Team == nil || !v.Admin) {
		problems = append(problems, base.FieldError{Field: "team_id", Text: "Say which team's it is."})
	}
	if len(problems) > 0 {
		return 0, &base.Error{Status: 400, Fields: problems}
	}
	var user, team any
	switch m.Whose {
	case "mine":
		user = v.ID
	case "team":
		team = *m.Team
	}
	raw, _ := json.Marshal(m.Actions)
	id := m.ID
	err := e.write(ctx, v, func(w *work) error {
		for _, a := range m.Actions {
			if a.User != nil {
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM _user WHERE id = ? AND gone_at IS NULL`, *a.User).Scan(new(int64)); err != nil {
					return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "actions", Text: "Give it to someone who may open the CRM."}}})
				}
			}
			if a.Team != nil {
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM _group WHERE id = ?`, *a.Team).Scan(new(int64)); err != nil {
					return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "actions", Text: "There's no such team."}}})
				}
			}
		}
		if id == 0 {
			return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO macro (name, user_id, team_id, actions, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
				m.Name, user, team, string(raw), w.Now, w.Now).Scan(&id)
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE macro SET name = ?, user_id = ?, team_id = ?, actions = ?, updated_at = ? WHERE id = ? AND is_active = 1 AND (user_id = ? OR ?)`,
			m.Name, user, team, string(raw), w.Now, id, v.ID, v.Admin)
		if n, _ := res.RowsAffected(); err == nil && n == 0 {
			return base.Refuse(404, "There's no such saved reply, or it isn't yours to change.")
		}
		return err
	})
	return id, err
}

// RemoveMacro switches a saved reply off: its owner's, or any for an Admin.
func (e *Engine) RemoveMacro(ctx context.Context, v *base.Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return base.Refuse(403, "Only someone signed in removes saved replies.")
	}
	return e.write(ctx, v, func(w *work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE macro SET is_active = 0, updated_at = ? WHERE id = ? AND is_active = 1 AND (user_id = ? OR ?)`, w.Now, id, v.ID, v.Admin)
		if n, _ := res.RowsAffected(); err == nil && n == 0 {
			return base.Refuse(404, "There's no such saved reply, or it isn't yours to remove.")
		}
		return err
	})
}

// Applied is what a saved reply would do to a case: its text with the case's merge fields
// filled in, and what it sets, tags and assigns when the reply box is submitted with it.
type Applied struct {
	Text   string         `json:"text"`
	Values map[string]any `json:"values"`
	Tags   []string       `json:"tags"`
	User   *int64         `json:"owner_id"`
	Team   *int64         `json:"owner_team_id"`
}

// ApplyMacro shows a saved reply on a case the viewer may read, writing nothing.
func (e *Engine) ApplyMacro(ctx context.Context, v *base.Viewer, id, macro int64) (*Applied, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Only someone signed in has saved replies.")
	}
	m, err := e.macro(ctx, e.DB(), v, macro)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	o := c.ByName["case"]
	on := e.OnRecord(ctx, c, v, o, id)
	out := &Applied{Values: map[string]any{}, Tags: []string{}}
	var text []string
	for _, a := range m.Actions {
		if a.Do == "template" {
			var body string
			if err := e.DB().QueryRowContext(ctx, `SELECT body FROM email_template WHERE id = ?`, *a.Template).Scan(&body); err != nil {
				return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(409, "The template this saved reply inserts was removed."))
			}
			a.Do, a.Text = "text", body
		}
		switch a.Do {
		case "text":
			parts, err := e.MergeParts(c, o, a.Text)
			if err != nil {
				return nil, err
			}
			var b strings.Builder
			for _, p := range parts {
				if p.Formula == nil {
					b.WriteString(p.Text)
					continue
				}
				got, err := p.Formula.Eval(on)
				if err != nil {
					return nil, err
				}
				if got != nil {
					b.WriteString(fmt.Sprint(got))
				}
			}
			text = append(text, b.String())
		case "set":
			for k, x := range a.Values {
				out.Values[k] = x
			}
		case "tag":
			out.Tags = append(out.Tags, a.Tag)
		case "assign":
			out.User, out.Team = a.User, a.Team
		}
	}
	out.Text = strings.Join(text, "\n\n")
	return out, nil
}
