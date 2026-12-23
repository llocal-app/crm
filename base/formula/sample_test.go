package formula

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"modernc.org/sqlite"
)

// catalog is the CRM's catalog as far as the tests need it: the objects of the document's
// examples, with the standard formula fields read from FORMULAS.md itself.
type catalog map[string][]Field

func (c catalog) Fields(object string) []Field { return c[object] }
func (c catalog) Label(object string) string {
	if object == "opportunity_line_item" {
		return "Opportunity Product"
	}
	return strings.ToUpper(object[:1]) + object[1:]
}
func (c catalog) CurrencyDigits() int { return 2 }

func lookupTo(name, target, alias string) Field {
	return Field{Name: name, Alias: alias, Type: ID, Target: target}
}

var testCatalog = func() catalog {
	every := []Field{
		{Name: "id", Type: ID},
		lookupTo("owner_id", "user", ""),
		lookupTo("created_by", "user", "CreatedById"),
		lookupTo("updated_by", "user", "LastModifiedById"),
		{Name: "created_at", Alias: "CreatedDate", Type: DateTime},
		{Name: "updated_at", Alias: "LastModifiedDate", Type: DateTime},
		{Name: "last_activity_at", Type: DateTime},
	}
	money := func(name, alias string) Field { return Field{Name: name, Alias: alias, Type: Number, Kind: Currency} }
	text := func(name string) Field { return Field{Name: name, Type: Text} }
	pick := func(name, alias string) Field { return Field{Name: name, Alias: alias, Type: Text, Kind: Picklist} }
	person := []Field{text("first_name"), text("last_name"), text("email"), text("title"), pick("source", "LeadSource"),
		{Name: "converted_at", Type: DateTime}, {Name: "is_do_not_call", Alias: "DoNotCall", Type: Checkbox}}
	c := catalog{
		"opportunity": {text("name"), money("amount", ""), {Name: "probability", Type: Number, Kind: Percent},
			{Name: "stage_id", Alias: "StageName", Type: Text, Kind: Stage, Target: "stage"}, {Name: "close_date", Type: Date},
			text("next_step"), lookupTo("account_id", "account", ""), pick("source", "LeadSource"), pick("type", ""),
			{Name: "regions__c", Custom: true, Type: Text, Kind: MultiPicklist},
			{Name: "discount_percent__c", Custom: true, Type: Number, Kind: Percent},
			{Name: "discount_reason__c", Custom: true, Type: Text},
			{Name: "seats__c", Label: "Seats sold", Custom: true, Type: Number},
			{Name: "is_priority__c", Custom: true, Type: Checkbox},
			{Name: "renewal_date__c", Custom: true, Type: Date},
			{Name: "project__c", Custom: true, Type: ID, Target: "project__c"}},
		"account": {text("name"), pick("industry", ""), money("annual_revenue", ""), {Name: "employees", Alias: "NumberOfEmployees", Type: Number},
			lookupTo("parent_id", "account", ""), text("billing_state"), pick("rating", "")},
		"project__c":            {text("name")},
		"user":                  {text("name"), text("email")},
		"stage":                 {text("name"), pick("category", ""), {Name: "probability", Type: Number, Kind: Percent}},
		"lead":                  append(person, Field{Name: "employees", Alias: "NumberOfEmployees", Type: Number}),
		"contact":               append(person, lookupTo("account_id", "account", ""), lookupTo("reports_to_id", "contact", "")),
		"case":                  {text("subject"), pick("priority", ""), {Name: "stage_id", Alias: "Status", Type: Text, Kind: Stage, Target: "stage"}, lookupTo("contact_id", "contact", ""), lookupTo("account_id", "account", ""), {Name: "solved_at", Alias: "ClosedDate", Type: DateTime}},
		"quote":                 {money("subtotal", ""), money("total", "TotalPrice"), money("tax", ""), money("shipping", "ShippingHandling"), lookupTo("opportunity_id", "opportunity", "")},
		"opportunity_line_item": {lookupTo("opportunity_id", "opportunity", ""), {Name: "quantity", Type: Number}, money("total", "TotalPrice"), {Name: "discount_percent", Alias: "Discount", Type: Number, Kind: Percent}},
	}
	for object := range c {
		c[object] = append(c[object], every...)
	}
	types := map[string]Type{"text": Text, "checkbox": Checkbox, "date": Date, "currency": Number}
	for _, row := range docTable(readDoc(), "## The standard formula fields", 4) {
		objects := strings.Split(row[0], ", ")
		if row[0] == "every record" {
			objects = nil
			for object := range c {
				objects = append(objects, object)
			}
		}
		for _, object := range objects {
			c[object] = append(c[object], Field{Name: strings.Trim(row[1], "`"), Type: types[row[2]], Formula: strings.Trim(row[3], "`")})
		}
	}
	return c
}()

