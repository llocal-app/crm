package formula

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Go both readings run: Eval directly, the SQL reading through SQLFuncs.

var (
	firstDay = day(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC))
	lastDay  = day(time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC))
)

func day(t time.Time) int64 { return t.Unix() / 86400 }

func civil(d int64) time.Time { return time.Unix(d*86400, 0).UTC() }

func inRange(d int64) bool { return d >= firstDay && d <= lastDay }

func formatDate(d int64) string { return civil(d).Format("2006-01-02") }

func formatDateTime(s int64) string { return time.Unix(s, 0).UTC().Format("2006-01-02T15:04:05Z") }

// number reads digits at s[i:i+n].
func number(s string, i, n int) (int, bool) {
	v := 0
	for _, c := range []byte(s[i : i+n]) {
		if !digit(c) {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

// parseDate reads a day written exactly 2026-12-05.
func parseDate(s string) (int64, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return 0, false
	}
	y, ok1 := number(s, 0, 4)
	m, ok2 := number(s, 5, 2)
	d, ok3 := number(s, 8, 2)
	return makeDate(y, m, d, ok1 && ok2 && ok3)
}

func makeDate(y, m, d int, ok bool) (int64, bool) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if !ok || y < 0 || y > 9999 || t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return 0, false
	}
	return day(t), true
}

// parseDateTime reads a moment written exactly 2026-12-05T15:04:05Z.
func parseDateTime(s string) (int64, bool) {
	if len(s) != 20 || s[10] != 'T' || s[13] != ':' || s[16] != ':' || s[19] != 'Z' {
		return 0, false
	}
	d, ok := parseDate(s[:10])
	h, ok1 := number(s, 11, 2)
	m, ok2 := number(s, 14, 2)
	sec, ok3 := number(s, 17, 2)
	if !ok || !ok1 || !ok2 || !ok3 || h > 23 || m > 59 || sec > 59 {
		return 0, false
	}
	return d*86400 + int64(h*3600+m*60+sec), true
}

// date is DATE: fractions dropped, and no day for one that does not exist.
func date(y, m, d float64) (int64, bool) {
	if math.Abs(y) > 1e4 || math.Abs(m) > 1e4 || math.Abs(d) > 1e4 {
		return 0, false
	}
	return makeDate(int(y), int(m), int(d), true)
}

// dayIn is the day of a moment in a time zone.
func dayIn(s int64, zone *time.Location) int64 {
	y, m, d := time.Unix(s, 0).In(zone).Date()
	return day(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

func lastOfMonth(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

// moveMonths is ADDMONTHS on a calendar day.
func moveMonths(y int, m time.Month, d int, months float64) (int, time.Month, int, bool) {
	if math.Abs(months) > 120000 {
		return 0, 0, 0, false
	}
	last := d == lastOfMonth(y, m)
	t := time.Date(y, m+time.Month(int(months)), 1, 0, 0, 0, 0, time.UTC)
	ny, nm := t.Year(), t.Month()
	if n := lastOfMonth(ny, nm); last || d > n {
		d = n
	}
	return ny, nm, d, ny >= 0 && ny <= 9999
}

func addMonthsDate(d int64, months float64) (int64, bool) {
	y, m, dd := civil(d).Date()
	y, m, dd, ok := moveMonths(y, m, dd, months)
	return day(time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)), ok
}

func addMonthsTime(s int64, months float64, zone *time.Location) (int64, bool) {
	t := time.Unix(s, 0).In(zone)
	y, m, d, ok := moveMonths(t.Year(), t.Month(), t.Day(), months)
	return time.Date(y, m, d, t.Hour(), t.Minute(), t.Second(), 0, zone).Unix(), ok
}

// days is CAST(x AS INTEGER) for a number of days, false when no day could be that far.
func days(x float64) (int64, bool) {
	if math.Abs(x) > 4e6 {
		return 0, false
	}
	return int64(x), true
}

// sqlRound is SQLite's round(x) to a whole number.
func sqlRound(x float64) float64 {
	if math.Abs(x) > 4503599627370496 {
		return x
	}
	if x < 0 {
		return float64(int64(x - 0.5))
	}
	return float64(int64(x + 0.5))
}

// round is ROUND: halves away from zero, with the factor that makes 1.005 round as written.
func round(x float64, places int) float64 {
	half := 0.5
	if x < 0 {
		half = -0.5
	}
	if places < 0 {
		p := math.Pow10(-places)
		return math.Trunc(x/p*1.000000000001+half) * p
	}
	p := math.Pow10(places)
	return math.Trunc(x*p*1.000000000001+half) / p
}

// textNumber is TEXT of a Number: the shortest decimal that says it to nine places.
func textNumber(x float64) string {
	s := strconv.FormatFloat(x, 'f', 9, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

var zones sync.Map

func zone(name string) (*time.Location, error) {
	if z, ok := zones.Load(name); ok {
		return z.(*time.Location), nil
	}
	z, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	zones.Store(name, z)
	return z, nil
}
