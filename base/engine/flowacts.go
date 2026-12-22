package engine

import (
	"regexp"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

func checkFind(k *Checking) {
	k.source()
	checkMost(k, eachMost)
}

func doFind(d *Doing) error {
	o, ids, _, err := d.gather(foundMost)
	if err != nil {
		return err
	}
	d.out.idle = true
	d.r.kept.Found, d.r.kept.FoundOf = ids, o.Name
	d.Tells(i18n.T("flow.did.find", "{dry, select, yes {Would find} other {Found}} {n, plural, =0 {no {plural, lower}} one {one {object, lower}} other {# {plural, lower}}}", "n", len(ids), "object", o.Label, "plural", o.Plural))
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
	d.out.idle = true
	if d.r.kept.Values == nil {
		d.r.kept.Values = map[string]any{}
	}
	d.r.kept.Values[d.st.Step.Name] = value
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
		_, err := w.Note(Note{Records: []int64{d.id}, Body: body}, Manner{Kind: "note"}, nil)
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
	if strings.TrimSpace(s.Step.Subject) == "" || strings.TrimSpace(s.Step.Message) == "" {
		k.Bad("message", Refusing(400, i18n.T("flow.mail_what", "A mail has a subject and something to say.")))
	}
	s.address, s.subject = k.Message("address", s.Step.Address), k.Message("subject", s.Step.Subject)
	k.Worded()
}

func doMail(d *Doing) error {
	var to []string
	if written, err := d.Render(d.st.address); err != nil {
		return err
	} else if d.st.Step.Address != "" {
		for _, one := range strings.FieldsFunc(written, func(r rune) bool { return r == ',' || r == ';' }) {
			if one = strings.ToLower(strings.TrimSpace(one)); !EmailForm.MatchString(one) {
				return Refusing(400, i18n.T("flow.mail_address", "“{address}” is no address to write to.", "address", one))
			}
			to = append(to, one)
		}
	} else {
		people, err := d.Whom()
		if err != nil {
			return err
		}
		for _, p := range people {
			if email := d.Name(`SELECT email FROM _user WHERE id = ?`, p); EmailForm.MatchString(email) {
				to = append(to, email)
			}
		}
	}
	subject, err := d.Render(d.st.subject)
	if err != nil {
		return err
	}
	body, err := d.Message()
	if err != nil {
		return err
	}
	d.out.idle = len(to) == 0
	d.Tells(i18n.T("flow.did.mail", "{dry, select, yes {Would write to} other {Wrote to}} {who}", "who", Listed(to)))
	for _, address := range to {
		if d.Dry {
			break
		}
		if err := d.e.Post(d.Ctx, d.Q, "flow", Letter{From: d.r.starter, To: address, Subject: Cut(subject, 255), Body: body}); err != nil {
			return err
		}
	}
	return nil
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
		} else if watching && !d.e.Sees(d.Ctx, v, Event{d.on.Name, d.id}) {
			continue
		}
		if named = append(named, v.Name); d.Dry {
			continue
		}
		do := `DELETE FROM follower WHERE record_id = ? AND user_id = ?`
		if watching {
			do = `INSERT INTO follower (record_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`
		}
		if err := d.W.Exec(do, d.id, p); err != nil {
			return err
		}
	}
	d.out.idle = len(named) == 0
	if d.Tells(i18n.T("flow.did.watch", "{dry, select, yes {Would have {who} watch it} other {{who} watch it now}}", "who", Listed(named))); !watching {
		d.Tells(i18n.T("flow.did.unwatch", "{dry, select, yes {Would have {who} watch it no more} other {{who} watch it no more}}", "who", Listed(named)))
	}
	return nil
}

// Link ties two records together, and starts the flows that answer it.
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
	w.Events = append(w.Events, Event{o.Name, from})
	return w.StartFlows(event, o, from, "", map[string]any{"event": event, "linked": to, "as": as}, nil)
}
