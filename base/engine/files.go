package engine

import (
	"bufio"
	"cmp"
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
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
)

// FileMost is the most a file that comes whole may be, by mail or with a form. What a person adds is held to the company's own.
const FileMost = 25 << 20

// spared is room no file takes, so that there is always some to write in.
const spared = 32 << 20

func (e *Engine) mostFile() int64 { return e.Catalog().Company.LargestFile << 20 }

var errEmpty = Refusing(400, i18n.T("file.empty", "That file is empty."))

// fits says why a file this large isn't taken: the company lets none be so large, or there is no room for it.
func (e *Engine) fits(size, room int64) error {
	switch most := e.mostFile(); {
	case size > most:
		return Refusing(413, i18n.T("file.over", "That file is over {n} MB, the most {app} keeps. Pick a smaller one.", "n", most>>20))
	case size > room:
		return cramped(room)
	}
	return nil
}

func cramped(room int64) error {
	return Refusing(413, i18n.T("file.room", "That file doesn’t fit: there’s room for {room} more here. Ask an Admin to make some, or to move {app} to a larger plan at llocal.", "room", Bytes(room)))
}

// sparing writes until only what is spared is left of the disk, however many files come at once.
type sparing struct {
	e  *Engine
	to io.Writer
}

func (s sparing) Write(some []byte) (int, error) {
	if free, err := s.e.Free(); err != nil {
		return 0, err
	} else if room := free - spared; int64(len(some)) > room {
		return 0, cramped(max(room, 0))
	}
	return s.to.Write(some)
}

var Filing sync.Mutex

