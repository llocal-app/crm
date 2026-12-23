package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/values"
)

type MergePart struct {
	Text    string
	Formula *Formula
	Field   *Field
	Raw     string
}

var MergeMark = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

func (e *Engine) MergeParts(c *Catalog, o *Object, text string) ([]MergePart, error) {
	var parts []MergePart
	last := 0
	for _, m := range MergeMark.FindAllStringSubmatchIndex(text, -1) {
		part, err := c.mergePart(o, text[m[0]:m[1]], text[m[2]:m[3]])
		if err != nil {
			return nil, err
		}
		parts = append(parts, MergePart{Text: text[last:m[0]]}, part)
		last = m[1]
	}
	return append(parts, MergePart{Text: text[last:]}), nil
}

func (c *Catalog) mergePart(o *Object, raw, name string) (MergePart, error) {
	if o == nil {
		return MergePart{}, Refusing(400, i18n.T("flow.no_merge", "A flow about no record has no fields to merge."))
	}
	written := name
	if head, rest, ok := strings.Cut(name, "."); ok && o.called(head) {
		name = rest
	}
	if strings.EqualFold(name, "Name") && o.byName["name"] == nil && o.name != nil {
		name = o.name.Name
	}
	parsed, err := c.Formula(name, Place{Object: o.Name})
	if err == nil && parsed.Gives() != formula.Text && parsed.Gives() != formula.ID {
		parsed, err = c.Formula("TEXT("+name+")", Place{Object: o.Name})
	}
	if err != nil {
		return MergePart{}, Refusing(400, i18n.T("flow.merge_field", "The merge field {field}: {problem}", "field", "{{"+written+"}}", "problem", err.Error()))
	}
	p := MergePart{Formula: parsed, Raw: raw}
	if reads := parsed.Reads(); len(reads) == 1 && len(reads[0].Path) == 0 && c.ByName[reads[0].Object] != nil && !strings.ContainsAny(name, "()+-*/&<>=,\" ") {
		p.Field = c.ByName[reads[0].Object].byName[reads[0].Field]
	}
	return p, nil
}

func (o *Object) called(name string) bool {
	return strings.EqualFold(name, o.Name) || strings.EqualFold(name, strings.ReplaceAll(o.Label, " ", ""))
}

func (k *Checking) phrase(at, text string) (parts []MergePart) {
	for _, piece := range values.Pieces(text) {
		if piece.Tag == "" {
			parts = append(parts, MergePart{Text: piece.Text})
			continue
		}
		var merge error
		if m := MergeMark.FindStringSubmatch(piece.Tag); !piece.Block && m != nil {
			var part MergePart
			if part, merge = k.c.mergePart(k.on, piece.Tag, m[1]); merge == nil {
				parts = append(parts, part)
				continue
			}
		}
		if _, unread := k.facts.writer().Fill(piece.Tag, k.facts); len(unread) > 0 {
			err := unreadable(unread[0])
			head := strings.FieldsFunc(piece.Tag, func(r rune) bool { return strings.ContainsRune("{}. |", r) })
			if merge != nil && len(head) > 0 && !strings.Contains(piece.Tag, "(") {
				if _, own := k.facts.own(head[0]); !own && !slices.Contains(flowWords, head[0]) {
					err = merge
				}
			}
			k.bad(at, err)
			return nil
		}
		parts = append(parts, MergePart{Raw: piece.Tag})
	}
	return parts
}

var flowWords = []string{"change", "changes", "changed", "comment", "sent", "input", "answer", "found", "made", "setup"}

func unreadable(u values.Unread) error {
	written := strings.Join(strings.Fields(u.Written), " ")
	switch u.Why {
	case values.NoValue:
		return Refusing(400, i18n.T("flow.value_none", "{written}: there is nothing called {name} to read here.", "written", written, "name", u.Name))
	case values.NoFunction:
		return Refusing(400, i18n.T("flow.value_function", "{written}: {name} can’t be done to that.", "written", written, "name", u.Name))
	case values.Formula:
		return Refusing(400, i18n.T("flow.value_formula", "{written}: write what is worked out as a formula instead.", "written", written))
	case values.TooLong:
		return Refusing(400, i18n.T("flow.value_long", "{written} writes too much.", "written", written))
	}
	return Refusing(400, i18n.T("flow.value_malformed", "{written} can’t be read: check its braces, dots and quotes.", "written", written))
}

