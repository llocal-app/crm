package engine

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// Match is a record someone finds, as other apps show it too: its page, and a line that says which it is.
type Match struct {
	ID      int64  `json:"id"`
	Object  string `json:"object"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Address string `json:"address"`
	Line    string `json:"line,omitempty"`
	Key     string `json:"key,omitempty"`
	Status  string `json:"status,omitempty"`
	Tone    string `json:"tone,omitempty"`
	Whose   string `json:"whose,omitempty"`
	Sample  bool   `json:"is_sample,omitempty"`
}

// Found is Find with each record introduced as it is to a linked app.
func (e *Engine) Found(ctx context.Context, v *Viewer, words, object string, names bool, limit int, lang string) ([]Match, error) {
	hits, err := e.Find(ctx, v, words, object, names, limit)
	if err != nil {
		return nil, err
	}
	hits = hits[:min(limit, len(hits))]
	c, of := e.Catalog(), map[string][]int64{}
	for _, h := range hits {
		of[h.Object] = append(of[h.Object], h.ID)
	}
	known := map[int64]There{}
	for object, ids := range of {
		all, err := e.introduced(ctx, v, object, ids, lang)
		if err != nil {
			return nil, err
		}
		for _, one := range all {
			known[one.ID] = one
		}
	}
	run, err := e.SampleIn(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Match, len(hits))
	for i, h := range hits {
		x := known[h.ID]
		out[i] = Match{ID: h.ID, Object: h.Object, Name: h.Name, Kind: c.ByName[h.Object].Label, Title: cmp.Or(x.Title, h.Title, h.Name), Address: cmp.Or(x.Address, fmt.Sprint("/o/", h.Object, "/", h.ID)), Key: x.Key, Status: x.Status, Tone: x.Tone, Whose: x.Whose}
		out[i].Sample = run != 0 && e.Exists(ctx, e.Reader(ctx), `SELECT 1 FROM external_ref WHERE record_id = ? AND import_run_id = ?`, h.ID, run) == nil
		line := []string{x.Key, x.Status, x.Whose}
		if h.Said != nil {
			line = append(line, h.Said.Excerpt)
		}
		out[i].Line = strings.Join(slices.DeleteFunc(line, func(s string) bool { return s == "" }), " · ")
	}
	return out, nil
}
