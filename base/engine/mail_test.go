package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAnAppsMail(t *testing.T) {
	e, ctx := newApp(t, func(e *Engine) {
		e.ByMail("mentioned")
		e.Answers(func(w *Work, a Reply) (int64, error) {
			return w.Note(Note{Records: []int64{a.Record}, Body: a.Text}, Manner{Kind: "note"}, nil)
		})
	}), context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	e.Now = func() time.Time { return now }
	tick := func() {
		t.Helper()
		now = now.Add(2 * time.Minute)
		for more := true; more; {
			var err error
			more, err = e.Work(ctx)
			must(err)
		}
	}
	ada, _ := e.People(ctx, 1)
	_, err := e.MakeObject(ctx, ada, ObjectSpec{Label: "Boat"})
	must(err)
	boat, err := e.Create(ctx, ada, "boat__c", map[string]any{"name": "Tern"})
	must(err)
	const yard = "yard@harbor.example"
	_, err = e.Practice(ctx, ada, "support", yard)
	must(err)
	mention := func(who int64, words string) {
		t.Helper()
		_, err := e.WriteNote(ctx, ada, Note{Records: []int64{boat}, Body: words, Mentions: []int64{who}})
		must(err)
		tick()
	}
	mention(2, "See her keel")
	mention(2, "And her mast")
	sent := e.StandIn.Sent(yard)
	if len(sent) != 2 || sent[0].To[0] != "bo@harbor.example" || sent[0].Subject != "You were mentioned: Tern" || !slices.Equal(sent[1].References, []string{sent[0].ID}) || sent[1].InReplyTo != sent[0].ID {
		t.Fatalf("two mentions were mailed as %+v", sent)
	}

	said := func() string {
		t.Helper()
		line, err := e.Timeline(ctx, ada, "boat__c", boat, []string{"note"}, "", 20)
		must(err)
		var out []string
		for _, n := range line.Past {
			if by := n["created_by"]; by != int64(1) {
				out = append(out, fmt.Sprint(by, " ", n["body"]))
			}
		}
		files, err := e.Files(ctx, ada, "boat__c", boat)
		must(err)
		for _, f := range files {
			out = append(out, f.Name)
		}
		return strings.Join(out, "; ")
	}
	answer := Message{ID: "<a1@mail.example>", From: "Bo <Bo@harbor.example>", InReplyTo: sent[1].ID, References: []string{sent[0].ID, sent[1].ID}, Vouched: true,
		Text: "Sound.\n\nOn Mon, 14 Dec 2026 at 10:12, Harbor <" + yard + ">\nwrote:\n> And her mast", Files: []Attachment{Carried("keel.txt", []byte("no rot"))}}
	for _, c := range []struct {
		does   string
		change func(*Message)
	}{
		{"a stranger's", func(m *Message) { m.From = "eve@outside.example" }},
		{"one whose sender is forged", func(m *Message) { m.Vouched = false }},
		{"one in another person's thread", func(m *Message) { m.From = "ada@harbor.example" }},
		{"one in no thread", func(m *Message) { m.InReplyTo, m.References = "", nil }},
		{"an automatic reply", func(m *Message) { m.Headers = map[string]string{"Auto-Submitted": "auto-replied"} }},
		{"our own, come back", func(m *Message) { *m, m.From, m.Vouched, m.Headers = sent[1], "bo@harbor.example", true, nil }},
	} {
		m := answer
		c.change(&m)
		e.StandIn.Deliver(yard, m)
		if tick(); said() != "" {
			t.Fatalf("%s was taken: %s", c.does, said())
		}
	}
	e.StandIn.Deliver(yard, answer)
	e.StandIn.Deliver(yard, answer)
	if tick(); said() != "2 Sound.; keel.txt" {
		t.Errorf("Bo's answer, sent twice, was taken as %q", said())
	}
	e.People = func(_ context.Context, id int64) (*Viewer, error) { return &Viewer{ID: id}, nil }
	answer.ID = "<a2@mail.example>"
	e.StandIn.Deliver(yard, answer)
	if tick(); said() != "2 Sound.; keel.txt" {
		t.Errorf("someone who may no longer read the boat wrote on it: %q", said())
	}
}

