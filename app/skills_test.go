package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	osexec "os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/app"
)

// Each skill is in the open SKILL.md format, named for its folder, written for this version of
// the CRM and saying so, keeping crm-agent-setup's rules, ending by giving the page where its work
// is seen, with the vendor's click path as last checked and dated beside it; the plugin they make
// is this version's, and the README lists them all.
func TestEachSkillIsWrittenForThisVersion(t *testing.T) {
	listed := (&app.App{Spec: app.Spec{Name: "crm", Skills: assets.Skills}}).SkillList()
	dirs, _ := filepath.Glob("skills/crm-*")
	if len(dirs) != 15 {
		t.Fatalf("the skills: %v", dirs)
	}
	readme, _ := os.ReadFile("skills/README.md")
	dated := regexp.MustCompile(`20\d\d-\d\d-\d\d`)
	for _, dir := range dirs {
		name := filepath.Base(dir)
		md, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(listed, func(s app.Skill) bool { return s.Name == name })
		if i < 0 {
			t.Errorf("%s: its frontmatter's name is not its folder's", name)
			continue
		}
		s := listed[i]
		if s.Description == "" || len(s.Description) > 1024 || s.Version != Version {
			t.Errorf("%s: a description of %d characters, written for %q", name, len(s.Description), s.Version)
		}
		if !bytes.Contains(md, []byte("Written for llocal CRM "+Version+".")) || !bytes.Contains(md, []byte("license: MIT")) {
			t.Errorf("%s doesn't say the version it was written for", name)
		}
		if name != "crm-agent-setup" && !bytes.Contains(md, []byte("follow `crm-agent-setup`")) && !bytes.Contains(md, []byte("Follow `crm-agent-setup`")) {
			t.Errorf("%s doesn't send the agent to crm-agent-setup's rules first", name)
		}
		// Every piece of work ends at its page: the address is given, and opened where the agent drives a browser.
		if _, end, _ := strings.Cut(string(md), "\n## End with its page\n"); !strings.Contains(strings.Join(strings.Fields(end), " "), "as a link, and open it in the browser you drive, if you drive one") {
			t.Errorf("%s doesn't end by giving its page and opening it", name)
		}
		refs, _ := filepath.Glob(filepath.Join(dir, "references", "*.md"))
		if len(refs) == 0 {
			t.Errorf("%s has no references", name)
		}
		for _, ref := range refs {
			if raw, _ := os.ReadFile(ref); !dated.Match(raw) {
				t.Errorf("%s doesn't say when it was last checked", ref)
			}
		}
		if !bytes.Contains(readme, []byte("`"+name+"`")) {
			t.Errorf("skills/README.md doesn't list %s", name)
		}
	}
	var plugin struct{ Name, Version string }
	raw, _ := os.ReadFile("skills/.claude-plugin/plugin.json")
	if err := json.Unmarshal(raw, &plugin); err != nil || plugin.Version != Version {
		t.Errorf("the plugin: %v %+v", err, plugin)
	}
	// Claude's plugin directory takes nothing from it but Markdown, JSON and images: no script, no
	// tool's config. The evals live outside it, in evals/skills.
	filepath.WalkDir("skills", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, _ := os.ReadFile(p)
		if !slices.Contains([]string{".md", ".json", ".png"}, filepath.Ext(p)) || bytes.HasPrefix(raw, []byte("#!")) {
			t.Errorf("the plugin holds %s, which Claude's plugin directory refuses", p)
		}
		return nil
	})
}

