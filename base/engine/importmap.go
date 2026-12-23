package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

type Mapping struct {
	Objects []ObjectMap `json:"objects"`
	Users   []UserMap   `json:"users"`
	// AsOf is the answers kept when it was read. Sent back with it, it is refused where somebody has answered since.
	AsOf string `json:"as_of,omitempty"`
	// Sent is what was sent when these were kept: the same sent once more loses nobody's answer.
	Sent string `json:"sent,omitempty"`
}

type ObjectMap struct {
	Source     string            `json:"source"`
	To         string            `json:"to"`
	Make       bool              `json:"make,omitempty"`
	Label      string            `json:"label,omitempty"`
	Plural     string            `json:"plural,omitempty"`
	Duplicates string            `json:"duplicates,omitempty"`
	Fill       string            `json:"fill,omitempty"`
	Defaults   map[string]string `json:"defaults,omitempty"`
	Fields     []FieldMap        `json:"fields"`
	Formulas   []string          `json:"formulas,omitempty"`
	Suggest    bool              `json:"suggest,omitempty"`
	Count      int64             `json:"count"`
	Said       int64             `json:"said,omitempty"`
	Unread     int64             `json:"unread,omitempty"`
	Problem    string            `json:"problem,omitempty"`
	Note       string            `json:"note,omitempty"`
	NotRead    string            `json:"not_read,omitempty"`
	Here       int64             `json:"here,omitempty"`
	Needs      []Needed          `json:"needs,omitempty"`
	Matched    string            `json:"matched,omitempty"`
	Spread     bool              `json:"is_spread,omitempty"`
}

type Needed struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Stage string `json:"stage,omitempty"`
	Rows  int64  `json:"rows"`
}

type FieldMap struct {
	Source  string            `json:"source"`
	To      string            `json:"to"`
	Make    bool              `json:"make,omitempty"`
	Values  map[string]string `json:"values,omitempty"`
	Type    string            `json:"type,omitempty"`
	Label   string            `json:"label,omitempty"`
	Seen    []string          `json:"seen,omitempty"`
	Problem string            `json:"problem,omitempty"`
	Note    string            `json:"note,omitempty"`
	Adds    []string          `json:"adds,omitempty"`
	NoMatch bool              `json:"no_match,omitempty"`
	Missing []string          `json:"missing,omitempty"`
	Nearest map[string]string `json:"nearest,omitempty"`
	By      string            `json:"by,omitempty"`
	Unsure  bool              `json:"is_unsure,omitempty"`
}

type UserMap struct {
	Source  string `json:"source"`
	Name    string `json:"name"`
	Email   string `json:"email,omitempty"`
	To      int64  `json:"to,omitempty"`
	Matched bool   `json:"is_matched,omitempty"`
	By      string `json:"matched_by,omitempty"`
	Records int64  `json:"records"`
	Team    bool   `json:"is_team,omitempty"`
	Left    bool   `json:"has_left,omitempty"`
	// Chosen says that somebody said who they are here, or that they are nobody. Like is somebody here of the same name, who may
	// be another: once what is theirs waits, or where two there share the name, only a person can say.
	Chosen bool  `json:"is_chosen,omitempty"`
	Like   int64 `json:"like,omitempty"`
}

type ImportPlan struct {
	Run       *ImportRun          `json:"run"`
	Mapping   Mapping             `json:"mapping"`
	Kept      bool                `json:"is_kept"`
	Problems  int                 `json:"problems"`
	Rows      int64               `json:"rows"`
	Of        Kinds               `json:"of"`
	Need      int64               `json:"need_bytes"`
	Free      int64               `json:"free_bytes"`
	ByItself  bool                `json:"runs_by_itself"`
	Made      []Made              `json:"made,omitempty"`
	Pipelines []bundle.Pipeline   `json:"pipelines,omitempty"`
	NotMoved  []bundle.Automation `json:"not_moved"`
	Earlier   []Earlier           `json:"earlier,omitempty"`
	Drafted   map[int]string      `json:"drafted,omitempty"`
	Beside    []*Field            `json:"beside,omitempty"`
}

var activityFields = []*Field{{Name: "kind", Label: "Type", Type: "picklist", Values: []Value{{Value: "note", Active: true}, {Value: "call", Active: true},
	{Value: "email", Active: true}, {Value: "meeting", Active: true}}}, {Name: "direction", Label: "Direction", Type: "picklist", Values: []Value{{Value: "in", Active: true}, {Value: "out", Active: true}}},
	{Name: "occurred_at", Label: "Date", Type: "datetime"}, {Name: "subject", Label: "Subject", Type: "text"}, {Name: "body", Label: "Body", Type: "long_text"},
	{Name: "duration_seconds", Label: "Duration", Type: "number"}, {Name: "outcome", Label: "Outcome", Type: "text"}, {Name: "is_public", Label: "Public", Type: "checkbox"},
	{Name: "on", Label: "On", Type: "lookup", Lookup: "*"}, {Name: "ends_at", Label: "End", Type: "datetime"},
	{Name: "from", Label: "From", Type: "text"}, {Name: "to", Label: "To", Type: "text"}, {Name: "cc", Label: "Cc", Type: "text"}}

var fileFields = []*Field{{Name: "name", Label: "File Name", Type: "text"}, {Name: "on", Label: "On", Type: "lookup", Lookup: "*"}}

func (c *Catalog) targets(to string) []*Field {
	switch to {
	case "activity":
		out := slices.Clone(activityFields)
		for _, f := range c.ByName["activity"].Fields {
			if f.Custom && f.Column != "" && f.Type != "formula" && f.Rollup == nil {
				out = append(out, f)
			}
		}
		return out
	case "file":
		return fileFields
	}
	o := c.ByName[to]
	if o == nil {
		return nil
	}
	var out []*Field
	if o.byName["first_name"] != nil && o.byName["last_name"] != nil {
		out = append(out, wholeName)
	}
	sets := c.landings[to].Sets
	for _, f := range o.Fields {
		typedOver := slices.ContainsFunc(o.Fields, func(x *Field) bool { return x.manual == f })
		if f.Name == "owner_id" && o.Kind == "record" || f.Column != "" && (!f.ReadOnly || f.manual != nil || slices.Contains(sets, f.Name)) && !typedOver && f.Type != "auto_number" && f.Type != "rank" && f.Object.Name != "record" {
			out = append(out, f)
		}
	}
	return out
}

var wholeName = &Field{Name: "_name", Label: "Full name", Type: "text"}

func split(whole string) (first, last string) {
	words := strings.Fields(whole)
	if len(words) < 2 {
		return "", whole
	}
	return strings.Join(words[:len(words)-1], " "), words[len(words)-1]
}

