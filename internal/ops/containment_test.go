package ops

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveContainedPath_AcceptsInsidePaths(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, cand := range []string{"a.txt", "sub/b.txt", "./sub/../c.txt", "new/deep/file.txt"} {
		got, err := ResolveContainedPath(root, cand)
		if err != nil {
			t.Fatalf("%q: unexpected error %v", cand, err)
		}
		if !filepath.IsAbs(got) {
			t.Fatalf("%q: result %q not absolute", cand, got)
		}
		if !isWithin(t, root, got) {
			t.Fatalf("%q: result %q escapes root", cand, got)
		}
	}
}

func TestResolveContainedPath_RejectsParentTraversal(t *testing.T) {
	root := t.TempDir()
	for _, cand := range []string{"..", "../x", "sub/../../x", "a/../../../etc/passwd"} {
		if _, err := ResolveContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%q: err = %v, want ErrPathEscape", cand, err)
		}
	}
}

func TestResolveContainedPath_RejectsAbsoluteOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := ResolveContainedPath(root, filepath.Join(outside, "x")); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("err = %v, want ErrPathEscape", err)
	}
	// Absolute inside root is fine.
	if _, err := ResolveContainedPath(root, filepath.Join(root, "ok.txt")); err != nil {
		t.Fatalf("absolute inside root rejected: %v", err)
	}
}

func TestResolveContainedPath_RejectsSiblingPrefixRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "ws")
	sibling := filepath.Join(base, "ws-evil")
	for _, d := range []string{root, sibling} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ResolveContainedPath(root, filepath.Join(sibling, "x")); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("string-prefix sibling accepted: %v", err)
	}
}

func TestResolveContainedPath_RejectsSymlinkEscapeAfterResolution(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		if !makeJunction(t, link, outside) {
			t.Skipf("cannot create symlink or junction: %v", err)
		}
	}
	// The lexical path looks contained; only resolution reveals the escape.
	for _, cand := range []string{"link/secret.txt", "link/new/dir/file.txt"} {
		if _, err := ResolveContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%q: err = %v, want ErrPathEscape", cand, err)
		}
	}
}

func TestResolveContainedPath_AcceptsSymlinkStayingInside(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alias")
	if err := os.Symlink(real, link); err != nil {
		if !makeJunction(t, link, real) {
			t.Skipf("cannot create symlink or junction: %v", err)
		}
	}
	if _, err := ResolveContainedPath(root, "alias/f.txt"); err != nil {
		t.Fatalf("in-root link rejected: %v", err)
	}
}

func TestResolveContainedPath_LinkThenDotDotResolvesLikeTheOS(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	sub := filepath.Join(outside, "subdir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(sub, link); err != nil {
		if !makeJunction(t, link, sub) {
			t.Skipf("cannot create symlink or junction: %v", err)
		}
	}
	// OS opens outside/record.json, not root/record.json.
	if _, err := ResolveContainedPath(root, "link/../record.json"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("ResolveContainedPath err = %v, want ErrPathEscape", err)
	}
	if err := CheckContainedPath(root, "link/../record.json"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("CheckContainedPath err = %v, want ErrPathEscape", err)
	}
}

func TestResolveContainedPath_RejectsEmptyAndNulInputs(t *testing.T) {
	root := t.TempDir()
	if _, err := ResolveContainedPath("", "x"); err == nil {
		t.Fatal("empty root accepted")
	}
	if _, err := ResolveContainedPath(root, "a\x00b"); err == nil {
		t.Fatal("NUL byte accepted")
	}
	if _, err := ResolveContainedPath(filepath.Join(root, "missing-root"), "x"); err == nil {
		t.Fatal("nonexistent root accepted")
	}
}

func TestResolveContainedPath_WindowsCrossVolumeAndUNC(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	root := t.TempDir()
	for _, cand := range []string{`\\server\share\x`, `\\?\C:\Windows\x`, `Z:\other\x`, `Z:x`} {
		if _, err := ResolveContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%q: err = %v, want ErrPathEscape", cand, err)
		}
	}
}

func TestCheckContainedPath_ReportsWithoutReturningPath(t *testing.T) {
	root := t.TempDir()
	if err := CheckContainedPath(root, "ok.txt"); err != nil {
		t.Fatal(err)
	}
	if err := CheckContainedPath(root, "../no"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("err = %v", err)
	}
}

