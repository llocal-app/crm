package mailtest

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"net"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
)

func (h *Host) smtp(c net.Conn) {
	w := &wire{c, bufio.NewReader(c)}
	_, secure := c.(*tls.Conn)
	in := false
	var letter Letter
	if h.how() != "plain" && h.nasty(w) {
		return
	}
	w.say("220 mail host for tests")
	for {
		line, ok := w.line()
		if !ok {
			return
		}
		verb, rest, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			w.say("250-hello")
			if !secure && h.how() != "plain" {
				w.say("250-STARTTLS")
			}
			w.say("250 AUTH LOGIN PLAIN")
		case "STARTTLS":
			w.say("220 go on")
			over := tls.Server(c, h.tls())
			c, w, secure = over, &wire{over, bufio.NewReader(over)}, true
		case "AUTH":
			user, password := "", ""
			if way, given, _ := strings.Cut(rest, " "); strings.EqualFold(way, "PLAIN") {
				if parts := strings.Split(unbase(given), "\x00"); len(parts) == 3 {
					user, password = parts[1], parts[2]
				}
			}
			if !secure {
				w.say("538 not in the clear")
				return
			}
			switch h.lets(user, password) {
			case "busy":
				w.say("454 4.7.0 Too many login attempts, please try again later.")
				return
			case "no":
				w.say("535 5.7.8 Username and Password not accepted.")
				return
			}
			in = true
			w.say("235 2.7.0 Accepted")
		case "MAIL":
			if !in {
				w.say("530 5.7.0 Authentication Required.")
				continue
			}
			letter = Letter{From: between(rest)}
			w.say("250 ok")
		case "RCPT":
			if strings.HasPrefix(between(rest), "nobody@") {
				w.say("550 5.1.1 The account you tried to reach does not exist.")
				continue
			}
			letter.To = append(letter.To, between(rest))
			w.say("250 ok")
		case "DATA":
			w.say("354 go on")
			var body strings.Builder
			for {
				line, ok := w.line()
				if !ok {
					return
				}
				if line == "." {
					break
				}
				body.WriteString(strings.TrimPrefix(line, ".") + "\r\n")
			}
			letter.Raw = body.String()
			if h.took(letter) {
				return
			}
			w.say("250 2.0.0 OK")
		case "RSET", "NOOP":
			w.say("250 ok")
		case "QUIT":
			w.say("221 bye")
			return
		default:
			w.say("502 no such command")
		}
	}
}

func unbase(s string) string {
	raw, _ := base64.StdEncoding.DecodeString(s)
	return string(raw)
}

func between(s string) string {
	_, s, _ = strings.Cut(s, "<")
	s, _, _ = strings.Cut(s, ">")
	return s
}

// took keeps a letter, and with Gmail puts it in the mailbox, in the thread of what it answers. It says whether to hang up.
func (h *Host) took(l Letter) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if from := l.sender(); h.Gmail && from != h.User && !slices.Contains(h.Aliases, from) {
		head, body, _ := strings.Cut(l.Raw, "\r\n\r\n")
		head = fromLine.ReplaceAllString("\r\n"+head, "\r\nX-Google-Original-From:$1\r\nFrom: "+h.User)
		l.From, l.Raw = h.User, strings.TrimPrefix(head, "\r\n")+"\r\n\r\n"+body
	}
	h.letters = append(h.letters, l)
	if h.Gmail {
		h.threads++
		m := &message{at: time.Now(), raw: l.Raw, thread: h.threads, labels: `"\\Sent"`}
		for _, had := range h.arrivals().messages {
			if one, err := mail.ReadMessage(strings.NewReader(had.raw)); err == nil && one.Header.Get("Message-Id") != "" && one.Header.Get("Message-Id") == l.Header("In-Reply-To") {
				m.thread = had.thread
			}
		}
		h.arrivals().add(m)
	}
	if h.drop > 0 {
		h.drop--
		return true
	}
	return false
}

var fromLine = regexp.MustCompile(`(?i)\r\nFrom:([^\r]*)`)

func (l Letter) sender() string {
	a, err := mail.ParseAddress(l.Header("From"))
	if err != nil {
		return ""
	}
	return strings.ToLower(a.Address)
}
