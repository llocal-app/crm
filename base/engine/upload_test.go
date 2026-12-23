package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestAFileComesInPieces(t *testing.T) {
	e, ctx := newApp(t)(harbor), context.Background()
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	cal, _ := e.People(ctx, 3)
	key := asMachine("key", 1, "CI", "captain", 1)
	boat, err := e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8})
	if err != nil {
		t.Fatal(err)
	}
	film := make([]byte, 700<<10)
	rand.Read(film)
	copy(film, "\x00\x00\x00\x14ftypqt  ")
	start := func(v *Viewer, size int64, mark string) (*Upload, error) {
		return e.StartUpload(ctx, v, "boat", boat, "../sail.mov", size, mark, false)
	}
	u, err := start(ada, int64(len(film)), "sail 1")
	if err != nil {
		t.Fatal(err)
	}
	short, _ := start(ada, 5, "")
	said := func(u *Upload, err error) string {
		var refusal *Error
		if errors.As(err, &refusal) {
			return fmt.Sprint(refusal.Status)
		} else if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("%d of %d, whole %v", u.Received, u.Size, u.File != nil)
	}
	add := func(v *Viewer, at int, body io.Reader) string { return said(e.AddPiece(ctx, v, u.ID, int64(at), body)) }
	half := 300 << 10
	for _, step := range []struct{ does, got, want string }{
		{"the first piece is cut off half way", add(ada, 0, io.MultiReader(bytes.NewReader(film[:half]), iotest.ErrReader(io.ErrUnexpectedEOF))), "307200 of 716800, whole false"},
		{"a piece from anywhere else", add(ada, 400<<10, bytes.NewReader(film[400<<10:])), "409"},
		{"somebody else's", add(bo, half, bytes.NewReader(film[half:])), "404"},
		{"its sender's key", add(key, half, bytes.NewReader(film[half:])), "404"},
		{"more than it was to be", said(e.AddPiece(ctx, ada, short.ID, 0, strings.NewReader("Six oars"))), "400"},
		{"the same file picked again", said(start(ada, int64(len(film)), "sail 1")), "307200 of 716800, whole false"},
		{"one a company lets nobody keep", said(start(ada, 251<<20, "")), "413"},
		{"one there is no room for", fmt.Sprint(e.fits(100<<20, 90<<20)), "That file doesn’t fit: there’s room for 94 MB more here. Ask an Admin to make some, or to move the app to a larger plan at llocal."},
		{"on a record that isn't theirs", said(start(cal, 5, "")), "404"},
	} {
		if step.got != step.want {
			t.Errorf("%s: %s, want %s", step.does, step.got, step.want)
		}
	}

	if got := add(ada, half, bytes.NewReader(film[half:])) + "; " + add(ada, len(film), strings.NewReader("")); got != "716800 of 716800, whole true; 716800 of 716800, whole true" {
		t.Error(got)
	}
	files, err := e.Files(ctx, ada, "boat", boat)
	if err != nil || len(files) != 1 || files[0].Name != "sail.mov" || files[0].Type != "video/quicktime" || !files[0].Inline {
		t.Fatal(files, err)
	}
	_, f, err := e.File(ctx, ada, files[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if back, _ := io.ReadAll(f); !bytes.Equal(back, film) {
		t.Error("it came back changed")
	}

	// 40 MB go by without being held.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	large, err := start(ada, 40<<20, "")
	if err == nil {
		large, err = e.AddPiece(ctx, ada, large.ID, 0, io.LimitReader(zeroes{}, 40<<20))
	}
	runtime.ReadMemStats(&after)
	if took := (after.TotalAlloc - before.TotalAlloc) >> 20; err != nil || large.File == nil || took > 4 {
		t.Errorf("%v, %v: %d MB were asked for", large, err, took)
	}

	// What nobody finishes goes after a day, and no sooner.
	left, _ := start(ada, 9, "")
	e.AddPiece(ctx, ada, left.ID, 0, strings.NewReader("half"))
	part, old := filepath.Join(e.Data.Name(), e.partOf(left.ID)), time.Now().Add(-3*time.Hour)
	os.Chtimes(part, old, old)
	for _, day := range []bool{false, true} {
		if day {
			e.db.Exec(`UPDATE upload SET created_at = '2020-01-01T00:00:00Z'`)
		}
		if err := e.sweepFiles(ctx, &Job{Progress: map[string]int64{}}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(part); (err != nil) != day {
			t.Errorf("a day later %v: %v", day, err)
		}
	}
}

type zeroes struct{}

func (zeroes) Read(p []byte) (int, error) { clear(p); return len(p), nil }
