package formula

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type answer struct {
	src  string
	want any
	over map[string]any // the sample's values replaced, by Ref.String()
}

var anywhere = Place{Object: "opportunity", User: true, Before: true}

// worksOut checks each formula's answer on the sample opportunity, in both readings where it
// has two.
func worksOut(t *testing.T, at Place, cases []answer) {
	t.Helper()
	for _, c := range cases {
		f, err := Parse(c.src, testCatalog, at)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		got, err := f.Eval(record(at.Object, c.over))
		if err != nil || !same(got, c.want) {
			t.Errorf("%s: %#v %v, not %#v", c.src, got, err, c.want)
			continue
		}
		if inSQL, ok := sqlReading(t, f, at.Object, c.over, ben); ok && !same(inSQL, got) {
			sq, _ := f.SQL(func(r Ref) string { return r.String() })
			t.Errorf("%s: the SQL reading gives %#v, Eval %#v\n%s", c.src, inSQL, got, sq)
		}
	}
}

func refuses(t *testing.T, at Place, cases map[string]string) {
	t.Helper()
	for src, want := range cases {
		f, err := Parse(src, testCatalog, at)
		var e *Error
		if !errors.As(err, &e) || e.Text != want {
			t.Errorf("%q: %v %v, not %q", src, f, err, want)
		}
	}
}

func TestOperators(t *testing.T) {
	worksOut(t, anywhere, []answer{
		{"1 + 2 * 3", 7.0, nil},
		{"(1 + 2) * 3", 9.0, nil},
		{"7 / 2", 3.5, nil},
		{".5 + 1.25", 1.75, nil},
		{"1 / 0", nil, nil},
		{"ISBLANK(1 / 0)", true, nil},
		{"Amount / Discount_Percent__c", nil, nil},
		{"-Amount", -4680.0, nil},
		{"--2", 2.0, nil},
		{"- -Amount + 1", 4681.0, nil},
		{"Amount - 680", 4000.0, nil},
		{"Seats__c * 2", 80.0, nil},
		{"Amount * Probability", 3510.0, nil},
		{"Discount_Percent__c + 1", 1.0, nil},
		{"-Discount_Percent__c", 0.0, nil},
		{`NextStep & "x"`, "x", nil},
		{`NextStep & NextStep`, nil, nil},
		{`"a" + "b"`, "ab", nil},
		{`"a" & "b" = "ab"`, true, nil},
		{`"x" & NULL`, "x", nil},
		{"NULL + 1", 1.0, nil},
		{"CloseDate - TODAY()", 57.0, nil},
		{"CloseDate + 1", "2027-02-01", nil},
		{"CloseDate + 0.9", "2027-01-31", nil},
		{"CloseDate - 1.9", "2027-01-30", nil},
		{"CloseDate + Discount_Percent__c", "2027-01-31", nil},
		{"CloseDate + 100000000", nil, nil},
		{"CreatedDate + 1/24", "2026-12-02T17:00:00Z", nil},
		{"CreatedDate - 0.5", "2026-12-02T04:00:00Z", nil},
		{"CreatedDate + 1/86400/3", "2026-12-02T16:00:00Z", nil},
		{"NOW() - CreatedDate", 3 + 2.5/24, nil},
		{"Renewal_Date__c - TODAY()", nil, nil},
		{"Renewal_Date__c + 1", nil, nil},
		{"Renewal_Date__c = Renewal_Date__c", false, nil},
		{"Renewal_Date__c <> CloseDate", true, nil},
		{"Renewal_Date__c < CloseDate", false, nil},
		{"Renewal_Date__c >= CloseDate", false, nil},
		{"CloseDate > TODAY()", true, nil},
		{"CreatedDate < NOW()", true, nil},
		{"CloseDate = DATE(2027, 1, 31)", true, nil},
		{"0.1 + 0.2 = 0.3", true, nil},
		{"0.1 + 0.2 == 0.3", true, nil},
		{"1 < 1.0000000001", false, nil},
		{"1 <= 1.0000000001", true, nil},
		{"1.0000000001 > 1", false, nil},
		{"1 >= 1.0000000001", true, nil},
		{"1 <> 1.001", true, nil},
		{"1 != 1", false, nil},
		{"2 > 1", true, nil},
		{`"a" < "b"`, true, nil},
		{`"B" < "a"`, true, nil},
		{`"é" > "z"`, true, nil},
		{`"a" = "A"`, false, nil},
		{`"b" >= "b"`, true, nil},
		{`NextStep = ""`, true, nil},
		{`NextStep <= "a"`, true, nil},
		{"TRUE = FALSE", false, nil},
		{"Is_Priority__c = FALSE", true, nil},
		{"Is_Priority__c <> TRUE", true, nil},
		{"OwnerId = Account.OwnerId", true, nil},
		{"OwnerId = $User.Id", true, nil},
		{"Project__c = Project__c", false, nil},
		{"Project__c <> Project__c", true, nil},
		{"TRUE && FALSE", false, nil},
		{"FALSE || TRUE", true, nil},
		{"!FALSE", true, nil},
		{"!!TRUE", true, nil},
		{"!1 = 2", true, nil},
		{"1 = 1 && 2 = 2 || FALSE", true, nil},
		{"FALSE && FALSE || TRUE", true, nil},
		{"TRUE || FALSE && FALSE", true, nil},
		{"NULL = NULL", true, nil},
		{"Amount = NULL", false, nil},
		{"CloseDate = NULL", false, nil},
		{"CloseDate <> NULL", true, nil},
		{"/* a */ 1 /* b */ + /* c */ 2", 3.0, nil},
		{"amount", 4680.0, nil},
		{"AMOUNT", 4680.0, nil},
		{"Close_Date", "2027-01-31", nil},
		{"true", true, nil},
		{"Amount", nil, map[string]any{"amount": nil}},
		{"Amount + 0", 0.0, map[string]any{"amount": nil}},
		{"'it\\'s' & \"\\\"q\\\"\" & 'a\\\\b'", `it's"q"a\b`, nil},
		{`LEN("a\nb\tc")`, 5.0, nil},
		{`"\d"`, `\d`, nil},
	})
}

