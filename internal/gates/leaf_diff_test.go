package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func leafDiffTestCommand(t *testing.T, timeout time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	return cmd, cancel
}

func TestLeafDiff_ParentClaimWritesBeforeSnapshotCauseZeroFalseHalts(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".backlogit/queue/001-T.md", "claim\n")
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"claim\"}\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil || pre == nil {
		t.Fatalf("229.002-T:TestLeafDiff_ParentClaimWritesBeforeSnapshotCauseZeroFalseHalts: snapshot=%v err=%v", pre, err)
	}
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil || delta == nil || len(delta.ChangedPaths) != 0 {
		t.Fatalf("read-only leaf: delta=%v err=%v", delta, err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, false); check.Status != "passed" {
		t.Fatalf("read-only leaf must pass: %+v", check)
	}
}

func TestLeafDiffRejectsEmptySecondBacklogRoot(t *testing.T) {
	dir := wtRepo(t)
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".backlog"), 0o755); err != nil {
		t.Fatal(err)
	}
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatal(err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{".backlog"}, true); check.Status != "blocked" {
		t.Fatalf("empty second backlog root was allowed: %+v (delta=%+v)", check, delta)
	}
}

func TestLeafDiffBacklogIsForbiddenEvenIfAllowlisted(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gitignore", ".backlogit/runtime/\n")
	name := ".backlogit/runtime/index.db"
	cfWrite(t, dir, name, "before\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfWrite(t, dir, name, "after!\n")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatal(err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{name}, true); check.Status != "blocked" {
		t.Fatalf("ignored backlog mutation was allowed: %+v (delta=%+v)", check, delta)
	}
}

func TestLoadLeafDispatchSnapshotUsesContainedValidatedCapture(t *testing.T) {
	dir := wtRepo(t)
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel := ".gsd/runtime/leaf.json"
	resolved := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		t.Fatal(err)
	}
	pre.CapturePath = rel
	raw, err := json.Marshal(pre)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resolved, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadLeafDispatchSnapshot(dir, rel)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.HeadSHA != pre.HeadSHA || loaded.CapturePath != rel {
		t.Fatalf("loaded snapshot = %+v", loaded)
	}
	for _, invalid := range []string{"../outside.json", ".gsd/runtime/missing.json"} {
		if _, err := LoadLeafDispatchSnapshot(dir, invalid); err == nil {
			t.Fatalf("unsafe or missing snapshot %q loaded", invalid)
		}
	}
}

func TestLeafDiff_LeafFurtherMutatesCallerTouchedFileFailsClosed(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, "src/main.go", "one\r\ntwo\r\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil || pre == nil {
		t.Fatalf("229.002-T:TestLeafDiff_LeafFurtherMutatesCallerTouchedFileFailsClosed: snapshot=%v err=%v", pre, err)
	}
	cfWrite(t, dir, "src/main.go", "one\ntwo\n")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil || delta == nil {
		t.Fatalf("delta=%v err=%v", delta, err)
	}
	check := VerifyLeafSurfaceBounds(delta, []string{"other.go"}, false)
	if check.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("newline-only mutation must block: %+v", check)
	}
}

func TestLeafDiff_CommittedHeadAcceptsDescendantButStrictVerifyRejectsIt(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, "src/owned.go", "package owned\n")
	cfCommit(t, dir)
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfWrite(t, dir, "src/owned.go", "package owned\n\nconst Value = 1\n")
	head := cfCommit(t, dir)

	if _, err := ComputeLeafDelta(dir, pre); err == nil {
		t.Fatal("strict leaf delta unexpectedly accepted changed HEAD")
	}
	delta, err := ComputeLeafDeltaAtHead(dir, pre, head)
	if err != nil {
		t.Fatalf("committed-head leaf delta: %v", err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/owned.go"}, false); check.Status != "passed" {
		t.Fatalf("owned committed change did not pass: %+v", check)
	}

	cfWrite(t, dir, "src/foreign.go", "package foreign\n")
	delta, err = ComputeLeafDeltaAtHead(dir, pre, head)
	if err != nil {
		t.Fatal(err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/owned.go"}, false); check.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("post-commit foreign working-tree delta passed: %+v", check)
	}
}

func TestLeafDiff_LeafMutatesDisjointForeignOrOutOfBudgetFileFailsClosed(t *testing.T) {
	check := VerifyLeafSurfaceBounds(&LeafDeltaReport{ChangedPaths: []string{"docs/foreign.md"}}, []string{"src/main.go"}, false)
	if check.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("229.002-T:TestLeafDiff_LeafMutatesDisjointForeignOrOutOfBudgetFileFailsClosed: %+v", check)
	}
	dir := wtRepo(t)
	cfWrite(t, dir, "docs/foreign.md", "foreign\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil || pre == nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "docs", "foreign.md")); err != nil {
		t.Fatal(err)
	}
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil || delta == nil || VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, false).Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("deleted foreign file must block: %v %v", delta, err)
	}
}

