package app

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"github.com/llocal-app/crm/base/app"
	"llocal.app/kit"
)

// TestMain runs the tests from the repository's root, where the files they read live, and gives
// the package what the root package embeds in the binary.
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	skills := fstest.MapFS{}
	root := os.DirFS(".")
	fs.WalkDir(root, "skills", func(p string, d fs.DirEntry, err error) error {
		rest := strings.TrimPrefix(p, "skills/")
		if d.IsDir() || !(rest == "README.md" || rest == ".mcp.json" || strings.HasPrefix(rest, ".claude-plugin/") || strings.HasPrefix(rest, "crm-")) {
			return nil
		}
		raw, _ := fs.ReadFile(root, p)
		skills[p] = &fstest.MapFile{Data: raw}
		return nil
	})
	guide, _ := os.ReadFile("docs/INTEGRATIONS.md")
	font, _ := os.ReadFile("web/src/styles/fonts/figtree-latin.woff2")
	assets = Assets{Skills: skills, Integrations: guide, Figtree: font, Words: root}
	i18n.Lay(root)
	base.ReadFor = time.Minute
	os.Exit(m.Run())
}

var assets Assets

func setup(k *kit.App) (*api, error) {
	spec, a := crmOf(assets)
	_, err := app.Start(spec, k)
	return a, err
}

func stamp(at time.Time) string { return at.UTC().Format(base.Stamp) }