// AND, OR and NOT typed as words between values read as the operators, as in Salesforce's
// condition logic; the functions of the same names are unchanged.
func TestSpelledOperators(t *testing.T) {
	worksOut(t, anywhere, []answer{
		{"Amount > 1000 AND Amount < 5000", true, nil},
		{"Amount > 1000 and Amount > 5000", false, nil},
		{"Amount > 5000 OR Amount > 1000", true, nil},
		{"NOT ISBLANK(Amount)", true, nil},
		{"NOT Amount > 5000 AND TRUE", true, nil},
		{"Amount > 1000 AND (FALSE OR TRUE)", true, nil},
		{"AND(TRUE, NOT(FALSE)) AND OR(FALSE, TRUE)", true, nil},
	})
	refuses(t, anywhere, map[string]string{
		"Amount AND 1": "AND cannot be used between a number and a number.",
	})
}

func TestFunctions(t *testing.T) {
	worksOut(t, anywhere, []answer{
		{"IF(TRUE, 1, 2)", 1.0, nil},
		{"IF(FALSE, 1, 2)", 2.0, nil},
		{"IF(NULL, 1, 2)", 2.0, nil},
		{"IF(Is_Priority__c, 1, NULL)", nil, nil},
		{"IF(TRUE, NULL, CloseDate)", nil, nil},
		{"IF(TRUE, OwnerId, NULL)", int64(2), nil},
		{`CASE(2, 1, "a", 2, "b", "c")`, "b", nil},
		{`CASE(5, 1, "a", "c")`, "c", nil},
		{"CASE(0.1 + 0.2, 0.3, 1, 0)", 1.0, nil},
		{"CASE(CloseDate, DATE(2027, 1, 31), 1, 0)", 1.0, nil},
		{"CASE(Renewal_Date__c, Renewal_Date__c, 1, 0)", 0.0, nil},
		{`CASE(NextStep, "", 1, 0)`, 1.0, nil},
		{`CASE(Type, "New Business", "new", NULL)`, "new", nil},
		{`CASE(StageName, "Prospecting", 1, "Proposal/Price Quote", 2, 0)`, 2.0, nil},
		{"AND(TRUE, TRUE, FALSE)", false, nil},
		{"AND(TRUE)", true, nil},
		{"AND(TRUE, NULL)", false, nil},
		{"OR(FALSE, FALSE)", false, nil},
		{"OR(FALSE, Is_Priority__c, TRUE)", true, nil},
		{"NOT(TRUE)", false, nil},
		{"NOT(Is_Priority__c)", true, nil},
		{"NOT(NULL)", true, nil},
		{"ISBLANK(NextStep)", true, nil},
		{`ISBLANK("")`, true, nil},
		{`ISBLANK(" ")`, false, nil},
		{"ISBLANK(Amount)", false, nil},
		{"ISBLANK(Amount)", true, map[string]any{"amount": nil}},
		{"ISBLANK(Discount_Percent__c)", true, nil},
		{"ISBLANK(Discount_Percent__c + 0)", false, nil},
		{"ISBLANK(Renewal_Date__c)", true, nil},
		{"ISBLANK(CloseDate)", false, nil},
		{"ISBLANK(Project__c)", true, nil},
		{"ISBLANK(AccountId)", false, nil},
		{"ISBLANK(Is_Priority__c)", false, nil},
		{"ISBLANK(NULL)", true, nil},
		{"ISBLANK(Account.Industry)", true, nil},
		{"ISBLANK(Project__r.Name)", true, nil},
		{"ISBLANK(Account.Parent.Name)", true, nil},
		{"ISNULL(NextStep)", true, nil},
		{"isnull(Amount)", false, nil},
		{`BLANKVALUE(NextStep, "none")`, "none", nil},
		{`BLANKVALUE(Name, "none")`, "Acme Supply: 40 seats", nil},
		{"BLANKVALUE(Discount_Percent__c, 0.1)", 0.1, nil},
		{"BLANKVALUE(Amount, 0)", 4680.0, nil},
		{"BLANKVALUE(1 / 0, 7)", 7.0, nil},
		{"BLANKVALUE(Renewal_Date__c, CloseDate)", "2027-01-31", nil},
		{"BLANKVALUE(CreatedDate, NOW())", "2026-12-02T16:00:00Z", nil},
		{"NULLVALUE(Project__c, OwnerId)", int64(2), nil},
		{"BLANKVALUE(Is_Priority__c, TRUE)", false, nil},
		{"BLANKVALUE(NULL, NULL)", nil, nil},
		{`CONTAINS(Name, "Supply")`, true, nil},
		{`CONTAINS(Name, "supply")`, false, nil},
		{`CONTAINS(Name, "")`, true, nil},
		{`CONTAINS(Name, NextStep)`, true, nil},
		{`CONTAINS(NextStep, "a")`, false, nil},
		{`CONTAINS(NextStep, NextStep)`, true, nil},
		{`BEGINS(Name, "Acme")`, true, nil},
		{`BEGINS(Name, "acme")`, false, nil},
		{`BEGINS(Name, NextStep)`, true, nil},
		{`BEGINS(NextStep, "a")`, false, nil},
		{`BEGINS("日本語", "日本")`, true, nil},
		{"LEN(Name)", 21.0, nil},
		{"LEN(NextStep)", 0.0, nil},
		{`LEN("héllo")`, 5.0, nil},
		{`LEN("日本")`, 2.0, nil},
		{`LOWER("ÀÉÎ Straße ΣΑΣ")`, "àéî straße σασ", nil},
		{"LOWER(NextStep)", nil, nil},
		{"TEXT(4680)", "4680", nil},
		{"TEXT(Amount)", "4680", nil},
		{"TEXT(Probability)", "0.75", nil},
		{"TEXT(-12.5)", "-12.5", nil},
		{"TEXT(1 / 3)", "0.333333333", nil},
		{"TEXT(2 / 3)", "0.666666667", nil},
		{"TEXT(1000000000 * 1000000000)", "1000000000000000000", nil},
		{"TEXT(0.0000000001)", "0", nil},
		{"TEXT(-0.0000000001)", "0", nil},
		{"TEXT(0.1 + 0.2)", "0.3", nil},
		{"TEXT(CloseDate)", "2027-01-31", nil},
		{"TEXT(CreatedDate)", "2026-12-02 16:00:00Z", nil},
		{"TEXT(StageName)", "Proposal/Price Quote", nil},
		{`TEXT("as is")`, "as is", nil},
		{"TEXT(Discount_Percent__c)", nil, nil},
		{"TEXT(1 / 0)", nil, nil},
		{"TEXT(Renewal_Date__c)", nil, nil},
		{"TEXT(Account.Industry)", nil, nil},
		{"TEXT(NULL)", nil, nil},
		{`ISPICKVAL(StageName, "Proposal/Price Quote")`, true, nil},
		{`ISPICKVAL(Type, "New Business")`, true, nil},
		{`ISPICKVAL(Account.Industry, "")`, true, nil},
		{`ISPICKVAL(Account.Rating, "warm")`, false, nil},
		{`ISPICKVAL(Stage.Category, "open")`, true, nil},
		{`Account.Rating = "Warm"`, true, nil},
		{`TEXT(Account.Rating) = "Warm"`, true, nil},
		{`INCLUDES(Regions__c, "West")`, true, nil},
		{`INCLUDES(Regions__c, "Mountain")`, true, nil},
		{`INCLUDES(Regions__c, "East")`, false, nil},
		{`INCLUDES(Regions__c, "Wes")`, false, nil},
		{`INCLUDES(Regions__c, "West")`, false, map[string]any{"regions__c": nil}},
		{`INCLUDES($User.Roles, "sales")`, true, nil},
		{`INCLUDES($User.Roles, "admin")`, false, nil},
		{"ROUND(2.5, 0)", 3.0, nil},
		{"ROUND(-2.5, 0)", -3.0, nil},
		{"ROUND(1.005, 2)", 1.01, nil},
		{"ROUND(-1.005, 2)", -1.01, nil},
		{"ROUND(2.345, 2)", 2.35, nil},
		{"ROUND(1234, -2)", 1200.0, nil},
		{"ROUND(1250, -2)", 1300.0, nil},
		{"ROUND(0.123456789, 9)", 0.123456789, nil},
		{"ROUND(Amount / 7, 2)", 668.57, nil},
		{"ROUND(Discount_Percent__c, 2)", 0.0, nil},
		{"ROUND(1 / 0, 2)", 0.0, nil},
		{"TODAY()", "2026-12-05", nil},
		{"NOW()", "2026-12-05T18:30:00Z", nil},
		{"DATEVALUE(CreatedDate)", "2026-12-02", nil},
		{"DATEVALUE(CreatedDate)", "2026-12-02", map[string]any{"created_at": "2026-12-03T03:00:00Z"}},
		{`DATEVALUE("2026-12-05")`, "2026-12-05", nil},
		{`DATEVALUE("2026-02-30")`, nil, nil},
		{`DATEVALUE("12/05/2026")`, nil, nil},
		{`DATEVALUE("2026-12-05T00:00:00Z")`, nil, nil},
		{`DATEVALUE(" 2026-12-05")`, nil, nil},
		{"DATEVALUE(NextStep)", nil, nil},
		{"DATEVALUE(Account.Owner.Email)", nil, nil},
		{"DATEVALUE(CreatedDate)", nil, map[string]any{"created_at": nil}},
		{"DATE(2026, 2, 28)", "2026-02-28", nil},
		{"DATE(2026, 2, 30)", nil, nil},
		{"DATE(2024, 2, 29)", "2024-02-29", nil},
		{"DATE(2026.9, 12.5, 5.99)", "2026-12-05", nil},
		{"DATE(2026, 13, 1)", nil, nil},
		{"DATE(2026, 0, 1)", nil, nil},
		{"DATE(10000, 1, 1)", nil, nil},
		{"DATE(1 / 0, 1, 1)", "0000-01-01", nil},
		{"YEAR(CloseDate)", 2027.0, nil},
		{"MONTH(CloseDate)", 1.0, nil},
		{"DAY(CloseDate)", 31.0, nil},
		{"DAY(CloseDate + 1)", 1.0, nil},
		{"YEAR(Renewal_Date__c)", nil, nil},
		{"MONTH(DATEVALUE(CreatedDate))", 12.0, nil},
		{"ADDMONTHS(CloseDate, 1)", "2027-02-28", nil},
		{"ADDMONTHS(DATE(2027, 2, 28), 1)", "2027-03-31", nil},
		{"ADDMONTHS(DATE(2027, 1, 15), 1.9)", "2027-02-15", nil},
		{"ADDMONTHS(DATE(2027, 1, 15), -1.9)", "2026-12-15", nil},
		{"ADDMONTHS(DATE(2027, 3, 31), -1)", "2027-02-28", nil},
		{"ADDMONTHS(DATE(2027, 1, 30), 1)", "2027-02-28", nil},
		{"ADDMONTHS(DATE(2024, 1, 31), 1)", "2024-02-29", nil},
		{"ADDMONTHS(CloseDate, -12)", "2026-01-31", nil},
		{"ADDMONTHS(CloseDate, Discount_Percent__c)", "2027-01-31", nil},
		{"ADDMONTHS(CloseDate, 1000000)", nil, nil},
		{"ADDMONTHS(Renewal_Date__c, 1)", nil, nil},
		{"ADDMONTHS(CreatedDate, 1)", "2027-01-02T16:00:00Z", nil},
		{"ADDMONTHS(CreatedDate, 1)", "2026-04-01T15:00:00Z", map[string]any{"created_at": "2026-03-01T16:00:00Z"}},
		{"ADDMONTHS(CreatedDate, 1)", "2027-01-01T06:00:00Z", map[string]any{"created_at": "2026-12-01T06:00:00Z"}},
		{"ADDMONTHS(CreatedDate, 1)", nil, map[string]any{"created_at": nil}},
		{"$User.Name", "Ben Hale", nil},
		{"$user.email", "ben@northwind.example", nil},
		{"$User.Id", int64(2), nil},
		{"$User.Roles", "sales", nil},
	})
}

