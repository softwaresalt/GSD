package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

func TestResolveAuthorizeValiditySeconds(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		latency time.Duration
		want    int
	}{
		{"default floor", "", 0, 120},
		{"small latency stays at floor", "", 5 * time.Second, 120},
		{"latency scaling", "", 40 * time.Second, 190},
		{"scaling capped at 600", "", 10 * time.Minute, 600},
		{"env override", "300", 0, 300},
		{"env override lower bound", "30", 40 * time.Second, 30},
		{"env override upper bound", "600", 0, 600},
		{"env below range ignored", "29", 40 * time.Second, 190},
		{"env above range ignored", "601", 0, 120},
		{"env non-numeric ignored", "abc", 0, 120},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS", tc.env)
			if got := ResolveAuthorizeValiditySeconds(tc.latency); got != tc.want {
				t.Fatalf("ResolveAuthorizeValiditySeconds(%v) = %d, want %d", tc.latency, got, tc.want)
			}
		})
	}
}

func TestComputeCascadeTimeoutBudget(t *testing.T) {
	cases := []struct {
		n      int
		loaded bool
		want   int
	}{
		{1, false, 1268},
		{0, false, 1268},
		{-3, false, 1268},
		{10, false, 1875},
		{10, true, 2925},
		{100, false, 3600},
		{100, true, 3600},
	}
	for _, tc := range cases {
		if got := ComputeCascadeTimeoutBudget(tc.n, tc.loaded); got != tc.want {
			t.Errorf("ComputeCascadeTimeoutBudget(%d, %v) = %d, want %d", tc.n, tc.loaded, got, tc.want)
		}
	}
}

func TestWriteCappedStream(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.raw")
	truncated, err := WriteCappedStream(small, "hello")
	if err != nil || truncated {
		t.Fatalf("small stream: truncated=%v err=%v", truncated, err)
	}
	if b, _ := os.ReadFile(small); string(b) != "hello" {
		t.Fatalf("small stream content = %q", b)
	}

	big := filepath.Join(dir, "big.raw")
	truncated, err = WriteCappedStream(big, strings.Repeat("x", StreamCapBytes+100))
	if err != nil || !truncated {
		t.Fatalf("big stream: truncated=%v err=%v", truncated, err)
	}
	b, _ := os.ReadFile(big)
	if len(b) != StreamCapBytes+len(TruncationMarker) || !strings.HasSuffix(string(b), TruncationMarker) {
		t.Fatalf("big stream must be capped at %d bytes plus the marker, got %d bytes", StreamCapBytes, len(b))
	}
}

func writePostClose(t *testing.T, tmp, runID string, mutationState any) string {
	t.Helper()
	rec := map[string]any{
		"schema_version": 1, "run_id": runID, "shipment_id": "050-S", "feature_id": "050-F",
		"merge_commit_sha": strings.Repeat("b", 40), "phase": "post_close",
		"selected_close_path": "cascade", "engine_verdict": "VERIFIED", "classifier_verdict": "CASCADE",
	}
	if mutationState != nil {
		rec["mutation_state"] = mutationState
	}
	path, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReplacePreCloseSupersedesNoMutationPostClose(t *testing.T) {
	tmp, _, _ := engineProbeWorkspace(t)
	oldRun := strings.Repeat("d", 32)
	evPath := writePostClose(t, tmp, oldRun, "none")
	original, err := os.ReadFile(evPath)
	if err != nil {
		t.Fatal(err)
	}
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

	out := RunClassifyOnly(tmp, "050-S", "050-F", strings.Repeat("b", 40), resolved, true)
	if out.ExitCode != ExitOK {
		t.Fatalf("supersession: want exit 0, got %+v", out)
	}
	rec := readEvidence(t, out)
	if rec["phase"] != "pre_close" || rec["supersedes_run_id"] != oldRun || rec["run_id"] == oldRun {
		t.Fatalf("new record must be a fresh pre_close superseding %s, got phase=%v supersedes=%v run=%v", oldRun, rec["phase"], rec["supersedes_run_id"], rec["run_id"])
	}
	backup := filepath.Join(filepath.Dir(evPath), "050-S-050-F-close-evidence.superseded-"+oldRun+".json")
	got, err := os.ReadFile(backup)
	if err != nil {
		t.Fatalf("superseded record backup missing: %v", err)
	}
	if string(got) != string(original) {
		t.Fatalf("backup must preserve the superseded record verbatim")
	}
}

func TestReplacePreCloseStillRefusesFinalizedPostClose(t *testing.T) {
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
	cases := map[string]struct {
		state   any
		archive bool
	}{
		"completed":         {state: "completed"},
		"indeterminate":     {state: "indeterminate"},
		"legacy no state":   {state: nil},
		"none but archived": {state: "none", archive: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			if tc.archive {
				if err := os.Rename(filepath.Join(qDir, "050-S.md"), filepath.Join(aDir, "050-S.md")); err != nil {
					t.Fatal(err)
				}
			}
			oldRun := strings.Repeat("e", 32)
			evPath := writePostClose(t, tmp, oldRun, tc.state)
			before, _ := os.ReadFile(evPath)

			out := RunClassifyOnly(tmp, "050-S", "050-F", strings.Repeat("b", 40), resolved, true)
			if out.ExitCode != ExitLocked {
				t.Fatalf("want exit 7, got %+v", out)
			}
			after, _ := os.ReadFile(evPath)
			if string(before) != string(after) {
				t.Fatalf("refused supersession must leave the record untouched")
			}
			matches, _ := filepath.Glob(filepath.Join(filepath.Dir(evPath), "*.superseded-*"))
			if len(matches) != 0 {
				t.Fatalf("no backup may be written on refusal, found %v", matches)
			}
		})
	}
}

