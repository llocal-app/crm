package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

// Rebuilding what a move left behind: the company's own agent reads a system's automations,
// templates, forms and reports with the move's key, makes each here switched off with the CRM's
// own tools, and notes what it made among the run's automations, where To rebuild shows it and
// Undo finds it.

// rebuildReads are where a rebuild may read a system, GET only: its automations, templates,
// forms and reports, and the fields, stages, people and lists they name.
var rebuildReads = map[string][]string{
	"hubspot": {"/automation/", "/marketing/", "/analytics/reporting/", "/crm/properties/", "/crm/pipelines/", "/crm/owners/", "/crm/lists/"},
	"salesforce": {sfAPI + "/tooling/query", sfAPI + "/tooling/sobjects/", sfAPI + "/analytics/reports/", sfAPI + "/analytics/dashboards/", sfAPI + "/query",
		sfAPI + "/sobjects/"},
	"zendesk": {"/api/v2/triggers", "/api/v2/trigger_categories", "/api/v2/automations", "/api/v2/macros", "/api/v2/views", "/api/v2/slas/policies",
		"/api/v2/ticket_forms", "/api/v2/ticket_fields", "/api/v2/groups", "/api/v2/business_hours/schedules"},
}

// therePart is the most of an answer given at once: about what an agent takes in.
const therePart = 16 << 10

// There is what a system said at an address: its JSON whole, or a part of its text.
type There struct {
	System string          `json:"system"`
	Path   string          `json:"path"`
	Answer json.RawMessage `json:"answer,omitempty"`
	Text   string          `json:"text,omitempty"`
	Part   int             `json:"part,omitempty"`
	Parts  int             `json:"parts,omitempty"`
}

