package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// An account's page, its domains, and a campaign's page and members.

// account is what an account's page reads, in one call: the account, its domains (where its
// website is the viewer's to see: they are its website's), the accounts under it, its people (its own and those related to it in a role), its open
// opportunities with their count and total, its closed ones, and its open cases with their count. Each list
// and figure is the viewer's own read: what they may not read is neither listed nor counted.
func (a *api) account(v *base.Viewer, r *http.Request) (any, error) {
	ctx, account := r.Context(), app.ID(r)
	got, err := a.e.Get(ctx, v, "account", account, nil)
	if err != nil {
		return nil, err
	}
	c := a.e.Catalog()
	is := func(field string, value any) base.Filter { return base.Filter{Field: field, Op: "=", Value: value} }
	out := map[string]any{"account": got, "hidden": []string{}}
	lists := []struct {
		key, object string
		fields      []string
		filters     []base.Filter
	}{
		{"children", "account", []string{"name", "industry", "owner_id"}, []base.Filter{is("parent_id", account)}},
		{"people", "contact", []string{"name", "title", "email", "phone", "mobile"}, []base.Filter{is("account_id", account)}},
		{"related_people", "account_person", []string{"person_id", "roles", "is_active"}, []base.Filter{is("account_id", account)}},
		{"opportunities", "opportunity", []string{"name", "stage_id", "amount", "close_date", "probability", "owner_id"}, []base.Filter{is("account_id", account), is("is_closed", false)}},
		{"closed", "opportunity", []string{"name", "stage_id", "amount", "close_date", "is_won", "owner_id"}, []base.Filter{is("account_id", account), is("is_closed", true)}},
		{"cases", "case", []string{"number", "subject", "stage_id", "priority", "owner_id"}, []base.Filter{is("account_id", account), is("is_closed", false)}},
	}
	for _, l := range lists {
		o, err := c.Object(l.object)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(a.e.For(v).Objects, func(x *base.Object) bool { return x.Name == l.object }) {
			continue
		}
		// Its people stand in the order of their names, so a visit finds each where it was; the rest, the newest first.
		sort := []string{"-updated_at"}
		if l.key == "people" {
			sort = []string{"name"}
		}
		q := base.Query{Object: l.object, Fields: a.Shown(v, o, l.fields...), Filters: l.filters, Sort: sort, Limit: 50}
		page, err := a.e.List(ctx, v, q)
		if err != nil {
			return nil, err
		}
		sums := a.Shown(v, o, "amount")
		if l.object != "opportunity" {
			sums = nil
		} else if len(sums) == 0 {
			out["hidden"] = []string{"amount"}
		}
		totals, err := a.e.Totals(ctx, v, q, sums, "")
		if err != nil {
			return nil, err
		}
		out[l.key] = map[string]any{"records": page.Records, "count": totals.Count, "sums": totals.Sums}
	}
	if out["family"], err = a.family(ctx, v, got); err != nil {
		return nil, err
	}
	if !a.Sees(v, c.ByName["account"], "website") {
		return out, nil
	}
	domains := []string{}
	rows, err := a.DB.QueryContext(ctx, `SELECT domain FROM account_domain WHERE account_id = ? ORDER BY domain`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		domains = append(domains, d)
	}
	out["domains"] = domains
	return out, rows.Err()
}

