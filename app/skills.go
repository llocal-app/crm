package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/go-chi/chi/v5"
	"llocal.app/kit"

	"github.com/llocal-app/crm/base/i18n"
)

// The skills a company's own AI agent follows to set the CRM up (skills/, in the open SKILL.md
// format, which is also a Claude plugin): served signed out at the open path /skills, so an
// agent that can only fetch a page reads them, the whole plugin as /skills/crm-skills.zip and
// each skill as /skills/<name>.zip. Setup's Bring your agent hands a person the line to paste,
// with a checklist that ticks itself from what the CRM already knows.
//
//	GET /skills                  the index: the CRM's version and address, and each skill
//	GET /skills/<name>           a skill's SKILL.md; /skills/<name>/<file> its other files
//	GET /skills/integrations.md  docs/INTEGRATIONS.md, the guide to webhooks, addresses in and keys
//	GET /api/setup/agent         the checklist, for an Admin
//	GET /api/skills?name=        the skills, or one with its files, for an agent with no fetch

var skillTree fs.FS

// integrationsGuide is docs/INTEGRATIONS.md, served open beside the skills: what goes out and how to
// check it, how data comes in, the API and its limits, for this version.
var integrationsGuide []byte

type skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"crm_version"`
}

// skillList is each skill's frontmatter, in the order the folder lists them.
var skillList = sync.OnceValue(func() []skill {
	dirs, _ := fs.ReadDir(skillTree, "skills")
	var out []skill
	for _, d := range dirs {
		if !d.IsDir() || !strings.HasPrefix(d.Name(), "crm-") {
			continue
		}
		md, _ := fs.ReadFile(skillTree, "skills/"+d.Name()+"/SKILL.md")
		head, _, _ := strings.Cut(strings.TrimPrefix(string(md), "---\n"), "\n---\n")
		s := skill{}
		for _, line := range strings.Split(head, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
			value = strings.Trim(value, `"`)
			switch key {
			case "name":
				s.Name = value
			case "description":
				s.Description = value
			case "crm-version":
				s.Version = value
			}
		}
		out = append(out, s)
	}
	return out
})

// skillZip is the files under skills/<dir> (the whole plugin when dir is empty), as a zip whose
// paths start at name: a skill's zip is the folder Claude's apps take as one skill.
func skillZip(dir, name string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	root := path.Join("skills", dir)
	fs.WalkDir(skillTree, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		w, err := z.Create(path.Join(name, strings.TrimPrefix(p, root+"/")))
		if err != nil {
			return err
		}
		raw, _ := fs.ReadFile(skillTree, p)
		_, err = w.Write(raw)
		return err
	})
	z.Close()
	return b.Bytes()
}

var pluginZip = sync.OnceValue(func() []byte { return skillZip("", "llocal-crm") })

func skillRoutes(app *kit.App, a *api) {
	app.Get("/skills", a.skillIndex)
	app.Get("/skills/*", a.skillFile)
	app.Get("/skills/integrations.md", func(w http.ResponseWriter, r *http.Request) { serveSkill(w, "integrations.md", integrationsGuide) })
	app.Get("/api/setup/agent", a.as(a.checklist))
	app.Get("/api/skills", a.as(a.readSkill))
	app.Tool("GET /api/setup/agent", kit.Tool{Name: "setup_checklist", Title: "Read the setup checklist",
		Description: "For an Admin: Setup's Bring your agent as it stands. The CRM's version and address, where its skills are (skills, to fetch, and zip), whether it can keep keys yet (sealing: CRM_SEAL_KEY is set), and each step " +
			"(data: records moved in; mail: Google or Microsoft 365 connected; chat: Slack or a Teams channel; zoom; team: someone besides the owner may open the CRM, on llocal only) " +
			"with whether it is done, what did it (by), when, and the skills that do it. Each step ticks itself from what the CRM knows: read it again after a step to see it ticked."})
	app.Tool("GET /api/skills", kit.Tool{Name: "read_skill", Title: "Read a setup skill",
		Description: "The skills that set this CRM up (connecting Google, Microsoft 365, Slack, Teams and Zoom, and any other system through webhooks and keys; moving from Salesforce, HubSpot, Zendesk or a spreadsheet) " +
			"fill in accounts' and leads' company data from public pages, and work a rep's leads as a prospecting agent, " +
			"each written for this CRM's version. With no name: each skill's name and what it does. With a name: its SKILL.md and its other files, by path. Start with crm-agent-setup, " +
			"whose rules every other skill keeps. The same are open to fetch at the CRM's /skills.",
		Input: args("name? string: a skill's name, like crm-connect-slack")})
}

// skillIndex is the open page an agent starts from: plain text, so any fetch reads it as written.
func (a *api) skillIndex(w http.ResponseWriter, r *http.Request) {
	base := strings.TrimSuffix(a.e.URL, "/")
	var b strings.Builder
	fmt.Fprintf(&b, "# Skills for llocal CRM %s\n\nThe CRM at %s serves these, each written for its version, %s. Start with crm-agent-setup: every other skill keeps its rules.\n\n", Version, base, Version)
	for _, s := range skillList() {
		fmt.Fprintf(&b, "- %s: %s/skills/%s\n  %s\n", s.Name, base, s.Name, s.Description)
	}
	fmt.Fprintf(&b, "\nThe guide to webhooks out and in, keys and the API: %s/skills/integrations.md\n", base)
	fmt.Fprintf(&b, "\nA skill's other files are under its address, as its SKILL.md names them (references/…, manifests/…), and each is a zip at its address with .zip.\nAll of them, as one Claude plugin: %s/skills/crm-skills.zip\n", base)
	serveSkill(w, "index.md", []byte(b.String()))
}

