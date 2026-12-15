package art

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

// art02Marker prefixes every RED-phase failure message of the roster test so the
// P-004 RED record can map the roster test to its stub-originated failure.
const art02Marker = "232.001-T:TestART02SoundnessLinterDetectsViolationsAndPassesValidQueue"

const art02QueueDir = ".backlogit/queue"

type art02Task struct {
	id      string
	parent  string
	title   string
	status  string
	labels  []string
	deps    []string
	refs    []string
	budget  []string
	ac      string
	noLabel bool
}

func (s art02Task) render() string {
	status := s.status
	if status == "" {
		status = "queued"
	}
	parent := s.parent
	if parent == "" {
		parent = "200-F"
	}
	title := s.title
	if title == "" {
		title = "Task " + s.id
	}
	labels := s.labels
	if len(labels) == 0 && !s.noLabel {
		labels = []string{"harness-surface:harness-architect"}
	}
	budget := s.budget
	if budget == nil {
		budget = []string{"`internal/a/a.go`", "`internal/a/a_test.go`"}
	}
	ac := s.ac
	if ac == "" {
		ac = "1. The behavior works."
	}
	var b strings.Builder
	b.WriteString("---\nartifact_type: task\n")
	fmt.Fprintf(&b, "id: %s\n", s.id)
	if len(labels) > 0 {
		b.WriteString("labels:\n")
		for _, l := range labels {
			fmt.Fprintf(&b, "    - %s\n", l)
		}
	}
	fmt.Fprintf(&b, "parent_id: %s\n", parent)
	fmt.Fprintf(&b, "status: %s\n", status)
	fmt.Fprintf(&b, "title: %q\n", title)
	if len(s.deps) > 0 {
		b.WriteString("dependencies:\n")
		for _, d := range s.deps {
			fmt.Fprintf(&b, "    - %s\n", d)
		}
	}
	if len(s.refs) > 0 {
		b.WriteString("references:\n")
		for _, r := range s.refs {
			fmt.Fprintf(&b, "    - %s\n", r)
		}
	}
	b.WriteString("---\n\nImplement the unit.\n\n## File Budget\n")
	for _, line := range budget {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	b.WriteString("\n## Acceptance Criteria\n")
	if ac != "-" {
		b.WriteString(ac + "\n")
	}
	return b.String()
}

func writeArt02File(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func writeArt02Task(t *testing.T, root string, s art02Task) string {
	t.Helper()
	rel := art02QueueDir + "/" + s.id + ".md"
	writeArt02File(t, root, rel, s.render())
	return rel
}

// newArt02Workspace builds a workspace with a queued feature 200-F, an archived done
// task 199.001-T, and a referenced docs/plan.md.
func newArt02Workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeArt02File(t, root, art02QueueDir+"/200-F.md", "---\nartifact_type: feature\nid: 200-F\nstatus: active\ntitle: \"Feature 200\"\n---\n\nFeature body.\n")
	writeArt02File(t, root, ".backlogit/archive/199.001-T.md", "---\nartifact_type: task\nid: 199.001-T\nparent_id: 200-F\nstatus: done\ntitle: \"Archived done task\"\n---\n\nDone.\n")
	writeArt02File(t, root, "docs/plan.md", "# Plan\n")
	return root
}

func hasArt02Finding(findings []detectors.DetectorFinding, keyword, relFile string) bool {
	for _, f := range findings {
		if f.DetectorID != DetectorIDART02 || !strings.Contains(strings.ToLower(f.Summary), keyword) {
			continue
		}
		for _, a := range f.AffectedArtifacts {
			if a == relFile {
				return true
			}
		}
	}
	return false
}

func findingsTouching(findings []detectors.DetectorFinding, relFile string) []detectors.DetectorFinding {
	var out []detectors.DetectorFinding
	for _, f := range findings {
		for _, a := range f.AffectedArtifacts {
			if a == relFile {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

func requireArt02Finding(t *testing.T, findings []detectors.DetectorFinding, keyword, relFile string) {
	t.Helper()
	if !hasArt02Finding(findings, keyword, relFile) {
		t.Fatalf("%s: expected an ART-02 finding containing %q affecting %s, got %+v", art02Marker, keyword, relFile, findings)
	}
}

func TestART02SoundnessLinterDetectsViolationsAndPassesValidQueue(t *testing.T) {
	// Valid queue: zero findings.
	root := newArt02Workspace(t)
	validRel := writeArt02Task(t, root, art02Task{
		id:     "200.001-T",
		deps:   []string{"199.001-T"},
		refs:   []string{"docs/plan.md", "stash:ABCD1234", "pr:12", "commit:abc123"},
		labels: []string{"harness-surface:none"},
		budget: []string{"`internal/a/a.go`", "`internal/a/b.go`"},
	})
	if got := DetectART02(detectors.NewDetectorContext(root)); len(got) != 0 {
		t.Fatalf("expected 0 findings on a valid queue, got %+v", got)
	}

	// Violations, one per task so attribution is checked per file.
	wide := writeArt02Task(t, root, art02Task{id: "200.002-T", budget: []string{"`a/1.go`", "`a/2.go`", "`a/3.go`", "`a/4.go`"}})
	plain := writeArt02Task(t, root, art02Task{id: "200.003-T", budget: []string{"internal/foo/bar.go"}})
	nolabel := writeArt02Task(t, root, art02Task{id: "200.004-T", noLabel: true, ac: "-"})
	badParent := writeArt02Task(t, root, art02Task{id: "200.005-T", parent: "999-F"})
	badDep := writeArt02Task(t, root, art02Task{id: "200.006-T", deps: []string{"999.001-T"}})
	selfDep := writeArt02Task(t, root, art02Task{id: "200.007-T", deps: []string{"200.007-T"}})
	badRef := writeArt02Task(t, root, art02Task{id: "200.008-T", refs: []string{"docs/missing.md", "stash:ZZZZZZZZ"}})
	cycleA := writeArt02Task(t, root, art02Task{id: "200.009-T", deps: []string{"200.0091-T"}})
	cycleB := writeArt02Task(t, root, art02Task{id: "200.0091-T", deps: []string{"200.009-T"}})
	tri1 := writeArt02Task(t, root, art02Task{id: "200.010-T", deps: []string{"200.011-T"}})
	tri2 := writeArt02Task(t, root, art02Task{id: "200.011-T", deps: []string{"200.012-T"}})
	tri3 := writeArt02Task(t, root, art02Task{id: "200.012-T", deps: []string{"200.010-T"}})
	dup1 := writeArt02Task(t, root, art02Task{id: "200.030-T", title: "Same title"})
	dup2 := writeArt02Task(t, root, art02Task{id: "200.031-T", title: "Same title"})
	otherParent := writeArt02Task(t, root, art02Task{id: "201.001-T", parent: "199.001-T", title: "Same title"})

	findings := DetectART02(detectors.NewDetectorContext(root))
	for _, f := range findings {
		if err := f.Validate(); err != nil {
			t.Fatalf("invalid finding %+v: %v", f, err)
		}
		if f.DetectorID != DetectorIDART02 {
			t.Fatalf("unexpected detector id %q", f.DetectorID)
		}
	}
	requireArt02Finding(t, findings, "width", wide)
	requireArt02Finding(t, findings, "backtick", plain)
	for _, finding := range findingsTouching(findings, plain) {
		if strings.Contains(strings.ToLower(finding.Summary), "backtick") && finding.Severity != "high" {
			t.Fatalf("unparseable File Budget entry must fail closed, got %+v", finding)
		}
	}
	requireArt02Finding(t, findings, "harness-surface", nolabel)
	requireArt02Finding(t, findings, "acceptance criteria", nolabel)
	requireArt02Finding(t, findings, "parent_id", badParent)
	requireArt02Finding(t, findings, "dependency", badDep)
	requireArt02Finding(t, findings, "self-dependency", selfDep)
	requireArt02Finding(t, findings, "reference", badRef)
	requireArt02Finding(t, findings, "cycle", cycleA)
	requireArt02Finding(t, findings, "cycle", cycleB)
	for _, rel := range []string{tri1, tri2, tri3} {
		requireArt02Finding(t, findings, "cycle", rel)
	}
	requireArt02Finding(t, findings, "duplicate title", dup1)
	requireArt02Finding(t, findings, "duplicate title", dup2)
	// stash:/pr:/commit: references are never filesystem-checked.
	if hasArt02Finding(findings, "reference", validRel) {
		t.Fatalf("%s: stash/pr/commit references must be ignored for %s", art02Marker, validRel)
	}
	// A valid item and a same-title item under a different parent stay clean.
	for _, rel := range []string{validRel, otherParent} {
		if got := findingsTouching(findings, rel); len(got) != 0 {
			t.Fatalf("%s: expected no findings for %s, got %+v", art02Marker, rel, got)
		}
	}

	// max_files_per_task is configurable (int and float64 from decoded JSON/YAML).
	for _, v := range []any{4, float64(4), int64(4)} {
		ctx := detectors.NewDetectorContext(root)
		ctx.DetectorMetadata = map[string]any{"max_files_per_task": v}
		if hasArt02Finding(DetectART02(ctx), "width", wide) {
			t.Fatalf("%s: max_files_per_task=%v (%T) must allow a 4-file budget", art02Marker, v, v)
		}
	}
	ctx := detectors.NewDetectorContext(root)
	ctx.DetectorMetadata = map[string]any{"max_files_per_task": float64(1)}
	requireArt02Finding(t, DetectART02(ctx), "width", validRel)

	checkART02TargetFilesScoping(t)
}

// checkART02TargetFilesScoping verifies TargetFiles limits emitted findings while the
// full queued dependency graph is still traversed for cycle detection.
func checkART02TargetFilesScoping(t *testing.T) {
	t.Helper()
	root := newArt02Workspace(t)
	a := writeArt02Task(t, root, art02Task{id: "200.010-T", deps: []string{"200.011-T"}})
	writeArt02Task(t, root, art02Task{id: "200.011-T", deps: []string{"200.012-T"}})
	writeArt02Task(t, root, art02Task{id: "200.012-T", deps: []string{"200.010-T"}})
	outOfScope := writeArt02Task(t, root, art02Task{id: "200.020-T", budget: []string{"`a/1.go`", "`a/2.go`", "`a/3.go`", "`a/4.go`"}})

	ctx := detectors.NewDetectorContext(root)
	ctx.TargetFiles = []string{a}
	findings := DetectART02(ctx)
	requireArt02Finding(t, findings, "cycle", a)
	if got := findingsTouching(findings, outOfScope); len(got) != 0 {
		t.Fatalf("%s: findings for out-of-scope %s must not be emitted, got %+v", art02Marker, outOfScope, got)
	}
	if all := DetectART02(detectors.NewDetectorContext(root)); !hasArt02Finding(all, "width", outOfScope) {
		t.Fatalf("%s: unscoped run must report the width violation on %s, got %+v", art02Marker, outOfScope, all)
	}
}

func TestART02ReportsUnparseableAndMalformedQueueItems(t *testing.T) {
	root := newArt02Workspace(t)
	noFM := art02QueueDir + "/200.040-T.md"
	writeArt02File(t, root, noFM, "No frontmatter at all.\n")
	badYAML := art02QueueDir + "/200.041-T.md"
	writeArt02File(t, root, badYAML, "---\nid: 200.041-T\nstatus: [unterminated\n---\n\nBody.\n")
	findings := DetectART02(detectors.NewDetectorContext(root))
	if !hasArt02Finding(findings, "unparseable", noFM) {
		t.Fatalf("expected an unparseable finding for a queue item without frontmatter, got %+v", findings)
	}
	if !hasArt02Finding(findings, "unparseable", badYAML) {
		t.Fatalf("expected an unparseable finding for a queue item with a YAML syntax error, got %+v", findings)
	}
}

func TestART02FlagsMultipleHarnessSurfaceLabels(t *testing.T) {
	root := newArt02Workspace(t)
	rel := writeArt02Task(t, root, art02Task{
		id:     "200.042-T",
		labels: []string{"harness-surface:none", "harness-surface:harness-architect"},
	})
	if !hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "harness-surface", rel) {
		t.Fatalf("expected a finding for two harness-surface labels on %s", rel)
	}
}

func TestART02SectionIgnoresFencedContent(t *testing.T) {
	body := "## File Budget\n- `a/1.go`\n````text\n- not a path\n```\n- still fenced\n````\n- `a/2.go`\n\n## Acceptance Criteria\n```\nonly fenced\n```\n"
	lines, found := art02Section(body, "File Budget")
	if !found {
		t.Fatalf("File Budget section not found")
	}
	var bullets int
	for _, l := range lines {
		if strings.HasPrefix(l, "- ") {
			bullets++
		}
	}
	if bullets != 2 {
		t.Fatalf("expected 2 non-fenced bullets, got %d in %q", bullets, lines)
	}
	ac, _ := art02Section(body, "Acceptance Criteria")
	for _, l := range ac {
		if strings.TrimSpace(l) != "" {
			t.Fatalf("fenced-only Acceptance Criteria must read as empty, got %q", ac)
		}
	}
}

func TestART02ReportsOverlappingCyclesForInScopeNode(t *testing.T) {
	root := newArt02Workspace(t)
	writeArt02Task(t, root, art02Task{id: "200.050-T", deps: []string{"200.051-T", "200.052-T"}})
	writeArt02Task(t, root, art02Task{id: "200.051-T", deps: []string{"200.050-T"}})
	c := writeArt02Task(t, root, art02Task{id: "200.052-T", deps: []string{"200.051-T"}})
	ctx := detectors.NewDetectorContext(root)
	ctx.TargetFiles = []string{c}
	findings := DetectART02(ctx)
	if !hasArt02Finding(findings, "cycle", c) {
		t.Fatalf("expected a cycle finding affecting the in-scope node %s (A->B, B->A, A->C, C->B), got %+v", c, findings)
	}
	cycles := 0
	for _, f := range findings {
		if strings.Contains(strings.ToLower(f.Summary), "cycle") {
			cycles++
		}
	}
	if cycles != 1 {
		t.Fatalf("expected exactly one finding for the overlapping cyclic component, got %d: %+v", cycles, findings)
	}
}

func TestART02ZeroFindingsOnCurrentRepositoryQueue(t *testing.T) {
	root := newArt02Workspace(t)
	writeArt02Task(t, root, art02Task{
		id:     "200.001-T",
		deps:   []string{"199.001-T"},
		refs:   []string{"docs/plan.md", "stash:ABCD1234"},
		labels: []string{"harness-surface:none"},
	})
	if got := DetectART02(detectors.NewDetectorContext(root)); len(got) != 0 {
		t.Fatalf("expected 0 ART-02 findings on hermetic valid queue, got %d: %+v", len(got), got)
	}
}

func TestART02RejectsSymlinkEscapingReferenceAndRespectsBacklogRootOverride(t *testing.T) {
	t.Run("rejects_symlink_escaping_workspace_root", func(t *testing.T) {
		outside := t.TempDir()
		secret := filepath.Join(outside, "secret.md")
		if err := os.WriteFile(secret, []byte("# outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		root := newArt02Workspace(t)
		linkPath := filepath.Join(root, "docs", "escape.md")
		if err := os.Symlink(secret, linkPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		rel := writeArt02Task(t, root, art02Task{
			id:   "200.060-T",
			refs: []string{"docs/escape.md"},
		})
		findings := DetectART02(detectors.NewDetectorContext(root))
		requireArt02Finding(t, findings, "unresolved reference", rel)
	})

	t.Run("dual_root_ambiguity_emits_high_finding_and_stops", func(t *testing.T) {
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", "")
		_ = os.Unsetenv("BACKLOGIT_WORKSPACE_DIR")
		root := newArt02Workspace(t)
		writeArt02File(t, root, ".backlog/queue/200-F.md", "---\nartifact_type: feature\nid: 200-F\nstatus: active\ntitle: \"F\"\n---\n")
		// Also add an invalid task in .backlogit to verify enumeration stops immediately.
		writeArt02Task(t, root, art02Task{id: "200.061-T", parent: "999-F"})

		findings := DetectART02(detectors.NewDetectorContext(root))
		if len(findings) != 1 || findings[0].Severity != "high" || !strings.Contains(findings[0].Summary, "ART-02/backlog-root-error") || !strings.Contains(findings[0].Summary, "multiple backlog directories are present") {
			t.Fatalf("expected single high ART-02/backlog-root-error finding for dual-root ambiguity, got %+v", findings)
		}
	})

	t.Run("invalid_or_unavailable_override_emits_high_finding_and_stops", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			val  string
		}{
			{name: "invalid_name", val: "invalid"},
			{name: "missing_override_dir", val: ".backlog"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv("BACKLOGIT_WORKSPACE_DIR", tc.val)
				root := newArt02Workspace(t)
				writeArt02Task(t, root, art02Task{id: "200.062-T", parent: "999-F"})
				findings := DetectART02(detectors.NewDetectorContext(root))
				if len(findings) != 1 || findings[0].Severity != "high" || !strings.Contains(findings[0].Summary, "ART-02/backlog-root-error") {
					t.Fatalf("expected single high ART-02/backlog-root-error finding for %s, got %+v", tc.name, findings)
				}
			})
		}

	})

	t.Run("symlink_backlog_root_emits_high_finding_and_stops", func(t *testing.T) {
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", "")
		_ = os.Unsetenv("BACKLOGIT_WORKSPACE_DIR")
		outside := t.TempDir()
		root := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(root, ".backlogit")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		findings := DetectART02(detectors.NewDetectorContext(root))
		if len(findings) != 1 || findings[0].Severity != "high" || !strings.Contains(findings[0].Summary, "ART-02/backlog-root-error") {
			t.Fatalf("expected single high ART-02/backlog-root-error finding for symlink root, got %+v", findings)
		}
	})

	t.Run("valid_override_selects_backlog_exclusively", func(t *testing.T) {
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
		root := newArt02Workspace(t)
		// Put an invalid task in .backlogit, and a valid task in .backlog.
		writeArt02Task(t, root, art02Task{id: "200.063-T", parent: "999-F"})
		writeArt02File(t, root, ".backlog/queue/200-F.md", "---\nartifact_type: feature\nid: 200-F\nstatus: active\ntitle: \"Feature 200\"\n---\n")
		writeArt02File(t, root, ".backlog/queue/200.001-T.md", (art02Task{id: "200.001-T", refs: []string{"docs/plan.md"}}).render())

		if findings := DetectART02(detectors.NewDetectorContext(root)); len(findings) != 0 {
			t.Fatalf("expected 0 findings when BACKLOGIT_WORKSPACE_DIR=.backlog selects valid .backlog, got %+v", findings)
		}
	})

	t.Run("absent_backlog_without_override_returns_zero_findings", func(t *testing.T) {
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", "")
		_ = os.Unsetenv("BACKLOGIT_WORKSPACE_DIR")
		root := t.TempDir()
		if findings := DetectART02(detectors.NewDetectorContext(root)); len(findings) != 0 {
			t.Fatalf("expected 0 findings when backlog is absent without override, got %+v", findings)
		}
	})
}

func writeART02Profile(t *testing.T, root, primary string, secondary ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("---\nschema_version: \"1.1.0\"\nlanguages:\n  primary: ")
	fmt.Fprintf(&b, "%q\n", primary)
	if len(secondary) > 0 {
		b.WriteString("  secondary:\n")
		for _, language := range secondary {
			fmt.Fprintf(&b, "    - %q\n", language)
		}
	}
	writeArt02File(t, root, ".gsd/workspace-profile.yaml", b.String())
}

func TestART02ParseManifestMapNormalizesTemplatePaths(t *testing.T) {
	manifest := []byte(`artifacts:
  - path: ".github/skills/review/SKILL.md"
    template: "skills/review/SKILL.md.tmpl"
  - path: ".github/skills/custom/SKILL.md"
    template: "custom/templates/review/SKILL.md.tmpl"
  - path: ".github/prompts/review.prompt.md"
    template: "templates/prompts/review.prompt.md.tmpl"
  - path: ".github/skills/escaped/SKILL.md"
    template: "../outside/SKILL.md.tmpl"
`)

	got, err := art02ParseManifestMap(manifest)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		".github/skills/review/SKILL.md":   "templates/skills/review/SKILL.md.tmpl",
		".github/skills/custom/SKILL.md":   "templates/custom/templates/review/SKILL.md.tmpl",
		".github/prompts/review.prompt.md": "templates/prompts/review.prompt.md.tmpl",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("manifest map = %#v, want %#v", got, want)
	}

	classification, err := art02ClassifyBudgetPaths(
		art02UniversalLanguageProfile(),
		got,
		[]string{
			"templates/skills/review/SKILL.md.tmpl",
			".github/skills/review/SKILL.md",
			"templates/custom/templates/review/SKILL.md.tmpl",
			".github/skills/custom/SKILL.md",
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, mirror := range []string{
		".github/skills/review/SKILL.md",
		".github/skills/custom/SKILL.md",
	} {
		found := false
		for _, luggage := range classification.Luggage {
			found = found || luggage == mirror
		}
		if !found {
			t.Fatalf("manifest mirror %q was not paired to its normalized template: %+v", mirror, classification)
		}
	}
}

func TestART02LanguageAgnosticBudgetPairing(t *testing.T) {
	tests := []struct {
		name       string
		primary    string
		primaryOne string
		testOne    string
	}{
		{name: "go", primary: "go", primaryOne: "pkg/item.go", testOne: "pkg/item_test.go"},
		{name: "typescript", primary: "typescript", primaryOne: "src/item.ts", testOne: "src/item.test.ts"},
		{name: "python", primary: "python", primaryOne: "pkg/item.py", testOne: "pkg/test_item.py"},
		{name: "rust", primary: "rust", primaryOne: "src/item.rs", testOne: "src/item_test.rs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := art02ParseLanguageProfile([]byte(fmt.Sprintf("schema_version: %q\nlanguages:\n  primary: %q\n", "1.1.0", tc.primary)))
			if err != nil {
				t.Fatal(err)
			}
			second := "pkg/second" + filepath.Ext(tc.primaryOne)
			third := "pkg/third" + filepath.Ext(tc.primaryOne)
			paired := []string{
				tc.primaryOne, tc.testOne,
				second, art02ColocatedTestCandidates(profile, second)[0],
				third, art02ColocatedTestCandidates(profile, third)[0],
				"templates/agents/reviewer.agent.md.tmpl",
				".github/agents/reviewer.agent.md",
				".gsd/harness-manifest.yaml",
			}
			got, err := art02ClassifyBudgetPaths(profile, map[string]string{".github/agents/reviewer.agent.md": "templates/agents/reviewer.agent.md.tmpl"}, paired)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Passengers) != 4 || len(got.Luggage) != 5 {
				t.Fatalf("paired classification = %d passengers/%d luggage, want 4/5: %+v", len(got.Passengers), len(got.Luggage), got)
			}
			templateIsPassenger := false
			for _, passenger := range got.Passengers {
				templateIsPassenger = templateIsPassenger || passenger == "templates/agents/reviewer.agent.md.tmpl"
			}
			mirrorIsLuggage := false
			for _, luggage := range got.Luggage {
				mirrorIsLuggage = mirrorIsLuggage || luggage == ".github/agents/reviewer.agent.md"
			}
			if !templateIsPassenger || !mirrorIsLuggage {
				t.Fatalf("template/mirror pairing must keep template as passenger and mirror as luggage: %+v", got)
			}

			unpaired := []string{
				tc.primaryOne,
				art02ColocatedTestCandidates(profile, "pkg/unrelated"+filepath.Ext(tc.primaryOne))[0],
				".github/agents/unrelated.md",
				".gsd/harness-manifest.yaml",
			}
			got, err = art02ClassifyBudgetPaths(profile, nil, unpaired)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Passengers) != 4 || len(got.Luggage) != 0 {
				t.Fatalf("unpaired classification = %d passengers/%d luggage, want 4/0: %+v", len(got.Passengers), len(got.Luggage), got)
			}
		})
	}
}

func TestART02WidthUsesPassengersAcrossLanguages(t *testing.T) {
	tests := []struct {
		name       string
		primary    string
		primaryOne string
		testOne    string
		extension  string
	}{
		{name: "go", primary: "go", primaryOne: "pkg/item.go", testOne: "pkg/item_test.go", extension: ".go"},
		{name: "typescript", primary: "typescript", primaryOne: "src/item.ts", testOne: "src/item.test.ts", extension: ".ts"},
		{name: "python", primary: "python", primaryOne: "pkg/item.py", testOne: "pkg/test_item.py", extension: ".py"},
		{name: "rust", primary: "rust", primaryOne: "src/item.rs", testOne: "src/item_test.rs", extension: ".rs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := art02ParseLanguageProfile([]byte(fmt.Sprintf("schema_version: %q\nlanguages:\n  primary: %q\n", "1.1.0", tc.primary)))
			if err != nil {
				t.Fatal(err)
			}
			second := "pkg/second" + tc.extension
			paired := []string{
				"`" + tc.primaryOne + "`", "`" + tc.testOne + "`",
				"`" + second + "`", "`" + art02ColocatedTestCandidates(profile, second)[0] + "`",
				"`templates/agents/reviewer.agent.md.tmpl`",
				"`.github/agents/reviewer.agent.md`",
				"`.gsd/harness-manifest.yaml`",
			}
			root := newArt02Workspace(t)
			writeART02Profile(t, root, tc.primary)
			pairedRel := writeArt02Task(t, root, art02Task{id: "200.065-T", budget: paired})
			if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "width", pairedRel) {
				t.Fatalf("three passengers with verified luggage must pass width")
			}

			wideRel := writeArt02Task(t, root, art02Task{
				id: "200.066-T",
				budget: []string{
					"`pkg/one" + tc.extension + "`", "`pkg/two" + tc.extension + "`",
					"`pkg/three" + tc.extension + "`", "`pkg/four" + tc.extension + "`",
				},
			})
			requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "width", wideRel)

			unrelatedTest := art02ColocatedTestCandidates(profile, "pkg/unrelated"+tc.extension)[0]
			unpairedRel := writeArt02Task(t, root, art02Task{
				id: "200.067-T",
				budget: []string{
					"`" + tc.primaryOne + "`", "`" + unrelatedTest + "`",
					"`.github/agents/unrelated.md`", "`.gsd/harness-manifest.yaml`",
				},
			})
			requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "width", unpairedRel)

			testOnlyRel := writeArt02Task(t, root, art02Task{
				id: "200.068-T",
				budget: []string{
					"`" + art02ColocatedTestCandidates(profile, "pkg/a"+tc.extension)[0] + "`",
					"`" + art02ColocatedTestCandidates(profile, "pkg/b"+tc.extension)[0] + "`",
					"`" + art02ColocatedTestCandidates(profile, "pkg/c"+tc.extension)[0] + "`",
					"`" + art02ColocatedTestCandidates(profile, "pkg/d"+tc.extension)[0] + "`",
				},
			})
			requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "width", testOnlyRel)
		})
	}
}

