package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

// The servers of a company nobody has heard of are found by the names such companies use, and one connected before is
// remembered while it only needs its password.
func TestFindingAServerNobodyNamed(t *testing.T) {
	t.Parallel()
	p := mailed(t, "sam@kitchen.example", false)
	dns, over, err := mailtest.Names(map[string][]string{"MX kitchen.example": {"10 mx1.pine.example"}, "MX other.example": {"10 mx.nowhere.example"}})
	p.must(err)
	t.Cleanup(over)
	p.e.DNS = dns
	find := func(v *Viewer, address string) string {
		t.Helper()
		got, err := p.e.FindServers(p.ctx, v, address)
		p.must(err)
		return strings.Join([]string{got.By, got.IMAP, got.SMTP, got.User}, " ")
	}
	if got := find(p.ada, "sam@kitchen.example"); got != "password imap.pine.example smtp.pine.example " {
		t.Errorf("by the host its mail goes to: %q", got)
	}
	if got := find(p.ada, "sam@other.example"); got != "ask   " {
		t.Errorf("where nothing answers: %q", got)
	}
	_, err = p.e.ConnectByPassword(p.ctx, p.ada, ByPassword{Address: "desk@other.example", User: p.host.User, Mailbox: "personal", Password: pasteThis, IMAP: "imap.pine.example", SMTP: "smtp.pine.example:587"})
	p.must(err)
	p.host.Change("another")
	_, box := p.box()
	if _, err := box.Start(p.ctx); err != ErrReconnect {
		t.Fatal(err)
	}
	bo, _ := p.e.People(p.ctx, 3)
	if got := find(p.ada, "desk@other.example"); got != "password imap.pine.example smtp.pine.example:587 sam@kitchen.example" {
		t.Errorf("connected before, and in need of its password alone: %q", got)
	}
	if got := find(bo, "desk@other.example"); got != "ask   " {
		t.Errorf("somebody else is told of its servers: %q", got)
	}
}

func TestGmailPutsAnotherAddressInPlace(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada.pine@gmail.com", true)
	p.must(p.connect("personal", pasteThis))
	const own, known = "ada@pine.example", "shop@pine.example"
	p.host.Aliases = []string{known}
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, AnAddress{Address: known}))
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, AnAddress{Address: own}))
	send := func(id, from string) error {
		_, box := p.box()
		_, err := box.Send(p.ctx, Message{ID: "<" + id + "@pine.example>", From: from, To: []string{"bo@harbor.example"}, Subject: id, Text: "x", Date: p.now})
		return err
	}
	writes := func(address string) SendsAs {
		as, err := p.e.sendsAs(p.ctx, 1)
		p.must(err)
		return as[slices.IndexFunc(as, func(s SendsAs) bool { return s.Address == address })]
	}
	p.must(send("known", known))
	p.must(send("own", own))
	if writes(known).Error != "" || !strings.Contains(writes(own).Error, "ada.pine@gmail.com") {
		t.Errorf("after a letter from each: %+v and %+v", writes(known), writes(own))
	}
	if n := p.one(`SELECT count(*) FROM notification WHERE kind = 'from_another' AND body = ? AND user_id = 1`, own); n != "1" {
		t.Errorf("it was told %s times", n)
	}
	if err := send("more", own); !TurnedDown(err) || len(p.host.Letters()) != 2 {
		t.Errorf("it goes on in silence: %v", err)
	}
	p.host.Aliases = append(p.host.Aliases, own)
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, AnAddress{Address: own}))
	p.must(send("now", own))
	if got := p.host.Letters(); writes(own).Error != "" || !strings.Contains(got[len(got)-1].Header("From"), own) {
		t.Errorf("added at Gmail and here again: %+v", writes(own))
	}

	// Where the copy wasn't there yet, reading comes upon it.
	p.e.proven.Clear()
	p.must(p.e.WriteAs(p.ctx, p.ada, 1, AnAddress{Address: "late@pine.example"}))
	p.e.proven.Store(boundAddress(1, "late@pine.example"), true)
	b, box := p.box()
	at, err := box.Start(p.ctx)
	p.must(err)
	p.must(send("late", "late@pine.example"))
	b.Position = at
	_, box = p.box()
	if _, err := p.e.ReadNew(p.ctx, &Job{}, b, box, time.Now().Add(time.Second), func(Message) error { return nil }); err != nil || writes("late@pine.example").Error == "" {
		t.Errorf("read back: %v %+v", err, writes("late@pine.example"))
	}
}

