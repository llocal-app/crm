package engine

import (
	"fmt"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// Every row of a list says what the viewer may do with it, worked out in the read itself, as
// one record read says it: a product Cy may only read, an account he changes and may not
// delete, his own deal, and a line on it, which follows the deal.
func TestEveryRowSaysWhatMayBeDone(t *testing.T) {
	e := start(t)
	product := must(e.Create(ctx, ana, "product", map[string]any{"name": "Seat"}))(t)
	acme := must(e.Create(ctx, cy, "account", map[string]any{"name": "Acme"}))(t)
	deal := must(e.Create(ctx, cy, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31", "account_id": acme}))(t)
	line := must(e.Create(ctx, cy, "opportunity_line_item", map[string]any{"name": "Seat", "opportunity_id": deal}))(t)
	for object, want := range map[string]string{"product": "map[change:false delete:false]", "account": "map[change:true delete:false]",
		"opportunity": "map[change:true delete:true]", "opportunity_line_item": "map[change:true delete:true]"} {
		page := must(e.List(ctx, cy, base.Query{Object: object, Fields: []string{"name"}}))(t)
		if len(page.Records) != 1 || fmt.Sprint(page.Records[0]["_may"]) != want {
			t.Errorf("Cy's %s rows: %v, want %s", object, page.Records, want)
		}
		id := map[string]int64{"product": product, "account": acme, "opportunity": deal, "opportunity_line_item": line}[object]
		if got := must(e.Get(ctx, cy, object, id, []string{"name"}))(t); fmt.Sprint(got["_may"]) != want {
			t.Errorf("Cy's %s read alone: %v", object, got["_may"])
		}
	}
	e.Access = fence{reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach {
		if change {
			return base.Reach{Users: []int64{v.ID}}
		}
		return base.Reach{All: true}
	}}
	mine := must(e.Create(ctx, ana, "account", map[string]any{"name": "Ana's"}))(t)
	for _, r := range must(e.List(ctx, cy, base.Query{Object: "account", Fields: []string{"name"}}))(t).Records {
		if want := r["id"] != mine; r["_may"].(map[string]bool)["change"] != want {
			t.Errorf("an account %s is to change %v: %v", r["name"], want, r["_may"])
		}
	}
}
