package alderwood

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The world reads as a real company's: the sizes the seeds promise, every deal in its range
// and every stage used, nobody twice, and no word that gives it away.
func TestTheWorld(t *testing.T) {
	w := Make(time.Date(2026, 12, 11, 9, 0, 0, 0, time.Local))
	if len(w.Accounts) != 40 || len(w.People) != 120 || len(w.Deals) != 60 || len(w.Cases) != 30 || len(w.Tickets) != 40 || len(w.Leads) != 18 {
		t.Errorf("%d accounts, %d people, %d deals, %d cases, %d tickets, %d leads", len(w.Accounts), len(w.People), len(w.Deals), len(w.Cases), len(w.Tickets), len(w.Leads))
	}
	stages := map[int]int{}
	for _, d := range w.Deals {
		stages[d.Stage]++
		if d.Amount < 2000 || d.Amount > 120000 || d.Open() && (d.Close < -10 || d.Close > 122) || !d.Open() && (d.Close > 0 || d.Close < -182) {
			t.Errorf("%s: $%d closing in %d days", d.Name, d.Amount, d.Close)
		}
	}
	if len(stages) != len(Stages) {
		t.Errorf("stages used: %v", stages)
	}
	seen := map[string]bool{}
	for _, p := range w.People {
		for _, k := range []string{p.Email, p.Phone, p.Name()} {
			if k != "" && seen[k] {
				t.Errorf("%s is twice", k)
			}
			seen[k] = true
		}
	}
	for _, l := range w.Leads {
		if l.Became == nil && (seen[l.Email] || seen[l.Phone]) {
			t.Errorf("lead %s shares a contact's mail or phone", l.Email)
		}
	}
	for _, p := range w.People {
		if !strings.HasSuffix(p.Email, "@"+p.Account.Domain) || !strings.HasSuffix(p.Account.Domain, ".example.com") {
			t.Errorf("%s at %s: every address is at its company's .example.com", p.Email, p.Account.Domain)
		}
	}
	for _, l := range w.Leads {
		if !strings.HasSuffix(l.Email, ".example.com") {
			t.Errorf("lead %s: every address is at a .example.com", l.Email)
		}
	}
	var words []any
	for _, a := range w.Accounts {
		words = append(words, *a)
	}
	for _, p := range w.People {
		words = append(words, p.First, p.Last, p.Title, p.Email)
	}
	for _, l := range w.Leads {
		words = append(words, l.Company, l.Note, l.Email)
	}
	for _, d := range w.Deals {
		words = append(words, d.Name, d.About, d.Next, d.Why)
	}
	for _, c := range append(w.Cases, w.Tickets...) {
		words = append(words, c.Subject, c.Said, c.Note, c.Answer, c.Closing, c.Equipment)
	}
	for _, a := range w.Activities {
		words = append(words, a.Subject, a.Body)
	}
	if bad := regexp.MustCompile(`(?i)\btest|lorem|dummy|\bsample|\bfoo\b|asdf|%!`).FindString(fmt.Sprint(words, w.Products)); bad != "" {
		t.Errorf("the world says %q", bad)
	}
	if len(w.Activities) < 250 {
		t.Errorf("only %d activities", len(w.Activities))
	}
}
