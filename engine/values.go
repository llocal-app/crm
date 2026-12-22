package engine

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	EmailForm = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phoneForm = regexp.MustCompile(`^[0-9+()\-. /x#*]*[0-9][0-9+()\-. /x#*]*$`)
)

// parse turns what was sent for a field into what is stored: an int64, a float64, a string
// or nil for blank. A refusal is a sentence about the field. loose is for a filter's value,
// which need not be on a picklist's list.
func (c *Catalog) parse(f *Field, raw any, loose bool) (any, error) {
	if n, ok := raw.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			raw = i
		} else if x, err := n.Float64(); err == nil {
			raw = x
		}
	}
	switch v := raw.(type) {
	case int:
		raw = int64(v)
	case string:
		if raw = strings.TrimSpace(v); raw == "" {
			raw = nil
		}
	}
	as := f.As()
	if raw == nil {
		if as == "checkbox" {
			return int64(0), nil
		}
		return nil, nil
	}
	bad := func(want string) (any, error) { return nil, Refuse(400, "%s %s.", f.Label, want) }
	text, isText := raw.(string)
	whole := func() (int64, bool) {
		switch v := raw.(type) {
		case int64:
			return v, true
		case float64:
			return int64(v), v == math.Trunc(v) && math.Abs(v) < math.MaxInt64
		}
		i, err := strconv.ParseInt(text, 10, 64)
		return i, err == nil
	}
	switch as {
	case "checkbox":
		switch raw {
		case true, int64(1), "true", "1":
			return int64(1), nil
		case false, int64(0), "false", "0":
			return int64(0), nil
		}
		return bad("is yes or no: true or false")
	case "number", "percent":
		var x float64
		switch v := raw.(type) {
		case int64:
			x = float64(v)
		case float64:
			x = v
		default:
			var err error
			if x, err = strconv.ParseFloat(text, 64); err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return bad("must be a number")
			}
		}
		if f.Scale != nil {
			p := math.Pow10(int(*f.Scale))
			if x = math.Round(x*p) / p; *f.Scale == 0 {
				return int64(x), nil
			}
		}
		return x, nil
	case "currency":
		if i, ok := whole(); ok {
			return i, nil
		}
		return bad("is money, counted in the currency's smallest unit: a whole number, 1250 for 12.50")
	case "lookup", "stage":
		if i, ok := whole(); ok {
			return i, nil
		}
		return bad("must be the id of a record")
	case "date":
		if _, err := time.Parse(time.DateOnly, text); err != nil {
			return bad("must be a day, like 2026-12-05")
		}
		return text, nil
	case "datetime":
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return bad("must be a time, like 2026-12-05T15:04:05Z")
		}
		return t.UTC().Format(Stamp), nil
	case "multi_picklist":
		var chosen []string
		if list, ok := raw.([]any); ok {
			for _, v := range list {
				chosen = append(chosen, fmt.Sprint(v))
			}
		} else {
			chosen = strings.Split(fmt.Sprint(raw), ";")
		}
		var values []string
		for _, one := range chosen {
			v, ok := f.PickValue(strings.TrimSpace(one), loose)
			if !ok {
				return bad("can be any of: " + f.offered())
			}
			values = append(values, v)
		}
		if len(f.Values) > 0 {
			slices.SortFunc(values, func(a, b string) int {
				at := func(v string) int { return slices.IndexFunc(f.Values, func(x Value) bool { return x.Value == v }) }
				return at(a) - at(b)
			})
		}
		if len(values) == 0 {
			return nil, nil
		}
		return strings.Join(slices.Compact(values), ";"), nil
	case "picklist":
		v, ok := f.PickValue(fmt.Sprint(raw), loose)
		if !ok {
			return bad("must be one of: " + f.offered())
		}
		return v, nil
	}
	if !isText {
		text = fmt.Sprint(raw)
	}
	if loose {
		return text, nil
	}
	switch f.Type {
	case "email":
		if text = strings.ToLower(text); !EmailForm.MatchString(text) {
			return bad("must be an email address, like dana@acme.example")
		}
	case "phone":
		if !phoneForm.MatchString(text) {
			return bad("must be a phone number")
		}
	case "url":
		if !strings.Contains(text, "://") {
			text = "https://" + text
		}
		if u, err := url.Parse(text); err != nil || u.Scheme != "http" && u.Scheme != "https" || !strings.Contains(u.Host, ".") {
			return bad("must be a web address, like https://acme.example")
		}
	case "rich_text":
		text = Sanitize(text)
		fallthrough
	case "long_text":
		if utf8.RuneCountInString(text) > 131072 {
			return bad("can be 131,072 characters at most")
		}
	default:
		most := int(f.Length)
		if most == 0 {
			most = 255
		}
		if utf8.RuneCountInString(text) > most {
			return bad(fmt.Sprintf("can be %d characters at most", most))
		}
	}
	return text, nil
}

