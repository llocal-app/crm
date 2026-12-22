package days

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type Times struct {
	minutes, hours, days, months, weekdays uint64
	either                                 bool
}

var names = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}

func ReadTimes(line string) (Times, bool) {
	var t Times
	fields := strings.Fields(strings.ToLower(line))
	if len(fields) != 5 {
		return t, false
	}
	for i, into := range []*uint64{&t.minutes, &t.hours, &t.days, &t.months, &t.weekdays} {
		var read bool
		if *into, read = marked(fields[i], []int{0, 0, 1, 1, 0}[i], []int{59, 23, 31, 12, 7}[i]); !read {
			return t, false
		}
	}
	if t.weekdays&(1<<7) != 0 {
		t.weekdays |= 1
	}
	t.either = fields[2] != "*" && fields[4] != "*"
	return t, !t.Next(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC).IsZero()
}

// Every is the fewest minutes from one of its times to the next.
func (t Times) Every() int {
	least, last := 60, -1
	for at := range 120 {
		if t.minutes&(1<<(at%60)) == 0 {
			continue
		}
		if last >= 0 {
			least = min(least, at-last)
		}
		last = at
	}
	return least
}

func marked(field string, least, most int) (set uint64, read bool) {
	number := func(text string) (int, bool) {
		if n, named := names[text]; named && most < 23 {
			return n, true
		}
		n, err := strconv.Atoi(text)
		return n, err == nil && n >= least && n <= most
	}
	for part := range strings.SplitSeq(field, ",") {
		span, by, stepped := strings.Cut(part, "/")
		step, from, until := 1, least, most
		if stepped {
			n, err := strconv.Atoi(by)
			if err != nil || n < 1 || n > most {
				return 0, false
			}
			step = n
		}
		if span != "*" {
			first, last, ranged := strings.Cut(span, "-")
			var ok bool
			if from, ok = number(first); !ok {
				return 0, false
			}
			switch {
			case ranged:
				if until, ok = number(last); !ok || until < from {
					return 0, false
				}
			case !stepped:
				until = from
			}
		}
		for n := from; n <= until; n += step {
			set |= 1 << n
		}
	}
	return set, true
}

func (t Times) on(day time.Time) bool {
	in, week := t.days&(1<<day.Day()) != 0, t.weekdays&(1<<int(day.Weekday())) != 0
	if t.either {
		in = in || week
	} else {
		in = in && week
	}
	return in && t.months&(1<<int(day.Month())) != 0
}

func (t Times) within(day time.Time) (all []time.Time) {
	y, m, d := day.Date()
	for h := range 24 {
		for min := range 60 {
			if t.hours&(1<<h) == 0 || t.minutes&(1<<min) == 0 {
				continue
			}
			all = append(all, time.Date(y, m, d, h, min, 0, 0, day.Location()))
		}
	}
	return all
}

const longest = 366 * 8

func (t Times) Next(after time.Time, zone *time.Location) time.Time {
	y, m, d := after.In(zone).Date()
	for n := range longest {
		if day := time.Date(y, m, d+n, 0, 0, 0, 0, zone); t.on(day) {
			for _, at := range t.within(day) {
				if at.After(after) {
					return at
				}
			}
		}
	}
	return time.Time{}
}

func (t Times) Last(now time.Time, zone *time.Location) time.Time {
	y, m, d := now.In(zone).Date()
	for n := range longest {
		if day := time.Date(y, m, d-n, 0, 0, 0, 0, zone); t.on(day) {
			for _, at := range slices.Backward(t.within(day)) {
				if !at.After(now) {
					return at
				}
			}
		}
	}
	return time.Time{}
}
