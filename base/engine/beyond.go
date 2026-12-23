package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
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
