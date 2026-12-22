package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
)

// The forecast reads opportunities by close date, forecast category and owner, as the person
// asking may read them, and sets them against quotas and a manager's calls, which are all it
// keeps.

var categories = []string{"closed", "commit", "best_case", "pipeline", "omitted"}

// figure is how many deals and how much: the amount is left out where it is hidden.
type figure struct {
	Count  int64 `json:"count"`
	Amount any   `json:"amount,omitempty"`
}

type call struct {
	Amount int64  `json:"amount"`
	By     int64  `json:"called_by"`
	ByName string `json:"called_by.name"`
	At     string `json:"called_at"`
}

// period is the month or fiscal quarter asked for: start as a day of it, months 1 or 3. Left
// out, the current one, in the company's time zone.
func (a *api) period(start string, months int) (time.Time, time.Time, error) {
	fiscal := a.e.Catalog().Company.FiscalMonth
	day := a.e.Now().UTC()
	if zone, err := time.LoadLocation(a.e.Catalog().Company.Zone); err == nil {
		day = a.e.Now().In(zone)
	}
	if start != "" {
		var err error
		if day, err = time.Parse(time.DateOnly, start); err != nil {
			return time.Time{}, time.Time{}, &base.Error{Status: http.StatusBadRequest, Text: "A forecast starts on a day, like 2027-01-01."}
		}
	}
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	if months == 3 {
		first = first.AddDate(0, -((int(first.Month())-fiscal)%3+3)%3, 0)
	}
	return first, first.AddDate(0, months, 0), nil
}

// whose are the people a forecast is of, and whether the viewer may see it: their own, those
// a Manager shares a team with, and anyone's for an Admin.
func (a *api) whose(ctx context.Context, v *base.Viewer, in map[string][]string) ([]int64, error) {
	may := func(u int64) bool { return u == v.ID || v.Admin || slices.Contains(v.Mates, u) }
	refused := &base.Error{Status: http.StatusForbidden, Text: "You see your own forecast; a Manager, those of the people in their teams."}
	if team, err := strconv.ParseInt(first(in["team"]), 10, 64); err == nil {
		if !v.Admin && !(slices.Contains(v.Teams, team) && slices.Contains(v.Roles, "manager")) {
			return nil, refused
		}
		var people []int64
		rows, err := a.DB.QueryContext(ctx, `SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL ORDER BY u.name`, team)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var u int64
			if err := rows.Scan(&u); err != nil {
				return nil, err
			}
			people = append(people, u)
		}
		return people, rows.Err()
	}
	u := v.ID
	if asked, err := strconv.ParseInt(first(in["user"]), 10, 64); err == nil {
		u = asked
	}
	if !may(u) {
		return nil, refused
	}
	return []int64{u}, nil
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// figures are a forecast's sums by category, of what the viewer may read.
func (a *api) figures(ctx context.Context, v *base.Viewer, filters []base.Filter, sums []string) (map[string]figure, error) {
	totals, err := a.e.Totals(ctx, v, base.Query{Object: "opportunity", Filters: filters}, sums, "forecast_category")
	if err != nil {
		return nil, err
	}
	out := map[string]figure{}
	for _, c := range categories {
		out[c] = figure{}
		if len(sums) > 0 {
			out[c] = figure{Amount: int64(0)}
		}
	}
	for _, g := range totals.Groups {
		if c, ok := g.Value.(string); ok && slices.Contains(categories, c) && g.Count > 0 {
			out[c] = figure{g.Count, g.Sums["amount"]}
		}
	}
	return out, nil
}

