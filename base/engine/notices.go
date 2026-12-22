package engine

import "maps"

type notices struct {
	words   map[string]string
	noticed []func(w *Work, id, user int64, kind string, record any) error
	lines   []func(*Catalog, *Viewer) (due, about string)
	untold  map[string]bool
}

var noticeWords = map[string]string{"assigned": "Given to you", "mentioned": "You were mentioned", "followed": "A record you follow changed", "approval": "An approval waits for you",
	"flow": "A flow tells you", "import": "An import finished", "failed_job": "Work in the CRM failed", "merged": "Records were merged"}

func (e *Engine) Notices(words map[string]string) { maps.Copy(e.notices.words, words) }

func (e *Engine) NoticeWords(kind string) string { return e.notices.words[kind] }

func (e *Engine) Noticed(step func(w *Work, id, user int64, kind string, record any) error) {
	e.notices.noticed = append(e.notices.noticed, step)
}

func (e *Engine) BellLine(line func(*Catalog, *Viewer) (due, about string)) {
	e.notices.lines = append(e.notices.lines, line)
}

func (e *Engine) Untold(through string) { e.notices.untold[through] = true }
