package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Telling is a notice in words: what happened, what stands under it, and the page it opens where that is not its record's.
type Telling struct {
	Title      i18n.Msg
	Line, Page string
}

// Reader is in what language somebody reads, and by whose clock.
type Reader struct {
	Lang string
	Zone *time.Location
}

// Moment says a time as they read it.
func (r Reader) Moment(stamp string) string {
	at, _ := time.Parse(Stamp, stamp)
	at = at.In(r.Zone)
	return i18n.Day(r.Lang, at.Format(time.DateOnly)) + ", " + i18n.Clock(r.Lang, at)
}

// NoticeTold says a kind of the app's own as the bell's screen does. The sentence is given {actor} and {record}.
func (e *Engine) NoticeTold(kind string, tell func(n Notice, to Reader) Telling) {
	e.notices.tells[kind] = tell
}

// InWords says a notice for wherever it is read but in the bell here.
func (e *Engine) InWords(n Notice, to Reader) Telling {
	t := e.sayOf(n, to)
	actor, _, _ := strings.Cut(Str(n.ActorName), " ")
	args := map[string]any{"actor": actor, "record": e.recordTold(n)}
	maps.Copy(args, t.Title.Args)
	t.Title.Args = args
	if n.About != "" {
		t.Line = strings.TrimSuffix(autoNumber.ReplaceAllString(n.About, "#$1")+" · "+t.Line, " · ")
	}
	switch {
	case t.Page != "":
	case n.Page != "":
		t.Page = n.Page
	case n.Object != "":
		t.Page = fmt.Sprint("/o/", n.Object, "/", n.Record)
	case n.Report != nil:
		t.Page = fmt.Sprint("/reports/", n.Report)
	default:
		t.Page = "/"
	}
	return t
}

func (e *Engine) sayOf(n Notice, to Reader) Telling {
	said := func(is bool) string { return map[bool]string{true: "yes", false: "no"}[is] }
	tell := e.notices.tells[n.Kind]
	switch {
	case n.Flow != nil:
		return Telling{Title: n.Flow.Line(), Line: n.Flow.why(to.Lang)}
	case n.Ask != nil:
		key := map[bool]string{true: "bell.allowed", false: "bell.asks"}[n.Kind == "allowed"]
		return Telling{Title: i18n.Shown(key, "what", n.Ask.What, "address", n.Ask.Address, "named", said(n.Ask.Name != ""), "flow", flowNamed(n.Ask.Name)), Line: n.Ask.Place}
	case n.Teller != "":
		return Telling{Title: i18n.Shown("bell.teller", "on", said(n.Record != nil), "flow", flowNamed(n.Teller)), Line: n.Body}
	case tell != nil:
		return tell(n, to)
	case n.Kind == "said":
		who, words, _ := strings.Cut(n.Body, "\n")
		return Telling{Title: i18n.Shown("bell.said", "who", who), Line: strings.ReplaceAll(words, "\n", " ")}
	case n.Kind == "flow" && n.Record == nil:
		return Telling{Title: i18n.Shown("bell.flow"), Line: n.Body}
	}
	var paused struct {
		Hook string
		ID   int64
	}
	if n.Kind == "failed_job" && json.Unmarshal([]byte(n.Body), &paused) == nil && paused.Hook != "" {
		return Telling{Title: i18n.Shown("bell.hook_paused", "name", paused.Hook), Page: fmt.Sprint("/setup/api?hook=", paused.ID)}
	}
	return Telling{Title: i18n.Shown("bell.line", "kind", n.Kind, "by", said(n.ActorName != nil), "times", 0), Line: n.Body}
}

func flowNamed(flow string) i18n.Msg { return i18n.Shown("flow.named", "flow", flow) }

func (n *FlowNews) why(lang string) string {
	if n.Said == nil || i18n.English()[n.Said.Key] == "" {
		return n.Why
	}
	said := i18n.Shown(n.Said.Key)
	said.Args = n.Said.Args
	return said.In(lang)
}

var autoNumber = regexp.MustCompile(`^0*(\d+)$`)

// recordTold is what a record is called: its key before its title where it has both.
func (e *Engine) recordTold(n Notice) string {
	switch p := e.keys.Pattern; {
	case n.Subject == "":
		return autoNumber.ReplaceAllString(n.Name, "#$1")
	case p != "" && regexp.MustCompile(`^(?:`+p+`)$`).MatchString(n.Name):
		return n.Name + " " + n.Subject
	}
	return n.Subject
}
