package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Records that are the same person or company. A rule names an object, the fields it
// compares and how, and what it does when two records match: merges them by itself, asks a
// person, warns the person typing, or blocks the save. Each record's normalised values are
// kept in same_key, so a check is a lookup. Every create and change passes here (settle), and
// a sweep in the tick's slices covers what was there before a rule and what slipped past.

// SameRule is a rule as Setup, the screens and the tools read it.
type SameRule struct {
	ID       int64      `json:"id"`
	Object   string     `json:"object"`
	Name     string     `json:"name"`
	Parts    []SamePart `json:"parts"`
	Action   string     `json:"action"`   // merge, ask, warn or block
	Sureness int64      `json:"sureness"` // how sure a match makes it, out of 100
	Survivor string     `json:"survivor"` // which record a merge keeps: older or newer
	Source   string     `json:"source,omitempty"`
	Active   bool       `json:"is_active"`
	Standard bool       `json:"is_standard"`
	Sentence string     `json:"sentence"`
	Broken   string     `json:"broken,omitempty"` // a field it compares is gone: it matches nothing
	SweptAt  any        `json:"swept_at"`
	Guards   int64      `json:"guards"` // how many records it holds values of
	Of       int64      `json:"of"`     // how many records its object has
	// Sweep is how far the sweep over its records has got, while one is under way.
	Sweep *SweepState `json:"sweep,omitempty"`

	o      *Object
	fields [][]*Field
}

// SamePart is one thing a rule compares: any of its fields, compared as how says.
type SamePart struct {
	Fields []string `json:"fields"`
	Labels []string `json:"labels,omitempty"`
	How    string   `json:"how"` // email, phone, domain, name, company or exact
}

type SweepState struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

type sameRow struct {
	id, object, sureness   int64
	name, action, survivor string
	source                 string
	parts                  []struct {
		Fields []int64 `json:"fields"`
		How    string  `json:"how"`
	}
	active, standard, removed bool
	swept                     sql.NullString
}

func (e *Engine) sames() {
	e.jobs["same_merge"] = e.sureMerges
	e.Start(e.LoadSame)
	// Due now while a rule has never been swept, else at the night's quiet hour.
	e.Repeat("same_sweep", e.sweep, func() time.Time {
		if slices.ContainsFunc(*e.sameRows.Load(), func(r *sameRow) bool { return r.active && !r.swept.Valid || r.removed }) {
			return e.Now()
		}
		return e.Tonight()
	})
}

// loadSame reads the rules into memory: every write asks them.
func (e *Engine) LoadSame(ctx context.Context) error {
	var all []*sameRow
	err := Each(ctx, e.db, `SELECT id, object_id, name, parts, does, sureness, survivor, coalesce(source, ''), is_active, is_standard, removed_at IS NOT NULL, swept_at
		FROM _same_rule ORDER BY object_id, id`, nil, func(rows *sql.Rows) error {
		var r sameRow
		var parts string
		if err := rows.Scan(&r.id, &r.object, &r.name, &parts, &r.action, &r.sureness, &r.survivor, &r.source, &r.active, &r.standard, &r.removed, &r.swept); err != nil {
			return err
		}
		all = append(all, &r)
		return json.Unmarshal([]byte(parts), &r.parts)
	})
	if err == nil {
		e.sameRows.Store(&all)
	}
	return err
}

// rule is a row as the catalog now reads it.
func (r *sameRow) rule(c *Catalog) *SameRule {
	o := c.ByID[r.object]
	if o == nil {
		return nil
	}
	ru := &SameRule{ID: r.id, Object: o.Name, Name: r.name, Action: r.action, Sureness: r.sureness, Survivor: r.survivor, Source: r.source,
		Active: r.active, Standard: r.standard, o: o}
	if r.swept.Valid {
		ru.SweptAt = r.swept.String
	}
	for _, p := range r.parts {
		part, fields := SamePart{How: p.How}, []*Field{}
		for _, id := range p.Fields {
			f := c.FieldByID[id]
			if f == nil || o.byName[f.Name] != f {
				ru.Broken = "A field it compares is gone."
				continue
			}
			part.Fields, part.Labels, fields = append(part.Fields, f.Name), append(part.Labels, f.Label), append(fields, f)
		}
		if len(fields) == 0 {
			ru.Broken = "A field it compares is gone."
		}
		ru.Parts, ru.fields = append(ru.Parts, part), append(ru.fields, fields)
	}
	ru.Sentence = ru.sentence()
	return ru
}

var howWords = map[string]string{"email": "the same address, whatever its case or plus-tag", "phone": "the same number, once both are only digits",
	"domain": "the same domain, never a free-mail one", "name": "the same name, whatever its titles, marks and spacing",
	"company": "the same name, whatever its punctuation and company suffix", "exact": "the same value"}

var actionWords = map[string]string{"merge": "they are merged by themselves", "ask": "a person is asked", "warn": "the person typing is warned",
	"block": "the save is refused"}