func TestReplacePreCloseRejectsMalformedSupersedesBeforeWrite(t *testing.T) {
	tmp, _, _ := engineProbeWorkspace(t)
	evPath := writePostClose(t, tmp, strings.Repeat("d", 32), "none")
	rec := readEvidence(t, CascadeCloseOutcome{EvidencePath: &evPath})
	rec["supersedes_run_id"] = "not-32-hex"
	if _, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(evPath)
	if err != nil {
		t.Fatal(err)
	}

	out := RunClassifyOnly(tmp, "050-S", "050-F", strings.Repeat("b", 40), testResolvedBinary(), true)
	if out.ExitCode != ExitLocked {
		t.Fatalf("malformed supersedes_run_id: exit = %d, want %d (%+v)", out.ExitCode, ExitLocked, out)
	}
	after, err := os.ReadFile(evPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("malformed supersedes_run_id must be rejected before evidence replacement")
	}
	if backups, _ := filepath.Glob(filepath.Join(filepath.Dir(evPath), "*.superseded-*")); len(backups) != 0 {
		t.Fatalf("malformed supersedes_run_id must be rejected before backup write: %v", backups)
	}
}

func TestPrewriteCommitGraphUsesReachableCommand(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(context.Background(), "git", args...)
		cmd.Dir = repo
		cmd.Env = append(gates.SanitizedGitEnv(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "-q")
	git("commit", "--allow-empty", "-qm", "seed")
	if err := PrewriteCommitGraph(context.Background(), repo); err != nil {
		t.Fatalf("PrewriteCommitGraph: %v", err)
	}
}

func TestInBranchEvidenceUsesNullMergeSHAAndRejectsDetach(t *testing.T) {
	sha := strings.Repeat("a", 40)
	tmp, qDir, aDir := engineProbeWorkspace(t)
	stubShip(t, qDir, aDir)

	detached := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
		ClosureMode: "in_branch", LastCodeAffectingHead: sha,
		Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60, Detach: true,
	})
	if detached.ExitCode != ExitInput {
		t.Fatalf("in_branch detach: exit = %d, want %d (%+v)", detached.ExitCode, ExitInput, detached)
	}

	originalExec := ExecuteShipSubprocessFunc
	t.Cleanup(func() { ExecuteShipSubprocessFunc = originalExec })
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		if argv[5] != sha {
			t.Errorf("in_branch --sha = %q, want %q", argv[5], sha)
		}
		evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
		if err != nil {
			t.Fatal(err)
		}
		invoking, _, exists, readErr := readVerifiedEvidenceRecord(evPath)
		if readErr != nil || !exists {
			t.Fatalf("invoking read: exists=%v err=%v", exists, readErr)
		}
		assertInBranchEvidence(t, invoking, sha)
		return originalExec(argv, cwd, timeout)
	}

	out := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
		ClosureMode: "in_branch", LastCodeAffectingHead: sha,
		Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60,
	})
	if out.ExitCode != ExitOK {
		t.Fatalf("in_branch attached close: exit = %d (%+v)", out.ExitCode, out)
	}
	assertInBranchEvidence(t, readEvidence(t, out), sha)
}

func assertInBranchEvidence(t *testing.T, rec map[string]any, sha string) {
	t.Helper()
	if rec["closure_mode"] != "in_branch" || rec["last_code_affecting_head"] != sha {
		t.Fatalf("in_branch identity missing: closure_mode=%v last_code_affecting_head=%v", rec["closure_mode"], rec["last_code_affecting_head"])
	}
	merge, present := rec["merge_commit_sha"]
	if !present || merge != nil {
		t.Fatalf("merge_commit_sha must be present JSON null, got %v (present=%v)", merge, present)
	}
}

