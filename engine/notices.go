package engine

import "maps"

// notices are what an app adds to the bell.
type notices struct {
	words   map[string]string
	noticed []func(w *work, id, user int64, kind string, record any) error
	lines   []func(*Catalog, *Viewer) (due, about string)
	untold  map[string]bool
}

var noticeWords = map[string]string{"assigned": "Given to you", "mentioned": "You were mentioned", "followed": "A record you follow changed", "approval": "An approval waits for you",
	"flow": "A flow tells you", "import": "An import finished", "failed_job": "Work in the CRM failed", "merged": "Records were merged"}

// Notices names kinds of notice, in a few words each.
func (e *Engine) Notices(words map[string]string) { maps.Copy(e.notices.words, words) }

// NoticeWords are a kind of notice's.
func (e *Engine) NoticeWords(kind string) string { return e.notices.words[kind] }

// Noticed runs a step for every line put on someone's bell, in the write that puts it there.
func (e *Engine) Noticed(step func(w *work, id, user int64, kind string, record any) error) {
	e.notices.noticed = append(e.notices.noticed, step)
}

// BellLine gives the SQL of when a line's record, r, is due and what it is about, where the
// viewer may read them.
func (e *Engine) BellLine(line func(*Catalog, *Viewer) (due, about string)) {
	e.notices.lines = append(e.notices.lines, line)
}

// Untold says writes that come through something tell nobody a record was given to them: it tells
// them in its own words.
func (e *Engine) Untold(through string) { e.notices.untold[through] = true }
