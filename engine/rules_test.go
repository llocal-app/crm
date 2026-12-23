package engine

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// The cast under the CRM's own rules, beside Ana (Admin, team 1), as people.go hands them
// over: Ben does Sales in team 1; Cy does Support in team 2; Dee manages team 1, so shares it
// with Ana and Ben; Mo manages team 2, with Cy; Vic was given no role, so is a Viewer.
var (
	salesBen   = &base.Viewer{ID: 2, Name: "Ben Hale", Roles: []string{"sales"}, Teams: []int64{1}}
	supportCy  = &base.Viewer{ID: 3, Name: "Cy Marsh", Roles: []string{"support"}, Teams: []int64{2}}
	managerDee = &base.Viewer{ID: 4, Name: "Dee Park", Roles: []string{"manager"}, Teams: []int64{1}, Mates: []int64{1, 2}}
	managerMo  = &base.Viewer{ID: 6, Name: "Mo Reyes", Roles: []string{"manager"}, Teams: []int64{2}, Mates: []int64{3}}
	viewerVic  = &base.Viewer{ID: 5, Name: "Vic Lund", Roles: []string{"viewer"}}
)

func cast(t *testing.T, e *Engine) {
	t.Helper()
	if _, err := e.DB().Exec(`INSERT INTO _user (id, llocal_id, name) VALUES (4, 'd', 'Dee Park'), (5, 'v', 'Vic Lund'), (6, 'm', 'Mo Reyes');
		INSERT INTO _user_group (user_id, group_id) VALUES (4, 1), (6, 2)`); err != nil {
		t.Fatal(err)
	}
}