// ReadThere answers what the system a run was pulled from says at one of rebuildReads, as it
// said it, asked with the move's own key while the move keeps it. An answer longer than
// therePart comes as text, a part at a time. For an Admin.
func (e *Engine) ReadThere(ctx context.Context, v *base.Viewer, id int64, address string, part int) (*There, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Conn == 0 {
		return nil, base.Refusing(400, i18n.T("rebuild.read_pull", "Only a move pulled from Salesforce, HubSpot or Zendesk can be read there: this one came from a file."))
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "" || u.Host != "" || u.RawPath != "" || u.Fragment != "" || path.Clean(u.Path) != u.Path ||
		!slices.ContainsFunc(rebuildReads[r.Kind], func(p string) bool { return strings.HasPrefix(u.Path, p) }) {
		return nil, base.Refusing(400, i18n.T("rebuild.read_where", "{system} is read here only where its automations, templates, forms and reports are: {where}.",
			"system", e.VendorName(r.Kind), "where", strings.Join(rebuildReads[r.Kind], ", ")))
	}
	p, err := e.Puller(ctx, r)
	if err != nil {
		return nil, err
	}
	_, body, err := p.Call(ctx, http.MethodGet, u.RequestURI(), nil, "", 8<<20)
	var wait *base.Wait
	var st *base.Answered
	switch {
	case errors.As(err, &wait):
		return nil, base.Refusing(http.StatusTooManyRequests, i18n.T("rebuild.read_wait", "{system} asked to slow down: ask again in {seconds} seconds.", "system", p.Label, "seconds", int(wait.For.Seconds())))
	case errors.As(err, &st):
		return nil, base.Refusing(400, i18n.T("rebuild.read_refused", "{system} answered {code} at {path}: its plan may not have it, or the key lacks the scope it needs.",
			"system", p.Label, "code", st.Code, "path", u.Path))
	case err != nil:
		return nil, err
	}
	out := &There{System: p.Label, Path: u.RequestURI()}
	if len(body) <= therePart && json.Valid(body) {
		out.Answer = body
		return out, nil
	}
	cut := func(i int) int {
		at := min(i*therePart, len(body))
		for at < len(body) && !utf8.RuneStart(body[at]) {
			at--
		}
		return at
	}
	out.Parts = (len(body) + therePart - 1) / therePart
	out.Part = min(max(part, 1), out.Parts)
	out.Text = string(body[cut(out.Part-1):cut(out.Part)])
	return out, nil
}

// rebuildable are what a rebuild makes here, each by its table.
var rebuildable = map[string]string{"flow": "flow", "sequence": "sequence", "template": "email_template", "form": "form", "report": "report", "dashboard": "dashboard",
	"view": "_list_view", "macro": "macro", "sla": "sla_policy", "rule": "_validation_rule"}

// KeepRebuilt notes what was made here for a thing the system a run came from had: found among
// the run's automations by kind and its id there (its name where either has none), or added to
// them. made is what was made ("flow:12"), made since the run began, or none, for a thing to make
// by hand, its note saying why. Noted again, it takes the new; a rebuild done again finds what it
// made, and Undo removes it. It answers the thing's place among them. For an Admin.
func (e *Engine) KeepRebuilt(ctx context.Context, v *base.Viewer, id int64, a bundle.Automation, made string) (int, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return 0, err
	}
	if r.State == "receiving" {
		return 0, base.Refusing(409, i18n.T("rebuild.not_yet", "This move is still being read: rebuild once it is."))
	}
	if a.Name, a.Kind = strings.TrimSpace(a.Name), strings.TrimSpace(a.Kind); a.Name == "" || a.Kind == "" {
		return 0, base.Refusing(400, i18n.T("rebuild.name_kind", "Say what it was there: its name and its kind."))
	}
	kind, n, _ := strings.Cut(made, ":")
	if made == "none" {
		made = "none:by_hand"
	} else if table := rebuildable[kind]; table != "" {
		since := `created_at >= ?1`
		switch table {
		case "flow", "report", "dashboard":
			since += ` AND template IS NULL`
		case "sla_policy", "_validation_rule":
			since = `?1 IS NOT NULL`
		}
		var ok bool
		err := e.DB().QueryRowContext(ctx, `SELECT `+since+` FROM `+table+` WHERE id = ?2`, r.StartedAt, n).Scan(&ok)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
		if !ok {
			return 0, base.Refusing(400, i18n.T("rebuild.not_made", "There’s no {made} made here since the move began: note only what the rebuild made.", "made", made))
		}
	} else {
		return 0, base.Refusing(400, i18n.T("rebuild.made_what", "Say what was made as its kind and id, like flow:12, or none for one to make by hand."))
	}
	i := slices.IndexFunc(r.Manifest.Automations, func(x bundle.Automation) bool {
		if x.ID != "" && a.ID != "" {
			return x.Kind == a.Kind && x.ID == a.ID
		}
		return x.Kind == a.Kind && x.Name == a.Name
	})
	if i < 0 {
		r.Manifest.Automations, i = append(r.Manifest.Automations, a), len(r.Manifest.Automations)
	} else {
		x := &r.Manifest.Automations[i]
		x.ID, x.Does, x.Note = cmp.Or(x.ID, a.ID), cmp.Or(x.Does, a.Does), a.Note
	}
	if r.Summary.Drafted == nil {
		r.Summary.Drafted = map[int]string{}
	}
	r.Summary.Drafted[i] = made
	manifest, _ := json.Marshal(r.Manifest)
	summary, _ := json.Marshal(r.Summary)
	_, err = e.DB().ExecContext(ctx, `UPDATE import_run SET manifest = ?, summary = ? WHERE id = ?`, string(manifest), string(summary), id)
	return i, err
}

// Unbuilt is what undoing a run's rebuild did: how many things it removed, and those it kept.
type Unbuilt struct {
	Removed int         `json:"removed"`
	Kept    []KeptBuilt `json:"kept"`
}

// KeptBuilt is a thing an undo left, with why: on (switched on since), used (someone is in it, or
// sent it), or sent (a flow or a sequence that stays sends it).
type KeptBuilt struct {
	Name string `json:"name"`
	Made string `json:"made"`
	Why  string `json:"why"`
}

