package engine

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

type postbox struct {
	t    *testing.T
	e    *Engine
	ctx  context.Context
	ada  *Viewer
	host *mailtest.Host
	now  time.Time
}

const pasteThis = "abcdefghijklmnop"

func mailed(t *testing.T, address string, gmail bool) *postbox {
	t.Helper()
	p := &postbox{t: t, ctx: context.Background(), now: time.Now()}
	p.e = newApp(t)(harbor, func(e *Engine) { e.ByMail("mentioned") })
	p.e.Now = func() time.Time { return p.now }
	p.e.SetKey(strings.Repeat("k", 32))
	host, err := mailtest.New(t.TempDir(), address, pasteThis, gmail)
	p.must(err)
	t.Cleanup(host.Close)
	p.host = host
	p.e.Hosts = map[string]string{}
	for _, names := range [][2]string{{"imap.gmail.com", "smtp.gmail.com"}, {"imap.pine.example", "smtp.pine.example"}} {
		for at, stand := range host.Stands(names[0], names[1]) {
			p.e.Hosts[at] = stand
		}
	}
	p.ada, err = p.e.People(p.ctx, 1)
	p.must(err)
	return p
}

func (p *postbox) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p *postbox) connect(mailbox, password string) error {
	in := ByPassword{Address: p.host.User, Mailbox: mailbox, Password: password, IMAP: "imap.pine.example", SMTP: "smtp.pine.example:587"}
	if p.host.Gmail {
		in.IMAP, in.SMTP = "imap.gmail.com", "smtp.gmail.com"
	}
	_, err := p.e.ConnectByPassword(p.ctx, p.ada, in)
	return err
}

func (p *postbox) box() (*Box, *imapBox) {
	p.t.Helper()
	b, err := p.e.BoxOf(p.ctx, 1, "")
	p.must(err)
	if b == nil {
		p.t.Fatal("no mailbox is connected")
	}
	box, err := p.e.OpenBox(p.ctx, b)
	p.must(err)
	return b, box.(*imapBox)
}

func (p *postbox) one(query string, args ...any) (out string) {
	p.t.Helper()
	p.must(p.e.db.QueryRowContext(p.ctx, query, args...).Scan(&out))
	return out
}

func (p *postbox) work(after time.Duration) {
	p.t.Helper()
	p.now = p.now.Add(after)
	for more := true; more; {
		var err error
		more, err = p.e.Work(p.ctx)
		p.must(err)
	}
}

func subjects(got []Message) string {
	var out []string
	for _, m := range got {
		out = append(out, m.Subject)
	}
	return strings.Join(out, ", ")
}

func raw(id, subject, more, body string) string {
	return fmt.Sprintf("From: Carol Reed <carol@shop.example>\nTo: ada@pine.example\nSubject: %s\nMessage-ID: <%s@shop.example>\n%s\n%s\n", subject, id, more, body)
}

func TestAPasswordIsTriedOnce(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	for range refusedMost {
		if err := p.connect("personal", "wrong"); err == nil || !strings.Contains(err.Error(), "Invalid credentials") {
			t.Fatalf("a wrong password: %v", err)
		}
	}
	if err := p.connect("personal", pasteThis); err == nil || err.(*Error).Status != 429 {
		t.Fatalf("after %d refused in an hour: %v", refusedMost, err)
	}
	if tried := p.host.Tried(); len(tried) != refusedMost {
		t.Fatalf("%d passwords were typed, and tried %v", refusedMost, tried)
	}
	p.now = p.now.Add(2 * time.Hour)
	p.host.Hostile("plain")
	if err := p.connect("personal", pasteThis); err == nil || !strings.Contains(err.Error(), "secure connection") || p.one(`SELECT count(*) FROM connection`) != "0" {
		t.Fatalf("a server that offers no TLS: %v", err)
	}
	p.host.Hostile("")
	p.must(p.connect("personal", pasteThis))
	if held := p.one(`SELECT count(*) FROM connection WHERE instr(token, ?) > 0`, []byte(pasteThis)); held != "0" {
		t.Error("the password is kept in the clear")
	}

	p.host.Change("another")
	tried := len(p.host.Tried())
	_, box := p.box()
	if _, err := box.Start(p.ctx); err != ErrReconnect {
		t.Fatalf("a password changed there: %v", err)
	}
	if b, _ := p.e.BoxOf(p.ctx, 1, ""); b != nil || len(p.host.Tried()) != tried+1 {
		t.Errorf("it was tried %d more times, and the mailbox is still there: %v", len(p.host.Tried())-tried, b != nil)
	}
	if p.one(`SELECT count(*) FROM notification WHERE kind = 'mailbox' AND user_id = 1`) != "1" {
		t.Error("nobody was told")
	}

	p.must(p.connect("personal", "another"))
	p.must(p.e.AllowPasswords(p.ctx, p.ada, false))
	if p.one(`SELECT count(*) FROM connection WHERE token IS NOT NULL OR state <> 'disconnected'`) != "0" || p.connect("personal", "another") == nil {
		t.Error("switched off, a password is still held or taken")
	}
}