// Every case, for every role and every way of reading: whose records each person reads and
// changes, by each object's default, by team and by a Manager's teams; fields hidden and
// read-only, and what is worked out from a hidden one; refused where it would show a record
// not theirs with 404, never 403.
func TestEveryCaseOfAccess(t *testing.T) {
	e := start(t)
	cast(t, e)
	// A case has its conversation from the start, as the app's own step gives it one.
	e.Before("case", func(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
		if !ch.New {
			return nil
		}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO conversation (kind) VALUES ('case') RETURNING id`).Scan(&id)
		ch.Columns["conversation_id"] = id
		return err
	})
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Secret", Type: "text", Searchable: true}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Pipeline", Type: "rollup", Rollup: &base.Rollup{Fn: "sum", Object: "opportunity", Lookup: "account_id", Field: "amount"}}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Deals", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "account_id"}}))(t)

	ok(t, e.SetTeamObjects(ctx, ana, 2, []string{"opportunity"}))
	made := map[int64]string{}
	add := func(name, object string, values map[string]any) int64 {
		t.Helper()
		id := must(e.Create(ctx, ana, object, values))(t)
		made[id] = name
		return id
	}
	acme := add("an account of Cy's", "account", map[string]any{"name": "Acme", "owner_id": 3})
	opps := map[string]int64{}
	for name, values := range map[string]map[string]any{
		"Ben's deal":       {"owner_id": 2},
		"Cy's deal":        {"owner_id": 3},
		"team 1's deal":    {"owner_id": nil, "owner_team_id": 1},
		"nobody's deal":    {"owner_id": nil},
		"Cy's, team 1's":   {"owner_id": 3, "owner_team_id": 1},
		"Ana's deal":       {"owner_id": 1},
		"Vic's deal":       {"owner_id": 5},
		"Mo's team's deal": {"owner_id": nil, "owner_team_id": 2},
	} {
		values["name"], values["close_date"], values["account_id"], values["amount"], values["secret__c"] = "Deal "+name, "2027-01-31", acme, 7777777, "zebrasecret"
		opps[name] = add(name, "opportunity", values)
	}
	contact := add("a contact of Acme", "contact", map[string]any{"last_name": "Reyes", "account_id": acme, "owner_id": 3})
	loose := add("a contact of nobody's account, Cy's", "contact", map[string]any{"last_name": "Loose", "owner_id": 3})
	product := add("a product of Cy's", "product", map[string]any{"name": "Seat", "owner_id": 3})
	add("a case of Cy's", "case", map[string]any{"subject": "Broken", "owner_id": 3})
	ok(t, e.Update(ctx, ana, "opportunity", opps["Cy's deal"], map[string]any{"amount": 7777778}, nil))
	line := add("a line on Cy's deal", "opportunity_line_item", map[string]any{"name": "Seat", "opportunity_id": opps["Cy's deal"]})
	campaign := add("a campaign of Ana's", "campaign", map[string]any{"name": "Spring", "owner_id": 1})
	task := add("a task about Cy's deal", "task", map[string]any{"subject": "Call", "what_id": opps["Cy's deal"], "owner_id": 3})

	// Sales may not see an amount or what is worked out from it, nor the secret, and may not change a next step.
	ok(t, e.SetFieldAccess(ctx, ana, "opportunity", "amount", map[string]string{"sales": "hidden"}))
	ok(t, e.SetFieldAccess(ctx, ana, "opportunity", "secret__c", map[string]string{"sales": "hidden"}))
	ok(t, e.SetFieldAccess(ctx, ana, "opportunity", "next_step", map[string]string{"sales": "read_only"}))
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}

	reads := func(names ...string) map[string]bool {
		out := map[string]bool{"an account of Cy's": true, "a contact of Acme": true, "a product of Cy's": true, "a task about Cy's deal": true}
		for _, n := range names {
			out[n] = true
		}
		return out
	}
	everything := map[string]bool{}
	for _, name := range made {
		everything[name] = true
	}
	for _, c := range []struct {
		v     *base.Viewer
		reads map[string]bool
	}{
		{ana, everything},
		{salesBen, reads("Ben's deal", "team 1's deal", "Cy's, team 1's", "a campaign of Ana's")},
		{supportCy, reads("a contact of nobody's account, Cy's", "a case of Cy's")},
		{managerDee, reads("Ben's deal", "team 1's deal", "Cy's, team 1's", "Ana's deal", "a campaign of Ana's")},
		{managerMo, reads("Cy's deal", "Cy's, team 1's", "Mo's team's deal", "a contact of nobody's account, Cy's", "a case of Cy's", "a line on Cy's deal", "a campaign of Ana's")},
		{viewerVic, reads("Vic's deal", "a campaign of Ana's")},
	} {
		seen, text := sweep(t, e, c.v)
		for id, name := range made {
			if seen[id] != c.reads[name] {
				t.Errorf("%s: %s read %v, want %v", c.v.Name, name, seen[id], c.reads[name])
			}
			if e.Sees(ctx, c.v, base.Event{Object: e.Catalog().ByID[e.kindOf(t, id)].Name, ID: id}) != c.reads[name] {
				t.Errorf("%s: told of a change to %s: %v", c.v.Name, name, !c.reads[name])
			}
			object := e.Catalog().ByID[e.kindOf(t, id)].Name
			_, err := e.Get(ctx, c.v, object, id, nil)
			if c.reads[name] != (err == nil) || err != nil && err.(*base.Error).Status != 404 {
				t.Errorf("%s: %s read by its id: %v", c.v.Name, name, err)
			}
			if _, err := e.History(ctx, c.v, object, id); c.reads[name] != (err == nil) {
				t.Errorf("%s: the history of %s: %v", c.v.Name, name, err)
			}
			// What is not theirs to read is not there: 404 to every change, never 403.
			if !c.reads[name] {
				for what, err := range map[string]error{
					"changed":  e.Update(ctx, c.v, object, id, map[string]any{"name": "x"}, nil),
					"deleted":  e.Delete(ctx, c.v, object, id),
					"selected": e.Bulk(ctx, c.v, object, []int64{id}, map[string]any{"name": "x"}, false),
					"viewed":   e.Viewed(ctx, c.v, object, id),
					"merged":   e.Merge(ctx, c.v, object, id, id+100000, nil),
				} {
					if refusal, is := err.(*base.Error); !is || refusal.Status != 404 || strings.Contains(err.Error(), "Deal") {
						t.Errorf("%s: %s %s: %v", c.v.Name, name, what, err)
					}
				}
			}
		}
		if c.v == salesBen {
			for _, word := range []string{"7777777", "7777778", "zebrasecret", `"amount"`, `"pipeline__c"`, `"secret__c"`} {
				if strings.Contains(text, word) {
					t.Errorf("what Ben was given says %s", word)
				}
			}
		}
		if c.v == managerDee && !strings.Contains(text, "7777777") {
			t.Error("a Manager was not given the amounts of their team's deals")
		}
	}

	// A field hidden from Sales: refused as a filter, a sort, a sum, a group and a column, by
	// itself, through a path and through what is worked out from it; read-only refused on write.
	for what, err := range map[string]error{
		"a filter":                    second(e.List(ctx, salesBen, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "amount", Op: ">", Value: 1}}})),
		"a sort":                      second(e.List(ctx, salesBen, base.Query{Object: "opportunity", Sort: []string{"amount"}})),
		"a sum":                       second(e.Totals(ctx, salesBen, base.Query{Object: "opportunity"}, []string{"amount"}, "")),
		"a group":                     second(e.Totals(ctx, salesBen, base.Query{Object: "opportunity"}, nil, "amount")),
		"a formula from it":           second(e.List(ctx, salesBen, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "expected_revenue", Op: ">", Value: 1}}})),
		"a roll-up of it":             second(e.List(ctx, salesBen, base.Query{Object: "account", Sort: []string{"pipeline__c"}})),
		"a related card's":            second(e.Get(ctx, salesBen, "task", task, []string{"what_id.amount"})),
		"a set":                       e.Update(ctx, salesBen, "opportunity", opps["Ben's deal"], map[string]any{"amount": 1}, nil),
		"a read-only field set":       e.Update(ctx, salesBen, "opportunity", opps["Ben's deal"], map[string]any{"next_step": "x"}, nil),
		"a view filtered by it":       second(e.SaveView(ctx, salesBen, "opportunity", base.View{Name: "Big", Mine: true, Filters: []base.Filter{{Field: "amount", Op: ">", Value: 1}}})),
		"a search for its words":      nil,
		"a lookup's type-ahead of it": nil,
	} {
		if what == "a search for its words" || what == "a lookup's type-ahead of it" {
			if hits := must(e.Find(ctx, salesBen, "zebrasecret", "", false, 20))(t); len(hits) != 0 {
				t.Errorf("a search for a hidden field's words found %v", hits)
			}
			continue
		}
		if refusal, is := err.(*base.Error); !is || refusal.Status != 400 {
			t.Errorf("%s on a hidden field was not refused: %v", what, err)
		}
	}
	for _, hidden := range []string{"amount", "expected_revenue", "secret__c"} {
		if got := must(e.Get(ctx, salesBen, "opportunity", opps["Ben's deal"], nil))(t); got[hidden] != nil || slices.Contains(slices.Collect(maps.Keys(got)), hidden) {
			t.Errorf("Ben's deal, as he reads it, has %s", hidden)
		}
	}
	// The count of Acme's deals reads nothing hidden: it is the true count, to anyone who reads it.
	if got := must(e.Get(ctx, salesBen, "account", acme, []string{"deals__c"}))(t); got["deals__c"] != int64(8) {
		t.Errorf("a roll-up over records Ben cannot open: %v", got)
	}
	if got := must(e.Get(ctx, managerDee, "task", task, []string{"what_id", "what_id.name"}))(t); got["what_id.name"] != nil || got["what_id"] != opps["Cy's deal"] {
		t.Errorf("a task about a deal Dee cannot open names it: %v", got)
	}
	// Ben's catalog leaves out what is hidden from him and says what is read-only.
	for _, o := range e.For(salesBen).Objects {
		if o.Name == "opportunity" && slices.ContainsFunc(o.Fields, func(f *base.Field) bool {
			return f.Name == "amount" || f.Name == "expected_revenue" || f.Name == "secret__c"
		}) {
			t.Error("Ben's catalog has the amount, or what is worked out from it")
		}
		if o.Name == "case" {
			t.Error("Ben's catalog has cases")
		}
	}
	if e.Access.Field(salesBen, e.Catalog().ByName["opportunity"].Field("next_step")) != "read_only" {
		t.Error("the next step is not read-only to Sales")
	}

	// Changing, by each default: edit (accounts), read (campaigns), private (deals), parent (contacts).
	for _, c := range []struct {
		v      *base.Viewer
		object string
		id     int64
		status int // 0: changed
	}{
		{salesBen, "account", acme, 0},
		{viewerVic, "account", acme, 403},
		{salesBen, "campaign", campaign, 403},
		{managerDee, "campaign", campaign, 0},
		{salesBen, "opportunity", opps["Ben's deal"], 0},
		{salesBen, "opportunity", opps["team 1's deal"], 0},
		{managerDee, "opportunity", opps["Ana's deal"], 0},
		{viewerVic, "opportunity", opps["Vic's deal"], 403},
		{salesBen, "contact", contact, 0},
		{supportCy, "contact", loose, 0},
		{salesBen, "product", product, 403},
		{managerMo, "opportunity_line_item", line, 0},
		{managerDee, "opportunity", opps["Cy's deal"], 404},
	} {
		values := map[string]any{"description": "changed"}
		if c.object == "campaign" || c.object == "product" || c.object == "opportunity_line_item" {
			values = map[string]any{"name": "changed"}
		}
		err := e.Update(ctx, c.v, c.object, c.id, values, nil)
		if refusal, _ := err.(*base.Error); c.status == 0 && err != nil || c.status != 0 && (refusal == nil || refusal.Status != c.status) {
			t.Errorf("%s changing %s %d: %v, want %d", c.v.Name, c.object, c.id, err, c.status)
		}
	}
	// Making and deleting are the role's.
	refused(t, second(e.Create(ctx, viewerVic, "account", map[string]any{"name": "x"})), 403, "You can't make accounts.")
	refused(t, second(e.Create(ctx, salesBen, "case", map[string]any{"subject": "x"})), 403, "You can't make cases.")
	refused(t, e.Delete(ctx, salesBen, "account", acme), 403, "You can't delete accounts.")
	refused(t, second(e.Create(ctx, salesBen, "opportunity_line_item", map[string]any{"name": "x", "opportunity_id": opps["Cy's deal"]})), 403, "You can't change that opportunity")
	must(e.Create(ctx, salesBen, "opportunity_line_item", map[string]any{"name": "x", "opportunity_id": opps["Ben's deal"]}))(t)

	// A team holds what Setup says it may.
	refused(t, second(e.Create(ctx, salesBen, "lead", map[string]any{"last_name": "x", "owner_team_id": 2})), 400, "can't be with that team")
	ok(t, e.SetTeamObjects(ctx, ana, 2, []string{"opportunity", "lead"}))
	must(e.Create(ctx, salesBen, "lead", map[string]any{"last_name": "x", "owner_team_id": 2}))(t)

	// View all and modify all, given to a role.
	ok(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{Rights: map[string]base.Rights{"viewer": {Read: true, ViewAll: true}, "sales": {Create: true, Read: true, Edit: true, Delete: true, ViewAll: true, ModifyAll: true}}}))
	if n := must(e.Totals(ctx, viewerVic, base.Query{Object: "opportunity"}, nil, ""))(t).Count; n != 8 {
		t.Errorf("a Viewer who sees every deal counts %d", n)
	}
	refused(t, e.Update(ctx, viewerVic, "opportunity", opps["Cy's deal"], map[string]any{"description": "x"}, nil), 403, "You can't change")
	ok(t, e.Update(ctx, salesBen, "opportunity", opps["Cy's deal"], map[string]any{"description": "x"}, nil))
	refused(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{Rights: map[string]base.Rights{"sales": {Delete: true}}}), 400, "also reads them")
	refused(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{Rights: map[string]base.Rights{"admin": {}}}), 400, "An Admin may do everything")
	refused(t, e.SetObjectAccess(ctx, ana, "contact", base.ObjectAccess{DefaultAccess: "private"}), 400, "contacts follow their account")
	ok(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{DefaultAccess: "read"}))
	if n := must(e.Totals(ctx, supportCy, base.Query{Object: "opportunity"}, nil, ""))(t).Count; n != 0 {
		t.Errorf("Support, with no read on deals, counts %d of them", n)
	}

	// The bin: what went there is the bin's to those who read it, restored by those who may change it.
	ok(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{DefaultAccess: "private"}))
	ok(t, e.Delete(ctx, ana, "opportunity", opps["Mo's team's deal"]))
	for v, want := range map[*base.Viewer]bool{managerMo: true, salesBen: true, managerDee: false, supportCy: false} {
		binned := must(e.Binned(ctx, v, 0))(t)
		if got := slices.ContainsFunc(binned, func(r map[string]any) bool { return r["id"] == opps["Mo's team's deal"] }); got != want {
			t.Errorf("%s sees the binned deal: %v", v.Name, got)
		}
	}
	refused(t, e.Restore(ctx, managerDee, opps["Mo's team's deal"]), 404, "That isn't in the Recycle Bin.")
	ok(t, e.Restore(ctx, managerMo, opps["Mo's team's deal"]))

	// Nobody, a job's or a form's viewer, may do nothing; nothing is refused an Admin.
	if !e.Access.Reach(nil, e.Catalog().ByName["account"], false).None() || e.Access.May(nil, e.Catalog().ByName["account"], "create") || e.Access.Field(nil, e.Catalog().ByName["account"].Field("name")) != "hidden" {
		t.Error("nobody may do something")
	}
}

func (e *Engine) kindOf(t *testing.T, id int64) int64 {
	t.Helper()
	return int64(e.count(t, `SELECT object_id FROM record WHERE id = ?`, id))
}

// What Setup reads and changes of access is an Admin's alone, and each change is in the audit.
func TestSetupIsAnAdmins(t *testing.T) {
	e := start(t)
	cast(t, e)
	for _, v := range []*base.Viewer{salesBen, supportCy, managerDee, viewerVic, nil} {
		for what, err := range map[string]error{
			"Settings":        second(e.Settings(v)),
			"SetObjectAccess": e.SetObjectAccess(ctx, v, "account", base.ObjectAccess{DefaultAccess: "private"}),
			"SetFieldAccess":  e.SetFieldAccess(ctx, v, "account", "phone", map[string]string{"viewer": "hidden"}),
			"SetTeamObjects":  e.SetTeamObjects(ctx, v, 1, []string{"case"}),
			"HandOn":          e.HandOn(ctx, v, 3, 2),
			"Holdings":        second(e.Holdings(ctx, v, []int64{3})),
			"Audit":           second(e.Audit(ctx, v, base.AuditAsked{Limit: 10})),
			"AuditEach":       e.AuditEach(ctx, v, base.AuditAsked{}, func(base.AuditLine) error { return nil }),
			"AuditParts":      second(e.AuditParts(ctx, v)),
			"SavePipeline":    second(e.SavePipeline(ctx, v, base.PipelineSpec{Object: "opportunity", Name: "Mine", Stages: []base.StageSpec{{Name: "Only", Category: "open"}}})),
			"Erase":           second(e.Erase(ctx, v, 1)),
			"Erasing":         second(e.Erasing(ctx, v, 1)),
			"Storage":         second(e.Storage(ctx, v)),
			"Removed":         second(e.Removed(ctx, v)),
			"CheckFormula":    second(e.CheckFormula(v, "account", "1", "", false)),
			"TryRule":         second(e.TryRule(ctx, v, "account", "true", 1)),
			"Sample":          e.Sample(ctx, v, "account", "1", &base.Checked{}),
			"SaveSections":    e.SaveSections(ctx, v, "account", nil),
			"Company":         second(e.Company(ctx, v)),
			"SetCompany":      e.SetCompany(ctx, v, base.CompanySettings{Name: "x", Currency: "USD", Zone: "UTC"}),
			"LearnZone":       e.LearnZone(ctx, v, "America/Denver"),
			"SetLogo":         e.SetLogo(ctx, v, nil),
			"DecidePlaybook":  second(e.DecidePlaybook(ctx, v, true)),
			"Conversion":      second(e.Conversion(ctx, v, "account", "phone", base.FieldSpec{Type: "text"})),
			"ChangeType":      e.ChangeType(ctx, v, "account", "phone", base.FieldSpec{Type: "text"}),
			"Flows":           second(e.Flows(ctx, v, 0)),
			"FlowsWithout":    second(e.FlowsWithout(ctx, v, "account", "name")),
			"Flow":            second(e.Flow(ctx, v, 1)),
			"SaveFlow":        second(e.SaveFlow(ctx, v, base.FlowSpec{Name: "x", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 1}}})),
			"SwitchFlow":      e.SwitchFlow(ctx, v, 1, true, 0),
			"RemoveFlow":      e.RemoveFlow(ctx, v, 1),
			"TryFlow":         second(e.TryFlow(ctx, v, base.FlowSpec{}, 1)),
			"Runs":            second(e.Runs(ctx, v, 1, 0, 10)),
			"Run":             second(e.Run(ctx, v, 1)),
			"RetryRun":        e.RetryRun(ctx, v, 1),
			"TakeReady":       second(e.TakeReady(ctx, v, "x", base.FlowSpec{})),
			"MailState":       second(e.MailState(ctx, v)),
			"TestMail":        e.TestMail(ctx, v),
			"AllowPasswords":  e.AllowPasswords(ctx, v, true),
			"RetryMail":       e.RetryMail(ctx, v, 1),
			"RunLines":        second(e.RunLines(ctx, v, 1, 0, false)),
			"FlowLog":         second(e.FlowLog(ctx, v, 1, 0, "", "", 0)),
			"FlowAddress":     second(e.FlowAddress(ctx, v, 1)),
			"Webhooks":        second(e.Webhooks(ctx, v)),
			"SaveWebhook":     func() error { _, _, err := e.SaveWebhook(ctx, v, "x", "https://example.com"); return err }(),
			"RemoveWebhook":   e.RemoveWebhook(ctx, v, 1),
			"SetCallHeaders":  e.SetCallHeaders(ctx, v, 1, []base.CallHeader{{Name: "Authorization", Value: "Bearer theirs"}}),
			"FlowOut":         second(e.FlowOut(ctx, v, 1)),
			"FlowIn":          second(e.FlowIn(ctx, v, base.FlowFile{App: "crm", Name: "x", Object: "lead", Trigger: "made", Steps: []byte(`[{"do":"wait","days":1}]`)}, nil)),
			"LabelFlow":       e.LabelFlow(ctx, v, 1, []string{"x"}),
			"Deliveries":      second(e.Deliveries(ctx, v, 1, 0, 10)),
			"ResendDelivery":  e.ResendDelivery(ctx, v, 1),
			"StartWebhook":    e.StartWebhook(ctx, v, 1),
			"SendChanges":     second(e.SendChanges(ctx, v, 1, []string{"lead"})),
			"Inbounds":        second(e.Inbounds(ctx, v)),
			"SaveInbound": func() error {
				_, _, err := e.SaveInbound(ctx, v, base.InboundSpec{Name: "x", Object: "lead", Mode: "create", Role: "sales"})
				return err
			}(),
			"NewInboundAddress":    second(e.NewInboundAddress(ctx, v, 1)),
			"RemoveInbound":        e.RemoveInbound(ctx, v, 1),
			"InboundLog":           second(e.InboundLog(ctx, v, 1, 0, 10)),
			"TryInbound":           second(e.TryInbound(ctx, v, base.InboundSpec{Name: "x", Object: "lead", Mode: "create", Role: "sales"}, []byte(`{}`))),
			"Keys":                 second(e.Keys(ctx, v)),
			"MakeKey":              func() error { _, _, err := e.MakeKey(ctx, v, "x", "sales"); return err }(),
			"RevokeKey":            e.RevokeKey(ctx, v, 1),
			"WorkState":            second(e.WorkState(ctx, v)),
			"RunNow":               func() error { _, _, err := e.RunNow(ctx, v); return err }(),
			"GaveUp":               second(e.GaveUp(ctx, v)),
			"ToolsThere":           second(e.ToolsThere(ctx, v, "yard", "")),
			"LinkSample":           second(e.LinkSample(ctx, v)),
			"RetryJob":             e.RetryJob(ctx, v, 1),
			"Spread":               second(e.Spread(ctx, v, "lead", nil)),
			"Templates":            second(e.Templates(ctx, v)),
			"SLAPolicies":          second(e.SLAPolicies(ctx, v)),
			"SaveSLAPolicy":        second(e.SaveSLAPolicy(ctx, v, SLAPolicy{Name: "x", First: ptr(int64(5))})),
			"RemoveSLAPolicy":      e.RemoveSLAPolicy(ctx, v, 1),
			"Holidays":             second(e.Holidays(ctx, v)),
			"SaveHoliday":          second(e.SaveHoliday(ctx, v, Holiday{Name: "x", Start: "2026-12-25"})),
			"RemoveHoliday":        e.RemoveHoliday(ctx, v, 1),
			"Schedules":            second(e.Schedules(ctx, v)),
			"SaveSchedule":         second(e.SaveSchedule(ctx, v, Schedule{Name: "x", Zone: "UTC"})),
			"MakeDefault":          e.MakeDefault(ctx, v, 1),
			"RemoveSchedule":       e.RemoveSchedule(ctx, v, 1),
			"SetTeamHours":         e.SetTeamHours(ctx, v, 1, nil),
			"Mailboxes":            second(e.Mailboxes(ctx, v)),
			"SaveMailbox":          second(e.SaveMailbox(ctx, v, MailboxSpec{Address: "support@example.com"})),
			"StartImport":          second(e.StartImport(ctx, v, "a.csv", 10)),
			"AddImportPiece":       second(e.AddImportPiece(ctx, v, 1, 0, strings.NewReader("x"))),
			"Imports":              second(e.Imports(ctx, v)),
			"ForgetImport":         e.ForgetImport(ctx, v, 1),
			"ImportMapping":        second(e.ImportMapping(ctx, v, 1)),
			"SaveImportMapping":    second(e.SaveImportMapping(ctx, v, 1, base.Mapping{})),
			"LoadImport":           second(e.LoadImport(ctx, v, 1, true, false)),
			"TryImport":            second(e.TryImport(ctx, v, 1, base.Mapping{})),
			"StopImport":           second(e.StopImport(ctx, v, 1)),
			"KeepOn":               e.KeepOn(ctx, v, 1, nil),
			"ReadDays":             second(e.ReadDays(ctx, v, 1, true)),
			"ExportWhole":          e.ExportWhole(ctx, v, io.Discard),
			"KeptFrom":             second(e.KeptFrom(ctx, v)),
			"ExportPortion":        e.ExportPortion(ctx, v, io.Discard, base.Portion{}),
			"ImportReport":         second(e.ImportReport(ctx, v, 1)),
			"CheckImport":          second(e.CheckImport(ctx, v, 1)),
			"ImportRefused":        e.ImportRefused(ctx, v, 1, csv.NewWriter(io.Discard)),
			"PreviewImportMapping": second(e.PreviewImportMapping(ctx, v, 1, base.Mapping{})),
			"RetryImportRow":       second(e.RetryImportRow(ctx, v, 1, "a", "1", nil)),
			"ImportOwned":          second(e.ImportOwned(ctx, v, 1, "u1")),
			"SetImportSource":      second(e.SetImportSource(ctx, v, 1, "salesforce:x")),
			"ImportRows":           second(e.ImportRows(ctx, v, 1, "a", 0)),
			"ImportEmptyLinks":     second(e.ImportEmptyLinks(ctx, v, 1)),
			"UndoImport":           second(e.UndoImport(ctx, v, 1)),
			"UndoLeaves":           second(e.UndoLeaves(ctx, v, 1)),
			"LookAgain":            second(e.LookAgain(ctx, v, 1)),
			"LoadSample":           second(e.LoadSample(ctx, v)),
			"RemoveSample":         second(e.RemoveSample(ctx, v)),
			"TakeOutSample":        second(e.TakeOutSample(ctx, v)),
			"Export":               e.Export(ctx, v, io.Discard, false),
			"StartPull":            second(e.StartPull(ctx, v, "hubspot", base.Credentials{Token: "x"})),
			"PullAgain":            second(e.PullAgain(ctx, v, 1)),
			"GoOn":                 second(e.GoOn(ctx, v, 1, nil)),
			"PeopleListed":         second(e.PeopleListed(ctx, v, 1, nil)),
			"FinishImport":         second(e.FinishImport(ctx, v, 1)),
			"Matches":              second(e.Matches(ctx, v, 1)),
			"DecideMatch":          e.DecideMatch(ctx, v, 1, "organizations", "1", 1, true),
			"HandWaiting":          second(e.HandWaiting(ctx, v, 1, "u1", 1)),
			"KeepDrafts":           e.KeepDrafts(ctx, v, 1, map[int]string{0: "flow:1"}),
			"KeptMapping":          fourth(e.KeptMapping(ctx, v, 1)),
			"ReadThere":            second(e.ReadThere(ctx, v, 1, "/automation/v4/flows", 0)),
			"KeepRebuilt":          second(e.KeepRebuilt(ctx, v, 1, bundle.Automation{Name: "x", Kind: "flow"}, "none")),
			"UndoRebuild":          second(e.UndoRebuild(ctx, v, 1)),
			"TestApp":              e.TestApp(ctx, v, "slack"),
			"SlackChannels":        second(e.SlackChannels(ctx, v)),
			"SlackReading":         second(e.SlackReading(ctx, v)),
			"TieSlack":             second(e.TieSlack(ctx, v, "C0EVIL001", SlackTie{Off: true})),
			"SlackAlerts":          second(e.SlackAlerts(ctx, v, 0, "")),
			"TeamsChannels":        second(e.TeamsChannels(ctx, v)),
			"SaveTeamsChannel":     second(e.SaveTeamsChannel(ctx, v, "x", "https://x.environment.api.powerplatform.com/w")),
			"RemoveTeamsChannel":   e.RemoveTeamsChannel(ctx, v, 1),
			"TestTeamsChannel":     e.TestTeamsChannel(ctx, v, 1),
			"ZoomHosts":            second(e.ZoomHosts(ctx, v)),
			"LinkZoomHost":         e.LinkZoomHost(ctx, v, 1, "evil@example.com"),
			"SameRules":            second(e.SameRules(ctx, v)),
			"SaveSameRule":         second(e.SaveSameRule(ctx, v, 0, base.SameRuleSpec{Object: "lead"})),
			"RemoveSameRule":       e.RemoveSameRule(ctx, v, 1),
			"Routing":              second(e.Routing(ctx, v)),
			"SaveSkillType":        second(e.SaveSkillType(ctx, v, SkillTypeSpec{Name: "Language"})),
			"SaveSkill":            second(e.SaveSkill(ctx, v, SkillSpec{Type: 1, Name: "Spanish"})),
			"SetPersonRouting":     e.SetPersonRouting(ctx, v, 3, PersonRouting{Skills: []int64{1}}),
			"SaveRoutingRule":      second(e.SaveRoutingRule(ctx, v, RoutingRule{Name: "x", Criteria: "true", Skills: []RuleSkill{{Skill: 1}}})),
			"RemoveRoutingRule":    e.RemoveRoutingRule(ctx, v, 1),
			"Rules":                second(e.Rules(ctx, v)),
			"SetRules":             second(e.SetRules(ctx, v, CaptureRules{Domains: []string{"evil.example"}})),
			"LeaveOut":             second(e.LeaveOut(ctx, v)),
		} {
			if refusal, is := err.(*base.Error); !is || refusal.Status != 403 {
				t.Errorf("%s, by someone who is no Admin: %v", what, err)
			}
		}
	}
	settings := must(e.Settings(ana))(t)
	if len(settings.Roles) != 4 || slices.Contains(settings.Roles, "admin") {
		t.Errorf("the roles Setup gives rights to: %v", settings.Roles)
	}
	ok(t, e.SetFieldAccess(ctx, ana, "account", "phone", map[string]string{"viewer": "hidden", "sales": "read_only"}))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "phone", map[string]string{"sales": ""}))
	for _, o := range must(e.Settings(ana))(t).Objects {
		if o.Object == "account" && fmt.Sprint(o.Fields["phone"]) != "map[viewer:hidden]" {
			t.Errorf("the phone's access: %v", o.Fields)
		}
	}
	lines := must(e.Audit(ctx, &base.Viewer{ID: 1, Admin: true, Through: "Claude"}, base.AuditAsked{Limit: 10}))(t)
	if len(lines) != 2 || lines[0].Target != "account.phone" || lines[0].Area != "access" || lines[0].ByName != "Ana Ortiz" || !strings.Contains(string(lines[0].Detail), `"now":{"sales":""}`) {
		t.Errorf("the audit: %+v", lines)
	}
}

// Someone who is gone keeps their records, and an Admin hands every one of them on in one
// act, done by a job in slices, each change in the record's history.
func TestAGonePersonsRecordsAreHandedOn(t *testing.T) {
	e := start(t)
	cast(t, e)
	var theirs []int64
	for i := range 3 {
		theirs = append(theirs, must(e.Create(ctx, ana, "account", map[string]any{"name": fmt.Sprint("Cy's ", i), "owner_id": 3}))(t))
	}
	ok(t, e.Delete(ctx, ana, "account", theirs[2]))
	if _, err := e.DB().Exec(`UPDATE _user SET gone_at = '2026-12-05T00:00:00Z' WHERE id = 3; DELETE FROM _user_group WHERE user_id = 3`); err != nil {
		t.Fatal(err)
	}
	if got := must(e.Get(ctx, ana, "account", theirs[0], []string{"owner_id"}))(t); got["owner_id.name"] != "Cy Marsh" {
		t.Errorf("a gone person's record: %v", got)
	}
	if held := must(e.Holdings(ctx, ana, []int64{3}))(t); held[3] != 2 {
		t.Errorf("what Cy has: %v", held)
	}
	refused(t, e.HandOn(ctx, ana, 3, 3), 400, "someone else")
	refused(t, e.HandOn(ctx, ana, 2, 3), 400, "someone else")
	ok(t, e.HandOn(ctx, ana, 3, 2))
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}
	if n := e.count(t, `SELECT count(*) FROM record WHERE owner_id = 3`); n != 0 {
		t.Errorf("%d records are still Cy's", n)
	}
	if n := e.count(t, `SELECT count(*) FROM field_history WHERE old_value = '3' AND new_value = '2' AND changed_by = 1`); n != 3 {
		t.Errorf("%d records have the hand-on in their history", n)
	}
}

// The cases a cast of one role and one team each leaves out: someone with two roles in two
// teams, a Manager in no team, a record whose owner is gone, and a custom object under each
// default.
func TestTheCasesBetween(t *testing.T) {
	e := start(t)
	cast(t, e)
	if _, err := e.DB().Exec(`INSERT INTO _user (id, llocal_id, name) VALUES (7, 'p', 'Pat Moss'), (8, 'g', 'Gil Ford');
		INSERT INTO _user (id, llocal_id, name, gone_at) VALUES (9, 'u', 'Gus Lee', '2026-12-01T00:00:00Z');
		INSERT INTO _user_group (user_id, group_id) VALUES (7, 1), (7, 2)`); err != nil {
		t.Fatal(err)
	}
	e.Before("case", func(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO conversation (kind) VALUES ('case') RETURNING id`).Scan(&id)
		ch.Columns["conversation_id"] = id
		return err
	})
	pat := &base.Viewer{ID: 7, Name: "Pat Moss", Roles: []string{"sales", "support"}, Teams: []int64{1, 2}}
	gil := &base.Viewer{ID: 8, Name: "Gil Ford", Roles: []string{"manager"}}
	for _, spec := range []base.ObjectSpec{{Label: "Vault", DefaultAccess: "private"}, {Label: "Board", DefaultAccess: "read"}, {Label: "Note"}} {
		must(e.MakeObject(ctx, ana, spec))(t)
	}
	ok(t, e.SetTeamObjects(ctx, ana, 1, []string{"vault__c"}))
	ok(t, e.SetTeamObjects(ctx, ana, 2, []string{"vault__c", "opportunity"}))
	made := map[int64]string{}
	add := func(name, object string, values map[string]any) int64 {
		t.Helper()
		values["name"] = name
		if object == "opportunity" {
			values["close_date"] = "2027-01-31"
		}
		id := must(e.Create(ctx, ana, object, values))(t)
		made[id] = name
		return id
	}
	add("Ben's vault", "vault__c", map[string]any{"owner_id": 2})
	add("Gil's vault", "vault__c", map[string]any{"owner_id": 8})
	add("team 1's vault", "vault__c", map[string]any{"owner_id": nil, "owner_team_id": 1})
	add("team 2's vault", "vault__c", map[string]any{"owner_id": nil, "owner_team_id": 2})
	gus := []int64{add("Gus's vault", "vault__c", map[string]any{"owner_id": 2}), add("Gus's deal", "opportunity", map[string]any{"owner_id": 2})}
	// Given to Gus before he was gone.
	if _, err := e.DB().Exec(`UPDATE record SET owner_id = 9 WHERE id IN (` + base.Ints(gus) + `)`); err != nil {
		t.Fatal(err)
	}
	add("team 2's deal", "opportunity", map[string]any{"owner_id": nil, "owner_team_id": 2})
	board := add("Ben's board", "board__c", map[string]any{"owner_id": 2})
	note := add("Cy's note", "note__c", map[string]any{"owner_id": 3})

	everyone := []string{"Ben's board", "Cy's note"}
	for _, c := range []struct {
		v     *base.Viewer
		reads []string
	}{
		{pat, append([]string{"team 1's vault", "team 2's vault", "team 2's deal"}, everyone...)},
		{gil, append([]string{"Gil's vault"}, everyone...)},
		{managerDee, append([]string{"Ben's vault", "team 1's vault"}, everyone...)},
		{viewerVic, everyone},
	} {
		seen, _ := sweep(t, e, c.v)
		for id, name := range made {
			if seen[id] != slices.Contains(c.reads, name) {
				t.Errorf("%s: %s read %v", c.v.Name, name, seen[id])
			}
		}
	}
	// Two roles add up: what either may make, change or delete.
	must(e.Create(ctx, pat, "case", map[string]any{"subject": "x"}))(t)
	must(e.Create(ctx, pat, "opportunity", map[string]any{"name": "x", "close_date": "2027-01-31"}))(t)
	// Read is read: only the people in the private row change it. Edit is everyone's.
	refused(t, e.Update(ctx, pat, "board__c", board, map[string]any{"name": "x"}, nil), 403, "You can't change")
	ok(t, e.Update(ctx, salesBen, "board__c", board, map[string]any{"name": "x"}, nil))
	refused(t, e.Update(ctx, viewerVic, "note__c", note, map[string]any{"name": "x"}, nil), 403, "You can't change")
	ok(t, e.Update(ctx, pat, "note__c", note, map[string]any{"name": "x"}, nil))
}