// family is the tree an account is in, as the viewer may read it: up its parents to the
// highest one they may read, then down from there, a level at a time, to 200 accounts; each
// with its parent, and the open pipeline of all of them, summed where amounts are theirs to
// see. An account in no family has none.
func (a *api) family(ctx context.Context, v *base.Viewer, account map[string]any) (any, error) {
	top, climbed := account, map[any]bool{account["id"]: true}
	for top["parent_id"] != nil && !climbed[top["parent_id"]] {
		up, err := a.e.Get(ctx, v, "account", top["parent_id"].(int64), []string{"name", "parent_id"})
		var refusal *base.Error
		if errors.As(err, &refusal) && refusal.Status == http.StatusNotFound {
			break
		} else if err != nil {
			return nil, err
		}
		top, climbed[up["id"]] = up, true
	}
	placed := map[any]bool{top["id"]: true}
	tree := []map[string]any{{"id": top["id"], "name": top["name"], "parent_id": nil}}
	level := []any{top["id"]}
	for len(level) > 0 && len(tree) < 200 {
		page, err := a.e.List(ctx, v, base.Query{Object: "account", Fields: []string{"name", "parent_id"}, Sort: []string{"name"}, Limit: 200 - len(tree),
			Filters: []base.Filter{{Field: "parent_id", Op: "in", Value: level}}})
		if err != nil {
			return nil, err
		}
		level = nil
		for _, r := range page.Records {
			if !placed[r["id"]] {
				placed[r["id"]] = true
				tree, level = append(tree, map[string]any{"id": r["id"], "name": r["name"], "parent_id": r["parent_id"]}), append(level, r["id"])
			}
		}
	}
	if len(tree) == 1 {
		return nil, nil
	}
	ids := make([]any, len(tree))
	for i, x := range tree {
		ids[i] = x["id"]
	}
	out := map[string]any{"accounts": tree}
	if !slices.ContainsFunc(a.e.For(v).Objects, func(x *base.Object) bool { return x.Name == "opportunity" }) {
		return out, nil
	}
	opportunity, _ := a.e.Catalog().Object("opportunity")
	totals, err := a.e.Totals(ctx, v, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "account_id", Op: "in", Value: ids}, {Field: "is_closed", Op: "=", Value: false}}},
		a.Shown(v, opportunity, "amount"), "")
	out["open"] = map[string]any{"count": totals.Count, "sums": totals.Sums}
	return out, err
}

// domains sets the domains that are an account's: mail from them is matched to it, and a
// lead at one is offered it on Convert. A domain is one account's; the company's own are
// nobody's.
func (a *api) domains(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Domains []string `json:"domains"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	got, err := a.e.Get(r.Context(), v, "account", app.ID(r), []string{"id"})
	if err != nil {
		return nil, err
	}
	if may, _ := got["_may"].(map[string]bool); !may["change"] || !a.Sees(v, a.e.Catalog().ByName["account"], "website") {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "You can't change this account's domains."}
	}
	err = a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM account_domain WHERE account_id = ?`, app.ID(r)); err != nil {
			return err
		}
		for _, d := range in.Domains {
			d = strings.ToLower(strings.TrimSpace(d))
			if domainOf("x@"+d) != d {
				return &base.Error{Status: http.StatusBadRequest, Text: d + " is not a domain an account can have, like acme.example."}
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO account_domain (domain, account_id) SELECT ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = ?1)
				ON CONFLICT DO NOTHING`, d, app.ID(r))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return &base.Error{Status: http.StatusBadRequest, Text: d + " is another account's, or the company's own."}
			}
		}
		return nil
	})
	return map[string][]string{"domains": in.Domains}, err
}

// campaign is what a campaign's page counts, in one read: its members by status, those who
// responded, the leads among them and how many converted, and its opportunities with the
// amount of those won. Every count is of what the viewer may read.
func (a *api) campaign(v *base.Viewer, r *http.Request) (any, error) {
	ctx, campaign := r.Context(), app.ID(r)
	got, err := a.e.Get(ctx, v, "campaign", campaign, nil)
	if err != nil {
		return nil, err
	}
	in := base.Filter{Field: "campaign_id", Op: "=", Value: campaign}
	count := func(object string, sums []string, group string, filters ...base.Filter) (*base.Totals, error) {
		return a.e.Totals(ctx, v, base.Query{Object: object, Filters: append([]base.Filter{in}, filters...)}, sums, group)
	}
	members, err := count("campaign_member", nil, "status")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"campaign": got, "members": members, "hidden": []string{}}
	for key, filter := range map[string]base.Filter{"responded": {Field: "responded_at", Op: "not_blank"}, "leads": {Field: "person_id.status", Op: "not_blank"},
		"converted": {Field: "person_id.converted_at", Op: "not_blank"}} {
		n, err := count("campaign_member", nil, "", filter)
		if err != nil {
			return nil, err
		}
		out[key] = n.Count
	}
	opportunity, _ := a.e.Catalog().Object("opportunity")
	sums := a.Shown(v, opportunity, "amount")
	if len(sums) == 0 {
		out["hidden"] = []string{"amount"}
	}
	if !slices.ContainsFunc(a.e.For(v).Objects, func(x *base.Object) bool { return x.Name == "opportunity" }) {
		return out, nil
	}
	for key, filters := range map[string][]base.Filter{"opportunities": nil, "won": {{Field: "is_won", Op: "=", Value: true}}} {
		n, err := count("opportunity", sums, "", filters...)
		if err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, nil
}

// memberStatus gives a member its campaign's default status when none is given, and notes
// when its status first counted as a response.
func memberStatus(e *engine.Engine) func(context.Context, *sql.Tx, *base.Change) error {
	return func(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
		if ch.Values["status"] == nil {
			var status sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT value FROM campaign_member_status WHERE campaign_id = ? AND is_default = 1`, ch.Values["campaign_id"]).Scan(&status); err != nil && err != sql.ErrNoRows {
				return err
			}
			if status.Valid {
				ch.Values["status"] = status.String
			}
		}
		if ch.Values["responded_at"] != nil || !ch.New && !ch.Changed("status") {
			return nil
		}
		var responded bool
		err := tx.QueryRowContext(ctx, `SELECT is_responded FROM campaign_member_status WHERE campaign_id = ? AND value = ?`, ch.Values["campaign_id"], ch.Values["status"]).Scan(&responded)
		if responded {
			ch.Values["responded_at"] = e.Now().UTC().Format(time.RFC3339)
		}
		if err == sql.ErrNoRows {
			return &base.Error{Status: http.StatusBadRequest, Fields: []base.FieldError{{Field: "status", Text: "Status must be one of the campaign's own statuses."}}}
		}
		return err
	}
}

