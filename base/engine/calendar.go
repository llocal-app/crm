package engine

import (
	"context"
	"database/sql"
	"time"

	"github.com/llocal-app/crm/base/days"
)

type OpenHours struct {
	Name string
	Zone *time.Location
	Week [7][][2]int
	Off  [][2]string
}

func OpenHoursOf(ctx context.Context, q Queryer, hours sql.NullInt64) (*OpenHours, error) {
	if !hours.Valid {
		return nil, nil
	}
	var name, zone string
	if err := q.QueryRowContext(ctx, `SELECT name, time_zone FROM business_hours WHERE id = ?`, hours.Int64).Scan(&name, &zone); err != nil {
		return nil, Ignore(err, sql.ErrNoRows)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, err
	}
	k := &OpenHours{Name: name, Zone: loc}
	open := false
	if err := Each(ctx, q, `SELECT weekday, from_minute, to_minute FROM business_hours_interval WHERE business_hours_id = ? ORDER BY weekday, from_minute`, []any{hours.Int64}, func(rows *sql.Rows) error {
		var day, from, to int
		err := rows.Scan(&day, &from, &to)
		k.Week[day], open = append(k.Week[day], [2]int{from, to}), true
		return err
	}); err != nil || !open {
		return nil, err
	}
	return k, Each(ctx, q, `SELECT h.start_date, h.end_date FROM holiday h JOIN holiday_hours x ON x.holiday_id = h.id WHERE x.business_hours_id = ? ORDER BY h.start_date`, []any{hours.Int64}, func(rows *sql.Rows) error {
		var d [2]string
		err := rows.Scan(&d[0], &d[1])
		k.Off = append(k.Off, d)
		return err
	})
}

func (k *OpenHours) Spans(from time.Time, take func(start, end time.Time) bool) {
	local := from.In(k.Zone)
	y, m, d := local.Date()
	for n := 0; n < 731; n++ {
		day := time.Date(y, m, d+n, 0, 0, 0, 0, k.Zone)
		if !k.open(day) {
			continue
		}
		for _, h := range k.Week[day.Weekday()] {
			start := time.Date(day.Year(), day.Month(), day.Day(), h[0]/60, h[0]%60, 0, 0, k.Zone)
			end := time.Date(day.Year(), day.Month(), day.Day(), h[1]/60, h[1]%60, 0, 0, k.Zone)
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

func (k *OpenHours) open(day time.Time) bool {
	date := day.Format(time.DateOnly)
	for _, h := range k.Off {
		if date >= h[0] && date <= h[1] {
			return false
		}
	}
	return len(k.Week[day.Weekday()]) > 0
}

func (k *OpenHours) later(from time.Time, days, hours float64) time.Time {
	if k == nil {
		return from.Add(time.Duration((days*24 + hours) * float64(time.Hour)))
	}
	at := from.In(k.Zone)
	for n, tries := int(days), 0; n > 0 && tries < 731; tries++ {
		if at = at.AddDate(0, 0, 1); k.open(at) {
			n--
		}
	}
	k.Spans(at, func(start, _ time.Time) bool {
		at = start
		return false
	})
	return k.Add(at, time.Duration(hours*float64(time.Hour))).UTC()
}

func (k *OpenHours) Add(from time.Time, d time.Duration) time.Time {
	if k == nil || d <= 0 {
		return from.Add(max(d, 0))
	}
	due := time.Time{}
	k.Spans(from, func(start, end time.Time) bool {
		if left := end.Sub(start); left < d {
			d -= left
			return true
		}
		due = start.Add(d)
		return false
	})
	return due.UTC()
}

func (k *OpenHours) Between(a, b time.Time) time.Duration {
	if !b.After(a) {
		return 0
	}
	if k == nil {
		return b.Sub(a)
	}
	var sum time.Duration
	k.Spans(a, func(start, end time.Time) bool {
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

// Workdays are the company's working days, from its own hours and holidays: Monday to Friday until it has some.
func (c *Catalog) Workdays(ctx context.Context, q Queryer) (days.Calendar, error) {
	first := time.Weekday(max(c.Company.WeekStart, 1) % 7)
	var hours sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT business_hours_id FROM company`).Scan(&hours); err != nil {
		return days.Calendar{}, err
	}
	open, err := OpenHoursOf(ctx, q, hours)
	if err != nil || open == nil {
		return days.New(c.zone, first, []time.Weekday{1, 2, 3, 4, 5}, nil), err
	}
	week, off := []time.Weekday{}, []time.Time{}
	for day, spans := range open.Week {
		if len(spans) > 0 {
			week = append(week, time.Weekday(day))
		}
	}
	for _, span := range open.Off {
		from, err1 := time.ParseInLocation(time.DateOnly, span[0], c.zone)
		until, err2 := time.ParseInLocation(time.DateOnly, span[1], c.zone)
		if err := CmpErr(err1, err2); err != nil {
			return days.Calendar{}, err
		}
		for d := from; !d.After(until); d = d.AddDate(0, 0, 1) {
			off = append(off, d)
		}
	}
	return days.New(c.zone, first, week, off), nil
}
