package verifyworkspace

// Structural contract tests for the universal shipment documentation consistency
// audit (shipment 172-S / feature 164-F, task 164.001-T RED, 164.009-T GREEN).
// Assertion IDs (A1..A12) are stable so the red-to-green transition is traceable
// per assertion. Anchors are heading text and named tokens inside the heading's
// section slice, never line numbers (reuses the rpl* helpers from
// review_pattern_learning_contract_test.go).

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var auditInstructionPair = surfacePair{
	".github/instructions/shipment-documentation-audit.instructions.md",
	"templates/instructions/shipment-documentation-audit.instructions.md.tmpl"}

var (
	operationalClosurePair = surfacePair{
		".github/skills/operational-closure/SKILL.md", "templates/skills/operational-closure/SKILL.md.tmpl"}
	pullRequestInstrPair = surfacePair{
		".github/instructions/pull-request.instructions.md",
		"templates/instructions/pull-request.instructions.md.tmpl"}
)

const auditInstructionName = "shipment-documentation-audit.instructions.md"

// auditReferencingSurfaces are the surfaces that must point at, and never
// restate, the single normative instruction (design decision D1).
func auditReferencingSurfaces() map[string]surfacePair {
	return map[string]surfacePair{
		"ship agent":                   shipAgentPair,
		"operational-closure skill":    operationalClosurePair,
		"pr-lifecycle skill":           prLifecyclePair,
		"pull-request instruction":     pullRequestInstrPair,
		"evidence consistency persona": evidencePersonaPair,
	}
}

// auditCategoryTitles are the ten category titles, authored once in the
// instruction. No referencing surface may carry any of them.
var auditCategoryTitles = []string{
	"Lifecycle/temporal consistency",
	"Status consistency across",
	"Immutable evidence semantics",
	"PR/commit/branch/task/shipment identity",
	"Quantitative consistency",
	"Ownership/role attribution",
	"Path/cross-reference integrity",
	"Scope/distribution wording",
	"Frontmatter schema consistency",
	"Stale TODO/pending/conditional",
}

func auditRequireInstruction(t *testing.T, rel string) string {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("A1: audit instruction missing: %s", rel)
	}
	return rplReadRepoFile(t, rel)
}

// A1: the instruction exists in template and installed form and they agree.
func TestAuditInstructionExistsWithParity(t *testing.T) {
	tmpl := auditRequireInstruction(t, auditInstructionPair.template)
	inst := auditRequireInstruction(t, auditInstructionPair.installed)
	if tmpl != inst {
		t.Errorf("A1: %s and %s differ when rendered", auditInstructionPair.installed, auditInstructionPair.template)
	}
}

// A2: exactly ten numbered audit categories, 1..10, each with a predicate cell.
func TestAuditInstructionEnumeratesExactlyTenCategories(t *testing.T) {
	for _, rel := range auditInstructionPair.both() {
		auditRequireInstruction(t, rel)
		sec := rplRequireSection(t, rel, "Audit Categories")
		rowRe := regexp.MustCompile(`^\|\s*(\d+)\s*\|([^|]+)\|([^|]+)\|`)
		var nums []string
		for _, line := range strings.Split(sec, "\n") {
			if m := rowRe.FindStringSubmatch(line); m != nil {
				if strings.TrimSpace(m[2]) == "" || strings.TrimSpace(m[3]) == "" {
					t.Errorf("A2: %s: category %s lacks a title or predicate", rel, m[1])
				}
				nums = append(nums, m[1])
			}
		}
		want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}
		sort.Slice(nums, func(i, j int) bool {
			return len(nums[i]) < len(nums[j]) || (len(nums[i]) == len(nums[j]) && nums[i] < nums[j])
		})
		if strings.Join(nums, ",") != strings.Join(want, ",") {
			t.Errorf("A2: %s: categories %v, want exactly 1..10", rel, nums)
		}
		norm := rplNorm(sec)
		for _, title := range auditCategoryTitles {
			if !strings.Contains(norm, title) {
				t.Errorf("A2: %s: missing category title %q", rel, title)
			}
		}
	}
}

// A3: every referencing surface (template and installed) points at the instruction.
func TestAuditReferencingSurfacesPointAtInstruction(t *testing.T) {
	for name, p := range auditReferencingSurfaces() {
		for _, rel := range p.both() {
			if !strings.Contains(rplReadRepoFile(t, rel), auditInstructionName) {
				t.Errorf("A3: %s (%s) does not reference %s", name, rel, auditInstructionName)
			}
		}
	}
}

