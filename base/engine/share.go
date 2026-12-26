package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type Thing struct {
	Kind, Table  string
	Ready        string
	None, Theirs i18n.Msg
	Fixed        i18n.Msg
	Page         string
	// Called is what one of the kind is. "Search or go to" then finds each by its name, with this glyph.
	Called i18n.Msg
	Glyph  string
	// Of is the name of what a thing is part of, if of anything, and whether somebody may open that: shared with whoever may not, it
	// shows them nothing.
	Of func(ctx context.Context, id int64) (name string, opens func(*Viewer) (bool, error), err error)
}

type CalledThing struct {
	Thing
	ID       int64
	Name, At string
}

type Someone struct {
	Whom string `json:"whom"`
	Name string `json:"name"`
}

type Share struct {
	With string `json:"with"`
	Whom string `json:"whom,omitempty"`
	Edit bool   `json:"edit,omitempty"`
	Name string `json:"name,omitempty"`
	// Shut is how many of those it names can't open what the thing is part of.
	Shut int `json:"shut,omitempty"`
}

type Standing struct {
	Owner   int64   `json:"owner_id,omitempty"`
	Mine    bool    `json:"is_mine"`
	Starred bool    `json:"is_starred,omitempty"`
	Shared  []Share `json:"shared"`
	Change  bool    `json:"may_change"`
	Give    bool    `json:"may_give,omitempty"`
	Of      string  `json:"of,omitempty"`
	Alone   bool    `json:"-"`
	fixed   bool
}

const Everyone = "everyone"

// byKey is the share a machine's key has in what it saved, which is nobody's: it alone holds it as an owner would. No screen has it.
const byKey = "key"

func (e *Engine) saved() {
	e.Saves(Thing{Kind: "report", Table: "report", Page: "/reports/{id}", Ready: "t.template IS NOT NULL",
		Fixed:  i18n.T("report.ready", "A ready-made report stays as it is: save a copy of it."),
		None:   i18n.T("report.none", "There's no such report, or it is someone's own."),
		Theirs: i18n.T("report.theirs", "This report is {person}’s to change: save a copy of it.")})
	e.Saves(Thing{Kind: "dashboard", Table: "dashboard", Page: "/dashboards/{id}", Ready: "t.template IS NOT NULL", Called: i18n.T("dashboard.word", "Dashboard"), Glyph: "dashboard",
		None:   i18n.T("dashboard.none", "There's no such dashboard, or it is someone's own."),
		Theirs: i18n.T("dashboard.theirs", "This dashboard is {person}’s to change: make a copy of it.")})
	e.Saves(Thing{Kind: "view", Table: "_list_view", Page: "/", Ready: "t.is_standard = 1",
		None:   i18n.T("view.none", "There's no such view of yours."),
		Theirs: i18n.T("view.theirs", "This view is {person}’s to change: save it as your own.")})
	e.SharedWith(Colleagues, Teams)
}

func (e *Engine) Saves(t Thing) { e.things[t.Kind] = t }

func (e *Engine) ThingPage(kind, id string) string {
	return strings.ReplaceAll(e.things[kind].Page, "{id}", id)
}

func (e *Engine) SharedWith(kinds ...Audience) { e.sharedWith = append(e.sharedWith, kinds...) }

type Offer struct {
	With  string    `json:"with"`
	Label i18n.Msg  `json:"-"`
	Who   []Someone `json:"who"`
}

