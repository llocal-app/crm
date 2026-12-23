package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

func (e *Engine) ownersJob(ctx context.Context, j *Job) error {
	until := time.Now().Add(importSlice)
	j.Next = e.Now().Add(time.Hour)
	var pairs [][2]int64
	err := Each(ctx, e.db, `SELECT so.id, u.id FROM source_owner so JOIN _user u ON lower(u.email) = lower(so.email) AND u.gone_at IS NULL
		WHERE so.user_id IS NULL AND so.team_id IS NULL AND so.email <> '' LIMIT 50`, nil, func(rows *sql.Rows) error {
		var p [2]int64
		err := rows.Scan(&p[0], &p[1])
		pairs = append(pairs, p)
		return err
	})
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if done, err := e.hand(ctx, p[0], p[1], until); err != nil || !done {
			j.Next = time.Time{}
			return err
		}
	}
	came, err := Table(ctx, e.db, cameSince)
	if err != nil {
		return err
	}
	for _, x := range came {
		if err := e.takesPlace(ctx, Str(x["tbl"]), Num(x["place"]), Num(x["came"])); err != nil {
			return err
		}
	}
	var left int
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM source_owner WHERE user_id IS NULL AND team_id IS NULL) OR (`+placesKept+`)`).Scan(&left); err != nil {
		return err
	}
	j.Done = left == 0
	return nil
}

func (e *Engine) hand(ctx context.Context, source, user int64, until time.Time) (bool, error) {
	c := e.Catalog()
	for time.Now().Before(until) {
		moved := 0
		err := e.Write(ctx, importer(), func(w *Work) error {
			type waits struct{ record, field int64 }
			var list []waits
			err := Each(w.Ctx, w.Tx, `SELECT record_id, field_id FROM pending_user WHERE source_owner_id = ? LIMIT 500`, []any{source}, func(rows *sql.Rows) error {
				var x waits
				err := rows.Scan(&x.record, &x.field)
				list = append(list, x)
				return err
			})
			if err != nil {
				return err
			}
			moved = len(list)
			for _, x := range list {
				if f := c.FieldByID[x.field]; f != nil && f.Column != "" {
					if err := w.Exec(fmt.Sprintf(`UPDATE %[1]s SET %[2]s = ? WHERE id = ? AND %[2]s IS NULL`, Ident(f.Object.Table), Ident(f.Column)), user, x.record); err != nil {
						return err
					}
					o, err := w.Kind(x.record)
					if err != nil {
						return err
					}
					if w.e.spanned(o, f) {
						if err := w.Exec(`UPDATE OR IGNORE field_span SET value = ? WHERE record_id = ? AND field_id = ? AND value = '' AND until_at IS NULL`, fmt.Sprint(user), x.record, f.ID); err != nil {
							return err
						}
					}
				}
				if err := w.Exec(`DELETE FROM pending_user WHERE record_id = ? AND field_id = ?`, x.record, x.field); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
		if moved == 0 {
			break
		}
	}
	if time.Now().After(until) {
		return false, nil
	}
	for table, by := range map[string]string{"item": "created_by", "file": "created_by", "field_history": "changed_by"} {
		if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ?, source_owner_id = NULL WHERE source_owner_id = ?`, table, by), user, source); err != nil {
			return false, err
		}
	}
	_, err := e.db.ExecContext(ctx, `UPDATE source_owner SET user_id = ?, matched_at = ? WHERE id = ?`, user, e.Stamp(), source)
	return true, err
}