// Fact is a value an app's flows read by name. On says which starts have it; without one, all do.
type Fact struct {
	Sample any
	Read   func(*Doing) (any, error)
	On     func(trigger string) bool
}

func (e *Engine) Fact(name string, f Fact) { e.flowFacts[name] = f }

// Spelled lets a value be asked for by other names too, as another system calls it: of an object's records, of a
// person ("user"), of a stage ("stage"), of a change ("change"), or by itself (""), where a name may stand for a path.
func (e *Engine) Spelled(object string, names map[string]string) {
	all := map[string]string{}
	for as, name := range names {
		all[strings.ToLower(as)] = name
	}
	e.spelled[object] = all
}

func (e *Engine) called(object, name string) string {
	return cmp.Or(e.spelled[object][strings.ToLower(name)], name)
}

type facts struct {
	e      *Engine
	c      *Catalog
	ctx    context.Context
	q      Queryer
	who    *Viewer
	f      *flow
	sample bool
	on     *Object
	id     int64
	row    map[string]any
	run    *flowRun
	doing  *Doing

	found, made *Object
	kept        []string
	answered    bool

	may   *values.Allowance
	write *values.Writer
	err   error
}

func (s *facts) writer() *values.Writer {
	if s.write == nil {
		working, err := s.c.Workdays(s.ctx, s.q)
		s.fail(err)
		s.write = values.New(working, func(word string) string { return word })
		if s.may != nil {
			s.write.Allowed = s.may
		}
		s.write.Say = func(value any) (string, bool) {
			switch v := value.(type) {
			case values.Day:
				return v.Format("Jan 2, 2006"), true
			case time.Time:
				return v.In(s.c.zone).Format("Jan 2, 2006, 3:04 PM"), true
			}
			return "", false
		}
	}
	return s.write
}

type group map[string]any

func (g group) Get(name string) (any, bool) {
	value, known := g[name]
	if !known {
		value, known = g[strings.ToLower(name)]
	}
	if later, is := value.(func() any); is {
		return later(), true
	}
	return value, known
}

func (g group) String() string { return fmt.Sprint(g["name"]) }

type choice string

func (c choice) Get(name string) (any, bool) { return string(c), name == "name" || name == "value" }

func (c choice) String() string { return string(c) }

type stageValue struct {
	choice
	category string
	e        *Engine
}

func (s stageValue) Get(name string) (any, bool) {
	if s.e.called("stage", name) == "category" {
		return choice(s.category), true
	}
	return s.choice.Get(name)
}

func (s *facts) String() string { return s.f.name }

func (s *facts) Get(name string) (any, bool) {
	if name = s.e.called("", name); strings.Contains(name, ".") {
		value, unread := s.writer().Read("{{"+name+"}}", s)
		return value, len(unread) == 0
	}
	if value, own := s.own(name); own {
		return value, true
	}
	if s.on != nil {
		return s.thing(s.on, s.id).Get(name)
	}
	return nil, false
}

func (s *facts) own(name string) (any, bool) {
	switch name {
	case "now":
		return s.e.Now(), true
	case "today":
		y, m, d := s.e.Now().In(s.c.zone).Date()
		return values.Day{Time: time.Date(y, m, d, 0, 0, 0, 0, s.c.zone)}, true
	case "record":
		if s.on != nil {
			return s.thing(s.on, s.id), true
		}
	case "flow":
		return group{"name": s.f.name, "url": s.e.Address(fmt.Sprintf("/setup/flows/%d", s.f.id))}, true
	case "trigger":
		return s.trigger(), true
	case "person":
		return s.person(s.run.startedBy()), true
	case "change", "changes", "changed":
		if changes(s.f.trigger) || s.f.trigger == "any_change" || s.f.trigger == "assigned" || s.e.flowTriggers[s.f.trigger].Changes {
			all := s.changes()
			switch name {
			case "changes":
				return all, true
			case "changed":
				return changedField{s, all}, true
			}
			return all[0], true
		}
	case "comment":
		if s.f.trigger == "activity" {
			return s.comment(), true
		}
	case "sent":
		if s.f.trigger == "called" {
			return s.cause("sent"), true
		}
	case "setup":
		if s.f.trigger == setUp {
			if s.sample {
				return group{"what": "", "did": "", "name": "", "id": 0.0, "at": "", "changed": values.Any{}}, true
			}
			return s.cause("setup"), true
		}
	case "input":
		if s.f.trigger == "by_hand" {
			return s.inputs(), true
		}
	case "answer":
		if s.answered {
			return s.answer(), true
		}
	case "found":
		if s.found != nil {
			return values.Part{List: s.things(s.found, s.run.found()), Of: s.run.foundAll()}, true
		}
	case "made":
		if s.made != nil {
			return s.madeBy(), true
		}
	}
	if slices.Contains(s.kept, name) {
		return s.value(name), true
	}
	if fact, own := s.e.flowFacts[name]; own && (fact.On == nil || fact.On(s.f.trigger)) {
		if s.sample {
			return fact.Sample, true
		}
		value, err := fact.Read(s.doing)
		s.fail(err)
		return value, true
	}
	if s.on != nil && s.on.called(name) {
		return s.thing(s.on, s.id), true
	}
	if o := s.f.object; o != nil && o.called(name) {
		return s.thing(o, s.run.about()), true
	}
	return nil, false
}