// A4: ANTI-DUPLICATION (design decision D1). The instruction must exist (so the
// guard is meaningful), and no referencing surface may restate a category title.
func TestAuditNoSurfaceRestatesCategories(t *testing.T) {
	auditRequireInstruction(t, auditInstructionPair.template)
	surfaces := auditReferencingSurfaces()
	surfaces["review skill"] = reviewSkillPair
	for name, p := range surfaces {
		for _, rel := range p.both() {
			norm := strings.ToLower(rplNorm(rplReadRepoFile(t, rel)))
			for _, title := range auditCategoryTitles {
				if strings.Contains(norm, strings.ToLower(title)) {
					t.Errorf("A4: %s (%s) restates audit category %q; reference the instruction instead", name, rel, title)
				}
			}
		}
	}
}

// A5: VARIABLE HYGIENE (design decision D8). The template uses only variables
// already present in the manifest's variables_used and leaves none unresolved.
func TestAuditInstructionVariableHygiene(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(auditInstructionPair.template)))
	if err != nil {
		t.Fatalf("A5: audit instruction template missing: %v", err)
	}
	known := rplManifestVars(t)
	for _, m := range regexp.MustCompile(`\{\{([A-Za-z0-9_]+)\}\}`).FindAllStringSubmatch(string(raw), -1) {
		if _, ok := known[m[1]]; !ok {
			t.Errorf("A5: template introduces variable {{%s}} not in manifest variables_used", m[1])
		}
	}
	rendered := rplReadRepoFile(t, auditInstructionPair.template)
	if strings.Contains(rendered, "{{") || strings.Contains(rendered, "}}") {
		t.Errorf("A5: rendered audit instruction leaves unresolved placeholders")
	}
}

// A6: TECHNOLOGY AGNOSTICISM (design decision D3). No stack, IDE, provider or
// repository-specific tokens in normative audit text.
func TestAuditInstructionIsTechnologyAgnostic(t *testing.T) {
	forbidden := []*regexp.Regexp{
		regexp.MustCompile(`\.backlogit`), regexp.MustCompile(`internal/`), regexp.MustCompile(`\bGo\b`),
		regexp.MustCompile(`(?i)copilot`), regexp.MustCompile(`(?i)vs ?code`), regexp.MustCompile(`(?i)claude`),
		regexp.MustCompile(`(?i)openai`), regexp.MustCompile(`(?i)pytest`), regexp.MustCompile(`go test`),
		regexp.MustCompile(`(?i)\bbacklogit\b`), regexp.MustCompile(`\.github/`),
	}
	for _, rel := range auditInstructionPair.both() {
		content := auditRequireInstruction(t, rel)
		// The editor's applyTo routing is not part of the normative audit text.
		_, body, ok := strings.Cut(content, "\n---\n")
		if !ok {
			t.Fatalf("A6: %s has no frontmatter boundary", rel)
		}
		for _, re := range forbidden {
			if loc := re.FindString(body); loc != "" {
				t.Errorf("A6: %s carries stack/IDE/provider token %q", rel, loc)
			}
		}
	}
}

// A7: the instruction carries D2, D5, D6 and D7.
func TestAuditInstructionCarriesPolicyRules(t *testing.T) {
	for _, rel := range auditInstructionPair.both() {
		auditRequireInstruction(t, rel)
		rplRequireTokens(t, rel+" Recorded Outcome", rplRequireSection(t, rel, "Recorded Outcome"),
			"unconditional", "no documentation surface touched")
		rplRequireTokens(t, rel+" Anti-Self-Referential", rplRequireSection(t, rel, "Anti-Self-Referential Readiness"),
			"last_code_affecting_head", "MALFORMED", "restructured", "never re-substituted")
		rplRequireTokens(t, rel+" Finding Routing", rplRequireSection(t, rel, "Finding Routing"),
			"P-021", "before readiness", "deferred", "before disposition")
		rplRequireTokens(t, rel+" Delta Re-Audit", rplRequireSection(t, rel, "Delta Re-Audit"),
			"bounded delta re-audit", "review fixes", "post-merge closure", "candidate", "never as the commit")
		rplRequireTokens(t, rel+" PR-Body", rplRequireSection(t, rel, "PR-Body Concision Contract"),
			"audit verdict", "evidence record", "deferred follow-up")
	}
}

