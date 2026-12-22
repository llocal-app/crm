// Package schema is the tables every app on the foundation shares: base.sql, and a file for each
// change since. An app takes each file into its own migrations, under its next number.
package schema

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed *.sql
var Files embed.FS

const first = "base.sql"

func files() []string {
	entries, _ := Files.ReadDir(".")
	names := []string{first}
	for _, entry := range entries {
		if entry.Name() != first {
			names = append(names, entry.Name())
		}
	}
	return names
}

// All is every file, in order: what a new app's shared tables are made by.
func All() string {
	var out strings.Builder
	for _, name := range files() {
		body, _ := Files.ReadFile(name)
		out.Write(body)
	}
	return out.String()
}

func split(file string) (number int, topic string) {
	before, after, _ := strings.Cut(file, "_")
	if number, err := strconv.Atoi(before); err == nil {
		return number, after
	}
	return 0, file
}

func taken(migrations string) (topics map[string]string, last int, err error) {
	found, err := filepath.Glob(filepath.Join(migrations, "*.sql"))
	topics = map[string]string{}
	for _, file := range found {
		number, topic := split(filepath.Base(file))
		topics[topic], last = file, max(last, number)
	}
	return topics, last, err
}

// Write takes into an app's migrations the files it does not have yet.
func Write(migrations string) error {
	topics, last, err := taken(migrations)
	if err != nil {
		return err
	}
	for _, name := range files() {
		_, topic := split(name)
		if topics[topic] != "" {
			continue
		}
		last++
		body, _ := Files.ReadFile(name)
		if err := os.WriteFile(filepath.Join(migrations, fmt.Sprintf("%03d_%s", last, topic)), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Differences says where an app's copies are not the files here. An app older than base.sql came to
// its tables its own way, so those are held by Missing.
func Differences(migrations string) ([]string, error) {
	topics, _, err := taken(migrations)
	var out []string
	for _, name := range files() {
		_, topic := split(name)
		body, _ := Files.ReadFile(name)
		copied, _ := os.ReadFile(topics[topic])
		if topics[topic] == "" || name != first && !bytes.Equal(body, copied) {
			out = append(out, fmt.Sprintf("base/sql/%s has no copy in %s that is the same: go run github.com/llocal-app/crm/base/cmd/copy", name, migrations))
		}
	}
	return out, err
}