func (s *facts) fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

func (s *facts) cause(name string) any {
	if s.sample {
		return values.Any{}
	}
	var all map[string]any
	s.fail(json.Unmarshal(s.run.cause, &all))
	return all[name]
}

func (s *facts) trigger() any {
	out := group{"name": choice(s.f.trigger), "event": s.cause("event"), "kind": s.cause("kind"), "words": s.cause("words"), "count": s.cause("count"),
		"person": func() any { return s.person(s.run.startedBy()) }}
	if s.f.object != nil {
		out["record"] = func() any { return s.thing(s.f.object, s.run.about()) }
	}
	if _, own := s.e.flowTriggers[s.f.trigger]; own || s.f.trigger == "linked" || s.f.trigger == "unlinked" {
		out["linked"] = func() any {
			if own && s.sample {
				return s.thing(s.f.object, 0)
			}
			id, _ := s.cause("linked").(float64)
			return s.thing(s.kind(int64(id)), int64(id))
		}
	}
	return out
}

func (s *facts) kind(id int64) *Object {
	var kind int64
	if !s.sample {
		s.fail(Ignore(s.q.QueryRowContext(s.ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&kind), sql.ErrNoRows))
	}
	if o := s.c.ByID[kind]; o != nil {
		return o
	}
	return s.c.ByName["record"]
}

func (s *facts) person(id int64) any {
	if s.sample {
		return s.also("user", group{"id": 1.0, "name": "Ann", "email": "ann@example.com"})
	}
	var name, email string
	if err := s.q.QueryRowContext(s.ctx, `SELECT name, email FROM _user WHERE id = ?`, id).Scan(&name, &email); err != nil {
		s.fail(Ignore(err, sql.ErrNoRows))
		return nil
	}
	return s.also("user", group{"id": float64(id), "name": name, "email": email})
}

func (s *facts) also(of string, g group) group {
	for as, name := range s.e.spelled[of] {
		g[as] = g[name]
	}
	return g
}

func (s *facts) changes() []any {
	if s.sample {
		return []any{s.also("change", group{"name": "field", "field": choice("field"), "from": choice("before"), "to": choice("after")})}
	}
	all, out := s.changed(), []any{}
	for _, f := range s.f.object.Fields {
		was, changed := all[f.Name]
		if !changed {
			continue
		}
		one := s.also("change", group{"name": f.Label, "field": choice(f.Label), "from": s.said(f, was[0]), "to": s.said(f, was[1])})
		if out = append(out, one); f.Name == ownerOr(s.f.detail.Field) || slices.Contains(s.f.detail.Fields, f.Name) {
			out[0], out[len(out)-1] = one, out[0]
		}
	}
	if len(out) == 0 {
		out = append(out, group{"name": "", "field": nil, "from": nil, "to": nil})
	}
	return out
}

// changedField is what changed by a field's name: {{changed.status.from}}.
type changedField struct {
	s   *facts
	all []any
}

func (c changedField) String() string { return "" }

