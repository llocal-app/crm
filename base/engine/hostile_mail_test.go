package engine

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

// says has the host answer one command as given, its last line aside.
func (p *postbox) says(verb string, line func(rest string) string) {
	p.host.Custom = func(w io.Writer, tag, asked, rest string) bool {
		if asked != verb {
			return false
		}
		io.WriteString(w, line(rest))
		fmt.Fprintf(w, "%s OK done\r\n", tag)
		return true
	}
}

func (p *postbox) refused() string {
	return p.one(`SELECT count(*) FROM connect_state WHERE kind = 'imap'`)
}

func TestAPasswordCountsBeforeItIsAsked(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	p.host.Custom = func(_ io.Writer, _, verb, _ string) bool {
		if verb == "LOGIN" {
			time.Sleep(60 * time.Millisecond)
		}
		return false
	}
	for range 12 {
		ctx, over := context.WithTimeout(p.ctx, 45*time.Millisecond)
		p.e.ConnectByPassword(ctx, p.ada, ByPassword{Address: p.host.User, Mailbox: "personal", Password: "guess", IMAP: "imap.pine.example", SMTP: "smtp.pine.example:587"})
		over()
	}
	time.Sleep(80 * time.Millisecond)
	if tried := len(p.host.Tried()); tried > refusedMost || p.refused() != fmt.Sprint(refusedMost) {
		t.Errorf("12 passwords whose sender hung up: %d were tried, and %s counted", tried, p.refused())
	}

	p = mailed(t, "ada@pine.example", false)
	p.host.Busy(100)
	for range 30 {
		p.connect("personal", "guess")
	}
	if tried := len(p.host.Tried()); tried != 1 || p.refused() != "1" {
		t.Errorf("a host that says there were too many: %d more, and %s counted", tried, p.refused())
	}
	p.now = p.now.Add(16 * time.Minute)
	p.host.Busy(0)
	p.must(p.connect("personal", pasteThis))
	if p.refused() != "1" {
		t.Errorf("a password taken is counted as refused: %s", p.refused())
	}
	if _, err := p.e.ConnectByPassword(p.ctx, p.ada, ByPassword{Address: "b@pine.example", Mailbox: "personal", Password: "x", IMAP: "nowhere.example", SMTP: "nowhere.example"}); err == nil || p.refused() != "1" {
		t.Errorf("one no server was asked: %v, %s counted", err, p.refused())
	}
}

func TestWhatAServerMayCost(t *testing.T) {
	p := mailed(t, "ada@pine.example", false)
	p.must(p.connect("personal", pasteThis))
	_, box := p.box()
	at, err := box.Start(p.ctx)
	p.must(err)
	p.host.Arrive(raw("a", "one", "", "x"), p.now)
	head := func(line string) func(string) string {
		return func(rest string) string {
			if !strings.Contains(rest, "HEADER") {
				return "* 1 FETCH (UID 1 BODY[1] {1}\r\nx)\r\n"
			}
			all := "From: a@b.example\r\nMessage-ID: <z@b.example>\r\n" + line + "\r\n\r\n"
			return fmt.Sprintf("* 1 FETCH (UID 1 INTERNALDATE \"01-Dec-2026 10:00:00 +0000\" BODYSTRUCTURE (\"TEXT\" \"PLAIN\" NIL NIL NIL \"7BIT\" 5 1) BODY[HEADER] {%d}\r\n%s)\r\n", len(all), all)
		}
	}
	for name, c := range map[string]struct {
		verb string
		line func(string) string
	}{
		"a bare line":        {"UIDSEARCH", func(string) string { return "* \r\n*\r\n" }},
		"8 MB of bare lines": {"UIDSEARCH", func(string) string { return strings.Repeat("*\n", 4<<20-64) }},
		"8 MB of To":         {"UIDFETCH", head("To: a@b" + strings.Repeat(",a@b", 2<<20-60))},
		"8 MB of References": {"UIDFETCH", head("References: a" + strings.Repeat(" a", 4<<20-200))},
		"a To in brackets":   {"UIDFETCH", head("To: a@[" + strings.Repeat("1", 60<<10))},
		"a To in comments":   {"UIDFETCH", head("To: a@b.example " + strings.Repeat("(", 60<<10))},
	} {
		answer := c.line("HEADER")
		p.says(c.verb, func(rest string) string {
			if strings.Contains(rest, "HEADER") || c.verb != "UIDFETCH" {
				return answer
			}
			return c.line(rest)
		})
		_, box := p.box()
		before, stop, most := heap(), make(chan bool), make(chan uint64)
		go func() {
			top := uint64(0)
			for {
				select {
				case <-stop:
					most <- top
					return
				case <-time.After(2 * time.Millisecond):
					top = max(top, heap())
				}
			}
		}()
		began := time.Now()
		_, _, err := box.Fetch(p.ctx, at)
		took := time.Since(began)
		stop <- true
		if top := <-most; top > before+64<<20 || took > time.Second {
			t.Errorf("%s: %d MB more, and %s: %v", name, (top-min(top, before))>>20, took, err)
		}
	}
	began := time.Now()
	for _, s := range []string{"a@[" + strings.Repeat("1", 64<<10), "a@b.example " + strings.Repeat("(", 64<<10)} {
		if got := addresses(s); got != nil {
			t.Errorf("an address of 64 KB was read: %d", len(got))
		}
		(Message{From: s}).sender()
	}
	if took := time.Since(began); took > 200*time.Millisecond {
		t.Errorf("addresses of 64 KB took %s", took)
	}
}

