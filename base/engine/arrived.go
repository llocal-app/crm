package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

// What a line carries beside its fields: who follows the record, and what it went through.

func (l *loader) followed(w *Work, record int64, line bundle.Line) error {
	for _, ref := range line.Followers {
		if user, _, err := l.who(w.Ctx, w.Tx, ref); err != nil {
			return err
		} else if user != 0 {
			if err := w.Exec(`INSERT INTO follower (record_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, record, user); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *loader) lived(w *Work, om *ObjectMap, s *staged, written int64) error {
	if s.state != "made" && s.state != "updated" || s.record == 0 {
		return nil
	}
	if written > 0 && s.state == "made" {
		if err := w.Exec(`DELETE FROM field_history WHERE record_id = ? AND id > ?`, s.record, written); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE record SET updated_at = coalesce(?, created_at) WHERE id = ?`, Moment(s.line.UpdatedAt), s.record); err != nil {
			return err
		}
	}
	return l.past(w, om, s)
}

// past writes what a record went through there. Of one that came before it writes what is new, each change by whoever made
// it and when, in place of what the pull itself wrote of it.
func (l *loader) past(w *Work, om *ObjectMap, s *staged) error {
	o, so := l.c.ByName[om.To], SourceObject(&l.r.Manifest, om.Source)
	later := s.state == "updated"
	var written int64
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce(max(id), 0) FROM field_history`).Scan(&written); err != nil {
		return err
	}
	for _, t := range s.line.History {
		by, waits, err := l.who(w.Ctx, w.Tx, t.By)
		if err != nil {
			return err
		}
		at := Moment(t.At)
		keep := func(field, from, to any) error {
			if later {
				var known bool
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM field_history WHERE record_id = ? AND field_id IS ? AND event = ? AND changed_at = ? AND new_value IS ?)`,
					s.record, field, cmp.Or(t.Event, "changed"), at, to).Scan(&known); err != nil || known {
					return err
				}
				if err := w.Exec(`DELETE FROM field_history WHERE record_id = ? AND field_id IS ? AND id <= ? AND changed_at >= ? AND through = 'import'`,
					s.record, field, written, l.r.StartedAt); err != nil {
					return err
				}
			}
			return w.Exec(`INSERT INTO field_history (record_id, field_id, event, old_value, new_value, changed_at, changed_by, through, source_owner_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				s.record, field, cmp.Or(t.Event, "changed"), from, to, at, NullID(by), Nullable(t.Through), NullID(waits))
		}
		if t.Event != "" && at != nil {
			if err := keep(nil, Nullable(t.From), Nullable(t.To)); err != nil {
				return err
			}
			continue
		}
		sf, fm := bundle.Field{Name: t.Field}, FieldMap{To: t.Field}
		if i := slices.IndexFunc(om.Fields, func(fm FieldMap) bool { return fm.Source == t.Field }); i >= 0 {
			fm = om.Fields[i]
			sf = so.Fields[slices.IndexFunc(so.Fields, func(f bundle.Field) bool { return f.Name == t.Field })]
		}
		if fm.To == "" && workedOut(o, t.Field) {
			fm.To = t.Field
		}
		f := o.byName[fm.To]
		if _, stays := s.stays[fm.To]; f == nil || at == nil || stays {
			continue
		}
		from, err := l.then(w, sf, f, fm, t.From)
		if err != nil {
			return err
		}
		to, err := l.then(w, sf, f, fm, t.To)
		if err != nil {
			return err
		}
		if from == to && f.Type != "long_text" && f.Type != "rich_text" {
			continue
		}
		if err := keep(f.ID, from, to); err != nil {
			return err
		}
	}
	return w.Replay(o.Name, s.record)
}

func (l *loader) then(w *Work, sf bundle.Field, f *Field, fm FieldMap, text string) (any, error) {
	if text = strings.TrimSpace(text); text == "" {
		return nil, nil
	}
	switch {
	case f.Target != nil && f.Target.Name == "user":
		user, _, err := l.who(w.Ctx, w.Tx, text)
		return f.kept(NullID(user)), err
	case f.Type == "lookup" && f.Lookup != "*":
		id, _, err := l.point(w.Ctx, w.Tx, sf, f, text, true)
		return f.kept(NullID(id)), err
	case f.Of != nil:
		ids, _, _, err := l.pointMany(w.Ctx, w.Tx, sf, f, text, true)
		return f.kept(ids), err
	case f.Type == "stage":
		if st := l.c.stageNamed(f.Object.Name, cmp.Or(fm.Values[text], text)); st != nil {
			return f.kept(st.ID), nil
		}
		return nil, nil
	}
	v, err := l.c.shape(f, &fm, text)
	if err == nil && v != nil {
		v, err = l.c.Value(f, v, true)
	}
	if err != nil {
		return nil, nil
	}
	return f.kept(v), nil
}

// Trying is a row in a trial, from which the rows it points at are read as they came.
type Trying struct {
	bundle.Line
	l   *loader
	ctx context.Context
	om  *ObjectMap
}

// To is the row a field points at, nil when it does not come.
func (t *Trying) To(field string) *Trying {
	so := SourceObject(&t.l.r.Manifest, t.om.Source)
	for _, fm := range t.om.Fields {
		id := t.Refs[fm.Source]
		if fm.To != field || id == "" {
			continue
		}
		object := so.Fields[slices.IndexFunc(so.Fields, func(f bundle.Field) bool { return f.Name == fm.Source })].Lookup
		var content string
		err := t.l.stage.QueryRowContext(t.ctx, `SELECT content FROM import_row WHERE state <> 'refused' AND source_object = ?1 AND source_id = coalesce((SELECT source_id FROM import_also WHERE source_object = ?1 AND also = ?2), ?2)`, object, id).Scan(&content)
		to := &Trying{l: t.l, ctx: t.ctx, om: t.l.maps[object]}
		if err == nil && to.om != nil && Unstage(content, &to.Line) == nil {
			return to
		}
	}
	return nil
}

func (l *loader) tried(ctx context.Context, om *ObjectMap, s *staged) {
	if ask := l.e.landings[om.To].Tried; l.dry && ask != nil && s.state != "refused" {
		if why := ask(&Trying{s.line, l, ctx, om}); why != "" {
			s.state, s.note = "refused", why
		}
	}
}

func (l *loader) waits(w *Work, record int64, people map[*Field]int64) error {
	for f, source := range people {
		if err := w.Exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, f.ID, source); err != nil {
			return err
		}
	}
	return nil
}

var foreign = regexp.MustCompile(`\[@((?:[^\]\\]|\\.)*)\]\(mention:([^)\s]*)\)|(!?)\[((?:[^\]\\]|\\.)*)\]\(file:([^)?\s]+)([^)]*)\)|\[((?:[^\]\\]|\\.)*)\]\(mention:record-(\d+)\)`)

func (l *loader) prose(ctx context.Context, q Queryer, text string, filled bool) string {
	return foreign.ReplaceAllStringFunc(text, func(m string) string {
		part := foreign.FindStringSubmatch(m)
		if record := part[8]; record != "" {
			for _, om := range l.order {
				var here int64
				if om.To != "file" && om.To != "activity" && l.stage.QueryRowContext(ctx, `SELECT record_id FROM import_row WHERE source_object = ? AND source_id = ? AND state IN ('made', 'updated', 'unchanged', 'merged')`, om.Source, record).Scan(&here) == nil && here != 0 {
					return fmt.Sprintf("[%s](mention:record-%d)", part[7], here)
				}
			}
			return part[7]
		}
		if !strings.HasPrefix(m, "[@") {
			if file := int64(0); filled {
				l.stage.QueryRowContext(ctx, `SELECT coalesce(record_id, 0) FROM import_row WHERE source_object = ? AND source_id = ? AND state IN ('made', 'unchanged')`, l.files(), part[5]).Scan(&file)
				if file != 0 {
					return fmt.Sprintf("%s[%s](file:%d%s)", part[3], part[4], file, part[6])
				}
			}
			return part[4]
		}
		called, here := part[1], ""
		if name, ok := l.teamThere(part[2]); ok {
			var team int64
			if called = name; q.QueryRowContext(ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE AND gone_at IS NULL`, name).Scan(&team) == nil {
				here = fmt.Sprint("team-", team)
			}
		} else if user := l.users[part[2]]; user != 0 {
			here = fmt.Sprint(user)
		}
		for _, u := range l.r.Manifest.Users {
			if called == "" && u.ID == part[2] {
				called = u.Name
			}
		}
		return fmt.Sprintf("[@%s](mention:%s)", cmp.Or(called, part[2]), here)
	})
}

