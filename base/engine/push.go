package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/push"
)

const (
	// pushesASecond is what leaves at the most, by so many hands.
	pushesASecond, pushesAtOnce = 300, 24
	// newsFor is how long a push is still news: a phone that was off rings once it is on again.
	newsFor = 24 * time.Hour
	// thereFor is how long what was told may still be taken back.
	thereFor               = 7 * 24 * time.Hour
	lettersMost, titleMost = 150, 80
)

type pushing struct {
	sending sync.Mutex
	making  sync.Mutex
	key     *push.Key
	client  *http.Client
}

// Pushes is for an app that tells people with its pages closed.
func (e *Engine) Pushes() {
	e.pushing = &pushing{client: &http.Client{
		Timeout: 20 * time.Second,
		Transport: standing{e, &http.Transport{Proxy: nil, DialContext: e.dialer(5 * time.Second).DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 15 * time.Second,
			MaxResponseHeaderBytes: 16 << 10, ForceAttemptHTTP2: true, MaxConnsPerHost: 8, MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	e.Repeat("send_push", func(ctx context.Context, j *Job) error {
		j.Next = e.Now().Add(time.Minute)
		return e.sendPushes(ctx)
	}, e.In(time.Minute))
	e.Falls("send_push", `SELECT min(due_at) FROM push`)
}

// told is what a browser is sent, in the form Apple's shows by itself and the app's worker reads in every other.
type told struct {
	Declares int         `json:"web_push,omitempty"`
	Notice   *toldNotice `json:"notification,omitempty"`
	Back     []string    `json:"back,omitempty"` // the topics that are news no more
	Badge    int64       `json:"app_badge"`
	Mutable  bool        `json:"mutable,omitempty"`
}

type toldNotice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag"`
	Opens string `json:"navigate"`
	Data  struct {
		Page string `json:"page"`
		Ask  string `json:"ask,omitempty"`
	} `json:"data"`
}

// Push tells somebody on every device they are told on. It is written down, and leaves at once beside whoever called: after a
// write, never within one.
func (e *Engine) Push(ctx context.Context, person int64, n push.Notice) error {
	if err := e.pushTo(ctx, person, 0, n); err != nil {
		return err
	}
	e.pushSoon()
	return nil
}

// TryPush sends one to a device of their own, and says what its maker made of it.
func (e *Engine) TryPush(ctx context.Context, v *Viewer, device int64) error {
	if err := e.pushTo(ctx, v.Self(), device, push.Notice{Topic: "try", Title: e.Title, Body: i18n.T("push.try", "This is how you hear of things here.").In(e.speaks(ctx, v.Self())), Page: "/"}); err != nil {
		return err
	}
	if err := e.sendPushes(ctx); err != nil {
		return err
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM push WHERE device_id = ? AND topic = 'try' AND due_at IS NULL`, device) != nil {
		return Refusing(http.StatusBadGateway, i18n.T("push.not_taken", "That browser’s maker didn’t take it. Turn notifications off and on there, then try again."))
	}
	return nil
}

func (e *Engine) speaks(ctx context.Context, person int64) (language string) {
	if e.db.QueryRowContext(ctx, `SELECT coalesce(language, '') FROM user_setting WHERE user_id = ?`, person).Scan(&language) != nil || language == "" {
		return e.Catalog().Company.Language
	}
	return language
}

// pushTo writes down what leaves next, for one device or, with 0, for all of theirs.
func (e *Engine) pushTo(ctx context.Context, person, device int64, n push.Notice) error {
	if n.Topic == "" || n.Title == "" || !strings.HasPrefix(n.Page, "/") || n.Ask != "" && !strings.HasPrefix(n.Ask, "/api/") {
		return fmt.Errorf("a push has a topic, a title and a page of the app's own, and asks an address under /api/: %q, page %q, ask %q", n.Topic, n.Page, n.Ask)
	}
	const theirs = ` FROM push_device WHERE user_id = ?1 AND ?2 IN (0, id) AND state = 'on'`
	if err := e.Exists(ctx, e.db, `SELECT 1`+theirs, person, device); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	badge, err := e.Badge(ctx, person)
	if err != nil {
		return err
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM user_setting WHERE user_id = ? AND push_words = 0`, person) == nil {
		n.Title, n.Body, n.Ask = e.Title, i18n.T("push.wordless", "You have something new.").In(e.speaks(ctx, person)), ""
	}
	// Apple's shows one by itself, unless the app's worker is to ask for its words, or to say that a trial came.
	out := told{Declares: 8030, Badge: badge, Mutable: n.Ask != "" || device != 0, Notice: &toldNotice{Title: ClipTo(n.Title, titleMost-1), Body: ClipTo(n.Body, lettersMost-1), Tag: n.Topic, Opens: e.Address(n.Page)}}
	out.Notice.Data.Page, out.Notice.Data.Ask = n.Page, n.Ask
	say, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = e.db.ExecContext(ctx, `INSERT INTO push (device_id, topic, turn, say, made_at, due_at) SELECT id, ?3, random(), ?4, ?5, ?5`+theirs+`
		ON CONFLICT DO UPDATE SET turn = excluded.turn, tries = 0, say = excluded.say, made_at = excluded.made_at, due_at = excluded.due_at`, person, device, n.Topic, string(say), e.Stamp())
	return err
}

// TakeBack takes what was told of these topics off somebody's devices once it is read. What is still on its way goes nowhere.
// Apple's show something for whatever they are sent, so there it goes when the app is next opened.
func (e *Engine) TakeBack(ctx context.Context, person int64, topics ...string) error {
	of, _ := json.Marshal(topics)
	const these = ` FROM push p JOIN push_device d ON d.id = p.device_id WHERE d.user_id = ?1 AND p.topic IN (SELECT value FROM json_each(?2))`
	if err := e.Exists(ctx, e.db, `SELECT 1`+these, person, string(of)); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	badge, err := e.Badge(ctx, person)
	if err != nil {
		return err
	}
	if err := e.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		silent := map[int64][]string{}
		if err := Each(ctx, tx, `SELECT p.device_id, d.address, p.topic, p.told_at IS NOT NULL OR p.due_at <= ?3`+these, []any{person, string(of), e.Stamp()}, func(rows *sql.Rows) error {
			var device int64
			var address, topic string
			var there bool
			err := rows.Scan(&device, &address, &topic, &there)
			if there && push.Silent(address) {
				silent[device] = append(silent[device], topic)
			}
			return err
		}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push WHERE (device_id, topic) IN (SELECT p.device_id, p.topic`+these+`)`, person, string(of)); err != nil {
			return err
		}
		for device, back := range silent {
			say, _ := json.Marshal(told{Back: back, Badge: badge})
			if _, err := tx.ExecContext(ctx, `INSERT INTO push (device_id, topic, turn, say, made_at, due_at) VALUES (?1, ?2, random(), ?3, ?4, ?4)`, device, back[0], string(say), e.Stamp()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	e.pushSoon()
	return nil
}

func (e *Engine) pushSoon() {
	if e.lookNext(); !e.hurries {
		return
	}
	go func() {
		if err := trying(func() error { return e.sendPushes(context.Background()) }); err != nil && !e.hands.stopping.Load() {
			log.Printf("sending pushes: %v", err)
		}
	}()
}

type outgoingPush struct {
	device, turn   int64
	topic, address string
	key, secret    []byte
	say, made      string
	tries          int
	came           string // what the maker made of it: told, lost, refused or later
	after          time.Duration
	why            string // for the log
}

func (e *Engine) sendPushes(ctx context.Context) error {
	at := e.hands.open()
	if at == nil {
		return nil
	}
	defer e.hands.shut(at)
	p := e.pushing
	p.sending.Lock()
	defer p.sending.Unlock()
	defer e.lookNext()
	for !e.hands.stopping.Load() {
		all, err := e.pushesDue(ctx)
		if err != nil || len(all) == 0 {
			return err
		}
		key, err := e.pushKey(ctx)
		if err != nil {
			return err
		}
		began, line, hands := time.Now(), make(chan *outgoingPush), sync.WaitGroup{}
		together := &round{key: key, contact: e.URL, until: e.Now().Add(newsFor / 2), signed: map[string]string{}, out: map[string]bool{}}
		for range min(pushesAtOnce, len(all)) {
			hands.Go(func() {
				for one := range line {
					e.sendPush(ctx, one, together)
				}
			})
		}
		for _, one := range all {
			line <- one
		}
		close(line)
		hands.Wait()
		failed := map[string]int{}
		for _, one := range all {
			if one.why != "" {
				failed[one.why]++
			}
		}
		for why, n := range failed {
			log.Printf("%d pushes: %s", n, why)
		}
		if err := e.pushesWent(context.WithoutCancel(ctx), all); err != nil {
			return err
		}
		e.Sleep(time.Until(began.Add(time.Duration(len(all)) * time.Second / pushesASecond)))
	}
	return nil
}

// round is what leaves together: each maker is given one signature for all of it, and one that can't be reached is left until the next.
type round struct {
	key     push.Key
	contact string
	until   time.Time
	mu      sync.Mutex
	signed  map[string]string
	out     map[string]bool
}

func (r *round) sign(address, host string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var err error
	if r.signed[host] == "" {
		r.signed[host], err = r.key.Authorization(address, r.contact, r.until)
	}
	return r.signed[host], err
}

func (r *round) isOut(host string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out[host]
}

func (r *round) goesOut(host string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out[host] = true
}

func (e *Engine) pushesDue(ctx context.Context) (all []*outgoingPush, err error) {
	err = Each(ctx, e.db, `SELECT p.device_id, p.turn, p.topic, d.address, d.public_key, d.auth, p.say, p.made_at, p.tries FROM push p JOIN push_device d ON d.id = p.device_id WHERE p.due_at <= ? ORDER BY p.due_at LIMIT ?`,
		[]any{e.Stamp(), pushesASecond}, func(rows *sql.Rows) error {
			o := &outgoingPush{}
			err := rows.Scan(&o.device, &o.turn, &o.topic, &o.address, &o.key, &o.secret, &o.say, &o.made, &o.tries)
			all = append(all, o)
			return err
		})
	return all, err
}

func (e *Engine) sendPush(ctx context.Context, o *outgoingPush, r *round) {
	made, _ := time.Parse(Stamp, o.made)
	left := newsFor - e.Now().Sub(made)
	if o.came = "refused"; left <= 0 {
		return
	}
	req, err := o.request(ctx, left, r)
	if err != nil {
		o.why = err.Error()
		return
	}
	later := 30 * time.Second << (2 * min(o.tries, 4))
	if r.isOut(req.URL.Host) {
		o.came, o.after = "later", later
		return
	}
	resp, err := e.pushing.client.Do(req)
	if err != nil {
		// Its error names the address, which is nobody's to read.
		var why *url.Error
		if errors.As(err, &why) {
			err = why.Err
		}
		r.goesOut(req.URL.Host)
		o.came, o.after, o.why = "later", later, req.URL.Host+": "+err.Error()
		return
	}
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	resp.Body.Close()
	switch {
	case resp.StatusCode/100 == 2:
		o.came = "told"
		return
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		o.came = "lost"
		return
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		o.came, o.after = "later", max(later, min(retryAfter(resp.Header.Get("Retry-After"), e.Now()), 2*time.Hour))
	}
	o.why = fmt.Sprintf("%s answered %d %s", req.URL.Host, resp.StatusCode, bytes.TrimSpace(said))
}

func (o *outgoingPush) request(ctx context.Context, left time.Duration, r *round) (*http.Request, error) {
	body, err := push.Encrypt([]byte(o.say), o.key, o.secret)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	authorization, err := r.sign(o.address, req.URL.Host)
	if err != nil {
		return nil, err
	}
	topic := sha256.Sum256([]byte(o.topic))
	for name, value := range map[string]string{"Authorization": authorization, "Content-Encoding": "aes128gcm", "Content-Type": "application/octet-stream", "TTL": fmt.Sprint(int(left.Seconds())),
		"Urgency": "high", "Topic": base64.RawURLEncoding.EncodeToString(topic[:24])} {
		req.Header.Set(name, value)
	}
	return req, nil
}

// pushesWent writes down what came of each, unless a later one of its topic has taken its place meanwhile.
func (e *Engine) pushesWent(ctx context.Context, all []*outgoingPush) error {
	const this = ` WHERE device_id = ? AND topic = ? AND turn = ?`
	return e.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		do := func(query string, args ...any) {
			_, failed := tx.ExecContext(ctx, query, args...)
			err = cmp.Or(err, failed)
		}
		for _, o := range all {
			switch {
			case o.came == "lost":
				do(`UPDATE push_device SET state = 'lost' WHERE id = ? AND address = ?`, o.device, o.address)
				do(`DELETE FROM push WHERE device_id = ?`, o.device)
			case o.came == "later":
				do(`UPDATE push SET tries = tries + 1, due_at = ?`+this, e.Now().Add(o.after).UTC().Format(Stamp), o.device, o.topic, o.turn)
			case o.came == "refused" || strings.HasPrefix(o.say, `{"back"`):
				do(`DELETE FROM push`+this, o.device, o.topic, o.turn)
			default:
				do(`UPDATE push SET say = '', due_at = NULL, told_at = ?`+this, e.Stamp(), o.device, o.topic, o.turn)
				do(`UPDATE push SET told_at = ? WHERE device_id = ? AND topic = ?`, e.Stamp(), o.device, o.topic)
			}
		}
		do(`DELETE FROM push WHERE due_at IS NULL AND told_at < ?`, e.Now().Add(-thereFor).UTC().Format(Stamp))
		return err
	})
}
