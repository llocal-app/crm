package i18n

import (
	"os"
	"regexp"
	"testing"
)

func TestALanguageIsPicked(t *testing.T) {
	offered := []string{"en", "pl"}
	for _, c := range []struct{ choice, accept, want string }{
		{"", "pl-PL,pl;q=0.9,en;q=0.8", "pl"},
		{"", "de-DE,de;q=0.9", "en"},
		{"en", "pl-PL", "en"},
		{"de", "pl", "pl"},
		{Pseudo, "", Pseudo},
		{"", "fr, pl;q=0.5", "pl"},
	} {
		if got := Pick(c.choice, c.accept, offered, "en"); got != c.want {
			t.Errorf("%q %q: %s, want %s", c.choice, c.accept, got, c.want)
		}
	}
}

// {app} is how an app is called in a sentence, its article with it where it has one. What says "this" of it says "this app".
func TestAnAppIsCalledByItsOwnWord(t *testing.T) {
	raw, err := os.ReadFile("en.json")
	if err != nil {
		t.Fatal(err)
	}
	if said := regexp.MustCompile(`.*(?i:\b(the|this|an?) \{app[,}]).*`).FindAll(raw, -1); said != nil {
		t.Errorf("%q", said)
	}
}
