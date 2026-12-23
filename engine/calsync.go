package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// A person's calendar, both ways: an event at the calendar that capture's decision keeps
// (capture.go) becomes an event here, and an event made or changed here goes there, with a
// link to the meeting when it is a meeting. Every other event at the calendar only makes its
// time busy, and is never written here.

// theirCalendar is a person's mailbox that has a calendar: one opened with a password is mail alone.
const theirCalendar = `SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
	WHERE m.kind = 'personal' AND m.user_id = ? AND m.is_active = 1 AND n.state = 'connected' AND g.kind <> 'imap' ORDER BY m.id LIMIT 1`

// syncCalendar reads what changed at a person's calendar, a page at a time.
func (e *Engine) syncCalendar(ctx context.Context, j *base.Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	b, err := e.BoxOf(ctx, id, "personal")
	if err != nil || b == nil || b.System == "imap" {
		j.Done = err == nil
		return err
	}
	j.Next = e.Now().Add(2 * time.Minute)
	cal, err := e.openCalendar(ctx, b)
	if err == base.ErrReconnect {
		return nil
	} else if err != nil {
		return err
	}
	var position string
	if err := e.DB().QueryRowContext(ctx, `SELECT calendar_position FROM mailbox WHERE id = ?`, b.ID).Scan(&position); err != nil {
		return err
	}
	judged := &supportBox{Box: b}
	for until := time.Now().Add(fetchFor); time.Now().Before(until); {
		got, next, err := cal.Changes(ctx, position)
		var wait *base.RateLimited
		switch {
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
			return nil
		case err == base.ErrGone:
			next, got = "", nil
		case err != nil:
			return e.BoxFailed(ctx, b, err)
		}
		for _, ev := range got {
			if err := e.keepEvent(ctx, judged, ev); err != nil {
				return err
			}
		}
		if _, err := e.DB().ExecContext(ctx, `UPDATE mailbox SET calendar_position = ? WHERE id = ?`, next, b.ID); err != nil {
			return err
		}
		if next == position || len(got) == 0 && !strings.HasPrefix(next, "p:") {
			return nil
		}
		position = next
	}
	j.Next = e.Now()
	return nil
}

// eventRef is the key an event at a calendar is kept under.
func eventRef(b *base.Box, id string) string {
	return fmt.Sprintf("%s:%d:event:%s", b.System, b.ID, id)
}

