package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

// The app that keeps the work which mends what a case is about, by its slug, and what it calls a piece of it.
const (
	tracker = "projects"
	issue   = "issue"
)

type IssueMoved struct {
	To string `json:"to,omitempty"`
}

func (e *Engine) escalations() {
	e.Introduces("case", base.Introduction{
		Reads: []string{"number", "subject", "stage_id.name", "stage_id.category", "account_id.name", "contact_id.name", "created_at"},
		Facts: []string{"account_id", "priority"},
		Says: func(row map[string]any, _ string) base.LinkedRecord {
			category := base.Str(row["stage_id.category"])
			tone := map[string]string{"new": "progress", "open": "progress", "solved": "done", "closed": "done"}[category]
			return base.LinkedRecord{Key: "#" + strings.TrimLeft(base.Str(row["number"]), "0"), Title: base.Str(row["subject"]), Status: base.Str(row["stage_id.name"]), Look: category,
				Whose: cmp.Or(base.Str(row["account_id.name"]), base.Str(row["contact_id.name"])), Since: base.Str(row["created_at"]), Stand: base.Stand{Tone: cmp.Or(tone, "todo"), Over: tone == "done"}}
		},
	})
	e.Introduces("account", base.Introduction{Reads: []string{"name"}, Says: func(row map[string]any, _ string) base.LinkedRecord {
		return base.LinkedRecord{Title: base.Str(row["name"])}
	}})
	e.Introduces("opportunity", base.Introduction{
		Reads: []string{"name", "stage_id.name", "stage_id.category", "account_id.name", "amount"},
		Facts: []string{"account_id", "amount", "close_date"},
		Says: func(row map[string]any, _ string) base.LinkedRecord {
			tone := map[string]string{"open": "progress", "won": "done", "lost": "done"}[base.Str(row["stage_id.category"])]
			return base.LinkedRecord{Title: base.Str(row["name"]), Status: base.Str(row["stage_id.name"]), Whose: base.Str(row["account_id.name"]), Worth: base.Num(row["amount"]), Stand: base.Stand{Tone: tone, Over: tone == "done"}}
		},
	})
	e.Bonds(base.Bond{Object: "case", App: tracker, Kind: issue, Stands: "fix", By: "escalated_by_id", Heard: heardOfIssue, Said: e.fromTracker})
	e.Trigger("issue_moved", base.Trigger{App: tracker, Own: func() any { return new(IssueMoved) }, Check: func(k *base.Checking) {
		onCases(k)
		if to := k.Start().(*IssueMoved).To; to != "" && !slices.Contains([]string{"todo", "progress", "done", "dropped"}, to) {
			k.Bad("trigger_detail.to", base.Refusing(400, i18n.T("flow.issue_to", "An issue moves to do, in progress or done, or is closed without a fix.")))
		}
	}})
	e.Notices(map[string]i18n.Msg{sameIssue: i18n.T("notice.same_issue", "An issue turned out to be the same as another")})
	e.NoticeSays(e.saysWhichIssue)
	e.Trigger("issue_released", base.Trigger{App: tracker, Check: onCases})
	tells := func(words string) []base.Step {
		return []base.Step{{Do: "tell", Owner: true, Message: words}, {Do: "tell", Field: "escalated_by_id", If: "EscalatedById <> OwnerId", Message: words}}
	}
	e.escalateStep()
	e.ReadyOn("fix_released", base.FlowSpec{Name: "Tell support when a fix is out", Object: "case", Trigger: "issue_released", Terms: base.Terms{Alone: true},
		Steps: tells("The fix for “{{Subject}}” is out. Let the customer know.")})
	e.ReadyOn("fix_dropped", base.FlowSpec{Name: "Tell support when no fix is coming", Object: "case", Trigger: "issue_moved", Detail: base.Detail{Own: &IssueMoved{To: "dropped"}}, Terms: base.Terms{Alone: true},
		Steps: tells("No fix is coming for “{{Subject}}”: its issue was closed. The case says why, in words for the customer.")})
}

func onCases(k *base.Checking) {
	if k.Object().Name != "case" {
		k.Bad("object", base.Refusing(400, i18n.T("flow.issue_cases", "Issues are linked to cases: start the flow on cases.")))
	}
}

