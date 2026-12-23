package engine

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/values"
)

type memory struct {
	Each     *loop          `json:"each,omitempty"`
	Values   map[string]any `json:"values,omitempty"`
	Found    []int64        `json:"found,omitempty"`
	FoundOf  string         `json:"found_of,omitempty"`
	FoundAll int            `json:"found_all,omitempty"` // how many there are, where more than were kept
	Made     []made         `json:"made,omitempty"`
	Answer   *answered      `json:"answer,omitempty"`
	// Hushed is the address with headers of its own that answered: later steps read what it said, no line of the log has it, and
	// it goes as the run ends, which Unsaid then says. Aside are the values kept that came of it.
	Hushed string   `json:"hushed,omitempty"`
	Aside  []string `json:"aside,omitempty"`
	Unsaid bool     `json:"unsaid,omitempty"`
	Did    int      `json:"did,omitempty"`
	Words  int      `json:"words,omitempty"`  // what its texts took to work out
	Logged int      `json:"logged,omitempty"` // how long its log is
	Wrong  int      `json:"wrong,omitempty"`
	Held   bool     `json:"held,omitempty"`
	Looped bool     `json:"looped,omitempty"`
	Gone   bool     `json:"gone,omitempty"`
}

type loop struct {
	Step  int     `json:"step"`
	IDs   []int64 `json:"ids"`
	At    int     `json:"at"`
	Wrong int     `json:"wrong,omitempty"`
}

type made struct {
	Object string `json:"object"`
	ID     int64  `json:"id"`
}

type answered struct {
	Status int `json:"status"`
	Body   any `json:"body"`
	// hushed is the name of an address with headers of its own.
	hushed, kind string
	size         int
}

func (r *flowRun) startedBy() int64 {
	if r == nil {
		return 0
	}
	return r.starter
}

func (r *flowRun) about() int64 {
	if r == nil {
		return 0
	}
	return r.record
}

func (r *flowRun) found() []int64 {
	if r == nil {
		return nil
	}
	return r.kept.Found
}

func (r *flowRun) foundAll() int {
	if r == nil {
		return 0
	}
	return max(r.kept.FoundAll, len(r.kept.Found))
}

func (r *flowRun) madeOf(c *Catalog) *Object {
	if len(r.kept.Made) == 0 {
		return nil
	}
	return c.ByName[r.kept.Made[len(r.kept.Made)-1].Object]
}

func (r *flowRun) makes(object string, id int64) {
	if len(r.kept.Made) < eachMost {
		r.kept.Made = append(r.kept.Made, made{object, id})
	}
}

func (s *facts) value(name string) any {
	if s.run == nil {
		return values.Any{}
	}
	value, there := s.run.kept.Values[name]
	if slices.Contains(s.run.kept.Aside, name) {
		return s.hushed(value, there)
	}
	return value
}

// hushed is what came of an address with headers of its own, which whoever reads it says nothing of. A run tried again has
// it no more.
func (s *facts) hushed(value any, there bool) any {
	if s.run.told = true; !there {
		s.fail(Refusing(409, i18n.T("flow.hushed_gone", "What {name} answered went as the run ended. Run the flow again from its start.", "name", s.run.kept.Hushed)))
	}
	return value
}

func (r *flowRun) follow(i int) int {
	next := r.f.next(i)
	if l := r.kept.Each; l != nil && next == l.Step && l.At+1 < len(l.IDs) {
		l.At++
		return l.Step + 1
	}
	return next
}

func (r *flowRun) hand() (*Object, int64) {
	st := r.f.steps[min(r.step, len(r.f.steps)-1)]
	if l := r.kept.Each; l != nil && st.each >= 0 {
		return st.about, l.IDs[l.At]
	}
	return r.f.object, r.record
}

func (k *Checking) insideIf() {
	i, ways := k.i, k.st.Ways
	if len(ways) == 0 {
		k.Bad("ways", Refusing(400, i18n.T("flow.if_what", "Say what the If asks.")))
	}
	var into []way
	for n, w := range ways {
		at := fmt.Sprintf("steps.%d.ways.%d", i, n)
		if w.If == "" && len(w.Match) == 0 && (n == 0 || n < len(ways)-1) {
			k.bad(at, Refusing(400, i18n.T("flow.way_what", "Say when this way is taken. Only the last may be for all else.")))
		}
		one := way{cond: k.parse(at+".if", w.If, formula.Checkbox, false), match: w.Match}
		k.matching(at+".match", w.Match)
		if one.first = -1; len(w.Steps) > 0 {
			one.first = k.tree(w.Steps, i)
		}
		into = append(into, one)
	}
	k.f.steps[i].ways = into
}

