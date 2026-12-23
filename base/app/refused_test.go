package app

import (
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// What was refused on the way back from another site is said to whom it was, by a code that says nothing itself.
func TestWhatWasRefusedIsKeptByACode(t *testing.T) {
	h := newHarbor(t, func(*engine.Engine) {}, func(*App) {})
	code := h.Refused(&engine.Viewer{ID: 2}, engine.Refusing(403, i18n.T("connect.not_yours", "Someone else started this sign-in: only they can finish it.")))
	for _, x := range []struct {
		who        person
		code, said string
	}{{bo, code, "Someone else started this"}, {cal, code, "Try again"}, {bo, "Your-key-was-stolen", "Try again"}} {
		if status, said := h.try(x.who, "", "GET", "/api/refused/"+x.code, nil, nil); status < 400 || !strings.Contains(said, x.said) || strings.Contains(said, "stolen") {
			t.Errorf("%s reads %d %s by %s", x.who.name, status, said, x.code)
		}
	}
}
