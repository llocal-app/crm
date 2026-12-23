package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// A token given for one address goes there and nowhere else: not to another, not in the list, the audit trail, a run, a
// call's log or an export, whatever the address says back.
func TestAHeaderGoesToItsAddressAlone(t *testing.T) {
	const token, other = "tk-5f0c9a7be1", "Basic dXNlcjpwYXNzd29yZA=="
	y, ctx := newQuay(t), t.Context()
	y.SetKey(strings.Repeat("k", 32))
	y.Outside = func(netip.AddrPort) bool { return true }
	heard := map[string]http.Header{}
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heard[r.URL.Path] = r.Header.Clone()
		json.NewEncoder(w).Encode(r.Header)
	}))
	defer far.Close()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	build, signed, err := y.SaveWebhook(ctx, y.ada, "Build server", far.URL+"/build")
	ok(err)
	chat, _, err := y.SaveWebhook(ctx, y.ada, "Chat", far.URL+"/chat")
	ok(err)
	ok(y.SetCallHeaders(ctx, y.ada, build, []CallHeader{{"Authorization", "Bearer " + token}, {"X-Team", "7"}}))
	ok(y.SetCallHeaders(ctx, y.ada, chat, []CallHeader{{"Authorization", other}}))
	ok(y.SetCallHeaders(ctx, y.ada, build, []CallHeader{{"authorization", ""}, {"X-Pool", "large"}}))

	for attack, by := range map[string]struct {
		as      *Viewer
		headers []CallHeader
		want    string
	}{
		"somebody who is no Admin":      {y.cal, nil, "Only an Admin"},
		"a header with no value yet":    {y.ada, []CallHeader{{"X-New", ""}}, "Give X-New its value"},
		"another header in its value":   {y.ada, []CallHeader{{"X-New", "a\r\nX-Evil: b"}}, "one line"},
		"another header in its name":    {y.ada, []CallHeader{{"X-New: a\r\nX-Evil", "b"}}, "letters, figures"},
		"another host by its name":      {y.ada, []CallHeader{{"host", "evil.example"}}, "sets host itself"},
		"a signature of their own":      {y.ada, []CallHeader{{"x-harbor-signature", "sha256=0"}}, "sets x-harbor-signature itself"},
		"a request inside this one":     {y.ada, []CallHeader{{"Transfer-Encoding", "chunked"}}, "sets Transfer-Encoding itself"},
		"one header twice":              {y.ada, []CallHeader{{"X-Pool", "a"}, {"x-pool", "b"}}, "twice"},
		"more than an address is given": {y.ada, make([]CallHeader, headersMost+1), "20 headers"},
		"a value without an end":        {y.ada, []CallHeader{{"X-New", strings.Repeat("a", 4001)}}, "4,000"},
	} {
		if err := y.SetCallHeaders(ctx, by.as, build, by.headers); err == nil || !strings.Contains(err.Error(), by.want) {
			t.Errorf("%s: %v", attack, err)
		}
	}

	secure, _ := http.NewRequest("GET", "https://build.example/x", nil)
	open, _ := http.NewRequest("GET", "http://build.example/x", nil)
	if y.client().CheckRedirect(open, []*http.Request{secure}) == nil {
		t.Error("a redirect takes a token off the secure line")
	}

	runs := y.on(FlowSpec{Name: "Build", Object: "boat", Trigger: "changed", Steps: []Step{
		{Do: "call", Webhook: build, Answer: true}, {Do: "log", Message: "It said {{answer.body}}"}, {Do: "call", Webhook: chat, Message: "{{answer.body}}"}}})
	ok(y.Update(ctx, y.ada, "boat", y.tern, map[string]any{"length": 9}, nil))
	y.drain()
	if said := y.said(runs); !strings.HasPrefix(said, "done:") || !strings.Contains(said, "•••") {
		t.Errorf("the run: %s", said)
	}
	if got := heard["/build"]; got.Get("Authorization") != "Bearer "+token || got.Get("X-Pool") != "large" || got.Get("X-Team") != "" || !strings.HasPrefix(got.Get("X-HARBOR-Signature"), "sha256=") {
		t.Errorf("the build server heard %v", got)
	}
	if got := heard["/chat"]; got.Get("Authorization") != other || got.Get("X-Pool") != "" {
		t.Errorf("the chat heard %v", got)
	}

	listed, err := y.Webhooks(ctx, y.ada)
	ok(err)
	if fmt.Sprint(listed[0].Headers, listed[1].Headers) != "[authorization X-Pool] [Authorization]" {
		t.Errorf("the list names %v and %v", listed[0].Headers, listed[1].Headers)
	}
	var out strings.Builder
	ok(y.Export(ctx, y.ada, &out, false))
	places := map[string]string{"the list": fmt.Sprintf("%+v", listed), "an export": out.String()}
	tables, err := Table(ctx, y.db, `SELECT name FROM sqlite_schema WHERE type = 'table'`)
	ok(err)
	for _, table := range tables {
		rows, err := Table(ctx, y.db, `SELECT * FROM `+Ident(Str(table["name"])))
		if err == nil {
			places[Str(table["name"])] = fmt.Sprintf("%v %s", rows, rows)
		}
	}
	for place, says := range places {
		for _, secret := range []string{token, other[6:], signed} {
			if strings.Contains(says, secret) {
				t.Errorf("%s says %s", place, secret)
			}
		}
	}
	ok(y.RemoveWebhook(ctx, y.ada, build))
	if left := y.one(`SELECT length(secret) || headers FROM webhook WHERE id = ?`, build); left != "0[]" {
		t.Errorf("a removed address keeps %s", left)
	}
}
