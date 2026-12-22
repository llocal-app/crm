package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Erase forgets a lead or contact for a privacy request, for an Admin, for good and past the
// Recycle Bin: as docs/SCHEMA.md's "Erasing a person" says, by the job erase, in slices where
// there is much of it. It works at it for up to two seconds and says whether it is done; the
// tick finishes what is left. What remains is a line in Setup's audit that names nobody.
func (e *Engine) Erase(ctx context.Context, v *base.Viewer, id int64) (bool, error) {
	if v == nil || !v.Admin || v.ID == 0 {
		return false, base.Refuse(403, "Only an Admin erases a person.")
	}
	var object int64
	if err := e.DB().QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&object); err == sql.ErrNoRows || err == nil && e.Catalog().ByID[object].Table != "person" {
		return false, base.Refuse(404, "There's no such lead or contact.")
	} else if err != nil {
		return false, err
	}
	if _, err := e.DB().ExecContext(ctx, `INSERT INTO job (kind, about, run_at, progress) VALUES ('erase', ?, ?, json_object('by', ?))
		ON CONFLICT (kind, about) DO UPDATE SET run_at = excluded.run_at, failed_at = NULL, tries = 0`, fmt.Sprint(id), e.Stamp(), v.ID); err != nil {
		return false, err
	}
	for until := time.Now().Add(2 * time.Second); time.Now().Before(until); {
		if more, err := e.Work(ctx); err != nil || !more {
			return false, err
		}
		var left int
		if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM job WHERE kind = 'erase' AND about = ?`, fmt.Sprint(id)).Scan(&left); err != nil || left == 0 {
			return left == 0, err
		}
	}
	return false, nil
}

// erasing is what forgetting a person reads: their rows of person (the contact, and the lead
// it was), their addresses, and a bite of the items they are on with nobody else from outside.
func erasing(person int64) (her, addresses, items string) {
	her = fmt.Sprintf(`SELECT id FROM person WHERE id = %[1]d OR contact_id = %[1]d`, person)
	addresses = `SELECT id FROM endpoint WHERE person_id IN (` + her + `)`
	items = `SELECT DISTINCT p.item_id, i.conversation_id FROM participant p JOIN item i ON i.id = p.item_id WHERE p.endpoint_id IN (` + addresses + `)
		AND NOT EXISTS (SELECT 1 FROM participant o JOIN endpoint x ON x.id = o.endpoint_id WHERE o.item_id = p.item_id AND x.id NOT IN (` + addresses + `)
			AND x.user_id IS NULL AND NOT EXISTS (SELECT 1 FROM company_domain d WHERE d.domain = x.domain)) LIMIT 200`
	return
}

// erase is one slice of forgetting a person: the items they are on with nobody else from
// outside the company, a bite at a time; then what hangs on their records in number; then,
// in one transaction, their addresses, their words kept elsewhere and their records.
func (e *Engine) erase(ctx context.Context, j *base.Job) error {
	person, _ := strconv.ParseInt(j.About, 10, 64)
	until := time.Now().Add(base.Slice)
	her, _, bite := erasing(person)
	for time.Now().Before(until) {
		var items, conversations []int64
		var shas []string
		err := base.Each(ctx, e.DB(), bite, nil, func(rows *sql.Rows) error {
			var item, conversation int64
			err := rows.Scan(&item, &conversation)
			items, conversations = append(items, item), append(conversations, conversation)
			return err
		})
		if err != nil {
			return err
		} else if len(items) == 0 {
			break
		}
		err = e.write(ctx, nil, func(w *work) error {
			if err := base.Each(ctx, w.Tx, fmt.Sprintf(`DELETE FROM file WHERE item_id IN (%s) RETURNING sha256`, base.Ints(items)), nil, func(rows *sql.Rows) error {
				var sha string
				err := rows.Scan(&sha)
				shas = append(shas, sha)
				return err
			}); err != nil {
				return err
			}
			// What was read from Slack is read again a week back each pass: an erased person's messages are never read again.
			for _, step := range []string{`INSERT INTO capture_gone (ref, gone_at) SELECT ref, strftime('%%Y-%%m-%%dT%%H:%%M:%%SZ', 'now') FROM item WHERE id IN (%[1]s) AND ref LIKE 'slack:%%' ON CONFLICT DO NOTHING`,
				`DELETE FROM item WHERE id IN (%[1]s)`,
				`DELETE FROM conversation WHERE id IN (%[2]s) AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = conversation.id)
					AND NOT EXISTS (SELECT 1 FROM support_case WHERE conversation_id = conversation.id)`,
				`UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = conversation.id) WHERE id IN (%[2]s)`} {
				if err := w.Exec(fmt.Sprintf(step, base.Ints(items), base.Ints(conversations))); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := e.DropFiles(ctx, shas...); err != nil {
			return err
		}
	}
	for _, bite := range []string{
		`DELETE FROM field_history WHERE id IN (SELECT id FROM field_history WHERE record_id IN (` + her + `) LIMIT 500)`,
		`DELETE FROM conversation_link WHERE (conversation_id, record_id) IN (SELECT conversation_id, record_id FROM conversation_link WHERE record_id IN (` + her + `) LIMIT 500)`,
		`DELETE FROM conversation_link WHERE (conversation_id, record_id) IN (SELECT conversation_id, record_id FROM conversation_link WHERE via_record_id IN (` + her + `) LIMIT 500)`,
		`DELETE FROM record_link WHERE (record_id, related_id) IN (SELECT record_id, related_id FROM record_link WHERE record_id IN (` + her + `) LIMIT 500)`,
		`DELETE FROM record_link WHERE (record_id, related_id) IN (SELECT record_id, related_id FROM record_link WHERE related_id IN (` + her + `) LIMIT 500)`,
	} {
		if done, err := e.Sliced(ctx, until, bite); err != nil || !done {
			return err
		}
	}
	var shas []string
	err := e.write(ctx, nil, func(w *work) error {
		var what string
		if err := w.Tx.QueryRowContext(ctx, `SELECT o.label FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, person).Scan(&what); err != nil {
			return base.Ignore(err, sql.ErrNoRows)
		}
		if err := base.Each(ctx, w.Tx, `SELECT sha256 FROM file WHERE record_id IN (`+her+`)`, nil, func(rows *sql.Rows) error {
			var sha string
			err := rows.Scan(&sha)
			shas = append(shas, sha)
			return err
		}); err != nil {
			return err
		}
		mine := `SELECT address FROM endpoint WHERE person_id IN (` + her + `)`
		for _, step := range []string{
			`DELETE FROM form_submission WHERE record_id IN (` + her + `)`,
			`DELETE FROM csat WHERE person_id IN (` + her + `)`,
			`DELETE FROM suspended_mail WHERE from_address IN (` + mine + `)`,
			`DELETE FROM outbox WHERE EXISTS (SELECT 1 FROM json_each(outbox.to_addresses) a WHERE a.value IN (` + mine + `))`,
			`DELETE FROM item_bin WHERE EXISTS (SELECT 1 FROM json_each(item_bin.endpoints) p WHERE p.value IN (SELECT id FROM endpoint WHERE person_id IN (` + her + `)))`,
			`UPDATE slack_channel SET outside = (SELECT json_group_array(a.value) FROM json_each(slack_channel.outside) a WHERE a.value NOT IN (` + mine + `))
				WHERE EXISTS (SELECT 1 FROM json_each(slack_channel.outside) a WHERE a.value IN (` + mine + `))`,
			`DELETE FROM endpoint WHERE person_id IN (` + her + `)`,
			`DELETE FROM record WHERE id IN (` + her + `)`,
		} {
			if err := w.Exec(step); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "contact"}, base.Event{Object: "lead"}, base.Event{Object: "activity"})
		return w.Exec(`INSERT INTO setup_audit (changed_at, user_id, area, operation, target) VALUES (?, ?, 'person', 'erased', ?)`,
			w.Now, j.Progress["by"], "a "+strings.ToLower(what))
	})
	if err != nil {
		return err
	}
	j.Done = true
	return e.DropFiles(ctx, shas...)
}

