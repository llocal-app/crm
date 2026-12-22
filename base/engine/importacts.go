package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// What an import brings that would act by itself: flows, and whoever outside is written to.

type FlowComing struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Was  bool   `json:"was_on"`
	On   bool   `json:"is_on"`
}

type Outsider struct {
	Address string   `json:"address"`
	From    []string `json:"from"`
}

// KeepOn says which of the flows an import brings stay switched on, by their ids there. The rest land switched off.
func (e *Engine) KeepOn(ctx context.Context, v *Viewer, id int64, flows []int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	raw, _ := json.Marshal(append([]int64{}, flows...))
	_, err := e.db.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.keep_on', json(?)) WHERE id = ? AND state IN ('mapping', 'ready')`, string(raw), id)
	return err
}

func (e *Engine) acts(ctx context.Context, r *ImportRun, l *loader, ch *Check) error {
	if len(r.Manifest.Setup) == 0 || r.Kind == "sample" {
		return nil
	}
	_, b, done, err := e.source(r)
	if last := r.Summary.Check; TurnedDown(err) && last != nil {
		ch.Flows, ch.Outside = last.Flows, last.Outside
		return nil
	} else if err != nil {
		return err
	}
	defer done()
	called, outside := map[string]string{}, map[string][]string{}
	for _, part := range e.setupTables {
		err := b.SetupRows(part.Table, 1, func(_ int64, row map[string]any) error {
			id, name := WholeNum(row["id"]), Str(row["name"])
			called[fmt.Sprint(part.Table, ":", id)] = name
			if part.Table == "flow" {
				was := !slices.Contains([]string{"", "0", "false"}, TextOf(row["is_active"]))
				ch.Flows = append(ch.Flows, FlowComing{id, name, was, was && slices.Contains(r.Summary.KeepOn, id)})
			}
			if part.Outside == nil {
				return nil
			}
			from, comes, err := l.partOf(ctx, part, row, called)
			if from = cmp.Or(name, from); err != nil || !comes {
				return err
			}
			for _, address := range part.Outside(row) {
				if !slices.Contains(outside[address], from) {
					outside[address] = append(outside[address], from)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, address := range slices.Sorted(maps.Keys(outside)) {
		ch.Outside = append(ch.Outside, Outsider{address, outside[address]})
	}
	return nil
}

// partOf is the name of what a row belongs to, and whether that comes: a row of a record that is here already stays behind.
func (l *loader) partOf(ctx context.Context, part SetupTable, row map[string]any, called map[string]string) (string, bool, error) {
	if part.Of == "" {
		for _, col := range slices.Sorted(maps.Keys(row)) {
			ref, _ := row[col].(map[string]any)
			if name := called[fmt.Sprint(Str(ref["table"]), ":", TextOf(ref["row"]))]; name != "" {
				return name, true, nil
			}
		}
		return "", true, nil
	}
	ref, _ := row[part.Of].(map[string]any)
	object, id, _ := strings.Cut(Str(ref["record"]), ":")
	var name, state sql.NullString
	err := l.stage.QueryRowContext(ctx, `SELECT json_extract(nullif(content, ''), '$.fields.name'), state FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&name, &state)
	return name.String, state.String == "made", Ignore(err, sql.ErrNoRows)
}

// written are the addresses the steps of a flow write to, inside a branch or not.
func written(steps any) (out []string) {
	switch v := steps.(type) {
	case []any:
		for _, one := range v {
			out = append(out, written(one)...)
		}
	case map[string]any:
		if address, _ := v["address"].(string); strings.TrimSpace(address) != "" {
			out = append(out, strings.TrimSpace(address))
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			out = append(out, written(v[name])...)
		}
	}
	return out
}

func stepsWrite(row map[string]any) []string {
	var steps any
	json.Unmarshal([]byte(Str(row["steps"])), &steps)
	return written(steps)
}
