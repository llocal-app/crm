package app

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

type Skill struct {
	Name        string
	Description string
	Version     string
}

func (a *App) prefix() string { return a.Name + "-" }

func (a *App) SkillList() []Skill {
	dirs, _ := fs.ReadDir(a.Skills, "skills")
	var out []Skill
	for _, d := range dirs {
		if !d.IsDir() || !strings.HasPrefix(d.Name(), a.prefix()) {
			continue
		}
		md, _ := fs.ReadFile(a.Skills, "skills/"+d.Name()+"/SKILL.md")
		head, _, _ := strings.Cut(strings.TrimPrefix(string(md), "---\n"), "\n---\n")
		s := Skill{}
		for _, line := range strings.Split(head, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
			value = strings.Trim(value, `"`)
			switch key {
			case "name":
				s.Name = value
			case "description":
				s.Description = value
			case a.prefix() + "version":
				s.Version = value
			}
		}
		out = append(out, s)
	}
	return out
}

func (a *App) listed() []map[string]string {
	out := []map[string]string{}
	for _, s := range a.SkillList() {
		out = append(out, map[string]string{"name": s.Name, "description": s.Description, a.Name + "_version": s.Version})
	}
	return out
}

func (a *App) hasSkill(name string) bool {
	return slices.ContainsFunc(a.SkillList(), func(s Skill) bool { return s.Name == name })
}

func (a *App) skillZip(dir, name string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	root := path.Join("skills", dir)
	fs.WalkDir(a.Skills, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		w, err := z.Create(path.Join(name, strings.TrimPrefix(p, root+"/")))
		if err != nil {
			return err
		}
		raw, _ := fs.ReadFile(a.Skills, p)
		_, err = w.Write(raw)
		return err
	})
	z.Close()
	return b.Bytes()
}

func (a *App) skillRoutes(on shared) {
	if a.Skills == nil {
		return
	}
	on.Get("/skills", a.skillIndex)
	on.Get("/skills/*", a.skillFile)
	if a.Guide != nil {
		on.Get("/skills/integrations.md", func(w http.ResponseWriter, r *http.Request) { serveSkill(w, "integrations.md", a.Guide) })
	}
	on.Get("/api/setup/agent", a.As(a.checklist))
	on.Get("/api/skills", a.As(a.readSkill))
	on.Tool("GET /api/setup/agent", kit.Tool{Name: "setup_checklist", Title: "Read the setup checklist",
		Description: "For an Admin: Setup's Bring your agent as it stands. The version and address, where the skills are (skills, to fetch, and zip), whether keys can be kept yet (sealing, by the secret named key), and each step " +
			"with whether it is done, what did it (by), when, and the skills that do it. Each step ticks itself from what {app} knows: read it again after a step to see it ticked."})
	on.Tool("GET /api/skills", kit.Tool{Name: "read_skill", Title: "Read a setup skill",
		Description: "The skills that set {app} up, each written for its version. With no name: each skill's name and what it does. With a name: its SKILL.md and its other files, by path. " +
			"Start with {name}-agent-setup, whose rules every other skill keeps. The same are open to fetch at /skills.",
		Input: Args("name? string: a skill's name")})
}

func (a *App) skillIndex(w http.ResponseWriter, r *http.Request) {
	at := a.E.Address("")
	var b strings.Builder
	fmt.Fprintf(&b, "# Skills for llocal %s %s\n\n%s\n\n", a.Title, a.Version, i18n.T("skills.index", "{app, upper} at {address} serves these, each written for its version, {version}. Start with {first}: every other skill keeps its rules.", "address", at, "version", a.Version, "first", a.prefix()+"agent-setup"))
	for _, s := range a.SkillList() {
		fmt.Fprintf(&b, "- %s: %s/skills/%s\n  %s\n", s.Name, at, s.Name, s.Description)
	}
	if a.Guide != nil {
		fmt.Fprintf(&b, "\nThe guide to webhooks out and in, keys and the API: %s/skills/integrations.md\n", at)
	}
	fmt.Fprintf(&b, "\nA skill's other files are under its address, as its SKILL.md names them (references/…, manifests/…), and each is a zip at its address with .zip.\nAll of them, as one plugin: %s/skills/%sskills.zip\n", at, a.prefix())
	serveSkill(w, "index.md", []byte(b.String()))
}

