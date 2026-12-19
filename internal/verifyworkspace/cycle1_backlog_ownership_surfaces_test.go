package verifyworkspace

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(harnessArchitectRepoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func stageBacklogRow(t *testing.T, rel string) string {
	t.Helper()
	for _, line := range strings.Split(readRepoFile(t, rel), "\n") {
		if strings.HasPrefix(line, "| Backlog |") {
			return line
		}
	}
	t.Fatalf("%s has no Backlog role-boundary row", rel)
	return ""
}

// The generic Stage template serves workspaces that enable the Backlogit MCP surface, so only the dogfood
// self-install template may restrict Stage to the CLI.
func TestStageBacklogRoleBoundaryIsCLIOnlyOnlyInTheDogfoodTemplate(t *testing.T) {
	generic := stageBacklogRow(t, "templates/agents/_stage.agent.md.tmpl")
	if strings.Contains(generic, "only via its CLI") || !strings.Contains(generic, "MCP") || !strings.Contains(generic, "CLI") {
		t.Errorf("the generic Stage template must allow the enabled MCP surface and the CLI: %s", generic)
	}
	dogfood := stageBacklogRow(t, "templates/self-install/agents/_stage.agent.md.tmpl")
	if !strings.Contains(dogfood, "only via its CLI") || strings.Contains(dogfood, "MCP") {
		t.Errorf("the dogfood Stage template must be CLI-only: %s", dogfood)
	}
}

// The installed skill is a custom manifest artifact that render-self never refreshes, so its reports and
// lock target must be checked directly.
func TestShipmentReconcileSkillKeepsReportsAndLocksOutsideTheBacklogRoot(t *testing.T) {
	banned := []*regexp.Regexp{
		regexp.MustCompile(`(?:\.backlogit|\{\{BACKLOG_DIRECTORY\}\})/reconcile/\{`),
		regexp.MustCompile(`(?:\.backlogit|\{\{BACKLOG_DIRECTORY\}\})/queue/\{shipment_id\}\.md`),
		regexp.MustCompile("(?s)defaults\\s+to\\s+verify-after-each\\s+`SAFE_CLOSE`"),
	}
	for _, rel := range []string{"templates/skills/shipment-reconcile/SKILL.md.tmpl", ".github/skills/shipment-reconcile/SKILL.md"} {
		text := readRepoFile(t, rel)
		for _, re := range banned {
			if loc := re.FindStringIndex(text); loc != nil {
				t.Errorf("%s still carries %q", rel, text[loc[0]:loc[1]])
			}
		}
		for _, want := range []string{
			".gsd/runtime/reconcile/{shipment_id}-{mode}-{timestamp}.md",
			".gsd/runtime/reconcile/locks/{shipment_id}.md",
			"The unsupported individual `SAFE_CLOSE` route",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", rel, want)
			}
		}
	}
}