func TestReplacePreClosePreservesSupersedesAcrossRollbackRecoveryAndFinalize(t *testing.T) {
	legacy := strings.Repeat("c", 32)
	f := newRecoverFixture(t)

	rec := f.record(t)
	rec["supersedes_run_id"] = legacy
	if _, err := WriteEvidenceRecord(f.tmp, "050-S", "050-F", rec); err != nil {
		t.Fatal(err)
	}
	if err := rollbackInvokingEvidence(f.tmp, "050-S", "050-F", f.runID); err != nil {
		t.Fatal(err)
	}
	if got := f.record(t)["supersedes_run_id"]; got != legacy {
		t.Fatalf("rollback supersedes_run_id = %v, want %s", got, legacy)
	}

	rec = f.record(t)
	rec["phase"] = "invoking"
	rec["selected_close_path"] = "cascade"
	rec["classifier_verdict"] = "CASCADE"
	if _, err := WriteEvidenceRecord(f.tmp, "050-S", "050-F", rec); err != nil {
		t.Fatal(err)
	}
	out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
	if !out.Recovered {
		t.Fatalf("recovery failed: %+v", out)
	}
	if got := f.record(t)["supersedes_run_id"]; got != legacy {
		t.Fatalf("recovery supersedes_run_id = %v, want %s", got, legacy)
	}
}

func TestReplacePreCloseRejectsMalformedSupersedesAtAllLockedBoundaries(t *testing.T) {
	malformed := "not-32-hex"
	t.Run("cascade admission and supervisor validation", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		rec := map[string]any{
			"schema_version": 1, "run_id": strings.Repeat("a", 32),
			"shipment_id": "050-S", "feature_id": "050-F", "phase": "pre_close",
			"supersedes_run_id": malformed,
		}
		evPath, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(evPath)
		originalExec := ExecuteShipSubprocessFunc
		spawns := 0
		ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
			spawns++
			return 0, "", "", false
		}
		t.Cleanup(func() { ExecuteShipSubprocessFunc = originalExec })
		out := RunCascadeClose(RunCascadeCloseOptions{
			Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
			Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60,
		})
		if out.ExitCode != ExitLocked || spawns != 0 {
			t.Fatalf("cascade malformed lineage: exit=%d spawns=%d outcome=%+v", out.ExitCode, spawns, out)
		}
		after, _ := os.ReadFile(evPath)
		if string(after) != string(before) {
			t.Fatal("cascade admission rewrote evidence for malformed lineage")
		}

		ws, auth, journal, invoking, resolved := preSpawnFixture(t)
		invoking["supersedes_run_id"] = malformed
		err = ValidateSupervisorPreSpawn(ws, ws, auth, journal, invoking, resolved)
		var pErr *PersistError
		if !errors.As(err, &pErr) || pErr.ExitCode != ExitLocked {
			t.Fatalf("ValidateSupervisorPreSpawn error = %v, want typed ExitLocked", err)
		}
	})

	t.Run("rollback and recovery", func(t *testing.T) {
		f := newRecoverFixture(t)
		rec := f.record(t)
		rec["supersedes_run_id"] = malformed
		if _, err := WriteEvidenceRecord(f.tmp, "050-S", "050-F", rec); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(f.evPath)
		err := rollbackInvokingEvidence(f.tmp, "050-S", "050-F", f.runID)
		var pErr *PersistError
		if !errors.As(err, &pErr) || pErr.ExitCode != ExitLocked {
			t.Fatalf("rollback error = %v, want typed ExitLocked", err)
		}
		after, _ := os.ReadFile(f.evPath)
		if string(after) != string(before) {
			t.Fatal("rollback rewrote evidence for malformed lineage")
		}
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
		if out.ExitCode != ExitLocked {
			t.Fatalf("recovery malformed lineage: exit=%d outcome=%+v", out.ExitCode, out)
		}
		after, _ = os.ReadFile(f.evPath)
		if string(after) != string(before) {
			t.Fatal("recovery rewrote evidence for malformed lineage")
		}
	})
}

