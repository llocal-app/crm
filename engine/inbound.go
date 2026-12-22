package engine

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Addresses that take data in: an Admin makes one for an object, and anything outside (a
// form elsewhere, Zapier, Make, n8n, a company's own code) posts JSON to it. Each value the
// mapping names is read from what arrives, shaped as an import shapes a value, and written
// through the engine like anything else: the access of the role the address writes with, the
// object's rules, its duplicate rules and its flows, marked in history as the address. The
// address's token is shown once and only its hash kept; a secret to check the sender's
// signature, when given, is sealed. What arrived and what it did is kept in a log.

// Inbound is an address that takes data in, as Setup shows it: never its token or its secret.
type Inbound struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Object    string   `json:"object"`
	Mode      string   `json:"mode"`                // create, update or upsert
	Key       string   `json:"key_field,omitempty"` // what finds the record to change: a field, or outside_id
	Mapping   []Mapped `json:"mapping"`
	Role      string   `json:"role"`
	Header    string   `json:"signature_header,omitempty"` // the header its sender signs in; empty: none
	CreatedAt string   `json:"created_at"`
	ArrivedAt *string  `json:"arrived_at"`
	// Day is what arrived in the last day: how many records it made and changed, and how many it refused.
	Day map[string]int `json:"last_day"`
}

// Mapped is one field an address writes: from a path in what arrives (data.email,
// items.0.sku), or a value it always gets.
type Mapped struct {
	Field string `json:"field"`
	From  string `json:"from,omitempty"`
	Value any    `json:"value,omitempty"`
}

// InboundSpec is an address as an Admin saves it: a new one, or with ID a change to one. An
// empty Secret keeps the one kept; Unsign drops it.
type InboundSpec struct {
	ID      int64    `json:"id,omitempty"`
	Name    string   `json:"name"`
	Object  string   `json:"object"`
	Mode    string   `json:"mode"`
	Key     string   `json:"key_field"`
	Mapping []Mapped `json:"mapping"`
	Role    string   `json:"role"`
	Header  string   `json:"signature_header"`
	Secret  string   `json:"secret,omitempty"`
}

// Arrival is a line of an address's log: one record of what arrived, and what it did.
type Arrival struct {
	ID      int64  `json:"id"`
	At      string `json:"arrived_at"`
	Outcome string `json:"outcome"` // made, changed or refused
	Record  *int64 `json:"record_id"`
	Object  string `json:"object,omitempty"`
	Name    string `json:"name,omitempty"`
	Said    string `json:"said,omitempty"`
	Body    string `json:"body"`
}

// Took is what an arrival did, record by record, as its sender is answered.
type Took struct {
	Outcome string `json:"outcome"`
	ID      int64  `json:"id,omitempty"`
	Said    string `json:"said,omitempty"`
}

// headerName is a header's name, as a sender signs in one.
var headerName = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// mostArrived is how many records one arrival may carry, and logKept how many lines a log keeps.
const (
	mostArrived = 100
	logKept     = 500
)

// address is where an address's token is posted to.
func (e *Engine) inboundAddress(token string) string { return e.Address("/in/" + token) }

