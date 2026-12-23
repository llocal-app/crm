package engine

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/bundle"
)

type dock struct{ at string }

func (d dock) Base(Credentials) (string, error)                       { return d.at, nil }
func (dock) Authorise(context.Context, *Pulling, *http.Request) error { return nil }
func (dock) Who(context.Context, *Pulling) (account, name string, e error) {
	return "dock", "Dock", nil
}
func (dock) Describe(context.Context, *Pulling) error { return nil }
func (dock) Page(context.Context, *Pulling, string, string) ([]bundle.Line, string, bool, error) {
	return nil, "", true, nil
}

// A file of another system comes to the disk as it is given, up to what the company lets one be, and goes on from where it was.
func TestAFileIsFetchedInSlices(t *testing.T) {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(256 << 20))
	e, long := newApp(t)(harbor), bytes.Repeat([]byte("0123456789abcdef"), 1<<17)
	var asked []string
	var cut bool
	mux := http.NewServeMux()
	mux.HandleFunc("/ranged", func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("Range"))
		if cut {
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", fmt.Sprint(len(long)))
			w.Write(long[:300<<10])
			panic(http.ErrAbortHandler)
		}
		http.ServeContent(w, r, "a.mov", time.Time{}, bytes.NewReader(long))
	})
	mux.HandleFunc("/whole", func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("Range"))
		w.Header().Set("Content-Length", fmt.Sprint(len(long)))
		if w.Write(long[:len(long)/2]); cut {
			panic(http.ErrAbortHandler)
		}
		w.Write(long[len(long)/2:])
	})
	var given int
	mux.HandleFunc("/endless", func(w http.ResponseWriter, r *http.Request) {
		for given = 0; r.Context().Err() == nil && given < 1<<30; given += len(long) {
			if _, err := w.Write(long); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/vast", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(int64(3)<<20))
		w.WriteHeader(http.StatusOK)
	})
	site := httptest.NewTLSServer(mux)
	defer site.Close()
	pool := x509.NewCertPool()
	pool.AddCert(site.Certificate())
	u, _ := url.Parse(site.URL)
	port, _ := strconv.Atoi(u.Port())
	e.PullTLS = &tls.Config{RootCAs: pool}
	e.PullHosts = func(_, host string) bool { return host == u.Host }
	e.Outside = func(ap netip.AddrPort) bool { return int(ap.Port()) == port }
	e.Vendor(Vendor{Kind: "dock", Name: "Dock", Host: func(string) bool { return true }, Limits: func(http.Header) time.Duration { return 0 }, Pull: dock{site.URL}})
	company, _ := e.Company(t.Context(), &Viewer{ID: 1, Admin: true})
	company.LargestFile = 2
	if err := e.SetCompany(t.Context(), &Viewer{ID: 1, Admin: true}, *company); err != nil {
		t.Fatal(err)
	}
	if err := e.Data.Mkdir("import", 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	attach := func(id, at string) (*bundle.Line, error) {
		t.Helper()
		p, err := e.newPull("dock", Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		p.r, p.slice = &ImportRun{ID: 1}, 0
		l := &bundle.Line{ID: id, Fields: map[string]any{}}
		return l, p.Attach(t.Context(), l, at, 0)
	}
	came := func(id string) string {
		body, err := fs.ReadFile(e.Data.FS(), path.Join("import", "1.files", id))
		if err != nil {
			return "nothing"
		} else if bytes.Equal(body, long) {
			return "all of it"
		}
		return fmt.Sprint(len(body), " bytes of something")
	}

	slices := 0
	for l, err := attach("1", "/ranged"); ; l, err = attach("1", "/ranged") {
		if slices++; err == nil {
			if l.File != "1" || came("1") != "all of it" {
				t.Errorf("in slices came %s, as %q", came("1"), l.File)
			}
			break
		} else if err != errSlice || slices > 20 {
			t.Fatal(slices, err)
		}
	}
	if slices < 3 || asked[0] != "" || !strings.HasPrefix(asked[1], "bytes=") || asked[1] == "bytes=0-" {
		t.Errorf("%d slices asked for %q", slices, asked)
	}
	before := len(asked)
	if l, err := attach("1", "/ranged"); err != nil || l.File != "1" || len(asked) != before {
		t.Errorf("what is here is fetched again: %v, %q", err, asked[before:])
	}

	cut, asked = true, nil
	var wait *Wait
	if _, err := attach("2", "/ranged"); err != errSlice && !errors.As(err, &wait) {
		t.Error("cut off:", err)
	}
	cut = false
	for _, err := attach("2", "/ranged"); err != nil; _, err = attach("2", "/ranged") {
		if err != errSlice {
			t.Fatal(err)
		}
	}
	if came("2") != "all of it" || !strings.HasPrefix(asked[1], "bytes=") {
		t.Errorf("after a cut came %s, asked for %q", came("2"), asked)
	}

	cut, asked = true, nil
	var st *Answered
	if _, err := attach("3", "/whole"); !errors.As(err, &st) {
		t.Error("cut off, by one that gives no part of a file:", err)
	}
	cut = false
	if _, err := attach("3", "/whole"); err != nil || came("3") != "all of it" {
		t.Errorf("given whole again: %v, %s, %q", err, came("3"), asked)
	}

	for id, at := range map[string]string{"4": "/vast", "5": "/endless"} {
		if l, err := attach(id, at); err != nil || l.Fields["_missing"] != "large" || came(id) != "nothing" || came(id+".part") != "nothing" {
			t.Errorf("%s: %v, %v, %s kept", at, err, l.Fields, came(id+".part"))
		}
	}
	if given > 32<<20 {
		t.Errorf("%d bytes were taken of a file without an end", given)
	}
	e.Free = func() (int64, error) { return 0, nil }
	if kept, _, err := (pulled{e, 1}).File("1"); err != nil {
		t.Error(err)
	} else if got, part, err := e.StageFile(t.Context(), "a.mov", kept); err != nil || got.Size != int64(len(long)) || part == "" {
		t.Error("what is on the disk already needs the room twice:", err)
	}
	e.Free = func() (int64, error) { return 300 << 20, nil }
	if _, err := attach("6", "/whole"); err != nil {
		t.Error("with room:", err)
	}
	free := int64(300 << 20)
	e.Free = func() (int64, error) { was := free; free = spared; return was, nil }
	if _, err := attach("7", "/whole"); err == nil || !strings.Contains(err.Error(), "room") {
		t.Error("with the disk filling as it comes:", err)
	}
	if came("7") != "nothing" {
		t.Error("it fills the last of the disk")
	}
}
