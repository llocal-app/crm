package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

// However files come, whole or in pieces, promised or not, many at once, enough of the disk is left for the next save.
func TestNobodyTakesTheLastOfTheDisk(t *testing.T) {
	const room, mb = 8 << 20, 1 << 20
	type ship struct {
		*Engine
		ada, bo, cal *Viewer
		boat, berth  int64
	}
	open := func() (h ship) {
		h.Engine = newApp(t)(harbor)
		h.ada, _ = h.People(t.Context(), 1)
		h.bo, _ = h.People(t.Context(), 2)
		h.cal, _ = h.People(t.Context(), 3)
		var err error
		if h.boat, err = h.Create(t.Context(), h.ada, "boat", map[string]any{"name": "Tern", "length": 8}); err == nil {
			h.berth, err = h.Create(t.Context(), h.ada, "berth", map[string]any{"name": "A4"})
		}
		if err != nil {
			t.Fatal(err)
		}
		h.Free = func() (int64, error) {
			left := int64(spared + room)
			return left, fs.WalkDir(h.Data.FS(), ".", func(_ string, d fs.DirEntry, err error) error {
				if info, gone := d.Info(); err == nil && gone == nil && info.Mode().IsRegular() {
					left -= info.Size()
				}
				return nil
			})
		}
		return h
	}
	start := func(h ship, v *Viewer, size int64) *Upload {
		t.Helper()
		u, err := h.StartUpload(t.Context(), v, "boat", h.boat, "sail.bin", size, "", false)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	add := func(h ship, v *Viewer) error {
		_, err := h.AddFile(t.Context(), v, "boat", h.boat, "chart.bin", io.LimitReader(rand.Reader, mb))
		return err
	}
	until := func(h ship, v *Viewer) (added int) {
		for add(h, v) == nil {
			added++
		}
		return added
	}
	spares := func(h ship, does string) {
		t.Helper()
		if left, err := h.Free(); err != nil || left < spared-mb/2 {
			t.Errorf("%s: %d KB are left, %v", does, left>>10, err)
		}
	}

	h := open()
	u := start(h, h.bo, 5*mb)
	if n := until(h, h.bo); n != 3 {
		t.Errorf("%d files of 1 MB go beside 5 MB that are on their way to 8", n)
	}
	if u, err := h.AddPiece(t.Context(), h.bo, u.ID, 0, io.LimitReader(rand.Reader, 5*mb)); err != nil || u.File == nil {
		t.Errorf("what was promised room has none: %v", err)
	}
	spares(h, "an upload and files beside it")

	h = open()
	u = start(h, h.bo, 5*mb)
	h.Now = func() time.Time { return time.Now().Add(2 * arriving) }
	if n := until(h, h.ada); n != 8 {
		t.Errorf("%d files go where an upload stopped long ago", n)
	}
	if _, err := h.AddPiece(t.Context(), h.bo, u.ID, 0, io.LimitReader(rand.Reader, 5*mb)); err == nil || !strings.Contains(err.Error(), "doesn’t fit") {
		t.Errorf("its pieces after all: %v", err)
	}
	spares(h, "an upload that comes after its room is gone")

	h = open()
	for range 4 {
		start(h, h.bo, 2*mb)
	}
	theirs, _ := h.room(t.Context(), sender(h.ada))
	own, _ := h.room(t.Context(), sender(h.bo))
	if theirs != 6*mb || own != 0 {
		t.Errorf("four begun by Bo leave Ada %d MB and Bo %d", theirs>>20, own>>20)
	}
	var many sync.WaitGroup
	for range 12 {
		many.Go(func() { add(h, h.ada) })
	}
	many.Wait()
	spares(h, "twelve files at once")

	h = open()
	u = start(h, h.ada, 3*mb)
	first := true
	_, err := h.AddPiece(t.Context(), h.ada, u.ID, 0, io.LimitReader(readerFunc(func(p []byte) (int, error) {
		if !first {
			if err := h.DropUpload(t.Context(), h.ada, u.ID); err != nil {
				t.Error(err)
			}
		}
		first = false
		return len(p), nil
	}), 3*mb))
	if left, _ := h.Free(); err == nil || err.Error() != noUpload.Error() || left != spared+room {
		t.Errorf("one taken back on its way answers %v and leaves %d KB", err, (spared+room-left)>>10)
	}
	u = start(h, h.ada, 3*mb)
	h.AddPiece(t.Context(), h.ada, u.ID, 0, io.LimitReader(rand.Reader, mb))
	h.db.Exec(`UPDATE upload SET created_at = '2020-01-01T00:00:00Z'`)
	start(h, h.bo, mb)
	if left, _ := h.Free(); left != spared+room {
		t.Errorf("%d KB of one nobody finished are there when the next begins", (spared+room-left)>>10)
	}

	// Whoever only reads a record puts no file on it, by either road.
	_, began := h.StartUpload(t.Context(), h.cal, "berth", h.berth, "map.png", 9, "", false)
	_, added := h.AddFile(t.Context(), h.cal, "berth", h.berth, "map.png", strings.NewReader("map"))
	for road, err := range map[string]error{"an upload": began, "a file": added} {
		var refusal *Error
		if !errors.As(err, &refusal) || refusal.Status != 403 {
			t.Errorf("%s by somebody who only reads: %v", road, err)
		}
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestAMoveTooLargeForItsPlanIsToldOfOneItFits(t *testing.T) {
	for _, x := range []struct {
		disk, need int64
		want       string
	}{{1 << 30, 3 << 30, "basic"}, {1 << 30, 12 << 30, "larger"}, {10 << 30, 12 << 30, "larger"}} {
		if got := planFor(x.disk, x.need); got != x.want {
			t.Errorf("%d GB needed on a disk of %d GB: %s; want %s", x.need>>30, x.disk>>30, got, x.want)
		}
	}
}
