package engine

import (
	"context"
	"database/sql"
	"maps"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type joined struct{}

func (e *Engine) Atomic(ctx context.Context, v *Viewer, do func(ctx context.Context, tx *sql.Tx) error) error {
	return e.Write(ctx, v, func(w *Work) error {
		w.Join()
		return do(w.Ctx, w.Tx)
	})
}

func (w *Work) Join() { w.Ctx = context.WithValue(w.Ctx, joined{}, w) }

// Reader is the write ctx is part of, or else the database: a write that asked the database for
// another connection would wait on the writes waiting for its own.
func (e *Engine) Reader(ctx context.Context) Queryer {
	if w, ok := ctx.Value(joined{}).(*Work); ok && w.e == e {
		return w.Tx
	}
	return e.db
}

func (w *Work) person(id int64) (*Viewer, error) {
	return w.e.People(context.WithValue(w.Ctx, joined{}, w), id)
}

func (w *Work) within(ctx context.Context, v *Viewer, do func(*Work) error) error {
	was, wasCtx, events, heard, stale := w.V, w.Ctx, len(w.Events), len(w.Heard), maps.Clone(w.stale)
	w.V, w.Ctx = v, ctx
	defer func() { w.V, w.Ctx = was, wasCtx }()
	if err := w.Exec(`SAVEPOINT joined`); err != nil {
		return err
	}
	if err := do(w); err != nil {
		w.Events, w.Heard, w.stale = w.Events[:events], w.Heard[:heard], stale
		return CmpErr(w.Exec(`ROLLBACK TO joined`), CmpErr(w.Exec(`RELEASE joined`), err))
	}
	return w.Exec(`RELEASE joined`)
}

func (e *Engine) Recast(ctx context.Context, v *Viewer, object string, id int64, to string) error {
	return e.Write(ctx, v, func(w *Work) error {
		o, row, err := w.Mine(object, id)
		if err != nil {
			return err
		}
		into, err := w.C.Object(to)
		if err != nil {
			return err
		}
		if into == o || into.Kind != o.Kind || into.base == nil || into.base != o.base {
			return Refusing(400, i18n.T("record.cant_become", "A {object} can't become a {into}.", "object", strings.ToLower(o.Label), "into", strings.ToLower(into.Label)))
		}
		if !w.e.Access.May(w.V, into, "create") {
			return Refusing(403, i18n.T("record.cant_make", "You can't make {plural}.", "plural", strings.ToLower(into.Plural)))
		}
		if err := w.Exec(`UPDATE record SET object_id = ?, updated_at = ?, updated_by = ? WHERE id = ?`, into.ID, w.Now, w.Me(), id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM same_key WHERE record_id = ?`, id); err != nil {
			return err
		}
		if err := w.rekey(into, id); err != nil {
			return err
		}
		w.touch(o, row)
		w.touch(into, row)
		w.Events = append(w.Events, Event{Object: o.Name, ID: id}, Event{Object: into.Name, ID: id})
		return w.Exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'converted', ?, ?, ?)`, id, w.Now, w.Me(), w.Through())
	})
}

func (e *Engine) Repoint(ctx context.Context, v *Viewer, object string, from int64, to string, into int64) error {
	return e.Write(ctx, v, func(w *Work) error {
		o, _, err := w.Mine(object, from)
		if err != nil {
			return err
		}
		other, _, err := w.Mine(to, into)
		if err != nil {
			return err
		}
		if from == into || o.Table != other.Table {
			return Refusing(400, i18n.T("record.other_kind", "A {object}'s records can only be handed to another record of its kind.", "object", strings.ToLower(o.Label)))
		}
		if err := w.repoint(o, into, from, false); err != nil {
			return err
		}
		for _, x := range []struct {
			o  *Object
			id int64
		}{{o, from}, {other, into}} {
			for _, f := range x.o.Fields {
				if f.Rollup != nil {
					w.stale[stale{f, x.id}] = true
				}
			}
		}
		w.Events = append(w.Events, Event{Object: o.Name, ID: from}, Event{Object: other.Name, ID: into}, Event{Object: o.Name})
		return w.Exec(`INSERT INTO field_history (record_id, event, new_value, changed_at, changed_by, through) VALUES (?, 'converted', ?, ?, ?, ?)`,
			from, into, w.Now, w.Me(), w.Through())
	})
}