var docOnce = sync.OnceValue(func() string {
	b, err := os.ReadFile("FORMULAS.md")
	if err != nil {
		panic(err)
	}
	return string(b)
})

func readDoc() string { return docOnce() }

// docTable is the rows of the first table after a heading, each with its cells; a row whose
// first cell is empty takes the one above's.
func docTable(doc, heading string, cells int) [][]string {
	var rows [][]string
	in := false
	for _, line := range strings.Split(doc[strings.Index(doc, heading):], "\n") {
		if !strings.HasPrefix(line, "|") {
			if in {
				break
			}
			continue
		}
		in = true
		var row []string
		for _, cell := range strings.Split(strings.Trim(strings.ReplaceAll(line, `\|`, "\x00"), "|"), "|") {
			row = append(row, strings.ReplaceAll(strings.TrimSpace(cell), "\x00", "|"))
		}
		if len(row) != cells || strings.HasPrefix(row[0], "---") || row[0] == "Object" || row[0] == "#" {
			continue
		}
		if row[0] == "" {
			row[0] = rows[len(rows)-1][0]
		}
		rows = append(rows, row)
	}
	return rows
}

// The sample records of "The examples", as the engine would store them, by Ref.String().
var (
	sampleNow = time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)
	denver, _ = time.LoadLocation("America/Denver")
	ben       = &User{ID: 2, Name: "Ben Hale", Email: "ben@northwind.example", Roles: []string{"sales"}}
	stored    = map[string]map[string]any{
		"opportunity": {
			"id": int64(1003), "name": "Acme Supply: 40 seats", "amount": int64(468000), "probability": int64(75),
			"stage_id": int64(12), "stage_id.name": "Proposal/Price Quote", "stage_id.category": "open", "stage_id.probability": int64(75),
			"close_date": "2027-01-31", "created_at": "2026-12-02T16:00:00Z", "updated_at": "2026-12-05T18:30:00Z", "next_step": nil,
			"regions__c": "West;Mountain", "discount_percent__c": nil, "discount_reason__c": nil, "owner_id": int64(2),
			"owner_id.name": "Ben Hale", "owner_id.email": "ben@northwind.example", "created_by": int64(2), "updated_by": int64(2),
			"account_id": int64(5), "account_id.name": "Acme Supply", "account_id.industry": nil, "account_id.annual_revenue": int64(250000000),
			"account_id.owner_id": int64(2), "account_id.owner_id.name": "Ben Hale", "account_id.owner_id.email": "ben@northwind.example",
			"account_id.employees": int64(120), "account_id.billing_state": "CO", "account_id.rating": "Warm", "account_id.parent_id": nil,
			"account_id.parent_id.name": nil, "source": "Web", "type": "New Business", "seats__c": int64(40), "is_priority__c": int64(0),
			"renewal_date__c": nil, "project__c": nil, "project__c.name": nil, "last_activity_at": "2026-12-04T21:15:00Z",
		},
		"lead": {
			"id": int64(1040), "first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "title": nil, "converted_at": nil,
			"source": "Web", "is_do_not_call": int64(0), "employees": int64(120), "owner_id": int64(2), "created_at": "2026-11-20T15:00:00Z",
			"last_activity_at": nil,
		},
		"case": {
			"id": int64(1050), "subject": "Cannot export invoices", "priority": "Normal", "stage_id": int64(30), "stage_id.name": "Open",
			"stage_id.category": "open", "contact_id": int64(1041), "contact_id.account_id.annual_revenue": int64(250000000),
			"account_id": int64(5), "account_id.annual_revenue": int64(250000000), "owner_id": int64(2), "solved_at": nil,
			"created_at": "2026-12-04T10:00:00Z",
		},
		"quote":                 {"subtotal": int64(490000), "total": int64(468000), "tax": nil, "shipping": nil},
		"opportunity_line_item": {"opportunity_id.account_id.name": "Acme Supply", "quantity": int64(40), "total": int64(468000)},
	}
	storedBefore = map[string]map[string]any{
		"opportunity": {"amount": int64(400000), "stage_id": int64(10), "stage_id.name": "Prospecting", "close_date": "2027-01-31",
			"owner_id": int64(2), "probability": int64(10), "next_step": nil, "name": "Acme Supply: 40 seats", "type": "New Business"},
	}
)

