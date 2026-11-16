package shipmentclose

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Review-fix coverage for the detached supervisor: startup-failure cleanup, authorization/lock re-verification,
// the INV-12 gate, never_started cause reporting, and pair-lock release.

// waitLockHandedOff waits for the parent to hand the pair lock to the supervisor, so a gated in-process supervisor
// opened afterwards does not race the lock rewrite.
func waitLockHandedOff(t *testing.T, h *detachHarness) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if lock, _, _ := ObservePairLock(h.ws, "050-S", "050-F"); lock != nil && lock.OwnerPID == h.helperPID {
			return
		}
		if time.Now().After(deadline) {
			failf(t, "the parent never handed the pair lock to the supervisor")
		}
	}
}

func TestTerminateSupervisorKillsThroughRegisteredHandle(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSupervisorHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnvKey+"=sleep")
	if err := cmd.Start(); err != nil {
		t.Fatalf("harness defect: cannot start helper process: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	pid := cmd.Process.Pid
	trackSupervisorProcess(cmd)
	if supervisorProcessHandle(pid) != cmd.Process {
		failf(t, "the spawned supervisor's handle must be registered by PID")
	}
	if !terminateSupervisor(pid) {
		failf(t, "a killed and reaped supervisor must be reported as confirmed gone")
	}
	if IsProcessAlive(pid) {
		errf(t, "the supervisor must be dead after terminateSupervisor")
	}
	if supervisorProcessHandle(pid) != nil {
		errf(t, "the handle must be unregistered once the child is reaped")
	}
}

func TestTerminateSupervisorGuardsUnkillablePIDs(t *testing.T) {
	if terminateSupervisor(os.Getpid()) {
		errf(t, "the calling process can never be confirmed gone by killing it")
	}
	if terminateSupervisor(1) {
		errf(t, "PID 1 must never be signalled or reported gone")
	}
	if !terminateSupervisor(0) {
		errf(t, "no supervisor PID means nothing is running")
	}
}

func TestFailDetachedStartupLeavesRunForOperatorWhenSupervisorNotConfirmedDead(t *testing.T) {
	h := newDetachHarness(t, detachConfig{ackTimeout: 300 * time.Millisecond})
	// A "supervisor" that is the calling process can never be confirmed terminated.
	DetachSupervisorSpawner = func(workspace, shipmentID, featureID, runID string) (int, error) {
		h.spawnCount.Add(1)
		return os.Getpid(), nil
	}
	h.startParent(h.options())
	out := h.waitResult(15*time.Second, "the parent must give up after DefaultSupervisorAckTimeout")
	if out.ExitCode != ExitLocked {
		errf(t, "exit = %d, want %d (ExitLocked: left for operator recovery): %s", out.ExitCode, ExitLocked, out.Message)
	}
	expectField(t, "phase_written", out.PhaseWritten, "invoking")
	if out.RecoveryAvailable == nil || !*out.RecoveryAvailable {
		errf(t, "recovery_available = %v, want true", derefBool(out.RecoveryAvailable))
	}
	if got := h.evidencePhase(); got != "invoking" {
		errf(t, "evidence phase = %q, want invoking (no rollback while the supervisor may still run)", got)
	}
	if _, locked, _ := ObservePairLock(h.ws, "050-S", "050-F"); !locked {
		errf(t, "the pair lock must stay in place")
	}
	if fileExists(filepath.Join(h.jDir(), ExitFileName)) {
		errf(t, "never_started must not be recorded for a supervisor that is not confirmed gone")
	}
	if fileExists(filepath.Join(h.jDir(), AuthorizeFileName)) {
		errf(t, "authorize.json must be revoked so a late supervisor cannot proceed")
	}
}

func TestSupervisorReverifiesAuthorizationAndLockBeforeAck(t *testing.T) {
	cases := []struct {
		name   string
		tamper func(t *testing.T, h *detachHarness)
		want   string
	}{
		{"authorization revoked", func(t *testing.T, h *detachHarness) {
			if err := os.Remove(filepath.Join(h.jDir(), AuthorizeFileName)); err != nil {
				t.Fatal(err)
			}
		}, "authorize.json is no longer readable"},
		{"lock taken by another owner", func(t *testing.T, h *detachHarness) {
			lock, _, err := ObservePairLock(h.ws, "050-S", "050-F")
			if err != nil || lock == nil {
				t.Fatalf("lock unreadable: %v", err)
			}
			lock.OwnerPID += 1000
			b, _ := json.Marshal(lock)
			if err := AtomicWriteBytes(lock.Path, b); err != nil {
				t.Fatal(err)
			}
		}, "owner PID"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newDetachHarness(t, detachConfig{runSupervisor: true, gateSupervisor: true})
			// The supervisor reads its working directory after loading the authorization and attaching the lock.
			SupervisorGetwdFunc = func() (string, error) {
				c.tamper(t, h)
				return h.ws, nil
			}
			h.startParent(h.options())
			h.waitSpawn()
			waitLockHandedOff(t, h)
			h.openSupervisor()
			sup := h.waitSupervisor(10 * time.Second)
			if sup.ExitCode != ExitLocked || !strings.Contains(sup.Message, c.want) {
				errf(t, "supervisor outcome = %d %q, want exit %d naming %q", sup.ExitCode, sup.Message, ExitLocked, c.want)
			}
			if fileExists(filepath.Join(h.jDir(), AckFileName)) {
				errf(t, "no ack.json may be written once the authorization or lock was lost")
			}
			out := h.waitResult(15*time.Second, "the parent must stop waiting for a supervisor that refused the run")
			if out.ExitCode != ExitInput || !strings.Contains(out.Message, c.want) {
				errf(t, "parent outcome = %d %q, want never_started carrying the cause %q", out.ExitCode, out.Message, c.want)
			}
			if n := h.execs.Load(); n != 0 {
				errf(t, "the ship child must not run (execs=%d)", n)
			}
		})
	}
}

