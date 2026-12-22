package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// An opportunity's products from a price book, its quotes, and a quote as it prints.

var lineFields = []string{"name", "product_id", "description", "quantity", "list_price", "unit_price", "discount_percent", "subtotal", "total", "service_date", "position", "is_tax_exempt"}

// addProducts adds lines to an opportunity or a quote: from a price book's entries, at the
// book's price unless another is given, or typed by hand with a name and a price. An
// opportunity is priced from one book, the first one its products come from, and a quote from
// its opportunity's; an opportunity's amount is its lines' total while it has any.
func (a *api) addProducts(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Lines []map[string]any `json:"lines"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if len(in.Lines) == 0 || len(in.Lines) > 200 {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "Add from 1 to 200 lines at a time."}
	}
	object := "opportunity"
	if strings.HasPrefix(r.URL.Path, "/api/quotes/") {
		object = "quote"
	}
	ctx, parent, opportunity := r.Context(), id(r), id(r)
	if object == "quote" {
		got, err := a.e.Get(ctx, v, "quote", parent, []string{"opportunity_id"})
		if err != nil {
			return nil, err
		}
		opportunity, _ = got["opportunity_id"].(int64)
	}
	deal, err := a.e.Get(ctx, v, "opportunity", opportunity, []string{"price_book_id", "price_book_id.name"})
	if err != nil {
		return nil, err
	}
	counted, err := a.e.Totals(ctx, v, base.Query{Object: object + "_line_item", Filters: []base.Filter{{Field: object + "_id", Op: "=", Value: parent}}}, nil, "")
	if err != nil {
		return nil, err
	}
	book := deal["price_book_id"]
	type line struct {
		values map[string]any
		list   any
	}
	var lines []line
	for i, in := range in.Lines {
		values := map[string]any{"opportunity_id": opportunity, "position": counted.Count + int64(i) + 1}
		if object == "quote" {
			values["quote_id"] = parent
		}
		for _, k := range []string{"name", "description", "quantity", "unit_price", "discount_percent", "service_date", "is_tax_exempt"} {
			if x, ok := in[k]; ok {
				values[k] = x
			}
		}
		var list any
		if entry, ok := in["entry_id"]; ok {
			got, err := a.e.Get(ctx, v, "price_book_entry", entryID(entry), []string{"price_book_id", "product_id", "product_id.name", "unit_price", "is_active"})
			if err != nil {
				return nil, &base.Error{Status: http.StatusBadRequest, Text: "There's no such price book entry, or it isn't yours to see."}
			}
			if got["is_active"] != true {
				return nil, &base.Error{Status: http.StatusBadRequest, Text: "That product is no longer sold from that price book."}
			}
			if book == nil {
				if object == "opportunity" {
					book = got["price_book_id"]
				}
			} else if book != got["price_book_id"] {
				return nil, &base.Error{Status: http.StatusBadRequest, Text: "This " + object + " is priced from " + name(deal["price_book_id.name"], "another price book") + ": add products from that book."}
			}
			values["product_id"], list = got["product_id"], got["unit_price"]
			values["name"] = cmpAny(values["name"], got["product_id.name"])
			values["unit_price"] = cmpAny(values["unit_price"], list)
		}
		lines = append(lines, line{values, list})
	}
	err = a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		if book != deal["price_book_id"] {
			if err := a.e.Update(ctx, v, "opportunity", opportunity, map[string]any{"price_book_id": book}, nil); err != nil {
				return err
			}
		}
		for _, l := range lines {
			if _, err := a.e.Create(setting(ctx, map[string]any{"list_price": l.list}), v, object+"_line_item", l.values); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.lines(ctx, v, object, parent)
}

func entryID(v any) int64 {
	if n, ok := v.(json.Number); ok {
		i, _ := n.Int64()
		return i
	}
	return int64(number(v))
}

func name(v any, or string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return or
}

// lines is a record with its lines: an opportunity's own, or a quote's.
func (a *api) lines(ctx context.Context, v *base.Viewer, object string, id int64) (map[string]any, error) {
	record, err := a.e.Get(ctx, v, object, id, nil)
	if err != nil {
		return nil, err
	}
	child, _ := a.e.Catalog().Object(object + "_line_item")
	page, err := a.e.List(ctx, v, base.Query{Object: child.Name, Fields: a.shown(v, child, lineFields...), Sort: []string{"position"}, Limit: 200,
		Filters: []base.Filter{{Field: map[string]string{"opportunity": "opportunity_id", "quote": "quote_id"}[object], Op: "=", Value: id}}})
	if err != nil {
		return nil, err
	}
	return map[string]any{object: record, "lines": page.Records}, nil
}

// makeQuote makes a quote from an opportunity's lines as they are now: numbered, a Draft,
// addressed to the account and the primary contact, expiring in 30 days unless said, under the
// terms the company wrote for every quote unless others are given, with its
// own copies of the lines, so what was sent does not change when the opportunity does.
func (a *api) makeQuote(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Values map[string]any `json:"values"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	ctx, opportunity := r.Context(), id(r)
	deal, err := a.lines(ctx, v, "opportunity", opportunity)
	if err != nil {
		return nil, err
	}
	o := deal["opportunity"].(map[string]any)
	values := map[string]any{"name": o["name"], "opportunity_id": opportunity, "expiration_date": a.e.Now().In(a.e.Catalog().Zone()).AddDate(0, 0, 30).Format(time.DateOnly)}
	var terms sql.NullString
	if err := a.people.db.QueryRowContext(ctx, `SELECT nullif(quote_terms, '') FROM company`).Scan(&terms); err != nil {
		return nil, err
	} else if terms.Valid {
		values["terms"] = terms.String
	}
	if account, ok := o["account_id"].(int64); ok {
		got, err := a.e.Get(ctx, v, "account", account, nil)
		if err == nil {
			values["billing_name"], values["shipping_name"] = got["name"], got["name"]
			for _, part := range []string{"street", "city", "state", "postal_code", "country"} {
				values["billing_"+part], values["shipping_"+part] = got["billing_"+part], got["shipping_"+part]
			}
		}
	}
	roles, err := a.e.List(ctx, v, base.Query{Object: "opportunity_contact_role", Fields: []string{"contact_id", "contact_id.email"},
		Filters: []base.Filter{{Field: "opportunity_id", Op: "=", Value: opportunity}, {Field: "is_primary", Op: "=", Value: true}}})
	if err != nil {
		return nil, err
	}
	if len(roles.Records) == 1 {
		values["contact_id"], values["email"] = roles.Records[0]["contact_id"], roles.Records[0]["contact_id.email"]
	}
	for k, x := range in.Values {
		values[k] = x
	}
	var quote int64
	err = a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		if quote, err = a.e.Create(ctx, v, "quote", values); err != nil {
			return err
		}
		for _, l := range deal["lines"].([]map[string]any) {
			copied := map[string]any{"opportunity_id": opportunity, "quote_id": quote}
			for _, k := range []string{"name", "product_id", "description", "quantity", "unit_price", "discount_percent", "service_date", "position", "is_tax_exempt"} {
				copied[k] = l[k]
			}
			if _, err := a.e.Create(setting(ctx, map[string]any{"list_price": l["list_price"]}), v, "quote_line_item", copied); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.quote(ctx, v, quote)
}

// wonQuote marks a quote's deal won on the quote its customer accepted: the deal's products
// become the quote's lines, so its amount is theirs, and it moves to its pipeline's won stage,
// as one act. It answers as a move does; a move that can't be made changes nothing.
func (a *api) wonQuote(v *base.Viewer, r *http.Request) (any, error) {
	life, err := a.quoteLife(v, r)
	if err != nil {
		return nil, err
	}
	if versions := life.(*engine.Life).Versions; len(versions) == 0 || versions[0].Answer != "accepted" {
		return nil, refusing(http.StatusConflict, i18n.T("quote.won_unaccepted", "Only a quote its customer accepted can mark its deal won."))
	}
	ctx := r.Context()
	quote, err := a.lines(ctx, v, "quote", id(r))
	if err != nil {
		return nil, err
	}
	opportunity := quote["quote"].(map[string]any)["opportunity_id"].(int64)
	deal, err := a.lines(ctx, v, "opportunity", opportunity)
	if err != nil {
		return nil, err
	}
	o := deal["opportunity"].(map[string]any)
	if o["is_closed"] == true {
		return nil, refusing(http.StatusConflict, i18n.T("quote.won_closed", "This quote’s deal is already closed."))
	}
	_, pipeline := stageOf(a.e.Catalog(), o["stage_id"])
	i := slices.IndexFunc(pipeline.Stages, func(st *base.Stage) bool { return st.Category == "won" && st.Active })
	if i < 0 {
		return nil, refusing(http.StatusConflict, i18n.T("quote.won_no_stage", "{pipeline} has no won stage to move the deal to.", "pipeline", pipeline.Name))
	}
	object, _ := a.e.Catalog().Object("opportunity")
	ctx, held := base.Holding(ctx)
	err = a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		for _, l := range deal["lines"].([]map[string]any) {
			if err := a.e.Delete(ctx, v, "opportunity_line_item", l["id"].(int64)); err != nil {
				return err
			}
		}
		for _, l := range quote["lines"].([]map[string]any) {
			copied := map[string]any{"opportunity_id": opportunity}
			for _, k := range []string{"name", "product_id", "description", "quantity", "unit_price", "discount_percent", "service_date", "position", "is_tax_exempt"} {
				copied[k] = l[k]
			}
			if _, err := a.e.Create(setting(ctx, map[string]any{"list_price": l["list_price"]}), v, "opportunity_line_item", copied); err != nil {
				return err
			}
		}
		return a.e.Update(ctx, v, "opportunity", opportunity, map[string]any{stageField(object).Name: pipeline.Stages[i].ID}, nil)
	})
	return a.moved(r.Context(), v, object, opportunity, err, held)
}

func refusing(status int, m i18n.Msg) *base.Error {
	return &base.Error{Status: status, Text: m.String(), Msg: &m}
}

// printQuote is everything a quote's printed page shows, in one read: the company, the quote
// with its totals, whom it is for, and its lines.
func (a *api) printQuote(v *base.Viewer, r *http.Request) (any, error) {
	return a.quote(r.Context(), v, id(r))
}

func (a *api) quote(ctx context.Context, v *base.Viewer, id int64) (any, error) {
	out, err := a.lines(ctx, v, "quote", id)
	if err != nil {
		return nil, err
	}
	more, err := a.e.Get(ctx, v, "quote", id, []string{"opportunity_id.account_id", "opportunity_id.account_id.is_tax_exempt"})
	if err != nil {
		return nil, err
	}
	out["account"] = map[string]any{"id": more["opportunity_id.account_id"], "name": more["opportunity_id.account_id.name"], "is_tax_exempt": more["opportunity_id.account_id.is_tax_exempt"]}
	out["company"] = a.e.Catalog().Company
	return out, nil
}
