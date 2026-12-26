package engine

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"slices"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Picture is what a page says of a picture as it adds it: how large it is, whether it moves, and a small one to show it by.
type Picture struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Moves  bool   `json:"moves,omitempty"`
	Small  []byte `json:"small,omitempty"`
}

const (
	smallMost = 128 << 10
	packSize  = 8 << 20
)

var smalls = []string{"image/webp", "image/jpeg", "image/png"}

// pictured keeps what was said of a file that is one of those drawn in a page.
func (w *Work) pictured(f *FileInfo, p *Picture) error {
	if p == nil || !slices.Contains(inline[:pictures], f.Type) {
		return nil
	}
	var kind any
	if len(p.Small) > 0 {
		if kind = mediaOf(p.Small); len(p.Small) > smallMost || !slices.Contains(smalls, Str(kind)) {
			return RefusingOn("picture", i18n.T("file.small", "What a picture is shown by is a WebP, a JPEG or a PNG of {n} KB at most.", "n", smallMost>>10))
		}
	}
	if max(p.Width, p.Height) > 100_000 || min(p.Width, p.Height) < 1 {
		return RefusingOn("picture", i18n.T("file.sides", "Say how wide and high the picture is."))
	}
	f.Picture = &Picture{Width: p.Width, Height: p.Height, Moves: p.Moves}
	return w.Exec(`INSERT INTO picture (file_id, width, height, moves, media_type, size, small) VALUES (?, ?, ?, ?, ?, ?, ?)`, f.ID, p.Width, p.Height, p.Moves, kind, len(p.Small), orNone(p.Small))
}

func orNone(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

// Small is the small picture of a file, and its type. Of a picture with none, being small itself, it is the file.
func (e *Engine) Small(ctx context.Context, v *Viewer, id int64) (io.ReadSeeker, *FileInfo, error) {
	f, err := e.fileFor(ctx, v, id)
	if err != nil {
		return nil, nil, err
	}
	small, kind, err := e.small(ctx, e.db, id)
	if err != nil || small == nil {
		return nil, f, err
	}
	f.Type = kind
	return bytes.NewReader(small), f, nil
}

func (e *Engine) small(ctx context.Context, q Queryer, file int64) (small []byte, kind string, err error) {
	var sha, of sql.NullString
	var start, size sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT media_type, sha256, start, size, small FROM picture WHERE file_id = ?`, file).Scan(&of, &sha, &start, &size, &small)
	if err != nil || !sha.Valid {
		return small, of.String, Ignore(err, sql.ErrNoRows)
	}
	pack, err := e.Data.Open(e.stored(sha.String))
	if err != nil {
		return nil, "", err
	}
	defer pack.Close()
	small = make([]byte, size.Int64)
	_, err = pack.ReadAt(small, start.Int64)
	return small, of.String, err
}

func (e *Engine) pictureOf(ctx context.Context, file int64) (*Picture, error) {
	var p Picture
	err := e.db.QueryRowContext(ctx, `SELECT width, height, moves FROM picture WHERE file_id = ?`, file).Scan(&p.Width, &p.Height, &p.Moves)
	if err == nil {
		p.Small, _, err = e.small(ctx, e.db, file)
	}
	return &p, err
}

// packKept is how long a gathered file may hold what was deleted: not long, since a backup holds it for weeks more.
const packKept = 5 * 24 * time.Hour

// gatherSmalls puts small pictures by the hundred into files that never change, so that neither the disk holds a file for each nor
// every copy of the database all of them. One of which half is gone, or, once it is packKept old, anything, gives back the rest, to go into the next.
func (e *Engine) gatherSmalls(ctx context.Context, until time.Time) error {
	most := min(packSize, e.mostFile())
	packs, err := Table(ctx, e.db, `SELECT sha256, sum(size) AS size FROM picture WHERE sha256 IS NOT NULL GROUP BY sha256`)
	for _, pack := range packs {
		sha, left := Str(pack["sha256"]), Num(pack["size"])
		file, lost := e.Data.Stat(e.stored(sha))
		if err = CmpErr(err, lost); err != nil {
			return err
		}
		if left < file.Size()/2 || left < file.Size() && time.Since(file.ModTime()) > packKept {
			if err := e.loosen(ctx, sha); err != nil {
				return err
			}
		}
	}
	for err == nil && time.Now().Before(until) {
		var ids, starts []int64
		var all []byte
		err = Each(ctx, e.db, `SELECT p.file_id, p.small FROM (SELECT file_id, sum(size) OVER (ORDER BY file_id) - size AS start FROM picture WHERE small IS NOT NULL) s JOIN picture p USING (file_id) WHERE s.start < ? ORDER BY file_id`, []any{most - smallMost}, func(rows *sql.Rows) error {
			var id int64
			var small []byte
			err := rows.Scan(&id, &small)
			ids, starts, all = append(ids, id), append(starts, int64(len(all))), append(all, small...)
			return err
		})
		if err != nil || int64(len(all)) < most-smallMost {
			return err
		}
		err = e.packed(ctx, ids, starts, all)
	}
	return err
}

func (e *Engine) packed(ctx context.Context, ids, starts []int64, all []byte) error {
	got, part, err := e.StageFile(ctx, "small", bytes.NewReader(all))
	if part != "" {
		defer e.Data.Remove(part)
	}
	if err != nil {
		return err
	}
	Filing.Lock()
	defer Filing.Unlock()
	if err := e.KeepFile(got, part); err != nil {
		return err
	}
	return e.Write(ctx, nil, func(w *Work) error {
		for i, id := range ids {
			if err := w.Exec(`UPDATE picture SET small = NULL, sha256 = ?, start = ? WHERE file_id = ? AND small IS NOT NULL`, got.sha, starts[i], id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) loosen(ctx context.Context, sha string) error {
	return e.Write(ctx, nil, func(w *Work) error {
		ids, err := w.IDs(`SELECT file_id FROM picture WHERE sha256 = ?`, sha)
		for _, id := range ids {
			small, _, lost := e.small(ctx, w.Tx, id)
			err = CmpErr(CmpErr(err, lost), w.Exec(`UPDATE picture SET small = ?, sha256 = NULL, start = NULL WHERE file_id = ?`, small, id))
		}
		return err
	})
}