func TestWhereAMailServerMayBe(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	dns, over, err := mailtest.Names(map[string][]string{
		"MX fast.example": {"10 in1-smtp.messagingengine.com"}, "MX space.example": {"1 aspmx.l.google.com"}, "MX three.example": {"0 three-example.mail.protection.outlook.com"}, "MX routed.example": {"7 route1.mx.cloudflare.net"},
		"SRV _imaps._tcp.own.example": {"0 1 993 mail.own.example"}, "SRV _submission._tcp.own.example": {"0 1 587 mail.own.example"}, "SRV _imaps._tcp.odd.example": {"0 1 143 mail.odd.example"},
		"A inside.example": {"10.0.0.7"}, "A here.example": {"127.0.0.1"}, "A meta.example": {"169.254.169.254"},
	})
	p.must(err)
	t.Cleanup(over)
	p.e.DNS = dns
	for address, want := range map[string]string{"x@gmail.com": "password imap.gmail.com smtp.gmail.com", "x@icloud.com": "password imap.mail.me.com smtp.mail.me.com:587", "x@hotmail.com": "microsoft  ",
		"x@fast.example": "password imap.fastmail.com smtp.fastmail.com", "x@space.example": "google  ", "x@three.example": "microsoft  ", "x@routed.example": "forwarded  ",
		"x@own.example": "password mail.own.example mail.own.example:587", "x@odd.example": "ask  ", "x@unknown.example": "ask  "} {
		got, err := p.e.FindServers(p.ctx, p.ada, address)
		p.must(err)
		if said := got.By + " " + got.IMAP + " " + got.SMTP; said != want {
			t.Errorf("%s: %q, not %q", address, said, want)
		}
	}
	for at, why := range map[string]string{"inside.example:993": "not a public one", "here.example:465": "not a public one", "meta.example:587": "not a public one", "own.example:25": "isn't a mail server's name",
		"127.0.0.1:993": "isn't a mail server's name", "imap.pine.example.:993": "isn't a mail server's name", "nowhere.example:993": "check the name"} {
		if conn, _, err := p.e.dialMail(p.ctx, at); err == nil || conn != nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s was dialled: %v", at, err)
		}
	}
}

