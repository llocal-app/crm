package app

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// Offering is what somebody may do now with a record, from its card in another app: each a tool of this one's, the likeliest first.
type Offering func(ctx context.Context, v *engine.Viewer, card *engine.Card) ([]engine.CardAct, error)

const actsMost = 3

// OnCard says what the cards of an object's records offer, or with "*" those of every object that has none of its own.
func (a *App) OnCard(object string, offers Offering) { a.onCards[object] = offers }

const (
	moveAt = "POST /api/records/{object}/{id}/move"
	noteAt = "POST /api/records/{object}/{id}/activities"
)

// MoveAct is moving a record to another stage of its pipeline, where whoever looks may.
func (a *App) MoveAct(ctx context.Context, v *engine.Viewer, card *engine.Card) ([]engine.CardAct, error) {
	t, is := a.toolOf[moveAt]
	f := StageField(a.E.Catalog().ByName[card.Object])
	if !is || f == nil || !a.doable(v, f) || !a.E.MayChange(ctx, v, card.Object, card.ID) {
		return nil, nil
	}
	record, err := a.E.Get(ctx, v, card.Object, card.ID, []string{f.Name})
	if err != nil {
		return nil, err
	}
	now, pipeline := StageOf(a.E.Catalog(), record[f.Name])
	if pipeline == nil {
		return nil, nil
	}
	stages := []string{}
	for _, st := range pipeline.Stages {
		if st.Active && st != now {
			stages = append(stages, st.Name)
		}
	}
	return []engine.CardAct{{Tool: t.Name, Title: i18n.T("cards.move", "Move").In(card.Lang), Args: map[string]any{"object": card.Object, "id": card.ID},
		Asks: []engine.CardAsk{{Name: "stage", Title: f.Label, Kind: "choice", Values: stages}}}}, nil
}

// NoteAct is writing on a record, by the tool an app has for it and what that takes beside the words.
func (a *App) NoteAct(card *engine.Card, with map[string]any) []engine.CardAct {
	t, is := a.toolOf[noteAt]
	if !is {
		return nil
	}
	args := map[string]any{"object": card.Object, "id": card.ID}
	for name, value := range with {
		args[name] = value
	}
	return []engine.CardAct{{Tool: t.Name, Title: i18n.T("cards.note", "Add a note").In(card.Lang), Args: args, Asks: []engine.CardAsk{{Name: "body", Title: i18n.T("card.note", "Note").In(card.Lang), Kind: "words", Values: []string{}}}}}
}

func (a *App) actsOn(ctx context.Context, v *engine.Viewer, card *engine.Card) ([]engine.CardAct, error) {
	offers := a.onCards[card.Object]
	if offers == nil {
		offers = a.onCards["*"]
	}
	if offers != nil {
		return offers(ctx, v, card)
	}
	moves, err := a.MoveAct(ctx, v, card)
	return append(moves, a.NoteAct(card, nil)...), err
}

func (a *App) cardRoutes(on shared) {
	on.Get("/api/cards", a.As(a.cards))
	on.Get("/api/cards/people", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if _, err := via(r); err != nil {
			return nil, err
		}
		return a.E.PeopleOn(r.Context(), v, r.URL.Query().Get("address"), r.URL.Query()["ids"])
	}))
	on.Post("/api/cards/watch", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Address string `json:"address"`
			On      bool   `json:"on"`
		}
		app, err := via(r)
		if m := kit.CurrentMachine(r); m != nil {
			app, err = m.App, nil
		}
		if err == nil {
			err = Sent(r, &in)
		}
		if err != nil {
			return nil, err
		}
		return a.E.Watch(r.Context(), v, app, in.Address, in.On)
	}))
	on.Post("/api/cards/heard", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			News []engine.CardNews `json:"news"`
		}
		m := kit.CurrentMachine(r)
		if m == nil {
			return nil, forLinked()
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.HearCards(r.Context(), v, m.App, in.News)
	}))
	on.Post("/api/linked/act", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Address string         `json:"address"`
			Act     engine.CardAct `json:"act"`
			Given   map[string]any `json:"given"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(&in); err != nil {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("send.json", "Send JSON, up to 1 MB."))
		}
		says, err := a.E.ActThere(r.Context(), v, in.Address, in.Act, in.Given)
		return map[string]string{"says": says}, err
	}))
	on.Get("/api/linked/{object}/{id}/address", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		address, err := a.E.KnownAs(r.Context(), v, r.PathValue("object"), ID(r))
		return map[string]string{"address": address}, err
	}))
	on.Post("/api/linked/say", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Address string `json:"address"`
			Body    string `json:"body"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.SayThere(r.Context(), v, in.Address, in.Body)
	}))
	on.Post("/api/linked/read", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			App string `json:"app"`
			ID  any    `json:"id"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.NoticeReadThere(r.Context(), v, in.App, in.ID)
	}))
	on.Tool("GET /api/cards", kit.Tool{Name: "cards", Title: "What links to pages show",
		Description: "For addresses of pages here, or the keys of records that have one, what a link to each shows the person, in the same order: its kind, key, title, status with its tone (todo, progress, done, out or dropped), whose it is, " +
			"a few facts, and acts, the tools they may use on it now. null where there is no such page, or it isn't theirs to see.",
		Input: Args("addresses? strings: the addresses or keys, 20 at most")})
	on.Tool("GET /api/cards/people", kit.Tool{Name: "people_on", Title: "Who is on a record",
		Description: "For a linked app, never an agent: who belongs to the record at an address and why (owner, team or follows), and which of the people asked about, by their llocal ids, may read it.",
		Input:       Args("address string", "ids? strings")})
	on.Tool("POST /api/cards/watch", kit.Tool{Name: "watch", Title: "Hear when a record changes",
		Description: "For a linked app, never an agent: has it told when the record at an address changes, or with on false no more. Answers the address it is told under.",
		Input:       Args("address string", "on boolean")})
	on.Tool("POST /api/cards/heard", kit.Tool{Name: "hear", Title: "Hear that records changed",
		Description: "For a linked app, never an agent: what happened to its records that are shown here.",
		Input:       Args(`news objects: each {"address", "did", "line", "by"}`)})
}

func (a *App) cards(v *engine.Viewer, r *http.Request) (any, error) {
	cards, err := a.E.CardsAt(r.Context(), v, r.URL.Query()["addresses"], a.Lang(r, v))
	if err != nil {
		return nil, err
	}
	for _, card := range cards {
		if card == nil || card.Object == "" || !v.Present() {
			continue
		}
		acts, err := a.actsOn(r.Context(), v, card)
		if err != nil {
			return nil, err
		}
		card.Acts = append(card.Acts, acts[:min(len(acts), actsMost)]...)
	}
	// A tool's answer over 32 KB is refused whole: what is too long goes without the acts of its last cards, then without their facts.
	for _, less := range []func(*engine.Card){func(c *engine.Card) { c.Acts = []engine.CardAct{} }, func(c *engine.Card) { c.Facts = [][2]string{} }} {
		for i := len(cards) - 1; i >= 0; i-- {
			if raw, _ := json.Marshal(cards); len(raw) <= takes {
				return cards, nil
			}
			if cards[i] != nil {
				less(cards[i])
			}
		}
	}
	return cards, nil
}