// ISNEW, ISCHANGED and PRIORVALUE, while a record is changed and while one is made.
func TestBeforeAndAfter(t *testing.T) {
	worksOut(t, anywhere, []answer{
		{"ISNEW()", false, nil},
		{"ISCHANGED(Amount)", true, nil},
		{"ISCHANGED(StageName)", true, nil},
		{"ISCHANGED(CloseDate)", false, nil},
		{"ISCHANGED(NextStep)", false, nil},
		{"ISCHANGED(NextStep)", false, map[string]any{"next_step": ""}},
		{"ISCHANGED(NextStep)", true, map[string]any{"next_step": "Call"}},
		{"ISCHANGED(Name)", false, nil},
		{"PRIORVALUE(Amount)", 4000.0, nil},
		{"PRIORVALUE(Probability)", 0.1, nil},
		{"PRIORVALUE(StageName)", "Prospecting", nil},
		{"PRIORVALUE(NextStep)", nil, nil},
		{`ISPICKVAL(PRIORVALUE(Type), "New Business")`, true, nil},
		{"Amount - PRIORVALUE(Amount)", 680.0, nil},
	})
	for src, want := range map[string]any{"ISNEW()": true, "ISCHANGED(Amount)": false, "PRIORVALUE(Amount)": 4680.0, "PRIORVALUE(StageName)": "Proposal/Price Quote"} {
		f, err := Parse(src, testCatalog, anywhere)
		if err != nil {
			t.Fatal(err)
		}
		on := record("opportunity", nil)
		on.New, on.Before = true, nil
		if got, err := f.Eval(on); err != nil || got != want {
			t.Errorf("made: %s: %#v %v, not %#v", src, got, err, want)
		}
		if _, err := f.SQL(func(Ref) string { return "x" }); err == nil {
			t.Errorf("%s has an SQL reading", src)
		}
	}
}