func TestCascadeCloseRecordsMutationStateAndCapsStreams(t *testing.T) {
	sha := strings.Repeat("b", 40)
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
	run := func(t *testing.T, tmp string) CascadeCloseOutcome {
		t.Helper()
		return RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60})
	}
	invocation := func(rec map[string]any) map[string]any {
		inv, _ := rec["invocation"].(map[string]any)
		if inv == nil {
			t.Fatalf("invocation missing: %+v", rec)
		}
		return inv
	}

	t.Run("completed", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		rec := readEvidence(t, run(t, tmp))
		if rec["mutation_state"] != "completed" {
			t.Fatalf("mutation_state = %v, want completed", rec["mutation_state"])
		}
	})

	t.Run("none with truncated stderr", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		orig := ExecuteShipSubprocessFunc
		t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
		ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
			return 1, "", strings.Repeat("e", StreamCapBytes+10), false
		}
		out := run(t, tmp)
		if out.ExitCode != ExitInvocationIndeterminate {
			t.Fatalf("want exit 6, got %+v", out)
		}
		rec := readEvidence(t, out)
		if rec["mutation_state"] != "none" {
			t.Fatalf("mutation_state = %v, want none", rec["mutation_state"])
		}
		if invocation(rec)["stderr_truncated"] != true {
			t.Fatalf("invocation.stderr_truncated must be true, got %v", invocation(rec)["stderr_truncated"])
		}
		b, err := os.ReadFile(filepath.Join(*out.JournalPath, "stderr.raw"))
		if err != nil || !strings.HasSuffix(string(b), TruncationMarker) {
			t.Fatalf("stderr.raw must end with the truncation marker (err=%v)", err)
		}
	})

	t.Run("indeterminate when engine mutated then failed", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		inner := ExecuteShipSubprocessFunc
		ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
			_, so, se, to := inner(argv, cwd, timeout)
			return 1, so, se, to
		}
		rec := readEvidence(t, run(t, tmp))
		if rec["mutation_state"] != "indeterminate" {
			t.Fatalf("mutation_state = %v, want indeterminate", rec["mutation_state"])
		}
	})
}

// recoverFixture lays out an invoking record, plus an optional pair lock, for RecoverCascadeClose tests.
type recoverFixture struct {
	tmp, evPath, lockPath, runID string
}

func newRecoverFixture(t *testing.T) recoverFixture {
	t.Helper()
	tmp, _, _ := engineProbeWorkspace(t)
	f := recoverFixture{tmp: tmp, runID: strings.Repeat("a", 32)}
	rec := map[string]any{
		"schema_version": 1, "run_id": f.runID, "shipment_id": "050-S", "feature_id": "050-F",
		"merge_commit_sha": strings.Repeat("b", 40), "phase": "invoking",
		"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
	}
	path, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec)
	if err != nil {
		t.Fatal(err)
	}
	f.evPath = path
	f.lockPath = LockFilePath(tmp, "050-S", "050-F")
	return f
}