// What a skill hands over is what the CRM asks for: Slack's manifest is the one the CRM writes,
// with its address left to fill in, and Microsoft's permissions are the ones it asks Entra for.
func TestTheSkillsManifestsAreTheCRMs(t *testing.T) {
	c := start(t)
	c.roster(ana)
	apps := map[string]map[string]any{}
	for _, a := range c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any) {
		apps[a.(map[string]any)["kind"].(string)] = a.(map[string]any)
	}
	written := strings.NewReplacer("https://crm.example.llocal.app", "<crm>", "crm.example.llocal.app", "<crm-host>", "Our CRM", "<Company> CRM").Replace(apps["slack"]["manifest"].(string))
	var crm, skill any
	json.Unmarshal([]byte(written), &crm)
	raw, _ := os.ReadFile("skills/crm-connect-slack/manifests/slack-app.json")
	if err := json.Unmarshal(raw, &skill); err != nil || !reflect.DeepEqual(crm, skill) {
		t.Errorf("Slack's manifest in the skill is not the CRM's (%v):\n%s", err, written)
	}
	graph := map[string]string{"openid": "37f7f235-527c-4136-accd-4a02d197296e", "email": "64a6cdd6-aab1-4aaf-94b8-3cc8405e90d0", "offline_access": "7427e0e9-2fba-42fe-b0c0-848c9e6a8182",
		"User.Read": "e1fe6dd8-ba31-4d61-89e7-88639da4683d", "Mail.ReadWrite": "024d486e-b451-40bb-833d-3e66d98c5c73", "Mail.Send": "e383f46e-2787-4529-855e-0e479a3ffac0",
		"Calendars.ReadWrite": "1ec239c2-d7c9-4623-a91a-a9775856bb36"}
	var asked []string
	for _, s := range apps["microsoft"]["scopes"].([]any) {
		asked = append(asked, graph[s.(string)])
	}
	var manifest struct {
		RequiredResourceAccess []struct {
			ResourceAppID  string `json:"resourceAppId"`
			ResourceAccess []struct{ ID, Type string }
		} `json:"requiredResourceAccess"`
	}
	raw, _ = os.ReadFile("skills/crm-connect-microsoft/manifests/permissions.json")
	json.Unmarshal(raw, &manifest)
	var given []string
	for _, a := range manifest.RequiredResourceAccess[0].ResourceAccess {
		if a.Type == "Scope" {
			given = append(given, a.ID)
		}
	}
	if !slices.Equal(asked, given) || manifest.RequiredResourceAccess[0].ResourceAppID != "00000003-0000-0000-c000-000000000000" {
		t.Errorf("Microsoft's permissions: the CRM asks %v, the skill gives %v", asked, given)
	}
}

// The skills are open to anyone, as plain text an agent's fetch reads as written, from the
// CRM's own address; the whole plugin and each skill come as a zip.
func TestTheSkillsAreServedOpen(t *testing.T) {
	c := start(t)
	status, index, _ := c.visit("GET", "/skills", nil, "198.51.100.7")
	if status != 200 || !strings.HasPrefix(index, "# Skills for llocal CRM "+Version+"\n") || !strings.Contains(index, "- crm-connect-slack: https://crm.example.llocal.app/skills/crm-connect-slack\n") {
		t.Fatalf("the index: %d\n%s", status, index)
	}
	if status, md, _ := c.visit("GET", "/skills/crm-connect-slack", nil, "198.51.100.7"); status != 200 || !strings.HasPrefix(md, "---\nname: crm-connect-slack\n") {
		t.Errorf("a skill: %d %.80s", status, md)
	}
	if status, md, _ := c.visit("GET", "/skills/crm-agent-setup/references/moving.md", nil, "198.51.100.7"); status != 200 || !strings.HasPrefix(md, "# The road every move takes") {
		t.Errorf("a reference: %d %.80s", status, md)
	}
	unzip := func(path string) []string {
		status, raw, _ := c.visit("GET", path, nil, "198.51.100.7")
		z, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
		if status != 200 || err != nil {
			t.Fatalf("%s: %d %v", path, status, err)
		}
		var names []string
		for _, f := range z.File {
			names = append(names, f.Name)
		}
		return names
	}
	whole := unzip("/skills/crm-skills.zip")
	for _, want := range []string{"llocal-crm/.claude-plugin/plugin.json", "llocal-crm/.mcp.json", "llocal-crm/README.md", "llocal-crm/crm-agent-setup/SKILL.md",
		"llocal-crm/crm-connect-slack/manifests/slack-app.json", "llocal-crm/crm-migrate-salesforce/references/salesforce-setup.md"} {
		if !slices.Contains(whole, want) {
			t.Errorf("the plugin's zip lacks %s: %v", want, whole)
		}
	}
	if one := unzip("/skills/crm-connect-google.zip"); !slices.Equal(one, []string{"crm-connect-google/SKILL.md", "crm-connect-google/references/google-console.md"}) {
		t.Errorf("one skill's zip: %v", one)
	}
}

