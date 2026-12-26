package engine

import (
	"context"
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
	own     map[string]bool
	apart   []string
	says    []func(ctx context.Context, v *Viewer, notices []Notice) error
	listed  []string
	tells   map[string]func(Notice, Reader) Telling

	gathering *Gathering
}

var noticeWords = map[string]i18n.Msg{
	"assigned":      i18n.T("notice.assigned", "Given to you"),
	"mentioned":     i18n.T("notice.mentioned", "You were mentioned"),
	"followed":      i18n.T("notice.followed", "A record you follow changed"),
	"approval":      i18n.T("notice.approval", "An approval waits for you"),
	"ask":           i18n.T("notice.ask", "Someone asks an Admin"),
	"allowed":       i18n.T("notice.allowed", "An Admin allowed what you asked for"),
	"said":          i18n.T("notice.said", "Someone wrote in a linked app"),
	"flow":          i18n.T("notice.flow", "A flow tells you"),
	"import":        i18n.T("notice.import", "An import finished"),
	"failed_job":    i18n.T("notice.failed_job", "Work in {app} failed"),
	"mailbox":       i18n.T("notice.mailbox", "Your mailbox must be connected again"),
	"passwords_off": i18n.T("notice.passwords_off", "An Admin stopped your mailbox"),
	"from_another":  i18n.T("notice.from_another", "Gmail put another address on your letter"),
	"unsent":        i18n.T("notice.unsent", "A letter of yours was not sent"),
	"merged":        i18n.T("notice.merged", "Records were merged"),
}

func (e *Engine) Notices(words map[string]i18n.Msg) { maps.Copy(e.notices.words, words) }

func (e *Engine) NoticeWords(kind string) i18n.Msg { return e.notices.words[kind] }

func (e *Engine) Noticed(step func(w *Work, id, user int64, kind string, record any) error) {
	e.notices.noticed = append(e.notices.noticed, step)
}

func (e *Engine) BellLine(line func(*Catalog, *Viewer) (due, about string)) {
	e.notices.lines = append(e.notices.lines, line)
}

// Tells leaves telling people of an object's changes, and of what is said on its records, to the app. A mention still rings.
func (e *Engine) Tells(object string) { e.notices.own[object] = true }

// Apart are the kinds of notice the bell keeps apart from what is for the person themselves, as of what they only follow.
func (e *Engine) Apart(kinds ...string) { e.notices.apart = append(e.notices.apart, kinds...) }

// NoticeSays fills in what an app has to say of each notice, as its reader may see it, in Notice.Says.
func (e *Engine) NoticeSays(fill func(ctx context.Context, v *Viewer, notices []Notice) error) {
	e.notices.says = append(e.notices.says, fill)
}

func (e *Engine) Untold(doing string) { e.notices.untold[doing] = true }