func TestSupervisorRefusesCorruptLinkedDeliberationAndRecordsCause(t *testing.T) {
	h := newDetachHarness(t, detachConfig{runSupervisor: true, gateSupervisor: true})
	qDir := filepath.Join(h.ws, ".backlogit", "queue")
	aDir := filepath.Join(h.ws, ".backlogit", "archive")
	member := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  source_deliberation_id: 100-DL\n---\nBody\n"
	cleanDL := "---\nid: 100-DL\nartifact_type: deliberation\nstatus: Completed\n---\nDL\n"
	for path, body := range map[string]string{filepath.Join(aDir, "050.001-T.md"): member, filepath.Join(qDir, "100-DL.md"): cleanDL} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.startParent(h.options())
	h.waitSpawn()
	waitLockHandedOff(t, h)
	// The deliberation turns corrupt after the parent's own INV-12 gate passed.
	breakLinkedDeliberation(t, "corrupt", qDir, aDir)
	h.openSupervisor()

	sup := h.waitSupervisor(10 * time.Second)
	if sup.ExitCode != ExitRevalidationDrift || !strings.Contains(sup.Message, "100-DL") {
		errf(t, "supervisor outcome = %d %q, want exit %d naming 100-DL", sup.ExitCode, sup.Message, ExitRevalidationDrift)
	}
	out := h.waitResult(15*time.Second, "the parent must report the refused run")
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "100-DL") || !strings.HasSuffix(out.Message, neverStartedMessage) {
		errf(t, "parent outcome = %d %q, want never_started carrying the INV-12 cause naming 100-DL", out.ExitCode, out.Message)
	}
	if got := h.evidencePhase(); got != "pre_close" {
		errf(t, "evidence phase = %q, want pre_close", got)
	}
	if n := h.execs.Load(); n != 0 {
		errf(t, "the ship child must not run for a corrupt linked deliberation (execs=%d)", n)
	}
	if fileExists(filepath.Join(h.jDir(), AckFileName)) {
		errf(t, "no ack.json may be written for a refused run")
	}
	poll := PollCascadeClose(h.ws, "050-S", "050-F", 0)
	if poll.ExitCode != ExitInput || !strings.Contains(poll.Message, "100-DL") {
		errf(t, "poll = %d %q, want never_started carrying the cause", poll.ExitCode, poll.Message)
	}
}