// A field is to a person as it is to those of their roles that may read its object: a role
// that cannot read opportunities does not show a Sales person the amount hidden from Sales,
// nor let them change what is read-only to Sales. A second role that reads them shows the
// amount, to read; only one that may also change them lets them change either.
func TestOnlyRolesThatReadTheObjectCountForItsFields(t *testing.T) {
	e := start(t)
	ok(t, e.SetFieldAccess(ctx, ana, "opportunity", "amount", map[string]string{"sales": "hidden"}))
	ok(t, e.SetFieldAccess(ctx, ana, "opportunity", "next_step", map[string]string{"sales": "read_only"}))
	o := e.Catalog().ByName["opportunity"]
	for roles, want := range map[string][2]string{
		"sales support":   {"hidden", "read_only"},
		"sales nobody":    {"hidden", "read_only"},
		"sales viewer":    {"read_only", "read_only"},
		"support manager": {"", ""},
	} {
		v := &base.Viewer{ID: 2, Roles: strings.Fields(roles)}
		if got := [2]string{e.Access.Field(v, o.Field("amount")), e.Access.Field(v, o.Field("next_step"))}; got != want {
			t.Errorf("%s: amount and next step are %q, want %q", roles, got, want)
		}
	}
	// A field of every object, and a formula through a lookup to what they may not read, are as before.
	if got := e.Access.Field(&base.Viewer{ID: 3, Roles: []string{"support"}}, o.Field("owner_id")); got != "" {
		t.Errorf("the owner, to Support: %q", got)
	}
}

