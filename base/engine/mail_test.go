package engine

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestAFetchIsBoundedByBytes(t *testing.T) {
	s := newStandIn()
	for i := range 20 {
		s.Deliver("support@x.example", Message{ID: fmt.Sprintf("<l%d@x.example>", i), From: "l@x.example", Text: strings.Repeat("w", 1<<20)})
	}
	got, next, err := standInBox{s, "support@x.example"}.Fetch(context.Background(), "")
	if err != nil || len(got) == 0 || len(got) > 4 || next != fmt.Sprint(len(got)) {
		t.Errorf("one fetch gave %d messages of 1 MB, next %q: %v", len(got), next, err)
	}
}
