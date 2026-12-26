package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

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
	newsParted = "parted"
	newsBecame = "became"
	newsSaid   = "said"
)

func (w *Work) Relay(app, did string, records ...int64) error {
	return w.relay(did, `b.app = ? AND b.record_id IN (`+Ints(records)+`)`, app)
}

func (w *Work) relay(did, where string, args ...any) error {
	return w.tellLater([]any{did, "", "", nil}, where, args...)
}

// relayGone tells of a record that goes, and of what goes with it, by what each is called: afterwards nobody there can ask.
func (w *Work) relayGone(id int64) error {
	var all []LinkedRecord
	if err := Each(w.Ctx, w.Tx, `SELECT DISTINCT b.object, b.record_id FROM bond b JOIN record r ON r.id = b.record_id WHERE b.gone_at IS NULL AND (r.id = ?1 OR r.deleted_with_id = ?1)`, []any{id}, func(rows *sql.Rows) error {
		var x LinkedRecord
		err := rows.Scan(&x.Kind, &x.ID)
		all = append(all, x)
		return err
	}); err != nil {
		return err
	}
	for _, x := range all {
		// To a reader beside this write it is still there.
		is, err := w.e.introduced(context.WithValue(w.Ctx, joined{}, nil), nil, x.Kind, []int64{x.ID}, w.C.Company.Language)
		if err != nil {
			return err
		}
		for _, one := range is {
			x = one
		}
		if err := w.tellLater([]any{newsGone, strings.TrimSpace(x.Key + " " + x.Title), "", nil}, `b.gone_at IS NULL AND b.record_id = ?`, x.ID); err != nil {
			return err
		}
	}
	return nil
}

// becoming goes before the bonds are moved.
func (w *Work) becoming(to int64, where string, args ...any) error {
	return w.tellLater([]any{newsBecame, "", "", to}, `b.gone_at IS NULL AND `+where, args...)
}

