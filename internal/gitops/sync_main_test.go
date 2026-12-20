package gitops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func setupSyncMainFixture(t *testing.T) (ws, remoteDir string, runGit func(dir string, args ...string) string) {
	t.Helper()
	base := t.TempDir()
	remoteDir = filepath.Join(base, "origin.git")
	ws = filepath.Join(base, "work")

	runGit = func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}

	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(remoteDir, "init", "--bare", "-b", "main")

	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(ws, "init", "-b", "main")
	runGit(ws, "config", "user.name", "Test User")
	runGit(ws, "config", "user.email", "test@example.com")
	runGit(ws, "remote", "add", "origin", remoteDir)

	if err := os.MkdirAll(filepath.Join(ws, ".backlogit", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte("{\"id\":\"S1\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "archive", "stash.jsonl"), []byte("{\"id\":\"A1\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "README.md"), []byte("# initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(ws, "add", ".")
	runGit(ws, "commit", "-m", "initial main commit")
	runGit(ws, "push", "-u", "origin", "main")
	return ws, remoteDir, runGit
}

func sha256String(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSyncMain_StashesDirtyCarryForwardSwitchesPullsAndRestoresIndex(t *testing.T) {
	ws, _, runGit := setupSyncMainFixture(t)

	// Switch to plan/test and advance origin/main with a merged commit that also updates .backlogit/archive/stash.jsonl
	// in the committed tree on plan/test so switching back to stale local main would normally refuse due to dirty carry-forward files.
	runGit(ws, "checkout", "-b", "plan/test")
	if err := os.MkdirAll(filepath.Join(ws, "docs", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "docs", "plans", "p.md"), []byte("# plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(ws, "add", "docs/plans/p.md")
	runGit(ws, "commit", "-m", "add plan on branch")
	runGit(ws, "push", "origin", "HEAD:main")

	// Create staged + unstaged changes in .backlogit/stash.jsonl and .backlogit/archive/stash.jsonl, plus an untracked carry-forward file.
	stagedStash := "{\"id\":\"S1\"}\n{\"id\":\"S2-staged\"}\n"
	worktreeStash := "{\"id\":\"S1\"}\n{\"id\":\"S2-staged\"}\n{\"id\":\"S3-worktree\"}\n"
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte(stagedStash), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(ws, "add", ".backlogit/stash.jsonl")
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte(worktreeStash), 0o644); err != nil {
		t.Fatal(err)
	}

	archiveStash := "{\"id\":\"A1\"}\n{\"id\":\"A2-worktree\"}\n"
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "archive", "stash.jsonl"), []byte(archiveStash), 0o644); err != nil {
		t.Fatal(err)
	}

	untrackedCarry := filepath.Join(ws, ".backlogit", "queue", "new-task.md")
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit", "queue"), 0o755); err != nil {
		t.Fatal(err)
	}
	untrackedContent := "---\nid: 999-T\n---\n"
	if err := os.WriteFile(untrackedCarry, []byte(untrackedContent), 0o644); err != nil {
		t.Fatal(err)
	}

	res := SyncMainWithCarryForward(context.Background(), ws, "main")
	if !res.OK || res.Outcome != OutcomeMainSynced {
		t.Fatalf("SyncMainWithCarryForward failed: %+v", res)
	}

	if gotBranch := runGit(ws, "branch", "--show-current"); gotBranch != "main" {
		t.Fatalf("expected branch main, got %q", gotBranch)
	}
	// Verify main fast-forwarded to include docs/plans/p.md from origin/main.
	if _, err := os.Stat(filepath.Join(ws, "docs", "plans", "p.md")); err != nil {
		t.Fatalf("expected docs/plans/p.md after ff-only pull: %v", err)
	}

	// Verify both index and working-tree contents of .backlogit/stash.jsonl were restored via --index.
	gotWorktree, err := os.ReadFile(filepath.Join(ws, ".backlogit", "stash.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if sha256String(string(safefs.NormalizeManagedTextBytes(".backlogit/stash.jsonl", gotWorktree))) != sha256String(worktreeStash) {
		t.Fatalf("working-tree stash.jsonl mismatch: got %q, want %q", string(gotWorktree), worktreeStash)
	}
	gotIndex := runGit(ws, "show", ":.backlogit/stash.jsonl") + "\n"
	if sha256String(string(safefs.NormalizeManagedTextBytes(".backlogit/stash.jsonl", []byte(gotIndex)))) != sha256String(stagedStash) {
		t.Fatalf("index stash.jsonl mismatch: got %q, want %q", gotIndex, stagedStash)
	}

	// Verify untracked carry-forward file was restored.
	gotUntracked, err := os.ReadFile(untrackedCarry)
	if err != nil || string(safefs.NormalizeManagedTextBytes("new-task.md", gotUntracked)) != untrackedContent {
		t.Fatalf("untracked carry-forward file not restored: err=%v content=%q", err, string(gotUntracked))
	}

	// Verify temporary stash entry was dropped after successful digest verification.
	if stashList := runGit(ws, "stash", "list"); stashList != "" {
		t.Fatalf("expected empty stash list after verified restore, got %q", stashList)
	}
}

func TestSyncMain_PreservesDisjointForeignFilesInPlace(t *testing.T) {
	ws, _, runGit := setupSyncMainFixture(t)
	runGit(ws, "checkout", "-b", "plan/foreign-test")

	// Modify a dirty carry-forward file AND create disjoint modified + untracked foreign files.
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte("{\"id\":\"S1\"}\n{\"id\":\"S2\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	foreignUntracked := filepath.Join(ws, "scratch-notes.txt")
	if err := os.WriteFile(foreignUntracked, []byte("operator scratch notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "README.md"), []byte("# initial\nforeign edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := SyncMainWithCarryForward(context.Background(), ws, "main")
	if !res.OK {
		t.Fatalf("SyncMainWithCarryForward failed: %+v", res)
	}
	if gotBranch := runGit(ws, "branch", "--show-current"); gotBranch != "main" {
		t.Fatalf("expected branch main, got %q", gotBranch)
	}
	// Verify foreign files remained untouched in place.
	gotNotes, err := os.ReadFile(foreignUntracked)
	if err != nil || string(gotNotes) != "operator scratch notes\n" {
		t.Fatalf("expected foreign untracked file untouched, got err=%v content=%q", err, string(gotNotes))
	}
	gotReadme, err := os.ReadFile(filepath.Join(ws, "README.md"))
	if err != nil || !strings.Contains(string(gotReadme), "foreign edit") {
		t.Fatalf("expected foreign modified README.md untouched, got err=%v content=%q", err, string(gotReadme))
	}
}

func TestSyncMain_RetainsStashAndFailsClosedOnRestoreConflict(t *testing.T) {
	ws, _, runGit := setupSyncMainFixture(t)
	runGit(ws, "checkout", "-b", "plan/conflict-test")

	// Advance origin/main with a conflicting change to line 1 of .backlogit/stash.jsonl.
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte("{\"id\":\"MAIN-CONFLICT\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runGit(ws, "add", ".backlogit/stash.jsonl")
	runGit(ws, "commit", "-m", "upstream stash change")
	runGit(ws, "push", "origin", "HEAD:main")
	runGit(ws, "reset", "--hard", "HEAD~1")

	// Now create a conflicting dirty edit to line 1 of .backlogit/stash.jsonl on plan/conflict-test.
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte("{\"id\":\"LOCAL-DIRTY-CONFLICT\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := SyncMainWithCarryForward(context.Background(), ws, "main")
	if res.OK || res.Code != CodeCarryForwardRestoreConflict {
		t.Fatalf("expected failure with %s, got %+v", CodeCarryForwardRestoreConflict, res)
	}
	// Verify stash entry is retained in refs/stash so zero data is lost.
	stashList := runGit(ws, "stash", "list")
	if !strings.Contains(stashList, "gsd-sync-main-carry-forward") {
		t.Fatalf("expected stash entry retained in refs/stash on conflict, got %q", stashList)
	}
}

func setupSyncMainUpstreamAdvance(t *testing.T) (string, string, func(string, ...string) string) {
	t.Helper()
	ws, remote, git := setupSyncMainFixture(t)
	git(ws, "config", "core.autocrlf", "false")
	path := filepath.Join(ws, ".backlogit", "archive", "stash.jsonl")
	if err := os.WriteFile(path, []byte("base-one\nbase-two\nbase-three\nbase-four\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(ws, "add", ".backlogit/archive/stash.jsonl")
	git(ws, "commit", "-m", "multiline merge base")
	git(ws, "push", "origin", "main")
	git(ws, "checkout", "-b", "plan/merge-verification")
	upstream := filepath.Join(filepath.Dir(ws), "upstream")
	git(filepath.Dir(ws), "-c", "core.autocrlf=false", "clone", remote, upstream)
	git(upstream, "config", "user.name", "Test User")
	git(upstream, "config", "user.email", "test@example.com")
	git(upstream, "config", "core.autocrlf", "false")
	return ws, upstream, git
}

func TestSyncMain_NonConflictingUpstreamAdvanceVerifiesThreeWayMerge(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("production stub panic: %v", p)
		}
	}()
	ctx := context.Background()
	emptyExists, emptyDigest, ok := threeWayMergeCarryForwardDigest(ctx, t.TempDir(), "empty.md", true, nil, false, nil, true, nil)
	if !ok || !emptyExists || emptyDigest != sha256String("") {
		t.Fatalf("existing empty additions must remain existing: exists=%v digest=%s ok=%v", emptyExists, emptyDigest, ok)
	}

	t.Run("clean upstream merge preserves staged and unstaged state", func(t *testing.T) {
		ws, upstream, git := setupSyncMainUpstreamAdvance(t)
		rel := ".backlogit/archive/stash.jsonl"
		base := "base-one\nbase-two\nbase-three\nbase-four\n"
		local := base + "LOCAL\n"
		if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(rel)), []byte(local), 0o644); err != nil {
			t.Fatal(err)
		}
		staged := "{\"id\":\"S1\"}\n{\"id\":\"staged\"}\n"
		worktree := staged + "{\"id\":\"unstaged\"}\n"
		if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte(staged), 0o644); err != nil {
			t.Fatal(err)
		}
		git(ws, "add", ".backlogit/stash.jsonl")
		if err := os.WriteFile(filepath.Join(ws, ".backlogit", "stash.jsonl"), []byte(worktree), 0o644); err != nil {
			t.Fatal(err)
		}
		pre := capturePathDigests(ctx, ws, rel)
		stagedPre := capturePathDigests(ctx, ws, ".backlogit/stash.jsonl")
		if !pre.HeadExists || !pre.IndexExists || !pre.WorktreeExists || pre.IndexStaged ||
			string(pre.HeadBytes) != base || string(pre.IndexBytes) != base || string(pre.WorktreeBytes) != local ||
			pre.HeadSHA256 != sha256String(base) || !stagedPre.IndexStaged ||
			string(stagedPre.IndexBytes) != staged || string(stagedPre.WorktreeBytes) != worktree {
			t.Fatalf("preimages or staged state not captured: archive=%+v staged=%+v", pre, stagedPre)
		}
		if err := os.WriteFile(filepath.Join(upstream, filepath.FromSlash(rel)), []byte("UPSTREAM\n"+base), 0o644); err != nil {
			t.Fatal(err)
		}
		git(upstream, "add", rel)
		git(upstream, "commit", "-m", "disjoint upstream prepend")
		git(upstream, "push", "origin", "main")
		res := SyncMainWithCarryForward(ctx, ws, "main")
		if !res.OK || res.Outcome != OutcomeMainSynced {
			t.Fatalf("clean three-way merge refused: %+v", res)
		}
		post := capturePathDigests(ctx, ws, rel)
		stagedPost := capturePathDigests(ctx, ws, ".backlogit/stash.jsonl")
		if post.WorktreeSHA256 != sha256String("UPSTREAM\n"+local) || post.IndexSHA256 != post.HeadSHA256 ||
			stagedPost.IndexSHA256 != sha256String(staged) || stagedPost.WorktreeSHA256 != sha256String(worktree) ||
			!verifyPostRestoreDigests(ctx, ws, rel, pre, post) {
			t.Fatalf("merged contents/index not preserved: archive=%+v staged=%+v", post, stagedPost)
		}
		if got := git(ws, "stash", "list"); got != "" {
			t.Fatalf("verified stash was not dropped: %s", got)
		}
	})

	t.Run("both sides delete versus existing empty file", func(t *testing.T) {
		ws, upstream, git := setupSyncMainUpstreamAdvance(t)
		rel := ".backlogit/archive/stash.jsonl"
		if err := os.Remove(filepath.Join(ws, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
		pre := capturePathDigests(ctx, ws, rel)
		git(upstream, "rm", rel)
		git(upstream, "commit", "-m", "upstream deletion")
		git(upstream, "push", "origin", "main")
		res := SyncMainWithCarryForward(ctx, ws, "main")
		if !res.OK {
			t.Fatalf("both-side deletion refused: %+v", res)
		}
		post := capturePathDigests(ctx, ws, rel)
		if post.HeadExists || post.IndexExists || post.WorktreeExists || !verifyPostRestoreDigests(ctx, ws, rel, pre, post) {
			t.Fatalf("clean deletion must remain absent: %+v", post)
		}
		if got := git(ws, "stash", "list"); got != "" {
			t.Fatalf("verified deletion stash was not dropped: %s", got)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(ws, filepath.FromSlash(rel))), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(rel)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		empty := capturePathDigests(ctx, ws, rel)
		if !empty.WorktreeExists || empty.WorktreeSHA256 != sha256String("") || verifyPostRestoreDigests(ctx, ws, rel, pre, empty) {
			t.Fatalf("empty file was confused with deletion: %+v", empty)
		}
	})

	t.Run("index merge and existence semantics", func(t *testing.T) {
		ws := t.TempDir()
		base := []byte("one\ntwo\nthree\nfour\n")
		local := append(append([]byte{}, base...), []byte("local\n")...)
		upstream := append([]byte("upstream\n"), base...)
		pre := FileDigestPair{HeadExists: true, HeadSHA256: sha256String(string(base)), HeadBytes: base,
			WorktreeExists: true, WorktreeBytes: local, WorktreeSHA256: sha256String(string(local)),
			IndexExists: true, IndexBytes: local, IndexSHA256: sha256String(string(local)), IndexStaged: true}
		merged := sha256String("upstream\n" + string(local))
		post := FileDigestPair{HeadExists: true, HeadSHA256: sha256String(string(upstream)), HeadBytes: upstream,
			WorktreeExists: true, WorktreeSHA256: merged, IndexExists: true, IndexSHA256: merged}
		if !verifyPostRestoreDigests(ctx, ws, "state.md", pre, post) {
			t.Fatal("clean staged three-way merge refused")
		}
		for _, tc := range []struct {
			name                     string
			current, base, other     bool
			currentBytes, otherBytes []byte
			wantExists, wantOK       bool
		}{
			{"local addition", true, false, false, local, nil, true, true},
			{"upstream addition", false, false, true, nil, upstream, true, true},
			{"local deletion", false, true, true, nil, base, false, true},
			{"upstream deletion", true, true, false, base, nil, false, true},
			{"local modify upstream delete", true, true, false, local, nil, false, false},
			{"local delete upstream modify", false, true, true, nil, upstream, false, false},
			{"content conflict", true, true, true, []byte("local\n"), []byte("upstream\n"), false, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				exists, _, ok := threeWayMergeCarryForwardDigest(ctx, ws, "state.md", tc.current, tc.currentBytes, tc.base, base, tc.other, tc.otherBytes)
				if exists != tc.wantExists || ok != tc.wantOK {
					t.Fatalf("exists=%v ok=%v; want exists=%v ok=%v", exists, ok, tc.wantExists, tc.wantOK)
				}
			})
		}
	})
}

func TestThreeWayMergeCarryForwardDigest_RelativeWorkspace(t *testing.T) {
	ctx := context.Background()
	scratch := filepath.Join(".bin", "tmp-sync-main-relative")
	res, err := runGit(ctx, ".", "check-ignore", "--", filepath.ToSlash(scratch))
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("scratch path must be gitignored: result=%+v err=%v", res, err)
	}
	if err := os.MkdirAll(filepath.Dir(scratch), 0o755); err != nil {
		t.Fatal(err)
	}
	ws, err := os.MkdirTemp(filepath.Dir(scratch), "tmp-sync-main-relative-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(ws); err != nil {
			t.Error(err)
		}
	})
	base := []byte("one\ntwo\nthree\nfour\n")
	local := append(append([]byte{}, base...), []byte("local\n")...)
	upstream := append([]byte("upstream\n"), base...)
	exists, digest, ok := threeWayMergeCarryForwardDigest(ctx, ws, "state.md",
		true, local, true, base, true, upstream)
	if !exists || !ok || digest != sha256String("upstream\n"+string(local)) {
		t.Fatalf("relative workspace merge: exists=%v digest=%q ok=%v", exists, digest, ok)
	}
}

func TestSyncMain_TamperedPostRestoreFailsClosedWithDigestMismatch(t *testing.T) {
	// Git invokes this test binary as a smudge filter after restoring merged bytes.
	if os.Getenv("GSD_TEST_SYNC_MAIN_SMUDGE") == "1" {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(1)
		}
		if strings.Contains(string(raw), "UPSTREAM\n") && strings.Contains(string(raw), "LOCAL\n") {
			raw = []byte(os.Getenv("GSD_TEST_SYNC_MAIN_REPLACEMENT"))
		}
		_, err = os.Stdout.Write(raw)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("production stub panic: %v", p)
		}
	}()
	ctx := context.Background()
	if verifyPostRestoreDigests(ctx, t.TempDir(), "state.md",
		FileDigestPair{WorktreeExists: true, WorktreeSHA256: sha256String("pre")},
		FileDigestPair{WorktreeExists: true, WorktreeSHA256: sha256String("tampered")}) {
		t.Fatal("unchanged HEAD must not accept tampered worktree")
	}
	for _, mode := range []string{"stale preimage", "tampered"} {
		t.Run(mode, func(t *testing.T) {
			ws, upstream, git := setupSyncMainUpstreamAdvance(t)
			rel := ".backlogit/archive/stash.jsonl"
			base := "base-one\nbase-two\nbase-three\nbase-four\n"
			local := base + "LOCAL\n"
			if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(rel)), []byte(local), 0o644); err != nil {
				t.Fatal(err)
			}
			pre := capturePathDigests(ctx, ws, rel)
			if err := os.WriteFile(filepath.Join(upstream, filepath.FromSlash(rel)), []byte("UPSTREAM\n"+base), 0o644); err != nil {
				t.Fatal(err)
			}
			git(upstream, "add", rel)
			git(upstream, "commit", "-m", "upstream prepend for restore verification")
			git(upstream, "push", "origin", "main")
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			git(ws, "config", "filter.verify-restore.smudge", fmt.Sprintf("%q -test.run=^TestSyncMain_TamperedPostRestoreFailsClosedWithDigestMismatch$", filepath.ToSlash(exe)))
			if err := os.WriteFile(filepath.Join(ws, ".git", "info", "attributes"), []byte(rel+" filter=verify-restore\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GSD_TEST_SYNC_MAIN_SMUDGE", "1")
			replacement := "TAMPERED\n"
			if mode == "stale preimage" {
				replacement = local
			}
			t.Setenv("GSD_TEST_SYNC_MAIN_REPLACEMENT", replacement)
			res := SyncMainWithCarryForward(ctx, ws, "main")
			if res.OK || res.Code != CodeCarryForwardDigestMismatch {
				t.Fatalf("bad restored bytes must fail closed with digest mismatch: %+v", res)
			}
			post := capturePathDigests(ctx, ws, rel)
			if post.HeadSHA256 == pre.HeadSHA256 || string(post.WorktreeBytes) != replacement ||
				verifyPostRestoreDigests(ctx, ws, rel, pre, post) {
				t.Fatalf("tamper/stale preimage not rejected after upstream advance: pre=%+v post=%+v", pre, post)
			}
			if got := git(ws, "stash", "list"); !strings.Contains(got, "gsd-sync-main-carry-forward") {
				t.Fatalf("refused restore lost recovery stash: %q", got)
			}
			post.WorktreeSHA256 = sha256String("UPSTREAM\n" + local)
			post.WorktreeBytes = []byte("UPSTREAM\n" + local)
			post.IndexSHA256 = sha256String("wrong index\n")
			if verifyPostRestoreDigests(ctx, ws, rel, pre, post) {
				t.Fatal("correct worktree cannot hide incorrect index")
			}
		})
	}
}