func heardOfIssue(w *base.Work, h base.Heard) error {
	was, now := reached(h.Was.Tone), reached(h.Now.Tone)
	kase := w.C.ByName["case"]
	if h.Did == "bound" || h.Was.Tone == h.Now.Tone {
		return nil
	}
	if h.Now.Tone == same {
		people, err := w.IDs(`SELECT u.id FROM _user u WHERE u.gone_at IS NULL AND u.id IN (SELECT owner_id FROM record WHERE id = ?1 UNION SELECT escalated_by_id FROM support_case WHERE id = ?1)`, h.Record)
		for _, who := range people {
			err = base.CmpErr(err, w.NotifyWith(who, sameIssue, h.Record, "", ""))
		}
		if err != nil {
			return err
		}
	}
	if h.Now.Tone == "out" {
		if err := w.StartFlows("issue_released", kase, h.Record, "", nil, nil, nil); err != nil {
			return err
		}
	}
	if was == now {
		return nil
	}
	return w.StartFlows("issue_moved", kase, h.Record, "", map[string]any{"to": now}, nil, func(own any) bool {
		to := own.(*IssueMoved).To
		return to == "" || to == now
	})
}

// same is how an issue stands that was closed as the same as another, until that one is over too, and sameIssue the notice of it.
const (
	same      = "same"
	sameIssue = "same_issue"
)

// saysWhichIssue says of such a notice which issue it is the same as and how that is, as the tracker tells whoever opens the bell.
func (e *Engine) saysWhichIssue(ctx context.Context, v *base.Viewer, all []base.Notice) error {
	soon, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	said := map[int64]string{}
	for i, n := range all {
		kase := base.Num(n.Record)
		if n.Kind != sameIssue || kase == 0 {
			continue
		}
		words, known := said[kase]
		if !known {
			// A tracker that doesn't answer leaves the bell as it is.
			bound, _ := e.BoundTo(soon, v, "case", kase)
			for _, b := range bound {
				for _, is := range b.Records {
					if slices.ContainsFunc(is.Ends, func(x base.End) bool { return x.Tone == same }) {
						words = is.Key + ": " + is.Note
					}
				}
			}
			said[kase] = words
		}
		if words != "" {
			all[i].Says = words
		}
	}
	return nil
}

// reached is where an issue is on its way: one that is out was done before.
func reached(tone string) string {
	if tone == "out" {
		return "done"
	}
	return tone
}

// fromTracker puts what was said on an issue on its case, as a note, and tells who has the case, who escalated it and who follows it.
func (e *Engine) fromTracker(b *base.Work, record int64, words base.Prose) (int64, error) {
	w := e.with(b)
	k, err := e.kase(w.Ctx, w.Tx, record)
	if err != nil {
		return 0, err
	}
	item, err := w.note(k, words, nil)
	if err != nil {
		return 0, err
	}
	people, err := w.IDs(`SELECT u.id FROM _user u WHERE u.gone_at IS NULL AND u.id IN (SELECT owner_id FROM record WHERE id = ?1 UNION SELECT escalated_by_id FROM support_case WHERE id = ?1 UNION SELECT user_id FROM follower WHERE record_id = ?1)`, record)
	if err != nil {
		return 0, err
	}
	said, err := w.Reads(words)
	for _, who := range people {
		err = base.CmpErr(err, w.NotifyWith(who, "said", record, fmt.Sprint("item:", item), fmt.Sprint(w.Through(), "\n", base.ClipTo(said.Text, 200))))
	}
	return item, err
}

type Escalation struct {
	Project     string         `json:"project"`
	Type        string         `json:"type"`
	Summary     string         `json:"summary"`
	Description *base.Prose    `json:"description"`
	Priority    string         `json:"priority"`
	Fields      map[string]any `json:"fields,omitempty"` // what else the project needs, by the names in Where.Needs
}

// Where is where a case may go as the person, or as this app with nobody there, and what is needed of it at Project.
type Where struct {
	Project    string   `json:"project"`
	Type       string   `json:"type"`
	Projects   []Takes  `json:"projects"`
	Priorities []string `json:"priorities"`
	Needs      []Need   `json:"needs"`
}

type Takes struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Types []string `json:"types"`
	Bug   string   `json:"bug,omitempty"`
}

type Need struct {
	Name   string       `json:"name"`
	Label  string       `json:"label"`
	Type   string       `json:"type"`
	Help   string       `json:"help,omitempty"`
	Values []base.Value `json:"values,omitempty"`
}