func TestART02BudgetProfileFailsClosed(t *testing.T) {
	t.Run("malformed", func(t *testing.T) {
		root := newArt02Workspace(t)
		writeArt02File(t, root, ".gsd/workspace-profile.yaml", "schema_version: \"1.1.0\"\nlanguages: [broken\n")
		rel := writeArt02Task(t, root, art02Task{id: "200.070-T"})
		requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "workspace profile", rel)
	})
	t.Run("symlink", func(t *testing.T) {
		root := newArt02Workspace(t)
		outside := t.TempDir()
		target := filepath.Join(outside, "profile.yaml")
		if err := os.WriteFile(target, []byte("schema_version: \"1.1.0\"\nlanguages:\n  primary: go\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		writeArt02File(t, root, ".gsd/keep", "")
		if err := os.Symlink(target, filepath.Join(root, ".gsd", "workspace-profile.yaml")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		rel := writeArt02Task(t, root, art02Task{id: "200.071-T"})
		requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "workspace profile", rel)
	})
}

func TestART02RecognizesMetadataLanguagesAsNoOpFormats(t *testing.T) {
	profile, err := art02ParseLanguageProfile([]byte(`schema_version: "1.1.0"
languages:
  primary: go
  secondary:
    - markdown
    - md
    - yaml
    - yml
    - json
`))
	if err != nil {
		t.Fatal(err)
	}
	wantLanguages := []string{"go", "markdown", "yaml", "json"}
	if strings.Join(profile.Languages, ",") != strings.Join(wantLanguages, ",") {
		t.Fatalf("normalized languages = %v, want %v", profile.Languages, wantLanguages)
	}
	exts := art02LanguageExts(profile)
	if len(exts) != 1 || exts[".go"] != "go" {
		t.Fatalf("metadata formats must be zero-pattern no-ops; source mappings = %v", exts)
	}
	for _, relPath := range []string{"docs/guide.md", "config/settings.yml", "config/settings.yaml", "data/items.json"} {
		if art02IsPrimarySource(profile, relPath) {
			t.Fatalf("%s must not be classified as primary source", relPath)
		}
		if candidates := art02ColocatedTestCandidates(profile, relPath); len(candidates) != 0 {
			t.Fatalf("%s test candidates = %v, want none", relPath, candidates)
		}
	}
}

func TestART02LanguageProfilesPreserveSourceMappingsAndFallbackForOtherLanguages(t *testing.T) {
	tests := []struct {
		language string
		source   string
		test     string
	}{
		{language: "go", source: "pkg/item.go", test: "pkg/item_test.go"},
		{language: "typescript", source: "src/item.ts", test: "src/item.test.ts"},
		{language: "python", source: "pkg/item.py", test: "pkg/test_item.py"},
		{language: "rust", source: "src/item.rs", test: "src/item_test.rs"},
	}
	for _, tc := range tests {
		t.Run(tc.language, func(t *testing.T) {
			profile, err := art02ParseLanguageProfile([]byte(fmt.Sprintf(
				"schema_version: %q\nlanguages:\n  primary: %q\n",
				"1.1.0", tc.language,
			)))
			if err != nil {
				t.Fatal(err)
			}
			if !art02IsPrimarySource(profile, tc.source) {
				t.Fatalf("%s not recognized as %s primary source", tc.source, tc.language)
			}
			candidates := art02ColocatedTestCandidates(profile, tc.source)
			if len(candidates) == 0 || !slices.Contains(candidates, tc.test) {
				t.Fatalf("%s test candidates = %v, want %s", tc.source, candidates, tc.test)
			}
		})
	}

	for _, tc := range []struct {
		name       string
		primary    string
		secondary  []string
		paths      []string
		passengers int
		luggage    int
	}{
		{name: "ruby", primary: "Ruby", paths: []string{"lib/item.rb", "spec/item_spec.rb"}, passengers: 2},
		{name: "cplusplus", primary: "C++", paths: []string{"src/item.cpp", "src/item_test.cpp"}, passengers: 2},
		{name: "swift", primary: "Swift", paths: []string{"Sources/item.swift", "Tests/itemTests.swift"}, passengers: 2},
		{
			name: "go with bash secondary", primary: "Go", secondary: []string{"Bash"},
			paths: []string{"internal/item.go", "internal/item_test.go", "scripts/build.sh"}, passengers: 2, luggage: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts := []string{
				`schema_version: "1.1.0"`,
				"languages:",
				"  primary: " + tc.primary,
			}
			if len(tc.secondary) > 0 {
				parts = append(parts, "  secondary:")
				for _, language := range tc.secondary {
					parts = append(parts, "    - "+language)
				}
			}
			profile, err := art02ParseLanguageProfile([]byte(strings.Join(parts, "\n")))
			if err != nil {
				t.Fatalf("schema-valid generic language rejected: %v", err)
			}
			got, err := art02ClassifyBudgetPaths(profile, nil, tc.paths)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Passengers) != tc.passengers || len(got.Luggage) != tc.luggage {
				t.Fatalf("classification = %d passengers/%d luggage, want %d/%d: %+v",
					len(got.Passengers), len(got.Luggage), tc.passengers, tc.luggage, got)
			}
		})
	}
}

