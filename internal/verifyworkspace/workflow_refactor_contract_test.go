package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type workflowRefactorContractPair struct {
	name       string
	template   string
	mirror     string
	clauses    []string
	mutationAt string
}

func workflowRefactorContractPairs() []workflowRefactorContractPair {
	return []workflowRefactorContractPair{
		{
			name:       "workflow-policy",
			template:   "templates/policies/workflow-policies.md.tmpl",
			mirror:     ".github/policies/workflow-policies.md",
			mutationAt: "1.49.0",
			clauses: []string{
				"1.49.0",
				"74AF1E14",
				"workflow.pr_mode",
				"combined",
				"split",
				"gsd shipment close-bundle",
				"gh pr ready",
				"gsd session",
				"gsd workflow",
				"gsd shape",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "orchestrator",
			template:   "templates/agents/_orchestrator.agent.md.tmpl",
			mirror:     ".github/agents/_orchestrator.agent.md",
			mutationAt: "gh pr create --draft",
			clauses: []string{
				"74AF1E14",
				"gh pr create --draft",
				"close-bundle --in-branch",
				"gh pr ready",
				"releases the session",
				"gsd session",
				"gsd workflow",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "stage",
			template:   "templates/agents/_stage.agent.md.tmpl",
			mirror:     ".github/agents/_stage.agent.md",
			mutationAt: "74AF1E14",
			clauses: []string{
				"74AF1E14",
				"gh pr create --draft",
				"in-branch",
				"gh pr ready",
				"workflow.pr_mode",
				"combined",
				"split",
				"gsd shape",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "ship",
			template:   "templates/agents/_ship.agent.md.tmpl",
			mirror:     ".github/agents/_ship.agent.md",
			mutationAt: "{shipment_id}-{feature_id}-closure.md",
			clauses: []string{
				"74AF1E14",
				"gh pr create --draft",
				"close-bundle",
				"--in-branch",
				"{shipment_id}-{feature_id}-closure.md",
				"gh pr ready",
				"gsd session release",
				"gsd session",
				"gsd workflow",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "build-feature",
			template:   "templates/skills/build-feature/SKILL.md.tmpl",
			mirror:     ".github/skills/build-feature/SKILL.md",
			mutationAt: "gsd workflow task-finish",
			clauses: []string{
				"gsd session verify",
				"gsd workflow task-finish",
				"gsd workflow rubber-duck-receipt",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "pr-lifecycle",
			template:   "templates/skills/pr-lifecycle/SKILL.md.tmpl",
			mirror:     ".github/skills/pr-lifecycle/SKILL.md",
			mutationAt: "gsd workflow pre-pr",
			clauses: []string{
				"74AF1E14",
				"gh pr create --draft",
				"close-bundle",
				"--in-branch",
				"gh pr ready",
				"gsd session release",
				"gsd workflow pre-pr",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "operational-closure",
			template:   "templates/skills/operational-closure/SKILL.md.tmpl",
			mirror:     ".github/skills/operational-closure/SKILL.md",
			mutationAt: "gsd format toon",
			clauses: []string{
				"combined",
				"split",
				"close-bundle",
				"--in-branch",
				"gh pr ready",
				"{shipment_id}-{feature_id}-closure.md",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "shipment-reconcile",
			template:   "templates/skills/shipment-reconcile/SKILL.md.tmpl",
			mirror:     ".github/skills/shipment-reconcile/SKILL.md",
			mutationAt: "gsd session release",
			clauses: []string{
				"combined",
				"split",
				"close-bundle",
				"--in-branch",
				"{shipment_id}-{feature_id}-closure.md",
				"gh pr ready",
				"gsd session release",
				"--format toon",
			},
		},
		{
			name:       "compact-context",
			template:   "templates/skills/compact-context/SKILL.md.tmpl",
			mirror:     ".github/skills/compact-context/SKILL.md",
			mutationAt: "gsd compact-context --check",
			clauses: []string{
				"combined",
				"split",
				"gsd compact-context --check",
				"gh pr ready",
				"gsd shape",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "dark-mode-skill",
			template:   "templates/skills/gsd-dark-mode/SKILL.md.tmpl",
			mirror:     ".github/skills/gsd-dark-mode/SKILL.md",
			mutationAt: "gh pr create --draft",
			clauses: []string{
				"combined",
				"split",
				"gh pr create --draft",
				"close-bundle",
				"--in-branch",
				"{shipment_id}-{feature_id}-closure.md",
				"gh pr ready",
				"gsd session release",
				"gsd session",
				"gsd workflow",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
		{
			name:       "dark-mode-prompt",
			template:   "templates/prompts/gsd-dark-mode.prompt.md.tmpl",
			mirror:     ".github/prompts/gsd-dark-mode.prompt.md",
			mutationAt: "{shipment_id}-{feature_id}-closure.md",
			clauses: []string{
				"combined",
				"split",
				"gh pr create --draft",
				"close-bundle",
				"--in-branch",
				"{shipment_id}-{feature_id}-closure.md",
				"gh pr ready",
				"gsd session release",
				"gsd session",
				"gsd workflow",
				"gsd shape",
				"gsd format toon",
				"gsd tokenize",
				"--format toon",
			},
		},
	}
}

func verifyWorkflowRefactorContractPair(root string, pair workflowRefactorContractPair) []string {
	var failures []string
	for _, rel := range []string{pair.template, pair.mirror} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(path)
		if err != nil {
			failures = append(failures, rel+": "+err.Error())
			continue
		}
		text := string(raw)
		for _, clause := range pair.clauses {
			if !strings.Contains(text, clause) {
				failures = append(failures, rel+": missing required clause "+clause)
			}
		}
	}
	return failures
}

func copyWorkflowRefactorContractPair(t *testing.T, root string, pair workflowRefactorContractPair) {
	t.Helper()
	for _, rel := range []string{pair.template, pair.mirror} {
		raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s for temp-copy fixture: %v", rel, err)
		}
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatalf("create fixture directory for %s: %v", rel, err)
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			t.Fatalf("write %s fixture: %v", rel, err)
		}
	}
}

func mutateWorkflowRefactorFixture(t *testing.T, root, rel, needle string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read mutation fixture %s: %v", rel, err)
	}
	text := string(raw)
	if !strings.Contains(text, needle) {
		t.Fatalf("mutation fixture %s does not contain %q", rel, needle)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, needle, "MUTATED_CONTRACT_CLAUSE")), 0o644); err != nil {
		t.Fatalf("mutate fixture %s: %v", rel, err)
	}
}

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

func TestSingleBranchDraftPRClosureAndShaperTOONContract(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}

	pairs := workflowRefactorContractPairs()
	if got := len(pairs); got != 11 {
		t.Fatalf("contract pair count=%d, want 11", got)
	}
	for _, pair := range pairs {
		pair := pair
		t.Run(pair.name+"/positive", func(t *testing.T) {
			if failures := verifyWorkflowRefactorContractPair(root, pair); len(failures) != 0 {
				t.Fatalf("positive contract failed:\n%s", strings.Join(failures, "\n"))
			}
		})
		for _, rel := range []string{pair.template, pair.mirror} {
			rel := rel
			t.Run(pair.name+"/negative/"+filepath.Base(rel), func(t *testing.T) {
				fixture := t.TempDir()
				copyWorkflowRefactorContractPair(t, fixture, pair)
				mutateWorkflowRefactorFixture(t, fixture, rel, pair.mutationAt)
				failures := verifyWorkflowRefactorContractPair(fixture, pair)
				want := rel + ": missing required clause " + pair.mutationAt
				if !strings.Contains(strings.Join(failures, "\n"), want) {
					t.Fatalf("contract checker did not report %q after stripping it from %s; failures=%v", pair.mutationAt, rel, failures)
				}
			})
		}
	}

	combined := strings.Join([]string{
		"workflow.pr_mode: combined",
		"gh pr create --draft",
		"gsd shipment close-bundle --in-branch",
		"{shipment_id}-{feature_id}-closure.md",
		"gh pr ready",
		"gsd session release",
	}, "\n")
	split := strings.Join([]string{
		"workflow.pr_mode: split",
		"gh pr merge --merge",
		"{shipment_id}-{feature_id}-post-merge-closure.md",
	}, "\n")
	verifyOrderedFixture := func(t *testing.T, fixture string, ordered []string) {
		t.Helper()
		offset := 0
		for _, clause := range ordered {
			index := strings.Index(fixture[offset:], clause)
			if index < 0 {
				t.Fatalf("fixture is missing ordered clause %q after offset %d", clause, offset)
			}
			offset += index + len(clause)
		}
	}
	verifyOrderedFixture(t, combined, []string{
		"workflow.pr_mode: combined",
		"gh pr create --draft",
		"gsd shipment close-bundle --in-branch",
		"{shipment_id}-{feature_id}-closure.md",
		"gh pr ready",
		"gsd session release",
	})
	if strings.Contains(combined, "-post-merge-closure.md") {
		t.Fatal("combined fixture retained a post-merge closure artifact")
	}
	verifyOrderedFixture(t, split, []string{
		"workflow.pr_mode: split",
		"gh pr merge --merge",
		"{shipment_id}-{feature_id}-post-merge-closure.md",
	})
	if strings.Contains(split, "gsd shipment close-bundle --in-branch") {
		t.Fatal("split fixture incorrectly adopted the in-branch closure path")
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

func TestCostAmplificationWarnResolvesInheritedAndStringTierRoutes(t *testing.T) {
	home, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "harness-manifest.yaml"), []byte("schema_version: \"1.1.0\"\ngsd_version: \"1.6.0\"\nartifacts: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ship inherits from tier2 ("claude-opus-5") while tier3 is a plain string ("claude-opus-5") without acknowledgment.
	cfgUnack := "schema_version: \"1.5.0\"\npreset: full\nmodel_routing:\n  tier1: claude-haiku-5.5\n  tier2:\n    model: claude-opus-5\n  tier3: claude-opus-5\n  ship: {}\n"
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(cfgUnack), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := VerifyWorkspaceMap(ws, home, "")
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap failed: %v", err)
	}
	foundWarn := false
	warns, _ := rep["warnings"].([]map[string]any)
	for _, w := range warns {
		if w["kind"] == "COST_AMPLIFICATION_WARN" {
			foundWarn = true
			break
		}
	}
	if !foundWarn {
		t.Fatalf("expected COST_AMPLIFICATION_WARN when Ship inherits tier3 Frontier family without acknowledgment, got warnings=%v", rep["warnings"])
	}

	// Setting cost_override_acknowledged: true suppresses COST_AMPLIFICATION_WARN.
	cfgAck := "schema_version: \"1.5.0\"\npreset: full\nmodel_routing:\n  tier1: claude-haiku-5.5\n  tier2:\n    model: claude-opus-5\n  tier3: claude-opus-5\n  ship:\n    cost_override_acknowledged: true\n"
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(cfgAck), 0o644); err != nil {
		t.Fatal(err)
	}
	repAck, err := VerifyWorkspaceMap(ws, home, "")
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap ack failed: %v", err)
	}
	warnsAck, _ := repAck["warnings"].([]map[string]any)
	for _, w := range warnsAck {
		if w["kind"] == "COST_AMPLIFICATION_WARN" {
			t.Fatalf("expected COST_AMPLIFICATION_WARN to be suppressed when cost_override_acknowledged: true, got %v", w)
		}
	}
}