func TestThreeWayMergeCarryForwardCleansUpTempDir(t *testing.T) {
	const marker = "234.017-T:TestThreeWayMergeCarryForwardCleansUpTempDir"
	ws := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = ws
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	base := []byte("line1\nline2\nline3\n")
	current := []byte("line1-ours\nline2\nline3\n")
	other := []byte("line1\nline2\nline3-theirs\n")

	exists, digest, ok := ThreeWayMergeCarryForward(context.Background(), ws, ".gsd/notes.txt", current, base, other)
	if !ok || !exists || digest == "" {
		t.Fatalf("%s: ThreeWayMergeCarryForward = exists=%t digest=%q ok=%t; want true, non-empty, true", marker, exists, digest, ok)
	}
	leftovers, err := filepath.Glob(filepath.Join(ws, ".gsd-sync-main-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("%s: temporary .gsd-sync-main-* directories left behind: %v", marker, leftovers)
	}
}

func TestCollectDirtyCarryForwardPathsCarriesOnlyNewAmendmentRecords(t *testing.T) {
	ws, _, runGit := setupSyncMainFixture(t)
	const existing = ".gsd/checkpoints/amendments/.backlogit/old/a.json.amendment.json"
	const added = ".gsd/checkpoints/amendments/.backlogit/old/b.json.amendment.json"
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(existing, "{\"v\":1}\n")
	runGit(ws, "add", ".")
	runGit(ws, "commit", "-m", "add amendment")

	write(existing, "{\"v\":2}\n")
	write(added, "{\"v\":1}\n")
	dirty, _, err := collectDirtyCarryForwardPaths(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirty) != 1 || dirty[0] != added {
		t.Fatalf("only the new amendment record may be carried, got %v", dirty)
	}
}

func TestCollectDirtyCarryForwardPathsAmendmentRulePrecedesConfiguredPaths(t *testing.T) {
	ws, _, runGit := setupSyncMainFixture(t)
	const existing = ".gsd/checkpoints/amendments/.backlogit/old/a.json.amendment.json"
	const retained = ".gsd/checkpoints/amendments/generations/.backlogit/old/a.json/0123.amendment.json"
	const added = ".gsd/checkpoints/amendments/.backlogit/old/b.json.amendment.json"
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(gates.CarryForwardConfigPath, "schema_version: 1.0.0\ndirectories:\n  - .gsd/checkpoints/\n")
	write(existing, "{\"v\":1}\n")
	runGit(ws, "add", ".")
	runGit(ws, "commit", "-m", "configure checkpoint carry-forward")

	write(existing, "{\"v\":2}\n")
	write(retained, "{\"v\":1}\n")
	write(added, "{\"v\":1}\n")
	dirty, _, err := collectDirtyCarryForwardPaths(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirty) != 1 || dirty[0] != added {
		t.Fatalf("a configured directory must not re-admit a modified record or its dependent generation, got %v", dirty)
	}
}
