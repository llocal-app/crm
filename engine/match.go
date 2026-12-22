package engine

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// Two systems into one: an account a second source brings (a Zendesk organization) that is one
// already here from the first (a Salesforce account) is shown before the trial, by an id one
// holds of the other, then by domain, then by name. Each is the same unless a person says
// Another: the same keeps the second's key on the record here, so its cases, people and
// changes land on that account and fill only what it lacks. People are one by their email.

// Match is an account there that seems to be one already here.
type Match struct {
	Object string `json:"source_object"`
	ID     string `json:"source_id"`
	Name   string `json:"name"`
	Record int64  `json:"record_id"`
	Here   string `json:"record_name"`
	From   string `json:"from"` // the system the one here came from
	Why    string `json:"why"`  // id, domain or name
	// Field is the field of the account here that holds this system's id, when that is why.
	Field string `json:"field,omitempty"`
	Same  *bool  `json:"is_same"`
}

var companyWords = regexp.MustCompile(`\b(inc|llc|ltd|limited|corp|corporation|co|company|gmbh|plc|sa|ag)\b`)

func companyName(s string) string {
	s = companyWords.ReplaceAllString(strings.ToLower(s), "")
	return base.Norm(s)
}

// domainOf is a web address or a domain as its bare host.
func domainOf(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// Matches are a run's accounts that seem to be ones another source made here. For an Admin.
func (e *Engine) Matches(ctx context.Context, v *base.Viewer, id int64) ([]Match, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []Match{}
	if r.State != "mapping" && r.State != "ready" {
		return out, nil
	}
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return nil, err
	}
	type here struct {
		id                int64
		name, from, field string
	}
	byID, byDomain, byName, came := map[string]here{}, map[string]here{}, map[string]here{}, map[int64]string{}
	err = base.Each(ctx, e.DB(), `SELECT r.id, coalesce(r.name, ''), coalesce(a.website, ''), x.ref FROM external_ref x JOIN record r ON r.id = x.record_id AND r.deleted_at IS NULL
		JOIN account a ON a.id = r.id WHERE x.ref NOT LIKE ? ESCAPE '\'`, []any{strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(r.Source) + ":%"}, func(rows *sql.Rows) error {
		var h here
		var site, ref string
		if err := rows.Scan(&h.id, &h.name, &site, &ref); err != nil {
			return err
		}
		system, _, _ := strings.Cut(ref, ":")
		h.from = e.VendorName(system)
		if h.from == "" {
			h.from = system
		}
		came[h.id] = h.from
		if i := strings.LastIndex(ref, ":"); i >= 0 {
			byID[ref[i+1:]] = h
		}
		if d := domainOf(site); d != "" {
			byDomain[d] = h
		}
		if n := companyName(h.name); n != "" {
			byName[n] = h
		}
		return nil
	})
	if err != nil || len(byID) == 0 {
		return out, err
	}
	// An account here that holds this system's id in a field of its own: Zendesk_Id__c.
	for _, f := range e.Catalog().ByName["account"].Fields {
		if !f.Custom || f.Column == "" || !strings.Contains(strings.ToLower(f.Name), r.Kind) {
			continue
		}
		err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT r.id, coalesce(r.name, ''), CAST(a.%s AS TEXT) FROM account a JOIN record r ON r.id = a.id AND r.deleted_at IS NULL WHERE a.%s IS NOT NULL`, base.Ident(f.Column), base.Ident(f.Column)),
			nil, func(rows *sql.Rows) error {
				var h here
				var held string
				err := rows.Scan(&h.id, &h.name, &held)
				if h.from, h.field = came[h.id], f.Label; strings.TrimSpace(held) != "" {
					byID[strings.TrimSpace(held)] = h
				}
				return err
			})
		if err != nil {
			return nil, err
		}
	}
	decided := map[string]bool{}
	err = base.Each(ctx, e.DB(), `SELECT source_object, source_ref, is_same FROM import_match WHERE import_run_id = ?`, []any{id}, func(rows *sql.Rows) error {
		var object, sid string
		var same bool
		err := rows.Scan(&object, &sid, &same)
		decided[object+":"+sid] = same
		return err
	})
	if err != nil {
		return nil, err
	}
	db, err := e.Staging(id, false)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, om := range plan.Mapping.Objects {
		if om.To != "account" {
			continue
		}
		so := base.SourceObject(&r.Manifest, om.Source)
		name := ""
		for _, fm := range om.Fields {
			if fm.To == "name" {
				name = fm.Source
			}
		}
		err := base.Each(ctx, db, `SELECT source_id, content FROM import_row WHERE source_object = ? AND content <> '' ORDER BY id`, []any{om.Source}, func(rows *sql.Rows) error {
			var sid, content string
			if err := rows.Scan(&sid, &content); err != nil {
				return err
			}
			var l bundle.Line
			if err := base.Unstage(content, &l); err != nil {
				return err
			}
			var ref int64
			if e.DB().QueryRowContext(ctx, `SELECT 1 FROM external_ref WHERE ref = ? AND content_hash NOT LIKE 'same:%'`, r.Source+":"+om.Source+":"+sid).Scan(&ref) == nil {
				return nil
			}
			m := Match{Object: om.Source, ID: sid, Name: base.TextOf(l.Fields[name])}
			var h here
			found := false
			if h, found = byID[sid]; found {
				m.Why = "id"
			}
			for _, f := range so.Fields {
				if found {
					break
				}
				if h, found = byID[base.TextOf(l.Fields[f.Name])]; found && base.TextOf(l.Fields[f.Name]) != "" {
					m.Why = "id"
				}
			}
			for _, f := range so.Fields {
				if found || !slices.Contains([]string{"domain_names", "domain", "website", "Website", "Domain"}, f.Name) {
					continue
				}
				for _, d := range strings.FieldsFunc(base.TextOf(l.Fields[f.Name]), func(r rune) bool { return r == ' ' || r == ';' || r == ',' }) {
					if h, found = byDomain[domainOf(d)]; found {
						m.Why = "domain"
						break
					}
				}
			}
			if !found && companyName(m.Name) != "" {
				if h, found = byName[companyName(m.Name)]; found {
					m.Why = "name"
				}
			}
			if !found {
				return nil
			}
			m.Record, m.Here, m.From = h.id, h.name, h.from
			if m.Why == "id" {
				m.Field = h.field
			}
			if same, ok := decided[om.Source+":"+sid]; ok {
				m.Same = &same
			}
			out = append(out, m)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// takeMatches keeps, of each match of a pull nobody has said of, that it is the same account:
// what the page shows as Same until someone says Another. So a move never makes again an
// account that is here.
func (e *Engine) takeMatches(ctx context.Context, v *base.Viewer, id int64) error {
	matches, err := e.Matches(ctx, v, id)
	for _, m := range matches {
		if err == nil && m.Same == nil {
			err = e.DecideMatch(ctx, v, id, m.Object, m.ID, m.Record, true)
		}
	}
	return err
}

// DecideMatch keeps a person's word on a match: the same account, so the run fills it, or not,
// so the run makes its own. For an Admin.
func (e *Engine) DecideMatch(ctx context.Context, v *base.Viewer, id int64, object, sourceID string, record int64, same bool) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return err
	}
	if r.State != "mapping" && r.State != "ready" {
		return base.Refuse(409, "This import can't be changed now: it is %s.", r.State)
	}
	var account int
	if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM account a JOIN record r ON r.id = a.id AND r.deleted_at IS NULL WHERE a.id = ?`, record).Scan(&account); err != nil {
		return err
	}
	if account == 0 || base.SourceObject(&r.Manifest, object) == nil {
		return base.Refuse(404, "There's no such account to match.")
	}
	key := fmt.Sprintf("%s:%s:%s", r.Source, object, sourceID)
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`INSERT INTO import_match (import_run_id, source_object, source_ref, record_id, is_same) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET record_id = excluded.record_id, is_same = excluded.is_same`, id, object, sourceID, record, same); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM external_ref WHERE ref = ? AND import_run_id IS NULL AND content_hash LIKE 'same:%'`, key); err != nil {
			return err
		}
		if !same {
			return nil
		}
		return w.Exec(`INSERT INTO external_ref (ref, record_id, content_hash, seen_at) VALUES (?, ?, 'same:', ?) ON CONFLICT DO NOTHING`, key, record, w.Now)
	})
}
