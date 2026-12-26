package engine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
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

// Work that comes round by itself is put off and never given up, whatever becomes of it, and the Admins are told once each time.
func TestStandingWorkIsNeverGivenUp(t *testing.T) {
	y, came := newQuay(t), []time.Time{}
	y.Standing("rounds")
	does := func(what func() error) {
		y.Handle("rounds", func(_ context.Context, j *Job) error {
			came, j.Next = append(came, y.Now()), y.Now().Add(time.Minute)
			return what()
		})
	}
	if err := y.Queue(t.Context(), y.db, "rounds", "", y.Now()); err != nil {
		t.Fatal(err)
	}
	pass := func(d time.Duration, between func()) {
		for until := y.Now().Add(d); y.Now().Before(until); {
			over := make(chan struct{})
			go func() {
				defer close(over)
				y.Work(t.Context())
			}()
			<-over
			between()
			now := y.Now().Add(time.Minute)
			y.Now = func() time.Time { return now }
		}
	}
	told := func(what string, rings int) {
		t.Helper()
		if y.one(`SELECT count(*) FROM job WHERE kind = 'rounds' AND failed_at IS NOT NULL`) != "0" {
			t.Errorf("%s: it is given up", what)
		}
		if got := y.one(`SELECT count(*) / count(DISTINCT user_id) FROM notification WHERE kind = 'failed_job'`); got != fmt.Sprint(rings) {
			t.Errorf("%s: each Admin is told %s times", what, got)
		}
	}
	nothing := func() {}
	works := func() { does(func() error { return nil }) }
	stops := func() { does(func() error { runtime.Goexit(); return nil }) }

	stops()
	pass(12*time.Hour, nothing)
	if last := came[len(came)-1].Sub(came[len(came)-2]); last != 61*time.Minute || len(came) > 20 {
		t.Errorf("the app stopped at it %d times, the last %s after the one before", len(came), last)
	}
	told("stopped at each time", 1)
	works()
	pass(3*time.Hour, nothing)
	told("working again", 1)
	does(func() error { return errors.New("No road to the host.") })
	came = nil
	pass(12*time.Hour, nothing)
	if last := came[len(came)-1].Sub(came[len(came)-2]); last != time.Hour {
		t.Errorf("it failed %d times, the last %s after the one before", len(came), last)
	}
	told("failing each time", 2)
	if got := y.one(`SELECT body FROM notification WHERE kind = 'failed_job' ORDER BY id DESC LIMIT 1`); !strings.Contains(got, "No road to the host. It is tried again, an hour later at the most.") {
		t.Errorf("the bell says %s", got)
	}
	works()
	pass(2*time.Hour, nothing)
}

