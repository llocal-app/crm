package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// Many pictures leave few files: the small ones gather, by whatever road a picture came, and are read by whoever reads the picture.
func TestSmallPictures(t *testing.T) {
	t.Parallel()
	e, ctx := newApp(t)(harbor), context.Background()
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	cal, _ := e.People(ctx, 3)
	boat := first(e.Create(ctx, ada, "boat", map[string]any{"name": "Tern", "length": 8}))
	if _, err := e.db.Exec(`UPDATE company SET largest_file = 1`); err != nil {
		t.Fatal(err)
	}
	if err := e.Load(ctx); err != nil {
		t.Fatal(err)
	}
	small := func(n int) []byte {
		b := make([]byte, n)
		rand.Read(b)
		copy(b, "RIFF\x00\x00\x00\x00WEBPVP8 ")
		return b
	}
	body := func(n int) io.Reader { return strings.NewReader(fmt.Sprint(pixel, "large ", n)) }
	reads := func(v *Viewer, id int64) string {
		r, f, err := e.Small(ctx, v, id)
		if err != nil || r == nil {
			return fmt.Sprint(r == nil, err)
		}
		b, _ := io.ReadAll(r)
		return f.Type + string(b)
	}

	for what, c := range map[string]struct {
		of   *Picture
		body string
		want string
	}{
		"a script for a small one":      {&Picture{Width: 9, Height: 9, Small: []byte("<svg onload=x>")}, pixel, "a WebP, a JPEG or a PNG"},
		"one that isn't small":          {&Picture{Width: 9, Height: 9, Small: small(smallMost + 1)}, pixel, "128 KB at most"},
		"no size":                       {&Picture{Small: small(99)}, pixel, "how wide and high"},
		"what is no picture has none":   {&Picture{Width: 9, Height: 9, Small: small(99)}, "%PDF-1.4", "<nil>"},
		"small already, it has no less": {&Picture{Width: 9, Height: 9}, pixel, "9x9"},
	} {
		got, err := e.AddFile(ctx, ada, "boat", boat, "x", strings.NewReader(c.body+what), c.of)
		said := fmt.Sprint(err)
		if err == nil && got.Picture != nil {
			said = fmt.Sprintf("%dx%d", got.Picture.Width, got.Picture.Height)
		}
		if !strings.Contains(said, c.want) {
			t.Errorf("%s: %s", what, said)
		}
	}

	const many, each = 24, 100 << 10
	smalls, ids := map[int64][]byte{}, []int64{}
	for n := range many {
		of := &Picture{Width: 2560, Height: 1920, Moves: n == 0, Small: small(each)}
		var got *FileInfo
		var err error
		if n%2 == 0 {
			got, err = e.DraftFile(ctx, bo, "boat", boat, "hull.png", body(n), of)
		} else if u, starting := e.StartUpload(ctx, bo, "boat", boat, "hull.png", int64(len(fmt.Sprint(pixel, "large ", n))), "", false, of); starting == nil {
			u, err = e.AddPiece(ctx, bo, u.ID, 0, body(n))
			got = u.File
		} else {
			err = starting
		}
		if err != nil {
			t.Fatal(err)
		}
		ids, smalls[got.ID] = append(ids, got.ID), of.Small
	}
	files := e.filesKept(t)
	right := func(when string) {
		t.Helper()
		for id, small := range smalls {
			if got := reads(bo, id); got != "image/webp"+string(small) {
				t.Errorf("%s, %d is another", when, id)
			}
		}
		for who, id := range map[*Viewer]int64{ada: ids[0], cal: ids[1]} {
			if got := reads(who, id); !strings.Contains(got, "isn't yours to see") {
				t.Errorf("%s, %s reads %.40q", when, who.Name, got)
			}
		}
	}
	right("as they came")
	gather := func(want, loose int) {
		t.Helper()
		var waiting int
		if err := e.gatherSmalls(ctx, time.Now().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := e.db.QueryRow(`SELECT count(small) FROM picture`).Scan(&waiting); err != nil || e.filesKept(t) != want || waiting != loose {
			t.Errorf("%d files and %d waiting, not %d and %d: %v", e.filesKept(t), waiting, want, loose, err)
		}
	}
	gather(files+2, many-18)
	right("gathered")
	listed := first(e.Files(ctx, bo, "boat", boat))
	if at := listed[0].Picture; len(listed) != many/2+2 || at == nil || at.Width != 2560 || at.Small != nil {
		t.Errorf("%d are listed, the last %+v", len(listed), at)
	}

	for _, id := range ids[1:8] {
		if err := e.RemoveFile(ctx, bo, id); err != nil {
			t.Fatal(err)
		}
		delete(smalls, id)
	}
	ids = []int64{ids[0], ids[9]}
	gather(files+2-7, 8)
	right("with some gone")
	var pack string
	var last int64
	if err := e.db.QueryRow(`SELECT sha256, max(file_id) FROM picture WHERE sha256 IS NOT NULL`).Scan(&pack, &last); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-packKept - time.Hour)
	if err := CmpErr(e.RemoveFile(ctx, bo, last), e.Data.Chtimes(e.stored(pack), then, then)); err != nil {
		t.Fatal(err)
	}
	delete(smalls, last)
	gather(files+2-7, 7)
	right("with one gone, days later")
	if kept, err := e.named(ctx, pack); kept || err != nil {
		t.Errorf("what was deleted is still kept: %v", err)
	}

	copied, err := map[int64]int64(nil), error(nil)
	other := first(e.Create(ctx, ada, "boat", map[string]any{"name": "Gull", "length": 8}))
	if err = e.Write(ctx, ada, func(w *Work) error { copied, err = w.CopyFiles(boat, other); return err }); err != nil || !bytes.Contains([]byte(reads(bo, copied[ids[1]])), smalls[ids[1]]) {
		t.Errorf("a copy has another: %v", err)
	}
	if out := exported(t, e, ada); !strings.Contains(out, `"_picture":{"width":2560,"height":1920,"small":"`) {
		t.Error("an export lacks them")
	}
}
