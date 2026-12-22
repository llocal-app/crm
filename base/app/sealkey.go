package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func (s Spec) sealKey() (string, error) {
	name := s.env("SEAL_KEY")
	key, file := os.Getenv(name), os.Getenv(name+"_FILE")
	switch {
	case file == "":
		return key, nil
	case key != "":
		return "", fmt.Errorf("%s and %[1]s_FILE are both set: set one", name)
	}
	fi, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		b := make([]byte, 32)
		rand.Read(b)
		key = hex.EncodeToString(b)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(file, []byte(key+"\n"), 0o600); err != nil {
			return "", err
		}
		log.Printf("Made the seal key in %s. Keep that file, and a copy of it: with another key, every connection must be made again.", file)
		return key, nil
	}
	if err != nil {
		return "", err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s can be read by others (%v): it holds the seal key, so make it yours alone with chmod 600 %s", file, fi.Mode().Perm(), file)
	}
	raw, err := os.ReadFile(file)
	if key = strings.TrimSpace(string(raw)); err == nil && len(key) < 32 {
		err = fmt.Errorf("%s holds no key of 32 characters or more", file)
	}
	return key, err
}
