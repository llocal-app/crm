package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Upload is a file on its way a piece at a time: how much of it is here, and the file once it is whole.
type Upload struct {
	ID       string    `json:"id"`
	Received int64     `json:"received_bytes"`
	Size     int64     `json:"total_bytes"`
	File     *FileInfo `json:"file,omitempty"`

	object string
	record int64
	name   string
	draft  bool
	of     *Picture
}

// UploadPiece is the most one request carries: what hosts it takes 50 MB in one.
const (
	UploadPiece = 32 << 20
	uploadsMost = 20
)

var pieces, wholes sync.Mutex

var noUpload = Refusing(http.StatusNotFound, i18n.T("upload.none", "There’s no such upload: one that isn’t finished is kept for a day."))

func (e *Engine) partOf(id string) string { return path.Join(e.App, id+".part") }

func (e *Engine) StartUpload(ctx context.Context, v *Viewer, object string, record int64, name string, size int64, mark string, draft bool, of ...*Picture) (*Upload, error) {
	if _, err := e.Get(ctx, v, object, record, []string{"id"}); err != nil {
		return nil, err
	}
	if size < 1 {
		return nil, errEmpty
	}
	if len(mark) > 400 {
		return nil, RefusingOn("mark", i18n.T("upload.mark", "A mark is 400 characters at most."))
	}
	name = fileName(name)
	if mark != "" {
		var id string
		err := e.db.QueryRowContext(ctx, `SELECT id FROM upload WHERE created_by IS ? AND machine = ? AND record_id = ? AND mark = ? AND name = ? AND size = ? AND is_draft = ? AND file_id IS NULL`,
			NullID(v.ID), v.Machine, record, mark, name, size, draft).Scan(&id)
		if err != sql.ErrNoRows {
			if err != nil {
				return nil, err
			}
			return e.Upload(ctx, v, id)
		}
	}
	if err := e.dropStale(ctx); err != nil {
		return nil, err
	}
	var mine int
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM upload WHERE file_id IS NULL AND created_by IS ? AND machine = ?`, NullID(v.ID), v.Machine).Scan(&mine); err != nil {
		return nil, err
	} else if mine >= uploadsMost {
		return nil, Refusing(http.StatusTooManyRequests, i18n.T("upload.most", "{n} uploads of yours aren’t finished. Finish one, or take it back.", "n", mine))
	}
	room, err := e.room(ctx, sender(v))
	if err == nil {
		err = e.fits(size, room)
	}
	if err != nil {
		return nil, err
	}
	var picture any
	for _, p := range of {
		if raw, _ := json.Marshal(p); p != nil {
			picture = string(raw)
		}
	}
	u := &Upload{ID: strings.ToLower(rand.Text()), Size: size}
	return u, e.Write(ctx, v, func(w *Work) error {
		if err := w.attaches(record, draft); err != nil {
			return err
		}
		return w.Exec(`INSERT INTO upload (id, record_id, name, size, mark, is_draft, machine, created_at, created_by, picture) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.ID, record, name, size, mark, draft, v.Machine, w.Now, w.Me(), picture)
	})
}

func sender(v *Viewer) string { return fmt.Sprint(v.ID, v.Machine) }

// arriving is how long an upload that has stopped goes on holding room for the rest of it.
const arriving = 5 * time.Minute

// room is what one more file may take: what is left of the disk but for what is spared, and for what uploads still arriving are
// to bring. Of somebody else's that is their largest alone, so that nobody holds it all by beginning many.
func (e *Engine) room(ctx context.Context, by string) (int64, error) {
	free, err := e.Free()
	if err != nil {
		return 0, err
	}
	held := map[string]int64{}
	err = Each(ctx, e.db, `SELECT id, size, created_at, coalesce(created_by, 0) || machine FROM upload WHERE file_id IS NULL`, nil, func(rows *sql.Rows) error {
		var id, began, whose string
		var size int64
		if err := rows.Scan(&id, &size, &began, &whose); err != nil {
			return err
		}
		here, last, err := e.arrived(id)
		if last.IsZero() {
			last, _ = time.Parse(Stamp, began)
		}
		if e.Now().Sub(last) > arriving {
			return err
		} else if rest := size - here; whose == by {
			held[whose] += rest
		} else {
			held[whose] = max(held[whose], rest)
		}
		return err
	})
	for _, rest := range held {
		free -= rest
	}
	return max(free-spared, 0), err
}

// dropStale lets go of what nobody finished within a day.
func (e *Engine) dropStale(ctx context.Context) error {
	old, err := Table(ctx, e.db, `SELECT id FROM upload WHERE created_at < ?`, e.Now().AddDate(0, 0, -1).UTC().Format(Stamp))
	for _, u := range old {
		err = CmpErr(err, e.letGoOf(ctx, Str(u["id"])))
	}
	return err
}

