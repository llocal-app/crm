package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// A berth of Bo's is Bo's alone, and nobody is above that: not Ada, an Admin, nor a flow, a formula or an export of the app's own.
// Each road says what it says of the berth that is everyone's, and nothing of Bo's.
func TestAScopeNobodyIsAbove(t *testing.T) {
	y, ctx := newQuay(t), t.Context()
	y.SetKey(strings.Repeat("k", 32))
	y.Outside = func(netip.AddrPort) bool { return true }
	y.ScopeForAll("berth", func(s *Select, rec string, _ Act) string {
		return fmt.Sprintf("(%s.name NOT LIKE %s OR %[1]s.owner_id IS %[3]d)", rec, s.Arg("Zebra%"), s.Viewer().Self())
	})
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	bo, err := y.People(ctx, 2)
	ok(err)
	hidden, err := y.Create(ctx, bo, "berth", map[string]any{"name": "Zebra berth"})
	ok(err)
	_, err = y.WriteNote(ctx, bo, Note{Records: []int64{hidden, y.tern}, Body: "Moved here"})
	ok(err)
	ok(y.Tag(ctx, bo, "berth", hidden, "Zebra"))
	ok(y.Tag(ctx, y.ada, "berth", y.berth, "A4 tag"))

	field := func(spec FieldSpec) {
		t.Helper()
		_, err := y.MakeField(ctx, y.ada, spec)
		ok(err)
	}
	field(FieldSpec{Object: "berth", Label: "Sign", Type: "text"})
	field(FieldSpec{Object: "berth", Label: "Of", Type: "lookup", Lookup: "boat"})
	for berth, sign := range map[int64]string{hidden: "Zebra sign", y.berth: "A4 sign"} {
		ok(y.Update(ctx, bo, "berth", berth, map[string]any{"sign__c": sign, "of__c": y.tern}, nil))
	}

	var heard strings.Builder
	far := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { io.Copy(&heard, r.Body) }))
	defer far.Close()
	hook, _, err := y.SaveWebhook(ctx, y.ada, "Harbor board", far.URL)
	ok(err)
	say := []Step{{Do: "log", Message: "{{Berth.Name}} {{Berth.Sign}}"}, {Do: "find", Object: "berth"}, {Do: "log", Message: "{{found.size}}:{{#found}} {{Name}}{{/}}"},
		{Do: "each", Object: "berth", Steps: []Step{{Do: "log", Message: "{{Name}} {{Sign}}"}}}, {Do: "call", Webhook: hook}, {Do: "call", Webhook: hook, Message: "{{Berth.Name}}"}}
	every := y.on(FlowSpec{Name: "Any berth", Object: "berth", Trigger: "any_change", Steps: []Step{{Do: "log", Message: "{{Name}} {{Sign}}"}, {Do: "call", Webhook: hook}}})
	moved := y.on(FlowSpec{Name: "Moved", Object: "boat", Trigger: "changed", Steps: append([]Step{{Do: "log", Message: "from {{change.from}} to {{change.to}}"}}, say...)})
	person := y.on(FlowSpec{Name: "As them", Object: "boat", Trigger: "changed", Terms: Terms{AsPerson: true}, Steps: say[:4]})
	for _, berth := range []int64{hidden, y.berth} {
		ok(y.Update(ctx, bo, "berth", berth, map[string]any{"of__c": y.old}, nil))
		ok(y.Update(ctx, bo, "boat", y.tern, map[string]any{"berth_id": berth}, nil))
		ok(y.Update(ctx, y.ada, "boat", y.tern, map[string]any{"length": 8 + berth}, nil))
		y.drain()
	}
	ok(y.Update(ctx, bo, "boat", y.tern, map[string]any{"berth_id": hidden}, nil))
	y.drain()

	in := func(write func(io.Writer) error) string {
		t.Helper()
		var raw bytes.Buffer
		ok(write(&raw))
		z, err := zip.NewReader(bytes.NewReader(raw.Bytes()), int64(raw.Len()))
		ok(err)
		var all strings.Builder
		for _, f := range z.File {
			r, _ := f.Open()
			io.Copy(&all, r)
		}
		return all.String()
	}
	reads := func(got any, err error) string {
		t.Helper()
		ok(err)
		raw, _ := json.Marshal(got)
		return string(raw)
	}
	for road, x := range map[string]struct{ says, of string }{
		"a flow on every change":      {y.said(every), "A4 A4 sign"},
		"a flow on another's change":  {y.said(moved), "1: A4"},
		"what changed, to a flow":     {y.said(moved), "to A4"},
		"a flow as the person":        {y.said(person), "1: A4"},
		"what an address is sent":     {heard.String(), "A4"},
		"an export":                   {in(func(w io.Writer) error { return y.Export(ctx, y.ada, w, false) }), "A4 sign"},
		"an export with what is kept": {in(func(w io.Writer) error { return y.ExportWhole(ctx, y.ada, w) }), "A4 sign"},
		"the tags":                    {reads(y.TagNames(ctx, y.ada, "")), "A4 tag"},
		"the room taken":              {reads(y.Storage(ctx, y.ada)), `"object":"berth","label":"Berths","count":1`},
		"what an export leaves out":   {reads(y.KeptFrom(ctx, y.ada)), "0"},
	} {
		if !strings.Contains(x.says, x.of) || strings.Contains(strings.ToLower(x.says), "zebra") || strings.Contains(x.says, fmt.Sprint("berth:", hidden)) {
			t.Errorf("%s: %.1500s\nwant %s, and no zebra", road, x.says, x.of)
		}
	}
	for _, try := range []int64{hidden, 77} {
		if done, err := y.TryFlow(ctx, y.ada, FlowSpec{Name: "Try", Object: "berth", Trigger: "any_change", Steps: say[1:3]}, try); err == nil || err.Error() != "There's no such berth to try it on." {
			t.Errorf("Ada tries a flow on %d: %v %v", try, done, err)
		}
	}
}
