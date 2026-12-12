package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// stageNeeds are the needs path answers for one stage, by field.
func stageNeeds(path map[string]any, stage string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, st := range path["stages"].([]any) {
		if st := st.(map[string]any); st["name"] == stage {
			for _, n := range st["needs"].([]any) {
				out[fmt.Sprint(n.(map[string]any)["field"])] = n.(map[string]any)
			}
		}
	}
	return out
}

// What the next stage needs is known before the move, the company's validation rules
// included: path, next and the move itself say the same of one record.
func TestNeedsAheadOfAMove(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	for _, rule := range []map[string]any{
		{"name": "Negotiation needs a next step", "criteria": `AND(ISPICKVAL(stage_id, "Negotiation/Review"), ISBLANK(next_step))`, "message": "Negotiation can’t start without a next step.", "field": "next_step"},
		{"name": "A lost deal says why", "criteria": `AND(ISPICKVAL(stage_id, "Closed Lost"), ISBLANK(closed_reason))`, "message": "Say why it was lost.", "field": "closed_reason"},
	} {
		c.get(ana, "POST", "/api/setup/rules/opportunity", rule)
	}
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Deck oven", "close_date": "2027-03-31", "stage_id": "Proposal/Price Quote"}})["id"]
	at := fmt.Sprint("/api/records/opportunity/", deal)

	path := c.get(ana, "GET", at+"/path", nil)
	if n := stageNeeds(path, "Negotiation/Review")["next_step"]; n == nil || n["is_blocking"] != true || n["is_met"] != false || n["can_do_now"] != true ||
		n["text"] != "Negotiation can’t start without a next step." {
		t.Errorf("what Negotiation needs, on the path: %v", stageNeeds(path, "Negotiation/Review"))
	}
	if stageNeeds(path, "Negotiation/Review")["closed_reason"] != nil {
		t.Errorf("a rule about losing a deal is a need of Negotiation: %v", stageNeeds(path, "Negotiation/Review"))
	}
	if n := stageNeeds(path, "Closed Lost")["closed_reason"]; n == nil || n["text"] != "Say why it was lost." || n["is_met"] != false || stageNeeds(path, "Closed Lost")["next_step"] != nil {
		t.Errorf("what Closed Lost needs: %v", stageNeeds(path, "Closed Lost"))
	}
	next := c.get(ana, "GET", at+"/next", nil)
	act := next["act"].(map[string]any)
	if act["stage"] != "Negotiation/Review" || act["can_run"] != false || !strings.Contains(fmt.Sprint(act["needs"]), "field:next_step") {
		t.Errorf("the act ahead of a refused move: %v", act)
	}
	if filled := next["filled"].(map[string]any); filled["kind"] != "need" || filled["need"].(map[string]any)["field"] != "next_step" {
		t.Errorf("the filled button: %v", filled)
	}
	moved := c.get(ana, "POST", at+"/move", map[string]any{"stage": "Negotiation/Review"})
	if needs := moved["needs"].([]any); moved["moved"] != false || len(needs) != 1 || needs[0].(map[string]any)["field"] != "next_step" ||
		needs[0].(map[string]any)["text"] != "Negotiation can’t start without a next step." {
		t.Errorf("the move itself: %v", moved)
	}

	c.get(ana, "PATCH", at, map[string]any{"values": map[string]any{"next_step": "Send the contract"}})
	if n := stageNeeds(c.get(ana, "GET", at+"/path", nil), "Negotiation/Review")["next_step"]; n == nil || n["is_met"] != true {
		t.Errorf("a need met: %v", n)
	}
	if act := c.get(ana, "GET", at+"/next", nil)["act"].(map[string]any); act["can_run"] != true {
		t.Errorf("the act once its need is met: %v", act)
	}

	// A role the field is hidden from is told nothing of it.
	c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/next_step", map[string]any{"roles": map[string]string{"sales": "hidden"}})
	own := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Fryer bank", "close_date": "2027-03-31", "stage_id": "Proposal/Price Quote"}})["id"]
	at = fmt.Sprint("/api/records/opportunity/", own)
	path, act = c.get(rep, "GET", at+"/path", nil), c.get(rep, "GET", at+"/next", nil)["act"].(map[string]any)
	if len(path["stages"].([]any)) == 0 || act["stage"] != "Negotiation/Review" || act["can_run"] != false {
		t.Errorf("a move a hidden field's rule refuses: %v", act)
	}
	for _, said := range []any{path["stages"], act} {
		raw, _ := json.Marshal(said)
		if strings.Contains(string(raw), "next_step") || strings.Contains(string(raw), "next step") {
			t.Errorf("a hidden field told of: %s", raw)
		}
	}
}