// keepEvent makes or changes the event here of one at the calendar. One made here, or kept
// before, is kept in step; a new one is kept when capture's decision keeps it: with someone
// the CRM knows, about them; with strangers the person asked or said yes to, as theirs alone.
// One marked private there is never kept, nor its Zoom meeting. A cancelled one goes to the bin.
func (e *Engine) keepEvent(ctx context.Context, b *supportBox, ev CalEvent) error {
	if ev.ID == "" {
		return nil
	}
	ref := eventRef(b.Box, ev.ID)
	var record int64
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT x.record_id FROM external_ref x JOIN record r ON r.id = x.record_id WHERE x.ref = ? AND r.deleted_at IS NULL`,
		ref).Scan(&record), sql.ErrNoRows); err != nil {
		return err
	}
	v := &base.Viewer{ID: b.User.Int64, Admin: true, Through: "calendar", Doing: "calendar"}
	if ev.Cancelled {
		if record == 0 {
			return nil
		}
		return e.write(ctx, v, func(w *work) error { return w.Delete("event", record) })
	}
	zoom := zoomOf(ev)
	if record == 0 && ev.Private {
		if zoom == 0 {
			return nil
		}
		_, err := e.DB().ExecContext(ctx, `INSERT INTO capture_gone (ref, gone_at) VALUES (?, ?) ON CONFLICT DO NOTHING`, zoomRef(zoom), e.Stamp())
		return err
	}
	if b.capture == nil {
		var err error
		if b.capture, err = e.capturing(ctx, b.User.Int64); err != nil {
			return err
		}
	}
	k := b.capture
	var guests, outside []string
	for _, a := range append([]string{ev.Organizer}, ev.Attendees...) {
		if a = strings.ToLower(strings.TrimSpace(a)); base.EmailForm.MatchString(a) && !slices.Contains(guests, a) {
			guests = append(guests, a)
			if !k.inside(a) && a != b.Address && !k.self(a, ev.Names[a]) {
				outside = append(outside, a)
			}
		}
	}
	var who sql.NullInt64
	private := ev.Private
	if record == 0 {
		gone, err := e.gone(ctx, ref)
		if err != nil {
			return err
		}
		listed, _ := json.Marshal(outside)
		// Internal, never, noise: nothing is written.
		if gone || len(outside) == 0 || slices.ContainsFunc(outside, k.shut) || len(guests) > crowd || k.noisy(ev.Organizer) ||
			e.Exists(ctx, e.DB(), `SELECT 1 FROM endpoint WHERE kind = 'email' AND is_ignored = 1 AND address IN (SELECT value FROM json_each(?))`, string(listed)) == nil {
			return nil
		}
	}
	knows := false
	for _, a := range outside {
		p, ok, err := e.whose(ctx, a)
		if err != nil {
			return err
		}
		if !ok {
			account, on, err := e.accountAt(ctx, a)
			if err != nil || !on && record == 0 {
				return err
			}
			knows = knows || account != 0
			continue
		}
		if p.off && record == 0 {
			return nil
		}
		knows = true
		if !who.Valid {
			who = sql.NullInt64{Int64: p.id, Valid: true}
		}
	}
	if record == 0 && !knows {
		// Strangers only: kept when the person asked them or said yes; until then it waits at the calendar, whose next change brings it.
		if ev.Organizer != b.Address && !slices.Contains([]string{"organizer", "accepted", "tentative"}, ev.Mine) {
			return nil
		}
		private = true
	}
	values := map[string]any{"subject": base.Cut(cmp.Or(strings.TrimSpace(ev.Subject), "(no title)"), 255), "start_at": ev.Start.UTC().Format(base.Stamp), "end_at": later(ev.End, ev.Start).UTC().Format(base.Stamp),
		"is_all_day": ev.AllDay, "location": base.Nullable(base.Cut(ev.Location, 255)), "meeting_url": base.Nullable(base.Cut(ev.MeetingURL, 2000)), "description": base.Nullable(base.Cut(ev.Description, 32<<10)),
		"show_as": map[bool]string{true: "busy", false: "free"}[ev.Busy]}
	if who.Valid {
		values["who_id"] = who.Int64
	}
	if private {
		values["is_private"] = true
	}
	return e.write(ctx, v, func(w *work) error {
		id := record
		if record != 0 {
			if err := w.Update("event", record, values, nil); err != nil {
				return err
			}
		} else {
			values["type"], values["owner_id"] = "Meeting", b.User.Int64
			var err error
			if id, err = w.Create("event", values); err != nil {
				return err
			}
			// Everyone asked is kept with the name they came with: a guest of its Zoom meeting known only by name is matched by it.
			for _, a := range guests {
				end, person, _, err := w.address(a, base.Cut(ev.Names[a], 255))
				if err != nil {
					return err
				}
				if a == b.Address {
					err = w.Exec(`UPDATE endpoint SET user_id = ? WHERE id = ? AND person_id IS NULL AND user_id IS NULL`, b.User.Int64, end)
				} else if !person.Valid && slices.Contains(outside, a) {
					err = w.Exec(`UPDATE endpoint SET person_id = (SELECT p.id FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND r.deleted_at IS NULL ORDER BY p.id LIMIT 1) WHERE id = ? AND user_id IS NULL`, a, end)
				}
				if err != nil {
					return err
				}
				if err := w.Exec(`INSERT INTO event_attendee (event_id, endpoint_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, end); err != nil {
					return err
				}
			}
			if err := w.Exec(`INSERT INTO external_ref (ref, record_id, url, seen_at) VALUES (?, ?, nullif(?, ''), ?)`, ref, id, base.Cut(ev.URL, 2000), w.Now); err != nil {
				return err
			}
		}
		if zoom == 0 {
			return nil
		}
		// Its Zoom meeting, by the number in its link, joins it once it is held, and lends it who was asked.
		return w.Exec(`INSERT INTO external_ref (ref, record_id, seen_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, zoomRef(zoom), id, w.Now)
	})
}

// endpointOf is a person's email endpoint, made if they have an address and none yet.
func (w *work) endpointOf(person int64) (int64, error) {
	var email sql.NullString
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT email FROM person WHERE id = ?`, person).Scan(&email); err != nil || !email.Valid {
		return 0, base.Ignore(err, sql.ErrNoRows)
	}
	id, _, _, err := w.address(email.String, "")
	if err == nil {
		err = w.Exec(`UPDATE endpoint SET person_id = ? WHERE id = ? AND user_id IS NULL`, person, id)
	}
	return id, err
}