// PeopleListed takes a list of people as a system hands it out where its own answers hide their emails: a CSV whose
// columns name an id, an email and a name. Each email goes to the person of that id.
func (e *Engine) PeopleListed(ctx context.Context, v *Viewer, id int64, list io.Reader) (*ImportPlan, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if !r.Held {
		return nil, Refusing(409, i18n.T("pull.not_held", "This pull isn’t waiting for anyone."))
	}
	emails, columns := map[string]string{}, map[string]int{}
	err = bundle.ReadCSV(list, func(n int64, cells []string) error {
		if len(columns) == 0 {
			for i, cell := range cells {
				if name := Norm(cell); name == "userid" || name == "accountid" || name == "email" || name == "emailaddress" {
					columns[map[bool]string{true: "id", false: "email"}[strings.HasSuffix(name, "id")]] = i
				}
			}
			if len(columns) < 2 {
				return Refusing(400, i18n.T("import.people_columns", "The list needs a column of user ids and one of emails."))
			}
		} else if max(columns["id"], columns["email"]) < len(cells) {
			emails[strings.TrimSpace(cells[columns["id"]])] = strings.TrimSpace(cells[columns["email"]])
		}
		return nil
	})
	var refusal *bundle.Refusal
	if errors.As(err, &refusal) {
		return nil, &Error{Status: 400, Text: refusal.Text}
	} else if err != nil {
		return nil, err
	}
	for i := range r.Manifest.Users {
		if u := &r.Manifest.Users[i]; !u.Team && emails[u.ID] != "" {
			u.Email = emails[u.ID]
		}
	}
	raw, _ := json.Marshal(r.Manifest)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ? WHERE id = ?`, string(raw), id); err != nil {
		return nil, err
	}
	return e.ImportMapping(ctx, v, id)
}

// HandWaiting says who somebody there is here. Before a move it is how it will be, 0 for nobody; after it, what waits is handed over.
func (e *Engine) HandWaiting(ctx context.Context, v *Viewer, id int64, source string, to int64) (*ImportPlan, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	m, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	if m == nil {
		m = &Mapping{Objects: []ObjectMap{}}
	}
	i := slices.IndexFunc(m.Users, func(u UserMap) bool { return u.Source == source })
	if i < 0 && slices.ContainsFunc(r.Manifest.Users, func(u bundle.User) bool { return u.ID == source && !u.Team && !u.System }) {
		i, m.Users = len(m.Users), append(m.Users, UserMap{Source: source})
	}
	if i < 0 {
		return nil, Refusing(404, i18n.T("import.no_person", "There's no such person in this import's mapping."))
	}
	var here int
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM _user WHERE id = ? AND gone_at IS NULL`, to).Scan(&here); err != nil {
		return nil, err
	}
	if here == 0 && (to != 0 || r.State == "done") {
		return nil, Refusing(400, i18n.T("import.person_gone", "That person isn't here."))
	}
	m.Users[i].To, m.Users[i].Chosen = to, true
	raw, _ := json.Marshal(m)
	if _, err := e.db.ExecContext(ctx, keepsMapping, r.Source, string(raw), e.Stamp(), NullID(v.ID)); err != nil {
		return nil, err
	}
	e.Changed(Event{Object: importRun, ID: id})
	if to == 0 {
		return e.ImportMapping(ctx, v, id)
	}
	var waiting int64
	if err := Ignore(e.db.QueryRowContext(ctx, `SELECT id FROM source_owner WHERE source = ? AND source_id = ? AND user_id IS NULL`, r.Source, source).Scan(&waiting), sql.ErrNoRows); err != nil {
		return nil, err
	}
	if waiting != 0 {
		if _, err := e.hand(ctx, waiting, to, time.Now().Add(time.Minute)); err != nil {
			return nil, err
		}
	}
	var place int64
	if err := Ignore(e.db.QueryRowContext(ctx, `SELECT id FROM _user WHERE llocal_id = ?`, placeOf+r.Source+":"+source).Scan(&place), sql.ErrNoRows); err != nil {
		return nil, err
	}
	if place != 0 {
		if err := e.takesPlace(ctx, "_user", place, to); err != nil {
			return nil, err
		}
	}
	if ch := r.Summary.Check; ch != nil {
		ch.Owners.Matched = 0
		for _, u := range r.Manifest.Users {
			if !u.Team && !u.System && slices.ContainsFunc(m.Users, func(k UserMap) bool { return k.Source == u.ID && k.To != 0 }) {
				ch.Owners.Matched++
			}
		}
		raw, _ := json.Marshal(r.Summary)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(raw), id); err != nil {
			return nil, err
		}
	}
	return e.ImportMapping(ctx, v, id)
}
