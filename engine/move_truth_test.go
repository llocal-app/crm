package engine

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// What the move says, held to what it does: one count on every step, a state word that is the
// work being done, a trial that is of the mapping as it stands, what a mapping makes in Setup,
// what Undo leaves, and sizes and sentences in the words the screens use.

// mapped saves a run's mapping as suggested, with Old Stage given a stage of ours.
func mapped(t *testing.T, e *Engine, id int64) *base.ImportPlan {
	t.Helper()
	plan := must(e.ImportMapping(ctx, ana, id))(t)
	for i := range plan.Mapping.Objects {
		for j := range plan.Mapping.Objects[i].Fields {
			if fm := &plan.Mapping.Objects[i].Fields[j]; fm.Source == "StageName" {
				fm.Values = map[string]string{"Old Stage": "Qualification"}
			}
		}
	}
	return must(e.SaveImportMapping(ctx, ana, id, plan.Mapping))(t)
}

// One count from the mapping to the check: records are counted as records on every step, the
// activities and the file apart, and while it loads the state word is the work in hand.
func TestOneCountOnEveryStep(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	// Before anything is saved, with the projects' object still to be made, the count is already the move's.
	if first := must(e.ImportMapping(ctx, ana, r.ID))(t); first.Of != (base.Kinds{Records: 14, Activities: 2, Files: 1}) {
		t.Fatalf("as first suggested the mapping moves %+v, want 14 records, 2 activities and a file", first.Of)
	}
	plan := mapped(t, e, r.ID)
	if plan.Of != (base.Kinds{Records: 14, Activities: 2, Files: 1}) || plan.Rows != 17 {
		t.Fatalf("the mapping moves %+v of %d rows, want 14 records, 2 activities and a file", plan.Of, plan.Rows)
	}
	for _, dry := range []bool{true, false} {
		// Begun and not yet worked, nothing is done: not even what the trial before it did.
		if p := must(e.LoadImport(ctx, ana, r.ID, dry, false))(t).Progress; p == nil || p.Done != (base.Kinds{}) || p.Of != plan.Of || p.Made+p.Merged+p.Refused != 0 {
			t.Fatalf("dry %v: a load just begun says %+v is done", dry, p)
		}
		var phases []string
		for range 200 {
			run := must(e.RunOf(ctx, r.ID))(t)
			if run.State != "loading" && run.State != "checking" {
				break
			}
			p := run.Progress
			if p.Of != plan.Of {
				t.Fatalf("while it loads it counts %+v, and the mapping said %+v", p.Of, plan.Of)
			}
			if p.Done.Records > p.Of.Records || p.Done.Activities > p.Of.Activities || p.Done.Files > p.Of.Files {
				t.Fatalf("more done than there is: %+v of %+v", p.Done, p.Of)
			}
			word := run.Phase
			if run.State == "checking" {
				word = "checking"
			}
			// The word is the work: nothing says records while every record is in, nor files before them.
			switch {
			case word == "":
				t.Fatalf("a load with no word for what it is doing: %+v", run)
			case word != "records" && p.Done.Records != p.Of.Records:
				t.Fatalf("it says %s with %d of %d records in", word, p.Done.Records, p.Of.Records)
			case word == "checking" && !dry && p.Done.Files != p.Of.Files:
				t.Fatalf("it checks with %d of %d files in", p.Done.Files, p.Of.Files)
			}
			if len(phases) == 0 || phases[len(phases)-1] != word {
				phases = append(phases, word)
			}
			if more := must(e.Work(ctx))(t); !more {
				break
			}
		}
		if got := strings.Join(phases, " "); got != "records links files setup checking" {
			t.Errorf("a load's words in turn: %s", got)
		}
		run := must(e.RunOf(ctx, r.ID))(t)
		ch := run.Summary.Trial
		if !dry {
			ch = run.Summary.Check
		}
		if ch == nil || ch.Total != plan.Of.Records || ch.Came != plan.Of.Records {
			t.Fatalf("dry %v: the check counts %+v, and the mapping said %d records", dry, ch, plan.Of.Records)
		}
		var activities, files int64
		for _, o := range ch.Objects {
			switch o.Object {
			case "activity":
				activities += max(o.Said, o.Rows)
			case "file":
				files += max(o.Said, o.Rows)
			}
		}
		if activities != plan.Of.Activities || files != plan.Of.Files {
			t.Errorf("dry %v: the check has %d activities and %d files, the mapping %+v", dry, activities, files, plan.Of)
		}
		if run.Phase != "" || run.Progress != nil {
			t.Errorf("dry %v: at rest it still says %q %+v", dry, run.Phase, run.Progress)
		}
		if dry != (run.State == "ready") || !run.Tried {
			t.Errorf("dry %v: it ends %s, tried %v", dry, run.State, run.Tried)
		}
	}
}