func heap() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapInuse
}

func TestASlowServerIsGivenUp(t *testing.T) {
	p := mailed(t, "ada@pine.example", false)
	p.must(p.connect("personal", pasteThis))
	patient, long, job := answerIn, boxFor, jobFor
	defer func() { answerIn, boxFor, jobFor = patient, long, job }()
	answerIn, boxFor, jobFor = 100*time.Millisecond, 500*time.Millisecond, 800*time.Millisecond
	p.host.Custom = func(w io.Writer, tag, verb, rest string) bool {
		switch verb {
		case "LIST":
			for i := range foldersMost {
				fmt.Fprintf(w, "* LIST () \"/\" f%d\r\n", i)
			}
		case "STATUS":
			fmt.Fprintf(w, "* STATUS %s (UIDNEXT 9 UIDVALIDITY 1)\r\n", strings.Trim(strings.Fields(rest)[0], `"`))
		case "EXAMINE", "UIDSEARCH":
			time.Sleep(60 * time.Millisecond)
		default:
			return false
		}
		fmt.Fprintf(w, "%s OK done\r\n", tag)
		return true
	}
	_, box := p.box()
	began := time.Now()
	if _, _, err := box.Fetch(p.ctx, `{"at":0,"folders":{}}`); err == nil || time.Since(began) > 700*time.Millisecond {
		t.Errorf("a server slow at each of %d folders had %s: %v", foldersMost, time.Since(began), err)
	}

	p.e.Handle("sleeps", func(ctx context.Context, j *Job) error { <-ctx.Done(); return ctx.Err() })
	p.must(p.e.Queue(p.ctx, p.e.db, "sleeps", "", p.e.Now().Add(-time.Hour)))
	began = time.Now()
	p.e.Work(p.ctx)
	if left := p.one(`SELECT tries || error || (lease_ends_at IS NULL) FROM job WHERE kind = 'sleeps'`); time.Since(began) > 2*jobFor || left != "1context deadline exceeded1" {
		t.Errorf("a job that never ends had %s, and is %q", time.Since(began), left)
	}
}