type FileInfo struct {
	ID     int64  `json:"id"`
	Record int64  `json:"record_id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Type   string `json:"media_type"`
	At     string `json:"created_at"`
	By     any    `json:"created_by"`
	ByName any    `json:"created_by.name"`
	Inline bool   `json:"is_inline"`
	// Picture is what is known of one that is a picture and was added by a page.
	Picture *Picture `json:"picture,omitempty"`
	sha     string
}

func fileSQL() string {
	return `SELECT f.id, f.record_id, f.name, f.size, f.media_type, f.created_at, f.created_by, ` + wrote("f") + `, f.sha256, p.width, p.height, p.moves`
}

const fileFrom = ` FROM file f LEFT JOIN _user u ON u.id = f.created_by LEFT JOIN picture p ON p.file_id = f.id`

func fileIn(row interface{ Scan(...any) error }, more ...any) (f FileInfo, err error) {
	var width, height sql.NullInt64
	var moves sql.NullBool
	err = row.Scan(append([]any{&f.ID, &f.Record, &f.Name, &f.Size, &f.Type, &f.At, &f.By, &f.ByName, &f.sha, &width, &height, &moves}, more...)...)
	if f.Inline = Inline(f.Type); width.Valid {
		f.Picture = &Picture{Width: int(width.Int64), Height: int(height.Int64), Moves: moves.Bool}
	}
	return f, err
}

// Only these are ever drawn in a page: none of them can hold a script.
var inline = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "video/mp4", "video/webm", "video/quicktime"}

const pictures = 4

func Inline(kind string) bool { return slices.Contains(inline, kind) }

// Sound says that a page plays the file, and draws nothing of it.
func Sound(kind string) bool { return strings.HasPrefix(kind, "audio/") }

func mediaOf(head []byte) string {
	at := func(from int, says string) bool { return len(head) >= from && strings.HasPrefix(string(head[from:]), says) }
	kind, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	switch {
	case at(4, "ftypqt"):
		return "video/quicktime"
	case at(4, "ftypM4A"):
		return "audio/mp4"
	case at(0, "fLaC"):
		return "audio/flac"
	case kind == "application/ogg":
		return "audio/ogg"
	case at(0, "\xff") && len(head) > 1 && head[1]&0xe6 == 0xe2:
		return "audio/mpeg"
	}
	return kind
}

func (e *Engine) OpenFile(f *FileInfo) (io.ReadCloser, error) { return e.Data.Open(e.stored(f.sha)) }

func (e *Engine) stored(sha string) string { return path.Join(e.App, sha[:2], sha) }

// AddFile puts a file on a record, with what is known of it where it is a picture.
func (e *Engine) AddFile(ctx context.Context, v *Viewer, object string, id int64, name string, body io.Reader, of ...*Picture) (*FileInfo, error) {
	return e.addFile(ctx, v, object, id, name, body, false, of)
}

// DraftFile adds a file to something being written: only whoever adds it sees it until that is saved.
func (e *Engine) DraftFile(ctx context.Context, v *Viewer, object string, id int64, name string, body io.Reader, of ...*Picture) (*FileInfo, error) {
	return e.addFile(ctx, v, object, id, name, body, true, of)
}

func (e *Engine) addFile(ctx context.Context, v *Viewer, object string, id int64, name string, body io.Reader, draft bool, of []*Picture) (*FileInfo, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	if err := e.Write(ctx, v, func(w *Work) error { return w.attaches(id, draft) }); err != nil {
		return nil, err
	}
	got, part, err := e.StageFile(ctx, name, body)
	if part != "" {
		defer e.Data.Remove(part)
	}
	if err != nil {
		return nil, err
	}
	got.Record = id
	return got, e.putOn(ctx, v, object, got, part, draft, func(w *Work) error {
		for _, p := range of {
			if err := w.Pictured(got, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// putOn keeps what was staged and puts it on its record, with what else is to be true once it is.
func (e *Engine) putOn(ctx context.Context, v *Viewer, object string, got *FileInfo, part string, draft bool, also func(*Work) error) error {
	Filing.Lock()
	defer Filing.Unlock()
	if err := e.KeepFile(got, part); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.attaches(got.Record, draft); err != nil {
			return err
		}
		if err := w.File(got, 0); err != nil {
			return err
		}
		if err := w.scoped("file", got.ID, ToMake, i18n.T("file.cant_add", "You can't add files here.")); err != nil {
			return err
		}
		if draft {
			if err := w.Exec(`UPDATE file SET is_draft = 1 WHERE id = ?`, got.ID); err != nil {
				return err
			}
		}
		got.By, got.ByName = w.Me(), v.Name
		if err := also(w); err != nil || draft {
			return err
		}
		w.Events = append(w.Events, Event{Object: object, ID: got.Record})
		return w.filedAs(got, true)
	})
}

// addsFiles says whether an app lets them put a file on the record, before there is one to ask about.
func (e *Engine) addsFiles(ctx context.Context, q Queryer, v *Viewer, record int64) (yes bool, err error) {
	scope := e.scoped["file"]
	if scope == nil {
		return true, nil
	}
	c := e.Catalog()
	cond := orEvery(scope(e.Select(c, v, c.ByName["record"], false), "x", ToMake))
	err = q.QueryRowContext(ctx, `SELECT coalesce(`+cond+`, 0) FROM (SELECT ? AS record_id) x`, record).Scan(&yes)
	return yes, err
}

// attaches refuses whoever may put no file on a record. Where an app doesn't say who may, that is whoever may change it; what
// is drafted for something said there takes no more than saying it does.
func (w *Work) attaches(record int64, draft bool) error {
	o, err := w.Readable(record)
	if err == nil {
		err = w.guarded(record)
	}
	if err != nil {
		return err
	}
	may, err := w.e.addsFiles(w.Ctx, w.Tx, w.V, record)
	if err == nil && w.e.scoped["file"] == nil && !draft {
		var row map[string]any
		row, err = w.Row(o, record, string(ToChange), "id")
		may = row != nil
	}
	if err == nil && !may {
		err = Refusing(403, i18n.T("file.cant_add", "You can't add files here."))
	}
	return err
}

func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	if name = strings.TrimSpace(name); name == "" || name == "." {
		name = "file"
	}
	return strings.ToValidUTF8(Cut(name, 255), "")
}

func (e *Engine) StageFile(ctx context.Context, name string, body io.Reader) (*FileInfo, string, error) {
	room, err := e.room(ctx, "")
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), e.App), 0o755); err != nil {
		return nil, "", err
	}
	part := path.Join(e.App, strings.ToLower(rand.Text())+".part")
	var to io.Writer = io.Discard
	done := func() error { return nil }
	if from, here := body.(*os.File); here && os.Link(from.Name(), filepath.Join(e.Data.Name(), part)) == nil {
		// One a move left on this disk takes no more of it.
		room = e.mostFile()
	} else {
		f, err := e.Data.OpenFile(part, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, "", err
		}
		to, done = sparing{e, f}, func() error { return CmpErr(f.Sync(), f.Close()) }
	}
	in := bufio.NewReader(io.LimitReader(body, min(e.mostFile(), room)+1))
	head, _ := in.Peek(512)
	kind := mediaOf(head)
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(to, sum), in)
	err = CmpErr(err, done())
	switch {
	case err != nil:
		return nil, part, full(err)
	case size == 0:
		return nil, part, errEmpty
	}
	if err := e.fits(size, room); err != nil {
		return nil, part, err
	}
	return &FileInfo{Name: fileName(name), Size: size, Type: kind, At: e.Stamp(), Inline: Inline(kind), sha: hex.EncodeToString(sum.Sum(nil))}, part, nil
}

func (e *Engine) KeepFile(got *FileInfo, part string) error {
	root := e.Data.Name()
	if err := os.MkdirAll(filepath.Join(root, e.App, got.sha[:2]), 0o755); err != nil {
		return err
	}
	if _, err := e.Data.Stat(e.stored(got.sha)); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(filepath.Join(root, part), filepath.Join(root, e.stored(got.sha)))
	} else {
		return err
	}
}

// Filed is told of a file put on a record, and of one taken off it.
func (e *Engine) Filed(step func(w *Work, f *FileInfo, added bool) error) {
	e.filed = append(e.filed, step)
}

func (w *Work) filedAs(f *FileInfo, added bool) error {
	for _, step := range w.e.filed {
		if err := step(w, f, added); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) File(got *FileInfo, item int64) error {
	var with any
	if item != 0 {
		with = item
	}
	return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO file (id, record_id, item_id, name, sha256, size, media_type, created_at, created_by, created_through) VALUES (`+fileID+`, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		w.e.Now().UnixMilli(), got.Record, with, got.Name, got.sha, got.Size, got.Type, w.Now, w.Me(), w.Through()).Scan(&got.ID)
}

// fileID follows the clock, so that the number of a file that is gone is never another's: a page keeps what it had of one.
const fileID = `(SELECT max(coalesce(max(id), 0) + 1, ?) FROM file)`

func (w *Work) CopyFiles(from, to int64) (map[int64]int64, error) {
	copied := map[int64]int64{}
	files, err := w.IDs(`SELECT f.id FROM file f LEFT JOIN item i ON i.id = f.item_id LEFT JOIN conversation c ON c.id = i.conversation_id
		WHERE f.record_id = ? AND f.is_draft = 0 AND (f.item_id IS NULL OR c.audience IS NULL AND c.private_user_id IS NULL) ORDER BY f.id`, from)
	for _, id := range files {
		if err != nil {
			break
		}
		copied[id], err = w.CopyFile(id, to)
	}
	return copied, err
}

// CopyFile puts a file on another record too, by a number of its own; its bytes are kept once. Whoever has it done asks first who may.
func (w *Work) CopyFile(id, to int64) (made int64, err error) {
	if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO file (id, record_id, name, sha256, size, media_type, created_at, created_by, created_through)
		SELECT `+fileID+`, ?, name, sha256, size, media_type, ?, ?, ? FROM file WHERE id = ? RETURNING id`, w.e.Now().UnixMilli(), to, w.Now, w.Me(), w.Through(), id).Scan(&made); err != nil {
		return 0, err
	}
	return made, w.Exec(`INSERT INTO picture (file_id, width, height, moves, media_type, sha256, start, size, small) SELECT ?, width, height, moves, media_type, sha256, start, size, small FROM picture WHERE file_id = ?`, made, id)
}

