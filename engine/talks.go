package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Talk is what the app says of conversations and what is said in them beside its notes, which the
// engine keeps for every app: how else something is said, why a thread is on a record, and what
// the app keeps of an item in tables of its own.
type Talk struct {
	// Kinds are the kinds of item, in a timeline's order; Written those a person writes here, whose
	// words they may change; and Starts what a flow may start on, a kind that goes both ways as
	// kind_in and kind_out.
	Kinds, Written, Starts []string
	// Placed are the reasons of links someone made, all of whose records a reader must be able to
	// read, and Matched those worked out, any one of which is enough. Moved are the matched ones
	// an export carries too, and Through the one that says a thread came through another record.
	Placed, Matched, Moved []string
	Through                string
	// Above is the record that has what is said on this one as well, or 0.
	Above func(o *Object, row map[string]any) int64
	// Holders are the tables whose rows hold a thread of their own, by conversation_id: it stays
	// though nothing is left in it. Kept are those whose rows go with an item, by item_id, into
	// the bin and back.
	Holders, Kept []string
	// Present is the condition that a user was on an item, Author the name of whoever outside
	// wrote one, and Waiting the records a list's "waiting" scope reads: each once, with since.
	Present func(item string, user int64) string
	Author  func(item string) string
	Waiting func(user int64, now string) string
	// Dress adds to a timeline's items what the app keeps of them, by their ids.
	Dress func(ctx context.Context, v *Viewer, items map[int64]map[string]any) error
	// Binned keeps beside an item in the bin what the app must still find it by.
	Binned func(w *work, item int64) error
	// Joining says where an item a move brings belongs and how it reads, before it is written, and
	// Joined keeps what else came with it, once it is.
	Joining, Joined func(w *work, a *Brought) error
}

// Brought is an item a move brings: Values are its fields as they were mapped, and On the records
// it was on.
type Brought struct {
	Kind         string
	Direction    any
	At           string
	Public       bool
	Values       map[string]any
	On           []int64
	Conversation int64 // the thread it joins, or 0 for one of its own
	Item         int64
}

func (e *Engine) Talk(t Talk) { e.talk = t }

// notes are talk where the app adds nothing: colleagues' notes on records.
func notes() Talk {
	return Talk{Kinds: []string{"note"}, Written: []string{"note"}, Starts: []string{"note"}}
}

// startsOn is what a flow calls an item of a kind and direction: "" for what none starts on.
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

// placed are the reasons of links someone made, for a statement.
func (t *Talk) placed(more ...string) string {
	return inList(slices.Concat([]string{"put", "source"}, t.Placed, more))
}

// loose is the condition that a conversation is no row's own.
func (t *Talk) loose() string {
	cond := "1"
	for _, table := range t.Holders {
		cond += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM %s WHERE conversation_id = conversation.id)", Ident(table))
	}
	return cond
}

// inList is words the code holds, as SQL lists them.
func inList(words []string) string { return "'" + strings.Join(words, "', '") + "'" }
