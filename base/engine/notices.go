package engine

import (
	"maps"

	"github.com/llocal-app/crm/base/i18n"
)

type notices struct {
	words   map[string]i18n.Msg
	noticed []func(w *Work, id, user int64, kind string, record any) error
	lines   []func(*Catalog, *Viewer) (due, about string)
	untold  map[string]bool
	mailed  []string
	wording map[string]func(*Work, *Letter) error
}

var noticeWords = map[string]i18n.Msg{
	"assigned":   i18n.T("notice.assigned", "Given to you"),
	"mentioned":  i18n.T("notice.mentioned", "You were mentioned"),
	"followed":   i18n.T("notice.followed", "A record you follow changed"),
	"approval":   i18n.T("notice.approval", "An approval waits for you"),
	"flow":       i18n.T("notice.flow", "A flow tells you"),
	"import":     i18n.T("notice.import", "An import finished"),
	"failed_job": i18n.T("notice.failed_job", "Work in {app} failed"),
	"merged":     i18n.T("notice.merged", "Records were merged"),
}

func (e *Engine) Notices(words map[string]i18n.Msg) { maps.Copy(e.notices.words, words) }

func (e *Engine) NoticeWords(kind string) i18n.Msg { return e.notices.words[kind] }

func (e *Engine) Noticed(step func(w *Work, id, user int64, kind string, record any) error) {
	e.notices.noticed = append(e.notices.noticed, step)
}

func (e *Engine) BellLine(line func(*Catalog, *Viewer) (due, about string)) {
	e.notices.lines = append(e.notices.lines, line)
}

func (e *Engine) Untold(through string) { e.notices.untold[through] = true }
