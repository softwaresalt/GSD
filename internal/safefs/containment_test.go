package safefs

import (
	"bytes"
	"errors"
	"io/fs"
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

func TestInspectRegularSingleLinkFileAndReadContainedReviewFile_RejectsHardLinksAndSymlinks(t *testing.T) {
	t.Run("valid_read_and_absent_and_oversized", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs", "reviews"), 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(ws, "docs", "reviews", "ok.md")
		if err := os.WriteFile(target, []byte("hello world"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, st, err := ReadContainedReviewFile(ws, "docs/reviews/ok.md", 64)
		if err != nil {
			t.Fatalf("valid relative read failed: %v", err)
		}
		if string(got) != "hello world" || st == nil || st.Size() != 11 {
			t.Fatalf("got=%q st=%v", got, st)
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/reviews/missing.md", 64); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("absent file err = %v, want fs.ErrNotExist", err)
		}
		_, overSt, err := ReadContainedReviewFile(ws, "docs/reviews/ok.md", 5)
		if !errors.Is(err, ErrReadContainedOversized) || overSt == nil || overSt.Size() != 11 {
			t.Fatalf("oversized err=%v st=%v, want ErrReadContainedOversized with size 11", err, overSt)
		}
	})

	t.Run("a_leaf_hard_link_nlink_gt_1_rejected", func(t *testing.T) {
		ws := t.TempDir()
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		secret := filepath.Join(outside, "secret.md")
		if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join(ws, "docs", "alias.md")
		if err := os.Link(secret, alias); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/alias.md", 1024); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("hard-linked leaf err = %v, want ErrPathEscape", err)
		}
		f, err := os.Open(alias)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if err := InspectRegularSingleLinkFile(f); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("InspectRegularSingleLinkFile(hardlink) = %v, want ErrPathEscape", err)
		}
	})

	t.Run("b_out_of_root_parent_symlink_or_junction_rejected", func(t *testing.T) {
		ws := t.TempDir()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "escape.md"), []byte("outside"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirOrSkip(t, filepath.Join(ws, "docs", "reviews"), outside)
		if _, _, err := ReadContainedReviewFile(ws, "docs/reviews/escape.md", 1024); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("out-of-root parent link err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("c_in_root_parent_symlink_or_junction_rejected", func(t *testing.T) {
		ws := t.TempDir()
		other := filepath.Join(ws, "docs", "other")
		if err := os.MkdirAll(other, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(other, "target.md"), []byte("inside-other"), 0o600); err != nil {
			t.Fatal(err)
		}
		linkDirOrSkip(t, filepath.Join(ws, "docs", "reviews"), other)
		if _, _, err := ReadContainedReviewFile(ws, "docs/reviews/target.md", 1024); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("in-root parent link err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("d_deterministic_ancestor_swap_race_rejected", func(t *testing.T) {
		ws := t.TempDir()
		revDir := filepath.Join(ws, "docs", "reviews")
		otherDir := filepath.Join(ws, "docs", "other")
		for _, d := range []string{revDir, otherDir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(revDir, "r.md"), []byte("orig"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(otherDir, "r.md"), []byte("swapped"), 0o600); err != nil {
			t.Fatal(err)
		}
		origHook := testHookAfterAncestorLstat
		t.Cleanup(func() { testHookAfterAncestorLstat = origHook })
		swapped := false
		testHookAfterAncestorLstat = func(seg string) {
			if seg == "reviews" && !swapped {
				swapped = true
				_ = os.Rename(revDir, filepath.Join(ws, "docs", "reviews_bak"))
				_ = os.Rename(otherDir, revDir)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/reviews/r.md", 1024); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("ancestor swap race err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("e_deterministic_leaf_swap_and_fifo_race_rejected", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		leaf := filepath.Join(ws, "docs", "leaf.md")
		other := filepath.Join(ws, "docs", "other.md")
		if err := os.WriteFile(leaf, []byte("orig"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(other, []byte("swapped"), 0o600); err != nil {
			t.Fatal(err)
		}
		origLstatHook := testHookAfterLeafLstat
		origOpenHook := testHookAfterLeafOpen
		t.Cleanup(func() {
			testHookAfterLeafLstat = origLstatHook
			testHookAfterLeafOpen = origOpenHook
		})

		// Leaf swap-and-restore race between curRoot.Lstat(leaf) and open, plus restore before post-Lstat.
		swapped := false
		testHookAfterLeafLstat = func(name string) {
			if name == "leaf.md" && !swapped {
				swapped = true
				_ = os.Rename(leaf, filepath.Join(ws, "docs", "leaf_bak.md"))
				if err := os.Symlink(other, leaf); err != nil {
					_ = os.Rename(other, leaf)
				}
			}
		}
		testHookAfterLeafOpen = func(name string) {
			if name == "leaf.md" {
				_ = os.Remove(leaf)
				_ = os.Rename(filepath.Join(ws, "docs", "leaf_bak.md"), leaf)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/leaf.md", 1024); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("leaf swap-and-restore race err = %v, want ErrPathEscape", err)
		}

		// Atomic regular-file replacement between Lstat and Open must wrap both ErrPathEscape and ErrLeafReplaced;
		// swapping to a symlink must NOT wrap ErrLeafReplaced.
		leaf2 := filepath.Join(ws, "docs", "leaf-replace.md")
		if err := os.WriteFile(leaf2, []byte("orig-2"), 0o600); err != nil {
			t.Fatal(err)
		}
		testHookAfterLeafOpen = nil
		testHookAfterLeafLstat = func(name string) {
			if name == "leaf-replace.md" {
				tmpSwap := filepath.Join(ws, "docs", ".leaf-replace.md.swap")
				_ = os.WriteFile(tmpSwap, []byte("new-inode"), 0o600)
				_ = os.Rename(tmpSwap, leaf2)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/leaf-replace.md", 1024); !errors.Is(err, ErrPathEscape) || !errors.Is(err, ErrLeafReplaced) {
			t.Fatalf("atomic regular leaf replacement err = %v, want ErrPathEscape + ErrLeafReplaced", err)
		}
		testHookAfterLeafLstat = func(name string) {
			if name == "leaf-replace.md" {
				_ = os.Remove(leaf2)
				_ = os.Symlink(other, leaf2)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/leaf-replace.md", 1024); err != nil && errors.Is(err, ErrLeafReplaced) {
			t.Fatalf("symlink leaf replacement must NOT wrap ErrLeafReplaced: %v", err)
		}

		if runtime.GOOS != "windows" {
			leaf3 := filepath.Join(ws, "docs", "leaf-detached.md")
			if err := os.WriteFile(leaf3, []byte("orig-3"), 0o600); err != nil {
				t.Fatal(err)
			}
			var replaceErr error
			testHookAfterLeafLstat = nil
			testHookAfterLeafOpen = func(name string) {
				if name != "leaf-detached.md" || replaceErr != nil {
					return
				}
				tmpSwap := filepath.Join(ws, "docs", ".leaf-detached.md.swap")
				if err := os.WriteFile(tmpSwap, []byte("new-inode"), 0o600); err != nil {
					replaceErr = err
					return
				}
				replaceErr = os.Rename(tmpSwap, leaf3)
			}
			_, _, err := ReadContainedReviewFile(ws, "docs/leaf-detached.md", 1024)
			if replaceErr != nil {
				t.Fatalf("atomic replacement after leaf open: %v", replaceErr)
			}
			if !errors.Is(err, ErrPathEscape) || !errors.Is(err, ErrLeafReplaced) {
				t.Fatalf("atomic replacement after open err = %v, want ErrPathEscape + ErrLeafReplaced", err)
			}
		}

		if runtime.GOOS != "windows" {
			fifo := filepath.Join(ws, "docs", "fifo.md")
			if err := os.WriteFile(fifo, []byte("orig"), 0o600); err != nil {
				t.Fatal(err)
			}
			testHookAfterLeafOpen = nil
			testHookAfterLeafLstat = func(name string) {
				if name == "fifo.md" {
					_ = os.Remove(fifo)
					_ = exec.Command("mkfifo", fifo).Run()
				}
			}
			if _, _, err := ReadContainedReviewFile(ws, "docs/fifo.md", 1024); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("regular-to-FIFO leaf swap err = %v, want ErrPathEscape", err)
			}
		}
		_ = bytes.Equal(nil, nil)
	})

	t.Run("f_post_lstat_disappearance_and_missing_root_are_not_absence", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(ws, "docs", "sub", "item.md")
		if err := os.WriteFile(f, []byte("ok"), 0o600); err != nil {
			t.Fatal(err)
		}
		origAnc := testHookAfterAncestorLstat
		origLeaf := testHookAfterLeafLstat
		t.Cleanup(func() {
			testHookAfterAncestorLstat = origAnc
			testHookAfterLeafLstat = origLeaf
		})

		testHookAfterLeafLstat = func(name string) {
			if name == "item.md" {
				_ = os.Remove(f)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/sub/item.md", 1024); !errors.Is(err, ErrPathEscape) || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("post-Lstat leaf disappearance err = %v, want ErrPathEscape (not fs.ErrNotExist)", err)
		}
		testHookAfterLeafLstat = nil

		testHookAfterAncestorLstat = func(seg string) {
			if seg == "sub" {
				_ = os.RemoveAll(filepath.Join(ws, "docs", "sub"))
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/sub/item.md", 1024); !errors.Is(err, ErrPathEscape) || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("post-Lstat ancestor disappearance err = %v, want ErrPathEscape (not fs.ErrNotExist)", err)
		}
		testHookAfterAncestorLstat = nil

		missingRoot := filepath.Join(t.TempDir(), "does-not-exist")
		if _, _, err := ReadContainedReviewFile(missingRoot, "docs/reviews/m.md", 1024); !errors.Is(err, ErrPathEscape) || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("missing root err = %v, want ErrPathEscape (not fs.ErrNotExist)", err)
		}
	})

	t.Run("g_unix_unlinked_inode_rejected_and_backslash_filename_preserved", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX-specific unlink-while-open and backslash-in-filename semantics")
		}
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, ".github", "skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		unlinked := filepath.Join(ws, "unlinked.txt")
		if err := os.WriteFile(unlinked, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		fh, err := os.Open(unlinked)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = fh.Close() }()
		if err := os.Remove(unlinked); err != nil {
			t.Fatal(err)
		}
		if err := InspectRegularSingleLinkFile(fh); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("InspectRegularSingleLinkFile(nlink=0) = %v, want ErrPathEscape", err)
		}

		bsPath := filepath.Join(ws, ".github", "skills", `a\SKILL.md`)
		if err := os.WriteFile(bsPath, []byte("literal backslash"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, _, err := ReadContainedReviewFile(ws, `.github/skills/a\SKILL.md`, 1024)
		if err != nil || string(got) != "literal backslash" {
			t.Fatalf("ReadContainedReviewFile(backslash leaf) = (%q, %v), want literal backslash", got, err)
		}
	})

	t.Run("h_detached_replaced_ancestor_lookup_returns_ErrPathEscape_not_absence", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		origHook := testHookAfterAncestorOpenRoot
		t.Cleanup(func() { testHookAfterAncestorOpenRoot = origHook })
		swapped := false
		testHookAfterAncestorOpenRoot = func(seg string) {
			if seg == "docs" && !swapped {
				swapped = true
				_ = os.Rename(filepath.Join(ws, "docs"), filepath.Join(ws, "docs_old"))
				_ = os.MkdirAll(filepath.Join(ws, "docs", "reviews"), 0o755)
				_ = os.WriteFile(filepath.Join(ws, "docs", "reviews", "m.md"), []byte("new"), 0o600)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws, "docs/reviews/m.md", 1024); !errors.Is(err, ErrPathEscape) || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("detached ancestor leaf ENOENT err = %v, want ErrPathEscape (not fs.ErrNotExist)", err)
		}

		ws2 := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws2, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		swapped2 := false
		testHookAfterAncestorOpenRoot = func(seg string) {
			if seg == "docs" && !swapped2 {
				swapped2 = true
				_ = os.Rename(filepath.Join(ws2, "docs"), filepath.Join(ws2, "docs_old2"))
				_ = os.MkdirAll(filepath.Join(ws2, "docs", "reviews", "sub"), 0o755)
			}
		}
		if _, _, err := ReadContainedReviewFile(ws2, "docs/reviews/sub/m.md", 1024); !errors.Is(err, ErrPathEscape) || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("detached ancestor sub-dir ENOENT err = %v, want ErrPathEscape (not fs.ErrNotExist)", err)
		}
	})

	t.Run("i_workspace_root_replacement_after_leaf_open_rejected", func(t *testing.T) {
		parent := t.TempDir()
		ws := filepath.Join(parent, "ws")
		wsOld := filepath.Join(parent, "ws_old")
		if err := os.MkdirAll(filepath.Join(ws, "docs", "reviews"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "docs", "reviews", "m.md"), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
		origHook := testHookAfterLeafOpen
		t.Cleanup(func() { testHookAfterLeafOpen = origHook })
		var renameErr error
		swapped := false
		testHookAfterLeafOpen = func(leaf string) {
			if leaf == "m.md" && !swapped {
				swapped = true
				renameErr = os.Rename(ws, wsOld)
				if renameErr == nil {
					_ = os.MkdirAll(filepath.Join(ws, "docs", "reviews"), 0o755)
					_ = os.WriteFile(filepath.Join(ws, "docs", "reviews", "m.md"), []byte("fresh"), 0o600)
				}
			}
		}
		_, _, err := ReadContainedReviewFile(ws, "docs/reviews/m.md", 1024)
		if renameErr != nil {
			t.Skipf("host OS prevents renaming open workspace directory: %v", renameErr)
		}
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("workspace root replacement after leaf open err = %v, want ErrPathEscape", err)
		}
	})
}