func TestRefusals(t *testing.T) {
	refuses(t, anywhere, map[string]string{
		"":                        "A formula needs something in it.",
		"  /* nothing */\n ":      "A formula needs something in it.",
		strings.Repeat("1", 5001): "A formula can be 5,000 characters at most.",
		`"abc`:                    "Character 1: this text has no closing quote.",
		`1 & 'abc\'`:              "Character 5: this text has no closing quote.",
		"1 /* x":                  "Character 3: this comment has no closing */.",
		"(1 + 2":                  "Character 1: this bracket is never closed.",
		"IF(TRUE, 1, 2":           "Character 3: this bracket is never closed.",
		"IF(TRUE, 1,)":            "Character 12: ) cannot come here.",
		"()":                      "Character 2: ) cannot come here.",
		"1 2":                     "Character 3: 2 cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, or the end.",
		"1)":                      "Character 2: ) cannot come here: no bracket before it is open.",
		"1.":                      "Character 2: . cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, or the end.",
		"1 < 2 < 3":               "Character 7: < cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.",
		"1 = 1 = 1":               "Character 7: = cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.",
		"(1 < 2 < 3)":             "Character 8: < cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.",
		"Amount *":                "Nothing follows *: put a value or a field after it, or take it away.",
		"IF(":                     "The formula stops too soon.",
		"Account.":                "The formula stops too soon.",
		"$User":                   "The formula stops too soon.",
		"$User.":                  "The formula stops too soon.",
		"Account.1":               "Opportunity has no field Account.",
		"1 ^ 2":                   "Character 3: ^ cannot be used in a formula.",
		"a | b":                   "Character 3: | cannot be used in a formula.",
		"#":                       "Character 1: # cannot be used in a formula.",
		"é":                       "Character 1: é cannot be used in a formula.",
		`"é" & ^`:                 "Character 7: ^ cannot be used in a formula.",
		"_x":                      "Character 1: _ cannot be used in a formula.",
		strings.Repeat("(", 101) + "1" + strings.Repeat(")", 101):       "The formula is nested too deeply.",
		strings.Repeat("NOT(", 101) + "TRUE" + strings.Repeat(")", 101): "The formula is nested too deeply.",
		"FOO(1)":                           "FOO is not a function here.",
		"abs(1)":                           "ABS is not a function here.",
		"TRUE()":                           "TRUE is not a function here.",
		"IF(TRUE, 1)":                      "IF takes 3 values, and this has 2.",
		"TODAY(1)":                         "TODAY takes no values, and this has 1.",
		"NOT()":                            "NOT takes 1 value, and this has 0.",
		"ISNULL(1, 2)":                     "ISNULL takes 1 value, and this has 2.",
		"AND()":                            "AND takes 1 value or more, and this has 0.",
		"OR()":                             "OR takes 1 value or more, and this has 0.",
		"CASE(1, 2, 3)":                    "CASE takes an even number of values, 4 or more, and this has 3.",
		"CASE(1, 2, 3, 4, 5)":              "CASE takes an even number of values, 4 or more, and this has 5.",
		"CASE(1, 2)":                       "CASE takes an even number of values, 4 or more, and this has 2.",
		"BLANKVALUE(1)":                    "BLANKVALUE takes 2 values, and this has 1.",
		"DATE(2026, 1)":                    "DATE takes 3 values, and this has 2.",
		"Foo":                              "Opportunity has no field Foo.",
		"Foo.Name":                         "Opportunity has no lookup Foo.",
		"Account.Foo":                      "Account has no field Foo.",
		"Account.Owner.Foo":                "User has no field Foo.",
		"Name.Foo":                         "Opportunity has no lookup Name.",
		"Project__c.Foo":                   "Project__c has no field Foo.",
		"Account.Parent.Owner.Name":        "Account.Parent.Owner.Name reaches too far: a formula follows two lookups at most.",
		`"a" * 2`:                          "* cannot be used between text and a number. TEXT() turns a number into text.",
		`1 & "a"`:                          "& cannot be used between a number and text. TEXT() turns a number into text.",
		`Amount = "4680"`:                  "= cannot be used between a number and text. TEXT() turns a number into text.",
		`-"a"`:                             "- cannot be used on text.",
		"!1":                               "! cannot be used on a number.",
		"-TRUE":                            "- cannot be used on yes or no.",
		"1 && TRUE":                        "&& cannot be used between a number and yes or no.",
		"TRUE || 'x'":                      "|| cannot be used between yes or no and text.",
		"TRUE < FALSE":                     "< cannot be used between yes or no and yes or no.",
		"OwnerId < OwnerId":                "< cannot be used between a record and a record.",
		"OwnerId = 2":                      "= cannot be used between a record and a number.",
		"OwnerId + 1":                      "+ cannot be used between a record and a number.",
		"CloseDate + CloseDate":            "+ cannot be used between a date and a date.",
		"1 + CloseDate":                    "+ cannot be used between a number and a date.",
		"CloseDate * 2":                    "* cannot be used between a date and a number.",
		"CloseDate = CreatedDate":          "= cannot be used between a date and a date and time. DATEVALUE() gives the day of a date and time.",
		"TODAY() - CreatedDate":            "- cannot be used between a date and a date and time. DATEVALUE() gives the day of a date and time.",
		"IF(1, 2, 3)":                      "IF: value 1 must be yes or no, and it is a number.",
		`IF(TRUE, 1, "a")`:                 "IF: its results must be one kind of value, and these are a number and text.",
		`CASE(Is_Priority__c, TRUE, 1, 0)`: "CASE: value 1 must be a number, text or a date, and it is yes or no.",
		`CASE(CreatedDate, NOW(), 1, 0)`:   "CASE: value 1 must be a number, text or a date, and it is a date and time.",
		`CASE(1, "a", 1, 0)`:               "CASE: value 2 must be a number, and it is text.",
		`CASE(1, 1, "a", 2)`:               "CASE: its results must be one kind of value, and these are text and a number.",
		`CASE(1, 1, 1, 2, "b", 0)`:         "CASE: its results must be one kind of value, and these are a number and text.",
		"BLANKVALUE(NextStep, 1)":          "BLANKVALUE: its results must be one kind of value, and these are text and a number.",
		"AND(TRUE, 1)":                     "AND: value 2 must be yes or no, and it is a number.",
		"NOT('x')":                         "NOT: value 1 must be yes or no, and it is text.",
		"LEN(1)":                           "LEN: value 1 must be text, and it is a number.",
		"LOWER(CloseDate)":                 "LOWER: value 1 must be text, and it is a date.",
		"CONTAINS(Name, 1)":                "CONTAINS: value 2 must be text, and it is a number.",
		"BEGINS(OwnerId, 'a')":             "BEGINS: value 1 must be text, and it is a record.",
		"TEXT(TRUE)":                       "TEXT: value 1 must be a number, text, a date or a date and time, and it is yes or no.",
		"TEXT(OwnerId)":                    "TEXT: value 1 must be a number, text, a date or a date and time, and it is a record.",
		"DATEVALUE(CloseDate)":             "DATEVALUE: value 1 must be a date and time or text, and it is a date.",
		"ADDMONTHS(1, 1)":                  "ADDMONTHS: value 1 must be a date or a date and time, and it is a number.",
		`ADDMONTHS(CloseDate, "1")`:        "ADDMONTHS: value 2 must be a number, and it is text.",
		`DATE(2026, "1", 1)`:               "DATE: value 2 must be a number, and it is text.",
		"YEAR(CreatedDate)":                "YEAR: value 1 must be a date, and it is a date and time.",
		"DAY(1)":                           "DAY: value 1 must be a date, and it is a number.",
		"ROUND('1', 2)":                    "ROUND: value 1 must be a number, and it is text.",
		`ISPICKVAL(Name, "x")`:             "ISPICKVAL needs a picklist field, then a value in quotes.",
		`ISPICKVAL(StageName, NextStep)`:   "ISPICKVAL needs a picklist field, then a value in quotes.",
		`ISPICKVAL(Regions__c, "West")`:    "ISPICKVAL needs a picklist field, then a value in quotes.",
		`ISPICKVAL(TEXT(Type), "x")`:       "ISPICKVAL needs a picklist field, then a value in quotes.",
		`ISPICKVAL(Type, NULL)`:            "ISPICKVAL needs a picklist field, then a value in quotes.",
		`INCLUDES(Type, "x")`:              "INCLUDES needs a multi-select picklist field, then a value in quotes.",
		`INCLUDES(Regions__c, Name)`:       "INCLUDES needs a multi-select picklist field, then a value in quotes.",
		`INCLUDES($User.Name, "x")`:        "INCLUDES needs a multi-select picklist field, then a value in quotes.",
		"ROUND(1, 10)":                     "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ROUND(1, -10)":                    "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ROUND(1, 1.5)":                    "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ROUND(1, Seats__c)":               "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ROUND(1, 1 + 1)":                  "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ROUND(1, --1)":                    "ROUND: its second value is a whole number from -9 to 9, written out.",
		"ISCHANGED(Account.Name)":          "ISCHANGED needs one of this record's own fields.",
		"ISCHANGED(Stage.Name)":            "ISCHANGED needs one of this record's own fields.",
		"PRIORVALUE(IsWon)":                "PRIORVALUE needs one of this record's own fields.",
		"ISCHANGED(1)":                     "ISCHANGED needs one of this record's own fields.",
		"PRIORVALUE($User.Id)":             "PRIORVALUE needs one of this record's own fields.",
		"$User.Phone":                      "$User.Phone is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.",
		"$Organization.Name":               "$Organization.Name is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.",
		"$Api.Session_ID":                  "$Api.Session_ID is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.",
	})
	refuses(t, Place{Object: "opportunity"}, map[string]string{
		"$User.Id = OwnerId":     "$User cannot be used here: nobody is signed in when this is worked out.",
		"ISNEW()":                "ISNEW can be used in a validation rule or a flow's condition, not here.",
		"ISCHANGED(Amount)":      "ISCHANGED can be used in a validation rule or a flow's condition, not here.",
		"1 + PRIORVALUE(Amount)": "PRIORVALUE can be used in a validation rule or a flow's condition, not here.",
	})
	refuses(t, Place{Object: "opportunity", Gives: Checkbox}, map[string]string{
		"Amount": "This formula gives a number, and here it must give yes or no.",
		"Name":   "This formula gives text, and here it must give yes or no.",
	})
	refuses(t, Place{Object: "opportunity", Gives: Date}, map[string]string{
		"CreatedDate": "This formula gives a date and time, and here it must give a date.",
		"OwnerId":     "This formula gives a record, and here it must give a date.",
	})
}

