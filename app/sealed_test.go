package app

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inTheClear names each file of the data folder that holds one of the secrets as it is, so
// that a copy of the folder (a backup, "Download data") gives none of them away.
func (c *crm) inTheClear(secrets ...string) []string {
	c.t.Helper()
	var found []string
	filepath.WalkDir(c.data, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			c.t.Fatal(err)
		}
		for _, s := range secrets {
			if s != "" && bytes.Contains(body, []byte(s)) {
				found = append(found, filepath.Base(path)+" holds "+s[:min(8, len(s))]+"…")
			}
		}
		return nil
	})
	return found
}

// With no CRM_SEAL_KEY, or one too short to be a key, the CRM runs, says so in Setup, and refuses to keep a secret with a
// sentence that says what to set; nothing is kept in the data folder in its place.
func TestNoKeyNoSecrets(t *testing.T) {
	c := start(t)
	c.roster(ana)
	for _, key := range []string{"", "llocal-check-placeholder"} {
		c.e.SetKey(key)
		status, said, _ := c.ask(ana, "POST", "/api/setup/webhooks", map[string]any{"name": "Billing", "url": "https://93.184.215.14/hook"})
		if status != 409 || !strings.Contains(said, "CRM_SEAL_KEY") {
			t.Errorf("a secret kept with the key %q: %d %s", key, status, said)
		}
	}
	if entries, _ := os.ReadDir(c.data); len(entries) > 0 {
		for _, e := range entries {
			if strings.Contains(e.Name(), "key") {
				t.Errorf("the data folder holds %s", e.Name())
			}
		}
	}
}

// Run by yourself, the CRM keeps its key in the file CRM_SEAL_KEY_FILE names: made there at its
// first start, for its owner alone, and the same at every start after. A file others can read,
// one with no key in it, or a file beside CRM_SEAL_KEY is refused.
func TestTheKeyFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "llocal-crm", "seal-key")
	t.Setenv("CRM_SEAL_KEY", "")
	t.Setenv("CRM_SEAL_KEY_FILE", file)
	made, err := sealKey()
	fi, _ := os.Stat(file)
	again, _ := sealKey()
	if err != nil || len(made) != 64 || fi.Mode().Perm() != 0o600 || again != made {
		t.Fatalf("the key made: %v, %d characters, %v, the same again: %t", err, len(made), fi.Mode().Perm(), again == made)
	}
	os.Chmod(file, 0o640)
	if _, err := sealKey(); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("a key others can read: %v", err)
	}
	os.WriteFile(file, []byte("short\n"), 0o600)
	os.Chmod(file, 0o600)
	if _, err := sealKey(); err == nil {
		t.Error("a file with no key in it was taken")
	}
	t.Setenv("CRM_SEAL_KEY", testKey)
	if _, err := sealKey(); err == nil {
		t.Error("a key file beside CRM_SEAL_KEY was taken")
	}
}

// A sealed secret opens only where it was kept: someone who can write the file but holds no
// key, moving Ben's mailbox token onto Ana's connection, gets nothing read with it as hers.
func TestASealedSecretOpensOnlyWhereItWasKept(t *testing.T) {
	c, f := google(t)
	c.sync()
	f.mu.Lock()
	f.account = "ben@northwind.example"
	f.mu.Unlock()
	c.connect(ben, "google", "personal", nil)
	for _, move := range []string{
		`UPDATE connection SET token = (SELECT token FROM connection WHERE account = 'ben@northwind.example'), state = 'connected', error = '' WHERE account = 'ana@northwind.example'`,
		`UPDATE connection SET state = 'disconnected' WHERE account = 'ben@northwind.example'`,
		`UPDATE mailbox SET is_active = 0 WHERE address = 'ben@northwind.example'`,
	} {
		if _, err := c.DB.Exec(move); err != nil {
			t.Fatal(err)
		}
	}
	f.mu.Lock()
	before := f.calls
	f.mu.Unlock()
	c.sync()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls != before {
		t.Errorf("Ben's token, moved onto Ana's connection, was used there: %d calls", f.calls-before)
	}
}

// The signature of a customer's link never reaches the server's log, which an Admin reads on
// the CRM's page at llocal and could follow the link from as the customer: a request on a link
// that fails is logged, by the CRM and by the kit, with the link's id alone.
func TestALinksSignatureIsNeverLogged(t *testing.T) {
	out := capture(t)
	c := start(t)
	c.roster(ana, ben)
	path := c.shareQuote(ben, c.aQuote("Logmark", nil)["id"])
	if _, err := c.DB.Exec(`UPDATE quote_version SET sheet = '[]'`); err != nil {
		t.Fatal(err)
	}
	if status, said, _ := c.ask(signed{}, "GET", path, nil); status != 500 {
		t.Fatalf("the broken quote's page: %d %s", status, said)
	}
	_, signature, _ := strings.Cut(path, "-")
	if logged := out.String(); strings.Contains(logged, signature) || strings.Count(logged, "GET /quotes/1-") != 2 {
		t.Errorf("the log: %s", logged)
	}
}
