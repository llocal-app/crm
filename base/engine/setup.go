package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

type Waiting struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Object    string `json:"object"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	Type      string `json:"type,omitempty"`
	RemovedAt string `json:"removed_at"`
	GoesAt    string `json:"goes_at"`
}

func (e *Engine) Removed(ctx context.Context, v *Viewer) ([]Waiting, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	goes := map[string]string{}
	err := Each(ctx, e.db, `SELECT kind || ':' || about, run_at FROM job WHERE kind IN ('drop_field', 'drop_object')`, nil, func(rows *sql.Rows) error {
		var job, at string
		err := rows.Scan(&job, &at)
		goes[job] = at
		return err
	})
	out := []Waiting{}
	for _, o := range c.Objects {
		if o.RemovedAt != "" {
			out = append(out, Waiting{o.ID, "object", o.Name, o.Name, o.Plural, "", o.RemovedAt, goes[fmt.Sprint("drop_object:", o.ID)]})
		}
	}
	for _, f := range c.gone {
		if f.Object.RemovedAt != "" {
			continue
		}
		object := f.Object.Name
		if f.onlyFor != 0 {
			object = c.ByID[f.onlyFor].Name
		}
		out = append(out, Waiting{f.ID, "field", object, f.Name, f.Label, f.Type, f.RemovedAt, goes[fmt.Sprint("drop_field:", f.ID)]})
	}
	slices.SortStableFunc(out, func(a, b Waiting) int { return strings.Compare(b.RemovedAt, a.RemovedAt) })
	return out, err
}

type Checked struct {
	Gives    string `json:"gives,omitempty"`
	Pos      int    `json:"pos,omitempty"`
	Error    string `json:"error,omitempty"`
	Sample   any    `json:"sample,omitempty"`
	SampleOf string `json:"sample_of,omitempty"`
}

var typeNames = map[formula.Type]string{formula.Number: "number", formula.Text: "text", formula.Date: "date", formula.DateTime: "datetime",
	formula.Checkbox: "checkbox", formula.ID: "text"}

func (e *Engine) CheckFormula(v *Viewer, object, source, what string, rule bool) (*Checked, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	at := Place{Object: o.Name, User: true, Before: rule}
	if rule {
		what = "checkbox"
	}
	said := func(err error) (*Checked, error) {
		var wrong *formula.Error
		if errors.As(err, &wrong) {
			return &Checked{Pos: wrong.Pos, Error: wrong.Text}, nil
		}
		return &Checked{Error: err.Error()}, nil
	}
	parsed, err := c.Formula(source, at)
	if err != nil {
		return said(err)
	}
	if want := gives[what]; want != 0 && parsed.Gives() != want {
		at.Gives = want
		_, err := c.Formula(source, at)
		return said(err)
	}
	return &Checked{Gives: typeNames[parsed.Gives()]}, nil
}

func (e *Engine) TryRule(ctx context.Context, v *Viewer, object, criteria string, id int64) (bool, error) {
	if err := OnlyAdmin(v); err != nil {
		return false, err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return false, err
	}
	parsed, err := c.Formula(criteria, Place{Object: o.Name, Gives: Checkbox, Before: true, User: true})
	if err != nil {
		return false, &Error{Status: 400, Text: err.Error()}
	}
	row, err := e.StoredRow(ctx, c, v, o, id)
	if err == sql.ErrNoRows {
		return false, Refusing(404, i18n.T("setup.none_to_try", "There's no {object} {id} to try it on.", "object", strings.ToLower(o.Label), "id", fmt.Sprint(id)))
	} else if err != nil {
		return false, err
	}
	broken, err := parsed.Eval(e.OnRow(ctx, e.db, c, v, o, row, row))
	return broken == true, err
}

func (o *Object) rules() []*Rule {
	if o.base == nil {
		return o.Rules
	}
	return append(slices.Clone(o.base.Rules), o.Rules...)
}

type Owed struct {
	*Rule
	Met bool
}

func (e *Engine) Hides(v *Viewer, o *Object, r *Rule) bool {
	c := e.Catalog()
	if f := o.Field(r.Field); f != nil && e.Access.Field(v, f) == "hidden" {
		return true
	}
	if r.criteria == nil {
		return false
	}
	return slices.ContainsFunc(r.criteria.Names(), func(n formula.Name) bool {
		on := c.ByName[n.Object]
		return on != nil && on.byName[n.Field] != nil && e.Access.Field(v, on.byName[n.Field]) == "hidden"
	})
}

func (e *Engine) Owing(ctx context.Context, v *Viewer, object string, id int64, field string) (func(to any) ([]Owed, error), error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	row, err := e.StoredRow(ctx, c, v, o, id)
	if err != nil {
		return nil, err
	}
	return func(to any) ([]Owed, error) {
		var out []Owed
		for _, r := range o.rules() {
			if !r.Active || r.criteria == nil {
				continue
			}
			var err error
			refuses := func(values ...any) bool {
				with := maps.Clone(row)
				for i := 0; i < len(values); i += 2 {
					with[values[i].(string)] = values[i+1]
				}
				broken, failed := r.criteria.Eval(e.OnRow(ctx, e.db, c, v, o, with, row))
				err = cmp.Or(err, failed)
				return broken == true
			}
			now := refuses(field, to)
			about := now || r.Field != "" && refuses(field, to, r.Field, nil) && !refuses(field, nil, r.Field, nil)
			if err != nil {
				return nil, fmt.Errorf("the rule %s: %w", r.Name, err)
			}
			if about {
				out = append(out, Owed{r, !now})
			}
		}
		return out, nil
	}, nil
}

func (e *Engine) MayChange(ctx context.Context, v *Viewer, object string, id int64) bool {
	o, err := e.Catalog().Object(object)
	if err != nil {
		return false
	}
	query, args, keys := e.RowSQL(e.Catalog(), v, o, id, "change")
	into := make([]any, len(keys))
	for i := range into {
		into[i] = new(any)
	}
	return e.db.QueryRowContext(ctx, query, args...).Scan(into...) == nil
}

func (e *Engine) StoredRow(ctx context.Context, c *Catalog, v *Viewer, o *Object, id int64) (map[string]any, error) {
	query, args, keys := e.RowSQL(c, v, o, id, "read")
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := e.db.QueryRowContext(ctx, query, args...).Scan(into...); err != nil {
		return nil, err
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	return row, nil
}

func (e *Engine) Sample(ctx context.Context, v *Viewer, object, source string, checked *Checked) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil || checked.Error != "" {
		return nil
	}
	parsed, err := c.Formula(source, Place{Object: o.Name, User: true})
	if err != nil {
		return nil
	}
	last, err := e.List(ctx, v, Query{Object: o.Name, Fields: []string{"id"}, Sort: []string{"-updated_at"}, Limit: 1})
	if err != nil || len(last.Records) == 0 {
		return nil
	}
	id := Num(last.Records[0]["id"])
	row, err := e.StoredRow(ctx, c, v, o, id)
	if err != nil {
		return nil
	}
	value, err := parsed.Eval(e.OnRow(ctx, e.db, c, v, o, row, row))
	if err != nil || value == nil {
		return nil
	}
	var name string
	e.db.QueryRowContext(ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&name)
	checked.Sample, checked.SampleOf = value, e.Called(v, o, name)
	return nil
}

func (e *Engine) SaveSections(ctx context.Context, v *Viewer, object string, sections []Section) error {
	return e.ChangeAs(ctx, v, "sections", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		if !o.Stored() {
			return "", nil, Refusing(400, i18n.T("setup.no_sections", "{plural} have no page of sections.", "plural", o.Plural))
		}
		placed, labels := map[string]bool{}, map[string]bool{}
		for _, s := range sections {
			if strings.TrimSpace(s.Label) == "" || labels[strings.ToLower(s.Label)] {
				return "", nil, Refusing(400, i18n.T("setup.section_name", "Each section has a name of its own."))
			}
			labels[strings.ToLower(s.Label)] = true
			for _, name := range s.Fields {
				if o.byName[name] == nil || placed[name] {
					return "", nil, Refusing(400, i18n.T("setup.section_field", "{plural} have no field {name} to place, or it is placed twice.", "plural", o.Plural, "name", name))
				}
				placed[name] = true
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM _section WHERE object_id = ?`, o.ID); err != nil {
			return "", nil, err
		}
		for i, s := range sections {
			var id int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO _section (object_id, label, position) VALUES (?, ?, ?) RETURNING id`, o.ID, strings.TrimSpace(s.Label), i+1).Scan(&id); err != nil {
				return "", nil, err
			}
			for j, name := range s.Fields {
				if _, err := tx.ExecContext(ctx, `INSERT INTO _section_field (section_id, field_id, position) VALUES (?, ?, ?)`, id, o.byName[name].ID, j+1); err != nil {
					return "", nil, err
				}
			}
		}
		return o.Name, map[string]any{"was": o.Sections, "now": sections}, nil
	})
}

type CompanySettings struct {
	Name        string   `json:"name"`
	Currency    string   `json:"currency"`
	Digits      int      `json:"currency_digits"`
	Zone        string   `json:"time_zone"`
	FiscalMonth int      `json:"fiscal_year_month"`
	QuoteTerms  string   `json:"quote_terms"`
	Hours       []Hours  `json:"hours"`
	Language    string   `json:"language,omitempty"`
	Languages   []string `json:"languages,omitempty"`
	WeekStart   *int     `json:"week_start,omitempty"`
	Documents
	HasLogo bool `json:"has_logo"`
}

type Documents struct {
	Address   string  `json:"document_address"`
	Phone     string  `json:"document_phone"`
	Email     string  `json:"document_email"`
	TaxNumber string  `json:"document_tax_number"`
	TaxRate   float64 `json:"tax_rate"`
}

type Hours struct {
	Weekday int `json:"weekday"`
	From    int `json:"from_minute"`
	To      int `json:"to_minute"`
}

func (e *Engine) Company(ctx context.Context, v *Viewer) (*CompanySettings, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	co := e.Catalog().Company
	s := &CompanySettings{Name: co.Name, Currency: co.Currency, Digits: co.Digits, Zone: co.Zone, FiscalMonth: co.FiscalMonth, Hours: []Hours{}, Language: co.Language, Languages: co.Languages, WeekStart: &co.WeekStart}
	if err := e.db.QueryRowContext(ctx, `SELECT quote_terms, document_address, document_phone, document_email, document_tax_number, tax_rate / 100.0, logo IS NOT NULL FROM company`).
		Scan(&s.QuoteTerms, &s.Address, &s.Phone, &s.Email, &s.TaxNumber, &s.TaxRate, &s.HasLogo); err != nil {
		return nil, err
	}
	return s, Each(ctx, e.db, `SELECT i.weekday, i.from_minute, i.to_minute FROM company c JOIN business_hours_interval i ON i.business_hours_id = c.business_hours_id
		ORDER BY i.weekday, i.from_minute`, nil, func(rows *sql.Rows) error {
		var h Hours
		err := rows.Scan(&h.Weekday, &h.From, &h.To)
		s.Hours = append(s.Hours, h)
		return err
	})
}

func (e *Engine) LearnZone(ctx context.Context, v *Viewer, zone string) error {
	s, err := e.Company(ctx, v)
	if err != nil || !e.Catalog().Company.ZoneUnset {
		return err
	}
	s.Zone = zone
	return e.SetCompany(ctx, v, *s)
}

func (e *Engine) SetCompany(ctx context.Context, v *Viewer, s CompanySettings) error {
	was, err := e.Company(ctx, v)
	if err != nil {
		return err
	}
	return e.ChangeAs(ctx, v, "company", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		s.Currency = strings.ToUpper(strings.TrimSpace(s.Currency))
		if _, err := time.LoadLocation(s.Zone); err != nil || s.Zone == "" || s.Zone == "Local" {
			return "", nil, RefusingOn("time_zone", i18n.T("company.zone", "A time zone is a name like America/Denver."))
		}
		if len(s.Currency) != 3 || strings.Trim(s.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return "", nil, RefusingOn("currency", i18n.T("company.currency", "A currency is its three letters, like USD."))
		}
		if s.FiscalMonth == 0 {
			s.FiscalMonth = was.FiscalMonth
		}
		if s.FiscalMonth < 1 || s.FiscalMonth > 12 {
			return "", nil, RefusingOn("fiscal_year_month", i18n.T("company.fiscal_month", "A year starts in a month, 1 to 12."))
		}
		if len(s.QuoteTerms) > 20000 {
			return "", nil, RefusingOn("quote_terms", i18n.T("company.terms", "Terms are under 20,000 letters."))
		}
		s.Address, s.Phone, s.Email, s.TaxNumber = strings.TrimSpace(s.Address), strings.TrimSpace(s.Phone), strings.TrimSpace(s.Email), strings.TrimSpace(s.TaxNumber)
		for _, f := range []struct {
			name, value string
			most        int
		}{{"document_address", s.Address, 500}, {"document_phone", s.Phone, 40}, {"document_email", s.Email, 254}, {"document_tax_number", s.TaxNumber, 60}} {
			if len(f.value) > f.most {
				return "", nil, RefusingOn(f.name, i18n.T("company.document_long", "Keep it under {n, number} characters.", "n", f.most))
			}
		}
		if s.TaxRate < 0 || s.TaxRate > 100 || math.Round(s.TaxRate*100) != s.TaxRate*100 {
			return "", nil, RefusingOn("tax_rate", i18n.T("company.tax_rate_form", "A tax rate is a percent from 0 to 100, to two places: 8.81."))
		}
		if s.Email != "" && !EmailForm.MatchString(s.Email) {
			return "", nil, RefusingOn("document_email", i18n.T("company.document_email", "An email is an address like sales@example.com."))
		}
		s.Language, s.WeekStart = cmp.Or(s.Language, was.Language), cmp.Or(s.WeekStart, was.WeekStart)
		if s.Languages == nil {
			s.Languages = was.Languages
		}
		for _, l := range s.Languages {
			if !i18n.Has(l) || l == i18n.Pseudo || l == i18n.Mirror {
				return "", nil, RefusingOn("languages", i18n.T("company.no_words", "{app, upper} has no words in {language} yet.", "language", l))
			}
		}
		if !slices.Contains(s.Languages, s.Language) {
			return "", nil, RefusingOn("language", i18n.T("company.language", "The company's language is one of those it offers."))
		}
		if *s.WeekStart < 0 || *s.WeekStart > 7 {
			return "", nil, RefusingOn("week_start", i18n.T("company.week", "A week starts on a day from 1, Monday, to 7, Sunday, or 0 for as each person's language has it."))
		}
		languages, _ := json.Marshal(s.Languages)
		for _, h := range s.Hours {
			if h.Weekday < 0 || h.Weekday > 6 || h.From < 0 || h.To > 1440 || h.To <= h.From {
				return "", nil, RefusingOn("hours", i18n.T("company.hours_order", "Each day's hours end after they start."))
			}
		}
		var hours sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT business_hours_id FROM company`).Scan(&hours); err != nil {
			return "", nil, err
		}
		week := slices.Clone(s.Hours)
		slices.SortFunc(week, func(a, b Hours) int { return cmp.Or(a.Weekday-b.Weekday, a.From-b.From) })
		moved := !slices.Equal(week, was.Hours) || s.Zone != was.Zone
		if !hours.Valid {
			if err := tx.QueryRowContext(ctx, `INSERT INTO business_hours (name, time_zone) VALUES ('Company', ?) RETURNING id`, s.Zone).Scan(&hours.Int64); err != nil {
				return "", nil, err
			}
		}
		for _, step := range [][]any{
			{`UPDATE company SET name = ?, currency = ?, time_zone = ?, fiscal_year_month = ?, quote_terms = ?, business_hours_id = ?, language = ?, languages = ?, week_start = nullif(?, 0),
				document_address = ?, document_phone = ?, document_email = ?, document_tax_number = ?, tax_rate = ?, updated_at = ?, updated_by = nullif(?, 0)`,
				strings.TrimSpace(s.Name), s.Currency, s.Zone, s.FiscalMonth, strings.TrimSpace(s.QuoteTerms), hours.Int64, s.Language, string(languages), *s.WeekStart,
				s.Address, s.Phone, s.Email, s.TaxNumber, int64(math.Round(s.TaxRate * 100)), e.Stamp(), v.ID},
			{`UPDATE business_hours SET time_zone = ? WHERE id = ? AND time_zone = ?`, s.Zone, hours.Int64, was.Zone},
		} {
			if _, err := tx.ExecContext(ctx, step[0].(string), step[1:]...); err != nil {
				return "", nil, err
			}
		}
		s.Digits = was.Digits
		if !moved {
			return "company", map[string]any{"was": was, "now": s}, nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM business_hours_interval WHERE business_hours_id = ?`, hours.Int64); err != nil {
			return "", nil, err
		}
		for _, h := range s.Hours {
			if _, err := tx.ExecContext(ctx, `INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (?, ?, ?, ?)`, hours.Int64, h.Weekday, h.From, h.To); err != nil {
				return "", nil, RefusingOn("hours", i18n.T("company.hours_twice", "Two of a day's hours start at the same minute."))
			}
		}
		if err := e.Queue(ctx, tx, "sla_again", strconv.FormatInt(hours.Int64, 10), e.Now()); err != nil {
			return "", nil, err
		}
		return "company", map[string]any{"was": was, "now": s}, nil
	})
}

type Conversion struct {
	InPlace  bool     `json:"in_place"`
	Values   int64    `json:"values"`
	Lost     int64    `json:"lost"`
	Examples []Sample `json:"examples"`
	Picks    []string `json:"picklist_values,omitempty"`
}

type Sample struct {
	Value any   `json:"value"`
	Count int64 `json:"count"`
}

var (
	retypes = []string{"text", "long_text", "email", "phone", "url", "number", "currency", "percent", "date", "datetime", "checkbox", "picklist", "multi_picklist"}
	inPlace = map[string][]string{"text": {"long_text"}, "email": {"text", "long_text"}, "phone": {"text", "long_text"}, "url": {"text", "long_text"},
		"picklist": {"text", "long_text"}, "number": {"percent"}, "percent": {"number"}}
	texty = []string{"text", "long_text", "email", "phone", "url", "picklist", "multi_picklist"}
)

func (e *Engine) retype(ctx context.Context, q Queryer, c *Catalog, object, name string, spec FieldSpec) (*Field, *Field, error) {
	o, err := c.Object(object)
	if err != nil {
		return nil, nil, err
	}
	f := o.byName[name]
	switch {
	case f == nil || !f.Custom || f.Column == "" || !slices.Contains(retypes, f.Type):
		return nil, nil, Refusing(400, i18n.T("field.retype_custom", "Only a custom field that holds what people type changes type, and {plural} have none called {name}.", "plural", o.Plural, "name", name))
	case !slices.Contains(retypes, spec.Type):
		return nil, nil, Refusing(400, i18n.T("field.retype_to", "A field changes to text, long text, email, phone, web address, number, money, percent, date, time, checkbox or picklist."))
	case spec.Type == f.Type:
		return nil, nil, Refusing(400, i18n.T("field.retype_same", "{field} is a {type} already.", "field", f.Label, "type", f.Type))
	}
	err = c.naming(ctx, q, f, func(h holder, _ [][2]int) error {
		return Refusing(400, i18n.T("field.in_formula", "{field} is named in the formula of {what}. Change that first.", "field", f.Label, "what", h.what))
	})
	if err != nil {
		return nil, nil, err
	}
	for _, other := range c.FieldByID {
		if r := other.Rollup; other.RemovedAt == "" && (other.valuesOf == f.ID || other.controlling == f || r != nil && (r.lookup == f || r.field == f)) {
			return nil, nil, Refusing(400, i18n.T("field.used_by", "{other} uses {field}. Remove that first.", "other", other.Label, "field", f.Label))
		}
	}
	to := &Field{Name: f.Name, Label: f.Label, Type: spec.Type, Values: spec.Values, Scale: spec.Scale, Column: f.Column, Object: f.Object, onlyFor: f.onlyFor}
	if strings.HasSuffix(spec.Type, "picklist") && len(to.Values) == 0 {
		err := Each(ctx, q, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE %[1]s IS NOT NULL AND %[1]s <> '' ORDER BY 1 LIMIT 1000`, Ident(f.Column), Ident(f.Object.Table)), nil, func(rows *sql.Rows) error {
			var raw any
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			text, err := c.carry(f, &Field{Type: "long_text"}, raw)
			if err != nil {
				return nil
			}
			ones := []string{Str(text)}
			if spec.Type == "multi_picklist" {
				ones = strings.Split(Str(text), ";")
			}
			for _, one := range ones {
				if one = strings.TrimSpace(one); one != "" && !strings.Contains(one, ";") && len(one) <= 255 && len(to.Values) < 200 && !slices.ContainsFunc(to.Values, func(v Value) bool { return v.Value == one }) {
					to.Values = append(to.Values, Value{Value: one, Label: one, Active: true})
				}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return f, to, nil
}

func (c *Catalog) carry(from, to *Field, raw any) (any, error) {
	scale := math.Pow10(c.Company.Digits)
	switch n := raw.(type) {
	case int64:
		if from.Type == "currency" {
			raw = float64(n) / scale
		} else if from.Type == "checkbox" {
			raw = map[bool]any{true: "Yes", false: raw}[slices.Contains(texty, to.Type)]
		}
	}
	switch {
	case to.Type == "currency":
		x, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(raw)), 64)
		if err != nil {
			return nil, Refusing(400, i18n.T("field.not_money", "not money"))
		}
		raw = int64(math.Round(x * scale))
	case from.Type == "datetime" && to.Type == "date" && len(Str(raw)) >= 10:
		raw = Str(raw)[:10]
	case from.Type == "date" && to.Type == "datetime":
		raw = Str(raw) + "T00:00:00Z"
	}
	if x, ok := raw.(float64); ok && slices.Contains(texty, to.Type) {
		raw = strconv.FormatFloat(x, 'f', -1, 64)
	}
	if s, ok := raw.(string); ok && !slices.Contains(texty, to.Type) {
		raw = strings.TrimSpace(s)
	}
	return c.parse(to, raw, false)
}

