package verifyworkspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// SHIP-8 (166-S / 158-F) static rendered-template contract tests.
//
// The sizing enforcement in this shipment is Stage/harvest INSTRUCTION TEXT, not
// a Go runtime gate: there is no callable assembly gate that reads
// size_composition. These tests therefore assert, over the rendered template
// text and the installed mirror, that the instructions carry individually
// locatable fail-closed clauses (plan H6). The overall mechanisation is PARTIAL.
//
//   - T1: harvest sizing gate fails closed when the registry advertises
//     features.sizing.
//   - T3: harvest sizing gate degrades loudly (never silently) when the registry
//     omits features.sizing, even if the operation surface accepts sizing params.
//   - T2: Stage Step 5 shipment-assembly size_composition clauses B1-B11 plus
//     template/mirror parity. Class R (red-first): B2, B4, B6, B7, B8, B9, B10,
//     B11. Class C (characterization / over-rejection guard): B1, B3, B5.

const (
	harvestBlockStart = "**sizing gate arming and fail-closed contract"
	harvestBlockEnd   = "**two-axis granularity gate"
	stageBlockStart   = "**size-composition read-back gate ("
	stageBlockEnd     = "\n6. **record"
)

var stageClauseStartRE = regexp.MustCompile(`(?mi)^\s*- \[SC-([A-Za-z0-9]+)\]`)

func sizingNormalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// sizingBlock returns the lower-cased, whitespace-normalised block that starts
// at the line containing start (case-insensitive) and runs to the first
// occurrence of end after it. The ORIGINAL bytes are returned so parity checks
// stay case-sensitive; callers normalise only for token assertions. It returns
// "" when the block is absent.
func sizingBlock(raw, start, end string) string {
	lower := strings.ToLower(raw)
	i := strings.Index(lower, start)
	if i < 0 {
		return ""
	}
	if ls := strings.LastIndex(lower[:i], "\n"); ls >= 0 {
		i = ls + 1
	} else {
		i = 0
	}
	j := strings.Index(lower[i:], end)
	if j < 0 {
		return ""
	}
	if len(lower) != len(raw) {
		return lower[i : i+j]
	}
	return raw[i : i+j]
}

func sizingReadRepo(t *testing.T, rel string) string {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func sizingRenderTemplate(t *testing.T, rel string) string {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	manifest, err := loadYAMLFile(filepath.Join(repo, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	vars := map[string]string{}
	if vu, ok := manifest["variables_used"].(map[string]any); ok {
		for k, v := range vu {
			if v != nil {
				vars[k] = fmt.Sprintf("%v", v)
			}
		}
	}
	return renderTemplate(sizingReadRepo(t, rel), vars)
}

func requireTokens(t *testing.T, where, text string, tokens []string) {
	t.Helper()
	for _, tok := range tokens {
		if !strings.Contains(text, strings.ToLower(tok)) {
			t.Errorf("%s: missing required clause token %q", where, tok)
		}
	}
}

// harvestSurfaces returns the rendered template and installed mirror text.
func harvestSurfaces(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		harvestTemplatePath:  sizingRenderTemplate(t, harvestTemplatePath),
		harvestInstalledPath: sizingReadRepo(t, harvestInstalledPath),
	}
}

// TestHarvestSizingGateFailsClosedWhenAdvertised is T1.
func TestHarvestSizingGateFailsClosedWhenAdvertised(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
	}{
		{"declares_single_ruleset_version", []string{"`ah-stage-sizing-v1`"}},
		{"registry_flag_is_sole_authority", []string{"`features.sizing` is the sole authoritative signal", "never arms the gate on its own"}},
		{"fails_closed_when_advertised", []string{"fail closed", "`features.sizing: true`"}},
		{"validates_enums_before_any_write", []string{"validate both `size` and `complexity`", "before the create call", "before any write"}},
		{"rejects_rather_than_coerces", []string{"rejects rather than coerces or defaults"}},
		{"split_triggers_are_checked_conditions", []string{"more than 2 hours", "`complexity: high`", "checked condition"}},
		{"three_call_write_sequence", []string{"create the task with no sizing params", "`size_source: agent`", "non-empty `size_ruleset_version`", "separate update call setting `complexity`"}},
		{"torn_state_is_recoverable", []string{"name the item id", "exact remaining call"}},
		{"enforce_on_new_only_no_autosplit", []string{"no retroactive sweep", "never auto-splits"}},
		{"decomposition_halt_not_session_halt", []string{"decomposition halt, never a session halt"}},
	}
	for rel, text := range harvestSurfaces(t) {
		block := sizingBlock(text, harvestBlockStart, harvestBlockEnd)
		for _, c := range cases {
			t.Run(rel+"/"+c.name, func(t *testing.T) {
				if block == "" {
					t.Fatalf("%s: sizing gate block %q not found", rel, harvestBlockStart)
				}
				requireTokens(t, rel, sizingNormalize(block), c.tokens)
			})
		}
	}
}

// TestHarvestSizingGateDegradesLoudlyWhenOmitted is T3.
func TestHarvestSizingGateDegradesLoudlyWhenOmitted(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
	}{
		{"omitted_or_false_degrades", []string{"absent or `false`", "degrade loudly"}},
		{"surface_params_do_not_arm", []string{"even if the operation surface accepts sizing params"}},
		{"reported_in_harvest_report", []string{"harvest report"}},
		{"never_silent", []string{"never silently"}},
		{"preserves_validated_values_as_prose", []string{"clearly labeled prose", "still enum-validated"}},
	}
	for rel, text := range harvestSurfaces(t) {
		block := sizingBlock(text, harvestBlockStart, harvestBlockEnd)
		for _, c := range cases {
			t.Run(rel+"/"+c.name, func(t *testing.T) {
				if block == "" {
					t.Fatalf("%s: sizing gate block %q not found", rel, harvestBlockStart)
				}
				requireTokens(t, rel, sizingNormalize(block), c.tokens)
			})
		}
	}
}