// A8: PR-body concision contract with an affirmative prohibition (hardening H5).
func TestPRBodyConcisionContractWired(t *testing.T) {
	for _, p := range []surfacePair{prLifecyclePair, pullRequestInstrPair} {
		for _, rel := range p.both() {
			sec := rplRequireSection(t, rel, "PR-Body Concision Contract")
			rplRequireTokens(t, rel, sec, "audit verdict", "evidence record", "deferred follow-up",
				"MUST NOT", "category list", "current-HEAD readiness", auditInstructionName)
		}
	}
}

// A9: Ship pre-readiness audit step: reference, recorded outcome, P-021 routing.
func TestShipPreReadinessAuditStep(t *testing.T) {
	for _, rel := range shipAgentPair.both() {
		sec := rplRequireSection(t, rel, "Pre-Readiness Documentation Consistency Audit")
		rplRequireTokens(t, rel, sec, auditInstructionName, "no documentation surface touched",
			"P-021", "before readiness", "Evidence Consistency Reviewer",
			"once per shipment", "not part of the per-task loop", "delta re-audit")
	}
}

// A10: operational-closure requires the audit outcome before closure evidence.
func TestOperationalClosureAuditGate(t *testing.T) {
	for _, rel := range operationalClosurePair.both() {
		sec := rplRequireSection(t, rel, "Documentation Consistency Audit Gate")
		rplRequireTokens(t, rel, sec, auditInstructionName, "closure evidence is written",
			"immutable", "own commit", "bounded delta re-audit", "candidate")
	}
}

// A11: persona trigger is every-shipment, fast-path with recorded outcome, and
// carries no repository-specific gate path.
func TestEvidencePersonaUniversalTrigger(t *testing.T) {
	for _, rel := range evidencePersonaPair.both() {
		content := rplReadRepoFile(t, rel)
		sec := rplRequireSection(t, rel, "When to Activate")
		rplRequireTokens(t, rel, sec, "every shipment", "fast-path", "no documentation surface touched", auditInstructionName)
		if strings.Contains(content, "conditionally invoked") || strings.Contains(content, "internal/gates") {
			t.Errorf("A11: %s still carries the conditional, repository-specific trigger", rel)
		}
		if !strings.Contains(content, "git show HEAD:") || !strings.Contains(content, "never the working tree") {
			t.Errorf("A11: %s lost the branch-tree-only constraint", rel)
		}
	}
}

// A13 (164.009-T GREEN): universality across three target technology profiles
// drawn from the schema enumeration (python/cli-tool, typescript/web-app,
// go/mcp-server). Each profile overrides the stack, build and path variables;
// the audit instruction must render clean, stay free of the profile's own stack
// tokens, and every referencing surface must still point at it.
func TestAuditUniversalAcrossTechnologyProfiles(t *testing.T) {
	profiles := []struct {
		name  string
		vars  map[string]string
		stack []string
	}{
		{"python/cli-tool", map[string]string{"PRIMARY_LANGUAGE": "Python", "PRIMARY_LANGUAGE_LOWER": "python",
			"BUILD_COMMAND": "uv build", "TEST_COMMAND": "uv run pytest", "DOCS_ROOT": "documentation",
			"BACKLOG_DIRECTORY": ".backlog"}, []string{"Python", "pytest", "uv run"}},
		{"typescript/web-app", map[string]string{"PRIMARY_LANGUAGE": "TypeScript", "PRIMARY_LANGUAGE_LOWER": "typescript",
			"BUILD_COMMAND": "npm run build", "TEST_COMMAND": "npm test", "DOCS_ROOT": "docs",
			"BACKLOG_DIRECTORY": "backlog"}, []string{"TypeScript", "npm "}},
		{"go/mcp-server", map[string]string{"PRIMARY_LANGUAGE": "Go", "PRIMARY_LANGUAGE_LOWER": "go",
			"BUILD_COMMAND": "go build ./...", "TEST_COMMAND": "go test ./...", "DOCS_ROOT": "docs",
			"BACKLOG_DIRECTORY": ".backlogit"}, []string{"go build", "go test", "golangci"}},
	}
	repo := harnessArchitectRepoRoot(t)
	for _, prof := range profiles {
		vars := rplManifestVars(t)
		for k, v := range prof.vars {
			vars[k] = v
		}
		render := func(rel string) string {
			raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("A13 %s: read %s: %v", prof.name, rel, err)
			}
			return renderTemplate(strings.ReplaceAll(string(raw), "\r\n", "\n"), vars)
		}
		inst := render(auditInstructionPair.template)
		if strings.Contains(inst, "{{") || strings.Contains(inst, "}}") {
			t.Errorf("A13 %s: audit instruction leaves unresolved placeholders", prof.name)
		}
		for _, tok := range prof.stack {
			if strings.Contains(inst, tok) {
				t.Errorf("A13 %s: audit instruction carries stack token %q", prof.name, tok)
			}
		}
		if got := len(regexp.MustCompile(`(?m)^\|\s*\d+\s*\|`).FindAllString(inst, -1)); got != 10 {
			t.Errorf("A13 %s: audit instruction renders %d categories, want 10", prof.name, got)
		}
		for name, p := range auditReferencingSurfaces() {
			out := render(p.template)
			if !strings.Contains(out, auditInstructionName) {
				t.Errorf("A13 %s: %s does not reference the audit instruction", prof.name, name)
			}
			if strings.Contains(out, "{{DOCS_ROOT}}") || strings.Contains(out, "{{BACKLOG_DIRECTORY}}") {
				t.Errorf("A13 %s: %s leaves audit-path placeholders unresolved", prof.name, name)
			}
		}
	}
}