// letGoOf takes the row away first: a piece on its way asks for it, and then finds none to be written for.
func (e *Engine) letGoOf(ctx context.Context, id string) error {
	if err := e.Write(ctx, nil, func(w *Work) error { return w.Exec(`DELETE FROM upload WHERE id = ?`, id) }); err != nil {
		return err
	}
	pieces.Lock()
	defer pieces.Unlock()
	if err := e.Data.Remove(e.partOf(id)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Upload is one of whoever asks: a key's are its own, and not its maker's.
func (e *Engine) Upload(ctx context.Context, v *Viewer, id string) (*Upload, error) {
	u := &Upload{ID: id}
	var kind int64
	var file sql.NullInt64
	var picture string
	err := e.db.QueryRowContext(ctx, `SELECT r.object_id, u.record_id, u.name, u.size, u.is_draft, u.file_id, coalesce(u.picture, 'null') FROM upload u JOIN record r ON r.id = u.record_id
		WHERE u.id = ? AND u.created_by IS ? AND u.machine = ?`, id, NullID(v.ID), v.Machine).Scan(&kind, &u.record, &u.name, &u.Size, &u.draft, &file, &picture)
	if err == sql.ErrNoRows || v.AsRole {
		return nil, noUpload
	} else if err != nil {
		return nil, err
	}
	if file.Valid {
		u.Received = u.Size
		u.File, _, err = e.FileRow(ctx, e.db, file.Int64)
		return u, err
	}
	u.object = e.Catalog().ByID[kind].Name
	if u.Received, _, err = e.arrived(id); err == nil {
		err = json.Unmarshal([]byte(picture), &u.of)
	}
	return u, err
}

// arrived is how much of an upload is here, and when the last of it came.
func (e *Engine) arrived(id string) (int64, time.Time, error) {
	info, err := e.Data.Stat(e.partOf(id))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, time.Time{}, nil
	} else if err != nil {
		return 0, time.Time{}, err
	}
	return info.Size(), info.ModTime(), nil
}

// AddPiece writes what comes as it comes. What a lost connection brought is kept, and the answer says where to go on from.
func (e *Engine) AddPiece(ctx context.Context, v *Viewer, id string, at int64, body io.Reader) (*Upload, error) {
	u, err := e.Upload(ctx, v, id)
	if err != nil || u.File != nil {
		return u, err
	}
	some := make([]byte, 256<<10)
	for more := true; more; {
		n, err := io.ReadFull(body, some)
		more = err == nil
		if n == 0 {
			break
		}
		if err := e.write(ctx, u, at, some[:n]); err != nil {
			return nil, err
		}
		at += int64(n)
	}
	if u.Received < u.Size {
		return u, nil
	}
	return e.whole(ctx, v, u)
}

func (e *Engine) write(ctx context.Context, u *Upload, at int64, some []byte) error {
	pieces.Lock()
	defer pieces.Unlock()
	if err := e.Exists(ctx, e.db, `SELECT 1 FROM upload WHERE id = ? AND file_id IS NULL`, u.ID); err != nil {
		return CmpErr(Ignore(err, sql.ErrNoRows), noUpload)
	}
	f, err := e.Data.OpenFile(e.partOf(u.ID), os.O_WRONLY|os.O_CREATE, 0o644)
	if errors.Is(err, fs.ErrNotExist) {
		if err = e.Data.Mkdir(e.App, 0o755); err == nil {
			f, err = e.Data.OpenFile(e.partOf(u.ID), os.O_WRONLY|os.O_CREATE, 0o644)
		}
	}
	if err != nil {
		return err
	}
	defer f.Close()
	here, err := f.Seek(0, io.SeekEnd)
	switch {
	case err != nil:
		return err
	case at != here:
		return Refusing(http.StatusConflict, i18n.T("import.upload_at", "The upload is at {n} bytes: send from there.", "n", fmt.Sprint(here)))
	case at+int64(len(some)) > u.Size:
		return Refusing(http.StatusBadRequest, i18n.T("import.longer", "That is more than the file was said to be. Start again with its size."))
	}
	if _, err := (sparing{e, f}).Write(some); err != nil {
		f.Truncate(here)
		return full(err)
	}
	u.Received = here + int64(len(some))
	return nil
}

// full says so when a disk is, where it would be a failure of the app's otherwise.
func full(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return Refusing(http.StatusRequestEntityTooLarge, i18n.T("import.disk_full", "The disk is full: nothing more can be taken in. Make room, or move {app} to a larger plan at llocal."))
	}
	return err
}

func (e *Engine) whole(ctx context.Context, v *Viewer, u *Upload) (*Upload, error) {
	wholes.Lock()
	defer wholes.Unlock()
	u, err := e.Upload(ctx, v, u.ID)
	if err != nil || u.File != nil {
		return u, err
	}
	if _, err := e.Get(ctx, v, u.object, u.record, []string{"id"}); err != nil {
		return nil, err
	}
	part := e.partOf(u.ID)
	f, err := e.Data.Open(part)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	sum := sha256.New()
	sum.Write(head[:n])
	if _, err := io.Copy(sum, f); err != nil {
		return nil, err
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	got := &FileInfo{Record: u.record, Name: u.name, Size: u.Size, Type: mediaOf(head[:n]), At: e.Stamp(), sha: hex.EncodeToString(sum.Sum(nil))}
	got.Inline = Inline(got.Type)
	err = e.putOn(ctx, v, u.object, got, part, u.draft, func(w *Work) error {
		return CmpErr(w.pictured(got, u.of), w.Exec(`UPDATE upload SET file_id = ?, picture = NULL WHERE id = ?`, got.ID, u.ID))
	})
	u.File = got
	return u, err
}

func (e *Engine) DropUpload(ctx context.Context, v *Viewer, id string) error {
	wholes.Lock()
	defer wholes.Unlock()
	if u, err := e.Upload(ctx, v, id); err != nil || u.File != nil {
		return err
	}
	return e.letGoOf(ctx, id)
}