// A refusal's position is the character it is about, counted from 1.
// A field is named as people see it too: its label, written without its spaces.
func TestLabels(t *testing.T) {
	worksOut(t, anywhere, []answer{{"SeatsSold * 2", float64(80), nil}, {"seatssold = seats__c", true, nil}})
	refuses(t, anywhere, map[string]string{"SeatsSold * 0.8 +": "Nothing follows +: put a value or a field after it, or take it away.", "Seats": "Opportunity has no field Seats."})
}

func TestPositions(t *testing.T) {
	for src, pos := range map[string]int{
		"1 2": 3, "Foo": 1, "1 + Foo": 5, "1 + Account.Foo": 13, "IF(1, 2, 3)": 1, "é + Foo": 1, `"é" + Foo`: 7,
		"1 + \"a\"": 3, "Amount *": 8, "": 0, "(1": 1,
	} {
		_, err := Parse(src, testCatalog, anywhere)
		if e := err.(*Error); e.Pos != pos {
			t.Errorf("%q: position %d, not %d (%s)", src, e.Pos, pos, e.Text)
		}
	}
}

func TestEmptyPlaceTypes(t *testing.T) {
	for src, want := range map[string]Type{"NULL": Text, "1": Number, "IF(TRUE, NULL, NULL)": Text, "CloseDate": Date, "OwnerId": ID} {
		f, err := Parse(src, testCatalog, Place{Object: "opportunity"})
		if err != nil || f.Gives() != want {
			t.Errorf("%s gives %v %v, not %v", src, f.Gives(), err, want)
		}
	}
	f, _ := Parse("NULL", testCatalog, Place{Object: "opportunity", Gives: Date})
	if f.Gives() != Date {
		t.Errorf("NULL where a date is needed gives %v", f.Gives())
	}
}

