package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

var stillOpen = ReportKind{
	Name: "still_open", Title: i18n.T("yard.still_open", "Still open"), Object: "chore", Chart: "burn", During: "last_90_days", Reads: "state",
	Inputs: []Question{
		{Name: "boat", Label: i18n.T("yard.boat", "Boat"), Type: "lookup", Lookup: "boat"},
		{Name: "from", Label: i18n.T("yard.from", "From"), Type: "date", Required: true},
	},
	Run: func(ctx context.Context, a *Asking) error {
		if a.Inputs["boat"] != nil {
			a.Query.Filters = append(a.Query.Filters, Filter{"boat", "=", a.Inputs["boat"]})
		}
		held, err := a.E.Spans(ctx, a.V, a.Query, "state")
		if err != nil {
			return err
		}
		a.Levels = []Level{{Label: "Day", Kind: "date", By: "day"}}
		a.Values = []Figure{{Label: "Left", Kind: "number"}, {Label: "Guideline", Kind: "number"}}
		from, _ := time.Parse(time.DateOnly, Str(a.Inputs["from"]))
		for day := range 5 {
			at := from.AddDate(0, 0, day)
			var open []int64
			for _, h := range held {
				if end := at.AddDate(0, 0, 1).Format(Stamp); h.Value != "Ashore" && h.From < end && (h.Until == "" || h.Until >= end) {
					open = append(open, h.Record)
				}
			}
			a.Row(Key{Value: at.Format(time.DateOnly)}, Behind(open, len(open), nil))
		}
		return nil
	},
}

var byField = ReportKind{
	Name: "by_field", Title: i18n.T("yard.by_field", "By a field"), Object: "chore", Chart: "bars",
	Inputs: []Question{{Name: "by", Label: i18n.T("yard.by", "By"), Type: "field", Lookup: "chore", Of: []string{"picklist"}, Default: "state"}, {Name: "beside", Label: i18n.T("yard.plan", "Plan"), Type: "saved", Lookup: "dashboard"}},
	Run: func(ctx context.Context, a *Asking) error {
		return a.Like(ctx, Report{Rows: []By{{Field: Str(a.Inputs["by"])}}})
	},
}

