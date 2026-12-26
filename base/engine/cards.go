package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Card is what a page's address shows wherever somebody pasted it, as whoever looks may see it.
type Card struct {
	Address string      `json:"address"`
	Kind    string      `json:"kind"`
	Key     string      `json:"key"`
	Title   string      `json:"title"`
	Status  string      `json:"status"`
	Tone    string      `json:"tone"` // todo, progress, done, out or dropped, or ""
	Whose   *CardPerson `json:"whose"`
	Facts   [][2]string `json:"facts"`
	Acts    []CardAct   `json:"acts"`

	// Object and ID are the record it is of, for what the app offers to do with it.
	Object string `json:"-"`
	ID     int64  `json:"-"`
	Lang   string `json:"-"`
	owner  int64
}

// CardPerson is somebody by their llocal id.
type CardPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CardAct is one of the app's tools, open to whoever looks, to be called with Args and what Asks asks them for.
type CardAct struct {
	Tool  string         `json:"tool"`
	Title string         `json:"title"`
	Args  map[string]any `json:"args"`
	Asks  []CardAsk      `json:"asks"`
}

type CardAsk struct {
	Name   string   `json:"name"`
	Title  string   `json:"title"`
	Kind   string   `json:"kind"` // choice, text or words
	Values []string `json:"values"`
}

const (
	cardsMost  = 20
	factsMost  = 5
	factsUsual = 2
)

// Pages says which record a page of the app's own is of, where its address isn't /o/{object}/{id}.
func (e *Engine) Pages(of func(ctx context.Context, at *url.URL) (object string, id int64, err error)) {
	e.pages = append(e.pages, of)
}

// toOpen is what an address opens: a record, a note on it, or something saved.
type toOpen struct {
	object       string
	id, item     int64
	thing, whole string
}

// CardsAt are what some addresses of the app's show whoever looks, or the keys of its records: nil for one that opens nothing of theirs.
func (e *Engine) CardsAt(ctx context.Context, v *Viewer, addresses []string, lang string) ([]*Card, error) {
	if len(addresses) == 0 || len(addresses) > cardsMost {
		return nil, RefusingOn("addresses", i18n.T("cards.address", "Give from 1 to {n} addresses of pages.", "n", cardsMost))
	}
	all, of := make([]toOpen, len(addresses)), map[string][]int64{}
	for i, address := range addresses {
		at, err := e.opening(ctx, address)
		if err != nil {
			return nil, err
		}
		if all[i] = at; at.object != "" && at.thing == "" && !slices.Contains(of[at.object], at.id) {
			of[at.object] = append(of[at.object], at.id)
		}
	}
	records := map[int64]*Card{}
	for object, ids := range of {
		some, err := e.recordCards(ctx, v, object, ids, lang)
		if err != nil {
			return nil, err
		}
		maps.Copy(records, some)
	}
	out := make([]*Card, len(all))
	for i, at := range all {
		var err error
		switch of := records[at.id]; {
		case at.thing != "":
			out[i], err = e.thingCard(ctx, v, at, lang)
		case of == nil || of.Object != at.object:
		case at.item != 0:
			out[i], err = e.noteCard(ctx, v, at.item, of, lang)
		default:
			one := *of
			out[i] = &one
		}
		if err != nil {
			return nil, err
		}
	}
	return out, e.whose(ctx, out)
}

func (e *Engine) opening(ctx context.Context, address string) (toOpen, error) {
	address = strings.TrimSpace(address)
	if p := e.keys.Pattern; p != "" && regexp.MustCompile(`^(?:`+p+`)$`).MatchString(strings.ToUpper(address)) {
		key := strings.ToUpper(address)
		found, err := e.keys.Find(ctx, e.Reader(ctx), []string{key})
		if err != nil || found[key] == 0 {
			return toOpen{}, err
		}
		object, err := e.kindOf(ctx, found[key])
		return toOpen{object: object, id: found[key]}, err
	}
	at, err := url.Parse(address)
	ours, bad := url.Parse(e.Address("/"))
	if err != nil || bad != nil || at.Host != "" && !strings.EqualFold(at.Host, ours.Host) {
		return toOpen{}, nil
	}
	q := at.Query()
	item := WholeNum(q.Get("comment"))
	for _, page := range e.pages {
		if object, id, err := page(ctx, at); err != nil || object != "" {
			return toOpen{object: object, id: id, item: item}, err
		}
	}
	page := strings.TrimSuffix(at.Path, "/")
	parts := strings.Split(page, "/")
	if len(parts) == 4 && parts[1] == "o" {
		return toOpen{object: parts[2], id: WholeNum(parts[3]), item: item}, nil
	}
	if len(parts) == 3 && parts[1] == "o" && q.Has("view") {
		return toOpen{object: parts[2], id: WholeNum(q.Get("view")), thing: "view", whole: "/o/" + parts[2] + "?view=" + q.Get("view")}, nil
	}
	for kind, t := range e.things {
		if before, after, one := strings.Cut(t.Page, "{id}"); one && strings.HasPrefix(page, before) && strings.HasSuffix(page, after) {
			if id := WholeNum(strings.TrimSuffix(strings.TrimPrefix(page, before), after)); id != 0 {
				return toOpen{id: id, thing: kind, whole: e.ThingPage(kind, strconv.FormatInt(id, 10))}, nil
			}
		}
	}
	return toOpen{}, nil
}