// sentence is the rule in words. The screens build their own from parts, in the person's language.
func (r *SameRule) sentence() string {
	var said []string
	for _, p := range r.Parts {
		said = append(said, fmt.Sprintf("%s: %s", strings.Join(p.Labels, " or "), howWords[p.How]))
	}
	return fmt.Sprintf("%s match on %s; %s.", r.o.Plural, strings.Join(said, ", and "), actionWords[r.Action])
}

// rulesOf are the rules that check an object's records now.
func (e *Engine) rulesOf(c *Catalog, object string) []*SameRule {
	var out []*SameRule
	for _, r := range *e.sameRows.Load() {
		if r.active && !r.removed && c.ByID[r.object] != nil && c.ByID[r.object].Name == object {
			if ru := r.rule(c); ru.Broken == "" {
				out = append(out, ru)
			}
		}
	}
	return out
}

// value is what a record holds of a field, its name being worked out rather than stored.
func (r *SameRule) value(f *Field, values map[string]any, name string) any {
	if f == r.o.name && f.Column == "" {
		return name
	}
	return values[f.Name]
}

// keys are what the rule keeps of a record: one for each way its parts can be read. A part
// with nothing to compare leaves none. A record that is history matches nothing.
func (r *SameRule) keys(values map[string]any, name string, own func(string) bool) []int64 {
	if r.o.over != nil && values[r.o.over.Name] != nil {
		return nil
	}
	combos := [][]string{{}}
	for i, p := range r.Parts {
		var alts []string
		for _, f := range r.fields[i] {
			n := Normal(p.How, r.value(f, values, name))
			if n != "" && !slices.Contains(alts, n) && !(p.How == "domain" && own(n)) {
				alts = append(alts, n)
			}
		}
		if len(alts) == 0 {
			return nil
		}
		var next [][]string
		for _, c := range combos {
			for _, a := range alts {
				next = append(next, append(slices.Clone(c), p.How+":"+a))
			}
		}
		combos = next
	}
	var keys []int64
	for _, c := range combos {
		keys = append(keys, keyOf(c))
	}
	return keys
}

// touches says a change reaches what the rule compares.
func (r *SameRule) touches(ch *Change, name string) bool {
	if r.o.over != nil && ch.Changed(r.o.over.Name) {
		return true
	}
	for _, fields := range r.fields {
		for _, f := range fields {
			if f == r.o.name && f.Column == "" && Str(ch.Old["_name"]) != name || f.Column != "" && ch.Changed(f.Name) {
				return true
			}
		}
	}
	return false
}

// hides says a field the rule compares is hidden from the viewer: a match would tell them its value.
func (e *Engine) hides(v *Viewer, r *SameRule) bool {
	for _, fields := range r.fields {
		for _, f := range fields {
			if e.Access.Field(v, f) == "hidden" {
				return true
			}
		}
	}
	return false
}

func own(ctx context.Context, q Queryer) func(string) bool {
	return func(domain string) bool {
		var one int
		return q.QueryRowContext(ctx, `SELECT 1 FROM company_domain WHERE domain = ?`, domain).Scan(&one) == nil
	}
}

// sameAfter is the write path's check: each rule of the object whose fields the write
// touched keeps the record's values again and acts on what they meet.
func (w *work) sameAfter(ch *Change, name string) error {
	for _, r := range w.e.rulesOf(w.C, ch.Object.Name) {
		if !ch.New && !r.touches(ch, name) {
			continue
		}
		if err := w.sameRecord(r, ch.ID, ch.Values, name, !ch.New); err != nil {
			return err
		}
	}
	// One human as a record of each of two objects is one person: this one says who, by the
	// address rule of the other.
	kin := w.e.alikes[ch.Object.Name]
	if kin.In == "" || ch.Values[kin.In] != nil || !ch.New && !ch.Changed("email") {
		return nil
	}
	for _, r := range w.e.rulesOf(w.C, kin.Kin) {
		if len(r.Parts) != 1 || r.Parts[0].How != "email" {
			continue
		}
		for _, k := range r.keys(ch.Values, name, own(w.Ctx, w.Tx)) {
			found, err := alike(w.Ctx, w.Tx, r, ch.ID, k, 1)
			if err != nil {
				return err
			}
			if len(found) > 0 {
				return w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(ch.Object.Table), Ident(kin.In)), found[0], ch.ID)
			}
		}
	}
	return nil
}

// sameRecord keeps a record's values for a rule, and meets the records that share them.
func (w *work) sameRecord(r *SameRule, id int64, values map[string]any, name string, had bool) error {
	keys := r.keys(values, name, own(w.Ctx, w.Tx))
	var old []int64
	if had {
		if err := Each(w.Ctx, w.Tx, KeptSQL, []any{id, r.ID}, func(rows *sql.Rows) error {
			var k int64
			err := rows.Scan(&k)
			old = append(old, k)
			return err
		}); err != nil {
			return err
		}
	}
	for _, k := range old {
		if !slices.Contains(keys, k) {
			if err := w.Exec(`DELETE FROM same_key WHERE rule_id = ? AND hash = ? AND record_id = ?`, r.ID, k, id); err != nil {
				return err
			}
		}
	}
	for _, k := range keys {
		if slices.Contains(old, k) {
			continue
		}
		if err := w.Exec(`INSERT OR IGNORE INTO same_key (rule_id, hash, record_id) VALUES (?, ?, ?)`, r.ID, k, id); err != nil {
			return err
		}
		if err := w.sameMeet(r, id, k); err != nil {
			return err
		}
	}
	return nil
}

