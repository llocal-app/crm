package app

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// as makes a route of a function that answers for the person signed in.
func (a *App) As(do func(*engine.Viewer, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Viewer(r)
		var out any
		switch {
		case err == nil && v == nil:
			err = signIn()
		case err == nil && v.Through != "":
			sent := kept(r)
			if out, err = do(v, r); err == nil {
				out, err = a.told(r, v, sent, out)
			}
		case err == nil:
			out, err = do(v, r)
		}
		var refusal *engine.Error
		switch {
		case errors.As(err, &refusal):
			fields := make([]string, len(refusal.Fields))
			for i, f := range refusal.Fields {
				fields[i] = f.Field
			}
			w.Header().Set("X-Fields", strings.Join(fields, ","))
			http.Error(w, a.say(w, r, v, refusal), refusal.Status)
		case err != nil:
			Failed(w, r, err, v != nil && v.Admin)
		case out == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			kit.JSON(w, http.StatusOK, out)
		}
	}
}

// failed answers what went wrong inside the CRM: a sentence to the person, and its detail,
// which may hold a statement or a table's name, only in the server's log. An Admin is never
// sent to tell an Admin: their next step is the CRM's page at llocal, which holds that log.
// Neither is told to try again: that is the screen's own button, which the sentence does not
// say twice.
func Failed(w http.ResponseWriter, r *http.Request, err error, admin bool) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	said := i18n.T("failed.anyone", "Something went wrong in {app}. If it keeps happening, tell its Admin.")
	if admin {
		said = i18n.T("failed.admin", "Something went wrong in {app}. If it keeps failing, its page at llocal shows why.")
	}
	http.Error(w, said.String(), http.StatusInternalServerError)
}

// sent reads a request's JSON body. Numbers keep every digit.
func Sent(r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return engine.Refusing(http.StatusBadRequest, i18n.T("send.json", "Send JSON, up to 1 MB."))
	}
	return nil
}

func ID(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func List(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}

// several reads a list given as one value with commas, or as the value repeated.
func Several(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		out = append(out, List(v)...)
	}
	return out
}

// stream makes a route of a function that writes its own answer: a download. A refusal
// before anything is written is said as any other; once bytes have gone, a failure can only
// cut the download short, and is in the log.
func (a *App) Stream(do func(*engine.Viewer, http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Viewer(r)
		if err == nil && v == nil {
			err = signIn()
		}
		out := &started{ResponseWriter: w}
		if err == nil {
			err = do(v, out, r)
		}
		var refusal *engine.Error
		switch {
		case err == nil:
		case out.wrote:
			Failed(httpNoBody{}, r, err, false)
		case errors.As(err, &refusal):
			http.Error(w, refusal.Error(), refusal.Status)
		default:
			Failed(w, r, err, v != nil && v.Admin)
		}
	}
}

// started notes whether a download has begun.
type started struct {
	http.ResponseWriter
	wrote bool
}

func (s *started) Write(p []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(p)
}

func (s *started) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// httpNoBody takes the sentence a failure would have answered, once the answer has begun.
type httpNoBody struct{}

func (httpNoBody) Header() http.Header { return http.Header{} }

func (httpNoBody) Write(p []byte) (int, error) { return len(p), nil }

func (httpNoBody) WriteHeader(int) {}

func Query(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return n
}

func signIn() error {
	return engine.Refusing(http.StatusUnauthorized, i18n.T("sign_in.use", "Sign in to use {app}."))
}

func seconds(d time.Duration) string { return strconv.Itoa(int(d.Seconds()) + 1) }

// say writes a refusal in the reader's language. Where it was written as a message, X-Said
// carries its pattern in that language and its values, so the screen formats a date, a number
// or an amount in it its own way.
func (a *App) say(w http.ResponseWriter, r *http.Request, v *engine.Viewer, refusal *engine.Error) string {
	lang := a.Lang(r, v)
	if refusal.Msg != nil {
		said, _ := json.Marshal(map[string]any{"pattern": refusal.Msg.Pattern(lang), "args": refusal.Msg.Args})
		w.Header().Set("X-Said", url.QueryEscape(string(said)))
	}
	return refusal.In(lang)
}

func with(answer any, more map[string]any) json.RawMessage {
	raw, _ := json.Marshal(answer)
	head, _ := json.Marshal(more)
	switch {
	case len(more) == 0:
		return raw
	case len(raw) <= len("null"):
		return head
	}
	return append(append(head[:len(head)-1], ','), raw[1:]...)
}
