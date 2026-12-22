package engine

import (
	"fmt"
	"strings"
	"testing"
)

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