func TestReadingAMailboxByPassword(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	ago := func(days int) time.Time { return p.now.AddDate(0, 0, -days) }
	p.host.Arrive(raw("old", "Old", "", "Long ago"), ago(20))
	p.host.Arrive(raw("late", "Late", "", "Last week"), ago(5))
	p.must(p.connect("personal", pasteThis))
	_, box := p.box()
	at, err := box.Start(p.ctx)
	p.must(err)
	fetch := func() string {
		t.Helper()
		_, box = p.box()
		got, next, err := box.Fetch(p.ctx, at)
		p.must(err)
		at = next
		return subjects(got)
	}
	if got := fetch(); got != "" {
		t.Errorf("nothing came, and %q was read", got)
	}

	var back []string
	for page := "0 INBOX"; page != ""; {
		got, next, err := box.Window(p.ctx, ago(7), p.now, page)
		p.must(err)
		back, page = append(back, subjects(got)), next
	}
	if got := strings.Join(slices.DeleteFunc(back, func(s string) bool { return s == "" }), ", "); got != "Late" {
		t.Errorf("a week read back has %q", got)
	}

	p.host.Arrive("From: =?iso-8859-2?Q?=A3ukasz?= <l@shop.example>\nTo: ada@pine.example\nSubject: =?windows-1250?Q?P=F3=B3ki?=\nMessage-ID: <a1@shop.example>\nReply-To: v@shop.example\n"+
		"MIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: multipart/alternative; boundary=c\n\n--c\nContent-Type: text/plain; charset=iso-8859-2\nContent-Transfer-Encoding: quoted-printable\n\nZa=BF=F3=B3=E6\n"+
		"--c\nContent-Type: text/html\n\n<p>no</p>\n--c--\n--b\nContent-Type: application/pdf; name=quote.pdf\nContent-Transfer-Encoding: base64\nContent-Disposition: attachment; filename=quote.pdf\n\naGVsbG8=\n--b--\n", p.now)
	got, next, err := box.Fetch(p.ctx, at)
	if len(got) != 0 {
		t.Error("a mailbox counted once a pass was counted again")
	}
	p.must(err)
	_, box = p.box()
	got, next, err = box.Fetch(p.ctx, at)
	p.must(err)
	if at = next; len(got) != 1 || got[0].Subject != "Półki" || strings.TrimSpace(got[0].Text) != "Zażółć" || got[0].ReplyTo != "v@shop.example" || got[0].sender() != "l@shop.example" || len(got[0].Files) != 1 || got[0].Files[0].Name != "quote.pdf" {
		t.Fatalf("a message in an older set of characters: %+v", got)
	}
	file, err := got[0].Files[0].Open()
	p.must(err)
	if body, err := io.ReadAll(file); err != nil || string(body) != "hello" {
		t.Errorf("its file: %q %v", body, err)
	}
	whole, err := box.Raw(p.ctx, "<a1@shop.example>")
	p.must(err)
	if body, _ := io.ReadAll(whole); !strings.Contains(string(body), "filename=quote.pdf") {
		t.Errorf("the whole of it: %q", body)
	}

	// What was moved long after it came is not new, however it is numbered now; what a renumbered folder has is not lost.
	p.now = p.now.AddDate(0, 0, 9)
	if got := fetch(); got != "" {
		t.Errorf("nine days on, %q was read", got)
	}
	p.host.Move("INBOX", "Archive")
	if got := fetch(); got != "" {
		t.Errorf("a message moved was read again: %q", got)
	}
	p.host.Arrive(raw("new", "New", "", "Just now"), p.now)
	p.host.Renumber("INBOX")
	if got := fetch(); got != "New" {
		t.Errorf("a folder numbered anew: %q", got)
	}
	for i := range 45 {
		p.host.Arrive(raw(fmt.Sprint("many", i), fmt.Sprint("n", i), "", "One of many"), p.now)
	}
	var many []string
	for got := fetch(); got != ""; got = fetch() {
		many = append(many, strings.Split(got, ", ")...)
	}
	if len(many) != 45 || many[0] != "n0" || many[44] != "n44" {
		t.Errorf("45 messages came as %v", many)
	}
	if _, _, err := box.Fetch(p.ctx, "48213"); err != ErrGone {
		t.Errorf("a position of another road's: %v", err)
	}
}

