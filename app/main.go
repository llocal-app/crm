package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"regexp"
	"slices"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

type Assets struct {
	Skills       fs.FS
	Integrations []byte
	Figtree      []byte
	Words        fs.FS
}

type api struct {
	*app.App
	e *engine.Engine
}

func Run(a Assets) {
	spec, _ := crmOf(a)
	app.Run(spec)
}

func crmOf(assets Assets) (app.Spec, *api) {
	figtree = assets.Figtree
	if _, done := log.Writer().(unsigned); !done {
		log.SetOutput(unsigned{log.Writer()})
	}
	a := &api{e: &engine.Engine{}}
	return app.Spec{Name: "crm", Title: "CRM", Version: Version, Words: assets.Words, Skills: assets.Skills, Guide: assets.Integrations,
		Engine: []func(*base.Engine){a.e.Register},
		Parts:  []func(*app.App){func(on *app.App) { a.App = on; a.register() }}}, a
}

func (a *api) register() {
	for _, part := range []func(){a.home, a.places, a.pages, a.tools, a.setup, a.ready, a.checklist, a.activities, a.sales, a.quotes, a.service, a.pulls,
		a.mailRoutes, a.chatRoutes, a.enrichRoutes, a.routingRoutes, a.prospectingRoutes} {
		part()
	}
}

func (a *api) home() {
	a.Home = func(v *base.Viewer) string {
		if slices.Contains(v.Roles, "support") && !slices.Contains(v.Roles, "sales") {
			return "service"
		}
		return "sales"
	}
	a.Setting(app.Setting{Name: "queue_team_id", Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
		team, ok := app.Read[*int64](raw)
		if ok && team == nil {
			return nil, nil
		}
		if !ok || !slices.Contains(a.e.Catalog().ByName["case"].Teams, *team) {
			bad := i18n.T("me.queue_team", "The queue's team is a team that holds cases, or null for every team.")
			return nil, &bad
		}
		return *team, nil
	}})
	a.Mail = app.Mail{
		On: func(ctx context.Context) (on bool, err error) {
			return on, a.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mailbox)`).Scan(&on)
		},
		Send: func(ctx context.Context, tx *sql.Tx, l app.Letter) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES ('report', ?, json_array(?), ?, ?, ?, ?6, ?6)`,
				l.From, l.To, l.Subject, l.Body, l.Notice, a.e.Stamp())
			return err
		},
	}
}

var signature = regexp.MustCompile(`\b([0-9]+)-[0-9a-f]{32}\b`)

// unsigned cuts the signature from every customer's link in the log: whoever reads the log could otherwise open the link as the customer.
type unsigned struct{ to io.Writer }

func (u unsigned) Write(p []byte) (int, error) {
	if _, err := u.to.Write(signature.ReplaceAll(p, []byte("${1}-…"))); err != nil {
		return 0, err
	}
	return len(p), nil
}
