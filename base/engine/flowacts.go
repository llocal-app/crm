package engine

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/values"
)

func checkFind(k *Checking) {
	k.source()
	checkMost(k, eachMost)
}

func doFind(d *Doing) error {
	o, ids, more, err := d.gather(foundMost)
	all := ids
	if err == nil && more {
		_, all, _, err = d.gather(countMost)
	}
	if err != nil {
		return err
	}
	d.out.idle = true
	d.r.kept.Found, d.r.kept.FoundOf, d.r.kept.FoundAll = ids, o.Name, len(all)
	d.Tells(i18n.T("flow.did.find", "{dry, select, yes {Would find} other {Found}} {n, plural, =0 {no {plural, lower}} one {one {object, lower}} other {# {plural, lower}}}", "n", len(all), "object", o.Label, "plural", o.Plural))
	return nil
}

var keptName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

func checkKeep(k *Checking) {
	if _, taken := k.facts.own(k.st.Name); !keptName.MatchString(k.st.Name) || taken && !slices.Contains(k.facts.kept, k.st.Name) {
		k.Bad("name", Refusing(400, i18n.T("flow.keep_name", "Name what is kept with letters, figures and _, and not as something a flow reads already.")))
	}
	if source, is := strings.CutPrefix(k.st.Step.Message, "="); is {
		k.st.message = []MergePart{{Formula: k.Parse("message", source, 0)}}
		return
	}
	k.Worded()
}

func (f *flow) keeps() (all []string) {
	for _, st := range f.steps {
		if st.Do == "keep" {
			all = append(all, st.Name)
		}
	}
	return all
}

func doKeep(d *Doing) error {
	value, err := d.worth(d.st.message, &Field{Type: "text"})
	if err != nil {
		return err
	}
	if len(TextOf(value)) > values.Most {
		return Refusing(400, i18n.T("flow.keep_long", "That is over {n, number} characters, the most a flow keeps under one name.", "n", values.Most))
	}
	d.out.idle = true
	if d.r.kept.Values == nil {
		d.r.kept.Values = map[string]any{}
	}
	name := d.st.Step.Name
	d.r.kept.Values[name] = value
	if all, _ := json.Marshal(d.r.kept.Values); len(all) > values.TextMost {
		return Refusing(400, i18n.T("flow.keep_all", "All that a flow keeps comes to {n, number} characters at the most.", "n", values.TextMost))
	}
	if d.r.kept.Aside = slices.DeleteFunc(slices.Clone(d.r.kept.Aside), func(x string) bool { return x == name }); d.r.told {
		d.r.kept.Aside = append(d.r.kept.Aside, name)
	}
	d.Tells(i18n.T("flow.did.keep", "{dry, select, yes {Would keep} other {Kept}} {value} as {name}", "value", TextOf(value), "name", d.st.Step.Name))
	return nil
}

func checkClone(k *Checking) {
	if k.About() {
		checkValues(k, k.on)
	}
}

func doClone(d *Doing) error {
	set, _, err := d.values(d.on)
	if err != nil {
		return err
	}
	values := map[string]any{}
	for _, f := range d.on.Fields {
		if f.Column != "" && !f.ReadOnly && !f.Unique && f.Type != "auto_number" && f.Type != "rank" && d.Row[f.Name] != nil && d.e.Access.Field(d.V, f) == "" {
			values[f.Name] = d.Row[f.Name]
		}
	}
	for name, v := range set {
		values[name] = v
	}
	d.Tells(i18n.T("flow.did.clone", "{dry, select, yes {Would make a copy of the {object, lower}} other {Made a copy of the {object, lower}}}", "object", d.on.Label))
	return d.Make(d.on.Name, values)
}

func doDelete(d *Doing) error {
	d.Tells(i18n.T("flow.did.delete", "{dry, select, yes {Would delete the {object, lower}} other {Deleted the {object, lower}}}", "object", d.on.Label))
	if d.Dry {
		return nil
	}
	d.r.kept.Gone = d.r.kept.Gone || d.id == d.r.record
	return d.e.Delete(d.Ctx, d.V, d.on.Name, d.id)
}

func checkLink(k *Checking) {
	if !k.About() {
		return
	}
	o := k.source()
	checkMost(k, eachMost)
	if name := k.st.Field; name != "" {
		if f := k.on.byName[name]; f == nil || f.Of == nil || o != nil && !slices.Contains(k.c.family(f.Of), o) {
			k.Bad("field", Refusing(400, i18n.T("flow.link_field", "{plural} have no field called {name} that holds several of those.", "plural", k.on.Plural, "name", name)))
		}
	}
}

