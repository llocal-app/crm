package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// The move, in and out, for an Admin: an upload sent in pieces that carries on where it was,
// its mapping, a trial, the load, its check and Undo; and the export of everything.
func importRoutes(app *kit.App, a *api) {
	app.Get("/api/setup/imports", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Imports(r.Context(), v) }))
	app.Post("/api/setup/imports", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"file_name"`
			Size int64  `json:"total_bytes"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.StartImport(r.Context(), v, in.Name, in.Size)
	}))
	// A piece is the request's body, at ?offset= from the start of the file.
	app.Put("/api/setup/imports/{id}/upload", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		if err != nil || offset < 0 {
			return nil, &engine.Error{Status: http.StatusBadRequest, Text: "Say where the piece starts, as ?offset= in bytes."}
		}
		return a.e.AddImportPiece(r.Context(), v, id(r), offset, http.MaxBytesReader(nil, r.Body, engine.ImportPieceMost+1))
	}))
	app.Get("/api/setup/imports/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.ImportMapping(r.Context(), v, id(r)) }))
	app.Put("/api/setup/imports/{id}/mapping", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var m engine.Mapping
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
		if err := dec.Decode(&m); err != nil {
			return nil, &engine.Error{Status: http.StatusBadRequest, Text: "Send the mapping as JSON, up to 8 MB."}
		}
		return a.e.SaveImportMapping(r.Context(), v, id(r), m)
	}))
	// The mapping as the page holds it, worked out and kept nowhere: what it moves, what is red.
	app.Post("/api/setup/imports/{id}/look", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var m engine.Mapping
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20)).Decode(&m); err != nil {
			return nil, &engine.Error{Status: http.StatusBadRequest, Text: "Send the mapping as JSON, up to 8 MB."}
		}
		return a.e.PreviewImportMapping(r.Context(), v, id(r), m)
	}))
	// Whose records a person there had, by name: ?person= their id there.
	app.Get("/api/setup/imports/{id}/owned", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.e.ImportOwned(r.Context(), v, id(r), r.URL.Query().Get("person"))
	}))
	// A person there who isn't here, handed to someone who is: in the mapping, and once moved,
	// their records that waited.
	app.Put("/api/setup/imports/{id}/owners", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Person string `json:"person"`
			To     int64  `json:"to"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.HandWaiting(r.Context(), v, id(r), in.Person, in.To)
	}))
	// What came across of an object there, row by row: ?object=, and ?after= the last row seen.
	app.Get("/api/setup/imports/{id}/rows", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		return a.e.ImportRows(r.Context(), v, id(r), r.URL.Query().Get("object"), after)
	}))
	// The links a move or its trial leaves empty, each by its row, its field and what it pointed at.
	app.Get("/api/setup/imports/{id}/empty-links", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.e.ImportEmptyLinks(r.Context(), v, id(r))
	}))
	// Whose an export that does not say its org is: an earlier move's source, or its own.
	app.Put("/api/setup/imports/{id}/source", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Source string `json:"source"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SetImportSource(r.Context(), v, id(r), in.Source)
	}))
	// A refused row put right and tried again by itself.
	app.Post("/api/setup/imports/{id}/retry", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Object string         `json:"source_object"`
			ID     string         `json:"source_id"`
			Values map[string]any `json:"values"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.RetryImportRow(r.Context(), v, id(r), in.Object, in.ID, in.Values)
	}))
	app.Post("/api/setup/imports/{id}/load", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Dry     bool `json:"dry_run"`
			FlowsOn bool `json:"flows_on"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.LoadImport(r.Context(), v, id(r), in.Dry, in.FlowsOn)
	}))
	// The check, with every sample when ?samples=all (the screen's), else with those that
	// differ and one an object: what an agent can take in.
	app.Get("/api/setup/imports/{id}/report", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		ch, err := a.e.ImportReport(r.Context(), v, id(r))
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
	app.Post("/api/setup/imports/{id}/check", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.CheckImport(r.Context(), v, id(r)) }))
	app.Post("/api/setup/imports/{id}/undo", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.UndoImport(r.Context(), v, id(r)) }))
	app.Delete("/api/setup/imports/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.ForgetImport(r.Context(), v, id(r))
	}))
	app.Get("/api/setup/imports/{id}/refused.csv", a.stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="import-%d-to-look-at.csv"`, id(r)))
		return a.e.ImportRefused(r.Context(), v, id(r), w)
	}))
	// The sample company, in with one press and out with one: a move of a bundle the CRM writes
	// for the day, worked through before the answer.
	app.Post("/api/setup/sample", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.LoadSample(r.Context(), v) }))
	app.Delete("/api/setup/sample", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.RemoveSample(r.Context(), v) }))
	// Everything the company has: ?as=csv for a zip of CSV files, else the bundle.
	app.Get("/api/setup/export", a.stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		sheets := r.URL.Query().Get("as") == "csv"
		name := "crm-" + time.Now().UTC().Format("2006-01-02")
		if sheets {
			name += "-csv"
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.zip"`)
		return a.e.Export(r.Context(), v, w, sheets)
	}))
}