// A Sales person reaches their own deals and no other seller's: one an Admin owns is not
// there to them, to read, to change or to delete. Their own is theirs to change and delete,
// and its row says so. An Admin who holds only Sales reaches their own deals as Sales does
// theirs: the reading Setup's preview once took for what Sales is given.
func TestASellerReachesOnlyTheirOwnDeals(t *testing.T) {
	e := start(t)
	cast(t, e)
	theirs := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Bakery proofer", "close_date": "2027-01-31", "owner_id": 1}))(t)
	own := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Bar refrigeration", "close_date": "2027-01-31", "owner_id": 2}))(t)

	_, err := e.Get(ctx, salesBen, "opportunity", theirs, nil)
	refused(t, err, 404, "There's no such opportunity")
	refused(t, e.Update(ctx, salesBen, "opportunity", theirs, map[string]any{"name": "x"}, nil), 404, "There's no such opportunity")
	refused(t, e.Delete(ctx, salesBen, "opportunity", theirs), 404, "There's no such opportunity")
	if got := ids(must(e.List(ctx, salesBen, base.Query{Object: "opportunity"}))(t)); !slices.Equal(got, []int64{own}) {
		t.Errorf("Ben's deals: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM record WHERE id = ? AND name = 'Bakery proofer' AND deleted_at IS NULL`, theirs) != 1 {
		t.Error("the Admin's deal changed")
	}

	got := must(e.Get(ctx, salesBen, "opportunity", own, []string{"name"}))(t)
	if may := got["_may"].(map[string]bool); !may["change"] || !may["delete"] {
		t.Errorf("Ben's own deal, to him: %v", got["_may"])
	}
	ok(t, e.Update(ctx, salesBen, "opportunity", own, map[string]any{"name": "Bar refrigeration, two units"}, nil))
	ok(t, e.Delete(ctx, salesBen, "opportunity", own))

	anaAsSales := &base.Viewer{ID: 1, Name: "Ana Ortiz", Roles: []string{"sales"}, Teams: []int64{1}}
	if got := ids(must(e.List(ctx, anaAsSales, base.Query{Object: "opportunity"}))(t)); !slices.Equal(got, []int64{theirs}) {
		t.Errorf("Ana holding Sales alone reads %v", got)
	}
}

// A field's right never goes past its object's. Support, who may not open leads, is given
// nothing by a lead field left open to it; a Viewer, who only reads leads, may not change a
// field left open to it; and a formula is worked out, set by nobody, an Admin included.
func TestAFieldsRightNeverWidensItsObjects(t *testing.T) {
	e := start(t)
	cast(t, e)
	lead := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Reyes", "owner_id": 5}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "lead", Label: "Met at", Type: "text"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "lead", Label: "Shout", Type: "formula", Formula: "LOWER(LastName)", FormulaType: "text"}))(t)
	ok(t, e.SetFieldAccess(ctx, ana, "lead", "met_at__c", map[string]string{"support": "", "viewer": ""}))
	ok(t, e.SetFieldAccess(ctx, ana, "lead", "shout__c", map[string]string{"sales": "", "viewer": ""}))
	o := e.Catalog().ByName["lead"]

	if got := e.Access.Field(viewerVic, o.Field("met_at__c")); got != "read_only" {
		t.Errorf("a lead field left open, to a Viewer: %q", got)
	}
	refused(t, e.Update(ctx, viewerVic, "lead", lead, map[string]any{"met_at__c": "Expo"}, nil), 403, "You can't change this lead")
	_, err := e.Get(ctx, supportCy, "lead", lead, []string{"met_at__c"})
	refused(t, err, 404, "There's no such lead")
	refused(t, e.Update(ctx, supportCy, "lead", lead, map[string]any{"met_at__c": "Expo"}, nil), 404, "There's no such lead")
	if n := must(e.Totals(ctx, supportCy, base.Query{Object: "lead"}, nil, ""))(t).Count; n != 0 {
		t.Errorf("Support counts %d leads", n)
	}

	for _, v := range []*base.Viewer{ana, salesBen} {
		refused(t, e.Update(ctx, v, "lead", lead, map[string]any{"shout__c": "hi"}, nil), 400, "Shout is worked out, not set.")
	}
	if got := must(e.Get(ctx, ana, "lead", lead, []string{"met_at__c", "shout__c"}))(t); got["met_at__c"] != nil || got["shout__c"] != "reyes" {
		t.Errorf("the lead, after: %v", got)
	}
}
