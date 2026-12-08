package verifyworkspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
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

func TestSkillRefsGSDInterviewMeReplacesGrillMe(t *testing.T) {
	root, _ := filepath.Abs(repoRootRel)
	names, err := CoreTemplateSkillNames(root, root)
	if err != nil {
		t.Fatalf("enumerate core template skills: %v", err)
	}
	var hasInterviewMe, hasGrillMe bool
	for _, n := range names {
		if n == "gsd-interview-me" {
			hasInterviewMe = true
		}
		if n == "grill-me" {
			hasGrillMe = true
		}
	}
	if !hasInterviewMe {
		t.Errorf("expected gsd-interview-me in CoreTemplateSkillNames, got %v", names)
	}
	if hasGrillMe {
		t.Errorf("unexpected legacy grill-me in CoreTemplateSkillNames: %v", names)
	}
	if _, err := os.Stat(filepath.Join(root, ".github", "skills", "gsd-interview-me", "SKILL.md")); err != nil {
		t.Errorf("installed .github/skills/gsd-interview-me/SKILL.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".github", "skills", "grill-me", "SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("legacy .github/skills/grill-me/SKILL.md must not exist, stat err=%v", err)
	}
	rep := CheckAgentSkillReferences(root, root)
	if len(rep.Failures) != 0 {
		t.Fatalf("skill reference failures: %v", rep.Failures)
	}
	var stageInterviewRefs int
	for _, r := range rep.Refs {
		if r.Skill == "grill-me" {
			t.Errorf("unexpected legacy grill-me reference at %s:%d", r.File, r.Line)
		}
		if r.File == ".github/agents/_stage.agent.md" && r.Skill == "gsd-interview-me" && r.Status == SkillRefInstalled {
			stageInterviewRefs++
		}
	}
	if stageInterviewRefs == 0 {
		t.Errorf("expected .github/agents/_stage.agent.md to reference installed gsd-interview-me skill")
	}
	for _, rel := range []string{
		"templates/skills/gsd-interview-me/SKILL.md.tmpl",
		".github/skills/gsd-interview-me/SKILL.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, "mode: remediation") ||
			!strings.Contains(text, "handoff: inline") ||
			!strings.Contains(text, "strictly read-only") {
			t.Errorf("%s: declared remediation interview skill contract is incomplete", rel)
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

func TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes(t *testing.T) {
	const marker = "239.003-T:TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes"

	t.Run("valid-contained-regular-file", func(t *testing.T) {
		root := t.TempDir()
		mustWrite(t, filepath.Join(root, "templates", "skills", "contained", "SKILL.md.tmpl"), "---\nname: contained\n---\n")
		ok, err := hasContainedRegularSkillFile(root, "templates/skills/contained/SKILL.md.tmpl")
		if err != nil || !ok {
			t.Fatalf("%s: valid contained regular file: ok=%v err=%v", marker, ok, err)
		}
	})

	linkDirectory := func(t *testing.T, target, link string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err == nil {
			return
		}
		if runtime.GOOS == "windows" {
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err == nil {
				return
			} else {
				t.Fatalf("create directory link %s -> %s: %v\n%s", link, target, err, out)
			}
		}
		t.Fatalf("create directory link %s -> %s", link, target)
	}

	assertEscapeRejected := func(t *testing.T, root, rel string) {
		t.Helper()
		ok, err := hasContainedRegularSkillFile(root, rel)
		if err == nil || ok {
			t.Fatalf("%s: escape accepted: ok=%v err=%v root=%s rel=%s", marker, ok, err, root, rel)
		}
	}

	t.Run("workspace-template-directory-link", func(t *testing.T) {
		ws := t.TempDir()
		outside := t.TempDir()
		mustWrite(t, filepath.Join(outside, "SKILL.md.tmpl"), "---\n")
		linkDirectory(t, outside, filepath.Join(ws, "templates", "skills", "escape"))
		assertEscapeRejected(t, ws, "templates/skills/escape/SKILL.md.tmpl")
		writeAgent(t, ws, "Invoke the `escape` skill.\n")
		mustWrite(t, filepath.Join(ws, ".github", "skills", "placeholder", "SKILL.md"), "---\n")
		home, err := bundle.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = home.Close() })
		if got, err := findTemplateSkillChecked("escape", home, ws); err == nil || got != "" {
			t.Fatalf("%s: workspace escape accepted: path=%q err=%v", marker, got, err)
		}
	})

	t.Run("directory-home-template-directory-link", func(t *testing.T) {
		homePath := t.TempDir()
		ws := skillRefWorkspace(t)
		outside := t.TempDir()
		mustWrite(t, filepath.Join(outside, "SKILL.md.tmpl"), "---\n")
		linkDirectory(t, outside, filepath.Join(homePath, "templates", "skills", "escape"))
		home, err := bundle.Open(homePath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = home.Close() })
		if got, err := findTemplateSkillChecked("escape", home, ws); err == nil || got != "" {
			t.Fatalf("%s: directory-home escape accepted: path=%q err=%v", marker, got, err)
		}
	})

	t.Run("installed-skill-directory-link", func(t *testing.T) {
		ws := skillRefWorkspace(t)
		outside := t.TempDir()
		mustWrite(t, filepath.Join(outside, "SKILL.md"), "---\n")
		linkDirectory(t, outside, filepath.Join(ws, ".github", "skills", "escape"))
		writeAgent(t, ws, "Invoke the `escape` skill.\n")
		rep := CheckAgentSkillReferences(ws, "")
		if len(rep.Failures) == 0 {
			t.Fatalf("%s: installed linked skill accepted: %+v", marker, rep)
		}
	})

	t.Run("agent-directory-link", func(t *testing.T) {
		ws := skillRefWorkspace(t)
		outside := t.TempDir()
		mustWrite(t, filepath.Join(outside, "escape.agent.md"), "Invoke the `placeholder` skill.\n")
		linkDirectory(t, outside, filepath.Join(ws, ".github", "agents", "linked"))
		rep := CheckAgentSkillReferences(ws, "")
		if len(rep.Failures) == 0 {
			t.Fatalf("%s: linked agent subtree accepted: %+v", marker, rep)
		}
	})

	t.Run("regular-dot-keep-is-skipped", func(t *testing.T) {
		ws := t.TempDir()
		mustWrite(t, filepath.Join(ws, ".github", "skills", ".keep"), "")
		writeAgent(t, ws, "Invoke the `review` skill.\n")
		if rep := CheckAgentSkillReferences(ws, ""); len(rep.Failures) == 0 {
			t.Fatal("empty skills directory must still fail closed")
		}
	})

	if runtime.GOOS != "windows" {
		t.Run("unix-leaf-fifo-rejected-without-blocking", func(t *testing.T) {
			root := t.TempDir()
			leaf := filepath.Join(root, "templates", "skills", "fifo", "SKILL.md.tmpl")
			if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("mkfifo", leaf).CombinedOutput(); err != nil {
				t.Fatalf("mkfifo: %v\n%s", err, out)
			}
			assertEscapeRejected(t, root, "templates/skills/fifo/SKILL.md.tmpl")
		})
	}
}
