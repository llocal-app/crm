package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
	"llocal.app/kit/recipe"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// Assets are the files the binary carries, which the root package embeds: the skills folder
// (rooted at skills/), docs/INTEGRATIONS.md, the help pages' font and the catalogs (i18n/<lang>.json).
type Assets struct {
	Skills       fs.FS
	Integrations []byte
	Figtree      []byte
	Words        fs.FS
}

// Run is the CRM's server.
func Run(a Assets) {
	skillTree, integrationsGuide, figtree = a.Skills, a.Integrations, a.Figtree
	i18n.Lay(a.Words)
	// A formula's SQL reading calls functions of the formula package: SQLite is given them
	// before the kit opens the database.
	base.Register()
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
	key, err := sealKey()
	if err != nil {
		return nil, err
	}
	e.SetKey(key)
	live := newHub(who.viewer, e.Sees)
	e.Changed = live.publish
	routes(app, e, who, live)
	return e, nil
}

// sealKey is the key secrets are sealed with: CRM_SEAL_KEY, as llocal gives it, or the one kept
// in the file CRM_SEAL_KEY_FILE names, run by yourself. The CRM makes that file at its first
// start, 32 random bytes in hex that only its owner may read, so whoever starts it names the
// file and never handles the key.
func sealKey() (string, error) {
	key, file := os.Getenv("CRM_SEAL_KEY"), os.Getenv("CRM_SEAL_KEY_FILE")
	switch {
	case file == "":
		return key, nil
	case key != "":
		return "", errors.New("CRM_SEAL_KEY and CRM_SEAL_KEY_FILE are both set: set one")
	}
	fi, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		b := make([]byte, 32)
		rand.Read(b)
		key = hex.EncodeToString(b)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(file, []byte(key+"\n"), 0o600); err != nil {
			return "", err
		}
		log.Printf("Made the CRM's seal key in %s. Keep that file, and a copy of it: with another key, every connection must be made again.", file)
		return key, nil
	}
	if err != nil {
		return "", err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s can be read by others (%v): it holds the CRM's seal key, so make it yours alone with chmod 600 %s", file, fi.Mode().Perm(), file)
	}
	raw, err := os.ReadFile(file)
	if key = strings.TrimSpace(string(raw)); err == nil && len(key) < 32 {
		err = fmt.Errorf("%s holds no key of 32 characters or more", file)
	}
	return key, err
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
