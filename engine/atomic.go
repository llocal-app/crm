package engine

import (
	"context"
	"database/sql"
	"maps"
	"strings"
)

// joined is the key under which a context carries the transaction Atomic opened.
type joined struct{}

// Atomic runs several writes as one. Every Create, Update, Delete, Merge, Recast and Repoint
// given the context do is handed joins one transaction on the one writer, which commits when
// do returns nil and is undone when it fails; a write refused inside it is undone by itself
// and leaves the rest standing. tx is that transaction, for tables that hold no record. A
// read of records inside do sees the file as it was before it began.
func (e *Engine) Atomic(ctx context.Context, v *Viewer, do func(ctx context.Context, tx *sql.Tx) error) error {
	return e.write(ctx, v, func(w *work) error {
		w.ctx = context.WithValue(w.ctx, joined{}, w)
		return do(w.ctx, w.tx)
	})
}

// within is a write inside the transaction Atomic opened: as v, with ctx (and whatever it
// carries for the object's own steps), behind a savepoint, so a refusal undoes only itself.
func (w *work) within(ctx context.Context, v *Viewer, do func(*work) error) error {
	was, wasCtx, events, heard, stale := w.v, w.ctx, len(w.events), len(w.heard), maps.Clone(w.stale)
	w.v, w.ctx = v, ctx
	defer func() { w.v, w.ctx = was, wasCtx }()
	if err := w.exec(`SAVEPOINT joined`); err != nil {
		return err
	}
	if err := do(w); err != nil {
		w.events, w.heard, w.stale = w.events[:events], w.heard[:heard], stale
		return cmpErr(w.exec(`ROLLBACK TO joined`), cmpErr(w.exec(`RELEASE joined`), err))
	}
	return w.exec(`RELEASE joined`)
}

// Recast makes a record one of another object that shares its table: a lead becomes a
// contact. It is the same row, so nothing that points at it moves; its history says it was
// converted. It takes the right to change the record and to make records of the other object.
func (e *Engine) Recast(ctx context.Context, v *Viewer, object string, id int64, to string) error {
	return e.write(ctx, v, func(w *work) error {
		o, row, err := w.mine(object, id)
		if err != nil {
			return err
		}
		into, err := w.c.Object(to)
		if err != nil {
			return err
		}
		if into == o || into.Kind != o.Kind || into.base == nil || into.base != o.base {
			return refuse(400, "A %s can't become a %s.", strings.ToLower(o.Label), strings.ToLower(into.Label))
		}
		if !w.e.Access.May(w.v, into, "create") {
			return refuse(403, "You can't make %s.", strings.ToLower(into.Plural))
		}
		if err := w.exec(`UPDATE record SET object_id = ?, updated_at = ?, updated_by = ? WHERE id = ?`, into.ID, w.now, w.me(), id); err != nil {
			return err
		}
		// What the rules kept of it as the one object, they keep again as the other.
		if err := w.exec(`DELETE FROM same_key WHERE record_id = ?`, id); err != nil {
			return err
		}
		if err := w.rekey(into, id); err != nil {
			return err
		}
		w.touch(o, row)
		w.touch(into, row)
		w.events = append(w.events, Event{o.Name, id}, Event{into.Name, id})
		return w.exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'converted', ?, ?, ?)`, id, w.now, w.me(), w.through())
	})
}

// Repoint hands what points at one record to another of its table, and both stay: a lead
// converted into a contact who is already here gives that contact its threads, tasks and
// memberships. The first keeps its own history and the ids other systems know it by, and its
// history says what it was converted into. It takes the right to change both.
func (e *Engine) Repoint(ctx context.Context, v *Viewer, object string, from int64, to string, into int64) error {
	return e.write(ctx, v, func(w *work) error {
		o, _, err := w.mine(object, from)
		if err != nil {
			return err
		}
		other, _, err := w.mine(to, into)
		if err != nil {
			return err
		}
		if from == into || o.Table != other.Table {
			return refuse(400, "A %s's records can only be handed to another record of its kind.", strings.ToLower(o.Label))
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
		w.events = append(w.events, Event{o.Name, from}, Event{other.Name, into}, Event{Object: o.Name})
		return w.exec(`INSERT INTO field_history (record_id, event, new_value, changed_at, changed_by, through) VALUES (?, 'converted', ?, ?, ?, ?)`,
			from, into, w.now, w.me(), w.through())
	})
}
