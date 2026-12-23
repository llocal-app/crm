package engine

import (
	"context"
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"
)

// Work the app never comes back from is given up like any other that fails, and says so. Goexit is that end for one runner.
func TestWorkThatEndsTheApp(t *testing.T) {
	y, taken := newQuay(t), map[string]int{}
	ends := func(what string) {
		taken[what]++
		runtime.Goexit()
	}
	y.Step("ends", StepKind{Check: func(*Checking) {}, Outside: func(Step) func(*Doing) (string, error) {
		return func(*Doing) (string, error) { ends("a run"); return "", nil }
	}, Do: func(*Doing) error { return nil }})
	flow := y.on(FlowSpec{Name: "Ends", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "ends"}}})
	if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": 9}, nil); err != nil {
		t.Fatal(err)
	}
	y.Handle("kills", func(context.Context, *Job) error { ends("a job"); return nil })
	if err := y.Queue(t.Context(), y.db, "kills", "", y.Now()); err != nil {
		t.Fatal(err)
	}
	for range 60 {
		over := make(chan struct{})
		go func() {
			defer close(over)
			y.Work(t.Context())
		}()
		<-over
		now := y.Now().Add(time.Minute)
		y.Now = func() time.Time { return now }
	}
	const said = "The app stopped each of the 5 times this was tried."
	if taken["a job"] != triesMost || taken["a run"] != triesMost {
		t.Errorf("each was taken up again and again: %v", taken)
	}
	if got, want := y.one(`SELECT group_concat(kind || ': ' || error, ' ') FROM (SELECT * FROM job WHERE failed_at IS NOT NULL ORDER BY kind)`), fmt.Sprint("flow_run: ", said, " kills: ", said); got != want {
		t.Errorf("given up: %s", got)
	}
	if got := y.said(flow); got != "failed:\n"+said {
		t.Errorf("the flow's log says %s", got)
	}
}

// What anybody saves that is kept in memory for everybody has a size, and nobody saves it without end.
func TestWhatIsKeptInMemoryHasASize(t *testing.T) {
	y, _, _ := newKept(t)
	ctx, long := t.Context(), strings.Repeat("a", 11_000)
	mine := View{Name: "Ours", Mine: true, Columns: []string{"name"}}
	kept := FlowSpec{Name: "Logs", Object: "boat", Trigger: "changed", Within: []int64{y.berth}, Steps: []Step{{Do: "log", Message: "x"}}}
	for what, x := range map[string]struct {
		save func() error
		want string
	}{
		"a view's name": {func() error {
			v := mine
			v.Name = strings.Repeat("ż", 256)
			_, err := y.SaveView(ctx, y.cal, "boat", v)
			return err
		}, "255 characters"},
		"a view's filters": {func() error {
			v := mine
			v.Filters = []Filter{{"name", "contains", long}}
			_, err := y.SaveView(ctx, y.cal, "boat", v)
			return err
		}, "10,000 characters"},
		"a view's columns": {func() error {
			v := mine
			v.Columns = slices.Repeat(v.Columns, 5_000)
			_, err := y.SaveView(ctx, y.cal, "boat", v)
			return err
		}, "10,000 characters"},
		"a flow's steps": {func() error {
			f := kept
			f.Steps = []Step{{Do: "log", Message: strings.Repeat(long, 10)}}
			_, err := y.SaveFlow(ctx, y.cal, f)
			return err
		}, "100,000 characters"},
		"views": {func() (err error) {
			for n := 0; n <= viewsMost && err == nil; n++ {
				v := mine
				v.Name = fmt.Sprint(n)
				_, err = y.SaveView(ctx, y.cal, "boat", v)
			}
			return err
		}, "You have 200 views"},
		"flows": {func() (err error) {
			if _, err := y.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 200) INSERT INTO flow (name, within, created_by) SELECT 'f' || i, '[]', 3 FROM n`); err != nil {
				return err
			}
			_, err = y.SaveFlow(ctx, y.cal, kept)
			return err
		}, "You made 200 flows"},
	} {
		if err := x.save(); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: %v; want %s", what, err, x.want)
		}
	}
	if _, err := y.SaveView(ctx, y.ada, "boat", mine); err != nil {
		t.Error("somebody else's view, once Cal has as many as one may:", err)
	}
}

// What a step writes in one go has an end too, whatever each of its values comes to.
func TestAStepWritesNoMoreThanItMay(t *testing.T) {
	y := newQuay(t)
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(256 << 20))
	much := `{{name.replace("Tern", "` + strings.Repeat("a", 60_000) + `")}}`
	flow := y.on(FlowSpec{Name: "Writes", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "keep", Name: "one", Message: much}, {Do: "log", Message: strings.Repeat(much, 20)}}})
	keeps := y.on(FlowSpec{Name: "Keeps", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "keep", Name: "two", Message: much + much}}})
	if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": 9}, nil); err != nil {
		t.Fatal(err)
	}
	y.drain()
	if got := y.said(flow); !strings.HasPrefix(got, "failed:\nKept aaa") || !strings.HasSuffix(got, "This would come to over a million characters, the most a flow writes at once.") {
		t.Errorf("a text of twenty long values: %.60s ... %s", got, got[max(0, len(got)-90):])
	}
	if got := y.said(keeps); got != "failed:\nThat is over 100,000 characters, the most a flow keeps under one name." {
		t.Errorf("a value of two long ones: %.200s", got)
	}
}
