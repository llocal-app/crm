package engine

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// imapBox is a mailbox opened with its address and a password. It only looks: folders are opened to be read,
// and nothing is marked, moved or deleted. Its connection ends with the job or the request that opened it.
type imapBox struct {
	e       *Engine
	c       *Conn
	id      int64
	address string
	on      *imap
	until   time.Time // a server that is slow at everything is given up
	list    []folder
	sent    string // where a copy of what goes out is put
	outside map[string]*submission
}

type folder struct {
	name, holds    string // all, sent, or nothing said
	validity, next uint32
}

// reached is a mailbox's position: when it was last read to the end, and each folder's validity with the next number to read.
type reached struct {
	At      int64                `json:"at"`
	Folders map[string][2]uint32 `json:"folders"`
}

// boxFor is how long a mailbox is open for one job, however many connections that takes.
var boxFor = 150 * time.Second

const (
	foldersMost = 200
	textMost    = 1 << 20
	headMost    = 64 << 10
	pieceMost   = 512 << 10
	filesMost   = 48 << 20 // what one go of messages came with, so that whoever keeps the files gets through it in time
	wholeMost   = 64 << 20 // no mail host takes a message as large
	// A message in a folder it was only moved to is as old as it was: what came before the last look, and two days for clocks and zones, is not read again.
	lookBack = 48 * time.Hour
)

func (b *imapBox) open(ctx context.Context) (*imap, error) {
	if time.Now().After(b.until) {
		return nil, &RateLimited{After: signInAgain, Why: i18n.T("mail.slow", "The mail server is too slow.").String()}
	}
	if b.on != nil && time.Until(b.on.until) > answerIn {
		return b.on, nil
	}
	if b.on != nil {
		b.on.conn.Close()
		b.on, b.list = nil, nil
	}
	if err := b.e.boxes.left(b.id, b.e.Now()); err != nil {
		return nil, err
	}
	on, err := b.e.openIMAP(ctx, b.c.tok.Login)
	if err != nil {
		return nil, b.ended(ctx, err)
	}
	on.until = sooner(on.until, b.until)
	b.on = on
	return on, nil
}

// ended is what came of a sign-in: a password refused is not tried again until there is another, and a server that is
// busy is left alone by whatever wants it next.
func (b *imapBox) ended(ctx context.Context, err error) error {
	var no *shut
	var wait *RateLimited
	if errors.As(err, &no) {
		return CmpErr(b.e.lost(ctx, b.c, no.Error()), ErrReconnect)
	} else if errors.As(err, &wait) {
		b.e.boxes.take(b.id, b.e.Now().Add(wait.After), wait.Why)
	}
	return err
}

// gmail is Gmail itself: another host's word for which thread or label a message is in is not taken.
func (b *imapBox) gmail() bool { return b.on.can["X-GM-EXT-1"] && b.c.tok.Login.verdict() != "" }

var kinds = []struct {
	flag, holds string
	names       []string
}{
	{`\all`, "all", nil},
	{`\sent`, "sent", []string{"sent", "sent items", "sent messages", "sent mail"}},
	{`\junk`, "not", []string{"junk", "spam", "junk e-mail", "junk email", "bulk", "bulk mail"}},
	{`\trash`, "not", []string{"trash", "deleted", "deleted items", "deleted messages", "bin"}},
	{`\drafts`, "not", []string{"drafts", "draft"}},
	{`\noselect`, "not", nil}, {`\nonexistent`, "not", nil}, {`\flagged`, "not", nil}, {`\important`, "not", nil},
}

func holds(flags []any, name, delimiter string) string {
	last := strings.ToLower(name[strings.LastIndex(name, cmp.Or(delimiter, "/"))+1:])
	for _, by := range []func(flag string, names []string) bool{
		func(flag string, _ []string) bool {
			return slices.ContainsFunc(flags, func(f any) bool { return strings.EqualFold(Str(f), flag) })
		},
		func(_ string, names []string) bool { return slices.Contains(names, last) },
	} {
		for _, k := range kinds {
			if by(k.flag, k.names) {
				return k.holds
			}
		}
	}
	return ""
}

