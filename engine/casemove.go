package engine

import (
	"cmp"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// landed is what a move says of a case beside its fields: when it was solved there, and the
// customer's rating (_rating: good or bad, with their comment), as the desk keeps one.
func (e *Engine) landed(b *base.Work, record int64, line bundle.Line, made bool) error {
	w := e.with(b)
	if made {
		if err := w.settled(record, line.UpdatedAt); err != nil {
			return err
		}
	}
	rating, _ := line.Fields["_rating"].(map[string]any)
	score := strings.ToLower(base.TextOf(rating["score"]))
	if score != "good" && score != "bad" {
		return nil
	}
	at := cmp.Or(base.Str(base.Moment(base.TextOf(rating["at"]))), base.Str(base.Moment(line.UpdatedAt)), w.Now)
	if err := w.Exec(`UPDATE support_case SET satisfaction = ? WHERE id = ?`, map[string]string{"good": "Good", "bad": "Bad"}[score], record); err != nil {
		return err
	}
	return w.Exec(`INSERT INTO csat (case_id, asked_at, score, remark, answered_at) SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM csat WHERE case_id = ? AND answered_at = ?)`,
		record, at, map[string]int{"good": 5, "bad": 1}[score], base.TextOf(rating["comment"]), at, record, at)
}

// settled says a case that came across solved was solved when it last changed where it came
// from, and works out from that how long it took.
func (w *work) settled(id int64, changed string) error {
	at := base.Moment(changed)
	var solved, policy any
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT solved_at, sla_policy_id FROM support_case WHERE id = ?`, id).Scan(&solved, &policy); err != nil || solved == nil || at == nil {
		return err
	}
	took, err := w.e.workMinutes(w.Ctx, w.Tx, id, policy, nil, at.(string))
	if err != nil {
		return err
	}
	return w.Exec(`UPDATE support_case SET solved_at = ?1, closed_at = CASE WHEN closed_at IS NULL THEN NULL ELSE ?1 END, solve_minutes = ?2 WHERE id = ?3`, at, took, id)
}
