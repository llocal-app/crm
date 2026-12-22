package engine

import (
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// A rebuild reads the system a move came from with the move's own key, at the addresses of its
// automations, templates, forms and reports and what they name, and nowhere else; an Admin's,
// and only while the move keeps its key.
func TestARebuildReadsTheSystemWithTheMovesKey(t *testing.T) {
	e, _ := pulling(t)
	f := newFake(t, e, hsFake().serve)
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	r := must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t)
	read := must(e.ReadThere(ctx, ana, r.ID, "/crm/pipelines/2026-09/deals", 0))(t)
	if read.System != "HubSpot" || read.Part != 0 || !strings.Contains(string(read.Answer), `"Sales Pipeline"`) {
		t.Errorf("a pipeline, as HubSpot said it: %+v", read)
	}
	for _, path := range []string{"/crm/objects/2026-09/contacts", "/crm/pipelines/../objects/2026-09/contacts", "https://evil.example/automation/v4/flows",
		"//evil.example/automation/v4/flows", "/crm/pipelines%2F..%2Fobjects/2026-09/contacts"} {
		if _, err := e.ReadThere(ctx, ana, r.ID, path, 0); err == nil || !strings.Contains(err.Error(), "only where its automations") {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := e.ReadThere(ctx, ben, r.ID, "/crm/pipelines/2026-09/deals", 0); err == nil {
		t.Error("a Sales rep read the old system")
	}
	if _, err := e.ReadThere(ctx, ana, r.ID, "/automation/v4/flows", 0); err == nil || !strings.Contains(err.Error(), "answered 404 at /automation/v4/flows") {
		t.Errorf("an address the account doesn't answer: %v", err)
	}
	must(e.FinishImport(ctx, ana, r.ID))(t)
	if _, err := e.ReadThere(ctx, ana, r.ID, "/crm/pipelines/2026-09/deals", 0); err == nil || !strings.Contains(err.Error(), "key was removed") {
		t.Errorf("read after the move was finished: %v", err)
	}
}
