package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// There is a record of a linked app as that app tells of it to whoever looks. Its words are another app's: shown as text,
// kept nowhere and never decided from.
type There struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Key     string `json:"key,omitempty"`
	Title   string `json:"title"`
	Status  string `json:"status,omitempty"`
	Address string `json:"address"`
	Whose   string `json:"whose,omitempty"`
	Since   string `json:"since,omitempty"`
	Worth   int64  `json:"worth,omitempty"`
	Note    string `json:"note,omitempty"`
	Parted  string `json:"parted_at,omitempty"`
	Sample  bool   `json:"is_sample,omitempty"`
	Stand
}

// Stand is how a record of a linked app stands, whatever its status is called there. It is all that is kept of one here.
type Stand struct {
	Tone string `json:"tone,omitempty"` // todo, progress or done
	Over bool   `json:"is_over,omitempty"`
}

// Introduction is how an object's records are told of to a linked app: the fields it reads, what it says from them, and a
// note on some.
type Introduction struct {
	Reads []string
	Says  func(row map[string]any, lang string) There
	Notes func(ctx context.Context, v *Viewer, all []There, lang string) error
}

func (e *Engine) Introduces(object string, how Introduction) { e.introductions[object] = how }

// Bond has the records of Object bound to those a linked app, App, calls Kind. Each app keeps its own half: which is bound
// to which, and how the other's last stood.
type Bond struct {
	Object, App, Kind string
	// Count is a field of Object said with define.Bound: how many bound to a record are not over, of those its reader may read.
	Count string
	// May is who binds and parts them. Left out, it is whoever may change the record.
	May func(ctx context.Context, v *Viewer, record int64) error
	// Heard follows from what is told of one, in the write that takes it in.
	Heard func(w *Work, h Heard) error
	// Said puts what is said there on the record here. Left out, it is a note.
	Said func(w *Work, record int64, words Prose) error
}

// Heard is what came of a bond: Did is bound, changed, gone, or a word of the app that tells it.
type Heard struct {
	Record   int64
	Did      string
	Was, Now Stand
}

func (e *Engine) Bonds(b Bond) {
	if b.May == nil {
		b.May = e.mayChange(b.Object)
	}
	e.bonds = append(e.bonds, &b)
	e.After(b.Object, func(w *Work, ch *Change) error {
		if ch.New || !slices.ContainsFunc(e.introductions[b.Object].Reads, func(path string) bool { first, _, _ := strings.Cut(path, "."); return ch.Changed(first) }) {
			return nil
		}
		return w.Relay("changed", ch.ID)
	})
}

func (e *Engine) mayChange(object string) func(context.Context, *Viewer, int64) error {
	return func(ctx context.Context, v *Viewer, record int64) error {
		if e.MayChange(ctx, v, object, record) {
			return nil
		}
		return Refusing(403, i18n.T("record.cant_change", "You can't change this {object}.", "object", strings.ToLower(e.Catalog().ByName[object].Label)))
	}
}

func (e *Engine) bond(object, app, kind string) (*Bond, error) {
	i := slices.IndexFunc(e.bonds, func(b *Bond) bool { return b.Object == object && b.App == app && b.Kind == kind })
	if i < 0 {
		return nil, notLinked()
	}
	return e.bonds[i], nil
}

// introduced are records as a linked app is told of them: those v may read, or as this app itself knows them.
func (e *Engine) introduced(ctx context.Context, v *Viewer, object string, ids []int64, lang string) ([]There, error) {
	how, told := e.introductions[object]
	if !told || len(ids) == 0 {
		return []There{}, nil
	}
	among := make([]any, len(ids))
	for i, id := range ids {
		among[i] = id
	}
	reads, c := []string{"id"}, e.Catalog()
	for _, path := range how.Reads {
		if v == nil || e.showsPath(v, c.ByName[object], path) {
			reads = append(reads, path)
		}
	}
	page, err := e.List(ctx, v, Query{Object: object, Fields: reads, Filters: []Filter{{"id", "in", among}}, Sort: []string{"id"}, Limit: len(ids), Every: true, Free: v == nil})
	if err != nil {
		return nil, err
	}
	out := make([]There, len(page.Records))
	for i, row := range page.Records {
		out[i] = how.Says(row, lang)
		out[i].ID, out[i].Kind, out[i].Title = Num(row["id"]), object, Cut(out[i].Title, 255)
		out[i].Address = cmp.Or(out[i].Address, fmt.Sprint("/o/", object, "/", out[i].ID))
	}
	if how.Notes != nil {
		err = how.Notes(ctx, v, out, lang)
	}
	return out, err
}