func (e *Engine) Offers(ctx context.Context, v *Viewer) ([]Offer, error) {
	out := make([]Offer, len(e.sharedWith))
	for i, a := range e.sharedWith {
		out[i] = Offer{With: a.Kind, Label: a.Label}
		var err error
		if out[i].Who, err = e.offers(ctx, e.db, e.Catalog(), v, a); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (e *Engine) offers(ctx context.Context, q Queryer, c *Catalog, v *Viewer, a Audience) ([]Someone, error) {
	all, err := e.someone(ctx, q, a.offered(v))
	if err != nil || a.Kind != Colleagues.Kind {
		return all, err
	}
	finds, err := e.finds(ctx, q, c, v)
	return slices.DeleteFunc(all, func(one Someone) bool { return !finds(WholeNum(one.Whom)) }), err
}

func (e *Engine) someone(ctx context.Context, q Queryer, named string) ([]Someone, error) {
	out := []Someone{}
	return out, Each(ctx, q, `SELECT CAST(id AS TEXT), name FROM (`+named+`) ORDER BY name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var one Someone
		err := rows.Scan(&one.Whom, &one.Name)
		out = append(out, one)
		return err
	})
}

func (e *Engine) Joins(ctx context.Context, v *Viewer) error {
	v.In = map[string][]string{}
	for _, a := range e.sharedWith[2:] {
		if err := Each(ctx, e.db, `SELECT CAST(id AS TEXT) FROM (`+a.Among(v, "NULL")+`)`, nil, func(rows *sql.Rows) error {
			var id string
			err := rows.Scan(&id)
			v.In[a.Kind] = append(v.In[a.Kind], id)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (v *Viewer) among(s Share) bool {
	if v == nil {
		return false
	}
	n, _ := strconv.ParseInt(s.Whom, 10, 64)
	switch s.With {
	case Everyone:
		return true
	case byKey:
		return n != 0 && n == v.Key
	case "user":
		return n != 0 && n == v.Self()
	case "team":
		return slices.Contains(v.Teams, n)
	}
	return slices.Contains(v.In[s.With], s.Whom)
}

type keptThing struct {
	id, owner            int64
	ready, gone, starred bool
	shares               []Share
}

func (e *Engine) stands(t Thing, v *Viewer, k keptThing) (s *Standing, open bool) {
	me := v.Self()
	s = &Standing{Owner: k.owner, Mine: me != 0 && k.owner == me, Starred: k.starred, Shared: []Share{}}
	for _, one := range k.shares {
		if one.With == byKey {
			s.Mine = s.Mine || v.among(one)
		} else {
			s.Shared = append(s.Shared, one)
		}
	}
	s.Change, s.Alone = s.Mine, !k.ready && len(s.Shared) == 0
	for _, one := range s.Shared {
		if v.among(one) {
			open, s.Change = true, s.Change || one.Edit && e.edits(v)
		}
	}
	// What someone here keeps to themselves is theirs alone, an Admin's or not.
	admin := v != nil && v.Admin && (k.ready || k.gone || k.owner == 0 || !s.Alone)
	open = open || k.ready || s.Mine || admin
	s.Change, s.Give = s.Change || admin, s.Mine || admin && !k.ready
	if s.fixed = k.ready && t.Fixed.Key != ""; s.fixed {
		s.Change = false
	}
	return s, open
}

// Sharing gives nobody more than their role does: whoever changes no record changes nothing shared with them.
func (e *Engine) edits(v *Viewer) bool {
	return slices.ContainsFunc(e.Catalog().Objects, func(o *Object) bool { return o.rights(v.Roles).Edit })
}

func (s *Standing) ToAll() bool {
	return !s.Alone && (len(s.Shared) == 0 || slices.ContainsFunc(s.Shared, func(x Share) bool { return x.With == Everyone }))
}

func (e *Engine) keptThings(ctx context.Context, q Queryer, t Thing, me, id int64) (map[int64]keptThing, error) {
	out := map[int64]keptThing{}
	only := ""
	if id != 0 {
		only = " WHERE t.id = " + strconv.FormatInt(id, 10)
	}
	return out, Each(ctx, q, fmt.Sprintf(`SELECT t.id, coalesce(t.user_id, 0), %s, EXISTS (SELECT 1 FROM _user WHERE id = t.user_id AND gone_at IS NOT NULL),
		EXISTS (SELECT 1 FROM star WHERE user_id = ?1 AND kind = ?2 AND thing = t.id),
		(SELECT json_group_array(json_object('with', audience, 'whom', whom, 'edit', json(iif(can_edit, 'true', 'false')))) FROM share WHERE kind = ?2 AND thing = t.id)
		FROM %s t%s`, orNo(t.Ready), Ident(t.Table), only), []any{me, t.Kind}, func(rows *sql.Rows) error {
		var k keptThing
		var shares string
		if err := rows.Scan(&k.id, &k.owner, &k.ready, &k.gone, &k.starred, &shares); err != nil {
			return err
		}
		err := json.Unmarshal([]byte(shares), &k.shares)
		out[k.id] = k
		return err
	})
}

func orNo(cond string) string {
	if cond == "" {
		return "0"
	}
	return cond
}

func (e *Engine) Things(ctx context.Context, v *Viewer, kind string) (map[int64]*Standing, error) {
	t := e.things[kind]
	all, err := e.keptThings(ctx, e.db, t, v.Self(), 0)
	out := map[int64]*Standing{}
	for id, k := range all {
		if s, open := e.stands(t, v, k); open {
			out[id] = s
		}
	}
	return out, err
}

// ThingsCalled are the things found by their names that this reader may open, and of those the ones that are kept.
func (e *Engine) ThingsCalled(ctx context.Context, v *Viewer, keep func(name string, starred bool) bool) ([]CalledThing, error) {
	var out []CalledThing
	for _, kind := range slices.Sorted(maps.Keys(e.things)) {
		t := e.things[kind]
		if t.Called.Key == "" {
			continue
		}
		open, err := e.Things(ctx, v, kind)
		if err != nil {
			return nil, err
		}
		called := map[int64]string{}
		ids := []int64{}
		if err := Each(ctx, e.db, `SELECT id, name FROM `+Ident(t.Table)+` ORDER BY name COLLATE NOCASE, id`, nil, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			if open[id] != nil && keep(name, open[id].Starred) {
				ids, called[id] = append(ids, id), name
			}
			return err
		}); err != nil {
			return nil, err
		}
		for _, id := range ids {
			if _, may, err := e.within(ctx, v, t, id); err != nil {
				return nil, err
			} else if !may {
				continue
			}
			out = append(out, CalledThing{t, id, called[id], strings.ReplaceAll(t.Page, "{id}", strconv.FormatInt(id, 10))})
		}
	}
	return out, nil
}

// within is what a thing is part of, and whether somebody may open that.
func (e *Engine) within(ctx context.Context, v *Viewer, t Thing, id int64) (name string, may bool, err error) {
	if t.Of == nil {
		return "", true, nil
	}
	name, opens, err := t.Of(ctx, id)
	if err != nil || opens == nil {
		return name, err == nil, err
	}
	may, err = opens(v)
	return name, may, err
}

func (e *Engine) Thing(ctx context.Context, v *Viewer, kind string, id int64) (*Standing, error) {
	return e.thingIn(ctx, e.db, v, kind, id)
}

func (e *Engine) thingIn(ctx context.Context, q Queryer, v *Viewer, kind string, id int64) (*Standing, error) {
	t, ok := e.things[kind]
	if !ok {
		return nil, Refusing(404, i18n.T("share.kinds", "What is shared is one of {kinds}.", "kinds", either(slices.Sorted(maps.Keys(e.things)))))
	}
	all, err := e.keptThings(ctx, q, t, v.Self(), id)
	if err != nil {
		return nil, err
	}
	k, here := all[id]
	if s, open := e.stands(t, v, k); here && open {
		return s, nil
	}
	return nil, Refusing(404, t.None)
}

// ShutOut counts, for each a thing is shared with, those who can't open what it is part of, for whoever may do something about it.
func (e *Engine) ShutOut(ctx context.Context, kind string, id int64, s *Standing) error {
	of := e.things[kind].Of
	if of == nil || !s.Change || len(s.Shared) == 0 {
		return nil
	}
	name, opens, err := of(ctx, id)
	if err != nil || opens == nil {
		return err
	}
	s.Of = name
	people, err := e.someone(ctx, e.db, `SELECT id, name FROM _user WHERE gone_at IS NULL`)
	if err != nil {
		return err
	}
	for _, one := range people {
		them, err := e.People(ctx, WholeNum(one.Whom))
		if err != nil {
			return err
		}
		if may, err := opens(them); err != nil {
			return err
		} else if may {
			continue
		}
		if err := e.Joins(ctx, them); err != nil {
			return err
		}
		for i, share := range s.Shared {
			if them.among(share) {
				s.Shared[i].Shut++
			}
		}
	}
	return nil
}

func (e *Engine) Changing(ctx context.Context, v *Viewer, kind string, id int64) (*Standing, error) {
	return e.changing(ctx, e.db, v, kind, id, func(s *Standing) bool { return s.Change })
}

func (e *Engine) Giving(ctx context.Context, v *Viewer, kind string, id int64) (*Standing, error) {
	return e.changing(ctx, e.db, v, kind, id, func(s *Standing) bool { return s.Give })
}

func (e *Engine) changing(ctx context.Context, q Queryer, v *Viewer, kind string, id int64, may func(*Standing) bool) (*Standing, error) {
	s, err := e.thingIn(ctx, q, v, kind, id)
	if err != nil || may(s) {
		return s, err
	}
	t := e.things[kind]
	if s.fixed {
		return nil, Refusing(403, t.Fixed)
	}
	name := e.Title
	if err := Ignore(q.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, s.Owner).Scan(&name), sql.ErrNoRows); err != nil {
		return nil, err
	}
	said := t.Theirs
	if s.Change {
		said = i18n.T("share.owners", "This is {person}’s: only they or an Admin throw it away or hand it on.")
	}
	said.Args = map[string]any{"person": name}
	return nil, Refusing(403, said)
}

func (e *Engine) Share(ctx context.Context, v *Viewer, kind string, id int64, shares []Share) error {
	err := e.Write(ctx, v, func(w *Work) error { return w.Share(kind, id, shares) })
	return e.reshared(ctx, kind, err)
}

func (e *Engine) reshared(ctx context.Context, kind string, err error) error {
	if err != nil || kind != "view" {
		return err
	}
	if err := e.Load(ctx); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	return nil
}

func (w *Work) Share(kind string, id int64, shares []Share) error {
	was, err := w.e.changing(w.Ctx, w.Tx, w.V, kind, id, func(s *Standing) bool { return s.Change })
	if err != nil {
		return err
	}
	held := func(s Share) bool {
		return slices.ContainsFunc(was.Shared, func(x Share) bool { return x.With == s.With && x.Whom == s.Whom })
	}
	if err := w.Exec(`DELETE FROM share WHERE kind = ? AND thing = ? AND audience <> ?`, kind, id, byKey); err != nil {
		return err
	}
	for _, s := range shares {
		if !held(s) {
			if err := w.mayShare(kind, s); err != nil {
				return err
			}
		}
		if err := w.Exec(`INSERT INTO share (kind, thing, audience, whom, can_edit) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET can_edit = max(can_edit, excluded.can_edit)`,
			kind, id, s.With, s.Whom, s.Edit); err != nil {
			return err
		}
	}
	return w.ThingArranged(kind, map[bool]string{true: "made", false: "changed"}[was.Alone], id)
}

// ThingArranged is Arranged for what is saved and shared: it was made, changed or is about to be removed. Nothing is said
// of what is still somebody's own.
func (w *Work) ThingArranged(kind, did string, id int64) error {
	var name string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM `+Ident(w.e.things[kind].Table)+` WHERE id = ?1 AND EXISTS (SELECT 1 FROM share WHERE kind = ?2 AND thing = ?1 AND audience <> ?3)`, id, kind, byKey).Scan(&name); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	return w.Arranged(kind, did, name, id)
}

// Keeps says whose a thing just saved is: a person's, whose number goes in its row, or a key's, for which there is none.
func (w *Work) Keeps(kind string, id int64) error {
	if w.V.Key == 0 {
		return nil
	}
	return w.Exec(`INSERT INTO share (kind, thing, audience, whom, can_edit) VALUES (?, ?, ?, ?, 1)`, kind, id, byKey, strconv.FormatInt(w.V.Key, 10))
}

func (w *Work) mayShare(kind string, s Share) error {
	if s.With == Everyone && !w.e.ToAll(w.V, kind) {
		return Refusing(403, i18n.T("share.admin", "Only an Admin shares this with everyone. Share it with a person or a team."))
	} else if s.With == Everyone {
		return nil
	}
	for _, a := range w.e.sharedWith {
		if a.Kind != s.With {
			continue
		}
		offered, err := w.e.offers(w.Ctx, w.Tx, w.C, w.V, a)
		if err != nil || slices.ContainsFunc(offered, func(one Someone) bool { return one.Whom == s.Whom }) {
			return err
		}
	}
	return Refusing(400, i18n.T("share.nobody", "There’s nobody there to share it with: {who}.", "who", strings.TrimSpace(s.With+" "+s.Whom)))
}

func (e *Engine) Give(ctx context.Context, v *Viewer, kind string, id, to int64) error {
	err := e.Write(ctx, v, func(w *Work) error {
		was, err := e.changing(ctx, w.Tx, v, kind, id, func(s *Standing) bool { return s.Give })
		if err != nil {
			return err
		}
		if err := w.mayShare(kind, Share{With: "user", Whom: strconv.FormatInt(to, 10)}); err != nil {
			return err
		}
		if !was.Mine {
			detail, _ := json.Marshal(map[string]any{"was": was.Owner, "now": to})
			if err := w.Exec(`INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, 'owner', 'changed', ?, ?)`,
				w.Now, w.Me(), w.Through(), fmt.Sprint(kind, " ", id), string(detail)); err != nil {
				return err
			}
		}
		return CmpErr(w.Exec(`DELETE FROM share WHERE kind = ? AND thing = ? AND audience = ?`, kind, id, byKey), w.Exec(`UPDATE `+Ident(e.things[kind].Table)+` SET user_id = ? WHERE id = ?`, to, id))
	})
	return e.reshared(ctx, kind, err)
}

const starredRecord = "record"

func (e *Engine) Star(ctx context.Context, v *Viewer, kind string, id int64, on bool) error {
	if v.Self() == 0 {
		return Refusing(403, i18n.T("me.first", "Open {app} once yourself before you set your own settings."))
	}
	if o := e.Catalog().ByName[kind]; o != nil && o.Kind == "record" {
		if _, err := e.Get(ctx, v, kind, id, []string{"name"}); err != nil {
			return err
		}
		kind = starredRecord
	} else if _, err := e.Thing(ctx, v, kind, id); err != nil {
		return err
	}
	statement := `DELETE FROM star WHERE user_id = ? AND kind = ? AND thing = ?`
	if on {
		statement = `INSERT INTO star (user_id, kind, thing) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	}
	_, err := e.db.ExecContext(ctx, statement, v.ID, kind, id)
	return err
}

func (e *Engine) Starred(ctx context.Context, v *Viewer, kind string) ([]int64, error) {
	out := []int64{}
	return out, Each(ctx, e.db, `SELECT thing FROM star WHERE user_id = ? AND kind = ? ORDER BY thing`, []any{v.Self(), kind}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
}

func (e *Engine) StarredRecords(ctx context.Context, v *Viewer) ([]Hit, error) {
	c, out := e.Catalog(), []Hit{}
	starred := []Hit{}
	if err := Each(ctx, e.db, `SELECT r.id, r.object_id FROM star s JOIN record r ON r.id = s.thing WHERE s.user_id = ? AND s.kind = ? AND r.deleted_at IS NULL ORDER BY s.thing`, []any{v.Self(), starredRecord}, func(rows *sql.Rows) error {
		var h Hit
		var kind int64
		err := rows.Scan(&h.ID, &kind)
		h.Object = c.ByID[kind].Name
		starred = append(starred, h)
		return err
	}); err != nil {
		return nil, err
	}
	for _, h := range starred {
		r, err := e.Get(ctx, v, h.Object, h.ID, []string{"name"})
		if TurnedDown(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		h.Name = Str(r["name"])
		out = append(out, h)
	}
	return out, nil
}

func (e *Engine) NameShares(ctx context.Context, v *Viewer, s *Standing) error {
	for _, a := range e.sharedWith {
		if !slices.ContainsFunc(s.Shared, func(x Share) bool { return x.With == a.Kind }) {
			continue
		}
		offered, err := e.someone(ctx, e.db, a.offered(v))
		if err != nil {
			return err
		}
		for i, one := range s.Shared {
			if at := slices.IndexFunc(offered, func(x Someone) bool { return x.Whom == one.Whom }); one.With == a.Kind && at >= 0 {
				s.Shared[i].Name = offered[at].Name
			}
		}
	}
	return nil
}

// A row's number is given out again once it is gone, so what is said of it goes with it.
func (e *Engine) forgets(ctx context.Context) error {
	for _, t := range append(slices.Collect(maps.Values(e.things)), Thing{Kind: starredRecord, Table: "record"}) {
		if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS %s AFTER DELETE ON %s BEGIN
			DELETE FROM share WHERE kind = '%s' AND thing = OLD.id; DELETE FROM star WHERE kind = '%[3]s' AND thing = OLD.id; END`,
			Ident(t.Table+"_unshared"), Ident(t.Table), t.Kind)); err != nil {
			return err
		}
	}
	return nil
}
