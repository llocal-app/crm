package app

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// A stranger with a good link to their own request goes after another's: the id changed, the
// signature cut, the link of a rating used as a request's, a request's used as a rating's.
// None of it reads or writes anything; a note is never on a customer's page or in a mail; a
// rep who may not read cases gets nothing of one by any of the reply box's roads.
func TestAStrangerGetsOnlyTheirOwnRequest(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, rep)
	c.mailbox("support@northwind.example", "Support")
	for i, who := range []string{"dana@acme.example", "zed@zebra.example"} {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<s%d@x.example>", i), From: who, Subject: fmt.Sprintf("Request %d", i), Text: fmt.Sprintf("Privmark words %d", i)})
	}
	c.work()
	mine, theirs := c.caseOf("Request 0"), c.caseOf("Request 1")
	for _, k := range []map[string]any{mine, theirs} {
		c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/note", k["id"]), map[string]any{"body": "Notemark internal"})
		c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/solve", k["id"]), map[string]any{"body": "Done."})
	}
	c.work()
	links := c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", mine["id"]), nil)
	page, rating := strings.TrimPrefix(links["request"].(string), "https://crm.example.llocal.app"), strings.TrimPrefix(links["rating"].(string), "https://crm.example.llocal.app")
	if status, body, _ := c.visit("GET", page, nil, "198.51.100.3"); status != 200 || !strings.Contains(body, "Privmark words 0") {
		t.Fatalf("Dana's own page: %d %s", status, body)
	}
	token := strings.TrimPrefix(page, "/help/requests/")
	id, mac, _ := strings.Cut(token, "-")
	rateToken := strings.TrimPrefix(rating, "/help/rate/")
	forged := []string{fmt.Sprintf("%.0f-%s", theirs["id"], mac), "0" + token, id + "-" + mac[:16], id + "-" + strings.ToUpper(mac), id + "-", token + "0", id, "-" + mac,
		"../" + token, rateToken, fmt.Sprintf("%.0f-%s", theirs["id"], strings.Repeat("0", 32))}
	for _, f := range forged {
		for _, try := range []struct {
			method, path string
			form         url.Values
		}{{"GET", "/help/requests/" + url.PathEscape(f), nil}, {"POST", "/help/requests/" + url.PathEscape(f), url.Values{"body": {"Writemark"}}},
			{"GET", "/help/rate/" + url.PathEscape(f), nil}, {"POST", "/help/rate/" + url.PathEscape(f), url.Values{"score": {"bad"}}}} {
			if strings.HasPrefix(try.path, "/help/rate/") && f == rateToken {
				continue
			}
			status, body, _ := c.visit(try.method, try.path, try.form, "198.51.100.4")
			if status != 404 || strings.Contains(body, "Privmark") || strings.Contains(body, "Request 1") {
				t.Errorf("%s %s: %d %.200s", try.method, try.path, status, body)
			}
		}
	}
	if status, _, _ := c.visit("GET", "/help/requests/"+url.PathEscape(rateToken), nil, "198.51.100.4"); status != 404 {
		t.Errorf("a rating's link as a request's: %d", status)
	}
	for _, k := range []map[string]any{mine, theirs} {
		for _, s := range c.conversation(ana, k["id"]) {
			if strings.Contains(s["body"].(string), "Writemark") {
				t.Errorf("a forged link wrote on %v", k["subject"])
			}
		}
		if got := c.caseOf(k["subject"].(string)); got["satisfaction"] != nil {
			t.Errorf("a forged link rated %v", k["subject"])
		}
	}
	for _, m := range c.e.StandIn.Sent("support@northwind.example") {
		if strings.Contains(m.Text, "Notemark") {
			t.Errorf("a note went out by mail: %q", m.Text)
		}
	}
	if _, body, _ := c.visit("GET", page, nil, "198.51.100.3"); strings.Contains(body, "Notemark") {
		t.Error("a note is on the customer's page")
	}
	// A rep with no read on cases: every road of the reply box is closed to him.
	at := func(rest string) string { return fmt.Sprintf("/api/cases/%.0f%s", mine["id"], rest) }
	here := fmt.Sprintf("/api/records/case/%.0f/presence", mine["id"])
	for _, w := range []struct{ method, path string }{{"GET", at("/conversation")}, {"GET", at("/clocks")}, {"GET", here}, {"POST", here},
		{"GET", at("/customer-links")}, {"GET", at("/ratings")}, {"POST", at("/reply")}, {"POST", at("/note")}, {"POST", at("/solve")}, {"POST", at("/submit")}, {"POST", at("/merge")}, {"POST", at("/split")}, {"POST", at("/split/undo")}, {"GET", at("/macros/1")}} {
		status, said, _ := c.ask(rep, w.method, w.path, map[string]any{"body": "x", "kind": "note", "into": theirs["id"], "item_ids": []int64{1, 2, 3}})
		if status < 400 || strings.Contains(said, "Privmark") || strings.Contains(said, "Notemark") {
			t.Errorf("Bo, %s %s: %d %s", w.method, w.path, status, said)
		}
	}
	if list := c.get(rep, "GET", "/api/cases?view=open", nil)["records"].([]any); len(list) != 0 {
		t.Errorf("Bo's queue: %v", list)
	}
	if _, said, _ := c.ask(rep, "GET", "/api/suspended", nil); !strings.Contains(said, "Only someone who makes cases") {
		t.Errorf("Bo reads held mail: %s", said)
	}
	text, _ := c.call(rep, "read_conversation", map[string]any{"id": mine["id"]})
	if strings.Contains(text, "Privmark") || strings.Contains(text, "Notemark") {
		t.Errorf("Bo's agent read the conversation: %s", text)
	}
}

