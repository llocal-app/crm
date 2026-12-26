package copies

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// A mask is drawn in black for what shows, and #0000 is nothing at all in either look.
var (
	unseen   = regexp.MustCompile(`mask(-image)?:[^;}]*|#0000\b|/\*(?s:.*?)\*/`)
	number   = `(rgb|hsl)a?\(\s*[\d.]|(oklch|oklab|lch|lab|hwb)\(\s*[\d.]`
	byHand   = regexp.MustCompile(`#[\da-fA-F]{3,8}\b|` + number + `|[:\s,(](white|black)\b[^-:{]*[;}]`)
	inCode   = regexp.MustCompile("[\"'`(]#[\\da-fA-F]{3,8}[\"'`;,) ]|[:,]\\s*#[\\da-fA-F]{3,8}[\"'`;,)]|" + number)
	inStyles = regexp.MustCompile("(?s)styles:\\s*\\[?`(.*?)`")
	accent   = regexp.MustCompile(`--accent:[^;]*;`)
)

// Colours names each colour an app's own screens write by hand. A page has two looks and only a name has two values, so a colour has its name
// in the app's colours.css, both values side by side. What is made up for app/mock, a face or a picture, is drawn in its own.
func Colours(app string) ([]string, error) {
	return coloured(os.DirFS(filepath.Join(app, "web/src")), "app/base", "app/ui", "app/mock", "styles")
}

func coloured(files fs.FS, but ...string) (out []string, err error) {
	return out, fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, copied := range but {
			if name == copied {
				return fs.SkipDir
			}
		}
		kind := path.Ext(name)
		if d.IsDir() || path.Base(name) == "colours.css" || kind != ".css" && kind != ".ts" {
			return nil
		}
		b, err := fs.ReadFile(files, name)
		src := unseen.ReplaceAllString(accent.ReplaceAllString(string(b), ""), "")
		found := byHand.FindAllStringIndex(src, -1)
		if kind == ".ts" {
			found = inCode.FindAllStringIndex(src, -1)
			for _, at := range inStyles.FindAllStringSubmatchIndex(src, -1) {
				for _, in := range byHand.FindAllStringIndex(src[at[2]:at[3]], -1) {
					found = append(found, []int{at[2] + in[0], at[2] + in[1]})
				}
			}
		}
		for _, at := range found {
			out = append(out, fmt.Sprintf("%s:%d writes %s by hand: give it a name in colours.css, with a value for each look", name, 1+strings.Count(src[:at[0]], "\n"), strings.TrimSpace(src[at[0]:at[1]])))
		}
		return err
	})
}
