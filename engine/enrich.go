package engine

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Company data, filled in by the company's own AI agent from public pages. The CRM has no data
// vendor and no model of its own: the agent searches, and these are its two ways in, as the
// person it works for. Gaps lists the records with company fields blank; Enrich fills only what
// is blank, keeps each value's history for Undo, and leaves one note naming each value and the
// pages it came from.

// CompanyFields are the fields that say what a company is: an account's, and the company of an
// open lead, never what is the lead's own (their phone, their address).
var CompanyFields = map[string][]string{
	"account": {"website", "industry", "employees", "phone", "billing_street", "billing_city", "billing_state", "billing_postal_code", "billing_country",
		"description", "parent_id", "annual_revenue"},
	"lead": {"company", "website", "industry", "employees", "annual_revenue"},
}

// fillable are the types of a custom field a person may name for their agent to fill too.
var fillable = []string{"text", "long_text", "number", "currency", "percent", "picklist", "multi_picklist", "url", "phone", "date"}

// tried is how long a record an agent looked for is left before it is offered again.
const tried = 30 * 24 * time.Hour

// Gaps is what an agent is offered: how many records have company fields blank, the fields it
// may fill (a picklist's values with them), the currency money is in, and the first records.
type Gaps struct {
	Count    int64            `json:"count"`
	Currency string           `json:"currency"`
	Digits   int              `json:"currency_digits"`
	Fields   []Gap            `json:"fields"`
	Records  []map[string]any `json:"records"`
	RunURL   string           `json:"run_url,omitempty"`
}

type Gap struct {
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Type   string   `json:"type"`
	Values []string `json:"values,omitempty"`
}

// companyFields are the object's company fields the viewer may see and change, and the custom
// ones they name; a name that is no such field is refused.
func (e *Engine) companyFields(v *base.Viewer, o *base.Object, named []string) ([]*base.Field, error) {
	standard := CompanyFields[o.Name]
	if standard == nil {
		return nil, base.Refusing(400, i18n.T("enrich.objects", "Company data is filled on accounts and leads."))
	}
	var out []*base.Field
	for _, name := range standard {
		if f := o.Field(name); f != nil && e.Access.Field(v, f) == "" {
			out = append(out, f)
		}
	}
	for _, name := range named {
		f := o.Field(name)
		switch {
		case f == nil || e.Access.Field(v, f) == "hidden":
			return nil, base.RefusingOn(name, i18n.T("enrich.no_field", "{plural} have no field called {name}.", "plural", o.Plural, "name", name))
		case slices.Contains(standard, name) || slices.Contains(out, f):
		case !f.Custom || !slices.Contains(fillable, f.Type):
			return nil, base.RefusingOn(name, i18n.T("enrich.not_company", "{field} isn’t company data. Name a field of your own that holds text, a number, money, a percent, a picklist, a link, a phone or a date.", "field", f.Label))
		case e.Access.Field(v, f) != "" || f.ReadOnly:
			return nil, base.RefusingOn(name, i18n.T("enrich.read_only", "You can’t change {field}.", "field", f.Label))
		default:
			out = append(out, f)
		}
	}
	return out, nil
}

