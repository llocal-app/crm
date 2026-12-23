package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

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
	e.Trigger("issue_released", base.Trigger{App: tracker, Check: onCases})
	tells := func(words string) []base.Step {
		return []base.Step{{Do: "tell", Owner: true, Message: words}, {Do: "tell", Field: "escalated_by_id", If: "EscalatedById <> OwnerId", Message: words}}
	}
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
	Project     string      `json:"project"`
	Type        string      `json:"type"`
	Summary     string      `json:"summary"`
	Description *base.Prose `json:"description"`
	Priority    string      `json:"priority"`
}

type Escalating struct {
	Escalation
	Words      any      `json:"description"` // the quotation: a document for a screen, Markdown for an agent
	Projects   []Takes  `json:"projects"`
	Priorities []string `json:"priorities"`
}

type Takes struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Types []string `json:"types"`
}

func (e *Engine) Escalating(ctx context.Context, v *base.Viewer, id int64) (*Escalating, error) {
	row, err := e.Get(ctx, v, "case", id, []string{"subject", "description", "priority", "owner_team_id"})
	if err != nil {
		return nil, err
	}
	if !e.MayChange(ctx, v, "case", id) {
		return nil, base.Refusing(403, i18n.T("escalate.cant", "You can’t change this case, so you can’t escalate it."))
	}
	if err := e.LinkedTo(tracker); err != nil {
		return nil, err
	}
	out := &Escalating{}
	said, err := e.Siblings.AsThem(ctx, v, tracker, "list_projects", map[string]any{"takes_issues": true})
	if err != nil {
		return nil, err
	}
	var there struct {
		Records    []Takes
		Priorities []string
	}
	if err := json.Unmarshal([]byte(said), &there); err != nil {
		return nil, err
	}
	if out.Projects, out.Priorities = there.Records, there.Priorities; len(out.Projects) == 0 {
		return nil, base.Refusing(403, i18n.T("escalate.nowhere", "There’s no project there you may make an issue in."))
	}
	words := base.Str(row["description"])
	if words == "" {
		if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT i.body FROM support_case s JOIN item i ON i.conversation_id = s.conversation_id WHERE s.id = ? AND i.direction = 'in' ORDER BY i.occurred_at, i.id LIMIT 1`, id).Scan(&words), sql.ErrNoRows); err != nil {
			return nil, err
		}
	}
	quoted := base.Prose(quotation(words))
	out.Summary, out.Description = base.Str(row["subject"]), &quoted
	if out.Words, err = e.RichFor(ctx, v, string(quoted)); err != nil {
		return nil, err
	}
	if n := len(out.Priorities); n > 0 {
		steps := map[string]int{"Urgent": 0, "High": max(0, (n-1)/2-1), "Low": min(n-1, (n-1)/2+1)}
		at, known := steps[base.Str(row["priority"])]
		if !known {
			at = (n - 1) / 2
		}
		out.Priority = out.Priorities[at]
	}
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT project, type FROM escalated WHERE team_id = ?`, row["owner_team_id"]).Scan(&out.Project, &out.Type), sql.ErrNoRows); err != nil {
		return nil, err
	}
	at := out.Projects[0]
	if i := slices.IndexFunc(out.Projects, func(p Takes) bool { return p.Key == out.Project }); i >= 0 {
		at = out.Projects[i]
	}
	if out.Project = at.Key; !slices.Contains(at.Types, out.Type) && len(at.Types) > 0 {
		out.Type = at.Types[0]
	}
	return out, nil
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
	draft, err := e.Escalating(ctx, v, id)
	if err != nil {
		return nil, err
	}
	in.Project, in.Summary, in.Priority = cmp.Or(in.Project, draft.Project), cmp.Or(strings.TrimSpace(in.Summary), draft.Summary), cmp.Or(in.Priority, draft.Priority)
	if in.Type = cmp.Or(in.Type, draft.Type); in.Description == nil {
		in.Description = draft.Description
	}
	words, err := base.Abroad(ctx, e.DB(), *in.Description)
	if err != nil {
		return nil, err
	}
	values := map[string]any{"project": in.Project, "type": in.Type, "summary": in.Summary, "description": words}
	if in.Priority != "" {
		values["priority"] = in.Priority
	}
	said, err := e.Siblings.AsThem(ctx, v, tracker, "add_issue", map[string]any{"issues": []any{values}})
	if err != nil {
		return nil, err
	}
	var made struct {
		Issues []struct {
			ID  int64
			Key string
		}
	}
	if err := json.Unmarshal([]byte(said), &made); err != nil {
		return nil, err
	}
	is, err := e.Bind(ctx, v, "case", id, tracker, issue, made.Issues[0].ID)
	if err != nil {
		return nil, base.Refusing(http.StatusBadGateway, i18n.T("escalate.unlinked", "{key} was made, but linking it to this case failed: {why} Link it as an issue that exists.", "key", made.Issues[0].Key, "why", err.Error()))
	}
	return is, e.Write(ctx, v, func(w *base.Work) error {
		return w.Exec(`INSERT INTO escalated (team_id, project, type) SELECT owner_team_id, ?, ? FROM record WHERE id = ? AND owner_team_id IS NOT NULL
			ON CONFLICT DO UPDATE SET project = excluded.project, type = excluded.type`, in.Project, in.Type, id)
	})
}

func (e *Engine) LinkCase(ctx context.Context, v *base.Viewer, id int64, key string) (*base.LinkedRecord, error) {
	found, err := e.FindThere(ctx, v, tracker, key, issue)
	if err != nil {
		return nil, err
	}
	for _, one := range found {
		if strings.EqualFold(one.Key, strings.TrimSpace(key)) {
			return e.Bind(ctx, v, "case", id, tracker, issue, one.ID)
		}
	}
	return nil, base.Refusing(http.StatusNotFound, i18n.T("escalate.no_issue", "There’s no issue {key} you may read there.", "key", key))
}
