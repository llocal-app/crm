package app

import (
	"crypto/rand"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// refusals are what was refused to people on their way back from another site, kept a while for the page they come back to. Its link
// carries a code alone, so that nobody has the app say words of theirs.
type refusals struct {
	sync.Mutex
	by map[string]refused
}

type refused struct {
	to  int64
	at  time.Time
	why *engine.Error
}

func (a *App) Refused(v *engine.Viewer, why *engine.Error) (code string) {
	a.refusals.Lock()
	defer a.refusals.Unlock()
	maps.DeleteFunc(a.refusals.by, func(_ string, x refused) bool { return time.Since(x.at) > 10*time.Minute })
	one := refused{at: time.Now(), why: why}
	if v != nil {
		one.to = v.ID
	}
	code = rand.Text()
	a.refusals.by[code] = one
	return code
}

// refused answers as what was refused did, to whom it was.
func (a *App) refused(v *engine.Viewer, r *http.Request) (any, error) {
	a.refusals.Lock()
	defer a.refusals.Unlock()
	if one, is := a.refusals.by[r.PathValue("code")]; is && one.to == v.ID {
		return nil, one.why
	}
	return nil, engine.Refusing(http.StatusNotFound, i18n.T("refused.again", "That didn’t work. Try again."))
}