const AlikeSQL = `SELECT k.record_id FROM same_key k
		WHERE k.rule_id = ?1 AND k.hash = ?2 AND k.record_id <> ?3 AND (SELECT r.object_id = ?4 AND r.deleted_at IS NULL FROM record r WHERE r.id = k.record_id)
		AND NOT EXISTS (SELECT 1 FROM same_apart a WHERE a.record_id = min(?3, k.record_id) AND a.other_id = max(?3, k.record_id))
		ORDER BY k.record_id LIMIT ?5`

// keptSQL is what a rule keeps of one record.
const KeptSQL = `SELECT hash FROM same_key WHERE record_id = ? AND rule_id = ?`

// alike are the records, oldest first, that share a key of a rule with a record, but for
// those a person said are not the same as it.
func alike(ctx context.Context, q Queryer, r *SameRule, id, key int64, limit int) ([]int64, error) {
	var out []int64
	err := Each(ctx, q, AlikeSQL, []any{r.ID, key, id, r.o.ID, limit}, func(rows *sql.Rows) error {
		var x int64
		err := rows.Scan(&x)
		out = append(out, x)
		return err
	})
	return out, err
}

// sameMeet acts on the records a record now shares a key with, as the rule says. A block
// names the match only to a person who may read it and every field the rule compares; anyone
// else's save goes through, and the pair waits for a person who may see both.
func (w *work) sameMeet(r *SameRule, id, key int64) error {
	found, err := alike(w.Ctx, w.Tx, r, id, key, 5)
	if err != nil {
		return err
	}
	for _, other := range found {
		switch r.Action {
		case "warn":
			continue
		case "block":
			if w.tellable() && !w.e.hides(w.V, r) {
				seen, err := w.Row(r.o, other, "read")
				if err != nil {
					return err
				}
				if seen != nil {
					return &Error{Status: 400, Fields: []FieldError{{r.fields[0][0].Name, fmt.Sprintf("This looks like %s, already here: %s Open it, or change what is the same.",
						w.e.Called(w.V, r.o, Str(seen["_name"])), r.Sentence)}}}
				}
			}
		case "merge":
			sure, err := w.sure(r, id, other)
			if err != nil {
				return err
			}
			if sure {
				return w.pair(r, id, other, true)
			}
		}
		if err := w.pair(r, id, other, false); err != nil {
			return err
		}
	}
	return nil
}

// sure says a rule that merges by itself may merge these two: they still share its values,
// and two people writing from one address do not have two different first names.
func (w *work) sure(r *SameRule, a, b int64) (bool, error) {
	var rows [2]map[string]any
	for i, id := range []int64{a, b} {
		row, err := w.Row(r.o, id, "")
		if err != nil || row == nil || row["_deleted_at"] != nil {
			return false, err
		}
		rows[i] = row
	}
	if first := r.o.byName["first_name"]; first != nil {
		x, y := Normal("name", rows[0]["first_name"]), Normal("name", rows[1]["first_name"])
		if x != "" && y != "" && x != y {
			return false, nil
		}
	}
	mine := own(w.Ctx, w.Tx)
	for _, k := range r.keys(rows[0], Str(rows[0]["_name"]), mine) {
		if slices.Contains(r.keys(rows[1], Str(rows[1]["_name"]), mine), k) {
			return true, nil
		}
	}
	return false, nil
}

// pair puts two records in the queue, or for a sure rule in line to be merged; the
// strongest rule that found them is the one kept.
func (w *work) pair(r *SameRule, a, b int64, sure bool) error {
	a, b = min(a, b), max(a, b)
	if err := w.Exec(`INSERT INTO same_pair (rule_id, record_id, other_id, sureness, is_sure, found_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (record_id, other_id) DO UPDATE SET rule_id = excluded.rule_id, sureness = excluded.sureness, is_sure = excluded.is_sure
		WHERE excluded.is_sure > same_pair.is_sure OR excluded.is_sure = same_pair.is_sure AND excluded.sureness > same_pair.sureness`,
		r.ID, a, b, r.Sureness, sure, w.Now); err != nil {
		return err
	}
	w.Events = append(w.Events, Event{Object: "same"})
	if sure {
		return w.e.Queue(w.Ctx, w.Tx, "same_merge", "", w.e.Now())
	}
	return nil
}

// SameMatch is a record already here that looks like one being typed.
type SameMatch struct {
	ID       int64    `json:"id"`
	Object   string   `json:"object"`
	Name     string   `json:"name"`
	Rule     int64    `json:"rule_id"`
	RuleName string   `json:"rule"`
	Action   string   `json:"action"`
	Sureness int64    `json:"sureness"`
	Fields   []string `json:"fields"` // what matched
}

// SameFound is what a check finds: the matches the viewer may read, strongest first, and
// whether a save would be refused.
type SameFound struct {
	Matches []SameMatch
	Blocked bool
	Values  map[string]any // those given, as the object reads them, without what is hidden
}

