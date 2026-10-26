package verifyworkspace

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const sentinelGate = "# no fourth quality gate configured"

func gateVars() map[string]string {
	return map[string]string{
		"QUALITY_GATE_1":       `markdownlint "**/*.md"`,
		"QUALITY_GATE_2":       "go test ./...",
		"QUALITY_GATE_3":       "bash scripts/ci-topology-check.sh",
		"QUALITY_GATE_4":       sentinelGate,
		"FORMAT_CHECK_COMMAND": "# no format check configured",
		"FORMAT_FIX_COMMAND":   "",
		"LINT_COMMAND":         `markdownlint "**/*.md"`,
		"TEST_COMMAND":         "go test ./...",
	}
}

// 156.001-T: a marked line with a sentinel-valued variable is omitted whole.
func TestOmitUnconfiguredGateSentinelLineDropped(t *testing.T) {
	src := "before\n" + omitMarker + "{{QUALITY_GATE_4}}\nafter\n"
	got := renderTemplate(src, gateVars())
	if got != "before\nafter\n" {
		t.Fatalf("156.001-T:sentinel-dropped: got %q", got)
	}
}

// Empty and absent values are equally unconfigured.
func TestOmitUnconfiguredGateEmptyAndAbsentDropped(t *testing.T) {
	src := omitMarker + "* run `{{FORMAT_FIX_COMMAND}}`\n" + omitMarker + "* run `{{QUALITY_GATE_9}}`\nkept\n"
	got := renderTemplate(src, gateVars())
	if got != "kept\n" {
		t.Fatalf("156.001-T:empty-absent-dropped: got %q", got)
	}
}

// A configured marked line keeps its content and only loses the marker.
func TestOmitUnconfiguredGateConfiguredKeepsLine(t *testing.T) {
	src := omitMarker + "* gate `{{QUALITY_GATE_2}}`\n"
	got := renderTemplate(src, gateVars())
	if got != "* gate `go test ./...`\n" {
		t.Fatalf("156.001-T:configured-kept: got %q", got)
	}
}

// An ordered list that loses an item is renumbered with no gap.
func TestOmitUnconfiguredGateRenumbersOrderedList(t *testing.T) {
	src := "1. " + "a\n" + omitMarker + "2. `{{FORMAT_CHECK_COMMAND}}`\n" + omitMarker + "3. `{{LINT_COMMAND}}`\n" + omitMarker + "4. `{{TEST_COMMAND}}`\nend\n"
	got := renderTemplate(src, gateVars())
	want := "1. a\n2. `markdownlint \"**/*.md\"`\n3. `go test ./...`\nend\n"
	if got != want {
		t.Fatalf("156.001-T:renumber: got %q want %q", got, want)
	}
}

// Unmarked lines are never touched, even with an empty variable (H3 parity).
func TestOmitUnconfiguredGateUnmarkedLineUntouched(t *testing.T) {
	src := "run `{{FORMAT_FIX_COMMAND}}` now\n1. x\n3. y\n"
	got := renderTemplate(src, gateVars())
	if got != "run `` now\n1. x\n3. y\n" {
		t.Fatalf("156.001-T:unmarked-untouched: got %q", got)
	}
}

// An absent variable outside the gate-name shape is an authoring error: the line
// is kept so the unresolved-placeholder scan reports it.
func TestOmitUnconfiguredGateAbsentNonGateTokenKept(t *testing.T) {
	src := omitMarker + "* uses `{{TYPO_NOT_A_GATE}}`\n"
	got := renderTemplate(src, gateVars())
	if got != "* uses `{{TYPO_NOT_A_GATE}}`\n" {
		t.Fatalf("156.001-T:absent-non-gate: got %q", got)
	}
}

// A dropped item's own sub-bullet may be dropped too; later items renumber.
func TestOmitUnconfiguredGateRenumbersAcrossSubBullets(t *testing.T) {
	src := omitMarker + "1. `{{FORMAT_CHECK_COMMAND}}`\n" + omitMarker + "   * fix `{{FORMAT_FIX_COMMAND}}`\n" + "2. `{{LINT_COMMAND}}`\n" + "3. `{{TEST_COMMAND}}`\n"
	got := renderTemplate(src, gateVars())
	want := "1. `markdownlint \"**/*.md\"`\n2. `go test ./...`\n"
	if got != want {
		t.Fatalf("156.001-T:renumber-sub-bullets: got %q want %q", got, want)
	}
}

var (
	emptyListItemRe = regexp.MustCompile(`^\s*([*+-]|\d+\.)\s*$`)
	headingRe       = regexp.MustCompile(`^#{1,6} `)
)

// assertStructurallySound enforces the plan-review P1 requirement: omission must
// not leave empty list items, empty inline code, headings with empty bodies, or
// a sentinel comment string in the rendered output.
func assertStructurallySound(t *testing.T, label, rendered string) {
	t.Helper()
	if strings.Contains(rendered, omitMarker) {
		t.Errorf("%s: omission marker survived", label)
	}
	if strings.Contains(rendered, "{{") {
		t.Errorf("%s: unresolved placeholder survived", label)
	}
	for _, s := range []string{"# no ", "# ..."} {
		if strings.Contains(rendered, s) {
			t.Errorf("%s: sentinel %q survived", label, s)
		}
	}
	if strings.Contains(rendered, "``") && !strings.Contains(rendered, "```") {
		t.Errorf("%s: empty inline code span survived", label)
	}
	lines := strings.Split(rendered, "\n")
	inFence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if emptyListItemRe.MatchString(l) {
			t.Errorf("%s: empty list item at line %d", label, i+1)
		}
		if strings.Contains(l, "``") && !strings.Contains(l, "```") {
			t.Errorf("%s: empty inline code at line %d: %q", label, i+1, l)
		}
		if headingRe.MatchString(l) {
			j := i + 1
			for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
				j++
			}
			if j >= len(lines) || headingRe.MatchString(lines[j]) {
				t.Errorf("%s: heading with empty body at line %d: %q", label, i+1, l)
			}
		}
	}
}

// fixCIVariants returns variables for the fix-ci template in which gates are
// unconfigured through different routes (sentinel, empty, absent).
func fixCIVariants() map[string]map[string]string {
	all := gateVars()
	none := map[string]string{
		"QUALITY_GATE_1": "# no quality gate configured", "QUALITY_GATE_2": "", "QUALITY_GATE_3": sentinelGate,
		"FORMAT_CHECK_COMMAND": "# no format configured", "FORMAT_FIX_COMMAND": "", "LINT_COMMAND": "", "TEST_COMMAND": "# no test",
	}
	return map[string]map[string]string{"partial": all, "none": none, "absent": {}}
}

// 156.001-T: the fix-ci template never emits sentinel strings or dangling structure.
func TestFixCITemplateOmitsUnconfiguredGates(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(repo, "templates", "skills", "fix-ci", "SKILL.md.tmpl"))
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for name, vars := range fixCIVariants() {
		full := map[string]string{}
		for k, v := range vars {
			full[k] = v
		}
		// Provide every non-gate token the template uses so only gate omission is under test.
		for _, m := range placeholderNameRe.FindAllStringSubmatch(src, -1) {
			if _, ok := full[m[1]]; !ok && !isGateToken(m[1]) {
				full[m[1]] = "x"
			}
		}
		assertStructurallySound(t, "fix-ci/"+name, renderTemplate(src, full))
	}
}

func isGateToken(n string) bool {
	return strings.HasPrefix(n, "QUALITY_GATE_") || strings.HasSuffix(n, "_COMMAND")
}