func (e *Engine) Conversion(ctx context.Context, v *Viewer, object, name string, spec FieldSpec) (*Conversion, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	f, to, err := e.retype(ctx, e.db, c, object, name, spec)
	if err != nil {
		return nil, err
	}
	out := &Conversion{InPlace: slices.Contains(inPlace[f.Type], spec.Type), Examples: []Sample{}}
	for _, v := range to.Values {
		out.Picks = append(out.Picks, v.Value)
	}
	where := Ident(f.Column) + " IS NOT NULL"
	if f.Type == "checkbox" {
		where = Ident(f.Column) + " <> 0"
	}
	if f.onlyFor != 0 {
		where += fmt.Sprintf(" AND id IN (SELECT id FROM record WHERE object_id = %d)", f.onlyFor)
	}
	err = Each(ctx, e.db, fmt.Sprintf(`SELECT %s, count(*) FROM %s WHERE %s GROUP BY 1 ORDER BY 2 DESC, 1`, Ident(f.Column), Ident(f.Object.Table), where), nil, func(rows *sql.Rows) error {
		var s Sample
		if err := rows.Scan(&s.Value, &s.Count); err != nil {
			return err
		}
		out.Values += s.Count
		if _, err := c.carry(f, to, s.Value); err != nil && !out.InPlace {
			out.Lost += s.Count
			if len(out.Examples) < 5 {
				out.Examples = append(out.Examples, s)
			}
		}
		return nil
	})
	return out, err
}

