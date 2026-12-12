package app

import (
	"context"
	"io"
	"io/fs"
	"log"
	"os"
	"regexp"
	"time"

	"llocal.app/kit"
	"llocal.app/kit/recipe"

	"github.com/llocal-app/crm/engine"
)

// Assets are the files the binary carries, which the root package embeds: the skills folder
// (rooted at skills/), docs/INTEGRATIONS.md and the help pages' font.
type Assets struct {
	Skills       fs.FS
	Integrations []byte
	Figtree      []byte
}

// Run is the CRM's server.
func Run(a Assets) {
	skillTree, integrationsGuide, figtree = a.Skills, a.Integrations, a.Figtree
	// A formula's SQL reading calls functions of the formula package: SQLite is given them
	// before the kit opens the database.
	engine.Register()
	app := kit.New()
	if _, err := setup(app); err != nil {
		log.Fatal(err)
	}
	app.Run()
}

// setup is the CRM on the kit's app: the engine, its routes and its stream of changes.
func setup(app *kit.App) (*engine.Engine, error) {
	if _, done := log.Writer().(unsigned); !done {
		log.SetOutput(unsigned{log.Writer()})
	}
	rec, err := recipe.Load("llocal.json")
	if err != nil {
		return nil, err
	}
	// CRM_CLOCK stops the clock at one moment: the demo photographed, and figures that move
	// with the time read the same on every screen. Never set for a company's own use.
	now := time.Now
	if at := os.Getenv("CRM_CLOCK"); at != "" {
		stopped, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, err
		}
		now = func() time.Time { return stopped }
	}
	e, err := engine.Open(context.Background(), app.DB, now)
	if err != nil {
		return nil, err
	}
	e.Before("campaign", campaignStatuses)
	steps(e, app.DB)
	if err := readyMade(context.Background(), e); err != nil {
		return nil, err
	}
	who := newPeople(app, rec)
	e.People, e.Data, e.URL = who.number, app.Files, os.Getenv("LLOCAL_URL")
	e.SetKey(os.Getenv("CRM_SEAL_KEY"))
	live := newHub(who.viewer, e.Sees)
	e.Changed = live.publish
	routes(app, e, who, live)
	return e, nil
}

// signature is the part of a customer's link that makes it theirs: an id, a dash, and the
// signature in 32 hex digits.
var signature = regexp.MustCompile(`\b([0-9]+)-[0-9a-f]{32}\b`)

// unsigned is the server's log with the signature cut from every customer's link in it. The
// kit logs the path of a request that failed, a link's path holds its signature, and whoever
// reads the log (an Admin, on the CRM's page at llocal) could otherwise open the link as the
// customer.
type unsigned struct{ to io.Writer }

func (u unsigned) Write(p []byte) (int, error) {
	if _, err := u.to.Write(signature.ReplaceAll(p, []byte("${1}-…"))); err != nil {
		return 0, err
	}
	return len(p), nil
}
