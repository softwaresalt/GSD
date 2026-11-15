package verifyworkspace

// Structural contract tests for the hosted-review pattern-learning surfaces
// (shipment 170-S / feature 162-F). Anchors are heading text, table-row cell
// content, and named tokens asserted inside the heading's section slice: never
// line numbers or whole-line regexes
// (docs/compound/2026-08-21-ast-based-structural-regression-guards-beat-line-regex.md).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type surfacePair struct{ installed, template string }

var (
	reviewSkillPair = surfacePair{
		".github/skills/review/SKILL.md", "templates/skills/review/SKILL.md.tmpl"}
	prLifecyclePair = surfacePair{
		".github/skills/pr-lifecycle/SKILL.md", "templates/skills/pr-lifecycle/SKILL.md.tmpl"}
	prAutomationPair = surfacePair{
		".github/instructions/github-pr-automation.instructions.md",
		"templates/instructions/github-pr-automation.instructions.md.tmpl"}
	shipAgentPair = surfacePair{
		".github/agents/_ship.agent.md", "templates/agents/_ship.agent.md.tmpl"}
	evidencePersonaPair = surfacePair{
		".github/agents/subagents/evidence-consistency-reviewer.agent.md",
		"templates/agents/review/evidence-consistency-reviewer.agent.md.tmpl"}
	copilotReviewInstrPair = surfacePair{
		".github/instructions/copilot-code-review.instructions.md",
		"templates/instructions/copilot-code-review.instructions.md.tmpl"}
)

func (p surfacePair) both() []string { return []string{p.installed, p.template} }