func TestRecordNeverStartedKeepsInvokingWhenEvidenceRollbackFails(t *testing.T) {
	tmp, _, _ := engineProbeWorkspace(t)
	evPath := writeEvidenceFixture(t, tmp, "invoking", map[string]any{"pre_close": map[string]any{}})
	dir := writeJournalFixture(t, tmp, func(j *CloseJournal) { j.RunID = strings.Repeat("e", 32) })
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}

	out := recordNeverStarted(tmp, j, evPath, dir, "VERIFIED", "cause X")
	if out.ExitCode != ExitInput {
		errf(t, "exit = %d, want %d", out.ExitCode, ExitInput)
	}
	expectField(t, "phase_written", out.PhaseWritten, "invoking")
	if out.RecoveryAvailable == nil || !*out.RecoveryAvailable {
		errf(t, "recovery_available = %v, want true while the evidence still reads invoking", derefBool(out.RecoveryAvailable))
	}
	if !strings.Contains(strings.Join(out.Failures, "|"), "evidence rollback") {
		errf(t, "failures = %v, want the rollback error noted", out.Failures)
	}
	if got, _ := loadEvidenceRecordMap(evPath)["phase"].(string); got != "invoking" {
		errf(t, "evidence phase = %q, want invoking (the rollback was refused)", got)
	}
	if saved, err := LoadJournal(dir); err != nil || saved.PhaseWritten != "invoking" {
		errf(t, "journal phase_written = %v (%v), want invoking", saved, err)
	}
	var exitRec ExitRecord
	readJSONFile(t, filepath.Join(dir, ExitFileName), &exitRec)
	if exitRec.PhaseWritten != "invoking" {
		errf(t, "exit.json phase_written = %q, want invoking", exitRec.PhaseWritten)
	}

	poll := PollCascadeClose(tmp, "050-S", "050-F", 0)
	expectField(t, "poll phase_written", poll.PhaseWritten, "invoking")
	if !strings.Contains(poll.Message, "cause X") || poll.RecoveryAvailable == nil || !*poll.RecoveryAvailable {
		errf(t, "poll = %q recovery=%v, want the cause carried and recovery available", poll.Message, derefBool(poll.RecoveryAvailable))
	}
}

