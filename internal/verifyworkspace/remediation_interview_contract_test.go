package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/review"
)

func TestRemediationInterviewGovernanceSurfaceParity(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}
	pairs := [][2]string{
		{"templates/instructions/circuit-breaker.instructions.md.tmpl", ".github/instructions/circuit-breaker.instructions.md"},
		{"templates/instructions/github-pr-automation.instructions.md.tmpl", ".github/instructions/github-pr-automation.instructions.md"},
		{"templates/instructions/escalation-protocol.instructions.md.tmpl", ".github/instructions/escalation-protocol.instructions.md"},
		{"templates/instructions/adversarial-review.instructions.md.tmpl", ".github/instructions/adversarial-review.instructions.md"},
		{"templates/policies/workflow-policies.md.tmpl", ".github/policies/workflow-policies.md"},
		{"templates/skills/review/SKILL.md.tmpl", ".github/skills/review/SKILL.md"},
		{"templates/skills/gsd-dark-mode/SKILL.md.tmpl", ".github/skills/gsd-dark-mode/SKILL.md"},
		{"templates/skills/pr-lifecycle/SKILL.md.tmpl", ".github/skills/pr-lifecycle/SKILL.md"},
		{"templates/agents/_ship.agent.md.tmpl", ".github/agents/_ship.agent.md"},
		{"templates/agents/_orchestrator.agent.md.tmpl", ".github/agents/_orchestrator.agent.md"},
		{"templates/foundation/AGENTS.md.tmpl", "AGENTS.md"},
		{"templates/foundation/constitution.instructions.md.tmpl", ".github/instructions/constitution.instructions.md"},
		{"templates/skills/gsd-interview-me/SKILL.md.tmpl", ".github/skills/gsd-interview-me/SKILL.md"},
	}
	required := []string{
		"mode: remediation",
		"handoff: inline",
		"strictly read-only",
		"P-010",
		"P-013.6",
		"P-017",
		"P-021 C4",
		"FIX_IN_SCOPE",
		"DEFER_C2",
		"ACCEPT_RESIDUAL",
		"GRANT_EXTENSION",
		"owned_paths",
	}
	const sectionHeading = "### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)"

	var corpus strings.Builder
	for _, pair := range pairs {
		templateText := readRemediationContractFile(t, root, pair[0])
		installedText := readRemediationContractFile(t, root, pair[1])
		corpus.WriteString(templateText)
		corpus.WriteByte('\n')
		corpus.WriteString(installedText)
		corpus.WriteByte('\n')

		if pair[0] == "templates/skills/gsd-interview-me/SKILL.md.tmpl" {
			for _, marker := range required {
				if !strings.Contains(templateText, marker) || !strings.Contains(installedText, marker) {
					t.Errorf("%s: remediation interview marker %q missing from template/mirror", pair[0], marker)
				}
			}
			for _, marker := range []string{"GSD_REMEDIATION_DISPOSITION_CRYSTALLIZED", "Q1..Q4", "+1", "+2"} {
				if !strings.Contains(templateText, marker) || !strings.Contains(installedText, marker) {
					t.Errorf("%s: interview movement marker %q missing", pair[0], marker)
				}
			}
			for _, marker := range []string{
				"C1-Clear Mechanical Defect",
				"C1-Boundary /",
				"C1-Out-of-Scope Expansion",
				"Intake-mode Dark Factory",
				"remediation_context",
			} {
				if !strings.Contains(templateText, marker) || !strings.Contains(installedText, marker) {
					t.Errorf("%s: remediation grounding marker %q missing", pair[0], marker)
				}
			}
			continue
		}

		templateSection := extractRemediationContractSection(t, pair[0], templateText, sectionHeading)
		installedSection := extractRemediationContractSection(t, pair[1], installedText, sectionHeading)
		if templateSection != installedSection {
			t.Errorf("%s: remediation handoff section differs from installed mirror", pair[0])
		}
		for _, marker := range required {
			if !strings.Contains(templateSection, marker) {
				t.Errorf("%s: remediation handoff section missing %q", pair[0], marker)
			}
		}
	}

	combined := corpus.String()
	for _, preserved := range []string{
		"MAXIMUM_RETRY_THRESHOLD = 3",
		"build-feature = 5",
		"fix-ci = 5",
		"Post-Fix Delta Check",
	} {
		if !strings.Contains(combined, preserved) {
			t.Errorf("preserved invariant %q missing from governance corpus", preserved)
		}
	}
	for _, legacy := range []string{
		"Review-fix cycles per task | 3",
		"Review-fix-push cycles | 3",
		"After 3 fix cycles",
		"max 3 review-fix cycles per task",
	} {
		if strings.Contains(combined, legacy) {
			t.Errorf("legacy review cap remains: %q", legacy)
		}
	}
	for _, rel := range []string{
		"templates/instructions/circuit-breaker.instructions.md.tmpl",
		"templates/foundation/constitution.instructions.md.tmpl",
	} {
		normalized := normalizeMarkdownWhitespace(readRemediationContractFile(t, root, rel))
		if !strings.Contains(normalized, "Review-fix cycles per task | 2 |") {
			t.Errorf("%s: two-cycle review limit row missing after Markdown whitespace normalization", rel)
		}
		if strings.Contains(normalized, "Review-fix cycles per task | 3 |") {
			t.Errorf("%s: padded three-cycle review limit regression detected", rel)
		}
	}
}