func rplManifestVars(t *testing.T) map[string]string {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	manifest, err := loadYAMLFile(filepath.Join(repo, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	vu, ok := manifest["variables_used"].(map[string]any)
	if !ok {
		t.Fatalf("manifest has no top-level variables_used map")
	}
	vars := map[string]string{}
	for k, v := range vu {
		if v != nil {
			vars[k] = fmt.Sprintf("%v", v)
		}
	}
	return vars
}

// rplReadRepoFile returns LF-normalised file content. Template files (.tmpl)
// are rendered with the manifest's variables_used so that installed and
// template copies compare as rendered output, not as placeholder text.
func rplReadRepoFile(t *testing.T, rel string) string {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.HasSuffix(rel, ".tmpl") {
		content = renderTemplate(content, rplManifestVars(t))
	}
	return content
}

func rplHeadingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n >= len(line) || line[n] != ' ' {
		return 0
	}
	return n
}

// rplSection returns the slice from the first heading line containing
// headingText up to (excluding) the next heading of the same or shallower
// level. Fenced code blocks are not scanned for headings. ok is false when no
// such heading exists.
func rplSection(content, headingText string) (string, bool) {
	lines := strings.Split(content, "\n")
	inFence := false
	start, level := -1, 0
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lvl := rplHeadingLevel(line)
		if lvl == 0 {
			continue
		}
		if start < 0 {
			if strings.Contains(line, headingText) {
				start, level = i, lvl
			}
			continue
		}
		if lvl <= level {
			return strings.Join(lines[start:i], "\n"), true
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(lines[start:], "\n"), true
}

func rplRequireSection(t *testing.T, rel, heading string) string {
	t.Helper()
	sec, ok := rplSection(rplReadRepoFile(t, rel), heading)
	if !ok {
		t.Fatalf("%s: missing heading containing %q", rel, heading)
	}
	return sec
}

func rplNorm(s string) string { return strings.Join(strings.Fields(s), " ") }

func rplRequireTokens(t *testing.T, where, section string, tokens ...string) {
	t.Helper()
	norm := rplNorm(section)
	for _, tok := range tokens {
		if !strings.Contains(norm, rplNorm(tok)) {
			t.Errorf("%s: section missing token %q", where, tok)
		}
	}
}

func rplRequireRegex(t *testing.T, where, section string, patterns ...string) {
	t.Helper()
	for _, p := range patterns {
		if !regexp.MustCompile(p).MatchString(section) {
			t.Errorf("%s: section missing pattern %q", where, p)
		}
	}
}

// rplRequireSectionParity asserts the installed and template copies carry a
// byte-identical section (the shared, placeholder-free region).
func rplRequireSectionParity(t *testing.T, p surfacePair, heading string) {
	t.Helper()
	inst := rplRequireSection(t, p.installed, heading)
	tmpl := rplRequireSection(t, p.template, heading)
	if inst != tmpl {
		t.Errorf("section %q differs between %s and %s", heading, p.installed, p.template)
	}
}

func TestReviewSkillPatternRetrievalStep(t *testing.T) {
	for _, rel := range reviewSkillPair.both() {
		content := rplReadRepoFile(t, rel)
		sec, ok := rplSection(content, "Step 1.5")
		if !ok {
			t.Errorf("%s: missing Step 1.5 heading", rel)
			continue
		}
		rplRequireTokens(t, rel+" Step 1.5", sec,
			"Review-Pattern Retrieval", "PATTERN_RETRIEVAL_OK", "PATTERN_RETRIEVAL_EMPTY",
			"TOOL_DEGRADED: pattern-retrieval", "docs/compound/",
			"2026-09-07-copilot-review-finding-pattern-taxonomy.md", "Evidence Consistency Reviewer")
		i1 := strings.Index(content, "### Step 1: Determine Review Scope")
		i15 := strings.Index(content, "### Step 1.5")
		i2 := strings.Index(content, "### Step 2: Route Personas")
		if i1 < 0 || i1 >= i15 || i15 >= i2 {
			t.Errorf("%s: Step 1.5 must sit between Step 1 and Step 2", rel)
		}
	}
	rplRequireSectionParity(t, reviewSkillPair, "Step 1.5")
}

func TestReviewSkillEvidenceConsistencyPersonaRouting(t *testing.T) {
	for _, rel := range reviewSkillPair.both() {
		cond := rplRequireSection(t, rel, "Conditional (based on changed files)")
		hasRow := false
		for _, line := range strings.Split(cond, "\n") {
			if strings.HasPrefix(line, "|") && strings.Contains(line, "**Evidence Consistency Reviewer**") &&
				strings.Contains(line, "docs/closure/") {
				hasRow = true
			}
		}
		if !hasRow {
			t.Errorf("%s: Conditional persona table lacks the Evidence Consistency Reviewer row", rel)
		}
		step2 := rplRequireSection(t, rel, "Step 2: Route Personas")
		rplRequireTokens(t, rel+" Step 2", step2,
			"Evidence Consistency Reviewer", "evidence-consistency-reviewer.agent.md")
	}
}

func TestReviewSkillPostFixDeltaCheck(t *testing.T) {
	for _, rel := range reviewSkillPair.both() {
		sec := rplRequireSection(t, rel, "Post-Fix Delta Check")
		rplRequireTokens(t, rel+" delta check", sec,
			"head_sha_parity", "identifier_propagation", "chronology_verbs", "date_ordering",
			"reconstructed", "NOT a review-fix cycle", "circuit-breaker",
			"093-S-review-loop-convergence.md",
			"2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md")
	}
	rplRequireSectionParity(t, reviewSkillPair, "Post-Fix Delta Check")
}

func TestReviewSkillStageRunAnalysisPosture(t *testing.T) {
	for _, rel := range reviewSkillPair.both() {
		sec := rplRequireSection(t, rel, "Stage-run analysis posture")
		rplRequireTokens(t, rel+" Stage posture", sec, "docs/reviews/", "P-021", "report-only")
	}
	rplRequireSectionParity(t, reviewSkillPair, "Stage-run analysis posture")
}

func TestPRLifecycleFindingInventoryAndCompoundCheckpoint(t *testing.T) {
	for _, rel := range prLifecyclePair.both() {
		s3c := rplRequireSection(t, rel, "Step 3c")
		rplRequireTokens(t, rel+" Step 3c", s3c,
			"reviewThreads", "suppressed", "root-cause class", "disposition")
		rplRequireRegex(t, rel+" Step 3c", s3c, `RC-1\b`, `RC-12\b`)
		s6b := rplRequireSection(t, rel, "Step 6b")
		rplRequireTokens(t, rel+" Step 6b", s6b,
			"recurrence", "cross-contract invariant", "escaped", "P0/P1", "reviewer-declared",
			"APPEND", "time-to-disposition", ">= 0", "class coverage")
	}
	rplRequireSectionParity(t, prLifecyclePair, "Step 3c")
	rplRequireSectionParity(t, prLifecyclePair, "Step 6b")
}

func TestPRAutomationSuppressedFindingsEnumeration(t *testing.T) {
	for _, rel := range prAutomationPair.both() {
		sec := rplRequireSection(t, rel, "1.3 Categorize")
		rplRequireTokens(t, rel+" 1.3", sec,
			"reviews(last:50", "pageInfo{hasPreviousPage startCursor}", "$cursor", "### Suppressed comments (N)", "path:line",
			"A ROUND IS NOT CLEAN UNTIL BOTH THREAD COUNT AND SUPPRESSED COUNT ARE ZERO")
	}
}

func TestShipPatternRetrievalAndStageHandback(t *testing.T) {
	for _, rel := range shipAgentPair.both() {
		content := rplReadRepoFile(t, rel)
		rplRequireTokens(t, rel, content,
			"PATTERN_RETRIEVAL_OK", "PATTERN_RETRIEVAL_EMPTY", "`pr-lifecycle` Step 3c", "`pr-lifecycle` Step 6b")
		hb := rplRequireSection(t, rel, "Stage-Handback Rule")
		// (a) rule present, (b) READY_WITH_FOLLOWUPS plus a named blocker routed
		// to Stage rather than a hard halt, (c) the single machine-readable exception.
		rplRequireTokens(t, rel+" Stage-Handback", hb,
			"READY_WITH_FOLLOWUPS", "named blocker", "routed to Stage", "not a hard halt",
			"machine-readable gate field", "P-021", "does not edit")
	}
	rplRequireSectionParity(t, shipAgentPair, "Stage-Handback Rule")
}

func TestShipPreservesUnitDSectionsAndDeltaCheckBudget(t *testing.T) {
	for _, rel := range shipAgentPair.both() {
		content := rplReadRepoFile(t, rel)
		// 197-S (Unit D) sections must survive the review-pattern weave.
		rplRequireSection(t, rel, "Restore Contract")
		rplRequireTokens(t, rel, content, "Post-Fix Delta Check", "does not consume circuit-breaker budget")
	}
	for _, rel := range prLifecyclePair.both() {
		sec := rplRequireSection(t, rel, "Step 4b")
		rplRequireTokens(t, rel+" Step 4b", sec, "Post-Fix Delta Check", "does not consume circuit-breaker budget")
	}
}

func TestEvidenceConsistencyReviewerPersonaPair(t *testing.T) {
	for _, rel := range evidencePersonaPair.both() {
		content := rplReadRepoFile(t, rel)
		rplRequireTokens(t, rel, content,
			"name: Evidence Consistency Reviewer", "git show HEAD:", "git grep", "never the working tree",
			"docs/closure/**", "docs/memory/**", ".backlogit/**", "docs/reviews/**",
			"closure_status", "compaction_status", "conditions[].satisfied",
			"Machine-readable fields", "Prose vs. its own frontmatter", "Source artifacts",
			"Producer/consumer naming", "Temporal ordering", "Cross-references", "Current HEAD",
			"Operator dispositions", "Propagation sweep", "Withdrawn claims")
	}
}

func TestCopilotReviewInstructionTaxonomyPointer(t *testing.T) {
	for _, rel := range copilotReviewInstrPair.both() {
		content := rplReadRepoFile(t, rel)
		rplRequireTokens(t, rel, content,
			"2026-09-07-copilot-review-finding-pattern-taxonomy.md", "evidence-consistency checklist")
	}
}

func TestGolangciLintConfigRestoresStandardDefaultSet(t *testing.T) {
	raw := rplReadRepoFile(t, ".golangci.yml")
	var cfg struct {
		Version string `yaml:"version"`
		Run     struct {
			ModulesDownloadMode string `yaml:"modules-download-mode"`
		} `yaml:"run"`
		Linters struct {
			Default    string `yaml:"default"`
			Exclusions struct {
				Paths []string `yaml:"paths"`
			} `yaml:"exclusions"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("unmarshal .golangci.yml: %v", err)
	}
	if cfg.Version != "2" {
		t.Fatalf("version = %q, want 2", cfg.Version)
	}
	if cfg.Linters.Default != "standard" {
		t.Fatalf("linters.default = %q, want standard", cfg.Linters.Default)
	}
	if cfg.Run.ModulesDownloadMode != "readonly" {
		t.Fatalf("run.modules-download-mode = %q, want readonly", cfg.Run.ModulesDownloadMode)
	}
	foundRef := false
	for _, p := range cfg.Linters.Exclusions.Paths {
		if p == "^references/" {
			foundRef = true
			break
		}
	}
	if !foundRef {
		t.Fatalf("linters.exclusions.paths = %v, want ^references/", cfg.Linters.Exclusions.Paths)
	}
}
