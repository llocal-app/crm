package engine

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/define"
)

func logged() define.App {
	app := harbor
	app.Objects = append([]define.Object{}, harbor.Objects...)
	boat := &app.Objects[1]
	boat.Fields = append(append([]define.Field{}, boat.Fields...), define.RichText("log", "Log").Searched().Tracked())
	return app
}

func exported(t *testing.T, e *Engine, v *Viewer) string {
	t.Helper()
	var out bytes.Buffer
	if err := e.Export(context.Background(), v, &out, false); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range z.File {
		r, _ := f.Open()
		io.Copy(&all, r)
	}
	return all.String()
}

func asJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestARichField(t *testing.T) {
	t.Parallel()
	e, ctx := newApp(t)(logged()), context.Background()
	ada, _ := e.People(ctx, 1)
	agent := *ada
	agent.Through = "Helper"
	boat, err := e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8})
	if err != nil {
		t.Fatal(err)
	}
	word := func(text, marks string) string {
		return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"` + marks + `}]}]}`
	}
	var last any
	for _, c := range []struct {
		in             any
		stored, reads  string
		finds, refused string
	}{
		{"Hauled *out*\nand scraped", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hauled "},{"type":"text","text":"out","marks":[{"type":"em"}]},{"type":"hardBreak"},{"type":"text","text":"and scraped"}]}]}`, "Hauled *out*\\\nand scraped", "scraped", ""},
		{json.RawMessage(word("Caulked", `,"marks":[{"type":"strong","attrs":{"onclick":"x"}}]`)), word("Caulked", `,"marks":[{"type":"strong"}]`), "**Caulked**", "caulked", ""},
		{"<p>Primed <b>twice</b></p>", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Primed "},{"type":"text","text":"twice","marks":[{"type":"strong"}]}]}]}`, "Primed **twice**", "primed", ""},
		{json.RawMessage(word("x", `,"marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]`)), "", "", "", "Log can't be read"},
		{"  ", "null", "", "", ""},
		{"See [@Nobody](mention:99)", "", "", "", "Mention someone who may open"},
	} {
		sent := map[string]any{"log": c.in}
		if raw, is := c.in.(json.RawMessage); is {
			var doc any
			json.Unmarshal(raw, &doc)
			sent["log"] = doc
		}
		if err := e.Update(ctx, ada, "boat", boat, sent, map[string]any{"log": last}); c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: %v", c.in, err)
			}
			continue
		} else if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		person, _ := e.Get(ctx, ada, "boat", boat, []string{"log"})
		helper, _ := e.Get(ctx, &agent, "boat", boat, []string{"log"})
		if last = person["log"]; asJSON(last) != c.stored {
			t.Errorf("%s is stored as %s", c.in, asJSON(last))
		}
		if c.finds == "" {
			continue
		}
		if helper["log"] != c.reads {
			t.Errorf("%s: an agent reads %q", c.in, helper["log"])
		}
		if page, err := e.List(ctx, ada, Query{Object: "boat", Words: c.finds}); err != nil || len(page.Records) != 1 {
			t.Errorf("%q finds %v, %v", c.finds, page, err)
		}
		if page, err := e.List(ctx, ada, Query{Object: "boat", Filters: []Filter{{Field: "log", Op: "contains", Value: "paragraph"}}}); err != nil || len(page.Records) != 0 {
			t.Errorf("its shape is found as its words: %v, %v", page, err)
		}
		if raw, _ := json.Marshal(c.reads); !strings.Contains(exported(t, e, ada), string(raw)) {
			t.Errorf("%s isn't exported as %s", c.in, raw)
		}
		if err := e.Update(ctx, &agent, "boat", boat, map[string]any{"log": helper["log"]}, map[string]any{"log": helper["log"]}); err != nil {
			t.Errorf("what an agent read is not what it was: %v", err)
		}
		if err := e.Update(ctx, ada, "boat", boat, map[string]any{"log": "Mine"}, map[string]any{"log": "What was there before"}); err == nil || !strings.Contains(err.Error(), "changed while you were editing") {
			t.Errorf("a change over someone else's: %v", err)
		}
	}
	// What was kept as HTML before there were documents.
	if _, err := e.db.Exec(`UPDATE boat SET log = '<p>Old <i>log</i></p>'`); err != nil {
		t.Fatal(err)
	}
	if old, _ := e.Get(ctx, &agent, "boat", boat, []string{"log"}); old["log"] != "Old *log*" {
		t.Errorf("an old value reads %v", old["log"])
	}
}