func target(c *Catalog, to, name string) *Field {
	if c.spreads(to) && strings.HasPrefix(name, "@") {
		return c.beside(name)
	}
	for _, f := range c.targets(to) {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func Norm(s string) string {
	s = strings.TrimSuffix(strings.ToLower(s), "__c")
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func Singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "ses") && !strings.HasSuffix(s, "ases"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss"):
		return s[:len(s)-1]
	}
	return s
}

var createdWords = map[string]bool{"createddate": true, "createdat": true, "createdon": true, "datecreated": true, "createdate": true, "created": true, "createtime": true}

var activityWords = map[string]string{"description": "body", "notes": "body", "content": "body", "comments": "body", "message": "body", "text": "body", "textbody": "body"}

func says(source string) int {
	switch Norm(source) {
	case "messagedate", "startdatetime":
		return 2
	}
	if createdWords[Norm(source)] {
		return 0
	}
	return 1
}

func (e *Engine) suggest(ctx context.Context, c *Catalog, r *ImportRun, kept *Mapping) (Mapping, error) {
	m := &r.Manifest
	sheet := r.Kind == "spreadsheet"
	var second map[string]bool
	if v := e.vendor(r.Kind); v != nil {
		second = v.Second
	}
	out := Mapping{Objects: []ObjectMap{}, Users: []UserMap{}}
	keptObject := func(name string) *ObjectMap {
		if kept == nil {
			return nil
		}
		for i := range kept.Objects {
			if kept.Objects[i].Source == name {
				return &kept.Objects[i]
			}
		}
		return nil
	}
	for _, so := range m.Objects {
		om := ObjectMap{Source: so.Name, Label: labelOf(so.Label, so.Name), Fields: []FieldMap{}}
		if k := keptObject(so.Name); k != nil {
			om.To, om.Make, om.Duplicates, om.Fill, om.Defaults = k.To, k.Make, k.Duplicates, k.Fill, k.Defaults
		} else {
			if om.To = c.objectFor(so); sheet && c.sheet != nil && (om.To == "" || !c.isNamed(so.Name, om.To)) {
				om.To = c.sheet.Object
			}
			if om.To == "" && (so.Custom || strings.HasSuffix(so.Name, "__c")) {
				om.Make = true
			}
		}
		if sheet && om.Duplicates == "" {
			om.Duplicates = "update"
		}
		first, fresh := map[string]int{}, []int{}
		for _, sf := range so.Fields {
			fm := FieldMap{Source: sf.Name, Type: sf.Type, Label: labelOf(sf.Label, sf.Name), Unsure: sf.Unsure && r.Summary.DayFirst == nil}
			var keptField *FieldMap
			if k := keptObject(so.Name); k != nil {
				for i := range k.Fields {
					if k.Fields[i].Source == sf.Name {
						keptField = c.still(om.To, k.Fields[i])
					}
				}
			}
			if keptField != nil {
				fm.To, fm.Make, fm.Values = keptField.To, keptField.Make, keptField.Values
			} else if !second[so.Name+"."+sf.Name] && !strings.HasPrefix(sf.Name, "standard::") {
				fm.To, fm.Make = c.suggestField(&om, sf, m, sheet)
				fresh = append(fresh, len(om.Fields))
				if i, twice := first[fm.To]; twice && !fm.Make && fm.To != "on" && !c.sharedBy(om.To, fm.To) {
					if says(sf.Name) <= says(om.Fields[i].Source) {
						fm.To = ""
					} else {
						om.Fields[i].To = ""
					}
				}
			}
			if fm.To != "" && !fm.Make && keptField == nil {
				first[fm.To] = len(om.Fields)
			}
			om.Fields = append(om.Fields, fm)
		}
		if err := e.ownFields(ctx, c, r, &om, fresh); err != nil {
			return out, err
		}
		out.Objects = append(out.Objects, om)
	}
	var err error
	out.Users, err = e.peopleThere(ctx, r, kept)
	return out, err
}

// still is what a mapping kept says of a field, without what an undone move took away: a field it made, or a status.
func (c *Catalog) still(object string, k FieldMap) *FieldMap {
	if k.To == "" || k.Make || object == "" {
		return &k
	}
	f := target(c, object, k.To)
	if f == nil {
		return nil
	}
	if f.Type == "stage" {
		k.Values = maps.Clone(k.Values)
		maps.DeleteFunc(k.Values, func(_, to string) bool { return to != newStage && c.stageNamed(object, to) == nil })
	}
	return &k
}

// peopleThere are the people and the teams of a run, each with who it is here: as somebody said, else by the email, else by a name
// nobody else has there or here.
func (e *Engine) peopleThere(ctx context.Context, r *ImportRun, kept *Mapping) ([]UserMap, error) {
	out := []UserMap{}
	byEmail, byName, err := e.peopleHere(ctx)
	if err != nil {
		return nil, err
	}
	waits := map[string]bool{}
	if err := Each(ctx, e.db, `SELECT substr(llocal_id, length(?1) + 1) FROM _user WHERE substr(llocal_id, 1, length(?1)) = ?1 UNION SELECT source_id FROM source_owner WHERE source = ?2 AND user_id IS NULL`,
		[]any{placeOf + r.Source + ":", r.Source}, func(rows *sql.Rows) error {
			var who string
			err := rows.Scan(&who)
			waits[who] = true
			return err
		}); err != nil {
		return nil, err
	}
	taken, called, said := map[int64]bool{}, map[string]int{}, map[string]UserMap{}
	if kept != nil {
		for _, k := range kept.Users {
			said[k.Source] = k
			taken[k.To] = taken[k.To] || k.Chosen
		}
	}
	for _, u := range r.Manifest.Users {
		if !u.Team && !u.System {
			called[nameKey(u.Name)]++
			taken[byEmail[strings.ToLower(u.Email)]] = true
		}
	}
	teams := map[string]bool{}
	err = Each(ctx, e.db, `SELECT lower(name) FROM _group WHERE gone_at IS NULL`, nil, func(rows *sql.Rows) error {
		var name string
		err := rows.Scan(&name)
		teams[name] = true
		return err
	})
	for _, u := range r.Manifest.Users {
		if u.System {
			continue
		}
		um := UserMap{Source: u.ID, Name: u.Name, Email: u.Email, Team: u.Team, Left: u.Left}
		if u.Team {
			um.Matched = teams[strings.ToLower(u.Name)]
			out = append(out, um)
			continue
		}
		name := nameKey(u.Name)
		um.Like = byName[name]
		switch k := said[u.ID]; {
		case k.Chosen:
			um.To, um.Chosen = k.To, true
		case byEmail[strings.ToLower(u.Email)] != 0:
			um.To, um.By, um.Matched, um.Like = byEmail[strings.ToLower(u.Email)], "email", true, 0
		case um.Like != 0 && called[name] == 1 && !taken[um.Like] && !waits[u.ID]:
			um.To, um.By, um.Matched, um.Like = um.Like, "name", true, 0
		default:
			um.To = k.To
		}
		if um.To != 0 {
			um.Like = 0
		}
		out = append(out, um)
	}
	return out, err
}

func nameKey(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

// peopleHere are who is here by their email, and by their name where it is one person's alone.
func (e *Engine) peopleHere(ctx context.Context) (byEmail, byName map[string]int64, err error) {
	byEmail, byName = map[string]int64{}, map[string]int64{}
	err = Each(ctx, e.db, `SELECT id, name, lower(email) FROM _user WHERE gone_at IS NULL`, nil, func(rows *sql.Rows) error {
		var id int64
		var name, email string
		err := rows.Scan(&id, &name, &email)
		if email != "" {
			byEmail[email] = id
		}
		if n := nameKey(name); n != "" {
			if _, two := byName[n]; two {
				id = 0
			}
			byName[n] = id
		}
		return err
	})
	return byEmail, byName, err
}

func (c *Catalog) sharedBy(to, name string) bool {
	f := target(c, cmp.Or(to, "-"), name)
	return f != nil && c.spreads(to) && (strings.HasPrefix(name, "@") || f.several())
}

func (c *Catalog) isNamed(source, object string) bool {
	o, key := c.ByName[object], Singular(Norm(source))
	return o != nil && (key == Norm(o.Name) || key == Norm(o.Label) || key == Singular(Norm(o.Plural)))
}

func (c *Catalog) suggestField(om *ObjectMap, sf bundle.Field, m *bundle.Manifest, sheet bool) (string, bool) {
	if om.Make {
		return fieldName(sf), true
	}
	if to := c.fieldFor(om.To, sf, m); to != "" {
		return to, false
	}
	if c.spreads(om.To) && isSheet(m) && (sf.ID || sf.Empty || c.sheet.Reads(sf.Name) == leftOut) {
		return "", false
	}
	if om.To != "" && om.To != "activity" && om.To != "file" && (sf.Custom || strings.HasSuffix(sf.Name, "__c") || sheet) && (!strings.HasSuffix(sf.Type, "lookup") || len(m.Setup) > 0) && !createdWords[Norm(sf.Name)] {
		return fieldName(sf), true
	}
	return "", false
}

func fieldName(sf bundle.Field) string {
	name, err := named("", cmp.Or(sf.Label, sf.Name))
	if err != nil {
		name, err = named(sf.Name, "")
	}
	if err != nil {
		name, _ = named("", "Field "+Norm(sf.Name))
	}
	return name
}

func (c *Catalog) objectFor(so bundle.Object) string {
	if so.Becomes != "" && (so.Becomes == "activity" || so.Becomes == "file" || c.ByName[so.Becomes] != nil && c.ByName[so.Becomes].Stored()) {
		return so.Becomes
	}
	words := strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(so.Name))
	first, last := "", ""
	if len(words) > 0 {
		first, last = words[0], words[len(words)-1]
	}
	for _, key := range []string{Norm(so.Name), Singular(Norm(so.Name)), Norm(so.Label), Singular(Norm(so.Plural)), Singular(Norm(first)), Singular(Norm(last))} {
		if key == "" {
			continue
		}
		if to := c.words.Objects[key]; to != "" {
			return to
		}
		for _, o := range c.Objects {
			if o.Stored() && o.RemovedAt == "" && (Norm(o.Name) == key || Norm(o.Label) == key || Singular(Norm(o.Plural)) == key) {
				return o.Name
			}
		}
	}
	return ""
}

// Fills is the field here that a field of a bundle would fill, by its name or its label. Blank: none.
func (e *Engine) Fills(object string, f bundle.Field, m *bundle.Manifest) string {
	return e.Catalog().fieldFor(object, f, m)
}

func (c *Catalog) fieldFor(to string, sf bundle.Field, m *bundle.Manifest) string {
	if to == "" {
		return ""
	}
	if (to == "activity" || to == "file") && sf.Type == "lookup" {
		return "on"
	}
	if slices.Contains(c.landings[to].Leaves, sf.Name) {
		return ""
	}
	key := Norm(sf.Name)
	if c.spreads(to) && isSheet(m) {
		if named := c.sheet.Reads(sf.Name); named == leftOut || sf.ID {
			return ""
		} else if named != "" {
			return named
		}
	}
	if to == "activity" && activityWords[key] != "" {
		return activityWords[key]
	}
	keys := []string{key, Norm(sf.Label), c.words.Own[to][key], c.words.Fields[key], c.words.Fields[Norm(sf.Label)]}
	for _, k := range keys {
		if k == "" {
			continue
		}
		for _, f := range c.targets(to) {
			if (Norm(f.Name) == k || Norm(f.Label) == k || f.Alias != "" && Norm(f.Alias) == k || f.Name == k ||
				strings.HasSuffix(f.Name, "_id") && Norm(strings.TrimSuffix(f.Name, "_id")) == k) && fits(sf, f, c, m) == "" {
				return f.Name
			}
		}
	}
	return ""
}

func isSheet(m *bundle.Manifest) bool { return strings.HasPrefix(m.Source, "spreadsheet:") }

func fits(sf bundle.Field, f *Field, c *Catalog, m *bundle.Manifest) string {
	is := func(types ...string) bool { return slices.Contains(types, sf.Type) }
	if strings.HasPrefix(f.Name, "@") || strings.HasPrefix(sf.Lookup, setupAt) || isSheet(m) && c.sheet != nil && f.Object != nil && (c.spreads(f.Object.Name) || f.Object.Name == "record") && (f.Type == "lookup" || f.several()) {
		return ""
	}
	words := map[string]string{"text": "text", "long_text": "text", "number": "a number", "currency": "money", "percent": "a percent", "date": "a day",
		"datetime": "a time", "checkbox": "yes or no", "picklist": "a choice", "multi_picklist": "choices", "email": "an email", "phone": "a phone", "url": "a web address",
		"lookup": "a link to another record", "stage": "a stage", "multi_lookup": "links to other records", "duration": "a length of time", "decimal": "a number"}
	no := fmt.Sprintf("%s can't fill %s, which is %s.", capital(cmp.Or(words[sf.Type], "This")), f.Label, cmp.Or(words[f.As()], "text"))
	switch f.As() {
	case "lookup":
		switch {
		case f.Name == "owner_id":
			if !is("lookup", "text", "email") {
				return no
			}
		case is("text"):
		case !is("lookup"):
			return no
		case f.Lookup == "*" || sf.Lookup == "*":
		default:
			if so := SourceObject(m, sf.Lookup); so != nil && c.objectFor(*so) != "" && c.objectFor(*so) != f.Lookup && !slices.Contains(c.family(c.ByName[f.Lookup]), c.ByName[c.objectFor(*so)]) {
				return fmt.Sprintf("%s points at %s there, and %s points at %s here.", labelOf(sf.Label, sf.Name), strings.ToLower(cmp.Or(so.Plural, labelOf(so.Label, so.Name))), f.Label, strings.ToLower(c.ByName[f.Lookup].Plural))
			}
		}
	case "multi_lookup":
		if !is("multi_lookup", "lookup", "text", "long_text") {
			return no
		}
	case "number", "percent", "currency", "duration", "decimal":
		if is("date", "datetime", "checkbox", "lookup", "email", "url", "multi_picklist", "multi_lookup") {
			return no
		}
	case "date", "datetime":
		if !is("date", "datetime", "text") {
			return no
		}
	case "checkbox":
		if !is("checkbox", "text", "number", "picklist") {
			return no
		}
	case "stage":
		if !is("stage", "picklist", "text") {
			return no
		}
	default:
		if is("lookup", "multi_lookup") {
			return no
		}
	}
	return ""
}

func labelOf(label, name string) string {
	if label == "" || label == name {
		return PlainName(name)
	}
	return label
}

func PlainName(name string) string {
	var b strings.Builder
	for i, r := range strings.ReplaceAll(strings.TrimSuffix(name, "__c"), "_", " ") {
		if i > 0 && unicode.IsUpper(r) && b.Len() > 0 && !unicode.IsUpper(rune(name[i-1])) && name[i-1] != '_' {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return name
	}
	first, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[n:]
}

func SourceObject(m *bundle.Manifest, name string) *bundle.Object {
	for i := range m.Objects {
		if m.Objects[i].Name == name {
			return &m.Objects[i]
		}
	}
	return nil
}

func (e *Engine) ImportMapping(ctx context.Context, v *Viewer, id int64) (*ImportPlan, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &ImportPlan{Run: r, Pipelines: r.Manifest.Pipelines, NotMoved: append([]bundle.Automation{}, r.Manifest.Automations...), Drafted: r.Summary.Drafted, Made: r.Summary.Made}
	var ticked sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT ticked_at FROM company`).Scan(&ticked); err != nil {
		return nil, err
	}
	if at, err := time.Parse(Stamp, ticked.String); err == nil {
		p.ByItself = e.Now().Sub(at) < 20*time.Minute
	}
	if !r.Held && r.State == "receiving" || r.State == "failed" && (r.Source == "" || r.FailedIn == "receiving") {
		return p, nil
	}
	c := e.Catalog()
	kept, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	if r.Held {
		if p.Mapping.Users, err = e.peopleThere(ctx, r, kept); err == nil {
			p.Free, err = e.Free()
		}
		return p, err
	}
	p.Kept = kept != nil
	if p.Earlier, err = e.earlier(ctx, r); err != nil {
		return nil, err
	}
	if p.Mapping, err = e.suggest(ctx, c, r, kept); err != nil {
		return nil, err
	}
	p.Mapping.AsOf = kept.version()
	return p, e.review(ctx, c, r, p)
}

func (e *Engine) PreviewImportMapping(ctx context.Context, v *Viewer, id int64, m Mapping) (*ImportPlan, error) {
	p, err := e.ImportMapping(ctx, v, id)
	if err != nil || len(p.Mapping.Objects) == 0 {
		return p, err
	}
	c := e.Catalog()
	for i := range m.Objects {
		om := &m.Objects[i]
		so := SourceObject(&p.Run.Manifest, om.Source)
		if so == nil {
			return nil, Refusing(400, i18n.T("import.no_object", "The bundle has no object {object}.", "object", om.Source))
		}
		if !om.Suggest {
			continue
		}
		fresh := []int{}
		om.Fields = nil
		for _, sf := range so.Fields {
			fm := FieldMap{Source: sf.Name, Type: sf.Type, Label: labelOf(sf.Label, sf.Name)}
			fm.To, fm.Make = c.suggestField(om, sf, &p.Run.Manifest, p.Run.Kind == "spreadsheet")
			om.Fields, fresh = append(om.Fields, fm), append(fresh, len(om.Fields))
		}
		if err := e.ownFields(ctx, c, p.Run, om, fresh); err != nil {
			return nil, err
		}
	}
	p.Mapping, p.Rows, p.Of, p.Problems = m, 0, Kinds{}, 0
	return p, e.review(ctx, c, p.Run, p)
}

func (e *Engine) keptMapping(ctx context.Context, source string) (*Mapping, error) {
	var raw string
	err := e.db.QueryRowContext(ctx, `SELECT mapping FROM import_mapping WHERE source = ?`, source).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var m Mapping
	return &m, json.Unmarshal([]byte(raw), &m)
}

func (e *Engine) review(ctx context.Context, c *Catalog, r *ImportRun, p *ImportPlan) error {
	db, err := e.Staging(r.ID, false)
	if err != nil {
		return err
	}
	defer db.Close()
	counts, unread := map[string]int64{}, map[string]int64{}
	var content int64
	err = Each(ctx, db, `SELECT source_object, sum(state <> 'refused' OR content <> ''), sum(length(content)), sum(state = 'refused' AND content = '') FROM import_row GROUP BY source_object`, nil, func(rows *sql.Rows) error {
		var name string
		var n, size, bad int64
		err := rows.Scan(&name, &n, &size, &bad)
		counts[name], unread[name] = n, bad
		if moved(&p.Mapping, name) {
			content += size
		}
		return err
	})
	if err != nil {
		return err
	}
	m := &p.Mapping
	said := func(source string) string {
		if so := SourceObject(&r.Manifest, source); so != nil {
			return labelOf(so.Label, so.Name)
		}
		return PlainName(source)
	}
	for i := range m.Objects {
		om := &m.Objects[i]
		om.Count, om.Unread = counts[om.Source], unread[om.Source]
		om.Said, om.Problem, om.Note, om.Here, om.Needs, om.Suggest, om.Matched, om.Formulas = 0, "", "", 0, nil, false, "", nil
		for j := range om.Fields {
			fm := &om.Fields[j]
			fm.Problem, fm.Note, fm.Adds, fm.Missing, fm.NoMatch, fm.Seen, fm.Nearest, fm.By = "", "", nil, nil, false, nil, nil, ""
		}
		so := SourceObject(&r.Manifest, om.Source)
		if r.Kind == "spreadsheet" && so != nil {
			om.Matched = "identity"
			if slices.ContainsFunc(so.Fields, func(f bundle.Field) bool { return f.ID }) {
				om.Matched = "id"
			}
		}
		if so != nil && so.Count > om.Count+om.Unread {
			om.Said = so.Count
		}
		if so != nil {
			om.Plural, om.NotRead = so.Plural, so.NotRead
			for _, f := range c.unmade(om.To, so.Formulas) {
				om.Formulas = append(om.Formulas, f.Label)
			}
		}
		switch {
		case om.To == "" && !om.Make:
			om.Note = "left out"
			continue
		case om.Make:
			om.Note = "yours"
		case om.To != "activity" && om.To != "file" && (c.ByName[om.To] == nil || !c.ByName[om.To].Stored() || c.ByName[om.To].RemovedAt != ""):
			om.Problem = fmt.Sprintf("There's no object %s here.", om.To)
		case om.To != "activity" && om.To != "file":
			if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM record WHERE object_id = ? AND deleted_at IS NULL`, c.ByName[om.To].ID).Scan(&om.Here); err != nil {
				return err
			}
		}
		p.Rows += om.Count
		p.Of.add(cmp.Or(om.To, "new"), om.Count)
		filled, fills := map[string]string{}, map[string]string{}
		for _, fm := range om.Fields {
			if fm.To != "" && fills[fm.To] == "" {
				fills[fm.To] = fm.Label
			}
		}
		for j := range om.Fields {
			fm := &om.Fields[j]
			sf := bundle.Field{Name: fm.Source, Type: fm.Type}
			if so != nil {
				for _, f := range so.Fields {
					if f.Name == fm.Source {
						sf = f
					}
				}
			}
			if fm.To == "" && sf.ID {
				fm.Note = "id"
				continue
			}
			if fm.To == "" && createdWords[Norm(sf.Name)] && om.To != "activity" && om.To != "file" {
				fm.Note = "created"
				continue
			}
			if fm.To == "" {
				if to := c.fieldFor(om.To, sf, &r.Manifest); to != "" && fills[to] != "" {
					fm.Note, fm.By = "second", fills[to]
				} else if c.spreads(om.To) && isSheet(&r.Manifest) && (sf.Empty || c.sheet.Reads(sf.Name) == leftOut) || slices.Contains(c.landings[om.To].Leaves, sf.Name) {
					fm.Note = map[bool]string{true: "empty", false: "left"}[sf.Empty]
				} else {
					fm.NoMatch = !om.Make && to == ""
				}
				continue
			}
			if was, twice := filled[fm.To]; twice && fm.To != "on" && !c.sharedBy(om.To, fm.To) {
				fm.Problem = fmt.Sprintf("%s fills it too: pick one.", was)
				continue
			}
			filled[fm.To] = labelOf(sf.Label, sf.Name)
			if fm.Make {
				fm.Note = "yours"
				switch {
				case sf.Type == "lookup" && sf.Lookup == "*":
					fm.Problem = "A link to any kind of record can't be made into a field: leave it out."
				case sf.Type == "lookup" && sf.Lookup != "user" && sf.Lookup != "team" && !moved(&p.Mapping, sf.Lookup):
					fm.Problem = fmt.Sprintf("It points at %s, which is left out: bring %s too, or leave this out.", said(sf.Lookup), said(sf.Lookup))
				}
				continue
			}
			f := target(c, cmp.Or(om.To, "-"), fm.To)
			if f == nil && !om.Make {
				fm.Problem = fmt.Sprintf("%s have no field %s that can be filled.", cmp.Or(label(c, om.To), om.To), fm.To)
				continue
			}
			if f == nil {
				continue
			}
			if why := fits(sf, f, c, &r.Manifest); why != "" {
				fm.Problem = why
				continue
			}
			if Norm(f.Name) == Norm(fm.Source) && f.Name == "id" {
				fm.Note = "kept"
			}
			switch {
			case f.Name == "owner_id":
				fm.Note = "people"
			case f.Type == "picklist" || f.Type == "multi_picklist" || f.Type == "stage":
				seen, err := held(ctx, db, om.Source, sf)
				if err != nil {
					return err
				}
				for _, pl := range r.Manifest.Pipelines {
					if pl.Object == om.Source && pl.Field == fm.Source && len(sf.Values) == 0 {
						seen = nil
						for _, st := range pl.Stages {
							seen = append(seen, st.Name)
						}
					}
				}
				if r.Kind == "spreadsheet" && f.Type == "stage" {
					if seen, err = e.ownStages(ctx, c, db, om, fm, so, seen); err != nil {
						return err
					}
				}
				fm.Seen = seen
				var stages []bundle.Stage
				for _, pl := range r.Manifest.Pipelines {
					if pl.Object == om.Source && pl.Field == fm.Source {
						stages = append(stages, pl.Stages...)
					}
				}
				if f.Type == "stage" {
					for _, v := range splitAll(seen) {
						if fm.Values[v] != "" || c.stageNamed(om.To, v) != nil {
							continue
						}
						becomes := ""
						if c.landings[om.To].Stage != nil {
							becomes = newStage
						} else if like := c.stageLike(om.To, v); like != nil {
							becomes = like.Name
						}
						if becomes != "" {
							if fm.Values == nil {
								fm.Values = map[string]string{}
							}
							fm.Values[v] = becomes
						}
					}
				}
				fm.Problem, fm.Note, fm.Adds, fm.Missing = c.values(om.To, f, fm, seen)
				for _, v := range fm.Missing {
					if near := c.nearest(om.To, v, stages); near != "" {
						if fm.Nearest == nil {
							fm.Nearest = map[string]string{}
						}
						fm.Nearest[v] = near
					}
				}
			}
		}
		if om.Problem == "" && !om.Make && om.To != "activity" && om.To != "file" && om.Count > 0 {
			if om.Needs, err = e.needs(ctx, c, db, r, om, filled); err != nil {
				return err
			}
			if len(om.Needs) > 0 {
				n := om.Needs[0]
				om.Problem = fmt.Sprintf("Nothing fills %s, which every %s needs: give one for those that lack it.", n.Label, strings.ToLower(c.ByName[om.To].Label))
				if n.Stage != "" {
					om.Problem = fmt.Sprintf("Nothing fills %s, which a record needs at %s: give one for those that lack it.", n.Label, n.Stage)
				}
			}
		}
	}
	if len(m.Users) > 0 {
		owned := map[string]int64{}
		err := Each(ctx, db, `SELECT json_extract(nullif(content, ''), '$.owner') AS o, count(*) FROM import_row WHERE o IS NOT NULL GROUP BY o`, nil, func(rows *sql.Rows) error {
			var who string
			var n int64
			err := rows.Scan(&who, &n)
			owned[who] = n
			return err
		})
		if err != nil {
			return err
		}
		for i := range m.Users {
			m.Users[i].Records = owned[m.Users[i].Source]
		}
	}
	for _, om := range m.Objects {
		for _, fm := range om.Fields {
			if fm.Problem != "" {
				p.Problems += max(1, len(fm.Missing))
			}
		}
		if om.Problem != "" {
			p.Problems += max(1, len(om.Needs))
		}
	}
	p.Need = estimate(p.Rows, content)
	p.Made = r.Summary.Made
	if r.Kind == "spreadsheet" {
		if p.Beside, err = e.besides(ctx); err != nil {
			return err
		}
	}
	if r.Kind == "bundle" {
		if _, b, done, err := e.source(r); err == nil {
			p.Need += b.Files()
			done()
		}
	}
	p.Free, err = e.Free()
	return err
}