// Erasure is what erasing a person would do, counted for the Admin who confirms it: what goes
// with them, and what stays and why.
type Erasure struct {
	Goes  map[string]int64 `json:"goes"`
	Stays map[string]int64 `json:"stays"`
	// Kinds are the messages that go, by their kind: email, call, meeting, note, chat, sms.
	Kinds map[string]int64 `json:"kinds"`
}

// Erasing counts what Erase would take of a lead or contact and what it would leave, for an
// Admin, before they confirm it.
func (e *Engine) Erasing(ctx context.Context, v *base.Viewer, id int64) (*Erasure, error) {
	if v == nil || !v.Admin || v.ID == 0 {
		return nil, base.Refuse(403, "Only an Admin erases a person.")
	}
	her, addresses, _ := erasing(id)
	alone := `SELECT 1 FROM participant o JOIN endpoint x ON x.id = o.endpoint_id WHERE o.item_id = p.item_id AND x.id NOT IN (` + addresses + `)
		AND x.user_id IS NULL AND NOT EXISTS (SELECT 1 FROM company_domain d WHERE d.domain = x.domain)`
	out := &Erasure{Goes: map[string]int64{}, Stays: map[string]int64{}, Kinds: map[string]int64{}}
	goes := `SELECT DISTINCT p.item_id FROM participant p WHERE p.endpoint_id IN (` + addresses + `) AND NOT EXISTS (` + alone + `)`
	for _, count := range []struct {
		into  map[string]int64
		name  string
		query string
	}{
		{out.Goes, "records", her},
		{out.Goes, "addresses", addresses},
		{out.Goes, "messages", goes},
		{out.Goes, "files", `SELECT id FROM file WHERE record_id IN (` + her + `)`},
		{out.Goes, "history", `SELECT id FROM field_history WHERE record_id IN (` + her + `)`},
		{out.Goes, "campaigns", `SELECT id FROM campaign_member WHERE person_id IN (` + her + `)`},
		{out.Goes, "roles", `SELECT id FROM opportunity_contact_role WHERE contact_id IN (` + her + `)`},
		{out.Goes, "forms", `SELECT id FROM form_submission WHERE record_id IN (` + her + `)`},
		{out.Stays, "messages", `SELECT DISTINCT p.item_id FROM participant p WHERE p.endpoint_id IN (` + addresses + `) AND EXISTS (` + alone + `)`},
		{out.Stays, "cases", `SELECT id FROM support_case WHERE contact_id IN (` + her + `)`},
		{out.Stays, "deals", `SELECT DISTINCT opportunity_id FROM opportunity_contact_role WHERE contact_id IN (` + her + `)`},
	} {
		var n int64
		if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM (`+count.query+`)`).Scan(&n); err != nil {
			return nil, err
		}
		count.into[count.name] = n
	}
	err := base.Each(ctx, e.DB(), `SELECT kind, count(*) FROM item WHERE id IN (`+goes+`) GROUP BY kind`, nil, func(rows *sql.Rows) error {
		var kind string
		var n int64
		err := rows.Scan(&kind, &n)
		out.Kinds[kind] = n
		return err
	})
	return out, err
}
