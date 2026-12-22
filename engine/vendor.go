package engine

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
)

// Vendor is a system people move here from: pulled from, or by the file it exports itself.
type Vendor struct {
	Kind, Name string
	// Host says a host is the system's own, the only one a pull calls; Files, one it keeps files on.
	Host, Files func(host string) bool
	// Limits reads from an answer how long to leave the system alone before it runs out.
	Limits func(http.Header) time.Duration
	// Second are stock fields every account of it has beside another that fills the same field
	// here ("Opportunity.ForecastCategory"): left for a person to choose.
	Second map[string]bool
	// Export is what its own export file is called, Read opens one, and Org is whose it says it
	// is by its file's name, or "".
	Export string
	Read   func(io.ReaderAt, int64) (bundle.Source, error)
	Org    func(file string) string
	Pull   Puller
}

type Puller interface {
	// base is the address calls go to, from what was pasted.
	Base(c Credentials) (string, error)
	// authorise sets what a call carries to be let in, asking the system for a token when it must.
	Authorise(ctx context.Context, p *Pulling, req *http.Request) error
	// who checks the credentials and answers which account of the system they open, and its name.
	Who(ctx context.Context, p *Pulling) (account, name string, err error)
	// describe fills the manifest and says the steps: each object to pull and how many it has.
	Describe(ctx context.Context, p *Pulling) error
	// page pulls one page of a step from where it got to.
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

// ownExport is the source of a vendor's export that does not say whose it is: its file alone.
func ownExport(kind, sum string) string { return kind + ":file:" + sum }

func either(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
