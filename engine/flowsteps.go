package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/formula"
	"github.com/llocal-app/crm/i18n"
)

func (e *Engine) steps() {
	e.Step("set", StepKind{Check: checkSet, Do: doSet})
	e.Step("create", StepKind{Check: checkCreate, Do: doCreate})
	e.Step("tell", StepKind{Check: checkTell, Do: doTell})
	e.Step("assign", StepKind{Check: checkAssign, Do: doAssign})
	e.Step("wait", StepKind{Check: checkWait, Do: doWait})
	e.Step("ask", StepKind{Check: checkAsk, Do: doAsk})
	e.Step("call", StepKind{Check: checkCall, Outside: func(Step) func(*Doing) (string, error) { return call }, Do: doCall})
	e.Step("branch", StepKind{Check: checkBranch, Do: doBranch})
}

func checkSet(k *Checking) {
	if k.About() {
		checkValues(k, k.f.object)
	}
}

func checkCreate(k *Checking) {
	o, err := k.c.Object(k.st.Object)
	if err == nil && !o.stored() {
		err = refuse(400, "%s are not made here.", o.Plural)
	}
	if err != nil {
		k.Bad("object", err)
		return
	}
	checkValues(k, o)
}

func checkValues(k *Checking, o *Object) {
	if len(k.st.Values) == 0 {
		k.Bad("values", refuse(400, "Say which fields to set."))
	}
	for name, v := range k.st.Values {
		f := o.byName[name]
		if f == nil || f.Column == "" || f.ReadOnly && f.manual == nil {
			k.Bad("values."+name, refuse(400, "%s have no field called %s that can be set.", o.Plural, name))
			continue
		}
		if text, ok := v.(string); ok && strings.HasPrefix(text, "=") {
			if k.st.values[name] = k.Parse("values."+name, text[1:], gives[f.as()]); k.f.object == nil {
				delete(k.st.values, name)
			}
		} else if _, err := k.c.value(f, v, false); err != nil {
			k.Bad("values."+name, err)
		} else {
			k.st.values[name] = v
		}
	}
}

func doSet(d *Doing) error {
	values, labels, err := d.values(d.object())
	if err != nil {
		return err
	}
	d.Say("Would set "+strings.Join(labels, ", "), "Set "+strings.Join(labels, ", "))
	if d.dry {
		return nil
	}
	return d.e.Update(d.ctx, d.v, d.object().Name, d.r.record, values, nil)
}

// values works out what a set or a create gives each field: as stored, to be sent as a
// person sends it. A formula's money is in main units and its percent a fraction.
func (d *Doing) values(o *Object) (map[string]any, []string, error) {
	out, labels := map[string]any{}, []string{}
	for name, v := range d.st.values {
		f := o.byName[name]
		labels = append(labels, SentenceCase(f.Label))
		formula, ok := v.(*Formula)
		if !ok {
			out[name] = v
			continue
		}
		got, err := d.Eval(formula)
		if err != nil {
			return nil, nil, err
		}
		if n, ok := got.(float64); ok {
			switch f.as() {
			case "currency":
				got = int64(math.Round(n * math.Pow10(d.c.Company.Digits)))
			case "percent":
				got = n * 100
			}
		}
		out[name] = got
	}
	slices.Sort(labels)
	return out, labels, nil
}

func doCreate(d *Doing) error {
	into := d.c.objects[d.st.Object]
	values, _, err := d.values(into)
	if err != nil {
		return err
	}
	if _, given := values["owner_id"]; !given && values["owner_team_id"] == nil && into.Kind == "record" && d.row != nil {
		values["owner_id"] = d.row["owner_id"]
	}
	d.Say("Would make a "+strings.ToLower(into.Label), "Made a "+strings.ToLower(into.Label))
	return d.Make(into.Name, values)
}

func checkTell(k *Checking) {
	k.Whom()
	checkTold(k)
}

func checkTold(k *Checking) {
	s := k.st
	if strings.TrimSpace(s.Message) == "" {
		k.Bad("message", refuse(400, "Say what to tell them."))
	}
	if s.Role != "" && !slices.Contains(append([]string{"admin"}, k.c.roles...), s.Role) {
		k.Bad("role", refuse(400, "%s is not one of the CRM's roles.", s.Role))
	}
	if s.Round != 0 {
		k.Bad("round", refuse(400, "A message goes to a person, the owner, a team or a role."))
	}
	s.message = k.Message("message", s.Message)
}

func doTell(d *Doing) error {
	named, err := d.tellThem()
	d.Say("Would tell "+named, "Told "+named)
	return err
}