// formulaCatalog is the test catalog with formula fields of a customer's own on the opportunity.
func formulaCatalog(fields ...Field) catalog {
	c := catalog{}
	for k, v := range testCatalog {
		c[k] = v
	}
	c["opportunity"] = append(slices.Clone(c["opportunity"]), fields...)
	return c
}

func TestFormulaFields(t *testing.T) {
	ff := func(name string, ty Type, src string) Field {
		return Field{Name: name, Custom: true, Type: ty, Formula: src}
	}
	big := []string{}
	for range 40 {
		big = append(big, "big2__c")
	}
	c := formulaCatalog(
		ff("margin__c", Number, "Amount * 0.2"), ff("double_margin__c", Number, "Margin__c * 2"),
		ff("a__c", Number, "b__c + 1"), ff("b__c", Number, "a__c"), ff("self__c", Number, "self__c"),
		ff("f1__c", Number, "f2__c"), ff("f2__c", Number, "f3__c"), ff("f3__c", Number, "f4__c"),
		ff("f4__c", Number, "f5__c"), ff("f5__c", Number, "f6__c"), ff("f6__c", Number, "1"),
		ff("g1__c", Number, "f3__c"),
		ff("broken__c", Number, "Amount +"), ff("wrong__c", Number, "Name"), ff("gone__c", Number, "Old_Field__c"),
		ff("who__c", Text, "$User.Name"), ff("calls_broken__c", Number, "broken__c + 1"),
		ff("big1__c", Number, strings.Join(big, " + ")), ff("big2__c", Number, strings.Join(slices.Repeat([]string{"Amount"}, 200), " + ")),
	)
	for src, want := range map[string]any{"Double_Margin__c": 1872.0, "margin__c + 1": 937.0, "g1__c": 1.0, "Account.Owner.Name & ''": "Ben Hale"} {
		f, err := Parse(src, c, anywhere)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got, err := f.Eval(record("opportunity", nil)); err != nil || got != want {
			t.Errorf("%s: %#v %v, not %#v", src, got, err, want)
		}
	}
	for src, want := range map[string]string{
		// As b__c's formula, a__c, is saved: a__c reads b__c, which is this one.
		"a__c":            "a__c is worked out from this one, so this formula cannot read it.",
		"1 + self__c":     "self__c is worked out from this one, so this formula cannot read it.",
		"f1__c":           "Formula fields can build on one another five deep at most.",
		"broken__c":       "broken__c is a formula that no longer works: Nothing follows +: put a value or a field after it, or take it away.",
		"calls_broken__c": "calls_broken__c is a formula that no longer works: broken__c is a formula that no longer works: Nothing follows +: put a value or a field after it, or take it away.",
		"wrong__c":        "wrong__c is a formula that no longer works: This formula gives text, and here it must give a number.",
		"gone__c":         "gone__c is a formula that no longer works: Opportunity has no field Old_Field__c.",
		"big1__c":         "This formula is too large once the formula fields it reads are put in place.",
	} {
		_, err := Parse(src, c, anywhere)
		if err == nil || err.Error() != want {
			t.Errorf("%s: %v, not %q", src, err, want)
		}
	}
	if _, err := Parse("who__c", c, Place{Object: "opportunity"}); err == nil || err.Error() != "who__c is a formula that no longer works: $User cannot be used here: nobody is signed in when this is worked out." {
		t.Errorf("a formula field reading $User where nobody is there: %v", err)
	}
	if e := mustRefuse(t, "1 + self__c", c); e.Pos != 5 {
		t.Errorf("a formula field's refusal is about character %d, not where it is named", e.Pos)
	}
}

