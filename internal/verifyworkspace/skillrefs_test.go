package verifyworkspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repoRootRel = "../.."

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// skillRefWorkspace builds a workspace directory named after the test so each
// test carries a distinct RED marker, with one installed placeholder skill.
func skillRefWorkspace(t *testing.T) string {
	t.Helper()
	ws := filepath.Join(t.TempDir(), strings.ReplaceAll(t.Name(), "/", "_"))
	mustWrite(t, filepath.Join(ws, ".github", "skills", "placeholder", "SKILL.md"), "---\nname: placeholder\n---\n")
	return ws
}

func writeAgent(t *testing.T, ws, body string) {
	t.Helper()
	mustWrite(t, filepath.Join(ws, ".github", "agents", "x.agent.md"), body)
}

func templateSkillNames(t *testing.T) []string {
	t.Helper()
	root, _ := filepath.Abs(repoRootRel)
	entries, err := os.ReadDir(filepath.Join(root, "templates", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestSkillRefsTemplateSkillsResolveKnown(t *testing.T) {
	ws := skillRefWorkspace(t)
	names := templateSkillNames(t)
	if len(names) < 15 {
		t.Fatalf("expected at least 15 template skills, got %d", len(names))
	}
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "Invoke the `%s` skill now.\n", n)
	}
	writeAgent(t, ws, b.String())
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("unexpected failures: %v", rep.Failures)
	}
	if len(rep.Refs) != len(names) {
		t.Fatalf("refs=%d want %d", len(rep.Refs), len(names))
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefKnownTemplate || r.TemplatePath == "" {
			t.Errorf("%s: status %s template %q", r.Skill, r.Status, r.TemplatePath)
		}
	}
}

func TestSkillRefsAllCoreTemplateSkillsResolveInstalled(t *testing.T) {
	ws := skillRefWorkspace(t)
	root, _ := filepath.Abs(repoRootRel)
	names, err := CoreTemplateSkillNames(root, ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 32 {
		t.Fatalf("expected 32 core template skills, got %d: %v", len(names), names)
	}
	var b strings.Builder
	for _, n := range names {
		mustWrite(t, filepath.Join(ws, ".github", "skills", n, "SKILL.md"), "---\nname: "+n+"\n---\n")
		fmt.Fprintf(&b, "Invoke the `%s` skill now.\n", n)
	}
	writeAgent(t, ws, b.String())
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("unexpected failures: %v", rep.Failures)
	}
	if len(rep.Refs) != len(names) {
		t.Fatalf("refs=%d want %d", len(rep.Refs), len(names))
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefInstalled {
			t.Errorf("%s: status %s, want INSTALLED", r.Skill, r.Status)
		}
	}
}

func TestSkillRefsGlobalSkillsResolveInstalled(t *testing.T) {
	ws := skillRefWorkspace(t)
	globals := []string{"install-harness", "tune-harness", "verify-harness", "workspace-discovery"}
	var b strings.Builder
	for _, n := range globals {
		mustWrite(t, filepath.Join(ws, ".github", "skills", n, "SKILL.md"), "---\nname: "+n+"\n---\n")
		fmt.Fprintf(&b, "See .github/skills/%s/SKILL.md for details.\n", n)
	}
	writeAgent(t, ws, b.String())
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("unexpected failures: %v", rep.Failures)
	}
	if len(rep.Refs) != len(globals) {
		t.Fatalf("refs=%d want %d", len(rep.Refs), len(globals))
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefInstalled {
			t.Errorf("%s: status %s, want INSTALLED", r.Skill, r.Status)
		}
	}
}

func TestSkillRefsGlobalEngineSkillsResolveFromHomeWhenNotInstalledInConsumerWorkspace(t *testing.T) {
	ws := skillRefWorkspace(t)
	globals := []string{"install-harness", "tune-harness", "verify-harness", "workspace-discovery"}
	var b strings.Builder
	for _, n := range globals {
		fmt.Fprintf(&b, "See .github/skills/%s/SKILL.md for details.\n", n)
	}
	writeAgent(t, ws, b.String())
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("unexpected failures for engine skills resolved via gsdHome: %v", rep.Failures)
	}
	if len(rep.Refs) != len(globals) {
		t.Fatalf("refs=%d want %d", len(rep.Refs), len(globals))
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefKnownTemplate || r.TemplatePath == "" {
			t.Errorf("%s: status %s template %q, want KNOWN_TEMPLATE", r.Skill, r.Status, r.TemplatePath)
		}
	}
}

