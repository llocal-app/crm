package engine

import (
	"testing"
)

func TestAFlowHearsOfTheSettings(t *testing.T) {
	y := newQuay(t)
	ctx := t.Context()
	y.StartsOn("rota")
	log := []Step{{Do: "log", Message: "{{setup.what}} {{setup.did}}: {{setup.name}} {{setup.id}}, by {{person.name}}"}}
	all := y.on(FlowSpec{Name: "All", Trigger: setUp, Steps: []Step{{Do: "log", Message: "{{setup.what}} {{setup.did}}: {{setup.name}} {{setup.changed.join(\", \")}}, by {{person.name}}"}}})
	rotas := y.on(FlowSpec{Name: "Rotas", Trigger: setUp, Detail: Detail{Kinds: []string{"rota"}}, Steps: log})
	y.drain()
	arranged := func(what, did string) {
		t.Helper()
		if err := y.Write(ctx, y.cal, func(w *Work) error { return w.Arranged(what, did, "Night watch", 7) }); err != nil {
			t.Fatal(err)
		}
		y.drain()
	}
	was, err := y.Company(ctx, y.ada)
	if err != nil {
		t.Fatal(err)
	}
	now := *was
	now.Name, now.LargestFile = "Harbor and sons", 80
	if err := y.SetCompany(ctx, y.ada, now); err != nil {
		t.Fatal(err)
	}
	y.drain()
	arranged("rota", "made")
	arranged("somebody's own", "made")
	const rota = "done:\nrota made: Night watch 7, by Cal"
	if got, want := y.said(all), "done:\ncompany changed: company largest_file, name, by Ada\ndone:\nrota made: Night watch , by Cal"; got != want {
		t.Errorf("one that hears of all: %q, want %q", got, want)
	}
	if got := y.said(rotas); got != rota {
		t.Errorf("one that hears of rotas: %q", got)
	}
	if _, err := y.SaveFlow(ctx, y.ada, FlowSpec{Name: "Tides", Trigger: setUp, Detail: Detail{Kinds: []string{"tide"}}, Steps: log}); err == nil {
		t.Error("a flow hears of what nothing tells of")
	}
}