func doLink(d *Doing) error {
	o, ids, _, err := d.gather(foundMost)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { return id == d.id })
	said := i18n.T("flow.did.link", "{dry, select, yes {Would link it to} other {Linked it to}} {n, plural, =0 {nothing} one {one {object, lower}} other {# {plural, lower}}}", "n", len(ids), "object", o.Label, "plural", o.Plural)
	do := (*Work).Link
	if d.st.Do == "unlink" {
		said = i18n.T("flow.did.unlink", "{dry, select, yes {Would unlink it from} other {Unlinked it from}} {n, plural, =0 {nothing} one {one {object, lower}} other {# {plural, lower}}}", "n", len(ids), "object", o.Label, "plural", o.Plural)
		do = func(w *Work, from, to int64, _ string) error { return w.Unlink(from, to) }
	}
	d.out.idle = len(ids) == 0
	if d.Tells(said); d.Dry || d.out.idle {
		return nil
	}
	if name := d.st.Field; name != "" {
		held := several(d.Row[name])
		if d.st.Do == "unlink" {
			held = slices.DeleteFunc(held, func(id int64) bool { return slices.Contains(ids, id) })
		} else {
			held = append(held, ids...)
		}
		return d.Change(map[string]any{name: held})
	}
	return d.e.Write(d.Ctx, d.V, func(w *Work) error {
		for _, id := range ids {
			if err := do(w, d.id, id, d.st.Step.Name); err != nil {
				return err
			}
		}
		return nil
	})
}

func checkComment(k *Checking) {
	if k.st.Do == "comment" && !k.About() {
		return
	}
	if strings.TrimSpace(k.st.Step.Message) == "" {
		k.Bad("message", Refusing(400, i18n.T("flow.write_what", "Say what to write.")))
	}
	k.Worded()
}

func doComment(d *Doing) error {
	body, err := d.Message()
	if err != nil {
		return err
	}
	d.Tells(i18n.T("flow.did.comment", "{dry, select, yes {Would write} other {Wrote}} “{text}”", "text", body))
	if d.Dry {
		return nil
	}
	return d.e.Write(d.Ctx, d.V, func(w *Work) error {
		_, err := w.Note(Note{Records: []int64{d.id}, Body: Prose(body)}, Manner{Kind: "note"})
		return err
	})
}

func checkMail(k *Checking) {
	s := k.st
	if s.Step.Address == "" {
		k.Whom()
	}
	if s.Round != 0 {
		k.Bad("round", Refusing(400, i18n.T("flow.tell_whom", "A message goes to a person, the owner, a team or a role.")))
	}
	if strings.TrimSpace(s.Step.Subject) == "" || strings.TrimSpace(s.Step.Message) == "" && !s.Step.List {
		k.Bad("message", Refusing(400, i18n.T("flow.mail_what", "A mail has a subject and something to say.")))
	}
	if s.Step.List && (k.e.flowLists == nil || k.facts.found == nil) {
		k.Bad("list", Refusing(400, i18n.T("flow.mail_list", "Look records up in a step before, for the mail to list them.")))
	}
	s.address, s.subject = k.Message("address", s.Step.Address), k.Message("subject", s.Step.Subject)
	k.Worded()
}

func apart(r rune) bool { return r == ',' || r == ';' }

func (d *Doing) recipients() (to []string, err error) {
	if d.st.Step.Address != "" {
		written, err := d.Render(d.st.address)
		for _, one := range strings.FieldsFunc(written, apart) {
			if one = strings.ToLower(strings.TrimSpace(one)); !EmailForm.MatchString(one) {
				return nil, Refusing(400, i18n.T("flow.mail_address", "“{address}” is no address to write to.", "address", one))
			}
			to = append(to, one)
		}
		return to, err
	}
	people, err := d.Whom()
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		them, err := d.e.People(d.Ctx, p)
		if err != nil {
			return nil, err
		}
		if email := d.Name(`SELECT email FROM _user WHERE id = ?`, p); EmailForm.MatchString(email) && (d.id == 0 || d.e.Sees(d.Ctx, them, Event{Object: d.on.Name, ID: d.id})) {
			to = append(to, email)
		}
	}
	return to, nil
}

