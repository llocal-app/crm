package values

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/days"
)

var patterns = map[string]string{
	"jiraDate":       "yyyy-MM-dd",
	"jiraDateTime":   "yyyy-MM-dd'T'HH:mm:ss.SZ",
	"jqlDate":        "yyyy-MM-dd",
	"jqlDateTime":    "yyyy-MM-dd HH:mm",
	"shortDate":      "M/d/yy",
	"shortTime":      "h:mm a",
	"shortDateTime":  "M/d/yy h:mm a",
	"mediumDate":     "MMM d, yyyy",
	"mediumTime":     "h:mm:ss a",
	"mediumDateTime": "MMM d, yyyy h:mm:ss a",
	"longDate":       "MMMM d, yyyy",
	"longTime":       "h:mm:ss a z",
	"longDateTime":   "MMMM d, yyyy h:mm:ss a z",
	"fullDate":       "EEEE, MMMM d, yyyy",
	"fullTime":       "h:mm:ss a z",
	"fullDateTime":   "EEEE, MMMM d, yyyy h:mm:ss a z",
}

type span struct{ from, until time.Time }

func (w *Writer) dates() map[string][]any {
	c := w.calendar
	clock := func(unit time.Duration) func(time.Time, int) time.Time {
		return func(t time.Time, n int) time.Time { return t.Add(time.Duration(n) * unit) }
	}
	table := map[string][]any{
		"format": {w.pattern},
		"toDate": {func(s string) any {
			for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.999-0700"} {
				if t, err := time.Parse(layout, s); err == nil {
					return t.In(c.Zone)
				}
			}
			if t, err := time.ParseInLocation(time.DateOnly, s, c.Zone); err == nil {
				return Day{t}
			}
			return unfit{}
		}},
		"year":                   {time.Time.Year},
		"month":                  {func(t time.Time) int { return int(t.Month()) }},
		"dayOfMonth":             {time.Time.Day},
		"hour":                   {time.Time.Hour},
		"minute":                 {time.Time.Minute},
		"isAfter":                {time.Time.After},
		"isBefore":               {time.Time.Before},
		"isEquals":               {time.Time.Equal},
		"withYear":               {func(t time.Time, n int) time.Time { return days.AddMonths(t, 12*(n-t.Year())) }},
		"withMonth":              {func(t time.Time, n int) time.Time { return days.AddMonths(t, n-int(t.Month())) }},
		"withDayOfMonth":         {func(t time.Time, n int) time.Time { return t.AddDate(0, 0, n-t.Day()) }},
		"withHour":               {func(t time.Time, n int) time.Time { return clock(time.Hour)(t, n-t.Hour()) }},
		"withMinute":             {func(t time.Time, n int) time.Time { return clock(time.Minute)(t, n-t.Minute()) }},
		"withSecond":             {func(t time.Time, n int) time.Time { return clock(time.Second)(t, n-t.Second()) }},
		"startOfMonth":           {func(t time.Time) time.Time { return c.Start(t, days.Month) }},
		"endOfMonth":             {func(t time.Time) time.Time { return t.AddDate(0, 0, 1-t.Day()).AddDate(0, 1, -1) }},
		"toBusinessDay":          {func(t time.Time) time.Time { return c.Add(t.AddDate(0, 0, -1), 1) }},
		"toBusinessDayBackwards": {func(t time.Time) time.Time { return c.Add(t.AddDate(0, 0, 1), -1) }},
		"withNextDayOfWeek": {func(t time.Time, day string) any {
			for next := range 7 {
				if to := t.AddDate(0, 0, next+1); strings.EqualFold(to.Format("Mon"), day) {
					return to
				}
			}
			return unfit{}
		}},
		"convertToTimeZone": {func(t time.Time, name string) any {
			w.Allowed.Take(500) // it is read from a file
			zone, err := time.LoadLocation(name)
			if err != nil {
				return unfit{}
			}
			return t.In(zone)
		}},
		"diff":         {func(from, until time.Time) any { return span{from, until} }},
		"seconds":      {func(s span) int { return int(s.until.Sub(s.from).Seconds()) }},
		"minutes":      {func(s span) int { return int(s.until.Sub(s.from).Minutes()) }},
		"hours":        {func(s span) int { return int(s.until.Sub(s.from).Hours()) }},
		"days":         {func(s span) int { return int(s.until.Sub(s.from).Hours() / 24) }},
		"weeks":        {func(s span) int { return int(s.until.Sub(s.from).Hours() / 24 / 7) }},
		"businessDays": {func(s span) int { return int(c.Between(s.from, s.until)) }},
	}
	for unit, shift := range map[string]func(time.Time, int) time.Time{
		"Years":        func(t time.Time, n int) time.Time { return days.AddMonths(t, 12*n) },
		"Months":       days.AddMonths,
		"Weeks":        func(t time.Time, n int) time.Time { return t.AddDate(0, 0, 7*n) },
		"Days":         func(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) },
		"BusinessDays": func(t time.Time, n int) time.Time { return c.Add(t, max(min(n, 100_000), -100_000)) },
		"Hours":        clock(time.Hour),
		"Minutes":      clock(time.Minute),
		"Seconds":      clock(time.Second),
	} {
		table["plus"+unit] = []any{shift}
		table["minus"+unit] = []any{func(t time.Time, n int) time.Time { return shift(t, -n) }}
	}
	for name, pattern := range patterns {
		table[name] = []any{func(t time.Time) any { return w.pattern(t, pattern) }}
	}
	return table
}