func estimate(rows, content int64) int64 {
	kept := content*3/2 + rows*100
	return kept + min(kept, 64<<20)
}

func moved(m *Mapping, source string) bool {
	for _, om := range m.Objects {
		if om.Source == source {
			return om.To != "" || om.Make
		}
	}
	return false
}

func label(c *Catalog, name string) string {
	if o := c.ByName[name]; o != nil {
		return o.Plural
	}
	return map[string]string{"activity": "Activities", "file": "Files"}[name]
}

func held(ctx context.Context, db *sql.DB, object string, sf bundle.Field) ([]string, error) {
	seen, err := distinct(ctx, db, object, sf.Name)
	out := slices.Clone(sf.Values)
	for _, v := range splitAll(seen) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, err
}

func distinct(ctx context.Context, db *sql.DB, object, field string) ([]string, error) {
	var out []string
	err := Each(ctx, db, `SELECT v FROM (SELECT trim(CAST(e.value AS TEXT)) AS v FROM (SELECT content, '$.fields.' || json_quote(?) AS at FROM import_row WHERE source_object = ? AND content <> '') r,
		json_each(iif(json_type(r.content, r.at) = 'array', json_extract(r.content, r.at), json_array(json_extract(r.content, r.at)))) e) WHERE v <> '' GROUP BY v ORDER BY count(*) DESC, v LIMIT 60`, []any{field, object}, func(rows *sql.Rows) error {
		var v string
		err := rows.Scan(&v)
		out = append(out, v)
		return err
	})
	return out, err
}

