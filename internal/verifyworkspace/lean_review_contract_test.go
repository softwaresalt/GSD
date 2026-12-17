package verifyworkspace_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/review"
)

const leanReviewMarker = "246.009-T:TestLeanDynamicReviewContract"

func TestLeanDynamicReviewContract(t *testing.T) {
	root := wave4RepoRoot(t)

	leanReviewLanguageAndPersonaContract(t, root)
	leanReviewPersonaResolutionContract(t, root)
	leanReviewConstitutionContract(t, root)
	leanReviewScopeContract(t, root)
	leanReviewParallelFixContract(t, root)
	leanReview251SDefectContract(t, root)
	leanReview253SRemediationContract(t, root)
	leanReviewAdversarialDepthContract(t, root)
	leanReviewPlanningHarnessContract(t, root)
}

func leanReviewAdversarialDepthContract(t *testing.T, root string) {
	t.Helper()
	for _, rel := range []string{
		"templates/agents/adversarial-review.agent.md.tmpl",
		".github/agents/subagents/adversarial-review.agent.md",
	} {
		raw := []byte(wave4Read(t, root, rel))
		mode := frontmatter.ModeInstalled
		if strings.HasSuffix(rel, ".tmpl") {
			mode = frontmatter.ModeTemplate
		}
		parsed := frontmatter.ParseFrontmatter(raw, mode)
		if parsed.Error != nil {
			t.Fatalf("%s: %s frontmatter parse failed: %s", leanReviewMarker, rel, parsed.Error.Message)
		}
		depth, ok := parsed.Data["subagent_depth"].(int)
		if !ok || depth != 1 {
			t.Errorf("%s: %s must declare integer subagent_depth: 1, got %T(%v)", leanReviewMarker, rel, parsed.Data["subagent_depth"], parsed.Data["subagent_depth"])
		}
		for _, heading := range []string{
			"### Phase 2: Mandatory Parallel Dispatch",
			"## Subagent Depth",
		} {
			section, found := leanReviewMarkdownSection(string(raw), heading)
			if !found {
				t.Errorf("%s: %s missing anchored section %q", leanReviewMarker, rel, heading)
				continue
			}
			for _, finding := range leanReviewContractErrors(section) {
				t.Errorf("%s: %s section %q %s", leanReviewMarker, rel, heading, finding)
			}
		}
	}
}

func leanReviewPlanningHarnessContract(t *testing.T, root string) {
	t.Helper()

	installHarness := wave4Read(t, root, ".github/skills/install-harness/SKILL.md")
	installDepthContract := "`adversarial-review.agent.md` is a standalone agent at depth 1 (dispatches multiple parallel leaf persona subagents only; never self-nests)"
	if !strings.Contains(installHarness, installDepthContract) {
		t.Errorf("%s: install-harness lost the depth-1 leaf-only adversarial-review contract %q", leanReviewMarker, installDepthContract)
	}
	for _, depthTwo := range []string{"depth 2", "depth-2"} {
		if strings.Contains(strings.ToLower(installHarness), depthTwo) {
			t.Errorf("%s: install-harness retains prohibited %q adversarial-review guidance", leanReviewMarker, depthTwo)
		}
	}

	for _, rel := range []string{
		"templates/skills/impl-plan/SKILL.md.tmpl",
		".github/skills/impl-plan/SKILL.md",
	} {
		text := strings.Join(strings.Fields(wave4Read(t, root, rel)), " ")
		for _, clause := range []string{
			"Run Engram `impact_analysis` for every symbol that the plan changes, renames, or retires",
			"Corroborate every empty `impact_analysis` result with a workspace caller/reference grep",
			"run a literal-surface grep across `templates/` and `.github/`",
			"Apply ART-02's verifiable **passengers vs. luggage** width budget",
			"existing exact-stem colocated test",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost impl-plan ART-02/blast-radius contract %q", leanReviewMarker, rel, clause)
			}
		}
	}

	for _, rel := range []string{
		"templates/skills/harvest/SKILL.md.tmpl",
		".github/skills/harvest/SKILL.md",
	} {
		text := strings.Join(strings.Fields(wave4Read(t, root, rel)), " ")
		for _, clause := range []string{
			"Apply ART-02's verifiable **passengers vs. luggage** width budget",
			"Before completing harvest, verify that every budgeted primary source file with an existing exact-stem colocated test",
			"the same task, an active sibling, or an archive-resident `done` sibling",
			"shipment-union File Budget",
			"incomplete passenger/test pairing must halt harvest",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost harvest ART-02 completeness contract %q", leanReviewMarker, rel, clause)
			}
		}
	}
}