func hashed(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// asMachine is a machine at work for the Admin who made it, with one of the CRM's roles: what
// it writes is theirs, marked in history as coming through it, as an agent's is; it reads
// what that role reads of their records, and the records it makes are theirs unless they name
// another owner.
func asMachine(name, role string, maker int64) *Viewer {
	return &Viewer{ID: maker, Name: name, Roles: []string{role}, Admin: role == "admin", Through: name}
}

// checkInbound checks an address against the catalog: what it may be, said against each part.
func (e *Engine) checkInbound(c *Catalog, spec *InboundSpec) (*Object, error) {
	var bad []FieldError
	say := func(field string, m i18n.Msg) { bad = append(bad, FieldError{field, m.String()}) }
	if spec.Name = strings.TrimSpace(spec.Name); spec.Name == "" || len(spec.Name) > 120 {
		say("name", i18n.T("inbound.name", "A name, of 120 characters at most."))
	}
	o, err := c.Object(spec.Object)
	if err != nil || o.Kind != "record" {
		say("object", i18n.T("inbound.object", "Pick the kind of record it makes or changes."))
		return nil, &Error{Status: 400, Fields: bad}
	}
	if !slices.Contains([]string{"create", "update", "upsert"}, spec.Mode) {
		say("mode", i18n.T("inbound.mode", "It makes records, changes them, or makes one when none is found."))
	}
	if spec.Mode != "create" && !keyable(o, spec.Key) {
		say("key_field", i18n.T("inbound.key", "To find the record to change, pick an email, a unique field, the CRM’s id, or an id from the system that sends it."))
	}
	if spec.Mode == "create" {
		spec.Key = ""
	}
	if spec.Role != "admin" && !slices.Contains(c.roles, spec.Role) {
		say("role", i18n.T("inbound.role", "Pick the role whose access it writes with."))
	}
	if spec.Header = strings.TrimSpace(spec.Header); spec.Header != "" && !headerName.MatchString(spec.Header) {
		say("signature_header", i18n.T("inbound.header", "A header’s name, like X-Signature."))
	}
	seen := map[string]bool{}
	for i, m := range spec.Mapping {
		f := o.byName[m.Field]
		switch {
		case (m.Field == "outside_id" || m.Field == "id") && spec.Key == m.Field && m.From != "":
		case f == nil || f.Column == "" || f.Type == "formula" || f.Type == "auto_number" || f.Type == "rollup":
			say(fmt.Sprintf("mapping.%d.field", i), i18n.T("inbound.field", "{object} have no field called {field} that can be written.", "object", o.Plural, "field", m.Field))
		case m.From == "" && m.Value == nil:
			say(fmt.Sprintf("mapping.%d.from", i), i18n.T("inbound.from", "Say where in what arrives {field} is, or the value it always gets.", "field", f.Label))
		case seen[m.Field]:
			say(fmt.Sprintf("mapping.%d.field", i), i18n.T("inbound.twice", "{field} is written once.", "field", f.Label))
		}
		seen[m.Field] = true
	}
	if spec.Mode != "create" && !seen[spec.Key] {
		say("key_field", i18n.T("inbound.key_mapped", "Map the field that finds the record, so what arrives can say which it is."))
	}
	if len(spec.Mapping) == 0 || len(spec.Mapping) > 200 {
		say("mapping", i18n.T("inbound.mapping", "Map from 1 to 200 fields."))
	}
	if len(bad) > 0 {
		return nil, &Error{Status: 400, Fields: bad}
	}
	return o, nil
}

// keyable says a field may find the record an arrival changes: an email, a unique field, the
// CRM's own id, or an id from the system that sends it.
func keyable(o *Object, key string) bool {
	if key == "id" || key == "outside_id" {
		return true
	}
	f := o.byName[key]
	return f != nil && f.Column != "" && (f.Unique || f.Type == "email")
}

// Inbounds are the addresses that take data in, with what arrived at each in the last day.
// For an Admin.
func (e *Engine) Inbounds(ctx context.Context, v *Viewer) ([]Inbound, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Inbound{}
	day := e.Now().Add(-24 * time.Hour).UTC().Format(Stamp)
	err := Each(ctx, e.db, `SELECT i.id, i.name, o.name, i.mode, i.key_field, i.mapping, i.role, i.signature, i.created_at, i.arrived_at,
		(SELECT json_group_object(outcome, n) FROM (SELECT outcome, count(*) n FROM inbound_log WHERE inbound_id = i.id AND arrived_at > ? GROUP BY outcome))
		FROM inbound i JOIN _object o ON o.id = i.object_id ORDER BY i.name COLLATE NOCASE`, []any{day}, func(rows *sql.Rows) error {
		var in Inbound
		var mapping, counts string
		if err := rows.Scan(&in.ID, &in.Name, &in.Object, &in.Mode, &in.Key, &mapping, &in.Role, &in.Header, &in.CreatedAt, &in.ArrivedAt, &counts); err != nil {
			return err
		}
		out = append(out, in)
		last := &out[len(out)-1]
		return errors.Join(json.Unmarshal([]byte(mapping), &last.Mapping), json.Unmarshal([]byte(counts), &last.Day))
	})
	return out, err
}

// SaveInbound keeps an address that takes data in, and for a new one answers its address,
// shown this once: only its token's hash is kept. For an Admin.
func (e *Engine) SaveInbound(ctx context.Context, v *Viewer, spec InboundSpec) (id int64, address string, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, "", err
	}
	o, err := e.checkInbound(e.Catalog(), &spec)
	if err != nil {
		return 0, "", err
	}
	var secret any
	if spec.Secret != "" && spec.Header != "" {
		if secret, err = e.Seal([]byte(spec.Secret), "inbound"); err != nil {
			return 0, "", err
		}
	}
	mapping, _ := json.Marshal(spec.Mapping)
	token := newToken()
	err = e.write(ctx, v, func(w *work) error {
		var err error
		if spec.ID == 0 {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO inbound (name, object_id, mode, key_field, mapping, role, token_hash, signature, secret, created_at, created_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, spec.Name, o.ID, spec.Mode, spec.Key, string(mapping), spec.Role, hashed(token), spec.Header, secret, w.Now, w.Me()); err == nil {
				id, _ = res.LastInsertId()
			}
		} else {
			var res sql.Result
			id = spec.ID
			if res, err = w.Tx.ExecContext(w.Ctx, `UPDATE inbound SET name = ?, object_id = ?, mode = ?, key_field = ?, mapping = ?, role = ?, signature = ?,
				secret = CASE WHEN ?7 = '' THEN NULL WHEN ?8 IS NULL THEN secret ELSE ?8 END WHERE id = ?9`, spec.Name, o.ID, spec.Mode, spec.Key, string(mapping), spec.Role, spec.Header, secret, id); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					return Refusing(404, i18n.T("inbound.none", "There’s no such address."))
				}
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return RefusingOn("name", i18n.T("inbound.taken", "Another address has this name."))
		} else if err != nil {
			return err
		}
		if spec.Header != "" && e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM inbound WHERE id = ? AND secret IS NULL`, id) == nil {
			return RefusingOn("secret", i18n.T("inbound.secret", "Give the secret the sender signs with, or leave the header empty."))
		}
		return w.Audit("inbound", map[bool]string{true: "made", false: "changed"}[spec.ID == 0], spec.Name, map[string]any{"object": o.Name, "mode": spec.Mode, "role": spec.Role})
	})
	if err != nil || spec.ID != 0 {
		return id, "", err
	}
	return id, e.inboundAddress(token), nil
}

// NewInboundAddress gives an address a new token, shown this once: the one before stops
// working at once. For an Admin.
func (e *Engine) NewInboundAddress(ctx context.Context, v *Viewer, id int64) (string, error) {
	if err := OnlyAdmin(v); err != nil {
		return "", err
	}
	token := newToken()
	err := e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE inbound SET token_hash = ? WHERE id = ? RETURNING name`, hashed(token), id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("inbound.none", "There’s no such address.")))
		}
		return w.Audit("inbound", "changed", name, map[string]any{"address": "new"})
	})
	if err != nil {
		return "", err
	}
	return e.inboundAddress(token), nil
}

