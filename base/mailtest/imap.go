package mailtest

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (h *Host) imap(c net.Conn) {
	w := &wire{c, bufio.NewReader(c)}
	w.say("* OK ready")
	var on *folder
	for {
		line, ok := w.line()
		if !ok {
			return
		}
		tag, rest, _ := strings.Cut(line, " ")
		if uid, after, _ := strings.Cut(rest, " "); uid == "UID" {
			rest = "UID" + after
		}
		verb, rest, _ := strings.Cut(rest, " ")
		if verb != "LOGIN" && verb != "CAPABILITY" && h.nasty(w) {
			return
		}
		if h.Custom != nil && h.Custom(w, tag, verb, rest) {
			continue
		}
		switch verb {
		case "LOGIN":
			a := arguments(rest)
			switch h.lets(a[0], a[1]) {
			case "busy":
				w.say("%s NO [ALERT] Too many simultaneous connections. (Failure)", tag)
				return
			case "no":
				w.say("%s NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)", tag)
				return
			}
			w.say("%s OK in", tag)
		case "CAPABILITY":
			w.say("* CAPABILITY IMAP4rev1%s", map[bool]string{true: " X-GM-EXT-1 SPECIAL-USE LIST-STATUS LIST-EXTENDED"}[h.Gmail])
			w.say("%s OK done", tag)
		case "LIST":
			for _, f := range h.all() {
				w.say(`* LIST (%s) "/" "%s"`, f.flags, f.name)
				if strings.Contains(rest, "STATUS") && f.next > 0 {
					w.say(`* STATUS "%s" (UIDNEXT %d UIDVALIDITY %d)`, f.name, f.next, f.validity)
				}
			}
			w.say("%s OK done", tag)
		case "STATUS":
			f := h.one(arguments(rest)[0])
			w.say(`* STATUS "%s" (UIDNEXT %d UIDVALIDITY %d)`, f.name, f.next, f.validity)
			w.say("%s OK done", tag)
		case "EXAMINE":
			on = h.one(arguments(rest)[0])
			w.say("* %d EXISTS", len(on.messages))
			w.say("%s OK [READ-ONLY] done", tag)
		case "UIDSEARCH":
			w.say("* SEARCH%s", h.search(on, rest))
			w.say("%s OK done", tag)
		case "UIDFETCH":
			h.fetch(w, on, rest)
			w.say("%s OK done", tag)
		case "APPEND":
			n, _ := strconv.Atoi(rest[strings.LastIndex(rest, "{")+1 : len(rest)-1])
			w.say("+ go on")
			raw := make([]byte, n)
			if _, err := io.ReadFull(w.r, raw); err != nil {
				return
			}
			w.line()
			h.set(func() { h.folder(arguments(rest)[0]).add(&message{at: time.Now(), raw: string(raw)}) })
			w.say("%s OK done", tag)
		case "NOOP":
			w.say("%s OK done", tag)
		case "LOGOUT":
			w.say("* BYE bye")
			w.say("%s OK done", tag)
			return
		default:
			// Nothing that marks, moves or deletes is known here: a client that asks is told so, loudly.
			w.say("%s BAD %s is not for looking", tag, verb)
		}
	}
}

func (h *Host) all() (out []folder) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, f := range h.folders {
		out = append(out, *f)
	}
	return out
}

func (h *Host) one(name string) *folder {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := *h.folder(name)
	return &f
}