func doIf(d *Doing) error {
	d.out.idle = true
	for n, w := range d.st.ways {
		held, err := d.taken(w)
		if err != nil {
			return err
		} else if !held {
			continue
		}
		if w.first >= 0 {
			d.out.next = w.first
		}
		if d.out.d.Way = n + 1; d.st.Ways[n].If == "" && len(d.st.Ways[n].Match) == 0 {
			d.Tells(i18n.T("flow.did.else", "Nothing held: Else {dry, select, yes {would run} other {ran}}"))
		} else {
			d.Tells(i18n.T("flow.did.way", "{n, plural, =0 {It held} =1 {Its Else if held} other {Its Else if {n} held}}: its steps {dry, select, yes {would run} other {ran}}", "n", n))
		}
		return nil
	}
	d.Tells(i18n.T("flow.did.no_way", "It didn’t hold, so nothing in it {dry, select, yes {would run} other {ran}}"))
	return nil
}

func (d *Doing) taken(w way) (bool, error) {
	if w.cond != nil {
		if yes, err := d.Eval(w.cond); err != nil || yes != true {
			return false, err
		}
	}
	return d.meets(w.match)
}

func checkEach(k *Checking) {
	if k.each >= 0 {
		k.Bad("do", Refusing(400, i18n.T("flow.each_once", "A For each isn’t put inside another.")))
	}
	if len(k.st.Steps) == 0 {
		k.Bad("steps", Refusing(400, i18n.T("flow.each_what", "Say what to do for each.")))
	}
	checkMost(k, eachMost)
}

func checkMost(k *Checking, most int) {
	if k.st.Most < 0 || k.st.Most > most {
		k.Bad("most", Refusing(400, i18n.T("flow.most", "At most is up to {n, number}.", "n", most)))
	}
}

func (k *Checking) insideEach() {
	i, on := k.i, k.on
	o := k.source()
	if o == nil || k.each >= 0 {
		return
	}
	k.on, k.each, k.facts.on = o, i, o
	k.tree(k.f.steps[i].Steps, i)
	k.on, k.each, k.facts.on = on, -1, on
}

func (k *Checking) source() *Object {
	s := k.st.Step
	o, err := k.sourced(s)
	if err != nil {
		k.Bad("over", err)
		return nil
	}
	for n, f := range s.Where {
		k.filter(k.at(fmt.Sprintf("where.%d", n)), o, f)
	}
	if sort := strings.TrimPrefix(s.Sort, "-"); sort != "" {
		if _, _, err := k.e.Select(k.c, k.facts.who, o, k.facts.who == nil).path(sort); err != nil {
			k.Bad("sort", err)
		}
	}
	return o
}

func (k *Checking) sourced(s Step) (*Object, error) {
	switch {
	case s.Over == "found" && k.facts.found != nil:
		return k.facts.found, nil
	case s.Over == "made" && k.facts.made != nil && s.Object != "":
		return k.c.Object(s.Object)
	case s.Over == "made" && k.facts.made != nil:
		return k.facts.made, nil
	case s.Over == "found" || s.Over == "made":
		return nil, Refusing(400, i18n.T("flow.none_before", "No step before this one looks records up or makes them."))
	case s.Over != "":
		if k.on == nil {
			return nil, Refusing(400, i18n.T("flow.step_on_record", "This step acts on a record, and the flow is about none."))
		}
		o, _, err := k.e.relation(k.c, k.on, s.Over)
		return o, err
	}
	o, err := k.c.Object(s.Object)
	if err == nil && !o.Stored() {
		err = Refusing(400, i18n.T("flow.not_about", "{plural} are not records a flow can be about.", "plural", o.Plural))
	}
	return o, err
}

