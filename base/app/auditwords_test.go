package app

import (
	"encoding/json"
	"testing"

	"github.com/llocal-app/crm/base/i18n"
)

// The sheet of the audit trail says what changed as somebody reads it, each setting by the name its page gives it.
func TestTheAuditsSheetInWords(t *testing.T) {
	a := &App{registry: registry{says: map[string]i18n.Msg{}}}
	a.SettingWords(map[string]i18n.Msg{"has_locks": {Key: "boats.locks", Text: "Boats are locked at night"}})
	for detail, want := range map[string]string{
		`{"was": {"has_locks": true, "berths": 12, "name": "Dee"}, "now": {"has_locks": false, "berths": 40, "name": "Dee"}}`: "Berths: 12 > 40; Boats are locked at night: yes > no",
		`{"was": {"crew": []}, "now": {"crew": [{"label": "Mate"}, "Cook"], "sail_area__c": null}}`:                           "Crew: nothing > Mate, Cook",
		`{"lead": "Ana", "berths": {"a": 1, "b": 2}}`:                                                                         "Berths: 2 set; Lead: Ana",
	} {
		if got := a.inWords(json.RawMessage(detail), "en"); got != want {
			t.Errorf("%s is said as %q, not %q", detail, got, want)
		}
	}
}