func (e *Engine) showsPath(v *Viewer, o *Object, path string) bool {
	for _, name := range strings.Split(path, ".") {
		f := o.Field(name)
		if f == nil || e.Access.Field(v, f) == "hidden" {
			return false
		}
		o = f.Target
	}
	return true
}

// Introduce answers a linked app, for a person, with those of some records they may read.
func (e *Engine) Introduce(ctx context.Context, v *Viewer, object string, ids []int64, lang string) ([]There, error) {
	if len(ids) > introducedMost {
		return nil, Refusing(400, i18n.T("bond.most", "Ask for {n} records at most at once.", "n", introducedMost))
	}
	return e.introduced(ctx, v, object, ids, lang)
}

const introducedMost = 50

// BoundFrom are the records of an object bound to an app's that a person may read, by their ids, and where the next begin.
func (e *Engine) BoundFrom(ctx context.Context, v *Viewer, object, app string, after int64) ([]int64, int64, error) {
	const most = 3000
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, 0, err
	}
	s := e.Select(c, v, o, false)
	s.restrict(&Query{Every: true})
	s.Where = append(s.Where, fmt.Sprintf("r.id > %d", after), "r.id IN (SELECT record_id FROM bond WHERE gone_at IS NULL AND app = "+s.Arg(app)+")")
	query, args := s.SQL("r.id", fmt.Sprintf(" ORDER BY r.id LIMIT %d", most))
	ids, err := idsIn(ctx, e.Reader(ctx), query, args...)
	if len(ids) < most {
		return append([]int64{}, ids...), 0, err
	}
	return ids, ids[most-1], err
}