// A file that holds fewer rows than its source said, or a line that can't be read, is said on
// the mapping, before anything is tried.
func TestTheMappingSaysWhatTheFileLacks(t *testing.T) {
	e := moving(t)
	raw := zipped{
		"manifest.json":          `{"version": 1, "source": "short:1", "users": [], "objects": [{"name": "Account", "count": 5, "fields": [{"name": "Name", "type": "text"}]}]}`,
		"objects/Account.ndjson": lines(map[string]any{"id": "1", "fields": map[string]any{"Name": "Here"}}, map[string]any{"id": "2", "fields": map[string]any{"Name": "Here too"}}) + "not a record\n",
	}.bytes(t)
	r := upload(t, e, "short.zip", raw, 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	if om := plan.Mapping.Objects[0]; om.Count != 2 || om.Said != 5 || om.Unread != 1 || plan.Of.Records != 2 {
		t.Errorf("a short file: %d rows, %d said, %d unread; %+v to move", om.Count, om.Said, om.Unread, plan.Of)
	}
}

// An object the key could not read has no fields, and the page is told an empty list, not none.
func TestAnObjectNotReadHasNoFields(t *testing.T) {
	e := moving(t)
	raw := zipped{
		"manifest.json":          `{"version": 1, "source": "short:1", "users": [], "objects": [{"name": "Account", "count": 1, "fields": [{"name": "Name", "type": "text"}]}, {"name": "products", "count": 0, "not_read": "The key may not read them."}]}`,
		"objects/Account.ndjson": lines(map[string]any{"id": "1", "fields": map[string]any{"Name": "Here"}}),
	}.bytes(t)
	r := upload(t, e, "short.zip", raw, 1<<20)
	b := must(json.Marshal(must(e.ImportMapping(ctx, ana, r.ID))(t).Mapping))(t)
	if strings.Contains(string(b), `"fields":null`) {
		t.Errorf("an object not read sends no field list: %s", b)
	}
}

// A trial is of the mapping it ran with. The same mapping saved again keeps it; another makes
// the run one to try again, and nothing still says what the old trial said.
func TestATrialIsOfItsMapping(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	if r.Tried {
		t.Error("tried before any trial")
	}
	mapped(t, e, r.ID)
	must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
	drain(t, e)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	if plan.Run.State != "ready" || !plan.Run.Tried || plan.Run.Line == "" {
		t.Fatalf("after a trial: %+v", plan.Run)
	}
	plan = must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if plan.Run.State != "ready" || !plan.Run.Tried {
		t.Fatalf("the same mapping saved again lost its trial: %+v", plan.Run)
	}
	for i := range plan.Mapping.Objects {
		if om := &plan.Mapping.Objects[i]; om.Source == "Lead" {
			om.To = ""
		}
	}
	plan = must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if plan.Run.State != "mapping" || plan.Run.Tried || plan.Run.Line != "" {
		t.Errorf("with leads left out since, it is still %s, tried %v, saying %q", plan.Run.State, plan.Run.Tried, plan.Run.Line)
	}
	_, err := e.ImportReport(ctx, ana, r.ID)
	refused(t, err, 404, "no check yet")
}

// What a mapping makes in Setup is made when it is saved, a trial's too, and is said: on the
// plan before the move, and by Undo, which leaves it; a record a run only updated, Undo puts back.
func TestWhatAMappingMakesIsSaidAndWhatUndoLeaves(t *testing.T) {
	e := moving(t)
	raw := sfBundle(t, 3, "2500000", false)
	r := upload(t, e, "salesforce.zip", raw, 1<<20)
	if plan := must(e.ImportMapping(ctx, ana, r.ID))(t); len(plan.Made) != 0 {
		t.Fatalf("made before it was saved: %+v", plan.Made)
	}
	plan := mapped(t, e, r.ID)
	var made []string
	for _, m := range plan.Made {
		made = append(made, strings.TrimSuffix(m.Object+"."+m.Field, ".")+" "+m.Label)
	}
	slices.Sort(made)
	if got := strings.Join(made, ", "); got != "account.industry Mining, account.industry Quarrying, account.tier__c Tier, project__c Projects, project__c.account__c Account, project__c.budget__c Budget" {
		t.Fatalf("the mapping made %s", got)
	}
	// Saved again, nothing is made twice.
	if again := must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t); len(again.Made) != len(plan.Made) {
		t.Errorf("saved again it made %+v", again.Made)
	}
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	first := must(e.RunOf(ctx, r.ID))(t)
	if first.Summary.Check.Touched != 0 {
		t.Errorf("a first move touched %d records that were here", first.Summary.Check.Touched)
	}

	// A second run that changes one record made by the first: it makes nothing, so its Undo
	// removes nothing, and puts the one it changed back as it was.
	changed := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2600000", false), 1<<20)
	must(e.LoadImport(ctx, ana, changed.ID, false, false))(t)
	drain(t, e)
	changed = must(e.RunOf(ctx, changed.ID))(t)
	if changed.Summary.Check.Touched != 1 {
		t.Fatalf("the second run touched %d records, want the one it updated", changed.Summary.Check.Touched)
	}
	must(e.UndoImport(ctx, ana, changed.ID))(t)
	drain(t, e)
	changed = must(e.RunOf(ctx, changed.ID))(t)
	if u := changed.Undone; u == nil || u.Removed != 0 || u.Restored != 1 || u.Touched != 0 || len(u.Made) != 0 {
		t.Errorf("Undo of a run that only updated: %+v", u)
	}
	if g := must(e.Get(ctx, ana, "account", e.countOf(t, `SELECT record_id FROM external_ref WHERE ref = 'salesforce:00Dtest:Account:001A'`), []string{"annual_revenue"}))(t); g["annual_revenue"] != int64(250000000) {
		t.Errorf("Undo left what the run changed: %v", g)
	}

	// Undo of the first removes its records and says what it made in Setup is still there;
	// a field removed since is no longer named.
	ok(t, e.RemoveField(ctx, ana, "account", "tier__c"))
	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	first = must(e.RunOf(ctx, r.ID))(t)
	u := first.Undone
	if u == nil || u.Removed == 0 || len(u.Made) != 3 || slices.ContainsFunc(u.Made, func(m base.Made) bool { return m.Field == "tier__c" }) {
		t.Fatalf("Undo of the first: %+v", u)
	}
	if e.Catalog().ByName["project__c"] == nil {
		t.Error("Undo removed the object the mapping made, which it says stays")
	}
}

