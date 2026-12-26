package engine

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type ToolThere struct {
	Name  string     `json:"name"`
	Title string     `json:"title"`
	About string     `json:"about,omitempty"`
	Args  []ArgThere `json:"args,omitempty"`
}

type ArgThere struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	About  string `json:"about,omitempty"`
	Needed bool   `json:"is_needed,omitempty"`
}

func (e *Engine) ToolsThere(ctx context.Context, v *Viewer, app, tool string) ([]ToolThere, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if err := e.LinkedTo(app); err != nil {
		return nil, err
	}
	said, err := e.Siblings.AsThem(ctx, v, app, "list_link_tools", map[string]any{"tool": tool})
	if err != nil {
		return nil, err
	}
	var all []ToolThere
	return all, json.Unmarshal([]byte(said), &all)
}

func (e *Engine) FindThere(ctx context.Context, v *Viewer, app, words string, kinds ...string) ([]LinkedRecord, error) {
	s := e.sibling(app)
	if s == nil {
		return nil, notLinked()
	}
	out := []LinkedRecord{}
	if words = strings.TrimSpace(words); words == "" {
		return out, nil
	}
	ask := map[string]any{"q": Cut(words, 200), "limit": 20}
	if len(kinds) == 1 {
		ask["object"], ask["limit"] = kinds[0], 8
	}
	said, err := e.Siblings.AsThem(ctx, v, app, "search", ask)
	if err != nil {
		return nil, err
	}
	var found []struct {
		LinkedRecord
		Object string `json:"object"`
	}
	if err := json.Unmarshal([]byte(said), &found); err != nil {
		return nil, err
	}
	for _, one := range found {
		if one.ID != 0 && slices.Contains(kinds, one.Object) {
			out = append(out, s.has(one.LinkedRecord, one.Object))
		}
	}
	return out, nil
}

func (e *Engine) siblingAt(address string) (*Sibling, error) {
	for _, s := range e.LinkedApps() {
		if s.holds(address) {
			return &s, nil
		}
	}
	return nil, notLinked()
}

func (s *Sibling) holds(address string) bool {
	return strings.HasPrefix(address, strings.TrimSuffix(s.Address, "/")+"/")
}

// CardsThere are what a linked app shows v of some of its addresses, or of its records' keys: nil for one with nothing of theirs.
func (e *Engine) CardsThere(ctx context.Context, v *Viewer, app string, what []string) ([]*Card, error) {
	to := e.sibling(app)
	if to == nil {
		return nil, notLinked()
	}
	cards := make([]*Card, 0, len(what))
	for some := range slices.Chunk(what, cardsMost) {
		said, err := e.Siblings.AsThem(ctx, v, app, "cards", map[string]any{"addresses": some})
		if err != nil {
			return nil, err
		}
		var all []*Card
		if err := json.Unmarshal([]byte(said), &all); err != nil {
			return nil, err
		}
		for i := range some {
			if i >= len(all) || all[i] != nil && !to.holds(all[i].Address) {
				cards = append(cards, nil)
			} else {
				cards = append(cards, all[i])
			}
		}
	}
	return cards, nil
}

// ActThere does, as v, what a card of a linked app's offers. The app is asked for the card again first: nothing is called that it
// doesn't offer them now, and no more is given than it asks for.
func (e *Engine) ActThere(ctx context.Context, v *Viewer, address string, act CardAct, given map[string]any) (says string, err error) {
	to, err := e.siblingAt(address)
	if err != nil {
		return "", err
	}
	cards, err := e.CardsThere(ctx, v, to.Slug, []string{address})
	if err != nil {
		return "", err
	}
	args, _ := json.Marshal(act.Args)
	at := -1
	if cards[0] != nil {
		at = slices.IndexFunc(cards[0].Acts, func(a CardAct) bool {
			same, _ := json.Marshal(a.Args)
			return a.Tool == act.Tool && string(same) == string(args)
		})
	}
	if at < 0 {
		return "", Refusing(http.StatusConflict, i18n.T("cards.act_gone", "That can’t be done to it any more."))
	}
	offered := cards[0].Acts[at]
	all := maps.Clone(offered.Args)
	for _, ask := range offered.Asks {
		if value, some := given[ask.Name]; some {
			all[ask.Name] = value
		}
	}
	said, err := e.Siblings.AsThem(ctx, v, to.Slug, offered.Tool, all)
	if err != nil {
		return "", err
	}
	// A move that wants something first is answered, and not refused.
	var done struct {
		Moved *bool
		Held  string
		Needs []struct{ Text string }
	}
	if json.Unmarshal([]byte(said), &done) != nil || done.Moved == nil || *done.Moved {
		return "", nil
	} else if done.Held != "" {
		return done.Held, nil
	}
	needs := make([]string, len(done.Needs))
	for i, n := range done.Needs {
		needs[i] = n.Text
	}
	return "", &Error{Status: http.StatusConflict, Text: strings.Join(needs, " ")}
}

// SayThere writes in a conversation a linked app keeps, as v.
func (e *Engine) SayThere(ctx context.Context, v *Viewer, address, words string) error {
	to, err := e.siblingAt(address)
	if err != nil {
		return err
	}
	_, err = e.Siblings.AsThem(ctx, v, to.Slug, "post_message", map[string]any{"address": address, "body": words})
	return err
}

// NoticeReadThere marks one of v's notices in a linked app read, by the id it was given with, or with 0 every one.
func (e *Engine) NoticeReadThere(ctx context.Context, v *Viewer, app string, id any) error {
	if err := e.LinkedTo(app); err != nil {
		return err
	}
	_, err := e.Siblings.AsThem(ctx, v, app, "mark_read", map[string]any{"id": id})
	return err
}

// WatchThere has a linked app tell this one when a record of its changes, or no more. It is told of under the address answered.
func (e *Engine) WatchThere(ctx context.Context, v *Viewer, address string, on bool) (is Watched, err error) {
	to, err := e.siblingAt(address)
	if err != nil {
		return is, err
	}
	args, said := map[string]any{"address": address, "on": on}, ""
	if v.Present() {
		said, err = e.Siblings.AsThem(ctx, v, to.Slug, "watch", args)
	} else {
		said, err = e.Siblings.AsUs(ctx, to.Slug, "watch", args)
	}
	if err != nil {
		return is, err
	}
	return is, json.Unmarshal([]byte(said), &is)
}

// PeopleThere are those who belong to a linked app's record, and of those asked about whoever may read it.
func (e *Engine) PeopleThere(ctx context.Context, v *Viewer, address string, asked []string) (*PeopleOn, error) {
	to, err := e.siblingAt(address)
	if err != nil {
		return nil, err
	}
	said, err := e.Siblings.AsThem(ctx, v, to.Slug, "people_on", map[string]any{"address": address, "ids": asked})
	if err != nil {
		return nil, err
	}
	out := &PeopleOn{}
	return out, json.Unmarshal([]byte(said), out)
}