func TestWhoAnAnswerIsFromAndWhatItSays(t *testing.T) {
	for _, c := range []struct {
		results, from, server string
		want                  bool
	}{
		{"mx.google.com; dkim=pass header.i=@harbor.example header.s=s1 header.b=\"Zk/8\"; spf=pass (google.com: domain of bo@harbor.example designates 192.0.2.1 as permitted sender) smtp.mailfrom=bo@harbor.example; dmarc=pass (p=REJECT sp=REJECT dis=NONE) header.from=harbor.example", "bo@harbor.example", "mx.google.com", true},
		{"mx.google.com; spf=pass smtp.mailfrom=bo@harbor.example", "bo@harbor.example", "mx.google.com", true},
		{"mx.google.com; dkim=pass header.i=@evil.example; spf=pass smtp.mailfrom=eve@evil.example", "bo@harbor.example", "mx.google.com", false},
		{"mx.google.com; spf=pass smtp.mailfrom=bo@harbor.example; dmarc=fail header.from=harbor.example", "bo@harbor.example", "mx.google.com", false},
		{"mx.google.com; dmarc=pass header.from=evil.example", "bo@harbor.example", "mx.google.com", false},
		{"mx.evil.example; dmarc=pass header.from=harbor.example", "bo@harbor.example", "mx.google.com", false},
		{`mx.google.com; spf=pass (google.com: domain of "a); dmarc=pass header.from=harbor.example ("@evil.example) smtp.mailfrom="a); dmarc=pass header.from=harbor.example ("@evil.example`, "bo@harbor.example", "mx.google.com", false},
		{"spf=pass (sender IP is 192.0.2.1) smtp.mailfrom=harbor.example; dkim=none header.d=none;dmarc=bestguesspass action=none header.from=harbor.example;compauth=pass reason=109", "bo@harbor.example", "", true},
		{"spf=none smtp.mailfrom=evil.example; dkim=none header.d=none;dmarc=none action=none header.from=harbor.example;compauth=fail", "bo@harbor.example", "", false},
		{"", "", "", false},
	} {
		if got := vouched(c.results, c.from, c.server); got != c.want {
			t.Errorf("%q vouches for %s: %v", c.results, c.from, got)
		}
	}
	for _, text := range []string{
		"Sound.",
		"Sound.\r\n\r\nOn Mon, 14 Dec 2026 at 10:12, Harbor Yard and Company\r\n<yard@harbor.example> wrote:\r\n\r\n> See her keel\r\n>> Bo\r\n",
		"Sound.\n\nW dniu pon., 14 gru 2026 o 10:12 Harbor <yard@harbor.example> napisał(a):\n> See her keel",
		"On Mon, Harbor wrote:\n> See her keel\n\nSound.",
		"Sound.\n\n________________________________\nFrom: Harbor <yard@harbor.example>\nSent: Monday\nTo: Bo",
		"Sound.\n\nOd: Harbor <yard@harbor.example>\nWysłano: poniedziałek\nDo: Bo\n\nSee her keel",
		"Sound.\n-- \nBo\nHarbor",
	} {
		if got := Written(text); got != "Sound." {
			t.Errorf("%q says %q", text, got)
		}
	}
	if owner := "Ask the owner: Cal <cal@harbor.example>"; Written(owner) != owner {
		t.Errorf("%q says %q", owner, Written(owner))
	}
}

func TestAFetchIsBoundedByBytes(t *testing.T) {
	s := newStandIn()
	for i := range 20 {
		s.Deliver("support@x.example", Message{ID: fmt.Sprintf("<l%d@x.example>", i), From: "l@x.example", Text: strings.Repeat("w", 1<<20)})
	}
	got, next, err := standInBox{s, "support@x.example"}.Fetch(context.Background(), "")
	if err != nil || len(got) == 0 || len(got) > 4 || next != fmt.Sprint(len(got)) {
		t.Errorf("one fetch gave %d messages of 1 MB, next %q: %v", len(got), next, err)
	}
}