func TestSendingThroughAMailServer(t *testing.T) {
	t.Parallel()
	for _, gmail := range []bool{false, true} {
		address := map[bool]string{false: "ada@pine.example", true: "ada.pine@gmail.com"}[gmail]
		p := mailed(t, address, gmail)
		p.must(p.connect("support", pasteThis))
		letter := func(subject, to string) {
			p.must(p.e.Post(p.ctx, p.e.db, "notice", Letter{To: to, Subject: subject, Body: "Words"}))
		}
		state := func(subject string) string {
			return p.one(`SELECT state || ' ' || tries || ' ' || error FROM outbox WHERE subject = ?`, subject)
		}
		letter("First", "bo@harbor.example")
		letter("Second", "bo@harbor.example")
		tried := len(p.host.Tried())
		p.work(2 * time.Minute)
		if got := p.host.Letters(); len(got) != 2 || got[0].From != address || got[0].Header("From") == "" || got[0].Header("References") != got[0].Header("Message-Id") {
			t.Fatalf("what went: %+v; %s", got, state("First"))
		}
		if n := len(p.host.Tried()) - tried; n > 2+map[bool]int{false: 1, true: 0}[gmail] {
			t.Errorf("two letters took %d sign-ins", n)
		}
		if !gmail && p.host.Has("Sent") != 2 {
			t.Errorf("Sent has %d letters", p.host.Has("Sent"))
		}
		_, box := p.box()
		_, err := box.Send(p.ctx, Message{ID: "<hidden@pine.example>", From: address, To: []string{"bo@harbor.example"}, Bcc: []string{"cy@harbor.example"}, Subject: "Hidden", Text: "x", Date: p.now})
		p.must(err)
		if got := p.host.Letters()[2]; !slices.Contains(got.To, "cy@harbor.example") || strings.Contains(got.Raw, "cy@harbor.example") {
			t.Errorf("a hidden copy: %+v", got)
		}

		p.host.Busy(1)
		letter("Busy", "bo@harbor.example")
		p.work(time.Minute)
		if got := state("Busy"); !strings.HasPrefix(got, "waiting 0 The mail server said") {
			t.Errorf("a server with too many sign-ins: %s", got)
		}
		p.work(time.Minute)
		if got := state("Busy"); !strings.HasPrefix(got, "waiting 0") {
			t.Errorf("it was not left its while: %s", got)
		}
		p.work(20 * time.Minute)
		if got := state("Busy"); !strings.HasPrefix(got, "sent") {
			t.Errorf("after a while: %s", got)
		}

		p.host.Drop(1)
		letter("Dropped", "bo@harbor.example")
		p.work(time.Minute)
		p.work(20 * time.Minute)
		times := 0
		for _, l := range p.host.Letters() {
			if l.Header("Subject") == "Dropped" {
				times++
			}
		}
		if got, want := state("Dropped"), map[bool]string{false: "failed 1 The mail server stopped answering as it took this", true: "sent 1"}[gmail]; times != 1 || !strings.HasPrefix(got, want) {
			t.Errorf("a server that hung up as it took a letter: it went %d times, and is %s", times, got)
		}
		letter("Nobody", "nobody@harbor.example")
		p.work(time.Minute)
		if got := state("Nobody"); !strings.HasPrefix(got, "failed 1 The mail server said") {
			t.Errorf("an address the server won't have: %s", got)
		}
	}
}

