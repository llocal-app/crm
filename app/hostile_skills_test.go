package app

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// /skills is open to anyone, so it is walked the hostile way: nothing but the skills' own files
// comes out of it, however the path is bent, and nothing a stranger sends there is ever a
// person's or an Admin's.
func TestTheSkillsGiveNothingElse(t *testing.T) {
	c := start(t)
	c.roster(ana)
	for _, path := range []string{"/skills/../llocal.json", "/skills/..%2fllocal.json", "/skills/%2e%2e/go.mod", "/skills/crm-connect-slack/../../main.go",
		"/skills/crm-connect-slack/references/../../../skills.go", "/skills/crm-connect-slack/references/..%2f..%2f..%2fskills.go", "/skills/evals/README.md",
		"/skills/evals/check.sh", "/skills/.claude-plugin/plugin.json", "/skills/README.md", "/skills/crm-nothing", "/skills/crm-nothing.zip", "/skills/crm-connect-slack/SKILL.md/x",
		"/skills/crm-connect-slack/./SKILL.md", "/skills//etc/passwd", "/skills/crm-connect-slack//references/slack-console.md", "/skills/crm-connect-slack%00.zip",
		"/skills/llocal-crm.zip", "/skills/crm-skills.zip/x"} {
		status, said, _ := c.visit("GET", path, nil, "203.0.113.9")
		if status == 200 || strings.Contains(said, "package main") || strings.Contains(said, "CRM_SEAL_KEY") {
			t.Errorf("%s answered %d: %.120s", path, status, said)
		}
	}
	// What it serves is the skills' text, never a page the browser would run.
	for _, path := range []string{"/skills", "/skills/crm-agent-setup", "/skills/crm-connect-microsoft/manifests/permissions.json", "/skills/integrations.md"} {
		r := c.requestOpen(path)
		if r.Code != 200 || r.Header().Get("X-Content-Type-Options") != "nosniff" || strings.Contains(r.Header().Get("Content-Type"), "html") {
			t.Errorf("%s: %d %s", path, r.Code, r.Header().Get("Content-Type"))
		}
	}
	// A stranger asking the signed-in ways gets nothing.
	for _, path := range []string{"/api/setup/agent", "/api/skills", "/api/skills?name=crm-agent-setup"} {
		if status, _, _ := c.visit("GET", path, nil, "203.0.113.9"); status != 401 {
			t.Errorf("%s signed out: %d", path, status)
		}
	}
}

// requestOpen is a signed-out browser's request, answered whole.
func (c *crm) requestOpen(path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}
