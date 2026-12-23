// Package mailtest is a mail host in this process, IMAP and SMTP over TLS, for tests and for trying things on a laptop.
// It answers as a real one does, and on asking as a real one never should.
package mailtest

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Host struct {
	User, Password string
	Custom         func(w io.Writer, tag, verb, rest string) bool // answers in the host's place, where it says so
	Gmail          bool                                           // one folder of all mail, threads and labels, and what is sent put there

	Aliases []string // what Gmail lets it send as: any other From becomes its own

	mu      sync.Mutex
	folders []*folder
	tried   []string
	letters []Letter
	threads uint64

	busy, drop int
	hostile    string
	cert       tls.Certificate
	ca         string
	at         map[string]string
	open       []net.Listener
}

type folder struct {
	name, flags string
	validity    uint32
	next        uint32
	messages    []*message
}

type message struct {
	uid    uint32
	at     time.Time
	raw    string
	thread uint64
	labels string
	filed  bool
}

// Letter is one the host took: whom its envelope said, and all of it.
type Letter struct {
	From string
	To   []string
	Raw  string
}

func (l Letter) Header(name string) string {
	m, err := mail.ReadMessage(strings.NewReader(l.Raw))
	if err != nil {
		return ""
	}
	return m.Header.Get(name)
}

// Text is its words, as a reader sees them.
func (l Letter) Text() string {
	p := split(l.Raw)
	for parts := p.parts(); len(parts) > 0; parts = p.parts() {
		p = parts[0]
	}
	switch p.head.Get("Content-Transfer-Encoding") {
	case "base64":
		return unbase(strings.ReplaceAll(string(p.body), "\r\n", ""))
	case "quoted-printable":
		words, _ := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(p.body)))
		return string(words)
	}
	return string(p.body)
}

// New starts a host on this machine, its certificate's authority in a file in dir. Ports are IMAP's, SMTP's and the one that turns to TLS; 0 takes any.
func New(dir, user, password string, gmail bool, ports ...int) (*Host, error) {
	h := &Host{User: user, Password: password, Gmail: gmail, threads: 0x17a0000000000000}
	h.folders = []*folder{{name: "INBOX", flags: `\HasNoChildren`, validity: 7, next: 1}, {name: "Sent", flags: `\HasNoChildren \Sent`, validity: 7, next: 1}, {name: "Junk", flags: `\Junk`, validity: 7, next: 1}, {name: "Archive", flags: `\HasNoChildren`, validity: 7, next: 1}}
	if gmail {
		h.folders = []*folder{{name: "INBOX", flags: `\HasNoChildren`, validity: 1, next: 1}, {name: "[Gmail]", flags: `\Noselect`}, {name: "[Gmail]/All Mail", flags: `\All \HasNoChildren`, validity: 1, next: 1}}
	}
	if err := h.certify(dir); err != nil {
		return nil, err
	}
	h.at = map[string]string{}
	for i, serve := range []func(net.Conn){h.imap, h.smtp, h.smtp} {
		port := 0
		if i < len(ports) {
			port = ports[i]
		}
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return nil, err
		}
		h.open = append(h.open, l)
		h.at[[]string{"993", "465", "587"}[i]] = l.Addr().String()
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				if i < 2 {
					c = tls.Server(c, h.tls())
				}
				go func() {
					defer c.Close()
					c.SetDeadline(time.Now().Add(2 * time.Minute))
					serve(c)
				}()
			}
		}()
	}
	return h, nil
}

func (h *Host) Close() {
	for _, l := range h.open {
		l.Close()
	}
}

// Stands is this host in place of others, as an engine's Hosts takes it: names[0] for IMAP, names[1] for SMTP.
func (h *Host) Stands(imap, smtp string) map[string]string {
	to := func(port string) string { return "tls://" + h.at[port] + "?ca=" + url.QueryEscape(h.ca) }
	return map[string]string{imap + ":993": to("993"), smtp + ":465": to("465"), smtp + ":587": to("587")}
}

func (h *Host) tls() *tls.Config { return &tls.Config{Certificates: []tls.Certificate{h.cert}} }

func (h *Host) certify(dir string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	one := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "a mail host for tests"}, NotBefore: time.Now().AddDate(-5, 0, 0), NotAfter: time.Now().AddDate(5, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, DNSNames: []string{"imap.gmail.com", "smtp.gmail.com", "imap.pine.example", "smtp.pine.example", "smtp.relay.example", "imap.relay.example"}}
	der, err := x509.CreateCertificate(rand.Reader, one, one, &key.PublicKey, key)
	if err != nil {
		return err
	}
	h.cert, h.ca = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, filepath.Join(dir, "mailhost-ca.pem")
	return os.WriteFile(h.ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
}

func (h *Host) folder(name string) *folder {
	i := slices.IndexFunc(h.folders, func(f *folder) bool { return f.name == name })
	if i < 0 {
		return nil
	}
	return h.folders[i]
}

func (h *Host) arrivals() *folder {
	if h.Gmail {
		return h.folder("[Gmail]/All Mail")
	}
	return h.folder("INBOX")
}

func (f *folder) add(m *message) {
	m.uid = f.next
	f.next++
	f.messages = append(f.messages, m)
}

// Arrive puts a message in the mailbox as it came, with line ends of either kind.
func (h *Host) Arrive(raw string, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.threads++
	h.arrivals().add(&message{at: at, raw: crlf(raw), thread: h.threads, labels: `"\\Inbox"`})
}

func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// Move takes the newest message of one folder to another, where it has another number.
func (h *Host) Move(from, to string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.folder(from)
	m := *f.messages[len(f.messages)-1]
	f.messages = f.messages[:len(f.messages)-1]
	h.folder(to).add(&m)
}

// Renumber gives a folder's messages new numbers, as a server that lost them does.
func (h *Host) Renumber(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.folder(name)
	f.validity++
	f.next = 1
	was := f.messages
	f.messages = nil
	for _, m := range was {
		f.add(m)
	}
}

// Busy turns away the next sign-ins for being too many; Drop hangs up as it has taken the next letters, saying nothing.
func (h *Host) Busy(n int) { h.set(func() { h.busy = n }) }
func (h *Host) Drop(n int) { h.set(func() { h.drop = n }) }

// Hostile has it answer as no server should: literal, words, deep, line, spaces, silent, slow or plain. "" is itself again.
func (h *Host) Hostile(how string) { h.set(func() { h.hostile = how }) }

// Change is a new password.
func (h *Host) Change(password string) { h.set(func() { h.Password = password }) }

func (h *Host) set(do func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	do()
}

// Tried are the passwords tried, in order; Letters what was sent through it.
func (h *Host) Tried() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.tried)
}

func (h *Host) Letters() []Letter {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.letters)
}

// Has is how many messages a folder has.
func (h *Host) Has(name string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.folder(name).messages)
}

func (h *Host) lets(user, password string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tried = append(h.tried, password)
	switch {
	case h.busy > 0:
		h.busy--
		return "busy"
	case user != h.User || password != h.Password:
		return "no"
	}
	return ""
}

func (h *Host) how() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hostile
}

type wire struct {
	net.Conn
	r *bufio.Reader
}

func (w *wire) line() (string, bool) {
	s, err := w.r.ReadString('\n')
	return strings.TrimRight(s, "\r\n"), err == nil
}

func (w *wire) say(format string, args ...any) { fmt.Fprintf(w, format+"\r\n", args...) }