func (a *App) skillFile(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(chi.URLParam(r, "*"), "/")
	name, _, _ := strings.Cut(p, "/")
	bare, zipped := strings.CutSuffix(p, ".zip")
	switch {
	case p == a.prefix()+"skills.zip":
		serveSkill(w, p, a.skillZip("", "llocal-"+a.Name))
	case zipped && a.hasSkill(bare):
		serveSkill(w, p, a.skillZip(bare, bare))
	case !a.hasSkill(name) || !fs.ValidPath(p):
		http.NotFound(w, r)
	case p == name:
		raw, _ := fs.ReadFile(a.Skills, "skills/"+p+"/SKILL.md")
		serveSkill(w, "SKILL.md", raw)
	default:
		raw, err := fs.ReadFile(a.Skills, "skills/"+p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		serveSkill(w, p, raw)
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

func (a *App) readSkill(v *engine.Viewer, r *http.Request) (any, error) {
	name := r.URL.Query().Get("name")
	if name == "" {
		return map[string]any{"version": a.Version, "skills": a.listed()}, nil
	}
	if !a.hasSkill(name) {
		return nil, engine.Refusing(http.StatusNotFound, i18n.T("skills.none", "There is no skill of that name: read_skill with no name lists them."))
	}
	files := map[string]string{}
	fs.WalkDir(a.Skills, "skills/"+name, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := fs.ReadFile(a.Skills, p)
			files[strings.TrimPrefix(p, "skills/"+name+"/")] = string(raw)
		}
		return err
	})
	return map[string]any{"name": name, "version": a.Version, "files": files}, nil
}

type Step struct {
	Key    string   `json:"key"`
	Done   bool     `json:"done"`
	By     string   `json:"by,omitempty"`
	At     *string  `json:"at,omitempty"`
	People int      `json:"people,omitempty"`
	Skills []string `json:"skills"`
}

func (a *App) checklist(v *engine.Viewer, r *http.Request) (any, error) {
	steps, err := a.Checklist(r.Context(), v)
	if err != nil {
		return nil, err
	}
	at := a.E.Address("")
	return map[string]any{"version": a.Version, "address": at, "skills": at + "/skills", "zip": at + "/skills/" + a.prefix() + "skills.zip", "sealing": a.E.Sealing(), "key": strings.ToUpper(a.E.App) + "_SEAL_KEY", "steps": steps}, nil
}

func (a *App) steps(ctx context.Context, v *engine.Viewer) ([]Step, error) {
	moving, err := a.Moving(ctx, v, a.prefix()+"import-spreadsheet")
	if err != nil {
		return nil, err
	}
	team, err := a.Team(ctx, a.prefix()+"agent-setup")
	return append([]Step{moving}, team...), err
}

func (a *App) Moving(ctx context.Context, v *engine.Viewer, skills ...string) (Step, error) {
	step := Step{Key: "data", Skills: skills}
	runs, err := a.E.Imports(ctx, v)
	if i := slices.IndexFunc(runs, func(run *engine.ImportRun) bool { return run.State == "done" && !run.DryRun && run.Kind != "sample" }); i >= 0 {
		step.Done, step.By, step.At = true, runs[i].Kind, runs[i].FinishedAt
	}
	return step, err
}

func (a *App) Team(ctx context.Context, skills ...string) ([]Step, error) {
	if peopleAt() != "llocal" {
		return nil, nil
	}
	n, err := a.People(ctx)
	return []Step{{Key: "team", Done: n > 1, People: n, Skills: skills}}, err
}
