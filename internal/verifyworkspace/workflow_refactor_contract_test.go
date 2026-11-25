package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readRepoFileForWorkflowContract(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func TestStageEndOfCycleAdversarialReviewContract(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Orchestrator template + mirror support workflow.pr_mode (combined vs split), semantic plan/* branch, and 1 fresh Ship session/shipment.
	for _, rel := range []string{
		"templates/agents/_orchestrator.agent.md.tmpl",
		".github/agents/_orchestrator.agent.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		for _, want := range []string{
			"workflow.pr_mode",
			"combined",
			"split",
			"plan/{capability_slug}",
			"one fresh isolated Ship session per shipment",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing required clause %q", rel, want)
			}
		}
		if strings.Contains(text, "chore/stage-{shipment_id}") {
			t.Errorf("%s: retains legacy artifact-ID branch pattern chore/stage-{shipment_id}", rel)
		}
	}

	// 2. Stage template + mirror codify ART-02 + rubber-duck drafts, 1x End-of-Stage Adversarial Review, mechanical batching, and semantic implementation_branch.
	for _, rel := range []string{
		"templates/agents/_stage.agent.md.tmpl",
		".github/agents/_stage.agent.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		for _, want := range []string{
			"End-of-Stage Adversarial Review",
			"rubber-duck",
			"batch_homogeneity: mechanical",
			"BRANCH_CONTAINS_BACKLOG_ID",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing required Stage workflow clause %q", rel, want)
			}
		}
	}

	// 3. Policy P-011 forbids backlogit artifact IDs in branch slugs across template + mirror.
	for _, rel := range []string{
		"templates/policies/workflow-policies.md.tmpl",
		".github/policies/workflow-policies.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		if !strings.Contains(text, "BRANCH_CONTAINS_BACKLOG_ID") {
			t.Errorf("%s: P-011 missing BRANCH_CONTAINS_BACKLOG_ID enforcement", rel)
		}
	}
}

func TestShipSingleFullRegressionAndRubberDuckLoop(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Ship template + mirror enforce DAG-only inner-loop test-graph, per-task rubber-duck, 1x Pre-PR full regression, and 1x End-of-Ship Adversarial Review.
	for _, rel := range []string{
		"templates/agents/_ship.agent.md.tmpl",
		".github/agents/_ship.agent.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		for _, want := range []string{
			"gsd test-graph run",
			"--since",
			"rubber-duck",
			"End-of-Ship Adversarial Review",
			"exactly once",
			"BRANCH_CONTAINS_BACKLOG_ID",
			"MECHANICAL_CLOSURE_ALLOWLIST",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing required Ship workflow clause %q", rel, want)
			}
		}
	}

	// 2. build-feature template + mirror include the 3-step localized error-span repair pattern and omit mid-task unfiltered full-suite execution.
	for _, rel := range []string{
		"templates/skills/build-feature/SKILL.md.tmpl",
		".github/skills/build-feature/SKILL.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		for _, want := range []string{
			"Extract Failing Span",
			"Targeted Hypothesis",
			"Minimal Span Repair",
			"gsd test-graph",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing localized repair or DAG test clause %q", rel, want)
			}
		}
		if strings.Contains(text, "3. **Full test suite**:") {
			t.Errorf("%s: still runs unfiltered Full test suite inside per-task Post-Loop Quality Gates", rel)
		}
	}

	// 3. pr-lifecycle replaces legacy chore/stage-* with semantic plan/* branches without backlogit IDs.
	for _, rel := range []string{
		"templates/skills/pr-lifecycle/SKILL.md.tmpl",
		".github/skills/pr-lifecycle/SKILL.md",
	} {
		text := readRepoFileForWorkflowContract(t, root, rel)
		if !strings.Contains(text, "BRANCH_CONTAINS_BACKLOG_ID") {
			t.Errorf("%s: missing BRANCH_CONTAINS_BACKLOG_ID semantic branch rule", rel)
		}
	}
}