// writeLock writes a pair lock owned by pid on host; a non-positive pid is provably dead.
func (f recoverFixture) writeLock(t *testing.T, pid int, host, mode, runID string) []byte {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"run_id":"` + runID + `","shipment_id":"050-S","feature_id":"050-F","owner_pid":` + itoa(pid) + `,"host":"` + host + `","acquired_at":"2026-01-01T00:00:00Z","mode":"` + mode + `"}`)
	if err := os.WriteFile(f.lockPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return body
}

func itoa(n int) string { return strconv.Itoa(n) }

// writeJournal persists a journal with the given state for the fixture's run and returns its directory.
func (f recoverFixture) writeJournal(t *testing.T, mutate func(j *CloseJournal)) string {
	t.Helper()
	j, dir, err := CreateJournal(f.tmp, "050-S", "050-F", strings.Repeat("b", 40), "mutating", 60, nil, []string{"backlogit", "shipment", "ship"})
	if err != nil {
		t.Fatal(err)
	}
	j.RunID = f.runID
	mutate(j)
	if err := SaveJournal(dir, j); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f recoverFixture) record(t *testing.T) map[string]any {
	t.Helper()
	return readEvidence(t, CascadeCloseOutcome{EvidencePath: &f.evPath})
}

func TestRecoverRefusalNeverTouchesTheLock(t *testing.T) {
	cases := map[string]struct {
		pid  int
		host string
		opts RecoverOptions
	}{
		"missing journal without engine-stopped": {pid: 0, host: CurrentHost(), opts: RecoverOptions{}},
		"owner alive":                            {pid: os.Getpid(), host: CurrentHost(), opts: RecoverOptions{ConfirmEngineStopped: true}},
		"owner unprovable without confirmation":  {pid: 4242, host: "some-other-host", opts: RecoverOptions{ConfirmEngineStopped: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newRecoverFixture(t)
			lockBefore := f.writeLock(t, tc.pid, tc.host, "mutating", f.runID)
			evBefore, _ := os.ReadFile(f.evPath)

			out := RecoverCascadeClose(f.tmp, "050-S", "050-F", tc.opts)
			if out.ExitCode != ExitRecoveryRefused {
				t.Fatalf("want exit 10, got %+v", out)
			}
			lockAfter, err := os.ReadFile(f.lockPath)
			if err != nil || string(lockAfter) != string(lockBefore) {
				t.Fatalf("refused recovery must leave the lock byte-identical (err=%v)", err)
			}
			if tomb, _ := filepath.Glob(f.lockPath + ".tombstone.*"); len(tomb) != 0 {
				t.Fatalf("refused recovery must not tombstone the lock: %v", tomb)
			}
			if evAfter, _ := os.ReadFile(f.evPath); string(evAfter) != string(evBefore) {
				t.Fatalf("refused recovery must not write evidence")
			}
		})
	}
}

func assertUnobservedInvocation(t *testing.T, rec map[string]any) {
	t.Helper()
	inv, _ := rec["invocation"].(map[string]any)
	if inv == nil {
		t.Fatalf("invocation missing: %+v", rec)
	}
	for _, k := range []string{"finished_at", "exit_code", "timed_out"} {
		if v, present := inv[k]; !present || v != nil {
			t.Fatalf("invocation.%s must be explicit null when unobserved, got %v (present=%v)", k, v, present)
		}
	}
	facts := rec["recovery"].(map[string]any)["facts"].(map[string]any)
	for _, k := range []string{"finished_at", "exit_code"} {
		if facts[k] != "unknown" {
			t.Fatalf("recovery.facts.%s = %v, want \"unknown\"", k, facts[k])
		}
	}
}

func TestRecoverPostconditionsOnlyRecordsHonestFactsAndCleansLock(t *testing.T) {
	f := newRecoverFixture(t)
	f.writeLock(t, 0, CurrentHost(), "mutating", f.runID)

	out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
	if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "postconditions_only" {
		t.Fatalf("want recovered postconditions_only, got %+v", out)
	}
	if out.EngineVerdict == nil || *out.EngineVerdict != "VERIFIED" {
		t.Fatalf("engine verdict must come from the invoking record, got %+v", out.EngineVerdict)
	}
	rec := f.record(t)
	if rec["phase"] != "post_close" {
		t.Fatalf("phase = %v, want post_close", rec["phase"])
	}
	assertUnobservedInvocation(t, rec)
	if rec["recovery"].(map[string]any)["mode"] != "postconditions_only" {
		t.Fatalf("recovery.mode = %v", rec["recovery"].(map[string]any)["mode"])
	}
	if rec["mutation_state"] != "indeterminate" {
		t.Fatalf("recovered record must not claim mutation_state none, got %v", rec["mutation_state"])
	}
	if _, err := os.Stat(f.lockPath); !os.IsNotExist(err) {
		t.Fatalf("no lock may remain after recovery (stat err=%v)", err)
	}
}

func TestRecoverDoesNotFinalizeNativeCloseWithUnverifiedDispositions(t *testing.T) {
	f := newRecoverFixture(t)
	rec := f.record(t)
	rec["linked_disposition_pending"] = true
	if _, err := WriteEvidenceRecord(f.tmp, "050-S", "050-F", rec); err != nil {
		t.Fatal(err)
	}
	original := f.record(t)
	for _, dryRun := range []bool{true, false} {
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{
			DryRun: dryRun, ConfirmEngineStopped: true,
		})
		if out.ExitCode != ExitRecoveryRefused || out.Recovered || !strings.Contains(out.Message, "linked deliberation disposition") {
			t.Fatalf("recovery inferred completion from shipment archival: %+v", out)
		}
		if after := f.record(t); after["phase"] != original["phase"] || after["linked_disposition_pending"] != true {
			t.Fatalf("recovery changed pending evidence: %+v", after)
		}
	}
}

func TestRecoverWithoutPriorLockLeavesNoLock(t *testing.T) {
	f := newRecoverFixture(t)
	out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
	if !out.Recovered {
		t.Fatalf("want recovered, got %+v", out)
	}
	if _, err := os.Stat(f.lockPath); !os.IsNotExist(err) {
		t.Fatalf("recovery lock must be released (stat err=%v)", err)
	}
}

func TestRecoverJournalModes(t *testing.T) {
	t.Run("complete journal records concrete facts", func(t *testing.T) {
		f := newRecoverFixture(t)
		exit := ExitPostconditionFailed
		f.writeJournal(t, func(j *CloseJournal) {
			j.State = "failed"
			j.StartedAtUTC = "2026-01-01T00:00:00.000000Z"
			j.FinishedAtUTC = "2026-01-01T00:01:00.000000Z"
			j.ExitCode = &exit
		})
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_complete" {
			t.Fatalf("want journal_complete, got %+v", out)
		}
		inv := f.record(t)["invocation"].(map[string]any)
		if inv["finished_at"] != "2026-01-01T00:01:00.000000Z" || inv["exit_code"] != float64(exit) {
			t.Fatalf("complete journal must supply concrete facts, got %+v", inv)
		}
	})

	t.Run("partial journal records unknown facts", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.writeJournal(t, func(j *CloseJournal) {
			j.State = "spawned"
			j.StartedAtUTC = "2026-01-01T00:00:00.000000Z"
		})
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_partial" {
			t.Fatalf("want journal_partial, got %+v", out)
		}
		rec := f.record(t)
		assertUnobservedInvocation(t, rec)
		if rec["invocation"].(map[string]any)["started_at"] != "2026-01-01T00:00:00.000000Z" {
			t.Fatalf("journal started_at must be preserved, got %+v", rec["invocation"])
		}
	})

	t.Run("truncated stderr downgrades a complete journal", func(t *testing.T) {
		f := newRecoverFixture(t)
		exit := ExitInvocationIndeterminate
		dir := f.writeJournal(t, func(j *CloseJournal) {
			j.State = "failed"
			j.FinishedAtUTC = "2026-01-01T00:01:00.000000Z"
			j.ExitCode = &exit
		})
		if err := os.WriteFile(filepath.Join(dir, "stderr.raw"), []byte("boom"+TruncationMarker), 0o600); err != nil {
			t.Fatal(err)
		}
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_partial" {
			t.Fatalf("want downgrade to journal_partial, got %+v", out)
		}
		rec := f.record(t)
		assertUnobservedInvocation(t, rec)
		if rec["recovery"].(map[string]any)["facts"].(map[string]any)["stderr_truncated"] != true {
			t.Fatalf("recovery.facts.stderr_truncated must be true, got %+v", rec["recovery"])
		}
	})

	t.Run("truncated stdout downgrades a complete journal", func(t *testing.T) {
		f := newRecoverFixture(t)
		exit := ExitInvocationIndeterminate
		dir := f.writeJournal(t, func(j *CloseJournal) {
			j.State = "failed"
			j.FinishedAtUTC = "2026-01-01T00:01:00.000000Z"
			j.ExitCode = &exit
		})
		if err := os.WriteFile(filepath.Join(dir, "stdout.raw"), []byte("out"+TruncationMarker), 0o600); err != nil {
			t.Fatal(err)
		}
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_partial" {
			t.Fatalf("want downgrade to journal_partial, got %+v", out)
		}
		rec := f.record(t)
		assertUnobservedInvocation(t, rec)
		facts := rec["recovery"].(map[string]any)["facts"].(map[string]any)
		if facts["stdout_truncated"] != true {
			t.Fatalf("recovery.facts.stdout_truncated must be true, got %+v", rec["recovery"])
		}
		if _, present := facts["stderr_truncated"]; present {
			t.Fatalf("stderr_truncated must be absent when only stdout was truncated, got %+v", facts)
		}
	})

	completeJournal := func(t *testing.T, f recoverFixture) string {
		t.Helper()
		exit := ExitInvocationIndeterminate
		return f.writeJournal(t, func(j *CloseJournal) {
			j.State = "failed"
			j.FinishedAtUTC = "2026-01-01T00:01:00.000000Z"
			j.ExitCode = &exit
		})
	}

	assertUntrusted := func(t *testing.T, f recoverFixture, out CascadeCloseOutcome, stream string) {
		t.Helper()
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_partial" {
			t.Fatalf("want downgrade to journal_partial, got %+v", out)
		}
		facts := f.record(t)["recovery"].(map[string]any)["facts"].(map[string]any)
		if facts[stream+"_untrusted"] != true {
			t.Fatalf("recovery.facts.%s_untrusted must be true, got %+v", stream, facts)
		}
		if _, present := facts[stream+"_truncated"]; present {
			t.Fatalf("%s_truncated must be absent for an untrusted stream, got %+v", stream, facts)
		}
	}

	for _, stream := range []string{"stdout", "stderr"} {
		t.Run("symlinked "+stream+" is untrusted and never followed", func(t *testing.T) {
			f := newRecoverFixture(t)
			dir := completeJournal(t, f)
			outside := filepath.Join(t.TempDir(), "outside.raw")
			if err := os.WriteFile(outside, []byte("secret"+TruncationMarker), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(dir, stream+".raw")); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
			assertUntrusted(t, f, out, stream)
		})

		t.Run("non-regular "+stream+" is untrusted without hanging", func(t *testing.T) {
			f := newRecoverFixture(t)
			dir := completeJournal(t, f)
			if err := os.Mkdir(filepath.Join(dir, stream+".raw"), 0o755); err != nil {
				t.Fatal(err)
			}
			done := make(chan CascadeCloseOutcome, 1)
			go func() { done <- RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{}) }()
			select {
			case out := <-done:
				assertUntrusted(t, f, out, stream)
			case <-time.After(30 * time.Second):
				t.Fatal("recovery hung on a non-regular stream")
			}
		})
	}

	t.Run("regular untruncated streams stay complete", func(t *testing.T) {
		f := newRecoverFixture(t)
		dir := completeJournal(t, f)
		for _, name := range []string{"stdout.raw", "stderr.raw"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("ok"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if !out.Recovered || out.RecoveryMode == nil || *out.RecoveryMode != "journal_complete" {
			t.Fatalf("want journal_complete, got %+v", out)
		}
		facts := f.record(t)["recovery"].(map[string]any)["facts"].(map[string]any)
		for _, k := range []string{"stdout_untrusted", "stderr_untrusted", "stdout_truncated", "stderr_truncated"} {
			if _, present := facts[k]; present {
				t.Fatalf("fact %s must be absent for healthy streams, got %+v", k, facts)
			}
		}
	})
}

func TestRecoverRefusesTornLockWithoutOwnerDeadConfirmation(t *testing.T) {
	f := newRecoverFixture(t)
	if err := os.MkdirAll(filepath.Dir(f.lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	lockBefore := []byte(`{"run_id": "torn`)
	if err := os.WriteFile(f.lockPath, lockBefore, 0o600); err != nil {
		t.Fatal(err)
	}
	evBefore, _ := os.ReadFile(f.evPath)

	out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
	if out.ExitCode != ExitRecoveryRefused || out.Recovered {
		t.Fatalf("torn lock without --confirm-owner-dead must refuse with exit 10, got %+v", out)
	}
	if lockAfter, err := os.ReadFile(f.lockPath); err != nil || string(lockAfter) != string(lockBefore) {
		t.Fatalf("refused recovery must leave the torn lock untouched (err=%v)", err)
	}
	if tomb, _ := filepath.Glob(f.lockPath + ".tombstone.*"); len(tomb) != 0 {
		t.Fatalf("refused recovery must not tombstone the lock: %v", tomb)
	}
	if evAfter, _ := os.ReadFile(f.evPath); string(evAfter) != string(evBefore) {
		t.Fatalf("refused recovery must not write evidence")
	}

	out = RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true, ConfirmOwnerDead: true})
	if !out.Recovered {
		t.Fatalf("--confirm-owner-dead must allow recovery of a torn lock, got %+v", out)
	}
}

