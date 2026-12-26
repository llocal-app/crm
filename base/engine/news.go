package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// fullMost is how many calls in a row llocal may refuse as too many before the rest wait for its next minute.
const fullMost = 3

// takenUp is SQL that takes up news, and puts it off for the case that it comes to nothing.
const takenUp = `tries = tries + 1, wait_until = strftime('%Y-%m-%dT%H:%M:%SZ', ?2, '+' || min(2 << min(tries, 5), 60) || ' minutes')`

// toldSoon queues what the apps are to hear of, each in a line of its own.
func (w *Work) toldSoon(kind string, apps []string) error {
	for _, app := range apps {
		if err := w.Exec(`INSERT INTO job (kind, about, run_at) VALUES (?, ?, ?) ON CONFLICT (kind, about) DO UPDATE SET lease_ends_at = NULL, tries = 0, failed_at = NULL,
			run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at))`, kind, app, w.Now); err != nil {
			return err
		}
	}
	return nil
}

// inTurn tells a linked app what waits for it in a table: `next` takes up some of it, and gives how it is told. What the app
// refuses waits alone; only where the app can't be reached does the rest wait with it.
func (e *Engine) inTurn(ctx context.Context, j *Job, table string, next func() (ids []int64, tries int64, tell func() error, err error)) error {
	if e.sibling(j.About) == nil {
		j.Next, j.Done = e.Now().Add(time.Hour), e.Exists(ctx, e.db, `SELECT 1 FROM `+table+` WHERE app = ? LIMIT 1`, j.About) != nil
		return nil
	}
	full := 0
	for until := time.Now().Add(Slice); time.Now().Before(until); {
		ids, tries, tell, err := next()
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			var at sql.NullString
			err := e.db.QueryRowContext(ctx, `SELECT min(wait_until) FROM `+table+` WHERE app = ?`, j.About).Scan(&at)
			j.Done = !at.Valid
			j.Next, _ = time.Parse(Stamp, at.String)
			return err
		}
		err = tell()
		var no *Error
		status := http.StatusOK
		if errors.As(err, &no) {
			status = no.Status
		}
		switch {
		case err == nil || status == http.StatusLoopDetected || status == http.StatusBadRequest || status == AnsweredNo && tries > 3:
			full, j.Progress["shut"] = 0, 0
			// What was told anew meanwhile is to be told once more.
			if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id IN (%s) AND tries > 0`, table, Ints(ids))); err != nil {
				return err
			}
		case status == AnsweredNo:
		case status == http.StatusTooManyRequests:
			if full++; full == fullMost {
				j.Next = e.Now().Add(time.Minute)
				return nil
			}
		default:
			j.Progress["shut"]++
			j.Next = e.Now().Add(min(time.Minute<<min(j.Progress["shut"], 6), time.Hour))
			return nil
		}
	}
	return nil
}
