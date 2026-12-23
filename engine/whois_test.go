package engine

import (
	"fmt"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// Somebody there is who they are here by their email, by a name nobody shares, or by a person's word, and never by a name once
// what is theirs waits.
func TestWhoSomebodyIsHere(t *testing.T) {
	e := moving(t)
	joins := func(id int, name, email string) {
		must(e.DB().Exec(`INSERT INTO _user (id, llocal_id, name, email) VALUES (?, ?, ?, ?)`, id, fmt.Sprint("p", id), name, email))(t)
	}
	joins(50, "Tom Lindqvist", "tom@northwind.example")
	joins(51, "Sam Idowu", "sam@northwind.example")
	joins(52, "Kai Wen", "kai@northwind.example")
	who := func(p *base.ImportPlan) string {
		var all []string
		for _, u := range p.Mapping.Users {
			all = append(all, strings.Join(strings.Fields(fmt.Sprint(u.Source, " ", u.To, " ", u.By, map[bool]string{true: " chosen"}[u.Chosen], map[bool]string{true: fmt.Sprint(" like ", u.Like)}[u.Like != 0])), " "))
		}
		return strings.Join(all, ", ")
	}
	file := func() []byte {
		return zipped{
			"manifest.json": `{"version": 1, "source": "corkboard", "name": "Corkboard", "objects": [{"name": "Account", "count": 7, "fields": [{"name": "Name", "type": "text"}]}],
				"users": [{"id": "ana", "name": "A. Ortiz", "email": "ana@northwind.example"}, {"id": "tom1", "name": "Tom Lindqvist"}, {"id": "tom2", "name": "Tom  lindqvist"},
					{"id": "sam", "name": "Sam Idowu"}, {"id": "kai", "name": "Kai Wen"}, {"id": "kai2", "name": "K. Wen", "email": "kai@northwind.example"}, {"id": "jonas", "name": "Jonas Berg"}]}`,
			"objects/Account.ndjson": lines(
				map[string]any{"id": "1", "fields": map[string]any{"Name": "One"}, "owner": "ana"}, map[string]any{"id": "2", "fields": map[string]any{"Name": "Two"}, "owner": "tom1"},
				map[string]any{"id": "3", "fields": map[string]any{"Name": "Three"}, "owner": "tom2"}, map[string]any{"id": "4", "fields": map[string]any{"Name": "Four"}, "owner": "sam"},
				map[string]any{"id": "5", "fields": map[string]any{"Name": "Five"}, "owner": "kai"}, map[string]any{"id": "6", "fields": map[string]any{"Name": "Six"}, "owner": "kai2"},
				map[string]any{"id": "7", "fields": map[string]any{"Name": "Seven"}, "owner": "jonas"}),
		}.bytes(t)
	}
	r := upload(t, e, "corkboard.zip", file(), 1<<20)
	owns := func(id int) int64 {
		return e.countOf(t, `SELECT count(*) FROM record WHERE owner_id = ? AND id IN (SELECT record_id FROM external_ref)`, id)
	}
	for _, c := range []struct {
		why, is string
		do      func() *base.ImportPlan
	}{
		{"two of one name are nobody until somebody says, and an email comes before a name",
			"ana 1 email, tom1 0 like 50, tom2 0 like 50, sam 51 name, kai 0 like 52, kai2 52 email, jonas 0",
			func() *base.ImportPlan { return must(e.ImportMapping(ctx, ana, r.ID))(t) }},
		{"the one found by a name is somebody else", "ana 1 email, tom1 0 like 50, tom2 0 like 50, sam 0 chosen like 51, kai 0 like 52, kai2 52 email, jonas 0",
			func() *base.ImportPlan { return must(e.HandWaiting(ctx, ana, r.ID, "sam", 0))(t) }},
		{"one of the two is ours", "ana 1 email, tom1 0 like 50, tom2 50 chosen, sam 0 chosen like 51, kai 0 like 52, kai2 52 email, jonas 0",
			func() *base.ImportPlan { return must(e.HandWaiting(ctx, ana, r.ID, "tom2", 50))(t) }},
		{"it came as it was said, and the one who joined since is still asked about", "ana 1 email, tom1 0 like 50, tom2 50 chosen, sam 0 chosen like 51, kai 0 like 52, kai2 52 email, jonas 0 like 53",
			func() *base.ImportPlan {
				must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
				drain(t, e)
				must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
				drain(t, e)
				if owns(50) != 1 || owns(51) != 0 || owns(52) != 1 {
					t.Errorf("Tom, Sam and Kai own %d, %d, %d", owns(50), owns(51), owns(52))
				}
				joins(53, "Jonas Berg", "jonas@northwind.example")
				drain(t, e)
				return must(e.ImportMapping(ctx, ana, r.ID))(t)
			}},
		{"and is handed what waited", "ana 1 email, tom1 0 like 50, tom2 50 chosen, sam 0 chosen like 51, kai 0 like 52, kai2 52 email, jonas 53 chosen",
			func() *base.ImportPlan {
				p := must(e.HandWaiting(ctx, ana, r.ID, "jonas", 53))(t)
				if owns(53) != 1 {
					t.Errorf("Jonas owns %d", owns(53))
				}
				return p
			}},
	} {
		if got := who(c.do()); got != c.is {
			t.Errorf("%s: %s", c.why, got)
		}
	}
}
