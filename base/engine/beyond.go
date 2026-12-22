package engine

import (
	"context"
	"encoding/json"
	"strings"
)

// ToolThere is one of a linked app's tools, as this app's flows may use it.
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

// ToolsThere are what a linked app lets this one's flows do there, or one of them with what it takes.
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

// FindThere is what a person finds in a linked app by some words, of the records it calls kind.
func (e *Engine) FindThere(ctx context.Context, v *Viewer, app, kind, words string) ([]There, error) {
	s := e.sibling(app)
	if s == nil {
		return nil, notLinked()
	}
	out := []There{}
	if words = strings.TrimSpace(words); words == "" {
		return out, nil
	}
	said, err := e.Siblings.AsThem(ctx, v, app, "search", map[string]any{"q": Cut(words, 200), "object": kind, "limit": 8})
	if err != nil {
		return nil, err
	}
	var found []struct {
		There
		Object string `json:"object"`
	}
	if err := json.Unmarshal([]byte(said), &found); err != nil {
		return nil, err
	}
	for _, one := range found {
		if one.ID != 0 && one.Object == kind {
			out = append(out, s.has(one.There, kind))
		}
	}
	return out, nil
}
