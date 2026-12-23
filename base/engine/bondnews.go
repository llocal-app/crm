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

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/rich"
)

// News is what one app tells the other of a bond, by the names of the one that hears it: its Object and ID, bound to From, a Kind.
type News struct {
	Object string `json:"object"`
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	From   int64  `json:"from"`
	Did    string `json:"did"`
	Stand  Stand  `json:"stand"`
	Now    int64  `json:"now,omitempty"`
	Words  string `json:"words,omitempty"`
	By     string `json:"by,omitempty"`
}

const (
	newsGone   = "gone"
	newsBecame = "became"
	newsSaid   = "said"
)

func (w *Work) Relay(did string, records ...int64) error {
	return w.relay(did, `b.record_id IN (`+Ints(records)+`)`)
}

func (w *Work) relay(did, where string, args ...any) error {
	return w.tellLater([]any{did, "", "", nil}, where, args...)
}

// becoming goes before the bonds are moved.
func (w *Work) becoming(to int64, where string, args ...any) error {
	return w.tellLater([]any{newsBecame, "", "", to}, `b.gone_at IS NULL AND `+where, args...)
}

func (w *Work) Rebind(from, to int64) error {
	if err := w.becoming(to, `b.record_id = ?`, from); err != nil {
		return err
	}
	return w.Exec(`UPDATE OR REPLACE bond SET record_id = ? WHERE record_id = ? AND gone_at IS NULL`, to, from)
}

