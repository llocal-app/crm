package alderwood

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Client calls a system's API with a bearer token, no more often than Every, and waits out
// a 429 as the system asks. A stand-in on this machine (an http:// address) is called at once.
type Client struct {
	Base, Token string
	Every       time.Duration
	Header      map[string]string
	last        time.Time
}

// Send answers a call's status and body. A refusal is logged with what the system said.
func (c *Client) Send(method, path string, body any) (int, []byte) {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	for try := 0; ; try++ {
		if !strings.HasPrefix(c.Base, "http://") {
			time.Sleep(time.Until(c.last.Add(c.Every)))
		}
		c.last = time.Now()
		req, _ := http.NewRequest(method, c.Base+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range c.Header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			log.Fatalf("%s %s didn’t answer", method, strings.SplitN(path, "?", 2)[0])
		}
		answer, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests && try < 6 {
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			time.Sleep(time.Duration(max(wait, 1)) * time.Second)
			continue
		}
		if resp.StatusCode >= 300 {
			log.Printf("%s %s: %s %s", method, strings.SplitN(path, "?", 2)[0], resp.Status, answer)
		}
		return resp.StatusCode, answer
	}
}

// Grant is a token from the client credentials grant.
func Grant(address string, form url.Values) string {
	resp, err := http.PostForm(address, form)
	if err != nil {
		log.Fatal("the token wasn’t asked for")
	}
	defer resp.Body.Close()
	var t struct {
		Token string `json:"access_token"`
	}
	json.NewDecoder(resp.Body).Decode(&t)
	if t.Token == "" {
		log.Fatalf("no token: %s", resp.Status)
	}
	return t.Token
}

// Base is an address as typed, over https, with suffix added to a bare name; one typed with
// http:// is a stand-in on this machine and stays as it is.
func Base(address, suffix string) string {
	a := strings.TrimSuffix(strings.TrimSpace(address), "/")
	if strings.HasPrefix(a, "http://") {
		return a
	}
	if a = strings.TrimPrefix(a, "https://"); suffix != "" && a != "" && !strings.Contains(a, ".") {
		a += suffix
	}
	return "https://" + a
}

// Credentials are what a CRM keeps of a connection it pulls with.
type Credentials struct {
	Address  string `json:"address"`
	ClientID string `json:"client_id"`
	Secret   string `json:"secret"`
	Token    string `json:"token"`
}

// Borrow is the connection a CRM in folder pulls from a system with (kind is salesforce,
// hubspot or zendesk), unsealed as the CRM unseals it: AES-GCM under SHA-256 of "crm seal", a
// zero byte and CRM_SEAL_KEY, bound to "pull". It is held in memory only: never printed,
// logged or written.
func Borrow(folder, kind string) Credentials {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(folder, "app.db")+"?mode=ro")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	var sealed []byte
	if err := db.QueryRow(`SELECT c.token FROM connection c JOIN integration i ON i.id = c.integration_id WHERE i.kind = ? AND c.token IS NOT NULL ORDER BY c.id DESC LIMIT 1`,
		kind).Scan(&sealed); err != nil {
		log.Fatalf("that CRM keeps no %s connection", kind)
	}
	sum := sha256.Sum256([]byte("crm seal\x00" + os.Getenv("CRM_SEAL_KEY")))
	block, _ := aes.NewCipher(sum[:])
	g, _ := cipher.NewGCM(block)
	if len(sealed) < g.NonceSize() {
		log.Fatal("that CRM’s connection is no sealed key")
	}
	plain, err := g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], []byte("pull"))
	if err != nil {
		log.Fatal("the connection doesn’t open with this CRM_SEAL_KEY")
	}
	var c Credentials
	json.Unmarshal(plain, &c)
	return c
}