// doMail writes to each, from a flow kept to a place no more than whoever is here may read, and outside only to who is on the list.
func doMail(d *Doing) error {
	to, err := d.recipients()
	if err != nil {
		return err
	}
	box, host, err := d.e.goesBy(d.Ctx, d.Q, "flow", d.r.starter)
	if err != nil {
		return err
	}
	var wrote, not, no []string
	for _, address := range to {
		l := Letter{From: d.r.starter, To: address}
		person, err := whose(d.Ctx, d.Q, address)
		if err != nil {
			return err
		}
		if d.r.f.kept() {
			l.Flow, l.About = d.r.f.id, d.id
			if may, err := d.mayReach(person, address); err != nil {
				return err
			} else if !may {
				not = append(not, address)
				continue
			}
		}
		if box == 0 && (!host || person == 0) {
			no = append(no, address)
			continue
		}
		wrote = append(wrote, address)
		if err := d.readBy(person, func() (err error) {
			if l.Subject, err = d.Render(d.st.subject); err == nil {
				l.Body, err = d.Message()
			}
			if l.Subject = Cut(l.Subject, 255); err != nil || d.Dry || !d.st.List {
				return err
			}
			return d.e.flowLists(d, &l)
		}); err != nil {
			return err
		} else if d.Dry {
			continue
		}
		if err := CmpErr(d.W.counts(), d.e.Post(d.Ctx, d.Q, "flow", l)); err != nil {
			return err
		}
	}
	d.out.idle = len(wrote) == 0
	d.out.d.Wrong = len(no) > 0 || d.out.idle && len(not) > 0
	d.Tells(i18n.T("flow.did.mail", "{dry, select, yes {Would write to} other {Wrote to}} {who}", "who", Listed(wrote)))
	if len(not) > 0 {
		d.Tells(i18n.T("flow.did.mail_not", "{dry, select, yes {Would write to} other {Wrote to}} {who}. Not to {not}: it is not theirs to read, or no Admin allows letters there", "who", Listed(wrote), "not", Listed(not)))
	}
	if len(no) > 0 {
		d.Tells(i18n.T("flow.did.no_mailbox", "Can’t write to {not}: no mailbox is connected", "not", Listed(no)))
	}
	return nil
}

func (d *Doing) mayReach(person int64, address string) (bool, error) {
	if person == 0 {
		return d.e.onList(d.Ctx, d.Q, address)
	}
	them, err := d.e.People(d.Ctx, person)
	return err == nil && (d.id == 0 || d.e.Sees(d.Ctx, them, Event{Object: d.on.Name, ID: d.id})), err
}

func doLog(d *Doing) (err error) {
	d.out.d.Did, err = d.Message()
	return err
}

func checkWatch(k *Checking) {
	if k.About() {
		k.Whom()
		if k.st.Round != 0 {
			k.Bad("round", Refusing(400, i18n.T("flow.watch_whom", "Say who watches it: people, a team, a role, or whoever a field names.")))
		}
	}
}

func doWatch(d *Doing) error {
	people, err := d.Whom()
	if err != nil {
		return err
	}
	watching := d.st.Do == "watch"
	var named []string
	for _, p := range people {
		v, err := d.e.People(d.Ctx, p)
		if err != nil {
			return err
		} else if watching && !d.e.Sees(d.Ctx, v, Event{Object: d.on.Name, ID: d.id}) {
			continue
		}
		if named = append(named, v.Name); d.Dry {
			continue
		}
		if err := d.e.Follow(d.Ctx, d.V, d.on.Name, d.id, p, watching); err != nil {
			return err
		}
	}
	d.out.idle = len(named) == 0
	if d.Tells(i18n.T("flow.did.watch", "{dry, select, yes {Would add} other {Added}} {who} to its watchers", "who", Listed(named))); !watching {
		d.Tells(i18n.T("flow.did.unwatch", "{dry, select, yes {Would take} other {Took}} {who} off its watchers", "who", Listed(named)))
	}
	return nil
}

func (w *Work) Link(from, to int64, as string) error { return w.tie(from, to, as, "linked") }

func (w *Work) Unlink(from, to int64) error { return w.tie(from, to, "", "unlinked") }

func (w *Work) tie(from, to int64, as, event string) error {
	for _, id := range []int64{from, to} {
		if _, err := w.Readable(id); err != nil {
			return err
		}
	}
	o, err := w.Kind(from)
	if err != nil {
		return err
	}
	if _, _, err := w.Mine(o.Name, from); err != nil {
		return err
	}
	do, args := `INSERT INTO record_link (record_id, related_id, label) VALUES (?, ?, nullif(?, '')) ON CONFLICT DO NOTHING`, []any{from, to, as}
	if event == "unlinked" {
		do, args = `DELETE FROM record_link WHERE record_id = ? AND related_id = ?`, args[:2]
	}
	res, err := w.Tx.ExecContext(w.Ctx, do, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	w.Events = append(w.Events, Event{Object: o.Name, ID: from})
	return w.StartFlows(event, o, from, "", map[string]any{"event": event, "linked": to, "as": as}, nil, nil)
}
