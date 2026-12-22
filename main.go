package main

import (
	"embed"

	"github.com/llocal-app/crm/app"
)

//go:embed skills/README.md skills/.claude-plugin skills/.mcp.json skills/crm-*
var skills embed.FS

//go:embed docs/INTEGRATIONS.md
var integrations []byte

//go:embed web/src/styles/fonts/figtree-latin.woff2
var figtree []byte

//go:embed i18n/*.json
var words embed.FS

func main() {
	app.Run(app.Assets{Skills: skills, Integrations: integrations, Figtree: figtree, Words: words})
}