func (w *Work) tellLater(what []any, where string, args ...any) error {
	if len(w.e.bonds) == 0 || w.Hushed() {
		return nil
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO bond_news (did, words, by_name, became, cause, created_at, app, object, about, kind, ref)
		SELECT ?, ?, ?, ?, ?, ?, b.app, b.object, b.record_id, b.kind, b.ref FROM bond b JOIN record r ON r.id = b.record_id WHERE `+where+`
		ON CONFLICT (app, about, kind, ref) WHERE did = 'changed' DO UPDATE SET cause = coalesce(nullif(excluded.cause, ''), cause)`,
		append(append(what, kit.Cause(w.Ctx), w.Now), args...)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	for _, app := range w.e.boundApps() {
		if err := w.e.Queue(w.Ctx, w.Tx, "bond_news", app, w.e.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) boundApps() (apps []string) {
	for _, b := range e.bonds {
		if !slices.Contains(apps, b.App) {
			apps = append(apps, b.App)
		}
	}
	return apps
}

func (e *Engine) bonding() {
	e.Handle("bond_news", e.tellLinked)
	e.Repeat("bond_trim", func(ctx context.Context, j *Job) error {
		j.Next = e.Tonight()
		return e.Write(ctx, nil, func(w *Work) error {
			old := e.Now().AddDate(0, 0, -30).UTC().Format(Stamp)
			if err := CmpErr(w.Exec(`DELETE FROM bond WHERE gone_at < ?`, old), w.Exec(`DELETE FROM bond_news WHERE created_at < ?`, old)); err != nil {
				return err
			}
			return w.Exec(`DELETE FROM bond_reader WHERE bond_id IN (SELECT id FROM bond WHERE is_over = 1 AND gone_at IS NULL)`)
		})
	}, e.Tonight)
}

func (e *Engine) tellLinked(ctx context.Context, j *Job) error {
	for until := time.Now().Add(Slice); time.Now().Before(until); {
		var id int64
		var cause string
		n := News{}
		err := e.db.QueryRowContext(ctx, `SELECT id, kind, ref, object, about, did, words, by_name, coalesce(became, 0), cause FROM bond_news WHERE app = ? ORDER BY id LIMIT 1`, j.About).
			Scan(&id, &n.Object, &n.ID, &n.Kind, &n.From, &n.Did, &n.Words, &n.By, &n.Now, &cause)
		if err == sql.ErrNoRows {
			j.Done = true
			return nil
		} else if err != nil {
			return err
		}
		// What it refuses each time is dropped, so that the rest is told.
		err = e.tell(kit.WithCause(ctx, cause), j.About, n)
		var no *Error
		refused := errors.As(err, &no) && (no.Status == http.StatusLoopDetected || no.Status == http.StatusBadRequest || no.Status == AnsweredNo && j.Progress["tries"] >= 3)
		if err != nil && !refused {
			j.Progress["tries"]++
			j.Next = e.Now().Add(min(time.Minute<<min(j.Progress["tries"], 6), time.Hour))
			return nil
		}
		j.Progress["tries"] = 0
		if _, err := e.db.ExecContext(ctx, `DELETE FROM bond_news WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) tell(ctx context.Context, app string, n News) error {
	of := cmp.Or(n.Now, n.From)
	if n.Did != newsGone {
		stands, err := e.introduced(ctx, nil, n.Kind, []int64{of}, e.Catalog().Company.Language)
		if err != nil || len(stands) == 0 {
			return err
		}
		n.Stand = stands[0].Stand
	}
	said, err := e.Siblings.AsUs(ctx, app, "hear_bound", n)
	if err != nil {
		return err
	}
	var heard struct {
		Known bool `json:"is_bound"`
	}
	if err := json.Unmarshal([]byte(said), &heard); err != nil || heard.Known || n.Did == newsGone {
		return err
	}
	return e.Write(ctx, nil, func(w *Work) error {
		w.Events = append(w.Events, Event{n.Kind, of}, Event{Object: "bond"})
		return w.Exec(`UPDATE bond SET gone_at = ? WHERE record_id = ? AND app = ? AND kind = ? AND ref = ? AND gone_at IS NULL`, w.Now, of, app, n.Object, n.ID)
	})
}

func (e *Engine) HearBond(ctx context.Context, v *Viewer, app string, n News) (known bool, err error) {
	b, err := e.bond(n.Object, app, n.Kind)
	if err != nil {
		return false, nil
	}
	return known, e.Write(ctx, v, func(w *Work) error {
		var id int64
		var gone, binned bool
		h := Heard{Record: n.ID, Did: n.Did}
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT b.id, b.tone, b.is_over, b.gone_at IS NOT NULL, r.deleted_at IS NOT NULL FROM bond b JOIN record r ON r.id = b.record_id WHERE b.record_id = ? AND b.app = ? AND b.kind = ? AND b.ref = ?`, n.ID, app, n.Kind, n.From).
			Scan(&id, &h.Was.Tone, &h.Was.Over, &gone, &binned)
		if known = err == nil; err != nil {
			return Ignore(err, sql.ErrNoRows)
		}
		if h.Now = h.Was; n.Did == newsGone {
			err = w.Exec(`UPDATE bond SET gone_at = coalesce(gone_at, ?) WHERE id = ?`, w.Now, id)
		} else {
			h.Now = n.Stand
			err = w.Exec(`UPDATE OR REPLACE bond SET ref = ?, tone = ?, is_over = ?, gone_at = NULL WHERE id = ?`, cmp.Or(n.Now, n.From), h.Now.Tone, h.Now.Over, id)
		}
		if n.Did == newsBecame {
			// Who read the one may not read what it became.
			err = CmpErr(err, w.Exec(`DELETE FROM bond_reader WHERE bond_id = ?`, id))
		}
		if err != nil || binned {
			return err
		}
		if n.Did == newsSaid {
			if err := w.saidThere(b, n); err != nil {
				return err
			}
		}
		if gone || n.Did == newsGone || n.Did == newsBecame {
			w.Events = append(w.Events, Event{b.Object, n.ID}, Event{Object: "bond"})
		} else {
			w.Events = append(w.Events, Event{fmt.Sprintf("bond %d %s", id, b.Object), n.ID})
		}
		return w.heard(b, h)
	})
}

func (w *Work) saidThere(b *Bond, n News) error {
	was, as := w.V, *w.V
	as.Through, as.Admin = strings.Trim(Clip(n.By)+" · "+w.V.Name, " ·"), true
	w.V = &as
	defer func() { w.V = was }()
	words := Prose(rich.FromMarkdown(n.Words).Loose(func(a rich.Attrs) string { return a.Name }).Markdown(unnamed))
	if b.Said != nil {
		return b.Said(w, n.ID, words)
	}
	_, err := w.Note(Note{Records: []int64{n.ID}, Body: words}, Manner{Kind: "note"})
	return err
}