// A size is written here as the screens write one, so a sentence and a figure agree.
func TestSizesReadAsTheScreenWritesThem(t *testing.T) {
	for n, want := range map[int64]string{0: "0 bytes", 999: "999 bytes", 1000: "1.0 KB", 1536: "1.5 KB", 64 << 20: "67 MB", 9_400_000_000: "9.4 GB", 20_000_000_000: "20 GB", 312_000_000: "312 MB"} {
		if got := base.Bytes(n); got != want {
			t.Errorf("%d bytes reads %q, want %q", n, got, want)
		}
	}
}

// The room a move is said to take is the move's: three accounts are not sixty megabytes.
func TestTheEstimateIsOfTheMove(t *testing.T) {
	e := moving(t)
	small := upload(t, e, "accounts.csv", []byte("Account Name\nGranite Works\nLakeside Diner\nHarbor Grill\n"), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, small.ID))(t)
	if plan.Need <= 0 || plan.Need > 16<<10 {
		t.Errorf("three accounts are said to take %s", base.Bytes(plan.Need))
	}
	var csv strings.Builder
	csv.WriteString("Account Name,Website\n")
	for i := range 2000 {
		fmt.Fprintf(&csv, "Account %d,https://example.com/%d\n", i, i)
	}
	large := upload(t, e, "accounts.csv", []byte(csv.String()), 1<<20)
	if more := must(e.ImportMapping(ctx, ana, large.ID))(t); more.Need < 100*plan.Need {
		t.Errorf("two thousand accounts take %s, three %s", base.Bytes(more.Need), base.Bytes(plan.Need))
	}
}

