package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) importRoutes(on shared) {
	on.Get("/api/setup/imports", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Imports(r.Context(), v) }))
	on.Post("/api/setup/imports", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"file_name"`
			Size int64  `json:"total_bytes"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.StartImport(r.Context(), v, in.Name, in.Size)
	}))
	on.Put("/api/setup/imports/{id}/upload", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		if err != nil || offset < 0 {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("import.offset", "Say where the piece starts, as ?offset= in bytes."))
		}
		return a.E.AddImportPiece(r.Context(), v, ID(r), offset, http.MaxBytesReader(nil, arriving{r.Body, r.Context()}, engine.ImportPieceMost+1))
	}))
	on.Get("/api/setup/imports/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.ImportMapping(r.Context(), v, ID(r)) }))
	on.Put("/api/setup/imports/{id}/mapping", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var m engine.Mapping
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
		if err := dec.Decode(&m); err != nil {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("import.mapping_json", "Send the mapping as JSON, up to 8 MB."))
		}
		return a.E.SaveImportMapping(r.Context(), v, ID(r), m)
	}))
	on.Post("/api/setup/imports/{id}/look", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var m engine.Mapping
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20)).Decode(&m); err != nil {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("import.mapping_json", "Send the mapping as JSON, up to 8 MB."))
		}
		return a.E.PreviewImportMapping(r.Context(), v, ID(r), m)
	}))
	on.Get("/api/setup/imports/{id}/owned", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.ImportOwned(r.Context(), v, ID(r), r.URL.Query().Get("person"))
	}))
	on.Put("/api/setup/imports/{id}/owners", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Person string `json:"person"`
			To     int64  `json:"to"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.HandWaiting(r.Context(), v, ID(r), in.Person, in.To)
	}))
	on.Get("/api/setup/imports/{id}/rows", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		return a.E.ImportRows(r.Context(), v, ID(r), r.URL.Query().Get("object"), after)
	}))
	on.Get("/api/setup/imports/{id}/empty-links", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.ImportEmptyLinks(r.Context(), v, ID(r))
	}))
	on.Put("/api/setup/imports/{id}/source", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Source string `json:"source"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.SetImportSource(r.Context(), v, ID(r), in.Source)
	}))
	on.Post("/api/setup/imports/{id}/retry", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Object string         `json:"source_object"`
			ID     string         `json:"source_id"`
			Values map[string]any `json:"values"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.RetryImportRow(r.Context(), v, ID(r), in.Object, in.ID, in.Values)
	}))
	on.Post("/api/setup/imports/{id}/people", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.PeopleListed(r.Context(), v, ID(r), http.MaxBytesReader(nil, r.Body, 8<<20))
	}))
	on.Post("/api/setup/imports/{id}/go", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Chosen map[string]string `json:"chosen"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.GoOn(r.Context(), v, ID(r), in.Chosen)
	}))
	on.Post("/api/setup/imports/{id}/look-again", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.LookAgain(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/imports/{id}/load", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Dry     bool            `json:"dry_run"`
			FlowsOn bool            `json:"flows_on"`
			KeepOn  []int64         `json:"keep_on"`
			Mapping *engine.Mapping `json:"mapping"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20)).Decode(&in); err != nil {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("import.mapping_json", "Send the mapping as JSON, up to 8 MB."))
		}
		if in.Dry && in.Mapping != nil {
			return a.E.TryImport(r.Context(), v, ID(r), *in.Mapping)
		}
		if err := a.E.KeepOn(r.Context(), v, ID(r), in.KeepOn); err != nil {
			return nil, err
		}
		return a.E.LoadImport(r.Context(), v, ID(r), in.Dry, in.FlowsOn)
	}))
	on.Get("/api/setup/imports/{id}/report", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		ch, err := a.E.ImportReport(r.Context(), v, ID(r))
		if err != nil || r.URL.Query().Get("samples") == "all" {
			return ch, err
		}
		short := *ch
		short.Samples = nil
		shown := map[string]bool{}
		for _, s := range ch.Samples {
			differ := slices.ContainsFunc(s.Fields, func(p engine.Pair) bool { return !p.Same })
			if differ || !shown[s.Object] {
				short.Samples, shown[s.Object] = append(short.Samples, s), true
			}
		}
		return &short, nil
	}))
	on.Post("/api/setup/imports/{id}/stop", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.StopImport(r.Context(), v, ID(r)) }))
	on.Put("/api/setup/imports/{id}/days", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			DayFirst bool `json:"day_first"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.ReadDays(r.Context(), v, ID(r), in.DayFirst)
	}))
	on.Post("/api/setup/imports/{id}/check", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.CheckImport(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/imports/{id}/undo", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.UndoImport(r.Context(), v, ID(r)) }))
	on.Delete("/api/setup/imports/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.ForgetImport(r.Context(), v, ID(r))
	}))
	on.Get("/api/setup/imports/{id}/refused.csv", a.Stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		out, err := a.sheet(v, w, r, fmt.Sprintf("import-%d-to-look-at", ID(r)))
		if err != nil {
			return err
		}
		return a.E.ImportRefused(r.Context(), v, ID(r), out)
	}))
	on.Post("/api/setup/sample", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.LoadSample(r.Context(), v) }))
	on.Post("/api/setup/sample/link", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		linked, err := a.E.LinkSample(r.Context(), v)
		return map[string]int{"linked": linked}, err
	}))
	on.Delete("/api/setup/sample", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.RemoveSample(r.Context(), v) }))
	on.Get("/api/setup/export", a.Stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		sheets := r.URL.Query().Get("as") == "csv"
		Download(w, a.Name+"-"+time.Now().UTC().Format("2006-01-02")+map[bool]string{true: "-csv"}[sheets]+".zip", "application/zip")
		return a.E.Export(r.Context(), v, w, sheets)
	}))
	on.Post("/api/setup/export", a.Stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		if err := engine.OnlyAdmin(v); err != nil {
			return err
		}
		Download(w, a.Name+"-"+time.Now().UTC().Format("2006-01-02")+".zip", "application/zip")
		return a.E.ExportWhole(r.Context(), v, w)
	}))
	on.Get("/api/setup/export/kept", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		n, err := a.E.KeptFrom(r.Context(), v)
		return map[string]int64{"kept": n}, err
	}))
	a.pullRoutes(on)
	a.importTools(on)
}