type Escalating struct {
	Where
	Summary  string `json:"summary"`
	Words    any    `json:"description"` // the quotation: a document for a screen, Markdown for an agent
	Priority string `json:"priority"`
	Files    int    `json:"files,omitempty"` // which stay with the case
	quoted   *base.Prose
}

// EscalatesTo starts with the first project where none is asked for, and with what is broken as a bug where the type asked for isn't one
// of its. A project asked for that takes no issue from the person is no other instead: Project is empty.
func (e *Engine) EscalatesTo(ctx context.Context, v *base.Viewer, project, typ string) (*Where, error) {
	if err := e.LinkedTo(tracker); err != nil {
		return nil, err
	}
	ask := func(tool string, args map[string]any, into any) error {
		said, err := "", error(nil)
		if v.Present() {
			said, err = e.Siblings.AsThem(ctx, v, tracker, tool, args)
		} else {
			said, err = e.Siblings.AsUs(ctx, tracker, tool, args)
		}
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(said), into)
	}
	var there struct {
		Records    []Takes
		Priorities []string
	}
	if err := ask("list_projects", map[string]any{"takes_issues": true}, &there); err != nil {
		return nil, err
	}
	out := &Where{Projects: there.Records, Priorities: there.Priorities, Needs: []Need{}}
	i := slices.IndexFunc(there.Records, func(p Takes) bool { return project == "" || p.Key == project })
	switch {
	case i < 0 && !v.Present():
		return nil, base.Refusing(403, i18n.T("escalate.let_in", "{project} isn’t open to {app} by itself yet. In {there}, add it under that project’s Access, as a member.", "project", project, "there", e.LinkedApp(tracker).Name))
	case len(there.Records) == 0:
		return nil, base.Refusing(403, i18n.T("escalate.nowhere", "There’s no project there you may make an issue in."))
	case i < 0:
		return out, nil
	}
	at := there.Records[i]
	out.Project, out.Type = at.Key, typ
	if !slices.Contains(at.Types, typ) {
		if out.Type = at.Bug; out.Type == "" && len(at.Types) > 0 {
			out.Type = at.Types[0]
		}
	}
	var needs struct{ Fields []Need }
	err := ask("read_issue_needs", map[string]any{"key": out.Project, "type": out.Type}, &needs)
	if len(needs.Fields) > 0 {
		out.Needs = needs.Fields
	}
	return out, err
}

// Escalating fills an escalation in: the case's subject, what the customer wrote as a quotation, its priority, and where the
// team sent its last one, unless another place is asked for.
func (e *Engine) Escalating(ctx context.Context, v *base.Viewer, id int64, project, typ string) (*Escalating, error) {
	row, err := e.Get(ctx, v, "case", id, []string{"subject", "description", "priority", "owner_team_id"})
	if err != nil {
		return nil, err
	}
	if !e.MayChange(ctx, v, "case", id) {
		return nil, base.Refusing(403, i18n.T("escalate.cant", "You can’t change this case, so you can’t escalate it."))
	}
	asked := project
	if asked == "" {
		if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT project, type FROM escalated WHERE team_id = ?`, row["owner_team_id"]).Scan(&project, &typ), sql.ErrNoRows); err != nil {
			return nil, err
		}
	}
	where, err := e.EscalatesTo(ctx, v, project, typ)
	if err == nil && where.Project == "" {
		if asked != "" {
			return nil, closed(asked)
		}
		where, err = e.EscalatesTo(ctx, v, "", "")
	}
	if err != nil {
		return nil, err
	}
	out := &Escalating{Where: *where, Summary: base.Str(row["subject"]), Priority: nearest(where.Priorities, base.Str(row["priority"]))}
	if out.quoted, err = e.words(ctx, id, base.Str(row["description"])); err != nil {
		return nil, err
	}
	if out.Words, err = e.RichFor(ctx, v, string(*out.quoted)); err != nil {
		return nil, err
	}
	return out, e.DB().QueryRowContext(ctx, `SELECT count(*) FROM support_case s JOIN item i ON i.conversation_id = s.conversation_id JOIN file f ON f.item_id = i.id WHERE s.id = ?`, id).Scan(&out.Files)
}

// words are the customer's on a case, as a quotation: its description, or else their first message.
func (e *Engine) words(ctx context.Context, id int64, said string) (*base.Prose, error) {
	if said == "" {
		if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT i.body FROM support_case s JOIN item i ON i.conversation_id = s.conversation_id WHERE s.id = ? AND i.direction = 'in' ORDER BY i.occurred_at, i.id LIMIT 1`, id).Scan(&said), sql.ErrNoRows); err != nil {
			return nil, err
		}
	}
	quoted := base.Prose(quotation(said))
	return &quoted, nil
}

