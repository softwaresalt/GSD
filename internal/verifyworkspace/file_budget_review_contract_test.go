package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileBudgetSelectedRevisionAndDurableOwnerGuidance(t *testing.T) {
	root := harnessArchitectRepoRoot(t)
	for _, rel := range []string{
		"templates/agents/_orchestrator.agent.md.tmpl", "templates/self-install/agents/_orchestrator.agent.md.tmpl",
		".github/agents/_orchestrator.agent.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "--revision refs/heads/{selected_branch}") {
			t.Errorf("%s must validate the selected revision before dispatch", rel)
		}
		text := string(raw)
		if !strings.Contains(text, "refs/heads/{selected_branch}") || !strings.Contains(text, "verified Plan PR merge commit") {
			t.Errorf("%s must use the verified Plan merge until the explicit branch ref exists", rel)
		}
	}
	for _, rel := range []string{
		"templates/agents/_ship.agent.md.tmpl", "templates/self-install/agents/_ship.agent.md.tmpl",
		".github/agents/_ship.agent.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, "--owner-pid {durable_owner_pid}") || !strings.Contains(text, "long-lived") {
			t.Errorf("%s must require a verified long-lived owner PID for short-lived tool shells", rel)
		}
	}
}