func (a *App) importTools(on shared) {
	run := "id integer: the import's id, from list_imports"
	setup := "the fields and objects its mapping made stay, and the import then says how many of each"
	if a.E.UndoesWhole() {
		setup = "what it made in Setup goes too, unless something that stays uses it"
	}
	on.Tool("GET /api/setup/imports", kit.Tool{Name: "list_imports", Title: "List the imports",
		Description: "For an Admin: every import, newest first: its file, its state (receiving, mapping, ready once a trial ran, loading, checking, done, failed, undone), how much " +
			"of the upload is in, while loading what it is doing (phase: records, links, files or setup) and how far by kind (progress.done of progress.of: records, activities, files), " +
			"stuck_job when its work gave up part-way (retry it in Setup's Work), of a pull that failed is_key_refused when the system no longer takes its key (connect again; else pull_again pulls with the key kept), " +
			"the check's line once done, the last day it can be undone, and once undone what was removed, kept, and left as it was."})
	on.Tool("POST /api/setup/imports", kit.Tool{Name: "begin_import", Title: "Begin an import",
		Description: "For an Admin: says a bundle (.zip, as docs/IMPORT.md describes it), a CSV or an Excel workbook (.xlsx) is coming, and how large it is. The file itself is sent " +
			"from Setup's Import page in 8 MB pieces, which a browser tool can drive. Refused when it would not fit on the disk. Answers the import with its id.",
		Input: Args("file_name string: the file's name, ending .zip, .csv or .xlsx", "total_bytes integer: its size in bytes")})
	on.Tool("GET /api/setup/imports/{id}", kit.Tool{Name: "import_status", Title: "Read an import and its mapping",
		Description: "For an Admin: an import's state and its mapping, mostly decided already: each object there and what it becomes here (an object, activity for items on " +
			"timelines, file for files, or nothing), each field and the field it fills (make: a custom field made for it), picklist and stage values, and each person there and who " +
			"has their records here (to 0: kept under their name until they join; is_team: a team there, matched when a team of its name is here). problem on a line is what must be " +
			"fixed before loading, and nearest, for each stage there with none here, the stage here nearest it (a value of + makes it a new stage); adds are the picklist values it " +
			"will add; no_match says a field is left out because nothing here is like it, and note second with by that another field there fills it. People are matched by email, " +
			"then by name (matched_by); a record with no owner there has none here, or is the mover's where every record has an owner. Also what it moves by kind (of: records, " +
			"activities, files), what the mapping has made in Setup (made), the disk it will take against what is free, whether a schedule runs {app}'s work (runs_by_itself: if not, it " +
			"advances only while a page of {app} is open in a browser), and what does not move (automations, reports) to rebuild.",
		Input: Args(run)})
	on.Tool("PUT /api/setup/imports/{id}/mapping", kit.Tool{Name: "map_import", Title: "Change an import's mapping",
		Description: "For an Admin: saves an import's mapping, the whole of it as import_status gives it, and makes what it says to make (custom objects and fields, picklist values). " +
			"It is kept for the source's next run. A trial is of the mapping it ran with: saving another puts the import back to be tried. Ask the person first: it changes Setup, and what " +
			"it makes there stays if the move is undone. Answers the mapping with its problems worked out again.",
		Input: Args(run, "objects objects: each {source, to, make?, label?, duplicates?: update, skip or add, fill?: replace to write the file's values over what records already here have (else only what they lack is filled), defaults?: {field: a value for those that lack one}, fields: [{source, to, make?, values?: {there: here}}]}",
			"users objects: each {source, to: a person's id here, or 0 to keep their name until they join}", "as_of? string: as import_status gave it, so that what somebody else answered since is not lost")})
	on.Tool("POST /api/setup/imports/{id}/look", kit.Tool{Name: "look_at_mapping", Title: "Look at a mapping before keeping it",
		Description: "For an Admin: works out a mapping as map_import takes it without keeping it or making anything: what it moves by kind, each line's problem, what a stage " +
			"or every record needs that nothing fills (needs), how many records of each object are here already (here). An object with suggest true has its fields matched afresh.",
		Input: Args(run, "objects objects: as map_import takes them, each with suggest? boolean", "users objects: as map_import takes them")})
	on.Tool("GET /api/setup/imports/{id}/owned", kit.Tool{Name: "import_owned", Title: "List a person's records in an import",
		Description: "For an Admin: the records a person in the other system had in an import, by name, the first hundred: what handing their records to someone here hands.",
		Input:       Args(run, "person string: their id there, a user's source in the mapping")})
	on.Tool("PUT /api/setup/imports/{id}/owners", kit.Tool{Name: "hand_waiting_records", Title: "Hand a person's records to someone here",
		Description: "For an Admin: says who somebody in the other system is here, where no email does: the mapping's users with to 0, those with like (somebody here has that name) and those " +
			"matched_by name, who may be somebody else. Before the move it is how their records will come, to 0 for nobody here; once moved, what waited under their name is that person's now. Ask the person first.",
		Input: Args(run, "person string: their id there, a user's source in the mapping", "to integer: the person here, or before the move 0 for nobody")})
	on.Tool("GET /api/setup/imports/{id}/rows", kit.Tool{Name: "import_rows", Title: "List what came across",
		Description: "For an Admin: an object's rows of an import in the file's order, a hundred at a time: each with its id there, its name, how it landed (made, updated, " +
			"unchanged, merged, skipped, refused) and the record it is here.",
		Input: Args(run, "object string: the object there, as the check names it (source)", "after? integer: the row to list after, the last row of the page before")})
	on.Tool("GET /api/setup/imports/{id}/empty-links", kit.Tool{Name: "import_empty_links", Title: "List the links an import leaves empty",
		Description: "For an Admin: the links an import, or its trial, leaves empty because what they point at doesn't come, the first hundred: each with its row " +
			"(object and id there, name), the field here and what it pointed at there.",
		Input: Args(run)})
	on.Tool("PUT /api/setup/imports/{id}/source", kit.Tool{Name: "set_import_source", Title: "Say where an export is from",
		Description: "For an Admin: of an export whose file does not say where it is from (import_status lists earlier then), says it is from the same place as an earlier " +
			"move (that move's source: its records are then found by their ids) or of its own (the source it was read as: it never finds another's). Ask the person first.",
		Input: Args(run, "source string: an earlier move's source from import_status's earlier, or the import's own")})
	on.Tool("POST /api/setup/imports/{id}/retry", kit.Tool{Name: "retry_import_row", Title: "Put a refused row right",
		Description: "For an Admin: gives a refused row of an import the values its refusal asked for (by field name here, from the check's refused fields) and tries it " +
			"again by itself: in the trial as a trial, after the move for real, where Undo removes it with the rest. Answers the check worked out again. Ask the person first.",
		Input: Args(run, "source_object string: the row's object there", "source_id string: the row's id there", "values object: each field's value")})
	on.Tool("POST /api/setup/imports/{id}/load", kit.Tool{Name: "start_import", Title: "Start an import",
		Description: "For an Admin: loads an import whose mapping has no problem left, as work done a slice at a time: dry_run true for a trial that does everything but keep what " +
			"it writes, and says what it would make, merge and skip, and why. Flows and notifications stay off while it loads unless flows_on. Refused, with what it needs, " +
			"when it would not fit on the disk. Flows a bundle brings land switched off, but for those of the trial's report (flows) that keep_on names; its outside are the addresses they and " +
			"others write to: show the person both. Follow it with list_imports, then import_report. Ask the person first.",
		Input: Args(run, "dry_run? boolean: a trial, keeping nothing", "mapping? object: with dry_run, the mapping to try, as map_import takes it: it is kept, and nothing is made in Setup until the move", "flows_on? boolean: let flows and notifications run for what it loads", "keep_on? integers: ids of the flows it brings that stay switched on")})
	on.Tool("POST /api/setup/imports/{id}/go", kit.Tool{Name: "go_on_import", Title: "Go on with a pull that waits",
		Description: "For an Admin: a pull whose import_status says is_held has read what is there and waits: its survey says who isn't here, what can't come and how large the files are. " +
			"Show the person all of it, ask what the survey asks, then send their answers. Nothing has moved yet.",
		Input: Args(run, "chosen object: each answer, by the name the survey gives its question")})
	on.Tool("POST /api/setup/imports/{id}/look-again", kit.Tool{Name: "look_again_import", Title: "Read again what a pull that waits found",
		Description: "For an Admin: has a pull that is_held read what is there from the start, as after something its survey said is in_recycle_bin was restored. It waits again with a new survey.", Input: Args(run)})
	on.Tool("POST /api/setup/imports/{id}/stop", kit.Tool{Name: "stop_import", Title: "Stop an import",
		Description: "For an Admin: stops an import, or its trial, after the slice of work it is in. What came stays, and it carries on from there when its stuck_job is retried in Setup's Work, or undo_import takes it all away.",
		Input:       Args(run)})
	on.Tool("PUT /api/setup/imports/{id}/days", kit.Tool{Name: "read_days", Title: "Say how a sheet's days are written",
		Description: "For an Admin: of a spreadsheet whose days could be read either way (a field of its mapping says is_unsure, and start_import refuses until this is said: ask the person, never guess), reads 5/12/2026 as the 5th of December (day_first true) or as May the 12th. It is read again, then mapped and tried as before.",
		Input:       Args(run, "day_first boolean: the day stands before the month")})
	on.Tool("GET /api/setup/imports/{id}/report", kit.Tool{Name: "import_report", Title: "Read an import's check",
		Description: "For an Admin: an import's check, the trial's until the move has loaded. Its line says it at a glance (\"12,418 of 12,431 records came across. 13 need a look.\"; activities, files and setup are counted apart); then " +
			"each object's count against what the source said (twice: of its updated rows, those the file holds more than once), money totals and what is open by stage on both sides, sampled records compared field by field, the people " +
			"matched, lookups left empty, how many records were changed here since (touched), and, where there are any, the first refused rows with why (refused) and what came a little otherwise (left). " +
			"Neither is there where there is none. The whole list of refused rows is Setup's CSV.",
		Input: Args(run)})
	on.Tool("POST /api/setup/imports/{id}/check", kit.Tool{Name: "check_import", Title: "Check an import again",
		Description: "For an Admin: works a loaded import's check out again from what is here now, after records were fixed.", Input: Args(run)})
	on.Tool("POST /api/setup/imports/{id}/undo", kit.Tool{Name: "undo_import", Title: "Undo an import",
		Description: "For an Admin, within 14 days of the move: removes what it made (records, items, files), as work done a slice at a time. Records a person changed or wrote " +
			"on since, and records something that stays points at, are left and counted. Records that were here before are put back as they were, unless changed here again since; " +
			setup + ". It cannot itself be undone: ask the person first.", Input: Args(run)})
	if a.E.UndoesWhole() {
		on.Get("/api/setup/imports/{id}/undo", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.UndoLeaves(r.Context(), v, ID(r)) }))
		on.Tool("GET /api/setup/imports/{id}/undo", kit.Tool{Name: "undo_leaves", Title: "See what undoing an import would leave",
			Description: "For an Admin: how many records of each object undo_import would leave, since somebody changed them or wrote on them here, or something of the company's own rests on them. " +
				"Read it to the person as you ask whether to undo.", Input: Args(run)})
	}
	on.Tool("POST /api/setup/sample", kit.Tool{Name: "load_sample_data", Title: "Load the sample data",
		Description: "For an Admin, while {app} has nothing in it yet: a small made-up company to try it with, " +
			"dated around today, every record tagged Sample, all of it the person's. While it is in, an import or a pull is refused until " +
			"remove_sample_data has taken it out. Answers the run, as list_imports gives it (kind sample): while its state is loading it is still being added, share out of 100, " +
			"and do_due_work carries it on. Ask the person first."})
	on.Tool("DELETE /api/setup/sample", kit.Tool{Name: "remove_sample_data", Title: "Remove the sample data",
		Description: "For an Admin: removes every record the sample data brought, with what was said on them, whatever was changed in them since. Records people made themselves " +
			"stay, and a link of theirs to a sample record is emptied; people and teams stay too. It takes a minute or more, a slice at a time: while list_imports says is_undoing of it, some of it is still " +
			"in the lists, and an import is refused. load_sample_data brings it back while {app} has nothing in it. Ask the person first."})
	on.Tool("DELETE /api/setup/imports/{id}", kit.Tool{Name: "forget_import", Title: "Forget an import",
		Description: "For an Admin: removes an import that has loaded nothing, with its upload and staging.", Input: Args(run)})
}