func (w *Work) Rebind(from, to int64) error {
	if err := w.becoming(to, `b.record_id = ?`, from); err != nil {
		return err
	}
	for _, b := range w.e.bonds {
		if b.By == "" {
			continue
		}
		if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %[2]s = coalesce(%[2]s, (SELECT %[2]s FROM %[1]s WHERE id = ?)) WHERE id = ?`, Ident(w.C.ByName[b.Object].Table), Ident(b.By)), from, to); err != nil {
			return err
		}
	}
	return w.Exec(`UPDATE OR REPLACE bond SET record_id = ? WHERE record_id = ? AND gone_at IS NULL`, to, from)
}

func (w *Work) tellLater(what []any, where string, args ...any) error {
	if len(w.e.bonds) == 0 || w.Hushed() {
		return nil
	}
	var apps []string
	err := Each(w.Ctx, w.Tx, `INSERT INTO bond_news (did, words, by_name, became, cause, created_at, app, object, about, kind, ref)
		SELECT ?, ?, ?, ?, ?, ?, b.app, b.object, b.record_id, b.kind, b.ref FROM bond b JOIN record r ON r.id = b.record_id WHERE `+where+`
		ON CONFLICT (app, about, kind, ref) WHERE did = 'changed' DO UPDATE SET cause = coalesce(nullif(excluded.cause, ''), cause), tries = 0, wait_until = NULL RETURNING app`,
		append(append(what, kit.Cause(w.Ctx), w.Now), args...), func(rows *sql.Rows) error {
			var app string
			err := rows.Scan(&app)
			if !slices.Contains(apps, app) {
				apps = append(apps, app)
			}
			return err
		})
	return CmpErr(err, w.toldSoon("bond_news", apps))
}

func (e *Engine) bonding() {
	e.Handle("bond_news", e.tellLinked)
	e.Handle("card_news", e.tellCards)
	e.Repeat("bond_trim", func(ctx context.Context, j *Job) error {
		j.Next = e.Tonight()
		return e.Write(ctx, nil, func(w *Work) error {
			old := e.Now().AddDate(0, 0, -30).UTC().Format(Stamp)
			for _, stale := range []string{`DELETE FROM bond WHERE gone_at < ?`, `DELETE FROM bond_news WHERE created_at < ?`, `DELETE FROM card_news WHERE created_at < ?`} {
				if err := w.Exec(stale, old); err != nil {
					return err
				}
			}
			return w.Exec(`DELETE FROM bond_reader WHERE bond_id IN (SELECT id FROM bond WHERE gone_at IS NULL AND NOT (` + e.asked() + `))`)
		})
	}, e.Tonight)
}

func (e *Engine) tellLinked(ctx context.Context, j *Job) error {
	return e.inTurn(ctx, j, "bond_news", func() ([]int64, int64, func() error, error) {
		var id, tries int64
		var cause string
		n := News{}
		// What comes later of the same two records waits for what came before.
		err := e.db.QueryRowContext(ctx, `UPDATE bond_news SET `+takenUp+` WHERE id = (SELECT n.id FROM bond_news n WHERE n.app = ?1 AND (n.wait_until IS NULL OR n.wait_until <= ?2)
			AND NOT EXISTS (SELECT 1 FROM bond_news b WHERE b.app = n.app AND b.kind = n.kind AND b.ref = n.ref AND b.id < n.id AND n.about IN (b.about, b.became)) ORDER BY n.id LIMIT 1)
			RETURNING id, tries, kind, ref, object, about, did, words, by_name, coalesce(became, 0), cause`, j.About, e.Stamp()).
			Scan(&id, &tries, &n.Object, &n.ID, &n.Kind, &n.From, &n.Did, &n.Words, &n.By, &n.Now, &cause)
		if err != nil {
			return nil, 0, nil, Ignore(err, sql.ErrNoRows)
		}
		return []int64{id}, tries, func() error { return e.tell(kit.WithCause(ctx, cause), j.About, n) }, nil
	})
}

func (e *Engine) tell(ctx context.Context, app string, n News) error {
	of := cmp.Or(n.Now, n.From)
	ended := n.Did == newsGone || n.Did == newsParted
	if !ended {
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
	var heard Hearing
	if err := json.Unmarshal([]byte(said), &heard); err != nil || heard.Bound || ended {
		return err
	}
	if !heard.Known {
		return &Error{Status: AnsweredNo}
	}
	return e.Write(ctx, nil, func(w *Work) error {
		w.Events = append(w.Events, Event{Object: n.Kind, ID: of}, Event{Object: "bond"})
		return w.Exec(`UPDATE bond SET gone_at = ? WHERE record_id = ? AND app = ? AND kind = ? AND ref = ? AND gone_at IS NULL`, w.Now, of, app, n.Object, n.ID)
	})
}

// Hearing is what an app says to news: that the two are bound, or that it knows of such bonds and this is none any more. One
// that says neither, as a version from before them does, has said nothing of it.
type Hearing struct {
	Bound bool `json:"is_bound"`
	Known bool `json:"is_known,omitempty"`
}

func (e *Engine) HearBond(ctx context.Context, v *Viewer, app string, n News) (heard Hearing, err error) {
	b, err := e.bond(n.Object, app, n.Kind)
	if err != nil {
		return Hearing{}, nil
	}
	heard.Known = true
	return heard, e.Write(ctx, v, func(w *Work) error {
		var id int64
		var gone, binned bool
		h := Heard{Record: n.ID, Did: n.Did}
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT b.id, b.tone, b.is_over, b.gone_at IS NOT NULL, r.deleted_at IS NOT NULL FROM bond b JOIN record r ON r.id = b.record_id WHERE b.record_id = ? AND b.app = ? AND b.kind = ? AND b.ref = ?`, n.ID, app, n.Kind, n.From).
			Scan(&id, &h.Was.Tone, &h.Was.Over, &gone, &binned)
		if heard.Bound = err == nil; err != nil {
			return Ignore(err, sql.ErrNoRows)
		}
		ended, whose := n.Did == newsGone || n.Did == newsParted, strings.Trim(Clip(n.By)+" · "+w.V.Name, " ·")
		if n.Did == newsGone && n.Words == "" && e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM external_ref x JOIN import_run r ON r.id = x.import_run_id WHERE x.record_id = ? AND r.kind = 'sample'`, n.ID) == nil {
			w.Events = append(w.Events, Event{Object: b.Object, ID: n.ID}, Event{Object: "bond"})
			return w.takenOut(b, n.ID, n.From, id)
		}
		if h.Now = h.Was; ended {
			if err = w.Exec(`UPDATE bond SET gone_at = coalesce(gone_at, ?), called = ? WHERE id = ?`, w.Now, Nullable(ClipTo(n.Words, 300)), id); err == nil && !gone {
				err = w.mark(b, n.ID, n.From, n.Did, nil, whose)
			}
		} else {
			h.Now = n.Stand
			moved := h.Now.Tone != h.Was.Tone
			if err = w.Exec(`UPDATE OR REPLACE bond SET ref = ?1, tone = ?2, is_over = ?3, gone_at = NULL, called = NULL, moved_at = iif(?4, ?5, moved_at),
				ends = iif(?4 AND (?3 OR ?2 = 'same'), json_insert(ends, '$[#]', json_object('at', ?5, 'tone', ?2)), ends) WHERE id = ?6`, cmp.Or(n.Now, n.From), h.Now.Tone, h.Now.Over, moved, w.Now, id); err == nil && gone {
				err = w.mark(b, n.ID, n.From, "back", nil, whose)
			}
		}
		if n.Did == newsBecame {
			// Who read the one may not read what it became.
			err = CmpErr(err, w.Exec(`DELETE FROM bond_reader WHERE bond_id = ?`, id))
		}
		if err != nil || binned {
			return err
		}
		if n.Did == newsSaid {
			if err := w.saidThere(b, n, whose); err != nil {
				return err
			}
		}
		if gone || ended || n.Did == newsBecame {
			w.Events = append(w.Events, Event{Object: b.Object, ID: n.ID}, Event{Object: "bond"})
		} else {
			w.Events = append(w.Events, Event{Object: fmt.Sprintf("bond %d %s", id, b.Object), ID: n.ID})
		}
		return w.heard(b, h)
	})
}

// takenOut leaves nothing here of a sample's link to one that went as a whole, without the bin: its line, its history, and what was made
// for the other samples' records.
func (w *Work) takenOut(b *Bond, record, there, bond int64) error {
	made, err := w.IDs(`SELECT record_id FROM external_ref WHERE ref LIKE ? || '%'`, madeFor+b.App+":")
	if err != nil {
		return err
	}
	for _, id := range made {
		o, err := w.Kind(id)
		if err == nil {
			err = CmpErr(w.C.Forget(w.Ctx, w.Tx, o, id), w.Exec(`DELETE FROM record WHERE id = ?`, id))
		}
		if err != nil {
			return err
		}
	}
	if err := w.Exec(`DELETE FROM external_ref WHERE ref LIKE ? || '%'`, pairedWith+b.App+":"); err != nil {
		return err
	}
	// Marked as gone before it is deleted, it is told of to nobody.
	if err := CmpErr(w.Exec(`UPDATE bond SET gone_at = ? WHERE id = ?`, w.Now, bond), w.Exec(`DELETE FROM bond WHERE id = ?`, bond)); err != nil {
		return err
	}
	return CmpErr(w.Exec(`DELETE FROM field_history WHERE record_id = ? AND event = 'bond' AND old_value = ?`, record, fmt.Sprintf("%s %s %d", b.App, b.Kind, there)), w.boundBy(b, record, nil))
}

func (w *Work) saidThere(b *Bond, n News, whose string) (err error) {
	was, as := w.V, *w.V
	as.Through, as.Admin = whose, true
	w.V = &as
	defer func() { w.V = was }()
	words := Prose(rich.FromMarkdown(n.Words).Loose(func(a rich.Attrs) string { return a.Name }).Markdown(unnamed))
	var item int64
	if b.Said != nil {
		item, err = b.Said(w, n.ID, words)
	} else {
		item, err = w.Note(Note{Records: []int64{n.ID}, Body: words}, Manner{Kind: "note"})
	}
	if err != nil {
		return err
	}
	return w.Exec(`INSERT INTO bond_item (item_id, record_id, app, kind, ref) VALUES (?, ?, ?, ?, ?)`, item, n.ID, b.App, b.Kind, n.From)
}