// nasty answers as a server out to do harm would.
func (h *Host) nasty(w *wire) bool {
	switch h.how() {
	case "literal":
		w.say("* LIST () NIL {2000000000}")
	case "words":
		fmt.Fprint(w, "* SEARCH")
		for range 200_000 {
			if _, err := io.WriteString(w, " () 1 ()"); err != nil {
				return true
			}
		}
	case "deep":
		io.WriteString(w, "* 1 FETCH "+strings.Repeat("(", 1<<20))
	case "line", "spaces":
		for range 1 << 14 {
			if _, err := io.WriteString(w, strings.Repeat(map[string]string{"line": "a", "spaces": " "}[h.how()], 1024)); err != nil {
				return true
			}
		}
	case "silent":
		w.line()
	case "slow":
		for {
			if _, err := io.WriteString(w, "a"); err != nil {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
	default:
		return false
	}
	return true
}

var argument = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|(\S+)`)

func arguments(s string) (out []string) {
	for _, m := range argument.FindAllStringSubmatch(s, -1) {
		out = append(out, strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(m[1])+m[2])
	}
	return append(out, "", "")
}

func (h *Host) search(f *folder, what string) (out string) {
	a := arguments(what)
	for _, m := range f.messages {
		head, _ := mail.ReadMessage(strings.NewReader(m.raw))
		ok := true
		for i := 0; i+1 < len(a) && a[i] != ""; i += 2 {
			day, _ := time.Parse("2-Jan-2006", a[i+1])
			switch a[i] {
			case "UID":
				from, _, open := strings.Cut(a[i+1], ":")
				n, _ := strconv.Atoi(from)
				ok = ok && (open && int(m.uid) >= n || slices.Contains(strings.Split(a[i+1], ","), strconv.Itoa(int(m.uid))))
			case "SINCE":
				ok = ok && !m.at.UTC().Truncate(24*time.Hour).Before(day)
			case "BEFORE":
				ok = ok && m.at.UTC().Before(day)
			case "HEADER":
				ok, i = ok && strings.Contains(head.Header.Get(a[i+1]), a[i+2]), i+1
			case "X-GM-RAW":
				if id, by := strings.CutPrefix(a[i+1], "rfc822msgid:"); by {
					ok = ok && strings.Trim(head.Header.Get("Message-Id"), "<>") == id
				} else {
					ok = ok && m.filed
				}
			}
		}
		if ok {
			out += fmt.Sprint(" ", m.uid)
		}
	}
	return out
}

var asked = regexp.MustCompile(`BODY\.PEEK\[([^\]]*)\]<(\d+)\.(\d+)>`)

func (h *Host) fetch(w *wire, f *folder, rest string) {
	which, what, _ := strings.Cut(rest, " ")
	for i, m := range f.messages {
		if !slices.Contains(strings.Split(which, ","), strconv.Itoa(int(m.uid))) {
			continue
		}
		fmt.Fprintf(w, "* %d FETCH (UID %d", i+1, m.uid)
		if strings.Contains(what, "INTERNALDATE") {
			fmt.Fprintf(w, ` INTERNALDATE "%s"`, m.at.Format("_2-Jan-2006 15:04:05 -0700"))
		}
		if strings.Contains(what, "X-GM-THRID") {
			fmt.Fprintf(w, " X-GM-THRID %d X-GM-LABELS (%s)", m.thread, m.labels)
		}
		if strings.Contains(what, "BODYSTRUCTURE") {
			fmt.Fprintf(w, " BODYSTRUCTURE %s", structure(m.raw))
		}
		if a := asked.FindStringSubmatch(what); a != nil {
			from, _ := strconv.Atoi(a[2])
			most, _ := strconv.Atoi(a[3])
			body := section(m.raw, a[1])
			body = body[min(from, len(body)):min(from+most, len(body))]
			fmt.Fprintf(w, " BODY[%s]<%d> {%d}\r\n%s", a[1], from, len(body), body)
		}
		w.say(")")
	}
}

type piece struct {
	head textproto.MIMEHeader
	body []byte
}

func split(raw string) piece {
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return piece{textproto.MIMEHeader{}, []byte(raw)}
	}
	body, _ := io.ReadAll(m.Body)
	return piece{textproto.MIMEHeader(m.Header), body}
}

func (p piece) parts() (out []piece) {
	kind, params, _ := mime.ParseMediaType(p.head.Get("Content-Type"))
	if !strings.HasPrefix(kind, "multipart/") {
		return nil
	}
	r := multipart.NewReader(bytes.NewReader(p.body), params["boundary"])
	for {
		one, err := r.NextRawPart()
		if err != nil {
			return out
		}
		body, _ := io.ReadAll(one)
		out = append(out, piece{one.Header, body})
	}
}

func structure(raw string) string { return split(raw).structure() }

func (p piece) structure() string {
	kind, params, _ := mime.ParseMediaType(p.head.Get("Content-Type"))
	if inner := p.parts(); inner != nil {
		out := "("
		for _, one := range inner {
			out += one.structure()
		}
		return out + ` "` + strings.TrimPrefix(kind, "multipart/") + `")`
	}
	if kind == "" {
		kind = "text/plain"
	}
	of, sub, _ := strings.Cut(kind, "/")
	list := func(m map[string]string) string {
		out := ""
		for k, v := range m {
			out += fmt.Sprintf(` "%s" "%s"`, k, v)
		}
		if out == "" {
			return "NIL"
		}
		return "(" + strings.TrimSpace(out) + ")"
	}
	lines, how := "", " NIL"
	if of == "text" {
		lines = fmt.Sprint(" ", bytes.Count(p.body, []byte("\n")))
	}
	if shown, given, err := mime.ParseMediaType(p.head.Get("Content-Disposition")); err == nil {
		how = fmt.Sprintf(` ("%s" %s)`, shown, list(given))
	}
	encoding := p.head.Get("Content-Transfer-Encoding")
	if encoding == "" {
		encoding = "7bit"
	}
	return fmt.Sprintf(`("%s" "%s" %s NIL NIL "%s" %d%s NIL%s NIL NIL)`, of, sub, list(params), encoding, len(p.body), lines, how)
}

func section(raw, which string) string {
	if which == "" {
		return raw
	}
	if fields, ok := strings.CutPrefix(which, "HEADER.FIELDS ("); ok {
		var out strings.Builder
		keep := false
		head, _, _ := strings.Cut(raw, "\r\n\r\n")
		for _, line := range strings.Split(head, "\r\n") {
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				name, _, _ := strings.Cut(line, ":")
				keep = slices.Contains(strings.Fields(strings.TrimSuffix(fields, ")")), strings.ToUpper(name))
			}
			if keep {
				out.WriteString(line + "\r\n")
			}
		}
		return out.String() + "\r\n"
	}
	p := split(raw)
	for _, n := range strings.Split(which, ".") {
		i, _ := strconv.Atoi(n)
		if inner := p.parts(); inner == nil {
			break
		} else if i <= len(inner) {
			p = inner[i-1]
		}
	}
	return string(p.body)
}