func TestValidateART02BudgetCompletenessUnionAndCutoff(t *testing.T) {
	root := newArt02Workspace(t)
	writeART02Profile(t, root, "go")
	writeArt02File(t, root, "internal/alpha/thing.go", "package alpha\n")
	writeArt02File(t, root, "internal/alpha/thing_test.go", "package alpha\n")

	primary := writeArt02Task(t, root, art02Task{id: "200.080-T", budget: []string{"`internal/alpha/thing.go`"}})
	findings := DetectART02(detectors.NewDetectorContext(root))
	requireArt02Finding(t, findings, "missing colocated test", primary)
	requireArt02Finding(t, ValidateART02BudgetCompleteness(root), "missing colocated test", primary)

	writeArt02File(t, root, primary, (art02Task{
		id:     "200.080-T",
		budget: []string{"`internal/alpha/thing.go`", "`internal/alpha/thing_test.go`"},
	}).render())
	if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", primary) {
		t.Fatalf("same-task exact-stem test must satisfy completeness")
	}

	writeArt02File(t, root, primary, (art02Task{id: "200.080-T", budget: []string{"`internal/alpha/thing.go`"}}).render())
	writeArt02Task(t, root, art02Task{id: "200.081-T", budget: []string{"`internal/alpha/thing_test.go`"}})
	if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", primary) {
		t.Fatalf("active sibling must satisfy the feature union")
	}
	archiveRel := art02QueueDir + "/200.081-T.md"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(archiveRel)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(archiveRel))); err != nil {
		t.Fatal(err)
	}
	archivedDone := strings.Replace(
		string(raw),
		"status: queued",
		"status: archived\narchived_status: done",
		1,
	)
	writeArt02File(t, root, ".backlogit/archive/200.081-T.md", archivedDone)
	if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", primary) {
		t.Fatalf("archive-resident archived_status: done sibling must satisfy the feature union")
	}
	archivedQueued := strings.Replace(archivedDone, "archived_status: done", "archived_status: queued", 1)
	writeArt02File(t, root, ".backlogit/archive/200.081-T.md", archivedQueued)
	requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", primary)
	writeArt02File(t, root, ".backlogit/archive/200.081-T.md", archivedDone)

	archiveShipmentRel := ".backlogit/archive/201.001-T.md"
	writeArt02File(t, root, archiveShipmentRel, (art02Task{
		id: "201.001-T", parent: "201-F", status: "done", budget: []string{"`internal/alpha/thing_test.go`"},
	}).render())
	writeArt02File(t, root, ".backlogit/queue/200-S.md", "---\nartifact_type: shipment\nid: 200-S\nstatus: active\ncustom_fields:\n  items:\n    - 200.080-T\n    - 201.001-T\n---\n")
	if hasArt02Finding(ValidateART02BudgetCompleteness(root), "missing colocated test", primary) {
		t.Fatalf("archive-resident shipment member must satisfy the shipment union")
	}

	legacyBody := (art02Task{id: "200.082-T", budget: []string{"`internal/alpha/thing.go`"}}).render()
	legacyBody = strings.Replace(legacyBody, "artifact_type: task\n", "artifact_type: task\ncreated_at: 2026-12-05T00:00:00Z\n", 1)
	legacyRel := art02QueueDir + "/200.082-T.md"
	writeArt02File(t, root, legacyRel, legacyBody)
	if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", legacyRel) {
		t.Fatalf("pre-cutoff legacy task must be exempt")
	}

	writeArt02File(t, root, "internal/alpha/forced.go", "package alpha\n")
	writeArt02File(t, root, "internal/alpha/forced_test.go", "package alpha\n")
	forcedBody := (art02Task{id: "200.083-T", budget: []string{"`internal/alpha/forced.go`"}}).render()
	forcedBody = strings.Replace(forcedBody, "artifact_type: task\n", "artifact_type: task\ncreated_at: 2026-12-05T00:00:00Z\ncustom_fields:\n  enforce_companion_completeness: true\n", 1)
	forcedRel := art02QueueDir + "/200.083-T.md"
	writeArt02File(t, root, forcedRel, forcedBody)
	requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", forcedRel)

	writeArt02File(t, root, "internal/alpha/unsafe.go", "package alpha\n")
	if err := os.Mkdir(filepath.Join(root, "internal", "alpha", "unsafe_test.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	unsafeRel := art02QueueDir + "/200.084-T.md"
	writeArt02Task(t, root, art02Task{id: "200.084-T", budget: []string{"`internal/alpha/unsafe.go`"}})
	requireArt02Finding(t, DetectART02(detectors.NewDetectorContext(root)), "could not be inspected safely", unsafeRel)
}

func TestART02BudgetUnionRequiresEligibleTaskResidency(t *testing.T) {
	target := parseART02Item((art02Task{id: "200.080-T", status: "active", budget: []string{"`internal/alpha/thing.go`"}}).render())
	target.InQueue = true
	for _, tc := range []struct {
		name      string
		inQueue   bool
		status    string
		wantUsage bool
	}{
		{name: "queue queued", inQueue: true, status: "queued", wantUsage: true},
		{name: "queue active", inQueue: true, status: "active", wantUsage: true},
		{name: "queue done", inQueue: true, status: "done", wantUsage: false},
		{name: "archive done", inQueue: false, status: "done", wantUsage: true},
		{name: "archive queued", inQueue: false, status: "queued", wantUsage: false},
		{name: "archive active", inQueue: false, status: "active", wantUsage: false},
		{name: "archive noncanonical done", inQueue: false, status: "Done", wantUsage: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			supplier := parseART02Item((art02Task{
				id: "200.081-T", status: tc.status, budget: []string{"`internal/alpha/thing_test.go`"},
			}).render())
			supplier.InQueue = tc.inQueue
			union := art02BudgetUnion(target, []art02Item{target, supplier})
			if got := union["internal/alpha/thing_test.go"]; got != tc.wantUsage {
				t.Fatalf("companion supplied = %v, want %v for residency/status %v/%q", got, tc.wantUsage, tc.inQueue, tc.status)
			}
		})
	}
}