// stageSizingBlocks returns the size-composition block of the rendered Stage
// template and of the installed mirror, keyed by path.
func stageSizingBlocks(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for rel, text := range map[string]string{
		stageTemplatePath:  sizingRenderTemplate(t, stageTemplatePath),
		stageInstalledPath: sizingReadRepo(t, stageInstalledPath),
	} {
		out[rel] = sizingBlock(text, stageBlockStart, stageBlockEnd)
	}
	return out
}

// clauseText returns the normalised text of the individually locatable clause
// [SC-<id>] inside block, or "" when it is absent.
func clauseText(block, id string) string {
	locs := stageClauseStartRE.FindAllStringSubmatchIndex(block, -1)
	for n, loc := range locs {
		if strings.EqualFold(block[loc[2]:loc[3]], id) {
			end := len(block)
			if n+1 < len(locs) {
				end = locs[n+1][0]
			}
			return sizingNormalize(block[loc[0]:end])
		}
	}
	return ""
}

type boundaryCase struct {
	id     string
	class  string // "R" red-first, "C" characterization
	tokens []string
}

var stageBoundaryCases = []boundaryCase{
	{"B1", "C", []string{"unsized: 0", "non-empty histogram", "pass"}},
	{"B2", "R", []string{"unsized: 1", "non-empty histogram", "fail", "unsized member ids"}},
	{"B3", "C", []string{"unsized: 0", "empty histogram", "pass", "not an unsized"}},
	{"B4", "R", []string{"absent", "fail closed", "shape", "not zero"}},
	{"B5", "C", []string{"ruleset_version: null", "pass"}},
	{"B6", "R", []string{"unsized: false", "unsized: true", "bool", "fail closed", "type"}},
	{"B7", "R", []string{"unsized: 0.0", "float", "fail closed", "type"}},
	{"B8", "R", []string{"unsized: \"0\"", "string", "fail closed", "type", "never coerced"}},
	{"B9", "R", []string{"unsized: null", "fail closed", "type"}},
	{"B10", "R", []string{"unsized: -1", "negative", "fail closed", "range"}},
	{"B11a", "R", []string{"histogram", "absent", "fail closed", "shape"}},
	{"B11b", "R", []string{"histogram", "not a mapping", "fail closed", "shape"}},
}

// TestStageStep5SizeCompositionBoundaryClauses is T2: each boundary case is its
// own subtest so a section missing one clause fails exactly one case.
func TestStageStep5SizeCompositionBoundaryClauses(t *testing.T) {
	for rel, block := range stageSizingBlocks(t) {
		for _, c := range stageBoundaryCases {
			t.Run(fmt.Sprintf("%s/%s/class%s", rel, c.id, c.class), func(t *testing.T) {
				clause := clauseText(block, c.id)
				if c.class == "C" {
					// Characterization: a PASS disposition. Vacuously satisfied at the
					// unmodified baseline, where the whole block is absent. Once the
					// block exists the clause must be present, must say PASS and must
					// never fail-close (over-rejection guard).
					if clause == "" {
						if block == "" {
							return
						}
						t.Fatalf("%s: PASS clause [SC-%s] missing from a present size-composition block", rel, c.id)
					}
					requireTokens(t, rel+" "+c.id, clause, c.tokens)
					if strings.Contains(clause, "fail closed") {
						t.Errorf("%s %s: PASS clause must not fail closed: %q", rel, c.id, clause)
					}
					return
				}
				if clause == "" {
					t.Fatalf("%s: individually locatable clause [SC-%s] not found in Step 5 size-composition block", rel, c.id)
				}
				requireTokens(t, rel+" "+c.id, clause, c.tokens)
			})
		}
	}
}

