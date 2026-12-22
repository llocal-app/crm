package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// tokenOf is the token in an address the CRM showed once.
func tokenOf(t *testing.T, address string) string {
	t.Helper()
	_, tok, found := strings.Cut(address, "/in/")
	if !found || len(tok) < 32 {
		t.Fatalf("an address: %s", address)
	}
	return tok
}

// An address that takes data in writes what arrives through the engine, as the address, by
// its mapping: made, changed by its key, refused in plain words; every line in its log.
func TestAnAddressTakesDataIn(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	spec := base.InboundSpec{Name: "Shop", Object: "contact", Mode: "upsert", Key: "email", Role: "sales", Mapping: []base.Mapped{
		{Field: "email", From: "customer.email"}, {Field: "first_name", From: "customer.first"}, {Field: "last_name", From: "customer.last"}, {Field: "source", Value: "Web"}}}
	sample := json.RawMessage(`{"customer": {"email": "Dana@Acme.example", "first": "Dana", "last": "Reyes"}}`)
	tried := must(e.TryInbound(ctx, ana, spec, sample))(t)
	if tried.Outcome != "made" || len(tried.Values) != 4 || tried.Values[0].Field != "email" || tried.Values[3].Shown != "Web" {
		t.Errorf("a trial: %+v", tried)
	}
	if e.count(t, `SELECT count(*) FROM person WHERE last_name = 'Reyes'`) != 0 {
		t.Fatal("a trial kept what it wrote")
	}
	id, address := must2(e.SaveInbound(ctx, ana, spec))(t)
	tok := tokenOf(t, address)
	if e.count(t, `SELECT count(*) FROM inbound WHERE instr(token_hash, ?) > 0 OR instr(mapping, ?) > 0`, tok, tok) != 0 {
		t.Fatal("the token is kept")
	}
	if listed, _ := json.Marshal(must(e.Inbounds(ctx, ana))(t)); strings.Contains(string(listed), tok) {
		t.Fatal("the address is given out again")
	}
	ok(t, e.ChangeField(ctx, ana, "contact", "last_name", map[string]any{"is_tracked": true}))
	flow := e.switched(t, base.FlowSpec{Name: "Welcome", Object: "contact", Trigger: "made", Steps: []base.Step{{Do: "tell", Owner: true, Message: "{{FirstName}} came in"}}})
	took := must(e.Receive(ctx, tok, "application/json", noHeader, sample))(t)
	if len(took) != 1 || took[0].Outcome != "made" {
		t.Fatalf("what arrived: %+v", took)
	}
	dana := took[0].ID
	got := must(e.Get(ctx, ana, "contact", dana, nil))(t)
	if got["email"] != "dana@acme.example" && got["email"] != "Dana@Acme.example" || got["source"] != "Web" || got["owner_id"] != int64(1) {
		t.Errorf("the record made: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM record WHERE id = ? AND created_through = 'Inbound: Shop' AND created_by = 1`, dana) != 1 {
		t.Error("the record does not say it came in by the address, for its maker")
	}
	e.drain(t)
	if e.runStates(t, flow) != "done:1" {
		t.Errorf("its flow: %s", e.runStates(t, flow))
	}
	took = must(e.Receive(ctx, tok, "application/json", noHeader, []byte(`[{"customer": {"email": "dana@acme.example", "first": "Dana", "last": "Reyes-Hale"}}, {"customer": {"first": "No"}}]`)))(t)
	if len(took) != 2 || took[0].Outcome != "changed" || took[0].ID != dana || took[1].Outcome != "refused" || !strings.Contains(took[1].Said, "nothing that finds the record") {
		t.Errorf("a list: %+v", took)
	}
	if got := must(e.Get(ctx, ana, "contact", dana, nil))(t)["last_name"]; got != "Reyes-Hale" {
		t.Errorf("changed by its email: %v", got)
	}
	if past := string(must(json.Marshal(must(e.History(ctx, ana, "contact", dana))(t)))(t)); !strings.Contains(past, `Inbound: Shop`) {
		t.Errorf("history does not say the change came in by the address: %s", past)
	}
	log := must(e.InboundLog(ctx, ana, id, 0, 10))(t)
	if len(log) != 3 || log[0].Outcome != "refused" || log[1].Outcome != "changed" || log[2].Outcome != "made" || log[2].Name != "Dana Reyes-Hale" || !strings.Contains(log[2].Body, "Dana") {
		t.Errorf("the log: %+v", log)
	}
	if in := must(e.Inbounds(ctx, ana))(t)[0]; in.Day["made"] != 1 || in.Day["changed"] != 1 || in.Day["refused"] != 1 || in.ArrivedAt == nil {
		t.Errorf("what arrived in a day: %+v", in)
	}

	// An id from the sender finds the record it made; a new address stops the old.
	outside := base.InboundSpec{Name: "Orders", Object: "account", Mode: "upsert", Key: "outside_id", Role: "admin", Mapping: []base.Mapped{{Field: "outside_id", From: "id"}, {Field: "name", From: "company"}, {Field: "annual_revenue", From: "revenue"}}}
	orders, address := must2(e.SaveInbound(ctx, ana, outside))(t)
	tok = tokenOf(t, address)
	first := must(e.Receive(ctx, tok, "application/json", noHeader, []byte(`{"id": 991, "company": "Acme", "revenue": "12,500.50"}`)))(t)[0]
	again := must(e.Receive(ctx, tok, "application/json", noHeader, []byte(`{"id": 991, "company": "Acme Supply"}`)))(t)[0]
	if first.Outcome != "made" || again.Outcome != "changed" || again.ID != first.ID {
		t.Errorf("by the sender's id: %+v %+v", first, again)
	}
	if got := must(e.Get(ctx, ana, "account", first.ID, nil))(t); got["name"] != "Acme Supply" || got["annual_revenue"] != int64(1250050) {
		t.Errorf("an amount as the sender writes it: %v", got)
	}
	newer := must(e.NewInboundAddress(ctx, ana, orders))(t)
	refused(t, second(e.Receive(ctx, tok, "application/json", noHeader, []byte(`{"id": 1}`))), 404, "There’s no address here.")
	must(e.Receive(ctx, tokenOf(t, newer), "application/json", noHeader, []byte(`{"id": 992, "company": "Globex"}`)))(t)

	// A field the role may not write, a value that isn't one, a bad mapping: each said.
	_, _, err := e.SaveInbound(ctx, ana, base.InboundSpec{Name: "Bad", Object: "contact", Mode: "update", Key: "phone", Role: "nobody", Mapping: []base.Mapped{{Field: "nope", From: "x"}}})
	refused(t, err, 400, "To find the record to change")
	for _, s := range []string{"Pick the role", "have no field called nope"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("a bad address is not refused for %q: %v", s, err)
		}
	}
	refused(t, second(e.Receive(ctx, tokenOf(t, newer), "application/json", noHeader, []byte(`not json`))), 400, "isn’t JSON")
	refused(t, second(e.Receive(ctx, tokenOf(t, newer), "application/json", noHeader, []byte(`[`+strings.Repeat(`{},`, 100)+`{}]`))), 400, "from 1 to 100")
	ok(t, e.RemoveInbound(ctx, ana, orders))
	refused(t, second(e.Receive(ctx, tokenOf(t, newer), "application/json", noHeader, []byte(`{"id": 3}`))), 404, "")
	refused(t, second(e.Inbounds(ctx, ben)), 403, "")
}