func TestAnAddressWithAServerOfItsOwn(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada.pine@gmail.com", true)
	relay, err := mailtest.New(t.TempDir(), "relay-user", "relay-key", false)
	p.must(err)
	t.Cleanup(relay.Close)
	for at, stand := range relay.Stands("imap.relay.example", "smtp.relay.example") {
		p.e.Hosts[at] = stand
	}
	p.must(p.connect("support", pasteThis))
	own := AnAddress{Address: "ada@pine.example", Name: "Ada", SMTP: "smtp.relay.example:587", User: "relay-user", Password: "relay-key"}
	cal, _ := p.e.People(p.ctx, 3)
	_, err = p.e.ConnectByPassword(p.ctx, cal, ByPassword{Address: "help@pine.example", Mailbox: "support", Password: "relay-key", IMAP: "imap.relay.example", SMTP: "smtp.relay.example"})
	if refused := p.e.WriteAs(p.ctx, cal, 1, own); len(relay.Tried()) != 0 || err == nil || err.(*Error).Status != 403 || refused == nil || refused.(*Error).Status != 404 {
		t.Errorf("someone no Admin: a shared mailbox %v, another's address %v", err, refused)
	}
	if err := p.e.WriteAs(p.ctx, p.ada, 1, AnAddress{Address: "ada.pine@gmail.com", SMTP: own.SMTP, User: own.User, Password: own.Password}); err == nil {
		t.Error("the mailbox's own address was given another server")
	}
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, own))
	if p.one(`SELECT count(*) FROM mailbox_address WHERE instr(server, ?) > 0`, []byte("relay-key")) != "0" {
		t.Error("its key is kept in the clear")
	}
	_, box := p.box()
	_, err = box.Send(p.ctx, Message{ID: "<one@pine.example>", From: own.Address, To: []string{"bo@harbor.example"}, Subject: "One", Text: "x", Date: p.now})
	p.must(err)
	if len(relay.Letters()) != 1 || len(p.host.Letters()) != 0 {
		t.Errorf("it went %d times by its own server and %d by the mailbox's", len(relay.Letters()), len(p.host.Letters()))
	}
	p.must(p.e.Disconnect(p.ctx, p.ada, 1))
	p.must(p.connect("support", pasteThis))
	if left := p.one(`SELECT group_concat(address || is_default || coalesce(length(server), '')) FROM mailbox_address`); left != "ada.pine@gmail.com0,ada@pine.example10" {
		t.Errorf("connected again it writes as %s", left)
	}
	if as, err := p.e.sendsAs(p.ctx, 1); err != nil || as[0].Address != own.Address || !strings.Contains(as[0].Error, "add it again") {
		t.Errorf("an address whose key is forgotten: %+v %v", as, err)
	}
	_, box = p.box()
	if _, err := box.Send(p.ctx, Message{ID: "<none@pine.example>", From: own.Address, To: []string{"bo@harbor.example"}, Subject: "None", Text: "x", Date: p.now}); !TurnedDown(err) || len(p.host.Letters()) != 0 {
		t.Errorf("without its key it went by another server: %v", err)
	}
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, own))
	relay.Change("another")
	for range 3 {
		_, box = p.box()
		if _, err := box.Send(p.ctx, Message{ID: "<two@pine.example>", From: own.Address, To: []string{"bo@harbor.example"}, Subject: "Two", Text: "x", Date: p.now}); !TurnedDown(err) {
			t.Errorf("a key its server refuses: %v", err)
		}
	}
	if n := len(relay.Tried()); n != 4 {
		t.Errorf("a refused key was tried again: %v", relay.Tried())
	}
	if b, _ := p.e.BoxOf(p.ctx, 1, ""); b == nil {
		t.Error("it stopped the whole mailbox")
	}
}

// A server may send what it likes: it is given up on before it costs the memory of more than one full answer.
func TestAMailServerIsHostile(t *testing.T) {
	p := mailed(t, "ada@pine.example", false)
	p.must(p.connect("personal", pasteThis))
	patient := answerIn
	defer func() { answerIn = patient }()
	answerIn = 300 * time.Millisecond
	for _, how := range []string{"literal", "words", "deep", "line", "spaces", "silent", "slow"} {
		p.host.Hostile(how)
		p.now = p.now.Add(time.Hour)
		_, box := p.box()
		began := time.Now()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := box.Start(p.ctx)
		_, sent := box.Send(p.ctx, Message{ID: "<x@pine.example>", From: "ada@pine.example", To: []string{"bo@harbor.example"}, Subject: "x", Date: p.now})
		runtime.ReadMemStats(&after)
		if err == nil || err == ErrReconnect || sent == nil {
			t.Errorf("%s: %v and %v", how, err, sent)
		}
		if took := after.TotalAlloc - before.TotalAlloc; took > 96<<20 || time.Since(began) > 10*time.Second {
			t.Errorf("%s took %d MB and %s", how, took>>20, time.Since(began))
		}
	}
	began := time.Now()
	if got := HTMLText(strings.Repeat("<script>", 1<<17)); got != "" || time.Since(began) > time.Second {
		t.Errorf("a page of open tags: %d letters in %s", len(got), time.Since(began))
	}
	if got := HTMLText("<style>a{}</style><p>Hi &amp; bye<br\n/>\u0130\u212a \xffAda</p><SCRIPT>x</SCRIPT >!"); got != "Hi & bye\n\u0130\u212a \xffAda\n!" {
		t.Errorf("a page's words: %q", got)
	}
}
