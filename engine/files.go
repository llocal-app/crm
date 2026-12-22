package engine

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
)

// FileMost is the largest file the CRM keeps.
const FileMost = 25 << 20

// filing is held from a file's bytes being put in place to its row being written, and from a
// row going to its bytes going, so the same bytes added and removed at once are never lost.
var Filing sync.Mutex

// FileInfo is a file on a record. Its bytes are kept once by their SHA-256, whatever it was
// called, and its type is what its bytes are.
type FileInfo struct {
	ID     int64  `json:"id"`
	Record int64  `json:"record_id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Type   string `json:"media_type"`
	At     string `json:"created_at"`
	By     any    `json:"created_by"`
	ByName any    `json:"created_by.name"`
	// Inline says a page may show it: an image, never SVG. Everything else downloads.
	Inline bool `json:"is_inline"`
	sha    string
}

// inline are the types a page may show.
var inline = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

func Inline(kind string) bool { return slices.Contains(inline, kind) }

// Open reads a file's bytes from the data folder.
func (f *FileInfo) Open(data *os.Root) (io.ReadCloser, error) { return data.Open(stored(f.sha)) }

func stored(sha string) string { return path.Join("crm", sha[:2], sha) }

// AddFile keeps a file on a record the viewer may read: any type, up to 25 MB, its type
// decided by its bytes and never by its name.
func (e *Engine) AddFile(ctx context.Context, v *Viewer, object string, id int64, name string, body io.Reader) (*FileInfo, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	got, part, err := e.StageFile(name, body)
	if part != "" {
		defer e.Data.Remove(part)
	}
	if err != nil {
		return nil, err
	}
	got.Record = id
	Filing.Lock()
	defer Filing.Unlock()
	if err := e.KeepFile(got, part); err != nil {
		return nil, err
	}
	err = e.write(ctx, v, func(w *work) error {
		if err := w.File(got, 0); err != nil {
			return err
		}
		got.By, got.ByName = w.Me(), v.Name
		w.Events = append(w.Events, Event{object, id})
		return nil
	})
	return got, err
}

// stage writes a file's bytes beside the store, under a name of its own, and answers what
// they are; keep then puts them in the store, with filing held until their row is written.
func (e *Engine) StageFile(name string, body io.Reader) (*FileInfo, string, error) {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	if name = strings.TrimSpace(name); name == "" || name == "." {
		name = "file"
	}
	if len(name) > 255 {
		name = name[:255]
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "crm"), 0o755); err != nil {
		return nil, "", err
	}
	part := path.Join("crm", strings.ToLower(rand.Text())+".part")
	f, err := e.Data.OpenFile(part, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, "", err
	}
	in := bufio.NewReader(io.LimitReader(body, FileMost+1))
	head, _ := in.Peek(512)
	kind, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, sum), in)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return nil, part, err
	case size == 0:
		return nil, part, Refuse(400, "That file is empty.")
	case size > FileMost:
		return nil, part, Refuse(413, "That file is over 25 MB, the most the CRM keeps. Pick a smaller one.")
	}
	return &FileInfo{Name: name, Size: size, Type: kind, At: e.Stamp(), Inline: Inline(kind), sha: hex.EncodeToString(sum.Sum(nil))}, part, nil
}

func (e *Engine) KeepFile(got *FileInfo, part string) error {
	root := e.Data.Name()
	if err := os.MkdirAll(filepath.Join(root, "crm", got.sha[:2]), 0o755); err != nil {
		return err
	}
	if _, err := e.Data.Stat(stored(got.sha)); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(filepath.Join(root, part), filepath.Join(root, stored(got.sha)))
	} else {
		return err
	}
}

// file writes the row of bytes kept, on its record and with the message it came with.
func (w *work) File(got *FileInfo, item int64) error {
	var with any
	if item != 0 {
		with = item
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO file (record_id, item_id, name, sha256, size, media_type, created_at, created_by, created_through) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		got.Record, with, got.Name, got.sha, got.Size, got.Type, w.Now, w.Me(), w.Through())
	if err != nil {
		return err
	}
	got.ID, _ = res.LastInsertId()
	return nil
}

const FilesSQL = `SELECT f.id, f.record_id, f.name, f.size, f.media_type, f.created_at, f.created_by, u.name FROM file f LEFT JOIN _user u ON u.id = f.created_by
		WHERE f.record_id = ? ORDER BY f.id DESC LIMIT 200`

// Files are the files on a record the viewer may read, newest first.
func (e *Engine) Files(ctx context.Context, v *Viewer, object string, id int64) ([]FileInfo, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	out := []FileInfo{}
	err := Each(ctx, e.db, FilesSQL, []any{id}, func(rows *sql.Rows) error {
		var f FileInfo
		err := rows.Scan(&f.ID, &f.Record, &f.Name, &f.Size, &f.Type, &f.At, &f.By, &f.ByName)
		f.Inline = Inline(f.Type)
		out = append(out, f)
		return err
	})
	return out, err
}

// File is one file, by its id, with its bytes to read, for someone who may read the record
// it is on. A file is found only by its id: its bytes' address is never served.
func (e *Engine) File(ctx context.Context, v *Viewer, id int64) (*FileInfo, *os.File, error) {
	f, object, err := e.FileRow(ctx, e.db, id)
	if err != nil {
		return nil, nil, err
	}
	if _, err := e.Get(ctx, v, object, f.Record, []string{"id"}); err != nil {
		var refusal *Error
		if errors.As(err, &refusal) {
			err = Refuse(404, "There's no such file, or it isn't yours to see.")
		}
		return nil, nil, err
	}
	bytes, err := e.Data.Open(stored(f.sha))
	return f, bytes, err
}

func (e *Engine) FileRow(ctx context.Context, q Queryer, id int64) (*FileInfo, string, error) {
	var f FileInfo
	var kind int64
	err := q.QueryRowContext(ctx, `SELECT f.id, f.record_id, f.name, f.size, f.media_type, f.created_at, f.created_by, u.name, f.sha256, r.object_id
		FROM file f JOIN record r ON r.id = f.record_id LEFT JOIN _user u ON u.id = f.created_by WHERE f.id = ?`, id).
		Scan(&f.ID, &f.Record, &f.Name, &f.Size, &f.Type, &f.At, &f.By, &f.ByName, &f.sha, &kind)
	if err == sql.ErrNoRows {
		return nil, "", Refuse(404, "There's no such file, or it isn't yours to see.")
	}
	f.Inline = Inline(f.Type)
	return &f, e.Catalog().ByID[kind].Name, err
}

// RemoveFile takes a file off its record: for whoever added it, or may change the record.
// Its bytes go when no other file has them.
func (e *Engine) RemoveFile(ctx context.Context, v *Viewer, id int64) error {
	var sha string
	err := e.write(ctx, v, func(w *work) error {
		f, object, err := e.FileRow(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		if f.By != nil && f.By == w.Me() {
			_, err = w.Readable(f.Record)
		} else if _, _, err = w.Mine(object, f.Record); err != nil {
			var refusal *Error
			if errors.As(err, &refusal) && refusal.Status == 404 {
				err = Refuse(404, "There's no such file, or it isn't yours to see.")
			}
		}
		if err != nil {
			return err
		}
		sha = f.sha
		w.Events = append(w.Events, Event{object, f.Record})
		return w.Exec(`DELETE FROM file WHERE id = ?`, id)
	})
	if err != nil {
		return err
	}
	return e.DropFiles(ctx, sha)
}

// unfile removes the bytes no file names any more.
func (e *Engine) DropFiles(ctx context.Context, shas ...string) error {
	Filing.Lock()
	defer Filing.Unlock()
	for _, sha := range shas {
		var named int
		if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM file WHERE sha256 = ? LIMIT 1)`, sha).Scan(&named); err != nil {
			return err
		}
		if named > 0 {
			continue
		}
		if err := e.Data.Remove(stored(sha)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// sweepFiles removes, at the quiet hour, the bytes no file names and what an upload that
// stopped halfway left: one folder of the 256 a slice.
func (e *Engine) sweepFiles(ctx context.Context, j *Job) error {
	until := time.Now().Add(Slice)
	for ; j.Progress["dir"] < 257 && time.Now().Before(until); j.Progress["dir"]++ {
		dir := "crm"
		if n := j.Progress["dir"]; n > 0 {
			dir = path.Join("crm", fmt.Sprintf("%02x", n-1))
		}
		entries, err := fs.ReadDir(e.Data.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		Filing.Lock()
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || !entry.Type().IsRegular() || time.Since(info.ModTime()) < time.Hour {
				continue
			}
			var named int
			if !strings.HasSuffix(entry.Name(), ".part") {
				if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM file WHERE sha256 = ? LIMIT 1)`, entry.Name()).Scan(&named); err != nil {
					Filing.Unlock()
					return err
				}
			}
			if named == 0 {
				e.Data.Remove(path.Join(dir, entry.Name()))
			}
		}
		Filing.Unlock()
	}
	if j.Progress["dir"] == 257 {
		j.Progress["dir"], j.Next = 0, e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return nil
}

// Storage is what the CRM takes on disk, for an Admin: the file's pages in use, and the
// files people attached, each kept once; and the room its data folder has, which on llocal
// is what the app's plan holds.
type Storage struct {
	Database int64 `json:"database_bytes"`
	Files    int64 `json:"files_bytes"`
	Count    int64 `json:"files"`
	Room     int64 `json:"room_bytes"` // what the plan gives the data folder: its filesystem's size, which a quota sets on llocal
	// Objects are how many records each object holds, every object with any, the fullest first.
	Objects []Holds `json:"objects"`
	// MailPerThousand is what a thousand kept mail messages take, as measured
	// (TestTheDiskOfAThousandMessages): their words, threads, links and search, never their
	// formatted mail or attachments, which stay at Google or Microsoft unless saved to a record.
	MailPerThousand int64 `json:"mail_per_thousand_bytes"`
	// Mail is how many mail messages are kept.
	Mail int64 `json:"mail"`
}

const mailPerThousand = 2_300_000

// Holds is how many records one object holds.
type Holds struct {
	Object string `json:"object"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
}

func (e *Engine) Storage(ctx context.Context, v *Viewer) (*Storage, error) {
	if v == nil || !v.Admin {
		return nil, Refuse(403, "Only an Admin sees what the CRM takes on disk.")
	}
	var s Storage
	var page int64
	err := e.db.QueryRowContext(ctx, `SELECT (SELECT page_count FROM pragma_page_count()) - (SELECT freelist_count FROM pragma_freelist_count()),
		(SELECT page_size FROM pragma_page_size()), (SELECT coalesce(sum(size), 0) FROM (SELECT max(size) AS size FROM file GROUP BY sha256)),
		(SELECT count(*) FROM file), (SELECT count(*) FROM item WHERE kind = 'email')`).Scan(&s.Database, &page, &s.Files, &s.Count, &s.Mail)
	s.MailPerThousand = mailPerThousand
	s.Database *= page
	var disk syscall.Statfs_t
	if err == nil {
		err = syscall.Statfs(e.Data.Name(), &disk)
	}
	s.Room = int64(disk.Blocks) * int64(disk.Bsize)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	s.Objects = []Holds{}
	err = Each(ctx, e.db, `SELECT object_id, count(*) FROM record WHERE deleted_at IS NULL GROUP BY object_id ORDER BY count(*) DESC`, nil, func(rows *sql.Rows) error {
		var kind, n int64
		if err := rows.Scan(&kind, &n); err != nil {
			return err
		}
		if o := c.ByID[kind]; o != nil && o.Kind != "kit" && o.Kind != "base" {
			s.Objects = append(s.Objects, Holds{o.Name, o.Plural, n})
		}
		return nil
	})
	return &s, err
}
