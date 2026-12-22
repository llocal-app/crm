package app

import (
	"testing"

	"github.com/llocal-app/crm/base/copies"
)

func TestTheCopiesAreCopies(t *testing.T) {
	differences, err := copies.Differences(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range differences {
		t.Error(d)
	}
}
