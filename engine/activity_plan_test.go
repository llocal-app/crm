package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

var builders = regexp.MustCompile(`^[cp][0-9]+( |$)`)

// seedTalk adds to seed's file what a few years of a busy team's activity would leave:
// 100,000 conversations and 300,000 items, each thread put on a deal and so on its account,
// two in three matched to a contact as well, with 200,000 participants; one deal has 3,000
// threads, 9,000 items, and its account with it. Then 100,000 tasks (2,000 on that deal),
// 20,000 events, 100,000 changes of stage, 100,000 notifications, 50,000 tags on accounts,
// 20,000 follows and 10,000 files.
func seedTalk(t testing.TB, e *Engine) {
	t.Helper()
	stage := e.Catalog().objects["opportunity"].byName["stage_id"].ID
	stamped := `strftime('%Y-%m-%dT%H:%M:%SZ', 1700000000 + i * 211, 'unixepoch')`
	for _, statement := range []string{
		`CREATE TABLE n AS WITH RECURSIVE s(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM s WHERE i < 300000) SELECT i, ` + stamped + ` AS at FROM s`,
		`INSERT INTO endpoint (id, kind, address, person_id) SELECT i, 'email', 'dana' || i || '@acme.example', 110000 + i FROM n WHERE i <= 20000`,
		`INSERT INTO conversation (id, kind, item_count, last_item_at, created_at) SELECT i, CASE i % 3 WHEN 0 THEN 'note' WHEN 1 THEN 'call' ELSE 'email' END, 3, at, at FROM n WHERE i <= 100000`,
		`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) SELECT i, CASE WHEN i <= 3000 THEN 140001 ELSE 140001 + i % 20000 END, 'put', at FROM n WHERE i <= 100000`,
		`INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at)
			SELECT l.conversation_id, o.account_id, 'account', o.id, l.created_at FROM conversation_link l JOIN opportunity o ON o.id = l.record_id WHERE o.account_id IS NOT NULL`,
		`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) SELECT i, 110001 + i % 20000, 'participant', at FROM n WHERE i <= 100000 AND i % 3 > 0`,
		`INSERT INTO item (id, conversation_id, kind, direction, occurred_at, created_by, created_at, body)
			SELECT i, 1 + (i - 1) / 3, CASE ((i - 1) / 3 + 1) % 3 WHEN 0 THEN 'note' WHEN 1 THEN 'call' ELSE 'email' END, CASE WHEN ((i - 1) / 3 + 1) % 3 > 0 THEN 'in' END, at, 1 + i % 50, at, 'words ' || i FROM n`,
		`INSERT INTO participant (item_id, endpoint_id, role) SELECT i, 1 + ((i - 1) / 3 + 1) % 20000, 'from' FROM n WHERE ((i - 1) / 3 + 1) % 3 > 0`,
		`INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT 600000 + i, 18, 'Task ' || i, 1 + i % 50, at, at FROM n WHERE i <= 100000`,
		`INSERT INTO task (id, subject, what_id, who_id, account_id, due_date, status, completed_at, reminder_at)
			SELECT 600000 + i, 'Task ' || i, CASE WHEN i <= 2000 THEN 140001 ELSE 140001 + i % 20000 END, 110001 + i % 20000, 1000 + (CASE WHEN i <= 2000 THEN 1 ELSE 1 + i % 20000 END) * 5,
			date('2025-06-01', (i % 700) || ' days'), CASE WHEN i % 3 = 0 THEN 'Completed' ELSE 'Not Started' END, CASE WHEN i % 3 = 0 THEN at END,
			CASE WHEN i % 10 = 1 THEN strftime('%Y-%m-%dT09:00:00Z', date('2025-06-01', (i % 700) || ' days')) END FROM n WHERE i <= 100000`,
		`INSERT INTO record_link (record_id, related_id) SELECT 600000 + i, 110001 + (i * 7) % 20000 FROM n WHERE i <= 10000`,
		`INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT 800000 + i, 23, 'Meeting ' || i, 1 + i % 50, at, at FROM n WHERE i <= 20000`,
		`INSERT INTO event (id, subject, start_at, end_at, what_id, account_id) SELECT 800000 + i, 'Meeting ' || i, strftime('%Y-%m-%dT%H:00:00Z', 1750000000 + i * 3000, 'unixepoch'),
			strftime('%Y-%m-%dT%H:00:00Z', 1750003600 + i * 3000, 'unixepoch'), 140001 + i % 20000, 1000 + (1 + i % 20000) * 5 FROM n WHERE i <= 20000`,
		fmt.Sprintf(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) SELECT 140001 + i %% 20000, %d, '1', '2', at, 1 + i %% 50 FROM n WHERE i <= 100000`, stage),
		`INSERT INTO notification (user_id, kind, record_id, actor_id, created_at, read_at) SELECT 1 + i % 50, 'followed', 140001 + i % 20000, 1, at, CASE WHEN i % 4 > 0 THEN at END FROM n WHERE i <= 100000`,
		`INSERT INTO tag (id, name) SELECT i, 'tag ' || i FROM n WHERE i <= 50`,
		`INSERT INTO record_tag (record_id, tag_id) SELECT 1000 + i, 1 + i % 50 FROM n WHERE i <= 50000`,
		`INSERT INTO follower (record_id, user_id) SELECT 140001 + i % 20000, 1 + i % 50 FROM n WHERE i <= 20000`,
		`INSERT INTO file (record_id, name, sha256, size, media_type, created_at) SELECT 1000 + i, 'file ' || i, printf('%064x', i), 100, 'text/plain', at FROM n WHERE i <= 10000`,
		`DROP TABLE n`,
		`PRAGMA optimize = 0x10002`,
	} {
		if _, err := e.db.Exec(statement); err != nil {
			t.Fatalf("%v: %.200s", err, statement)
		}
	}
}

// What activities ask of a file the size above, pinned to the index that answers each, and
// held under a time: a timeline's page, on a busy record and an ordinary one, as a Manager
// and as a rep; what is next; the views of tasks; a month's calendar; the bell; and the rest.
func TestActivityPlansOnALargeFile(t *testing.T) {
	if testing.Short() {
		t.Skip("it makes a file of 150,000 records and 300,000 items")
	}
	e := start(t)
	began := time.Now()
	seed(t, e)
	seedTalk(t, e)
	t.Logf("seeded in %s", time.Since(began).Round(time.Millisecond))
	c := e.Catalog()
	at(e, "2026-12-05T12:00:00Z")
	manager := &Viewer{ID: 2, Roles: []string{"manager"}, Teams: []int64{1, 3}, Mates: []int64{7, 12, 17, 22, 27}}
	rep := &Viewer{ID: 3, Roles: []string{"sales"}, Teams: []int64{2}}
	everyKind := func(string) bool { return true }
	past := func(v *Viewer, object string, id int64, later bool, own ...bool) func() (string, []any) {
		return func() (string, []any) {
			var cursor []any
			if later {
				line := must(e.Timeline(ctx, v, object, id, nil, "", 50))(t)
				raw, _ := base64.RawURLEncoding.DecodeString(line.After)
				json.Unmarshal(raw, &cursor)
				cursor[2] = int64(cursor[2].(float64))
			}
			return e.pastSQL(c, v, c.objects[object], id, everyKind, cursor, 50, len(own) > 0)
		}
	}
	list := func(v *Viewer, q Query) func() (string, []any) {
		return func() (string, []any) {
			l, err := e.listSQL(c, v, q)
			ok(t, err)
			return l.query, l.args
		}
	}
	tasks := func(v *Viewer, view, whose string) func() (string, []any) {
		q, err := e.tasksQuery(ctx, v, view, whose)
		ok(t, err)
		return list(v, q)
	}
	calendar := func(v *Viewer, view, whose string) func() (string, []any) {
		q, _, err := e.calendarQuery(ctx, v, view, "2026-02-14", whose)
		ok(t, err)
		return list(v, q)
	}
	var page []int64
	for i := int64(0); i < 50; i++ {
		page = append(page, 3*i+1)
	}
	_, _, items := erasing(110001)
	const fast, busy = 10 * time.Millisecond, 60 * time.Millisecond
	// Each person has 2,000 tasks here, most people far fewer.
	const views = 25 * time.Millisecond
	for _, shape := range []struct {
		name  string
		build func() (string, []any)
		index string
		most  time.Duration
	}{
		{"a busy deal's timeline, as an Admin", past(ana, "opportunity", 140001, false), "conversation_link_record, item_conversation, task_what, task_who, task_account, record_link_related, event_what, field_history_record", busy},
		{"a busy deal's timeline, as a Manager", past(manager, "opportunity", 140001, false), "conversation_link_record, item_conversation, field_history_record", busy},
		{"its next page", past(manager, "opportunity", 140001, true), "conversation_link_record, item_conversation, field_history_record", busy},
		{"a busy account's timeline", past(manager, "account", 1005, false), "conversation_link_record, item_conversation, task_account", busy},
		{"a busy account's own timeline", past(manager, "account", 1005, false, true), "conversation_link_record, item_conversation, task_what", busy},
		{"an ordinary deal's timeline", past(manager, "opportunity", 145000, false), "conversation_link_record, item_conversation, field_history_record", fast},
		{"an ordinary deal's timeline, as a rep", past(rep, "opportunity", 145002, false), "conversation_link_record, item_conversation", fast},
		{"a contact's timeline", past(rep, "contact", 110500, false), "conversation_link_record, item_conversation, task_who", fast},
		{"a busy deal's open tasks", func() (string, []any) { return e.nextSQL(c, manager, &e.comings[0], 140001, false) }, "task_what", busy},
		{"a deal's events to come", func() (string, []any) { return e.nextSQL(c, manager, &e.comings[1], 140001, false) }, "event_what", fast},
		{"an account's own open tasks", func() (string, []any) { return e.nextSQL(c, manager, &e.comings[0], 1005, true) }, "task_what", busy},
		{"a page's items", func() (string, []any) { return e.itemsSQL(c, manager, 140001, page) }, "SEARCH l USING PRIMARY KEY", fast},
		{"whether one may read an item", func() (string, []any) { return e.hearsSQL(c, rep), []any{4} }, "", fast},
		{"my tasks today", tasks(rep, "today", "mine"), "record_owner", views},
		{"my overdue tasks", tasks(rep, "overdue", "mine"), "record_owner", views},
		{"my upcoming tasks", tasks(rep, "upcoming", "mine"), "record_owner", views},
		{"my tasks done", tasks(rep, "done", "mine"), "record_owner", views},
		{"my team's tasks today", tasks(manager, "today", "team"), "record_owner", views},
		{"my week", calendar(rep, "week", "mine"), "record_owner", fast},
		{"my team's month", calendar(manager, "month", "team"), "record_owner", fast},
		{"the bell", func() (string, []any) {
			return e.bellPageSQL(&Viewer{ID: 7}, e.bellLines(c, &Viewer{ID: 7}), 1<<62, 50)
		}, "notification_user", fast},
		{"the bell's count", func() (string, []any) {
			return e.bellSQL(&Viewer{ID: 7}, "count(*)", "notification", " AND n.read_at IS NULL")
		}, "notification_unread", fast},
		{"a record's followers", func() (string, []any) { return followersSQL, []any{140001} }, "", fast},
		{"a record's files", func() (string, []any) { return filesSQL, []any{1005} }, "file_record", fast},
		{"a list by a tag", list(manager, Query{Object: "account", Tag: "tag 7"}), "record_tag_tag", fast},
		{"what came due", func() (string, []any) {
			return dueSQL, []any{"2026-12-05T11:55:00Z", "2026-12-05T12:00:00Z", "2026-12-04", "2026-12-06"}
		}, "task_reminder, task_due", fast},
		{"what a person to be erased is on", func() (string, []any) { return items, nil }, "participant_endpoint", fast},
	} {
		query, args := shape.build()
		plan := e.plan(t, query, args)
		var times []time.Duration
		for range 15 {
			began := time.Now()
			rows, err := e.db.Query(query, args...)
			if err != nil {
				t.Fatalf("%s: %v", shape.name, err)
			}
			for rows.Next() {
			}
			rows.Close()
			times = append(times, time.Since(began))
		}
		took := median(times)
		t.Logf("%-40s %8s  %s", shape.name, took.Round(10*time.Microsecond), strings.ReplaceAll(plan, "\n", " | "))
		for _, index := range strings.Split(shape.index, ", ") {
			if !strings.Contains(plan, index) {
				t.Errorf("%s is no longer answered by %s:\n%s", shape.name, index, plan)
			}
		}
		// A test of a record that belongs to another is the builder's (c1, p1, ..): SQLite works it
		// out once, and only when a record of that object is met.
		for _, line := range strings.Split(plan, "\n") {
			// A co-routine's own rows (a page of the newest, read by an index) are not a table.
			if alias, scans := strings.CutPrefix(line, "SCAN "); scans && !strings.HasPrefix(alias, "page") && !strings.HasPrefix(alias, "lc") &&
				!strings.HasPrefix(alias, "(subquery") && !builders.MatchString(alias) && !strings.Contains(plan, "CO-ROUTINE "+alias+"\n") {
				t.Errorf("%s reads a whole table:\n%s", shape.name, plan)
			}
		}
		if took > shape.most {
			t.Errorf("%s took %s; it is to stay under %s", shape.name, took, shape.most)
		}
	}

	// Timelines as a person asks for them, a page and its hydration together.
	for _, ask := range []struct {
		object string
		id     int64
		v      *Viewer
	}{{"opportunity", 140001, manager}, {"account", 1005, manager}, {"opportunity", 145002, rep}} {
		var times []time.Duration
		var line *Timeline
		for range 15 {
			began := time.Now()
			line = must(e.Timeline(ctx, ask.v, ask.object, ask.id, nil, "", 50))(t)
			times = append(times, time.Since(began))
		}
		t.Logf("a whole timeline page of %s %d: %s, %d next and %d past", ask.object, ask.id, median(times).Round(10*time.Microsecond), len(line.Next), len(line.Past))
	}
	// Writing a note on the busy deal: its thread, its links, the account's, its followers told.
	var writes []time.Duration
	for i := range 50 {
		began := time.Now()
		must(e.LogActivity(ctx, ana, Activity{Kind: "note", Records: []int64{140001}, Body: fmt.Sprint("A note ", i)}))(t)
		writes = append(writes, time.Since(began))
	}
	t.Logf("a note written: %s", median(writes).Round(10*time.Microsecond))
	if median(writes) > 20*time.Millisecond {
		t.Errorf("a note took %s to write", median(writes))
	}
}