func TestANoteKeptToATeam(t *testing.T) {
	for _, what := range []string{"a note", "a reply"} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			keptToATeam(t, what == "a reply")
		})
	}
}

func keptToATeam(t *testing.T, reply bool) {
	e, ctx := newApp(t)(harbor, func(e *Engine) { e.KeptTo(Teams, Roles(map[string]string{"captain": "Captains"})) }), context.Background()
	teams := map[int64][]int64{1: {1}, 2: {1}, 3: nil}
	e.People = func(_ context.Context, id int64) (*Viewer, error) {
		return &Viewer{ID: id, Name: map[int64]string{1: "Ada", 2: "Bo", 3: "Cal"}[id], Admin: true, Roles: []string{"hand"}, Teams: teams[id]}, nil
	}
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	cal, _ := e.People(ctx, 3)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'y', 'Yard'), (2, 'o', 'Office'); INSERT INTO _user_group VALUES (1, 1), (2, 1)`)
	must(err)
	boat, err := e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8})
	must(err)
	_, err = e.db.Exec(`INSERT INTO follower (record_id, user_id) VALUES (?1, 2), (?1, 3)`, boat)
	must(err)
	picture, err := e.DraftFile(ctx, ada, "boat", boat, "rot.png", strings.NewReader("\x89PNG\r\n\x1a\nrot"))
	must(err)
	if files, _ := e.Files(ctx, ada, "boat", boat); len(files) != 0 {
		t.Errorf("a draft's picture is listed: %v", files)
	}
	if _, _, err := e.File(ctx, bo, picture.ID); err == nil {
		t.Error("a draft's picture opens for someone else")
	}
	note := Note{Records: []int64{boat}, Subject: "The keel", Audience: "team:1", Body: Prose(fmt.Sprintf("**Rot** in the keel, [@Yard](mention:team-1)\n\n![rot.png](file:%d)", picture.ID))}
	for what, n := range map[string]Note{
		"a team she isn't in":    {Records: note.Records, Body: "x", Audience: "team:2"},
		"a role she hasn't":      {Records: note.Records, Body: "x", Audience: "role:captain"},
		"naming one it's not to": {Records: note.Records, Body: "x [@Cal](mention:3)", Audience: "team:1"},
	} {
		if _, err := e.WriteNote(ctx, ada, n); err == nil {
			t.Errorf("a note kept to %s was written", what)
		}
	}
	if reply {
		note.Answers, err = e.WriteNote(ctx, bo, Note{Records: note.Records, Body: "What of her hull?", Audience: "team:1"})
		must(err)
		note.Subject, note.Audience = "", ""
	}
	item, err := e.WriteNote(ctx, ada, note)
	must(err)
	must(e.React(ctx, bo, item, "👍", true))
	if err := e.React(ctx, cal, item, "👍", true); err == nil {
		t.Error("someone it isn't kept to marked it")
	}

	roads := map[string]func(v *Viewer) string{
		"its timeline": func(v *Viewer) string { all, _ := e.Timeline(ctx, v, "boat", boat, nil, "", 0); return asJSON(all) },
		"search":       func(v *Viewer) string { hits, _ := e.Find(ctx, v, "keel", "", false, 20); return asJSON(hits) },
		"a report": func(v *Viewer) string {
			rows, _ := e.ReportRows(ctx, v, Report{Object: "activity", Columns: []string{"subject"}}, nil, nil, "", 0)
			return strings.ReplaceAll(asJSON(rows), `"_object":"activity"`, "keel")
		},
		"its page": func(v *Viewer) string {
			page, _ := e.ItemPage(ctx, v, item)
			return strings.ReplaceAll(page, "/o/boat", "keel")
		},
		"live pages": func(v *Viewer) string {
			return map[bool]string{true: "keel"}[e.Sees(ctx, v, Event{Object: "activity", ID: item})]
		},
		"an export": func(v *Viewer) string { return exported(t, e, v) },
		"its files": func(v *Viewer) string {
			files, _ := e.Files(ctx, v, "boat", boat)
			return strings.ReplaceAll(asJSON(files), "rot.png", "keel")
		},
		"its file": func(v *Viewer) string {
			_, f, err := e.File(ctx, v, picture.ID)
			if err == nil {
				f.Close()
			}
			return map[bool]string{true: "keel"}[err == nil]
		},
		"how many files there are": func(v *Viewer) string {
			page, _ := e.List(ctx, v, Query{Object: "boat", Filters: []Filter{{"files.count", ">", 0}}})
			return map[bool]string{true: "keel"}[len(page.Records) > 0]
		},
		"what is new": func(v *Viewer) string {
			lately, _ := e.saidLately(ctx, v, map[int64]Hit{boat: {}}, 0)
			return asJSON(lately)
		},
		"the bell": func(v *Viewer) string {
			all, _, _ := e.Bell(ctx, v, 0, 0)
			return map[bool]string{true: "keel"}[len(all) > 0]
		},
	}
	for road, reads := range roads {
		for _, c := range []struct {
			v    *Viewer
			sees bool
		}{{ada, road != "the bell"}, {bo, true}, {cal, false}} {
			if got := reads(c.v); strings.Contains(got, "keel") != c.sees {
				t.Errorf("%s, for %s: %.300s", road, c.v.Name, got)
			}
		}
	}
	line, err := e.Timeline(ctx, bo, "boat", boat, []string{"note"}, "", 0)
	must(err)
	for _, want := range []string{`"audience":{"key":"team:1","name":"Yard"}`, `"reactions":[{"emoji":"👍","people":[{"id":2,"name":"Bo"}]}]`, `"body":"Rot in the keel, @Yard\n\nrot.png"`, `"type":"media"`} {
		if got := asJSON(line.Past); !strings.Contains(got, want) {
			t.Errorf("the note is %s; want %s", got, want)
		}
	}

	must(e.DeleteActivity(ctx, ada, item))
	for road, got := range map[string]any{"the bin": first(e.BinnedActivities(ctx, cal)), "its files once deleted": first(e.Files(ctx, cal, "boat", boat)), "restoring it": e.RestoreActivity(ctx, cal, item) == nil, "removing its picture": e.RemoveFile(ctx, cal, picture.ID) == nil} {
		if text := asJSON(got); strings.Contains(text, "keel") || strings.Contains(text, "rot") || text == "true" {
			t.Errorf("%s, for Cal: %s", road, text)
		}
	}
	must(e.RestoreActivity(ctx, ada, item))
	if files, _ := e.Files(ctx, bo, "boat", boat); len(files) != 1 {
		t.Errorf("its picture came back as %v", files)
	}
}

// A reply stands under the note it answers, one level deep, and is that note's in who reads it, whatever becomes of either.
func TestReplies(t *testing.T) {
	t.Parallel()
	e, ctx := newApp(t)(harbor, func(e *Engine) { e.KeptTo(Teams) }), context.Background()
	teams := map[int64][]int64{1: {1}, 2: {1}, 3: nil}
	person := func(id int64) *Viewer {
		return &Viewer{ID: id, Name: map[int64]string{1: "Ada", 2: "Bo", 3: "Cal"}[id], Admin: true, Roles: []string{"hand"}, Teams: teams[id]}
	}
	e.People = func(_ context.Context, id int64) (*Viewer, error) { return person(id), nil }
	if _, err := e.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'y', 'Yard'); INSERT INTO _user_group VALUES (1, 1), (2, 1)`); err != nil {
		t.Fatal(err)
	}
	boat := first(e.Create(ctx, person(1), "boat", map[string]any{"name": "Tern", "length": 8}))
	other := first(e.Create(ctx, person(1), "boat", map[string]any{"name": "Gull", "length": 6}))
	ids := map[string]int64{}
	write := func(who int64, words, answers string, more ...string) error {
		at := 10 * len(ids)
		if words == "Between" {
			at = 5
		}
		n := Note{Records: []int64{boat}, Body: Prose(words), Answers: ids[answers], OccurredAt: fmt.Sprintf("2026-12-09T09:%02d:00Z", at)}
		if len(more) > 0 {
			n.Audience = more[0]
		}
		id, err := e.WriteNote(ctx, person(who), n)
		if err == nil {
			ids[words] = id
		}
		return err
	}
	reads := func(who int64) string {
		var out []string
		for _, one := range first(e.Timeline(ctx, person(who), "boat", boat, []string{"note"}, "", 0)).Past {
			said := cmp.Or(Str(one["body"]), "gone")
			replies, _ := one["replies"].([]map[string]any)
			for _, r := range replies {
				said += " < " + Str(r["body"])
			}
			out = append(out, said)
		}
		return strings.Join(out, "; ")
	}
	yard, wider := "team:1", Edit{Audience: new(string)}
	for _, step := range []struct {
		does string
		do   func() error
		want string // what it is refused with, or, after a colon, what Bo and Cal read then
	}{
		{"a note to the yard", func() error { return write(1, "Rot", "", yard) }, ": Rot | "},
		{"answered", func() error { return write(2, "Where", "Rot") }, ": Rot < Where | "},
		{"and the answer answered", func() error { return write(1, "Aft", "Where", yard) }, ": Rot < Where < Aft | "},
		{"by someone it isn't kept to", func() error { return write(3, "What rot", "Rot") }, "isn't yours to see"},
		{"kept to others than it is", func() error { return write(1, "All hands", "Rot", "user:1") }, "from what it answers"},
		{"on another boat", func() error {
			return second(e.WriteNote(ctx, person(1), Note{Records: []int64{other}, Body: "Here", Answers: ids["Rot"]}))
		}, "no such activity"},
		{"a reply opened wider", func() error { return e.ChangeActivity(ctx, person(2), ids["Where"], wider) }, "from what it answers"},
		{"the note opened, and its replies with it", func() error { return e.ChangeActivity(ctx, person(1), ids["Rot"], wider) }, ": Rot < Where < Aft | Rot < Where < Aft"},
		{"and kept again", func() error { return e.ChangeActivity(ctx, person(1), ids["Rot"], Edit{Audience: &yard}) }, ": Rot < Where < Aft | "},
		{"whoever answered it leaves the yard", func() error { teams[2] = nil; return nil }, ":  | "},
		{"and is back", func() error { teams[2] = []int64{1}; return nil }, ": Rot < Where < Aft | "},
		{"the note goes, and its replies stay where it was", func() error {
			return errors.Join(write(3, "Between", ""), e.DeleteActivity(ctx, person(1), ids["Rot"]))
		}, ": Between; gone < Where < Aft | Between"},
		{"it comes back to them", func() error {
			return errors.Join(e.DeleteActivity(ctx, person(3), ids["Between"]), e.RestoreActivity(ctx, person(1), ids["Rot"]))
		}, ": Rot < Where < Aft | "},
		{"all of it goes", func() error {
			return errors.Join(e.DeleteActivity(ctx, person(1), ids["Rot"]), e.DeleteActivity(ctx, person(1), ids["Aft"]), e.DeleteActivity(ctx, person(2), ids["Where"]))
		}, ":  | "},
		{"and is kept to them in the bin", func() error {
			if all := asJSON(first(e.BinnedActivities(ctx, person(3)))); strings.Contains(all, "Rot") || strings.Contains(all, "Aft") || strings.Contains(all, "Where") {
				return fmt.Errorf("Cal reads %s", all)
			}
			return e.RestoreActivity(ctx, person(3), ids["Rot"])
		}, "isn't in the Recycle Bin"},
		{"the first of them back, kept as it was", func() error { return e.RestoreActivity(ctx, person(1), ids["Rot"]) }, ": Rot | "},
		{"and a reply, to its place", func() error { return e.RestoreActivity(ctx, person(1), ids["Aft"]) }, ": Rot < Aft | "},
	} {
		err := step.do()
		if after, fine := strings.CutPrefix(step.want, ": "); fine && err == nil {
			if got := reads(2) + " | " + reads(3); got != after {
				t.Errorf("%s: %s; want %s", step.does, got, after)
			}
		} else if fine || err == nil || !strings.Contains(err.Error(), step.want) {
			t.Errorf("%s: %v; want %s", step.does, err, step.want)
		}
	}
}