// foreignRunLock acquires a pair lock for runA, then rewrites the file so it belongs to a different run.
func foreignRunLock(t *testing.T) *PairLock {
	t.Helper()
	lock, err := AcquirePairLock(t.TempDir(), "050-S", "050-F", strings.Repeat("a", 32), "detach")
	if err != nil {
		t.Fatal(err)
	}
	foreign := *lock
	foreign.RunID = strings.Repeat("f", 32)
	b, err := json.Marshal(&foreign)
	if err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteBytes(lock.Path, b); err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestPairLockReleaseKeepsLockHeldByAnotherRun(t *testing.T) {
	lock := foreignRunLock(t)
	lock.Release()
	raw, err := os.ReadFile(lock.Path)
	if err != nil || !strings.Contains(string(raw), strings.Repeat("f", 32)) {
		errf(t, "Release must leave a lock owned by another run in place, got %q (%v)", raw, err)
	}
}

func TestPairLockReclaimAndReleaseRefusesLockHeldByAnotherRun(t *testing.T) {
	lock := foreignRunLock(t)
	if err := lock.ReclaimAndRelease(); !errors.Is(err, ErrLockHandoffRunMismatch) {
		errf(t, "ReclaimAndRelease err = %v, want %v", err, ErrLockHandoffRunMismatch)
	}
	if !fileExists(lock.Path) {
		errf(t, "ReclaimAndRelease must leave a lock owned by another run in place")
	}
}

func TestFailDetachedStartupLeavesRunForOperatorWhenAckedSupervisorWasTerminated(t *testing.T) {
	h := newDetachHarness(t, detachConfig{})
	// The supervisor acknowledges, then the parent's hand-off fails (the lock turned foreign), so the parent
	// terminates a supervisor whose ship child may already be running.
	SupervisorBeforeHandOffHook = func() {
		var auth AuthorizeRecord
		readJSONFile(t, filepath.Join(h.jDir(), AuthorizeFileName), &auth)
		ack, _ := json.Marshal(AckRecord{RunID: auth.RunID, Nonce: auth.Nonce})
		if err := AtomicWriteBytes(filepath.Join(h.jDir(), AckFileName), ack); err != nil {
			t.Errorf("cannot write ack.json: %v", err)
		}
		lock, _, err := ObservePairLock(h.ws, "050-S", "050-F")
		if err != nil || lock == nil {
			t.Errorf("lock unreadable: %v", err)
			return
		}
		lock.RunID = strings.Repeat("f", 32)
		b, _ := json.Marshal(lock)
		if err := AtomicWriteBytes(lock.Path, b); err != nil {
			t.Errorf("cannot rewrite the lock: %v", err)
		}
	}
	h.startParent(h.options())
	out := h.waitResult(15*time.Second, "the parent must stop after the failed hand-off")
	if out.ExitCode != ExitLocked {
		errf(t, "exit = %d, want %d (ExitLocked): %s", out.ExitCode, ExitLocked, out.Message)
	}
	if out.RecoveryAvailable == nil || !*out.RecoveryAvailable {
		errf(t, "recovery_available = %v, want true", derefBool(out.RecoveryAvailable))
	}
	if !strings.Contains(out.Message, "acknowledged the run but was terminated") {
		errf(t, "message = %q, want the acknowledged-then-terminated cause", out.Message)
	}
	if got := h.evidencePhase(); got != "invoking" {
		errf(t, "evidence phase = %q, want invoking (no rollback)", got)
	}
	if !fileExists(LockFilePath(h.ws, "050-S", "050-F")) {
		errf(t, "the pair lock must stay in place")
	}
	if fileExists(filepath.Join(h.jDir(), ExitFileName)) {
		errf(t, "never_started must not be recorded for an acknowledged supervisor")
	}
}

func TestPairLockReleaseRetriesTransientRemoveFailure(t *testing.T) {
	ws := t.TempDir()
	lock, err := AcquirePairLock(ws, "050-S", "050-F", strings.Repeat("a", 32), "detach")
	if err != nil {
		t.Fatal(err)
	}
	// On Windows an open handle makes os.Remove fail until it is closed.
	f, err := os.Open(lock.Path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = f.Close()
	}()
	lock.Release()
	if fileExists(lock.Path) {
		errf(t, "Release must retry a transient remove failure until the lock file is gone")
	}
}

func TestCloseJournalAndEvidenceProducersEmitCanonicalLFWithoutMutatingRawStreams(t *testing.T) {
	const marker = "237.009-T:TestCloseJournalAndEvidenceProducersEmitCanonicalLFWithoutMutatingRawStreams"

	assertCanonicalLFJSON := func(t *testing.T, p string) {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: read %s: %v", marker, p, err)
		}
		if len(b) == 0 || b[len(b)-1] != '\n' {
			t.Fatalf("%s: %s missing trailing LF", marker, p)
		}
		if len(b) >= 2 && b[len(b)-2] == '\n' {
			t.Fatalf("%s: %s has duplicate trailing LF", marker, p)
		}
		if strings.Contains(string(b), "\r") {
			t.Fatalf("%s: %s contains CR bytes", marker, p)
		}
		if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
			t.Fatalf("%s: %s contains UTF-8 BOM", marker, p)
		}
	}

	ws := t.TempDir()
	jDir := JournalDir(ws, "050-S", "050-F")
	if err := os.MkdirAll(jDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// NormalizeCloseJSONBytes strips BOM, CRLF, lone CR, and duplicate trailing newlines.
	rawIn := []byte("\xef\xbb\xbf{\"a\":\"x\"}\r\n\r\n")
	norm := NormalizeCloseJSONBytes(filepath.Join(jDir, "meta.json"), rawIn)
	if string(norm) != "{\"a\":\"x\"}\n" {
		t.Fatalf("%s: NormalizeCloseJSONBytes = %q, want single-LF normalized JSON", marker, norm)
	}

	// SaveJournal writes canonical LF meta.json and outcome.json.
	rc := 0
	j := &CloseJournal{
		SchemaVersion: 1,
		RunID:         strings.Repeat("a", 32),
		ShipmentID:    "050-S",
		FeatureID:     "050-F",
		State:         "complete",
		ExitCode:      &rc,
		Outcome:       "shipped",
		Failures:      []string{"line1\r\nline2\rline3"},
	}
	if err := SaveJournal(jDir, j); err != nil {
		t.Fatalf("%s: SaveJournal failed: %v", marker, err)
	}
	assertCanonicalLFJSON(t, filepath.Join(jDir, "meta.json"))
	assertCanonicalLFJSON(t, filepath.Join(jDir, "outcome.json"))

	// Handshake records write canonical LF authorize.json and exit.json.
	if err := WriteAuthorizeRecord(jDir, AuthorizeRecord{
		SchemaVersion: 1,
		RunID:         j.RunID,
		Nonce:         strings.Repeat("b", 32),
		ParentPID:     os.Getpid(),
		ShipmentID:    "050-S",
		FeatureID:     "050-F",
		IssuedAtUTC:   UTCNow(),
		ExpiresAtUTC:  UTCNow(),
	}); err != nil {
		t.Fatalf("%s: WriteAuthorizeRecord failed: %v", marker, err)
	}
	assertCanonicalLFJSON(t, filepath.Join(jDir, AuthorizeFileName))

	if err := WriteExitRecord(jDir, "complete", 0, "post_close", nil); err != nil {
		t.Fatalf("%s: WriteExitRecord failed: %v", marker, err)
	}
	assertCanonicalLFJSON(t, filepath.Join(jDir, ExitFileName))

	// WriteCappedStream preserves raw bytes (BOM + CRLF + no trailing LF) without mutation.
	rawContent := "\xef\xbb\xbfraw\r\nstream\rno-eof"
	if _, err := WriteCappedStream(filepath.Join(jDir, "stdout.raw"), rawContent); err != nil {
		t.Fatalf("%s: WriteCappedStream stdout failed: %v", marker, err)
	}
	gotRaw, err := os.ReadFile(filepath.Join(jDir, "stdout.raw"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotRaw) != rawContent {
		t.Fatalf("%s: stdout.raw mutated: got %q, want %q", marker, gotRaw, rawContent)
	}

	// WriteEvidenceRecord enforces MaxPreCloseEvidenceJSONBytes on pre_close/invoking, and MaxEvidenceJSONBytes overall.
	tooBigPre := map[string]any{
		"schema_version": 1,
		"shipment_id":    "050-S",
		"feature_id":     "050-F",
		"phase":          "invoking",
		"pad":            strings.Repeat("p", MaxPreCloseEvidenceJSONBytes+1024),
	}
	if _, err := WriteEvidenceRecord(ws, "050-S", "050-F", tooBigPre); err == nil {
		t.Fatalf("%s: expected error for >2MiB invoking evidence record", marker)
	}

	nearLimitInvoking := map[string]any{
		"schema_version": 1,
		"shipment_id":    "050-S",
		"feature_id":     "050-F",
		"phase":          "invoking",
		"pad":            strings.Repeat("q", MaxPreCloseEvidenceJSONBytes-4096),
	}
	evPath, err := WriteEvidenceRecord(ws, "050-S", "050-F", nearLimitInvoking)
	if err != nil {
		t.Fatalf("%s: near-2MiB invoking record failed: %v", marker, err)
	}
	assertCanonicalLFJSON(t, evPath)

	// Finalizing to post_close on top of near-2MiB invoking payload succeeds within 4MiB, while >4MiB fails.
	nearLimitInvoking["phase"] = "post_close"
	nearLimitInvoking["post_close"] = map[string]any{"postcondition_verdict": "pass"}
	if _, err := WriteEvidenceRecord(ws, "050-S", "050-F", nearLimitInvoking); err != nil {
		t.Fatalf("%s: near-2MiB invoking->post_close failed: %v", marker, err)
	}
	assertCanonicalLFJSON(t, evPath)

	tooBigPost := map[string]any{
		"schema_version": 1,
		"shipment_id":    "050-S",
		"feature_id":     "050-F",
		"phase":          "post_close",
		"pad":            strings.Repeat("z", MaxEvidenceJSONBytes+1024),
	}
	if _, err := WriteEvidenceRecord(ws, "050-S", "050-F", tooBigPost); err == nil {
		t.Fatalf("%s: expected error for >4MiB post_close evidence record", marker)
	}
}
