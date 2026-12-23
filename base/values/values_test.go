package values

import (
	"encoding/json"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/days"
)

type record map[string]any

func (r record) Get(name string) (any, bool) {
	value, known := r[name]
	return value, known
}

func (r record) String() string { return r["name"].(string) }

func TestValues(t *testing.T) {
	t.Parallel()
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	at := func(text string) time.Time {
		moment, err := time.ParseInLocation("2006-01-02 15:04", text, warsaw)
		if err != nil {
			t.Fatal(err)
		}
		return moment.UTC()
	}
	var answered any
	if err := json.Unmarshal([]byte(`{"build": {"ok": true, "tests": [3, 4]}}`), &answered); err != nil {
		t.Fatal(err)
	}
	ann := record{"name": "Ann", "displayName": "Ann Nowak"}
	from := record{
		"now": at("2026-03-31 15:05"),
		"issue": record{
			"name": "PAY-12", "key": "PAY-12", "summary": " Round the total up ", "Story Points": 5, "assignee": ann, "reporter": nil,
			"created": at("2026-01-31 09:30"), "duedate": Day{at("2026-04-03 00:00").In(warsaw)}, "comments": []any{}, "labels": []any{"api", "web", "api"},
			"components": []any{record{"name": "Api", "lead": ann}, record{"name": "Web", "lead": nil}},
		},
		"lookupIssues": []any{
			record{"name": "PAY-1", "key": "PAY-1", "summary": "Pay", "Story Points": 0.1},
			record{"name": "PAY-2", "key": "PAY-2", "summary": "Pay {{late}}", "Story Points": 0.2},
		},
		"webResponse": record{"name": "", "body": answered},
	}
	w := New(days.New(warsaw, time.Monday, []time.Weekday{1, 2, 3, 4, 5}, []time.Time{at("2026-04-06 12:00")}), func(english string) string {
		return strings.Replace(english, "March", "marca", 1)
	})

	for text, want := range map[string]string{
		"{{issue.key}}:{{ issue.summary.trim() }}":                                                                                          "PAY-12:Round the total up",
		"{{issue.fields.assignee.displayName}} {{issue.assignee}}":                                                                          "Ann Nowak Ann",
		"{{issue.reporter.displayName}}{{issue.reporter.displayName|\"nobody\"}}":                                                           "nobody",
		"{{issue.reporter|issue.assignee.displayName.substringBefore(\" \")}}":                                                              "Ann",
		"{\"a\":{\"b\":{{issue.Story Points}}}} {{{issue.key}}}":                                                                            `{"a":{"b":5}} {PAY-12}`,
		"{{#lookupIssues}}{{key}} {{summary}}{{^last}}\n{{/}}{{/}}":                                                                         "PAY-1 Pay\nPAY-2 Pay {{late}}",
		"{{#lookupIssues}}{{index.plus(1)}} of {{lookupIssues.size}} in {{issue.key}} {{/}}":                                                "1 of 2 in PAY-12 2 of 2 in PAY-12 ",
		"{{#issue.labels.distinct}}[{{.}}]{{/}}{{^issue.comments}}, no comment{{/}}":                                                        "[api][web], no comment",
		"{{#issue.assignee}}{{displayName}}{{/}}{{#issue.reporter}}{{displayName}}{{/}}":                                                    "Ann Nowak",
		"{{issue.components.name}}; {{issue.components.lead.displayName.join(\"/\")}}":                                                      "Api, Web; Ann Nowak",
		"{{issue.labels.size}} {{issue.labels.contains(\"web\")}} {{issue.comments.isEmpty}}":                                               "3 true true",
		"{{lookupIssues.Story Points.sum}} {{lookupIssues.Story Points.average.round(1)}}":                                                  "0.3 0.2",
		"{{lookupIssues.first.key}} {{lookupIssues.get(1).key}} {{lookupIssues.last.summary}}":                                              "PAY-1 PAY-2 Pay {{late}}",
		"{{webResponse.body.build.ok}} {{webResponse.body.build.tests.max}}":                                                                "true 4",
		"{{issue.key.toLowerCase().replace(\"-\", \"_\").leftPad(8, \"0\")}}":                                                               "00pay_12",
		"{{issue.key.match(\"(\\d+)\").asNumber.multiply(2)}} {{issue.key.substring(0, 3)}}":                                                "24 PAY",
		"{{issue.key.replaceAll(\"([A-Z]+)-(\\d+)\", \"$2x$1\")}} {{issue.key.right(2)}}":                                                   "12xPAY 12",
		"{{issue.summary.trim.abbreviate(9)}} {{issue.summary.substringBetween(\"the \", \" \")}}":                                          "Round ... total",
		"{{issue.Story Points.multiply(1234.5).format(\"#,##0.00\")}} {{issue.Story Points.divide(2).format(\"0.##\")}}":                    "6,172.50 2.5",
		"{{now}} {{now.jiraDate}} {{now.shortDateTime}}":                                                                                    "2026-03-31T15:05:00.0+0200 2026-03-31 3/31/26 3:05 PM",
		"{{now.format(\"d MMMM yyyy 'at' HH:mm XXX\")}} {{now.convertToTimeZone(\"Asia/Tokyo\").format(\"EEE HH:mm\")}}":                    "31 marca 2026 at 15:05 +02:00 Tue 22:05",
		"{{issue.duedate}} {{issue.duedate.plusDays(1)}} {{issue.duedate.plusBusinessDays(1)}}":                                             "2026-04-03 2026-04-04 2026-04-07",
		"{{issue.created.plusMonths(1).jqlDate}} {{issue.created.minusWeeks(1).jqlDateTime}}":                                               "2026-02-28 2026-01-24 09:30",
		"{{now.endOfMonth.jiraDate}} {{now.withDayOfMonth(1).toBusinessDayBackwards.jiraDate}} {{now.withNextDayOfWeek(\"TUE\").jiraDate}}": "2026-03-31 2026-02-27 2026-04-07",
		"{{issue.created.diff(now).days}} {{issue.created.diff(now).businessDays}} {{issue.duedate.isAfter(now)}}":                          "59 41 true",

		"{{issue.sumary}} on":                                                 " on !no_value sumary",
		"{{issue.key.rot13()}}{{issue.key.x}}":                                " !no_function rot13 !no_value x",
		"{{now.format(\"ddd bb\")}}":                                          " !no_function format",
		"{{issue.Story Points.divide(0)}}":                                    " !no_function divide",
		"{{issue.created.diff(now)}}":                                         " !no_value diff",
		"{{#=}}1 + {{issue.Story Points}}{{/}}":                               " !formula ",
		"{{#if(equals(issue.key, \"PAY-12\"))}}yes{{issue.no}}{{/}}":          " !no_function if",
		"{{#issue.labels}}{{x}}{{.}}":                                         "apiwebapi !malformed  !no_value x",
		"a {{issue.key":                                                       "a {{issue.key !malformed ",
		"{{/}}{{}}{{issue..key}}":                                             " !malformed  !malformed  !malformed ",
		strings.Repeat("{{#issue.labels}}", 12) + strings.Repeat("{{/}}", 12): " !too_long ",
	} {
		got, unread := w.Fill(text, from)
		for _, u := range unread {
			got += " !" + string(u.Why) + " " + u.Name
		}
		if got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
}

// However little a text takes to write, what comes of it has an end, in memory and in time.
func TestATextHasAnEnd(t *testing.T) {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(128 << 20))
	long := strings.Repeat("a", 90_000)
	many := make([]any, 5_000)
	for i := range many {
		many[i] = strings.Repeat("b", 100)
	}
	from := record{"name": "x", "a": "a", "long": long, "many": many, "body": strings.Repeat("c", 3*Most), "n": 5.0, "now": time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)}
	times := func(n int, one string) string { return strings.Repeat(one, n) }
	for what, x := range map[string]struct{ text, want string }{
		"replaces of replaces":           {"{{a" + times(11, `.replace("a", "aaaaaaaaaa")`) + ".length}}", " !too_long"},
		"a long one in a long one":       {`{{long.replace("a", long).length}}`, " !too_long"},
		"by a pattern":                   {`{{long.replaceAll("a", long).length}}`, " !too_long"},
		"by its own groups":              {`{{long.replaceAll("(a+)", "` + times(500, "$1") + `").length}}`, " !too_long"},
		"put after itself":               {"{{long" + times(12, ".concat(long)") + ".length}}", " !too_long"},
		"written for the web, again":     {`{{long.replace("aaaa", "<").` + strings.TrimSuffix(times(9, "htmlEncode()."), ".") + ".length}}", " !too_long"},
		"padded with a long one":         {`{{a.leftPad(1000, long).length}} {{a.rightPad(1000000000, "xy").length}}`, "1000 1000"},
		"a list taken apart":             {`{{long.split("").size}} {{body.split("").size}}`, "90000  !too_long"},
		"each of a list":                 {`{{many.replace("b", "` + times(5, "b") + `").size}}`, " !too_long"},
		"a list with a long one between": {"{{many.join(long).length}}", " !too_long"},
		"every match":                    {`{{long.match("(` + times(20, "()") + `a)").size}}`, " !too_long"},
		"a pattern without an end":       {`{{long.match("` + times(400, "a?a?") + `")}}`, " !no_function"},
		"a number's pattern":             {`{{n.format("` + times(60_000, "0") + `,0")}}`, " !no_function"},
		"business days one by one":       {"{{now.plusBusinessDays(2000000000).isAfter(now)}}", "true"},
		"what is written":                {"{{#many}}{{long}}{{/}}", times(11, long) + " !too_long"},
		"what stands between":            {"{{#many}}" + times(1_000, "x") + "{{/}}", times(TextMost, "x") + " !too_long"},
		"much work and little to show":   {"{{#many}}{{long.reverse.length}}{{/}}", times(74, "90000") + " !too_long"},
		"rounds with nothing in them":    {times(60, "{{#many}}"), " !too_long"},
		"a pattern sought again":         {`{{#many}}{{long.match("(z|z?z)+$").size}}{{/}}`, times(47, "0") + " !too_long"},
		"calls in one another":           {"{{a" + times(3_000_000, ".x(a") + "}}", " !malformed"},
		"blocks in one another":          {times(100_000, "{{#a}}"), " !too_long"},

		"a long one as it is":         {"{{body.length}} {{body.trim.length}} {{body.left(3)}}", "300000 300000 ccc"},
		"a long one with other words": {`{{body.replace("c", "d").length}}`, "300000"},
		"a list of much":              {`{{many.join(", ").length}} {{many.distinct}}`, "509998 " + times(100, "b")},
		"no pattern's match":          {`{{a.replaceAll("x*", "-")}} {{a.match("(b)|a").length}}`, "-a- 0"},
	} {
		got, unread := New(days.New(time.UTC, time.Monday, []time.Weekday{1, 2, 3, 4, 5}, nil), strings.ToLower).Fill(x.text, from)
		if len(unread) > 0 {
			got += " !" + string(unread[0].Why)
		}
		if got != x.want {
			t.Errorf("%s: %d characters, %.80q ... %.40q; want %.80q", what, len(got), got, got[max(0, len(got)-40):], x.want)
		}
	}
	w := New(days.New(time.UTC, time.Monday, []time.Weekday{1}, nil), strings.ToLower)
	f := &fill{Writer: w, parser: &parser{}, left: 1_000}
	if f.each(node{}, many, nil); f.left != 0 {
		t.Errorf("%d rounds with nothing in them count as %d", len(many), 1_000-f.left)
	}
	var made runtime.MemStats
	if runtime.ReadMemStats(&made); made.Sys > 1<<30 {
		t.Errorf("it took %d MB of the machine", made.Sys>>20)
	}
}