func (c changedField) Get(name string) (any, bool) {
	o := c.s.f.object
	f := formula.Named(formulas{c: c.s.c}.Fields(o.Name), c.s.e.called(o.Name, name))
	if f == nil {
		return nil, false
	}
	for _, one := range c.all {
		if c.s.sample || one.(group)["name"] == o.byName[f.Name].Label {
			return one, true
		}
	}
	return nil, true
}

// changed is each field with what it was and is, as the flow may read them: a record is its name.
func (s *facts) changed() map[string][2]any {
	all := map[string][2]any{}
	if s.fail(json.Unmarshal(s.run.changed, &all)); s.who == nil {
		return all
	}
	for name, was := range all {
		f := s.f.object.byName[name]
		if f == nil || s.e.Access.Field(s.who, f) == "hidden" {
			delete(all, name)
		} else {
			read, err := s.e.AsRead(s.ctx, s.q, s.c, s.who, f, was)
			s.fail(err)
			all[name] = read
		}
	}
	return all
}

func (s *facts) said(f *Field, v any) any {
	if n, whole := v.(float64); whole && n == math.Trunc(n) {
		v = int64(n)
	}
	if v == nil || f.Lookup != "" {
		return v
	}
	return choice(s.c.Said(s.ctx, s.q, f, v))
}

func (s *facts) comment() any {
	if s.sample {
		return group{"name": "text", "body": "text", "author": s.person(0), "created": s.e.Now(), "kind": choice("note")}
	}
	item, _ := s.cause("item").(float64)
	return s.remark(int64(item))
}

// Remark is a note, as {{comment}} reads one.
func (d *Doing) Remark(item int64) any { return d.facts().remark(item) }

func (s *facts) remark(item int64) any {
	var body, at, kind string
	var author sql.NullInt64
	if err := s.q.QueryRowContext(s.ctx, `SELECT body, occurred_at, kind, created_by FROM item WHERE id = ?`, item).Scan(&body, &at, &kind, &author); err != nil {
		s.fail(Ignore(err, sql.ErrNoRows))
		return nil
	}
	when, _ := time.Parse(Stamp, at)
	return group{"name": body, "body": body, "author": func() any { return s.person(author.Int64) }, "created": when, "kind": choice(kind)}
}

func (s *facts) inputs() any {
	given, _ := s.cause("inputs").(map[string]any)
	out := group{}
	for _, in := range s.f.detail.Inputs {
		value := given[in.Name]
		if s.sample {
			value = map[string]any{"text": "text", "choice": "text", "number": 1.0, "date": "2026-01-02", "yes": true}[in.Kind]
		}
		if text, is := value.(string); is && in.Kind == "date" {
			day, _ := time.ParseInLocation(time.DateOnly, text, s.c.zone)
			value = values.Day{Time: day}
		}
		out[in.Name] = value
	}
	return out
}

func (s *facts) answer() any {
	if s.sample {
		return group{"status": 200.0, "body": values.Any{}}
	}
	if s.run.kept.Answer == nil {
		return nil
	}
	k := s.run.kept
	return group{"status": float64(k.Answer.Status), "body": func() any {
		if k.Hushed == "" {
			return k.Answer.Body
		}
		return s.hushed(k.Answer.Body, !k.Unsaid)
	}}
}

func (s *facts) things(o *Object, ids []int64) []any {
	if s.sample {
		return []any{s.thing(o, 0)}
	}
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = s.thing(o, id)
	}
	return out
}

func (s *facts) madeBy() []any {
	if s.sample {
		return []any{s.thing(s.made, 0)}
	}
	out := []any{}
	for _, m := range s.run.kept.Made {
		out = append(out, s.thing(s.c.ByName[m.Object], m.ID))
	}
	return out
}

type thing struct {
	s  *facts
	o  *Object
	id int64
}

func (s *facts) thing(o *Object, id int64) *thing { return &thing{s, o, id} }

func (t *thing) String() string {
	name, _ := t.Get("name")
	if name == nil {
		return ""
	}
	return fmt.Sprint(name)
}

