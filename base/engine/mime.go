package engine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/encoding/htmlindex"
)

// Reading an address costs the square of its length, so a header longer than anyone writes is not read.
const addressMost = 8 << 10

var parser = &mail.AddressParser{WordDecoder: decoder}

// ParseAddress reads an address with its name, in older sets of characters too.
func ParseAddress(header string) (*mail.Address, error) {
	if len(header) > addressMost {
		return nil, errTooMuch
	}
	return parser.Parse(header)
}

func ParseAddresses(header string) ([]*mail.Address, error) {
	if len(header) > addressMost {
		return nil, errTooMuch
	}
	return parser.ParseList(header)
}

var decoder = &mime.WordDecoder{CharsetReader: func(charset string, r io.Reader) (io.Reader, error) { return readable(charset, r), nil }}

// readable is text in UTF-8, whatever set of characters it says it is in.
func readable(charset string, r io.Reader) io.Reader {
	set, err := htmlindex.Get(charset)
	if err != nil {
		return r
	}
	return set.NewDecoder().Reader(r)
}

func addresses(header string) []string {
	list, err := ParseAddresses(header)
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
	if d, err := decoder.DecodeHeader(v); err == nil {
		v = d
	}
	return strings.ToValidUTF8(v, "")
}

var blank = regexp.MustCompile(`\n[ \t]*\n[\s]*`)

// HTMLText is a page's words. It goes through the page once, however many tags it opens and never ends.
func HTMLText(body string) string {
	var out strings.Builder
	// Letter by letter of ASCII alone: any other may change its length, and the two must keep step.
	small := []byte(body)
	for i, b := range small {
		if 'A' <= b && b <= 'Z' {
			small[i] += 'a' - 'A'
		}
	}
	for at := 0; at < len(body); {
		open := strings.IndexByte(body[at:], '<')
		if open < 0 {
			out.WriteString(body[at:])
			break
		}
		out.WriteString(body[at : at+open])
		at += open
		end := strings.IndexByte(body[at:], '>')
		if end < 0 {
			break
		}
		name := string(small[at+1 : at+end])
		if stop := strings.IndexAny(name, " \t\r\n"); stop >= 0 {
			name = name[:stop]
		}
		name = strings.TrimSuffix(name, "/")
		at += end + 1
		switch name {
		case "br", "/p", "/div", "/li", "/tr", "/h1", "/h2", "/h3":
			out.WriteByte('\n')
		case "script", "style", "head":
			if shut := bytes.Index(small[at:], []byte("</"+name)); shut >= 0 {
				at += shut
			} else {
				at = len(body)
			}
		}
	}
	return strings.TrimSpace(blank.ReplaceAllString(html.UnescapeString(out.String()), "\n\n"))
}

func header(v string) string {
	return mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(v), " "))
}

func rfc5322(w io.Writer, m Message) error {
	from := m.From
	if m.Name != "" {
		from = (&mail.Address{Name: m.Name, Address: m.From}).String()
	}
	h := []string{"From: " + from, "Subject: " + header(m.Subject), "Message-ID: " + m.ID, "Date: " + m.Date.UTC().Format(time.RFC1123Z), "MIME-Version: 1.0"}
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
	said, under, err := m.said()
	if err != nil {
		return err
	}
	if len(m.Files) == 0 {
		for _, name := range slices.Sorted(maps.Keys(under)) {
			h = append(h, name+": "+under.Get(name))
		}
		_, err := fmt.Fprintf(w, "%s\r\n\r\n%s\r\n", strings.Join(h, "\r\n"), said)
		return err
	}
	parts := multipart.NewWriter(w)
	if _, err := fmt.Fprintf(w, "%s\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n", strings.Join(h, "\r\n"), parts.Boundary()); err != nil {
		return err
	}
	body, err := parts.CreatePart(under)
	if err != nil {
		return err
	}
	io.WriteString(body, said)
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

// said is what a letter says, with the headers it goes under: its words, and as a page too where it has one.
func (m Message) said() (string, textproto.MIMEHeader, error) {
	lines := func(s string) string {
		var b strings.Builder
		for s = base64.StdEncoding.EncodeToString([]byte(s)); len(s) > 76; s = s[76:] {
			b.WriteString(s[:76] + "\r\n")
		}
		return b.String() + s
	}
	if m.HTML == "" {
		return lines(m.Text), textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}}, nil
	}
	var b strings.Builder
	both := multipart.NewWriter(&b)
	for _, one := range [][2]string{{"plain", m.Text}, {"html", m.HTML}} {
		part, err := both.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/" + one[0] + "; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}})
		if err != nil {
			return "", nil, err
		}
		io.WriteString(part, lines(one[1]))
	}
	err := both.Close()
	return b.String(), textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + both.Boundary()}}, err
}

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