// eventSteps sends an event made or changed here to its owner's calendar, when they have one
// connected: one the calendar itself brought in, or a booking that sends its own, is not sent back.
func (e *Engine) eventSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	if ch.Viewer.Does("calendar", "booking") {
		return nil
	}
	var connected int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id WHERE m.kind = 'personal' AND m.is_active = 1 AND n.state = 'connected'
		AND g.kind <> 'imap' AND m.user_id = coalesce(?, (SELECT owner_id FROM record WHERE id = ?))`, ch.Values["owner_id"], ch.ID).Scan(&connected); err != nil || connected == 0 {
		return err
	}
	return e.Queue(ctx, tx, "push_event", fmt.Sprint(ch.ID), e.Now())
}

// pushEvent puts an event on its owner's calendar, or changes it there, asking for a link to
// the meeting when it is a meeting without one.
func (e *Engine) pushEvent(ctx context.Context, j *base.Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	j.Done = true
	_, err := e.push(ctx, id, "")
	var wait *base.RateLimited
	if errors.As(err, &wait) {
		j.Done, j.Next = false, e.Now().Add(wait.After)
		return nil
	}
	if err != nil {
		j.Done = false
	}
	return err
}

// push sends an event to its owner's calendar and answers the link to its meeting. meeting
// asks for one of a kind ("meet", "teams"); "" asks for the calendar's own when the event is
// a meeting.
func (e *Engine) push(ctx context.Context, id int64, meeting string) (string, error) {
	var ev CalEvent
	var start, end, kind string
	var owner sql.NullInt64
	var url, who, page sql.NullString
	var gone sql.NullString
	err := e.DB().QueryRowContext(ctx, `SELECT r.owner_id, r.deleted_at, x.subject, coalesce(x.description, ''), coalesce(x.location, ''), x.start_at, x.end_at, x.is_all_day, coalesce(x.type, ''), x.meeting_url,
		(SELECT email FROM person WHERE id = x.who_id), (SELECT meeting FROM booking_page WHERE id = x.booking_page_id) FROM event x JOIN record r ON r.id = x.id WHERE x.id = ?`, id).Scan(&owner, &gone, &ev.Subject, &ev.Description, &ev.Location,
		&start, &end, &ev.AllDay, &kind, &url, &who, &page)
	if err == sql.ErrNoRows || err == nil && (!owner.Valid || gone.Valid) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	ev.Start, ev.End, ev.MeetingURL = instant(start), instant(end), url.String
	var box int64
	if err := e.DB().QueryRowContext(ctx, theirCalendar, owner.Int64).Scan(&box); err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}
	b, err := e.BoxOf(ctx, box, "personal")
	if err != nil || b == nil {
		return "", err
	}
	if who.Valid {
		ev.Attendees = append(ev.Attendees, who.String)
	}
	if err := base.Each(ctx, e.DB(), `SELECT ep.address FROM event_attendee a JOIN endpoint ep ON ep.id = a.endpoint_id WHERE a.event_id = ? AND ep.kind = 'email'`, []any{id}, func(rows *sql.Rows) error {
		var a string
		err := rows.Scan(&a)
		if !slices.Contains(ev.Attendees, a) {
			ev.Attendees = append(ev.Attendees, a)
		}
		return err
	}); err != nil {
		return "", err
	}
	switch {
	case meeting == "" && page.Valid:
		// A booking gets the link its page offers and no other: a page of No link, or Zoom's, asks the calendar for none.
		meeting = cmp.Or(map[string]string{"meet": "meet", "teams": "teams"}[page.String], "none")
	case meeting == "" && kind == "Meeting" && ev.MeetingURL == "":
		meeting = map[string]string{"google": "meet", "microsoft": "teams", "standin": "meet"}[b.System]
	}
	ev.Meeting = meeting
	prefix := eventRef(b, "")
	var had string
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT substr(ref, ?) FROM external_ref WHERE record_id = ? AND ref LIKE ? || '%'`, len(prefix)+1, id, prefix).Scan(&had), sql.ErrNoRows); err != nil {
		return "", err
	}
	ev.ID = had
	cal, err := e.openCalendar(ctx, b)
	if err != nil {
		return "", err
	}
	got, err := cal.Put(ctx, ev)
	if err != nil {
		return "", err
	}
	return got.MeetingURL, e.write(ctx, &base.Viewer{ID: owner.Int64, Admin: true, Through: "calendar", Doing: "calendar"}, func(w *work) error {
		if had == "" {
			if err := w.Exec(`INSERT INTO external_ref (ref, record_id, url, seen_at) VALUES (?, ?, nullif(?, ''), ?) ON CONFLICT DO NOTHING`, eventRef(b, got.ID), id, base.Cut(got.URL, 2000), w.Now); err != nil {
				return err
			}
		}
		if got.MeetingURL != "" && got.MeetingURL != ev.MeetingURL {
			return w.Update("event", id, map[string]any{"meeting_url": base.Cut(got.MeetingURL, 2000)}, nil)
		}
		return nil
	})
}