// forecast is a person's or a team's month or quarter: the sums by forecast category (closed
// is won), the quota, a manager's call, and the deals in commit and best case; for a team,
// each person the same.
func (a *api) forecast(v *base.Viewer, r *http.Request) (any, error) {
	ctx, in := r.Context(), r.URL.Query()
	months := 3
	if in.Get("months") == "1" {
		months = 1
	}
	start, end, err := a.period(in.Get("start"), months)
	if err != nil {
		return nil, err
	}
	people, err := a.whose(ctx, v, in)
	if err != nil {
		return nil, err
	}
	opportunity, _ := a.e.Catalog().Object("opportunity")
	sums, hidden := a.Shown(v, opportunity, "amount"), []string{}
	if len(sums) == 0 {
		hidden = append(hidden, "amount")
	}
	of := func(owners []int64) []base.Filter {
		list := make([]any, len(owners))
		for i, u := range owners {
			list[i] = u
		}
		return []base.Filter{{Field: "close_date", Op: ">=", Value: start.Format(time.DateOnly)}, {Field: "close_date", Op: "<", Value: end.Format(time.DateOnly)},
			{Field: "owner_id", Op: "in", Value: list}}
	}
	type person struct {
		ID      int64             `json:"id"`
		Name    string            `json:"name"`
		Figures map[string]figure `json:"figures"`
		Quota   *int64            `json:"quota"`
		Quotas  map[string]int64  `json:"quotas"`
		Call    *call             `json:"call"`
	}
	quota := func(owners []int64) (*int64, error) {
		var total *int64
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(owners)), ", ")
		args := []any{start.Format(time.DateOnly), end.Format(time.DateOnly)}
		for _, u := range owners {
			args = append(args, u)
		}
		err := a.DB.QueryRowContext(ctx, `SELECT sum(amount) FROM quota WHERE month_date >= ? AND month_date < ? AND user_id IN (`+marks+`)`, args...).Scan(&total)
		return total, err
	}
	out := map[string]any{"start": start.Format(time.DateOnly), "end": end.Format(time.DateOnly), "months": months, "hidden": hidden}
	if out["figures"], err = a.figures(ctx, v, of(people), sums); err != nil {
		return nil, err
	}
	if out["quota"], err = quota(people); err != nil {
		return nil, err
	}
	deals, err := a.e.List(ctx, v, base.Query{Object: "opportunity", Fields: a.Shown(v, opportunity, "name", "account_id", "stage_id", "close_date", "amount", "forecast_category", "probability", "owner_id"),
		Filters: append(of(people), base.Filter{Field: "forecast_category", Op: "in", Value: []any{"commit", "best_case"}}), Sort: []string{"close_date"}, Limit: 200})
	if err != nil {
		return nil, err
	}
	out["deals"] = deals.Records
	list := []person{}
	// What the forecast expects to close is one figure, here and nowhere else: each person's won
	// and commit, or a manager's call over them.
	var expected int64
	called := false
	for _, u := range people {
		p := person{ID: u, Quotas: map[string]int64{}}
		if err := a.DB.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, u).Scan(&p.Name); err != nil {
			return nil, err
		}
		if p.Figures, err = a.figures(ctx, v, of([]int64{u}), sums); err != nil {
			return nil, err
		}
		if p.Quota, err = quota([]int64{u}); err != nil {
			return nil, err
		}
		byMonth, err := a.DB.QueryContext(ctx, `SELECT month_date, amount FROM quota WHERE user_id = ? AND month_date >= ? AND month_date < ?`, u, start.Format(time.DateOnly), end.Format(time.DateOnly))
		if err != nil {
			return nil, err
		}
		for byMonth.Next() {
			var month string
			var amount int64
			if err := byMonth.Scan(&month, &amount); err != nil {
				byMonth.Close()
				return nil, err
			}
			p.Quotas[month] = amount
		}
		if err := byMonth.Close(); err != nil {
			return nil, err
		}
		var c call
		if err := a.DB.QueryRowContext(ctx, `SELECT f.amount, f.called_by, u.name, f.called_at FROM forecast_call f JOIN _user u ON u.id = f.called_by
			WHERE f.user_id = ? AND f.start_date = ? AND f.months = ?`, u, start.Format(time.DateOnly), months).Scan(&c.Amount, &c.By, &c.ByName, &c.At); err == nil {
			p.Call = &c
		}
		if p.Call != nil {
			expected, called = expected+p.Call.Amount, true
		} else {
			won, _ := p.Figures["closed"].Amount.(int64)
			commit, _ := p.Figures["commit"].Amount.(int64)
			expected += won + commit
		}
		list = append(list, p)
	}
	out["people"], out["called"] = list, called
	if len(sums) > 0 {
		out["expected"] = expected
	}
	return out, nil
}