func TestValidateART02BudgetCompletenessRefusesSymlinkTest(t *testing.T) {
	root := newArt02Workspace(t)
	writeART02Profile(t, root, "go")
	writeArt02File(t, root, "internal/alpha/thing.go", "package alpha\n")
	outside := t.TempDir()
	target := filepath.Join(outside, "thing_test.go")
	if err := os.WriteFile(target, []byte("package alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeArt02File(t, root, "internal/alpha/keep", "")
	if err := os.Symlink(target, filepath.Join(root, "internal", "alpha", "thing_test.go")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	rel := writeArt02Task(t, root, art02Task{id: "200.090-T", budget: []string{"`internal/alpha/thing.go`"}})
	if hasArt02Finding(DetectART02(detectors.NewDetectorContext(root)), "missing colocated test", rel) {
		t.Fatalf("symlinked test must be ignored as a regular contained-file candidate")
	}
}

func TestART02NormalizesAndRejectsUnsafeBudgetPaths(t *testing.T) {
	profile, err := art02ParseLanguageProfile([]byte("schema_version: \"1.2.0\"\nlanguages:\n  primary: go\n"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := art02ClassifyBudgetPaths(profile, nil, []string{`internal\a\thing.go`})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Passengers) != 1 || got.Passengers[0] != "internal/a/thing.go" {
		t.Fatalf("normalized paths = %+v", got)
	}
	for _, p := range []string{"../escape.go", "/absolute.go", `C:\escape.go`, `\\server\share\escape.go`} {
		if _, err := art02ClassifyBudgetPaths(profile, nil, []string{p}); err == nil {
			t.Fatalf("unsafe path %q was accepted", p)
		}
	}
}