// Alike is what the app says of an object whose records are people, for its duplicates.
type Alike struct {
	// Kin is the other object whose records may be the same people, by its rules on an address
	// alone, and In the field of this one's that says which of them a record is.
	Kin, In string
	// Home says whether a domain is where either of two records' people work.
	Home func(ctx context.Context, q Queryer, domain string, keep, lose map[string]any) (bool, error)
	// Merging keeps what one of two records being merged is reached at, and Unmerged gives back
	// what came to the one that stayed since by an address that is the other's again.
	Merging  func(w *work, id int64, row map[string]any) error
	Unmerged func(w *work, keep, lose int64, at string) (int64, error)
}

func (e *Engine) Alike(object string, a Alike) { e.alikes[object] = a }

// SameAs are the records a viewer may read that the rules of the object, and for a person the
// other kind of person's address rules, say are the same as the values given. A field hidden
// from them is never compared. It only reads.
func (e *Engine) SameAs(ctx context.Context, v *Viewer, object string, input map[string]any, except int64) (*SameFound, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	if !e.readable(c, v, o) {
		return nil, Refuse(403, "You can't read %s.", strings.ToLower(o.Plural))
	}
	values := map[string]any{}
	for name, raw := range input {
		if f := o.byName[name]; f != nil && f.Column != "" && e.Access.Field(v, f) != "hidden" {
			if values[name], err = c.Value(f, raw, true); err != nil {
				delete(values, name)
			}
		}
	}
	name := ""
	if o.name != nil && o.name.parsed != nil {
		x, err := o.name.parsed.Eval(e.OnRow(ctx, e.db, c, v, o, values, nil))
		if err != nil {
			return nil, err
		}
		name = Str(x)
	} else if o.name != nil {
		name = Str(values[o.name.Name])
	}
	rules := e.rulesOf(c, object)
	if kin := e.alikes[object].Kin; kin != "" {
		for _, r := range e.rulesOf(c, kin) {
			if len(r.Parts) == 1 && r.Parts[0].How == "email" {
				r.Action = "warn"
				rules = append(rules, r)
			}
		}
	}
	found := &SameFound{Values: values}
	for _, r := range rules {
		if e.hides(v, r) || !e.readable(c, v, r.o) {
			continue
		}
		vals := values
		if r.o != o && r.o.over != nil {
			vals = maps.Clone(values)
			delete(vals, r.o.over.Name)
		}
		for _, k := range r.keys(vals, name, own(ctx, e.db)) {
			ids, err := alike(ctx, e.db, r, except, k, 5)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				if slices.ContainsFunc(found.Matches, func(m SameMatch) bool { return m.ID == id }) {
					continue
				}
				got, err := e.Get(ctx, v, r.o.Name, id, []string{"name"})
				if refused, ok := err.(*Error); ok && refused.Status == 404 {
					continue
				} else if err != nil {
					return nil, err
				}
				var fields []string
				for _, p := range r.Parts {
					fields = append(fields, p.Fields...)
				}
				found.Matches = append(found.Matches, SameMatch{id, r.o.Name, e.Called(v, r.o, Str(got["name"])), r.ID, r.Name, r.Action, r.Sureness, fields})
				found.Blocked = found.Blocked || r.Action == "block"
			}
		}
	}
	slices.SortStableFunc(found.Matches, func(a, b SameMatch) int { return int(b.Sureness - a.Sureness) })
	return found, nil
}

// SameRuleSpec is a rule as Setup sends it.
type SameRuleSpec struct {
	Object   string     `json:"object"`
	Name     string     `json:"name"`
	Parts    []SamePart `json:"parts"`
	Action   string     `json:"action"`
	Sureness int64      `json:"sureness"`
	Survivor string     `json:"survivor"`
	Source   string     `json:"source"`
	Active   *bool      `json:"is_active"`
}

var sourceName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

