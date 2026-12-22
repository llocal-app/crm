package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

func day(n int64, zone *time.Location) time.Time {
	return time.Date(int(n/10000), time.Month(n/100%100), int(n%100), 0, 0, 0, 0, zone)
}

func dayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	return int64(y*10000 + int(m)*100 + d)
}

func (f *flow) due(now time.Time, zone *time.Location) (time.Time, func(time.Time) time.Time) {
	at := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), f.detail.Hour, f.detail.Minute, 0, 0, zone)
	}
	now = now.In(zone)
	due := day(dayNumber(now), zone)
	if at(due).After(now) {
		due = due.AddDate(0, 0, -1)
	}
	return due, at
}

func (e *Engine) clock(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	c := e.Catalog()
	var number sql.NullInt64
	var on bool
	if err := e.db.QueryRowContext(ctx, `SELECT f.is_active, v.number FROM flow f LEFT JOIN flow_version v ON v.id = f.version_id WHERE f.id = ?`, id).Scan(&on, &number); err != nil || !on || !number.Valid {
		j.Done = true
		return Ignore(err, sql.ErrNoRows)
	}
	f, problems, err := e.version(ctx, e.db, c, id, int(number.Int64))
	if err != nil || !clocked(f.trigger) {
		j.Done = err == nil
		return err
	}
	if len(problems) > 0 {
		j.Stop = true
		return Refusing(400, i18n.T("flow.cant_run", "{flow} can't run: {problem}", "flow", f.name, "problem", problems[0].Text))
	}
	due, at := f.due(e.Now(), c.zone)
	last := day(j.Progress["day"], c.zone)
	next := last.AddDate(0, 0, 1)
	if f.trigger == "time_of_day" && next.Before(due) {
		next = due
	}
	if floor := due.AddDate(0, 0, -7); next.Before(floor) {
		next = floor
	}
	if next.After(due) {
		j.Progress["day"], j.Next = dayNumber(last), at(next)
		return nil
	}
	finished, err := e.clockDay(ctx, f, next, j)
	if finished {
		j.Progress["day"], j.Progress["after"] = dayNumber(next), 0
	}
	return err
}

func (e *Engine) clockDay(ctx context.Context, f *flow, d time.Time, j *Job) (bool, error) {
	key := d.Format(time.DateOnly)
	if f.object == nil {
		return true, e.Write(ctx, nil, func(w *Work) error {
			_, err := w.start(f.version, nil, 0, nil, fmt.Sprintf("day:%d:0:%s", f.id, key), "{}", nil)
			return err
		})
	}
	c := e.Catalog()
	o := f.object
	kind := "day"
	for until := time.Now().Add(Slice); time.Now().Before(until); {
		s := e.Select(c, nil, o, true)
		s.restrict(&Query{})
		s.Where = append(s.Where, fmt.Sprintf("r.id > %d", j.Progress["after"]))
		if f.trigger == "date_near" {
			kind = "date"
			target := d.AddDate(0, 0, f.detail.Days)
			key = target.Format(time.DateOnly)
			x, field, err := s.path(f.detail.Field)
			if err != nil {
				return false, err
			}
			if field.As() == "date" {
				s.Where = append(s.Where, x+" = "+s.Arg(key))
			} else {
				s.Where = append(s.Where, x+" >= "+s.Arg(target.UTC().Format(Stamp)), x+" < "+s.Arg(target.AddDate(0, 0, 1).UTC().Format(Stamp)))
			}
		}
		query, args := s.SQL("r.id", " ORDER BY r.id LIMIT 100")
		var ids []int64
		err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		})
		if err != nil || len(ids) == 0 {
			return err == nil, err
		}
		err = e.Write(ctx, nil, func(w *Work) error {
			for _, id := range ids {
				if f.criteria != nil {
					row, err := w.Row(o, id, "")
					if err != nil {
						return err
					}
					if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, nil, o, row, nil)); err != nil {
						return err
					} else if yes != true {
						continue
					}
				}
				if _, err := w.start(f.version, id, 0, nil, cmp.Or(f.once(id, w.e.Now(), w.C.zone), any(fmt.Sprintf("%s:%d:%d:%s", kind, f.id, id, key))), "{}", nil); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
		j.Progress["after"] = ids[len(ids)-1]
	}
	return false, nil
}

func (e *Engine) TrimRuns(ctx context.Context, j *Job) error {
	done, err := e.Sliced(ctx, time.Now().Add(Slice), `DELETE FROM flow_run WHERE id IN (SELECT id FROM flow_run WHERE ended_at < ? AND coalesce(once, '') NOT LIKE 'one:%' ORDER BY id LIMIT 200)`,
		e.Now().AddDate(0, 0, -30).UTC().Format(Stamp))
	if err == nil && done {
		done, err = e.trimDeliveries(ctx, time.Now().Add(Slice))
	}
	if done {
		j.Next = e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return err
}