// value is parse, where a stage may also be given by its name, as people and agents know it.
func (c *Catalog) Value(f *Field, raw any, loose bool) (any, error) {
	if text, ok := raw.(string); ok && f.Type == "stage" {
		for _, st := range c.StageByID {
			if c.ByName[st.Pipeline.Object].byName[f.Name] == f && strings.EqualFold(st.Name, strings.TrimSpace(text)) {
				raw = st.ID
			}
		}
	}
	return c.parse(f, raw, loose)
}

// pick finds a picklist value by its value or, as people and agents write it, its label.
// A list with no values yet takes whatever is given.
func (f *Field) PickValue(text string, loose bool) (string, bool) {
	if loose || len(f.Values) == 0 {
		return text, text != ""
	}
	for _, v := range f.Values {
		if v.Active && (v.Value == text || strings.EqualFold(v.Label, text) || strings.EqualFold(v.Value, text)) {
			return v.Value, true
		}
	}
	return "", false
}

// rank is a picklist value's place in its list, which runs up as a case's priorities do, from
// Low to Urgent; nothing stands where the list's default does, and a value not listed lowest.
func (f *Field) Rank(v any) int {
	for i, x := range f.Values {
		if v != nil && x.Value == Str(v) || v == nil && x.Default {
			return i
		}
	}
	return -1
}

// unoffered is the first of a dependent picklist's stored values that is not offered while
// its controlling field holds ctl: a value is offered for the controlling values in its When,
// or always when it has none.
func (f *Field) unoffered(stored, ctl any) string {
	for _, chosen := range strings.Split(Str(stored), ";") {
		for _, v := range f.Values {
			if v.Value == chosen && len(v.When) > 0 && !slices.Contains(v.When, Str(ctl)) {
				return chosen
			}
		}
	}
	return ""
}

func (f *Field) offered() string {
	var labels []string
	for _, v := range f.Values {
		if v.Active && len(labels) < 20 {
			labels = append(labels, v.Value)
		}
	}
	return strings.Join(labels, ", ")
}

// shown is a stored value as the API gives it: a checkbox as true or false, a multi-select
// as a list, everything else as it is kept (money in the currency's smallest unit).
func Shown(f *Field, v any) any {
	switch f.As() {
	case "checkbox":
		return v != nil && v != int64(0)
	case "multi_picklist":
		if s, ok := v.(string); ok {
			return strings.Split(s, ";")
		}
	}
	return v
}

// same says two stored values are one: 5 and 5.0 are.
func Same(a, b any) bool {
	x, isX := a.(int64)
	y, isY := b.(int64)
	if fa, ok := a.(float64); ok && isY {
		return fa == float64(y)
	}
	if fb, ok := b.(float64); ok && isX {
		return fb == float64(x)
	}
	return a == b
}

// kept is a stored value as field history keeps it.
func kept(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// days is the span of days a word in a filter stands for, in the company's time zone:
// today, this_month, last_7_days. It runs from the first moment to the moment after the last.
func (c *Catalog) days(token string, now time.Time) (from, to time.Time, ok bool) {
	y, m, d := now.In(c.zone).Date()
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, c.zone) }
	// The company's quarters and year start in its fiscal month: a year starting in February
	// has its first quarter February to April, and is named for the year it starts in.
	// The calendar's quarters and year stand beside them, and the fiscal ones also answer to
	// Salesforce's names for them.
	fiscal := time.Month(c.Company.FiscalMonth)
	today, week, quarter, calendar := day(y, m, d), day(y, m, d-int(now.In(c.zone).Weekday())), m-(m-fiscal+12)%3, m-(m-1)%3
	fy := y
	if m < fiscal {
		fy--
	}
	token = strings.Replace(token, "_fiscal_", "_", 1)
	var n int
	switch {
	case fmtScan(token, "last_%d_days", &n):
		return today.AddDate(0, 0, -n), today.AddDate(0, 0, 1), true
	case fmtScan(token, "next_%d_days", &n):
		return today, today.AddDate(0, 0, n+1), true
	}
	// A day as a person writes it is that day, for a time as for a date.
	if at, err := time.ParseInLocation(time.DateOnly, token, c.zone); err == nil {
		return at, at.AddDate(0, 0, 1), true
	}
	span, ok := map[string][2]time.Time{
		"today": {today, today.AddDate(0, 0, 1)}, "yesterday": {today.AddDate(0, 0, -1), today}, "tomorrow": {today.AddDate(0, 0, 1), today.AddDate(0, 0, 2)},
		"this_week": {week, week.AddDate(0, 0, 7)}, "last_week": {week.AddDate(0, 0, -7), week}, "next_week": {week.AddDate(0, 0, 7), week.AddDate(0, 0, 14)},
		"this_month": {day(y, m, 1), day(y, m+1, 1)}, "last_month": {day(y, m-1, 1), day(y, m, 1)}, "next_month": {day(y, m+1, 1), day(y, m+2, 1)},
		"this_quarter": {day(y, quarter, 1), day(y, quarter+3, 1)}, "last_quarter": {day(y, quarter-3, 1), day(y, quarter, 1)},
		"next_quarter": {day(y, quarter+3, 1), day(y, quarter+6, 1)},
		"this_year":    {day(fy, fiscal, 1), day(fy+1, fiscal, 1)}, "last_year": {day(fy-1, fiscal, 1), day(fy, fiscal, 1)}, "next_year": {day(fy+1, fiscal, 1), day(fy+2, fiscal, 1)},
		"this_calendar_quarter": {day(y, calendar, 1), day(y, calendar+3, 1)}, "last_calendar_quarter": {day(y, calendar-3, 1), day(y, calendar, 1)},
		"next_calendar_quarter": {day(y, calendar+3, 1), day(y, calendar+6, 1)},
		"this_calendar_year":    {day(y, 1, 1), day(y+1, 1, 1)}, "last_calendar_year": {day(y-1, 1, 1), day(y, 1, 1)}, "next_calendar_year": {day(y+1, 1, 1), day(y+2, 1, 1)},
	}[token]
	return span[0], span[1], ok
}

