package review

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

var fourReviewVerdictConsumers = []string{
	".github/skills/harvest/SKILL.md",
	".github/skills/plan-review/SKILL.md",
	"templates/skills/harvest/SKILL.md.tmpl",
	"templates/skills/plan-review/SKILL.md.tmpl",
}

func repoRootForTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test working directory")
		}
		dir = parent
	}
}

// TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces is the
// regression that makes a forgotten consumer fail a test instead of being
// silently exempted.
func TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces(t *testing.T) {
	got, err := DiscoverReviewVerdictConsumers(repoRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, fourReviewVerdictConsumers) {
		t.Fatalf("consumers = %v, want exactly %v", got, fourReviewVerdictConsumers)
	}
}

func TestDiscoverReviewVerdictConsumers_Rule(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	put := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")

	put(".github/skills/a/SKILL.md", "gate: `decision: PASS`\n")
	put("templates/skills/a/SKILL.md.tmpl", "Append a `## Plan Review` section\n")
	put(".github/agents/x.agent.md", "reads review_manifest\n")
	put(".github/instructions/y.instructions.md", "no marker here\n")
	put(".gsd/staging/.github/skills/a/SKILL.md", "decision: PASS generated copy\n")
	put(".gsd/staging/templates/skills/a/SKILL.md.tmpl", "## Plan Review\n")
	put("docs/plans/p.md", "decision: PASS\n")
	put("internal/ops/z.go", "// review_manifest\n")
	put(".github/skills/untracked/SKILL.md", "decision: PASS\n")
	git("add", "-f", ".github/skills/a", "templates/skills/a", ".github/agents", ".github/instructions",
		".gsd/staging", "docs", "internal")

	got, err := DiscoverReviewVerdictConsumers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".github/agents/x.agent.md", ".github/skills/a/SKILL.md", "templates/skills/a/SKILL.md.tmpl"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("consumers = %v, want %v", got, want)
	}
}

func TestDiscoverReviewVerdictConsumers_ExcludesStagingByNamedRule(t *testing.T) {
	found := false
	for _, p := range ReviewConsumerExcludedPrefixes {
		if p == ".gsd/staging/" {
			found = true
		}
	}
	if !found {
		t.Errorf(".gsd/staging/ must be in the named exclusion list, have %v", ReviewConsumerExcludedPrefixes)
	}
}

func TestDiscoverReviewVerdictConsumers_NotAGitRepoFails(t *testing.T) {
	if _, err := DiscoverReviewVerdictConsumers(t.TempDir()); err == nil {
		t.Error("expected an error outside a git work tree")
	}
}

func TestDiscoverReviewVerdictConsumers_RejectsEscapingSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("decision: PASS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel := ".github/skills/a/SKILL.md"
	link := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", ".github"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := DiscoverReviewVerdictConsumers(root); !errors.Is(err, safefs.ErrPathEscape) {
		t.Errorf("err = %v, want ErrPathEscape", err)
	}
}

func TestDiscoverReviewVerdictConsumers_PropagatesReadFailures(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	rel := ".github/skills/a/SKILL.md"
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("decision: PASS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".github")

	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if got, err := DiscoverReviewVerdictConsumers(root); err != nil || len(got) != 0 {
		t.Errorf("deleted tracked file: got %v, %v; want skipped without error", got, err)
	}

	big := make([]byte, maxConsumerFileBytes+1)
	if err := os.WriteFile(p, big, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverReviewVerdictConsumers(root); err == nil {
		t.Error("oversized tracked file was silently omitted")
	}

	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverReviewVerdictConsumers(root); err == nil {
		t.Error("non-regular tracked path was silently omitted")
	}
}

func TestDiscoverReviewVerdictConsumers_AggregatesAllOffendingFiles(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	put := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	big := make([]byte, maxConsumerFileBytes+1)
	oversized := []string{".github/skills/a/SKILL.md", ".github/agents/b.agent.md", "templates/skills/c/SKILL.md.tmpl"}
	for _, rel := range oversized {
		put(rel, big)
	}
	put(".github/instructions/ok.instructions.md", []byte("decision: PASS\n"))
	run("add", ".github", "templates")

	got, err := DiscoverReviewVerdictConsumers(root)
	if err == nil {
		t.Fatalf("expected an error for oversized files, got consumers %v", got)
	}
	if got != nil {
		t.Errorf("consumers = %v, want nil alongside an error", got)
	}
	for _, rel := range oversized {
		if !strings.Contains(err.Error(), rel) {
			t.Errorf("error does not report %s: %v", rel, err)
		}
	}
}

func TestDiscoverReviewVerdictConsumers_AggregatesEscapeAndReadFailures(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("decision: PASS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".github", "skills", "a", "SKILL.md")
	big := filepath.Join(root, ".github", "agents", "b.agent.md")
	for _, d := range []string{filepath.Dir(link), filepath.Dir(big)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	if err := os.WriteFile(big, make([]byte, maxConsumerFileBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", ".github"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	_, err := DiscoverReviewVerdictConsumers(root)
	if !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("err = %v, want ErrPathEscape in the aggregate", err)
	}
	for _, rel := range []string{".github/skills/a/SKILL.md", ".github/agents/b.agent.md"} {
		if !strings.Contains(err.Error(), rel) {
			t.Errorf("error does not report %s: %v", rel, err)
		}
	}
}