func TestRecoverCleansOrphanedRecoveryLock(t *testing.T) {
	t.Run("provably dead recovery owner", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.writePostCloseOver(t)
		f.writeLock(t, 0, CurrentHost(), "recover", f.runID)
		out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
		if _, err := os.Stat(f.lockPath); !os.IsNotExist(err) {
			t.Fatalf("orphaned recovery lock must be removed (stat err=%v, out=%+v)", err, out)
		}
		if out.Action == nil || *out.Action != "cleanup_recovery_lock" || out.Recovered {
			t.Fatalf("want cleanup_recovery_lock without re-recovering, got %+v", out)
		}
	})

	t.Run("live owner or non-recovery lock is kept", func(t *testing.T) {
		for name, tc := range map[string]struct {
			pid  int
			mode string
		}{"alive recovery owner": {os.Getpid(), "recover"}, "mutating lock": {0, "mutating"}} {
			t.Run(name, func(t *testing.T) {
				f := newRecoverFixture(t)
				f.writePostCloseOver(t)
				before := f.writeLock(t, tc.pid, CurrentHost(), tc.mode, f.runID)
				out := RecoverCascadeClose(f.tmp, "050-S", "050-F", RecoverOptions{})
				if out.ExitCode != ExitRecoveryRefused {
					t.Fatalf("want exit 10, got %+v", out)
				}
				if after, err := os.ReadFile(f.lockPath); err != nil || string(after) != string(before) {
					t.Fatalf("lock must be untouched (err=%v)", err)
				}
			})
		}
	})
}

