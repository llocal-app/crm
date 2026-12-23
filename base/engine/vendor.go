package engine

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
)

type Vendor struct {
	Kind, Name  string
	Host, Files func(host string) bool
	Limits      func(http.Header) time.Duration
	// Busy tells an answer that asks for a wait from one that refuses, where its status alone doesn't.
	Busy   func(code int, body []byte) bool
	Second map[string]bool
	Export string
	Read   func(io.ReaderAt, int64) (bundle.Source, error)
	// Ext is how a file only this reads ends, as ".json".
	Ext  string
	Org  func(file string) string
	Pull Puller
	// Named is what somebody there calls a line, a key and not a number of the system's own, and the page it is on. Of reads
	// the line another points at.
	Named func(host, object string, l bundle.Line, of func(object, id string) bundle.Line) (name, link string)
}

type Puller interface {
	Base(c Credentials) (string, error)
	Authorise(ctx context.Context, p *Pulling, req *http.Request) error
	Who(ctx context.Context, p *Pulling) (account, name string, err error)
	Describe(ctx context.Context, p *Pulling) error
	Page(ctx context.Context, p *Pulling, step string, at string) (lines []bundle.Line, next string, done bool, err error)
}

func (e *Engine) Vendor(v Vendor) { e.vendors = append(e.vendors, &v) }

func (e *Engine) vendor(kind string) *Vendor {
	for _, v := range e.vendors {
		if v.Kind == kind {
			return v
		}
	}
	return nil
}

func (e *Engine) Vendors() []string {
	kinds := make([]string, len(e.vendors))
	for i, v := range e.vendors {
		kinds[i] = v.Kind
	}
	return kinds
}

func (e *Engine) VendorName(kind string) string {
	if v := e.vendor(kind); v != nil {
		return v.Name
	}
	return ""
}

func (e *Engine) VendorHost(kind, host string) bool {
	kind, files := strings.CutSuffix(kind, "-files")
	v := e.vendor(kind)
	if files {
		return v.Files != nil && v.Files(host)
	}
	return v.Host(host)
}

func ownExport(kind, sum string) string { return kind + ":file:" + sum }

func either(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