func TestSkillRefsDanglingReportsFileAndLine(t *testing.T) {
	ws := skillRefWorkspace(t)
	writeAgent(t, ws, "# Agent\n\nIntro line.\nThen invoke the `no-such-skill` skill.\n")
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 1 {
		t.Fatalf("failures=%v want exactly one", rep.Failures)
	}
	if !strings.Contains(rep.Failures[0], "x.agent.md:4") || !strings.Contains(rep.Failures[0], "no-such-skill") {
		t.Fatalf("failure must name file and line: %q", rep.Failures[0])
	}
	if len(rep.Refs) != 1 || rep.Refs[0].Status != SkillRefDangling || rep.Refs[0].Line != 4 {
		t.Fatalf("refs=%+v", rep.Refs)
	}
}

func TestSkillRefsEmptySkillsDirFailsClosed(t *testing.T) {
	ws := filepath.Join(t.TempDir(), strings.ReplaceAll(t.Name(), "/", "_"))
	mustWrite(t, filepath.Join(ws, ".github", "skills", ".keep"), "")
	writeAgent(t, ws, "Invoke the `review` skill.\n")
	root, _ := filepath.Abs(repoRootRel)
	if rep := CheckAgentSkillReferences(ws, root); len(rep.Failures) == 0 {
		t.Fatal("empty skills dir must fail closed")
	}
}

func TestSkillRefsMissingSkillsDirFailsClosed(t *testing.T) {
	ws := filepath.Join(t.TempDir(), strings.ReplaceAll(t.Name(), "/", "_"))
	writeAgent(t, ws, "Invoke the `review` skill.\n")
	root, _ := filepath.Abs(repoRootRel)
	if rep := CheckAgentSkillReferences(ws, root); len(rep.Failures) == 0 {
		t.Fatal("missing skills dir must fail closed")
	}
}

func TestSkillRefsLiveWorkspaceHasNoDangling(t *testing.T) {
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(root, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("live workspace dangling/enumeration failures: %v", rep.Failures)
	}
	if len(rep.Refs) == 0 {
		t.Fatal("live workspace produced zero references (vacuous)")
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefInstalled {
			t.Errorf("%s:%d %s resolves %s, want INSTALLED (no KNOWN_TEMPLATE exemptions)", r.File, r.Line, r.Skill, r.Status)
		}
	}
}

func TestSkillRefsSymlinkAgentRejected(t *testing.T) {
	ws := skillRefWorkspace(t)
	writeAgent(t, ws, "Invoke the `placeholder` skill.\n")
	target := filepath.Join(t.TempDir(), "outside.md")
	mustWrite(t, target, "Invoke the `placeholder` skill.\n")
	if err := os.Symlink(target, filepath.Join(ws, ".github", "agents", "link.agent.md")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) == 0 || !strings.Contains(strings.Join(rep.Failures, "\n"), "non-regular") {
		t.Fatalf("symlinked agent must be rejected, failures=%v", rep.Failures)
	}
}

func TestSkillRefsWrappedInvocationDangling(t *testing.T) {
	ws := skillRefWorkspace(t)
	writeAgent(t, ws, "# Agent\n\nPlease invoke the\n`no-such-skill`\nskill when done.\n\nAlso invoke the `placeholder`\nskill.\n")
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) != 1 || !strings.Contains(rep.Failures[0], "x.agent.md:3") {
		t.Fatalf("wrapped dangling reference must fail once at its start line: %v", rep.Failures)
	}
}

func TestSkillRefsSymlinkedSubtreeRejected(t *testing.T) {
	ws := skillRefWorkspace(t)
	writeAgent(t, ws, "Invoke the `placeholder` skill.\n")
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "y.agent.md"), "Invoke the `no-such-skill` skill.\n")
	if err := os.Symlink(outside, filepath.Join(ws, ".github", "agents", "subagents")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	root, _ := filepath.Abs(repoRootRel)
	rep := CheckAgentSkillReferences(ws, root)
	if len(rep.Failures) == 0 {
		t.Fatal("symlinked subtree must fail closed")
	}
}

func TestSkillRefsMissingAgentsDirFailsClosed(t *testing.T) {
	ws := skillRefWorkspace(t)
	root, _ := filepath.Abs(repoRootRel)
	if rep := CheckAgentSkillReferences(ws, root); len(rep.Failures) == 0 {
		t.Fatal("missing agents dir must fail closed")
	}
}