func TestLeafDiff_IgnoredHookQueueMutationIsObserved(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gitignore", ".backlogit/hooks_queue.jsonl\n")
	cfCommit(t, dir)
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"claim\"}\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"changed\"}\n")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatal(err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, false); check.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("ignored foreign mutation must block: delta=%+v check=%+v", delta, check)
	}
}

func TestLeafDiff_ModeAndIndexChangesAreObserved(t *testing.T) {
	dir := wtRepo(t)
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfRunGit(t, dir, "", "update-index", "--chmod=+x", "src/main.go")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil || len(delta.ChangedPaths) != 1 || delta.ChangedPaths[0] != "src/main.go" {
		t.Fatalf("index mode mutation must be observed: %+v %v", delta, err)
	}
	if runtime.GOOS != "windows" {
		pre, err = CaptureLeafDispatchSnapshot(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "src", "main.go"), 0o755); err != nil {
			t.Fatal(err)
		}
		delta, err = ComputeLeafDelta(dir, pre)
		if err != nil || len(delta.ChangedPaths) != 1 || delta.ChangedPaths[0] != "src/main.go" {
			t.Fatalf("worktree mode mutation must be observed: %+v %v", delta, err)
		}
	}
}

func TestLeafDiff_UninitializedGitlinkWithFilesFailsClosed(t *testing.T) {
	dir := wtRepo(t)
	cfRunGit(t, dir, "", "update-index", "--add", "--cacheinfo", "160000,aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,vendor/sub")
	cfWrite(t, dir, "vendor/sub/local.txt", "before\n")
	if _, err := CaptureLeafDispatchSnapshot(dir); err == nil {
		t.Fatal("nonempty uninitialized gitlink must fail closed")
	}
}

func TestLeafDiff_CleanGitlinkChangesAndDirtyBaseline(t *testing.T) {
	dir := wtRepo(t)
	sub := filepath.Join(dir, "vendor", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	cfRunGit(t, sub, "", "init", "-q")
	cfRunGit(t, sub, "", "config", "user.email", "t@example.com")
	cfRunGit(t, sub, "", "config", "user.name", "t")
	cfRunGit(t, sub, "", "config", "commit.gpgsign", "false")
	cfWrite(t, sub, "local.txt", "before\n")
	head := cfCommit(t, sub)
	cfRunGit(t, dir, "", "update-index", "--add", "--cacheinfo", "160000,"+head+",vendor/sub")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfWrite(t, sub, "local.txt", "after\n")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatal(err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, false); check.Status != "blocked" {
		t.Fatalf("nested gitlink edit must be observed: %+v %+v", delta, check)
	}
	if _, err := CaptureLeafDispatchSnapshot(dir); err == nil {
		t.Fatal("already-dirty gitlink must not be baselined using status only")
	}
}

func TestLeafDiff_SurfaceValidationAndRedProductionBounds(t *testing.T) {
	if check := VerifyLeafSurfaceBounds(&LeafDeltaReport{}, []string{"../outside"}, false); check.Status != "blocked" {
		t.Fatalf("invalid surface must fail closed: %+v", check)
	}
	delta := &LeafDeltaReport{ChangedPaths: []string{"src/production.go"}}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src"}, false); check.Status != "blocked" {
		t.Fatalf("RED directory must not implicitly admit production: %+v", check)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/production.go"}, false); check.Status != "passed" {
		t.Fatalf("explicit stub path must pass: %+v", check)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src"}, true); check.Status != "passed" {
		t.Fatalf("GREEN production path must pass: %+v", check)
	}
}