// setQuota sets what a person is expected to close in a month, or with no amount takes it
// away: an Admin's to set, or a Manager's for the people in their teams.
func (a *api) setQuota(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		User   int64        `json:"user_id"`
		Month  string       `json:"month_date"`
		Amount *json.Number `json:"amount"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if !v.Admin && !slices.Contains(v.Mates, in.User) {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "An Admin sets quotas, and a Manager those of the people in their teams."}
	}
	month, err := time.Parse(time.DateOnly, in.Month)
	if err != nil {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A quota is for a month: give its first day, like 2027-01-01."}
	}
	month = month.AddDate(0, 0, 1-month.Day())
	if in.Amount == nil {
		_, err = a.DB.ExecContext(r.Context(), `DELETE FROM quota WHERE user_id = ? AND month_date = ?`, in.User, month.Format(time.DateOnly))
		return nil, err
	}
	amount, err := in.Amount.Int64()
	if err != nil {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A quota is money, in the currency's smallest unit: a whole number."}
	}
	_, err = a.DB.ExecContext(r.Context(), `INSERT INTO quota (user_id, month_date, amount) VALUES (?, ?, ?) ON CONFLICT (user_id, month_date) DO UPDATE SET amount = excluded.amount`,
		in.User, month.Format(time.DateOnly), amount)
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "There's no such person."}
	}
	return nil, err
}

// setCall sets a manager's own figure for what a person will close in a month or a quarter,
// or with no amount takes it away.
func (a *api) setCall(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		User   int64        `json:"user_id"`
		Start  string       `json:"start_date"`
		Months int          `json:"months"`
		Amount *json.Number `json:"amount"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if !v.Admin && !slices.Contains(v.Mates, in.User) {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "A Manager calls the forecast of the people in their teams."}
	}
	if in.Months != 1 && in.Months != 3 {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A call is for a month (1) or a quarter (3)."}
	}
	start, _, err := a.period(in.Start, in.Months)
	if err != nil {
		return nil, err
	}
	if in.Amount == nil {
		_, err = a.DB.ExecContext(r.Context(), `DELETE FROM forecast_call WHERE user_id = ? AND start_date = ? AND months = ?`, in.User, start.Format(time.DateOnly), in.Months)
		return nil, err
	}
	amount, err := in.Amount.Int64()
	if err != nil {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A call is money, in the currency's smallest unit: a whole number."}
	}
	_, err = a.DB.ExecContext(r.Context(), `INSERT OR REPLACE INTO forecast_call (user_id, start_date, months, amount, called_by, called_at) VALUES (?, ?, ?, ?, ?, ?)`,
		in.User, start.Format(time.DateOnly), in.Months, amount, v.ID, a.e.Now().UTC().Format(time.RFC3339))
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "There's no such person."}
	}
	return nil, err
}

type quotaOf struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

func (a *api) quotas(ctx context.Context, v *base.Viewer, ran app.Ran) (map[string]any, error) {
	money := len(ran.Answer.Hidden) == 0 && len(ran.Answer.Values) > 0 && ran.Answer.Values[0].Kind == "currency"
	if ran.Asked.Get("target") != "quota" || ran.To.IsZero() || !money {
		return nil, nil
	}
	query, args := `SELECT u.name, sum(q.amount) FROM quota q JOIN "_user" u ON u.id = q.user_id WHERE q.month_date >= ? AND q.month_date < ?`,
		[]any{ran.From.Format(time.DateOnly), ran.To.Format(time.DateOnly)}
	if whose := ran.Report.Whose; whose != nil || !v.Admin {
		users := append([]int64{v.ID}, v.Mates...)
		if whose != nil {
			users = slices.DeleteFunc(slices.Clone(whose.Users), func(u int64) bool { return !v.Admin && !slices.Contains(users, u) })
		}
		query += ` AND q.user_id IN (` + base.Ints(append(users, 0)) + `)`
	}
	var of []quotaOf
	var total int64
	err := base.Each(ctx, a.DB, query+` GROUP BY q.user_id ORDER BY 2 DESC, u.name`, args, func(rows *sql.Rows) error {
		var q quotaOf
		err := rows.Scan(&q.Name, &q.Amount)
		of, total = append(of, q), total+q.Amount
		return err
	})
	if err != nil || len(of) == 0 {
		return nil, err
	}
	through := min(1, max(0, a.e.Now().Sub(ran.From).Seconds()/ran.To.Sub(ran.From).Seconds()))
	return map[string]any{"quotas": of, "target": total, "pace": int64(math.Round(float64(total) * through))}, nil
}