// stream makes a route of a function that writes its own answer: a download. A refusal
// before anything is written is said as any other; once bytes have gone, a failure can only
// cut the download short, and is in the log.
func (a *api) stream(do func(*engine.Viewer, http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.people.viewer(r)
		if err == nil && v == nil {
			err = &engine.Error{Status: http.StatusUnauthorized, Text: "Sign in to use the CRM."}
		}
		out := &started{ResponseWriter: w}
		if err == nil {
			err = do(v, out, r)
		}
		var refusal *engine.Error
		switch {
		case err == nil:
		case out.wrote:
			failed(httpNoBody{}, r, err, false)
		case errors.As(err, &refusal):
			http.Error(w, refusal.Error(), refusal.Status)
		default:
			failed(w, r, err, v != nil && v.Admin)
		}
	}
}

// started notes whether a download has begun.
type started struct {
	http.ResponseWriter
	wrote bool
}

func (s *started) Write(p []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(p)
}

func (s *started) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// httpNoBody takes the sentence a failure would have answered, once the answer has begun.
type httpNoBody struct{}

func (httpNoBody) Header() http.Header         { return http.Header{} }
func (httpNoBody) Write(p []byte) (int, error) { return len(p), nil }
func (httpNoBody) WriteHeader(int)             {}

func importTools(app *kit.App) {
	run := "id integer: the import's id, from list_imports"
	app.Tool("GET /api/setup/imports", kit.Tool{Name: "list_imports", Title: "List the imports",
		Description: "For an Admin: every import, newest first: its file, its state (receiving, mapping, ready once a trial ran, loading, checking, done, failed, undone), how much " +
			"of the upload is in, while loading what it is doing (phase: records, links, files or setup) and how far by kind (progress.done of progress.of: records, activities, files), " +
			"stuck_job when its work gave up part-way (retry it in Setup's Work), of a pull that failed is_key_refused when the system no longer takes its key (connect again; else pull_again pulls with the key kept), " +
			"the check's line once done, the last day it can be undone, and once undone what was removed, kept, and left as it was."})
	app.Tool("POST /api/setup/imports", kit.Tool{Name: "begin_import", Title: "Begin an import",
		Description: "For an Admin: says a bundle (.zip, as docs/IMPORT.md describes it), a CSV or an Excel workbook (.xlsx) is coming, and how large it is. The file itself is sent " +
			"from Setup's Import page in 8 MB pieces, which a browser tool can drive. Refused when it would not fit on the disk. Answers the import with its id.",
		Input: args("file_name string: the file's name, ending .zip, .csv or .xlsx", "total_bytes integer: its size in bytes")})
	app.Tool("GET /api/setup/imports/{id}", kit.Tool{Name: "import_status", Title: "Read an import and its mapping",
		Description: "For an Admin: an import's state and its mapping, mostly decided already: each object there and what it becomes here (an object, activity for items on " +
			"timelines, file for files, or nothing), each field and the field it fills (make: a custom field made for it), picklist and stage values, and each person there and who " +
			"has their records here (to 0: kept under their name until they join; is_team: a team there, matched when a team of its name is here). problem on a line is what must be " +
			"fixed before loading, and nearest, for each stage there with none here, the stage here nearest it (a value of + makes it a new stage); adds are the picklist values it " +
			"will add; no_match says a field is left out because nothing here is like it, and note second with by that another field there fills it. People are matched by email, " +
			"then by name (matched_by); a record with no owner there is the mover's. Also what it moves by kind (of: records, " +
			"activities, files), what the mapping has made in Setup (made), the disk it will take against what is free, whether a schedule runs the CRM's work (runs_by_itself: if not, it " +
			"advances only while a page of the CRM is open), and what does not move (automations, reports) to rebuild.",
		Input: args(run)})
	app.Tool("PUT /api/setup/imports/{id}/mapping", kit.Tool{Name: "map_import", Title: "Change an import's mapping",
		Description: "For an Admin: saves an import's mapping, the whole of it as import_status gives it, and makes what it says to make (custom objects and fields, picklist values). " +
			"It is kept for the source's next run. A trial is of the mapping it ran with: saving another puts the import back to be tried. Ask the person first: it changes Setup, and what " +
			"it makes there stays if the move is undone. Answers the mapping with its problems worked out again.",
		Input: args(run, "objects objects: each {source, to, make?, label?, duplicates?: update, skip or add, fill?: replace to write the file's values over what records already here have (else only what they lack is filled), defaults?: {field: a value for those that lack one}, fields: [{source, to, make?, values?: {there: here}}]}",
			"users objects: each {source, to: a person's id here, or 0 to keep their name until they join}")})
	app.Tool("POST /api/setup/imports/{id}/look", kit.Tool{Name: "look_at_mapping", Title: "Look at a mapping before keeping it",
		Description: "For an Admin: works out a mapping as map_import takes it without keeping it or making anything: what it moves by kind, each line's problem, what a stage " +
			"or every record needs that nothing fills (needs), how many records of each object are here already (here). An object with suggest true has its fields matched afresh.",
		Input: args(run, "objects objects: as map_import takes them, each with suggest? boolean", "users objects: as map_import takes them")})
	app.Tool("GET /api/setup/imports/{id}/owned", kit.Tool{Name: "import_owned", Title: "List a person's records in an import",
		Description: "For an Admin: the records a person in the other system had in an import, by name, the first hundred: what handing their records to someone here hands.",
		Input:       args(run, "person string: their id there, a user's source in the mapping")})
	app.Tool("PUT /api/setup/imports/{id}/owners", kit.Tool{Name: "hand_waiting_records", Title: "Hand a person's records to someone here",
		Description: "For an Admin: a person in the other system who isn't here (the mapping's users with to 0, or the check's people not matched) has their records handed " +
			"to a person here: the mapping keeps it for the next pull, and once moved, what waited under their name is that person's now. Ask the person first.",
		Input: args(run, "person string: their id there, a user's source in the mapping", "to integer: the person here")})
	app.Tool("GET /api/setup/imports/{id}/rows", kit.Tool{Name: "import_rows", Title: "List what came across",
		Description: "For an Admin: an object's rows of an import in the file's order, a hundred at a time: each with its id there, its name, how it landed (made, updated, " +
			"unchanged, merged, skipped, refused) and the record it is here.",
		Input: args(run, "object string: the object there, as the check names it (source)", "after? integer: the row to list after, the last row of the page before")})
	app.Tool("GET /api/setup/imports/{id}/empty-links", kit.Tool{Name: "import_empty_links", Title: "List the links an import leaves empty",
		Description: "For an Admin: the links an import, or its trial, leaves empty because what they point at doesn't come, the first hundred: each with its row " +
			"(object and id there, name), the field here and what it pointed at there.",
		Input: args(run)})
	app.Tool("PUT /api/setup/imports/{id}/source", kit.Tool{Name: "set_import_source", Title: "Say whose a Data Export is",
		Description: "For an Admin: of a Salesforce Data Export whose file does not say which org it is (import_status lists earlier then), says it is from the same Salesforce as an earlier " +
			"move (that move's source: its records are then found by their ids) or of its own (the source it was read as: it never finds another's). Ask the person first.",
		Input: args(run, "source string: an earlier move's source from import_status's earlier, or the import's own")})
	app.Tool("POST /api/setup/imports/{id}/retry", kit.Tool{Name: "retry_import_row", Title: "Put a refused row right",
		Description: "For an Admin: gives a refused row of an import the values its refusal asked for (by field name here, from the check's refused fields) and tries it " +
			"again by itself: in the trial as a trial, after the move for real, where Undo removes it with the rest. Answers the check worked out again. Ask the person first.",
		Input: args(run, "source_object string: the row's object there", "source_id string: the row's id there", "values object: each field's value")})
	app.Tool("POST /api/setup/imports/{id}/load", kit.Tool{Name: "start_import", Title: "Start an import",
		Description: "For an Admin: loads an import whose mapping has no problem left, as work done a slice at a time: dry_run true for a trial that does everything but keep what " +
			"it writes, and says what it would make, merge and skip, and why. Flows and notifications stay off while it loads unless flows_on. Refused, with what it needs, " +
			"when it would not fit on the disk. Follow it with list_imports, then import_report. Ask the person first.",
		Input: args(run, "dry_run? boolean: a trial, keeping nothing", "flows_on? boolean: let flows and notifications run for what it loads")})
	app.Tool("GET /api/setup/imports/{id}/report", kit.Tool{Name: "import_report", Title: "Read an import's check",
		Description: "For an Admin: an import's check, the trial's until the move has loaded. Its line says it at a glance (\"12,418 of 12,431 records came across. 13 need a look.\"; activities, files and setup are counted apart); then " +
			"each object's count against what the source said (twice: of its updated rows, those the file holds more than once), money totals and the open pipeline by stage on both sides, sampled records compared field by field, the people " +
			"matched, lookups left empty, and the first refused rows with why. The whole list of refused rows is Setup's CSV.",
		Input: args(run)})
	app.Tool("POST /api/setup/imports/{id}/check", kit.Tool{Name: "check_import", Title: "Check an import again",
		Description: "For an Admin: works a loaded import's check out again from what is here now, after records were fixed.", Input: args(run)})
	app.Tool("POST /api/setup/imports/{id}/undo", kit.Tool{Name: "undo_import", Title: "Undo an import",
		Description: "For an Admin, within 14 days of the move: removes what it made (records, items, files), as work done a slice at a time. Records a person changed or wrote " +
			"on since, and records something that stays points at, are left and counted. Records that were here before are put back as they were, unless changed here again since; " +
			"the fields and objects its mapping made stay, and the import then says how many of each. It cannot itself be undone: ask the person first.", Input: args(run)})
	app.Tool("POST /api/setup/sample", kit.Tool{Name: "load_sample_data", Title: "Load the sample data",
		Description: "For an Admin, into a CRM with nothing in it yet: a small made-up company to try the CRM with (accounts, contacts, leads, opportunities, cases, tasks, meetings and mail, " +
			"dated around today, every record tagged Sample, all of it the person's), loaded and checked before it answers. While it is in, an import or a pull is refused until " +
			"remove_sample_data has taken it out. Answers the run, as list_imports gives it (kind sample). Ask the person first."})
	app.Tool("DELETE /api/setup/sample", kit.Tool{Name: "remove_sample_data", Title: "Remove the sample data",
		Description: "For an Admin: removes every record the sample data brought, with what was said on them, whatever was changed in them since. Records people made themselves " +
			"stay, and a link of theirs to a sample record is emptied. Ask the person first."})
	app.Tool("DELETE /api/setup/imports/{id}", kit.Tool{Name: "forget_import", Title: "Forget an import",
		Description: "For an Admin: removes an import that has loaded nothing, with its upload and staging.", Input: args(run)})
}
