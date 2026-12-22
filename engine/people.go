package engine

import (
	"context"
	"database/sql"
	"strings"
)

// people are the CRM's leads and contacts, one table of persons: a lead becomes a contact, the
// same human may be one of each, and one address is one person.
func (e *Engine) people() {
	alike := Alike{Kin: "contact", In: "contact_id", Home: atWork, Merging: (*work).addresses, Unmerged: rejoined}
	e.Alike("lead", alike)
	alike.Kin, alike.In = "lead", ""
	e.Alike("contact", alike)
	e.Trait("lead", Trait{Over: "converted_at", Became: "contact"})
	landing := Landing{Early: 1, Twin: personHere, Same: "Same email as %s: one person here.",
		Again:  ", with one email: one person here, who kept their own values, took what they lacked from this row, and both notes.",
		Became: "Converted there: one person with %s.",
		Beside: func(w *work, contact, lead int64) error {
			return w.exec(`UPDATE person SET contact_id = ? WHERE id = ? AND contact_id IS NULL`, contact, lead)
		}}
	e.Landing("contact", landing)
	landing.Early, landing.Beside = 2, func(w *work, lead, contact int64) error {
		return w.exec(`UPDATE person SET contact_id = ? WHERE id = ?`, contact, lead)
	}
	e.Landing("lead", landing)
	e.Beginning(e.takeMatches)
	// Someone who has written back by mail, and someone with a meeting held: ended, and not in the bin.
	e.Earning("replied", `EXISTS (SELECT 1 FROM endpoint ep JOIN participant p ON p.endpoint_id = ep.id AND p.role = 'from' JOIN item i ON i.id = p.item_id
		WHERE ep.person_id = r.id AND i.kind = 'email' AND i.direction = 'in')`)
	e.Earning("met", `EXISTS (SELECT 1 FROM event x JOIN record xr ON xr.id = x.id WHERE x.who_id = r.id AND xr.deleted_at IS NULL
		AND x.end_at <= :now AND (x.type = 'Meeting' OR x.booking_page_id IS NOT NULL))`)
}

// personHere is the person a row is: by email, or a sheet's row without one by name and company.
func personHere(w *work, o *Object, values map[string]any, sheet bool) (id, kind int64, name string, err error) {
	email, _ := values["email"].(string)
	if email = strings.ToLower(strings.TrimSpace(email)); email == "" && !sheet {
		return 0, 0, "", sql.ErrNoRows
	}
	err = sql.ErrNoRows
	if email != "" {
		err = w.tx.QueryRowContext(w.ctx, `SELECT p.id, (SELECT object_id FROM record WHERE id = p.id) AS k, (SELECT name FROM record WHERE id = p.id) FROM person p
		WHERE p.email = ? AND (SELECT deleted_at FROM record WHERE id = p.id) IS NULL ORDER BY k = ? DESC, k = ? DESC, p.id LIMIT 1`, email, o.ID, w.c.objects["contact"].ID).Scan(&id, &kind, &name)
	}
	if err == sql.ErrNoRows && sheet {
		// A sheet's row with no email, or one the person here lacks, is them by their name and company.
		first, _ := values["first_name"].(string)
		last, _ := values["last_name"].(string)
		company, _ := values["company"].(string)
		account, _ := values["account_id"].(int64)
		if strings.TrimSpace(last) == "" || strings.TrimSpace(company) == "" && account == 0 {
			return 0, 0, "", sql.ErrNoRows
		}
		err = w.tx.QueryRowContext(w.ctx, `SELECT p.id, r.object_id AS k, r.name FROM record r JOIN person p ON p.id = r.id
			WHERE r.object_id IN (?, ?) AND r.name = ? AND r.deleted_at IS NULL
			AND (p.account_id = ? OR ? <> '' AND lower(coalesce(p.company, (SELECT name FROM record WHERE id = p.account_id), '')) = lower(?))
			AND coalesce(p.email, '') IN ('', ?) ORDER BY k = ? DESC, p.id LIMIT 1`, w.c.objects["lead"].ID, w.c.objects["contact"].ID, strings.TrimSpace(strings.TrimSpace(first)+" "+strings.TrimSpace(last)),
			account, strings.TrimSpace(company), strings.TrimSpace(company), email, o.ID).Scan(&id, &kind, &name)
	}
	if err == nil && w.c.byID[kind].Name == "lead" && o.Name == "lead" {
		// An open lead only: one converted already is history.
		var converted sql.NullString
		w.tx.QueryRowContext(w.ctx, `SELECT converted_at FROM person WHERE id = ?`, id).Scan(&converted)
		if converted.Valid {
			return 0, 0, "", sql.ErrNoRows
		}
	}
	return id, kind, name, err
}