func isWithin(t *testing.T, root, p string) bool {
	t.Helper()
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(r, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func makeJunction(t *testing.T, link, target string) bool {
	t.Helper()
	if runtime.GOOS != "windows" {
		return false
	}
	return exec.Command("cmd", "/c", "mklink", "/J", link, target).Run() == nil
}

func TestResolveContainedPath_RejectsStreamsAndReservedDeviceNamesOnAllPlatforms(t *testing.T) {
	root := t.TempDir()
	for _, cand := range []string{
		"a.txt:$DATA", "sub/file.txt:secret", "a:b", "dir:x/file.txt",
		"CON", "con", "PRN", "AUX", "NUL", "nul.txt", " Aux .md", "com1.tar.gz", "COM0", "COM9", "LPT9", "lpt1.log",
		"CONIN$", "conout$.txt", "COM\u00b9", "com\u00b2.txt", "LPT\u00b3", "lpt\u00b3.tar.gz",
		"sub/aux/file.txt", "sub/NUL", "x/Con.txt/y",
		"trailing.", "trailing ", "sub/name./file", "sub/name /file", "...", "a..",
	} {
		if _, err := ResolveContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Errorf("ResolveContainedPath(%q) = %v, want ErrPathEscape", cand, err)
		}
		if err := CheckContainedPath(root, filepath.Join(root, filepath.FromSlash(cand))); !errors.Is(err, ErrPathEscape) {
			t.Errorf("absolute form of %q = %v, want ErrPathEscape", cand, err)
		}
	}
}

func TestResolveContainedPath_AcceptsRepoStyleNames(t *testing.T) {
	root := t.TempDir()
	for _, cand := range []string{
		".backlogit/queue/217.004-T.md", ".github/agents/_ship.agent.md", "docs/plans/2026-10-29-plan.md",
		"docs/reviews/.demo-review.md.review.lock", "docs/reviews/.demo-review.md.review-pending.json",
		"$recycle", "price$.txt", "console.txt", "com10", "com", "lpt", "nullable.md", "auxiliary.md", "a..b", "..foo", "./sub/../ok.txt",
	} {
		if _, err := ResolveContainedPath(root, cand); err != nil {
			t.Errorf("ResolveContainedPath(%q) = %v, want accepted", cand, err)
		}
	}
}

func TestResolveContainedPath_RootPrefixOfAbsoluteCandidateIsNotJudged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("reserved device names cannot be created as directories on Windows")
	}
	root := filepath.Join(t.TempDir(), "CON")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveContainedPath(root, filepath.Join(root, "ok.txt")); err != nil {
		t.Fatalf("absolute candidate under a trusted root rejected: %v", err)
	}
	if _, err := ResolveContainedPath(root, filepath.Join(root, "NUL")); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("reserved leaf under root: err = %v, want ErrPathEscape", err)
	}
}

func TestContainedPath_RejectsDriveLessRooted(t *testing.T) {
	root := t.TempDir()
	for _, cand := range []string{`\Windows\win.ini`, "/Windows/win.ini"} {
		if filepath.IsAbs(cand) {
			continue
		}
		if err := CheckContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("CheckContainedPath(%q) = %v, want ErrPathEscape", cand, err)
		}
		if _, err := ResolveContainedPath(root, cand); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("ResolveContainedPath(%q) = %v, want ErrPathEscape", cand, err)
		}
	}
}

func linkDirOrSkip(t *testing.T, link, target string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil && !makeJunction(t, link, target) {
		t.Skipf("cannot create symlink or junction: %v", err)
	}
}

// An absolute candidate that reaches the workspace through a link alias is not
// textually under the root, but the alias resolves to it: only the components
// below the root are subject to the name rules.
func TestUntrustedSuffix_ResolvesAncestorAliasToRealRoot(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "real", "ws")
	if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirOrSkip(t, filepath.Join(base, "alias"), filepath.Join(base, "real"))
	absRoot := ws
	realRoot, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(base, "alias", "ws", "docs", "file.md")
	rest := candidate[len(filepath.VolumeName(candidate)):]
	want := filepath.Join("docs", "file.md")
	if got := untrustedSuffix(absRoot, realRoot, candidate, rest); got != want {
		t.Fatalf("untrustedSuffix = %q, want %q", got, want)
	}
	got, err := ResolveContainedPath(ws, candidate)
	if err != nil {
		t.Fatalf("alias path into the workspace rejected: %v", err)
	}
	if wantPath := filepath.Join(realRoot, "docs", "file.md"); !strings.EqualFold(got, wantPath) {
		t.Fatalf("resolved = %q, want %q", got, wantPath)
	}
	if _, err := ResolveContainedPath(ws, filepath.Join(base, "alias", "ws", "aux.md")); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("reserved leaf below the workspace via alias: err = %v, want ErrPathEscape", err)
	}
}

func TestResolveContainedPath_AncestorWithReservedStemOutsideRootIsNotJudged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("reserved device names cannot be created as path components on Windows")
	}
	base := t.TempDir()
	ws := filepath.Join(base, "aux", "ws")
	for _, d := range []string{filepath.Join(ws, "docs"), filepath.Join(base, "x"), filepath.Join(base, "aux", "other")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(base, "aux"), filepath.Join(base, "link")); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	if err := os.Symlink(filepath.Join(base, "aux"), filepath.Join(base, "nul")); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	accepted := []string{
		filepath.Join(base, "link", "ws", "docs", "file.md"),
		filepath.Join(base, "nul", "ws", "docs", "file.md"),
		filepath.Join(base, "x", "..", "aux", "ws", "docs", "file.md"),
	}
	for _, cand := range accepted {
		if _, err := ResolveContainedPath(ws, cand); err != nil {
			t.Errorf("ResolveContainedPath(%q) = %v, want accepted", cand, err)
		}
	}
	rejected := []string{
		filepath.Join(base, "nul", "ws", "aux.md"),
		filepath.Join(base, "link", "ws", "docs", "NUL"),
		filepath.Join(base, "aux", "other", "file.md"),
		filepath.Join(base, "nul", "other", "file.md"),
	}
	for _, cand := range rejected {
		if _, err := ResolveContainedPath(ws, cand); !errors.Is(err, ErrPathEscape) {
			t.Errorf("ResolveContainedPath(%q) = %v, want ErrPathEscape", cand, err)
		}
	}
}