func (c *Catalog) values(object string, f *Field, fm *FieldMap, seen []string) (problem, note string, adds, missing []string) {
	var added []string
	for _, v := range seen {
		for _, one := range strings.Split(v, ";") {
			one = strings.TrimSpace(one)
			if one == "" {
				continue
			}
			to := fm.Values[one]
			if to == "" {
				to = one
			}
			if f.Type == "stage" && to == newStage {
				continue
			}
			if f.Type == "stage" {
				if c.stageNamed(object, to) == nil && !slices.Contains(missing, one) {
					missing = append(missing, one)
				}
				continue
			}
			// One that is offered no more is here all the same.
			here := slices.ContainsFunc(f.Values, func(v Value) bool { return strings.EqualFold(v.Value, to) || strings.EqualFold(v.Label, to) })
			if !here && len(f.Values) > 0 && !slices.Contains(added, one) {
				added = append(added, one)
			}
		}
	}
	switch {
	case len(missing) > 0:
		return fmt.Sprintf("%s: no stage here. Pick one for each.", strings.Join(missing, ", ")), "", nil, missing
	case len(added) == 1:
		return "", "adds " + added[0], added, nil
	case len(added) > 1:
		return "", fmt.Sprintf("adds %d values", len(added)), added, nil
	}
	return "", "", nil, nil
}