func noHeader(string) string { return "" }

// A sender's signature is checked before anything is read, in hex or base64, with or without
// sha256=; the secret is sealed.
func TestAnAddressChecksItsSendersSignature(t *testing.T) {
	e := start(t)
	spec := base.InboundSpec{Name: "Signed", Object: "lead", Mode: "create", Role: "sales", Header: "X-Shop-Hmac", Secret: "whsec-a-long-shared-secret",
		Mapping: []base.Mapped{{Field: "last_name", From: "name"}, {Field: "company", From: "company"}}}
	_, address := must2(e.SaveInbound(ctx, ana, spec))(t)
	if e.count(t, `SELECT count(*) FROM inbound WHERE instr(secret, ?) > 0`, "whsec-a-long-shared-secret") != 0 {
		t.Fatal("the secret is kept in the clear")
	}
	body := []byte(`{"name": "Reyes", "company": "Acme"}`)
	mac := hmac.New(sha256.New, []byte("whsec-a-long-shared-secret"))
	mac.Write(body)
	sum := mac.Sum(nil)
	for _, said := range []string{hex.EncodeToString(sum), "sha256=" + hex.EncodeToString(sum), base64.StdEncoding.EncodeToString(sum)} {
		took, err := e.Receive(ctx, tokenOf(t, address), "application/json", func(h string) string { return map[string]string{"X-Shop-Hmac": said}[h] }, body)
		if err != nil || took[0].Outcome != "made" {
			t.Errorf("signed %s: %v %v", said, took, err)
		}
	}
	for _, said := range []string{"", "sha256=00", hex.EncodeToString(sum[:31])} {
		_, err := e.Receive(ctx, tokenOf(t, address), "application/json", func(string) string { return said }, body)
		refused(t, err, 401, "doesn’t match")
	}
	if e.count(t, `SELECT count(*) FROM inbound_log WHERE outcome = 'refused' AND said LIKE '%doesn’t match%'`) != 3 {
		t.Error("a wrongly signed post is not in the log")
	}
	_, _, err := e.SaveInbound(ctx, ana, base.InboundSpec{Name: "No secret", Object: "lead", Mode: "create", Role: "sales", Header: "X-Sig", Mapping: spec.Mapping})
	refused(t, err, 400, "Give the secret")
}

