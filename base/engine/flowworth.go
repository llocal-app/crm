package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/values"
)

// What a flow writes is worked out while its step holds the app's one write, so that it says what stands then. That may take
// momentWork, for a moment: a text that takes more is worked out first, in nobody's way, and the write begun again with it.
// All the texts of a run may take runWork. The Ifs of flows that a write may set off have readyWork, and startWork more for
// each of them.
const (
	momentWork = 1_000_000
	moment     = 100 * time.Millisecond
	runWork    = 50_000_000
	readyWork  = 2_000_000
	startWork  = 10_000
	askingWork = 1_000 // what one question to the database takes
)

type worded struct {
	value any
	blank []string
	told  bool
}

type longWork struct {
	key string
	d   *Doing
	do  func(*Doing) (any, error)
}

var errLong = errors.New("this takes longer than a write may wait")

// allow gives the texts to come so much work, and says what becomes of one that takes more: it is left out where nothing is said.
func (x *exec) allow(work int, until time.Time, over func(longWork) error) {
	x.may, x.over = &values.Allowance{Work: work, Until: until}, over
}

func (x *exec) allowRun() {
	x.allow(runWork-x.r.kept.Words, time.Time{}, func(longWork) error {
		x.r.worn = true
		return Refusing(400, i18n.T("flow.worn", "Its texts take more work than one run of a flow may do."))
	})
}

func (x *exec) allowMoment() {
	x.allow(min(momentWork, runWork-x.r.kept.Words), time.Now().Add(moment), func(l longWork) error {
		x.long = &l
		return errLong
	})
}

// took adds to the run's work what was taken of an allowance.
func (x *exec) took(of int) { x.r.kept.Words += of - x.may.Work }

func (d *Doing) worded(key string, do func(*Doing) (any, error)) (any, error) {
	x := d.exec
	key = fmt.Sprint(d.id, " ", key)
	if had, is := x.worded[key]; is {
		x.blanks(had.blank)
		x.r.told = x.r.told || had.told
		return had.value, nil
	}
	value, err := do(d)
	if x.may.Spent && x.over != nil {
		return nil, x.over(longWork{key, d, do})
	}
	return value, err
}

// workOut works out what took too long in a write that has been taken back.
func (x *exec) workOut(ctx context.Context) error {
	l, blank, told := x.long, x.blank, x.r.told
	x.long, x.blank, x.r.told = nil, nil, false
	x.allowRun()
	of, d := x.may.Work, *l.d
	d.Ctx, d.Q, d.W = ctx, x.e.db, nil
	value, err := l.do(&d)
	if x.took(of); x.may.Spent {
		err = x.over(*l)
	}
	if err == nil {
		if x.worded == nil {
			x.worded = map[string]worded{}
		}
		x.worded[l.key] = worded{value, x.blank, x.r.told}
	}
	x.blank, x.r.told = blank, told
	return err
}

// ready is what the flows a write may set off may take for their Ifs.
func (w *Work) ready() *values.Allowance {
	if w.ifs == nil {
		w.ifs = &values.Allowance{Work: readyWork}
	}
	w.ifs.Work, w.ifs.Spent = min(w.ifs.Work+startWork, readyWork), false
	return w.ifs
}

// questions counts what is asked of the database for a text.
type questions struct {
	Queryer
	may *values.Allowance
}

func (a questions) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	a.may.Take(askingWork)
	return a.Queryer.QueryContext(ctx, query, args...)
}

func (a questions) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	a.may.Take(askingWork)
	return a.Queryer.QueryRowContext(ctx, query, args...)
}