// A sheet that holds a person twice makes one record, and says the second row is the first
// again: it is never counted with the rows that updated what was here before, so what the
// check says was updated is what Undo says it leaves.
func TestARowTwiceInAFileIsSaidSo(t *testing.T) {
	e := moving(t)
	before := upload(t, e, "contacts.csv", []byte("First Name,Last Name,Email\nDana,Reyes,dana@granite.example\n"), 1<<20)
	must(e.LoadImport(ctx, ana, before.ID, false, false))(t)
	drain(t, e)
	r := upload(t, e, "contacts.csv", []byte("First Name,Last Name,Email,Phone\nDana,Reyes,dana@granite.example,555-0100\nRosa,Lind,rosa@tidewater.example,555-0177\nRosa,Lind,ROSA@tidewater.example,555-0178\n"), 1<<20)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	r = must(e.RunOf(ctx, r.ID))(t)
	ch := r.Summary.Check
	if len(ch.Objects) != 1 {
		t.Fatalf("the check counts %+v", ch.Objects)
	}
	if o := ch.Objects[0]; o.Made != 1 || o.Updated != 2 || o.Twice != 1 || o.TwiceJoined != 0 || ch.Touched != 1 {
		t.Fatalf("made %d, updated %d of which %d a row again, touched %d here before: want 1, 2, 1 and 1", o.Made, o.Updated, o.Twice, ch.Touched)
	}
	// The row is named where rows that joined another are listed, with why.
	if len(ch.Merged) != 1 || ch.Merged[0].Name != "Rosa Lind" || !strings.HasPrefix(ch.Merged[0].Note, "In the file more than once") {
		t.Errorf("the rows that joined another are listed as %+v", ch.Merged)
	}
	stage := must(e.Staging(r.ID, false))(t)
	var note string
	ok(t, stage.QueryRow(`SELECT note FROM import_row WHERE state = 'updated' ORDER BY id DESC LIMIT 1`).Scan(&note))
	stage.Close()
	if !strings.HasPrefix(note, "In the file more than once: one record with Rosa Lind") {
		t.Errorf("the second Rosa says %q", note)
	}
	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	if u := must(e.RunOf(ctx, r.ID))(t).Undone; u == nil || u.Removed != 1 || u.Restored != 1 {
		t.Errorf("Undo removed and put back %+v, want the one record it made removed and the one it updated put back", u)
	}

	// The same in an export, where a person in the file twice is joined, not updated: one
	// word for it, whichever way the row landed.
	export := upload(t, e, "export.zip", zipped{"Contact.csv": "\"Id\",\"FirstName\",\"LastName\",\"Email\"\n\"003A\",\"Lou\",\"Park\",\"lou@harbor.example\"\n\"003B\",\"Lou\",\"Park\",\"LOU@harbor.example\"\n"}.bytes(t), 1<<20)
	must(e.LoadImport(ctx, ana, export.ID, false, false))(t)
	drain(t, e)
	ch = must(e.RunOf(ctx, export.ID))(t).Summary.Check
	if o := ch.Objects[0]; o.Made != 1 || o.Merged != 1 || o.Twice != 1 || o.TwiceJoined != 1 || ch.Touched != 0 {
		t.Errorf("an export's person twice: made %d, joined %d, of which %d in the file twice (%d joined), touched %d here before", o.Made, o.Merged, o.Twice, o.TwiceJoined, ch.Touched)
	}
	if len(ch.Merged) != 1 || !strings.HasPrefix(ch.Merged[0].Note, "In the file more than once, with one email") {
		t.Errorf("the export's second Lou is listed as %+v", ch.Merged)
	}
}

