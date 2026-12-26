package engine

import (
	"encoding/json"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// noticesTold says the CRM's own notices for another app's bell, in the words of the bell here.
func (e *Engine) noticesTold() {
	yes := map[bool]string{true: "yes", false: "no"}
	for kind, page := range map[string]string{"wrote": "", "sla_warning": "", "sla_breach": "", "mailbox": "/connections", "passwords_off": "/connections", "from_another": "/connections"} {
		e.NoticeTold(kind, func(n base.Notice, _ base.Reader) base.Telling {
			t := base.Telling{Title: i18n.Shown("bell."+kind, "address", n.Body), Page: page}
			if kind == "wrote" {
				t.Line = n.Body
			}
			return t
		})
	}
	e.NoticeTold("task_due", func(n base.Notice, to base.Reader) base.Telling {
		return base.Telling{Title: i18n.Shown("bell.task_due", "late", yes[n.Due != "" && n.Due < e.Now().In(to.Zone).Format(time.DateOnly)])}
	})
	e.NoticeTold("booking", func(n base.Notice, to base.Reader) base.Telling {
		var is struct{ Did, Page, At, Was string }
		json.Unmarshal([]byte(n.Body), &is)
		t := base.Telling{Title: i18n.Shown("bell.booking", "did", is.Did, "page", is.Page, "by", yes[n.ActorName != nil]), Line: to.Moment(is.At)}
		if is.Was != "" {
			t.Line = i18n.Shown("bell.booking_moved", "was", to.Moment(is.Was), "at", t.Line).In(to.Lang)
		}
		return t
	})
	e.NoticeTold(sameIssue, func(n base.Notice, _ base.Reader) base.Telling {
		return base.Telling{Title: i18n.Shown("bell.same_issue"), Line: base.Str(n.Says)}
	})
	e.NoticeTold("unsent", func(n base.Notice, _ base.Reader) base.Telling {
		return base.Telling{Title: i18n.Shown("bell.unsent", "on", yes[n.Record != nil]), Line: n.Body}
	})
	e.NoticeTold("stranger", func(n base.Notice, _ base.Reader) base.Telling {
		var is struct{ Who, Subject string }
		json.Unmarshal([]byte(n.Body), &is)
		return base.Telling{Title: i18n.Shown("bell.stranger", "who", is.Who), Line: is.Subject, Page: "/unfiled"}
	})
	e.NoticeTold("quote", func(n base.Notice, _ base.Reader) base.Telling {
		return base.Telling{Title: i18n.Shown("bell.quote", "answer", n.Body)}
	})
	e.NoticeTold("mail_asked", func(n base.Notice, _ base.Reader) base.Telling {
		return base.Telling{Title: i18n.Shown(map[bool]string{true: "bell.chat_asked", false: "bell.mail_asked"}[n.Body == "chat"]), Page: "/setup/connections"}
	})
}
