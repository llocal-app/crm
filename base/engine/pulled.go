package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/llocal-app/crm/base/bundle"
)

// What a pull has brought so far, beside its rows: files, and how the app is to be set up.

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

func pulledFile(run int64, name string) string {
	return path.Join("import", fmt.Sprintf("%d.files", run), unsafeName.ReplaceAllString(name, "_"))
}

func (p *Pulling) KeepFile(name string, body []byte) (string, error) {
	dir := path.Dir(pulledFile(p.r.ID, name))
	if err := p.e.Data.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	f, err := p.e.Data.OpenFile(pulledFile(p.r.ID, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	_, err = f.Write(body)
	return path.Base(pulledFile(p.r.ID, name)), CmpErr(err, f.Close())
}

type pulled struct {
	e   *Engine
	run int64
}

func (f pulled) File(name string) (io.ReadCloser, int64, error) {
	r, err := f.e.Data.Open(pulledFile(f.run, name))
	if err != nil {
		return nil, 0, err
	}
	info, err := r.Stat()
	if err != nil || !info.Mode().IsRegular() {
		r.Close()
		return nil, 0, CmpErr(err, errors.New("not a file"))
	}
	return r, info.Size(), nil
}

func (e *Engine) dropPulled(id int64) {
	dir := path.Dir(pulledFile(id, "x"))
	d, err := e.Data.Open(dir)
	if err != nil {
		return
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	for _, n := range names {
		e.Data.Remove(path.Join(dir, n))
	}
	e.Data.Remove(dir)
}

// A page is many calls, and one of them told to wait cuts it off. What the others were answered is kept, so that the page
// goes on from there instead of asking it all again.
func (p *Pulling) answered(ctx context.Context) error {
	p.answers = map[string][]byte{}
	return Each(ctx, p.Staged, `SELECT asked, answer FROM import_answer`, nil, func(rows *sql.Rows) error {
		var asked string
		var answer []byte
		err := rows.Scan(&asked, &answer)
		p.answers[asked] = answer
		return err
	})
}

func (p *Pulling) keepAnswers(ctx context.Context) error {
	tx, err := p.Staged.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for asked, answer := range p.answers {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO import_answer (asked, answer) VALUES (?, ?)`, asked, answer); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (p *Pulling) forgetAnswers(ctx context.Context) error {
	clear(p.answers)
	_, err := p.Staged.ExecContext(ctx, `DELETE FROM import_answer`)
	return err
}

// Setup brings a row of Setup, as setup/ of a bundle has it. One with an id it brought before takes that one's place. A
// later pull brings none: how the app is set up was settled with the first, and may have been changed here since.
func (p *Pulling) Setup(table string, row map[string]any) {
	if p.Since == "" {
		p.setup = append(p.setup, setupRow{table, row})
	}
}

type setupRow struct {
	table string
	row   map[string]any
}

func (p *Pulling) keepSetup(ctx context.Context) error {
	for _, s := range p.setup {
		raw, err := json.Marshal(s.row)
		if err != nil {
			return err
		}
		key := TextOf(s.row["id"])
		if key == "" {
			key = string(raw)
		}
		if _, err := p.Staged.ExecContext(ctx, `INSERT INTO import_setup (tbl, key, content) VALUES (?, ?, ?) ON CONFLICT (tbl, key) DO UPDATE SET content = excluded.content`, s.table, key, string(raw)); err != nil {
			return err
		}
	}
	p.setup = nil
	return nil
}

// Amend changes a line brought before. One that isn't there is let be.
func (p *Pulling) Amend(ctx context.Context, object, id string, change func(*bundle.Line)) error {
	var content string
	if err := p.Staged.QueryRowContext(ctx, `SELECT content FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&content); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	var l bundle.Line
	if err := Unstage(content, &l); err != nil {
		return err
	}
	change(&l)
	raw, _ := json.Marshal(l)
	_, err := p.Staged.ExecContext(ctx, `UPDATE import_row SET content = ? WHERE source_object = ? AND source_id = ?`, string(raw), object, id)
	return err
}

type setups interface {
	SetupRows(table string, from int64, each func(n int64, row map[string]any) error) error
}

func (e *Engine) setups(r *ImportRun) (setups, func(), error) {
	if r.Conn != 0 {
		return pulled{e, r.ID}, func() {}, nil
	}
	_, b, done, err := e.source(r)
	return b, done, err
}

func (f pulled) SetupRows(table string, from int64, each func(n int64, row map[string]any) error) error {
	db, err := f.e.Staging(f.run, false)
	if err != nil {
		return err
	}
	defer db.Close()
	for {
		rows, err := Table(context.Background(), db, `SELECT content FROM import_setup WHERE tbl = ? ORDER BY id LIMIT 200 OFFSET ?`, table, from-1)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, r := range rows {
			row, said := map[string]any{}, json.NewDecoder(strings.NewReader(Str(r["content"])))
			said.UseNumber()
			if err := said.Decode(&row); err != nil {
				return err
			}
			if err := each(from, row); err != nil {
				return err
			}
			from++
		}
	}
}
