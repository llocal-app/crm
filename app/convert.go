package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
)

// Converting a lead, and finding who a person or an account already is.

// match is a record that may be the one being made or converted to, and why it looks so.
type match struct {
	ID      int64  `json:"id"`
	Object  string `json:"object"`
	Name    any    `json:"name"`
	Account any    `json:"account,omitempty"` // where they are: their account's name, or a lead's company
	Why     string `json:"why"`               // email, name, domain, or contact: the lead says who it is
}

// domainOf is the domain of an email address or a web address, or "" for one that says
// nothing of an account.
func domainOf(text any) string {
	s, _ := text.(string)
	s = strings.ToLower(strings.TrimSpace(s))
	if _, after, ok := strings.Cut(s, "@"); ok {
		s = after
	} else {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
		s, _, _ = strings.Cut(s, "/")
		s = strings.TrimPrefix(s, "www.")
	}
	if !strings.Contains(s, ".") || base.FreeMail(s) {
		return ""
	}
	return s
}

// personName is a person's name as the formula that names them gives it.
func personName(values map[string]any) string {
	first, _ := values["first_name"].(string)
	last, _ := values["last_name"].(string)
	email, _ := values["email"].(string)
	switch {
	case first != "" && last != "":
		return first + " " + last
	case last != "":
		return last
	case first != "":
		return first
	}
	return email
}

// found lists records of an object that pass filters, as the viewer may read them. A filter on
// a field hidden from them finds nothing, rather than telling them anything.
func (a *api) found(ctx context.Context, v *base.Viewer, object, why string, except int64, filters ...base.Filter) ([]match, error) {
	o, err := a.e.Catalog().Object(object)
	if err != nil {
		return nil, err
	}
	for _, f := range filters {
		if f.Op == "=" && (f.Value == nil || f.Value == "") || !a.Sees(v, o, f.Field) && f.Field != "id" {
			return nil, nil
		}
	}
	page, err := a.e.List(ctx, v, base.Query{Object: object, Fields: a.Shown(v, o, "name", "account_id", "company"), Filters: filters, Limit: 5})
	if err != nil {
		return nil, err
	}
	var out []match
	for _, r := range page.Records {
		if id := r["id"].(int64); id != except {
			out = append(out, match{id, object, r["name"], cmpAny(r["account_id.name"], r["company"]), why})
		}
	}
	return out, nil
}

func cmpAny(v, or any) any {
	if v == nil {
		return or
	}
	return v
}

// duplicatesOf are the records the viewer may read that look like the one described: for a
// person, the same email, or the same name at the same account (a lead's company); for an
// account, the same name or its web address's domain. Import asks the same.
func (a *api) duplicatesOf(ctx context.Context, v *base.Viewer, object string, values map[string]any, except int64) ([]match, error) {
	var all []match
	add := func(found []match, err error) error {
		for _, m := range found {
			if !slices.ContainsFunc(all, func(x match) bool { return x.ID == m.ID }) {
				all = append(all, m)
			}
		}
		return err
	}
	eq := func(field string, value any) base.Filter { return base.Filter{Field: field, Op: "=", Value: value} }
	switch object {
	case "lead", "contact":
		name := personName(values)
		for _, err := range []error{
			add(a.found(ctx, v, "contact", "email", except, eq("email", values["email"]))),
			add(a.found(ctx, v, "lead", "email", except, eq("email", values["email"]), base.Filter{Field: "converted_at", Op: "blank"})),
			add(a.found(ctx, v, "contact", "name", except, eq("name", name), eq("account_id", values["account_id"]))),
			add(a.found(ctx, v, "lead", "name", except, eq("name", name), eq("company", values["company"]), base.Filter{Field: "converted_at", Op: "blank"})),
		} {
			if err != nil {
				return nil, err
			}
		}
	case "account":
		if err := add(a.found(ctx, v, "account", "name", except, eq("name", values["name"]))); err != nil {
			return nil, err
		}
		if err := add(a.byDomain(ctx, v, domainOf(values["website"]), except)); err != nil {
			return nil, err
		}
	default:
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "Duplicates are looked for among leads, contacts and accounts."}
	}
	return all, nil
}

