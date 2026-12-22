package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Need is a field a record must have filled in to be moved to a stage. One that does not
// block only reminds.
type Need struct {
	Field    string `json:"field"`
	Blocking bool   `json:"is_blocking"`
}

// Needs are what a move to a stage asks for: its own, and the blocking ones of the stages
// before it in the pipeline, unless it is lost, which asks only its own.
func (p *Pipeline) Needs(st *Stage) []Need {
	var out []Need
	seen := map[string]bool{}
	add := func(n Need) {
		if !seen[n.Field] {
			seen[n.Field], out = true, append(out, n)
		}
	}
	if st.Category != "lost" {
		for _, before := range p.Stages {
			if before == st {
				break
			}
			for _, n := range before.Needs {
				if n.Blocking && before.Category != "lost" {
					add(n)
				}
			}
		}
	}
	for _, n := range st.Needs {
		add(n)
	}
	return out
}

// loadNeeds reads what each stage needs and the fields each pipeline shows.
func (c *Catalog) loadNeeds(ctx context.Context, db Queryer) error {
	rows, err := Table(ctx, db, `SELECT stage_id, field_id, is_blocking FROM stage_field ORDER BY stage_id, is_blocking DESC, field_id`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if st, f := c.StageByID[Num(r["stage_id"])], c.FieldByID[Num(r["field_id"])]; st != nil && f != nil && f.RemovedAt == "" {
			st.Needs = append(st.Needs, Need{f.Name, Num(r["is_blocking"]) == 1})
		}
	}
	if rows, err = Table(ctx, db, `SELECT pipeline_id, field_id FROM pipeline_field ORDER BY pipeline_id, position, field_id`); err != nil {
		return err
	}
	for _, r := range rows {
		for _, p := range c.Pipelines {
			if f := c.FieldByID[Num(r["field_id"])]; p.ID == Num(r["pipeline_id"]) && f != nil && f.RemovedAt == "" {
				p.Fields = append(p.Fields, f.Name)
			}
		}
	}
	return nil
}

// PipelineSpec is a pipeline as Setup saves it: the whole of it, its stages in order. A
// stage left out is deleted, unless records are in it: then it is to be switched off.
type PipelineSpec struct {
	ID      int64       `json:"id"`
	Object  string      `json:"object"`
	Name    string      `json:"name"`
	Default bool        `json:"is_default"`
	Active  *bool       `json:"is_active"`
	Stages  []StageSpec `json:"stages"`
	Fields  []string    `json:"fields"`
}

type StageSpec struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Probability *int64 `json:"probability"`
	Forecast    string `json:"forecast_category"`
	Guidance    string `json:"guidance"`
	Color       string `json:"color"`
	Active      *bool  `json:"is_active"`
	StallDays   *int64 `json:"stall_days"`
	Needs       []Need `json:"needs"`
}

func yes(b *bool) bool { return b == nil || *b }

// pipelineSaid is a pipeline as the audit keeps it, before and after: its name, whether it
// is on, and each stage with its chance and the fields it needs.
type pipelineSaid struct {
	Name   string      `json:"name"`
	Active bool        `json:"is_active"`
	Stages []stageSaid `json:"stages"`
}

type stageSaid struct {
	Name        string   `json:"name"`
	Probability *int64   `json:"probability,omitempty"`
	Category    string   `json:"category"`
	Active      bool     `json:"is_active"`
	Needs       []string `json:"needs"`
}

