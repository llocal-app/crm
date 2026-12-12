package engine

import (
	"context"
	"database/sql"
	"time"
)

// calendar is when a promise's clock counts: a week of opening hours in a time zone, less
// holidays. A nil calendar counts every minute of every day.
type calendar struct {
	name string
	zone *time.Location
	week [7][][2]int // each day's hours, as minutes after midnight
	off  [][2]string // holidays, first and last day
}

// calendarOf reads business hours: nil for none, or for hours with no day open.
func calendarOf(ctx context.Context, q queryer, hours sql.NullInt64) (*calendar, error) {
	if !hours.Valid {
		return nil, nil
	}
	var name, zone string
	if err := q.QueryRowContext(ctx, `SELECT name, time_zone FROM business_hours WHERE id = ?`, hours.Int64).Scan(&name, &zone); err != nil {
		return nil, ignore(err, sql.ErrNoRows)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, err
	}
	k := &calendar{name: name, zone: loc}
	open := false
	if err := each(ctx, q, `SELECT weekday, from_minute, to_minute FROM business_hours_interval WHERE business_hours_id = ? ORDER BY weekday, from_minute`, []any{hours.Int64}, func(rows *sql.Rows) error {
		var day, from, to int
		err := rows.Scan(&day, &from, &to)
		k.week[day], open = append(k.week[day], [2]int{from, to}), true
		return err
	}); err != nil || !open {
		return nil, err
	}
	return k, each(ctx, q, `SELECT h.start_date, h.end_date FROM holiday h JOIN holiday_hours x ON x.holiday_id = h.id WHERE x.business_hours_id = ? ORDER BY h.start_date`, []any{hours.Int64}, func(rows *sql.Rows) error {
		var d [2]string
		err := rows.Scan(&d[0], &d[1])
		k.off = append(k.off, d)
		return err
	})
}

// spans hands each stretch of open time from from onwards to take, in order, until take says
// stop or two years have been looked through.
func (k *calendar) spans(from time.Time, take func(start, end time.Time) bool) {
	local := from.In(k.zone)
	y, m, d := local.Date()
	for n := 0; n < 731; n++ {
		day := time.Date(y, m, d+n, 0, 0, 0, 0, k.zone)
		if !k.open(day) {
			continue
		}
		for _, h := range k.week[day.Weekday()] {
			start := time.Date(day.Year(), day.Month(), day.Day(), h[0]/60, h[0]%60, 0, 0, k.zone)
			end := time.Date(day.Year(), day.Month(), day.Day(), h[1]/60, h[1]%60, 0, 0, k.zone)
			if !end.After(from) {
				continue
			}
			if start.Before(from) {
				start = from
			}
			if !take(start, end) {
				return
			}
		}
	}
}

// open says a day has opening hours and is no holiday.
func (k *calendar) open(day time.Time) bool {
	date := day.Format(time.DateOnly)
	for _, h := range k.off {
		if date >= h[0] && date <= h[1] {
			return false
		}
	}
	return len(k.week[day.Weekday()]) > 0
}

// later is when a wait of days and hours ends, counting only open time: each day an open
// day, to the same time of day or the first open moment after it; each hour an hour open. A
// nil calendar counts every hour.
func (k *calendar) later(from time.Time, days, hours float64) time.Time {
	if k == nil {
		return from.Add(time.Duration((days*24 + hours) * float64(time.Hour)))
	}
	at := from.In(k.zone)
	for n, tries := int(days), 0; n > 0 && tries < 731; tries++ {
		if at = at.AddDate(0, 0, 1); k.open(at) {
			n--
		}
	}
	k.spans(at, func(start, _ time.Time) bool {
		at = start
		return false
	})
	return k.add(at, time.Duration(hours*float64(time.Hour))).UTC()
}

// add is when d of counted time has passed after from.
func (k *calendar) add(from time.Time, d time.Duration) time.Time {
	if k == nil || d <= 0 {
		return from.Add(max(d, 0))
	}
	due := time.Time{}
	k.spans(from, func(start, end time.Time) bool {
		if left := end.Sub(start); left < d {
			d -= left
			return true
		}
		due = start.Add(d)
		return false
	})
	return due.UTC()
}

// between is how much counted time lies from a to b.
func (k *calendar) between(a, b time.Time) time.Duration {
	if !b.After(a) {
		return 0
	}
	if k == nil {
		return b.Sub(a)
	}
	var sum time.Duration
	k.spans(a, func(start, end time.Time) bool {
		if !start.Before(b) {
			return false
		}
		if end.After(b) {
			end = b
		}
		sum += end.Sub(start)
		return end.Before(b)
	})
	return sum
}