// byDomain is the account a domain belongs to, if the viewer may read it and its website.
func (a *api) byDomain(ctx context.Context, v *base.Viewer, domain string, except int64) ([]match, error) {
	if !a.Sees(v, a.e.Catalog().ByName["account"], "website") {
		return nil, nil
	}
	var account int64
	if err := a.DB.QueryRowContext(ctx, `SELECT account_id FROM account_domain WHERE domain = ?`, domain).Scan(&account); err == sql.ErrNoRows || domain == "" {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return a.found(ctx, v, "account", "domain", except, base.Filter{Field: "id", Op: "=", Value: account})
}

// duplicates answers "this looks like Dana Reyes at Acme": the records that look like the one
// described by the query string's fields, which the person may open or make theirs anyway.
func (a *api) duplicates(v *base.Viewer, r *http.Request) (any, error) {
	values := map[string]any{}
	for k := range r.URL.Query() {
		values[k] = r.URL.Query().Get(k)
	}
	if account, err := strconv.ParseInt(r.URL.Query().Get("account_id"), 10, 64); err == nil {
		values["account_id"] = account
	}
	except, _ := strconv.ParseInt(r.URL.Query().Get("except"), 10, 64)
	found, err := a.duplicatesOf(r.Context(), v, r.PathValue("object"), values, except)
	if found == nil {
		found = []match{}
	}
	return map[string]any{"matches": found}, err
}

// matches is what Convert offers for a lead: the accounts it may belong to (by its domain and
// by its company's name), the contacts it may already be (by email, or as the lead says), and
// what a new account and opportunity would start with.
func (a *api) matches(v *base.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	lead, err := a.e.Get(ctx, v, "lead", app.ID(r), nil)
	if err != nil {
		return nil, err
	}
	accounts, contacts := []match{}, []match{}
	add := func(to *[]match) func([]match, error) error {
		return func(found []match, err error) error {
			for _, m := range found {
				if !slices.ContainsFunc(*to, func(x match) bool { return x.ID == m.ID }) {
					*to = append(*to, m)
				}
			}
			return err
		}
	}
	for _, err := range []error{
		add(&accounts)(a.byDomain(ctx, v, cmpString(domainOf(lead["website"]), domainOf(lead["email"])), 0)),
		add(&accounts)(a.found(ctx, v, "account", "name", 0, base.Filter{Field: "name", Op: "=", Value: lead["company"]})),
		add(&contacts)(a.found(ctx, v, "contact", "contact", 0, base.Filter{Field: "id", Op: "=", Value: lead["contact_id"]})),
		add(&contacts)(a.found(ctx, v, "contact", "email", 0, base.Filter{Field: "email", Op: "=", Value: lead["email"]})),
	} {
		if err != nil {
			return nil, err
		}
	}
	account, opportunity := a.mapped(v, lead)
	account["name"] = cmpAny(account["name"], lead["name"])
	opportunity["name"] = fmt.Sprint(cmpAny(lead["company"], lead["name"]), ": ")
	opportunity["close_date"] = a.e.Now().AddDate(0, 1, 0).Format(time.DateOnly)
	return map[string]any{"lead": map[string]any{"id": lead["id"], "name": lead["name"], "company": lead["company"], "email": lead["email"], "converted_at": lead["converted_at"]},
		"accounts": accounts, "contacts": contacts, "account": account, "opportunity": opportunity}, nil
}

func cmpString(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// mapped are the values a lead carries to a new account and opportunity, by the catalog's
// mapping, of the fields the viewer may see.
func (a *api) mapped(v *base.Viewer, lead map[string]any) (account, opportunity map[string]any) {
	account, opportunity = map[string]any{}, map[string]any{}
	o, _ := a.e.Catalog().Object("lead")
	for _, f := range o.Fields {
		object, field, _ := strings.Cut(f.ConvertsTo, ".")
		if lead[f.Name] == nil || a.e.Access.Field(v, f) == "hidden" {
			continue
		}
		switch object {
		case "account":
			account[field] = lead[f.Name]
		case "opportunity":
			opportunity[field] = lead[f.Name]
		}
	}
	return account, opportunity
}

// convert turns a lead into a contact with an account, and an opportunity or none, in one
// transaction: into a new contact the lead's own row becomes the contact; into a contact who
// is already here it stays a lead, converted, and hands that contact what hung on it.
func (a *api) convert(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		AccountID   int64          `json:"account_id"`
		Account     map[string]any `json:"account"`
		ContactID   int64          `json:"contact_id"`
		Opportunity map[string]any `json:"opportunity"`
		Owner       int64          `json:"owner_id"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	ctx, lead := r.Context(), app.ID(r)
	got, err := a.e.Get(ctx, v, "lead", lead, nil)
	if err != nil {
		return nil, err
	}
	if may, _ := got["_may"].(map[string]bool); !may["change"] {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "You can't convert this lead."}
	}
	if got["converted_at"] != nil {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "This lead is converted already."}
	}
	var contactAccount any
	// A contact already here takes what the lead knows that it does not: where they came from.
	contactValues := map[string]any{}
	if in.ContactID != 0 {
		contact, err := a.e.Get(ctx, v, "contact", in.ContactID, []string{"account_id", "source"})
		if err != nil {
			return nil, err
		}
		contactAccount = contact["account_id"]
		if source, seen := contact["source"]; seen && source == nil && got["source"] != nil {
			contactValues["source"] = got["source"]
		}
	}
	status := ""
	leadO, _ := a.e.Catalog().Object("lead")
	for _, value := range leadO.Field("status").Values {
		if value.Meaning == "converted" && value.Active {
			status = value.Value
		}
	}
	accountValues, opportunityValues := a.mapped(v, got)
	// What it makes is the owner's asked for, else the lead's, else the converter's; so is the lead, if nobody had it.
	owner, _ := got["owner_id"].(int64)
	owner = cmpInt64(in.Owner, cmpInt64(owner, v.ID))
	accountValues["owner_id"], opportunityValues["owner_id"] = owner, owner
	leadValues := map[string]any{"status": status}
	if in.Owner != 0 || got["owner_id"] == nil {
		leadValues["owner_id"] = owner
	}
	now := a.e.Now().UTC().Format(time.RFC3339)
	var account, opportunity int64
	contact := cmpInt64(in.ContactID, lead)
	err = a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		if account = in.AccountID; account == 0 {
			accountValues["name"] = cmpAny(accountValues["name"], got["name"])
			for k, x := range in.Account {
				accountValues[k] = x
			}
			var err error
			if account, err = a.e.Create(ctx, v, "account", accountValues); err != nil {
				return err
			}
			if domain := cmpString(domainOf(accountValues["website"]), domainOf(got["email"])); domain != "" {
				if _, err := tx.ExecContext(ctx, `INSERT INTO account_domain (domain, account_id) SELECT ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = ?1)
					ON CONFLICT DO NOTHING`, domain, account); err != nil {
					return err
				}
			}
		}
		if in.Opportunity != nil {
			for k, x := range in.Opportunity {
				opportunityValues[k] = x
			}
			opportunityValues["account_id"] = account
			var err error
			if opportunity, err = a.e.Create(ctx, v, "opportunity", opportunityValues); err != nil {
				return err
			}
		}
		converted := map[string]any{"converted_at": now}
		if opportunity != 0 {
			converted["converted_opportunity_id"] = opportunity
		}
		if in.ContactID == 0 {
			if err := a.e.Update(ctx, v, "lead", lead, leadValues, nil); err != nil {
				return err
			}
			if err := a.e.Recast(ctx, v, "lead", lead, "contact"); err != nil {
				return err
			}
			if err := a.e.Update(setting(ctx, converted), v, "contact", lead, map[string]any{"account_id": account}, nil); err != nil {
				return err
			}
		} else {
			converted["contact_id"] = in.ContactID
			if err := a.e.Update(setting(ctx, converted), v, "lead", lead, leadValues, nil); err != nil {
				return err
			}
			if err := a.e.Repoint(ctx, v, "lead", lead, "contact", in.ContactID); err != nil {
				return err
			}
			if contactAccount == nil {
				contactValues["account_id"] = account
			}
			if len(contactValues) > 0 {
				if err := a.e.Update(ctx, v, "contact", in.ContactID, contactValues, nil); err != nil {
					return err
				}
			}
		}
		if opportunity != 0 {
			_, err := a.e.Create(ctx, v, "opportunity_contact_role", map[string]any{"opportunity_id": opportunity, "contact_id": contact, "is_primary": true})
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"opportunity": nil}
	for object, id := range map[string]int64{"account": account, "contact": contact, "opportunity": opportunity} {
		if id != 0 {
			record, err := a.e.Get(ctx, v, object, id, []string{"name"})
			if err != nil {
				return nil, err
			}
			out[object] = map[string]any{"id": id, "name": record["name"]}
		}
	}
	return out, nil
}

func cmpInt64(n, or int64) int64 {
	if n == 0 {
		return or
	}
	return n
}
