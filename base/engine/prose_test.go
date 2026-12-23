package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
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
	t.Parallel()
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
		"live pages": func(v *Viewer) string { return map[bool]string{true: "keel"}[e.Sees(ctx, v, Event{"activity", item})] },
		"an export":  func(v *Viewer) string { return exported(t, e, v) },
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

func first[T any](v T, _ error) T { return v }
