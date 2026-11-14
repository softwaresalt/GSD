package art

import (
	"fmt"
	"os"
	"path/filepath"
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
