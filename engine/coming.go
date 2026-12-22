package engine

import "time"

// Coming is an object whose records lie on the timelines of the records they are about: with
// what is past once over, and before it, soonest first, until then.
type Coming struct {
	Object, History string // History is the event of a record's history that is shown with them
	Fields          []string
	At              string // the field whose time places one in the past
	// Over and Ahead say, over a column by its field's name, that one is past and that it is still
	// to come, and Order is the order of those.
	Over, Ahead, Order func(col func(string) string) string
	// About is the ids of those about the record rec stands for, or with own about it directly.
	About func(rec string, own bool) string
	// Day is where one to come goes among the others, and Dress adds to it what depends on today.
	Day   func(one map[string]any, zone *time.Location) string
	Dress func(one map[string]any, today string)
}

// Coming adds an object to timelines, its records before those of the ones added after it.
func (e *Engine) Coming(x Coming) { e.comings = append(e.comings, x) }

// Undone adds what else is done when a change is taken back from a timeline.
func (e *Engine) Undone(do func(w *work, change int64) error) { e.undone = append(e.undone, do) }

// col is where a field of the statement's own object is kept, by its name.
func (s *sel) col(name string) string { return s.column(s.root, s.root.o.byName[name]) }
