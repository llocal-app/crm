package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"llocal.app/kit/link"

	"github.com/llocal-app/crm/base/i18n"
)

// LinkedRecord is a record of a linked app, in that app's own words: shown as text, kept nowhere and never decided from.
type LinkedRecord struct {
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

// Stand is all that is kept here of a linked app's record.
type Stand struct {
	Tone string `json:"tone,omitempty"` // todo, progress or done
	Over bool   `json:"is_over,omitempty"`
}

type Introduction struct {
	Reads []string
	Says  func(row map[string]any, lang string) LinkedRecord
	Notes func(ctx context.Context, v *Viewer, all []LinkedRecord, lang string) error
}

func (e *Engine) Introduces(object string, how Introduction) { e.introductions[object] = how }

type Bond struct {
	Object, App, Kind string
	Count             string
	May               func(ctx context.Context, v *Viewer, record int64) error
	Heard             func(w *Work, h Heard) error
	Said              func(w *Work, record int64, words Prose) error
}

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

// With no viewer it is as the app itself knows them, field access and all.
func (e *Engine) introduced(ctx context.Context, v *Viewer, object string, ids []int64, lang string) ([]LinkedRecord, error) {
	how, told := e.introductions[object]
	if !told || len(ids) == 0 {
		return []LinkedRecord{}, nil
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
	out := make([]LinkedRecord, len(page.Records))
	for i, row := range page.Records {
		out[i] = how.Says(row, lang)
		out[i].ID, out[i].Kind = Num(row["id"]), object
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

func (e *Engine) Introduce(ctx context.Context, v *Viewer, object string, ids []int64, lang string) ([]LinkedRecord, error) {
	if len(ids) > introducedMost {
		return nil, Refusing(400, i18n.T("bond.most", "Ask for {n} records at most at once.", "n", introducedMost))
	}
	return e.introduced(ctx, v, object, ids, lang)
}

const introducedMost = 50

func (e *Engine) Readable(ctx context.Context, v *Viewer, object string, ids []int64) ([]int64, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	among, _ := json.Marshal(ids)
	s := e.Select(c, v, o, false)
	s.restrict(&Query{Every: true})
	s.Where = append(s.Where, "r.id IN (SELECT value FROM json_each("+s.Arg(string(among))+"))")
	query, args := s.SQL("r.id", "")
	return idsIn(ctx, e.Reader(ctx), query, args...)
}

// ReadThere asks as whoever looks. One that is left out they may not read there.
func (e *Engine) ReadThere(ctx context.Context, v *Viewer, app, kind string, ids []int64) (map[int64]LinkedRecord, error) {
	to, out := e.sibling(app), map[int64]LinkedRecord{}
	if to == nil {
		return nil, notLinked()
	}
	if !v.Present() {
		return out, nil
	}
	for most := introducedMost; len(ids) > 0; {
		some := ids[:min(most, len(ids))]
		said, err := e.Siblings.AsThem(ctx, v, app, "read_bound", map[string]any{"object": kind, "ids": some})
		var no *Error
		switch {
		case errors.As(err, &no) && no.Status == AnsweredNo && most > 1:
			// An answer longer than a tool may give is refused whole.
			most /= 2
			continue
		case turnedAway(err):
			return out, nil
		case err != nil:
			return nil, err
		}
		ids = ids[len(some):]
		var read struct{ Records []LinkedRecord }
		if err := json.Unmarshal([]byte(said), &read); err != nil {
			return nil, err
		}
		for _, one := range read.Records {
			out[one.ID] = to.has(one, kind)
		}
	}
	return out, nil
}

// has is a record as the app says it, its address on that app whatever it says.
func (s *Sibling) has(one LinkedRecord, kind string) LinkedRecord {
	if one.Kind = kind; !strings.HasPrefix(one.Address, "/") || strings.HasPrefix(one.Address, "//") {
		one.Address = "/"
	}
	one.Address = strings.TrimSuffix(s.Address, "/") + one.Address
	return one
}

type Bound struct {
	App     Sibling        `json:"app"`
	Kind    string         `json:"kind"`
	Records []LinkedRecord `json:"records"`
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
	one := &Bound{App: *app, Kind: b.Kind, Records: []LinkedRecord{}, May: v.Present() && b.May(ctx, v, record) == nil}
	ids := make([]int64, len(rows))
	for i, x := range rows {
		ids[i] = x.there
	}
	now, err := e.ReadThere(ctx, v, b.App, b.Kind, ids)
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
	slices.SortStableFunc(one.Records, func(a, b LinkedRecord) int {
		return cmp.Or(cmp.Compare(a.Parted, b.Parted), cmp.Compare(a.Since, b.Since))
	})
	return one, nil
}

// sighted is SQL for whether the other app has just said that the viewer may read what a bond is to. A flow is nobody.
func (e *Engine) sighted(v *Viewer, bond string) string {
	if !v.Present() {
		return "0"
	}
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM bond_reader x JOIN bond_asked q ON q.user_id = x.user_id AND q.app = %[1]s.app AND q.until_at > '%[3]s' WHERE x.bond_id = %[1]s.id AND x.user_id = %[2]d)`, bond, v.Self(), e.Stamp())
}

func (s *Select) waits(b *Bond, rec string) string {
	return fmt.Sprintf(`(SELECT nullif(count(*), 0) FROM bond w WHERE w.record_id = %s.id AND w.app = '%s' AND w.kind = '%s' AND w.is_over = 0 AND w.gone_at IS NULL AND %s)`, rec, b.App, b.Kind, s.e.sighted(s.v, "w"))
}

func (e *Engine) Bind(ctx context.Context, v *Viewer, object string, record int64, app, kind string, there int64) (*LinkedRecord, error) {
	to := e.sibling(app)
	if to == nil {
		return nil, notLinked()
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
	is.Record = to.has(is.Record, kind)
	return &is.Record, nil
}

type Taken struct {
	Record LinkedRecord `json:"record"`
	Stand  Stand        `json:"stand"`
}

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
	if err := w.Exec(`INSERT INTO bond (object, record_id, app, kind, ref, tone, is_over, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET tone = excluded.tone, is_over = excluded.is_over, gone_at = NULL`, b.Object, record, b.App, b.Kind, there, stand.Tone, stand.Over, w.Now, w.Me()); err != nil {
		return err
	}
	// Parted and bound again before the other app was told of it, it is told of neither.
	if err := w.Exec(`DELETE FROM bond_news WHERE did = 'gone' AND about = ? AND app = ? AND kind = ? AND ref = ?`, record, b.App, b.Kind, there); err != nil {
		return err
	}
	// Whoever binds the two reads both, or one of the apps had refused.
	if err := w.Exec(`INSERT INTO bond_reader (bond_id, user_id) SELECT id, ? FROM bond WHERE `+this+` ON CONFLICT DO NOTHING`, w.V.Self(), record, b.App, b.Kind, there); err != nil || len(already) > 0 {
		return err
	}
	w.Events = append(w.Events, Event{b.Object, record}, Event{Object: "bond"})
	return w.heard(b, Heard{Record: record, Did: "bound", Now: stand})
}

func (w *Work) heard(b *Bond, h Heard) error {
	if b.Heard == nil {
		return nil
	}
	return b.Heard(w, h)
}

// That what a bond is to moved on is for those who read it there: its event is "bond 5 boat" and the boat's id.
func (e *Engine) seesBond(ctx context.Context, v *Viewer, of string, record int64) bool {
	bond, object, _ := strings.Cut(of, " ")
	return v != nil && e.Exists(ctx, e.db, `SELECT 1 FROM bond_reader WHERE bond_id = CAST(? AS INTEGER) AND user_id = ?`, bond, v.ID) == nil && e.Sees(ctx, v, Event{object, record})
}

// Whoever can't read the other is told of no bond. With no record there, it clears away what is lost.
func (e *Engine) Part(ctx context.Context, v *Viewer, object string, record int64, app, kind string, there int64) error {
	b, err := e.bond(object, app, kind)
	if err == nil {
		err = b.May(ctx, v, record)
	}
	if err != nil {
		return err
	}
	if there == 0 {
		return e.Write(ctx, v, func(w *Work) error {
			w.Events = append(w.Events, Event{object, record})
			return w.Exec(`DELETE FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND gone_at IS NOT NULL AND id IN (SELECT bond_id FROM bond_reader WHERE user_id = ?)`, record, app, kind, v.Self())
		})
	}
	now, err := e.ReadThere(ctx, v, app, kind, []int64{there})
	if err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		is, err := w.IDs(`SELECT id FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND ref = ?`, record, app, kind, there)
		if err != nil {
			return err
		} else if _, reads := now[there]; !reads || len(is) == 0 {
			return Refusing(404, i18n.T("bond.none", "Nothing like that is linked here."))
		}
		w.Events = append(w.Events, Event{object, record}, Event{Object: "bond"})
		return w.Exec(`DELETE FROM bond WHERE id = ?`, is[0])
	})
}

const sightFor = 5 * time.Minute

func (e *Engine) Sight(ctx context.Context, v *Viewer) (changed bool, err error) {
	if !v.Present() {
		return false, nil
	}
	for _, app := range e.LinkedApps() {
		var due bool
		if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bond WHERE app = ?1 AND gone_at IS NULL AND is_over = 0) AND NOT EXISTS (SELECT 1 FROM bond_asked WHERE app = ?1 AND user_id = ?2 AND until_at > ?3)`,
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

func (w *Work) reading(b *Bond, reads []int64) (changed bool, err error) {
	ids, _ := json.Marshal(append([]int64{}, reads...))
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT ?1 <> '[]' AND NOT EXISTS (SELECT 1 FROM bond_asked WHERE user_id = ?2 AND app = ?3 AND until_at > ?4)`, string(ids), w.V.ID, b.App, w.Now).Scan(&changed); err != nil {
		return false, err
	}
	for _, do := range []string{
		`DELETE FROM bond_reader WHERE user_id = ?1 AND bond_id IN (SELECT id FROM bond WHERE gone_at IS NULL AND is_over = 0 AND app = ?2 AND kind = ?3 AND ref NOT IN (SELECT value FROM json_each(?4)))`,
		`INSERT INTO bond_reader (user_id, bond_id) SELECT ?1, id FROM bond WHERE gone_at IS NULL AND is_over = 0 AND app = ?2 AND kind = ?3 AND ref IN (SELECT value FROM json_each(?4)) ON CONFLICT DO NOTHING`,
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

func (e *Engine) boundThere(ctx context.Context, v *Viewer, b *Bond) (reads []int64, err error) {
	ids, err := idsIn(ctx, e.db, `SELECT DISTINCT ref FROM bond WHERE app = ? AND kind = ? AND gone_at IS NULL AND is_over = 0`, b.App, b.Kind)
	if err != nil {
		return nil, err
	}
	for some := range slices.Chunk(ids, 3000) {
		said, err := e.Siblings.AsThem(ctx, v, b.App, "read_bound", map[string]any{"object": b.Kind, "ids": some, "only_ids": true})
		if turnedAway(err) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		var read struct{ IDs []int64 }
		if err := json.Unmarshal([]byte(said), &read); err != nil {
			return nil, err
		}
		reads = append(reads, read.IDs...)
	}
	return reads, nil
}

func (e *Engine) MayPass(ctx context.Context, v *Viewer, records ...int64) error {
	for _, record := range records {
		var object string
		if err := e.db.QueryRowContext(ctx, `SELECT object FROM bond WHERE record_id = ? AND gone_at IS NULL LIMIT 1`, record).Scan(&object); err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return err
		}
		all, err := e.BoundTo(ctx, v, object, record)
		if err != nil {
			return err
		}
		for _, is := range all {
			if slices.ContainsFunc(is.Records, func(x LinkedRecord) bool { return x.Parted == "" }) {
				return nil
			}
		}
	}
	return Refusing(http.StatusConflict, i18n.T("bond.none_to_tell", "Nothing you can open in a linked app is linked to this, so nobody there would read it."))
}

// MayPass is asked first, before the write: it calls out.
func (w *Work) PassOn(words Prose, records ...int64) error {
	said, err := Abroad(w.Ctx, w.Tx, words)
	if err != nil {
		return err
	}
	if sent, _ := json.Marshal(said); len(sent) > link.Longest-4<<10 {
		return RefusingOn("body", i18n.T("bond.too_long", "That is too long to be said in a linked app too. Shorten it, or say it here alone."))
	}
	return w.tellLater([]any{newsSaid, said, w.V.Name, nil}, `b.gone_at IS NULL AND b.record_id IN (`+Ints(records)+`)`)
}