func (l *loader) files() string {
	for _, om := range l.order {
		if om.To == "file" {
			return om.Source
		}
	}
	return ""
}

func (l *loader) filled(ctx context.Context, om *ObjectMap, rows []staged) error {
	return l.e.Write(ctx, importer(), func(w *Work) error {
		for i := range rows {
			s := &rows[i]
			if s.done = true; s.record == 0 {
				continue
			}
			var changed map[string]any
			json.Unmarshal([]byte(s.changed), &changed)
			for _, fm := range om.Fields {
				text := TextOf(s.line.Fields[fm.Source])
				f := target(l.c, om.To, fm.To)
				if f == nil || !strings.Contains(text, "](file:") && !strings.Contains(text, "](mention:record-") || s.state == "updated" && om.To != "activity" && changed[f.Name] == nil {
					continue
				}
				words, err := w.Reads(Prose(l.prose(w.Ctx, w.Tx, text, true)))
				if err != nil {
					return err
				}
				if om.To == "activity" && f.Name == "body" {
					err = w.Exec(`UPDATE item SET doc = ? WHERE id = ?`, words.Doc, s.record)
				} else if f.Type == "rich_text" {
					doc := document(words.Node)
					if err := w.Exec(`UPDATE external_ref SET loaded = json_set(loaded, '$.' || ?, ?) WHERE ref = ? AND loaded IS NOT NULL`, f.Name, sumOf(doc), l.key(om.Source, s.source)); err != nil {
						return err
					}
					err = w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(f.Object.Table), Ident(f.Column)), doc, s.record)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (e *Engine) saidTo(ctx context.Context, audience string) (string, error) {
	kind, id, _ := strings.Cut(audience, ":")
	for _, a := range e.audiences {
		if a.Kind == kind {
			var name string
			err := e.db.QueryRowContext(ctx, `SELECT name FROM (`+a.Named+`) WHERE id = ?`, id).Scan(&name)
			return kind + ":" + name, Ignore(err, sql.ErrNoRows)
		}
	}
	return audience, nil
}

func (l *loader) keptTo(w *Work, said string) (audience any, refused string, err error) {
	if said == "" {
		return nil, "", nil
	}
	kind, name, _ := strings.Cut(said, ":")
	what := i18n.T("audience.unknown", "Kept to some")
	for _, a := range l.e.audiences {
		if a.Kind != kind {
			continue
		}
		var id string
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM (`+a.Named+`) WHERE name = ? COLLATE NOCASE`, name).Scan(&id)
		if err == nil {
			return kind + ":" + id, "", nil
		} else if err != sql.ErrNoRows {
			return nil, "", err
		}
		if kind == Teams.Kind && l.e.keepsPlaces {
			if place, err := l.placeNamed(w.Ctx, w.Tx, name); err != nil || place != 0 {
				return fmt.Sprint(kind, ":", place), "", err
			}
		}
		if what = a.Label; l.dry && a.Object != "" {
			for _, om := range l.order {
				if om.To == a.Object && l.stage.QueryRowContext(w.Ctx, `SELECT 1 FROM import_row WHERE source_object = ? AND state = 'made' AND json_extract(nullif(content, ''), '$.fields.name') = ? COLLATE NOCASE`, om.Source, name).Scan(new(int)) == nil {
					return nil, "", nil
				}
			}
		}
	}
	return nil, i18n.T("import.kept_to", "Kept to {name} ({kind, lower}), which isn't here, and without it everyone would read it.", "name", name, "kind", what.String()).String(), nil
}

// Fetch asks for what is at an address, which is nobody's inside, and gives the answer as it came, also where that is to go elsewhere.
// Whoever asks shuts its body.
func (e *Engine) Fetch(ctx context.Context, address string) (*http.Response, error) {
	client := e.client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return e.fetch(ctx, client, address)
}

func (e *Engine) fetch(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	u, err := e.address(ctx, address)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "llocal-"+e.App)
	client.Timeout = 2 * time.Minute
	resp, err := client.Do(req)
	if err != nil {
		return nil, Refusing(502, i18n.T("import.no_answer", "{host} didn’t send it.", "host", u.Host))
	}
	return resp, nil
}

// fetched is a file from the address a line gives.
func (e *Engine) fetched(ctx context.Context, address string) (io.ReadCloser, error) {
	resp, err := e.fetch(ctx, e.client(), address)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK || strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		resp.Body.Close()
		return nil, Refusing(502, i18n.T("import.not_given", "{host} asks for a sign-in to give it.", "host", resp.Request.URL.Host))
	}
	return resp.Body, nil
}

func wrote(row string) string {
	return fmt.Sprintf("coalesce(u.name, (SELECT so.name FROM source_owner so WHERE so.id = %s.source_owner_id))", row)
}