func mustRefuse(t *testing.T, src string, c Catalog) *Error {
	_, err := Parse(src, c, anywhere)
	if err == nil {
		t.Fatalf("%s was taken", src)
	}
	return err.(*Error)
}

func TestReadsAndNames(t *testing.T) {
	refs := func(rs []Ref) (s []string) {
		for _, r := range rs {
			s = append(s, r.Object+":"+r.String())
		}
		return s
	}
	for _, c := range []struct {
		object, src string
		reads       []string
		names       []string // object:path.field=written
	}{
		{"opportunity", "Account.Owner.Name & StageName", []string{"user:account_id.owner_id.name", "stage:stage_id.name"},
			[]string{"opportunity:account_id=Account", "account:account_id.owner_id=Owner", "user:account_id.owner_id.name=Name", "opportunity:stage_id=StageName"}},
		{"opportunity", "Amount + amount * AMOUNT", []string{"opportunity:amount"},
			[]string{"opportunity:amount=Amount", "opportunity:amount=amount", "opportunity:amount=AMOUNT"}},
		{"opportunity", "IsWon", []string{"stage:stage_id.category"}, []string{"opportunity:is_won=IsWon"}},
		{"opportunity", "Stage.Category", []string{"stage:stage_id.category"}, []string{"opportunity:stage_id=Stage", "stage:stage_id.category=Category"}},
		{"opportunity", "ISCHANGED(StageName) && PRIORVALUE(Amount) > 0", []string{"opportunity:stage_id", "opportunity:amount"},
			[]string{"opportunity:stage_id=StageName", "opportunity:amount=Amount"}},
		{"opportunity", "IF(ISBLANK(AccountId), 0, Account.AnnualRevenue)", []string{"opportunity:account_id", "account:account_id.annual_revenue"},
			[]string{"opportunity:account_id=AccountId", "opportunity:account_id=Account", "account:account_id.annual_revenue=AnnualRevenue"}},
		{"opportunity", "$User.Id = OwnerId && TODAY() > CloseDate", []string{"opportunity:owner_id", "opportunity:close_date"},
			[]string{"opportunity:owner_id=OwnerId", "opportunity:close_date=CloseDate"}},
		{"opportunity_line_item", "Opportunity.IsWon || Opportunity.Account.Name = ''", []string{"stage:opportunity_id.stage_id.category", "account:opportunity_id.account_id.name"},
			[]string{"opportunity_line_item:opportunity_id=Opportunity", "opportunity:opportunity_id.is_won=IsWon",
				"opportunity_line_item:opportunity_id=Opportunity", "opportunity:opportunity_id.account_id=Account", "account:opportunity_id.account_id.name=Name"}},
		{"lead", "Name", []string{"lead:last_name", "lead:first_name", "lead:email"}, []string{"lead:name=Name"}},
		{"opportunity", "Project__r.Name & LastModifiedBy.Name", []string{"project__c:project__c.name", "user:updated_by.name"},
			[]string{"opportunity:project__c=Project__r", "project__c:project__c.name=Name", "opportunity:updated_by=LastModifiedBy", "user:updated_by.name=Name"}},
	} {
		at := anywhere
		at.Object = c.object
		f, err := Parse(c.src, testCatalog, at)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := refs(f.Reads()); !slices.Equal(got, c.reads) {
			t.Errorf("%s reads %v, not %v", c.src, got, c.reads)
		}
		var names []string
		for _, n := range f.Names() {
			names = append(names, n.Object+":"+n.String()+"="+c.src[n.Pos:n.End])
		}
		if !slices.Equal(names, c.names) {
			t.Errorf("%s names %v, not %v", c.src, names, c.names)
		}
	}
	if s := (Ref{Path: []string{"opportunity_id", "account_id"}, Object: "account", Field: "name"}).String(); s != "opportunity_id.account_id.name" {
		t.Errorf("a Ref says %q", s)
	}
}