func TestReportsAnAppComputesAndGroupsOfSeveral(t *testing.T) {
	y := newYard(t)
	y.Reports(stillOpen, byField)
	y.Queries("chore", func(_ context.Context, v *Viewer, query string) ([]Filter, error) {
		return []Filter{{"lead", query, v.ID}}, nil
	})
	if _, err := y.db.Exec(`INSERT INTO dashboard (id, name, user_id) VALUES (7, 'Ada''s', 1)`); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ day, job, field, value string }{
		{"2026-03-02", "Hull", "state", "Ashore"}, {"2026-03-03", "Sand", "state", "Doing"}, {"2026-03-04", "Rig", "state", "Ashore"},
		{"2026-03-05", "Refit", "gear", "Rope;Paint"}, {"2026-03-05", "Rig", "gear", "Paint"},
	} {
		if y.day = step.day; y.Update(y.ctx, y.readers[0], "chore", y.ids[step.job], map[string]any{step.field: step.value}, nil) != nil {
			t.Fatal(step)
		}
	}
	asked := func(def Report, who int) string {
		a, err := y.Report(y.ctx, y.readers[who], def)
		if err != nil {
			return err.Error()
		}
		if len(a.Hidden) > 0 {
			return "hidden " + strings.Join(a.Hidden, ", ")
		}
		var said []string
		cells := func(b *Bucket) (text string) {
			for i, c := range b.Cells {
				if c != nil {
					text += fmt.Sprintf(" %s=%d", a.Columns[i].Label, c.Count)
				}
			}
			return text
		}
		for _, b := range a.Rows {
			name := b.Label
			if a.Chart == "burn" {
				name = fmt.Sprint(b.Value)[8:]
			}
			said = append(said, fmt.Sprint(name, " ", b.Count, cells(b)))
		}
		return strings.Join(said, ", ") + fmt.Sprint(" all ", a.Count)
	}
	from := map[string]any{"from": "2026-03-01"}
	crew := Report{Object: "chore", Rows: []By{{Field: "crew"}}}
	for _, x := range []struct {
		what         string
		def          Report
		ada, bo, cal string
	}{
		{"a report of the app's own", Report{Kind: "still_open", Inputs: from}, "01 3, 02 2, 03 3, 04 2, 05 2 all 4", "01 3, 02 2, 03 3, 04 2, 05 2 all 4", "01 3, 02 2, 03 3, 04 2, 05 2 all 4"},
		{"narrowed by a filter", Report{Kind: "still_open", Inputs: from, Filters: []Filter{{"lead", "=", 2}}}, "01 1, 02 0, 03 1, 04 1, 05 1 all 2", "01 1, 02 0, 03 1, 04 1, 05 1 all 2", "01 1, 02 0, 03 1, 04 1, 05 1 all 2"},
		{"and by what it asks", Report{Kind: "still_open", Inputs: map[string]any{"from": "2026-03-01", "boat": y.ids["Gull"]}}, "01 1, 02 1, 03 1, 04 0, 05 0 all 1",
			"There's no such boat, or it isn't yours to see.", "There's no such boat, or it isn't yours to see."},
		{"not without what it needs", Report{Kind: "still_open"}, "Choose from first.", "Choose from first.", "Choose from first."},
		{"a hidden field's filter", Report{Kind: "still_open", Inputs: from, Filters: []Filter{{"cost", ">", 200}}}, "01 2, 02 1, 03 2, 04 2, 05 2 all 3", "01 2, 02 1, 03 2, 04 2, 05 2 all 3", "hidden Cost"},
		{"asked in the app's own words", Report{Object: "chore", Rows: []By{{Field: "state"}}, Query: "="}, "Doing 1, Ashore 1 all 2", "Doing 1, Ashore 1 all 2", " all 0"},
		{"one of its own too", Report{Kind: "still_open", Inputs: from, Query: "="}, "01 1, 02 1, 03 1, 04 1, 05 1 all 1", "01 1, 02 0, 03 1, 04 1, 05 1 all 2", "01 0, 02 0, 03 0, 04 0, 05 0 all 0"},
		{"like one of the records", Report{Kind: "by_field", Query: "!="}, "Doing 1, Ashore 2 all 3", "Doing 1, Ashore 2 all 3", "Doing 2, Ashore 3 all 5"},
		{"a field it doesn't offer", Report{Kind: "by_field", Inputs: map[string]any{"by": "name"}}, "By must be one of: state, work.", "By must be one of: state, work.", "By must be one of: state, work."},
		{"beside a saved thing", Report{Kind: "by_field", Inputs: map[string]any{"beside": 7}}, "Doing 2, Ashore 3 all 5", "There's no such dashboard, or it is someone's own.", "There's no such dashboard, or it is someone's own."},
		{"each of several people", crew, "Ada 1, Bo 2, Cal 1,  2 all 5", "Ada 1, Bo 2, Cal 1,  2 all 5", "Ada 1, Bo 2, Cal 1,  2 all 5"},
		{"across", Report{Object: "chore", Rows: []By{{Field: "crew"}}, Across: &By{Field: "state"}}, "Ada 1 Doing=1, Bo 2 Doing=1 Ashore=1, Cal 1 Doing=1,  2 Ashore=2 all 5",
			"Ada 1 Doing=1, Bo 2 Doing=1 Ashore=1, Cal 1 Doing=1,  2 Ashore=2 all 5", "Ada 1 Doing=1, Bo 2 Doing=1 Ashore=1, Cal 1 Doing=1,  2 Ashore=2 all 5"},
		{"several across", Report{Object: "chore", Rows: []By{{Field: "state"}}, Across: &By{Field: "crew"}}, "Doing 2 Ada=1 Bo=1 Cal=1, Ashore 3 Bo=1 =2 all 5",
			"Doing 2 Ada=1 Bo=1 Cal=1, Ashore 3 Bo=1 =2 all 5", "Doing 2 Ada=1 Bo=1 Cal=1, Ashore 3 Bo=1 =2 all 5"},
		{"records only as they may be seen", Report{Object: "chore", Rows: []By{{Field: "beside"}}}, "Gull 2, Tern 1,  3 all 5", "Tern 1,  4 all 5", " 5 all 5"},
		{"several choices", Report{Object: "chore", Rows: []By{{Field: "gear"}}, Sort: "-value"}, " 3, Paint 2, Rope 1 all 5", " 3, Paint 2, Rope 1 all 5", " 3, Paint 2, Rope 1 all 5"},
	} {
		for i, want := range []string{x.ada, x.bo, x.cal} {
			if got := asked(x.def, i); got != want {
				t.Errorf("%s, for %s:\n%s\nnot\n%s", x.what, y.readers[i].Name, got, want)
			}
		}
	}
	for _, x := range []struct {
		def  Report
		at   []*At
		want string
	}{
		{Report{Kind: "still_open", Inputs: from}, []*At{{"2026-03-02"}}, "Refit Rig"},
		{Report{Kind: "still_open", Inputs: from}, nil, "Hull Refit Rig Sand"},
		{Report{Kind: "by_field"}, []*At{{"Doing"}}, "Refit Sand"},
		{crew, []*At{{float64(2)}}, "Hull Refit"},
		{crew, []*At{{nil}}, "Mast Rig"},
		{Report{Object: "chore", Rows: []By{{Field: "gear"}}}, []*At{{"Paint"}}, "Refit Rig"},
	} {
		x.def.Columns = []string{"name"}
		page, err := y.ReportRows(y.ctx, y.readers[1], x.def, x.at, []string{"name"}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, r := range page.Records {
			names = append(names, Str(r["name"]))
		}
		if got := strings.Join(names, " "); got != x.want {
			t.Errorf("behind %+v at %v: %s; want %s", x.def, x.at, got, x.want)
		}
	}
	for i, want := range map[int]string{
		0: "Gull made, Hull changed state, Hull made, Mast made, Refit changed gear, Refit made, Rig changed gear, Rig changed state, Rig made, Rig said, Sand changed state, Sand made, Tern made",
		2: "Hull changed state, Hull made, Mast made, Refit changed gear, Refit made, Rig changed gear, Rig changed state, Rig made, Rig said, Sand changed state, Sand made",
	} {
		got, err := y.RunGadget(y.ctx, y.readers[i], "stream", nil, "en")
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, h := range got.([]Happening) {
			one := h.Name + " " + h.Did
			for _, turned := range h.Turned {
				one += " " + turned.Field
			}
			said = append(said, one)
		}
		slices.Sort(said)
		if got := strings.Join(said, ", "); got != want {
			t.Errorf("the stream for %s:\n%s\nnot\n%s", y.readers[i].Name, got, want)
		}
	}

	if err := y.Update(y.ctx, y.readers[0], "chore", y.ids["Rig"], map[string]any{"beside": y.ids["Gull"], "lead": 3}, nil); err != nil {
		t.Fatal(err)
	}
	for i, want := range map[int]string{0: "beside [Gull], lead Cal", 2: "beside <nil>, lead Cal"} {
		got, err := y.RunGadget(y.ctx, y.readers[i], "stream", nil, "en")
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, turned := range got.([]Happening)[0].Turned {
			if turned.Field == "gear" {
				continue
			}
			said = append(said, fmt.Sprint(turned.Field, " ", turned.Now))
			if (turned.Now == nil) != (turned.New == nil) {
				t.Errorf("the stream for %s gives the number of what it may not name: %+v", y.readers[i].Name, turned)
			}
		}
		slices.Sort(said)
		if got := strings.Join(said, ", "); got != want {
			t.Errorf("what changed, for %s: %s; want %s", y.readers[i].Name, got, want)
		}
	}

	y.Scope("chore", func(s *Select, rec string, _ Act) string {
		return fmt.Sprintf("EXISTS (SELECT 1 FROM chore x WHERE x.id = %s.id AND x.lead = %d)", rec, s.Viewer().ID)
	})
	y.Scope("boat", func(*Select, string, Act) string { return "0" })
	for _, x := range []struct {
		def  Report
		want string
	}{
		{Report{Kind: "still_open", Inputs: from}, "01 1, 02 0, 03 1, 04 1, 05 1 all 2"},
		{Report{Object: "chore", Rows: []By{{Field: "beside"}}}, " 2 all 2"},
	} {
		if got := asked(x.def, 1); got != x.want {
			t.Errorf("in an app's own scope, %+v: %s; want %s", x.def, got, x.want)
		}
	}
	got, err := y.RunGadget(y.ctx, y.readers[1], "stream", nil, "en")
	for _, h := range got.([]Happening) {
		if h.Name != "Hull" && h.Name != "Sand" {
			t.Errorf("the stream in an app's own scope tells of %s", h.Name)
		}
	}
	if err != nil || len(got.([]Happening)) == 0 {
		t.Errorf("the stream in an app's own scope: %v, %v", got, err)
	}
}