// atWork says a domain is an account's of either person's, or one its people write from.
func atWork(ctx context.Context, q queryer, domain string, keep, lose map[string]any) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM account_domain WHERE domain = ?1 AND account_id IN (?2, ?3)
		UNION ALL SELECT 1 FROM person p JOIN record r ON r.id = p.id WHERE p.account_id IN (?2, ?3) AND p.email LIKE '%@' || ?1 AND r.deleted_at IS NULL LIMIT 1`,
		domain, keep["account_id"], lose["account_id"]).Scan(&one)
	return err == nil, ignore(err, sql.ErrNoRows)
}

// addresses makes each address and number a person holds an endpoint of theirs, so the
// person a merge leaves keeps both where the two held different ones.
func (w *work) addresses(id int64, row map[string]any) error {
	for _, col := range []string{"email", "phone", "mobile"} {
		kind, address := "phone", dialable(str(row[col]))
		if col == "email" {
			kind, address = "email", strings.ToLower(str(row[col]))
		}
		if strings.Trim(address, "+") == "" {
			continue
		}
		if err := w.exec(`INSERT INTO endpoint (kind, address, name, person_id, created_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (kind, address) DO UPDATE SET person_id = CASE WHEN endpoint.user_id IS NULL THEN coalesce(endpoint.person_id, excluded.person_id) END`,
			kind, address, str(row["_name"]), id, w.now); err != nil {
			return err
		}
	}
	return nil
}

// rejoined puts back with a person the threads matched since to the one they were merged into, by
// an address that is theirs again.
func rejoined(w *work, keep, lose int64, at string) (int64, error) {
	// A thread matched to the survivor since by an address that is the other's again goes with it.
	res, err := w.tx.ExecContext(w.ctx, `UPDATE OR IGNORE conversation_link SET record_id = :lose WHERE record_id = :keep AND reason = 'participant' AND created_at >= :at
		AND conversation_id IN (SELECT i.conversation_id FROM endpoint x JOIN participant p ON p.endpoint_id = x.id JOIN item i ON i.id = p.item_id WHERE x.person_id = :lose)
		AND conversation_id NOT IN (SELECT i.conversation_id FROM endpoint x JOIN participant p ON p.endpoint_id = x.id JOIN item i ON i.id = p.item_id WHERE x.person_id = :keep)`,
		sql.Named("lose", lose), sql.Named("keep", keep), sql.Named("at", at))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// PersonMatch is a match as the form shows it, with the account of the record it found.
type PersonMatch struct {
	SameMatch
	Account string `json:"account,omitempty"`
}

// PeopleFound is what a check finds, and for a contact the account its address's domain is.
type PeopleFound struct {
	Matches []PersonMatch  `json:"matches"`
	Blocked bool           `json:"blocked"`
	Account map[string]any `json:"account,omitempty"`
}

// SameCheck is the check made as a person types: what SameAs finds, with accounts.
func (e *Engine) SameCheck(ctx context.Context, v *Viewer, object string, input map[string]any, except int64) (*PeopleFound, error) {
	same, err := e.SameAs(ctx, v, object, input, except)
	if err != nil {
		return nil, err
	}
	c, values := e.Catalog(), same.Values
	found := &PeopleFound{Matches: []PersonMatch{}, Blocked: same.Blocked}
	for _, m := range same.Matches {
		match := PersonMatch{SameMatch: m}
		if f := c.objects[m.Object].byName["account_id"]; f != nil && e.Access.Field(v, f) != "hidden" {
			got, err := e.get(ctx, v, m.Object, m.ID, []string{"account_id"})
			if err != nil {
				return nil, err
			}
			match.Account = str(got["account_id.name"])
		}
		found.Matches = append(found.Matches, match)
	}
	if domain := normalDomain(str(values["email"])); object == "contact" && values["account_id"] == nil && domain != "" {
		// The account whose domain the address is at: as mail matches it (an account's domains
		// are its website's, so only for a viewer who may see that), or by the account rules
		// that compare a domain.
		var account int64
		if e.Access.Field(v, c.objects["account"].byName["website"]) != "hidden" {
			err := e.db.QueryRowContext(ctx, `SELECT account_id FROM account_domain WHERE domain = ?`, domain).Scan(&account)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
		}
		for _, r := range e.rulesOf(c, "account") {
			if account != 0 || len(r.Parts) != 1 || r.Parts[0].How != "domain" || e.hides(v, r) {
				continue
			}
			at := map[string]any{}
			for _, f := range r.fields[0] {
				at[f.Name] = domain
			}
			for _, k := range r.keys(at, "", own(ctx, e.db)) {
				if ids, err := alike(ctx, e.db, r, 0, k, 1); err != nil {
					return nil, err
				} else if len(ids) > 0 {
					account = ids[0]
				}
			}
		}
		if got, err := e.get(ctx, v, "account", account, []string{"name"}); err == nil && account != 0 {
			found.Account = map[string]any{"id": account, "name": got["name"]}
		}
	}
	return found, nil
}
