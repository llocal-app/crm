package engine

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"time"
)

// What mail is on the wire: addresses and headers read, a message written as RFC 5322.

// addresses reads a header's list of addresses, keeping only the addresses.
func addresses(header string) []string {
	list, err := mail.ParseAddressList(header)
	if err != nil {
		return nil
	}
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = strings.ToLower(a.Address)
	}
	return out
}

func decodeHeader(v string) string {
	if d, err := new(mime.WordDecoder).DecodeHeader(v); err == nil {
		return d
	}
	return v
}

var (
	tags     = regexp.MustCompile(`(?is)<(script|style|head)\b.*?</(script|style|head)>|<br\s*/?>|</p>|</div>|</li>|<[^>]*>`)
	blank    = regexp.MustCompile(`\n[ \t]*\n[\s]*`)
	newlines = map[string]bool{"<br>": true, "<br/>": true, "<br />": true, "</p>": true, "</div>": true, "</li>": true}
)

// htmlText is the words of a formatted mail, as plain text.
func htmlText(body string) string {
	text := tags.ReplaceAllStringFunc(body, func(t string) string {
		if newlines[strings.ToLower(t)] {
			return "\n"
		}
		return ""
	})
	return strings.TrimSpace(blank.ReplaceAllString(html.UnescapeString(text), "\n\n"))
}

func randomID() string { return strings.ToLower(rand.Text()) }

// header makes a header's value safe to write: one line, words outside ASCII encoded.
func header(v string) string {
	return mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(v), " "))
}

// rfc5322 writes a message as it goes out: its headers, its text, and its attachments, each
// read once through Open and written as it is read.
func rfc5322(w io.Writer, m Message) error {
	h := []string{"From: " + m.From, "Subject: " + header(m.Subject), "Message-ID: " + m.ID, "Date: " + m.Date.UTC().Format(time.RFC1123Z), "MIME-Version: 1.0"}
	if len(m.To) > 0 {
		h = append(h, "To: "+strings.Join(m.To, ", "))
	}
	if len(m.Cc) > 0 {
		h = append(h, "Cc: "+strings.Join(m.Cc, ", "))
	}
	if len(m.Bcc) > 0 {
		h = append(h, "Bcc: "+strings.Join(m.Bcc, ", "))
	}
	if m.InReplyTo != "" {
		h = append(h, "In-Reply-To: "+m.InReplyTo)
	}
	if len(m.References) > 0 {
		h = append(h, "References: "+strings.Join(m.References, " "))
	}
	for k, v := range m.Headers {
		h = append(h, textproto.CanonicalMIMEHeaderKey(k)+": "+strings.Join(strings.Fields(v), " "))
	}
	text := base64.StdEncoding.EncodeToString([]byte(m.Text))
	lines := func(s string) string {
		var b strings.Builder
		for len(s) > 76 {
			b.WriteString(s[:76] + "\r\n")
			s = s[76:]
		}
		return b.String() + s
	}
	if len(m.Files) == 0 {
		_, err := fmt.Fprintf(w, "%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n", strings.Join(h, "\r\n"), lines(text))
		return err
	}
	parts := multipart.NewWriter(w)
	if _, err := fmt.Fprintf(w, "%s\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n", strings.Join(h, "\r\n"), parts.Boundary()); err != nil {
		return err
	}
	body, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}})
	if err != nil {
		return err
	}
	io.WriteString(body, lines(text))
	for _, f := range m.Files {
		part, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/octet-stream"}, "Content-Transfer-Encoding": {"base64"},
			"Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})}})
		if err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		enc := base64.NewEncoder(base64.StdEncoding, &wrapped{w: part})
		_, err = io.Copy(enc, r)
		r.Close()
		if err != nil {
			return err
		}
		if err := enc.Close(); err != nil {
			return err
		}
	}
	return parts.Close()
}

// wrapped breaks base64 into lines of 76.
type wrapped struct {
	w io.Writer
	n int
}

func (l *wrapped) Write(p []byte) (int, error) {
	done := 0
	for done < len(p) {
		if l.n == 76 {
			if _, err := l.w.Write([]byte("\r\n")); err != nil {
				return done, err
			}
			l.n = 0
		}
		n := min(76-l.n, len(p)-done)
		if _, err := l.w.Write(p[done : done+n]); err != nil {
			return done, err
		}
		done, l.n = done+n, l.n+n
	}
	return done, nil
}