func TestWhoseAnAddressIs(t *testing.T) {
	t.Parallel()
	p := mailed(t, "whoever", false)
	bo, _ := p.e.People(p.ctx, 2)
	cal, _ := p.e.People(p.ctx, 3)
	connect := func(v *Viewer, address, kind string) error {
		_, err := p.e.ConnectByPassword(p.ctx, v, ByPassword{Address: address, User: "whoever", Mailbox: kind, Password: pasteThis, IMAP: "imap.pine.example", SMTP: "smtp.pine.example"})
		return err
	}
	of := func(address string) string {
		return p.one(`SELECT coalesce(user_id, 0) || kind || is_active FROM mailbox WHERE address = ?`, address)
	}
	p.must(connect(bo, "desk@pine.example", "personal"))
	p.must(connect(p.ada, "help@pine.example", "support"))
	p.must(p.e.WriteAs(p.ctx, bo, 1, AnAddress{Address: "also@pine.example", SMTP: "smtp.pine.example", User: "whoever", Password: pasteThis}))
	for id := range 2 {
		p.must(p.e.Disconnect(p.ctx, p.ada, int64(id+1)))
	}
	for _, address := range []string{"desk@pine.example", "help@pine.example"} {
		if err := connect(cal, address, "personal"); err == nil || err.(*Error).Status != 400 {
			t.Errorf("%s, once somebody else's, was given to whoever typed it: %v, %s", address, err, of(address))
		}
	}
	if of("desk@pine.example") != "2personal0" || p.one(`SELECT count(*) FROM mailbox_address WHERE server IS NOT NULL`) != "0" {
		t.Errorf("after all that desk@ is %s", of("desk@pine.example"))
	}
	p.must(connect(p.ada, "help@pine.example", "support"))
	p.must(connect(bo, "desk@pine.example", "personal"))

	// Somebody who leaves is read no longer, and what opened their mailbox goes with them.
	_, err := p.e.db.Exec(`UPDATE _user SET gone_at = ?, email = 'bo.gone@pine.example' WHERE id = 2`, p.e.Stamp())
	p.must(err)
	if left := p.one(`SELECT group_concat(account || state || (token IS NULL)) FROM connection WHERE state <> 'disconnected' OR token IS NOT NULL`); left != "help@pine.exampleconnected0" || of("desk@pine.example") != "2personal0" {
		t.Errorf("after Bo left: %s, and desk@ is %s", left, of("desk@pine.example"))
	}
	if err := connect(cal, "bo.gone@pine.example", "personal"); err == nil {
		t.Error("the address of somebody who left was given to whoever typed it")
	}
	p.must(connect(p.ada, "desk@pine.example", "support"))

	// The switch goes off while an address is on its way.
	p.e.Owns(func(context.Context, *Viewer, string) error { return p.e.AllowPasswords(p.ctx, p.ada, false) })
	if err := p.e.WriteAs(p.ctx, p.ada, 2, AnAddress{Address: "one@pine.example"}); err == nil || p.one(`SELECT count(*) FROM mailbox_address WHERE address = 'one@pine.example'`) != "0" {
		t.Errorf("an address added as the switch went off: %v", err)
	}
}

// What Gmail's servers do is believed of Gmail's alone.
func TestAHostThatIsNotGmails(t *testing.T) {
	t.Parallel()
	p := mailed(t, "ada@pine.example", false)
	gmail, err := mailtest.New(t.TempDir(), "ada@pine.example", pasteThis, true)
	p.must(err)
	t.Cleanup(gmail.Close)
	for at, stand := range gmail.Stands("imap.gmail.com", "smtp.gmail.com") {
		p.e.Hosts[at] = stand
	}
	_, err = p.e.ConnectByPassword(p.ctx, p.ada, ByPassword{Address: p.host.User, Mailbox: "support", Password: pasteThis, IMAP: "imap.pine.example", SMTP: "smtp.gmail.com"})
	p.must(err)
	p.must(p.e.Post(p.ctx, p.e.db, "notice", Letter{To: "bo@harbor.example", Subject: "Once", Body: "x"}))
	gmail.Drop(3)
	for range 5 {
		p.work(20 * time.Minute)
	}
	if n := len(gmail.Letters()); n != 1 {
		t.Errorf("a letter whose copy can't be looked for went %d times", n)
	}

	p.host.Custom = func(w io.Writer, tag, verb, rest string) bool {
		if verb == "CAPABILITY" {
			fmt.Fprintf(w, "* CAPABILITY IMAP4rev1 X-GM-EXT-1\r\n%s OK done\r\n", tag)
			return true
		}
		if verb == "UIDFETCH" && strings.Contains(rest, "X-GM") {
			t.Error("another host was asked for Gmail's threads")
		}
		return false
	}
	_, box := p.box()
	at, err := box.Start(p.ctx)
	p.must(err)
	p.host.Arrive(raw("a", "one", "", "x"), p.now)
	_, box = p.box()
	if got, _, err := box.Fetch(p.ctx, at); err != nil || len(got) != 1 || got[0].Thread != "" || got[0].Vouched {
		t.Errorf("read there: %+v %v", got, err)
	}
}
