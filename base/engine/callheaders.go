package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/textproto"
	"slices"
	"strings"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
)

// CallHeader is one an address is sent with every call. Its value is sealed with the address it was given for, so it goes
// nowhere else, and is never told again.
type CallHeader struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

const headersMost = 20

// ownHeaders are the connection's, which nobody gives.
var ownHeaders = []string{"Host", "Content-Length", "Transfer-Encoding", "Connection", "Keep-Alive", "Upgrade", "Te", "Trailer", "Expect"}

func (e *Engine) signedAs(what string) string { return "X-" + strings.ToUpper(e.App) + "-" + what }

func (e *Engine) headerWrong(h CallHeader) error {
	name := textproto.CanonicalMIMEHeaderKey(h.Name)
	switch {
	case !headerName.MatchString(h.Name):
		return Refusing(400, i18n.T("call.header_name", "A header’s name is letters, figures and dashes, like Authorization."))
	case slices.Contains(ownHeaders, name) || strings.HasPrefix(name, "Proxy-") || strings.HasPrefix(name, textproto.CanonicalMIMEHeaderKey(e.signedAs(""))):
		return Refusing(400, i18n.T("call.header_own", "{app, upper} sets {name} itself.", "name", h.Name))
	case h.Value == "":
		return Refusing(400, i18n.T("call.header_value", "Give {name} its value.", "name", h.Name))
	case len(h.Value) > 4000 || strings.ContainsFunc(h.Value, unicode.IsControl):
		return Refusing(400, i18n.T("call.header_long", "A header’s value is one line, of 4,000 characters at most."))
	}
	return nil
}

// SetCallHeaders sets the headers an address is sent, all of them: one given without a value keeps the one it has.
func (e *Engine) SetCallHeaders(ctx context.Context, v *Viewer, hook int64, headers []CallHeader) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	if len(headers) > headersMost {
		return RefusingOn("headers", i18n.T("call.headers_most", "An address is sent {n} headers at most.", "n", headersMost))
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		var sealed []byte
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, secret FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, hook).Scan(&name, &sealed); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("call.no_address", "There’s no such address.")))
		}
		to, err := e.opened(sealed)
		if err != nil {
			return err
		}
		var bad []FieldError
		names, kept := []string{}, make([]CallHeader, 0, len(headers))
		for _, h := range headers {
			h.Name, h.Value = strings.TrimSpace(h.Name), strings.TrimSpace(h.Value)
			same := func(x CallHeader) bool { return strings.EqualFold(x.Name, h.Name) }
			if i := slices.IndexFunc(to.Headers, same); i >= 0 && h.Value == "" {
				h.Value = to.Headers[i].Value
			}
			err := e.headerWrong(h)
			if slices.ContainsFunc(kept, same) {
				err = Refusing(400, i18n.T("call.header_twice", "{name} is there twice.", "name", h.Name))
			}
			if err != nil {
				bad = append(bad, WrongAs("headers", err))
			}
			names, kept = append(names, h.Name), append(kept, h)
		}
		if len(bad) > 0 {
			return &Error{Status: 400, Fields: bad}
		}
		to.Headers = kept
		plain, _ := json.Marshal(to)
		if sealed, err = e.Seal(plain, "webhook"); err != nil {
			return err
		}
		said, _ := json.Marshal(names)
		return CmpErr(w.Exec(`UPDATE webhook SET secret = ?, headers = ? WHERE id = ?`, sealed, string(said), hook), w.Audit("webhook", "changed", name, map[string]any{"headers": names}))
	})
}

func (e *Engine) opened(sealed []byte) (to called, err error) {
	plain, err := e.Unseal(sealed, "webhook")
	if err != nil {
		return to, err
	}
	return to, json.Unmarshal(plain, &to)
}

// hushed is an answer without what was sent to get it: some systems say it all back, and an answer is kept in a run.
func (to called) hushed(answer []byte) []byte {
	for _, h := range to.Headers {
		for _, word := range append([]string{h.Value}, strings.Fields(h.Value)...) {
			if len(word) >= 8 {
				answer = bytes.ReplaceAll(answer, []byte(word), []byte("•••"))
			}
		}
	}
	return answer
}
