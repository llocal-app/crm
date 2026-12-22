package values

import (
	"encoding/json"
	"html"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var texts = map[string][]any{
	"toLowerCase":      {strings.ToLower},
	"toUpperCase":      {strings.ToUpper},
	"trim":             {strings.TrimSpace},
	"startsWith":       {strings.HasPrefix},
	"endsWith":         {strings.HasSuffix},
	"equalsIgnoreCase": {strings.EqualFold},
	"replace":          {strings.ReplaceAll},
	"length":           {utf8.RuneCountInString},
	"htmlEncode":       {html.EscapeString},
	"urlEncode":        {url.QueryEscape},
	"remove":           {func(s, old string) string { return strings.ReplaceAll(s, old, "") }},
	"concat":           {func(s, more string) string { return s + more }},
	"capitalize":       {func(s string) string { return strings.ToUpper(cut(s, 0, 1)) + cut(s, 1, math.MaxInt) }},
	"charAt":           {func(s string, n int) string { return cut(s, n, n+1) }},
	"left":             {func(s string, n int) string { return cut(s, 0, n) }},
	"right":            {func(s string, n int) string { return cut(s, utf8.RuneCountInString(s)-n, math.MaxInt) }},
	"leftPad":          {func(s string, n int, with string) string { return padding(s, n, with) + s }},
	"rightPad":         {func(s string, n int, with string) string { return s + padding(s, n, with) }},
	"substring": {
		func(s string, from int) string { return cut(s, from, math.MaxInt) },
		cut,
	},
	"abbreviate": {func(s string, n int) string {
		if utf8.RuneCountInString(s) <= n {
			return s
		}
		return cut(s, 0, n-3) + "..."
	}},
	"substringBefore": {func(s, mark string) string {
		before, _, _ := strings.Cut(s, mark)
		return before
	}},
	"substringAfter": {func(s, mark string) string {
		_, after, _ := strings.Cut(s, mark)
		return after
	}},
	"substringBeforeLast": {func(s, mark string) string { return s[:last(s, mark, len(s))] }},
	"substringAfterLast":  {func(s, mark string) string { return s[min(len(s), last(s, mark, len(s))+len(mark)):] }},
	"substringBetween": {func(s, open, close string) string {
		_, after, _ := strings.Cut(s, open)
		between, _, found := strings.Cut(after, close)
		if !found {
			return ""
		}
		return between
	}},
	"indexOf":     {func(s, part string) int { return runes(s, strings.Index(s, part)) }},
	"lastIndexOf": {func(s, part string) int { return runes(s, strings.LastIndex(s, part)) }},
	"reverse": {func(s string) string {
		runes := []rune(s)
		slices.Reverse(runes)
		return string(runes)
	}},
	"split": {func(s, mark string) []any {
		var parts []any
		for part := range strings.SplitSeq(s, mark) {
			parts = append(parts, part)
		}
		return parts
	}},
	"jsonEncode": {func(s string) string {
		quoted, _ := json.Marshal(s)
		return string(quoted[1 : len(quoted)-1])
	}},
	"asNumber": {func(s string) any {
		if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return n
		}
		return nil
	}},
	"match": {func(s, pattern string) any {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return unfit{}
		}
		found := []any{}
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			found = append(found, m[min(1, len(m)-1)])
		}
		if len(found) == 1 {
			return found[0]
		}
		return found
	}},
	"replaceAll": {func(s, pattern, with string) any {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return unfit{}
		}
		return re.ReplaceAllString(s, group.ReplaceAllString(with, "$${$1}"))
	}},
}

var group = regexp.MustCompile(`\$(\d)`)

func cut(s string, from, until int) string {
	all := []rune(s)
	from = min(max(from, 0), len(all))
	return string(all[from:min(max(until, from), len(all))])
}

func padding(s string, n int, with string) string {
	return cut(strings.Repeat(with, min(max(n, 0), 1000)), 0, min(n, 1000)-utf8.RuneCountInString(s))
}

func last(s, mark string, none int) int {
	if n := strings.LastIndex(s, mark); n >= 0 {
		return n
	}
	return none
}

func runes(s string, n int) int {
	if n < 0 {
		return n
	}
	return utf8.RuneCountInString(s[:n])
}
