package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// The pulls' pictures. A browser test can't reach another system, so the screens of a pull are
// shown from answers kept in web/e2e/pulled.json. This test makes those answers from the engine
// itself, run against the fakes: Salesforce moved first, then Zendesk pulled a page at a time,
// told to wait, mapped with the three accounts that are Salesforce's, tried, moved, checked and
// finished; and a pull that stopped as it began. So what the pictures show is what the server
// says, state by state, and one state's figures are the next's. It fails when the kept answers
// are not what the engine says today: MOVE_PICTURES=1 go test -run TestThePullsPictures ./engine/ writes them again.
func TestThePullsPictures(t *testing.T) {
	e := moving(t)
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }

	sf := newFake(t, e, sfFake().serve)
	first := pullAll(t, e, &now, must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: sf.URL, ClientID: "cid", Secret: "csecret"}))(t).ID)
	moveAll(t, e, &now, first.ID, nil)

	zd := zdFake()
	zf := newFake(t, e, zd.serve)
	zd.cdn = cdn(t, e).URL
	id := must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: zf.URL, ClientID: "crm", Secret: "zd-secret"}))(t).ID
	plan := func() *base.ImportPlan {
		p := must(e.ImportMapping(ctx, ana, id))(t)
		p.Free = 944_000_000 // the one figure that is the machine's, not the move's
		return p
	}
	// Begun: what Connect answers, before anything there is read.
	pics := map[string]any{"begun": plan()}
	for range 500 {
		more := must(e.Work(ctx))(t)
		p := plan()
		if p.Run.State != "receiving" {
			break
		}
		steps := p.Run.Pulled
		switch {
		case p.Run.Waiting != "" && pics["waiting"] == nil:
			pics["waiting"] = p
		case pics["pulling"] == nil && len(steps) > 0 && steps[0].Fetched > 0 && !steps[0].Done:
			pics["pulling"] = p
		case pics["pulling"] != nil && pics["waiting"] == nil && steps[0].Done && zd.limited == 0:
			// Organizations are in: then Zendesk says to slow down.
			zd.limited = 1
		}
		if !more {
			now = now.Add(6 * time.Minute)
		}
	}
	if pics["pulling"] == nil || pics["waiting"] == nil {
		t.Fatalf("the pull was never seen part-way and waiting: %v", pics)
	}
	pics["mapping"] = plan()
	matches := must(e.Matches(ctx, ana, id))(t)
	pics["matches"] = matches
	for _, m := range matches {
		ok(t, e.DecideMatch(ctx, ana, id, m.Object, m.ID, m.Record, true))
	}
	mapping := plan()
	for i := range mapping.Mapping.Objects {
		for j := range mapping.Mapping.Objects[i].Fields {
			if fm := &mapping.Mapping.Objects[i].Fields[j]; mapping.Mapping.Objects[i].Source == "tickets" && fm.Source == "status" {
				fm.Values = map[string]string{"hold": "On hold"}
			}
		}
	}
	if saved := must(e.SaveImportMapping(ctx, ana, id, mapping.Mapping))(t); saved.Problems > 0 {
		t.Fatalf("the mapping has problems: %s", base.FirstProblem(&saved.Mapping))
	}
	settle := func(dry bool, state string) map[string]any {
		must(e.LoadImport(ctx, ana, id, dry, false))(t)
		for range 100 {
			drain(t, e)
			if p := plan(); p.Run.State == state {
				return map[string]any{"plan": p, "check": must(e.ImportReport(ctx, ana, id))(t)}
			}
			now = now.Add(time.Minute)
		}
		t.Fatalf("the load never came to %s", state)
		return nil
	}
	tried := settle(true, "ready")
	// A trial says what would not come, a move what did not: the same file, each in its tense.
	if ch := tried["check"].(*base.Check); len(ch.Refused) != 1 || !strings.Contains(ch.Refused[0].Note, "so it won’t come") {
		t.Errorf("the trial says of the file over the limit: %+v", ch.Refused)
	}
	now = now.Add(4 * time.Minute)
	done := settle(false, "done")
	if ch := done["check"].(*base.Check); len(ch.Refused) != 1 || !strings.Contains(ch.Refused[0].Note, "so it didn’t come") {
		t.Errorf("the move says of the file over the limit: %+v", ch.Refused)
	}
	pics["tried"], pics["done"] = tried, done
	must(e.FinishImport(ctx, ana, id))(t)
	pics["finished"] = plan()

	// Stopped: a pull Zendesk answered as it shouldn't offers to pull again with the key it
	// kept; one whose key Zendesk no longer takes, to connect again.
	for _, stop := range []struct {
		pic string
		how *bool
	}{{"failed", &zd.broken}, {"refused", &zd.refused}} {
		id = must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: zf.URL, ClientID: "crm", Secret: "zd-secret"}))(t).ID
		*stop.how = true
		pullAll(t, e, &now, id)
		pics[stop.pic] = plan()
		*stop.how = false
	}

	// The fake answers at this machine's own address: the pictures name a company's.
	raw, _ := json.MarshalIndent(pics, "", " ")
	raw = bytes.ReplaceAll(raw, []byte("127.zendesk.com"), []byte("northwind.zendesk.com"))
	raw = bytes.ReplaceAll(raw, []byte("zendesk:127"), []byte("zendesk:northwind"))
	raw = append(raw, '\n')
	if strings.Contains(string(raw), "127.0.0.1") || strings.Contains(string(raw), "zd-secret") {
		t.Fatal("the pictures hold the fake's address or its key")
	}
	const kept = "../web/e2e/pulled.json"
	if os.Getenv("MOVE_PICTURES") != "" {
		ok(t, os.WriteFile(kept, raw, 0o644))
		return
	}
	if was, _ := os.ReadFile(kept); !bytes.Equal(was, raw) {
		t.Errorf("%s is not what the engine says now: MOVE_PICTURES=1 go test -run TestThePullsPictures ./engine/ writes it, then the pull's screens are photographed again", kept)
	}
}
