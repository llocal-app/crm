package app

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/llocal-app/crm/base/i18n"
)

// TestMain runs the tests from the repository's root, where the files they read live, and gives
// the package what the root package embeds in the binary.
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	skillTree = fstest.MapFS{}
	root := os.DirFS(".")
	fs.WalkDir(root, "skills", func(p string, d fs.DirEntry, err error) error {
		rest := strings.TrimPrefix(p, "skills/")
		if d.IsDir() || !(rest == "README.md" || rest == ".mcp.json" || strings.HasPrefix(rest, ".claude-plugin/") || strings.HasPrefix(rest, "crm-")) {
			return nil
		}
		raw, _ := fs.ReadFile(root, p)
		skillTree.(fstest.MapFS)[p] = &fstest.MapFile{Data: raw}
		return nil
	})
	integrationsGuide, _ = os.ReadFile("docs/INTEGRATIONS.md")
	figtree, _ = os.ReadFile("web/src/styles/fonts/figtree-latin.woff2")
	i18n.Lay(root)
	os.Exit(m.Run())
}
