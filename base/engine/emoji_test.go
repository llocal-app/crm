package engine

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"
)

const pixel = "\x89PNG\r\n\x1a\n"

func (e *Engine) filesKept(t *testing.T) (n int) {
	t.Helper()
	fs.WalkDir(e.Data.FS(), ".", func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n
}

func TestACompanysOwnEmoji(t *testing.T) {
	y, there := newYard(t), newApp(t)(harborYard)
	ada, bo, cal := y.readers[0], y.readers[1], &Viewer{ID: 3, Name: "Cal"}
	y.EmojiBy(func(v *Viewer) bool { return v.ID != 3 })
	add := func(v *Viewer, name, means, picture, still string) func() error {
		return func() error { return y.AddEmoji(y.ctx, v, NewEmoji{name, means, []byte(picture), []byte(still)}) }
	}
	remove := func(v *Viewer, name string) func() error {
		return func() error { return y.RemoveEmoji(y.ctx, v, name) }
	}
	open := func(on bool) func() error {
		return func() error {
			s, err := y.Company(y.ctx, ada)
			s.EmojiOpen = &on
			return CmpErr(err, y.SetCompany(y.ctx, ada, *s))
		}
	}
	note, err := y.WriteNote(y.ctx, ada, Note{Records: []int64{y.ids["Hull"]}, Body: "Done :ship-it:"})
	if err != nil {
		t.Fatal(err)
	}
	react := func(emoji string) func() error { return func() error { return y.React(y.ctx, bo, note, emoji, true) } }
	for _, step := range []struct {
		does string
		do   func() error
		want string // what it is refused with, or, after a colon, the names there are then
	}{
		{"Bo adds one", add(bo, " :Ship-It: ", "", pixel+"ship", ""), ": ship-it"},
		{"one that moves", add(ada, "żagiel", "", "GIF89a moves", pixel+"stands"), ": ship-it żagiel"},
		{"another of its name", add(ada, "ship-it", "", pixel+"ship", ""), "There’s a :ship-it: already"},
		{"another name for it", add(ada, "sent", ":ship-it:", "", ""), ": sent=:ship-it: ship-it żagiel"},
		{"and one for that", add(ada, "gone", "sent", "", ""), ": gone=:ship-it: sent=:ship-it: ship-it żagiel"},
		{"one for what everyone has", add(ada, "hooray", "🎉", "", ""), ": gone=:ship-it: hooray=🎉 sent=:ship-it: ship-it żagiel"},
		{"one for nothing there is", add(ada, "x", ":nothing:", "", ""), "another name for one emoji"},
		{"no name", add(ada, "a b", "", pixel, ""), "letters, numbers"},
		{"no picture", add(ada, "x", "", "<svg onload=x>", ""), "a PNG, a JPEG"},
		{"one too large", add(ada, "x", "", pixel+strings.Repeat("x", emojiMost), ""), "128 KB at most"},
		{"somebody from outside", add(cal, "x", "", pixel, ""), "An Admin adds"},
		{"kept to Admins", open(false), ": gone=:ship-it: hooray=🎉 sent=:ship-it: ship-it żagiel"},
		{"so Bo adds none", add(bo, "x", "", pixel, ""), "An Admin adds"},
		{"a reaction by its other name", react(":sent:"), ": gone=:ship-it: hooray=🎉 sent=:ship-it: ship-it żagiel"},
		{"by one for what everyone has", react(":hooray:"), ": gone=:ship-it: hooray=🎉 sent=:ship-it: ship-it żagiel"},
		{"by one there isn't", react(":nothing:"), "React with one emoji"},
		{"Bo takes Ada's away", remove(bo, "żagiel"), "Whoever added it"},
	} {
		if err := step.do(); !strings.HasPrefix(step.want, ":") {
			if err == nil || !strings.Contains(err.Error(), step.want) {
				t.Errorf("%s: %v", step.does, err)
			}
			continue
		} else if err != nil {
			t.Fatalf("%s: %v", step.does, err)
		}
		if got := ":" + y.emojiSaid(t); got != step.want {
			t.Errorf("%s: %s, not %s", step.does, got, step.want)
		}
	}
	if said := asJSON(first(y.Timeline(y.ctx, ada, "chore", y.ids["Hull"], []string{"note"}, "", 0)).Past); !strings.Contains(said, `"emoji":":ship-it:"`) || !strings.Contains(said, `"emoji":"🎉"`) {
		t.Errorf("they are kept as %s", said)
	}

	pictures := func(e *Engine) (out string) {
		for _, one := range first(e.Emoji(y.ctx)) {
			for _, at := range []string{one.Picture, one.Still} {
				var id int64
				fmt.Sscanf(at, "/api/emoji/%d?", &id)
				if f, kind, err := e.EmojiFile(y.ctx, id, strings.HasSuffix(at, "&still")); at != "" && err == nil {
					b, _ := io.ReadAll(f)
					out += fmt.Sprintf("%s %s %s;", one.Name, kind, bytes.TrimPrefix(b, []byte(pixel)))
				}
			}
		}
		return out
	}
	const all = "ship-it image/png ship;żagiel image/gif GIF89a moves;żagiel image/png stands;"
	y.carry(t, there, false)
	if y.emojiSaid(t) != there.emojiSaid(t) || pictures(y.Engine) != all || pictures(there) != all {
		t.Errorf("moved, they are%s: %s, not%s: %s", there.emojiSaid(t), pictures(there), y.emojiSaid(t), pictures(y.Engine))
	}
	if err := CmpErr(y.RemoveEmoji(y.ctx, bo, "ship-it"), y.RemoveEmoji(y.ctx, ada, "żagiel")); err != nil || y.emojiSaid(t) != " hooray=🎉" || y.filesKept(t) != 0 {
		t.Errorf("taken away: %v,%s, and %d files left", err, y.emojiSaid(t), y.filesKept(t))
	}
}

func (e *Engine) emojiSaid(t *testing.T) (out string) {
	t.Helper()
	for _, one := range first(e.Emoji(t.Context())) {
		if out += " " + one.Name; one.Means != "" {
			out += "=" + one.Means
		}
	}
	return out
}
