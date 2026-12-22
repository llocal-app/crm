package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheKeyFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "harbor", "seal-key")
	t.Setenv("HARBOR_SEAL_KEY", "")
	t.Setenv("HARBOR_SEAL_KEY_FILE", file)
	spec := Spec{Name: "harbor"}
	made, err := spec.sealKey()
	fi, _ := os.Stat(file)
	again, _ := spec.sealKey()
	if err != nil || len(made) != 64 || fi.Mode().Perm() != 0o600 || again != made {
		t.Fatalf("the key made: %v, %d characters, %v, the same again: %t", err, len(made), fi.Mode().Perm(), again == made)
	}
	os.Chmod(file, 0o640)
	if _, err := spec.sealKey(); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("a key others can read: %v", err)
	}
	os.WriteFile(file, []byte("short\n"), 0o600)
	os.Chmod(file, 0o600)
	if _, err := spec.sealKey(); err == nil {
		t.Error("a file with no key in it was taken")
	}
	t.Setenv("HARBOR_SEAL_KEY", "a-key-of-more-than-thirty-two-characters")
	if _, err := spec.sealKey(); err == nil {
		t.Error("a key file beside HARBOR_SEAL_KEY was taken")
	}
}
