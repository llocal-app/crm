// harbor is an app of the foundation's own, for its journeys: a harbor's boats, and its radio, which says to open pages what
// is said on it. Its tables are laid in the folder it is started in; web/example has its screens.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"

	"github.com/llocal-app/crm/base/app"
	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/push"
	tables "github.com/llocal-app/crm/base/sql"
)

func main() {
	if err := errors.Join(os.MkdirAll("db/migrations", 0o755), tables.Write("db/migrations")); err != nil {
		log.Fatal(err)
	}
	app.Run(app.Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Words: i18n.Catalogs, Engine: []func(*engine.Engine){boats}, Parts: []func(*app.App){(&radio{heard: map[ear]int64{}}).on},
		Installs: &app.Installs{Keeps: []string{"/api/radio?since=0", "/api/records/boat"}}})
}

func boats(e *engine.Engine) {
	e.Define(define.App{
		Roles:   []define.Role{{Name: "hand", May: "create read edit delete"}},
		Tabs:    []define.Tabs{{Group: "harbor", Objects: "boat"}},
		Objects: []define.Object{{Name: "boat", Label: "Boat", Fields: []define.Field{define.Number("length", "Length"), define.Text("berth", "Berth")}}},
	})
}

type line struct {
	N       int64  `json:"n"`
	Channel int64  `json:"channel"`
	By      string `json:"by"`
	Body    string `json:"body"`
	Client  string `json:"client"`
	by      int64
}

// radio is what was said, and how far each person has heard each channel.
type radio struct {
	mu    sync.Mutex
	said  []line
	heard map[ear]int64
}

type ear struct{ channel, person int64 }

// pilots is the one channel that not everybody hears: the first person alone does.
const pilots = 3

func hears(channel, person int64) bool { return channel != pilots || person == 1 }

func topic(channel int64) string { return fmt.Sprint("radio:", channel) }

func (o *radio) on(a *app.App) {
	a.E.Badge = o.waits
	a.Get("/api/radio", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		o.mu.Lock()
		defer o.mu.Unlock()
		return slices.DeleteFunc(append([]line{}, o.said...), func(l line) bool { return l.N <= since || !hears(l.Channel, v.Self()) }), nil
	}))
	a.Post("/api/radio/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		l := line{Channel: app.ID(r), By: v.Name, by: v.Self()}
		if err := app.Sent(r, &l); err != nil {
			return nil, err
		}
		l, isNew := o.say(l)
		if !isNew {
			return l, nil
		}
		say, err := json.Marshal(l)
		if err != nil {
			return nil, err
		}
		a.E.Changed(engine.Event{Object: "radio", ID: l.Channel, Say: say, To: func(person int64) bool { return hears(l.Channel, person) }, At: l.N})
		return l, engine.Each(r.Context(), a.DB, `SELECT id FROM _user WHERE id <> ? AND gone_at IS NULL`, []any{l.by}, func(rows *sql.Rows) error {
			var person int64
			if err := rows.Scan(&person); err != nil || !hears(l.Channel, person) {
				return err
			}
			return a.E.Push(r.Context(), person, push.Notice{Topic: topic(l.Channel), Title: "Harbor", Body: "Somebody speaks on the radio", Page: fmt.Sprint("/radio/", l.Channel), Ask: fmt.Sprint("/api/last/", l.Channel)})
		})
	}))
	a.Get("/api/last/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		o.mu.Lock()
		defer o.mu.Unlock()
		for _, l := range slices.Backward(o.said) {
			if l.Channel == app.ID(r) && hears(l.Channel, v.Self()) {
				return map[string]string{"title": l.By, "body": l.Body}, nil
			}
		}
		return nil, nil
	}))
	a.Post("/api/heard/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		o.mu.Lock()
		o.heard[ear{app.ID(r), v.Self()}] = int64(len(o.said))
		o.mu.Unlock()
		return nil, a.E.TakeBack(r.Context(), v.Self(), topic(app.ID(r)))
	}))
}

// say gives a line its number, or the one that is here already, where the same was sent again.
func (o *radio) say(l line) (line, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if at := slices.IndexFunc(o.said, func(was line) bool { return was.Client == l.Client && was.by == l.by }); at >= 0 && l.Client != "" {
		return o.said[at], false
	}
	l.N = int64(len(o.said)) + 1
	o.said = append(o.said, l)
	return l, true
}

func (o *radio) waits(_ context.Context, person int64) (n int64, _ error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, l := range o.said {
		if hears(l.Channel, person) && l.by != person && l.N > o.heard[ear{l.Channel, person}] {
			n++
		}
	}
	return n, nil
}