func (e *Engine) ChangeType(ctx context.Context, v *Viewer, object, name string, spec FieldSpec) error {
	return e.ChangeAs(ctx, v, "field", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		f, to, err := e.retype(ctx, tx, c, object, name, spec)
		if err != nil {
			return "", nil, err
		}
		target, detail := object+"."+name, map[string]any{"was": f.Type, "now": spec.Type}
		if slices.Contains(inPlace[f.Type], spec.Type) {
			_, err := tx.ExecContext(ctx, `UPDATE _field SET type = ? WHERE id = ?`, spec.Type, f.ID)
			return target, detail, err
		}
		taken := map[string]bool{}
		if err := Each(ctx, tx, `SELECT name FROM pragma_table_info(?)`, []any{f.Object.Table}, func(rows *sql.Rows) error {
			var col string
			err := rows.Scan(&col)
			taken[col] = true
			return err
		}); err != nil {
			return "", nil, err
		}
		col := f.Column
		for n := 2; taken[col]; n++ {
			col = fmt.Sprintf("%s_%d__c", strings.TrimSuffix(f.Name, "__c"), n)
		}
		if n, err := e.rows(ctx, tx, f.Object.Table, DropRows); err != nil {
			return "", nil, err
		} else if n > DropRows {
			return "", nil, Refusing(400, i18n.T("field.retype_many", "{plural} are over {n} records, too many to copy while you wait. Add a new field of the type, and fill it by an import.", "plural", f.Object.Plural, "n", DropRows))
		}
		unique := f.Unique && slices.Contains([]string{"text", "number", "email", "phone", "url"}, spec.Type)
		if _, err := tx.ExecContext(ctx, `UPDATE _field SET removed_at = ? WHERE id = ?`, e.Stamp(), f.ID); err != nil {
			return "", nil, err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO _field (object_id, name, column_name, alias, only_for_id, label, help, type, scale,
			is_required, is_unique, is_indexed, is_tracked, is_searchable, is_custom, created_at, created_by)
			SELECT object_id, name, ?, alias, only_for_id, label, help, ?, ?, is_required, ?, is_indexed, is_tracked, is_searchable, 1, ?, nullif(?, 0) FROM _field WHERE id = ? RETURNING id`,
			col, spec.Type, spec.Scale, unique, e.Stamp(), v.ID, f.ID).Scan(&id)
		if err != nil {
			return "", nil, err
		}
		to.ID, to.Column = id, col
		for n, value := range to.Values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO _picklist_value (field_id, value, label, position, color) VALUES (?, ?, ?, ?, ?)`,
				id, value.Value, cmp.Or(value.Label, value.Value), n+1, value.Color); err != nil {
				return "", nil, Refusing(400, i18n.T("field.picklist_values", "A picklist's values are each there once, with no ; in them."))
			}
		}
		steps := []string{fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, Ident(f.Object.Table), Ident(col), columnType[spec.Type])}
		for _, t := range []string{"_section_field", "field_access", "stage_field", "pipeline_field", "field_history", "field_span"} {
			steps = append(steps, fmt.Sprintf(`UPDATE %s SET field_id = %d WHERE field_id = %d`, t, id, f.ID))
		}
		if err := run(ctx, tx, append(steps, indexes(f.Object.Table, col, f.Indexed, unique)...)...); err != nil {
			return "", nil, err
		}
		type pair struct {
			id    int64
			value any
		}
		var held []pair
		err = Each(ctx, tx, fmt.Sprintf(`SELECT id, %s FROM %s WHERE %[1]s IS NOT NULL`, Ident(f.Column), Ident(f.Object.Table)), nil, func(rows *sql.Rows) error {
			var p pair
			err := rows.Scan(&p.id, &p.value)
			held = append(held, p)
			return err
		})
		if err != nil {
			return "", nil, err
		}
		var copied, lost int64
		for _, p := range held {
			if f.Type == "checkbox" && p.value == int64(0) {
				continue
			}
			value, err := c.carry(f, to, p.value)
			if err != nil {
				lost++
				continue
			}
			copied++
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(f.Object.Table), Ident(col)), value, p.id); err != nil {
				return "", nil, mended(err, f.Object)
			}
		}
		detail["copied"], detail["lost"] = copied, lost
		if f.Searchable {
			if err := e.Queue(ctx, tx, "reindex", fmt.Sprint(cmp.Or(f.onlyFor, f.Object.ID)), e.Now()); err != nil {
				return "", nil, err
			}
		}
		return target, detail, e.Queue(ctx, tx, "drop_field", fmt.Sprint(f.ID), e.Quiet(c, e.Now().AddDate(0, 0, 30)))
	})
}
