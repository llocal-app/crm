package engine

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/push"
)

// browser is one somebody uses, which reads what it is sent as RFC 8291 has it.
type browser struct {
	private *ecdh.PrivateKey
	secret  []byte
}

func (b browser) reads(sent []byte) (out told, err error) {
	salt, ours, sealed := sent[:16], sent[21:21+65], sent[21+65:]
	from, err := ecdh.P256().NewPublicKey(ours)
	if err != nil {
		return out, err
	}
	shared, _ := b.private.ECDH(from)
	input, _ := hkdf.Key(sha256.New, shared, b.secret, "WebPush: info\x00"+string(b.private.PublicKey().Bytes())+string(ours), 32)
	key, _ := hkdf.Key(sha256.New, input, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, input, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(bytes.TrimSuffix(plain, []byte{2}), &out)
}

func TestADevicesLife(t *testing.T) {
	e := newApp(t)(harborYard, (*Engine).Pushes)
	now, unread := time.Date(2027, 5, 1, 9, 0, 0, 0, time.UTC), int64(3)
	e.Now, e.Sleep, e.URL = func() time.Time { return now }, func(time.Duration) {}, "https://harbor.example"
	e.Badge = func(_ context.Context, _ int64) (int64, error) { return unread, nil }
	e.SetKey(strings.Repeat("k", 32))

	mine := browser{secret: make([]byte, 16)}
	rand.Read(mine.secret)
	mine.private, _ = ecdh.P256().GenerateKey(rand.Reader)
	answers, after, sent := http.StatusCreated, "", []string{}
	maker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got, err := mine.reads(body)
		if err != nil || r.Header.Get("Urgency") != "high" || len(r.Header.Get("Topic")) != 32 || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") || r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Errorf("a push of %v: %v", r.Header, err)
		}
		says := fmt.Sprint("back ", got.Back)
		if n := got.Notice; n != nil {
			says = fmt.Sprintf("%s: %s (%d) %s %s %s", n.Title, n.Body, got.Badge, n.Tag, n.Opens, r.Header.Get("TTL"))
		}
		sent = append(sent, strings.TrimPrefix(r.URL.Path, "/")+" "+says)
		w.Header().Set("Retry-After", after)
		w.WriteHeader(answers)
	}))
	defer maker.Close()
	e.Hosts = map[string]string{"fcm.googleapis.com": maker.URL, "web.push.apple.com": maker.URL}

	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	bo, cal := &Viewer{ID: 2, Name: "Bo"}, &Viewer{ID: 3, Name: "Cal"}
	const chrome, iphone = "https://fcm.googleapis.com/", "https://web.push.apple.com/"
	save := func(v *Viewer, id int64, address, session string, asked bool) string {
		s, err := e.SaveDevice(t.Context(), v, Subscribed{Address: address, Key: mine.private.PublicKey().Bytes(), Secret: mine.secret, Session: session, Asked: asked, Device: Device{ID: id, Browser: "Chrome", System: "Android"}})
		if err != nil {
			return "refused"
		}
		return fmt.Sprint(s.ID, s.Again, s.There)
	}
	tell := func(body string) {
		ok(e.Push(t.Context(), 2, push.Notice{Topic: "radio:1", Title: "Ada", Body: body, Page: "/radio/1"}))
	}
	noon := "https://harbor.example/radio/1 86400"
	for _, x := range []struct {
		does        string
		do          func() string
		says        string
		sent, stand string
	}{
		{"an address that is no maker's", func() string { return save(bo, 0, "https://fcm.googleapis.com.evil.example/a", "s1", true) }, "refused", "", ""},
		{"one within", func() string { return save(bo, 0, "http://127.0.0.1/a", "s1", true) }, "refused", "", ""},
		{"turned on", func() string { return save(bo, 0, chrome+"a", "s1", true) }, "1 false []", "", "1 on"},
		{"told, cut to 150 letters", func() string { tell(strings.Repeat("ż", 200)); return "" }, "", "a Ada: " + strings.Repeat("ż", 149) + "… (3) radio:1 " + noon, "1 on"},
		{"saved again as the app opens, with what is still news", func() string { return save(bo, 1, chrome+"a", "s1", false) }, "1 false [radio:1]", "", "1 on"},
		{"read elsewhere", func() string { ok(e.TakeBack(t.Context(), 2, "radio:1", "radio:2")); return "" }, "", "a back [radio:1]", "1 on"},
		{"read again, with nothing there", func() string { ok(e.TakeBack(t.Context(), 2, "radio:1")); return "" }, "", "", "1 on"},
		{"its maker is out", func() string { answers = 503; tell("Fog"); return "" }, "", "a Ada: Fog (3) radio:1 " + noon, "1 on"},
		{"not tried at once", func() string { return "" }, "", "", "1 on"},
		{"another, that takes the first one's place", func() string { answers = 201; tell("Clear"); return "" }, "", "a Ada: Clear (3) radio:1 " + noon, "1 on"},
		{"too many at once", func() string { answers, after = 429, "100"; tell("Gale"); now = now.Add(99 * time.Second); return "" }, "", "a Ada: Gale (3) radio:1 https://harbor.example/radio/1 86301", "1 on"},
		{"waits as long as it was told", func() string { now = now.Add(99 * time.Second); return "" }, "", "", "1 on"},
		{"then goes", func() string { answers, after = 201, ""; now = now.Add(time.Second); return "" }, "", "a Ada: Gale (3) radio:1 https://harbor.example/radio/1 86201", "1 on"},
		{"news no more after a day", func() string {
			answers = 500
			tell("Old")
			ok(e.sendPushes(t.Context()))
			sent = nil
			now = now.Add(25 * time.Hour)
			return ""
		}, "", "", "1 on"},
		{"no words, at the person's wish", func() string {
			answers = 201
			_, err := e.db.Exec(`INSERT INTO user_setting (user_id, push_words, language, updated_at) VALUES (2, 0, 'pl', ?)`, e.Stamp())
			ok(err)
			tell("Secret")
			return ""
		}, "", "a Harbor: Masz coś nowego. (3) radio:1 " + noon, "1 on"},
		{"its maker knows it no more", func() string { answers = 410; tell("x"); return "" }, "", "a Harbor: Masz coś nowego. (3) radio:1 " + noon, "1 lost"},
		{"nothing goes there", func() string { answers = 201; tell("x"); return "" }, "", "", "1 lost"},
		{"opened again with the subscription that is no more", func() string { return save(bo, 1, chrome+"a", "s1", false) }, "1 true []", "", "1 lost"},
		{"with another", func() string { return save(bo, 1, chrome+"b", "s1", false) }, "1 false []", "", "1 on"},
		{"removed from another device", func() string {
			ok(e.RemoveDevice(t.Context(), cal, 1))
			ok(e.RemoveDevice(t.Context(), bo, 1))
			tell("x")
			return ""
		}, "", "", ""},
		{"it hears of it, and doesn't come back by itself", func() string { return save(bo, 1, chrome+"b", "s1", false) }, "0 false []", "", ""},
		{"turned on there anew", func() string { return save(bo, 0, chrome+"b", "s1", true) }, "2 false []", "", "2 on"},
		{"somebody else signed in at that browser", func() string { return save(cal, 0, chrome+"b", "s2", true) }, "3 false []", "", ""},
		{"an iPhone", func() string { return save(bo, 0, iphone+"c", "s3", true) }, "4 false []", "", "4 on"},
		{"told", func() string { tell("x"); return "" }, "", "c Harbor: Masz coś nowego. (3) radio:1 " + noon, "4 on"},
		{"nothing silent goes to Apple's", func() string { ok(e.TakeBack(t.Context(), 2, "radio:1")); return "" }, "", "", "4 on"},
		{"it takes it back as the app opens", func() string { return save(bo, 4, iphone+"c", "s3", false) }, "4 false []", "", "4 on"},
		{"another's sign-in ended", func() string { ok(e.EndDevices(t.Context(), []string{"s1", "s2"})); return "" }, "", "", "4 on"},
		{"its own did", func() string { ok(e.EndDevices(t.Context(), []string{"s3"})); tell("x"); return "" }, "", "", ""},
		{"on once more", func() string { return save(bo, 0, iphone+"c", "s4", true) }, "5 false []", "", "5 on"},
		{"its person is gone", func() string {
			_, err := e.db.Exec(`UPDATE _user SET gone_at = ? WHERE id = 2`, e.Stamp())
			ok(err)
			tell("x")
			return ""
		}, "", "", ""},
	} {
		sent = nil
		says := x.do()
		ok(e.sendPushes(t.Context()))
		stand := []string{}
		ok(Each(t.Context(), e.db, `SELECT id, state FROM push_device WHERE user_id = 2 AND state <> 'removed' ORDER BY id`, nil, func(rows *sql.Rows) error {
			var id int
			var state string
			err := rows.Scan(&id, &state)
			stand = append(stand, fmt.Sprint(id, " ", state))
			return err
		}))
		if got := strings.Join(sent, "; "); says != x.says || got != x.sent || strings.Join(stand, "; ") != x.stand {
			t.Errorf("%s:\nsays %q, not %q\nsent %q\nnot  %q\nstands %q, not %q", x.does, says, x.says, got, x.sent, stand, x.stand)
		}
	}
}
