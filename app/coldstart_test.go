package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// A data folder for measuring a cold start: a generated move of 200,000 records loaded as a
// company would load them, Slack connected with the tests' secrets, written to CRM_COLD as
// app.db. scripts/coldstart.sh starts the built server on a copy of it and times the first
// answer to Slack. It takes minutes, so it runs only with CRM_COLD set.
func TestAColdStartFile(t *testing.T) {
	dir := os.Getenv("CRM_COLD")
	if dir == "" {
		t.Skip("set CRM_COLD to an empty folder to write a data folder of 200,000 records there")
	}
	n := 200000
	if v, err := strconv.Atoi(os.Getenv("CRM_COLD_RECORDS")); err == nil {
		n = v
	}
	c := start(t)
	c.roster(ana, ben, cy, rep, vic)
	s := newSlack(t)
	c.e.Hosts = s.hosts()
	c.get(ana, "PUT", "/api/setup/connections/slack", map[string]any{"bot_token": slackBot, "signing_secret": slackSigning})
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	var bundle bytes.Buffer
	if err := generate(&bundle, n, 1); err != nil {
		t.Fatal(err)
	}
	raw := bundle.Bytes()
	run := c.get(ana, "POST", "/api/setup/imports", map[string]any{"file_name": "big.zip", "total_bytes": len(raw)})
	id := run["id"].(float64)
	for at := 0; at < len(raw); at += base.ImportPieceMost {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("PUT", fmt.Sprintf("/api/setup/imports/%.0f/upload?offset=%d", id, at), bytes.NewReader(raw[at:min(at+base.ImportPieceMost, len(raw))]))
		c.sign(r, ana)
		c.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("a piece: %d %s", w.Code, w.Body)
		}
	}
	drain := func() {
		for {
			more, err := c.e.Work(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !more {
				return
			}
		}
	}
	drain()
	plan := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)
	c.ask(ana, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/mapping", id), plan["mapping"])
	c.get(ana, "POST", fmt.Sprintf("/api/setup/imports/%.0f/load", id), map[string]any{})
	drain()
	records := c.count(`SELECT count(*) FROM record`)
	os.Remove(filepath.Join(dir, "app.db"))
	if _, err := c.DB.Exec(`VACUUM INTO ?`, filepath.Join(dir, "app.db")); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d records written to %s", records, filepath.Join(dir, "app.db"))
}