func (t *thing) Get(name string) (any, bool) {
	s := t.s
	name = s.e.called(t.o.Name, name)
	switch name {
	case "id":
		return float64(t.id), true
	case "url":
		return s.e.Address(fmt.Sprintf("/o/%s/%d", t.o.Name, t.id)), true
	case "object":
		return choice(t.o.Label), true
	case "comments":
		if t.o.Stored() {
			return t.comments(), true
		}
	case "name", "Name":
		if t.o.byName["name"] == nil && !t.o.unregistered() {
			return t.name(), true
		}
	}
	if object, lookup, related := strings.Cut(name, ":"); related {
		return t.related(object, lookup)
	}
	reads := formula.Named(formulas{c: s.c}.Fields(t.o.Name), name)
	if reads == nil {
		return nil, false
	}
	f := t.o.byName[reads.Name]
	if f == nil || s.who != nil && s.e.Access.Field(s.who, f) == "hidden" {
		return nil, false
	}
	if s.sample {
		return s.typed(f, standsFor(f)), true
	}
	if value, had := s.row[f.Name]; had && t.id == s.id && t.o == s.on {
		return s.typed(f, value), true
	}
	value, err := s.e.ValueAt(s.ctx, s.q, s.c, s.who, t.o, t.id, f.Name)
	s.fail(err)
	return s.typed(f, value), true
}

func (t *thing) name() any {
	if t.s.sample {
		return "text"
	}
	name, err := t.s.e.ValueAt(t.s.ctx, t.s.q, t.s.c, t.s.who, t.o, t.id, "name")
	t.s.fail(err)
	return name
}

func (t *thing) comments() []any {
	if t.s.sample {
		return []any{t.s.comment()}
	}
	if here, err := t.s.e.ValueAt(t.s.ctx, t.s.q, t.s.c, t.s.who, t.o, t.id, "created_at"); err != nil || here == nil {
		t.s.fail(err)
		return []any{}
	}
	ids, err := idsIn(t.s.ctx, t.s.q, `SELECT i.id FROM conversation_link l JOIN item i ON i.conversation_id = l.conversation_id JOIN conversation c ON c.id = i.conversation_id
		WHERE l.record_id = ? AND i.kind = 'note' AND c.private_user_id IS NULL AND c.audience IS NULL ORDER BY i.occurred_at DESC, i.id DESC LIMIT 100`, t.id)
	t.s.fail(err)
	out := []any{}
	for _, id := range ids {
		out = append(out, t.s.remark(id))
	}
	return out
}

func (t *thing) related(object, lookup string) (any, bool) {
	s, o := t.s, t.s.c.ByName[object]
	if o == nil || !o.Stored() || o.byName[lookup] == nil || !slices.Contains(s.c.family(o.byName[lookup].Target), t.o) {
		return nil, false
	}
	if s.sample {
		return s.things(o, nil), true
	}
	ids, _, err := s.e.idsOf(s.ctx, s.q, s.c, s.who, Query{Object: o.Name, Filters: []Filter{{lookup, "=", t.id}}}, foundMost)
	s.fail(err)
	return s.things(o, ids), true
}

func standsFor(f *Field) any {
	switch f.As() {
	case "number", "percent":
		return 1.5
	case "currency", "duration", "decimal", "checkbox", "lookup", "stage":
		return int64(1)
	case "date":
		return "2026-01-02"
	case "datetime":
		return "2026-01-02T15:04:05Z"
	case "multi_lookup":
		return "1"
	}
	return "text"
}

func (s *facts) typed(f *Field, v any) any {
	if v == nil || v == "" {
		return nil
	}
	as := f.As()
	words := ""
	if !s.sample && as != "lookup" {
		words = s.c.Said(s.ctx, s.q, f, v)
	}
	number := func() float64 {
		if n, whole := v.(int64); whole {
			return float64(n)
		}
		n, _ := v.(float64)
		return n
	}
	switch as {
	case "checkbox":
		return values.Said{Value: v != int64(0), Words: words}
	case "number", "percent", "duration", "decimal":
		return values.Said{Value: number(), Words: words}
	case "currency":
		return values.Said{Value: number() / math.Pow10(s.c.Company.Digits), Words: words}
	case "date":
		day, _ := time.ParseInLocation(time.DateOnly, Str(v), s.c.zone)
		return values.Day{Time: day}
	case "datetime":
		at, _ := time.Parse(Stamp, Str(v))
		return at
	case "lookup":
		return s.thing(f.Target, Num(v))
	case "stage":
		category := "category"
		if st := s.c.StageByID[Num(v)]; st != nil {
			category = st.Category
		}
		return stageValue{choice(words), category, s.e}
	case "picklist":
		return choice(words)
	case "multi_picklist":
		out := []any{}
		for _, one := range strings.Split(words, ", ") {
			out = append(out, choice(one))
		}
		return out
	case "multi_lookup":
		return s.things(f.Of, several(v))
	}
	return Str(v)
}