// A key is shown once and kept as its hash: with it a machine is that machine, with its
// role; revoked, it is refused. Its use is noted at most once an hour.
func TestAKeyForAMachine(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	id, key := must2(e.MakeKey(ctx, ana, "Zapier", "sales"))(t)
	if !strings.HasPrefix(key, "crm_") || len(key) < 40 || e.count(t, `SELECT count(*) FROM machine_key WHERE instr(hash, ?) > 0`, key) != 0 {
		t.Fatalf("the key, or that it is kept: %s", key)
	}
	_, _, err := e.MakeKey(ctx, ana, "Zapier", "sales")
	refused(t, err, 400, "Another key has this name.")
	_, _, err = e.MakeKey(ctx, ana, "Other", "root")
	refused(t, err, 400, "Pick the role")
	v, keyID, err := e.Holder(ctx, key)
	if err != nil || keyID != id || v.Through != "API: Zapier" || v.Roles[0] != "sales" || v.Admin || v.ID != 1 {
		t.Fatalf("the machine a key is: %+v %v", v, err)
	}
	lead := must(e.Create(ctx, v, "lead", map[string]any{"last_name": "Reyes", "company": "Acme"}))(t)
	if got := must(e.Get(ctx, ana, "lead", lead, nil))(t); got["owner_id"] != int64(1) {
		t.Errorf("a machine's record is not its maker's: %v", got["owner_id"])
	}
	listed := must(e.Keys(ctx, ana))(t)
	if len(listed) != 1 || listed[0].Hint != key[len(key)-4:] || listed[0].UsedAt == nil || *listed[0].UsedAt != "2026-12-05T15:00:00Z" {
		t.Errorf("the keys: %+v", listed)
	}
	if e.at("2026-12-05T15:30:00Z"); third(e.Holder(ctx, key)) != nil || *must(e.Keys(ctx, ana))(t)[0].UsedAt != "2026-12-05T15:00:00Z" {
		t.Error("a key's use was noted twice in an hour")
	}
	ok(t, e.RevokeKey(ctx, ana, id))
	refused(t, third(e.Holder(ctx, key)), 401, "revoked")
	refused(t, third(e.Holder(ctx, "crm_not-a-key")), 401, "")
	if len(must(e.Keys(ctx, ana))(t)) != 0 {
		t.Error("a revoked key is still listed")
	}
	refused(t, second(e.Keys(ctx, ben)), 403, "")
	_ = time.Hour
}

// Upsert changes the record a key finds, or makes one, and is refused when two hold the value.
func TestUpsert(t *testing.T) {
	e := start(t)
	made, how := must2(e.Upsert(ctx, ana, "lead", "email", map[string]any{"email": "kim@example.com", "last_name": "Kim", "company": "Initech"}))(t)
	again, how2 := must2(e.Upsert(ctx, ana, "lead", "email", map[string]any{"email": "KIM@example.com", "title": "Buyer"}))(t)
	if how != "made" || how2 != "changed" || again != made {
		t.Errorf("upsert: %d %s %d %s", made, how, again, how2)
	}
	byID, how3 := must2(e.Upsert(ctx, ana, "lead", "id", map[string]any{"id": made, "title": "Head buyer"}))(t)
	if byID != made || how3 != "changed" || must(e.Get(ctx, ana, "lead", made, nil))(t)["title"] != "Head buyer" {
		t.Errorf("upsert by id: %d %s", byID, how3)
	}
	_, _, err := e.Upsert(ctx, ana, "lead", "phone", map[string]any{"phone": "1"})
	refused(t, err, 400, "key is a field that finds one record")
}

func third[A, B any](_ A, _ B, err error) error { return err }