// A file's column of ids is not said to be left out: it fills no field, and every record
// keeps it as its id there, which is what a second run finds it by.
func TestAnIdColumnIsSaidToBeKept(t *testing.T) {
	e := moving(t)
	export := upload(t, e, "export.zip", zipped{"Account.csv": "\"Id\",\"Name\",\"Fax\"\n\"001A\",\"Granite Works\",\"555-0101\"\n"}.bytes(t), 1<<20)
	fields := must(e.ImportMapping(ctx, ana, export.ID))(t).Mapping.Objects[0].Fields
	if id := fields[0]; id.To != "" || id.Note != "id" || id.NoMatch {
		t.Errorf("the export's Id maps as %+v, want no field, and said to be kept as the id", id)
	}
	if slices.ContainsFunc(fields[1:], func(fm base.FieldMap) bool { return fm.Note == "id" }) {
		t.Errorf("a column that is not the id is said to be it: %+v", fields)
	}
	// A sheet's id column an Admin takes out of the fields is still each row's id.
	sheet := upload(t, e, "accounts.csv", []byte("Record ID,Account Name\n17,Granite Works\n"), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, sheet.ID))(t)
	plan.Mapping.Objects[0].Fields[0].To, plan.Mapping.Objects[0].Fields[0].Make = "", false
	if id := must(e.SaveImportMapping(ctx, ana, sheet.ID, plan.Mapping))(t).Mapping.Objects[0].Fields[0]; id.Note != "id" || id.NoMatch {
		t.Errorf("the sheet's id column, taken out of the fields, maps as %+v", id)
	}
}

// What is wrong with a mapping is said of fields and objects by what people call them, never
// by the name another system's API gives them.
func TestAMappingsProblemsAreInPeoplesWords(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	for i := range plan.Mapping.Objects {
		om := &plan.Mapping.Objects[i]
		if om.Source == "Account" {
			om.To, om.Make = "", false // left out, with projects pointing at it
		}
		if om.Source == "Opportunity" {
			for j := range om.Fields {
				if om.Fields[j].Source == "CloseDate" {
					om.Fields[j].To = "amount"
				}
			}
		}
	}
	plan = must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	var said []string
	for _, om := range plan.Mapping.Objects {
		for _, fm := range om.Fields {
			if fm.Problem != "" {
				said = append(said, fm.Problem)
			}
		}
	}
	all := strings.Join(said, " | ")
	for _, want := range []string{"Amount fills it too: pick one.", "It points at Account, which is left out"} {
		if !strings.Contains(all, want) {
			t.Errorf("the problems don't say %q: %s", want, all)
		}
	}
	for _, never := range []string{"CloseDate", "StageName", "Account__c", "__c"} {
		if strings.Contains(all, never) {
			t.Errorf("a problem names %s: %s", never, all)
		}
	}
	_, err := e.LoadImport(ctx, ana, r.ID, true, false)
	if err == nil || strings.Contains(err.Error(), "__c") || strings.Contains(err.Error(), "Opportunity.") {
		t.Errorf("the refusal to load: %v", err)
	}
}