// A14: the review skill's persona routing agrees with the universal trigger and
// stays free of repository-specific gate paths (adversarial review fix).
func TestReviewSkillRoutingUniversalAndAgnostic(t *testing.T) {
	for _, rel := range reviewSkillPair.both() {
		content := rplReadRepoFile(t, rel)
		step2 := rplRequireSection(t, rel, "Step 2: Route Personas")
		rplRequireTokens(t, rel, step2, auditInstructionName, "fast-path")
		step15 := rplRequireSection(t, rel, "Step 1.5")
		rplRequireTokens(t, rel, step15, "universal per-shipment audit obligation")
		for _, line := range strings.Split(content, "\n") {
			if strings.Contains(line, "Evidence Consistency Reviewer") && strings.Contains(line, "internal/gates") {
				t.Errorf("A14: %s: Evidence Consistency routing carries a repository-specific gate path: %s", rel, strings.TrimSpace(line))
			}
		}
	}
}

// A15: installation coverage (Copilot review round 1). The install workflow lists
// the audit instruction as universal, and Ship carries a direct-audit fallback
// for installs without the review layer (no persona).
func TestAuditInstallCoverage(t *testing.T) {
	const installer = ".github/skills/install-harness/SKILL.md"
	step := rplRequireSection(t, installer, "Step 2.2: Instruction Layer")
	rplRequireTokens(t, installer, step, "shipment-documentation-audit.instructions.md", "Universal (install as-is)",
		"regardless of preset")
	for _, rel := range shipAgentPair.both() {
		sec := rplRequireSection(t, rel, "Pre-Readiness Documentation Consistency Audit")
		rplRequireTokens(t, rel, sec, "persona is not installed", "starter", "Ship applies the instruction directly")
	}
	repo := harnessArchitectRepoRoot(t)
	manifest, err := os.ReadFile(filepath.Join(repo, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("A15: read manifest: %v", err)
	}
	if !strings.Contains(string(manifest), `path: ".github/instructions/shipment-documentation-audit.instructions.md"`) {
		t.Errorf("A15: manifest lacks the audit instruction entry")
	}
}

// A12: the compound taxonomy is consolidated in place (no competing entry) and
// points at the normative instruction.
func TestCompoundTaxonomyConsolidated(t *testing.T) {
	const rel = "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
	content := rplReadRepoFile(t, rel)
	rplRequireTokens(t, rel, content, auditInstructionName, "ten-category", "PR #439", "PR #440",
		"delivery paradox", "problem_type:", "category:", "root_cause:", "tags:")
	repo := harnessArchitectRepoRoot(t)
	matches, _ := filepath.Glob(filepath.Join(repo, "docs", "compound", "*documentation-consistency*"))
	if len(matches) != 0 {
		t.Errorf("A12: competing compound entry created: %v", matches)
	}
}