func (c *Catalog) stageLike(object, name string) *Stage {
	want := strings.Fields(strings.ToLower(name))
	var like *Stage
	for _, p := range c.Pipelines {
		if p.Object != object || len(want) == 0 {
			continue
		}
		for _, st := range p.Stages {
			words := strings.Fields(strings.ToLower(st.Name))
			if st.Active && !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(words, w) }) {
				if like != nil && !strings.EqualFold(like.Name, st.Name) {
					return nil
				}
				like = st
			}
		}
	}
	return like
}

func (c *Catalog) nearest(object, name string, there []bundle.Stage) string {
	kind := func(category string) string {
		switch category {
		case "won", "solved", "closed":
			return "done"
		case "lost":
			return "lost"
		}
		return "open"
	}
	at := slices.IndexFunc(there, func(s bundle.Stage) bool { return strings.EqualFold(s.Name, name) })
	if at < 0 {
		return ""
	}
	src := there[at]
	var same []bundle.Stage
	for _, s := range there {
		if kind(s.Category) == kind(src.Category) {
			same = append(same, s)
		}
	}
	place := func(i, n int) float64 {
		if n < 2 {
			return 0
		}
		return float64(i) / float64(n-1)
	}
	from := place(slices.IndexFunc(same, func(s bundle.Stage) bool { return s.Name == src.Name }), len(same))
	var pl *Pipeline
	for _, p := range c.Pipelines {
		if p.Object == object && (pl == nil || p.Default) {
			pl = p
		}
	}
	if pl == nil {
		return ""
	}
	ours := func(st *Stage) string {
		switch {
		case st.kind.Lost:
			return "lost"
		case st.Over:
			return "done"
		}
		return "open"
	}
	var here []*Stage
	for _, st := range pl.Stages {
		if st.Active && ours(st) == kind(src.Category) {
			here = append(here, st)
		}
	}
	best, gap := "", 2.0
	for i, st := range here {
		d := place(i, len(here)) - from
		if src.Probability != nil && st.Probability != nil {
			d = float64(*st.Probability-*src.Probability) / 100
		}
		if d < 0 {
			d = -d
		}
		if d < gap-1e-9 {
			best, gap = st.Key, d
		}
	}
	return best
}

