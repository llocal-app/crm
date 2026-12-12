package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// The clock's flows: a date some days away or past, and a time of day. Each such flow switched
// on has a job of its own, due at its next time. A day is worked in slices, each record once
// for each flow and date (flow_run.once), so a slice cut off and done again starts nothing
// twice. A missed time of day is not made up; a missed date is, up to a week back.

func day(n int64, zone *time.Location) time.Time {
	return time.Date(int(n/10000), time.Month(n/100%100), int(n%100), 0, 0, 0, 0, zone)
}

func dayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	return int64(y*10000 + int(m)*100 + d)
}

// due is the last day whose time has come, and the time on a day.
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
		return ignore(err, sql.ErrNoRows)
	}
	f, problems, err := e.version(ctx, e.db, c, id, int(number.Int64))
	if err != nil || !clocked(f.trigger) {
		j.Done = err == nil
		return err
	}
	if len(problems) > 0 {
		j.Stop = true
		return refuse(400, "%s can't run: %s", f.name, problems[0].Text)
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

// clockDay starts a day's runs, a slice of records at a time, and says when none are left.
func (e *Engine) clockDay(ctx context.Context, f *flow, d time.Time, j *Job) (bool, error) {
	key := d.Format(time.DateOnly)
	if f.object == nil {
		return true, e.write(ctx, nil, func(w *work) error {
			_, err := w.start(f.version, nil, 0, nil, fmt.Sprintf("day:%d:0:%s", f.id, key), "{}", nil)
			return err
		})
	}
	c := e.Catalog()
	o := f.object
	kind := "day"
	for until := time.Now().Add(slice); time.Now().Before(until); {
		s := e.sel(c, nil, o, true)
		s.restrict(&Query{})
		s.where = append(s.where, fmt.Sprintf("r.id > %d", j.Progress["after"]))
		if f.trigger == "date_near" {
			kind = "date"
			target := d.AddDate(0, 0, f.detail.Days)
			key = target.Format(time.DateOnly)
			x, field, err := s.path(f.detail.Field)
			if err != nil {
				return false, err
			}
			if field.as() == "date" {
				s.where = append(s.where, x+" = "+s.arg(key))
			} else {
				s.where = append(s.where, x+" >= "+s.arg(target.UTC().Format(stamp)), x+" < "+s.arg(target.AddDate(0, 0, 1).UTC().Format(stamp)))
			}
		}
		query, args := s.sql("r.id", " ORDER BY r.id LIMIT 100")
		var ids []int64
		err := each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		})
		if err != nil || len(ids) == 0 {
			return err == nil, err
		}
		err = e.write(ctx, nil, func(w *work) error {
			for _, id := range ids {
				if f.criteria != nil {
					row, err := w.row(o, id, "")
					if err != nil {
						return err
					}
					if yes, err := f.criteria.Eval(w.e.on(w.ctx, w.tx, w.c, nil, o, row, nil)); err != nil {
						return err
					} else if yes != true {
						continue
					}
				}
				if _, err := w.start(f.version, id, 0, nil, cmp.Or(f.once(id, w.e.Now(), w.c.zone), any(fmt.Sprintf("%s:%d:%d:%s", kind, f.id, id, key))), "{}", nil); err != nil {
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

// trimRuns deletes runs ended more than 30 days ago, by id, a slice at a time, but for those
// of a flow that runs once per record, which say it ran; then sleeps until the next quiet hour.
func (e *Engine) trimRuns(ctx context.Context, j *Job) error {
	done, err := e.sliced(ctx, time.Now().Add(slice), `DELETE FROM flow_run WHERE id IN (SELECT id FROM flow_run WHERE ended_at < ? AND coalesce(once, '') NOT LIKE 'one:%' ORDER BY id LIMIT 200)`,
		e.Now().AddDate(0, 0, -30).UTC().Format(stamp))
	if err == nil && done {
		done, err = e.trimDeliveries(ctx, time.Now().Add(slice))
	}
	if done {
		j.Next = e.quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return err
}

// Submitted starts the flows a form's submission calls for, in the transaction that keeps
// it: the record it made or matched.
func (e *Engine) Submitted(ctx context.Context, form, record int64) error {
	c := e.Catalog()
	// A case the form left with its team is given out there, as a flow's Assign in turn does.
	if err := e.write(ctx, &Viewer{Admin: true, Through: "form"}, func(w *work) error {
		var team int64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT f.owner_team_id FROM form f JOIN record r ON r.id = ?1 WHERE f.id = ?2 AND f.object_id = ?3 AND r.owner_id IS NULL AND r.owner_team_id = f.owner_team_id`,
			record, form, c.objects["case"].ID).Scan(&team); err != nil {
			return ignore(err, sql.ErrNoRows)
		}
		_, _, err := w.give(record, team, "turn", turn{form: form})
		return err
	}); err != nil {
		return err
	}
	return e.write(ctx, nil, func(w *work) error {
		var found []struct{ id, number int64 }
		err := each(w.ctx, w.tx, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1 AND v.trigger_kind = 'form'
			AND json_extract(v.trigger_detail, '$.form') = ?`, []any{form}, func(rows *sql.Rows) error {
			var one struct{ id, number int64 }
			err := rows.Scan(&one.id, &one.number)
			found = append(found, one)
			return err
		})
		for _, one := range found {
			if err != nil {
				return err
			}
			f, problems, err := w.e.version(w.ctx, w.tx, c, one.id, int(one.number))
			if err != nil {
				return err
			}
			if len(problems) > 0 {
				continue
			}
			if f.criteria != nil {
				row, err := w.row(f.object, record, "")
				if err != nil {
					return err
				}
				yes, err := f.criteria.Eval(w.e.on(w.ctx, w.tx, w.c, nil, f.object, row, nil))
				if err != nil {
					return err
				} else if yes != true {
					continue
				}
			}
			_, err = w.start(f.version, record, 0, nil, f.once(record, w.e.Now(), w.c.zone), "{}", map[string]any{"form": form})
		}
		return err
	})
}
