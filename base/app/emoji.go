package app

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) emojiRoutes(on shared) {
	on.Get("/api/emoji", a.As(func(_ *engine.Viewer, r *http.Request) (any, error) { return a.E.Emoji(r.Context()) }))
	on.Post("/api/emoji", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.NewEmoji
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.AddEmoji(r.Context(), v, in)
	}))
	on.Get("/api/emoji/{id}", a.Stream(a.emojiPicture))
	on.Delete("/api/emoji/{name}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveEmoji(r.Context(), v, r.PathValue("name"))
	}))
	on.Tool("GET /api/emoji", kit.Tool{Name: "list_emoji", Title: "List the company's own emoji",
		Description: "The emoji this company added beside those everyone has, by name: write one in words, or react with it, as :name:. One with means is another name for that."})
	on.Tool("POST /api/emoji", kit.Tool{Name: "add_emoji", Title: "Add an emoji",
		Description: "Adds one of the company's own, for everyone here: a picture, or another name for an emoji there is. Ask the person first.",
		Input:       Args("name string: letters, numbers, - and _, like ship-it", "picture? string: a square PNG, GIF, JPEG or WebP of 128 KB at most, in base64", "means? string: 🎉 or :party:, in place of a picture")})
	on.Tool("DELETE /api/emoji/{name}", kit.Tool{Name: "remove_emoji", Title: "Remove an emoji",
		Description: "Takes away an emoji the person added, or as an Admin any of the company's own, with its other names. Where it was used its name is left. Ask the person first.", Input: Args("name string: as list_emoji has it")})
}

// Its address changes with its picture, so what a browser has of it is good for as long as it likes.
func (a *App) emojiPicture(_ *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	f, kind, err := a.E.EmojiFile(r.Context(), ID(r), r.URL.Query().Has("still"))
	if err != nil {
		return err
	}
	defer f.Close()
	pictureHead(w, kind, "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}

func pictureHead(w http.ResponseWriter, kind, keep string) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", keep)
	h.Set("Content-Type", kind)
}

type emojiUse struct {
	Tone int                `json:"tone"`
	Used map[string]float64 `json:"used"`
}

// keepEmoji is somebody's skin tone, 1 to 5 or 0 for none, and how much they use each emoji.
func keepEmoji(raw json.RawMessage) (any, *i18n.Msg) {
	use, ok := Read[emojiUse](raw)
	kept, _ := json.Marshal(use)
	if !ok || use.Tone < 0 || use.Tone > 5 || len(kept) > 4<<10 {
		return bad(i18n.T("me.emoji", "What you do with emoji is a skin tone from 0 to 5 and how much you use each: {example}.", "example", `{"tone": 0, "used": {"🎉": 3}}`))
	}
	return string(kept), nil
}