// cancelled takes an event put in the bin off its owner's calendar; one restored meanwhile
// stays.
func (e *Engine) cancelled(ctx context.Context, j *base.Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	var gone sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT deleted_at FROM record WHERE id = ?`, id).Scan(&gone); err != nil && err != sql.ErrNoRows {
		return err
	}
	j.Done = true
	if !gone.Valid {
		return nil
	}
	err := e.cancelEvent(ctx, id)
	var wait *base.RateLimited
	if errors.As(err, &wait) {
		j.Done, j.Next = false, e.Now().Add(wait.After)
		return nil
	}
	j.Done = err == nil
	return err
}

// cancelEvent takes an event off its owner's calendar.
func (e *Engine) cancelEvent(ctx context.Context, id int64) error {
	var ref string
	var box int64
	err := e.DB().QueryRowContext(ctx, `SELECT x.ref, m.id FROM external_ref x JOIN mailbox m ON x.ref LIKE '%:' || m.id || ':event:%' WHERE x.record_id = ? LIMIT 1`, id).Scan(&ref, &box)
	if err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return err
	}
	b, err := e.BoxOf(ctx, box, "personal")
	if err != nil || b == nil {
		return err
	}
	cal, err := e.openCalendar(ctx, b)
	if err != nil {
		return err
	}
	return cal.Cancel(ctx, strings.TrimPrefix(ref, eventRef(b, "")))
}

// busy is when a person is taken between two times: their calendar's busy time, and the
// events they have here that are busy.
func (e *Engine) busy(ctx context.Context, user int64, from, to time.Time) ([][2]time.Time, error) {
	var out [][2]time.Time
	if err := base.Each(ctx, e.DB(), `SELECT x.start_at, x.end_at FROM event x JOIN record r ON r.id = x.id WHERE r.owner_id = ? AND r.deleted_at IS NULL AND x.show_as = 'busy'
		AND x.start_at < ? AND x.end_at > ?`, []any{user, to.UTC().Format(base.Stamp), from.UTC().Format(base.Stamp)}, func(rows *sql.Rows) error {
		var s, t string
		err := rows.Scan(&s, &t)
		out = append(out, [2]time.Time{instant(s), instant(t)})
		return err
	}); err != nil {
		return nil, err
	}
	var box int64
	if err := e.DB().QueryRowContext(ctx, theirCalendar, user).Scan(&box); err == sql.ErrNoRows {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	b, err := e.BoxOf(ctx, box, "personal")
	if err != nil || b == nil {
		return out, err
	}
	cal, err := e.openCalendar(ctx, b)
	if err != nil {
		return nil, err
	}
	taken, err := cal.Busy(ctx, from, to)
	return append(out, taken...), err
}