func (e *Engine) FilesSQL(v *Viewer) string {
	return fileSQL() + fileFrom + `
		WHERE f.record_id = ? AND f.is_draft = 0 AND ` + e.ofFile(v) + ` ORDER BY f.id DESC LIMIT 200`
}

func (e *Engine) ofFile(v *Viewer) string {
	c := e.Catalog()
	return e.Select(c, v, c.ByName["record"], false).ofFile()
}

func (s *Select) ofFile() string {
	return s.ofBoth(func() string {
		return fmt.Sprintf(`(f.item_id IS NULL OR (SELECT %s FROM item fi JOIN conversation fc ON fc.id = fi.conversation_id WHERE fi.id = f.item_id))`, s.audience("fc"))
	})
}

func (e *Engine) Files(ctx context.Context, v *Viewer, object string, id int64) ([]FileInfo, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	out := []FileInfo{}
	err := Each(ctx, e.db, e.FilesSQL(v), []any{id}, func(rows *sql.Rows) error {
		f, err := fileIn(rows)
		out = append(out, f)
		return err
	})
	return out, err
}

// FilesAsked is which files of many records to list: those whose name has the words, in an order, a page of them.
type FilesAsked struct {
	Words string
	Sort  string
	From  int
}

const filesShown = 60

// FilesOn are the files on every record a query finds, as far as the viewer reads what each came with, and how many there are.
func (e *Engine) FilesOn(ctx context.Context, v *Viewer, q Query, asked FilesAsked) (files []FileInfo, count int, err error) {
	s, err := e.Prepare(e.Catalog(), v, &q)
	if err != nil {
		return nil, 0, err
	}
	heard, named := s.ofFile(), ""
	if asked.Words != "" {
		named = " AND instr(lower(f.name), lower(" + s.Arg(asked.Words) + ")) > 0"
	}
	by, up := strings.CutPrefix(cmp.Or(asked.Sort, "-created_at"), "-")
	order := map[string]string{"name": "f.name COLLATE NOCASE", "size": "f.size", "created_at": "f.id"}[by]
	if order == "" {
		return nil, 0, RefusingOn("sort", i18n.T("file.sort", "Files are sorted by name, size or created_at, or the other way with a - before it."))
	}
	if up {
		order += " DESC"
	}
	found, args := s.SQL("r.id", "")
	files = []FileInfo{}
	return files, count, Each(ctx, e.db, fileSQL()+`, count(*) OVER ()`+fileFrom+`
		WHERE f.record_id IN (`+found+`) AND f.is_draft = 0 AND `+heard+named+` ORDER BY `+order+fmt.Sprintf(` LIMIT %d OFFSET %d`, filesShown, asked.From), args, func(rows *sql.Rows) error {
		f, err := fileIn(rows, &count)
		files = append(files, f)
		return err
	})
}