// tellThem puts the step's message on the bell of each person it is for, and names them.
func (d *Doing) tellThem() (string, error) {
	people, err := d.Whom()
	if err != nil {
		return "", err
	}
	message, err := d.Render(d.st.message)
	if err != nil {
		return "", err
	}
	named := make([]string, len(people))
	for i, p := range people {
		named[i] = d.User(p)
		if !d.dry {
			if err := d.w.tell(p, "flow", nullID(d.r.record), message, fmt.Sprintf("flow_run:%d:%d:%d", d.r.id, d.i, p)); err != nil {
				return "", err
			}
		}
	}
	return listed(named), nil
}

// Whom are the people a message goes to: active, and once each.
func (d *Doing) Whom() ([]int64, error) {
	query, arg := `SELECT id FROM _user WHERE id = ? AND gone_at IS NULL`, any(d.st.User)
	switch {
	case d.st.Owner:
		arg = d.row["owner_id"]
	case d.st.Manager:
		// The owner's manager; the owner, if none shares a team with them.
		boss, err := managerOf(d.ctx, d.q, d.row["owner_id"])
		if arg = d.row["owner_id"]; boss != 0 || err != nil {
			arg = boss
		}
		if err != nil {
			return nil, err
		}
	case d.st.Team != 0:
		query, arg = `SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, d.st.Team
	case d.st.Role == "admin":
		query, arg = `SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = ?))`, d.st.Role
	case d.st.Role != "":
		query, arg = `SELECT r.user_id FROM _user_role r JOIN _user u ON u.id = r.user_id WHERE r.role = ? AND u.gone_at IS NULL`, d.st.Role
	}
	return idsIn(d.ctx, d.q, query, arg)
}

// listed is names as a sentence lists them: "Tom", "Tom and Sam", "Tom, Sam and 3 more".
func listed(names []string) string {
	switch n := len(names); {
	case n == 0:
		return "nobody"
	case n == 1:
		return names[0]
	case n <= 3:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	default:
		return fmt.Sprintf("%s, %s and %d more", names[0], names[1], n-2)
	}
}

// managerOf is a Manager who shares a team with someone, or 0.
func managerOf(ctx context.Context, q queryer, user any) (int64, error) {
	var boss int64
	err := q.QueryRowContext(ctx, `SELECT r.user_id FROM _user_role r JOIN _user u ON u.id = r.user_id JOIN _user_group a ON a.user_id = r.user_id
		JOIN _user_group b ON b.group_id = a.group_id WHERE r.role = 'manager' AND b.user_id = ?1 AND r.user_id <> ?1 AND u.gone_at IS NULL ORDER BY r.user_id LIMIT 1`, user).Scan(&boss)
	return boss, ignore(err, sql.ErrNoRows)
}

func checkAssign(k *Checking) {
	if k.About() {
		k.Whom()
		if k.st.Owner || k.st.Role != "" {
			k.Bad("", refuse(400, "Give it to a person, a team, or a team's members in turn."))
		}
	}
}

func doAssign(d *Doing) error {
	values := map[string]any{"owner_id": d.st.User}
	to := d.User(d.st.User)
	switch {
	case d.st.Team != 0:
		values, to = map[string]any{"owner_team_id": d.st.Team, "owner_id": nil}, "the team "+d.Team(d.st.Team)
	case d.st.Round != 0:
		next, err := d.Taking(d.st.Round)
		if err != nil {
			return err
		}
		values["owner_id"], to = next, d.User(next)+", whose turn it was"
	}
	d.Say("Would give it to "+to, "Gave it to "+to)
	if d.dry {
		return nil
	}
	return d.e.Update(d.ctx, d.v, d.object().Name, d.r.record, values, nil)
}

// Taking is whose turn it is in a team, noted as given unless the run is a dry one: the member
// after the one the flow gave the last to, counting only those here and not away.
func (d *Doing) Taking(team int64) (int64, error) {
	var last int64
	if err := d.q.QueryRowContext(d.ctx, `SELECT coalesce(json_extract(turns, '$."' || ? || '"'), 0) FROM flow WHERE id = ?`, team, d.r.f.id).Scan(&last); err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	members, err := idsIn(d.ctx, d.q, `SELECT u.id FROM _user_group g JOIN _user u ON u.id = g.user_id LEFT JOIN user_setting s ON s.user_id = u.id
		WHERE g.group_id = ? AND u.gone_at IS NULL AND coalesce(s.is_away, 0) = 0 ORDER BY u.id`, team)
	if err != nil {
		return 0, err
	}
	if len(members) == 0 {
		return 0, refuse(400, "Nobody in %s can take it: everyone is away.", d.Team(team))
	}
	next := members[0]
	if i := slices.IndexFunc(members, func(m int64) bool { return m > last }); i >= 0 {
		next = members[i]
	}
	if d.dry {
		return next, nil
	}
	return next, d.w.exec(`UPDATE flow SET turns = json_set(turns, '$."' || ? || '"', ?) WHERE id = ?`, team, next, d.r.f.id)
}

func checkWait(k *Checking) {
	s := k.st
	long := s.Days != 0 || s.Hours != 0
	if s.Until != "" && (long || s.Holds != "" || s.Open) || s.Until == "" && !long || s.Days < 0 || s.Hours < 0 || s.Days*24+s.Hours > 366*24 {
		k.Bad("", refuse(400, "Wait some days or hours, up to a year, or until a date."))
	}
	s.until = k.Parse("until", s.Until, 0)
	if s.until != nil && s.until.Gives() != formula.Date && s.until.Gives() != formula.DateTime {
		k.Bad("until", refuse(400, "Until is a formula that gives a date or a time, like CloseDate - 7."))
	}
	s.holds = k.Parse("holds", s.Holds, formula.Checkbox)
}

func doWait(d *Doing) error {
	if d.st.holds != nil {
		return d.waitHolds()
	}
	now := d.e.Now()
	k, err := d.hours()
	if err != nil {
		return err
	}
	wake := k.later(now, d.st.Days, d.st.Hours)
	if d.st.until != nil {
		until, err := d.Eval(d.st.until)
		if err != nil {
			return err
		}
		text, _ := until.(string)
		if wake, err = time.ParseInLocation(time.DateOnly, text, d.c.zone); err != nil {
			wake, err = time.Parse(stamp, text)
		}
		if err != nil {
			return refuse(400, "Until came to no date, so there was nothing to wait for.")
		}
	}
	if !wake.After(now) {
		d.out.d.Did = "The time to wait for had passed"
		return nil
	}
	at := wake.UTC().Format(stamp)
	d.Say("Would wait until "+at, "Waiting until "+at)
	if d.out.d.Waiting = at; !d.dry {
		d.out.wake = &wake
	}
	return nil
}

// waitHolds keeps the run on its step until its condition holds of the record, or its limit
// passes; either way it then goes on. The step's first line says until when at most.
func (d *Doing) waitHolds() error {
	held, err := d.Eval(d.st.holds)
	if err != nil {
		return err
	}
	var deadline time.Time
	for _, line := range d.r.done {
		if line.Step == d.i && line.Waiting != "" {
			deadline, _ = time.Parse(stamp, line.Waiting)
		}
	}
	now := d.e.Now()
	switch {
	case held == true:
		d.Say("It holds now: it would go on", "It held, so it went on")
		return nil
	case !deadline.IsZero() && !deadline.After(now):
		d.out.d.Did = "It didn’t hold in time, so it went on"
		return nil
	case !deadline.IsZero():
		d.out.quiet = true
	default:
		k, err := d.hours()
		if err != nil {
			return err
		}
		deadline = k.later(now, d.st.Days, d.st.Hours)
	}
	at := deadline.UTC().Format(stamp)
	d.Say("Would wait until it holds, until "+at+" at most", "Waiting until it holds, until "+at+" at most")
	if d.out.d.Waiting = at; !d.dry {
		d.out.wake, d.out.stay = &deadline, true
	}
	return nil
}

// hours is what an open-hours wait counts in: the record's business hours, or the company's;
// nil for every hour, as a wait that is not one counts.
func (d *Doing) hours() (*calendar, error) {
	if !d.st.Open {
		return nil, nil
	}
	var hours sql.NullInt64
	if id, ok := d.row["business_hours_id"].(int64); ok {
		hours = sql.NullInt64{Int64: id, Valid: true}
	} else if err := d.q.QueryRowContext(d.ctx, `SELECT business_hours_id FROM company`).Scan(&hours); err != nil {
		return nil, err
	}
	return calendarOf(d.ctx, d.q, hours)
}

func checkAsk(k *Checking) {
	if !k.About() {
		return
	}
	k.Whom()
	if k.st.Role != "" || k.st.Round != 0 {
		k.Bad("", refuse(400, "Ask one person, the record's owner, or a team."))
	}
	k.st.message = k.Message("message", k.st.Message)
	// An Ask in a flow a change starts holds that change until answered, so nothing may act before it.
	if changes(k.f.trigger) && k.i > 0 && !slices.ContainsFunc(k.f.steps, func(x step) bool { return x.Do == "ask" }) {
		k.Bad("", refuse(400, "An Ask holds the change that started the flow until it is answered, so nothing comes before it: move it to the top, or start the flow when a record is made."))
	}
}

func doAsk(d *Doing) error {
	approver, approverTeam := nullID(d.st.User), nullID(d.st.Team)
	if d.st.Owner || d.st.Manager {
		if approver = d.row["owner_id"]; approver == nil {
			return refuse(400, "The %s has no owner to ask.", d.label())
		}
	}
	if d.st.Manager {
		boss, err := managerOf(d.ctx, d.q, approver)
		if err != nil {
			return err
		} else if boss == 0 {
			return refusing(400, i18n.T("flow.no_manager", "{owner} has no Manager in a team of theirs to ask.", "owner", d.User(num(approver))))
		}
		approver = boss
	}
	whom := d.User(num(approver))
	if d.st.Team != 0 {
		whom = "someone in " + d.Team(d.st.Team)
	}
	request, err := d.Render(d.st.message)
	if err != nil {
		return err
	}
	d.Say("Would ask "+whom+" to approve, and wait", "Asked "+whom+" to approve")
	if d.out.d.Waiting = "approval"; d.dry {
		return nil
	}
	w := d.w
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO approval (record_id, flow_run_id, requested_by, approver_id, approver_team_id, request, requested_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.r.record, d.r.id, nullID(d.r.starter), approver, approverTeam, request, w.now)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return refuse(400, "The %s already waits for an approval, so another can't be asked.", d.label())
	} else if err != nil {
		return err
	}
	asked, _ := res.LastInsertId()
	people := []int64{num(approver)}
	if d.st.Team != 0 {
		if people, err = w.ids(`SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, d.st.Team); err != nil {
			return err
		}
	}
	for _, p := range people {
		if err := w.tell(p, "approval", d.r.record, request, fmt.Sprint("approval:", asked)); err != nil {
			return err
		}
	}
	w.events = append(w.events, Event{d.object().Name, d.r.record})
	d.out.asked = true
	return nil
}