// record is a sample record, its values now (not before) replaced by the ones given, by
// Ref.String().
func record(object string, over map[string]any) Record {
	get := func(m map[string]map[string]any, over map[string]any) func(Ref) (any, error) {
		return func(r Ref) (any, error) {
			if v, ok := over[r.String()]; ok {
				return v, nil
			}
			v, ok := m[object][r.String()]
			if !ok {
				return nil, fmt.Errorf("the sample %s has no %s", object, r)
			}
			return v, nil
		}
	}
	return Record{Value: get(stored, over), Before: get(storedBefore, nil), Now: sampleNow, Zone: denver, User: ben}
}

var registerOnce sync.Once

// sqlReading works a formula out as SQL on a real SQLite, with each stored value written in as
// a literal where its column would be.
func register() {
	registerOnce.Do(func() {
		for _, fn := range SQLFuncs() {
			call := fn.Call
			sqlite.MustRegisterDeterministicScalarFunction(fn.Name, int32(fn.Args), func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				in := make([]any, len(args))
				for i, a := range args {
					in[i] = a
				}
				return call(in)
			})
		}
	})
}

func sqlReading(t testing.TB, f *Formula, object string, over map[string]any, user *User) (any, bool) {
	register()
	expr, err := f.SQL(func(r Ref) string {
		v, ok := over[r.String()]
		if !ok {
			v = stored[object][r.String()]
		}
		switch v := v.(type) {
		case nil:
			return "NULL"
		case int64:
			return strconv.FormatInt(v, 10)
		case float64:
			if s := strconv.FormatFloat(v, 'f', -1, 64); strings.Contains(s, ".") {
				return s
			} else {
				return s + ".0"
			}
		case string:
			return quote(v)
		}
		panic(v)
	})
	if err != nil {
		return nil, false
	}
	db := testDB(t)
	params := map[string]any{"today": "2026-12-05", "now": "2026-12-05T18:30:00Z", "zone": "America/Denver",
		"user_id": nil, "user_name": nil, "user_email": nil, "user_roles": nil}
	if user != nil {
		params["user_id"], params["user_name"], params["user_email"], params["user_roles"] = user.ID, user.Name, user.Email, strings.Join(user.Roles, ";")
	}
	var args []any
	for name, v := range params {
		if strings.Contains(expr, ":"+name) {
			args = append(args, sql.Named(name, v))
		}
	}
	var got any
	if err := db.QueryRow("SELECT "+expr, args...).Scan(&got); err != nil {
		t.Fatalf("%s: %v", expr, err)
	}
	return normal(f.Gives(), got), true
}

var dbOnce = sync.OnceValues(func() (*sql.DB, error) { return sql.Open("sqlite", ":memory:") })

func testDB(t testing.TB) *sql.DB {
	db, err := dbOnce()
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// normal is a result read as Eval gives it: a blank Checkbox is false, empty text is blank.
func normal(gives Type, v any) any {
	switch x := v.(type) {
	case int64:
		switch gives {
		case Number:
			return float64(x)
		case Checkbox:
			return x != 0
		}
	case []byte:
		v = string(x)
	case nil:
		if gives == Checkbox {
			return false
		}
	}
	if v == "" {
		return nil
	}
	return v
}

// same is whether two results are the same answer: numbers to the language's own measure.
func same(a, b any) bool {
	x, ok1 := a.(float64)
	y, ok2 := b.(float64)
	if ok1 && ok2 {
		return math.Abs(x-y) < 5e-10
	}
	return a == b
}