func (c *Catalog) stageNamed(object, name string) *Stage {
	for _, p := range c.Pipelines {
		if p.Object != object {
			continue
		}
		for _, st := range p.Stages {
			if strings.EqualFold(st.Key, strings.TrimSpace(name)) {
				return st
			}
		}
	}
	return nil
}

func (e *Engine) needs(ctx context.Context, c *Catalog, db *sql.DB, r *ImportRun, om *ObjectMap, filled map[string]string) ([]Needed, error) {
	o := c.ByName[om.To]
	if o == nil {
		return nil, nil
	}
	var out []Needed
	answered := func(f *Field) bool { return filled[f.Name] != "" || om.Defaults[f.Name] != "" }
	for _, f := range o.Fields {
		if by := SourceObject(&r.Manifest, om.Source); c.spreads(o.Name) && isSheet(&r.Manifest) && !slices.Contains(c.sheet.Needs(om.fills(by)), f.Name) {
			continue
		}
		if !f.Required || f.ReadOnly || f.Column == "" || f.Default != "" || f.Type == "auto_number" || f.Type == "checkbox" || answered(f) {
			continue
		}
		if f.Type == "picklist" && slices.ContainsFunc(f.Values, func(v Value) bool { return v.Default }) || f.Type == "stage" {
			continue
		}
		out = append(out, Needed{Field: f.Name, Label: f.Label, Rows: om.Count})
	}
	var stage *FieldMap
	for i := range om.Fields {
		if f := target(c, om.To, om.Fields[i].To); f != nil && f.Type == "stage" {
			stage = &om.Fields[i]
		}
	}
	if stage == nil {
		return out, nil
	}
	at := map[*Stage]int64{}
	err := Each(ctx, db, `SELECT trim(CAST(json_extract(nullif(content, ''), '$.fields.' || json_quote(?)) AS TEXT)) AS v, count(*) FROM import_row WHERE source_object = ? AND content <> '' GROUP BY v ORDER BY min(id)`,
		[]any{stage.Source, om.Source}, func(rows *sql.Rows) error {
			var v sql.NullString
			var n int64
			if err := rows.Scan(&v, &n); err != nil {
				return err
			}
			if st := c.stageNamed(om.To, cmp.Or(stage.Values[v.String], v.String)); st != nil {
				at[st] += n
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if at[st] == 0 {
				continue
			}
			for _, n := range p.Needs(st) {
				f := o.byName[n.Field]
				if !n.Blocking || f == nil || answered(f) || slices.ContainsFunc(out, func(x Needed) bool { return x.Field == f.Name }) {
					continue
				}
				out = append(out, Needed{Field: f.Name, Label: f.Label, Stage: st.Name, Rows: at[st]})
			}
		}
	}
	return out, nil
}

// SaveImportMapping keeps a mapping, and makes in Setup what it says to make.
func (e *Engine) SaveImportMapping(ctx context.Context, v *Viewer, id int64, m Mapping) (*ImportPlan, error) {
	r, err := e.mappable(ctx, v, id, &m)
	if err == nil {
		err = e.noneSince(ctx, r, &m)
	}
	if err != nil {
		return nil, err
	}
	if err := e.makeMapped(ctx, v, r, &m); err != nil {
		return nil, err
	}
	return e.keepMapping(ctx, v, r, m, false)
}

// noneSince refuses a mapping that was read before somebody else changed it.
func (e *Engine) noneSince(ctx context.Context, r *ImportRun, m *Mapping) error {
	of := m.AsOf
	m.AsOf, m.Sent = "", ""
	m.Sent = m.version()
	if of == "" {
		return nil
	}
	kept, err := e.keptMapping(ctx, r.Source)
	if err == nil && kept.version() != of && (kept == nil || kept.Sent != m.Sent) {
		err = Refusing(409, overtaken)
	}
	return err
}

func (m *Mapping) version() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))[:16]
}

func (e *Engine) mappable(ctx context.Context, v *Viewer, id int64, m *Mapping) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "mapping" && r.State != "ready" {
		return nil, Refusing(409, i18n.T("import.cant_map", "This import can't be mapped now: it is {state}.", "state", r.State))
	}
	for _, om := range m.Objects {
		if SourceObject(&r.Manifest, om.Source) == nil {
			return nil, Refusing(400, i18n.T("import.no_object", "The bundle has no object {object}.", "object", om.Source))
		}
		if om.Duplicates != "" && !slices.Contains([]string{"update", "skip", "add"}, om.Duplicates) {
			return nil, Refusing(400, i18n.T("import.duplicates", "What a duplicate does is update, skip or add."))
		}
	}
	return r, nil
}