// nearest is a case's priority among those the issues have, the highest first.
func nearest(theirs []string, ours string) string {
	n := len(theirs)
	if n == 0 {
		return ""
	}
	at, known := map[string]int{"Urgent": 0, "High": max(0, (n-1)/2-1), "Low": min(n-1, (n-1)/2+1)}[ours]
	if !known {
		at = (n - 1) / 2
	}
	return theirs[at]
}

// quotation is what a customer wrote, as a document that quotes it: nothing they typed can be anything but words in it.
func quotation(words string) string {
	const most = 4000
	if words = strings.TrimSpace(words); len(words) > most {
		words = strings.ToValidUTF8(words[:most], "") + "…"
	}
	quote := rich.Node{Type: "blockquote"}
	for _, line := range strings.Split(words, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			quote.Content = append(quote.Content, rich.Node{Type: "paragraph", Content: []rich.Node{rich.Text(line)}})
		}
	}
	doc := rich.Doc()
	if len(quote.Content) > 0 {
		doc = rich.Doc(quote, rich.Node{Type: "paragraph"})
	}
	said, _ := json.Marshal(doc)
	return string(said)
}

func (e *Engine) Escalate(ctx context.Context, v *base.Viewer, id int64, in Escalation) (*base.LinkedRecord, error) {
	draft, err := e.Escalating(ctx, v, id, in.Project, in.Type)
	if err != nil {
		return nil, err
	}
	in.Project, in.Summary, in.Priority = cmp.Or(in.Project, draft.Project), cmp.Or(strings.TrimSpace(in.Summary), draft.Summary), cmp.Or(in.Priority, draft.Priority)
	if in.Type = cmp.Or(in.Type, draft.Type); in.Description == nil {
		in.Description = draft.quoted
	}
	values, err := e.issueOf(ctx, in)
	if err != nil {
		return nil, err
	}
	said, err := e.Siblings.AsThem(ctx, v, tracker, "add_issue", map[string]any{"issues": []any{values}})
	if err != nil {
		return nil, err
	}
	made, err := issueMade(said)
	if err != nil {
		return nil, err
	}
	is, err := e.BindMade(ctx, v, "case", id, tracker, issue, made.ID)
	if err != nil {
		return nil, base.Refusing(http.StatusBadGateway, i18n.T("escalate.unlinked", "{key} was made, but linking it to this case failed: {why} Link it as an issue that exists.", "key", made.Key, "why", err.Error()))
	}
	return is, e.Write(ctx, v, func(w *base.Work) error {
		return w.Exec(`INSERT INTO escalated (team_id, project, type) SELECT owner_team_id, ?, ? FROM record WHERE id = ? AND owner_team_id IS NOT NULL
			ON CONFLICT DO UPDATE SET project = excluded.project, type = excluded.type`, in.Project, in.Type, id)
	})
}

// issueOf is an escalation as the app that keeps issues takes a new one. The names the form has are its own, whatever a project calls a field.
func (e *Engine) issueOf(ctx context.Context, in Escalation) (map[string]any, error) {
	words, err := base.Abroad(ctx, e.DB(), *in.Description)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	maps.Copy(values, in.Fields)
	maps.Copy(values, map[string]any{"project": in.Project, "type": in.Type, "summary": in.Summary, "description": words})
	if in.Priority != "" {
		values["priority"] = in.Priority
	}
	return values, nil
}

type madeIssue struct {
	ID    int64      `json:"id"`
	Key   string     `json:"key"`
	Stand base.Stand `json:"stand"`
}

func issueMade(said string) (madeIssue, error) {
	var made struct{ Issues []madeIssue }
	err := json.Unmarshal([]byte(said), &made)
	if err == nil && len(made.Issues) == 0 {
		err = errors.New("no issue was made")
	}
	if err != nil {
		return madeIssue{}, err
	}
	return made.Issues[0], nil
}