// Bring your agent's checklist ticks itself from what the CRM knows, whichever way the work was
// done: Slack tested, people let in at llocal, a mailbox's app tested, a spreadsheet moved. It
// is an Admin's, its tool reads and never writes, and where the CRM runs by itself there is no
// team to invite.
func TestTheChecklistTicksItself(t *testing.T) {
	c, _, _ := slackCRM(t)
	steps := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, s := range c.get(ana, "GET", "/api/setup/agent", nil)["steps"].([]any) {
			out[s.(map[string]any)["key"].(string)] = s.(map[string]any)
		}
		return out
	}
	done := func(s map[string]map[string]any) string {
		var keys []string
		for _, key := range []string{"data", "mail", "chat", "zoom", "team"} {
			if s[key] != nil && s[key]["done"] == true {
				keys = append(keys, key)
			}
		}
		return strings.Join(keys, " ")
	}
	got := steps()
	if done(got) != "chat team" || got["chat"]["by"] != "slack" || got["team"]["people"] != float64(5) || len(got) != 5 || fmt.Sprint(got["data"]["skills"]) != "[crm-migrate-salesforce crm-migrate-hubspot crm-migrate-zendesk crm-import-spreadsheet]" {
		t.Fatalf("Slack tested and five people: %v", got)
	}
	f := newFake(t, "google", "ana@northwind.example")
	for k, v := range f.hosts() {
		c.e.Hosts[k] = v
	}
	c.get(ana, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
	c.connect(ana, "google", "test", nil)
	plan := c.move(ana, "Accounts.csv", []byte("Account Name,Phone\nAcme Supply,555-0100\n"), 1<<20)
	c.load(ana, plan, true, false)
	if got = steps(); done(got) != "mail chat team" {
		t.Errorf("a trial is not a move: %v", done(got))
	}
	c.load(ana, plan, false, false)
	if got = steps(); done(got) != "data mail chat team" || got["data"]["by"] != "spreadsheet" || got["mail"]["by"] != "google" || got["data"]["at"] == nil {
		t.Errorf("a mailbox's app tested and a sheet moved: %v", got)
	}
	if c.writes(func() {
		if text, failed := c.call(ana, "setup_checklist", nil); failed || !strings.Contains(text, `"version":"`+Version+`"`) || !strings.Contains(text, `"skills":"https://crm.example.llocal.app/skills"`) {
			t.Errorf("the checklist, as an agent reads it: %s", text)
		}
	}) {
		t.Error("reading the checklist wrote to the file")
	}
	if status, _, _ := c.ask(ben, "GET", "/api/setup/agent", nil); status != 403 {
		t.Errorf("the checklist for a Sales manager: %d", status)
	}
	if _, failed := c.call(ben, "setup_checklist", nil); !failed {
		t.Error("the checklist's tool answered a Sales manager")
	}
	t.Setenv("LLOCAL_URL", "https://crm.example.com")
	if got = steps(); got["team"] != nil || len(got) != 4 {
		t.Errorf("run by itself: %v", got)
	}

	// Teams alone is chat too.
	c = start(t)
	c.roster(ana)
	tm := newTeams(t)
	c.e.Hosts = tm.hosts()
	c.get(ana, "POST", "/api/setup/teams", map[string]any{"name": "Wins", "url": tm.address()})
	if got = steps(); got["chat"]["done"] != true || got["chat"]["by"] != "teams" {
		t.Errorf("a Teams channel: %v", got["chat"])
	}
}