// unbuildOrder is the order an undo removes in: what sends before what is sent.
var unbuildOrder = []string{"flow", "sequence", "form", "rule", "sla", "macro", "view", "dashboard", "report", "template"}

// UndoRebuild removes what was made here for a run's automations, by an agent's rebuild or the
// drafts, and forgets what it removed: what was switched on or used since stays, with why. A
// saved reply is switched off, as removing one does. For an Admin.
func (e *Engine) UndoRebuild(ctx context.Context, v *base.Viewer, id int64) (*Unbuilt, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	rank := func(i int) int {
		kind, _, _ := strings.Cut(r.Summary.Drafted[i], ":")
		return slices.Index(unbuildOrder, kind)
	}
	out := &Unbuilt{Kept: []KeptBuilt{}}
	for _, i := range slices.SortedFunc(maps.Keys(r.Summary.Drafted), func(a, b int) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b)) }) {
		made := r.Summary.Drafted[i]
		kind, n, _ := strings.Cut(made, ":")
		thing, _ := strconv.ParseInt(n, 10, 64)
		why := ""
		if rebuildable[kind] != "" {
			if why, err = e.unbuild(ctx, v, kind, thing); err != nil {
				return nil, err
			}
		}
		if why != "" {
			out.Kept = append(out.Kept, KeptBuilt{Name: r.Manifest.Automations[i].Name, Made: made, Why: why})
			continue
		}
		if kind != "none" {
			out.Removed++
		}
		delete(r.Summary.Drafted, i)
	}
	summary, _ := json.Marshal(r.Summary)
	_, err = e.DB().ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(summary), id)
	return out, err
}

// unbuild removes one thing a rebuild made, unless it was switched on or used since: then it
// answers why it stays. One already gone is done.
func (e *Engine) unbuild(ctx context.Context, v *base.Viewer, kind string, id int64) (string, error) {
	if still, ok := map[string]string{
		"flow":     `SELECT CASE WHEN is_active THEN 'on' END FROM flow WHERE id = ?`,
		"sequence": `SELECT CASE WHEN is_active THEN 'on' WHEN EXISTS (SELECT 1 FROM enrolment WHERE sequence_id = sequence.id) THEN 'used' END FROM sequence WHERE id = ?`,
		"form":     `SELECT CASE WHEN is_active THEN 'on' WHEN EXISTS (SELECT 1 FROM form_submission WHERE form_id = form.id) THEN 'used' END FROM form WHERE id = ?`,
		"rule":     `SELECT CASE WHEN is_active THEN 'on' END FROM _validation_rule WHERE id = ?`,
		"sla":      `SELECT CASE WHEN is_active THEN 'on' END FROM sla_policy WHERE id = ?`,
	}[kind]; ok {
		var why sql.NullString
		if err := e.DB().QueryRowContext(ctx, still, id).Scan(&why); err == sql.ErrNoRows || why.Valid {
			return why.String, nil
		} else if err != nil {
			return "", err
		}
	}
	var err error
	switch kind {
	case "flow":
		err = e.RemoveFlow(ctx, v, id)
	case "template":
		err = e.RemoveTemplate(ctx, v, id)
	case "macro":
		err = e.RemoveMacro(ctx, v, id)
	case "sla":
		err = e.RemoveSLAPolicy(ctx, v, id)
	case "rule":
		err = e.RemoveRule(ctx, v, id)
	case "view":
		err = e.DeleteView(ctx, v, id)
	default:
		err = e.write(ctx, v, func(w *work) error {
			if kind == "report" {
				if err := w.Exec(`DELETE FROM job WHERE kind = 'report_send' AND about IN (SELECT CAST(id AS TEXT) FROM report_schedule WHERE report_id = ?)`, id); err != nil {
					return err
				}
			}
			return w.Exec(`DELETE FROM `+rebuildable[kind]+` WHERE id = ?`, id)
		})
	}
	var said *base.Error
	switch {
	case errors.As(err, &said) && said.Status == 404:
		return "", nil
	case errors.As(err, &said) && said.Status == 409:
		return "sent", nil
	}
	return "", err
}