// LinkCase links a case to an issue there is, by its key, and puts words of the case on it as the person's comment there.
func (e *Engine) LinkCase(ctx context.Context, v *base.Viewer, id int64, key string, words base.Prose) (*base.LinkedRecord, error) {
	key = strings.TrimSpace(key)
	found, err := e.FindThere(ctx, v, tracker, key, issue)
	if err != nil {
		return nil, err
	}
	for _, one := range found {
		if !strings.EqualFold(one.Key, key) {
			continue
		}
		is, err := e.Bind(ctx, v, "case", id, tracker, issue, one.ID)
		if err != nil {
			return nil, err
		}
		said, err := base.Abroad(ctx, e.DB(), words)
		if err == nil && said != "" {
			_, err = e.Siblings.AsThem(ctx, v, tracker, "add_comment", map[string]any{"key": one.Key, "body": said})
		}
		if err != nil {
			err = base.Refusing(http.StatusBadGateway, i18n.T("escalate.unsaid", "It is linked to {key}, but what the customer wrote couldn’t be put there: {why}", "key", one.Key, "why", err.Error()))
		}
		return is, err
	}
	return nil, base.Refusing(http.StatusNotFound, i18n.T("escalate.no_issue", "There’s no issue {key} you may read there.", "key", key))
}

// IssuesLike are those that may be about the same as a case, those that share most of its subject's longer words first.
func (e *Engine) IssuesLike(ctx context.Context, v *base.Viewer, id int64) ([]base.LinkedRecord, error) {
	row, err := e.Get(ctx, v, "case", id, []string{"subject"})
	if err != nil {
		return nil, err
	}
	words := slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(base.Str(row["subject"])), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), func(w string) bool { return len([]rune(w)) < 4 })
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	all, shares := []base.LinkedRecord{}, map[int64]int{}
	for _, word := range slices.Compact(words)[:min(4, len(slices.Compact(words)))] {
		found, err := e.FindThere(ctx, v, tracker, word, issue)
		if err != nil {
			return nil, err
		}
		for _, one := range found {
			if shares[one.ID]++; shares[one.ID] == 1 && e.Exists(ctx, e.DB(), `SELECT 1 FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND ref = ? AND gone_at IS NULL`, id, tracker, issue, one.ID) != nil {
				all = append(all, one)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b base.LinkedRecord) int { return shares[b.ID] - shares[a.ID] })
	return all[:min(8, len(all))], nil
}