// writePostCloseOver replaces the invoking record with a recovered post_close record.
func (f recoverFixture) writePostCloseOver(t *testing.T) {
	t.Helper()
	rec := map[string]any{
		"schema_version": 1, "run_id": f.runID, "shipment_id": "050-S", "feature_id": "050-F",
		"phase": "post_close", "post_close": map[string]any{"postcondition_verdict": "fail"},
	}
	if _, err := WriteEvidenceRecord(f.tmp, "050-S", "050-F", rec); err != nil {
		t.Fatal(err)
	}
}

// --- 223.004-T (883C5ABE): deriveMutationState shipment-record digest check ---

// failedBundle is the evidence bundle of a failed (non-timeout, rc=1) run whose shipment is still in queue/ with
// byte-identical members, carrying the given shipment record digests.
func failedBundle(pre, post string) gates.CascadeEvidenceBundle {
	snap := gates.MemberEvidenceSnapshot{ItemID: "050.001-T", Location: "archive", Status: "archived", SHA256: strings.Repeat("d", 64)}
	return gates.CascadeEvidenceBundle{
		PostShipmentLocation: "queue",
		PreMemberSnapshots:   []gates.MemberEvidenceSnapshot{snap},
		PostMemberSnapshots:  []gates.MemberEvidenceSnapshot{snap},
		PreShipmentSHA256:    pre,
		PostShipmentSHA256:   post,
	}
}