func (e *Engine) kindOf(ctx context.Context, record int64) (object string, err error) {
	err = e.Reader(ctx).QueryRowContext(ctx, `SELECT o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, record).Scan(&object)
	return object, Ignore(err, sql.ErrNoRows)
}

func (e *Engine) recordCards(ctx context.Context, v *Viewer, object string, ids []int64, lang string) (map[int64]*Card, error) {
	c := e.Catalog()
	o := c.ByName[object]
	if o == nil || o.RemovedAt != "" || !o.Stored() {
		return nil, nil
	}
	may := func(f *Field) bool { return f != nil && e.Access.Field(v, f) != "hidden" }
	called, stage := cmp.Or(o.title, o.name), slices.IndexFunc(o.Fields, func(f *Field) bool { return f.Type == "stage" })
	shown, chosen := e.onCard(v, o, called)
	fields := []string{"id"}
	for _, f := range shown {
		fields = append(fields, f.Name)
	}
	if may(called) {
		fields = append(fields, called.Name)
	}
	if stage >= 0 && may(o.Fields[stage]) {
		fields = append(fields, o.Fields[stage].Name)
	}
	if may(o.byName["owner_id"]) {
		fields = append(fields, "owner_id")
	}
	among := make([]any, len(ids))
	for i, id := range ids {
		among[i] = id
	}
	page, err := e.List(ctx, v, Query{Object: object, Fields: fields, Filters: []Filter{{"id", "in", among}}, Sort: []string{"id"}, Limit: len(ids), Every: true})
	if TurnedDown(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	told := map[int64]LinkedRecord{}
	if len(page.Records) > 0 {
		all, err := e.introduced(ctx, v, object, ids, lang)
		if err != nil {
			return nil, err
		}
		for _, one := range all {
			told[one.ID] = one
		}
	}
	out := map[int64]*Card{}
	for _, row := range page.Records {
		id := Num(row["id"])
		is, introduced := told[id]
		if !introduced {
			is = LinkedRecord{ID: id, Address: fmt.Sprint("/o/", object, "/", id)}
			if called != nil {
				is.Title = Str(row[called.Name])
			}
			if stage >= 0 {
				if st := c.StageByID[Num(row[o.Fields[stage].Name])]; st != nil {
					is.Status, is.Tone = st.Name, st.tone()
				}
			}
		}
		card := &Card{Address: e.Address(is.Address), Kind: o.Label, Key: is.Key, Title: ClipTo(is.Title, 200), Status: is.Status, Tone: is.Tone, Facts: [][2]string{}, Acts: []CardAct{}, Object: object, ID: id, Lang: lang, owner: Num(row["owner_id"])}
		if card.Tone == "same" {
			card.Tone = "dropped"
		}
		for _, f := range shown {
			if words, err := e.cardWords(ctx, c, v, f, row, lang); err != nil {
				return nil, err
			} else if words != "" && len(card.Facts) < map[bool]int{true: factsMost, false: factsUsual}[chosen] {
				card.Facts = append(card.Facts, [2]string{SentenceCase(f.Label), ClipTo(words, 200)})
			}
		}
		out[id] = card
	}
	return out, nil
}

func (s *Stage) tone() string {
	switch {
	case s.kind.Lost:
		return "dropped"
	case s.kind.Over:
		return "done"
	}
	return "progress"
}

// onCard are the fields a card gives beside the name and the stage: those the app chose, or some of the first of the record's page.
func (e *Engine) onCard(v *Viewer, o *Object, called *Field) (shown []*Field, chosen bool) {
	names := e.introductions[o.Name].Facts
	if chosen = len(names) > 0; !chosen {
		for _, s := range o.Sections {
			names = append(names, s.Fields...)
		}
	}
	for _, name := range names {
		f := o.byName[name]
		if f == nil || f == called || f == o.name || f.Place != nil || f.Bound || e.Access.Field(v, f) == "hidden" || slices.Contains([]string{"stage", "rich_text", "long_text", "rank"}, f.Type) || !chosen && (name == "owner_id" || name == "owner_team_id") {
			continue
		}
		if shown = append(shown, f); len(shown) == 2*factsMost {
			break
		}
	}
	return shown, chosen
}

func (e *Engine) cardWords(ctx context.Context, c *Catalog, v *Viewer, f *Field, row map[string]any, lang string) (string, error) {
	value := row[f.Name]
	if value == nil {
		return "", nil
	}
	if f.Target != nil || f.Of != nil {
		return Str(row[f.Name+".name"]), nil
	}
	switch f.As() {
	case "date":
		return e.dayIn(lang, Str(value)), nil
	case "datetime":
		at, err := time.Parse(Stamp, Str(value))
		return e.dayIn(lang, at.In(c.zone).Format(time.DateOnly)), err
	case "checkbox":
		if value == int64(0) || value == false {
			return "", nil
		}
		return i18n.T("card.yes", "Yes").In(lang), nil
	}
	return e.SaidTo(ctx, e.Reader(ctx), c, v, f, value)
}

// dayIn says a day, with its year where that isn't plain.
func (e *Engine) dayIn(lang, day string) string {
	said := i18n.Day(lang, day)
	if on, err := time.Parse(time.DateOnly, day); err == nil && e.Now().Sub(on).Abs() > 180*24*time.Hour {
		said += on.Format(" 2006")
	}
	return said
}

func (e *Engine) noteCard(ctx context.Context, v *Viewer, item int64, on *Card, lang string) (*Card, error) {
	if !e.Hears(ctx, v, item) {
		return nil, nil
	}
	card := &Card{Address: on.Address + "?comment=" + strconv.FormatInt(item, 10), Facts: [][2]string{{on.Kind, strings.TrimSpace(on.Key + " " + on.Title)}}, Acts: []CardAct{}}
	var kind, subject, body string
	err := e.Reader(ctx).QueryRowContext(ctx, `SELECT i.kind, coalesce(i.subject, c.subject, ''), i.body, coalesce(i.created_by, 0) FROM item i JOIN conversation c ON c.id = i.conversation_id
		WHERE i.id = ? AND EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id AND record_id = ?)`, item, on.ID).Scan(&kind, &subject, &body, &card.owner)
	if err != nil {
		return nil, Ignore(err, sql.ErrNoRows)
	}
	card.Title, card.Kind = excerpt(cmp.Or(subject, body), nil), strings.ToUpper(kind[:1])+kind[1:]
	if kind == "note" {
		card.Kind = i18n.T("card.note", "Note").In(lang)
	}
	return card, nil
}

func (e *Engine) thingCard(ctx context.Context, v *Viewer, at toOpen, lang string) (*Card, error) {
	t := e.things[at.thing]
	stands, err := e.Thing(ctx, v, t.Kind, at.id)
	if TurnedDown(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	of, may, err := e.within(ctx, v, t, at.id)
	if err != nil || !may {
		return nil, err
	}
	card := &Card{Address: e.Address(at.whole), Kind: t.Called.In(lang), Facts: [][2]string{}, Acts: []CardAct{}, owner: stands.Owner}
	object := ""
	if t.Kind == "view" {
		object = `(SELECT name FROM _object WHERE id = t.object_id)`
	}
	err = e.Reader(ctx).QueryRowContext(ctx, `SELECT t.name, `+cmp.Or(object, "''")+` FROM `+Ident(t.Table)+` t WHERE t.id = ?`, at.id).Scan(&card.Title, &object)
	switch t.Kind {
	case "view":
		c := e.Catalog()
		o := c.ByName[object]
		if object != at.object || o == nil || !e.readable(c, v, o) {
			return nil, err
		}
		card.Kind = i18n.T("card.view", "View of {objects, lower}", "objects", o.Plural).In(lang)
	case "report":
		card.Kind = i18n.T("card.report", "Report").In(lang)
	}
	if of != "" {
		card.Facts = append(card.Facts, [2]string{i18n.T("card.of", "In").In(lang), of})
	}
	return card, err
}

func (e *Engine) whose(ctx context.Context, cards []*Card) error {
	var ids []int64
	for _, one := range cards {
		if one != nil && one.owner != 0 {
			ids = append(ids, one.owner)
		}
	}
	return Each(ctx, e.Reader(ctx), `SELECT id, llocal_id, name FROM _user WHERE id IN (`+Ints(ids)+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var who CardPerson
		err := rows.Scan(&id, &who.ID, &who.Name)
		for _, one := range cards {
			if one != nil && one.owner == id {
				one.Whose = &who
			}
		}
		return err
	})
}