func (e *Engine) makeMapped(ctx context.Context, v *Viewer, r *ImportRun, m *Mapping) error {
	for i := range m.Objects {
		om := &m.Objects[i]
		for j := range om.Fields {
			fm := &om.Fields[j]
			for there, to := range fm.Values {
				if to != newStage {
					continue
				}
				was, err := e.stageThere(ctx, r, om, fm, there)
				if err != nil {
					return err
				}
				if err := e.addStage(ctx, v, om.To, was); err != nil {
					return err
				}
				fm.Values[there] = there
				r.Summary.Made = append(r.Summary.Made, Made{Object: om.To, Field: stageMade + there, Label: there})
			}
		}
	}
	to := map[string]string{}
	for i := range m.Objects {
		om := &m.Objects[i]
		so := SourceObject(&r.Manifest, om.Source)
		if om.Make {
			label := labelOf(om.Label, so.Name)
			if name, err := named("", label); err == nil && e.Catalog().ByName[name] != nil && e.Catalog().ByName[name].Custom && e.Catalog().ByName[name].RemovedAt == "" {
				om.To, om.Make = name, false
			} else {
				plural := so.Plural
				if plural == "" || plural == so.Name+"s" {
					plural = label + "s"
				}
				o, err := e.MakeObject(ctx, v, ObjectSpec{Label: label, Plural: plural})
				if err != nil {
					return err
				}
				om.To, om.Make = o.Name, false
				r.Summary.Made = append(r.Summary.Made, Made{Object: o.Name, Label: o.Plural})
			}
		}
		to[om.Source] = om.To
	}
	if err := e.review(ctx, e.Catalog(), r, &ImportPlan{Run: r, Mapping: *m}); err != nil {
		return err
	}
	for i := range m.Objects {
		om := &m.Objects[i]
		so := SourceObject(&r.Manifest, om.Source)
		for j := range om.Fields {
			fm := &om.Fields[j]
			if fm.Make && fm.Problem != "" {
				continue
			}
			if !fm.Make || om.To == "" || om.To == "activity" || om.To == "file" {
				fm.Make = false
				continue
			}
			var sf bundle.Field
			for _, f := range so.Fields {
				if f.Name == fm.Source {
					sf = f
				}
			}
			spec := FieldSpec{Object: om.To, Label: labelOf(sf.Label, sf.Name), Type: madeType(sf.Type), Kind: sf.Kind, Help: sf.Help}
			person := sf.Lookup == "user" || sf.Lookup == "team"
			if sf.Type == "lookup" && (person || to[sf.Lookup] != "" && to[sf.Lookup] != "activity" && to[sf.Lookup] != "file") {
				spec.Type, spec.Lookup, spec.OnDelete = "lookup", cmp.Or(to[sf.Lookup], sf.Lookup), "clear"
			} else if sf.Type == "multi_lookup" && (person || to[sf.Lookup] != "") {
				spec.Type, spec.Lookup = sf.Type, cmp.Or(to[sf.Lookup], sf.Lookup)
			}
			if spec.Type == "picklist" || spec.Type == "multi_picklist" {
				db, err := e.Staging(r.ID, false)
				if err != nil {
					return err
				}
				seen, err := held(ctx, db, om.Source, sf)
				db.Close()
				if err != nil {
					return err
				}
				for _, s := range splitAll(seen) {
					look := sf.Looks[s]
					spec.Values = append(spec.Values, Value{Value: s, Label: cmp.Or(look.Label, strings.TrimPrefix(s, sf.Under[s]+"/")), Color: look.Color, Default: look.Default, Parent: sf.Under[s], Active: true})
				}
			}
			if own := e.Catalog().fieldFor(om.To, sf, &r.Manifest); own != "" && !e.Catalog().ByName[om.To].byName[own].Custom {
				fm.To, fm.Make = own, false
				continue
			}
			if existing := e.Catalog().ByName[om.To].byName[fm.To]; existing != nil && existing.Custom {
				fm.Make = false
				continue
			}
			f, err := e.MakeField(ctx, v, spec)
			if err != nil {
				var refusal *Error
				if errors.As(err, &refusal) && strings.Contains(refusal.Text, "already have a field") {
					fm.Make = false
					continue
				}
				return err
			}
			fm.To, fm.Make = f.Name, false
			r.Summary.Made = append(r.Summary.Made, Made{Object: om.To, Field: f.Name, Label: f.Label})
		}
	}
	if err := e.makeFormulas(ctx, v, r, m); err != nil {
		return err
	}
	plan := &ImportPlan{Run: r, Mapping: *m}
	if err := e.review(ctx, e.Catalog(), r, plan); err != nil {
		return err
	}
	for _, om := range plan.Mapping.Objects {
		for _, fm := range om.Fields {
			f := target(e.Catalog(), cmp.Or(om.To, "-"), fm.To)
			if f == nil || fm.Problem != "" || f.Type != "picklist" && f.Type != "multi_picklist" || f.valuesOf != 0 || om.To == "activity" {
				continue
			}
			var sf bundle.Field
			for _, x := range SourceObject(&r.Manifest, om.Source).Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			values, made := slices.Clone(f.Values), []Made{}
			is := func(there string) func(Value) bool {
				return func(x Value) bool { return x.Value == cmp.Or(fm.Values[there], there) }
			}
			// A choice nobody here has renamed takes the name it was given there.
			for _, s := range sf.Values {
				at, look := slices.IndexFunc(values, is(s)), sf.Looks[s]
				if at < 0 || look.Label == "" || values[at].Label != values[at].unnamed() || slices.ContainsFunc(values, func(x Value) bool { return strings.EqualFold(x.Label, look.Label) }) {
					continue
				}
				was := values[at]
				values[at].Label, values[at].Color, values[at].Meaning = look.Label, look.Color, look.Meaning
				made = append(made, Made{Object: om.To, Field: f.Name, Label: look.Label, Value: was.Value, Was: &was})
			}
			for _, s := range splitAll(fm.Seen) {
				to := cmp.Or(fm.Values[s], s)
				if _, ok := f.PickValue(to, false); ok || slices.ContainsFunc(values, is(s)) {
					continue
				}
				at, look := len(values), sf.Looks[s]
				for i := len(sf.Values) - 1; i >= 0 && sf.Values[i] != s; i-- {
					if here := slices.IndexFunc(values, is(sf.Values[i])); here >= 0 {
						at = here
					}
				}
				one := Value{Value: to, Label: look.Label, Color: look.Color, Meaning: look.Meaning, Parent: sf.Under[s], Active: true}
				one.Label = cmp.Or(one.Label, one.unnamed())
				values, made = slices.Insert(values, at, one), append(made, Made{Object: om.To, Field: f.Name, Label: one.Label, Value: to})
			}
			if len(made) > 0 && len(f.Values) > 0 {
				if err := e.ChangeField(ctx, v, om.To, f.Name, map[string]any{"values": values}); err != nil {
					return err
				}
				r.Summary.Made = append(r.Summary.Made, made...)
			}
		}
	}
	return nil
}

func (c *Catalog) unmade(object string, formulas []bundle.Formula) []bundle.Formula {
	o := c.ByName[object]
	if o == nil || !o.Stored() {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(formulas), func(f bundle.Formula) bool {
		return slices.ContainsFunc(o.Fields, func(x *Field) bool { return x.Name == f.Name || strings.EqualFold(x.Label, f.Label) })
	})
}

// makeFormulas makes the fields that are worked out once those they read are here. One that reads a field left out stays out.
func (e *Engine) makeFormulas(ctx context.Context, v *Viewer, r *ImportRun, m *Mapping) error {
	for _, om := range m.Objects {
		for _, f := range e.Catalog().unmade(om.To, SourceObject(&r.Manifest, om.Source).Formulas) {
			made, err := e.MakeField(ctx, v, FieldSpec{Object: om.To, Name: f.Name, Label: f.Label, Help: f.Help, Type: "formula", Formula: f.Formula, FormulaType: f.Gives})
			if TurnedDown(err) {
				continue
			} else if err != nil {
				return err
			}
			r.Summary.Made = append(r.Summary.Made, Made{Object: om.To, Field: made.Name, Label: made.Label})
		}
	}
	return nil
}

const keepsMapping = `INSERT INTO import_mapping (source, mapping, updated_at, updated_by) VALUES (?, ?, ?, ?)
	ON CONFLICT (source) DO UPDATE SET mapping = excluded.mapping, updated_at = excluded.updated_at, updated_by = excluded.updated_by`