func (e *Engine) relation(c *Catalog, from *Object, over string) (*Object, func(id int64) Filter, error) {
	none := Refusing(400, i18n.T("query.no_relation", "{name} joins no records to {plural}.", "name", over, "plural", from.Plural))
	if object, lookup, under := strings.Cut(over, ":"); under {
		o := c.ByName[object]
		if o == nil || !o.Stored() || o.byName[strings.TrimSuffix(lookup, "*")] == nil || !slices.Contains(c.family(o.byName[strings.TrimSuffix(lookup, "*")].Target), from) {
			return nil, nil, none
		}
		if by, deep := strings.CutSuffix(lookup, "*"); deep {
			return o, func(id int64) Filter { return Filter{by, "under", id} }, nil
		}
		return o, func(id int64) Filter { return Filter{lookup, "=", id} }, nil
	}
	f := from.byName[over]
	if f == nil || cmp.Or(f.Target, f.Of) == nil || !cmp.Or(f.Target, f.Of).Stored() {
		return nil, nil, none
	}
	return cmp.Or(f.Target, f.Of), nil, nil
}

func (d *Doing) gather(most int) (o *Object, ids []int64, more bool, err error) {
	s := d.st.Step
	if s.Most > 0 {
		most = s.Most
	}
	where, err := d.filled(s.Where)
	if err != nil {
		return nil, nil, false, err
	}
	given := []int64{}
	switch {
	case s.Over == "found":
		o, given = d.C.ByName[d.r.kept.FoundOf], d.r.kept.Found
	case s.Over == "made":
		if o = d.r.madeOf(d.C); s.Object != "" {
			o = d.C.ByName[s.Object]
		}
		for _, m := range d.r.kept.Made {
			if o != nil && m.Object == o.Name {
				given = append(given, m.ID)
			}
		}
	case s.Over != "":
		var by func(int64) Filter
		if o, by, err = d.e.relation(d.C, d.on, s.Over); err != nil {
			return nil, nil, false, err
		}
		if by != nil {
			where, given = append(where, by(d.id)), nil
			break
		}
		one, err := d.e.ValueAt(d.Ctx, d.Q, d.C, d.who(), d.on, d.id, s.Over)
		if err != nil {
			return nil, nil, false, err
		}
		if given = several(one); d.on.byName[s.Over].Of == nil {
			given = []int64{Num(one)}
		}
	default:
		if o, err = d.C.Object(s.Object); err != nil {
			return nil, nil, false, err
		}
		given = nil
	}
	if o == nil || given != nil && len(given) == 0 {
		return o, nil, false, nil
	}
	if given != nil {
		in := make([]any, len(given))
		for i, id := range given {
			in[i] = id
		}
		where = append(where, Filter{"id", "in", in})
	}
	query := Query{Object: o.Name, Filters: where}
	if s.Sort != "" {
		query.Sort = []string{s.Sort}
	}
	ids, more, err = d.e.idsOf(d.Ctx, d.Q, d.C, d.who(), query, most)
	return o, ids, more && s.Most == 0, err
}

func doEach(d *Doing) error {
	d.out.idle = true
	if l := d.r.kept.Each; l != nil && l.Step == d.i {
		d.r.kept.Each, d.out.quiet = nil, d.Dry
		d.Tells(i18n.T("flow.did.each", "Did it for {n, plural, one {# record} other {# records}}{wrong, plural, =0 {} other {, # of them refused}}", "n", len(l.IDs), "wrong", l.Wrong))
		return nil
	}
	o, ids, more, err := d.gather(eachMost)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		said := i18n.T("flow.did.each_none", "There was nothing to do it for")
		if d.r.f.kept() {
			said = i18n.T("flow.did.each_none_here", "There was nothing to do it for in the {plural, lower} it is kept to", "plural", d.C.ByName[d.e.flowPlaces.Object].Plural)
		}
		d.Tells(said)
		return nil
	}
	if more {
		d.r.kept.Held = true
	}
	n := len(ids)
	if d.Dry {
		ids = ids[:1]
	}
	d.r.kept.Each, d.out.next = &loop{Step: d.i, IDs: ids}, d.i+1
	d.Tells(i18n.T("flow.did.each_begins", "{more, select, yes {The first {n, number} {plural, lower}: a run takes no more} other {{n, plural, one {One {object, lower}} other {# {plural, lower}}}}}",
		"n", n, "object", o.Label, "plural", o.Plural, "more", map[bool]string{true: "yes", false: "no"}[more]))
	return nil
}
