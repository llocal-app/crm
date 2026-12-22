package engine

import "time"

type Coming struct {
	Object, History    string
	Fields             []string
	At                 string
	Over, Ahead, Order func(col func(string) string) string
	About              func(rec string, own bool) string
	Day                func(one map[string]any, zone *time.Location) string
	Dress              func(one map[string]any, today string)
}

func (e *Engine) Coming(x Coming) { e.comings = append(e.comings, x) }

func (e *Engine) Undone(do func(w *Work, change int64) error) { e.undone = append(e.undone, do) }
