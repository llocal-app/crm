package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type Talk struct {
	Kinds, Written, Starts []string
	Placed, Matched, Moved []string
	Through                string
	Above                  func(o *Object, row map[string]any) int64
	Holders, Kept          []string
	Present                func(item string, user int64) string
	Author                 func(item string) string
	Waiting                func(user int64, now string) string
	Dress                  func(ctx context.Context, v *Viewer, items map[int64]map[string]any) error
	Binned                 func(w *Work, item int64) error
	Joining, Joined        func(w *Work, a *Brought) error
}

type Brought struct {
	Kind         string
	Direction    any
	At           string
	Public       bool
	Values       map[string]any
	On           []int64
	Conversation int64
	Item         int64
}

func (e *Engine) Talk(t Talk) { e.talk = t }

func notes() Talk {
	return Talk{Kinds: []string{"note"}, Written: []string{"note"}, Starts: []string{"note"}}
}

func (t *Talk) startsOn(kind, direction string) string {
	way := kind + "_out"
	if direction == "in" {
		way = kind + "_in"
	}
	for _, name := range []string{kind, way} {
		if slices.Contains(t.Starts, name) {
			return name
		}
	}
	return ""
}

func (t *Talk) placed(more ...string) string {
	return inList(slices.Concat([]string{"put", "source"}, t.Placed, more))
}

func (t *Talk) loose() string {
	cond := "1"
	for _, table := range t.Holders {
		cond += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM %s WHERE conversation_id = conversation.id)", Ident(table))
	}
	return cond
}

func inList(words []string) string { return "'" + strings.Join(words, "', '") + "'" }
