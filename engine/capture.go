package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Activity capture: one decision before every automatic write of a person's mail, their
// calendar's events and Zoom's finished meetings. It is made for each message and each
// meeting, never inherited from its thread, and the first step that matches decides:
//
//  1. Internal: nobody on it is outside the company. Nothing is written, not even addresses.
//  2. Never: an address or domain the company or the person never captures, someone at an
//     account switched off for capture, or what a person said is not sales.
//  3. Noise: automatic mail, a list's, a machine's, the company's role addresses that are not
//     sales, a meeting too big to be a sale. Nothing is written.
//  4. Known: someone outside is a lead or contact, or at an account's domain: kept on them.
//  5. Two-way: strangers the person wrote to, invited or met: kept, theirs alone, on nothing.
//  6. Inbound: a stranger who wrote first: held, the person's alone and on nothing, for
//     heldFor, in their From outside list, then gone for good. Not what their mailbox filed
//     away from their own mail (Gmail's Updates, Promotions, Social, Forums).
//
// A form's mail is judged as its visitor's. Where a person keeps strangers' mail only for some
// of their addresses, 5 and 6 hold for mail to or from those alone.
//
// "The company" is its domains (Setup's list, filled from the mailboxes connected), the
// domains of the addresses of the people who use the CRM, unless anyone can have one there,
// those addresses themselves and each person's own other addresses. What a person files by
// hand stands, whatever it holds: only what arrives by itself is asked.

// heldFor is how long a stranger's first mail waits to be filed, counted from when it came.
const heldFor = 14 * 24 * time.Hour

// crowd is how many people a meeting has before it is no sale's: an all-hands, a webinar.
const crowd = 25

// offeredRoles are the role addresses Setup offers to mark as not sales.
var offeredRoles = []string{"jobs", "careers", "hr", "legal", "billing", "invoices"}

// machine is the part before the @ of an address no person reads, alone or after a service's
// name: noreply, payments-noreply, drive-shares-dm-noreply.
var machine = regexp.MustCompile(`^([a-z0-9]+[-_.])*(no[-_.]?reply|do[-_.]?not[-_.]?reply|notifications?|mailer[-_.]?daemon|postmaster|bounces?)([-+._].*)?$`)

// domainForm is a domain as Setup takes one.
var domainForm = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// capturer is what one person's capture is judged by.
type capturer struct {
	own   map[string]bool // the company's domains
	ours  map[string]bool // its people's addresses, and their own others
	yours map[string]bool // the person's own addresses
	homes map[string]bool // and the domains they are at, where not anyone can have one
	never []string        // the company's never rules and the person's: an address or *@domain
	roles map[string]bool // the company's role addresses that are not sales, by the part before the @
	user  int64
	name  string // the person's own name, as normalName has it
}

// capturing is what a person's capture is judged by now.
func (e *Engine) capturing(ctx context.Context, user int64) (*capturer, error) {
	k := &capturer{own: map[string]bool{}, ours: map[string]bool{}, yours: map[string]bool{}, homes: map[string]bool{}, roles: map[string]bool{}, user: user}
	if err := base.Each(ctx, e.DB(), `SELECT domain, 1, '', 0, 0 FROM company_domain UNION ALL SELECT lower(email), 0, name, id, 0 FROM _user WHERE email <> ''
		UNION ALL SELECT address, 0, '', user_id, 1 FROM user_address
		UNION ALL SELECT a.address, 0, '', m.user_id, 1 FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id WHERE m.user_id IS NOT NULL`, nil, func(rows *sql.Rows) error {
		var a, name string
		var domain, other bool
		var id int64
		err := rows.Scan(&a, &domain, &name, &id, &other)
		switch {
		case domain:
			k.own[a] = true
		default:
			k.ours[a] = true
			_, d, _ := strings.Cut(a, "@")
			free := base.NormalDomain(d) == ""
			if !other && !free {
				k.own[d] = true
			}
			if id != user {
				break
			}
			k.yours[a], k.homes[d] = true, !free
			if !other {
				k.name = base.NormalName(name, false)
			}
		}
		return err
	}); err != nil {
		return nil, err
	}
	if err := base.Each(ctx, e.DB(), `SELECT pattern FROM capture_rule WHERE user_id IS NULL OR user_id = ?`, []any{user}, func(rows *sql.Rows) error {
		var p string
		err := rows.Scan(&p)
		k.never = append(k.never, p)
		return err
	}); err != nil {
		return nil, err
	}
	var roles string
	if err := e.DB().QueryRowContext(ctx, `SELECT capture_roles FROM company`).Scan(&roles); err != nil {
		return nil, err
	}
	var list []string
	json.Unmarshal([]byte(roles), &list)
	for _, r := range list {
		k.roles[r] = true
	}
	return k, nil
}

// inside says an address is the company's.
func (k *capturer) inside(a string) bool {
	_, d, _ := strings.Cut(a, "@")
	return k.ours[a] || k.own[d]
}

// among says one of these addresses is on a list of addresses and *@domains.
func among(list []string, addresses ...string) bool {
	return slices.ContainsFunc(addresses, func(a string) bool {
		_, d, _ := strings.Cut(a, "@")
		return slices.ContainsFunc(list, func(p string) bool {
			on, ok := strings.CutPrefix(p, "*@")
			return p == a || ok && (d == on || strings.HasSuffix(d, "."+on))
		})
	})
}

// shut says an address is one never captured.
func (k *capturer) shut(a string) bool { return among(k.never, a) }

// form is whose a form's mail is: sent by a machine, or from an address of the company's own to the
// company alone, it names the one person outside to answer.
func (k *capturer) form(m Message) *mail.Address {
	home := func(a string) bool {
		_, d, _ := strings.Cut(a, "@")
		return k.inside(a) || k.homes[d]
	}
	// A colleague who has answers go to an address outside is no form.
	own := home(m.From) && (k.yours[m.From] || !k.ours[m.From]) && !slices.ContainsFunc(slices.Concat(m.To, m.Cc), func(a string) bool { return !home(strings.ToLower(a)) })
	to, err := base.ParseAddresses(m.ReplyTo)
	if err != nil || len(to) != 1 || bulk(m) && !generated(m) || !own && !k.noisy(m.From) {
		return nil
	}
	visitor := &mail.Address{Name: to[0].Name, Address: strings.ToLower(to[0].Address)}
	if !base.EmailForm.MatchString(visitor.Address) || k.noisy(visitor.Address) || home(visitor.Address) {
		return nil
	}
	return visitor
}