// TestStageStep5SizeCompositionPreamble pins the validate-before-equality
// contract that surrounds the twelve clause entries (B1-B11, with B11 split
// into the absent and non-mapping cases).
func TestStageStep5SizeCompositionPreamble(t *testing.T) {
	tokens := []string{
		"read back after assembly",
		"`size_composition.unsized == 0`",
		"validated before the equality",
		"non-negative integer",
		"an int and not a bool",
		"`histogram` must be a mapping",
		"never coerce",
		"type, range, or shape",
		"does not gate on",
		"no aggregate size or complexity threshold",
		"enforce-on-new-only",
		"not in `harvest_ids` is a legacy member",
		"do not fail the assembly on it",
	}
	for rel, block := range stageSizingBlocks(t) {
		t.Run(rel, func(t *testing.T) {
			if block == "" {
				t.Fatalf("%s: size-composition read-back block not found in Step 5", rel)
			}
			requireTokens(t, rel, sizingNormalize(block), tokens)
			for _, line := range strings.Split(strings.ToLower(block), "\n") {
				if strings.Contains(line, "ruleset_version") &&
					!strings.Contains(line, "pass") && !strings.Contains(line, "not gate") {
					t.Errorf("%s: line mentions ruleset_version without a PASS/not-gate disposition: %q", rel, line)
				}
			}
		})
	}
}

// TestStageStep5SizeCompositionTemplateMirrorParity asserts the .tmpl render
// and the installed mirror agree byte-for-byte on the edited block.
func TestStageStep5SizeCompositionTemplateMirrorParity(t *testing.T) {
	blocks := stageSizingBlocks(t)
	tmpl, mirror := blocks[stageTemplatePath], blocks[stageInstalledPath]
	if tmpl == "" {
		t.Errorf("%s: size-composition read-back block not found", stageTemplatePath)
	}
	if mirror == "" {
		t.Errorf("%s: size-composition read-back block not found", stageInstalledPath)
	}
	if tmpl != mirror {
		t.Errorf("template and mirror disagree on the Step 5 size-composition block (%d vs %d bytes)", len(tmpl), len(mirror))
	}
}

// TestHarvestSizingGateTemplateMirrorParity asserts the rendered harvest template
// and the installed mirror agree on the sizing gate block.
func TestHarvestSizingGateTemplateMirrorParity(t *testing.T) {
	h := harvestSurfaces(t)
	ht := sizingBlock(h[harvestTemplatePath], harvestBlockStart, harvestBlockEnd)
	hm := sizingBlock(h[harvestInstalledPath], harvestBlockStart, harvestBlockEnd)
	if ht == "" || hm == "" {
		t.Fatalf("harvest sizing gate block missing (template %d bytes, mirror %d bytes)", len(ht), len(hm))
	}
	if ht != hm {
		t.Errorf("harvest template and mirror disagree on the sizing gate block (%d vs %d bytes)", len(ht), len(hm))
	}
}

// TestSizingBlockParityIsCaseSensitive guards the parity comparison against a
// case-only drift (for example features.sizing -> features.SIZING) that a
// lower-cased comparison would silently accept.
func TestSizingBlockParityIsCaseSensitive(t *testing.T) {
	text := sizingReadRepo(t, stageInstalledPath)
	orig := sizingBlock(text, stageBlockStart, stageBlockEnd)
	if orig == "" {
		t.Fatalf("%s: size-composition block not found", stageInstalledPath)
	}
	const from, to = "`features.sizing: true` (the same", "`features.SIZING: true` (the same"
	if !strings.Contains(text, from) {
		t.Fatalf("expected registry key literal %q in the Stage block", from)
	}
	mutated := strings.Replace(text, from, to, 1)
	if sizingBlock(mutated, stageBlockStart, stageBlockEnd) == orig {
		t.Errorf("a case-only mutation of the registry key must change the compared block")
	}
}
