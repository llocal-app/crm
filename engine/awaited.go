package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// wrote rings a mailbox's person when someone the CRM knows writes: once a thread, until they
// open the notice or answer.
func (w *work) wrote(user, conversation, person int64, subject string) error {
	once, read := fmt.Sprintf("wrote:%d:", conversation), 0
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM notification WHERE user_id = ? AND once LIKE ? AND read_at IS NOT NULL`, user, once+"%").Scan(&read); err != nil {
		return err
	}
	return w.Ring(user, "wrote", person, nil, once+strconv.Itoa(read), subject)
}

// wroteBack is the person's answer: the thread's notice is done with.
func (w *work) wroteBack(user, conversation int64) error {
	w.Events = append(w.Events, base.Event{Object: "notification", ID: user})
	return w.Exec(`UPDATE notification SET read_at = ? WHERE user_id = ? AND once LIKE ? AND read_at IS NULL`, w.Now, user, fmt.Sprintf("wrote:%d:%%", conversation))
}

// chase is the reminder set beside Send: with no answer by its day, whoever wrote has a task to
// follow up, on the record they wrote from. Where the mailbox wasn't read of late nobody knows
// of an answer: it is given a little while, and then the task says so.
func (e *Engine) chase(ctx context.Context, j *base.Job) error {
	j.Done = true
	var user, record int64
	var object, name string
	var read, connected bool
	err := e.DB().QueryRowContext(ctx, `SELECT i.created_by, r.id, o.name, coalesce((SELECT coalesce(nullif(ep.name, ''), ep.address) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND p.role = 'to' LIMIT 1), ''),
		coalesce(m.synced_at > ?3, 0), m.is_active = 1 AND n.state = 'connected'
		FROM item i JOIN mailbox m ON m.id = i.mailbox_id JOIN connection n ON n.id = m.connection_id
		JOIN record r ON r.id = coalesce(nullif(?2, 0), (SELECT record_id FROM conversation_link WHERE conversation_id = i.conversation_id AND reason = 'put' ORDER BY created_at DESC LIMIT 1)) JOIN _object o ON o.id = r.object_id
		WHERE i.id = ?1 AND r.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = i.conversation_id AND direction = 'in' AND id > i.id)`,
		j.About, j.Progress["record"], e.Now().Add(-time.Hour).UTC().Format(base.Stamp)).Scan(&user, &record, &object, &name, &read, &connected)
	if err != nil {
		return base.Ignore(err, sql.ErrNoRows)
	}
	if !read && connected && j.Progress["waited"] == 0 {
		j.Done, j.Next, j.Progress["waited"] = false, e.Now().Add(10*time.Minute), 1
		return nil
	}
	says := i18n.T("mail.chase", "Follow up with {name}: no answer yet", "name", name)
	if !read {
		says = i18n.T("mail.chase_unread", "Follow up with {name}: your mailbox couldn’t be read, so look there for an answer", "name", name)
	}
	zone, err := e.ZoneOf(ctx, user)
	if err != nil {
		return err
	}
	about := "what_id"
	if e.Catalog().ByName[object].Table == "person" {
		about = "who_id"
	}
	return e.write(ctx, &base.Viewer{ID: user, Admin: true, Through: "mail"}, func(w *work) error {
		_, err := w.Create("task", map[string]any{"subject": base.Cut(says.In(w.C.Company.Language), 255), "owner_id": user, about: record,
			"due_date": e.Now().In(zone).Format(time.DateOnly)})
		return err
	})
}

// strangerWrote rings for someone new at an address whose strangers' mail is asked for: that is business.
func (w *work) strangerWrote(user, conversation int64, who, subject string) error {
	said, _ := json.Marshal(map[string]string{"who": who, "subject": subject})
	return w.Ring(user, "stranger", nil, nil, fmt.Sprintf("wrote:%d:0", conversation), string(said))
}