func checkCall(k *Checking) {
	if !k.Exists(`SELECT 1 FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, k.st.Webhook) {
		k.Bad("webhook", refuse(400, "Pick an address to call, from Setup's outside addresses."))
	}
}

func call(d *Doing) (did string, err error) {
	d.ahead.delivery, did, err = d.e.deliver(d.ctx, d.st.Webhook, d.r.id, d.r.record, d.r.f.name, d.payload(d.row), fmt.Sprintf("%d.%d", d.r.id, d.r.step))
	return did, err
}

func doCall(d *Doing) error {
	if d.dry {
		d.out.d.Did = "Would call " + d.Name(`SELECT name FROM webhook WHERE id = ?`, d.st.Webhook)
		return nil
	}
	d.out.d.Did, d.out.d.Delivery = d.ahead.did, d.ahead.delivery
	return d.ahead.err
}

// payload is what a call sends: the flow, the run, the step, what happened to the record
// (made, changed, deleted or restored, for a flow a save starts), each field's value before
// and after a change, and the record as it is stored.
func (d *Doing) payload(row map[string]any) []byte {
	record := map[string]any{}
	for k, v := range row {
		if !strings.HasPrefix(k, "_") {
			record[k] = v
		}
	}
	if o := d.r.f.object; o != nil {
		record["object"] = o.Name
	}
	sent := map[string]any{"flow": d.r.f.name, "run": d.r.id, "step": d.r.step + 1, "record": record, "sent_at": d.e.now()}
	var cause struct {
		Event string `json:"event"`
	}
	json.Unmarshal(d.r.cause, &cause)
	if cause.Event != "" {
		sent["event"] = cause.Event
	}
	if len(d.r.changed) > 2 {
		sent["changed"] = d.r.changed
	}
	body, _ := json.Marshal(sent)
	return body
}

func checkBranch(k *Checking) {
	if k.About() {
		if k.st.If == "" {
			k.Bad("if", refusing(400, i18n.T("flow.branch_if", "Say what the If asks of the record.")))
		}
		if k.st.On == "yes" || k.st.On == "no" {
			k.Bad("on", refusing(400, i18n.T("flow.branch_once", "An If inside an If isn’t offered: give the step its own Only if.")))
		}
	}
}

func doBranch(d *Doing) error {
	yes, err := d.Eval(d.st.cond)
	if err != nil {
		return err
	}
	if yes == true {
		d.out.d.Answer = "yes"
		d.Say("It holds: the If steps would run", "It held: the If steps ran")
	} else {
		d.out.d.Answer = "no"
		d.Say("It doesn’t hold: the Otherwise steps would run", "It didn’t hold: the Otherwise steps ran")
	}
	return nil
}
