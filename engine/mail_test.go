package engine

import (
	"fmt"
	"strings"
	"testing"
)

// A mailbox gives a slice of its mail bounded by bytes as well as by count: twenty messages
// of 1 MB never come at once.
func TestAFetchIsBoundedByBytes(t *testing.T) {
	s := newStandIn()
	for i := range 20 {
		s.Deliver("support@x.example", Message{ID: fmt.Sprintf("<l%d@x.example>", i), From: "l@x.example", Text: strings.Repeat("w", 1<<20)})
	}
	got, next, err := standInBox{s, "support@x.example"}.Fetch(ctx, "")
	if err != nil || len(got) == 0 || len(got) > 4 || next != fmt.Sprint(len(got)) {
		t.Errorf("one fetch gave %d messages of 1 MB, next %q: %v", len(got), next, err)
	}
}

// What is kept of the files a mail arrived with is their names, written plainly, and their
// sizes, fifty at most: the files stay at the provider.
func TestAMailKeepsTheNamesOfItsFiles(t *testing.T) {
	files := []Attachment{Carried("Contract\n  redlines.pdf", []byte("%PDF-1.4 redline"))}
	for i := range 60 {
		files = append(files, Carried(fmt.Sprintf("photo %d.jpg", i), []byte("\xff\xd8")))
	}
	got := attachedOf(files)
	if !strings.HasPrefix(got, `[{"name":"Contract redlines.pdf","size":16},{"name":"photo 0.jpg","size":2}`) || strings.Count(got, `"name"`) != 50 {
		t.Errorf("kept: %.200s", got)
	}
	if attachedOf(nil) != "[]" {
		t.Errorf("none kept: %s", attachedOf(nil))
	}
}