func leanReviewMarkdownSection(text, heading string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	headingLevel, headingText, ok := leanReviewATXHeading(heading)
	if !ok {
		return "", false
	}
	start := -1
	var section []string
	var fenceChar byte
	fenceLength := 0
	for i, line := range lines {
		if fenceChar != 0 {
			if leanReviewFenceClose(line, fenceChar, fenceLength) {
				fenceChar = 0
				fenceLength = 0
			}
			continue
		}
		if char, length, ok := leanReviewFenceOpen(line); ok {
			fenceChar = char
			fenceLength = length
			continue
		}

		level, title, isHeading := leanReviewATXHeading(line)
		if start < 0 {
			if isHeading && level == headingLevel && title == headingText {
				start = i + 1
			}
			continue
		}
		if isHeading && level <= headingLevel {
			break
		}
		if leanReviewIndentedCode(line) {
			continue
		}
		section = append(section, line)
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(section, "\n"), true
}

func leanReviewATXHeading(line string) (int, string, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != '#' {
		return 0, "", false
	}
	endHashes := indent
	for endHashes < len(line) && line[endHashes] == '#' {
		endHashes++
	}
	level := endHashes - indent
	if level < 1 || level > 6 || endHashes < len(line) && line[endHashes] != ' ' && line[endHashes] != '\t' {
		return 0, "", false
	}
	title := strings.TrimSpace(line[endHashes:])
	if closing := strings.TrimRight(title, "#"); len(closing) < len(title) && closing != "" &&
		(closing[len(closing)-1] == ' ' || closing[len(closing)-1] == '\t') {
		title = strings.TrimSpace(closing)
	}
	return level, title, true
}

func leanReviewFenceOpen(line string) (byte, int, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != '`' && line[indent] != '~' {
		return 0, 0, false
	}
	char := line[indent]
	end := indent
	for end < len(line) && line[end] == char {
		end++
	}
	length := end - indent
	if length < 3 || char == '`' && strings.Contains(line[end:], "`") {
		return 0, 0, false
	}
	return char, length, true
}

func leanReviewFenceClose(line string, char byte, openingLength int) bool {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != char {
		return false
	}
	end := indent
	for end < len(line) && line[end] == char {
		end++
	}
	return end-indent >= openingLength && strings.TrimSpace(line[end:]) == ""
}

func leanReviewIndentedCode(line string) bool {
	if strings.HasPrefix(line, "\t") {
		return true
	}
	return len(line)-len(strings.TrimLeft(line, " ")) >= 4
}

func leanReviewContractErrors(section string) []string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(section, "`", "")), " "))
	leafOnly := false
	antiRecursion := false
	for _, sentence := range strings.FieldsFunc(normalized, func(r rune) bool { return r == '.' || r == ';' || r == '\n' }) {
		leafOnly = leafOnly ||
			strings.Contains(sentence, "dispatch only") &&
				strings.Contains(sentence, "subagent_depth: 0") &&
				strings.Contains(sentence, "leaf")
		antiRecursion = antiRecursion ||
			strings.Contains(sentence, "recursive") &&
				strings.Contains(sentence, "adversarial review") &&
				strings.Contains(sentence, "prohibit")
	}
	var errs []string
	if !leafOnly {
		errs = append(errs, "missing affirmative leaf-only dispatch contract")
	}
	if !antiRecursion {
		errs = append(errs, "missing affirmative anti-recursion contract")
	}
	contradictions := []*regexp.Regexp{
		regexp.MustCompile(`\bnot\s+(?:a\s+)?(?:explicitly\s+)?prohibit(?:ed|ion)?\b`),
		regexp.MustCompile(`\b(?:recursive|recursion|adversarial review|non-leaf)[^.;]{0,160}\b(?:allowed|permitted|supported|optional)\b`),
		regexp.MustCompile(`\b(?:allow|permit|support)[^.;]{0,120}\b(?:recursive|recursion|non-leaf|delegate|delegation)\b`),
		regexp.MustCompile(`\bdelegat(?:e|ion|ing)\b[^.;]{0,80}\b(?:allowed|permitted|supported)\b`),
		regexp.MustCompile(`\b(?:may|can|must|should)\s+(?:recursively\s+)?(?:delegate|spawn\s+(?:an?\s+)?non-leaf|spawn\s+adversarial review)\b`),
		regexp.MustCompile(`\bdispatch\s+(?:any|all|non-leaf)\b`),
	}
	for _, contradiction := range contradictions {
		if contradiction.MatchString(normalized) {
			errs = append(errs, "contains contradictory anti-recursion language "+strconv.Quote(contradiction.FindString(normalized)))
		}
	}
	return errs
}

