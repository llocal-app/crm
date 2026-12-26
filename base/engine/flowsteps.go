package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

func (e *Engine) baseSteps() {
	e.Step("set", StepKind{Check: checkSet, Do: doSet})
	e.Step("create", StepKind{Check: checkCreate, Leaves: func(s *facts, st Step) { s.made = s.c.ByName[st.Object] }, Do: doCreate})
	e.Step("tell", StepKind{Check: checkTell, Do: doTell})
	e.Step("assign", StepKind{Check: checkAssign, Do: doAssign})
	e.Step("wait", StepKind{Check: checkWait, Do: doWait})
	e.Step("ask", StepKind{Check: checkAsk, Do: doAsk})
	e.Step("call", StepKind{Names: map[string]string{"webhook": "webhook"}, Check: checkCall, Leaves: func(s *facts, st Step) { s.answered = s.answered || st.Answer }, Outside: func(Step) func(*Doing) (string, error) { return call }, Do: doCall})
	e.Step("branch", StepKind{Check: checkBranch, Do: doBranch})
	e.Step("if", StepKind{Check: func(*Checking) {}, Inside: (*Checking).insideIf, Do: doIf})
	e.Step("each", StepKind{Check: checkEach, Inside: (*Checking).insideEach, Do: doEach})
	e.Step("find", StepKind{Check: checkFind, Leaves: func(s *facts, st Step) { s.found = s.c.ByName[st.Object] }, Do: doFind})
	e.Step("keep", StepKind{Check: checkKeep, Leaves: func(s *facts, st Step) { s.kept = append(s.kept, st.Name) }, Do: doKeep})
	e.Step("clone", StepKind{Check: checkClone, Leaves: func(s *facts, _ Step) { s.made = s.on }, Do: doClone})
	e.Step("delete", StepKind{Check: func(k *Checking) { k.About() }, Do: doDelete})
	e.Step("link", StepKind{Check: checkLink, Do: doLink})
	e.Step("unlink", StepKind{Check: checkLink, Do: doLink})
	e.Step("comment", StepKind{Check: checkComment, Do: doComment})
	e.Step("mail", StepKind{Check: checkMail, Do: doMail})
	e.Roads("flow", BySharedBox, ByNoticeBox)
	e.Step("watch", StepKind{Check: checkWatch, Do: doWatch})
	e.Step("unwatch", StepKind{Check: checkWatch, Do: doWatch})
	e.Step("elsewhere", StepKind{Own: func() any { return new(Beyond) }, Check: checkBeyond, Outside: func(Step) func(*Doing) (string, error) { return reachBeyond }, Do: doBeyond,
		Across: func(own any) string { return own.(*Beyond).App }, Fits: e.fitsBeyond})
	e.Step("log", StepKind{Check: checkComment, Do: doLog})
}

func checkSet(k *Checking) {
	if k.About() {
		checkValues(k, k.on)
	}
}

func checkCreate(k *Checking) {
	o, err := k.c.Object(k.st.Object)
	if err == nil && !o.Stored() {
		err = Refusing(400, i18n.T("flow.not_made", "{plural} are not made here.", "plural", o.Plural))
	}
	if err != nil {
		k.Bad("object", err)
		return
	}
	checkValues(k, o)
}

func checkValues(k *Checking, o *Object) {
	if len(k.st.Values) == 0 && k.st.Do != "clone" {
		k.Bad("values", Refusing(400, i18n.T("flow.which_fields", "Say which fields to set.")))
	}
	for name, v := range k.st.Values {
		f := o.byName[name]
		if f == nil || f.Column == "" || f.ReadOnly && f.manual == nil {
			k.Bad("values."+name, Refusing(400, i18n.T("flow.cant_set", "{plural} have no field called {name} that can be set.", "plural", o.Plural, "name", name)))
			continue
		}
		if text, ok := v.(string); ok && strings.HasPrefix(text, "=") {
			if k.st.values[name] = k.Parse("values."+name, text[1:], gives[f.As()]); k.on == nil {
				delete(k.st.values, name)
			}
		} else if strings.Contains(text, "{{") {
			k.st.values[name] = k.Message("values."+name, text)
		} else if k.e.valuesNamed != nil && text != "" && (f.Lookup != "" && strings.Trim(text, "0123456789;") != "" || f.Type == "stage" && k.stands(o, text)) {
			k.st.values[name] = []MergePart{{Text: text}, {}}
		} else if _, err := k.c.Value(f, v, false); err != nil {
			k.Bad("values."+name, err)
		} else {
			k.st.values[name] = v
		}
	}
}