func TestLeafDiff_ExcludesHostRuntimeButKeepsTrackedFiles(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".engram/config.toml", "tracked=true\n")
	cfCommit(t, dir)
	cfWrite(t, dir, ".engram/run/engram.lock", "locked\n")
	cfWrite(t, dir, ".proof-scratch/host.tmp", "scratch\n")
	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pre.Paths[".engram/run/engram.lock"]; ok {
		t.Fatal("runtime lock must be excluded")
	}
	cfWrite(t, dir, ".engram/run/engram.lock", "changed\n")
	cfWrite(t, dir, ".proof-scratch/host.tmp", "changed\n")
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil || len(delta.ChangedPaths) != 0 {
		t.Fatalf("excluded runtime changes must not affect observation: %+v %v", delta, err)
	}
	cfWrite(t, dir, ".engram/config.toml", "tracked=false\n")
	delta, err = ComputeLeafDelta(dir, pre)
	if err != nil || len(delta.ChangedPaths) != 1 || delta.ChangedPaths[0] != ".engram/config.toml" {
		t.Fatalf("tracked entries remain observed: %+v %v", delta, err)
	}
}

func TestLeafDiff_CLIRoundTrip(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "gsd")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build, cancelBuild := leafDiffTestCommand(t, 2*time.Minute, "go", "build", "-o", bin, "../../cmd/gsd")
	defer cancelBuild()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, out)
	}
	dir := wtRepo(t)
	cfWrite(t, dir, ".gitignore", ".backlogit/hooks_queue.jsonl\n")
	cfCommit(t, dir)
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"claim\"}\n")
	run := func(args ...string) (int, []byte) {
		t.Helper()
		cmd, cancel := leafDiffTestCommand(t, 30*time.Second, bin, args...)
		defer cancel()
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		if err == nil {
			return 0, out.Bytes()
		}
		if e, ok := err.(*exec.ExitError); ok {
			return e.ExitCode(), out.Bytes()
		}
		t.Fatalf("run CLI: %v", err)
		return -1, nil
	}
	snapshot := ".gsd/runtime/leaf.json"
	if rc, out := run("gate", "leaf-diff", "--workspace", dir, "--capture", snapshot, "--json"); rc != 0 {
		t.Fatalf("capture: %d %s", rc, out)
	}
	if rc, out := run("gate", "leaf-diff", "--workspace", dir, "--capture", snapshot, "--json"); rc == 0 {
		t.Fatalf("capture must refuse to overwrite existing snapshot: %s", out)
	}
	if rc, out := run("gate", "leaf-diff", "--workspace", dir, "--verify", snapshot, "--allowed-paths", "src/main.go", "--json"); rc != 0 {
		t.Fatalf("read-only verify: %d %s", rc, out)
	}
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"leaf\"}\n")
	rc, out := run("gate", "leaf-diff", "--workspace", dir, "--verify", snapshot, "--allowed-paths", "src/main.go", "--json")
	var result struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(out, &result) != nil || rc != 1 || result.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
		t.Fatalf("ignored hook mutation: %d %s", rc, out)
	}
}