func (e *Engine) keepMapping(ctx context.Context, v *Viewer, r *ImportRun, m Mapping, moving bool) (*ImportPlan, error) {
	keep := Mapping{Users: slices.Clone(m.Users), Sent: m.Sent}
	for _, om := range m.Objects {
		om.Count, om.Said, om.Unread, om.Problem, om.Note, om.Plural, om.Here, om.Needs, om.Suggest, om.Matched, om.NotRead, om.Formulas = 0, 0, 0, "", "", "", 0, nil, false, "", "", nil
		if om.Fill != "replace" {
			om.Fill = ""
		}
		for k, v := range om.Defaults {
			if strings.TrimSpace(v) == "" {
				delete(om.Defaults, k)
			}
		}
		if len(om.Defaults) == 0 {
			om.Defaults = nil
		}
		om.Fields = slices.Clone(om.Fields)
		for j := range om.Fields {
			om.Fields[j] = FieldMap{Source: om.Fields[j].Source, To: om.Fields[j].To, Make: om.Fields[j].Make, Values: om.Fields[j].Values}
			if len(om.Fields[j].Values) == 0 {
				om.Fields[j].Values = nil
			}
		}
		keep.Objects = append(keep.Objects, om)
	}
	alone, err := e.peopleThere(ctx, r, nil)
	if err != nil {
		return nil, err
	}
	for i := range keep.Users {
		for _, u := range alone {
			if u.Source == keep.Users[i].Source && u.To != keep.Users[i].To {
				keep.Users[i].Chosen = true
			}
		}
		keep.Users[i].Like = 0
		keep.Users[i].Records, keep.Users[i].Matched, keep.Users[i].Team, keep.Users[i].By = 0, false, false, ""
	}
	raw, _ := json.Marshal(keep)
	was, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	if was != nil {
		was.Sent = keep.Sent
	}
	state := r.State
	if state == "ready" && was.version() != keep.version() && !moving {
		state, r.Summary.Trial = "mapping", nil
	}
	summary, _ := json.Marshal(r.Summary)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = ?, summary = ? WHERE id = ?`, state, string(summary), r.ID); err != nil {
		return nil, err
	}
	if _, err := e.db.ExecContext(ctx, keepsMapping, r.Source, string(raw), e.Stamp(), NullID(v.ID)); err != nil {
		return nil, err
	}
	e.Changed(Event{Object: importRun, ID: r.ID})
	return e.ImportMapping(ctx, v, r.ID)
}

const newStage = "+"

const stageMade = "stage:"

func (e *Engine) stageThere(ctx context.Context, r *ImportRun, om *ObjectMap, fm *FieldMap, name string) (bundle.Stage, error) {
	for _, pl := range r.Manifest.Pipelines {
		for _, st := range pl.Stages {
			if pl.Object == om.Source && pl.Field == fm.Source && strings.EqualFold(st.Name, name) {
				return st, nil
			}
		}
	}
	st := bundle.Stage{Name: name}
	i := slices.IndexFunc(om.Fields, func(x FieldMap) bool { return x.To == "@category" })
	if i < 0 {
		return st, nil
	}
	db, err := e.Staging(r.ID, false)
	if err != nil {
		return st, err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, `SELECT json_extract(nullif(content, ''), '$.fields.' || json_quote(?)) FROM import_row WHERE source_object = ? AND json_extract(nullif(content, ''), '$.fields.' || json_quote(?)) = ? LIMIT 1`,
		om.Fields[i].Source, om.Source, fm.Source, name).Scan(&st.Category)
	return st, Ignore(err, sql.ErrNoRows)
}

func (e *Engine) addStage(ctx context.Context, v *Viewer, object string, was bundle.Stage) error {
	name, prob := was.Name, was.Probability
	if e.Catalog().stageNamed(object, name) != nil {
		return nil
	}
	var pl *Pipeline
	for _, p := range e.Catalog().Pipelines {
		if p.Object == object && (pl == nil || p.Default) {
			pl = p
		}
	}
	if pl == nil {
		return Refusing(400, i18n.T("import.no_pipeline", "{plural} have no pipeline to add the stage {stage} to.", "plural", label(e.Catalog(), object), "stage", name))
	}
	spec := PipelineSpec{ID: pl.ID, Object: object, Name: pl.Name, Default: pl.Default, Active: &pl.Active, Fields: pl.Fields}
	for _, st := range pl.Stages {
		active := st.Active
		ss := StageSpec{ID: st.ID, Name: st.Key, Category: st.Category, Probability: st.Probability, Forecast: st.Forecast, Guidance: st.Guidance, Color: st.Color, Active: &active, Needs: st.Needs}
		if st.StallDays != 0 {
			ss.StallDays = &st.StallDays
		}
		spec.Stages = append(spec.Stages, ss)
	}
	at := len(pl.Stages)
	for i, st := range pl.Stages {
		if st.Over || prob != nil && st.Probability != nil && *st.Probability > *prob {
			at = i
			break
		}
	}
	category := "open"
	if to := e.landings[object].Stage; to != nil {
		category = to(name, was.Category)
		at = max(at, len(pl.Stages)*map[bool]int{true: 1}[e.stageKinds[category].Over])
		for i, st := range pl.Stages {
			if st.Category == category {
				at = i + 1
			}
		}
	} else if at > 0 && !slices.ContainsFunc(pl.Stages, func(st *Stage) bool { return st.Category == category }) {
		category = pl.Stages[at-1].Category
	}
	spec.Stages = slices.Insert(spec.Stages, at, StageSpec{Name: name, Category: category, Probability: prob})
	_, err := e.SavePipeline(ctx, v, spec)
	return err
}

func splitAll(values []string) []string {
	var out []string
	for _, v := range values {
		for _, one := range strings.Split(v, ";") {
			if one = strings.TrimSpace(one); one != "" && !slices.Contains(out, one) {
				out = append(out, one)
			}
		}
	}
	return out
}

func madeType(t string) string {
	switch t {
	case "stage":
		return "picklist"
	case "lookup", "multi_lookup", "":
		return "text"
	}
	return t
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type Earlier struct {
	Source string `json:"source"`
	At     string `json:"started_at"`
}

func (e *Engine) earlier(ctx context.Context, r *ImportRun) ([]Earlier, error) {
	own := ownExport(r.Kind, r.Summary.File)
	if v := e.vendor(r.Kind); v == nil || v.Read == nil || r.IsPull || r.Summary.File == "" || r.Source != own && !strings.HasPrefix(r.Manifest.Source, ownExport(r.Kind, "")) {
		return nil, nil
	}
	var out []Earlier
	err := Each(ctx, e.db, `SELECT source, min(started_at) FROM import_run WHERE source LIKE ? || ':%' AND source <> ? AND id <> ? AND state IN ('done', 'undone') GROUP BY source ORDER BY 2`,
		[]any{r.Kind, own, r.ID}, func(rows *sql.Rows) error {
			var x Earlier
			err := rows.Scan(&x.Source, &x.At)
			out = append(out, x)
			return err
		})
	return out, err
}

func (e *Engine) SetImportSource(ctx context.Context, v *Viewer, id int64, source string) (*ImportPlan, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "mapping" && r.State != "ready" {
		return nil, Refusing(409, i18n.T("import.cant_move_source", "Whose this file is can't be changed now: it is {state}.", "state", r.State))
	}
	earlier, err := e.earlier(ctx, r)
	if err != nil {
		return nil, err
	}
	own := ownExport(r.Kind, r.Summary.File)
	source = cmp.Or(source, own)
	if source != own && !slices.ContainsFunc(earlier, func(x Earlier) bool { return x.Source == source }) {
		return nil, Refusing(400, i18n.T("import.no_source", "That is no earlier move this file can be from."))
	}
	if source != r.Source {
		r.Summary.Trial = nil
		raw, _ := json.Marshal(r.Summary)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET source = ?, state = 'mapping', summary = ? WHERE id = ?`, source, string(raw), id); err != nil {
			return nil, err
		}
	}
	return e.ImportMapping(ctx, v, id)
}