// addMembers puts people on a campaign, one or a list's selection, with a status or the
// campaign's default. Someone already a member stays as they are.
func (a *api) addMembers(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		People []int64 `json:"person_ids"`
		Status string  `json:"status"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if len(in.People) == 0 || len(in.People) > 200 {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "Add from 1 to 200 people at a time."}
	}
	if _, err := a.e.Get(r.Context(), v, "campaign", app.ID(r), []string{"id"}); err != nil {
		return nil, err
	}
	added, already := 0, 0
	err := a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		for _, person := range in.People {
			values := map[string]any{"campaign_id": app.ID(r), "person_id": person}
			if in.Status != "" {
				values["status"] = in.Status
			}
			_, err := a.e.Create(ctx, v, "campaign_member", values)
			var refusal *base.Error
			switch {
			case err == nil:
				added++
			case errors.As(err, &refusal) && strings.Contains(refusal.Error(), "already there"):
				already++
			default:
				return err
			}
		}
		return nil
	})
	return map[string]int{"added": added, "already": already}, err
}

// setStatuses sets a campaign's member statuses, in order: which count as a response, and
// which one a new member is given. A status members have cannot be left out.
func (a *api) setStatuses(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Statuses []struct {
			Value     string `json:"value"`
			Responded bool   `json:"is_responded"`
			Default   bool   `json:"is_default"`
		} `json:"statuses"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	got, err := a.e.Get(r.Context(), v, "campaign", app.ID(r), []string{"id"})
	if err != nil {
		return nil, err
	}
	if may, _ := got["_may"].(map[string]bool); !may["change"] {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "You can't change this campaign."}
	}
	defaults := 0
	for _, s := range in.Statuses {
		if s.Default {
			defaults++
		}
	}
	if len(in.Statuses) == 0 || defaults != 1 {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A campaign has statuses, one of which a new member is given."}
	}
	err = a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		kept := []any{app.ID(r)}
		marks := []string{}
		if _, err := tx.ExecContext(ctx, `UPDATE campaign_member_status SET is_default = 0 WHERE campaign_id = ?`, app.ID(r)); err != nil {
			return err
		}
		for i, s := range in.Statuses {
			if strings.TrimSpace(s.Value) == "" {
				return &base.Error{Status: http.StatusBadRequest, Text: "A status needs a name."}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_member_status (campaign_id, value, position, is_responded, is_default) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (campaign_id, value) DO UPDATE SET position = excluded.position, is_responded = excluded.is_responded, is_default = excluded.is_default`,
				app.ID(r), s.Value, i+1, s.Responded, s.Default); err != nil {
				return err
			}
			kept, marks = append(kept, s.Value), append(marks, "?")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM campaign_member_status WHERE campaign_id = ? AND value NOT IN (`+strings.Join(marks, ", ")+`)`, kept...); err != nil {
			return &base.Error{Status: http.StatusBadRequest, Text: "Members have a status that was left out: give them another first."}
		}
		return nil
	})
	return nil, err
}