func first[T any](v T, _ error) T { return v }

func second[T any](_ T, err error) error { return err }

// Bo sees no berth but the open one. What a note or a field says of the other is only what kind of thing it is.
func TestARecordMentioned(t *testing.T) {
	t.Parallel()
	e, ctx := newApp(t)(logged(), func(e *Engine) {
		e.Trait("berth", Trait{Sign: "#"})
		e.Scope("berth", func(s *Select, rec string, _ Act) string {
			if s.Viewer().ID == 1 {
				return ""
			}
			return fmt.Sprintf("%s.name LIKE 'open%%'", rec)
		})
	}), context.Background()
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	open := first(e.Create(ctx, ada, "berth", map[string]any{"name": "open-water"}))
	shut := first(e.Create(ctx, ada, "berth", map[string]any{"name": "takeover"}))
	boat := first(e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8, "log": fmt.Sprintf("Moved to [x](mention:record-%d)", shut)}))
	item, err := e.WriteNote(ctx, ada, Note{Records: []int64{boat}, Body: Prose(fmt.Sprintf("Ask in [#open](mention:record-%d) or [#x](mention:record-%d), not [#y](mention:record-9999)", open, shut))})
	if err != nil {
		t.Fatal(err)
	}
	roads := map[string]func(v *Viewer) string{
		"the timeline of an agent": func(v *Viewer) string {
			as := *v
			as.Through = "Helper"
			return Str(first(e.Timeline(ctx, &as, "boat", boat, []string{"note"}, "", 0)).Past[0]["body"])
		},
		"a field, to an agent": func(v *Viewer) string {
			as := *v
			as.Through = "Helper"
			return Str(first(e.Get(ctx, &as, "boat", boat, []string{"log"}))["log"])
		},
		"search":      func(v *Viewer) string { return first(e.Find(ctx, v, "ask", "", false, 20))[0].Said.Excerpt },
		"what is new": func(v *Viewer) string { return first(e.saidLately(ctx, v, map[int64]Hit{boat: {}}, 0))[0].Said },
		"names": func(v *Viewer) string {
			return asJSON(first(e.Names(ctx, v, []string{fmt.Sprint("record-", open), fmt.Sprint("record-", shut), "record-9999"})))
		},
		"found by its name": func(v *Viewer) string {
			return fmt.Sprint(len(first(e.Find(ctx, v, "ask open", "", false, 20))), len(first(e.Find(ctx, v, "takeov", "boat", false, 20))))
		},
	}
	read := func(what string, v *Viewer, name, hidden, found string) {
		t.Helper()
		for road, want := range map[string]string{
			"the timeline of an agent": fmt.Sprintf("Ask in [#open-water](mention:record-%d) or [%s](mention:record-%d), not [something deleted](mention:record-9999)", open, name, shut),
			"a field, to an agent":     fmt.Sprintf("Moved to [%s](mention:record-%d)", name, shut),
			"search":                   "Ask in #open-water or " + name + ", not something deleted",
			"what is new":              "Ask in #open-water or " + name + ", not something deleted",
			"names":                    fmt.Sprintf(`{"record-%d":{"name":"#open-water","link":"/o/berth/%d"},"record-%d":%s}`, open, open, shut, hidden),
			"found by its name":        found,
		} {
			if got := roads[road](v); got != want {
				t.Errorf("%s, %s, reads\n %s\nnot %s", what, road, got, want)
			}
		}
	}
	read("Ada", ada, "#takeover", fmt.Sprintf(`{"name":"#takeover","link":"/o/berth/%d"}`, shut), "1 1")
	read("Bo", bo, "a private berth", `{"name":"","kind":"Berth"}`, "1 0")
	if err := e.Update(ctx, ada, "berth", shut, map[string]any{"name": "Merger"}, nil); err != nil {
		t.Fatal(err)
	}
	read("Ada, once it is renamed", ada, "#Merger", fmt.Sprintf(`{"name":"#Merger","link":"/o/berth/%d"}`, shut), "1 0")
	var kept string
	if err := e.db.QueryRow(`SELECT body || doc FROM item WHERE id = ?`, item).Scan(&kept); err != nil || strings.Contains(kept, "takeover") || strings.Contains(kept, "open") || !strings.Contains(kept, "Ask in #berth or #berth") {
		t.Errorf("it is kept as %s, %v", kept, err)
	}
	if out := exported(t, e, ada); !strings.Contains(out, fmt.Sprintf(`or [#Merger](mention:record-%d)`, shut)) {
		t.Error("an export lacks it")
	}
}