func TestDeriveMutationStateDetectsInPlaceShipmentEdit(t *testing.T) {
	got := deriveMutationState(ExitInvocationIndeterminate, 1, false, failedBundle(strings.Repeat("a", 64), strings.Repeat("b", 64)))
	if got != "indeterminate" {
		t.Errorf("a shipment record whose digest changed in place is not provably unmutated; mutation_state = %q, want indeterminate", got)
	}
}

func TestDeriveMutationStateIndeterminateWhenPreShipmentDigestMissing(t *testing.T) {
	for name, b := range map[string]gates.CascadeEvidenceBundle{
		"pre and post empty":  failedBundle("", ""),
		"pre empty, post set": failedBundle("", strings.Repeat("b", 64)),
	} {
		if got := deriveMutationState(ExitInvocationIndeterminate, 1, false, b); got != "indeterminate" {
			t.Errorf("%s: without a pre-run shipment digest nothing proves the shipment unmutated; mutation_state = %q, want indeterminate", name, got)
		}
	}
}

// TestDeriveMutationStateKeepsNoneAndCompletedCharacterization pins the outcomes the digest check must not change.
func TestDeriveMutationStateKeepsNoneAndCompletedCharacterization(t *testing.T) {
	same := strings.Repeat("a", 64)
	if got := deriveMutationState(ExitInvocationIndeterminate, 1, false, failedBundle(same, same)); got != "none" {
		t.Errorf("an unchanged shipment digest on a clean failed run must stay none, got %q", got)
	}
	if got := deriveMutationState(ExitOK, 0, false, failedBundle("", "")); got != "completed" {
		t.Errorf("a successful run must stay completed regardless of digests, got %q", got)
	}
	if got := deriveMutationState(ExitInvocationIndeterminate, 124, true, failedBundle(same, same)); got != "indeterminate" {
		t.Errorf("a timed-out run must stay indeterminate, got %q", got)
	}
}

func TestCascadeCloseRecordsInPlaceShipmentEditAsIndeterminate(t *testing.T) {
	tmp, qDir, _ := engineProbeWorkspace(t)
	shipPath := filepath.Join(qDir, "050-S.md")
	orig := ExecuteShipSubprocessFunc
	t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
	ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
		// The engine edits the shipment record in place (still in queue/, members untouched), then fails.
		raw, err := os.ReadFile(shipPath)
		if err != nil {
			t.Error(err)
			return 1, "", "", false
		}
		_ = os.WriteFile(shipPath, append(raw, []byte("Edited in place by a failing engine run.\n")...), 0o644)
		return 1, "", "engine failed after editing the shipment", false
	}

	out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
	if out.ExitCode != ExitInvocationIndeterminate {
		t.Fatalf("harness precondition: want exit %d, got %+v", ExitInvocationIndeterminate, out)
	}
	if rec := readEvidence(t, out); rec["mutation_state"] != "indeterminate" {
		t.Errorf("an in-place shipment edit must be recorded mutation_state=indeterminate, got %v", rec["mutation_state"])
	}
}

func TestCascadeCloseEvidenceBundleRecordsShipmentDigests(t *testing.T) {
	tmp, qDir, _ := engineProbeWorkspace(t)
	raw, err := os.ReadFile(filepath.Join(qDir, "050-S.md"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	want := hex.EncodeToString(sum[:])
	orig := ExecuteShipSubprocessFunc
	t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
	ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
		return 1, "", "engine failed without touching the shipment", false
	}

	out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
	rec := readEvidence(t, out)
	postClose, _ := rec["post_close"].(map[string]any)
	bundle, _ := postClose["bundle"].(map[string]any)
	if bundle["pre_shipment_sha256"] != want || bundle["post_shipment_sha256"] != want {
		t.Errorf("the post_close bundle must record the shipment digest %s before and after the ship child, got pre=%v post=%v", want, bundle["pre_shipment_sha256"], bundle["post_shipment_sha256"])
	}
	if rec["mutation_state"] != "none" {
		t.Errorf("an untouched shipment on a failed run must stay mutation_state=none, got %v", rec["mutation_state"])
	}
}
