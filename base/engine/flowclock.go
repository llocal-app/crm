package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

func day(n int64, zone *time.Location) time.Time {
	return time.Date(int(n/10000), time.Month(n/100%100), int(n%100), 0, 0, 0, 0, zone)
}

// handled is the last of a flow's times it has worked through, a day being how it was kept before.
func (f *flow) handled(j *Job, zone *time.Location) time.Time {
	if at, kept := j.Progress["at"]; kept {
		return time.Unix(at, 0).In(zone)
	}
	return f.times.Last(day(j.Progress["day"], zone).AddDate(0, 0, 1).Add(-time.Minute), zone)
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
	due := f.times.Last(e.Now(), c.zone)
	last := f.handled(j, c.zone)
	next := due
	if f.trigger == "date_near" {
		if next = f.times.Next(last, c.zone); next.Before(due.AddDate(0, 0, -7)) {
			next = due.AddDate(0, 0, -7)
		}
	} else if begun := j.Progress["begun"]; begun > 0 {
		next = time.Unix(begun, 0).In(c.zone)
	}
	if !next.After(last) || next.After(due) {
		j.Next = f.times.Next(e.Now(), c.zone)
		return nil
	}
	j.Progress["begun"] = next.Unix()
	finished, err := e.clockAt(ctx, f, next, last, j)
	if finished {
		j.Progress["at"], j.Progress["after"], j.Progress["begun"] = next.Unix(), 0, 0
	}
	return err
}

func (e *Engine) clockAt(ctx context.Context, f *flow, d, last time.Time, j *Job) (bool, error) {
	key := d.Format(time.DateOnly)
	if f.detail.Cron != "" {
		key = d.Format("2006-01-02T15:04")
	}
	if f.object == nil {
		return true, e.Write(ctx, nil, func(w *Work) error {
			_, err := w.setOff(f, 0, begun{once: fmt.Sprintf("day:%d:0:%s", f.id, key)})
			return err
		})
	}
	c := e.Catalog()
	o := f.object
	kind := "day"
	where, err := (&Doing{exec: &exec{e: e, C: c, r: newRun(f, 0)}, Ctx: ctx, Q: e.db}).queried()
	if err != nil {
		return false, err
	}
	for until := time.Now().Add(Slice); time.Now().Before(until); {
		s := e.Select(c, nil, o, true)
		s.restrict(&Query{})
		s.Where = append(s.Where, fmt.Sprintf("r.id > %d", j.Progress["after"]))
		if f.trigger == "date_near" {
			kind = "date"
			y, m, day := d.Date()
			target := time.Date(y, m, day+f.detail.Days, 0, 0, 0, 0, c.zone)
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
		if f.detail.Since {
			s.Where = append(s.Where, "r.updated_at >= "+s.Arg(last.UTC().Format(Stamp)))
		}
		for _, one := range where {
			if err := s.filter(one); err != nil {
				return false, err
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
				row, err := w.Row(o, id, "")
				if err != nil {
					return err
				}
				if f.criteria != nil {
					if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, nil, o, row, nil)); err != nil {
						return err
					} else if yes != true {
						continue
					}
				}
				if _, err := w.setOff(f, id, begun{values: row, once: cmp.Or(f.once(id, w.e.Now(), w.C.zone), any(fmt.Sprintf("%s:%d:%d:%s", kind, f.id, id, key)))}); err != nil {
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

// queried is what of a flow's conditions a query can ask of all its records at once, with what set it off.
func (d *Doing) queried() ([]Filter, error) {
	var where []Filter
	for _, one := range d.r.f.spec.Match {
		if d.queries(one) {
			where = append(where, one)
		}
	}
	return d.filled(where)
}

func (d *Doing) queries(f Filter) bool {
	if holds, related := nested(f.Op); holds && !related {
		in, err := f.within()
		return err == nil && !slices.ContainsFunc(in, func(one Filter) bool { return !d.queries(one) })
	}
	text := Str(f.Value)
	k := &Checking{Ctx: d.Ctx, e: d.e, Q: d.Q, c: d.C, f: d.r.f, facts: d.facts()}
	k.phrase("", text)
	return !strings.HasPrefix(f.Field, "@") && !strings.Contains(f.Field, "{{") && !strings.HasPrefix(text, "=") && len(k.problems) == 0
}

const runsKept = 90

func (e *Engine) TrimRuns(ctx context.Context, j *Job) error {
	before := e.Now().AddDate(0, 0, -runsKept).UTC().Format(Stamp)
	done, err := e.Sliced(ctx, time.Now().Add(Slice), `DELETE FROM flow_run WHERE id IN (SELECT id FROM flow_run WHERE ended_at < ? AND coalesce(once, '') NOT LIKE 'one:%' ORDER BY id LIMIT 200)`, before)
	if err == nil && done {
		done, err = e.Sliced(ctx, time.Now().Add(Slice), `DELETE FROM flow_line WHERE id IN (SELECT l.id FROM flow_line l JOIN flow_run r ON r.id = l.flow_run_id WHERE r.ended_at < ? ORDER BY l.id LIMIT 500)`, before)
	}
	if err == nil && done {
		done, err = e.trimDeliveries(ctx, time.Now().Add(Slice))
	}
	if done {
		j.Next = e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return err
}
