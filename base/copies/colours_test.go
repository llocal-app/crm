package copies

import (
	"testing"
	"testing/fstest"

	"github.com/llocal-app/crm/base/web"
)

func TestNoColourIsWrittenByHand(t *testing.T) {
	found, err := coloured(web.Files, "look")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		t.Error(one)
	}
	made := func(name, src string) fstest.MapFS { return fstest.MapFS{name: {Data: []byte(src)}} }
	for name, src := range map[string]string{
		"a.css": ".a{color:#fff}", "b.css": ".a{box-shadow:0 1px rgb(0 0 0 / .1)}", "c.css": ".a{fill:oklch(.5 .1 var(--h))}", "d.css": ".a{color:white}",
		"a.ts": "x = '#c9cdd6'", "b.ts": "@Component({ styles: `b{border:1px solid #ccc}` })", "c.ts": "template: `<path fill=\"#fff\" />`",
	} {
		if found, _ := coloured(made(name, src)); len(found) != 1 {
			t.Errorf("%s in %s: %v", src, name, found)
		}
	}
	for name, src := range map[string]string{
		"a.css": ".a{color:var(--ink);mask:linear-gradient(#000,#0000);fill:oklch(var(--hue-ink) var(--h));box-shadow:0 1px rgb(var(--shade) / .1);white-space:nowrap}",
		"a.ts":  "template: `<button #add type=\"button\" #bad (click)=\"open(add)\">&#8203;</button>`", "colours.css": ":root{--a:#fff}",
	} {
		if found, _ := coloured(made(name, src)); len(found) != 0 {
			t.Errorf("%s in %s: %v", src, name, found)
		}
	}
}