// Eval asks only for what the chosen branches need.
func TestAsksOnlyWhatItNeeds(t *testing.T) {
	for _, src := range []string{
		"IF(ISBLANK(AccountId), 0, Account.AnnualRevenue)",
		"FALSE && Account.AnnualRevenue > 0",
		"TRUE || Account.AnnualRevenue > 0",
		"AND(ISBLANK(AccountId), FALSE, Account.AnnualRevenue > 0)",
		"OR(NOT(ISBLANK(AccountId)), TRUE, Account.AnnualRevenue > 0)",
		"CASE(1, 1, 2, Account.AnnualRevenue)",
		"CASE(2, 1, Account.AnnualRevenue, 2)",
		"BLANKVALUE(1, Account.AnnualRevenue)",
	} {
		f, err := Parse(src, testCatalog, anywhere)
		if err != nil {
			t.Fatal(err)
		}
		on := record("opportunity", map[string]any{"account_id": nil})
		value := on.Value
		on.Value = func(r Ref) (any, error) {
			if r.Field == "annual_revenue" {
				t.Errorf("%s asked for %s", src, r)
			}
			return value(r)
		}
		if _, err := f.Eval(on); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestStoredValues(t *testing.T) {
	for src, v := range map[string]any{
		"Amount": "468000", "Name": int64(1), "CloseDate": "31/01/2027", "CreatedDate": "2026-12-02 16:00:00",
		"Is_Priority__c": "yes", "OwnerId": 2.0, "Seats__c": []byte("40"), "Renewal_Date__c": true,
	} {
		f, err := Parse(src, testCatalog, anywhere)
		if err != nil {
			t.Fatal(err)
		}
		ref := f.Reads()[0].String()
		if _, err := f.Eval(record("opportunity", map[string]any{ref: v})); err == nil || !strings.Contains(err.Error(), ref) {
			t.Errorf("%s holding %#v: %v", src, v, err)
		}
	}
	f, _ := Parse("ISCHANGED(Seats__c)", testCatalog, anywhere)
	if _, err := f.Eval(record("opportunity", map[string]any{"seats__c": []byte("40")})); err == nil {
		t.Error("ISCHANGED took a stored []byte")
	}
	failing := errors.New("the database is gone")
	f, _ = Parse("Amount", testCatalog, anywhere)
	on := record("opportunity", nil)
	on.Value = func(Ref) (any, error) { return nil, failing }
	if _, err := f.Eval(on); err != failing {
		t.Errorf("Value's own error came back as %v", err)
	}
	// A floating-point currency is taken too; a percent stored 12.5 reads 0.125.
	worksOut(t, anywhere, []answer{{"Amount", 4680.5, map[string]any{"amount": 468050.0}}, {"Probability", 0.125, map[string]any{"probability": 12.5}}})
}

// TODAY and DATEVALUE are the company's day; NOW is the moment, to the second.
func TestTimeZone(t *testing.T) {
	cases := []struct {
		src, now, zone, want string
	}{
		{"TODAY()", "2026-12-06T03:00:00Z", "America/Denver", "2026-12-05"},
		{"TODAY()", "2026-12-06T07:00:00Z", "America/Denver", "2026-12-06"},
		{"TODAY()", "2026-12-05T23:30:00Z", "Asia/Tokyo", "2026-12-06"},
		{"NOW()", "2026-12-05T18:30:00Z", "Asia/Tokyo", "2026-12-05T18:30:00Z"},
		{"DATEVALUE(CreatedDate)", "2026-12-05T18:30:00Z", "Asia/Tokyo", "2026-12-03"},
		{"DATEVALUE(CreatedDate)", "2026-12-05T18:30:00Z", "UTC", "2026-12-02"},
	}
	for _, c := range cases {
		f, _ := Parse(c.src, testCatalog, anywhere)
		on := record("opportunity", nil)
		on.Now, _ = time.Parse(time.RFC3339Nano, c.now)
		on.Now = on.Now.Add(400 * time.Millisecond)
		on.Zone, _ = time.LoadLocation(c.zone)
		if got, _ := f.Eval(on); got != c.want {
			t.Errorf("%s at %s in %s: %v, not %s", c.src, c.now, c.zone, got, c.want)
		}
	}
}

func TestNobodySignedIn(t *testing.T) {
	for src, want := range map[string]any{"$User.Id": nil, "$User.Name": nil, "ISBLANK($User.Email)": true, `INCLUDES($User.Roles, "admin")`: false, "OwnerId = $User.Id": false} {
		f, _ := Parse(src, testCatalog, anywhere)
		on := record("opportunity", nil)
		on.User = nil
		if got, err := f.Eval(on); err != nil || got != want {
			t.Errorf("%s with nobody: %#v %v", src, got, err)
		}
		if got, _ := sqlReading(t, f, "opportunity", nil, nil); got != want {
			t.Errorf("%s with nobody, in SQL: %#v", src, got)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	f, _ := Parse(`IF(ISPICKVAL(StageName, "Closed Won"), Amount * 0.02, ROUND(Amount / 7, 2))`, testCatalog, anywhere)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				if got, err := f.Eval(record("opportunity", nil)); err != nil || got != 668.57 {
					t.Errorf("%v %v", got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestWhole(t *testing.T) {
	register()
	held := map[string]string{"Impact": "4.0", "Effort": "NULL", "Reach": "0.0"}
	fields := formulaCatalog(Field{Name: "Impact", Type: Number}, Field{Name: "Effort", Type: Number}, Field{Name: "Reach", Type: Number})
	for text, want := range map[string]any{
		"Impact * 2 - Effort":                          nil,
		"ROUND(Impact / Effort, 1)":                    nil,
		"Impact + Reach":                               4.0,
		"Impact * BLANKVALUE(Effort, 100) / 100":       4.0,
		"IF(ISBLANK(Effort), 1, Impact / Effort)":      1.0,
		"IF(Effort > 1, 1, 2)":                         2.0,
		"IF(NOT(Effort = 0), 1, 2) + IF(Impact>1,1,0)": 2.0,
	} {
		f, err := Parse(text, fields, Place{Object: "opportunity", Gives: Number})
		if err != nil {
			t.Fatal(text, err)
		}
		x, err := f.Whole(func(r Ref) string { return held[r.Field] })
		if err != nil {
			t.Fatal(err)
		}
		var got any
		if err := testDB(t).QueryRow("SELECT " + x).Scan(&got); err != nil || normal(Number, got) != want {
			t.Errorf("%s comes to %v (%v); want %v", text, got, err, want)
		}
	}
}