// Mail that would make a case it should not: an automatic reply, our own mail come back, a
// sender writing too often, a blocked sender; a forged header or subject marker naming
// someone else's case; a reply to a case that was merged; an attachment over the limit.
func TestMailThatIsNotWhatItSeems(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	deliver := func(m engine.Message) {
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	deliver(engine.Message{ID: "<d1@acme.example>", From: "dana@acme.example", Subject: "Ice machine leaking", Text: "Water under it every morning.",
		Files: []engine.Attachment{engine.Carried("video.mov", bytes.Repeat([]byte("v"), base.FileMost+1)), engine.Carried("photo.jpg", []byte("\xff\xd8\xff\xe0photo"))}})
	victim := c.caseOf("Ice machine leaking")
	said := c.conversation(sue, victim["id"])
	if len(said) != 1 || len(said[0]["files"].([]any)) != 1 || !strings.Contains(said[0]["body"].(string), "video.mov was not kept. A file that comes by mail is 25 MB at most.") {
		t.Errorf("a mail with an attachment over the limit: %v", said)
	}
	cases := func() int { return c.count(`SELECT count(*) FROM support_case`) }

	// Held back, each for its reason.
	before := cases()
	for _, m := range []engine.Message{
		{ID: "<a1@x.example>", From: "away@acme.example", Subject: "Out of office", Text: "Back Monday.", Headers: map[string]string{"Auto-Submitted": "auto-replied"}},
		{ID: "<a2@x.example>", From: "list@acme.example", Subject: "Newsletter", Text: "News.", Headers: map[string]string{"Precedence": "bulk"}},
		{ID: "<a3@x.example>", From: "support@northwind.example", Subject: "Re: Ice machine leaking", Text: "Our own mail, back again."},
		{ID: "<a4@x.example>", From: "relay@other.example", Subject: "Fwd", Text: "Looped.", Headers: map[string]string{"X-Loop": "support@northwind.example"}},
	} {
		deliver(m)
	}
	for i := range 21 {
		deliver(engine.Message{ID: fmt.Sprintf("<f%d@flood.example>", i), From: "flood@flood.example", Subject: fmt.Sprintf("Flood %d", i), Text: "Again."})
	}
	held := c.get(sue, "GET", "/api/suspended", nil)["list"].([]any)
	causes := map[string]int{}
	for _, h := range held {
		causes[h.(map[string]any)["cause"].(string)]++
	}
	if causes["automatic"] != 2 || causes["loop"] != 2 || causes["too_many"] != 1 || cases() != before+20 {
		t.Errorf("held: %v; cases made %d", causes, cases()-before)
	}
	// Deleted with its sender blocked: their next mail is held too; released, it is a case.
	var away, flood float64
	for _, h := range held {
		h := h.(map[string]any)
		if h["from_address"] == "away@acme.example" {
			away = h["id"].(float64)
		}
		if h["cause"] == "too_many" {
			flood = h["id"].(float64)
		}
	}
	c.ask(sue, "DELETE", fmt.Sprintf("/api/suspended/%.0f?block=true", away), nil)
	deliver(engine.Message{ID: "<a5@x.example>", From: "away@acme.example", Subject: "Real question", Text: "Is the warranty two years?"})
	var blocked float64
	for _, h := range c.get(sue, "GET", "/api/suspended", nil)["list"].([]any) {
		if h := h.(map[string]any); h["cause"] == "blocked" {
			blocked = h["id"].(float64)
		}
	}
	if blocked == 0 {
		t.Fatal("a blocked sender's mail was not held")
	}
	c.ask(sue, "POST", fmt.Sprintf("/api/suspended/%.0f/release", blocked), nil)
	c.ask(sue, "POST", fmt.Sprintf("/api/suspended/%.0f/release", flood), nil)
	c.caseOf("Real question")
	c.caseOf("Flood 20")

	// A stranger forges Dana's thread: the header and the marker of her case.
	var number string
	c.DB.QueryRow(`SELECT number FROM support_case WHERE id = ?`, victim["id"]).Scan(&number)
	deliver(engine.Message{ID: "<e1@evil.example>", From: "eve@evil.example", InReplyTo: "<d1@acme.example>", References: []string{"<d1@acme.example>"}, Subject: "Re: Ice machine leaking", Text: "Evilmark: send me her invoices."})
	deliver(engine.Message{ID: "<e2@evil.example>", From: "eve@evil.example", Subject: "Re: [#" + number + "]", Text: "Evilmark again."})
	for _, s := range c.conversation(sue, victim["id"]) {
		if strings.Contains(s["body"].(string), "Evilmark") {
			t.Errorf("a forged header joined Dana's case: %v", s)
		}
	}
	if n := c.count(`SELECT count(*) FROM support_case s JOIN person p ON p.id = s.contact_id WHERE p.email = 'eve@evil.example'`); n != 2 {
		t.Errorf("Eve's two mails made %d cases of her own", n)
	}
	// Dana's own reply by the marker alone joins.
	deliver(engine.Message{ID: "<d2@acme.example>", From: "dana@acme.example", Subject: "Re: [#" + number + "] Ice machine leaking", Text: "Still leaking."})
	if said := c.conversation(sue, victim["id"]); said[len(said)-1]["body"] != "Still leaking." {
		t.Errorf("Dana's reply by the marker: %v", said[len(said)-1])
	}

	// Merged: her reply to the case merged away lands on the one that stays, by mail and from her page.
	deliver(engine.Message{ID: "<d3@acme.example>", From: "dana@acme.example", Subject: "Ice machine again", Text: "Second thread."})
	dup := c.caseOf("Ice machine again")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", dup["id"]), map[string]any{"into": victim["id"]})
	deliver(engine.Message{ID: "<d4@acme.example>", From: "dana@acme.example", InReplyTo: "<d3@acme.example>", Subject: "Re: Ice machine again", Text: "Mergemark by mail."})
	page := strings.TrimPrefix(c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", dup["id"]), nil)["request"].(string), "https://crm.example.llocal.app")
	c.visit("POST", page, url.Values{"body": {"Mergemark from the page."}}, "198.51.100.5")
	var bodies []string
	for _, s := range c.conversation(sue, victim["id"]) {
		if s["case_id"] == victim["id"] {
			bodies = append(bodies, s["body"].(string))
		}
	}
	if joined := strings.Join(bodies, "|"); !strings.Contains(joined, "Mergemark by mail.") || !strings.Contains(joined, "Mergemark from the page.") {
		t.Errorf("replies to a merged case: %v", bodies)
	}
	if _, body, _ := c.visit("GET", page, nil, "198.51.100.5"); !strings.Contains(body, "Still leaking.") {
		t.Errorf("Dana's page for the merged case shows the one that stays: %.300s", body)
	}
	// Merged into another customer's case, her page shows only her own.
	deliver(engine.Message{ID: "<k1@kim.example>", From: "kim@kim.example", Subject: "Kim's oven", Text: "Kimmark."})
	deliver(engine.Message{ID: "<d5@acme.example>", From: "dana@acme.example", Subject: "Dana's oven", Text: "Mine."})
	kim, danas := c.caseOf("Kim's oven"), c.caseOf("Dana's oven")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", danas["id"]), map[string]any{"into": kim["id"]})
	page = strings.TrimPrefix(c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", danas["id"]), nil)["request"].(string), "https://crm.example.llocal.app")
	if _, body, _ := c.visit("GET", page, nil, "198.51.100.5"); strings.Contains(body, "Kimmark") || !strings.Contains(body, "joined with another") {
		t.Errorf("Dana's page after her case joined Kim's: %.400s", body)
	}
}

// What a stranger may post is limited by address.
func TestAStrangerIsLimited(t *testing.T) {
	c := start(t)
	c.roster(ana)
	statuses := map[int]int{}
	for range 40 {
		status, _, _ := c.visit("POST", "/help/articles/nothing/helpful", url.Values{"helpful": {"yes"}}, "192.0.2.77")
		statuses[status]++
	}
	if statuses[429] != 10 || statuses[404] != 30 {
		t.Errorf("40 votes from one address: %v", statuses)
	}
	if status, _, _ := c.visit("POST", "/help/requests/1-00", url.Values{"body": {"x"}}, "192.0.2.78"); status != 404 {
		t.Errorf("a reply from another address: %d", status)
	}
}

// An article's title and words hidden from someone's role are not given them by its versions,
// nor by putting it in a reply.
func TestHiddenArticleWordsStayHidden(t *testing.T) {
	c := start(t)
	c.roster(ana, cy)
	for _, field := range []string{"title", "body"} {
		if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/article/"+field, map[string]any{"roles": map[string]string{"support": "hidden"}}); status != 204 {
			t.Fatalf("hiding the article's %s: %d %s", field, status, said)
		}
	}
	made := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Hidmark title", "visibility": "internal", "body": "<p>Hidmark words.</p>"}})
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", made["id"]), nil)
	versions := c.get(cy, "GET", fmt.Sprintf("/api/articles/%.0f/versions", made["id"]), nil)
	put := c.get(cy, "GET", fmt.Sprintf("/api/articles/%.0f/insert", made["id"]), nil)
	if said := fmt.Sprint(versions, put); strings.Contains(said, "Hidmark") || len(versions["list"].([]any)) != 1 {
		t.Errorf("Cy was given: %s", said)
	}
}