// readThere asks a linked app, as whoever looks, for some of its records. One left out they may not read there.
func (e *Engine) readThere(ctx context.Context, v *Viewer, app *Sibling, kind string, ids []int64) (map[int64]There, error) {
	out := map[int64]There{}
	if !v.Present() {
		return out, nil
	}
	for some := range slices.Chunk(ids, introducedMost) {
		said, err := e.Siblings.AsThem(ctx, v, app.Slug, "read_bound", map[string]any{"object": kind, "ids": some})
		if turnedAway(err) {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		var read struct{ Records []There }
		if err := json.Unmarshal([]byte(said), &read); err != nil {
			return nil, err
		}
		for _, one := range read.Records {
			out[one.ID] = app.has(one, kind)
		}
	}
	return out, nil
}

// has is a record as the app says it, its address on that app whatever it says.
func (s *Sibling) has(one There, kind string) There {
	if one.Kind = kind; !strings.HasPrefix(one.Address, "/") || strings.HasPrefix(one.Address, "//") {
		one.Address = "/"
	}
	one.Address = strings.TrimSuffix(s.Address, "/") + one.Address
	return one
}

// Bound is what of a linked app's is bound to a record, as its reader may read it there.
type Bound struct {
	App     Sibling `json:"app"`
	Kind    string  `json:"kind"`
	Records []There `json:"records"`
	// Hidden: something is bound that this reader may not read there. Nothing more is said of it, how many least of all.
	Hidden bool `json:"is_hidden,omitempty"`
	// Lost: something this reader was last said to read there was bound, and is no more.
	Lost   bool `json:"is_lost,omitempty"`
	Silent bool `json:"is_silent,omitempty"`
	May    bool `json:"may_bind,omitempty"`
}

type bondRow struct {
	there  int64
	parted string
	knew   bool
}

func (e *Engine) bondsOf(ctx context.Context, v *Viewer, b *Bond, record int64) (out []bondRow, err error) {
	return out, Each(ctx, e.Reader(ctx), `SELECT b.ref, coalesce(b.gone_at, ''), EXISTS (SELECT 1 FROM bond_reader WHERE bond_id = b.id AND user_id = ?) FROM bond b WHERE b.record_id = ? AND b.app = ? AND b.kind = ? ORDER BY b.id`,
		[]any{v.Self(), record, b.App, b.Kind}, func(rows *sql.Rows) error {
			var x bondRow
			err := rows.Scan(&x.there, &x.parted, &x.knew)
			out = append(out, x)
			return err
		})
}

func (e *Engine) BoundTo(ctx context.Context, v *Viewer, object string, record int64) ([]Bound, error) {
	if _, err := e.Get(ctx, v, object, record, []string{"id"}); err != nil {
		return nil, err
	}
	out := []Bound{}
	for _, b := range e.bonds {
		app := e.sibling(b.App)
		if b.Object != object || app == nil {
			continue
		}
		one, err := e.boundTo(ctx, v, b, app, record)
		if err != nil {
			return nil, err
		}
		out = append(out, *one)
	}
	return out, nil
}

func (e *Engine) boundTo(ctx context.Context, v *Viewer, b *Bond, app *Sibling, record int64) (*Bound, error) {
	rows, err := e.bondsOf(ctx, v, b, record)
	if err != nil {
		return nil, err
	}
	one := &Bound{App: *app, Kind: b.Kind, Records: []There{}, May: v.Present() && b.May(ctx, v, record) == nil}
	ids := make([]int64, len(rows))
	for i, x := range rows {
		ids[i] = x.there
	}
	now, err := e.readThere(ctx, v, app, b.Kind, ids)
	one.Silent = err != nil
	for _, x := range rows {
		is, reads := now[x.there]
		switch is.Parted = x.parted; {
		case reads:
			one.Records = append(one.Records, is)
		case err == nil && x.parted == "":
			one.Hidden = true
		case err == nil && x.knew:
			one.Lost = true
		}
	}
	slices.SortStableFunc(one.Records, func(a, b There) int { return cmp.Or(cmp.Compare(a.Parted, b.Parted), cmp.Compare(a.Since, b.Since)) })
	return one, nil
}

// sighted is SQL for whether the other app has just said that the viewer may read what a bond is to. A flow is nobody.
func (e *Engine) sighted(v *Viewer, bond string) string {
	if !v.Present() {
		return "0"
	}
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM bond_reader x JOIN bond_asked q ON q.user_id = x.user_id AND q.app = %[1]s.app AND q.until_at > '%[3]s' WHERE x.bond_id = %[1]s.id AND x.user_id = %[2]d)`, bond, v.Self(), e.Stamp())
}

// waits counts, for whoever reads, the records of a linked app bound to one of ours that are not over there.
func (s *Select) waits(b *Bond, rec string) string {
	return fmt.Sprintf(`(SELECT nullif(count(*), 0) FROM bond w WHERE w.record_id = %s.id AND w.app = '%s' AND w.kind = '%s' AND w.is_over = 0 AND w.gone_at IS NULL AND %s)`, rec, b.App, b.Kind, s.e.sighted(s.v, "w"))
}

// Bind binds a record to one of a linked app's, in both, as the person: each app holds them to its own rules.
func (e *Engine) Bind(ctx context.Context, v *Viewer, object string, record int64, app, kind string, there int64) (*There, error) {
	if err := e.LinkedTo(app); err != nil {
		return nil, err
	}
	b, mine, err := e.binds(ctx, v, app, object, record, kind)
	if err != nil {
		return nil, err
	}
	said, err := e.Siblings.AsThem(ctx, v, app, "bind_record", map[string]any{"object": kind, "id": there, "kind": object, "from": record, "stand": mine})
	if err != nil {
		return nil, err
	}
	var is Taken
	if err := json.Unmarshal([]byte(said), &is); err != nil {
		return nil, err
	}
	if err := e.Write(ctx, v, func(w *Work) error { return w.bind(b, record, there, is.Stand) }); err != nil {
		return nil, err
	}
	is.Record = e.sibling(app).has(is.Record, kind)
	return &is.Record, nil
}

// Taken is what an app that takes a bond says: the record for the person, and how it stands for the app.
type Taken struct {
	Record There `json:"record"`
	Stand  Stand `json:"stand"`
}

// TakeBond is the other half: a linked app binds one of its records to one of ours, as the person it serves.
func (e *Engine) TakeBond(ctx context.Context, v *Viewer, app, object string, record int64, kind string, there int64, stand Stand, lang string) (*Taken, error) {
	b, mine, err := e.binds(ctx, v, app, object, record, kind)
	if err != nil {
		return nil, err
	}
	if err := e.Write(ctx, v, func(w *Work) error { return w.bind(b, record, there, stand) }); err != nil {
		return nil, err
	}
	shown, err := e.introduced(ctx, v, object, []int64{record}, lang)
	if err != nil || len(shown) == 0 {
		return nil, CmpErr(err, notLinked())
	}
	return &Taken{shown[0], mine}, nil
}

// binds is whether someone may bind a record, and how it stands.
func (e *Engine) binds(ctx context.Context, v *Viewer, app, object string, record int64, kind string) (*Bond, Stand, error) {
	b, err := e.bond(object, app, kind)
	if err == nil {
		err = b.May(ctx, v, record)
	}
	if err != nil {
		return nil, Stand{}, err
	}
	mine, err := e.introduced(ctx, nil, object, []int64{record}, e.Catalog().Company.Language)
	if err != nil || len(mine) == 0 {
		return nil, Stand{}, CmpErr(err, notLinked())
	}
	return b, mine[0].Stand, nil
}

func (w *Work) bind(b *Bond, record, there int64, stand Stand) error {
	const this = `record_id = ? AND app = ? AND kind = ? AND ref = ?`
	already, err := w.IDs(`SELECT id FROM bond WHERE gone_at IS NULL AND `+this, record, b.App, b.Kind, there)
	if err != nil {
		return err
	}
	if err := w.Exec(`INSERT INTO bond (record_id, app, kind, ref, tone, is_over, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET tone = excluded.tone, is_over = excluded.is_over, gone_at = NULL`, record, b.App, b.Kind, there, stand.Tone, stand.Over, w.Now, w.Me()); err != nil {
		return err
	}
	// Whoever binds the two reads both, or one of the apps had refused.
	if err := w.Exec(`INSERT INTO bond_reader (bond_id, user_id) SELECT id, ? FROM bond WHERE `+this+` ON CONFLICT DO NOTHING`, w.V.Self(), record, b.App, b.Kind, there); err != nil || len(already) > 0 {
		return err
	}
	return w.heard(b, Heard{Record: record, Did: "bound", Now: stand})
}

func (w *Work) heard(b *Bond, h Heard) error {
	w.Events = append(w.Events, Event{b.Object, h.Record}, Event{Object: "bond"})
	if b.Heard == nil {
		return nil
	}
	return b.Heard(w, h)
}

// Part unbinds the two, here at once and there as soon as it is told. Whoever can't read the other is told of no bond.
// With no record there, it clears away what is lost.
func (e *Engine) Part(ctx context.Context, v *Viewer, object string, record int64, app, kind string, there int64) error {
	b, err := e.bond(object, app, kind)
	if err = CmpErr(err, e.LinkedTo(app)); err == nil {
		err = b.May(ctx, v, record)
	}
	if err != nil {
		return err
	}
	is, err := e.boundTo(ctx, v, b, e.sibling(app), record)
	if err != nil {
		return err
	}
	if there == 0 && is.Lost {
		return e.Write(ctx, v, func(w *Work) error {
			w.Events = append(w.Events, Event{object, record})
			return w.Exec(`DELETE FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND gone_at IS NOT NULL AND id IN (SELECT bond_id FROM bond_reader WHERE user_id = ?)`, record, app, kind, v.Self())
		})
	} else if !slices.ContainsFunc(is.Records, func(x There) bool { return x.ID == there }) {
		return Refusing(404, i18n.T("bond.none", "Nothing like that is linked here."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.relay("gone", `b.record_id = ? AND b.app = ? AND b.kind = ? AND b.ref = ? AND b.gone_at IS NULL`, record, app, kind, there); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{object, record}, Event{Object: "bond"})
		return w.Exec(`DELETE FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND ref = ?`, record, app, kind, there)
	})
}

// sightFor is how long a linked app's word on who may read what stands.
const sightFor = 5 * time.Minute

// Sight asks each linked app, as whoever looks, which of its records bound to ours they may read, for what counts them.
// It says whether that changed.
func (e *Engine) Sight(ctx context.Context, v *Viewer) (changed bool, err error) {
	if !v.Present() {
		return false, nil
	}
	for _, app := range e.LinkedApps() {
		var due bool
		if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bond WHERE app = ?1 AND gone_at IS NULL) AND NOT EXISTS (SELECT 1 FROM bond_asked WHERE app = ?1 AND user_id = ?2 AND until_at > ?3)`,
			app.Slug, v.ID, e.Now().Add(sightFor-time.Minute).UTC().Format(Stamp)).Scan(&due); err != nil {
			return changed, err
		}
		if !due {
			continue
		}
		reads := map[*Bond][]int64{}
		for _, b := range e.bonds {
			if b.App == app.Slug {
				if reads[b], err = e.boundThere(ctx, v, b); err != nil {
					return changed, err
				}
			}
		}
		if err := e.Write(ctx, v, func(w *Work) error {
			for b, ids := range reads {
				more, err := w.reading(b, ids)
				if err != nil {
					return err
				}
				changed = changed || more
			}
			return w.Exec(`INSERT INTO bond_asked (user_id, app, until_at) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET until_at = excluded.until_at`, v.ID, app.Slug, e.Now().Add(sightFor).UTC().Format(Stamp))
		}); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// reading keeps which of a linked app's records the viewer was just said to read, and whether that is news to what counts them.
func (w *Work) reading(b *Bond, reads []int64) (changed bool, err error) {
	ids, _ := json.Marshal(append([]int64{}, reads...))
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT ?1 <> '[]' AND NOT EXISTS (SELECT 1 FROM bond_asked WHERE user_id = ?2 AND app = ?3 AND until_at > ?4)`, string(ids), w.V.ID, b.App, w.Now).Scan(&changed); err != nil {
		return false, err
	}
	for _, do := range []string{
		`DELETE FROM bond_reader WHERE user_id = ?1 AND bond_id IN (SELECT id FROM bond WHERE gone_at IS NULL AND app = ?2 AND kind = ?3 AND ref NOT IN (SELECT value FROM json_each(?4)))`,
		`INSERT INTO bond_reader (user_id, bond_id) SELECT ?1, id FROM bond WHERE gone_at IS NULL AND app = ?2 AND kind = ?3 AND ref IN (SELECT value FROM json_each(?4)) ON CONFLICT DO NOTHING`,
	} {
		res, err := w.Tx.ExecContext(w.Ctx, do, w.V.ID, b.App, b.Kind, string(ids))
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		changed = changed || n > 0
	}
	return changed, nil
}

func (e *Engine) boundThere(ctx context.Context, v *Viewer, b *Bond) (ids []int64, err error) {
	for next := int64(0); ; {
		said, err := e.Siblings.AsThem(ctx, v, b.App, "read_bound", map[string]any{"object": b.Kind, "after": next})
		if turnedAway(err) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		var read struct {
			IDs  []int64
			Next int64
		}
		if err := json.Unmarshal([]byte(said), &read); err != nil {
			return nil, err
		}
		if ids, next = append(ids, read.IDs...), read.Next; next == 0 {
			return ids, nil
		}
	}
}

// MayPass refuses whoever would have something said in a linked app on what they see nothing of there.
func (e *Engine) MayPass(ctx context.Context, v *Viewer, records ...int64) error {
	for _, record := range records {
		var object string
		if err := e.db.QueryRowContext(ctx, `SELECT o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ? AND r.id IN (SELECT record_id FROM bond WHERE gone_at IS NULL)`, record).Scan(&object); err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return err
		}
		all, err := e.BoundTo(ctx, v, object, record)
		if err != nil {
			return err
		}
		for _, is := range all {
			if slices.ContainsFunc(is.Records, func(x There) bool { return x.Parted == "" }) {
				return nil
			}
		}
	}
	return Refusing(http.StatusConflict, i18n.T("bond.none_to_tell", "Nothing you can open in a linked app is linked to this, so nobody there would read it."))
}

// PassOn has what was written on some records said on those bound to them too. MayPass asks first whether its writer may.
func (w *Work) PassOn(words Prose, records ...int64) error {
	said, err := Abroad(w.Ctx, w.Tx, words)
	if err != nil {
		return err
	}
	return w.news([]any{newsSaid, said, w.V.Name, nil}, `b.gone_at IS NULL AND b.record_id IN (`+Ints(records)+`)`)
}
