package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/i18n"
)

// CardNews is what an app tells of a record another shows its people: its address as that one knows it, one word of what
// happened, the line of its history or the note to read it by, and whose doing it was, by llocal id. It holds no words of the record's.
type CardNews struct {
	Address string `json:"address"`
	Did     string `json:"did"` // made, moved, changed, said, done or gone
	Line    int64  `json:"line,omitempty"`
	By      string `json:"by,omitempty"`
}

const (
	newsAtOnce = 100
	newsMost   = 200
)

// Watched is a record a linked app asks to hear of, by the address it is told of it under.
type Watched struct {
	Address string `json:"address"`
	On      bool   `json:"is_watched"`
}

// Watch has a linked app told of a record from now on, or no more. An address that opens no record of whoever asks is said not to be
// watched, and nothing else of it.
func (e *Engine) Watch(ctx context.Context, v *Viewer, app, address string, on bool) (Watched, error) {
	is := Watched{Address: address}
	at, err := e.opening(ctx, address)
	if err != nil || at.object == "" || at.thing != "" {
		return is, err
	}
	if !on {
		return is, e.Write(ctx, v, func(w *Work) error {
			return w.Exec(`DELETE FROM card_watch WHERE app = ? AND record_id = ?`, app, at.id)
		})
	}
	cards, err := e.recordCards(ctx, v, at.object, []int64{at.id}, e.Catalog().Company.Language)
	if err != nil || cards[at.id] == nil {
		return is, err
	}
	is.On = true
	return is, e.Write(ctx, v, func(w *Work) error {
		return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO card_watch (app, record_id, address) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET address = address RETURNING address`, app, at.id, cards[at.id].Address).Scan(&is.Address)
	})
}

// KnownAs is the address the linked apps know a record by: the one it was first given where one of them shows it, which stays when
// its key changes, or else its own.
func (e *Engine) KnownAs(ctx context.Context, v *Viewer, object string, id int64) (address string, err error) {
	cards, err := e.recordCards(ctx, v, object, []int64{id}, e.Catalog().Company.Language)
	if err != nil {
		return "", err
	} else if cards[id] == nil {
		return "", noCard()
	}
	err = e.db.QueryRowContext(ctx, `SELECT address FROM card_watch WHERE record_id = ? ORDER BY app LIMIT 1`, id).Scan(&address)
	return cmp.Or(address, cards[id].Address), Ignore(err, sql.ErrNoRows)
}

func noCard() error {
	return Refusing(http.StatusNotFound, i18n.T("cards.none", "There's no such page, or it isn't yours to see."))
}

// watchers are told that something was done to records they show.
func (w *Work) watchers(did string, line int64, where string, args ...any) error {
	if len(w.e.LinkedApps()) == 0 || w.Hushed() {
		return nil
	}
	var apps []string
	err := Each(w.Ctx, w.Tx, `INSERT INTO card_news (app, address, did, line, by_id, cause, created_at) SELECT c.app, c.address, ?, ?, ?, ?, ? FROM card_watch c JOIN record r ON r.id = c.record_id WHERE `+where+`
		ON CONFLICT (app, address) WHERE did = 'changed' AND line = 0 DO UPDATE SET tries = 0, wait_until = NULL RETURNING app`,
		append([]any{did, line, NullID(w.V.Self()), kit.Cause(w.Ctx), w.Now}, args...), func(rows *sql.Rows) error {
			var app string
			err := rows.Scan(&app)
			if !slices.Contains(apps, app) {
				apps = append(apps, app)
			}
			return err
		})
	return CmpErr(err, w.toldSoon("card_news", apps))
}

// movedOn tells of a change by the word that says the most of it.
func (w *Work) movedOn(ch *Change, changed []*Field) error {
	did, news := "changed", false
	for _, f := range changed {
		news = news || f.Type != "rank"
		if f.Type == "stage" {
			if did = "moved"; w.C.StageByID[Num(ch.Values[f.Name])].over() {
				did = "done"
			}
		}
	}
	if !news {
		return nil
	}
	return w.watchers(did, ch.line, `c.record_id = ?`, ch.ID)
}

func (s *Stage) over() bool { return s != nil && s.kind.Over }

func (e *Engine) tellCards(ctx context.Context, j *Job) error {
	return e.inTurn(ctx, j, "card_news", func() (ids []int64, tries int64, tell func() error, err error) {
		var news []CardNews
		var cause string
		told := map[int64]CardNews{}
		// What one call of a linked app's set off goes together, so that the call it goes in can say so.
		err = Each(ctx, e.db, `UPDATE card_news SET `+takenUp+` WHERE id IN (WITH due AS (SELECT id, cause FROM card_news WHERE app = ?1 AND (wait_until IS NULL OR wait_until <= ?2))
			SELECT id FROM due WHERE cause = (SELECT cause FROM due ORDER BY id LIMIT 1) ORDER BY id LIMIT ?3)
			RETURNING id, tries, address, did, line, coalesce((SELECT llocal_id FROM _user WHERE id = by_id), ''), cause`, []any{j.About, e.Stamp(), newsAtOnce}, func(rows *sql.Rows) error {
			var id, tried int64
			var n CardNews
			err := rows.Scan(&id, &tried, &n.Address, &n.Did, &n.Line, &n.By, &cause)
			told[id], tries = n, max(tries, tried)
			return err
		})
		ids = slices.Sorted(maps.Keys(told))
		for _, id := range ids {
			news = append(news, told[id])
		}
		return ids, tries, func() error {
			_, err := e.Siblings.AsUs(kit.WithCause(ctx, cause), j.About, "hear", map[string]any{"news": news})
			return err
		}, err
	})
}

// OnCardNews follows what linked apps tell of the records this one shows, in the write that takes it in. The same may be told twice,
// where the answer to it was lost.
func (e *Engine) OnCardNews(heard func(w *Work, from Sibling, news []CardNews) error) {
	e.cardNews = append(e.cardNews, heard)
}

// ShowsCards says whether somebody may have a page open that shows an address of a linked app's: they alone are told that its card is stale.
func (e *Engine) ShowsCards(may func(ctx context.Context, v *Viewer, address string) bool) {
	e.showsCards = may
}

// HearCards takes in what a linked app tells of its own records, and nothing it says of another's.
func (e *Engine) HearCards(ctx context.Context, v *Viewer, app string, news []CardNews) error {
	from := e.sibling(app)
	if from == nil {
		return notLinked()
	}
	if len(news) > newsMost {
		return Refusing(http.StatusBadRequest, i18n.T("cards.news_most", "Tell of {n} things at most at once.", "n", newsMost))
	}
	news = slices.DeleteFunc(news, func(n CardNews) bool { return !from.holds(n.Address) })
	if len(news) == 0 {
		return nil
	}
	return e.Write(ctx, v, func(w *Work) error {
		for _, heard := range e.cardNews {
			if err := heard(w, *from, news); err != nil {
				return err
			}
		}
		told := map[string]bool{}
		for _, n := range news {
			if !told[n.Address] {
				told[n.Address], w.Events = true, append(w.Events, Event{Object: "card " + n.Address})
			}
		}
		return nil
	})
}

// PeopleOn are those who belong to a record, and why, and of the people asked about those who may read it, by llocal id.
type PeopleOn struct {
	People []Belongs `json:"people"`
	Reads  []string  `json:"reads"`
}

type Belongs struct {
	CardPerson
	Why string `json:"why"` // owner, team or follows
}

const askedMost = 500

func (e *Engine) PeopleOn(ctx context.Context, v *Viewer, address string, asked []string) (*PeopleOn, error) {
	if len(asked) > askedMost {
		return nil, RefusingOn("ids", i18n.T("cards.people_most", "Ask about {n} people at most.", "n", askedMost))
	}
	at, err := e.opening(ctx, address)
	if err != nil {
		return nil, err
	}
	none := noCard()
	if at.object == "" || at.thing != "" {
		return nil, none
	}
	o, err := e.Catalog().Object(at.object)
	if err != nil {
		return nil, none
	}
	seen := func(field string) bool {
		f := o.byName[field]
		return f != nil && e.Access.Field(v, f) != "hidden"
	}
	followers, err := e.Followers(ctx, v, at.object, at.id)
	if TurnedDown(err) {
		return nil, none
	} else if err != nil {
		return nil, err
	}
	follows := make([]int64, len(followers))
	for i, f := range followers {
		follows[i] = f.ID
	}
	out := &PeopleOn{People: []Belongs{}, Reads: []string{}}
	why := []string{"owner", "team", "follows"}
	err = Each(ctx, e.Reader(ctx), fmt.Sprintf(`SELECT u.llocal_id, u.name, min(b.why) FROM (SELECT owner_id AS id, 0 AS why FROM record WHERE id = ?1 AND ?2
		UNION ALL SELECT g.user_id, 1 FROM record r JOIN _user_group g ON g.group_id = r.owner_team_id WHERE r.id = ?1 AND ?3
		UNION ALL SELECT id, 2 FROM _user WHERE id IN (%s)) b JOIN _user u ON u.id = b.id WHERE u.gone_at IS NULL GROUP BY u.id ORDER BY 3, 2 LIMIT ?4`, Ints(follows)),
		[]any{at.id, seen("owner_id"), seen("owner_team_id"), askedMost}, func(rows *sql.Rows) error {
			var one Belongs
			var by int
			err := rows.Scan(&one.ID, &one.Name, &by)
			one.Why = why[by]
			out.People = append(out.People, one)
			return err
		})
	if err != nil {
		return nil, err
	}
	some, _ := json.Marshal(asked)
	known := map[int64]string{}
	if err := Each(ctx, e.Reader(ctx), `SELECT id, llocal_id FROM _user WHERE gone_at IS NULL AND llocal_id IN (SELECT value FROM json_each(?))`, []any{string(some)}, func(rows *sql.Rows) error {
		var id int64
		var who string
		err := rows.Scan(&id, &who)
		known[id] = who
		return err
	}); err != nil {
		return nil, err
	}
	for id, who := range known {
		them, err := e.People(ctx, id)
		if err != nil {
			return nil, err
		}
		if e.Sees(ctx, them, Event{Object: at.object, ID: at.id}) {
			out.Reads = append(out.Reads, who)
		}
	}
	slices.Sort(out.Reads)
	return out, nil
}