// SavePipeline makes a pipeline or changes one, for an Admin, and answers its id.
func (e *Engine) SavePipeline(ctx context.Context, v *Viewer, in PipelineSpec) (id int64, err error) {
	operation := map[bool]string{true: "made", false: "changed"}[in.ID == 0]
	err = e.ChangeAs(ctx, v, "pipeline", operation, func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(in.Object)
		if err != nil {
			return "", nil, err
		}
		var staged *Field
		for _, f := range o.Fields {
			if f.Type == "stage" && staged == nil {
				staged = f
			}
		}
		if staged == nil {
			return "", nil, Refuse(400, "%s have no stages.", o.Plural)
		}
		if strings.TrimSpace(in.Name) == "" || len(in.Stages) == 0 {
			return "", nil, Refuse(400, "A pipeline needs a name and at least one stage.")
		}
		exec := func(query string, args ...any) error {
			_, err := tx.ExecContext(ctx, query, args...)
			if err != nil && strings.Contains(err.Error(), "constraint failed") {
				return Refuse(400, "%s: two stages share a name, or a stage's category, probability or forecast category is not one it can have.", in.Name)
			}
			return err
		}
		if in.Default {
			if err := exec(`UPDATE pipeline SET is_default = 0 WHERE object_id = ?`, o.ID); err != nil {
				return "", nil, err
			}
		}
		id = in.ID
		if id == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO pipeline (object_id, name, position, is_default, is_active)
				VALUES (?1, ?2, (SELECT coalesce(max(position), 0) + 1 FROM pipeline WHERE object_id = ?1), ?3, ?4) RETURNING id`, o.ID, in.Name, in.Default, yes(in.Active)).Scan(&id)
		} else {
			var res sql.Result
			if res, err = tx.ExecContext(ctx, `UPDATE pipeline SET name = ?, is_active = ?, is_default = is_default OR ? WHERE id = ? AND object_id = ?`,
				in.Name, yes(in.Active), in.Default, id, o.ID); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					return "", nil, Refuse(404, "%s have no pipeline %d.", o.Plural, id)
				}
			}
		}
		if err != nil {
			return "", nil, Refuse(400, "%s already have a pipeline called %s.", o.Plural, in.Name)
		}
		field := func(name string) (*Field, error) {
			if f := o.byName[name]; f != nil && f.Column != "" {
				return f, nil
			}
			return nil, Refuse(400, "%s have no field called %s to ask for.", o.Plural, name)
		}
		// Each stage's name is put aside first, so two stages may swap names.
		if err := exec(`UPDATE stage SET name = '~' || id WHERE pipeline_id = ?`, id); err != nil {
			return "", nil, err
		}
		kept := []string{}
		for i, st := range in.Stages {
			if st.StallDays != nil && (*st.StallDays < 1 || *st.StallDays > 365) {
				return "", nil, Refuse(400, "%s: a deal stalls after 1 to 365 days in a stage.", st.Name)
			}
			if st.ID == 0 {
				err = tx.QueryRowContext(ctx, `INSERT INTO stage (pipeline_id, name, position, category, probability, forecast_category, guidance, color, is_active, stall_days)
					VALUES (?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?) RETURNING id`, id, st.Name, i+1, st.Category, st.Probability, st.Forecast, st.Guidance, st.Color, yes(st.Active), st.StallDays).Scan(&st.ID)
				if err != nil {
					return "", nil, Refuse(400, "%s: two stages share a name, or a stage's category, probability or forecast category is not one it can have.", in.Name)
				}
			} else if err := exec(`UPDATE stage SET name = ?, position = ?, category = ?, probability = ?, forecast_category = nullif(?, ''), guidance = ?, color = ?, is_active = ?, stall_days = ?
				WHERE id = ? AND pipeline_id = ?`, st.Name, i+1, st.Category, st.Probability, st.Forecast, st.Guidance, st.Color, yes(st.Active), st.StallDays, st.ID, id); err != nil {
				return "", nil, err
			}
			kept = append(kept, fmt.Sprint(st.ID))
			if err := exec(`DELETE FROM stage_field WHERE stage_id = ?`, st.ID); err != nil {
				return "", nil, err
			}
			for _, n := range st.Needs {
				f, err := field(n.Field)
				if err != nil {
					return "", nil, err
				}
				if err := exec(`INSERT OR REPLACE INTO stage_field (stage_id, field_id, is_blocking) VALUES (?, ?, ?)`, st.ID, f.ID, n.Blocking); err != nil {
					return "", nil, err
				}
			}
		}
		var gone []int64
		err = Each(ctx, tx, fmt.Sprintf(`SELECT id FROM stage WHERE pipeline_id = ? AND id NOT IN (%s)`, strings.Join(kept, ", ")), []any{id}, func(rows *sql.Rows) error {
			var one int64
			gone = append(gone, one)
			return rows.Scan(&gone[len(gone)-1])
		})
		if err != nil {
			return "", nil, err
		}
		for _, st := range gone {
			var used int
			if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s WHERE %s = ? LIMIT 1)`, Ident(o.Table), Ident(staged.Column)), st).Scan(&used); err != nil {
				return "", nil, err
			}
			if used > 0 {
				return "", nil, Refuse(400, "%s has records in a stage left out: switch that stage off instead.", in.Name)
			}
			if err := exec(`DELETE FROM stage WHERE id = ?`, st); err != nil {
				return "", nil, err
			}
		}
		if err := exec(`DELETE FROM pipeline_field WHERE pipeline_id = ?`, id); err != nil {
			return "", nil, err
		}
		for i, name := range in.Fields {
			f, err := field(name)
			if err != nil {
				return "", nil, err
			}
			if err := exec(`INSERT OR REPLACE INTO pipeline_field (pipeline_id, field_id, position) VALUES (?, ?, ?)`, id, f.ID, i+1); err != nil {
				return "", nil, err
			}
		}
		var defaults int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM pipeline WHERE object_id = ? AND is_default = 1`, o.ID).Scan(&defaults); err != nil || defaults == 0 {
			return "", nil, CmpErr(err, Refuse(400, "%s need a default pipeline: make this one the default, or keep another.", o.Plural))
		}
		now := pipelineSaid{in.Name, yes(in.Active), []stageSaid{}}
		for _, st := range in.Stages {
			said := stageSaid{st.Name, st.Probability, st.Category, yes(st.Active), []string{}}
			for _, n := range st.Needs {
				said.Needs = append(said.Needs, n.Field)
			}
			now.Stages = append(now.Stages, said)
		}
		detail := map[string]any{"now": now}
		for _, p := range c.Pipelines {
			if p.ID == in.ID {
				was := pipelineSaid{p.Name, p.Active, []stageSaid{}}
				for _, st := range p.Stages {
					said := stageSaid{st.Name, st.Probability, st.Category, st.Active, []string{}}
					for _, n := range st.Needs {
						said.Needs = append(said.Needs, n.Field)
					}
					was.Stages = append(was.Stages, said)
				}
				detail["was"] = was
			}
		}
		return o.Name + "." + in.Name, detail, nil
	})
	return id, err
}

// Span is a stretch of time a record spent in one stage; To is blank while it is there.
type Span struct {
	Stage int64   `json:"stage_id"`
	From  string  `json:"from"`
	To    string  `json:"to,omitempty"`
	Days  float64 `json:"days"`
}

// Path is the stages a record has been in, in order, and how long it spent in each, from
// the history of its stage field: one statement. Nothing when that field is hidden from the
// viewer, or the object has none.
func (e *Engine) Path(ctx context.Context, v *Viewer, object string, id int64) ([]Span, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	spans := []Span{}
	f := StageOf(c.ByName[object])
	if f == nil || e.Access.Field(v, f) == "hidden" {
		return spans, nil
	}
	query, args := PathSQL(c.ByName[object], f, id)
	now := e.Now()
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var stage string
		var from string
		var to sql.NullString
		if err := rows.Scan(&stage, &from, &to); err != nil {
			return err
		}
		n, _ := strconv.ParseInt(stage, 10, 64)
		began, _ := time.Parse(Stamp, from)
		ended := now
		if to.Valid {
			ended, _ = time.Parse(Stamp, to.String)
		}
		spans = append(spans, Span{n, from, to.String, float64(int(ended.Sub(began).Hours()/24*10)) / 10})
		return nil
	})
	return spans, err
}

func StageOf(o *Object) *Field {
	for _, f := range o.Fields {
		if f.Type == "stage" {
			return f
		}
	}
	return nil
}

// pathSQL is the statement for a record's path: the stage it was made in (the first change's
// old value, or where it is if it never moved), then each change, by the record's history.
func PathSQL(o *Object, f *Field, id int64) (string, []any) {
	return fmt.Sprintf(`SELECT stage, at, lead(at) OVER (ORDER BY at, n) FROM (
		SELECT 0 AS n, r.created_at AS at, coalesce((SELECT h.old_value FROM field_history h WHERE h.record_id = r.id AND +h.field_id = ?2 ORDER BY h.changed_at, h.id LIMIT 1), t.%s) AS stage
		FROM record r JOIN %s t ON t.id = r.id WHERE r.id = ?1
		UNION ALL SELECT h.id, h.changed_at, h.new_value FROM field_history h WHERE h.record_id = ?1 AND +h.field_id = ?2) ORDER BY at, n`, Ident(f.Column), Ident(o.Table)), []any{id, f.ID}
}
