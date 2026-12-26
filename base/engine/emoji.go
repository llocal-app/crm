package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/i18n"
)

// Emoji is one of the company's own: a picture, or what else it is a name for, 🎉 or :party:.
type Emoji struct {
	Name    string `json:"name"`
	Means   string `json:"means,omitempty"`
	Picture string `json:"picture,omitempty"` // where it is, for good: another picture has another address
	Still   string `json:"still,omitempty"`   // the same, for whoever asked for less motion
	At      string `json:"created_at"`
	By      any    `json:"created_by"`
	ByName  any    `json:"created_by.name"`
}

type NewEmoji struct {
	Name    string `json:"name"`
	Means   string `json:"means"`
	Picture []byte `json:"picture"`
	Still   []byte `json:"still"`
}

const emojiMost = 128 << 10

var emojiName = regexp.MustCompile(`^[\pL\pN_+'-]{1,100}$`)

func (e *Engine) Emoji(ctx context.Context) ([]Emoji, error) {
	out := []Emoji{}
	return out, Each(ctx, e.db, `SELECT e.id, e.name, coalesce(e.means, ''), coalesce(e.sha256, ''), coalesce(e.still, ''), e.created_at, e.created_by, u.name FROM emoji e LEFT JOIN _user u ON u.id = e.created_by ORDER BY e.name`, nil, func(rows *sql.Rows) error {
		var one Emoji
		var id int64
		err := rows.Scan(&id, &one.Name, &one.Means, &one.Picture, &one.Still, &one.At, &one.By, &one.ByName)
		for still, sha := range map[string]*string{"": &one.Picture, "&still": &one.Still} {
			if *sha != "" {
				*sha = fmt.Sprintf("/api/emoji/%d?v=%.12s%s", id, *sha, still)
			}
		}
		out = append(out, one)
		return err
	})
}

func (e *Engine) EmojiFile(ctx context.Context, id int64, still bool) (*os.File, string, error) {
	var sha string
	err := e.db.QueryRowContext(ctx, `SELECT coalesce(iif(?, still, NULL), sha256, '') FROM emoji WHERE id = ?`, still, id).Scan(&sha)
	if err == sql.ErrNoRows || err == nil && sha == "" {
		return nil, "", Refusing(404, i18n.T("emoji.none", "There’s no such emoji here."))
	} else if err != nil {
		return nil, "", err
	}
	f, err := e.Data.Open(e.stored(sha))
	if err != nil {
		return nil, "", err
	}
	head := make([]byte, 512)
	n, _ := f.ReadAt(head, 0)
	return f, mediaOf(head[:n]), nil
}

// EmojiBy says who of those who may add an emoji doesn't after all, as somebody from outside. An Admin always may.
func (e *Engine) EmojiBy(may func(*Viewer) bool) { e.emojiBy = may }

func (e *Engine) MayAddEmoji(v *Viewer) bool {
	return v.Self() != 0 && (v.Admin || e.Catalog().Company.EmojiOpen && (e.emojiBy == nil || e.emojiBy(v)))
}

func (e *Engine) AddEmoji(ctx context.Context, v *Viewer, in NewEmoji) error {
	name := strings.ToLower(strings.Trim(in.Name, ": "))
	switch {
	case !e.MayAddEmoji(v):
		return Refusing(403, i18n.T("emoji.may", "An Admin adds emoji here."))
	case !emojiName.MatchString(name):
		return RefusingOn("name", i18n.T("emoji.name", "A name is letters, numbers, - and _, like ship-it."))
	case (in.Means == "") == (len(in.Picture) == 0):
		return Refusing(400, i18n.T("emoji.what", "Give it a picture, or say which emoji it is another name for."))
	}
	var means any
	if in.Means != "" {
		of, err := e.Face(ctx, in.Means)
		if err != nil {
			return RefusingOn("means", i18n.T("emoji.means", "It is another name for one emoji, like 🎉, or for one of your own, like :party:."))
		}
		means = of
	}
	return e.keepingEmoji(ctx, in.Picture, in.Still, func(picture, still any) error {
		return e.Write(ctx, v, func(w *Work) error {
			res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO emoji (name, means, sha256, still, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, name, means, picture, still, w.Now, w.Me())
			if err != nil {
				return err
			} else if n, _ := res.RowsAffected(); n == 0 {
				return RefusingOn("name", i18n.T("emoji.taken", "There’s a :{name}: already.", "name", name))
			}
			w.Events = append(w.Events, Event{Object: "emoji"})
			return w.Audit("emoji", "made", name, map[string]any{"means": means})
		})
	})
}

