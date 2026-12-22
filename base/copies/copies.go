// Package copies lays into an app what it compiles from its own folder but does not own: the
// shared screens from this module, and the kit's design system.
package copies

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/web"
)

type source struct {
	name  string
	files fs.FS
	to    string
}

func sources(app string) ([]source, error) {
	list := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "llocal.app/kit")
	list.Dir, list.Stderr = app, os.Stderr
	out, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("finding the kit: %w", err)
	}
	kit := filepath.Join(strings.TrimSpace(string(out)), "template/web/src")
	return []source{
		{"base/web", web.Files, "web/src/app/base"},
		{"base/i18n", i18n.Catalogs, "web/src/app/words"},
		{"the kit's app/ui", os.DirFS(filepath.Join(kit, "app/ui")), "web/src/app/ui"},
		{"the kit's styles", os.DirFS(filepath.Join(kit, "styles")), "web/src/styles"},
	}, nil
}

func read(files fs.FS) (map[string][]byte, error) {
	out := map[string][]byte{}
	return out, fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "en.json" {
			return err
		}
		out[name], err = fs.ReadFile(files, name)
		return err
	})
}

// Write replaces the copies in the app at a folder.
func Write(app string) error {
	all, err := sources(app)
	if err != nil {
		return err
	}
	for _, s := range all {
		to := filepath.Join(app, s.to)
		if err := os.RemoveAll(to); err != nil {
			return err
		}
		want, err := read(s.files)
		if err != nil {
			return err
		}
		for name, b := range want {
			file := filepath.Join(to, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(file, b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// Differences says, a line a file, where the app's copies are not what they were copied from.
func Differences(app string) ([]string, error) {
	all, err := sources(app)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range all {
		want, err := read(s.files)
		if err != nil {
			return nil, err
		}
		have, err := read(os.DirFS(filepath.Join(app, s.to)))
		if err != nil {
			return nil, err
		}
		names := map[string]bool{}
		for name := range want {
			names[name] = true
		}
		for name := range have {
			names[name] = true
		}
		for name := range names {
			if !bytes.Equal(want[name], have[name]) {
				out = append(out, fmt.Sprintf("%s is not the copy of %s in %s: change it there, then go run github.com/llocal-app/crm/base/cmd/copy", path.Join(s.to, name), name, s.name))
			}
		}
	}
	slices.Sort(out)
	return out, nil
}