// self says an address anyone could have is the person's own, by its name or the name it came with.
func (k *capturer) self(a, name string) bool {
	local, d, _ := strings.Cut(a, "@")
	if k.name == "" || !slices.Contains(base.FreeMailDomains, d) {
		return false
	}
	joined := strings.ReplaceAll(k.name, " ", "")
	return name != "" && base.NormalName(name, false) == k.name || strings.ReplaceAll(base.NormalName(local, false), " ", "") == joined
}

// noisy says an address is no person's, or a role of the company's that is not sales.
func (k *capturer) noisy(a string) bool {
	local, d, _ := strings.Cut(a, "@")
	return machine.MatchString(local) || k.own[d] && k.roles[local]
}

// generated says a machine wrote a message as somebody asked it to, as a form does: no list's, and no answer of its own.
func generated(m Message) bool {
	how, _, _ := strings.Cut(strings.ToLower(m.Header("Auto-Submitted")), ";")
	return strings.TrimSpace(how) == "auto-generated" && m.Header("List-Id") == "" && m.Header("List-Unsubscribe") == ""
}

// bulk says a message's headers mark it as sent by a machine or to a list.
func bulk(m Message) bool {
	return m.Automatic() || m.Header("List-Id") != "" || m.Header("List-Unsubscribe") != ""
}

// gone says a person said one of these refs is not sales, or it is a private event's.
func (e *Engine) gone(ctx context.Context, refs ...string) (bool, error) {
	listed, _ := json.Marshal(refs)
	var n int
	err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM capture_gone WHERE ref IN (SELECT value FROM json_each(?))`, string(listed)).Scan(&n)
	return n > 0, err
}

// known is a lead or contact an address belongs to, and whether their account is captured.
type known struct {
	id      int64
	account sql.NullInt64
	off     bool
}

// whose is the lead or contact an outside address belongs to; ok false when none.
func (e *Engine) whose(ctx context.Context, a string) (known, bool, error) {
	var p known
	err := e.DB().QueryRowContext(ctx, `SELECT p.id, p.account_id, coalesce(a.can_capture, 1) = 0 FROM person p JOIN record r ON r.id = p.id LEFT JOIN account a ON a.id = p.account_id WHERE p.email = ?1 AND r.deleted_at IS NULL
		UNION ALL SELECT p.id, p.account_id, coalesce(a.can_capture, 1) = 0 FROM endpoint ep JOIN person p ON p.id = ep.person_id JOIN record r ON r.id = p.id LEFT JOIN account a ON a.id = p.account_id
		WHERE ep.kind = 'email' AND ep.address = ?1 AND r.deleted_at IS NULL ORDER BY 1 LIMIT 1`, a).Scan(&p.id, &p.account, &p.off)
	if err == sql.ErrNoRows {
		return p, false, nil
	}
	return p, err == nil, err
}

// accountAt is the account whose domain an address is at, and whether it is captured; 0 for none.
func (e *Engine) accountAt(ctx context.Context, a string) (int64, bool, error) {
	_, d, _ := strings.Cut(a, "@")
	var id int64
	var on bool
	err := e.DB().QueryRowContext(ctx, `SELECT d.account_id, a.can_capture FROM account_domain d JOIN account a ON a.id = d.account_id JOIN record r ON r.id = d.account_id
		WHERE d.domain = ? AND r.deleted_at IS NULL LIMIT 1`, d).Scan(&id, &on)
	if err == sql.ErrNoRows {
		return 0, true, nil
	}
	return id, on, err
}

// met says the person wrote to one of these addresses before, or asked them to an event.
func (e *Engine) met(ctx context.Context, user int64, addresses []string) (bool, error) {
	listed, _ := json.Marshal(addresses)
	var n int
	err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM endpoint ep WHERE ep.kind = 'email' AND ep.address IN (SELECT value FROM json_each(?1)) AND (
		EXISTS (SELECT 1 FROM participant p JOIN item i ON i.id = p.item_id JOIN mailbox m ON m.id = i.mailbox_id WHERE p.endpoint_id = ep.id AND p.role IN ('to', 'cc') AND i.direction = 'out' AND m.user_id = ?2)
		OR EXISTS (SELECT 1 FROM event_attendee a JOIN record r ON r.id = a.event_id WHERE a.endpoint_id = ep.id AND r.owner_id = ?2 AND r.deleted_at IS NULL))`, string(listed), user).Scan(&n)
	return n > 0, err
}

// Settings -----------------------------------------------------------------------------------

// CaptureRules are the company's: its domains, the addresses and domains it never captures,
// and its role addresses that are not sales.
type CaptureRules struct {
	Domains []string `json:"domains"`
	Never   []string `json:"never"` // each an address, or *@ and a domain
	Roles   []string `json:"roles"` // the part before the @, at every one of the company's domains
	// Offered are the role addresses Setup offers; Off, the accounts switched off for capture.
	Offered []string `json:"offered_roles"`
	Off     int      `json:"accounts_off"`
}

