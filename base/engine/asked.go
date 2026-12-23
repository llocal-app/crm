package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Wish is what someone asks the Admins for, who alone allow it: letters to an address outside, or for a flow a call out
// (AskCall) or more places than one (AskPlaces).
type Wish struct {
	What    string `json:"what"`
	Address string `json:"address,omitempty"`
	Flow    int64  `json:"flow_id,omitempty"`
	Name    string `json:"flow,omitempty"`
	Place   string `json:"place,omitempty"`
	Page    string `json:"page"`
}

const (
	AskCall    = "flow"
	AskPlaces  = "places"
	askLetters = "letters"
	asksMost   = 10
)

func wishIn(body string) *Wish {
	var in struct{ Ask *Wish }
	if strings.HasPrefix(body, `{"ask":`) {
		json.Unmarshal([]byte(body), &in)
	}
	return in.Ask
}

// AskAdmins rings the Admins' bell for what they alone allow, as a refusal's Ask says it, for a flow where there is one. It
// opens where they would.
func (e *Engine) AskAdmins(ctx context.Context, v *Viewer, what string, flow int64) error {
	if v.Self() == 0 {
		return Refusing(403, i18n.T("ask.signed_in", "Only someone signed in asks an Admin."))
	}
	of := Wish{What: what, Flow: flow}
	if flow != 0 {
		within, err := e.flowOf(ctx, e.db, v, flow, true)
		if err != nil {
			return err
		}
		if of.Page, err = e.flowPage(ctx, e.db, flow, nil, 0); err != nil {
			return err
		}
		if err := e.db.QueryRowContext(ctx, `SELECT f.name, coalesce((SELECT group_concat(r.name, ', ') FROM record r WHERE r.id IN (SELECT value FROM json_each(?2))), '') FROM flow f WHERE f.id = ?1`, flow, placed(within)).Scan(&of.Name, &of.Place); err != nil {
			return err
		}
	}
	asks := []Wish{of}
	if what != AskCall && what != AskPlaces {
		asks = nil
		for _, address := range strings.Split(what, ",") {
			if !EmailForm.MatchString(address) || len(address) > 254 {
				return RefusingOn("ask", i18n.T("flow.mail_address", "“{address}” is no address to write to.", "address", address))
			}
			of.What, of.Address, of.Page = askLetters, address, "/setup/mail?allow="+url.QueryEscape(address)
			asks = append(asks, of)
		}
	}
	return e.Write(ctx, v, func(w *Work) error {
		var today int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(DISTINCT once) FROM notification WHERE kind = 'ask' AND actor_id = ? AND once LIKE '%#' || ?`, v.ID, e.today()).Scan(&today); err != nil {
			return err
		} else if today+len(asks) > asksMost {
			return Refusing(429, i18n.T("ask.enough", "You have asked {n} times today. Talk to an Admin.", "n", today))
		}
		admins, err := w.admins()
		for _, a := range asks {
			body, _ := json.Marshal(map[string]any{"ask": a})
			for _, admin := range admins {
				if err == nil {
					err = w.Tell(admin, "ask", nil, string(body), fmt.Sprintf("ask:%s:%s:%d#%s", a.What, a.Address, a.Flow, e.today()))
				}
			}
		}
		return err
	})
}

// allowed tells whoever asked for something that it is, and takes the question from the Admins' bells.
func (w *Work) allowed(is func(*Wish) bool) error {
	type one struct {
		by   int64
		body string
	}
	var told []one
	err := Each(w.Ctx, w.Tx, `SELECT DISTINCT actor_id, body FROM notification WHERE kind = 'ask' AND actor_id IS NOT NULL`, nil, func(rows *sql.Rows) error {
		var o one
		err := rows.Scan(&o.by, &o.body)
		told = append(told, o)
		return err
	})
	for _, o := range told {
		a := wishIn(o.body)
		if err != nil || a == nil || !is(a) {
			continue
		}
		if a.Page = ""; a.Flow != 0 {
			within, err := w.e.flowOf(w.Ctx, w.Tx, w.V, a.Flow, true)
			if err != nil {
				return err
			} else if a.Page, err = w.e.flowPage(w.Ctx, w.Tx, a.Flow, within, 0); err != nil {
				return err
			}
		}
		body, _ := json.Marshal(map[string]any{"ask": a})
		if err := CmpErr(w.Exec(`DELETE FROM notification WHERE kind = 'ask' AND body = ?`, o.body), w.Tell(o.by, "allowed", nil, string(body), fmt.Sprintf("allowed:%s:%s:%d:%s", a.What, a.Address, a.Flow, w.Now))); err != nil {
			return err
		}
	}
	return err
}
