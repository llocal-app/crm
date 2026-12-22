package engine

import (
	"context"
	"database/sql"
	"fmt"
)

// PageOf is where a record is seen in the CRM, /o/account/1042, for a viewer who may read it;
// "" for anyone else.
func (e *Engine) PageOf(ctx context.Context, v *Viewer, record int64) (string, error) {
	var object string
	err := e.db.QueryRowContext(ctx, `SELECT o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, record).Scan(&object)
	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}
	if _, err := e.Get(ctx, v, object, record, []string{"id"}); TurnedDown(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return fmt.Sprint("/o/", object, "/", record), nil
}

// ItemPage is where a note, a call or a message is seen: the page of the record it was put on
// first, for a viewer who may read it.
func (e *Engine) ItemPage(ctx context.Context, v *Viewer, item int64) (string, error) {
	if !e.Hears(ctx, v, item) {
		return "", nil
	}
	var record int64
	err := e.db.QueryRowContext(ctx, `SELECT cl.record_id FROM item i JOIN conversation_link cl ON cl.conversation_id = i.conversation_id
		WHERE i.id = ? ORDER BY cl.reason <> 'put', cl.created_at, cl.record_id LIMIT 1`, item).Scan(&record)
	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return e.PageOf(ctx, v, record)
}

func TurnedDown(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Status < 500
}