// What comes round to look is asked for once there is something to find, and all else when it is due.
func TestWorkIsAskedForWhenItFallsDue(t *testing.T) {
	y := newYard(t)
	y.Falls("rounds", `SELECT min(name) FROM lamp`)
	at := func(clock string) string { return "2026-03-01T" + clock + ":00Z" }
	if _, err := y.db.Exec(`DELETE FROM job; CREATE TABLE lamp (name TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ what, do, want string }{
		{"nothing is due: a day later is soon enough to look", ``, "2026-03-02T18:00:00Z"},
		{"rounds have nothing to find", `INSERT INTO job (kind, run_at) VALUES ('rounds', '` + at("17:01") + `')`, "2026-03-02T18:00:00Z"},
		{"a letter waits", `INSERT INTO job (kind, run_at) VALUES ('letter', '` + at("21:00") + `')`, at("21:00")},
		{"a lamp goes out before", `INSERT INTO lamp VALUES ('` + at("19:30") + `')`, at("19:30")},
		{"rounds don't come sooner than they may", `UPDATE job SET run_at = '` + at("20:00") + `' WHERE kind = 'rounds'`, at("20:00")},
		{"somebody is on them", `UPDATE job SET run_at = '` + at("17:01") + `', lease_ends_at = '` + at("22:00") + `' WHERE kind = 'rounds'`, at("21:00")},
		{"they were given up", `UPDATE job SET failed_at = '` + at("18:00") + `' WHERE kind = 'letter'`, at("22:00")},
	} {
		_, err := y.db.Exec(step.do)
		if got, failed := y.NextDue(y.ctx); err != nil || failed != nil || got.Format(Stamp) != step.want {
			t.Errorf("%s: %s, not %s (%v, %v)", step.what, got.Format(Stamp), step.want, err, failed)
		}
	}
	heard := make(chan time.Time, 9)
	y.Due, y.Sleep = func(at time.Time) { heard <- at }, func(time.Duration) {}
	if y.AtOnce(); (<-heard).Format(Stamp) != at("22:00") {
		t.Error("whoever asks for work hears another time")
	}
}

// An app that is asked to stop, as when it is updated, takes nothing up and waits for what it is at. What it doesn't live to see
// done is as good as never begun, unless it called outside: that ends after the usual number, and a letter has one name for good.
func TestAStopWaitsForWhatIsInHand(t *testing.T) {
	y, ctx := newQuay(t), t.Context()
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	// Each is an app of its own, at work on what is due as it is asked to stop.
	stopped := func(within time.Duration, at chan struct{}) {
		t.Helper()
		go y.Work(ctx)
		<-at
		if err := y.Stop(within); err != nil {
			t.Fatal(err)
		}
		if more, err := y.Work(ctx); more || err != nil {
			t.Errorf("an app that stops takes up more: %v", err)
		}
		y.hands.stopping.Store(false)
		now := y.Now().Add(6 * time.Minute)
		y.Now = func() time.Time { return now }
	}
	due := func(kind string, run func(context.Context, *Job) error) {
		t.Helper()
		if _, err := y.db.Exec(`UPDATE job SET run_at = '2030-01-01T00:00:00Z'`); err != nil {
			t.Fatal(err)
		}
		y.Handle(kind, run)
		if err := y.Queue(ctx, y.db, kind, "", y.Now()); err != nil {
			t.Fatal(err)
		}
	}

	at := make(chan struct{})
	due("ends soon", func(_ context.Context, j *Job) error {
		for at <- struct{}{}; !y.hands.stopping.Load(); time.Sleep(time.Millisecond) {
		}
		j.Done = true
		return nil
	})
	stopped(time.Minute, at)
	if got := y.one(`SELECT count(*) FROM job WHERE kind = 'ends soon'`); got != "0" {
		t.Error("the app didn't wait for what it was at")
	}
	for kind, calls := range map[string]bool{"goes on": false, "calls": true} {
		took := 0
		due(kind, func(ctx context.Context, _ *Job) error {
			if took++; calls {
				Outward(ctx)
			}
			at <- struct{}{}
			<-never
			return nil
		})
		for range triesMost {
			stopped(0, at)
		}
		if calls {
			for range 3 {
				y.Work(ctx)
			}
		}
		if got := y.one(`SELECT tries || ' ' || error FROM job WHERE kind = ?`, kind); took != triesMost || got != map[bool]string{false: "0 ", true: "6 The app stopped each of the 5 times this was tried."}[calls] {
			t.Errorf("%s: taken up %d times, and then %s", kind, took, got)
		}
	}

	host := &silent{at: at, never: never}
	y.Host = host
	y.Roads("notice", ByHost)
	if err := y.Post(ctx, y.db, "notice", Letter{From: 1, To: y.one(`SELECT email FROM _user WHERE id = 1`), Subject: "Hello", Body: "There"}); err != nil {
		t.Fatal(err)
	}
	for range triesMost {
		if _, err := y.db.Exec(`UPDATE job SET run_at = iif(kind = 'send_mail', ?, '2030-01-01T00:00:00Z')`, y.Stamp()); err != nil {
			t.Fatal(err)
		}
		now := y.Now().Add(2 * time.Hour)
		y.Now = func() time.Time { return now }
		stopped(0, at)
	}
	now := y.Now().Add(2 * time.Hour)
	y.Now = func() time.Time { return now }
	y.Work(ctx)
	if got := y.one(`SELECT state || ' ' || error FROM outbox`); len(host.took) != triesMost || got != "failed The app stopped each of the 5 times this was tried." {
		t.Errorf("the host took it %d times, and then %s", len(host.took), got)
	}
	if ids := slices.Compact(slices.Clone(host.took)); len(ids) != 1 || !strings.HasPrefix(ids[0], "<") {
		t.Errorf("one letter had the names %v", ids)
	}
}

// silent is a mail host that takes a letter, and never says so.
type silent struct {
	at, never chan struct{}
	took      []string
}

func (s *silent) Send(_ context.Context, m Message) (string, error) {
	s.took = append(s.took, m.ID)
	s.at <- struct{}{}
	<-s.never
	return "", errors.New("the app is gone")
}

// Work done that can't be written down, as on a full disk, is no work the app stopped at.
func TestAFullDiskIsNoFailure(t *testing.T) {
	y, done := newQuay(t), 0
	y.Handle("once", func(_ context.Context, j *Job) error { done++; j.Done = true; return nil })
	if err := y.Queue(t.Context(), y.db, "once", "", y.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := y.db.Exec(`CREATE TRIGGER full BEFORE DELETE ON job BEGIN SELECT RAISE(ABORT, 'database or disk is full'); END`); err != nil {
		t.Fatal(err)
	}
	hour := func() {
		for range 60 {
			y.Work(t.Context())
			now := y.Now().Add(time.Minute)
			y.Now = func() time.Time { return now }
		}
	}
	hour()
	if got := y.one(`SELECT coalesce(failed_at, 'goes on') || error FROM job WHERE kind = 'once'`); got != "goes on" || done < 9 {
		t.Errorf("after an hour with no room, done %d times: %s", done, got)
	}
	y.db.Exec(`DROP TRIGGER full`)
	hour()
	if got := y.one(`SELECT count(*) FROM job WHERE kind = 'once'`); got != "0" {
		t.Error("with room again it isn't done with")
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
	if _, err := y.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?) INSERT INTO _list_view (object_id, name, scope, columns, position, user_id, created_at, updated_at)
		SELECT (SELECT id FROM _object WHERE name = 'boat'), 'Moved ' || i, 'all', '[]', i, 1, '2026-03-06T09:00:00Z', '2026-03-06T09:00:00Z' FROM n; INSERT INTO share (kind, thing, audience) SELECT 'view', id, 'everyone' FROM _list_view WHERE name LIKE 'Moved %'`, viewsMost); err != nil {
		t.Fatal(err)
	}
	if _, err := y.SaveView(ctx, y.ada, "boat", mine); err != nil {
		t.Error("Ada's own view, once as many are for everybody:", err)
	}
}

// A view that is too long stops nothing but itself.
func TestALongViewIsLeftOut(t *testing.T) {
	t.Parallel()
	start := newApp(t)
	start(harbor)
	more := harbor
	more.Objects = append(slices.Clone(harbor.Objects), define.Object{Name: "buoy", Label: "Buoy", Fields: []define.Field{define.Text("name", "Buoy")}, Views: []define.View{
		{Name: "Far", Filters: []define.Filter{define.Where("name", "contains", strings.Repeat("a", 2*viewLongest))}}, {Name: "Near", Filters: []define.Filter{define.Where("name", "contains", "a")}}}})
	if got := (&quay{Engine: start(more), t: t}).one(`SELECT group_concat(name) FROM _list_view WHERE name IN ('Far', 'Near')`); got != "Near" {
		t.Errorf("made: %s", got)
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