// stands says whether a stage goes by a name where the flow is: everybody's, or the own of a place it is kept to.
func (k *Checking) stands(o *Object, name string) bool {
	return slices.ContainsFunc(k.c.Pipelines, func(p *Pipeline) bool {
		return p.Object == o.Name && slices.ContainsFunc(p.Stages, func(s *Stage) bool {
			return strings.EqualFold(s.Name, name) && (s.Place == nil || len(k.Within()) == 0 || slices.Contains(k.Within(), s.Place.ID))
		})
	})
}

func doSet(d *Doing) error {
	values, labels, err := d.values(d.Object())
	if err != nil {
		return err
	}
	d.Say("Would set "+strings.Join(labels, ", "), "Set "+strings.Join(labels, ", "))
	return d.Change(values)
}

func (d *Doing) values(o *Object) (map[string]any, []string, error) {
	out, labels := map[string]any{}, []string{}
	for name, v := range d.st.values {
		f := o.byName[name]
		labels = append(labels, SentenceCase(f.Label))
		switch v := v.(type) {
		case *Formula:
			got, err := d.Eval(v)
			if err != nil {
				return nil, nil, err
			}
			out[name] = d.scaled(f, got)
		case []MergePart:
			got, err := d.worth(v, f)
			if err != nil {
				return nil, nil, err
			}
			out[name] = got
		default:
			out[name] = v
		}
	}
	slices.Sort(labels)
	if d.e.valuesNamed != nil && !d.Dry {
		var err error
		if out, err = d.e.valuesNamed(d, o, out); err != nil {
			return nil, nil, err
		}
	}
	return out, labels, nil
}

func doCreate(d *Doing) error {
	into := d.C.ByName[d.st.Object]
	values, _, err := d.values(into)
	if err != nil {
		return err
	}
	if _, given := values["owner_id"]; !given && values["owner_team_id"] == nil && into.Kind == "record" && d.Row != nil {
		values["owner_id"] = d.Row["owner_id"]
	}
	d.Say("Would make a "+strings.ToLower(into.Label), "Made a "+strings.ToLower(into.Label))
	return d.Make(into.Name, values)
}

func checkTell(k *Checking) {
	k.Whom()
	CheckTold(k)
}

func CheckTold(k *Checking) {
	s := k.st
	if strings.TrimSpace(s.Message) == "" {
		k.Bad("message", Refusing(400, i18n.T("flow.tell_what", "Say what to tell them.")))
	}
	if s.Role != "" && !slices.Contains(append([]string{"admin"}, k.c.roles...), s.Role) {
		k.Bad("role", Refusing(400, i18n.T("flow.no_role", "{role} is not one of {app}'s roles.", "role", s.Role)))
	}
	if s.Round != 0 {
		k.Bad("round", Refusing(400, i18n.T("flow.tell_whom", "A message goes to a person, the owner, a team or a role.")))
	}
	s.message = k.Message("message", s.Message)
}

func doTell(d *Doing) error {
	named, err := d.TellThem()
	d.Say("Would tell "+named, "Told "+named)
	return err
}

func (d *Doing) TellThem() (string, error) {
	people, err := d.Whom()
	if err != nil {
		return "", err
	}
	named := make([]string, len(people))
	for i, p := range people {
		named[i] = d.User(p)
		if err := d.readBy(p, func() error {
			message, err := d.Message()
			if err != nil || d.Dry {
				return err
			}
			return CmpErr(d.W.counts(), d.W.Ring(p, "flow", NullID(d.id), d.W.Me(), fmt.Sprintf("flow_run:%s:%d", d.once(), p), message))
		}); err != nil {
			return "", err
		}
	}
	return Listed(named), nil
}

// readBy has a flow kept to a place say something to a person no further than they may read it too.
func (d *Doing) readBy(person int64, say func() error) error {
	if d.r.f.kept() && person != 0 {
		them, err := d.e.People(d.Ctx, person)
		if err != nil {
			return err
		}
		was := d.reads
		d.reads = together(was, them)
		defer func() { d.reads = was }()
	}
	return say()
}

