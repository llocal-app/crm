package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
)

// mailOf adds to each mail what a thread shows of it: who wrote it and to whom, whether it
// went, when one waiting goes, its files, whether its thread is its owner's alone, and whether
// it came through the viewer's own mailbox, which is what lets them make it private or save
// the whole of it. A meeting gets who came and for how long. Bcc is its writer's to see.
func (e *Engine) mailOf(ctx context.Context, v *base.Viewer, items map[int64]map[string]any) error {
	var ids []int64
	for id, one := range items {
		if one["kind"] == "email" || one["kind"] == "meeting" || one["kind"] == "chat" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// A message from Slack: its files, each a name and a link there.
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT id, attached FROM item WHERE kind = 'chat' AND id IN (%s)`, base.Ints(ids)), nil, func(rows *sql.Rows) error {
		var id int64
		var attached string
		err := rows.Scan(&id, &attached)
		items[id]["attached"] = json.RawMessage(attached)
		return err
	}); err != nil {
		return err
	}
	var me int64
	if v != nil {
		me = v.ID
	}
	mail := map[int64]map[string]any{}
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT i.id, coalesce(i.delivery, ''), i.has_attachments, c.private_user_id IS NOT NULL, coalesce(m.kind = 'personal' AND m.user_id = ?, 0), coalesce(g.kind, ''),
		coalesce(o.send_at, ''), coalesce(o.error, ''), coalesce(o.file_ids, '[]'), i.attached FROM item i JOIN conversation c ON c.id = i.conversation_id LEFT JOIN mailbox m ON m.id = i.mailbox_id
		LEFT JOIN connection n ON n.id = m.connection_id LEFT JOIN integration g ON g.id = n.integration_id LEFT JOIN outbox o ON o.item_id = i.id WHERE i.kind = 'email' AND i.id IN (%s)`, base.Ints(ids)),
		[]any{me}, func(rows *sql.Rows) error {
			var id int64
			var delivery, system, sendAt, problem, files, arrived string
			var has, private, mine bool
			if err := rows.Scan(&id, &delivery, &has, &private, &mine, &system, &sendAt, &problem, &files, &arrived); err != nil {
				return err
			}
			one := map[string]any{"delivery": delivery, "has_attachments": has, "is_private": private, "is_mine": mine, "system": system, "error": problem, "to": []any{}, "cc": []any{}, "bcc": []any{}, "files": []any{},
				"attached": json.RawMessage(arrived)}
			if delivery == "waiting" {
				one["send_at"] = sendAt
			}
			var attached []int64
			json.Unmarshal([]byte(files), &attached)
			if len(attached) > 0 {
				one["file_ids"] = attached
			}
			mail[id] = one
			items[id]["mail"] = one
			return nil
		}); err != nil {
		return err
	}
	var files []int64
	for _, one := range mail {
		if of, ok := one["file_ids"].([]int64); ok {
			files = append(files, of...)
		}
	}
	if len(files) > 0 {
		named := map[int64]map[string]any{}
		if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT id, name, size FROM file WHERE id IN (%s)`, base.Ints(files)), nil, func(rows *sql.Rows) error {
			var id, size int64
			var name string
			err := rows.Scan(&id, &name, &size)
			named[id] = map[string]any{"id": id, "name": name, "size": size}
			return err
		}); err != nil {
			return err
		}
		for _, one := range mail {
			of, _ := one["file_ids"].([]int64)
			list := []any{}
			for _, id := range of {
				if f := named[id]; f != nil {
					list = append(list, f)
				}
			}
			one["files"] = list
			delete(one, "file_ids")
		}
	}
	// A lead or contact is named as their record names them, where the viewer may read it, and otherwise by the name
	// their mail came with. Whether they may is asked once a person, not once a message.
	c := e.Catalog()
	may := e.Select(c, v, c.ByName["record"], false).Test(c.ByName["person"], "pr", false)
	if may == "" {
		may = "1"
	}
	known, lead := map[int64]string{}, map[int64]bool{}
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT pr.id, coalesce(pr.name, ''), pr.object_id = (SELECT id FROM _object WHERE name = 'lead') FROM record pr
		WHERE pr.id IN (SELECT ep.person_id FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id IN (%s) AND ep.user_id IS NULL)
		AND pr.deleted_at IS NULL AND (%s) IS 1`, base.Ints(ids), may), e.Params(c, v), func(rows *sql.Rows) error {
		var id int64
		var name string
		var isLead bool
		err := rows.Scan(&id, &name, &isLead)
		known[id], lead[id] = name, isLead
		return err
	}); err != nil {
		return err
	}
	guessed := map[int64][]map[string]any{}
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT p.item_id, p.role, ep.address, coalesce(u.name, ''), coalesce(ep.name, ''), ep.person_id, ep.user_id, p.seconds, i.created_by, p.endpoint_id, coalesce(p.guess_person_id, 0)
		FROM participant p JOIN item i ON i.id = p.item_id JOIN endpoint ep ON ep.id = p.endpoint_id LEFT JOIN _user u ON u.id = ep.user_id WHERE p.item_id IN (%s) ORDER BY p.item_id, p.endpoint_id`, base.Ints(ids)), nil, func(rows *sql.Rows) error {
		var id, endpoint, guess int64
		var role, address, name, given string
		var person, user, seconds, by sql.NullInt64
		if err := rows.Scan(&id, &role, &address, &name, &given, &person, &user, &seconds, &by, &endpoint, &guess); err != nil {
			return err
		}
		if name == "" {
			name = cmp.Or(known[person.Int64], given)
		}
		who := map[string]any{"address": address, "name": name}
		// Anyone may have an address there: Not sales offers no rule for its domain.
		if _, d, _ := strings.Cut(address, "@"); slices.Contains(base.FreeMailDomains, d) {
			who["free"] = true
		}
		if user.Valid {
			who["user_id"] = user.Int64
		}
		// A contact the viewer may read is named as the record it is, so a deal can offer the people its mail is with.
		if _, reads := known[person.Int64]; reads && !lead[person.Int64] {
			who["contact_id"] = person.Int64
		}
		switch one := mail[id]; {
		case role == "attendee":
			if seconds.Valid {
				who["seconds"] = seconds.Int64
			}
			// A guest known only by name, guessed to be a contact: the guess is said, with a question mark, to whoever may read that contact.
			if who["endpoint_id"] = endpoint; guess != 0 {
				guessed[guess] = append(guessed[guess], who)
			}
			came, _ := items[id]["attended"].([]any)
			items[id]["attended"] = append(came, who)
		case items[id]["kind"] == "chat" && role == "from":
			items[id]["from"] = who
		case one == nil || role == "bcc" && (!by.Valid || by.Int64 != me):
		case role == "from":
			one["from"] = who
		default:
			one[role] = append(one[role].([]any), who)
		}
		return nil
	}); err != nil || len(guessed) == 0 {
		return err
	}
	ofGuess := []int64{}
	for id := range guessed {
		ofGuess = append(ofGuess, id)
	}
	return base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT pr.id, coalesce(pr.name, '') FROM record pr WHERE pr.id IN (%s) AND pr.deleted_at IS NULL AND (%s) IS 1`, base.Ints(ofGuess), may), e.Params(c, v), func(rows *sql.Rows) error {
		var id int64
		var name string
		err := rows.Scan(&id, &name)
		for _, who := range guessed[id] {
			who["guess"] = map[string]any{"id": id, "name": name}
		}
		return err
	})
}
