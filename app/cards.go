package app

import (
	"context"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// onCards says what a card of the CRM's records offers where another app shows one.
func (a *api) onCards() {
	a.OnCard("*", func(ctx context.Context, v *base.Viewer, card *base.Card) ([]base.CardAct, error) {
		moves, err := a.MoveAct(ctx, v, card)
		return append(moves, a.NoteAct(card, map[string]any{"kind": "note"})...), err
	})
	a.OnCard("case", func(ctx context.Context, v *base.Viewer, card *base.Card) ([]base.CardAct, error) {
		record, err := a.e.Get(ctx, v, "case", card.ID, []string{"owner_id", "stage_id.category"})
		if err != nil || !a.e.MayChange(ctx, v, "case", card.ID) {
			return nil, err
		}
		var acts []base.CardAct
		if record["owner_id"] == nil {
			acts = append(acts, one("take_record", i18n.T("cards.take", "Take it"), card, map[string]any{"object": "case", "id": card.ID}))
		}
		if category := base.Str(record["stage_id.category"]); category != "solved" && category != "closed" {
			acts = append(acts, one("solve_case", i18n.T("record.solve", "Solve"), card, map[string]any{"id": card.ID}))
		}
		return append(acts, one("add_note", i18n.T("cards.note", "Add a note"), card, map[string]any{"id": card.ID},
			base.CardAsk{Name: "body", Title: i18n.T("card.note", "Note").In(card.Lang), Kind: "words", Values: []string{}})), nil
	})
	a.OnCard("task", func(ctx context.Context, v *base.Viewer, card *base.Card) ([]base.CardAct, error) {
		record, err := a.e.Get(ctx, v, "task", card.ID, []string{"completed_at"})
		if err != nil || record["completed_at"] != nil || !a.e.MayChange(ctx, v, "task", card.ID) {
			return nil, err
		}
		return []base.CardAct{one("complete_task", i18n.T("record.complete", "Complete"), card, map[string]any{"id": card.ID})}, nil
	})
}

func one(tool string, title i18n.Msg, card *base.Card, args map[string]any, asks ...base.CardAsk) base.CardAct {
	return base.CardAct{Tool: tool, Title: title.In(card.Lang), Args: args, Asks: append([]base.CardAsk{}, asks...)}
}