// RemoveInbound removes an address and its log: what posts to it is refused from then on.
// For an Admin.
func (e *Engine) RemoveInbound(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM inbound WHERE id = ? RETURNING name`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("inbound.none", "There’s no such address.")))
		}
		return w.Audit("inbound", "removed", name, map[string]any{})
	})
}

// InboundLog is what arrived at an address, newest first, before the line with the id given:
// each record it made or changed, or why it was refused. For an Admin.
func (e *Engine) InboundLog(ctx context.Context, v *Viewer, id, before int64, limit int) ([]Arrival, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM inbound WHERE id = ?`, id) != nil {
		return nil, Refusing(404, i18n.T("inbound.none", "There’s no such address."))
	}
	out := []Arrival{}
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT id, arrived_at, outcome, record_id, said, body FROM inbound_log WHERE inbound_id = ? AND id < ? ORDER BY id DESC LIMIT %d`, limit),
		[]any{id, before}, func(rows *sql.Rows) error {
			var a Arrival
			err := rows.Scan(&a.ID, &a.At, &a.Outcome, &a.Record, &a.Said, &a.Body)
			out = append(out, a)
			return err
		})
	c := e.Catalog()
	for i := range out {
		a := &out[i]
		if err != nil || a.Record == nil {
			continue
		}
		var kind int64
		var name string
		if e.db.QueryRowContext(ctx, `SELECT object_id, name FROM record WHERE id = ?`, *a.Record).Scan(&kind, &name) == nil && c.ByID[kind] != nil {
			if o := c.ByID[kind]; e.Sees(ctx, v, Event{o.Name, *a.Record}) {
				a.Object, a.Name = o.Name, e.Called(v, o, name)
			}
		}
	}
	return out, err
}

// Trial is what a sample would write, field by field, and what it would do: make a record,
// change one (named), or be refused, and why.
type Trial struct {
	Values  []TrialValue `json:"values"`
	Outcome string       `json:"outcome"` // made, changed or refused
	Record  int64        `json:"record_id,omitempty"`
	Name    string       `json:"name,omitempty"`
	Said    []FieldError `json:"said,omitempty"`
}

// TrialValue is one field a sample fills, as it would be kept and as a person reads it.
type TrialValue struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Value any    `json:"value"`
	Shown string `json:"shown"`
}

// errTrial ends a trial's transaction, so nothing it wrote is kept.
var errTrial = errors.New("a trial keeps nothing")

// TryInbound says what an address would do with a sample of what its sender posts, through the
// same checks, and keeps nothing. For an Admin, before saving it.
func (e *Engine) TryInbound(ctx context.Context, v *Viewer, spec InboundSpec, sample json.RawMessage) (*Trial, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o, err := e.checkInbound(c, &spec)
	if err != nil {
		return nil, err
	}
	items, err := posted(sample, "application/json")
	if err != nil {
		return nil, err
	}
	values, key, problems := e.mapped(c, o, spec.Mapping, items[0])
	out := &Trial{Values: []TrialValue{}, Said: problems}
	for _, m := range spec.Mapping {
		if f := o.byName[m.Field]; f != nil && values[m.Field] != nil {
			out.Values = append(out.Values, TrialValue{f.Name, f.Label, values[f.Name], fmt.Sprint(c.Said(ctx, e.db, f, values[f.Name]))})
		}
	}
	if len(problems) > 0 {
		out.Outcome = "refused"
		return out, nil
	}
	in := &inbound{name: spec.Name, object: o, mode: spec.Mode, key: spec.Key, role: spec.Role, owner: v.ID}
	err = e.write(ctx, in.viewer(), func(w *work) error {
		var err error
		if out.Record, out.Outcome, err = w.arrive(in, values, key); err == nil {
			out.Name = w.e.Called(v, o, w.nameOf(out.Record))
			err = errTrial
		}
		return err
	})
	var refusal *Error
	switch {
	case errors.As(err, &refusal):
		out.Outcome, out.Said = "refused", refusal.Fields
		if len(refusal.Fields) == 0 {
			out.Said = []FieldError{{"", refusal.Text}}
		}
	case err != errTrial:
		return nil, err
	}
	return out, nil
}

func (w *work) nameOf(id int64) string {
	var name string
	w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&name)
	return name
}

// inbound is an address as an arrival reads it.
type inbound struct {
	id     int64
	name   string
	object *Object
	mode   string
	key    string
	header string
	secret []byte
	role   string
	owner  int64
	maps   []Mapped
}

func (in *inbound) viewer() *Viewer { return asMachine("Inbound: "+in.name, in.role, in.owner) }

// Receive takes what was posted to an address: each record it carries is written as the
// address's mapping says, through the same checks as anything else, and a line of its log
// says what it did. A post to no address, or signed wrongly, is refused before anything is
// read. header reads the request's headers.
func (e *Engine) Receive(ctx context.Context, token, kind string, header func(string) string, body []byte) ([]Took, error) {
	in := &inbound{}
	var object int64
	var mapping string
	err := e.db.QueryRowContext(ctx, `SELECT id, name, object_id, mode, key_field, mapping, role, signature, secret, coalesce(created_by, 0) FROM inbound WHERE token_hash = ?`, hashed(token)).
		Scan(&in.id, &in.name, &object, &in.mode, &in.key, &mapping, &in.role, &in.header, &in.secret, &in.owner)
	if err == sql.ErrNoRows {
		return nil, Refusing(404, i18n.T("inbound.nowhere", "There’s no address here."))
	} else if err != nil {
		return nil, err
	}
	c := e.Catalog()
	if in.object = c.ByID[object]; in.object == nil {
		return nil, Refusing(410, i18n.T("inbound.object_gone", "What this address wrote is no longer in the CRM."))
	}
	if err := json.Unmarshal([]byte(mapping), &in.maps); err != nil {
		return nil, err
	}
	if in.header != "" {
		if err := e.signedBy(in, header(in.header), body); err != nil {
			return nil, e.logRefused(ctx, in.id, err, body)
		}
	}
	items, err := posted(body, kind)
	if err != nil {
		return nil, e.logRefused(ctx, in.id, err, body)
	}
	out := make([]Took, len(items))
	for i, item := range items {
		raw, _ := json.Marshal(item)
		values, key, problems := e.mapped(c, in.object, in.maps, item)
		var id int64
		var outcome string
		if len(problems) > 0 {
			err = &Error{Status: 400, Fields: problems}
		} else {
			err = e.write(ctx, in.viewer(), func(w *work) error {
				var err error
				if id, outcome, err = w.arrive(in, values, key); err != nil {
					return err
				}
				return w.logged(in.id, outcome, id, "", raw)
			})
		}
		var refusal *Error
		switch {
		case errors.As(err, &refusal):
			out[i] = Took{Outcome: "refused", Said: refusal.Error()}
			if err := e.write(ctx, nil, func(w *work) error { return w.logged(in.id, "refused", 0, refusal.Error(), raw) }); err != nil {
				return nil, err
			}
		case err != nil:
			return nil, err
		default:
			out[i] = Took{Outcome: outcome, ID: id}
		}
	}
	return out, nil
}

// logRefused keeps a line for an arrival refused whole, and answers its refusal.
func (e *Engine) logRefused(ctx context.Context, id int64, refusal error, body []byte) error {
	if err := e.write(ctx, nil, func(w *work) error { return w.logged(id, "refused", 0, refusal.Error(), body) }); err != nil {
		return err
	}
	return refusal
}

// logged writes a line of an address's log, notes when it last heard, and keeps the newest
// lines only.
func (w *work) logged(inbound int64, outcome string, record int64, said string, body []byte) error {
	if len(body) > 4<<10 {
		body = append(body[:4<<10:4<<10], []byte("…")...)
	}
	return CmpErr(w.Exec(`INSERT INTO inbound_log (inbound_id, arrived_at, outcome, record_id, said, body) VALUES (?, ?, ?, ?, ?, ?)`, inbound, w.Now, outcome, NullID(record), said, string(body)),
		CmpErr(w.Exec(`UPDATE inbound SET arrived_at = ? WHERE id = ?`, w.Now, inbound),
			w.Exec(`DELETE FROM inbound_log WHERE inbound_id = ?1 AND id <= (SELECT id FROM inbound_log WHERE inbound_id = ?1 ORDER BY id DESC LIMIT 1 OFFSET ?2)`, inbound, logKept)))
}

// signed checks the sender's signature: HMAC-SHA256 of the body, keyed with the secret, in
// hex or base64, with or without sha256= before it, as most senders write it.
func (e *Engine) signedBy(in *inbound, said string, body []byte) error {
	secret, err := e.Unseal(in.secret, "inbound")
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	want := mac.Sum(nil)
	said = strings.TrimSpace(said)
	said = strings.TrimPrefix(strings.TrimPrefix(said, "sha256="), "SHA256=")
	for _, read := range []func(string) ([]byte, error){hex.DecodeString, base64.StdEncoding.DecodeString, base64.URLEncoding.DecodeString} {
		if got, err := read(said); err == nil && subtle.ConstantTimeCompare(got, want) == 1 {
			return nil
		}
	}
	return Refusing(401, i18n.T("inbound.unsigned", "Its signature in {header} doesn’t match: it isn’t from the sender this address was given, or the secret differs.", "header", in.header))
}

// posted reads what was posted: a JSON object, a list of up to 100, or a form's fields.
func posted(body []byte, kind string) ([]map[string]any, error) {
	if strings.HasPrefix(kind, "application/x-www-form-urlencoded") {
		form, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, Refusing(400, i18n.T("inbound.form", "What arrived isn’t a form’s fields."))
		}
		one := map[string]any{}
		for k, v := range form {
			one[k] = strings.Join(v, ";")
		}
		return []map[string]any{one}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, Refusing(400, i18n.T("inbound.json", "What arrived isn’t JSON: send an object, or a list of objects."))
	}
	switch raw := raw.(type) {
	case map[string]any:
		return []map[string]any{raw}, nil
	case []any:
		if len(raw) == 0 || len(raw) > mostArrived {
			return nil, Refusing(400, i18n.T("inbound.many", "Send from 1 to {n} records at a time.", "n", mostArrived))
		}
		out := make([]map[string]any, len(raw))
		for i, one := range raw {
			m, ok := one.(map[string]any)
			if !ok {
				return nil, Refusing(400, i18n.T("inbound.json", "What arrived isn’t JSON: send an object, or a list of objects."))
			}
			out[i] = m
		}
		return out, nil
	}
	return nil, Refusing(400, i18n.T("inbound.json", "What arrived isn’t JSON: send an object, or a list of objects."))
}

// atPath is the value at a path in what arrived: data.email, items.0.sku; nil when there is none.
func atPath(item map[string]any, path string) any {
	var v any = item
	for _, step := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[step]
		case []any:
			n, err := strconv.Atoi(step)
			if err != nil || n < 0 || n >= len(x) {
				return nil
			}
			v = x[n]
		default:
			return nil
		}
	}
	return v
}

// mapped is what an item writes, by field, shaped as an import shapes a value; the key that
// finds the record to change; and what could not be read, field by field. A path with nothing
// at it leaves its field as it is.
func (e *Engine) mapped(c *Catalog, o *Object, maps []Mapped, item map[string]any) (map[string]any, any, []FieldError) {
	values := map[string]any{}
	var key any
	var bad []FieldError
	for _, m := range maps {
		raw := m.Value
		if m.From != "" {
			raw = atPath(item, m.From)
		}
		if raw == nil {
			continue
		}
		if m.Field == "outside_id" || m.Field == "id" {
			key = TextOf(raw)
			continue
		}
		f := o.byName[m.Field]
		if f == nil {
			continue
		}
		v, err := c.shape(f, &FieldMap{}, raw)
		if err != nil {
			bad = append(bad, FieldError{f.Name, err.Error()})
			continue
		}
		if f.Type == "lookup" && v != nil {
			n, err := strconv.ParseInt(TextOf(v), 10, 64)
			if err != nil {
				bad = append(bad, FieldError{f.Name, i18n.T("inbound.lookup", "{field} is a record’s id in the CRM, a whole number.", "field", f.Label).String()})
				continue
			}
			v = n
		}
		values[f.Name] = v
	}
	return values, key, bad
}

// arrive writes one item: it finds the record its key names, and changes it, or makes one,
// as the address says. It answers the record and made or changed.
func (w *work) arrive(in *inbound, values map[string]any, outside any) (int64, string, error) {
	o := in.object
	var found []int64
	var key any
	if in.mode != "create" {
		if key = outside; in.key != "outside_id" && in.key != "id" {
			key = values[in.key]
		}
		if key == nil || TextOf(key) == "" {
			return 0, "", RefusingOn(in.key, i18n.T("inbound.no_key", "What arrived says nothing that finds the record to change."))
		}
		var err error
		if found, err = w.keyed(in, key); err != nil {
			return 0, "", err
		}
	}
	switch {
	case len(found) > 1:
		return 0, "", RefusingOn(in.key, i18n.T("inbound.ambiguous", "More than one {object, lower} has {value}: it isn’t changed until one does.", "object", o.Label, "value", TextOf(key)))
	case len(found) == 1:
		return found[0], "changed", w.Update(o.Name, found[0], values, nil)
	case in.mode == "update":
		return 0, "", RefusingOn(in.key, i18n.T("inbound.unfound", "No {object, lower} has {value}, so nothing was changed.", "object", o.Label, "value", TextOf(key)))
	}
	id, err := w.Create(o.Name, values)
	if err == nil && in.key == "outside_id" {
		err = w.Exec(`INSERT INTO external_ref (ref, record_id) VALUES (?, ?)`, fmt.Sprintf("inbound:%d:%s", in.id, TextOf(key)), id)
	}
	return id, "made", err
}

// keyed are the records of the address's object its key finds that its role may read.
func (w *work) keyed(in *inbound, key any) ([]int64, error) {
	o := in.object
	var ids []int64
	var err error
	switch in.key {
	case "outside_id":
		ids, err = w.IDs(`SELECT x.record_id FROM external_ref x JOIN record r ON r.id = x.record_id WHERE x.ref = ? AND r.deleted_at IS NULL AND r.object_id = ?`,
			fmt.Sprintf("inbound:%d:%s", in.id, TextOf(key)), o.ID)
	case "id":
		ids, err = w.IDs(`SELECT id FROM record WHERE id = ? AND object_id = ? AND deleted_at IS NULL`, key, o.ID)
	default:
		f := o.byName[in.key]
		ids, err = w.IDs(fmt.Sprintf(`SELECT t.id FROM %s t JOIN record r ON r.id = t.id WHERE r.object_id = ? AND r.deleted_at IS NULL AND t.%s = ? COLLATE NOCASE LIMIT 3`,
			Ident(o.Table), Ident(f.Column)), o.ID, key)
	}
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, id := range ids {
		row, err := w.Row(o, id, "read")
		if err != nil {
			return nil, err
		}
		if row != nil {
			out = append(out, id)
		}
	}
	return out, nil
}

// newToken is a long random token: what an address or a key carries.
func newToken() string {
	b := make([]byte, 30)
	rand.Read(b)
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")
}

// Upsert changes the record of an object that key finds (an email, a unique field, or id, the
// CRM's own) holding the value values give it, or makes one when none does: what a machine
// sends to keep a record in step with its own. Values are as a person sends them. It answers
// the record and made or changed.
func (e *Engine) Upsert(ctx context.Context, v *Viewer, object, key string, values map[string]any) (id int64, outcome string, err error) {
	o, err := e.Catalog().Object(object)
	if err != nil {
		return 0, "", err
	}
	if o.Kind != "record" || key == "outside_id" || !keyable(o, key) {
		return 0, "", RefusingOn("key", i18n.T("upsert.key", "key is a field that finds one record: an email, a unique field, or id."))
	}
	in := &inbound{object: o, mode: "upsert", key: key}
	found := values[key]
	if key == "id" {
		delete(values, "id")
	}
	err = e.write(ctx, v, func(w *work) error {
		id, outcome, err = w.arrive(in, values, found)
		return err
	})
	return id, outcome, err
}