// A team there is no person: it is not counted among the people matched, and the mapping says
// whether a team of its name is here.
func TestATeamThereIsNotAPerson(t *testing.T) {
	e := moving(t)
	var team string
	if err := e.DB().QueryRow(`SELECT name FROM _group ORDER BY id LIMIT 1`).Scan(&team); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{"version": 1, "source": "desk:1", "users": []map[string]any{
		{"id": "u1", "name": "Ana Ortiz", "email": "ana@northwind.example"}, {"id": "g1", "name": team, "is_team": true}, {"id": "g2", "name": "Night shift", "is_team": true}},
		"objects": []map[string]any{{"name": "Account", "count": 1, "fields": []map[string]any{{"name": "Name", "type": "text"}}}}}
	raw, _ := json.Marshal(manifest)
	r := upload(t, e, "desk.zip", zipped{"manifest.json": string(raw), "objects/Account.ndjson": lines(map[string]any{"id": "1", "fields": map[string]any{"Name": "Granite Works"}, "owner": "u1"})}.bytes(t), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	u := plan.Mapping.Users
	if len(u) != 3 || u[0].Team || !u[1].Team || !u[1].Matched || u[1].To != 0 || !u[2].Team || u[2].Matched {
		t.Fatalf("the people and teams there: %+v", u)
	}
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	if ch := must(e.ImportReport(ctx, ana, r.ID))(t); ch.Owners.Of != 1 || ch.Owners.Matched != 1 {
		t.Errorf("people matched: %+v, want the one person", ch.Owners)
	}
}

// A load whose work gave up says so, with the job to try again: it never goes on looking busy.
func TestALoadThatStoppedSaysSo(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	mapped(t, e, r.ID)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	if run := must(e.RunOf(ctx, r.ID))(t); run.StuckJob != 0 {
		t.Fatalf("stuck before it began: %+v", run)
	}
	if _, err := e.DB().Exec(`UPDATE job SET failed_at = ?, error = 'the disk was full' WHERE kind = 'import_load' AND about = ?`, e.Stamp(), fmt.Sprint(r.ID)); err != nil {
		t.Fatal(err)
	}
	run := must(e.RunOf(ctx, r.ID))(t)
	if run.StuckJob == 0 || run.State != "loading" {
		t.Fatalf("a load whose job gave up: %+v", run)
	}
	ok(t, e.RetryJob(ctx, ana, run.StuckJob))
	drain(t, e)
	if run = must(e.RunOf(ctx, r.ID))(t); run.State != "done" || run.StuckJob != 0 {
		t.Errorf("tried again it ends %s, stuck %d", run.State, run.StuckJob)
	}
}

// A sampled record's link is shown by the name of what it points at there, beside the name
// here: its id there is kept apart, for whoever needs it.
func TestASampledLinkIsNamed(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	mapped(t, e, r.ID)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	ch := must(e.ImportReport(ctx, ana, r.ID))(t)
	var seen bool
	for _, s := range ch.Samples {
		for _, p := range s.Fields {
			if s.Source == "Contact" && s.ID == "003B" && p.Field == "account_id" {
				seen = true
				if p.There != "Granite Works" || p.ThereID != "001A" || p.Here != "Granite Works" || !p.Same {
					t.Errorf("Dana's account, there and here: %+v", p)
				}
			}
		}
	}
	if !seen {
		t.Error("Dana wasn't sampled with her account")
	}
}

// A run that failed says where: one that could not be read never looks like a move that stopped.
func TestAFailureSaysWhereItStopped(t *testing.T) {
	e := moving(t)
	unread := upload(t, e, "broken.zip", zipped{"manifest.json": `{"version": 1, "source": "northwind"}`, "objects/Account.ndjson": "{}\n"}.bytes(t), 1<<20)
	if unread.State != "failed" || unread.FailedIn != "receiving" {
		t.Errorf("a bundle that can't be read: %s, failed in %q: %s", unread.State, unread.FailedIn, unread.Error)
	}
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	mapped(t, e, r.ID)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	if _, err := e.DB().Exec(`DELETE FROM import_mapping`); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if more, _ := e.Work(ctx); !more {
			break
		}
	}
	if r = must(e.RunOf(ctx, r.ID))(t); r.State != "failed" || r.FailedIn != "loading" {
		t.Errorf("a load that lost its mapping: %s, failed in %q", r.State, r.FailedIn)
	}
}

// A zip that is neither a bundle nor Salesforce's export is refused with what to do, in words
// for whoever dropped it, not for whoever writes bundles.
func TestAWrongZipSaysWhatToDo(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "export.zip", zipped{"Export/Account.csv": "\"Id\",\"Name\"\n\"001\",\"Granite Works\"\n"}.bytes(t), 1<<20)
	if r.State != "failed" || !strings.Contains(r.Error, "zip the files themselves, not the folder") || strings.Contains(r.Error, "manifest") || strings.Contains(r.Error, ".md") {
		t.Errorf("a folder of CSV files, zipped: %s: %s", r.State, r.Error)
	}
}

// Counting again is of what is here now; once the move's working copy is gone it says so,
// and that the check stands, rather than telling anyone to upload a file.
func TestCountingAgainSaysWhenItNoLongerCan(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1<<20)
	mapped(t, e, r.ID)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	first := must(e.ImportReport(ctx, ana, r.ID))(t)
	ok(t, e.Delete(ctx, ana, "lead", e.countOf(t, `SELECT record_id FROM external_ref WHERE ref = 'salesforce:00Dtest:Lead:00QB'`)))
	again := must(e.CheckImport(ctx, ana, r.ID))(t)
	if again.Came != first.Came-1 || again.Look != first.Look+1 {
		t.Errorf("with a lead deleted since, counted again: %d came and %d to look at, from %d and %d", again.Came, again.Look, first.Came, first.Look)
	}
	e.DropStaging(r.ID)
	_, err := e.CheckImport(ctx, ana, r.ID)
	refused(t, err, 400, "can no longer be counted again")
	if got := must(e.ImportReport(ctx, ana, r.ID))(t); got.Came != again.Came {
		t.Error("the check no longer stands once it can't be counted again")
	}
}
