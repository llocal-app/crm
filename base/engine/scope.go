package engine

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/llocal-app/crm/base/i18n"
)

type Act string

const (
	ToRead   Act = "read"
	ToMake   Act = "make"
	ToChange Act = "change"
	ToOrder  Act = "order"
	ToDelete Act = "delete"
)

type Scope func(s *Select, rec string, act Act) string

func (e *Engine) Scope(of string, scope Scope) {
	e.scoped[of] = func(s *Select, rec string, act Act) string {
		return s.ofBoth(func() string { return scope(s, rec, act) })
	}
}

// ScopeForAll is a Scope nobody is above. An Admin's reading is asked of it as anyone's is, an export of everything and a count of what
// is kept too, and what is read for nobody, by a flow, a formula or a roll-up, is read as the app itself: an Admin who is nobody.
func (e *Engine) ScopeForAll(of string, scope Scope) {
	e.Scope(of, scope)
	e.forAll[of] = true
}

var itself = &Viewer{Admin: true}

// PeopleFound says in SQL which people somebody finds who asks for people as such: in a list, a count, a report, by their
// number, among those to share with or among a record's readers. They mention nobody else and have nobody else follow a record.
// Whoever is named on what they may read is named to them all the same.
func (e *Engine) PeopleFound(found func(s *Select, rec string) string) { e.people = found }

func (s *Select) finds(rec string) string {
	if s.e.people == nil || s.free || s.v == nil {
		return ""
	}
	return s.e.people(s, rec)
}

// finds is PeopleFound asked of one person after another.
func (e *Engine) finds(ctx context.Context, q Queryer, c *Catalog, v *Viewer) (func(person int64) bool, error) {
	s := e.Select(c, v, c.ByName["user"], false)
	cond := s.finds("r")
	if cond == "" {
		return func(int64) bool { return true }, nil
	}
	ids, err := idsIn(ctx, q, "SELECT r.id FROM _user r WHERE "+cond, append(s.args, e.Params(c, v)...)...)
	return func(person int64) bool { return slices.Contains(ids, person) }, err
}

// ofBoth asks something of a viewer, or of both where one does only what two may.
func (s *Select) ofBoth(ask func() string) (said string) {
	v := s.v
	if v == nil || v.Both == nil {
		return ask()
	}
	defer func() { s.v = v }()
	for _, s.v = range v.Both {
		said = also(said, ask())
	}
	return said
}

func also(a, b string) string {
	switch {
	case b == "" || a == "0":
		return a
	case a == "":
		return b
	}
	return "(" + a + " AND " + b + ")"
}

func (e *Engine) Many(may func(context.Context, *Viewer) error) { e.many = may }

func (e *Engine) Scoped(of string) bool { return e.scoped[of] != nil }

func (s *Select) Viewer() *Viewer { return s.v }

func (s *Select) DB() Queryer {
	if s.c.tx != nil {
		return s.c.tx
	}
	return s.e.db
}

func (s *Select) Lists(object, rec string) bool {
	return s.root != nil && rec == s.root.rec && s.root.o.Name == object
}

func (s *Select) Narrow() { s.narrow = true }

func (s *Select) Allows(o *Object, rec string, act Act) string {
	return s.ofBoth(func() string { return s.allows(o, rec, act) })
}

func (s *Select) allows(o *Object, rec string, act Act) string {
	if scope := s.e.scoped[o.Name]; scope != nil && (!s.free || s.e.forAll[o.Name]) {
		if s.v == nil && s.free {
			s.v = itself
			defer func() { s.v = nil }()
		} else if s.v == nil {
			return "0"
		}
		return scope(s, rec, act)
	}
	if act == ToDelete && o.Kind == "record" && !s.free && !s.e.Access.May(s.v, o, "delete") {
		return "0"
	}
	return also(s.reached(o, rec, act), s.private(o, rec))
}

func (e *Engine) Might(v *Viewer, o *Object, act Act) bool {
	return e.Select(e.Catalog(), v, o, false).Allows(o, "r", act) != "0"
}

func (s *Select) guarded(f *Field) bool {
	return f.Target != nil && s.e.scoped[f.Target.Name] != nil && !s.free
}

func (w *Work) Allowed(table string, id int64, act Act) (bool, error) {
	s := w.e.Select(w.C, w.V, w.C.ByName["record"], false)
	var yes bool
	err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT coalesce(%s, 0) FROM %s x WHERE x.id = ?`, orEvery(w.e.scoped[table](s, "x", act)), Ident(table)), id).Scan(&yes)
	return yes, Ignore(err, sql.ErrNoRows)
}

func (w *Work) scoped(table string, id int64, act Act, no i18n.Msg) error {
	if w.e.scoped[table] == nil {
		return nil
	}
	yes, err := w.Allowed(table, id, act)
	if err == nil && !yes {
		err = Refusing(403, no)
	}
	return err
}

func (w *Work) deletes(o *Object, id int64) (bool, error) {
	if w.e.scoped[o.Name] == nil {
		return w.e.Access.May(w.V, o, "delete"), nil
	}
	row, err := w.Row(o, id, string(ToDelete))
	return row != nil, err
}

func orEvery(cond string) string {
	if cond == "" {
		return "1"
	}
	return "(" + cond + ")"
}

func (e *Engine) scopedRows(table, rec string, v *Viewer) string {
	scope := e.scoped[table]
	if scope == nil {
		return ""
	}
	c := e.Catalog()
	return " AND " + orEvery(scope(e.Select(c, v, c.ByName["record"], false), rec, ToRead))
}
