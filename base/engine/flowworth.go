package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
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
	textWork   = 10_000_000
	runWork    = 50_000_000
	readyWork  = 2_000_000
	startWork  = 10_000
	askingWork = 1_000 // what one question to the database takes
	// againMost is how often a step's texts are worked out anew because what they read had changed.
	againMost = 5
)

var moment = 100 * time.Millisecond

// worded is a text worked out before its write, with what it read: it is right only while that stands.
type worded struct {
	value any
	blank []string
	told  bool
	row   map[string]any
	asked []question
}

type question struct {
	query  string
	args   []any
	answer [32]byte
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
	again int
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
		if stands, err := d.stands(had); err != nil {
			return nil, err
		} else if stands {
			x.blanks(had.blank)
			x.r.told = x.r.told || had.told
			return had.value, nil
		}
		delete(x.worded, key)
		if x.again++; x.again > againMost {
			x.r.shifts = true
			return nil, Refusing(409, i18n.T("flow.shifts", "What its texts read changed each time they were worked out."))
		}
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
	of, d, asked := x.may.Work, *l.d, []question{}
	d.Ctx, d.Q, d.W = ctx, questions{x.e.db, x.may, &asked}, nil
	value, err := l.do(&d)
	// What it read is looked at again in the write, which waits for no more than that.
	if x.took(of); x.may.Spent || len(asked) > momentWork/askingWork {
		err = x.over(*l)
	}
	if err == nil {
		x.worded[l.key] = worded{value, x.blank, x.r.told, d.Row, asked}
	}
	x.blank, x.r.told = blank, told
	return err
}

// had gives a step what was worked out for it before other work went first.
func (x *exec) had() {
	x.worded = map[string]worded{}
	if held, is := x.e.texts.LoadAndDelete(x.r.id); is {
		if a := held.(*keptAhead); a.turn == x.r.turn {
			x.worded, x.r.kept.Words, x.again = a.texts, a.took, a.again
		}
	}
}

func (x *exec) later() error {
	x.e.texts.Store(x.r.id, &keptAhead{x.r.turn, x.worded, x.r.kept.Words, x.again})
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

// stands is whether the record and all that a text read are as they were.
func (d *Doing) stands(had worded) (bool, error) {
	if !reflect.DeepEqual(had.row, d.Row) {
		return false, nil
	}
	for _, q := range had.asked {
		if answer, err := answerTo(d.Ctx, d.Q, q.query, q.args); err != nil || answer != q.answer {
			return false, err
		}
	}
	return true, nil
}

func answerTo(ctx context.Context, q Queryer, query string, args []any) (answer [32]byte, err error) {
	sum := sha256.New()
	err = Each(ctx, q, query, args, func(rows *sql.Rows) error {
		names, err := rows.Columns()
		if err != nil {
			return err
		}
		row := make([]any, len(names))
		for i := range row {
			row[i] = new(any)
		}
		err = rows.Scan(row...)
		for _, value := range row {
			fmt.Fprintf(sum, "%#v\x00", *value.(*any))
		}
		return err
	})
	return [32]byte(sum.Sum(nil)), err
}

// questions counts what is asked of the database for a text, and where they are kept, what each was answered: before the text
// has its own answer, so that a change between the two shows.
type questions struct {
	Queryer
	may  *values.Allowance
	kept *[]question
}

func (a questions) ask(ctx context.Context, query string, args []any) {
	if a.may.Take(askingWork); a.kept != nil && !a.may.Spent {
		answer, _ := answerTo(ctx, a.Queryer, query, args)
		*a.kept = append(*a.kept, question{query, args, answer})
	}
}

func (a questions) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	a.ask(ctx, query, args)
	return a.Queryer.QueryContext(ctx, query, args...)
}

func (a questions) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	a.ask(ctx, query, args)
	return a.Queryer.QueryRowContext(ctx, query, args...)
}