func leanReviewLanguageAndPersonaContract(t *testing.T, root string) {
	t.Helper()
	installed := filepath.Join(root, ".github", "agents", "subagents")
	if info, err := os.Stat(filepath.Join(installed, "go-reviewer.agent.md")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("%s: Go Reviewer is not installed: %v", leanReviewMarker, err)
	}
	if _, err := os.Stat(filepath.Join(installed, "python-reviewer.agent.md")); !os.IsNotExist(err) {
		t.Fatalf("%s: stale Python Reviewer remains installed: %v", leanReviewMarker, err)
	}

	review := wave4Read(t, root, ".github/skills/review/SKILL.md")
	planReview := wave4Read(t, root, ".github/skills/plan-review/SKILL.md")
	for label, text := range map[string]string{
		"review":      review,
		"plan-review": planReview,
	} {
		if strings.Contains(text, "Python Reviewer") || strings.Contains(text, "python-reviewer.agent.md") {
			t.Errorf("%s: %s retains stale Python Reviewer routing", leanReviewMarker, label)
		}
	}
	if !strings.Contains(review, "Go Reviewer") {
		t.Errorf("%s: review surface lost dynamic Go Reviewer identity", leanReviewMarker)
	}
	if !strings.Contains(planReview, "Go Reviewer") || !strings.Contains(planReview, "go-reviewer.agent.md") {
		t.Errorf("%s: plan-review surface lost installed Go Reviewer identity", leanReviewMarker)
	}
}

func leanReviewPersonaResolutionContract(t *testing.T, root string) {
	t.Helper()
	agentFilePattern := regexp.MustCompile(`[A-Za-z0-9_-]+\.agent\.md`)
	for _, skillRel := range []string{
		".github/skills/review/SKILL.md",
		".github/skills/plan-review/SKILL.md",
		"templates/skills/review/SKILL.md.tmpl",
		"templates/skills/plan-review/SKILL.md.tmpl",
	} {
		text := wave4Read(t, root, skillRel)
		seen := map[string]bool{}
		for _, name := range agentFilePattern.FindAllString(text, -1) {
			if strings.HasPrefix(name, "-") || name == "{{PRIMARY_LANGUAGE_LOWER}}-reviewer.agent.md" {
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			path := filepath.Join(root, ".github", "agents", "subagents", name)
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				t.Errorf("%s: %s persona %q does not resolve to an installed agent: %v", leanReviewMarker, skillRel, name, err)
			}
		}
	}

	displayNames := []string{
		"Correctness Reviewer",
		"Security Reviewer",
		"rubber-duck",
		"Go Reviewer",
		"Concurrency Reviewer",
		"Architecture Strategist",
		"Scope Boundary Auditor",
		"Constitution Reviewer",
		"Template Integrity Reviewer",
		"Schema-CLI-Docs Coupling Reviewer",
		"Agent-Native Parity Reviewer",
		"Evidence Consistency Reviewer",
	}
	review := wave4Read(t, root, ".github/skills/review/SKILL.md")
	for _, display := range displayNames {
		if !strings.Contains(review, display) {
			t.Errorf("%s: review surface no longer references %q", leanReviewMarker, display)
		}
	}
	for _, rel := range []string{
		"correctness-reviewer.agent.md",
		"security-reviewer.agent.md",
		"rubber-duck.agent.md",
		"go-reviewer.agent.md",
		"concurrency-reviewer.agent.md",
		"architecture-strategist.agent.md",
		"scope-boundary-auditor.agent.md",
		"constitution-reviewer.agent.md",
		"template-integrity-reviewer.agent.md",
		"schema-cli-docs-coupling-reviewer.agent.md",
		"agent-native-parity-reviewer.agent.md",
		"evidence-consistency-reviewer.agent.md",
	} {
		if info, err := os.Stat(filepath.Join(root, ".github", "agents", "subagents", rel)); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s: dynamic roster persona %q is not installed: %v", leanReviewMarker, rel, err)
		}
	}
}