// SameRules are every rule, by object, with how many records each guards and how far a
// sweep has got. For an Admin.
func (e *Engine) SameRules(ctx context.Context, v *Viewer) ([]*SameRule, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	var progress string
	if err := e.db.QueryRowContext(ctx, `SELECT progress FROM job WHERE kind = 'same_sweep' AND about = ''`).Scan(&progress); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	var at map[string]int64
	json.Unmarshal([]byte(progress), &at)
	out := []*SameRule{}
	for _, row := range *e.sameRows.Load() {
		r := row.rule(c)
		if r == nil || row.removed {
			continue
		}
		if err := e.db.QueryRowContext(ctx, `SELECT count(DISTINCT k.record_id) FROM same_key k JOIN record r ON r.id = k.record_id AND r.deleted_at IS NULL WHERE k.rule_id = ?`, r.ID).Scan(&r.Guards); err != nil {
			return nil, err
		}
		if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM record WHERE object_id = ? AND deleted_at IS NULL`, r.o.ID).Scan(&r.Of); err != nil {
			return nil, err
		}
		if r.SweptAt == nil {
			r.Sweep = &SweepState{Total: r.Of}
			if at["rule"] == r.ID {
				r.Sweep.Done = at["done"]
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// SaveSameRule makes a rule (id 0) or changes one. A change to what a rule compares makes it a
// new rule whose sweep starts again; the old one's values go in the tick's slices. For an Admin.
func (e *Engine) SaveSameRule(ctx context.Context, v *Viewer, id int64, spec SameRuleSpec) (*SameRule, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	var was *sameRow
	if id != 0 {
		i := slices.IndexFunc(*e.sameRows.Load(), func(r *sameRow) bool { return r.id == id && !r.removed })
		if i < 0 {
			return nil, Refuse(404, "There's no such rule.")
		}
		was = (*e.sameRows.Load())[i]
		if spec.Object == "" {
			spec.Object = c.ByID[was.object].Name
		}
	}
	o, err := c.Object(spec.Object)
	if err != nil {
		return nil, err
	}
	var problems []FieldError
	say := func(field, text string, args ...any) {
		problems = append(problems, FieldError{field, fmt.Sprintf(text, args...)})
	}
	if o.Kind != "record" || !o.Stored() {
		return nil, Refuse(400, "Duplicate rules are for objects whose records have owners: %s are not.", o.Plural)
	}
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" || len(spec.Name) > 80 {
		say("name", "A rule needs a name, up to 80 characters.")
	}
	if len(spec.Parts) == 0 || len(spec.Parts) > 3 {
		say("parts", "A rule compares one, two or three things.")
	}
	var parts []map[string]any
	for _, p := range spec.Parts {
		if _, ok := hows[p.How]; !ok {
			say("parts", "%q is not a way to compare: email, phone, domain, name, company or exact.", p.How)
			continue
		}
		if len(p.Fields) == 0 || len(p.Fields) > 3 {
			say("parts", "Each thing compared is one, two or three fields.")
		}
		var ids []int64
		for _, name := range p.Fields {
			f := o.byName[name]
			switch {
			case f == nil:
				say("parts", "%s have no field called %s.", o.Plural, name)
			case f != o.name && (f.Column == "" || f.ReadOnly) || !slices.Contains(hows[p.How], f.Type) && !(f == o.name && (p.How == "name" || p.How == "company")):
				say("parts", "%s can't be compared as %s.", f.Label, p.How)
			default:
				ids = append(ids, f.ID)
			}
		}
		parts = append(parts, map[string]any{"fields": ids, "how": p.How})
	}
	if !slices.Contains([]string{"merge", "ask", "warn", "block"}, spec.Action) {
		say("action", "What a rule does is merge, ask, warn or block.")
	}
	if spec.Action == "merge" && (e.alikes[o.Name].Merging == nil || len(spec.Parts) != 1 || spec.Parts[0].How != "email") {
		var people []string
		for _, x := range c.Objects {
			if e.alikes[x.Name].Merging != nil {
				people = append(people, "a "+strings.ToLower(x.Label))
			}
		}
		say("action", "Only an exact address on %s is sure enough to merge by itself: ask a person instead.", either(people))
	}
	if spec.Sureness == 0 {
		spec.Sureness = map[string]int64{"merge": 100, "block": 90, "ask": 75, "warn": 60}[spec.Action]
	}
	if spec.Sureness < 1 || spec.Sureness > 100 {
		say("sureness", "How sure is from 1 to 100.")
	}
	spec.Survivor = cmp.Or(spec.Survivor, "older")
	if spec.Survivor != "older" && spec.Survivor != "newer" {
		say("survivor", "The record a merge keeps is the older or the newer.")
	}
	if spec.Source != "" && !sourceName.MatchString(spec.Source) {
		say("source", "A source is the name of a system, like salesforce.")
	}
	if len(problems) > 0 {
		return nil, &Error{Status: 400, Fields: problems}
	}
	active := spec.Active == nil || *spec.Active
	said, _ := json.Marshal(parts)
	err = e.write(ctx, v, func(w *work) error {
		var same bool
		if was != nil {
			old, _ := json.Marshal(was.parts)
			same = string(old) == string(said) && was.object == o.ID
		}
		var source any
		if spec.Source != "" {
			source = spec.Source
		}
		switch {
		case was != nil && same:
			err = w.Exec(`UPDATE _same_rule SET name = ?, does = ?, sureness = ?, survivor = ?, source = ?, is_active = ?, updated_at = ?, updated_by = ?,
				swept_at = CASE WHEN is_active = 0 AND ? THEN NULL ELSE swept_at END WHERE id = ?`,
				spec.Name, spec.Action, spec.Sureness, spec.Survivor, source, active, w.Now, w.Me(), active, id)
		default:
			if was != nil {
				if err := w.Exec(`UPDATE _same_rule SET removed_at = ?, is_active = 0 WHERE id = ?`, w.Now, id); err != nil {
					return err
				}
			}
			var made int64
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO _same_rule (object_id, name, parts, does, sureness, survivor, source, is_active, is_standard, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, o.ID, spec.Name, string(said), spec.Action, spec.Sureness, spec.Survivor, source, active,
				was != nil && was.standard, w.Now, w.Me()).Scan(&made)
			id = made
		}
		if err != nil {
			return mendedRule(err)
		}
		if err := w.Audit("duplicate_rule", map[bool]string{true: "made", false: "changed"}[was == nil], o.Name+"."+spec.Name, spec); err != nil {
			return err
		}
		return e.wake(w)
	})
	if err != nil {
		return nil, err
	}
	if err := e.LoadSame(ctx); err != nil {
		return nil, err
	}
	for _, r := range *e.sameRows.Load() {
		if r.id == id {
			return r.rule(e.Catalog()), nil
		}
	}
	return nil, Refuse(404, "There's no such rule.")
}

func mendedRule(err error) error {
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return &Error{Status: 400, Fields: []FieldError{{"name", "Another rule of this object has that name."}}}
	}
	return err
}

// RemoveSameRule takes a rule away: the pairs it found go, and its values in the tick's
// slices. One the CRM came with is switched off instead. For an Admin.
func (e *Engine) RemoveSameRule(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	err := e.write(ctx, v, func(w *work) error {
		var name string
		var standard bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, is_standard FROM _same_rule WHERE id = ? AND removed_at IS NULL`, id).Scan(&name, &standard); err == sql.ErrNoRows {
			return Refuse(404, "There's no such rule.")
		} else if err != nil {
			return err
		}
		if standard {
			return Refuse(400, "A rule the CRM came with is switched off, not removed.")
		}
		if err := w.Exec(`UPDATE _same_rule SET removed_at = ?, is_active = 0 WHERE id = ?`, w.Now, id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM same_pair WHERE rule_id = ?`, id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "same"})
		if err := w.Audit("duplicate_rule", "removed", name, nil); err != nil {
			return err
		}
		return e.wake(w)
	})
	if err != nil {
		return err
	}
	return e.LoadSame(ctx)
}

// wake brings the sweep forward to now, keeping where it had got to.
func (e *Engine) wake(w *work) error {
	return w.Exec(`INSERT INTO job (kind, about, run_at) VALUES ('same_sweep', '', ?) ON CONFLICT (kind, about) DO UPDATE SET run_at = min(run_at, excluded.run_at), failed_at = NULL`, w.Now)
}

// SamePair is a pair or a group in the queue: the records, and the pairs between them with
// the rule that found each.
type SameGroup struct {
	Records []map[string]any `json:"records"`
	Pairs   []SamePairOf     `json:"pairs"`
}

type SamePairOf struct {
	ID       int64    `json:"id"`
	Records  [2]int64 `json:"records"`
	Rule     int64    `json:"rule_id"`
	RuleName string   `json:"rule"`
	Sureness int64    `json:"sureness"`
	Fields   []string `json:"fields"` // what matched
	FoundAt  string   `json:"found_at"`
}

// SameQueue is a page of what waits for a person, for the viewer: only pairs whose two records
// they may read, found by rules that compare nothing hidden from them; pairs that share a
// record are one group. after is the last pair id of the page before.
func (e *Engine) SameQueue(ctx context.Context, v *Viewer, object string, after int64, limit int) ([]SameGroup, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	c := e.Catalog()
	rules := e.queueRules(c, v, object)
	if len(rules) == 0 {
		return []SameGroup{}, 0, nil
	}
	pairs, err := e.waiting(ctx, c, v, rules, fmt.Sprintf(" AND p.id > %d ORDER BY p.id LIMIT %d", after, limit))
	if err != nil {
		return nil, 0, err
	}
	var last int64
	if len(pairs) == limit {
		last = pairs[len(pairs)-1].ID
	}
	read := map[int64]map[string]any{}
	var kept []SamePairOf
	for _, p := range pairs {
		r := rules[p.Rule]
		p.RuleName = r.Name
		for _, part := range r.Parts {
			p.Fields = append(p.Fields, part.Fields...)
		}
		both := true
		for _, id := range p.Records {
			if read[id] != nil {
				continue
			}
			got, err := e.Get(ctx, v, r.Object, id, e.keyFields(v, r))
			if refused, ok := err.(*Error); ok && refused.Status == 404 {
				both = false
				break
			} else if err != nil {
				return nil, 0, err
			}
			got["_object"] = r.Object
			read[id] = got
		}
		if both {
			kept = append(kept, p)
		}
	}
	at, n := decisions(kept)
	out := make([]SameGroup, n)
	for i, p := range kept {
		g := &out[at[i]]
		g.Pairs = append(g.Pairs, p)
		for _, id := range p.Records {
			if !slices.ContainsFunc(g.Records, func(r map[string]any) bool { return r["id"] == id }) {
				g.Records = append(g.Records, read[id])
			}
		}
	}
	for _, g := range out {
		slices.SortFunc(g.Records, func(a, b map[string]any) int { return int(Num(a["id"]) - Num(b["id"])) })
	}
	return out, last, nil
}

// queueRules are the rules whose pairs may wait for the viewer: of an object (or every one),
// comparing nothing hidden from them, of an object they may read.
func (e *Engine) queueRules(c *Catalog, v *Viewer, object string) map[int64]*SameRule {
	rules := map[int64]*SameRule{}
	for _, row := range *e.sameRows.Load() {
		if r := row.rule(c); r != nil && !row.removed && (object == "" || r.Object == object) && !e.hides(v, r) && e.readable(c, v, r.o) {
			rules[r.ID] = r
		}
	}
	return rules
}

// waiting are the pairs that wait for a person and the viewer may decide: both records theirs to read.
func (e *Engine) waiting(ctx context.Context, c *Catalog, v *Viewer, rules map[int64]*SameRule, tail string) ([]SamePairOf, error) {
	s := e.Select(c, v, c.ByName["record"], false)
	query := fmt.Sprintf(`SELECT p.id, p.rule_id, p.record_id, p.other_id, p.sureness, p.found_at FROM same_pair p JOIN record a ON a.id = p.record_id JOIN record b ON b.id = p.other_id
		WHERE p.is_sure = 0 AND p.rule_id IN (%s) AND a.deleted_at IS NULL AND b.deleted_at IS NULL AND (%s) IS 1 AND (%s) IS 1%s`,
		Ints(slices.Collect(maps.Keys(rules))), s.Whichever("a"), s.Whichever("b"), tail)
	var pairs []SamePairOf
	err := Each(ctx, e.db, query, e.Params(c, v), func(rows *sql.Rows) error {
		var p SamePairOf
		err := rows.Scan(&p.ID, &p.Rule, &p.Records[0], &p.Records[1], &p.Sureness, &p.FoundAt)
		pairs = append(pairs, p)
		return err
	})
	return pairs, err
}

// decisions numbers each pair's group, in the order the groups first appear: pairs that share a
// record, directly or through others, are one group, one decision.
func decisions(pairs []SamePairOf) ([]int, int) {
	root := map[int64]int64{}
	var find func(int64) int64
	find = func(x int64) int64 {
		r, ok := root[x]
		if !ok || r == x {
			root[x] = x
			return x
		}
		root[x] = find(r)
		return root[x]
	}
	for _, p := range pairs {
		root[find(p.Records[0])] = find(p.Records[1])
	}
	at, groups := make([]int, len(pairs)), map[int64]int{}
	for i, p := range pairs {
		r := find(p.Records[0])
		if _, ok := groups[r]; !ok {
			groups[r] = len(groups)
		}
		at[i] = groups[r]
	}
	return at, len(groups)
}

// SameBy is a record alike by one thing alone, by the object's rules that compare only that and
// whose fields the viewer may see; or 0.
func (e *Engine) SameBy(ctx context.Context, v *Viewer, object, how, value string) (int64, error) {
	for _, r := range e.rulesOf(e.Catalog(), object) {
		if len(r.Parts) != 1 || r.Parts[0].How != how || e.hides(v, r) {
			continue
		}
		at := map[string]any{}
		for _, f := range r.fields[0] {
			at[f.Name] = value
		}
		for _, k := range r.keys(at, "", own(ctx, e.db)) {
			if ids, err := alike(ctx, e.db, r, 0, k, 1); err != nil || len(ids) > 0 {
				return append(ids, 0)[0], err
			}
		}
	}
	return 0, nil
}

// keyFields are what the queue shows of a record: its name, owner, when it was made and
// changed, and what the rule compares, as far as the viewer may see them.
func (e *Engine) keyFields(v *Viewer, r *SameRule) []string {
	fields := []string{"name", "owner_id", "created_at", "updated_at"}
	for _, p := range r.Parts {
		fields = append(fields, p.Fields...)
	}
	for _, f := range []string{"email", "phone", "account_id", "company", "website", "billing_city", "city"} {
		fields = append(fields, f)
	}
	var out []string
	for _, name := range fields {
		if f := r.o.byName[name]; f != nil && e.Access.Field(v, f) != "hidden" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// pairOf is a pair a viewer may see: both records readable, and a rule that compares nothing
// hidden from them. Anything else is not there, to them.
func (e *Engine) pairOf(ctx context.Context, q Queryer, v *Viewer, id int64) (*SamePairOf, *SameRule, error) {
	p := &SamePairOf{ID: id}
	err := q.QueryRowContext(ctx, `SELECT rule_id, record_id, other_id, sureness, found_at FROM same_pair WHERE id = ? AND is_sure = 0`, id).
		Scan(&p.Rule, &p.Records[0], &p.Records[1], &p.Sureness, &p.FoundAt)
	gone := Refuse(404, "That pair isn't waiting any more, or it isn't yours to see.")
	if err == sql.ErrNoRows {
		return nil, nil, gone
	} else if err != nil {
		return nil, nil, err
	}
	c := e.Catalog()
	var r *SameRule
	for _, row := range *e.sameRows.Load() {
		if row.id == p.Rule {
			r = row.rule(c)
		}
	}
	if r == nil || e.hides(v, r) {
		return nil, nil, gone
	}
	for _, x := range p.Records {
		if _, err := e.Get(ctx, v, r.Object, x, []string{"id"}); err != nil {
			return nil, nil, gone
		}
	}
	p.RuleName = r.Name
	for _, part := range r.Parts {
		p.Fields = append(p.Fields, part.Fields...)
	}
	return p, r, nil
}

// SamePairDetail is one pair with both records, what hangs on each, and what a merge would do.
type SamePairDetail struct {
	SamePairOf
	Records []map[string]any `json:"records"`
	Hangs   [][]Hanging      `json:"hangs"`
	Plan    *MergePlan       `json:"plan"`
}

// Hanging is how many of one kind of thing hang on a record, of those the viewer may read.
type Hanging struct {
	Object string `json:"object"`
	Field  string `json:"field,omitempty"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
}

// SamePair is one pair of the queue, for a person deciding it.
func (e *Engine) SamePair(ctx context.Context, v *Viewer, id int64) (*SamePairDetail, error) {
	p, r, err := e.pairOf(ctx, e.db, v, id)
	if err != nil {
		return nil, err
	}
	d := &SamePairDetail{SamePairOf: *p}
	for _, x := range p.Records {
		got, err := e.Get(ctx, v, r.Object, x, nil)
		if err != nil {
			return nil, err
		}
		d.Records = append(d.Records, got)
	}
	if d.Plan, err = e.SamePlan(ctx, v, r.Object, p.Records[0], p.Records[1], r.ID); err != nil {
		return nil, err
	}
	d.Hangs = [][]Hanging{d.Plan.Hangs[0], d.Plan.Hangs[1]}
	if d.Plan.Keep != p.Records[0] {
		d.Hangs[0], d.Hangs[1] = d.Hangs[1], d.Hangs[0]
	}
	return d, nil
}

// hangs counts what hangs on a record: the records that point at it, its files and tags.
func (e *Engine) hangs(ctx context.Context, v *Viewer, object string, id int64) ([]Hanging, error) {
	related, err := e.Related(ctx, v, object, id, 1)
	if err != nil {
		return nil, err
	}
	out := []Hanging{}
	for _, l := range related {
		if l.Count > 0 {
			out = append(out, Hanging{l.Object, l.Field, l.Label, l.Count})
		}
	}
	files, err := e.Files(ctx, v, object, id)
	if err != nil {
		return nil, err
	}
	tags, err := e.Tags(ctx, v, object, id)
	if err != nil {
		return nil, err
	}
	for _, h := range []Hanging{{"file", "", "Files", int64(len(files))}, {"tag", "", "Tags", int64(len(tags))}} {
		if h.Count > 0 {
			out = append(out, h)
		}
	}
	return out, nil
}

// SameApart says two records are not the same: the pair leaves the queue, and no rule ever
// offers it again, to anyone. For someone who may read both.
func (e *Engine) SameApart(ctx context.Context, v *Viewer, id int64) error {
	if _, _, err := e.pairOf(ctx, e.db, v, id); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var a, b int64
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM same_pair WHERE id = ? RETURNING record_id, other_id`, id).Scan(&a, &b); err == sql.ErrNoRows {
			return Refuse(404, "That pair isn't waiting any more, or it isn't yours to see.")
		} else if err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "same"})
		return w.Exec(`INSERT OR IGNORE INTO same_apart (record_id, other_id, decided_by, decided_at) VALUES (?, ?, ?, ?)`, a, b, w.Me(), w.Now)
	})
}

// SameFigures are the queue's numbers: how many decisions wait for the viewer (pairs that
// share a record are one), how many merges of records they may read were made this month, by a
// person and by a rule, and how many pairs a person kept apart this month, so every pair the
// month found is somewhere in them.
type SameFigures struct {
	Waiting      int64  `json:"waiting"`
	ByPeople     int64  `json:"merged_by_people"`
	ByRules      int64  `json:"merged_by_rules"`
	KeptApart    int64  `json:"kept_apart"`
	MonthStarted string `json:"month_started_at"`
}

func (e *Engine) SameFigures(ctx context.Context, v *Viewer) (*SameFigures, error) {
	c := e.Catalog()
	y, m, _ := e.Now().In(c.zone).Date()
	f := &SameFigures{MonthStarted: time.Date(y, m, 1, 0, 0, 0, 0, c.zone).UTC().Format(Stamp)}
	s := e.Select(c, v, c.ByName["record"], false)
	if rules := e.queueRules(c, v, ""); len(rules) > 0 {
		pairs, err := e.waiting(ctx, c, v, rules, "")
		if err != nil {
			return nil, err
		}
		_, n := decisions(pairs)
		f.Waiting = int64(n)
	}
	err := e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FILTER (WHERE m.merged_by IS NOT NULL), count(*) FILTER (WHERE m.merged_by IS NULL)
		FROM same_merge m JOIN record r ON r.id = m.keep_id WHERE m.merged_at >= :since AND m.undone_at IS NULL AND r.deleted_at IS NULL AND (%s) IS 1`, s.Whichever("r")),
		append(e.Params(c, v), sql.Named("since", f.MonthStarted))...).Scan(&f.ByPeople, &f.ByRules)
	if err != nil {
		return nil, err
	}
	err = e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM same_apart a JOIN record r ON r.id = a.record_id JOIN record o ON o.id = a.other_id
		WHERE a.decided_at >= :since AND r.deleted_at IS NULL AND o.deleted_at IS NULL AND (%s) IS 1 AND (%s) IS 1`, s.Whichever("r"), s.Whichever("o")),
		append(e.Params(c, v), sql.Named("since", f.MonthStarted))...).Scan(&f.KeptApart)
	return f, err
}
