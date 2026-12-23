package app

import (
	"context"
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

func (a *App) As(do func(*engine.Viewer, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Viewer(r)
		if v != nil && r.URL.Query().Get("rich_text") == "document" {
			as := *v
			as.Documents, v = true, &as
		}
		if err == nil && v != nil {
			var in context.Context
			var over func()
			if in, over, err = a.Turn(r.Context(), v); err == nil {
				defer over()
				r = r.WithContext(in)
			}
		}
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
			if refusal.Ask != "" {
				w.Header().Set("X-Ask", refusal.Ask)
			}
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

func Failed(w http.ResponseWriter, r *http.Request, err error, admin bool) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	said := i18n.T("failed.anyone", "Something went wrong in {app}. If it keeps happening, tell its Admin.")
	if admin {
		said = i18n.T("failed.admin", "Something went wrong in {app}. If it keeps failing, its page at llocal shows why.")
	}
	http.Error(w, said.String(), http.StatusInternalServerError)
}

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

func Several(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		out = append(out, List(v)...)
	}
	return out
}

func (a *App) Stream(do func(*engine.Viewer, http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Viewer(r)
		if err == nil && v == nil {
			err = signIn()
		}
		out := &started{ResponseWriter: w}
		if err == nil {
			var over func()
			if out.ctx, over, err = a.Turn(r.Context(), v); err == nil {
				defer over()
				err = do(v, out, r.WithContext(out.ctx))
			}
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

type started struct {
	http.ResponseWriter
	ctx   context.Context
	wrote bool
}

func (s *started) Write(p []byte) (int, error) {
	defer aside(s.ctx)()
	s.wrote = true
	return s.ResponseWriter.Write(p)
}

func (s *started) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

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

func (a *App) say(w http.ResponseWriter, r *http.Request, v *engine.Viewer, refusal *engine.Error) string {
	lang := a.Lang(r, v)
	if refusal.Msg != nil {
		said, _ := json.Marshal(map[string]any{"pattern": refusal.Msg.Pattern(lang), "args": refusal.Msg.Given(lang)})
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