// Rules is the company's capture rules. For an Admin.
func (e *Engine) Rules(ctx context.Context, v *base.Viewer) (*CaptureRules, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := &CaptureRules{Domains: []string{}, Never: []string{}, Roles: []string{}, Offered: offeredRoles}
	var roles string
	if err := e.DB().QueryRowContext(ctx, `SELECT capture_roles, (SELECT count(*) FROM account a JOIN record r ON r.id = a.id WHERE a.can_capture = 0 AND r.deleted_at IS NULL) FROM company`).Scan(&roles, &out.Off); err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(roles), &out.Roles)
	if err := base.Each(ctx, e.DB(), `SELECT domain, 'd' FROM company_domain UNION ALL SELECT pattern, 'n' FROM capture_rule WHERE user_id IS NULL ORDER BY 2, 1`, nil, func(rows *sql.Rows) error {
		var s, kind string
		err := rows.Scan(&s, &kind)
		if kind == "d" {
			out.Domains = append(out.Domains, s)
		} else {
			out.Never = append(out.Never, s)
		}
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// SetRules changes the company's capture rules, each list whole. What is kept already stays
// until an Admin removes what the rules now leave out. For an Admin.
func (e *Engine) SetRules(ctx context.Context, v *base.Viewer, r CaptureRules) (*CaptureRules, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	domains := []string{}
	for _, d := range r.Domains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "@")
		switch {
		case d == "":
		case !domainForm.MatchString(d):
			return nil, base.RefusingOn("domains", i18n.T("capture.not_domain", "{domain} isn’t a domain, like northwind.com.", "domain", d))
		case slices.Contains(base.FreeMailDomains, d):
			return nil, base.RefusingOn("domains", i18n.T("capture.free_domain", "Anyone can have an address at {domain}, so it isn’t the company’s own.", "domain", d))
		case !slices.Contains(domains, d):
			domains = append(domains, d)
		}
	}
	never, bad := patterns(r.Never, "never")
	if bad != nil {
		return nil, bad
	}
	roles := []string{}
	for _, role := range r.Roles {
		if role = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(role)), "@"); role != "" && !slices.Contains(roles, role) {
			if strings.ContainsAny(role, "@ ") || len(role) > 64 {
				return nil, base.RefusingOn("roles", i18n.T("capture.not_role", "{role} isn’t the part of an address before the @, like jobs.", "role", role))
			}
			roles = append(roles, role)
		}
	}
	was, err := e.Rules(ctx, v)
	if err != nil {
		return nil, err
	}
	if err := e.write(ctx, v, func(w *work) error {
		listed, _ := json.Marshal(domains)
		if err := w.Exec(`DELETE FROM company_domain WHERE domain NOT IN (SELECT value FROM json_each(?))`, string(listed)); err != nil {
			return err
		}
		for _, d := range domains {
			if err := w.Exec(`INSERT INTO company_domain (domain) VALUES (?) ON CONFLICT DO NOTHING`, d); err != nil {
				return err
			}
		}
		if err := w.rules(0, never); err != nil {
			return err
		}
		rolesJSON, _ := json.Marshal(roles)
		if err := w.Exec(`UPDATE company SET capture_roles = ?, updated_at = ?, updated_by = ?`, string(rolesJSON), w.Now, w.Me()); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("capture", "changed", "capture rules", map[string]any{"was": map[string]any{"domains": was.Domains, "never": was.Never, "roles": was.Roles},
			"now": map[string]any{"domains": domains, "never": never, "roles": roles}})
	}); err != nil {
		return nil, err
	}
	return e.Rules(ctx, v)
}

