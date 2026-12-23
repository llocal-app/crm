package engine

import (
	"fmt"
	"testing"
)

// Days that go both ways are asked about. Nothing is taken for the answer, and nothing is imported until somebody gives it.
func TestDaysThatGoBothWays(t *testing.T) {
	for _, c := range []struct {
		first bool
		is    string
	}{{true, "2026-12-05"}, {false, "2026-05-12"}} {
		t.Run(c.is, func(t *testing.T) {
			e := moving(t)
			r := upload(t, e, "opportunities.csv", []byte("Opportunity name,Amount,Close date\nCrushers,100,5/12/2026\nBelts,200,3/4/2026\n"), 1<<20)
			unsure := func() (n int) {
				for _, om := range must(e.ImportMapping(ctx, ana, r.ID))(t).Mapping.Objects {
					for _, fm := range om.Fields {
						if fm.Unsure {
							n++
						}
					}
				}
				return n
			}
			if unsure() != 1 || r.DayFirst != nil {
				t.Fatalf("%d fields are asked about, and %v is taken for the answer", unsure(), r.DayFirst)
			}
			for _, tried := range []bool{false, true} {
				if tried {
					must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
					drain(t, e)
				}
				if _, err := e.LoadImport(ctx, ana, r.ID, false, false); fmt.Sprint(err) != "Close date can be read two ways: 5/12/2026 is the 5th of December or the 12th of May. Say which it is, and it can be imported." {
					t.Fatalf("tried %v, nobody has said, and it is imported: %v", tried, err)
				}
			}
			must(e.ReadDays(ctx, ana, r.ID, c.first))(t)
			drain(t, e)
			if r = must(e.RunOf(ctx, r.ID))(t); unsure() != 0 || r.DayFirst == nil || *r.DayFirst != c.first {
				t.Errorf("said, it is still asked about: %d, %v", unsure(), r.DayFirst)
			}
			must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
			drain(t, e)
			if n := e.countOf(t, `SELECT count(*) FROM opportunity WHERE close_date = ?`, c.is); n != 1 {
				t.Errorf("%d close on %s", n, c.is)
			}
		})
	}
}
