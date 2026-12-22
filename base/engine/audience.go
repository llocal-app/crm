package engine

import (
	"fmt"

	"github.com/llocal-app/crm/base/i18n"
)

type Audience struct {
	Kind    string
	Named   string
	Among   func(v *Viewer, record string) string
	Label   i18n.Msg
	Offered func(v *Viewer) string
	// Object is what its kinds are records of, where they are: a move may bring one with what is kept to it.
	Object string
}

var Teams = Audience{
	Kind: "team", Label: i18n.T("share.team", "Team"), Named: `SELECT id, name FROM _group WHERE gone_at IS NULL`,
	Among: func(v *Viewer, _ string) string {
		return "SELECT value AS id FROM json_each('[" + Ints(v.Teams) + "]')"
	},
}

var Colleagues = Audience{
	Kind: "user", Label: i18n.T("share.person", "Person"), Named: `SELECT id, name FROM _user WHERE gone_at IS NULL AND name <> ''`,
	Among: func(v *Viewer, _ string) string { return fmt.Sprint("SELECT ", v.Self(), " AS id") },
}

func (a Audience) offered(v *Viewer) string {
	if a.Offered == nil {
		return a.Named
	}
	return a.Offered(v)
}