func (e *Engine) File(ctx context.Context, v *Viewer, id int64) (*FileInfo, *os.File, error) {
	f, err := e.fileFor(ctx, v, id)
	if err != nil {
		return nil, nil, err
	}
	bytes, err := e.Data.Open(e.stored(f.sha))
	return f, bytes, err
}

func (e *Engine) fileFor(ctx context.Context, v *Viewer, id int64) (*FileInfo, error) {
	f, object, err := e.FileRow(ctx, e.db, id)
	if err != nil {
		return nil, err
	}
	if err := e.heardFile(ctx, e.db, v, id); err != nil {
		return nil, err
	}
	if err := e.IsRecord(ctx, v, object, f.Record); err != nil {
		var refusal *Error
		if errors.As(err, &refusal) {
			err = Refusing(404, i18n.T("file.none", "There's no such file, or it isn't yours to see."))
		}
		return nil, err
	}
	return f, nil
}

func (e *Engine) heardFile(ctx context.Context, q Queryer, v *Viewer, id int64) error {
	var hers bool
	err := q.QueryRowContext(ctx, `SELECT (f.is_draft = 0 OR f.created_by = ?) AND `+e.ofFile(v)+` FROM file f WHERE f.id = ?`, v.Self(), id).Scan(&hers)
	if err == nil && !hers {
		err = Refusing(404, i18n.T("file.none", "There's no such file, or it isn't yours to see."))
	}
	return err
}

func (e *Engine) FileRow(ctx context.Context, q Queryer, id int64) (*FileInfo, string, error) {
	var kind int64
	f, err := fileIn(q.QueryRowContext(ctx, fileSQL()+`, r.object_id`+fileFrom+` JOIN record r ON r.id = f.record_id WHERE f.id = ?`, id), &kind)
	if err == sql.ErrNoRows {
		return nil, "", Refusing(404, i18n.T("file.none", "There's no such file, or it isn't yours to see."))
	}
	return &f, e.Catalog().ByID[kind].Name, err
}

func (e *Engine) RemoveFile(ctx context.Context, v *Viewer, id int64) error {
	var sha string
	err := e.Write(ctx, v, func(w *Work) (err error) {
		sha, err = w.RemoveFile(id)
		return err
	})
	if err != nil {
		return err
	}
	return e.DropFiles(ctx, sha)
}