func TestALetterThatCannotGoYet(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	p.e.WritersHear("message")
	p.must(p.connect("personal", pasteThis))
	letter := func(subject, to string) {
		_, err := p.e.db.Exec(`INSERT INTO conversation (id, kind, subject, created_at) VALUES ((SELECT coalesce(max(id), 0) + 1 FROM conversation), 'email', ?1, ?2);
			INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, delivery, created_at, body) VALUES ((SELECT max(id) FROM conversation), 'email', 'out', 1, ?2, 'waiting', ?2, 'x');
			INSERT INTO outbox (purpose, mailbox_id, user_id, item_id, to_addresses, subject, body, created_at, send_at) VALUES ('message', 1, 1, (SELECT max(id) FROM item), json_array(?3), ?1, 'x', ?2, ?2)`, subject, p.e.Stamp(), to)
		p.must(err)
	}
	state := func() string {
		return p.one(`SELECT group_concat(subject || ' ' || state, ', ') FROM (SELECT * FROM outbox ORDER BY id)`)
	}
	letter("Nobody", "nobody@harbor.example")
	p.work(2 * time.Minute)
	if n := p.one(`SELECT count(*) FROM notification WHERE kind = 'unsent' AND user_id = 1 AND body = 'Nobody'`); state() != "Nobody failed" || n != "1" {
		t.Errorf("a letter refused is %s, and its writer was told %s times", state(), n)
	}
	p.host.Change("another")
	letter("Later", "bo@harbor.example")
	p.work(2 * time.Minute)
	if state() != "Nobody failed, Later waiting" {
		t.Errorf("a mailbox that needs its password: %s", state())
	}
	p.must(p.connect("personal", "another"))
	p.work(2 * time.Minute)
	if state() != "Nobody failed, Later sent" {
		t.Errorf("once it is connected again: %s", state())
	}
}

func TestWhoIsHeldToARefusal(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	relay, err := mailtest.New(t.TempDir(), "relay", "relay-key", false)
	p.must(err)
	t.Cleanup(relay.Close)
	for at, stand := range relay.Stands("imap.relay.example", "smtp.relay.example") {
		p.e.Hosts[at] = stand
	}
	bo, _ := p.e.People(p.ctx, 2)
	try := func(v *Viewer, user, password, imap, smtp string) error {
		_, err := p.e.ConnectByPassword(p.ctx, v, ByPassword{Address: fmt.Sprint("a", v.ID, "@pine.example"), User: user, Mailbox: "personal", Password: password, IMAP: imap, SMTP: smtp})
		return err
	}
	for range refusedMost + 1 {
		err = try(p.ada, "x", "guess", "imap.pine.example", "smtp.pine.example")
	}
	if err.(*Error).Status != 429 || len(p.host.Tried()) != refusedMost {
		t.Errorf("one person at one server: %v, %d tried", err, len(p.host.Tried()))
	}
	p.must(try(bo, p.host.User, pasteThis, "imap.pine.example", "smtp.pine.example"))
	p.must(p.e.Disconnect(p.ctx, bo, 1))

	// A server of one's own that takes anything is no way to try passwords at another's.
	tried := len(p.host.Tried())
	for range refusedMost + 2 {
		try(p.ada, "relay", "relay-key", "imap.relay.example", "smtp.pine.example")
	}
	if n := len(p.host.Tried()) - tried; n != refusedMost {
		t.Errorf("behind a server that takes anything, %d were tried", n)
	}
	if err := try(p.ada, "x", "x", "nowhere.example", "nowhere.example"); err == nil || !strings.Contains(err.Error(), "check the name") {
		t.Errorf("a name nothing answers to: %v", err)
	}
}

func TestWhichAddressIsFirstAndWhatTheSwitchEnds(t *testing.T) {
	t.Parallel()
	p := mailed(t, "bo.moss@gmail.com", true)
	bo, _ := p.e.People(p.ctx, 2)
	_, err := p.e.ConnectByPassword(p.ctx, bo, ByPassword{Address: p.host.User, Mailbox: "personal", Password: "his own", IMAP: "imap.gmail.com", SMTP: "smtp.gmail.com"})
	if err == nil || !strings.Contains(err.Error(), "app password") {
		t.Errorf("a password of one's own at Gmail: %v", err)
	}
	_, err = p.e.ConnectByPassword(p.ctx, bo, ByPassword{Address: p.host.User, Mailbox: "personal", Password: pasteThis, IMAP: "imap.gmail.com", SMTP: "smtp.gmail.com"})
	p.must(err)
	p.must(p.e.WriteAs(p.ctx, bo, 1, AnAddress{Address: "bo@moss.example"}))
	first := func() string { return p.one(`SELECT address FROM mailbox_address WHERE is_default = 1`) }
	p.must(p.e.WriteFirst(p.ctx, bo, 1, p.host.User))
	if first() != p.host.User || p.e.WriteFirst(p.ctx, p.ada, 1, "bo@moss.example") == nil || p.e.WriteFirst(p.ctx, bo, 1, "no@moss.example") == nil {
		t.Errorf("the first is %s", first())
	}
	p.must(p.e.WriteFirst(p.ctx, bo, 1, "bo@moss.example"))
	p.must(p.e.AllowPasswords(p.ctx, p.ada, false))
	if told := p.one(`SELECT (SELECT count(*) FROM notification WHERE kind = 'passwords_off' AND user_id = 2 AND body = account) || error FROM connection`); told != "1An Admin switched mailboxes by password off." {
		t.Errorf("Bo is told %q", told)
	}
	p.must(p.e.AllowPasswords(p.ctx, p.ada, true))
	_, err = p.e.ConnectByPassword(p.ctx, bo, ByPassword{Address: p.host.User, Mailbox: "personal", Password: pasteThis, IMAP: "imap.gmail.com", SMTP: "smtp.gmail.com"})
	p.must(err)
	if first() != "bo@moss.example" {
		t.Errorf("connected again, letters go from %s", first())
	}
}