// skillFile is one file of the skills, a skill's SKILL.md by its name alone, or a zip; nothing
// outside the skills is ever reachable here.
func (a *api) skillFile(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(chi.URLParam(r, "*"), "/")
	name, _, _ := strings.Cut(p, "/")
	known := slices.ContainsFunc(skillList(), func(s skill) bool { return s.Name == strings.TrimSuffix(name, ".zip") })
	switch {
	case p == "crm-skills.zip":
		serveSkill(w, p, pluginZip())
	case known && p == name && strings.HasSuffix(p, ".zip"):
		serveSkill(w, p, skillZip(strings.TrimSuffix(p, ".zip"), strings.TrimSuffix(p, ".zip")))
	case known && p == name:
		raw, _ := fs.ReadFile(skillTree, "skills/"+p+"/SKILL.md")
		serveSkill(w, "SKILL.md", raw)
	case known && fs.ValidPath(p):
		raw, err := fs.ReadFile(skillTree, "skills/"+p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		serveSkill(w, p, raw)
	default:
		http.NotFound(w, r)
	}
}

func serveSkill(w http.ResponseWriter, name string, raw []byte) {
	kind := mime.TypeByExtension(path.Ext(name))
	if ext := path.Ext(name); ext == ".md" || ext == ".toml" || ext == ".yaml" || kind == "" {
		kind = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	if strings.HasSuffix(name, ".zip") {
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(name)+`"`)
	}
	w.Write(raw)
}

// readSkill is the skills for an agent that has the CRM's tools and no way to fetch a page.
func (a *api) readSkill(v *base.Viewer, r *http.Request) (any, error) {
	name := r.URL.Query().Get("name")
	if name == "" {
		return map[string]any{"version": Version, "skills": skillList()}, nil
	}
	if !slices.ContainsFunc(skillList(), func(s skill) bool { return s.Name == name }) {
		return nil, base.Refusing(http.StatusNotFound, i18n.T("skills.none", "There is no skill of that name: read_skill with no name lists them."))
	}
	files := map[string]string{}
	fs.WalkDir(skillTree, "skills/"+name, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := fs.ReadFile(skillTree, p)
			files[strings.TrimPrefix(p, "skills/"+name+"/")] = string(raw)
		}
		return err
	})
	return map[string]any{"name": name, "version": Version, "files": files}, nil
}

// step is one of the checklist's, as the CRM knows it: done, what did it and when.
type step struct {
	Key    string   `json:"key"`
	Done   bool     `json:"done"`
	By     string   `json:"by,omitempty"`
	At     *string  `json:"at,omitempty"`
	People int      `json:"people,omitempty"`
	Skills []string `json:"skills"`
}

// checklist is Bring your agent's: each step ticks itself from what is already here, so it
// ticks as an agent works whatever way it took (a screen, a tool, a person by hand).
func (a *api) checklist(v *base.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	apps, err := a.e.Apps(ctx, v)
	if err != nil {
		return nil, err
	}
	runs, err := a.e.Imports(ctx, v)
	if err != nil {
		return nil, err
	}
	channels, err := a.e.TeamsChannels(ctx, v)
	if err != nil {
		return nil, err
	}
	data := step{Key: "data", Skills: []string{"crm-migrate-salesforce", "crm-migrate-hubspot", "crm-migrate-zendesk", "crm-import-spreadsheet"}}
	mail := step{Key: "mail", Skills: []string{"crm-connect-google", "crm-connect-microsoft"}}
	chat := step{Key: "chat", Skills: []string{"crm-connect-slack", "crm-connect-microsoft"}}
	zoom := step{Key: "zoom", Skills: []string{"crm-connect-zoom"}}
	if i := slices.IndexFunc(runs, func(run *base.ImportRun) bool { return run.State == "done" && !run.DryRun }); i >= 0 {
		data.Done, data.By, data.At = true, runs[i].Kind, runs[i].FinishedAt
	}
	for _, app := range apps {
		into := map[string]*step{"google": &mail, "microsoft": &mail, "slack": &chat, "zoom": &zoom}[app.Kind]
		if app.State == "ready" && !into.Done {
			into.Done, into.By, into.At = true, app.Kind, app.TestedAt
		}
	}
	if len(channels) > 0 && !chat.Done {
		chat.Done, chat.By = true, "teams"
	}
	steps := []step{data, mail, chat, zoom}
	if peopleAt() == "llocal" {
		n, err := a.people.present(ctx)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step{Key: "team", Done: n > 1, People: n, Skills: []string{"crm-agent-setup"}})
	}
	base := strings.TrimSuffix(a.e.URL, "/")
	return map[string]any{"version": Version, "address": base, "skills": base + "/skills", "zip": base + "/skills/crm-skills.zip", "sealing": a.e.Sealing(), "steps": steps}, nil
}
