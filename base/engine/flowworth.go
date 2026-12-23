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
// One text may take textWork, and all of a run's runWork. The Ifs of flows that a write may set off have readyWork, and
// startWork more for each of them.
const (
	momentWork = 1_000_000
	moment     = 100 * time.Millisecond
	textWork   = 10_000_000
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

// keptAhead are the texts of a run's step worked out while its write hasn't had them yet, and what they took.
type keptAhead struct {
	turn  int
	texts map[string]worded
	took  int
}

var (
	errLong = errors.New("this takes longer than a write may wait")
	// errLater has other work go first. What is worked out already is kept until then.
	errLater = errors.New("the step goes on in a moment")
	errIf    = Refusing(400, i18n.T("flow.if_worn", "What its If asks takes more work than somebody’s change may wait for, so it did nothing."))
)

// allow gives the texts to come so much work, and says what becomes of one that takes more: it is left out where nothing is said.
func (x *exec) allow(work int, until time.Time, over func(longWork) error) {
	x.may, x.over = &values.Allowance{Work: work, Until: until}, over
}

func (x *exec) allowRun() {
	x.allow(min(textWork, runWork-x.r.kept.Words), time.Time{}, func(longWork) error {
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
		x.worded[l.key] = worded{value, x.blank, x.r.told}
	}
	x.blank, x.r.told = blank, told
	return err
}

// had gives a step what was worked out for it before other work went first.
func (x *exec) had() {
	x.worded = map[string]worded{}
	if held, is := x.e.texts.LoadAndDelete(x.r.id); is {
		if a := held.(*keptAhead); a.turn == x.r.turn {
			x.worded, x.r.kept.Words = a.texts, a.took
		}
	}
}

func (x *exec) later() error {
	x.e.texts.Store(x.r.id, &keptAhead{x.r.turn, x.worded, x.r.kept.Words})
	return errLater
}

// allowIf is what the flows a write may set off may take for their Ifs.
func (w *Work) allowIf(x *exec) {
	if w.ifs == nil {
		w.ifs = &values.Allowance{Work: readyWork}
	}
	w.ifs.Work, w.ifs.Spent = min(w.ifs.Work+startWork, readyWork), false
	x.may, x.over = w.ifs, func(longWork) error { return errIf }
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