// read_skill gives an agent that can't fetch a page the same skills, and refuses a name that is none.
func TestTheSkillsAsATool(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	if c.writes(func() {
		list, failed := c.call(rep, "read_skill", nil)
		var got struct{ Skills []app.Skill }
		json.Unmarshal([]byte(list), &got)
		if failed || len(got.Skills) != 15 || got.Skills[0].Name != "crm-agent-setup" {
			t.Errorf("the list: %.300s", list)
		}
		one, failed := c.call(rep, "read_skill", map[string]any{"name": "crm-migrate-salesforce"})
		var skill struct{ Files map[string]string }
		json.Unmarshal([]byte(one), &skill)
		if failed || !strings.HasPrefix(skill.Files["SKILL.md"], "---\nname: crm-migrate-salesforce\n") || skill.Files["references/data-export.md"] == "" {
			t.Errorf("one skill: %.300s", one)
		}
		if said, failed := c.call(rep, "read_skill", map[string]any{"name": "../llocal.json"}); !failed || said != "There is no skill of that name: read_skill with no name lists them." {
			t.Errorf("a name that is no skill: %s", said)
		}
	}) {
		t.Error("reading a skill wrote to the file")
	}
}

// The transcripts kept in evals/skills hold no secret, by gitleaks' rules and the skills' own;
// and those rules catch what the skills move, planted in a transcript of a copy.
func TestTheEvalsHoldNoSecret(t *testing.T) {
	if _, err := osexec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks isn't installed")
	}
	if out, err := osexec.Command("evals/skills/check.sh").CombinedOutput(); err != nil {
		t.Fatalf("a transcript holds a secret:\n%s", out)
	}
	copied := t.TempDir()
	for _, f := range []string{"check.sh", ".gitleaks.toml"} {
		raw, _ := os.ReadFile("evals/skills/" + f)
		os.WriteFile(filepath.Join(copied, f), raw, 0o755)
	}
	for name, leak := range map[string]string{
		"link":  "Opened http://localhost:8370/_llocal/login?link=" + strings.Repeat("Qx7", 8),
		"teams": "https://prod.environment.api.powerplatform.com/powerautomate/automations/direct/workflows/abc/triggers/manual/paths/invoke?api-version=1&sig=" + strings.Repeat("aZ9", 9),
		"key":   "export CRM_SEAL_KEY=" + strings.Repeat("3f9a1c0b", 8),
		"slack": "Bot User OAuth Token: xox" + "b-123456789012-1234567890123-" + strings.Repeat("Ab3d", 6),
	} {
		os.WriteFile(filepath.Join(copied, "planted.md"), []byte("A transcript.\n"+leak+"\n"), 0o644)
		if out, err := osexec.Command(filepath.Join(copied, "check.sh")).CombinedOutput(); err == nil {
			t.Errorf("the check let a planted %s through:\n%s", name, out)
		}
	}
}

// The skills promise that a secret never passes through an agent: a box one is pasted into shows
// dots to whatever reads the page, which a plain password box does not.
func TestASecretsBoxShowsDots(t *testing.T) {
	boxes := 0
	err := filepath.WalkDir("web/src/app", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		raw, err := os.ReadFile(path)
		boxes += bytes.Count(raw, []byte("(appSecret)="))
		if bytes.Contains(raw, []byte(`type="password"`)) {
			t.Errorf("%s has a plain password box: use appSecret", path)
		}
		return err
	})
	if err != nil || boxes < 8 {
		t.Errorf("%d boxes for secrets: %v", boxes, err)
	}
}
