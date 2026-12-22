package engine

import (
	"fmt"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

func (e *Engine) stageNamed(t testing.TB, name string) int64 {
	t.Helper()
	for id, st := range e.Catalog().StageByID {
		if st.Name == name {
			return id
		}
	}
	t.Fatalf("no stage %s", name)
	return 0
}

// A won deal over $50,000 needs Cy's yes before it is won: the Ask holds the change, on every
// way in, and the person who made it is told whom it waits for, never that it was made.
func TestAnAskHoldsTheChangeThatSetItOff(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	won := e.stageNamed(t, "Closed Won")
	e.switched(t, base.FlowSpec{Name: "Big wins need Cy", Object: "opportunity", Trigger: "field_becomes", Detail: base.Detail{Field: "stage_id", Value: "Closed Won"}, Criteria: "Amount > 50000",
		Steps: []base.Step{{Do: "ask", User: 3, Message: "May {{Name}} close at {{Amount}}?"}, {Do: "set", On: "approved", Values: map[string]any{"next_step": "Book the install"}}}})
	deal := func(name string, amount int) int64 {
		return must(e.Create(ctx, ben, "opportunity", map[string]any{"name": name, "amount": amount, "close_date": "2027-01-31", "stage_id": "Negotiation/Review"}))(t)
	}
	stage := func(id int64) string {
		return e.Catalog().StageByID[base.Num(must(e.Get(ctx, ana, "opportunity", id, []string{"stage_id"}))(t)["stage_id"])].Name
	}

	// A small deal is won at once: the condition is tested on the record as the change leaves it.
	small := deal("Small kitchen", 2_000_000)
	ok(t, e.Update(ctx, ben, "opportunity", small, map[string]any{"stage_id": "Closed Won"}, nil))
	if got := stage(small); got != "Closed Won" {
		t.Errorf("a $20,000 deal: %s", got)
	}

	// Each way in holds it: a record page or a list cell or the board (one change), a bulk edit, a tool.
	for way, change := range map[string]func(int64) error{
		"one change": func(id int64) error {
			return e.Update(ctx, ben, "opportunity", id, map[string]any{"stage_id": "Closed Won"}, nil)
		},
		"in bulk": func(id int64) error {
			return e.Bulk(ctx, ben, "opportunity", []int64{id}, map[string]any{"stage_id": "Closed Won"}, false)
		},
		"a tool": func(id int64) error {
			return e.Update(ctx, &base.Viewer{ID: 2, Name: "Ben Hale", Roles: ben.Roles, Teams: ben.Teams, Through: "Claude"}, "opportunity", id, map[string]any{"stage_id": "Closed Won"}, nil)
		},
	} {
		id := deal("Banquet hall "+way, 9_280_000)
		if err := change(id); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
		if got := stage(id); got != "Negotiation/Review" {
			t.Errorf("%s: the deal is %s while it waits", way, got)
		}
		asked := must(e.Pending(ctx, ana, "opportunity", id))(t)
		if asked == nil || fmt.Sprint(asked.Changed["stage_id"]) != fmt.Sprint([]any{e.stageNamed(t, "Negotiation/Review"), won}) || asked.Request != "May Banquet hall "+way+" close at $92,800?" {
			t.Errorf("%s: what waits: %+v", way, asked)
		}
	}

	// What the person who made the change is told.
	told := deal("Hotel bar", 6_000_000)
	held, said := base.Holding(ctx)
	ok(t, e.Update(held, ben, "opportunity", told, map[string]any{"stage_id": "Closed Won"}, nil))
	if strings.Join(*said, "|") != "Sent to Cy Marsh to approve." {
		t.Errorf("Ben is told %q", *said)
	}

	// Approved: the change is made, as Ben, and the flow goes on down "If approved".
	waiting := must(e.Approvals(ctx, cy))(t)
	var hotel base.Approval
	for _, a := range waiting {
		if a.Record == told {
			hotel = a
		}
	}
	ok(t, e.Decide(ctx, cy, hotel.ID, true, "Good margin"))
	e.drain(t)
	got := must(e.Get(ctx, ana, "opportunity", told, []string{"stage_id", "next_step"}))(t)
	if stage(told) != "Closed Won" || got["next_step"] != "Book the install" {
		t.Errorf("after the yes: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM field_history h JOIN _field f ON f.id = h.field_id WHERE h.record_id = ? AND f.name = 'stage_id' AND h.changed_by = 2`, told) != 1 {
		t.Error("the stage was not changed as Ben")
	}

	// Declined: the deal stays as it was, and the answer is on its timeline.
	no := deal("Food truck fleet", 7_500_000)
	ok(t, e.Update(ctx, ben, "opportunity", no, map[string]any{"stage_id": "Closed Won"}, nil))
	ok(t, e.Decide(ctx, cy, must(e.Pending(ctx, ana, "opportunity", no))(t).ID, false, "Not at that price"))
	e.drain(t)
	if stage(no) != "Negotiation/Review" || e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event = 'approval' AND old_value = 'rejected'`, no) != 1 {
		t.Errorf("after the no: %s", stage(no))
	}

	// A rule the change breaks by the time it is approved: nothing is made, and both are told why.
	late := deal("Ski lodge", 8_000_000)
	ok(t, e.Update(ctx, ben, "opportunity", late, map[string]any{"stage_id": "Closed Won"}, nil))
	must(e.SaveRule(ctx, ana, "opportunity", base.Rule{Name: "Wins name a next step", Criteria: `ISBLANK(NextStep) && Stage.Category = "won"`, Message: "Say what happens next.", Active: true}))(t)
	ok(t, e.Decide(ctx, cy, must(e.Pending(ctx, ana, "opportunity", late))(t).ID, true, ""))
	if stage(late) != "Negotiation/Review" {
		t.Errorf("a change a rule now refuses was made: %s", stage(late))
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE record_id = ? AND user_id IN (2, 3) AND body LIKE 'Approved, but the change couldn''t be made: Say what happens next.'`, late) != 2 {
		t.Error("Ben and Cy were not both told why")
	}
}

// Someone who would be asked about their own change is not: it is made, and the timeline
// says it was theirs. A flow a new record starts keeps the record, which waits.
func TestTheApproverMakesTheirOwnChange(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	won := e.stageNamed(t, "Closed Won")
	e.switched(t, base.FlowSpec{Name: "Big wins need Cy", Object: "opportunity", Trigger: "field_becomes", Detail: base.Detail{Field: "stage_id", Value: "Closed Won"},
		Steps: []base.Step{{Do: "ask", User: 3, Message: "May {{Name}} close?"}, {Do: "set", On: "approved", Values: map[string]any{"next_step": "Book the install"}}}})
	id := must(e.Create(ctx, cy, "opportunity", map[string]any{"name": "Cy's own", "amount": 9_000_000, "close_date": "2027-01-31", "stage_id": "Negotiation/Review"}))(t)
	ok(t, e.Update(ctx, cy, "opportunity", id, map[string]any{"stage_id": "Closed Won"}, nil))
	e.drain(t)
	got := must(e.Get(ctx, ana, "opportunity", id, []string{"stage_id", "next_step"}))(t)
	if base.Num(got["stage_id"]) != won || got["next_step"] != "Book the install" {
		t.Errorf("Cy's own change: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event = 'approval' AND old_value = 'approved' AND new_value LIKE 'Their own change%'`, id) != 1 {
		t.Error("the timeline does not say it was Cy's own to approve")
	}
	if p := must(e.Pending(ctx, ana, "opportunity", id))(t); p != nil {
		t.Errorf("something waits: %+v", p)
	}

	// A key Cy made is not Cy: its change waits, and once approved is made as the key, if it is still let in.
	keyID, key := must2(e.MakeKey(ctx, &base.Viewer{ID: 3, Name: "Cy Marsh", Admin: true}, "Till", "admin"))(t)
	till, _, err := e.Holder(ctx, key)
	ok(t, err)
	for i, stands := range []string{"Closed Won", "Negotiation/Review"} {
		sold := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": fmt.Sprint("Till ", i), "amount": 9_000_000, "close_date": "2027-01-31", "stage_id": "Negotiation/Review"}))(t)
		ok(t, e.Update(ctx, till, "opportunity", sold, map[string]any{"stage_id": "Closed Won"}, nil))
		p := must(e.Pending(ctx, ana, "opportunity", sold))(t)
		if p == nil || p.RequestedBy != nil || *p.ByName != "API: Till" {
			t.Fatalf("what a key asks: %+v", p)
		}
		if i == 1 {
			ok(t, e.RevokeKey(ctx, ana, keyID))
		}
		ok(t, e.Decide(ctx, cy, p.ID, true, ""))
		if got := e.Catalog().StageByID[base.Num(must(e.Get(ctx, ana, "opportunity", sold, []string{"stage_id"}))(t)["stage_id"])].Name; got != stands {
			t.Errorf("a key's change, approved: %s; want %s", got, stands)
		}
	}

	e.switched(t, base.FlowSpec{Name: "New deals need Cy", Object: "opportunity", Trigger: "made", Steps: []base.Step{{Do: "ask", User: 3, Message: "A new deal"}}})
	made := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Fresh", "close_date": "2027-01-31"}))(t)
	e.drain(t)
	if p := must(e.Pending(ctx, ana, "opportunity", made))(t); p == nil {
		t.Error("a new record's Ask does not wait")
	}
}

// In a flow a change starts, nothing may act before its Ask: the Ask holds that change.
func TestNothingActsBeforeAnAskThatHolds(t *testing.T) {
	e := start(t)
	_, err := e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Tell, then ask", Object: "opportunity", Trigger: "changed", Steps: []base.Step{{Do: "tell", Owner: true, Message: "x"}, {Do: "ask", User: 3}}})
	refused(t, err, 400, "An Ask holds the change that started the flow until it is answered")
	must(e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Made, tell then ask", Object: "opportunity", Trigger: "made", Steps: []base.Step{{Do: "tell", Owner: true, Message: "x"}, {Do: "ask", User: 3}}}))(t)
}