func (d *Doing) facts() *facts {
	s := d.exec.facts(d.Ctx, d.Q, d.on, d.id, d.Row)
	s.doing = d
	return s
}

func (x *exec) facts(ctx context.Context, q Queryer, o *Object, id int64, row map[string]any) *facts {
	if _, counted := q.(questions); !counted {
		q = questions{q, x.may, nil}
	}
	return &facts{e: x.e, c: x.C, ctx: ctx, q: q, may: x.may, who: x.who(), f: x.r.f, on: o, id: id, row: row, run: x.r, found: x.C.ByName[x.r.kept.FoundOf], made: x.r.madeOf(x.C), kept: x.r.f.keeps(), answered: true}
}

func (x *exec) fill(s *facts, parts []MergePart) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		said := ""
		switch {
		case p.Formula != nil && p.Field != nil:
			var err error
			if said, err = x.e.SaidTo(s.ctx, s.q, x.C, s.who, p.Field, s.row[p.Field.Name]); err != nil {
				return "", err
			}
		case p.Formula != nil:
			v, err := x.eval(s, p.Formula)
			if err != nil {
				return "", err
			} else if v != nil {
				said = fmt.Sprint(v)
			}
		case p.Raw != "":
			filled, unread := s.writer().Fill(p.Raw, s)
			if s.err != nil {
				return "", s.err
			}
			x.unread(unread)
			said = filled
		default:
			said = p.Text
		}
		if x.Plain && p.Text == "" {
			said = PlainWords(said)
		}
		if b.Len()+len(said) > values.TextMost {
			return "", Refusing(400, i18n.T("flow.text_long", "This would come to over a million characters, the most a flow writes at once."))
		}
		b.WriteString(said)
	}
	return b.String(), nil
}

func (x *exec) unread(all []values.Unread) {
	for _, u := range all {
		x.blanks([]string{strings.Join(strings.Fields(u.Written), " ")})
	}
}

func (x *exec) blanks(all []string) {
	for _, written := range all {
		if !slices.Contains(x.blank, written) {
			x.blank = append(x.blank, written)
		}
	}
}

func (d *Doing) worth(parts []MergePart, f *Field) (any, error) {
	if len(parts) != 1 || parts[0].Text != "" {
		return d.Render(parts)
	}
	if parts[0].Formula != nil {
		got, err := d.Eval(parts[0].Formula)
		return d.scaled(f, got), err
	}
	return d.worded(fmt.Sprint("value ", f.Type, " ", f.ID, " ", parts[0].Raw), func(d *Doing) (any, error) {
		s := d.facts()
		value, unread := s.writer().Read(parts[0].Raw, s)
		d.unread(unread)
		return d.stored(f, value), s.err
	})
}

func (d *Doing) stored(f *Field, value any) any {
	switch v := value.(type) {
	case values.Said:
		return d.stored(f, v.Value)
	case values.Day:
		return v.Format(time.DateOnly)
	case time.Time:
		if f.As() == "date" {
			return v.In(d.C.zone).Format(time.DateOnly)
		}
		return v.UTC().Format(Stamp)
	case *thing:
		if f.Target != nil {
			return v.id
		}
		return v.String()
	case group:
		if id, is := v["id"].(float64); is && f.Target != nil {
			return int64(id)
		}
		return v.String()
	case choice:
		return string(v)
	case stageValue:
		return string(v.choice)
	case float64:
		if f.As() == "currency" {
			return int64(math.Round(v * math.Pow10(d.C.Company.Digits)))
		} else if v == math.Trunc(v) {
			return int64(v)
		}
	case []any:
		all := make([]string, len(v))
		for i, one := range v {
			all[i] = fmt.Sprint(d.stored(f, one))
		}
		return strings.Join(all, ";")
	}
	return value
}

func (d *Doing) scaled(f *Field, got any) any {
	if n, ok := got.(float64); ok {
		switch f.As() {
		case "currency":
			return int64(math.Round(n * math.Pow10(d.C.Company.Digits)))
		case "percent":
			return n * 100
		}
	}
	return got
}
