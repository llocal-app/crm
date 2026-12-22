package engine

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// The seeds' world in two systems, as a company holds it: Salesforce moved first, then Zendesk,
// whose organizations are Salesforce's accounts by domain and whose people are its contacts by
// email. Each pair is shown before the trial, taken as the same unless someone says Another,
// and the move makes none of them twice: the tickets land on Salesforce's accounts.
func TestTheSeedsBecomeOne(t *testing.T) {
	e, now := pulling(t)
	// What a line comes to is worked out by a step of the sales objects' own, not here: one of the test's stands in.
	e.Before("opportunity_line_item", func(_ context.Context, _ *sql.Tx, ch *base.Change) error {
		quantity, _ := ch.Values["quantity"].(float64)
		price, _ := ch.Values["unit_price"].(int64)
		ch.Values["total"] = int64(max(quantity, 1)) * price
		return nil
	})
	org := sfSeedable()
	sf := newFake(t, e, org.serve)
	seeding(t, seeder(t, "salesforce"), []string{"SF_ADDRESS=" + onPlain(t, sf), "SF_CLIENT_ID=cid", "SF_SECRET=csecret"})
	org.learn()
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: sf.URL, ClientID: "cid", Secret: "csecret"}))(t).ID)
	// A mail comes with its words, its date, who it was from and to and which way; an event with
	// its start and end; and each stage with none here has the nearest one here offered.
	to, near := map[string]string{}, map[string]string{}
	for _, om := range must(e.ImportMapping(ctx, ana, r.ID))(t).Mapping.Objects {
		for _, fm := range om.Fields {
			to[om.Source+"."+fm.Source] = fm.To
			for v, s := range fm.Nearest {
				near[om.Source+"."+v] = s
			}
		}
	}
	for f, want := range map[string]string{"EmailMessage.TextBody": "body", "EmailMessage.MessageDate": "occurred_at", "EmailMessage.FromAddress": "from", "EmailMessage.ToAddress": "to",
		"EmailMessage.Direction": "direction", "EmailMessage.CreatedDate": "", "Event.StartDateTime": "occurred_at", "Event.EndDateTime": "ends_at"} {
		if to[f] != want {
			t.Errorf("%s fills %q, not %q", f, to[f], want)
		}
	}
	for v, want := range map[string]string{"Opportunity.Value Proposition": "Needs Analysis", "Opportunity.Perception Analysis": "Proposal/Price Quote", "Case.Escalated": "On hold", "Case.Working": "Open"} {
		if near[v] != want {
			t.Errorf("the nearest stage to %s is %q, not %q", v, near[v], want)
		}
	}
	ch := moveAll(t, e, now, r.ID, map[string]map[string]string{
		"Opportunity.StageName": {"Value Proposition": "Needs Analysis", "Id. Decision Makers": "Needs Analysis", "Perception Analysis": "Proposal/Price Quote"},
		"Case.Status":           {"Working": "Open", "Escalated": "On hold"}})
	even(t, ch, "the seeded org")
	if e.countOf(t, `SELECT count(*) FROM participant p JOIN endpoint x ON x.id = p.endpoint_id WHERE p.role = 'from' AND x.address = 'service@alderwoodkitchen.example.com'`) == 0 ||
		e.countOf(t, `SELECT count(*) FROM item WHERE kind = 'meeting' AND duration_seconds > 0`) == 0 {
		t.Error("the mail came without who it was from, or the meetings without how long")
	}
	// The other user's records wait under their name, until they are handed to someone here.
	waits := `SELECT count(*) FROM pending_user p JOIN source_owner so ON so.id = p.source_owner_id WHERE so.source_id = '005000000000002'`
	if e.countOf(t, waits) == 0 {
		t.Fatal("nothing waits for Salesforce's other user")
	}
	plan := must(e.HandWaiting(ctx, ana, r.ID, "005000000000002", ana.ID))(t)
	if e.countOf(t, waits) != 0 || !slices.ContainsFunc(plan.Mapping.Users, func(u base.UserMap) bool { return u.Source == "005000000000002" && u.To == ana.ID }) {
		t.Error("the other user's records weren't handed to Ana")
	}
	live := func(table string) int64 {
		return e.countOf(t, `SELECT count(*) FROM `+table+` x JOIN record r ON r.id = x.id WHERE r.deleted_at IS NULL`)
	}
	accounts, people := live("account"), live("person")

	desk := zdSeedable()
	zf := newFake(t, e, desk.serve)
	desk.cdn = cdn(t, e).URL
	seeding(t, seeder(t, "zendesk"), []string{"ZENDESK_ADDRESS=" + onPlain(t, zf), "ZENDESK_CLIENT_ID=crm", "ZENDESK_SECRET=zd-secret"})
	zr := pullAll(t, e, now, must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: zf.URL, ClientID: "crm", Secret: "zd-secret"}))(t).ID)
	if zr.State != "mapping" {
		t.Fatalf("the Zendesk pull ended %s: %s", zr.State, zr.Error)
	}
	matches := must(e.Matches(ctx, ana, zr.ID))(t)
	shared := len(desk.orgs) - 1 // all but the stand-in's own Granite Works
	if len(matches) != shared {
		t.Fatalf("%d of Zendesk's %d organizations are shown as accounts here, not %d", len(matches), len(desk.orgs), shared)
	}
	for _, m := range matches {
		if m.Same != nil || m.Name != m.Here || m.Why != "domain" {
			t.Errorf("%s is shown as %s (%s), decided %v before anyone said", m.Name, m.Here, m.Why, m.Same)
		}
	}
	// Hold is On hold by itself; nothing else needs a word before the trial.
	plan = must(e.ImportMapping(ctx, ana, zr.ID))(t)
	for _, om := range plan.Mapping.Objects {
		for _, fm := range om.Fields {
			if om.Source == "tickets" && fm.Source == "status" && fm.Values["hold"] != "On hold" {
				t.Errorf("hold becomes %q", fm.Values["hold"])
			}
		}
	}

	// The trial takes each as the same: it would join them, and make only what is new.
	must(e.SaveImportMapping(ctx, ana, zr.ID, plan.Mapping))(t)
	must(e.LoadImport(ctx, ana, zr.ID, true, false))(t)
	for range 100 {
		drain(t, e)
		if must(e.RunOf(ctx, zr.ID))(t).State == "ready" {
			break
		}
		*now = now.Add(time.Minute)
	}
	trial := must(e.ImportReport(ctx, ana, zr.ID))(t)
	for _, o := range trial.Objects {
		if o.Source == "organizations" && (o.Made != 1 || o.Merged != int64(shared)) {
			t.Errorf("the trial would make %d organizations and join %d: %s", o.Made, o.Merged, trial.Line)
		}
	}
	joined := 0
	for _, o := range trial.Objects {
		joined += int(o.Merged)
	}
	if len(trial.Merged) != joined {
		t.Errorf("the trial says %d would be joined and names %d", joined, len(trial.Merged))
	}
	for _, m := range must(e.Matches(ctx, ana, zr.ID))(t) {
		if m.Same == nil || !*m.Same {
			t.Errorf("%s isn't kept as the same after the trial", m.Name)
		}
	}

	ch = moveAll(t, e, now, zr.ID, nil)
	if n := live("account"); n != accounts+1 {
		t.Errorf("%d accounts after Zendesk, %d before: only Granite Works is new\n%s", n, accounts, ch.Line)
	}
	newPeople := e.countOf(t, `SELECT count(*) FROM person p JOIN record r ON r.id = p.id AND r.deleted_at IS NULL JOIN external_ref z ON z.record_id = p.id AND z.ref LIKE 'zendesk:%'
		WHERE NOT EXISTS (SELECT 1 FROM external_ref s WHERE s.record_id = p.id AND s.ref LIKE 'salesforce:%')`)
	if n := live("person"); n != people+newPeople || newPeople > 2 {
		t.Errorf("%d people after Zendesk, %d before, %d of them new", n, people, newPeople)
	}
	if n := e.countOf(t, `SELECT count(*) FROM support_case c JOIN external_ref x ON x.record_id = c.account_id AND x.ref LIKE 'salesforce:%' JOIN external_ref z ON z.record_id = c.id AND z.ref LIKE 'zendesk:%'`); n < int64(len(desk.tickets)-2) {
		t.Errorf("%d of Zendesk's %d tickets landed on Salesforce's accounts", n, len(desk.tickets))
	}
}