// folders are the ones mail is read from: all mail where there is such a folder, else each but junk, trash and drafts.
func (b *imapBox) folders(ctx context.Context) ([]folder, error) {
	c, err := b.open(ctx)
	if err != nil {
		return nil, err
	}
	if b.list != nil {
		return b.list, nil
	}
	command := `LIST "" "*"`
	if c.can["LIST-STATUS"] {
		command += ` RETURN (SPECIAL-USE STATUS (UIDNEXT UIDVALIDITY))`
	}
	got, err := c.do("%s", command)
	if err != nil {
		return nil, err
	}
	var out []folder
	counts := map[string][]any{}
	b.sent = ""
	for _, line := range got {
		switch {
		case len(line) == 4 && Str(line[0]) == "LIST":
			flags, _ := line[1].([]any)
			name := Str(line[3])
			if kind := holds(flags, name, Str(line[2])); kind != "not" && name != "" && len(name) < 256 && !strings.ContainsAny(name, "\r\n\x00") {
				out = append(out, folder{name: name, holds: kind})
				if kind == "sent" {
					b.sent = cmp.Or(b.sent, name)
				}
			}
		case len(line) == 3 && Str(line[0]) == "STATUS":
			counts[Str(line[1])], _ = line[2].([]any)
		}
	}
	if i := slices.IndexFunc(out, func(f folder) bool { return f.holds == "all" }); i >= 0 && b.gmail() {
		out = out[i : i+1]
	}
	slices.SortStableFunc(out, func(x, y folder) int {
		return cmp.Compare(b2i(!strings.EqualFold(x.name, "INBOX")), b2i(!strings.EqualFold(y.name, "INBOX")))
	})
	b.list = []folder{}
	for _, f := range out[:min(len(out), foldersMost)] {
		said := counts[f.name]
		if said == nil {
			got, err := c.do("STATUS %s (UIDNEXT UIDVALIDITY)", inQuotes(f.name))
			if _, no := err.(*refusal); no {
				continue
			} else if err != nil {
				return nil, err
			}
			for _, line := range got {
				if len(line) == 3 && Str(line[0]) == "STATUS" {
					said, _ = line[2].([]any)
				}
			}
		}
		f.next, f.validity = uidOf(pair(said, "UIDNEXT")), uidOf(pair(said, "UIDVALIDITY"))
		if f.next > 0 {
			b.list = append(b.list, f)
		}
	}
	return b.list, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func pair(list []any, key string) any {
	for i := 0; i+1 < len(list); i += 2 {
		if strings.EqualFold(Str(list[i]), key) {
			return list[i+1]
		}
	}
	return nil
}

func uidOf(v any) uint32 {
	n, _ := strconv.ParseUint(Str(v), 10, 32)
	return uint32(n)
}

func (b *imapBox) Start(ctx context.Context) (string, error) {
	folders, err := b.folders(ctx)
	if err != nil {
		return "", err
	}
	at := reached{b.e.Now().Unix(), map[string][2]uint32{}}
	for _, f := range folders {
		at.Folders[f.name] = [2]uint32{f.validity, f.next}
	}
	return at.String(), nil
}

func (r reached) String() string {
	out, _ := json.Marshal(r)
	return string(out)
}

func (b *imapBox) Fetch(ctx context.Context, position string) ([]Message, string, error) {
	var at reached
	if json.Unmarshal([]byte(position), &at) != nil || at.Folders == nil {
		return nil, position, ErrGone
	}
	folders, err := b.folders(ctx)
	if err != nil {
		return nil, position, err
	}
	var out []Message
	next, whole := reached{b.e.Now().Unix(), map[string][2]uint32{}}, true
	for _, f := range folders {
		// A folder numbered anew, or not seen before, is looked through from the last look on.
		from := uint32(1)
		if had := at.Folders[f.name]; had[0] == f.validity {
			from = max(from, had[1])
		}
		if from < f.next && whole {
			uids, err := b.search(ctx, f.name, fmt.Sprintf("UID %d:* SINCE %s", from, searchDay(time.Unix(at.At, 0).Add(-lookBack))))
			if err != nil {
				return nil, position, err
			}
			uids = slices.DeleteFunc(uids, func(u uint32) bool { return u < from })
			some := uids[:min(len(uids), fetchMost-len(out))]
			got, read, err := b.messages(ctx, f, some)
			if err != nil {
				return nil, position, err
			}
			out = append(out, got...)
			if whole = read == len(uids); whole {
				// What came since the folder was counted is read too.
				from = max(f.next, append(uids, 0)[max(0, len(uids)-1)]+1)
			} else if read > 0 {
				from = some[read-1] + 1
			}
		}
		next.Folders[f.name] = [2]uint32{f.validity, max(from, 1)}
	}
	if !whole {
		next.At = at.At
	}
	return out, next.String(), nil
}

// searchDay is a date as a search takes it.
func searchDay(t time.Time) string { return t.UTC().Format("2-Jan-2006") }

func (b *imapBox) Window(ctx context.Context, from, to time.Time, page string) ([]Message, string, error) {
	folders, err := b.folders(ctx)
	if err != nil {
		return nil, page, err
	}
	at, name, _ := strings.Cut(page, " ")
	below, _ := strconv.ParseUint(at, 10, 32)
	i := max(0, slices.IndexFunc(folders, func(f folder) bool { return f.name == name }))
	if len(folders) == 0 {
		return nil, "", nil
	}
	uids, err := b.search(ctx, folders[i].name, "SINCE "+searchDay(from.AddDate(0, 0, -1))+" BEFORE "+searchDay(to.AddDate(0, 0, 2)))
	if err != nil {
		return nil, page, err
	}
	slices.Reverse(uids)
	uids = slices.DeleteFunc(uids, func(u uint32) bool { return below > 0 && u >= uint32(below) })
	got, read, err := b.messages(ctx, folders[i], uids[:min(len(uids), fetchMost)])
	if err != nil {
		return nil, page, err
	}
	got = slices.DeleteFunc(got, func(m Message) bool { return m.Date.Before(from) || !m.Date.Before(to) })
	switch {
	case read < len(uids):
		return got, fmt.Sprintf("%d %s", uids[read-1], folders[i].name), nil
	case i+1 < len(folders):
		return got, "0 " + folders[i+1].name, nil
	}
	return got, "", nil
}

func (b *imapBox) examine(ctx context.Context, name string) error {
	c, err := b.open(ctx)
	if err != nil || c.folder == name {
		return err
	}
	if _, err = c.do("EXAMINE %s", inQuotes(name)); err == nil {
		c.folder = name
	}
	return err
}

func (b *imapBox) search(ctx context.Context, name, what string) ([]uint32, error) {
	if err := b.examine(ctx, name); err != nil {
		return nil, err
	}
	got, err := b.on.do("UID SEARCH %s", what)
	if err != nil {
		return nil, err
	}
	var out []uint32
	for _, line := range got {
		if Str(line[0]) == "SEARCH" {
			for _, v := range line[1:] {
				if n := uidOf(v); n > 0 {
					out = append(out, n)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func set(uids []uint32) string {
	out := make([]string, len(uids))
	for i, u := range uids {
		out[i] = strconv.FormatUint(uint64(u), 10)
	}
	return strings.Join(out, ",")
}

const heads = "BODY.PEEK[HEADER.FIELDS (FROM TO CC REPLY-TO SUBJECT MESSAGE-ID IN-REPLY-TO REFERENCES AUTO-SUBMITTED PRECEDENCE X-AUTOREPLY X-AUTORESPOND X-LOOP LIST-ID LIST-UNSUBSCRIBE CONTENT-TYPE AUTHENTICATION-RESULTS X-GOOGLE-ORIGINAL-MESSAGE-ID X-GOOGLE-ORIGINAL-FROM)]"

// messages reads some of a folder's messages, in the order given, and says how many of them it read: as many as their
// words fit in one go. Of each it asks for the headers, what it is made of, and the part that is its words.
func (b *imapBox) messages(ctx context.Context, f folder, uids []uint32) ([]Message, int, error) {
	if len(uids) == 0 {
		return nil, 0, nil
	}
	if err := b.examine(ctx, f.name); err != nil {
		return nil, 0, err
	}
	more := ""
	if b.gmail() {
		more = " X-GM-THRID X-GM-LABELS"
	}
	got, err := b.on.do("UID FETCH %s (UID INTERNALDATE BODYSTRUCTURE%s %s<0.%d>)", set(uids), more, heads, headMost)
	if err != nil {
		return nil, 0, err
	}
	made := map[uint32]*arrival{}
	for _, line := range got {
		if a := arrived(line); a != nil {
			made[a.uid] = a
		}
	}
	read, size, files, bySection := 0, int64(0), int64(0), map[string][]uint32{}
	for _, u := range uids {
		if a := made[u]; a != nil {
			for _, p := range a.parts {
				files += p.size
			}
			if files > filesMost && read > 0 {
				break
			}
		}
		if a := made[u]; a != nil && a.words != nil {
			if size += min(a.words.size, textMost); size > fetchBytes && read > 0 {
				break
			}
			bySection[a.words.section] = append(bySection[a.words.section], u)
		}
		read++
	}
	for section, some := range bySection {
		got, err := b.on.do("UID FETCH %s (UID BODY.PEEK[%s]<0.%d>)", set(some), section, textMost)
		if err != nil {
			return nil, 0, err
		}
		for _, line := range got {
			if uid, body := bodyOf(line, "BODY["); made[uid] != nil && made[uid].words != nil {
				made[uid].text = made[uid].words.say(body)
			}
		}
	}
	filed := map[uint32]bool{}
	if b.gmail() {
		some, err := b.search(ctx, f.name, "UID "+set(uids)+` X-GM-RAW "category:updates OR category:promotions OR category:social OR category:forums"`)
		if _, no := err.(*refusal); err != nil && !no {
			return nil, 0, err
		}
		for _, u := range some {
			filed[u] = true
		}
	}
	var out []Message
	for _, u := range uids[:read] {
		if a := made[u]; a != nil && !a.labelled(`\Draft`) {
			m := b.message(ctx, f, a)
			m.Filed = filed[u]
			out = append(out, m)
		}
	}
	return out, read, nil
}

// arrival is one message as the server has it.
type arrival struct {
	uid          uint32
	at           time.Time
	head         mail.Header
	parts        []part
	words        *part
	text, thread string
	labels       []any
}

func (a *arrival) labelled(l string) bool {
	return slices.ContainsFunc(a.labels, func(v any) bool { return strings.EqualFold(Str(v), l) })
}

func fetched(line []any) []any {
	if len(line) < 3 || Str(line[1]) != "FETCH" {
		return nil
	}
	said, _ := line[2].([]any)
	return said
}

func bodyOf(line []any, starts string) (uid uint32, body string) {
	said := fetched(line)
	for i := 0; i+1 < len(said); i += 2 {
		if strings.HasPrefix(strings.ToUpper(Str(said[i])), starts) {
			body = Str(said[i+1])
		}
	}
	return uidOf(pair(said, "UID")), body
}

func arrived(line []any) *arrival {
	uid, head := bodyOf(line, "BODY[HEADER")
	if uid == 0 {
		return nil
	}
	said := fetched(line)
	a := &arrival{uid: uid, thread: Str(pair(said, "X-GM-THRID"))}
	a.at, _ = time.Parse("_2-Jan-2006 15:04:05 -0700", Str(pair(said, "INTERNALDATE")))
	a.labels, _ = pair(said, "X-GM-LABELS").([]any)
	if m, err := mail.ReadMessage(strings.NewReader(strings.TrimRight(Cut(head, headMost), "\r\n") + "\r\n\r\n")); err == nil {
		a.head = m.Header
	}
	a.parts = partsOf(pair(said, "BODYSTRUCTURE"), "", nil)
	for _, kind := range []string{"text/plain", "text/html"} {
		i := slices.IndexFunc(a.parts, func(p part) bool { return p.kind == kind && p.name == "" && p.size > 2 })
		if a.words == nil && i >= 0 {
			a.words = &a.parts[i]
		}
	}
	return a
}

func (b *imapBox) message(ctx context.Context, f folder, a *arrival) Message {
	get := func(name string) string { return strings.TrimSpace(a.head.Get(name)) }
	m := Message{ID: get("Message-Id"), From: get("From"), To: addresses(get("To")), Cc: addresses(get("Cc")), Subject: decodeHeader(get("Subject")), Text: a.text,
		InReplyTo: get("In-Reply-To"), References: strings.Fields(get("References")), ReplyTo: get("Reply-To"), WrittenAs: get("X-Google-Original-Message-Id"), WrittenFrom: get("X-Google-Original-From"), ContentType: get("Content-Type"),
		Date: a.at.UTC(), Key: fmt.Sprintf("%d %s", a.uid, f.name), Sent: f.holds == "sent" || a.labelled(`\Sent`), Headers: map[string]string{}}
	for _, name := range []string{"Auto-Submitted", "Precedence", "X-Autoreply", "X-Autorespond", "X-Loop", "List-Id", "List-Unsubscribe"} {
		if v := get(name); v != "" {
			m.Headers[name] = v
		}
	}
	if n, err := strconv.ParseUint(a.thread, 10, 64); err == nil {
		// As the API writes it, so mail read by either road is one thread.
		id := strconv.FormatUint(n, 16)
		m.Thread, m.URL = "gmail:"+id, "https://mail.google.com/mail/?authuser="+url.QueryEscape(b.address)+"#all/"+id
	}
	if by := b.c.tok.Login.verdict(); by != "" {
		m.Vouched = vouched(get("Authentication-Results"), m.sender(), by) || m.Sent && m.sender() == b.address
	}
	for _, p := range a.parts {
		if p.name != "" && len(m.Files) < 50 {
			m.Files = append(m.Files, Attachment{p.name, p.bytes(), func() (io.ReadCloser, error) {
				return io.NopCloser(p.decoded(&partReader{ctx: ctx, b: b, folder: f.name, uid: a.uid, section: p.section})), nil
			}})
		}
	}
	return m
}

// partReader reads a part, or with no section the whole message, a piece at a time.
type partReader struct {
	ctx     context.Context
	b       *imapBox
	folder  string
	uid     uint32
	section string
	at      int
	held    []byte
	last    bool
}

func (p *partReader) Read(into []byte) (int, error) {
	for len(p.held) == 0 {
		if p.last {
			return 0, io.EOF
		}
		if err := p.b.examine(p.ctx, p.folder); err != nil {
			return 0, err
		}
		got, err := p.b.on.do("UID FETCH %d (UID BODY.PEEK[%s]<%d.%d>)", p.uid, p.section, p.at, pieceMost)
		if err != nil {
			return 0, err
		}
		for _, line := range got {
			if uid, body := bodyOf(line, "BODY["); uid == p.uid {
				p.held = []byte(body)
			}
		}
		p.at += len(p.held)
		if p.last = len(p.held) < pieceMost; p.at > wholeMost {
			return 0, errTooMuch
		}
	}
	n := copy(into, p.held)
	p.held = p.held[n:]
	return n, nil
}

func (b *imapBox) byID(id string) string {
	id = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, id)
	if b.gmail() {
		return "X-GM-RAW " + inQuotes("rfc822msgid:"+strings.Trim(id, "<>"))
	}
	return "HEADER Message-ID " + inQuotes(id)
}

// find is where a message is, by its own id.
func (b *imapBox) find(ctx context.Context, id string) (name string, uid uint32, err error) {
	folders, err := b.folders(ctx)
	if err != nil {
		return "", 0, err
	}
	for _, f := range folders {
		uids, err := b.search(ctx, f.name, b.byID(id))
		if err != nil {
			return "", 0, err
		} else if len(uids) > 0 {
			return f.name, uids[0], nil
		}
	}
	return "", 0, nil
}

func (b *imapBox) at(ctx context.Context, key string) (name string, uid uint32, err error) {
	if _, err := b.open(ctx); err != nil {
		return "", 0, err
	}
	if n, rest, ok := strings.Cut(key, " "); ok && !strings.HasPrefix(key, "<") {
		return rest, uidOf(n), nil
	}
	if name, uid, err = b.find(ctx, key); err == nil && uid == 0 {
		err = Refusing(404, i18n.T("mailbox.gone", "The mailbox no longer has that message."))
	}
	return name, uid, err
}

func (b *imapBox) Raw(ctx context.Context, key string) (io.ReadCloser, error) {
	name, uid, err := b.at(ctx, key)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(&partReader{ctx: ctx, b: b, folder: name, uid: uid}), nil
}

// Files are what a message came with, each read when it is opened.
func (b *imapBox) Files(ctx context.Context, key string) ([]Attachment, error) {
	name, uid, err := b.at(ctx, key)
	if err != nil {
		return nil, err
	}
	got, _, err := b.messages(ctx, folder{name: name}, []uint32{uid})
	if err != nil || len(got) == 0 {
		return nil, err
	}
	return got[0].Files, nil
}

// part is one part of a message, by the number that asks for it.
type part struct {
	section, kind, charset, encoding, name string
	size                                   int64
}

func partsOf(v any, at string, out []part) []part {
	list, _ := v.([]any)
	if len(list) == 0 || len(out) >= 200 {
		return out
	}
	if _, many := list[0].([]any); many {
		for i, one := range list {
			if inner, ok := one.([]any); ok {
				out = partsOf(inner, strings.TrimPrefix(at+"."+strconv.Itoa(i+1), "."), out)
			} else {
				break
			}
		}
		return out
	}
	if len(list) < 7 {
		return out
	}
	p := part{section: cmp.Or(at, "1"), kind: strings.ToLower(Str(list[0]) + "/" + Str(list[1])), encoding: strings.ToLower(Str(list[5])), size: int64(uidOf(list[6]))}
	given, _ := list[2].([]any)
	p.charset, p.name = Str(pair(given, "charset")), param(given, "name")
	for _, one := range list[7:] {
		if how, ok := one.([]any); ok && len(how) == 2 && (strings.EqualFold(Str(how[0]), "attachment") || strings.EqualFold(Str(how[0]), "inline")) {
			said, _ := how[1].([]any)
			p.name = cmp.Or(param(said, "filename"), p.name)
			if p.name == "" && strings.EqualFold(Str(how[0]), "attachment") {
				p.name = "attachment"
			}
		}
	}
	if p.name == "" && !strings.HasPrefix(p.kind, "text/") {
		p.name = strings.ReplaceAll(p.kind, "/", ".")
	}
	return append(out, p)
}

func param(given []any, key string) string {
	if v := Str(pair(given, key+"*")); v != "" {
		if parts := strings.SplitN(v, "'", 3); len(parts) == 3 {
			v = parts[2]
		}
		if plain, err := url.PathUnescape(v); err == nil {
			return plain
		}
	}
	return decodeHeader(Str(pair(given, key)))
}

func (p part) bytes() int64 {
	if p.encoding == "base64" {
		return p.size * 3 / 4
	}
	return p.size
}

func (p part) decoded(r io.Reader) io.Reader {
	switch p.encoding {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, r)
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	}
	return r
}

// say is the part's words. Cut short where it was, its last piece may not decode, and is left out.
func (p part) say(body string) string {
	raw, _ := io.ReadAll(p.decoded(strings.NewReader(body)))
	raw, _ = io.ReadAll(io.LimitReader(readable(p.charset, bytes.NewReader(raw)), textMost))
	words := strings.ToValidUTF8(string(raw), "")
	if p.kind == "text/html" {
		return HTMLText(words)
	}
	return words
}
