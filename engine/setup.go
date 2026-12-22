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

// What Setup asks beyond making and changing fields and objects: what waits in its bin and
// the day it goes, a formula checked as it is typed, a rule tried on a real record, the
// sections of a record's page, the company's settings, and a field's change of type.

// Waiting is a field or an object in Setup's bin, and the day it goes for good.
type Waiting struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"` // field or object
	Object    string `json:"object"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	Type      string `json:"type,omitempty"`
	RemovedAt string `json:"removed_at"`
	GoesAt    string `json:"goes_at"`
}

// Removed is Setup's bin, newest first, for an Admin.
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

// Checked is a formula read as it is typed: what it comes to, or the sentence about what is
// wrong and the character it is about (from 1; 0 for the whole formula).
type Checked struct {
	Gives string `json:"gives,omitempty"`
	Pos   int    `json:"pos,omitempty"`
	Error string `json:"error,omitempty"`
	// What it comes to on the record changed last, and that record's name: a preview that is
	// a real value. Absent for a rule, and where there is no record to read.
	Sample   any    `json:"sample,omitempty"`
	SampleOf string `json:"sample_of,omitempty"`
}

var typeNames = map[formula.Type]string{formula.Number: "number", formula.Text: "text", formula.Date: "date", formula.DateTime: "datetime",
	formula.Checkbox: "checkbox", formula.ID: "text"}

// CheckFormula reads a formula on an object: a formula field's, which must give what (one of
// a formula field's types; any when blank), or with rule a validation rule's, which gives yes
// or no and may ask what a save changes.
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

// TryRule says whether a rule's criteria would refuse a save of a record as it is now, for an
// Admin trying the rule before saving it.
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
		return false, Refuse(400, "%s", err)
	}
	row, err := e.StoredRow(ctx, c, v, o, id)
	if err == sql.ErrNoRows {
		return false, Refuse(404, "There's no %s %d to try it on.", strings.ToLower(o.Label), id)
	} else if err != nil {
		return false, err
	}
	broken, err := parsed.Eval(e.OnRow(ctx, e.db, c, v, o, row, row))
	return broken == true, err
}

// rules are the object's validation rules, its base's first.
func (o *Object) rules() []*Rule {
	if o.base == nil {
		return o.Rules
	}
	return append(slices.Clone(o.base.Rules), o.Rules...)
}

// Owed is an active rule a move answers to, and whether the record as it is meets it.
type Owed struct {
	*Rule
	Met bool
}

// Hides says a rule is about a field hidden from the viewer: the one it is said on, or one its
// criteria read. Its sentence, written in Setup, may name that field, so it is never shown to them.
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

// Owing reads a record once and answers, for a value of one of its fields (a stage), the rules
// a move to it answers to, worked out as a save would without writing: a rule that would
// refuse the record with that value and the rule's own field blank, but not with the moved
// field blank too, and any rule that would refuse the record as it is with that value.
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

// MayChange says the viewer may change a record, asking nothing of it but that.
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

// row is a record's stored values as the viewer may read them, for a formula to work out.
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

// Sample works a formula that reads well out on the record of the object changed last, for
// the preview beside it. Nothing to read, or a value that won't work out, leaves it as it is.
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

// SaveSections sets the sections of an object's record page and its form, in order, with
// their fields in order. A field in none is not on the page.
func (e *Engine) SaveSections(ctx context.Context, v *Viewer, object string, sections []Section) error {
	return e.ChangeAs(ctx, v, "sections", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		if !o.Stored() {
			return "", nil, Refuse(400, "%s have no page of sections.", o.Plural)
		}
		placed, labels := map[string]bool{}, map[string]bool{}
		for _, s := range sections {
			if strings.TrimSpace(s.Label) == "" || labels[strings.ToLower(s.Label)] {
				return "", nil, Refuse(400, "Each section has a name of its own.")
			}
			labels[strings.ToLower(s.Label)] = true
			for _, name := range s.Fields {
				if o.byName[name] == nil || placed[name] {
					return "", nil, Refuse(400, "%s have no field %s to place, or it is placed twice.", o.Plural, name)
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

// Settings of the company: its name, its currency's code, its time zone, the month its year
// starts in, the terms every new quote starts with, and the hours it works (its default
// business hours), each a weekday (0 is Sunday) from a minute after midnight to another.
type CompanySettings struct {
	Name        string  `json:"name"`
	Currency    string  `json:"currency"`
	Digits      int     `json:"currency_digits"`
	Zone        string  `json:"time_zone"`
	FiscalMonth int     `json:"fiscal_year_month"`
	QuoteTerms  string  `json:"quote_terms"`
	Hours       []Hours `json:"hours"`
	// Language is the company's own, among Languages, those it offers; WeekStart 1 Monday to
	// 7 Sunday, 0 as the reader's language has it. Each left out stays as it is.
	Language  string   `json:"language,omitempty"`
	Languages []string `json:"languages,omitempty"`
	WeekStart *int     `json:"week_start,omitempty"`
	// What the company signs its quotes with: its address as it writes it, its phone, email and
	// registration or tax number. HasLogo says whether a logo was uploaded (SetLogo).
	Documents
	HasLogo bool `json:"has_logo"`
}

// Documents is the company as a quote it sends names it.
type Documents struct {
	Address   string `json:"document_address"`
	Phone     string `json:"document_phone"`
	Email     string `json:"document_email"`
	TaxNumber string `json:"document_tax_number"`
	// TaxRate is the sales tax on every quote, a percent to two places: 8.81.
	TaxRate float64 `json:"tax_rate"`
}

type Hours struct {
	Weekday int `json:"weekday"`
	From    int `json:"from_minute"`
	To      int `json:"to_minute"`
}

// Company reads the company's settings, for an Admin.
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

// LearnZone gives a company whose settings nobody has saved the time zone of its first Admin's
// browser, through SetCompany, so it is in the audit trail and changed in Setup as any other.
// Once the settings are saved it changes nothing.
func (e *Engine) LearnZone(ctx context.Context, v *Viewer, zone string) error {
	s, err := e.Company(ctx, v)
	if err != nil || !e.Catalog().Company.ZoneUnset {
		return err
	}
	s.Zone = zone
	return e.SetCompany(ctx, v, *s)
}

// SetCompany sets the company's name, currency code, time zone, year, quote terms and hours,
// for an Admin. The currency's decimal places stay: every amount in the file is counted in
// them. A year's month left out stays as it was.
func (e *Engine) SetCompany(ctx context.Context, v *Viewer, s CompanySettings) error {
	was, err := e.Company(ctx, v)
	if err != nil {
		return err
	}
	return e.ChangeAs(ctx, v, "company", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		s.Currency = strings.ToUpper(strings.TrimSpace(s.Currency))
		if _, err := time.LoadLocation(s.Zone); err != nil || s.Zone == "" || s.Zone == "Local" {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"time_zone", "A time zone is a name like America/Denver."}}}
		}
		if len(s.Currency) != 3 || strings.Trim(s.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"currency", "A currency is its three letters, like USD."}}}
		}
		if s.FiscalMonth == 0 {
			s.FiscalMonth = was.FiscalMonth
		}
		if s.FiscalMonth < 1 || s.FiscalMonth > 12 {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"fiscal_year_month", "A year starts in a month, 1 to 12."}}}
		}
		if len(s.QuoteTerms) > 20000 {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"quote_terms", "Terms are under 20,000 letters."}}}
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
				return "", nil, &Error{Status: 400, Fields: []FieldError{{"languages", "The CRM has no words in " + l + " yet."}}}
			}
		}
		if !slices.Contains(s.Languages, s.Language) {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"language", "The company's language is one of those it offers."}}}
		}
		if *s.WeekStart < 0 || *s.WeekStart > 7 {
			return "", nil, &Error{Status: 400, Fields: []FieldError{{"week_start", "A week starts on a day from 1, Monday, to 7, Sunday, or 0 for as each person's language has it."}}}
		}
		languages, _ := json.Marshal(s.Languages)
		for _, h := range s.Hours {
			if h.Weekday < 0 || h.Weekday > 6 || h.From < 0 || h.To > 1440 || h.To <= h.From {
				return "", nil, &Error{Status: 400, Fields: []FieldError{{"hours", "Each day's hours end after they start."}}}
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
		// The default hours keep the company's time zone, unless they were given one of their own.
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
				return "", nil, &Error{Status: 400, Fields: []FieldError{{"hours", "Two of a day's hours start at the same minute."}}}
			}
		}
		// The clocks that count these hours are worked out again.
		if err := e.Queue(ctx, tx, "sla_again", strconv.FormatInt(hours.Int64, 10), e.Now()); err != nil {
			return "", nil, err
		}
		return "company", map[string]any{"was": was, "now": s}, nil
	})
}

// Conversion is what changing a field's type would do: in place, when every value it can
// hold the new type holds as it is; otherwise a new column the values are copied into, with
// how many records have a value, how many of those will not convert, the commonest of them,
// and for a picklist the values it will start with.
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
	// Types a field moves between, and the changes made in place: the column and every value stay.
	retypes = []string{"text", "long_text", "email", "phone", "url", "number", "currency", "percent", "date", "datetime", "checkbox", "picklist", "multi_picklist"}
	inPlace = map[string][]string{"text": {"long_text"}, "email": {"text", "long_text"}, "phone": {"text", "long_text"}, "url": {"text", "long_text"},
		"picklist": {"text", "long_text"}, "number": {"percent"}, "percent": {"number"}}
	texty = []string{"text", "long_text", "email", "phone", "url", "picklist", "multi_picklist"}
)

// retype checks a change of a field's type and answers the field and what it becomes.
func (e *Engine) retype(ctx context.Context, q Queryer, c *Catalog, object, name string, spec FieldSpec) (*Field, *Field, error) {
	o, err := c.Object(object)
	if err != nil {
		return nil, nil, err
	}
	f := o.byName[name]
	switch {
	case f == nil || !f.Custom || f.Column == "" || !slices.Contains(retypes, f.Type):
		return nil, nil, Refuse(400, "Only a custom field that holds what people type changes type, and %s have none called %s.", o.Plural, name)
	case !slices.Contains(retypes, spec.Type):
		return nil, nil, Refuse(400, "A field changes to text, long text, email, phone, web address, number, money, percent, date, time, checkbox or picklist.")
	case spec.Type == f.Type:
		return nil, nil, Refuse(400, "%s is a %s already.", f.Label, f.Type)
	}
	err = c.naming(ctx, q, f, func(h holder, _ [][2]int) error {
		return Refuse(400, "%s is named in the formula of %s. Change that first.", f.Label, h.what)
	})
	if err != nil {
		return nil, nil, err
	}
	for _, other := range c.FieldByID {
		if r := other.Rollup; other.RemovedAt == "" && (other.valuesOf == f.ID || other.controlling == f || r != nil && (r.lookup == f || r.field == f)) {
			return nil, nil, Refuse(400, "%s uses %s. Remove that first.", other.Label, f.Label)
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

// carry turns a stored value of one field into what another field of a new type holds:
// money counted in the currency's smallest unit becomes a number of whole units and back, a
// checkbox that is ticked becomes Yes or 1, a day becomes its first moment and a moment its day.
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
			return nil, Refuse(400, "not money")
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

// Conversion says what changing a field's type would do, for an Admin.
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

// ChangeType changes a custom field's type, for an Admin. A safe change is made in place.
// Any other is a new field of the same name, label, access, place and history, made for the
// Admin with every value that converts copied into it; the old field goes to Setup's bin,
// to be dropped 30 days on, with the values that did not.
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
			return "", nil, Refuse(400, "%s are over %d records, too many to copy while you wait. Add a new field of the type, and fill it by an import.", f.Object.Plural, DropRows)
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
				return "", nil, Refuse(400, "A picklist's values are each there once, with no ; in them.")
			}
		}
		steps := []string{fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, Ident(f.Object.Table), Ident(col), columnType[spec.Type])}
		for _, t := range []string{"_section_field", "field_access", "stage_field", "pipeline_field", "field_history"} {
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