// EscalateStep is a flow's escalation: what the button does, with nobody there. Without a priority it is as near the case's as there is.
type EscalateStep struct {
	Project  string         `json:"project,omitempty"`
	Type     string         `json:"type,omitempty"`
	Priority string         `json:"priority,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
}

func (e *Engine) escalateStep() {
	e.Step("escalate", base.StepKind{Own: func() any { return new(EscalateStep) }, Do: doEscalate,
		Across:  func(any) string { return tracker },
		Outside: func(base.Step) func(*base.Doing) (string, error) { return e.escalateAhead },
		Check: func(k *base.Checking) {
			if k.Object().Name != "case" {
				k.Bad("", base.Refusing(400, i18n.T("flow.escalate_cases", "Only a case is escalated.")))
			}
			if k.Step().Own.(*EscalateStep).Project == "" {
				k.Bad("project", base.Refusing(400, i18n.T("flow.escalate_project", "Say which project it goes to.")))
			}
		},
		Fits: func(ctx context.Context, v *base.Viewer, of any) (wrong []base.FieldError, err error) {
			own := of.(*EscalateStep)
			if own.Project == "" {
				return nil, nil
			}
			where, err := e.EscalatesTo(ctx, v, own.Project, own.Type)
			if err != nil {
				return nil, err
			}
			if where.Project == "" {
				return []base.FieldError{base.WrongAs("project", closed(own.Project))}, nil
			}
			// Whoever saves it may do there what the flow, which is nobody, may not.
			var no *base.Error
			if _, err := e.goes(ctx, own); errors.As(err, &no) {
				on := "project"
				for _, f := range no.Fields {
					on = f.Field
				}
				return []base.FieldError{base.WrongAs(on, err)}, nil
			} else if err != nil {
				return nil, err
			}
			for _, need := range where.Needs {
				if v := own.Fields[need.Name]; v == nil || v == "" {
					wrong = append(wrong, base.WrongAs("fields."+need.Name, base.Refusing(400, i18n.T("flow.escalate_needs", "{project} needs {field} of every {type}.", "project", own.Project, "field", need.Label, "type", where.Type))))
				}
			}
			return wrong, nil
		}})
}

func closed(project string) error {
	return base.Refusing(403, i18n.T("flow.escalate_gone", "You can’t make issues in {project}: choose another project.", "project", project))
}

// goes is where the step's issue goes with nobody there, which is where it says and nowhere else.
func (e *Engine) goes(ctx context.Context, own *EscalateStep) (*Where, error) {
	where, err := e.EscalatesTo(ctx, nil, own.Project, own.Type)
	if err == nil && own.Type != "" && where.Type != own.Type {
		err = base.RefusingOn("type", i18n.T("flow.escalate_type", "{project} has no {type}: choose another type.", "project", own.Project, "type", own.Type))
	}
	return where, err
}

func (e *Engine) hasIssue(ctx context.Context, q base.Queryer, id int64) bool {
	return e.Exists(ctx, q, `SELECT 1 FROM bond WHERE record_id = ? AND app = ? AND kind = ? AND gone_at IS NULL`, id, tracker, issue) == nil
}

func (e *Engine) escalateAhead(d *base.Doing) (string, error) {
	own, id := d.Step().Own.(*EscalateStep), d.Record()
	if e.hasIssue(d.Ctx, d.Q, id) {
		return "", nil
	}
	where, err := e.goes(d.Ctx, own)
	if err != nil {
		return "", err
	}
	in := Escalation{Project: own.Project, Type: where.Type, Fields: own.Fields}
	var said, urgent string
	var reporter sql.NullString
	if err := d.Q.QueryRowContext(d.Ctx, `SELECT coalesce(s.subject, ''), coalesce(s.description, ''), coalesce(s.priority, ''), (SELECT u.llocal_id FROM _user u WHERE u.gone_at IS NULL AND u.id = coalesce(nullif(?, 0), r.owner_id))
		FROM support_case s JOIN record r ON r.id = s.id WHERE s.id = ?`, d.Person(), id).Scan(&in.Summary, &said, &urgent, &reporter); err != nil {
		return "", err
	}
	in.Priority = cmp.Or(own.Priority, nearest(where.Priorities, urgent))
	if in.Description, err = e.words(d.Ctx, id, said); err != nil {
		return "", err
	}
	values, err := e.issueOf(d.Ctx, in)
	if err != nil {
		return "", err
	}
	if reporter.Valid {
		values["reporter"] = reporter.String
	}
	answer, err := e.Siblings.AsUs(d.Ctx, tracker, "add_issue", map[string]any{"issues": []any{values}, "for": map[string]any{"kind": "case", "id": id}})
	if err != nil {
		return "", err
	}
	made, err := issueMade(answer)
	if err != nil {
		return "", err
	}
	if made.Stand, err = e.AskBound(d.Ctx, "case", id, tracker, issue, made.ID); err != nil {
		if refused := (*base.Error)(nil); errors.As(err, &refused) {
			err = base.Refusing(http.StatusBadGateway, i18n.T("flow.escalate_unlinked", "{key} was made, but linking it to the case failed: {why} Tried again, it is {key} that is linked.", "key", made.Key, "why", refused.Error()))
		}
		return "", err
	}
	kept, err := json.Marshal(made)
	return string(kept), err
}

func doEscalate(d *base.Doing) error {
	if d.Dry {
		d.Tells(i18n.T("flow.would.escalate", "Would escalate it to {project}", "project", d.Step().Own.(*EscalateStep).Project))
		return nil
	}
	said, err := d.Ahead()
	if err != nil {
		return err
	}
	if said == "" {
		d.Idle()
		d.Tells(i18n.T("flow.did.escalated", "It has an issue already"))
		return nil
	}
	var made madeIssue
	if err := json.Unmarshal([]byte(said), &made); err != nil {
		return err
	}
	d.Tells(i18n.T("flow.did.escalate", "Escalated it to {project}", "project", d.Step().Own.(*EscalateStep).Project))
	return d.W.KeepMade("case", d.Record(), tracker, issue, made.ID, made.Stand)
}
