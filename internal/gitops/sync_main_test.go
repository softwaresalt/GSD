package gitops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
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
	if sha256String(string(ops.NormalizeManagedTextBytes(".backlogit/stash.jsonl", gotWorktree))) != sha256String(worktreeStash) {
		t.Fatalf("working-tree stash.jsonl mismatch: got %q, want %q", string(gotWorktree), worktreeStash)
	}
	gotIndex := runGit(ws, "show", ":.backlogit/stash.jsonl") + "\n"
	if sha256String(string(ops.NormalizeManagedTextBytes(".backlogit/stash.jsonl", []byte(gotIndex)))) != sha256String(stagedStash) {
		t.Fatalf("index stash.jsonl mismatch: got %q, want %q", gotIndex, stagedStash)
	}

	// Verify untracked carry-forward file was restored.
	gotUntracked, err := os.ReadFile(untrackedCarry)
	if err != nil || string(ops.NormalizeManagedTextBytes("new-task.md", gotUntracked)) != untrackedContent {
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