func TestLeafDiff_R5Preserved15Tracked59UntrackedAnd211015TCounterexample(t *testing.T) {
	dir := wtRepo(t)
	for i := 0; i < 15; i++ {
		cfWrite(t, dir, fmt.Sprintf("tracked/t%02d.txt", i), fmt.Sprintf("base-%d\n", i))
	}
	cfCommit(t, dir)
	for i := 0; i < 15; i++ {
		cfWrite(t, dir, fmt.Sprintf("tracked/t%02d.txt", i), fmt.Sprintf("dirty-%d\n", i))
	}
	for i := 0; i < 59; i++ {
		cfWrite(t, dir, fmt.Sprintf("untracked/u%02d.txt", i), fmt.Sprintf("untracked-%d\n", i))
	}
	cfWrite(t, dir, ".backlogit/queue/211.015-T.md", "status: active\n")
	cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"claim\"}\n")
	cfWrite(t, dir, ".backlogit/checkpoints/cp.json", "{\"schema_version\":1}\n")

	pre, err := CaptureLeafDispatchSnapshot(dir)
	if err != nil {
		t.Fatalf("CaptureLeafDispatchSnapshot: %v", err)
	}
	preservedTracked, preservedUntracked, callerOps := PartitionLeafBaselineState(pre, nil)
	if len(preservedTracked) != 15 || len(preservedUntracked) != 59 || len(callerOps) != 3 {
		t.Fatalf("partition counts = (%d, %d, %d), want (15, 59, 3)", len(preservedTracked), len(preservedUntracked), len(callerOps))
	}

	// Read-only leaf passes with 0 false attributions.
	delta, err := ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatalf("ComputeLeafDelta(read-only): %v", err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, true); check.Status != "passed" {
		t.Fatalf("read-only leaf failed: %+v", check)
	}

	// Scoped-write leaf passes with 0 false attributions.
	cfWrite(t, dir, "src/main.go", "package main\n// scoped\n")
	delta, err = ComputeLeafDelta(dir, pre)
	if err != nil {
		t.Fatalf("ComputeLeafDelta(scoped): %v", err)
	}
	if check := VerifyLeafSurfaceBounds(delta, []string{"src/main.go"}, true); check.Status != "passed" {
		t.Fatalf("scoped-write leaf failed: %+v", check)
	}

	// Re-snapshot, then verify +1 unauthorized modified, deleted, staged, and untracked files all block.
	for _, tc := range []struct {
		name string
		act  func()
	}{
		{name: "unauthorized_modified", act: func() { cfWrite(t, dir, "tracked/t00.txt", "leaf-modified\n") }},
		{name: "unauthorized_deleted", act: func() { _ = os.Remove(filepath.Join(dir, "untracked", "u00.txt")) }},
		{name: "unauthorized_staged", act: func() { cfRunGit(t, dir, "", "add", "--", "tracked/t01.txt") }},
		{name: "unauthorized_untracked", act: func() { cfWrite(t, dir, "untracked/extra.txt", "extra\n") }},
		{name: "211.015-T_counterexample_queue", act: func() { cfWrite(t, dir, ".backlogit/queue/211.015-T.md", "status: active!\n") }},
		{name: "211.015-T_counterexample_hooks", act: func() { cfWrite(t, dir, ".backlogit/hooks_queue.jsonl", "{\"event\":\"claim\"}\r\n") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, serr := CaptureLeafDispatchSnapshot(dir)
			if serr != nil {
				t.Fatalf("snapshot: %v", serr)
			}
			tc.act()
			d, derr := ComputeLeafDelta(dir, snap)
			if derr != nil {
				t.Fatalf("ComputeLeafDelta: %v", derr)
			}
			if check := VerifyLeafSurfaceBounds(d, []string{"src/main.go"}, true); check.Token != "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE" {
				t.Fatalf("%s did not block: delta=%+v check=%+v", tc.name, d, check)
			}
		})
	}

	t.Run("hook_logs_match_exact_filenames_only", func(t *testing.T) {
		snap := &LeafDispatchSnapshot{
			Paths: map[string]LeafPathState{
				".backlogit/hooks_queue.jsonl":        {StatusCode: "??"},
				".backlog/hooks_queue.jsonl":          {StatusCode: " M"},
				".backlogit/hooks_queue.jsonl.backup": {StatusCode: "??"},
				".backlog/hooks_queue.jsonl.notes.md": {StatusCode: " M"},
				".backlogit/queue/242-S.md":           {StatusCode: " M"},
			},
		}
		pt, pu, co := PartitionLeafBaselineState(snap, nil)
		if len(pt) != 1 || pt[0] != ".backlog/hooks_queue.jsonl.notes.md" {
			t.Fatalf("preservedTracked = %v, want [.backlog/hooks_queue.jsonl.notes.md]", pt)
		}
		if len(pu) != 1 || pu[0] != ".backlogit/hooks_queue.jsonl.backup" {
			t.Fatalf("preservedUntracked = %v, want [.backlogit/hooks_queue.jsonl.backup]", pu)
		}
		if len(co) != 3 {
			t.Fatalf("callerOperational = %v, want 3 exact/directory entries", co)
		}
	})
}
