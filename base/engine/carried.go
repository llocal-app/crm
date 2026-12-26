package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// carriedWithin is how long a letter waits for the app that rings for its reader to say that it has the notice. Where that
// says nothing by then, the letter leaves as if there were no such app.
const carriedWithin = 2 * time.Minute

// CarriedBy has a linked app's word that it rings for these people, by their llocal ids: it has all they have not read here, and
// is waited for with what comes. It is said anew each time the app was rung, or with on false taken back.
func (e *Engine) CarriedBy(ctx context.Context, v *Viewer, app string, people []string, on bool) error {
	if e.sibling(app) == nil {
		return notLinked()
	}
	if len(people) > askedMost {
		return RefusingOn("people", i18n.T("carried.most", "Say it of {n} people at most at once.", "n", askedMost))
	}
	who, _ := json.Marshal(people)
	const theirs = `(SELECT id FROM _user WHERE gone_at IS NULL AND llocal_id IN (SELECT value FROM json_each(?1)))`
	return e.Write(ctx, v, func(w *Work) error {
		if !on {
			return w.Exec(`DELETE FROM notice_carrier WHERE user_id IN `+theirs+` AND app = ?2`, string(who), app)
		}
		return CmpErr(w.Exec(`INSERT INTO notice_carrier (user_id, app) SELECT id, ?2 FROM _user WHERE id IN `+theirs+` ON CONFLICT DO NOTHING`, string(who), app),
			CmpErr(w.Exec(`UPDATE notification SET carried_at = ?2 WHERE user_id IN `+theirs+` AND read_at IS NULL AND carried_at IS NULL AND kind NOT IN (`+inList(e.notices.apart)+`)`, string(who), w.Now),
				w.Exec(`DELETE FROM outbox WHERE state = 'waiting' AND body <> '' AND notification_id IN (SELECT id FROM notification WHERE user_id IN `+theirs+` AND read_at IS NULL AND carried_at IS NOT NULL)`, string(who))))
	})
}

// waits is how long what leaves here of a notice gives the app that rings for its reader. What the bell keeps apart, or never
// had, no other app tells of.
func (w *Work) waits(user int64, kind, how string) (time.Duration, error) {
	if how == "mail" || slices.Contains(w.e.notices.apart, kind) {
		return 0, nil
	}
	apps, _ := json.Marshal(slugs(w.e.LinkedApps()))
	var carried bool
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM notice_carrier WHERE user_id = ? AND app IN (SELECT value FROM json_each(?)))`, user, string(apps)).Scan(&carried)
	if carried {
		return carriedWithin, nil
	}
	return 0, err
}

// Carry tells every linked app that this one rings for these people, or no more. One that won't hear of it rings for its own.
func (e *Engine) Carry(ctx context.Context, people []int64, on bool) (failed error) {
	ids, err := e.LlocalIDs(ctx, people)
	if err != nil {
		return err
	}
	for _, to := range e.LinkedApps() {
		for some := range slices.Chunk(ids, askedMost) {
			if _, err := e.Siblings.AsUs(ctx, to.Slug, "carry_notices", map[string]any{"people": some, "on": on}); !TurnedDown(err) {
				failed = CmpErr(failed, err)
			}
		}
	}
	return failed
}

func (e *Engine) PeopleAt(ctx context.Context, ids []string) ([]int64, error) {
	some, _ := json.Marshal(ids)
	return idsIn(ctx, e.Reader(ctx), `SELECT id FROM _user WHERE gone_at IS NULL AND llocal_id IN (SELECT value FROM json_each(?))`, string(some))
}

func (e *Engine) LlocalIDs(ctx context.Context, people []int64) (ids []string, err error) {
	return ids, Each(ctx, e.Reader(ctx), `SELECT llocal_id FROM _user WHERE gone_at IS NULL AND id IN (`+Ints(people)+`)`, nil, func(rows *sql.Rows) error {
		var id string
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
}