func (d *Doing) Whom() ([]int64, error) {
	query, arg := `SELECT id FROM _user WHERE id = ? AND gone_at IS NULL`, any(d.st.User)
	switch {
	case len(d.st.Users) > 0:
		return idsIn(d.Ctx, d.Q, `SELECT id FROM _user WHERE id IN (`+Ints(d.st.Users)+`) AND gone_at IS NULL ORDER BY name`)
	case d.st.Person:
		arg = d.r.starter
	case d.st.Field != "":
		var err error
		if arg, err = d.e.ValueAt(d.Ctx, d.Q, d.C, d.who(), d.on, d.id, d.st.Field); err != nil {
			return nil, err
		} else if many := several(arg); len(many) > 0 {
			return idsIn(d.Ctx, d.Q, `SELECT id FROM _user WHERE id IN (`+Ints(many)+`) AND gone_at IS NULL ORDER BY name`)
		}
	case d.st.Owner:
		arg = d.Row["owner_id"]
	case d.st.Manager:
		boss, err := ManagerOf(d.Ctx, d.Q, d.Row["owner_id"])
		if arg = d.Row["owner_id"]; boss != 0 || err != nil {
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
	return idsIn(d.Ctx, d.Q, query, arg)
}

func Listed(names []string) string {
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

func ManagerOf(ctx context.Context, q Queryer, user any) (int64, error) {
	var boss int64
	err := q.QueryRowContext(ctx, `SELECT r.user_id FROM _user_role r JOIN _user u ON u.id = r.user_id JOIN _user_group a ON a.user_id = r.user_id
		JOIN _user_group b ON b.group_id = a.group_id WHERE r.role = 'manager' AND b.user_id = ?1 AND r.user_id <> ?1 AND u.gone_at IS NULL ORDER BY r.user_id LIMIT 1`, user).Scan(&boss)
	return boss, Ignore(err, sql.ErrNoRows)
}

func checkAssign(k *Checking) {
	if !k.About() {
		return
	}
	k.Whom()
	if k.st.Owner || k.st.Role != "" || k.st.Here && (k.e.flowPlaces == nil || k.e.flowPlaces.People == nil) {
		k.Bad("", Refusing(400, i18n.T("flow.give_whom", "Give it to a person, a team, or a team's members in turn.")))
	}
	if how := k.st.How; how != "" && (!slices.Contains([]string{"turn", "fewest", "random"}, how) || k.st.Round == 0 && len(k.st.Users) == 0 && !k.st.Here) {
		k.Bad("how", Refusing(400, i18n.T("flow.give_how", "A team’s members, or several people, take it in turn, by who has fewest open, or at random.")))
	}
}

func doAssign(d *Doing) error {
	values := map[string]any{"owner_id": d.st.User}
	to := d.User(d.st.User)
	switch {
	case d.st.Team != 0:
		values, to = map[string]any{"owner_team_id": d.st.Team, "owner_id": nil}, "the team "+d.Team(d.st.Team)
	case d.st.Round != 0 || len(d.st.Users) > 0 || d.st.Here:
		next, err := d.taking()
		if err != nil {
			return err
		}
		values["owner_id"], to = next, d.User(next)+map[string]string{"": ", whose turn it was", "turn": ", whose turn it was", "fewest": ", who had fewest open", "random": ", at random"}[d.st.How]
	case d.st.User == 0:
		named, err := d.Whom()
		if err != nil {
			return err
		} else if len(named) == 0 {
			return Refusing(400, i18n.T("flow.nobody_named", "There is nobody there to give it to."))
		}
		values["owner_id"], to = named[0], d.User(named[0])
	}
	d.Say("Would give it to "+to, "Gave it to "+to)
	return d.Change(values)
}

func (d *Doing) taking() (int64, error) {
	members, err := d.present(d.st.Round)
	if err != nil {
		return 0, err
	}
	switch d.st.How {
	case "random":
		return members[rand.IntN(len(members))], nil
	case "fewest":
		if members, err = d.fewest(members); err != nil {
			return 0, err
		}
	}
	return d.next(d.st.Round, members)
}

func (d *Doing) fewest(members []int64) ([]int64, error) {
	s := d.e.Select(d.C, d.who(), d.on, d.who() == nil)
	s.restrict(&Query{})
	s.Where = append(s.Where, "r.owner_id IN ("+Ints(members)+")")
	var closed []int64
	for _, st := range d.C.StageByID {
		if st.Pipeline.Object == d.on.Name && st.kind != define.Open {
			closed = append(closed, st.ID)
		}
	}
	for _, f := range d.on.Fields {
		if f.Type == "stage" && len(closed) > 0 {
			s.Where = append(s.Where, "coalesce("+s.column(s.root, f)+", 0) NOT IN ("+Ints(closed)+")")
		}
	}
	has := map[int64]int{}
	query, args := s.SQL("r.owner_id, count(*)", " GROUP BY r.owner_id")
	if err := Each(d.Ctx, d.Q, query, args, func(rows *sql.Rows) error {
		var who int64
		var n int
		err := rows.Scan(&who, &n)
		has[who] = n
		return err
	}); err != nil {
		return nil, err
	}
	least := has[slices.MinFunc(members, func(a, b int64) int { return has[a] - has[b] })]
	return slices.DeleteFunc(members, func(m int64) bool { return has[m] > least }), nil
}

func (d *Doing) present(team int64) ([]int64, error) {
	among := d.st.Users
	if d.st.Here {
		var err error
		if among, err = d.e.flowPlaces.People(d.Ctx, d.Q, d.e.flowPlaces.Of(d.on, d.Row)); err != nil {
			return nil, err
		}
	}
	from, args := `SELECT u.id FROM _user u LEFT JOIN user_setting s ON s.user_id = u.id WHERE u.id IN (`+Ints(among)+`)`, []any{}
	if team != 0 {
		from, args = `SELECT u.id FROM _user_group g JOIN _user u ON u.id = g.user_id LEFT JOIN user_setting s ON s.user_id = u.id WHERE g.group_id = ?`, []any{team}
	}
	members, err := idsIn(d.Ctx, d.Q, from+` AND u.gone_at IS NULL AND coalesce(s.is_away, 0) = 0 ORDER BY u.id`, args...)
	if err == nil && len(members) == 0 && team == 0 {
		err = Refusing(400, i18n.T("flow.people_away", "None of them can take it: everyone is away."))
	} else if err == nil && len(members) == 0 {
		err = Refusing(400, i18n.T("flow.all_away", "Nobody in {team} can take it: everyone is away.", "team", d.Team(team)))
	}
	return members, err
}

func (d *Doing) Taking(team int64) (int64, error) {
	members, err := d.present(team)
	if err != nil {
		return 0, err
	}
	return d.next(team, members)
}

func (d *Doing) next(team int64, members []int64) (int64, error) {
	var last int64
	if err := d.Q.QueryRowContext(d.Ctx, `SELECT coalesce(json_extract(turns, '$."' || ? || '"'), 0) FROM flow WHERE id = ?`, team, d.r.f.id).Scan(&last); err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	next := members[0]
	if i := slices.IndexFunc(members, func(m int64) bool { return m > last }); i >= 0 {
		next = members[i]
	}
	if d.Dry {
		return next, nil
	}
	return next, d.W.Exec(`UPDATE flow SET turns = json_set(turns, '$."' || ? || '"', ?) WHERE id = ?`, team, next, d.r.f.id)
}

func (k *Checking) once() bool {
	if k.each >= 0 {
		k.Bad("do", Refusing(400, i18n.T("flow.once_only", "This step stops the whole run, so it isn’t put inside a For each.")))
	}
	return k.each >= 0
}

func checkWait(k *Checking) {
	if k.once() {
		return
	}
	s := k.st
	long := s.Days != 0 || s.Hours != 0
	if s.Until != "" && (long || s.Holds != "" || s.Open) || s.Until == "" && !long || s.Days < 0 || s.Hours < 0 || s.Days*24+s.Hours > 366*24 {
		k.Bad("", Refusing(400, i18n.T("flow.wait_how", "Wait some days or hours, up to a year, or until a date.")))
	}
	s.until = k.Parse("until", s.Until, 0)
	if s.until != nil && s.until.Gives() != formula.Date && s.until.Gives() != formula.DateTime {
		k.Bad("until", Refusing(400, i18n.T("flow.until_form", "Until is a formula that gives a date or a time, like CloseDate - 7.")))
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
		if wake, err = time.ParseInLocation(time.DateOnly, text, d.C.zone); err != nil {
			wake, err = time.Parse(Stamp, text)
		}
		if err != nil {
			return Refusing(400, i18n.T("flow.until_none", "Until came to no date, so there was nothing to wait for."))
		}
	}
	if !wake.After(now) {
		d.out.d.Did = "The time to wait for had passed"
		return nil
	}
	at := wake.UTC().Format(Stamp)
	d.Say("Would wait until "+at, "Waiting until "+at)
	if d.out.d.Waiting = at; !d.Dry {
		d.out.wake = &wake
	}
	return nil
}

func (d *Doing) waitHolds() error {
	held, err := d.Eval(d.st.holds)
	if err != nil {
		return err
	}
	var deadline time.Time
	for _, line := range d.r.done {
		if line.Step == d.i && line.Waiting != "" {
			deadline, _ = time.Parse(Stamp, line.Waiting)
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
	at := deadline.UTC().Format(Stamp)
	d.Say("Would wait until it holds, until "+at+" at most", "Waiting until it holds, until "+at+" at most")
	if d.out.d.Waiting = at; !d.Dry {
		d.out.wake, d.out.stay = &deadline, true
	}
	return nil
}

func (d *Doing) hours() (*OpenHours, error) {
	if !d.st.Open {
		return nil, nil
	}
	var hours sql.NullInt64
	if id, ok := d.Row["business_hours_id"].(int64); ok {
		hours = sql.NullInt64{Int64: id, Valid: true}
	} else if err := d.Q.QueryRowContext(d.Ctx, `SELECT business_hours_id FROM company`).Scan(&hours); err != nil {
		return nil, err
	}
	return OpenHoursOf(d.Ctx, d.Q, hours)
}

func checkAsk(k *Checking) {
	if !k.About() || k.once() {
		return
	}
	k.Whom()
	if k.st.Role != "" || k.st.Round != 0 {
		k.Bad("", Refusing(400, i18n.T("flow.ask_whom", "Ask one person, the record's owner, or a team.")))
	}
	k.Worded()
	if changes(k.f.trigger) && len(k.f.spec.Match) > 0 {
		k.Bad("", Refusing(400, i18n.T("flow.ask_match", "An Ask holds the change before it is made, so what the flow asks of it is written as a condition on its fields.")))
	}
	if changes(k.f.trigger) && k.i > 0 && !slices.ContainsFunc(k.f.steps[:k.i], func(x step) bool { return x.Do == "ask" }) {
		k.Bad("", Refusing(400, i18n.T("flow.ask_first", "An Ask holds the change that started the flow until it is answered, so nothing comes before it: move it to the top, or start the flow when a record is made.")))
	}
}

func doAsk(d *Doing) error {
	approver, approverTeam := NullID(d.st.User), NullID(d.st.Team)
	if d.st.Owner || d.st.Manager {
		if approver = d.Row["owner_id"]; approver == nil {
			return Refusing(400, i18n.T("flow.no_owner", "The {object} has no owner to ask.", "object", d.Label()))
		}
	}
	if d.st.Manager {
		boss, err := ManagerOf(d.Ctx, d.Q, approver)
		if err != nil {
			return err
		} else if boss == 0 {
			return Refusing(400, i18n.T("flow.no_manager", "{owner} has no Manager in a team of theirs to ask.", "owner", d.User(Num(approver))))
		}
		approver = boss
	}
	whom := d.User(Num(approver))
	if d.st.Team != 0 {
		whom = "someone in " + d.Team(d.st.Team)
	}
	request, err := d.Message()
	if err != nil {
		return err
	}
	d.Say("Would ask "+whom+" to approve, and wait", "Asked "+whom+" to approve")
	if d.out.d.Waiting = "approval"; d.Dry {
		return nil
	}
	w := d.W
	if err := w.counts(); err != nil {
		return err
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO approval (record_id, flow_run_id, requested_by, approver_id, approver_team_id, request, requested_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.id, d.r.id, NullID(d.r.starter), approver, approverTeam, request, w.Now)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return Refusing(400, i18n.T("flow.already_asked", "The {object} already waits for an approval, so another can't be asked.", "object", d.Label()))
	} else if err != nil {
		return err
	}
	asked, _ := res.LastInsertId()
	people := []int64{Num(approver)}
	if d.st.Team != 0 {
		if people, err = w.IDs(`SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, d.st.Team); err != nil {
			return err
		}
	}
	for _, p := range people {
		if err := w.Tell(p, "approval", d.id, request, fmt.Sprint("approval:", asked)); err != nil {
			return err
		}
	}
	w.Events = append(w.Events, Event{Object: d.on.Name, ID: d.id})
	d.out.asked = true
	return nil
}

func checkCall(k *Checking) {
	s := k.st
	if !k.Exists(`SELECT 1 FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, s.Webhook) {
		k.Bad("webhook", Refusing(400, i18n.T("flow.pick_address", "Pick an address to call, from Setup's outside addresses.")))
	}
	if s.Method != "" && !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, s.Method) {
		k.Bad("method", Refusing(400, i18n.T("flow.call_method", "An address is called with GET, POST, PUT, PATCH or DELETE.")))
	}
	s.path = k.Message("path", s.Path)
	k.Worded()
}

func call(d *Doing) (did string, err error) {
	if d.spent() {
		return "", errSpent
	}
	path, err := d.Render(d.st.path)
	if err != nil {
		return "", err
	}
	body, err := d.payload(d.Row)
	if err != nil {
		return "", err
	}
	if d.st.Step.Message != "" {
		written, err := d.Message()
		if err != nil {
			return "", err
		}
		body = []byte(written)
	}
	if d.st.Method == "GET" {
		body = nil
	}
	ask := asking{Method: d.st.Method, Path: path, Answer: d.st.Answer, Hushed: d.r.told, body: body}
	d.ahead.delivery, d.ahead.answer, did, err = d.e.deliver(d.Ctx, d.st.Webhook, d.r.id, d.id, d.r.f.name, ask, strings.ReplaceAll(d.once(), ":", "."))
	return did, err
}

func doCall(d *Doing) error {
	if d.Dry {
		d.out.d.Did = "Would call " + d.Name(`SELECT name FROM webhook WHERE id = ?`, d.st.Webhook)
		return nil
	}
	if d.out.d.Did, d.out.d.Delivery = d.ahead.did, d.ahead.delivery; d.st.Answer {
		d.r.kept.Answer = d.ahead.answer
		if a := d.ahead.answer; a != nil && a.hushed != "" {
			d.r.kept.Hushed, d.r.kept.Unsaid = a.hushed, false
			d.Tells(i18n.T("flow.did.call_hushed", "Called {name}: it answered {status}, {n, plural, one {# byte} other {# bytes}} of {kind, select, json {JSON} text {text} other {data}}. What it says isn’t kept, as that address is sent headers of its own",
				"name", a.hushed, "status", a.Status, "n", a.size, "kind", a.kind))
		}
	}
	return CmpErr(d.W.counts(), d.ahead.err)
}

func (d *Doing) payload(row map[string]any) ([]byte, error) {
	record := map[string]any{}
	for k, v := range row {
		if !strings.HasPrefix(k, "_") {
			record[k] = v
		}
	}
	if d.on != nil {
		record["object"] = d.on.Name
	}
	sent := map[string]any{"flow": d.r.f.name, "run": d.r.id, "step": d.i + 1, "record": record, "sent_at": d.e.Stamp()}
	var cause struct {
		Event string    `json:"event"`
		Setup *settling `json:"setup"`
	}
	json.Unmarshal(d.r.cause, &cause)
	if cause.Event != "" {
		sent["event"] = cause.Event
	}
	if cause.Setup != nil {
		delete(sent, "record")
		sent["setup"] = cause.Setup
	}
	if s := d.facts(); len(d.r.changed) > 2 {
		if sent["changed"] = s.changed(); s.err != nil {
			return nil, s.err
		}
	}
	for _, add := range d.e.payloads {
		if err := add(d, sent); err != nil {
			return nil, err
		}
	}
	return json.Marshal(sent)
}

// Payload adds to what a call that says nothing of its own is sent.
func (e *Engine) Payload(add func(d *Doing, sent map[string]any) error) {
	e.payloads = append(e.payloads, add)
}

func checkBranch(k *Checking) {
	if k.About() {
		if k.st.If == "" {
			k.Bad("if", Refusing(400, i18n.T("flow.branch_if", "Say what the If asks of the record.")))
		}
		if k.st.On == "yes" || k.st.On == "no" {
			k.Bad("on", Refusing(400, i18n.T("flow.branch_once", "An If inside an If isn’t offered: give the step its own Only if.")))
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