func TestRemediationInterviewConstitutionAndAutoDeferralContract(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"templates/foundation/constitution.instructions.md.tmpl",
		".github/instructions/constitution.instructions.md",
	} {
		text := readRemediationContractFile(t, root, rel)
		for _, marker := range []string{
			"Version**: 1.2.0",
			"Amendment rationale (1.2.0)",
			"Sync impact report (1.2.0)",
		} {
			if !strings.Contains(text, marker) {
				t.Errorf("%s: missing %q", rel, marker)
			}
		}
	}
	for _, rel := range []string{
		"templates/foundation/AGENTS.md.tmpl",
		"AGENTS.md",
	} {
		text := readRemediationContractFile(t, root, rel)
		if !strings.Contains(text, "Constitution version: 1.2.0") {
			t.Errorf("%s: missing Constitution version 1.2.0 stamp", rel)
		}
		if rel == "templates/foundation/AGENTS.md.tmpl" &&
			!strings.HasPrefix(text, "---\n") {
			t.Errorf("%s: missing template frontmatter", rel)
		}
	}
	for _, rel := range []string{
		"templates/policies/workflow-policies.md.tmpl",
		".github/policies/workflow-policies.md",
	} {
		text := readRemediationContractFile(t, root, rel)
		if !strings.Contains(text, "| 1.51.0") ||
			!strings.Contains(text, "Amended P-010/P-013.6/P-017/P-021") {
			t.Errorf("%s: missing Constitution 1.2.0 policy amendment row", rel)
		}
	}

	yes, no := true, false
	decision, err := review.EvaluateReviewFixCycleBudget(review.ReviewFixCycleInput{
		ShipmentID:                 "254-S",
		SubjectID:                  "247.005-T",
		HeadOID:                    "head",
		AncestorHeadOID:            "ancestor",
		ReviewPass:                 3,
		PreviousReviewPass:         2,
		FixCyclesCompleted:         2,
		PreviousFixCyclesCompleted: 1,
		OpenP0P1:                   1,
		OwnedPaths:                 []string{"internal/ops/reviewgovernance.go"},
		BranchDiffPaths:            []string{"internal/ops/reviewgovernance.go"},
		Findings: []review.ReviewFixCycleFinding{{
			ID:        "P1-out-of-scope",
			Severity:  "P1",
			C1InScope: &no,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision.BudgetStatus != "AUTO_DEFER_C2" {
		t.Fatalf("pure C1-failing residual status=%q, want AUTO_DEFER_C2", decision.BudgetStatus)
	}
	for _, signal := range decision.Signals {
		if signal == "REMEDIATION_INTERVIEW_REQUIRED" {
			t.Fatalf("AUTO_DEFER_C2 unexpectedly requested remediation: %#v", decision)
		}
	}
	decision, err = review.EvaluateReviewFixCycleBudget(review.ReviewFixCycleInput{
		ShipmentID:         "254-S",
		SubjectID:          "247.005-T",
		HeadOID:            "head",
		AncestorHeadOID:    "ancestor",
		ReviewPass:         3,
		OpenP0P1:           1,
		FixCyclesCompleted: 2,
		Findings: []review.ReviewFixCycleFinding{{
			ID:        "P1-in-scope",
			Severity:  "P1",
			C1InScope: &yes,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision.BudgetStatus != "REMEDIATION_INTERVIEW_REQUIRED" {
		t.Fatalf("in-scope residual status=%q, want REMEDIATION_INTERVIEW_REQUIRED", decision.BudgetStatus)
	}
}

func readRemediationContractFile(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func normalizeMarkdownWhitespace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func extractRemediationContractSection(t *testing.T, path, text, heading string) string {
	t.Helper()
	start := strings.Index(text, heading)
	if start < 0 {
		t.Fatalf("%s: missing section %q", path, heading)
	}
	remaining := text[start+len(heading):]
	remaining = strings.TrimLeft(remaining, "\r\n")
	paragraph := remaining
	if end := strings.Index(paragraph, "\n\n"); end >= 0 {
		paragraph = paragraph[:end]
	}
	return strings.TrimSpace(heading + "\n\n" + paragraph)
}