func leanReview253SRemediationContract(t *testing.T, root string) {
	t.Helper()

	for _, rel := range []string{
		"templates/agents/review/rubber-duck.agent.md.tmpl",
		".github/agents/subagents/rubber-duck.agent.md",
	} {
		text := wave4Read(t, root, rel)
		for _, required := range []string{"name: \"rubber-duck\"", "maintainability", "coupling", "subagent_depth: 0"} {
			if !strings.Contains(text, required) {
				t.Errorf("%s: %s missing rubber-duck identity contract %q", leanReviewMarker, rel, required)
			}
		}
	}

	personaSurfaces := []string{
		"templates/skills/review/SKILL.md.tmpl",
		".github/skills/review/SKILL.md",
		"templates/agents/adversarial-review.agent.md.tmpl",
		".github/agents/subagents/adversarial-review.agent.md",
		"templates/instructions/adversarial-review.instructions.md.tmpl",
		".github/instructions/adversarial-review.instructions.md",
		"templates/agents/_ship.agent.md.tmpl",
		".github/agents/_ship.agent.md",
		"templates/skills/gsd-dark-mode/SKILL.md.tmpl",
		".github/skills/gsd-dark-mode/SKILL.md",
	}
	for _, rel := range personaSurfaces {
		text := wave4Read(t, root, rel)
		for _, clause := range []string{
			"There is no fixed five-reviewer cap",
			"every persona in the packet-derived selected roster",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost dynamic-roster completeness clause %q", leanReviewMarker, rel, clause)
			}
		}
	}

	workerSurfaces := personaSurfaces
	for _, rel := range workerSurfaces {
		text := wave4Read(t, root, rel)
		for _, clause := range []string{
			"edit-only means read and edit owned paths only",
			"pre-wave tracked-and-untracked snapshot",
			"`git ls-files --others --exclude-standard`",
			"cancel, drain, and join every worker",
			"all workers are terminal",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost parallel-worker lifecycle clause %q", leanReviewMarker, rel, clause)
			}
		}
	}

	for _, rel := range []string{
		".github/skills/review/SKILL.md",
		"templates/skills/review/SKILL.md.tmpl",
	} {
		text := wave4Read(t, root, rel)
		for _, clause := range []string{
			"report-only review MUST NOT invoke `gsd review record-cycle`",
			"`rubber-duck.agent.md`",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost report-only/persona contract %q", leanReviewMarker, rel, clause)
			}
		}
	}

	wideRoster, err := review.BuildDynamicReviewRoster(review.ReviewRosterRequest{
		Workspace:  root,
		ReviewPass: 1,
		Phase:      "ship",
		Changes: []review.ReviewPathChange{
			{Path: "internal/pkgone/file.go", Mode: "100644"},
			{Path: "internal/pkgtwo/file.go", Mode: "100644"},
			{Path: "internal/pkgthree/file.go", Mode: "100644"},
			{Path: "internal/pkgfour/file.go", Mode: "100644"},
			{Path: "templates/skills/example/SKILL.md.tmpl", Mode: "100644"},
			{Path: ".github/instructions/example.instructions.md", Mode: "100644"},
			{Path: "docs/closure/example.md", Mode: "100644"},
		},
		ScopeDiff: []byte("+func PublicContract() {}\n+// CLI: --example"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(wideRoster.Personas) <= 5 {
		t.Fatalf("%s: wide-roster fixture did not require more than five personas: %v", leanReviewMarker, wideRoster.Personas)
	}
	for _, required := range []string{
		"Architecture Strategist",
		"Scope Boundary Auditor",
		"Template Integrity Reviewer",
		"Constitution Reviewer",
		"Evidence Consistency Reviewer",
	} {
		if !slices.Contains(wideRoster.Personas, required) {
			t.Errorf("%s: full dynamic roster silently dropped %q: %v", leanReviewMarker, required, wideRoster.Personas)
		}
	}

	for _, rel := range []string{
		"templates/skills/gsd-dark-mode/SKILL.md.tmpl",
		".github/skills/gsd-dark-mode/SKILL.md",
	} {
		if text := wave4Read(t, root, rel); !strings.Contains(text, "gsd review plan-fixes --input-json <validated-findings.json> --max-workers 3") {
			t.Errorf("%s: %s plan-fixes example omits --input-json", leanReviewMarker, rel)
		}
	}
}

func leanReviewConstitutionContract(t *testing.T, root string) {
	t.Helper()
	paths := []string{
		".github/agents/subagents/constitution-reviewer.agent.md",
		"templates/agents/review/constitution-reviewer.agent.md.tmpl",
	}
	for _, rel := range paths {
		text := wave4Read(t, root, rel)
		for _, required := range []string{
			"Principle V",
			"Principle VI",
			"Principle VII (NON-NEGOTIABLE)",
			"Principle VIII",
			"Semantic drift",
		} {
			if !strings.Contains(text, required) {
				t.Errorf("%s: %s missing pared Constitution concern %q", leanReviewMarker, rel, required)
			}
		}
		for _, omitted := range []string{"I", "II", "III", "IV", "IX", "X", "XI"} {
			row := "| " + omitted + " | "
			if !strings.Contains(text, row) {
				t.Errorf("%s: %s does not map omitted Principle %s to a deterministic gate/persona", leanReviewMarker, rel, omitted)
			}
		}
		reviewFocus := strings.SplitN(text, "## Output Format", 2)[0]
		for _, forbidden := range []string{
			"* **Principle I**",
			"* **Principle II**",
			"* **Principle III**",
			"* **Principle IV**",
			"* **Principle IX**",
			"* **Principle X**",
			"* **Principle XI**",
		} {
			if strings.Contains(reviewFocus, forbidden) {
				t.Errorf("%s: %s broadened review focus with %q", leanReviewMarker, rel, forbidden)
			}
		}
	}
}

func leanReviewScopeContract(t *testing.T, root string) {
	t.Helper()
	for _, rel := range []string{
		".github/agents/subagents/scope-boundary-auditor.agent.md",
		"templates/agents/review/scope-boundary-auditor.agent.md.tmpl",
	} {
		text := wave4Read(t, root, rel)
		for _, clause := range []string{
			"concrete scope-trigger evidence",
			"Stage `plan-review`",
			"Cycle-1 diff spans more than three package roots",
			"Cycle-1 diff changes more than five files",
			"The diff adds a CLI flag, configuration key, or schema surface",
			"Do not activate for a small Cycle `2+` bug fix",
			"Require the caller-provided task/plan acceptance criteria",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s missing evidence gate %q", leanReviewMarker, rel, clause)
			}
		}
	}

	smallDelta, err := review.BuildDynamicReviewRoster(review.ReviewRosterRequest{
		Workspace:  root,
		ReviewPass: 2,
		Phase:      "ship",
		Changes: []review.ReviewPathChange{
			{Path: "internal/ops/one.go", Mode: "100644"},
			{Path: "internal/ops/two.go", Mode: "100644"},
		},
		ScopeDiff: []byte("+return 1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(smallDelta.Personas, "Scope Boundary Auditor") {
		t.Fatalf("%s: small Cycle 2+ bug fix admitted Scope Boundary Auditor: %v", leanReviewMarker, smallDelta.Personas)
	}

	wideCycleOne := make([]review.ReviewPathChange, 6)
	for index := range wideCycleOne {
		wideCycleOne[index] = review.ReviewPathChange{
			Path: filepath.ToSlash(filepath.Join("internal", "pkg"+string(rune('a'+index)), "file.go")),
			Mode: "100644",
		}
	}
	wide, err := review.BuildDynamicReviewRoster(review.ReviewRosterRequest{
		Workspace: root, ReviewPass: 1, Phase: "ship", Changes: wideCycleOne, ScopeDiff: []byte("+func f() {}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(wide.Personas, "Scope Boundary Auditor") {
		t.Fatalf("%s: packet-proven wide Cycle 1 scope omitted Scope Boundary Auditor: %v", leanReviewMarker, wide.Personas)
	}
}

func leanReviewParallelFixContract(t *testing.T, root string) {
	t.Helper()
	for _, rel := range []string{
		".github/skills/review/SKILL.md",
		"templates/skills/review/SKILL.md.tmpl",
		".github/agents/_ship.agent.md",
		"templates/agents/_ship.agent.md.tmpl",
		".github/agents/subagents/adversarial-review.agent.md",
		"templates/agents/adversarial-review.agent.md.tmpl",
	} {
		text := wave4Read(t, root, rel)
		for _, clause := range []string{
			"fix_dag.json",
			"owned_paths",
			"git diff --name-only",
		} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s: %s lost parallel fix contract %q", leanReviewMarker, rel, clause)
			}
		}
		if !strings.Contains(text, "parallel fan-out") &&
			!strings.Contains(text, "fan-out wave") &&
			!strings.Contains(text, "fans out in parallel") {
			t.Errorf("%s: %s lost mandatory parallel fan-out", leanReviewMarker, rel)
		}
	}

	yes := true
	findings := []review.ReviewFixFinding{
		{ID: "F-1", Severity: "P0", C1InScope: &yes, OwnedPaths: []string{"a/one.go"}},
		{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"b/two.go"}},
		{ID: "F-3", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"c/three.go"}},
		{ID: "F-4", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"d/four.go"}},
	}
	workspace := t.TempDir()
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "246-S",
		SubjectID:           "246.009-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	head := strings.Repeat("c", 40)
	budgetInput := review.ReviewFixCycleInput{
		ShipmentID:         receipt.ShipmentID,
		SubjectID:          receipt.SubjectID,
		HeadOID:            head,
		AncestorHeadOID:    receipt.Cycle1HeadOID,
		ReviewPass:         1,
		FixCyclesCompleted: 0,
		OpenP0P1:           len(findings),
	}
	for index := range findings {
		findings[index].ShipmentID = receipt.ShipmentID
		findings[index].SubjectID = receipt.SubjectID
		findings[index].HeadOID = head
		findings[index].ReviewPass = 1
		budgetInput.Findings = append(budgetInput.Findings, review.ReviewFixCycleFinding{
			ID:         findings[index].ID,
			Severity:   findings[index].Severity,
			C1InScope:  findings[index].C1InScope,
			OwnedPaths: findings[index].OwnedPaths,
		})
	}
	if _, err := review.AppendReviewCycleBudgetDecision(&receipt, budgetInput); err != nil {
		t.Fatal(err)
	}
	if _, err := review.WriteReviewCycleReceipt(context.Background(), workspace, receipt.ShipmentID, receipt); err != nil {
		t.Fatal(err)
	}
	plan, err := review.PlanReviewFixes(findings, nil, 3, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if plan.MaxWorkers != 3 || len(plan.Waves) != 2 || len(plan.Waves[0].Nodes) != 3 {
		t.Fatalf("%s: parallel fan-out fix DAG is not bounded to three workers: %#v", leanReviewMarker, plan)
	}
	for _, wave := range plan.Waves {
		owners := map[string]string{}
		for _, node := range wave.Nodes {
			for _, name := range node.OwnedPaths {
				if prior, exists := owners[name]; exists {
					t.Fatalf("%s: wave %d overlaps %q across %s and %s", leanReviewMarker, wave.Index, name, prior, node.ID)
				}
				owners[name] = node.ID
			}
		}
	}
	overlap := append([]review.ReviewFixFinding(nil), findings[:2]...)
	overlap[0].OwnedPaths = []string{"shared/file.go"}
	overlap[1].OwnedPaths = []string{"shared/file.go"}
	overlapWorkspace := t.TempDir()
	overlapReceipt := receipt
	overlapReceipt.BudgetDecisions = nil
	overlapBudgetInput := budgetInput
	overlapBudgetInput.OpenP0P1 = len(overlap)
	overlapBudgetInput.Findings = overlapBudgetInput.Findings[:2]
	overlapBudgetInput.Findings = append([]review.ReviewFixCycleFinding(nil), overlapBudgetInput.Findings...)
	overlapBudgetInput.Findings[0].OwnedPaths = []string{"shared/file.go"}
	overlapBudgetInput.Findings[1].OwnedPaths = []string{"shared/file.go"}
	if _, err := review.AppendReviewCycleBudgetDecision(&overlapReceipt, overlapBudgetInput); err != nil {
		t.Fatal(err)
	}
	if _, err := review.WriteReviewCycleReceipt(
		context.Background(),
		overlapWorkspace,
		overlapReceipt.ShipmentID,
		overlapReceipt,
	); err != nil {
		t.Fatal(err)
	}
	_, err = review.PlanReviewFixes(overlap, nil, 3, overlapWorkspace)
	if err == nil || !strings.Contains(err.Error(), "overlapping or aliased owned paths") {
		t.Fatalf("%s: overlap error missing from replanning failure: %v", leanReviewMarker, err)
	}
	if _, err := review.PlanReviewFixes(findings, nil, 4, workspace); err == nil {
		t.Fatalf("%s: worker count above three was accepted", leanReviewMarker)
	}

	shipText := wave4Read(t, root, ".github/agents/_ship.agent.md")
	for _, clause := range []string{
		"one worktree",
		"cannot run Git/backlog tools",
		"mutate `.gsd/**`",
		"direct edits to `.backlogit/**` are also forbidden",
		"Ship alone runs consolidated verification",
	} {
		if !strings.Contains(shipText, clause) {
			t.Errorf("%s: Ship worker containment missing %q", leanReviewMarker, clause)
		}
	}
}

func leanReview251SDefectContract(t *testing.T, root string) {
	t.Helper()
	fixtures := []struct {
		name       string
		severity   string
		changes    []review.ReviewPathChange
		scopeDiff  string
		wantSignal string
	}{
		{
			name: "U4-home-precedence", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/deploy/engine.go", Mode: "100644"}},
			scopeDiff: "+func resolveBootstrapSource() error", wantSignal: "Correctness Reviewer",
		},
		{
			name: "U7-json-stdout", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/cli/bootstrap.go", Mode: "100644"}},
			scopeDiff: "+fmt.Fprintln(stdout, payload)", wantSignal: "Correctness Reviewer",
		},
		{
			name: "U8-json-stdout", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/cli/install.go", Mode: "100644"}},
			scopeDiff: "+return writeJSON(stdout, report)", wantSignal: "Correctness Reviewer",
		},
		{
			name: "U11-bootstrap-plan-clone", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/deploy/engine.go", Mode: "100644"}},
			scopeDiff: "+SourceKind: plan.SourceKind", wantSignal: "Security Reviewer",
		},
		{
			name: "U12-home-precedence", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/deploy/engine.go", Mode: "100644"}},
			scopeDiff: "+if plan.SourceKind != sourceMissing", wantSignal: "Correctness Reviewer",
		},
		{
			name: "SourceKind-trust-boundary", severity: "P0",
			changes:   []review.ReviewPathChange{{Path: "internal/deploy/engine.go", Mode: "100644"}},
			scopeDiff: "+func sealSourceKind(kind SourceKind) error", wantSignal: "Security Reviewer",
		},
	}

	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			roster, err := review.BuildDynamicReviewRoster(review.ReviewRosterRequest{
				Workspace: root, ReviewPass: 1, Phase: "ship",
				Changes: fixture.changes, ScopeDiff: []byte(fixture.scopeDiff),
			})
			if err != nil {
				t.Fatal(err)
			}
			if fixture.severity != "P0" {
				t.Fatalf("%s: synthetic 251-S fixture must retain P0 severity: %s", leanReviewMarker, fixture.severity)
			}
			if len(roster.Personas) < 3 {
				t.Fatalf("%s: %s routed to %d personas, want every required persona (minimum 3): %v", leanReviewMarker, fixture.name, len(roster.Personas), roster.Personas)
			}
			for _, required := range []string{"Correctness Reviewer", "Security Reviewer", "rubber-duck", "Go Reviewer"} {
				if !slices.Contains(roster.Personas, required) {
					t.Errorf("%s: %s omitted Core Triad/language persona %q: %v", leanReviewMarker, fixture.name, required, roster.Personas)
				}
			}
			if !slices.Contains(roster.Personas, fixture.wantSignal) {
				t.Errorf("%s: %s lost expected defect detector %q: %v", leanReviewMarker, fixture.name, fixture.wantSignal, roster.Personas)
			}
		})
	}
}
