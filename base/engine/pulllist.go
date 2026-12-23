package engine

import (
	"context"
	"errors"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// There is the step that lists what a system has, a line for each record with its id and nothing else to keep. It runs as a
// pull ends and once more when all is in, so that what came is checked against the system and not against what was pulled.
const There = "@there"

const listTries = 5

func (e *Engine) listAgain(ctx context.Context, j *Job, r *ImportRun) (done bool, err error) {
	var listed bool
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_pull WHERE import_run_id = ? AND object = ?)`, r.ID, There).Scan(&listed); err != nil || !listed {
		return true, err
	}
	stage, err := e.Staging(r.ID, false)
	if err != nil {
		return false, err
	}
	defer stage.Close()
	if j.Progress["listing"] == 0 {
		if _, err := stage.ExecContext(ctx, `DELETE FROM import_row WHERE source_object = ?`, There); err != nil {
			return false, err
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE import_pull SET is_done = 0, position = '' WHERE import_run_id = ? AND object = ?`, r.ID, There); err != nil {
			return false, err
		}
		j.Progress["listing"] = 1
	}
	p, err := e.Puller(ctx, r)
	if err == nil {
		err = p.work(ctx, j)
		p.client.CloseIdleConnections()
		if p.Staged != nil {
			p.Staged.Close()
		}
	}
	if err == nil {
		err = e.db.QueryRowContext(ctx, `SELECT is_done FROM import_pull WHERE import_run_id = ? AND object = ?`, r.ID, There).Scan(&done)
		return done, err
	}
	var wait *Wait
	var st *Answered
	var said *Error
	switch {
	case !errors.As(err, &wait) && !errors.As(err, &st) && !errors.As(err, &said):
		return false, err
	case wait != nil && j.Progress["listing"] < listTries:
		j.Progress["listing"]++
		j.Next = e.Now().Add(min(wait.For, time.Minute))
		return false, nil
	}
	if _, err := stage.ExecContext(ctx, `DELETE FROM import_row WHERE source_object = ?`, There); err != nil {
		return false, err
	}
	why := i18n.T("pull.unlisted", "{system} couldn’t be asked again at the end, so what came is checked against what was pulled.", "system", e.VendorName(r.Kind)).String()
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.unlisted', ?) WHERE id = ?`, why, r.ID)
	return true, err
}