// Span is the days a word like this_quarter stands for, from the first to the day after the
// last, in the company's time zone.
func (c *Catalog) Span(token string, now time.Time) (from, to time.Time, ok bool) {
	return c.days(token, now)
}

func fmtScan(s, format string, n *int) bool {
	_, err := fmt.Sscanf(s, format, n)
	return err == nil && fmt.Sprintf(format, *n) == s
}

var (
	unsafe  = regexp.MustCompile(`(?is)<script\b.*?(</script\s*>|$)|<style\b.*?(</style\s*>|$)|<!--.*?(-->|$)`)
	tag     = regexp.MustCompile(`^<(/?)([a-zA-Z][a-zA-Z0-9]*)([^<>]*)>`)
	href    = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	AnyTag  = regexp.MustCompile(`<[^>]*>`)
	allowed = map[string]bool{"b": true, "strong": true, "i": true, "em": true, "u": true, "s": true, "p": true, "br": true, "ul": true, "ol": true, "li": true,
		"a": true, "blockquote": true, "h1": true, "h2": true, "h3": true, "code": true, "pre": true}
)

// sanitize cuts formatted text down to a safe few tags, with no attribute but a link's
// address, which must be a web or mail one. Everything else that looks like markup is text.
func Sanitize(in string) string {
	in = unsafe.ReplaceAllString(in, "")
	var out strings.Builder
	var open []string
	for in != "" {
		i := strings.IndexByte(in, '<')
		if i < 0 {
			i = len(in)
		}
		out.WriteString(strings.ReplaceAll(in[:i], ">", "&gt;"))
		if in = in[i:]; in == "" {
			break
		}
		m := tag.FindStringSubmatch(in)
		if m == nil {
			out.WriteString("&lt;")
			in = in[1:]
			continue
		}
		in = in[len(m[0]):]
		name := strings.ToLower(m[2])
		switch {
		case !allowed[name]:
		case m[1] == "/":
			if at := slices.Index(open, name); at >= 0 {
				for len(open) > at {
					out.WriteString("</" + open[len(open)-1] + ">")
					open = open[:len(open)-1]
				}
			}
		case name == "br":
			out.WriteString("<br>")
		case name == "a":
			h := href.FindStringSubmatch(m[3])
			if h == nil {
				continue
			}
			link := strings.TrimSpace(html.UnescapeString(h[1] + h[2] + h[3]))
			if l := strings.ToLower(link); !strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "mailto:") {
				continue
			}
			out.WriteString(`<a href="` + html.EscapeString(link) + `" rel="noopener noreferrer" target="_blank">`)
			open = append(open, name)
		default:
			out.WriteString("<" + name + ">")
			open = append(open, name)
		}
	}
	for len(open) > 0 {
		out.WriteString("</" + open[len(open)-1] + ">")
		open = open[:len(open)-1]
	}
	return out.String()
}

// searchText is what goes into search for a record: the text of its searchable fields.
// A field hidden from any role is never there, so a match cannot give away what it holds.
func searchText(o *Object, values map[string]any) string {
	var words []string
	for _, f := range o.Fields {
		text, ok := values[f.Name].(string)
		if !ok || !f.Searchable || f.unsearched {
			continue
		}
		if f.Type == "rich_text" {
			text = html.UnescapeString(AnyTag.ReplaceAllString(text, " "))
		}
		words = append(words, text)
	}
	return strings.Join(words, " ")
}
