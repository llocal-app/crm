// harbor is an app of the foundation's own, for its journeys: a harbor's boats, and its radio, which says to open pages what
// is said on it. Its tables are laid in the folder it is started in; web/example has its screens.
package main

import (
	"encoding/json"
	"errors"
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
	tables "github.com/llocal-app/crm/base/sql"
)

func main() {
	if err := errors.Join(os.MkdirAll("db/migrations", 0o755), tables.Write("db/migrations")); err != nil {
		log.Fatal(err)
	}
	i18n.App = i18n.T("app.name", "Harbor")
	app.Run(app.Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Words: i18n.Catalogs, Engine: []func(*engine.Engine){boats}, Parts: []func(*app.App){(&radio{}).on}})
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
}

type radio struct {
	mu   sync.Mutex
	said []line
}

// pilots is the one channel that not everybody hears: the first person alone does.
const pilots = 3

func hears(channel, person int64) bool { return channel != pilots || person == 1 }

func (o *radio) on(a *app.App) {
	a.Get("/api/radio", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		o.mu.Lock()
		defer o.mu.Unlock()
		return slices.DeleteFunc(append([]line{}, o.said...), func(l line) bool { return l.N <= since || !hears(l.Channel, v.Self()) }), nil
	}))
	a.Post("/api/radio/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		l := line{Channel: app.ID(r), By: v.Name}
		if err := app.Sent(r, &l); err != nil {
			return nil, err
		}
		o.mu.Lock()
		defer o.mu.Unlock()
		l.N = int64(len(o.said)) + 1
		o.said = append(o.said, l)
		say, err := json.Marshal(l)
		a.E.Changed(engine.Event{Object: "radio", ID: l.Channel, Say: say, To: func(person int64) bool { return hears(l.Channel, person) }, At: l.N})
		return l, err
	}))
}
