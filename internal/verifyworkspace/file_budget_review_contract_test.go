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
		for _, clause := range []string{
			"already-queued",
			"ship next",
			"verified branch-creation source",
			"combined",
			"refs/heads/{{DEFAULT_BRANCH}}",
			"git rev-parse --verify",
			"recover prior merged Plan PR evidence",
			"gh pr list --state merged",
			"gh pr view",
			"same shipment",
			"before creating the branch",
			"git merge-base --is-ancestor",
			"synchronized default-branch tip",
			"route the handoff back to Stage",
			"--pre-dispatch",
			"compare live task IDs and budgets",
			"unpublished changes to Stage",
			"Only when Git reports staged, unstaged, or untracked backlog changes",
			"only changed shipment/member records",
			"retain committed versions of unchanged members",
			"Filter changed shipment/member records first",
		} {
			if rel != "templates/agents/_orchestrator.agent.md.tmpl" && clause == "refs/heads/{{DEFAULT_BRANCH}}" {
				clause = "refs/heads/main"
			}
			if !strings.Contains(text, clause) {
				t.Errorf("%s missing queued branch-creation guidance %q", rel, clause)
			}
		}
		if strings.Contains(text, "fresh `split` handoff") {
			t.Errorf("%s must not limit split fallback to a fresh session", rel)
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
		if !strings.Contains(text, "verified branch-creation source commit") || !strings.Contains(text, "before `gsd op git ensure-branch") {
			t.Errorf("%s must start from the verified source before creating a missing implementation branch", rel)
		}
		commit := strings.Index(text, "commit exactly the verified P-011 carry-forward paths")
		intake := strings.Index(text, "Require `gsd ship start")
		if commit < 0 || intake <= commit {
			t.Errorf("%s must publish verified P-011 carry-forward paths before intake", rel)
		}
		if !strings.Contains(text, "For queued targets") || !strings.Contains(text, "--phase post_claim") || !strings.Contains(text, "skip carry-forward publication") {
			t.Errorf("%s must use post_claim for active retries and skip queued publication", rel)
		}
		if !strings.Contains(text, "only when that list is nonempty") {
			t.Errorf("%s must skip empty carry-forward commits", rel)
		}
		if !strings.Contains(text, "classify and publish") || !strings.Contains(text, "then rerun the full pre-claim gate") {
			t.Errorf("%s must publish carry-forward before requiring full pre-claim", rel)
		}
		if !strings.Contains(text, "CARRY_FORWARD_ELIGIBLE") {
			t.Errorf("%s must require passing carry-forward eligibility before publication", rel)
		}
	}
}

func TestDarkModeQueuedPreflightUsesDispatchAdmission(t *testing.T) {
	root := harnessArchitectRepoRoot(t)
	for _, rel := range []string{
		"templates/agents/_orchestrator.agent.md.tmpl", "templates/self-install/agents/_orchestrator.agent.md.tmpl", ".github/agents/_orchestrator.agent.md",
		"templates/skills/gsd-dark-mode/SKILL.md.tmpl", ".github/skills/gsd-dark-mode/SKILL.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		queuedLine := ""
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "scope_head_shipment_id") || strings.Contains(line, "{head_id}") {
				queuedLine = line
				break
			}
		}
		if !strings.Contains(queuedLine, "--phase pre_claim --json --pre-dispatch") {
			t.Errorf("%s queued dark-mode preflight must use dispatch admission", rel)
		}
	}
}

func TestCompactContextLeaseIsScopedToShipmentClosure(t *testing.T) {
	root := harnessArchitectRepoRoot(t)
	for _, rel := range []string{"templates/skills/compact-context/SKILL.md.tmpl", ".github/skills/compact-context/SKILL.md"} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, clause := range []string{"Stage and manual compaction do not require a Ship lease", "shipment closure", "do not invoke gsd session acquire separately"} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s missing %q", rel, clause)
			}
		}
	}
}