// keepingEmoji stores a picture, and the one that stands still, and has what names them written before any other is let go.
func (e *Engine) keepingEmoji(ctx context.Context, picture, still []byte, write func(picture, still any) error) error {
	var staged [2]*FileInfo
	var parts [2]string
	var shas [2]any
	for i, one := range [][]byte{picture, still} {
		if len(one) == 0 {
			continue
		}
		if len(one) > emojiMost || !slices.Contains(inline[:pictures], mediaOf(one)) {
			return RefusingOn("picture", i18n.T("emoji.picture", "Its picture is a PNG, a JPEG, a GIF or a WebP of {n} KB at most.", "n", emojiMost>>10))
		}
		var err error
		if staged[i], parts[i], err = e.StageFile(ctx, "emoji", bytes.NewReader(one)); parts[i] != "" {
			defer e.Data.Remove(parts[i])
		}
		if err != nil {
			return err
		}
	}
	Filing.Lock()
	defer Filing.Unlock()
	for i, got := range staged {
		if got != nil {
			if err := e.KeepFile(got, parts[i]); err != nil {
				return err
			}
			shas[i] = got.sha
		}
	}
	return write(shas[0], shas[1])
}

// RemoveEmoji takes one away, with its other names. Where it was used its name is left.
func (e *Engine) RemoveEmoji(ctx context.Context, v *Viewer, name string) error {
	var shas []string
	err := e.Write(ctx, v, func(w *Work) error {
		var by sql.NullInt64
		var sha, still sql.NullString
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT created_by, sha256, still FROM emoji WHERE name = ?`, name).Scan(&by, &sha, &still)
		if err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("emoji.none", "There’s no such emoji here.")))
		} else if v.Self() == 0 || !v.Admin && by.Int64 != v.Self() {
			return Refusing(403, i18n.T("emoji.whose", "Whoever added it takes it away, or an Admin."))
		}
		for _, one := range []sql.NullString{sha, still} {
			if one.Valid {
				shas = append(shas, one.String)
			}
		}
		w.Events = append(w.Events, Event{Object: "emoji"})
		return CmpErr(w.Exec(`DELETE FROM emoji WHERE name = ? OR means = ?`, name, ":"+name+":"), w.Audit("emoji", "removed", name, nil))
	})
	return CmpErr(err, e.DropFiles(ctx, shas...))
}

// Face is an emoji as it is kept, whatever name it goes by here: 🎉, or :party: for one of the company's own.
func (e *Engine) Face(ctx context.Context, said string) (string, error) {
	if n := utf8.RuneCountInString(said); n > 0 && n <= 10 && !strings.ContainsFunc(said, func(r rune) bool {
		return r < 0x80 && r != '#' && r != '*' && !unicode.IsDigit(r) || unicode.IsLetter(r)
	}) {
		return said, nil
	}
	name := strings.Trim(said, ":")
	err := e.Reader(ctx).QueryRowContext(ctx, `SELECT coalesce(means, ':' || name || ':') FROM emoji WHERE name = ?`, name).Scan(&said)
	return said, CmpErr(Ignore(err, sql.ErrNoRows), map[bool]error{true: RefusingOn("emoji", i18n.T("talk.emoji", "React with one emoji."))}[err != nil])
}

// A bundle has the pictures in the rows themselves.
var emojiMoves = SetupTable{Table: "emoji", Lacks: []string{"sha256", "still"},
	Out: func(ctx context.Context, e *Engine, row map[string]any) error {
		var sha, still sql.NullString
		err := e.db.QueryRowContext(ctx, `SELECT sha256, still FROM emoji WHERE id = ?`, row["id"]).Scan(&sha, &still)
		for as, one := range map[string]sql.NullString{"picture": sha, "standing": still} {
			if err == nil && one.Valid {
				row[as], err = e.Data.ReadFile(e.stored(one.String))
			}
		}
		return err
	},
	In: func(ctx context.Context, e *Engine, id int64, row map[string]any) error {
		picture, _ := base64.StdEncoding.DecodeString(Str(row["picture"]))
		still, _ := base64.StdEncoding.DecodeString(Str(row["standing"]))
		err := e.keepingEmoji(ctx, picture, still, func(picture, still any) error {
			_, err := e.db.ExecContext(ctx, `UPDATE emoji SET sha256 = ?, still = ? WHERE id = ? AND sha256 IS NULL AND means IS NULL`, picture, still, id)
			return err
		})
		if refusal := (*Error)(nil); errors.As(err, &refusal) {
			_, err = e.db.ExecContext(ctx, `DELETE FROM emoji WHERE id = ? AND sha256 IS NULL`, id)
		}
		return err
	},
	Fits: func(_ context.Context, _ *Engine, row map[string]any) error {
		if name := Str(row["name"]); !emojiName.MatchString(name) || name != strings.ToLower(name) {
			return Refusing(400, i18n.T("emoji.name", "A name is letters, numbers, - and _, like ship-it."))
		}
		return nil
	},
}