// Gaps is a page of the records of q's object (accounts, or leads not converted or marked
// unqualified) that the viewer may change, with a company field blank, not looked for in the
// last 30 days: accounts by their open pipeline, the largest first, then the newest; leads the
// newest first. With one, that record alone, however it stands. A limit of 0 counts them.
func (e *Engine) Gaps(ctx context.Context, v *base.Viewer, q base.Query, named []string, one int64, limit int) (_ *Gaps, err error) {
	c := e.Catalog()
	o, err := c.Object(q.Object)
	if err != nil {
		return nil, err
	}
	fields, err := e.companyFields(v, o, named)
	if err != nil {
		return nil, err
	}
	out := &Gaps{Currency: c.Company.Currency, Digits: c.Company.Digits, Fields: []Gap{}, Records: []map[string]any{}}
	for _, f := range fields {
		g := Gap{Name: f.Name, Label: f.Label, Type: f.Type}
		for _, pv := range f.Values {
			if pv.Active {
				g.Values = append(g.Values, pv.Value)
			}
		}
		out.Fields = append(out.Fields, g)
	}
	page, count, args, err := e.gapsSQL(c, v, q, fields, one, min(max(limit, 0), 50))
	if err != nil {
		return nil, err
	}
	ctx, done := base.Bounded(ctx, &err)
	defer done()
	if err := e.DB().QueryRowContext(ctx, count, args...).Scan(&out.Count); err != nil {
		return nil, err
	}
	var ids []int64
	var in []any
	if err := base.Each(ctx, e.DB(), page, args, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids, in = append(ids, id), append(in, id)
		return err
	}); err != nil || len(ids) == 0 {
		return out, err
	}
	// A lead is offered by its company, never by the person's own name.
	asked := []string{}
	if o.Name == "account" {
		asked = append(asked, "name")
	}
	for _, f := range fields {
		asked = append(asked, f.Name)
	}
	if email := o.Field("email"); o.Name == "lead" && e.Access.Field(v, email) != "hidden" {
		asked = append(asked, "email")
	}
	got, err := e.ListIn(ctx, e.DB(), c, v, base.Query{Object: o.Name, Fields: asked, Filters: []base.Filter{{Field: "id", Op: "in", Value: in}}, Limit: 50})
	if err != nil {
		return nil, err
	}
	domains := map[int64][]string{}
	if o.Name == "account" && e.Access.Field(v, o.Field("website")) != "hidden" {
		err := base.Each(ctx, e.DB(), `SELECT account_id, domain FROM account_domain WHERE account_id IN (`+base.Ints(ids)+`) ORDER BY domain`, nil, func(rows *sql.Rows) error {
			var id int64
			var d string
			err := rows.Scan(&id, &d)
			domains[id] = append(domains[id], d)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	byID := map[int64]map[string]any{}
	for _, r := range got.Records {
		byID[r["id"].(int64)] = r
	}
	for _, id := range ids {
		r := byID[id]
		if r == nil {
			continue
		}
		blank := []string{}
		for _, f := range fields {
			if r[f.Name] == nil {
				blank = append(blank, f.Name)
			}
		}
		r["blank"] = blank
		if o.Name == "account" && e.Access.Field(v, o.Field("website")) != "hidden" {
			r["domains"] = append([]string{}, domains[id]...)
		}
		if address, ok := r["email"].(string); ok {
			// Where a lead works, from their address: never the address itself, which is theirs.
			if _, d, _ := strings.Cut(address, "@"); !slices.Contains(base.FreeMailDomains, d) {
				r["email_domain"] = d
			}
		}
		delete(r, "email")
		delete(r, "_may")
		r["url"] = e.Address(fmt.Sprint("/o/", o.Name, "/", id))
		out.Records = append(out.Records, r)
	}
	return out, nil
}

// gapsSQL is the statements for Gaps: the page's ids, in order, and how many there are.
func (e *Engine) gapsSQL(c *base.Catalog, v *base.Viewer, q base.Query, fields []*base.Field, one int64, limit int) (page, count string, args []any, err error) {
	o := c.ByName[q.Object]
	q.Change, q.ID = true, one
	if one == 0 {
		arms := [][]base.Filter{}
		for _, f := range fields {
			arms = append(arms, []base.Filter{{Field: f.Name, Op: "blank", Value: nil}})
		}
		if len(arms) == 0 {
			arms = append(arms, []base.Filter{{Field: "id", Op: "blank", Value: nil}})
		}
		q.Filters = append(q.Filters, base.Filter{Op: "any", Value: arms})
	}
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return "", "", nil, err
	}
	if o.Name == "lead" {
		s.Where = append(s.Where, s.Col("converted_at")+" IS NULL", s.Col("status")+" IS NOT 'Unqualified'")
	}
	if one == 0 {
		s.Where = append(s.Where, "r.id NOT IN (SELECT record_id FROM enrichment WHERE tried_at > "+s.Arg(e.Now().Add(-tried).UTC().Format(base.Stamp))+")")
	}
	order := "r.created_at DESC, r.id DESC"
	if o.Name == "account" {
		order = openDeals(e, c, v, s) + " DESC, " + order
	}
	page, args = s.SQL("r.id", fmt.Sprintf(" ORDER BY %s LIMIT %d", order, limit))
	count, _ = s.SQL("count(*)", "")
	return page, count, args, nil
}

// openDeals is an account's open deals' amount, of the deals the viewer may read, or how many
// there are where amounts are hidden from them.
func openDeals(e *Engine, c *base.Catalog, v *base.Viewer, s *base.Select) string {
	opp := c.ByName["opportunity"]
	sum := "sum(o.amount)"
	if e.Access.Field(v, opp.Field("amount")) == "hidden" {
		sum = "count(*)"
	}
	may := s.Test(opp, "po", false)
	if may == "" {
		may = "1"
	}
	return fmt.Sprintf(`(SELECT coalesce(%s, 0) FROM opportunity o JOIN record po ON po.id = o.id AND po.deleted_at IS NULL JOIN stage st ON st.id = o.stage_id
		WHERE o.account_id = r.id AND st.category = 'open' AND %s)`, sum, may)
}

// CompanyData is what an agent found about one company on public pages: the values for its fields,
// an account's email domains, and the pages they came from. Replace is true only when the
// person asked for this record and for what is filled to be replaced. When the agent is not
// sure which company the record is, it names the ones it could be in Matches, each with what
// it would fill, for the person to choose on the run's page; when it fills nothing, Skipped
// says why. Run is the run the fill is part of: Asked, on the first fill of a new one, is what
// the person asked for, and Planned how many records they agreed to.
type CompanyData struct {
	Values  map[string]any `json:"values"`
	Domains []string       `json:"domains"`
	Sources []string       `json:"sources"`
	Replace bool           `json:"replace"`
	Matches []CompanyMatch `json:"matches"`
	Skipped string         `json:"skipped"`
	Run     int64          `json:"run"`
	Asked   string         `json:"asked"`
	Planned int64          `json:"planned"`
}

// CompanyMatch is a company a record could be: its name as its own pages give it, and what it would fill.
type CompanyMatch struct {
	Name    string         `json:"name"`
	Values  map[string]any `json:"values"`
	Domains []string       `json:"domains"`
	Sources []string       `json:"sources"`
}

// Filled is what a fill did: the fields it filled, those it left as they were because they
// were filled already, the domains it added, its note, how the record stands in the run
// (filled, skipped or unsure), and the run.
type Filled struct {
	Filled  []string `json:"filled"`
	Kept    []string `json:"kept"`
	Domains []string `json:"domains"`
	Note    int64    `json:"note_id,omitempty"`
	State   string   `json:"state"`
	Run     int64    `json:"run"`
	RunURL  string   `json:"run_url"`
	// changes are the lines of history the values it filled are.
	changes []int64
}

// found holds what an agent found for one company to the rules: only fields it may fill, never
// an empty one, a short description, an account's domains only for who may change its
// website, and the pages it came from.
func (e *Engine) found(v *base.Viewer, o *base.Object, values map[string]any, domains, sources []string) error {
	var named []string
	for name := range values {
		if !slices.Contains(CompanyFields[o.Name], name) {
			named = append(named, name)
		}
	}
	fields, err := e.companyFields(v, o, named)
	if err != nil {
		return err
	}
	for name, value := range values {
		f := o.Field(name)
		switch {
		case !slices.Contains(fields, f):
			return base.RefusingOn(name, i18n.T("enrich.not_yours", "You can’t fill {name}.", "name", name))
		case value == nil:
			return base.RefusingOn(name, i18n.T("enrich.empty", "Leave out what wasn’t found: a fill never empties a field."))
		}
		if text, _ := value.(string); f.Type == "long_text" && len([]rune(text)) > 500 {
			return base.RefusingOn(name, i18n.T("enrich.too_long", "Keep {field} to a sentence or two: 500 characters at most.", "field", f.Label))
		}
	}
	if len(domains) > 0 && (o.Name != "account" || e.Access.Field(v, o.Field("website")) != "") {
		return base.RefusingOn("domains", i18n.T("enrich.domains", "Only an account’s email domains are filled, by someone who may change its website."))
	}
	if err := pagesRead("sources", sources); err != nil {
		return err
	}
	if len(values)+len(domains) > 0 && len(sources) == 0 {
		return base.RefusingOn("sources", i18n.T("enrich.sources", "Name the pages the values came from, in sources."))
	}
	return nil
}

// Enrich fills a record's blank company fields with what an agent found, as the viewer: each
// value is a line of its history through their agent, which Undo takes back, and one note on
// the record names each value and its pages, with the day they were read and the run's page.
// A field already filled is left unless found.Replace. A company it is unsure of waits, with
// the ones it could be, for the person. With nothing found it only notes that the record was
// looked for, and why not, so it is not offered again for 30 days. Every fill is a line of a
// run: the one named, or the person's last through this agent within the hour, or a new one.
func (e *Engine) Enrich(ctx context.Context, v *base.Viewer, object string, id int64, found CompanyData) (*Filled, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	if err := e.found(v, o, found.Values, found.Domains, found.Sources); err != nil {
		return nil, err
	}
	switch {
	case len(found.Matches) > 0 && len(found.Values)+len(found.Domains) > 0:
		return nil, base.RefusingOn("matches", i18n.T("enrich.matches_or_values", "Fill values when you are sure of the company, or name the ones it could be in matches when you are not: never both."))
	case len(found.Matches) > 3:
		return nil, base.RefusingOn("matches", i18n.T("enrich.matches_many", "Name 3 companies at most: those most like it."))
	case len([]rune(found.Skipped)) > 300:
		return nil, base.RefusingOn("skipped", i18n.T("enrich.skipped_long", "Say why in a sentence: 300 characters at most."))
	case len([]rune(found.Asked)) > 500:
		return nil, base.RefusingOn("asked", i18n.T("enrich.asked_long", "Say what the person asked for in a sentence: 500 characters at most."))
	case found.Planned < 0:
		return nil, base.RefusingOn("planned", i18n.T("enrich.planned", "Planned is how many records the person agreed to, or left out."))
	}
	for _, m := range found.Matches {
		if name := strings.TrimSpace(m.Name); name == "" || len([]rune(name)) > 200 {
			return nil, base.RefusingOn("matches", i18n.T("enrich.match_name", "Name each match as its own pages name the company."))
		}
		if len(m.Values)+len(m.Domains) == 0 {
			return nil, base.RefusingOn("matches", i18n.T("enrich.match_values", "Give each match the values it would fill, and the pages they came from."))
		}
		if err := e.found(v, o, m.Values, m.Domains, m.Sources); err != nil {
			return nil, err
		}
	}
	out := &Filled{Filled: []string{}, Kept: []string{}, Domains: []string{}}
	err = e.write(ctx, v, func(w *work) error {
		_, old, err := w.Mine(o.Name, id)
		if err != nil {
			return err
		}
		if o.Name == "lead" && old["converted_at"] != nil {
			return base.Refusing(400, i18n.T("enrich.converted", "This lead was converted: fill its account instead."))
		}
		if out.Run, err = w.run(found); err != nil {
			return err
		}
		if err := w.fill(o, id, old, found.Values, found.Domains, found.Sources, found.Replace, out); err != nil {
			return err
		}
		reason := strings.TrimSpace(found.Skipped)
		switch {
		case len(found.Matches) > 0:
			out.State = "unsure"
		case len(out.Filled)+len(out.Domains) > 0:
			out.State, reason = "filled", ""
		default:
			out.State = "skipped"
		}
		if err := w.line(out, id, reason, found.Sources, found.Matches); err != nil {
			return err
		}
		return w.Exec(`INSERT INTO enrichment (record_id, tried_at) VALUES (?, ?) ON CONFLICT (record_id) DO UPDATE SET tried_at = excluded.tried_at`, id, w.Now)
	})
	out.RunURL = e.Address(fmt.Sprint("/company-data/", out.Run))
	return out, err
}

// fill puts in what was found for a record: the blank fields (every one with replace), the
// domains, and the note that names each value and its pages. It notes in out what it did,
// and in out.changes each value's line of history.
func (w *work) fill(o *base.Object, id int64, old map[string]any, found map[string]any, domains, sources []string, replace bool, out *Filled) error {
	values := map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		if old[name] != nil && !replace {
			out.Kept = append(out.Kept, name)
		} else {
			values[name] = found[name]
		}
	}
	if err := w.domains(id, domains, replace, out); err != nil {
		return err
	}
	var before int64
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce(max(id), 0) FROM field_history`).Scan(&before); err != nil {
		return err
	}
	if len(values) > 0 {
		w.Filling = id
		err := w.Update(o.Name, id, values, nil)
		if w.Filling = 0; err != nil {
			return err
		}
	}
	now, err := w.Row(o, id, "")
	if err != nil {
		return err
	}
	c := w.C
	lang := c.Company.Language
	lines := []string{i18n.T("enrich.note_head", "Filled in from public pages read on {day}:", "day", w.e.Now().In(c.Zone()).Format(time.DateOnly)).In(lang)}
	for _, f := range o.Fields {
		if _, asked := values[f.Name]; asked && !base.Same(old[f.Name], now[f.Name]) {
			out.Filled = append(out.Filled, f.Name)
			lines = append(lines, i18n.T("enrich.note_value", "{field}: {value}", "field", f.Label, "value", c.Said(w.Ctx, w.Tx, f, now[f.Name])).In(lang))
		}
	}
	if len(out.Filled) > 0 {
		var ids []int64
		err := base.Each(w.Ctx, w.Tx, `SELECT id FROM field_history WHERE record_id = ? AND id > ? AND event = 'changed' AND field_id IN (`+base.Ints(fieldIDs(o, out.Filled))+`) ORDER BY id`,
			[]any{id, before}, func(rows *sql.Rows) error {
				var change int64
				err := rows.Scan(&change)
				ids = append(ids, change)
				return err
			})
		if err != nil {
			return err
		}
		out.changes = append(out.changes, ids...)
	}
	if len(out.Domains) > 0 {
		lines = append(lines, i18n.T("enrich.note_domains", "Email domains: {domains}", "domains", strings.Join(out.Domains, ", ")).In(lang))
	}
	if len(out.Filled)+len(out.Domains) == 0 {
		return nil
	}
	lines = append(lines, "", i18n.T("enrich.note_sources", "Sources:").In(lang))
	lines = append(lines, sources...)
	lines = append(lines, "", i18n.T("enrich.note_run", "See the run: {url}", "url", w.e.Address(fmt.Sprint("/company-data/", out.Run))).In(lang))
	note, err := w.logActivity(Activity{Kind: "note", Records: []int64{id}, Subject: i18n.T("enrich.note_subject", "Company data").In(lang), Body: strings.Join(lines, "\n")}, nil)
	out.Note = note.Item
	return err
}

func fieldIDs(o *base.Object, names []string) []int64 {
	var out []int64
	for _, name := range names {
		out = append(out, o.Field(name).ID)
	}
	return out
}

// pagesRead refuses more than ten pages, or one that is no page's address.
func pagesRead(field string, pages []string) error {
	if len(pages) > 10 {
		return base.RefusingOn(field, i18n.T("enrich.sources_many", "Name 10 pages at most."))
	}
	for _, page := range pages {
		if u, err := url.Parse(page); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || len(page) > 500 {
			return base.RefusingOn(field, i18n.T("enrich.source", "{page} isn’t a page’s address: give each as https://… where it was read.", "page", page))
		}
	}
	return nil
}

// domains adds the email domains an agent found to an account that has none, or with replace
// beside those it has; a domain that is another account's or the company's own is left out.
func (w *work) domains(account int64, found []string, replace bool, out *Filled) error {
	if len(found) == 0 {
		return nil
	}
	var had int
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM account_domain WHERE account_id = ?`, account).Scan(&had); err != nil {
		return err
	}
	if had > 0 && !replace {
		out.Kept = append(out.Kept, "domains")
		return nil
	}
	for _, d := range found {
		d = strings.ToLower(strings.TrimSpace(d))
		if domainOf(d) != d || !strings.Contains(d, ".") || slices.Contains(base.FreeMailDomains, d) {
			return base.RefusingOn("domains", i18n.T("enrich.domain", "{domain} isn’t a company’s email domain, like acme.example.", "domain", d))
		}
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO account_domain (domain, account_id) SELECT ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = ?1)
			ON CONFLICT DO NOTHING`, d, account)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			out.Domains = append(out.Domains, d)
		}
	}
	if len(out.Domains) > 0 {
		w.Events = append(w.Events, base.Event{Object: "account", ID: account})
	}
	return nil
}
