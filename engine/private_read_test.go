package engine

import (
	"encoding/json"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// A meeting marked private is its owner's: anyone else learns only that the time is taken, on
// the calendar, and nothing of it by any other road, nor may they change it. An Admin reading
// the CRM as a role sees it, as one who holds the role, reads none of that person's private
// meetings or mail.
func TestWhatIsPrivateStaysItsOwners(t *testing.T) {
	e := start(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Diaz", "account_id": acme}))(t)
	day := e.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	dentist := must(e.Create(ctx, ben, "event", map[string]any{"subject": "Dentistmark", "location": "Main St clinic", "start_at": day + "T15:00:00Z", "end_at": day + "T16:00:00Z",
		"is_private": true, "what_id": acme, "who_id": dana}))(t)
	must(e.Create(ctx, ben, "event", map[string]any{"subject": "Open meeting", "start_at": day + "T17:00:00Z", "end_at": day + "T18:00:00Z", "what_id": acme}))(t)
	if _, err := e.Get(ctx, ben, "event", dentist, []string{"subject", "location"}); err != nil {
		t.Fatalf("Ben reads his own private meeting: %v", err)
	}
	// Ben's private mail on Dana.
	var thread int64
	ok(t, e.DB().QueryRowContext(ctx, `INSERT INTO conversation (kind, subject, private_user_id, last_item_at) VALUES ('email', 'Personal', ?, ?) RETURNING id`, ben.ID, day+"T10:00:00Z").Scan(&thread))
	_, err := e.DB().ExecContext(ctx, `INSERT INTO item (conversation_id, kind, direction, occurred_at, body) VALUES (?, 'email', 'in', ?, 'Privatemark: my salary is 90k.')`, thread, day+"T10:00:00Z")
	ok(t, err)
	_, err = e.DB().ExecContext(ctx, `INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (?, ?, 'participant')`, thread, dana)
	ok(t, err)
	if text := timeline(t, e, ben, dana); !strings.Contains(text, "Privatemark") || !strings.Contains(text, "Dentistmark") {
		t.Fatalf("Ben's own timeline lacks his private thread or meeting: the test proves nothing: %s", text)
	}

	asRole := &base.Viewer{ID: ben.ID, Name: ben.Name, Roles: []string{"sales"}, Teams: ben.Teams, AsRole: true}
	for _, v := range []*base.Viewer{cy, asRole} {
		if _, err := e.Get(ctx, v, "event", dentist, nil); err == nil {
			t.Errorf("%s reads Ben's private meeting by its id", v.Name)
		}
		if err := e.Update(ctx, v, "event", dentist, map[string]any{"subject": "Mine now"}, nil); err == nil {
			t.Errorf("%s changed Ben's private meeting", v.Name)
		}
		found := must(e.List(ctx, v, base.Query{Object: "event", Fields: []string{"subject", "location"}}))(t)
		hits := must(e.Find(ctx, v, "Dentistmark", "", false, 20))(t)
		raw, _ := json.Marshal([]any{found, hits, timeline(t, e, v, acme), timeline(t, e, v, dana)})
		if text := string(raw); strings.Contains(text, "Dentistmark") || strings.Contains(text, "Main St") || strings.Contains(text, "Privatemark") || !strings.Contains(text, "Open meeting") {
			t.Errorf("%s reads Ben's private meeting or mail: %s", v.Name, text)
		}
	}
	// On the calendar the time is taken, and nothing more.
	for _, v := range []*base.Viewer{ben, asRole} {
		cal := must(e.Calendar(ctx, v, "week", day, "mine", ""))(t)
		raw, _ := json.Marshal(cal.Records)
		if text := string(raw); strings.Contains(text, "Dentistmark") != (v == ben) || !strings.Contains(text, "Busy") && v != ben {
			t.Errorf("%s's calendar: %s", v.Name, text)
		}
	}
}

func timeline(t *testing.T, e *Engine, v *base.Viewer, id int64) string {
	t.Helper()
	got, err := e.Timeline(ctx, v, e.objectOf(ctx, id), id, nil, "", 50)
	if err != nil {
		return err.Error()
	}
	raw, _ := json.Marshal(got)
	return string(raw)
}