// patterns are never rules as typed, each an address or *@domain: "@acme.com" and "acme.com"
// are taken as *@acme.com.
func patterns(typed []string, field string) ([]string, *base.Error) {
	out := []string{}
	for _, p := range typed {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if !strings.Contains(p, "@") || strings.HasPrefix(p, "@") {
			p = "*@" + strings.TrimPrefix(p, "@")
		}
		if d, ok := strings.CutPrefix(p, "*@"); ok && !domainForm.MatchString(d) || !ok && !base.EmailForm.MatchString(p) {
			return nil, base.RefusingOn(field, i18n.T("capture.not_pattern", "{pattern} is neither an address nor a domain.", "pattern", p))
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// rules makes a person's never rules (the company's for 0) the list given.
func (w *work) rules(user int64, never []string) error {
	listed, _ := json.Marshal(never)
	if err := w.Exec(`DELETE FROM capture_rule WHERE coalesce(user_id, 0) = ? AND pattern NOT IN (SELECT value FROM json_each(?))`, user, string(listed)); err != nil {
		return err
	}
	for _, p := range never {
		if err := w.Exec(`INSERT INTO capture_rule (user_id, pattern, created_at) VALUES (nullif(?, 0), ?, ?) ON CONFLICT DO NOTHING`, user, p, w.Now); err != nil {
			return err
		}
	}
	return nil
}

// MyCapture is a person's own: their other addresses, which make mail with them internal, and
// what they never capture; the company's never list beside it, to read.
type MyCapture struct {
	Addresses []string `json:"addresses"`
	Never     []string `json:"never"`
	Company   []string `json:"company_never"`
}

// MyRules is the person's own capture rules.
func (e *Engine) MyRules(ctx context.Context, v *base.Viewer) (*MyCapture, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in", "Sign in to see what is captured."))
	}
	out := &MyCapture{Addresses: []string{}, Never: []string{}, Company: []string{}}
	return out, base.Each(ctx, e.DB(), `SELECT address, 'a' FROM user_address WHERE user_id = ?1 UNION ALL SELECT pattern, CASE WHEN user_id IS NULL THEN 'c' ELSE 'n' END FROM capture_rule
		WHERE user_id IS NULL OR user_id = ?1 ORDER BY 2, 1`, []any{v.ID}, func(rows *sql.Rows) error {
		var s, kind string
		err := rows.Scan(&s, &kind)
		switch kind {
		case "a":
			out.Addresses = append(out.Addresses, s)
		case "n":
			out.Never = append(out.Never, s)
		default:
			out.Company = append(out.Company, s)
		}
		return err
	})
}

// canBeOwn is no to an address that is a colleague's, a lead's or a contact's.
func (e *Engine) canBeOwn(ctx context.Context, v *base.Viewer, address, field string) error {
	if e.Exists(ctx, e.DB(), `SELECT 1 FROM user_address WHERE address = ? AND user_id <> ? UNION ALL SELECT 1 FROM _user WHERE lower(email) = ?1 AND id <> ?2 AND (gone_at IS NULL OR NOT ?3)`, address, v.ID, v.Admin) == nil {
		return base.RefusingOn(field, i18n.T("capture.colleagues", "{address} is a colleague’s.", "address", address))
	}
	if e.Exists(ctx, e.DB(), `SELECT 1 FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND r.deleted_at IS NULL`, address) == nil {
		return base.RefusingOn(field, i18n.T("capture.a_persons", "{address} is a lead’s or a contact’s, so it can’t be yours.", "address", address))
	}
	return nil
}

// SetMyRules changes the person's own capture rules, each list whole.
func (e *Engine) SetMyRules(ctx context.Context, v *base.Viewer, r MyCapture) (*MyCapture, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_change", "Sign in to change what is captured."))
	}
	never, bad := patterns(r.Never, "never")
	if bad != nil {
		return nil, bad
	}
	addresses := []string{}
	for _, a := range r.Addresses {
		a = strings.ToLower(strings.TrimSpace(a))
		switch {
		case a == "":
		case !base.EmailForm.MatchString(a):
			return nil, base.RefusingOn("addresses", i18n.T("capture.not_address", "{address} isn’t an email address.", "address", a))
		case !slices.Contains(addresses, a):
			if err := e.canBeOwn(ctx, v, a, "addresses"); err != nil {
				return nil, err
			}
			addresses = append(addresses, a)
		}
	}
	if err := e.write(ctx, v, func(w *work) error {
		listed, _ := json.Marshal(addresses)
		if err := w.Exec(`DELETE FROM user_address WHERE user_id = ? AND address NOT IN (SELECT value FROM json_each(?))`, v.ID, string(listed)); err != nil {
			return err
		}
		for _, a := range addresses {
			if err := w.Exec(`INSERT INTO user_address (address, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, a, v.ID); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.rules(v.ID, never)
	}); err != nil {
		return nil, err
	}
	return e.MyRules(ctx, v)
}

// The person's From outside list -------------------------------------------------------------

// Unfiled is one thing captured that is on no record: a stranger's mail held for a while, mail
// or a meeting with strangers the person wrote to or met, or a calendar event with them.
type Unfiled struct {
	Kind    string  `json:"kind"` // thread (mail or a meeting) or event
	ID      int64   `json:"id"`   // the conversation, or the event
	Item    int64   `json:"item_id,omitempty"`
	Subject string  `json:"subject"`
	Address string  `json:"address"` // who outside it is with: who wrote it, or the first stranger on it
	Name    string  `json:"name"`
	Said    string  `json:"said"` // its newest words, the first 300 characters
	At      string  `json:"at"`
	Count   int     `json:"count"`
	Until   *string `json:"held_until"` // held: when it goes; empty: kept until it is filed
	Meeting bool    `json:"meeting"`
	Chat    bool    `json:"chat"` // a thread from Slack
	Free    bool    `json:"free"` // anyone can have an address at its domain: Not sales offers no domain rule
}

// ZoomAsk is a finished Zoom meeting the host is asked about: who came are known only by name.
type ZoomAsk struct {
	ID      int64    `json:"id"`
	Topic   string   `json:"topic"`
	At      string   `json:"start_at"`
	Minutes int      `json:"minutes"`
	Guests  []string `json:"guests"`
	Until   string   `json:"asked_until"`
}

// Outside is a person's From outside list.
type Outside struct {
	Items []Unfiled `json:"items"`
	Asks  []ZoomAsk `json:"asks"`
}

// Unfiled is the person's From outside list: everything captured for them that is on no record,
// newest first, and the Zoom meetings they are asked about.
func (e *Engine) Unfiled(ctx context.Context, v *base.Viewer) (*Outside, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_list", "Sign in to see what came from outside."))
	}
	out := &Outside{Items: []Unfiled{}, Asks: []ZoomAsk{}}
	if err := base.Each(ctx, e.DB(), `SELECT 'thread', c.id, i.id, c.subject, coalesce(ep.address, ''), coalesce(ep.name, ''), substr(i.body, 1, 300), i.occurred_at, c.item_count, c.held_until, c.kind = 'meeting', c.kind = 'chat'
		FROM conversation c JOIN item i ON i.id = (SELECT max(id) FROM item WHERE conversation_id = c.id)
		LEFT JOIN endpoint ep ON ep.id = (SELECT p.endpoint_id FROM item x JOIN participant p ON p.item_id = x.id JOIN endpoint e ON e.id = p.endpoint_id WHERE x.conversation_id = c.id
			AND e.user_id IS NULL AND e.address NOT IN (SELECT address FROM mailbox_address) AND e.address NOT IN (SELECT lower(email) FROM _user) AND NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = e.domain)
			ORDER BY p.role <> 'from', x.id LIMIT 1)
		WHERE c.private_user_id = ?1 AND c.kind IN ('email', 'meeting', 'chat') AND NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id)
		UNION ALL SELECT 'event', x.id, 0, x.subject, coalesce(ep.address, ''), coalesce(ep.name, ''), substr(coalesce(x.description, ''), 1, 300), x.start_at, 1, NULL, 1, 0
		FROM event x JOIN record r ON r.id = x.id JOIN external_ref f ON f.record_id = x.id AND f.ref LIKE '%:event:%'
		LEFT JOIN endpoint ep ON ep.id = (SELECT a.endpoint_id FROM event_attendee a JOIN endpoint e ON e.id = a.endpoint_id WHERE a.event_id = x.id AND e.person_id IS NULL AND e.user_id IS NULL
			AND e.address NOT IN (SELECT lower(email) FROM _user) AND NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = e.domain) ORDER BY a.endpoint_id LIMIT 1)
		WHERE r.owner_id = ?1 AND r.deleted_at IS NULL AND x.is_private = 1 AND x.who_id IS NULL AND x.what_id IS NULL AND ep.id IS NOT NULL
		ORDER BY 8 DESC LIMIT 200`, []any{v.ID}, func(rows *sql.Rows) error {
		var u Unfiled
		err := rows.Scan(&u.Kind, &u.ID, &u.Item, &u.Subject, &u.Address, &u.Name, &u.Said, &u.At, &u.Count, &u.Until, &u.Meeting, &u.Chat)
		_, d, _ := strings.Cut(u.Address, "@")
		u.Free = slices.Contains(base.FreeMailDomains, d)
		out.Items = append(out.Items, u)
		return err
	}); err != nil {
		return nil, err
	}
	return out, base.Each(ctx, e.DB(), `SELECT id, topic, start_at, minutes, guests, asked_at FROM zoom_ask WHERE user_id = ? ORDER BY start_at DESC`, []any{v.ID}, func(rows *sql.Rows) error {
		var a ZoomAsk
		var guests, asked string
		err := rows.Scan(&a.ID, &a.Topic, &a.At, &a.Minutes, &guests, &asked)
		var came []struct {
			Name string `json:"name"`
		}
		json.Unmarshal([]byte(guests), &came)
		a.Guests = []string{}
		for _, c := range came {
			a.Guests = append(a.Guests, c.Name)
		}
		a.Until = instant(asked).Add(heldFor).UTC().Format(base.Stamp)
		out.Asks = append(out.Asks, a)
		return err
	})
}

// Decision is what a person, or their agent, does with one thing on their From outside list.
type Decision struct {
	Kind   string `json:"kind"` // thread or event
	ID     int64  `json:"id"`
	Act    string `json:"act"`       // file, lead, or not_sales
	Record int64  `json:"record_id"` // file: the record it goes on
	Never  string `json:"never"`     // not_sales: also never capture the address, or its domain
	Reason string `json:"reason"`    // why, in words: an agent says it, and the audit trail keeps it
}

// Decided is the record a thing was filed to or the lead made, if it went on one.
type Decided struct {
	Record int64  `json:"record_id,omitempty"`
	Object string `json:"object,omitempty"`
}

// DecideUnfiled files one thing on the person's From outside list to a record they may read, makes a
// lead of who it is with, or deletes it for good as not sales, so no sync brings it back.
func (e *Engine) DecideUnfiled(ctx context.Context, v *base.Viewer, d Decision) (*Decided, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_file", "Sign in to file what came from outside."))
	}
	list, err := e.Unfiled(ctx, v)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(list.Items, func(u Unfiled) bool { return u.Kind == d.Kind && u.ID == d.ID })
	if at < 0 {
		return nil, base.Refusing(404, i18n.T("capture.not_listed", "That isn’t on your From outside list: it was filed or removed already."))
	}
	u := list.Items[at]
	out := &Decided{}
	var lead map[string]any
	switch d.Act {
	case "file":
		object := e.objectOf(ctx, d.Record)
		if _, err := e.Get(ctx, v, object, d.Record, []string{"id"}); err != nil {
			return nil, base.RefusingOn("record_id", i18n.T("capture.file_where", "File it to a record you can open."))
		}
		out.Record, out.Object = d.Record, object
	case "lead":
		if !base.EmailForm.MatchString(u.Address) {
			return nil, base.Refusing(400, i18n.T("capture.no_lead", "Nobody outside is on it with an address to make a lead of."))
		}
		first, last, _ := strings.Cut(strings.TrimSpace(u.Name), " ")
		if last == "" {
			first, last = "", cmp.Or(first, strings.SplitN(u.Address, "@", 2)[0])
		}
		lead = map[string]any{"email": u.Address, "first_name": base.Nullable(base.Cut(first, 80)), "last_name": base.Cut(last, 80)}
		if _, domain, _ := strings.Cut(u.Address, "@"); !u.Free {
			name, _, _ := strings.Cut(domain, ".")
			lead["company"], lead["website"] = strings.ToUpper(name[:1])+name[1:], domain
		}
		out.Object = "lead"
	case "not_sales":
		if d.Never != "" && d.Never != "address" && d.Never != "domain" || d.Never == "domain" && u.Free {
			return nil, base.RefusingOn("never", i18n.T("capture.never_which", "Never capture its address, or its domain when it isn’t free mail."))
		}
	default:
		return nil, base.RefusingOn("act", i18n.T("capture.act", "File it to a record, make a lead, or say it isn’t sales."))
	}
	var shared sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT personal_mail FROM company`).Scan(&shared); err != nil {
		return nil, err
	}
	err = e.write(ctx, v, func(w *work) error {
		w.Events = append(w.Events, base.Event{Object: "unfiled", ID: v.ID}, base.Event{Object: "activity", ID: u.Item})
		if lead != nil {
			var err error
			if out.Record, err = w.Create("lead", lead); err != nil {
				return err
			}
		}
		detail := map[string]any{"act": d.Act, "about": u.Subject, "reason": base.Cut(strings.TrimSpace(d.Reason), 500)}
		if out.Record != 0 {
			detail["record_id"] = out.Record
		}
		if err := w.Audit("capture", map[bool]string{true: "removed", false: "changed"}[d.Act == "not_sales"], cmp.Or(u.Address, u.Subject), detail); err != nil {
			return err
		}
		if d.Act == "not_sales" {
			if err := w.unsales(u.Kind, u.ID); err != nil {
				return err
			}
			return w.neverFrom(u.Address, d.Never)
		}
		if d.Act == "lead" {
			if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE kind = 'email' AND address = ? AND user_id IS NULL`, out.Record, u.Address); err != nil {
				return err
			}
		}
		if u.Kind == "event" {
			values := map[string]any{"is_private": false}
			if out.Object == "lead" || out.Object == "contact" {
				values["who_id"] = out.Record
			} else {
				values["what_id"] = out.Record
			}
			return w.Update("event", u.ID, values, nil)
		}
		var private any = v.ID
		if shared.String == "shared" {
			private = nil
		}
		if err := w.Exec(`UPDATE conversation SET held_until = NULL, private_user_id = ? WHERE id = ?`, private, u.ID); err != nil {
			return err
		}
		reason := "put"
		if d.Act == "lead" {
			reason = "participant"
		}
		if err := w.link(u.ID, out.Record, reason, nil); err != nil {
			return err
		}
		account := int64(0)
		if out.Object == "account" {
			account = out.Record
		}
		if o := w.C.ByName[out.Object]; o != nil && o.Field("account_id") != nil && o.Field("account_id").Target != nil && o.Field("account_id").Target.Name == "account" {
			row, err := w.Row(o, out.Record, "")
			if err != nil {
				return err
			}
			if account, _ = row["account_id"].(int64); account != 0 {
				if err := w.link(u.ID, account, "account", out.Record); err != nil {
					return err
				}
			}
		}
		// A Slack thread filed to an account ties its channel there, if nothing tied it yet: what comes next lands there too.
		if u.Chat && account != 0 {
			if err := w.Exec(`UPDATE slack_channel SET account_id = ?, reason = 'put', tied_by = ? WHERE id = (SELECT substr(thread_ref, 7, instr(substr(thread_ref, 7), ':') - 1) FROM conversation WHERE id = ?)
				AND account_id IS NULL AND coalesce(reason, '') <> 'off'`, account, w.Me(), u.ID); err != nil {
				return err
			}
		}
		return w.Exec(`UPDATE record SET last_activity_at = max(coalesce(last_activity_at, ''), ?) WHERE id = ?`, u.At, out.Record)
	})
	return out, err
}

// unsales deletes for good what was captured of a thread or an event, and remembers it so no
// sync brings it back: each message's ref, the thread's own, the event's.
func (w *work) unsales(kind string, id int64) error {
	if kind == "event" {
		if err := w.Exec(`INSERT INTO capture_gone (ref, gone_at) SELECT ref, ? FROM external_ref WHERE record_id = ? AND ref LIKE '%:event:%' ON CONFLICT DO NOTHING`, w.Now, id); err != nil {
			return err
		}
		return w.Delete("event", id)
	}
	if err := w.Exec(`INSERT INTO capture_gone (ref, gone_at) SELECT ref, ?2 FROM item WHERE conversation_id = ?1 AND ref IS NOT NULL
		UNION ALL SELECT thread_ref, ?2 FROM conversation WHERE id = ?1 AND thread_ref IS NOT NULL ON CONFLICT DO NOTHING`, id, w.Now); err != nil {
		return err
	}
	return w.forget(fmt.Sprintf(`SELECT id FROM item WHERE conversation_id = %d AND (kind = 'meeting' OR delivery IS NULL AND created_by IS NULL)`, id))
}

// forget deletes for good the items a query names, their threads once nothing is left in them,
// and the addresses that were on nothing else.
func (w *work) forget(items string) error {
	var ends []int64
	if err := base.Each(w.Ctx, w.Tx, `SELECT DISTINCT endpoint_id FROM participant WHERE item_id IN (`+items+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ends = append(ends, id)
		return err
	}); err != nil {
		return err
	}
	threads, err := w.IDs(`SELECT DISTINCT conversation_id FROM item WHERE id IN (` + items + `)`)
	if err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM item_search WHERE rowid IN (` + items + `)`, `DELETE FROM item WHERE id IN (` + items + `)`} {
		if err := w.Exec(q); err != nil {
			return err
		}
	}
	if err := w.Exec(fmt.Sprintf(`UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = conversation.id) WHERE id IN (%s)`, base.Ints(threads))); err != nil {
		return err
	}
	if err := w.Exec(fmt.Sprintf(`DELETE FROM conversation WHERE id IN (%s) AND kind <> 'case' AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = conversation.id)
		AND NOT EXISTS (SELECT 1 FROM support_case WHERE conversation_id = conversation.id)`, base.Ints(threads))); err != nil {
		return err
	}
	return w.Exec(fmt.Sprintf(`DELETE FROM endpoint WHERE id IN (%s) AND person_id IS NULL AND user_id IS NULL AND is_ignored = 0 AND is_blocked = 0
		AND NOT EXISTS (SELECT 1 FROM participant WHERE endpoint_id = endpoint.id) AND NOT EXISTS (SELECT 1 FROM event_attendee WHERE endpoint_id = endpoint.id)
		AND NOT EXISTS (SELECT 1 FROM contact_offer WHERE endpoint_id = endpoint.id)`, base.Ints(ends)))
}

// neverFrom adds the person's own never rule for an address, or its domain.
func (w *work) neverFrom(address, which string) error {
	if which == "" || address == "" {
		return nil
	}
	p := address
	if which == "domain" {
		_, d, _ := strings.Cut(address, "@")
		p = "*@" + d
	}
	return w.Exec(`INSERT INTO capture_rule (user_id, pattern, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, w.Me(), p, w.Now)
}

// NotSales deletes for good a captured thread of mail or a meeting, from a timeline, and
// remembers it so no sync brings it back; with never, the person never captures its sender
// or the sender's domain again. For the person whose mailbox or meeting it came from, or an
// Admin who may read it. What was written here stays: a note, a mail sent from the CRM.
func (e *Engine) NotSales(ctx context.Context, v *base.Viewer, item int64, never string) (*Decided, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_not_sales", "Sign in to say what isn’t sales."))
	}
	if !e.Hears(ctx, v, item) {
		return nil, base.Refusing(404, i18n.T("capture.no_such", "There’s no such mail or meeting, or it isn’t yours to see."))
	}
	var conversation int64
	var address, kind string
	var mine bool
	err := e.DB().QueryRowContext(ctx, `SELECT i.conversation_id, i.kind, coalesce((SELECT ep.address FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND ep.kind = 'email'
		AND ep.user_id IS NULL AND ep.address NOT IN (SELECT address FROM mailbox_address) AND NOT EXISTS (SELECT 1 FROM company_domain WHERE domain = ep.domain) ORDER BY p.role <> 'from' LIMIT 1), ''),
		EXISTS (SELECT 1 FROM mailbox m WHERE m.id = i.mailbox_id AND m.user_id = ?2) OR EXISTS (SELECT 1 FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND ep.user_id = ?2)
		FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?1 AND c.kind IN ('email', 'meeting', 'chat')
		AND (i.kind = 'email' AND i.delivery IS NULL AND i.created_by IS NULL AND i.mailbox_id IS NOT NULL OR i.kind = 'meeting' AND i.ref LIKE 'zoom:%' OR i.kind = 'chat' AND i.ref LIKE 'slack:%')`, item, v.ID).Scan(&conversation, &kind, &address, &mine)
	if err == sql.ErrNoRows {
		return nil, base.Refusing(400, i18n.T("capture.only_captured", "Only mail and meetings captured by themselves are taken out as not sales; delete what was written here instead."))
	} else if err != nil {
		return nil, err
	}
	if !mine && !v.Admin {
		return nil, base.Refusing(403, i18n.T("capture.only_whose", "Only whoever it was captured for, or an Admin, says it isn’t sales."))
	}
	_, d, _ := strings.Cut(address, "@")
	if never != "" && never != "address" && never != "domain" || never == "domain" && slices.Contains(base.FreeMailDomains, d) {
		return nil, base.RefusingOn("never", i18n.T("capture.never_which", "Never capture its address, or its domain when it isn’t free mail."))
	}
	var records []int64
	err = e.write(ctx, v, func(w *work) error {
		var err error
		if records, err = w.IDs(`SELECT record_id FROM conversation_link WHERE conversation_id = ?`, conversation); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: 0}, base.Event{Object: "unfiled", ID: v.ID})
		if err := w.Audit("capture", "removed", cmp.Or(address, kind), map[string]any{"act": "not_sales", "item": item}); err != nil {
			return err
		}
		if err := w.unsales("thread", conversation); err != nil {
			return err
		}
		return w.neverFrom(address, never)
	})
	out := &Decided{}
	if len(records) > 0 {
		out.Record, out.Object = records[0], e.objectOf(ctx, records[0])
	}
	return out, err
}

// AnswerZoom keeps a finished Zoom meeting the host was asked about, with its transcript, on
// their From outside list to file; or forgets it, and it is never asked about again.
func (e *Engine) AnswerZoom(ctx context.Context, v *base.Viewer, id int64, keep bool) (*Decided, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_meeting", "Sign in to answer about a meeting."))
	}
	var a struct {
		uuid, topic, start, guests string
		meeting                    int64
		minutes                    int64
	}
	var email string
	if err := e.DB().QueryRowContext(ctx, `SELECT z.uuid, z.meeting, z.topic, z.start_at, z.minutes, z.guests, coalesce(lower(u.email), '') FROM zoom_ask z JOIN _user u ON u.id = z.user_id WHERE z.id = ? AND z.user_id = ?`,
		id, v.ID).Scan(&a.uuid, &a.meeting, &a.topic, &a.start, &a.minutes, &a.guests, &email); err != nil {
		return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("capture.no_ask", "There’s no such meeting to answer about.")))
	}
	if keep {
		var came []came
		json.Unmarshal([]byte(a.guests), &came)
		recording, transcript, err := e.recordingOf(ctx, a.uuid)
		if err != nil {
			return nil, err
		}
		m := finished{UUID: a.uuid, ID: a.meeting, Topic: a.topic, Start: a.start, Duration: a.minutes}
		if err := e.writeMeeting(ctx, zoomPerson{v.ID, email}, m, came, met{private: true}, recording, transcript); err != nil {
			return nil, err
		}
	}
	return &Decided{}, e.write(ctx, v, func(w *work) error {
		w.Events = append(w.Events, base.Event{Object: "unfiled", ID: v.ID})
		if !keep {
			if err := w.Exec(`INSERT INTO capture_gone (ref, gone_at) VALUES (?, ?) ON CONFLICT DO NOTHING`, "zoom:"+a.uuid, w.Now); err != nil {
				return err
			}
		}
		return w.Exec(`DELETE FROM zoom_ask WHERE id = ?`, id)
	})
}

// ConfirmGuest says whether a Zoom guest known only by name, guessed to be a contact, is them:
// yes puts the meeting on them and their account; no leaves the guest a name.
func (e *Engine) ConfirmGuest(ctx context.Context, v *base.Viewer, item, endpoint int64, yes bool) (*Decided, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refusing(403, i18n.T("capture.sign_in_guest", "Sign in to say who came."))
	}
	if !e.Hears(ctx, v, item) {
		return nil, base.Refusing(404, i18n.T("capture.no_meeting", "There’s no such meeting, or it isn’t yours to see."))
	}
	var guess, conversation int64
	if err := e.DB().QueryRowContext(ctx, `SELECT p.guess_person_id, i.conversation_id FROM participant p JOIN item i ON i.id = p.item_id WHERE p.item_id = ? AND p.endpoint_id = ? AND p.guess_person_id IS NOT NULL`,
		item, endpoint).Scan(&guess, &conversation); err != nil {
		return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("capture.no_guess", "There’s no guess about that guest.")))
	}
	object := e.objectOf(ctx, guess)
	row, err := e.Get(ctx, v, object, guess, []string{"account_id"})
	if err != nil {
		return nil, base.Refusing(404, i18n.T("capture.no_guess", "There’s no guess about that guest."))
	}
	out := &Decided{Record: guess, Object: object}
	return out, e.write(ctx, v, func(w *work) error {
		w.Events = append(w.Events, base.Event{Object: "activity", ID: item})
		if err := w.Exec(`UPDATE participant SET guess_person_id = NULL WHERE item_id = ? AND endpoint_id = ?`, item, endpoint); err != nil || !yes {
			return err
		}
		if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE id = ? AND user_id IS NULL`, guess, endpoint); err != nil {
			return err
		}
		if err := w.link(conversation, guess, "participant", nil); err != nil {
			return err
		}
		if account, ok := row["account_id"].(int64); ok {
			return w.link(conversation, account, "account", guess)
		}
		return nil
	})
}

// LeaveOut starts taking out, for good, what the rules would now leave out: each message and
// meeting captured by itself that is internal or never captured, in slices. What a person
// filed by hand stays. For an Admin, and in the audit trail.
func (e *Engine) LeaveOut(ctx context.Context, v *base.Viewer) (*Decided, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	return &Decided{}, e.write(ctx, v, func(w *work) error {
		if err := w.Audit("capture", "removed", "what the rules now leave out", map[string]any{}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "capture_sweep", "", e.Now())
	})
}

// captureSweep takes out what the rules now leave out, a hundred threads a slice, from the
// newest: the messages and meetings that came by themselves with nobody outside the company
// on them, or someone never captured, and their threads once empty.
func (e *Engine) captureSweep(ctx context.Context, j *base.Job) error {
	for until := time.Now().Add(base.Slice); time.Now().Before(until); {
		after := j.Progress["below"]
		if after == 0 {
			after = 1 << 62
		}
		type one struct {
			item, conversation int64
			user               sql.NullInt64
			addresses          string
			others             int
		}
		var batch []one
		if err := base.Each(ctx, e.DB(), `SELECT i.id, i.conversation_id, coalesce(m.user_id, (SELECT ep.user_id FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND ep.user_id IS NOT NULL LIMIT 1)),
			(SELECT json_group_array(ep.address) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND ep.kind = 'email'),
			(SELECT count(*) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = i.id AND ep.kind <> 'email')
			FROM item i LEFT JOIN mailbox m ON m.id = i.mailbox_id WHERE i.conversation_id IN (SELECT id FROM conversation WHERE id < ? AND kind IN ('email', 'meeting') ORDER BY id DESC LIMIT 100)
			AND (i.kind = 'email' AND i.delivery IS NULL AND i.created_by IS NULL AND m.kind = 'personal' OR i.kind = 'meeting' AND i.ref LIKE 'zoom:%')
			AND NOT EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = i.conversation_id AND l.reason IN ('put', 'case'))`, []any{after}, func(rows *sql.Rows) error {
			var o one
			err := rows.Scan(&o.item, &o.conversation, &o.user, &o.addresses, &o.others)
			batch = append(batch, o)
			return err
		}); err != nil {
			return err
		}
		var low int64
		if err := e.DB().QueryRowContext(ctx, `SELECT coalesce(min(id), 0) FROM (SELECT id FROM conversation WHERE id < ? AND kind IN ('email', 'meeting') ORDER BY id DESC LIMIT 100)`, after).Scan(&low); err != nil {
			return err
		}
		if low == 0 {
			j.Done = true
			return nil
		}
		judges := map[int64]*capturer{}
		var out []int64
		for _, o := range batch {
			k := judges[o.user.Int64]
			if k == nil {
				var err error
				if k, err = e.capturing(ctx, o.user.Int64); err != nil {
					return err
				}
				judges[o.user.Int64] = k
			}
			var all []string
			json.Unmarshal([]byte(o.addresses), &all)
			outside := slices.DeleteFunc(slices.Clone(all), k.inside)
			if len(outside) == 0 && o.others == 0 || slices.ContainsFunc(outside, k.shut) || slices.ContainsFunc(all, k.noisy) {
				out = append(out, o.item)
			}
		}
		if len(out) > 0 {
			if err := e.write(ctx, &base.Viewer{Admin: true, Through: "capture"}, func(w *work) error {
				w.Events = append(w.Events, base.Event{Object: "activity", ID: 0})
				return w.forget(base.Ints(out))
			}); err != nil {
				return err
			}
		}
		j.Progress["below"] = low
	}
	j.Next = e.Now()
	return nil
}

// captureUpkeep deletes, for good, what waited its fortnight on a From outside list unfiled,
// and the Zoom meetings nobody answered about, which are then never asked about again.
func (e *Engine) captureUpkeep(ctx context.Context, j *base.Job) error {
	j.Next = e.Now().Add(time.Hour)
	var users []int64
	err := e.write(ctx, &base.Viewer{Admin: true, Through: "capture"}, func(w *work) error {
		var err error
		if users, err = w.IDs(`SELECT DISTINCT private_user_id FROM conversation WHERE held_until <= ? AND private_user_id IS NOT NULL UNION SELECT user_id FROM zoom_ask WHERE asked_at <= ?`,
			w.Now, e.Now().Add(-heldFor).UTC().Format(base.Stamp)); err != nil {
			return err
		}
		if err := w.forget(fmt.Sprintf(`SELECT id FROM item WHERE conversation_id IN (SELECT id FROM conversation WHERE held_until <= '%s' LIMIT 200)`, w.Now)); err != nil {
			return err
		}
		cutoff := e.Now().Add(-heldFor).UTC().Format(base.Stamp)
		if err := w.Exec(`INSERT INTO capture_gone (ref, gone_at) SELECT 'zoom:' || uuid, ? FROM zoom_ask WHERE asked_at <= ? ON CONFLICT DO NOTHING`, w.Now, cutoff); err != nil {
			return err
		}
		return w.Exec(`DELETE FROM zoom_ask WHERE asked_at <= ?`, cutoff)
	})
	for _, u := range users {
		e.Changed(base.Event{Object: "unfiled", ID: u})
	}
	return err
}

// captures readies capture's jobs: the fortnight's upkeep, every hour.
func (e *Engine) captures() {
	e.Handle("capture_sweep", e.captureSweep)
	e.Repeat("capture_upkeep", e.captureUpkeep, e.In(time.Hour))
	e.JobWords(map[string]string{"capture_upkeep": "Deleting mail from outside left unfiled for two weeks", "capture_sweep": "Removing what the capture rules now leave out"})
	e.Before("account", func(_ context.Context, _ *sql.Tx, ch *base.Change) error {
		// A vendor's mail is no sale's: an account made a vendor is switched off, unless whoever made it said otherwise.
		if !ch.Given("can_capture") && ch.Values["type"] == "Vendor" && (ch.New || ch.Changed("type")) {
			ch.Values["can_capture"] = false
		}
		return nil
	})
}

// zoomRef is the key a Zoom meeting's number is kept under, on its event.
func zoomRef(id int64) string { return "zoom:meeting:" + strconv.FormatInt(id, 10) }

// zoomLink is the number of the Zoom meeting a calendar event's words or link join: /j/<id>
// or confno=<id> at a zoom.us address. 0 when there is none.
var zoomLink = regexp.MustCompile(`(?i)https://(?:[a-z0-9-]+\.)*zoom\.us/(?:j/|[a-z0-9/]*\?(?:[^\s"<>]*&)?confno=)(\d{9,12})`)

func zoomOf(ev CalEvent) int64 {
	for _, s := range []string{ev.MeetingURL, ev.Location, ev.Description} {
		if m := zoomLink.FindStringSubmatch(s); m != nil {
			n, _ := strconv.ParseInt(m[1], 10, 64)
			return n
		}
	}
	return 0
}