// RemoveFile takes a file off its record. Its bytes, whose name it gives, go once the write is done, or with the next sweep.
func (w *Work) RemoveFile(id int64) (sha string, err error) {
	f, object, err := w.e.FileRow(w.Ctx, w.Tx, id)
	if err != nil {
		return "", err
	}
	if err := w.e.heardFile(w.Ctx, w.Tx, w.V, id); err != nil {
		return "", err
	}
	if w.e.scoped["file"] != nil {
		if _, err = w.Readable(f.Record); err == nil {
			err = w.scoped("file", id, ToDelete, i18n.T("file.cant_remove", "You can't remove this file."))
		}
	} else if me := w.V.Self(); me != 0 && f.By == me {
		_, err = w.Readable(f.Record)
	} else {
		_, _, err = w.Mine(object, f.Record)
	}
	var refusal *Error
	if errors.As(err, &refusal) && refusal.Status == 404 {
		return "", Refusing(404, i18n.T("file.none", "There's no such file, or it isn't yours to see."))
	} else if err = CmpErr(err, w.guarded(f.Record)); err != nil {
		return "", err
	}
	w.Events = append(w.Events, Event{Object: object, ID: f.Record})
	// One that never was on the record, or came with words kept to some, goes unsaid.
	var unsaid bool
	if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM file WHERE id = ? RETURNING is_draft OR EXISTS (SELECT 1 FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = item_id AND (c.audience IS NOT NULL OR c.private_user_id IS NOT NULL))`, id).Scan(&unsaid); err != nil || unsaid {
		return f.sha, err
	}
	return f.sha, w.filedAs(f, false)
}

func (e *Engine) DropFiles(ctx context.Context, shas ...string) error {
	Filing.Lock()
	defer Filing.Unlock()
	for _, sha := range shas {
		if named, err := e.named(ctx, sha); err != nil {
			return err
		} else if named {
			continue
		}
		if err := e.Data.Remove(e.stored(sha)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// named says whether anything still goes by what is stored under a name.
func (e *Engine) named(ctx context.Context, stored string) (yes bool, err error) {
	return yes, e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file WHERE sha256 = ?1) OR EXISTS (SELECT 1 FROM picture WHERE sha256 = ?1)
		OR EXISTS (SELECT 1 FROM emoji WHERE ?1 IN (sha256, still)) OR EXISTS (SELECT 1 FROM upload WHERE ?1 = id || '.part')`, stored).Scan(&yes)
}

func (e *Engine) sweepFiles(ctx context.Context, j *Job) error {
	until := time.Now().Add(Slice)
	if err := CmpErr(e.dropStale(ctx), e.gatherSmalls(ctx, until)); err != nil {
		return err
	}
	for ; j.Progress["dir"] < 257 && time.Now().Before(until); j.Progress["dir"]++ {
		dir := e.App
		if n := j.Progress["dir"]; n > 0 {
			dir = path.Join(e.App, fmt.Sprintf("%02x", n-1))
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
			named, err := e.named(ctx, entry.Name())
			if err != nil {
				Filing.Unlock()
				return err
			}
			if !named {
				e.Data.Remove(path.Join(dir, entry.Name()))
			}
		}
		Filing.Unlock()
	}
	if j.Progress["dir"] == 257 {
		if _, err := e.db.ExecContext(ctx, `DELETE FROM file WHERE is_draft = 1 AND created_at < ?`, e.Now().AddDate(0, 0, -30).UTC().Format(Stamp)); err != nil {
			return err
		}
		j.Progress["dir"], j.Next = 0, e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return nil
}

type Storage struct {
	Database        int64   `json:"database_bytes"`
	Files           int64   `json:"files_bytes"`
	Count           int64   `json:"files"`
	Room            int64   `json:"room_bytes"`
	Objects         []Holds `json:"objects"`
	MailPerThousand int64   `json:"mail_per_thousand_bytes"`
	Mail            int64   `json:"mail"`
}

const mailPerThousand = 2_300_000

type Holds struct {
	Object string `json:"object"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
}

func (e *Engine) Storage(ctx context.Context, v *Viewer) (*Storage, error) {
	if v == nil || !v.Admin {
		return nil, Refusing(403, i18n.T("storage.admin", "Only an Admin sees what {app} takes on disk."))
	}
	var s Storage
	var page int64
	err := e.db.QueryRowContext(ctx, `SELECT (SELECT page_count FROM pragma_page_count()) - (SELECT freelist_count FROM pragma_freelist_count()),
		(SELECT page_size FROM pragma_page_size()), (SELECT coalesce(sum(size), 0) FROM (SELECT max(size) AS size FROM file GROUP BY sha256)) + (SELECT coalesce(sum(size), 0) FROM picture WHERE sha256 IS NOT NULL),
		(SELECT count(*) FROM file), (SELECT count(*) FROM item WHERE kind = 'email')`).Scan(&s.Database, &page, &s.Files, &s.Count, &s.Mail)
	s.MailPerThousand = mailPerThousand
	s.Database *= page
	if err == nil {
		s.Room, err = e.Disk()
	}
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
	for i, h := range s.Objects {
		if e.forAll[h.Object] && err == nil {
			var seen *Totals
			if seen, err = e.Totals(ctx, v, Query{Object: h.Object, Every: true}, nil, ""); err == nil {
				s.Objects[i].Count = seen.Count
			}
		}
	}
	slices.SortStableFunc(s.Objects, func(a, b Holds) int { return cmp.Compare(b.Count, a.Count) })
	return &s, err
}
