package rc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

func TestRC01RegistrationAndShortCircuit(t *testing.T) {
	reg, err := Register(detectors.NewDetectorRegistry())
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.Get("RC-01")
	if !ok {
		t.Fatal("RC-01 not registered")
	}
	ctx := detectors.NewDetectorContext(t.TempDir())
	ctx.TargetFiles = []string{}
	if got := entry.Fn(ctx); len(got) != 0 {
		t.Fatalf("empty target files were inspected: %#v", got)
	}
}

func TestRC01IgnoresSubmoduleDirectoryTargets(t *testing.T) {
	ws := t.TempDir()
	rel := "references/foreign"
	if err := os.MkdirAll(filepath.Join(ws, filepath.FromSlash(rel)), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	if findings := EntryRC01().Fn(ctx); len(findings) != 0 {
		t.Fatalf("foreign directory target produced findings: %#v", findings)
	}
}

func TestRC01MD041Docs(t *testing.T) {
	ws := t.TempDir()
	rel := "docs/reviews/bad.md"
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("---\ntitle: Bad\n---\n\n## No H1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	findings := EntryRC01().Fn(ctx)
	if len(findings) != 1 {
		t.Fatalf("findings=%#v", findings)
	}
}

func TestRC01UnknownGraduatedRuleFailsClosed(t *testing.T) {
	ws := t.TempDir()
	indexPath := filepath.Join(ws, ".gsd", "continuous-learning", "pr-escapes.json")
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, []byte(`{"schema_version":"1.0.0","observations":[],"graduated_detectors":["UNKNOWN_RULE"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{"docs/reviews/x.md"}
	findings := EntryRC01().Fn(ctx)
	if len(findings) == 0 || findings[0].RawDetail != "unknown graduated detector" {
		t.Fatalf("unknown rule not rejected: %#v", findings)
	}
}

func writeEscapeIndex(t *testing.T, ws string, rules ...string) {
	t.Helper()
	path := filepath.Join(ws, ".gsd", "continuous-learning", "pr-escapes.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"schema_version":"1.0.0","observations":[],"graduated_detectors":[`
	for i, rule := range rules {
		if i > 0 {
			data += ","
		}
		data += `"` + rule + `"`
	}
	data += "]}"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeRC01Target(t *testing.T, ws, rel, body string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRC01CompoundRefsCountPositiveAndNegative(t *testing.T) {
	ws := t.TempDir()
	rel := "docs/reviews/compound.md"
	valid := "---\ncompound_refs:\n  - docs/compound/one.md\n  - docs/compound/two.md\n---\n\n# Review\n\nVerified exactly `2` unique institutional learnings mapped to `compound_refs`.\n"
	writeRC01Target(t, ws, rel, valid)
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	if findings := EntryRC01().Fn(ctx); len(findings) != 0 {
		t.Fatalf("valid compound refs rejected: %#v", findings)
	}
	invalid := strings.Replace(valid, "exactly `2`", "exactly `3`", 1)
	writeRC01Target(t, ws, rel, invalid)
	findings := EntryRC01().Fn(ctx)
	if len(findings) != 1 || findings[0].RawDetail != RuleCompoundRefs {
		t.Fatalf("mismatched compound claim accepted: %#v", findings)
	}
}

func TestRC01GraduatedRoleBoundaryPositiveAndNegative(t *testing.T) {
	ws := t.TempDir()
	writeEscapeIndex(t, ws, RuleRoleBoundary)
	rel := ".github/agents/_stage.agent.md"
	valid := "# Stage\n\n## Role Boundary (NON-NEGOTIABLE)\n\n| Category | Allowed | Forbidden |\n|---|---|---|\n| Source code | Read | Write |\n| Build | — | Run tests |\n| PR | — | Merge |\n"
	writeRC01Target(t, ws, rel, valid)
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	if findings := EntryRC01().Fn(ctx); len(findings) != 0 {
		t.Fatalf("valid role boundary rejected: %#v", findings)
	}
	invalid := strings.Replace(valid, "| Build | — | Run tests |", "| Build | Run tests | Run tests |", 1)
	writeRC01Target(t, ws, rel, invalid)
	findings := EntryRC01().Fn(ctx)
	if len(findings) != 1 || findings[0].RawDetail != RuleRoleBoundary {
		t.Fatalf("role-boundary drift accepted: %#v", findings)
	}
}

func TestRC01GraduatedP014AuthorityPositiveAndNegative(t *testing.T) {
	ws := t.TempDir()
	writeEscapeIndex(t, ws, RuleP014Authority)
	rel := "docs/reviews/reviewer-contract.md"
	valid := "---\ntitle: Review\n---\n\n# Review\n\nThe caller binds `ReviewerPayload` evidence. `AssignedRequiredPaths` remains in `ReviewAuthorityContext`.\n"
	writeRC01Target(t, ws, rel, valid)
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	if findings := EntryRC01().Fn(ctx); len(findings) != 0 {
		t.Fatalf("caller-owned authority rejected: %#v", findings)
	}
	invalid := strings.Replace(valid, "evidence. `AssignedRequiredPaths` remains in `ReviewAuthorityContext`.", "and supplies `AssignedRequiredPaths`.", 1)
	writeRC01Target(t, ws, rel, invalid)
	findings := EntryRC01().Fn(ctx)
	if len(findings) != 1 || findings[0].RawDetail != RuleP014Authority {
		t.Fatalf("authority leak accepted: %#v", findings)
	}
}