func (w *Writer) pattern(t time.Time, pattern string) any {
	var b strings.Builder
	for pattern != "" {
		letter := pattern[0]
		if letter == '\'' {
			quoted, rest, _ := strings.Cut(pattern[1:], "'")
			if quoted == "" {
				quoted = "'"
			}
			b.WriteString(quoted)
			pattern = rest
			continue
		}
		if letter|0x20 < 'a' || letter|0x20 > 'z' {
			b.WriteByte(letter)
			pattern = pattern[1:]
			continue
		}
		n := len(pattern) - len(strings.TrimLeft(pattern, string(letter)))
		part, known := w.part(t, letter, n)
		if !known {
			return unfit{}
		}
		b.WriteString(part)
		pattern = pattern[n:]
	}
	return b.String()
}

func (w *Writer) part(t time.Time, letter byte, n int) (string, bool) {
	number := func(value int) (string, bool) { return fmt.Sprintf("%0*d", n, value), true }
	word := func(short, long string) (string, bool) {
		if n < 4 {
			long = short
		}
		return w.word(t.Format(long)), true
	}
	switch letter {
	case 'y', 'u':
		if n == 2 {
			return number(t.Year() % 100)
		}
		return number(t.Year())
	case 'M', 'L':
		if n > 2 {
			return word("Jan", "January")
		}
		return number(int(t.Month()))
	case 'E':
		return word("Mon", "Monday")
	case 'd':
		return number(t.Day())
	case 'D':
		return number(t.YearDay())
	case 'H':
		return number(t.Hour())
	case 'h':
		return number((t.Hour()+11)%12 + 1)
	case 'm':
		return number(t.Minute())
	case 's':
		return number(t.Second())
	case 'S':
		return fmt.Sprintf("%09d", t.Nanosecond())[:min(n, 9)], true
	case 'a':
		return w.word(t.Format("PM")), true
	case 'z':
		return t.Format("MST"), true
	case 'Z':
		return t.Format("-0700"), true
	case 'X':
		return t.Format([]string{"Z07", "Z0700", "Z07:00"}[min(n, 3)-1]), true
	case 'V':
		return t.Location().String(), true
	case 'Q':
		return strconv.Itoa((int(t.Month()) + 2) / 3), true
	}
	return "", false
}
