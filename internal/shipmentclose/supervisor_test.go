package shipmentclose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

// 223.003-T: detached supervisor launch, lock hand-off barrier, handshake records, never_started, and trust hardening.

var neverStartedFailure = "the supervised run ended: never_started"

func failf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Fatalf(format, args...)
}

func errf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Errorf(format, args...)
}

func readJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		failf(t, "cannot read %s: %v", filepath.Base(path), err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		failf(t, "%s is not valid JSON: %v", filepath.Base(path), err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// --- helper child process (re-exec of the test binary) ---

const helperEnvKey = "GSD_223003_HELPER"

// TestSupervisorHelperProcess is a no-op unless re-executed as a helper child; it gives tests a real PID.
func TestSupervisorHelperProcess(t *testing.T) {
	if os.Getenv(helperEnvKey) == "sleep" {
		time.Sleep(60 * time.Second)
	}
}

// startHelperProcess starts a helper child; mode "exit" returns the PID of an already
// exited and reaped process. done closes when the child has been reaped.
func startHelperProcess(t *testing.T, mode string) (int, <-chan struct{}) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSupervisorHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnvKey+"="+mode)
	if err := cmd.Start(); err != nil {
		t.Fatalf("harness defect: cannot start helper process: %v", err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
		}
		// Kill can report access-denied while the child is concurrently exiting; the bounded
		// reap wait below is the authoritative check that the helper actually terminated.
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Logf("helper kill reported %v; waiting for reap", err)
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Errorf("helper process was not reaped")
		}
	})
	if mode == "exit" {
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatalf("harness defect: helper process did not exit")
		}
	}
	return cmd.Process.Pid, done
}

func TestTerminateSupervisorConfirmedGoneWithoutFallbackWhenTrackedHandleReaped(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("tasklist failure simulation is Windows-specific")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSupervisorHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnvKey+"=sleep")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	trackSupervisorProcess(cmd)
	t.Cleanup(func() {
		if supervisorProcessHandle(cmd.Process.Pid) != nil {
			_ = cmd.Process.Kill()
		}
		deadline := time.Now().Add(10 * time.Second)
		for supervisorProcessHandle(cmd.Process.Pid) != nil && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if supervisorProcessHandle(cmd.Process.Pid) != nil {
			t.Errorf("tracked helper was not reaped")
		}
	})
	t.Setenv("SystemRoot", t.TempDir())
	t.Setenv("PATH", "")
	if !terminateSupervisor(cmd.Process.Pid) {
		t.Fatalf("231.004-T:TestTerminateSupervisorConfirmedGoneWithoutFallbackWhenTrackedHandleReaped: tracked, reaped helper was not confirmed gone")
	}
}

func TestIsProcessAliveFastPathMatchesLiveAndReapedHelper(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows liveness fast path")
	}
	live, _ := startHelperProcess(t, "sleep")
	reaped, _ := startHelperProcess(t, "exit")
	start := time.Now()
	for i := 0; i < 50; i++ {
		if !isProcessAlivePlatform(live) || isProcessAlivePlatform(reaped) {
			t.Fatalf("231.004-T:TestIsProcessAliveFastPathMatchesLiveAndReapedHelper: incorrect liveness at iteration %d", i)
		}
		if elapsed := time.Since(start); elapsed >= 500*time.Millisecond {
			t.Fatalf("231.004-T:TestIsProcessAliveFastPathMatchesLiveAndReapedHelper: checks took %v, want < 500ms", elapsed)
		}
	}
	if isProcessAlivePlatform(0) || isProcessAlivePlatform(-1) {
		t.Fatalf("231.004-T:TestIsProcessAliveFastPathMatchesLiveAndReapedHelper: nonpositive PID must be dead")
	}
}

// --- detached-run harness ---

type detachConfig struct {
	deadChild      bool          // the spawned "supervisor" PID belongs to an already exited process
	runSupervisor  bool          // the fake spawner runs RunDetachedSupervisor in-process
	gateSupervisor bool          // the in-process supervisor waits for openSupervisor
	gateHandOff    bool          // the parent blocks in SupervisorBeforeHandOffHook until releaseHandOff
	blockShip      bool          // the ship child blocks until releaseShipChild
	latency        time.Duration // engine probe latency; zero keeps the hermetic default
	fixedNow       time.Time     // supervisor clock; zero means real time
	ackTimeout     time.Duration // DefaultSupervisorAckTimeout; zero keeps 5s
}

type spawnCall struct{ workspace, shipmentID, featureID, runID string }

type shipObservation struct {
	ackExisted bool
	lockOwner  int
	lockRunID  string
}

type detachHarness struct {
	t          *testing.T
	cfg        detachConfig
	ws         string
	helperPID  int
	helperDone <-chan struct{}

	spawned        chan spawnCall
	atHandOff      chan struct{}
	releaseHandOff chan struct{}
	superGate      chan struct{}
	superOut       chan CascadeCloseOutcome
	result         chan CascadeCloseOutcome
	releaseShip    chan struct{}
	skew           atomic.Pointer[time.Time]
	execs          atomic.Int32
	spawnCount     atomic.Int32
	wg             sync.WaitGroup

	mu   sync.Mutex
	ship []shipObservation

	onceHandOff, onceGate, onceShip sync.Once
}

func (h *detachHarness) jDir() string { return JournalDir(h.ws, "050-S", "050-F") }

func (h *detachHarness) releaseHandOffNow() { h.onceHandOff.Do(func() { close(h.releaseHandOff) }) }
func (h *detachHarness) openSupervisor()    { h.onceGate.Do(func() { close(h.superGate) }) }
func (h *detachHarness) releaseShipChild()  { h.onceShip.Do(func() { close(h.releaseShip) }) }

func (h *detachHarness) shipObservations() []shipObservation {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]shipObservation(nil), h.ship...)
}

func newDetachHarness(t *testing.T, cfg detachConfig) *detachHarness {
	t.Helper()
	ws, qDir, aDir := engineProbeWorkspace(t)
	h := &detachHarness{
		t: t, cfg: cfg, ws: ws,
		spawned:        make(chan spawnCall, 4),
		atHandOff:      make(chan struct{}, 1),
		releaseHandOff: make(chan struct{}),
		superGate:      make(chan struct{}),
		superOut:       make(chan CascadeCloseOutcome, 1),
		result:         make(chan CascadeCloseOutcome, 1),
		releaseShip:    make(chan struct{}),
	}
	if cfg.deadChild {
		h.helperPID, h.helperDone = startHelperProcess(t, "exit")
	} else {
		h.helperPID, h.helperDone = startHelperProcess(t, "sleep")
	}

	origSpawner, origHook, origPID, origGetwd := DetachSupervisorSpawner, SupervisorBeforeHandOffHook, SupervisorPIDFunc, SupervisorGetwdFunc
	origNow, origVerify := SupervisorNowFunc, VerifyBinarySHA256Func
	origAck, origBarrier, origPoll := DefaultSupervisorAckTimeout, DefaultLockHandoffTimeout, LockHandoffPollInterval
	origProbe := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() {
		DetachSupervisorSpawner, SupervisorBeforeHandOffHook, SupervisorPIDFunc, SupervisorGetwdFunc = origSpawner, origHook, origPID, origGetwd
		SupervisorNowFunc, VerifyBinarySHA256Func = origNow, origVerify
		DefaultSupervisorAckTimeout, DefaultLockHandoffTimeout, LockHandoffPollInterval = origAck, origBarrier, origPoll
		gates.ProbeBacklogitVersionFunc = origProbe
	})

	stubShip(t, qDir, aDir)
	inner := ExecuteShipSubprocessFunc
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		h.execs.Add(1)
		obs := shipObservation{ackExisted: fileExists(filepath.Join(h.jDir(), AckFileName))}
		if lock, _, _ := ObservePairLock(h.ws, "050-S", "050-F"); lock != nil {
			obs.lockOwner, obs.lockRunID = lock.OwnerPID, lock.RunID
		}
		h.mu.Lock()
		h.ship = append(h.ship, obs)
		h.mu.Unlock()
		if cfg.blockShip {
			select {
			case <-h.releaseShip:
			case <-time.After(20 * time.Second):
			}
		}
		return inner(argv, cwd, timeout)
	}

	if cfg.latency > 0 {
		gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
			return "1.13.0", "5d47e8d", cfg.latency, nil
		}
	}
	VerifyBinarySHA256Func = func(string, string) error { return nil }
	SupervisorPIDFunc = func() int { return h.helperPID }
	SupervisorGetwdFunc = func() (string, error) { return h.ws, nil }
	SupervisorNowFunc = func() time.Time {
		if p := h.skew.Load(); p != nil {
			return *p
		}
		if !cfg.fixedNow.IsZero() {
			return cfg.fixedNow
		}
		return time.Now().UTC()
	}
	DefaultSupervisorAckTimeout = 5 * time.Second
	if cfg.ackTimeout > 0 {
		DefaultSupervisorAckTimeout = cfg.ackTimeout
	}
	DefaultLockHandoffTimeout = 10 * time.Second
	LockHandoffPollInterval = 2 * time.Millisecond

	if cfg.gateHandOff {
		SupervisorBeforeHandOffHook = func() {
			select {
			case h.atHandOff <- struct{}{}:
			default:
			}
			select {
			case <-h.releaseHandOff:
			case <-time.After(20 * time.Second):
			}
		}
	} else {
		SupervisorBeforeHandOffHook = nil
	}
	if !cfg.gateSupervisor {
		h.openSupervisor()
	}
	DetachSupervisorSpawner = func(workspace, shipmentID, featureID, runID string) (int, error) {
		h.spawnCount.Add(1)
		select {
		case h.spawned <- spawnCall{workspace, shipmentID, featureID, runID}:
		default:
		}
		if cfg.runSupervisor {
			h.wg.Add(1)
			go func() {
				defer h.wg.Done()
				<-h.superGate
				h.superOut <- RunDetachedSupervisor(workspace, shipmentID, featureID, runID)
			}()
		}
		return h.helperPID, nil
	}

	t.Cleanup(func() {
		h.releaseHandOffNow()
		h.openSupervisor()
		h.releaseShipChild()
		drained := make(chan struct{})
		go func() { h.wg.Wait(); close(drained) }()
		select {
		case <-drained:
		case <-time.After(30 * time.Second):
		}
	})
	return h
}

func (h *detachHarness) options() RunCascadeCloseOptions {
	return RunCascadeCloseOptions{
		Workspace: h.ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
		Message: "Ship 050-S", Author: "ship", Timeout: 60, Detach: true,
		Resolved: ResolvedBinary{Path: filepath.Join(h.ws, "backlogit"), SHA256: strings.Repeat("c", 64)},
	}
}

func (h *detachHarness) startParent(opts RunCascadeCloseOptions) {
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		h.result <- RunCascadeClose(opts)
	}()
}

// waitSpawn waits for the production code to launch the supervisor; a parent that returns first never spawned.
func (h *detachHarness) waitSpawn() spawnCall {
	h.t.Helper()
	select {
	case sp := <-h.spawned:
		return sp
	case out := <-h.result:
		failf(h.t, "RunCascadeClose(--detach) returned exit %d (%s) without spawning the detached supervisor", out.ExitCode, out.Message)
	case <-time.After(10 * time.Second):
		failf(h.t, "the detached supervisor was never spawned")
	}
	return spawnCall{}
}

func (h *detachHarness) waitResult(d time.Duration, what string) CascadeCloseOutcome {
	h.t.Helper()
	select {
	case out := <-h.result:
		return out
	case <-time.After(d):
		failf(h.t, "%s", what)
	}
	return CascadeCloseOutcome{}
}

func (h *detachHarness) waitSupervisor(d time.Duration) CascadeCloseOutcome {
	h.t.Helper()
	select {
	case out := <-h.superOut:
		return out
	case <-time.After(d):
		failf(h.t, "the detached supervisor did not finish")
	}
	return CascadeCloseOutcome{}
}

func (h *detachHarness) journal() *CloseJournal {
	h.t.Helper()
	j, err := LoadJournal(h.jDir())
	if err != nil {
		failf(h.t, "journal unreadable: %v", err)
	}
	return j
}

func (h *detachHarness) evidencePhase() string {
	evPath, _ := BuildEvidencePath(h.ws, "050-S", "050-F")
	phase, _ := loadEvidenceRecordMap(evPath)["phase"].(string)
	return phase
}

// assertNeverStartedCleanup checks the startup-failure contract: exit 2, evidence rolled back to pre_close,
// never_started recorded in the journal and exit.json, no ack.json, no pair lock, and no ship child.
func assertNeverStartedCleanup(t *testing.T, h *detachHarness, out CascadeCloseOutcome) {
	t.Helper()
	if out.ExitCode != ExitInput {
		errf(t, "exit = %d, want %d (ExitInput; never ExitRunning with a dead worker): %s", out.ExitCode, ExitInput, out.Message)
	}
	if out.PhaseWritten == nil || *out.PhaseWritten != "pre_close" {
		errf(t, "phase_written = %v, want pre_close", derefOrNil(out.PhaseWritten))
	}
	if out.RecoveryAvailable == nil || *out.RecoveryAvailable {
		errf(t, "recovery_available = %v, want false", derefBool(out.RecoveryAvailable))
	}
	if len(out.Failures) != 1 || out.Failures[0] != neverStartedFailure {
		errf(t, "failures = %v, want [%q]", out.Failures, neverStartedFailure)
	}
	if got := h.evidencePhase(); got != "pre_close" {
		errf(t, "evidence phase = %q, want pre_close (rolled back from invoking)", got)
	} else {
		evPath, _ := BuildEvidencePath(h.ws, "050-S", "050-F")
		rec := loadEvidenceRecordMap(evPath)
		if rec["pre_close"] == nil || rec["run_id"] == nil || rec["captured_at"] == nil {
			errf(t, "the rolled-back record must preserve run_id, pre_close, and captured_at, got keys %v", mapKeys(rec))
		}
	}
	j, err := LoadJournal(h.jDir())
	if err != nil {
		errf(t, "journal unreadable: %v", err)
	} else if j.State != "never_started" || j.Outcome != OutcomeNeverStarted || j.PhaseWritten != "pre_close" || j.ExitCode == nil || *j.ExitCode != ExitInput {
		errf(t, "journal must record never_started/pre_close/exit 2, got state=%q outcome=%q phase=%q exit=%v", j.State, j.Outcome, j.PhaseWritten, j.ExitCode)
	}
	var exitRec ExitRecord
	if raw, err := os.ReadFile(filepath.Join(h.jDir(), ExitFileName)); err != nil {
		errf(t, "exit.json must be written: %v", err)
	} else if json.Unmarshal(raw, &exitRec) != nil || exitRec.State != "never_started" || exitRec.ExitCode != ExitInput || exitRec.PhaseWritten != "pre_close" {
		errf(t, "exit.json must record never_started/exit 2/pre_close, got %s", raw)
	}
	if fileExists(filepath.Join(h.jDir(), AckFileName)) {
		errf(t, "ack.json must not exist for a run that never started")
	}
	if _, locked, _ := ObservePairLock(h.ws, "050-S", "050-F"); locked {
		errf(t, "the pair lock must be released")
	}
	if n := h.execs.Load(); n != 0 {
		errf(t, "the ship child must never run for a run that never started (execs=%d)", n)
	}
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// --- roster 1: production detach launch (async supervisor, lock under the supervisor PID, poll to completion) ---

func TestDetachSpawnsAsyncSupervisorHoldsLockAndCompletesViaPoll(t *testing.T) {
	h := newDetachHarness(t, detachConfig{runSupervisor: true, blockShip: true})
	opts := h.options()
	h.startParent(opts)

	out := h.waitResult(10*time.Second, "RunCascadeClose(--detach) must return once ack.json is observed instead of blocking on the slow ship child")
	if out.ExitCode != ExitRunning {
		failf(t, "exit = %d, want %d (ExitRunning): %s", out.ExitCode, ExitRunning, out.Message)
	}
	expectField(t, "phase_written", out.PhaseWritten, "invoking")
	if out.EvidencePath == nil || out.JournalPath == nil {
		errf(t, "the outcome must carry the evidence and journal paths, got %+v", out)
	}
	if n := h.spawnCount.Load(); n != 1 {
		failf(t, "the supervisor must be spawned exactly once, got %d", n)
	}
	sp := h.waitSpawn()
	j := h.journal()
	if sp.workspace != h.ws || sp.shipmentID != "050-S" || sp.featureID != "050-F" || sp.runID != j.RunID {
		errf(t, "spawner called with %+v, want the run's workspace/ids and run %s", sp, j.RunID)
	}
	if j.WrapperPID != h.helperPID {
		errf(t, "journal.wrapper_pid = %d, want the supervisor PID %d", j.WrapperPID, h.helperPID)
	}
	var ack AckRecord
	readJSONFile(t, filepath.Join(h.jDir(), AckFileName), &ack)
	if ack.RunID != j.RunID {
		errf(t, "ack.json run_id = %q, want %q", ack.RunID, j.RunID)
	}
	if got := h.evidencePhase(); got != "invoking" {
		errf(t, "evidence phase while the ship child runs = %q, want invoking", got)
	}
	lock, locked, _ := ObservePairLock(h.ws, "050-S", "050-F")
	if !locked || lock == nil || lock.OwnerPID != h.helperPID || lock.RunID != j.RunID {
		errf(t, "the pair lock must be held under the supervisor PID %d for run %s, observed locked=%v lock=%+v", h.helperPID, j.RunID, locked, lock)
	}

	poll := PollCascadeClose(h.ws, "050-S", "050-F", 0)
	if poll.ExitCode != ExitStarted {
		errf(t, "poll while the close is in flight = %d, want %d", poll.ExitCode, ExitStarted)
	}
	concurrent := opts
	concurrent.Detach = false
	if c := RunCascadeClose(concurrent); c.ExitCode != ExitLocked {
		errf(t, "a concurrent run during the supervised close = %d, want %d", c.ExitCode, ExitLocked)
	} else {
		expectBool(t, "concurrent recovery_available", c.RecoveryAvailable, false)
	}

	h.releaseShipChild()
	sup := h.waitSupervisor(10 * time.Second)
	if sup.ExitCode != ExitOK {
		errf(t, "supervisor exit = %d, want 0: %s", sup.ExitCode, sup.Message)
	}
	final := PollCascadeClose(h.ws, "050-S", "050-F", 0)
	if final.ExitCode != ExitOK {
		errf(t, "final poll = %d, want 0: %s", final.ExitCode, final.Message)
	}
	expectField(t, "final phase_written", final.PhaseWritten, "post_close")
	expectField(t, "final postcondition_verdict", final.PostconditionVerdict, "pass")
	if _, locked, _ := ObservePairLock(h.ws, "050-S", "050-F"); locked {
		errf(t, "the pair lock must be released after the close finishes")
	}
	var exitRec ExitRecord
	readJSONFile(t, filepath.Join(h.jDir(), ExitFileName), &exitRec)
	if exitRec.RunID != j.RunID || exitRec.State != "complete" || exitRec.ExitCode != ExitOK || exitRec.PhaseWritten != "post_close" {
		errf(t, "exit.json = %+v, want run %s complete/0/post_close", exitRec, j.RunID)
	}
	if n := h.execs.Load(); n != 1 {
		errf(t, "the ship child must run exactly once, ran %d", n)
	}
}

// --- roster 1b: the production launch command ---

func TestBuildSupervisorCommandReExecsInOwnProcessGroupFromWorkspace(t *testing.T) {
	runID := strings.Repeat("a", 32)
	ws := t.TempDir()
	cmd := buildSupervisorCommand(filepath.Join(ws, "gsd"), ws, "050-S", "050-F", runID)
	if cmd == nil {
		failf(t, "buildSupervisorCommand returned nil")
	}
	want := []string{filepath.Join(ws, "gsd"), "shipment", "cascade-close", "--supervisor-run", runID, "--workspace", ws, "--shipment", "050-S", "--feature", "050-F"}
	if strings.Join(cmd.Args, "\x00") != strings.Join(want, "\x00") {
		errf(t, "args = %q, want %q", cmd.Args, want)
	}
	if cmd.Dir != ws {
		errf(t, "cmd.Dir = %q, want the workspace %q (canonical cwd == workspace)", cmd.Dir, ws)
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		errf(t, "a detached supervisor must not inherit the parent's stdio pipes")
	}
}

// --- roster 2: bounded two-way lock hand-off ---

func injectBarrier(t *testing.T, timeout, poll time.Duration) {
	t.Helper()
	origT, origP := DefaultLockHandoffTimeout, LockHandoffPollInterval
	t.Cleanup(func() { DefaultLockHandoffTimeout, LockHandoffPollInterval = origT, origP })
	DefaultLockHandoffTimeout, LockHandoffPollInterval = timeout, poll
}

func TestPairLockHandOffAndReclaim(t *testing.T) {
	ws := t.TempDir()
	runID := strings.Repeat("a", 32)
	sup := os.Getpid() + 100000
	lock, err := AcquirePairLock(ws, "050-S", "050-F", runID, "detach")
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.HandOffTo(sup); err != nil {
		failf(t, "HandOffTo: %v", err)
	}
	if lock.OwnerPID != sup {
		errf(t, "lock.OwnerPID = %d, want %d", lock.OwnerPID, sup)
	}
	obs, locked, _ := ObservePairLock(ws, "050-S", "050-F")
	if !locked || obs == nil || obs.OwnerPID != sup || obs.RunID != runID || obs.Mode != "detach" {
		errf(t, "the lock file must be rewritten with the new owner and the same run, got locked=%v %+v", locked, obs)
	}
	lock.Release()
	if !fileExists(lock.Path) {
		errf(t, "after HandOffTo the foreground caller's deferred Release must not remove the lock")
	}
	if err := lock.ReclaimAndRelease(); err != nil {
		errf(t, "ReclaimAndRelease: %v", err)
	}
	if fileExists(lock.Path) {
		errf(t, "ReclaimAndRelease must remove the lock file")
	}
	if lock.handedOff {
		errf(t, "ReclaimAndRelease must re-arm Release (handedOff=false)")
	}
	if err := lock.ReclaimAndRelease(); err != nil {
		errf(t, "ReclaimAndRelease must be idempotent when the supervisor already released the lock: %v", err)
	}
}

func TestAttachPairLockWaitsAcrossHandoffBarrier(t *testing.T) {
	runID := strings.Repeat("a", 32)
	parent, sup := os.Getpid(), os.Getpid()+100000

	t.Run("child polls until the parent hands off", func(t *testing.T) {
		injectBarrier(t, 3*time.Second, 2*time.Millisecond)
		ws := t.TempDir()
		lock, err := AcquirePairLock(ws, "050-S", "050-F", runID, "detach")
		if err != nil {
			t.Fatal(err)
		}
		type res struct {
			l   *PairLock
			err error
		}
		ch := make(chan res, 1)
		go func() {
			l, err := AttachPairLock(ws, "050-S", "050-F", runID, parent, sup)
			ch <- res{l, err}
		}()
		select {
		case r := <-ch:
			failf(t, "AttachPairLock returned (lock=%v err=%v) before the parent handed off", r.l, r.err)
		case <-time.After(150 * time.Millisecond):
		}
		if err := lock.HandOffTo(sup); err != nil {
			failf(t, "HandOffTo: %v", err)
		}
		select {
		case r := <-ch:
			if r.err != nil || r.l == nil || r.l.OwnerPID != sup || r.l.RunID != runID {
				failf(t, "AttachPairLock after hand-off = %+v / %v, want the lock owned by %d", r.l, r.err, sup)
			}
			r.l.Release()
			if fileExists(r.l.Path) {
				errf(t, "the attached lock's Release must remove the lock file")
			}
		case <-time.After(2 * time.Second):
			failf(t, "AttachPairLock did not return after the hand-off")
		}
	})

	t.Run("hand-off already complete returns at once", func(t *testing.T) {
		injectBarrier(t, 3*time.Second, 2*time.Millisecond)
		ws := t.TempDir()
		lock, err := AcquirePairLock(ws, "050-S", "050-F", runID, "detach")
		if err != nil {
			t.Fatal(err)
		}
		if err := lock.HandOffTo(sup); err != nil {
			failf(t, "HandOffTo: %v", err)
		}
		start := time.Now()
		got, err := AttachPairLock(ws, "050-S", "050-F", runID, parent, sup)
		if err != nil || got == nil || got.OwnerPID != sup {
			failf(t, "AttachPairLock = %+v / %v, want the lock owned by %d", got, err, sup)
		}
		if time.Since(start) > time.Second {
			errf(t, "an already handed-off lock must attach without waiting out the barrier")
		}
	})
}

func TestAttachPairLockFailsClosed(t *testing.T) {
	runID := strings.Repeat("a", 32)
	parent, sup := os.Getpid(), os.Getpid()+100000
	cases := []struct {
		name    string
		setup   func(t *testing.T, ws string) func()
		wantErr error
		maxWait time.Duration
		minWait time.Duration
	}{
		{"barrier timeout while the parent still owns the lock", func(t *testing.T, ws string) func() {
			if _, err := AcquirePairLock(ws, "050-S", "050-F", runID, "detach"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, ErrLockHandoffTimeout, 3 * time.Second, 150 * time.Millisecond},
		{"run_id mismatch fails fast", func(t *testing.T, ws string) func() {
			if _, err := AcquirePairLock(ws, "050-S", "050-F", strings.Repeat("e", 32), "detach"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, ErrLockHandoffRunMismatch, 400 * time.Millisecond, 0},
		{"lock absent", func(t *testing.T, ws string) func() { return nil }, ErrLockHandoffLockLost, 400 * time.Millisecond, 0},
		{"lock disappears while waiting", func(t *testing.T, ws string) func() {
			lock, err := AcquirePairLock(ws, "050-S", "050-F", runID, "detach")
			if err != nil {
				t.Fatal(err)
			}
			return func() {
				time.Sleep(40 * time.Millisecond)
				// On Windows the remove fails while AttachPairLock briefly holds the file open reading it, so retry
				// until the lock is really gone; a silently ignored failure leaves the barrier to time out instead.
				for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
					if err := os.Remove(lock.Path); err == nil || errors.Is(err, os.ErrNotExist) {
						return
					}
				}
			}
		}, ErrLockHandoffLockLost, 400 * time.Millisecond, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			injectBarrier(t, 300*time.Millisecond, 5*time.Millisecond)
			ws := t.TempDir()
			during := c.setup(t, ws)
			if during != nil {
				go during()
			}
			start := time.Now()
			got, err := AttachPairLock(ws, "050-S", "050-F", runID, parent, sup)
			elapsed := time.Since(start)
			if !errors.Is(err, c.wantErr) {
				errf(t, "err = %v, want %v", err, c.wantErr)
			}
			if got != nil {
				errf(t, "a failed attach must not return a lock, got %+v", got)
			}
			if elapsed < c.minWait || elapsed > c.maxWait {
				errf(t, "failed after %v, want within [%v, %v]", elapsed, c.minWait, c.maxWait)
			}
		})
	}
}

// --- roster 3/4: startup failure cleanup and the child-before-hand-off barrier ---

func TestDetachChildBeforeHandOffBarrierAndStartupFailureCleanup(t *testing.T) {
	t.Run("child enters AttachPairLock before the parent hands off", func(t *testing.T) {
		h := newDetachHarness(t, detachConfig{runSupervisor: true, gateHandOff: true})
		h.startParent(h.options())
		h.waitSpawn()
		select {
		case <-h.atHandOff:
		case <-time.After(5 * time.Second):
			failf(t, "the parent never reached the hand-off hook")
		}
		time.Sleep(150 * time.Millisecond) // the child is now polling the barrier
		if fileExists(filepath.Join(h.jDir(), AckFileName)) {
			errf(t, "ack.json must not exist while the parent still owns the lock")
		}
		if lock, _, _ := ObservePairLock(h.ws, "050-S", "050-F"); lock == nil || lock.OwnerPID != os.Getpid() {
			errf(t, "the parent must still own the lock before HandOffTo, got %+v", lock)
		}
		h.releaseHandOffNow()
		out := h.waitResult(5*time.Second, "the parent must return once the supervisor acknowledged after the hand-off")
		if out.ExitCode != ExitRunning {
			failf(t, "parent exit = %d, want %d: %s", out.ExitCode, ExitRunning, out.Message)
		}
		sup := h.waitSupervisor(10 * time.Second)
		if sup.ExitCode != ExitOK {
			errf(t, "supervisor exit = %d, want 0: %s", sup.ExitCode, sup.Message)
		}
		if poll := PollCascadeClose(h.ws, "050-S", "050-F", 0); poll.ExitCode != ExitOK {
			errf(t, "poll = %d, want 0: %s", poll.ExitCode, poll.Message)
		}
	})

	t.Run("child exits before writing ack.json", func(t *testing.T) {
		h := newDetachHarness(t, detachConfig{deadChild: true})
		start := time.Now()
		h.startParent(h.options())
		h.waitSpawn()
		out := h.waitResult(15*time.Second, "the parent must notice the dead supervisor and clean up")
		assertNeverStartedCleanup(t, h, out)
		if time.Since(start) > 4*time.Second {
			errf(t, "a dead supervisor must be detected without waiting out DefaultSupervisorAckTimeout (%v)", DefaultSupervisorAckTimeout)
		}
		poll := PollCascadeClose(h.ws, "050-S", "050-F", 0)
		if poll.ExitCode != ExitInput {
			errf(t, "poll after startup failure = %d, want %d", poll.ExitCode, ExitInput)
		}
	})

	t.Run("ack barrier expires with a live child that is then killed", func(t *testing.T) {
		h := newDetachHarness(t, detachConfig{ackTimeout: 400 * time.Millisecond})
		h.startParent(h.options())
		h.waitSpawn()
		out := h.waitResult(15*time.Second, "the parent must give up after DefaultSupervisorAckTimeout")
		assertNeverStartedCleanup(t, h, out)
		select {
		case <-h.helperDone:
		case <-time.After(10 * time.Second):
			errf(t, "the parent must terminate a supervisor that never acknowledged")
		}
	})
}

// --- roster 4: ack ordering ---

func TestSupervisorWritesAckOnlyAfterLockHandOffObserved(t *testing.T) {
	h := newDetachHarness(t, detachConfig{runSupervisor: true, gateHandOff: true, blockShip: true})
	h.startParent(h.options())
	h.waitSpawn()
	select {
	case <-h.atHandOff:
	case <-time.After(5 * time.Second):
		failf(t, "the parent never reached the hand-off hook")
	}
	time.Sleep(150 * time.Millisecond)
	if fileExists(filepath.Join(h.jDir(), AckFileName)) {
		failf(t, "the supervisor wrote ack.json before the lock was handed to it")
	}
	h.releaseHandOffNow()
	deadline := time.Now().Add(5 * time.Second)
	for !fileExists(filepath.Join(h.jDir(), AckFileName)) {
		if time.Now().After(deadline) {
			failf(t, "ack.json never appeared after the hand-off")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if lock, _, _ := ObservePairLock(h.ws, "050-S", "050-F"); lock == nil || lock.OwnerPID != h.helperPID {
		errf(t, "when ack.json exists the lock must already be owned by the supervisor %d, got %+v", h.helperPID, lock)
	}
	h.releaseShipChild()
	h.waitResult(5*time.Second, "the parent must return after the acknowledgement")
	h.waitSupervisor(10 * time.Second)
}

// --- roster 6: handshake records, validity re-extension ---

func TestSupervisorHandshakeAckExtendsWindowAndSpawns(t *testing.T) {
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	stamp := func(tm time.Time) string { return tm.Format("2006-01-02T15:04:05.000000Z") }
	parse := func(t *testing.T, s string) time.Time {
		t.Helper()
		tm, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			failf(t, "bad timestamp %q: %v", s, err)
		}
		return tm
	}
	newAuth := func(expires time.Time) AuthorizeRecord {
		return AuthorizeRecord{
			SchemaVersion: 1, RunID: strings.Repeat("a", 32), Nonce: strings.Repeat("d", 32), ShipmentID: "050-S", FeatureID: "050-F",
			ParentPID: 4242, IssuedAtUTC: stamp(now), ExpiresAtUTC: stamp(expires), ValiditySeconds: 120, WindowSeconds: DefaultAuthorizeWindowSeconds,
			TimeoutSeconds: 60, StreamCapBytes: StreamCapBytes, QuiescenceGraceSeconds: QuiescenceGraceSeconds,
		}
	}

	t.Run("acknowledge extends the window from the acknowledgement", func(t *testing.T) {
		jDir := t.TempDir()
		auth := newAuth(now.Add(60 * time.Second))
		if err := WriteAuthorizeRecord(jDir, auth); err != nil {
			failf(t, "WriteAuthorizeRecord: %v", err)
		}
		loaded, err := LoadAuthorizeRecord(jDir)
		if err != nil || loaded == nil || loaded.RunID != auth.RunID || loaded.Nonce != auth.Nonce || loaded.ParentPID != 4242 || loaded.ExpiresAtUTC != auth.ExpiresAtUTC {
			failf(t, "LoadAuthorizeRecord = %+v / %v, want the written record", loaded, err)
		}
		ack, err := AcknowledgeAndExtendAuthorize(jDir, &auth, now, DefaultAuthorizeWindowSeconds)
		if err != nil || ack == nil {
			failf(t, "AcknowledgeAndExtendAuthorize: %v", err)
		}
		wantExt := now.Add(time.Duration(DefaultAuthorizeWindowSeconds) * time.Second)
		if ack.RunID != auth.RunID || ack.Nonce != auth.Nonce || !parse(t, ack.AcknowledgedAtUTC).Equal(now) || !parse(t, ack.ExtendedExpiresAtUTC).Equal(wantExt) {
			errf(t, "ack = %+v, want run/nonce echoed, acknowledged at %v, extended to %v", ack, now, wantExt)
		}
		var onDisk AckRecord
		readJSONFile(t, filepath.Join(jDir, AckFileName), &onDisk)
		if onDisk != *ack {
			errf(t, "ack.json = %+v, want %+v", onDisk, *ack)
		}
		if !parse(t, auth.ExpiresAtUTC).Equal(wantExt) {
			errf(t, "the in-memory authorization must be extended to %v, got %s", wantExt, auth.ExpiresAtUTC)
		}
		reloaded, err := LoadAuthorizeRecord(jDir)
		if err != nil || reloaded == nil || !parse(t, reloaded.ExpiresAtUTC).Equal(wantExt) {
			errf(t, "authorize.json must persist the extended expiry %v, got %+v / %v", wantExt, reloaded, err)
		}
	})

	t.Run("an expired authorization is not acknowledged", func(t *testing.T) {
		jDir := t.TempDir()
		auth := newAuth(now.Add(60 * time.Second))
		if err := WriteAuthorizeRecord(jDir, auth); err != nil {
			failf(t, "WriteAuthorizeRecord: %v", err)
		}
		ack, err := AcknowledgeAndExtendAuthorize(jDir, &auth, now.Add(61*time.Second), DefaultAuthorizeWindowSeconds)
		if !errors.Is(err, ErrAuthorizeExpired) || ack != nil {
			errf(t, "expired acknowledge = %+v / %v, want ErrAuthorizeExpired", ack, err)
		}
		if fileExists(filepath.Join(jDir, AckFileName)) {
			errf(t, "no ack.json may be written for an expired authorization")
		}
	})

	t.Run("WriteExitRecord", func(t *testing.T) {
		jDir := t.TempDir()
		if err := WriteExitRecord(jDir, "never_started", ExitInput, "pre_close", []string{neverStartedFailure}); err != nil {
			failf(t, "WriteExitRecord: %v", err)
		}
		var rec ExitRecord
		readJSONFile(t, filepath.Join(jDir, ExitFileName), &rec)
		if rec.State != "never_started" || rec.ExitCode != ExitInput || rec.PhaseWritten != "pre_close" || len(rec.Failures) != 1 || rec.Failures[0] != neverStartedFailure || rec.WrittenAtUTC == "" {
			errf(t, "exit.json = %+v", rec)
		}
	})

	t.Run("supervisor run acknowledges, extends, then spawns the ship child", func(t *testing.T) {
		h := newDetachHarness(t, detachConfig{runSupervisor: true, fixedNow: now})
		h.startParent(h.options())
		h.waitSpawn()
		out := h.waitResult(10*time.Second, "the detached parent never returned")
		if out.ExitCode != ExitRunning && out.ExitCode != ExitOK {
			failf(t, "parent exit = %d, want %d: %s", out.ExitCode, ExitRunning, out.Message)
		}
		sup := h.waitSupervisor(10 * time.Second)
		if sup.ExitCode != ExitOK {
			errf(t, "supervisor exit = %d, want 0: %s", sup.ExitCode, sup.Message)
		}
		var ack AckRecord
		readJSONFile(t, filepath.Join(h.jDir(), AckFileName), &ack)
		wantExt := now.Add(time.Duration(DefaultAuthorizeWindowSeconds) * time.Second)
		if !parse(t, ack.ExtendedExpiresAtUTC).Equal(wantExt) || !parse(t, ack.AcknowledgedAtUTC).Equal(now) {
			errf(t, "ack = %+v, want acknowledged %v and extended %v", ack, now, wantExt)
		}
		obs := h.shipObservations()
		if len(obs) != 1 || !obs[0].ackExisted || obs[0].lockOwner != h.helperPID {
			errf(t, "the ship child must start only after ack.json exists with the lock owned by %d, got %+v", h.helperPID, obs)
		}
	})
}

// --- roster 5: never_started ---

func TestSupervisorNeverStartedRollsBackToPreCloseAndPollReturnsExit2(t *testing.T) {
	t.Run("authorization expires before the supervisor acknowledges", func(t *testing.T) {
		h := newDetachHarness(t, detachConfig{runSupervisor: true, gateSupervisor: true})
		h.startParent(h.options())
		h.waitSpawn()
		var auth AuthorizeRecord
		readJSONFile(t, filepath.Join(h.jDir(), AuthorizeFileName), &auth)
		expires, err := time.Parse(time.RFC3339Nano, auth.ExpiresAtUTC)
		if err != nil {
			failf(t, "authorize.json expires_at_utc %q: %v", auth.ExpiresAtUTC, err)
		}
		late := expires.Add(time.Second)
		h.skew.Store(&late)
		h.openSupervisor()

		sup := h.waitSupervisor(10 * time.Second)
		if sup.ExitCode != ExitInput || sup.Message != neverStartedFailure {
			errf(t, "supervisor outcome = %d %q, want %d %q", sup.ExitCode, sup.Message, ExitInput, neverStartedFailure)
		}
		expectField(t, "supervisor phase_written", sup.PhaseWritten, "pre_close")
		out := h.waitResult(15*time.Second, "the parent must report the run that never started")
		assertNeverStartedCleanup(t, h, out)

		poll := PollCascadeClose(h.ws, "050-S", "050-F", 0)
		if poll.ExitCode != ExitInput || poll.Message != neverStartedFailure {
			errf(t, "poll = %d %q, want %d %q", poll.ExitCode, poll.Message, ExitInput, neverStartedFailure)
		}
	})

	t.Run("poll of a never_started journal", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "pre_close", map[string]any{"pre_close": map[string]any{}, "classifier_verdict": "CASCADE"})
		dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
			ec := ExitInput
			j.State, j.Outcome, j.PhaseWritten, j.ExitCode = "never_started", OutcomeNeverStarted, "pre_close", &ec
			j.WrapperPID = os.Getpid() // a live wrapper must not mask the terminal never_started record
		})
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		if out.ExitCode != ExitInput {
			errf(t, "exit = %d, want %d: %s", out.ExitCode, ExitInput, out.Message)
		}
		if out.Message != neverStartedFailure || len(out.Failures) != 1 || out.Failures[0] != neverStartedFailure {
			errf(t, "message/failures = %q / %v, want %q", out.Message, out.Failures, neverStartedFailure)
		}
		expectField(t, "phase_written", out.PhaseWritten, "pre_close")
		expectField(t, "outcome_source", out.OutcomeSource, "journal_outcome")
		if out.PostconditionVerdict != nil {
			errf(t, "postcondition_verdict must be nil, got %q", *out.PostconditionVerdict)
		}
		if out.RecoveryAvailable == nil || *out.RecoveryAvailable {
			errf(t, "recovery_available = %v, want false", derefBool(out.RecoveryAvailable))
		}
		if !fileExists(filepath.Join(dir, "outcome.json")) {
			errf(t, "never_started is a terminal journal state: outcome.json must be written")
		}
	})
}

// --- roster 7: pre-spawn trust hardening ---

func preSpawnFixture(t *testing.T) (ws string, auth *AuthorizeRecord, j *CloseJournal, invoking map[string]any, resolved ResolvedBinary) {
	t.Helper()
	ws = t.TempDir()
	resolved = ResolvedBinary{Path: filepath.Join(ws, "backlogit"), SHA256: strings.Repeat("c", 64)}
	argv := []string{resolved.Path, "shipment", "ship", "050-S", "--sha", strings.Repeat("b", 40), "--message", "Ship", "--author", "ship"}
	nonce := strings.Repeat("d", 32)
	sum := ArgvSHA256(argv)
	j = &CloseJournal{RunID: strings.Repeat("a", 32), ShipmentID: "050-S", FeatureID: "050-F", Argv: argv, ArgvSHA256: sum, TimeoutSeconds: 60}
	auth = &AuthorizeRecord{
		RunID: j.RunID, Nonce: nonce, ShipmentID: "050-S", FeatureID: "050-F", Workspace: ws,
		BinaryPath: resolved.Path, BinarySHA256: resolved.SHA256, ArgvSHA256: sum, ArgvBoundSHA256: ComputeBoundArgvSHA256(argv, nonce),
		TimeoutSeconds: 60, StreamCapBytes: StreamCapBytes, QuiescenceGraceSeconds: QuiescenceGraceSeconds,
	}
	invoking = map[string]any{"argv_sha256": sum, "tool": map[string]any{"binary_path": resolved.Path, "binary_sha256": resolved.SHA256}}
	return ws, auth, j, invoking, resolved
}

func TestSupervisorPreSpawnTrustChecksRejectTamperedBinaryOrArgvOrBounds(t *testing.T) {
	origVerify := VerifyBinarySHA256Func
	t.Cleanup(func() { VerifyBinarySHA256Func = origVerify })
	onDisk := strings.Repeat("c", 64)
	VerifyBinarySHA256Func = func(_, want string) error {
		if want != onDisk {
			return fmt.Errorf("binary_sha256 mismatch: on disk %s, recorded %s", onDisk, want)
		}
		return nil
	}
	zeros := strings.Repeat("0", 64)
	cases := []struct {
		name    string
		mutate  func(ws *string, cwd *string, a *AuthorizeRecord, j *CloseJournal, inv map[string]any)
		wantErr string // empty means the pre-spawn checks must pass
	}{
		{"untampered", func(*string, *string, *AuthorizeRecord, *CloseJournal, map[string]any) {}, ""},
		{"non-canonical but equal cwd", func(ws, cwd *string, _ *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			*cwd = *ws + string(filepath.Separator) + "."
		}, ""},
		{"lower bounds accepted", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.TimeoutSeconds, a.StreamCapBytes, a.QuiescenceGraceSeconds = 30, 4096, 1
		}, ""},
		{"upper bounds accepted", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.TimeoutSeconds, a.StreamCapBytes, a.QuiescenceGraceSeconds = 3600, 16*1024*1024, 60
		}, ""},
		{"authorize argv_sha256 tampered", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.ArgvSHA256 = zeros
		}, "argv_sha256"},
		{"journal argv_sha256 tampered", func(_ *string, _ *string, _ *AuthorizeRecord, j *CloseJournal, _ map[string]any) {
			j.ArgvSHA256 = zeros
		}, "argv_sha256"},
		{"invoking argv_sha256 tampered", func(_ *string, _ *string, _ *AuthorizeRecord, _ *CloseJournal, inv map[string]any) {
			inv["argv_sha256"] = zeros
		}, "argv_sha256"},
		{"nonce-bound argv digest tampered", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.ArgvBoundSHA256 = zeros
		}, "argv_bound_sha256"},
		{"journal argv no longer matches its digest", func(_ *string, _ *string, _ *AuthorizeRecord, j *CloseJournal, _ map[string]any) {
			j.Argv = append(append([]string(nil), j.Argv...), "--extra")
		}, "argv"},
		{"authorize binary_sha256 tampered", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.BinarySHA256 = zeros
		}, "binary_sha256"},
		{"invoking tool.binary_sha256 tampered", func(_ *string, _ *string, _ *AuthorizeRecord, _ *CloseJournal, inv map[string]any) {
			inv["tool"] = map[string]any{"binary_path": inv["tool"].(map[string]any)["binary_path"], "binary_sha256": zeros}
		}, "binary_sha256"},
		{"binary changed on disk since authorization", func(*string, *string, *AuthorizeRecord, *CloseJournal, map[string]any) {
			onDisk = strings.Repeat("9", 64)
		}, "binary_sha256"},
		{"argv[0] swapped for a different binary with consistent digests", func(ws *string, _ *string, a *AuthorizeRecord, j *CloseJournal, inv map[string]any) {
			j.Argv = append([]string{filepath.Join(*ws, "evil-backlogit")}, j.Argv[1:]...)
			j.ArgvSHA256 = ArgvSHA256(j.Argv)
			a.ArgvSHA256, inv["argv_sha256"] = j.ArgvSHA256, j.ArgvSHA256
			a.ArgvBoundSHA256 = ComputeBoundArgvSHA256(j.Argv, a.Nonce)
		}, "argv[0]"},
		{"cwd is not the workspace", func(_ *string, cwd *string, _ *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			*cwd = t.TempDir()
		}, "cwd"},
		{"authorize workspace differs", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.Workspace = t.TempDir()
		}, "workspace"},
		{"timeout below bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.TimeoutSeconds = 29
		}, "timeout_seconds"},
		{"timeout above bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.TimeoutSeconds = 3601
		}, "timeout_seconds"},
		{"stream cap below bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.StreamCapBytes = 4095
		}, "stream_cap_bytes"},
		{"stream cap above bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.StreamCapBytes = 16*1024*1024 + 1
		}, "stream_cap_bytes"},
		{"quiescence grace below bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.QuiescenceGraceSeconds = 0
		}, "quiescence_grace_seconds"},
		{"quiescence grace above bound", func(_ *string, _ *string, a *AuthorizeRecord, _ *CloseJournal, _ map[string]any) {
			a.QuiescenceGraceSeconds = 61
		}, "quiescence_grace_seconds"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			onDisk = strings.Repeat("c", 64)
			ws, auth, j, inv, resolved := preSpawnFixture(t)
			cwd := ws
			c.mutate(&ws, &cwd, auth, j, inv)
			err := ValidateSupervisorPreSpawn(ws, cwd, auth, j, inv, resolved)
			switch {
			case c.wantErr == "" && err != nil:
				errf(t, "an untampered run must pass the pre-spawn checks, got %v", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				errf(t, "error = %v, want a refusal naming %q", err, c.wantErr)
			}
		})
	}

	t.Run("relative binary path is refused", func(t *testing.T) {
		onDisk = strings.Repeat("c", 64)
		ws, auth, j, inv, resolved := preSpawnFixture(t)
		resolved.Path, auth.BinaryPath = "backlogit", "backlogit"
		inv["tool"] = map[string]any{"binary_path": "backlogit", "binary_sha256": resolved.SHA256}
		j.Argv = append([]string{"backlogit"}, j.Argv[1:]...)
		j.ArgvSHA256 = ArgvSHA256(j.Argv)
		auth.ArgvSHA256, inv["argv_sha256"] = j.ArgvSHA256, j.ArgvSHA256
		auth.ArgvBoundSHA256 = ComputeBoundArgvSHA256(j.Argv, auth.Nonce)
		if err := ValidateSupervisorPreSpawn(ws, ws, auth, j, inv, resolved); err == nil || !strings.Contains(err.Error(), "binary_sha256") {
			errf(t, "a relative binary path cannot be pinned to the hash-verified binary and must be refused naming binary_sha256, got %v", err)
		}
	})

	t.Run("real binary re-hash", func(t *testing.T) {
		VerifyBinarySHA256Func = origVerify
		ws, auth, j, inv, resolved := preSpawnFixture(t)
		body := []byte("backlogit binary stand-in")
		if err := os.WriteFile(resolved.Path, body, 0o755); err != nil {
			t.Fatal(err)
		}
		sum := sha256Hex(body)
		resolved.SHA256, auth.BinarySHA256 = sum, sum
		inv["tool"] = map[string]any{"binary_path": resolved.Path, "binary_sha256": sum}
		if err := ValidateSupervisorPreSpawn(ws, ws, auth, j, inv, resolved); err != nil {
			errf(t, "a pristine binary must pass, got %v", err)
		}
		if err := os.WriteFile(resolved.Path, append(body, '!'), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := ValidateSupervisorPreSpawn(ws, ws, auth, j, inv, resolved); err == nil || !strings.Contains(err.Error(), "binary_sha256") {
			errf(t, "a binary modified after authorization must be refused naming binary_sha256, got %v", err)
		}
	})

	for _, c := range []struct {
		name   string
		mutate func(m map[string]any)
	}{
		{"argv_sha256", func(m map[string]any) { m["argv_sha256"] = zeros }},
		{"timeout_seconds", func(m map[string]any) { m["timeout_seconds"] = 5 }},
		{"binary_sha256", func(m map[string]any) { m["binary_sha256"] = zeros }},
	} {
		t.Run("supervisor refuses authorize.json with tampered "+c.name, func(t *testing.T) {
			h := newDetachHarness(t, detachConfig{runSupervisor: true, gateSupervisor: true, ackTimeout: 800 * time.Millisecond})
			h.startParent(h.options())
			h.waitSpawn()
			var m map[string]any
			readJSONFile(t, filepath.Join(h.jDir(), AuthorizeFileName), &m)
			c.mutate(m)
			b, _ := json.Marshal(m)
			if err := os.WriteFile(filepath.Join(h.jDir(), AuthorizeFileName), b, 0o600); err != nil {
				t.Fatal(err)
			}
			h.openSupervisor()
			sup := h.waitSupervisor(10 * time.Second)
			if sup.ExitCode == ExitOK || sup.ExitCode == ExitRunning {
				errf(t, "supervisor exit = %d, want a fail-closed refusal: %s", sup.ExitCode, sup.Message)
			}
			out := h.waitResult(15*time.Second, "the parent must stop waiting for a supervisor that refused the run")
			if out.ExitCode == ExitRunning {
				errf(t, "the parent must not report a running supervisor that refused the run")
			}
			if fileExists(filepath.Join(h.jDir(), AckFileName)) {
				errf(t, "no ack.json may be written for tampered authorization")
			}
			if n := h.execs.Load(); n != 0 {
				errf(t, "the ship child must not run (execs=%d)", n)
			}
		})
	}
}

// --- roster 8: redaction and nonce binding ---

func TestArgvSHA256RedactsMessageAndOmitsHostPIDFromCommittedEvidence(t *testing.T) {
	sha := strings.Repeat("b", 40)
	argv := []string{"backlogit", "shipment", "ship", "050-S", "--sha", sha, "--message", "deploy secret-phrase", "--author", "ship"}

	red := RedactArgv(argv)
	if len(red) != len(argv) || len(red) < 8 || red[7] != "[REDACTED_MESSAGE]" {
		failf(t, "RedactArgv = %q, want the value after --message replaced by [REDACTED_MESSAGE]", red)
	}
	if argv[7] != "deploy secret-phrase" {
		errf(t, "RedactArgv must not mutate its input")
	}
	if secret := RedactArgv([]string{"x", "--author", "token=abc123xyz"}); strings.Contains(secret[2], "abc123xyz") || !strings.Contains(secret[2], RedactionMarker) {
		errf(t, "RedactArgv must also apply Redact to every element, got %q", secret)
	}
	if trailing := RedactArgv([]string{"backlogit", "--message"}); len(trailing) != 2 {
		errf(t, "a trailing --message without a value must be preserved, got %q", trailing)
	}

	other := append([]string(nil), argv...)
	other[7] = "a different message"
	if ArgvSHA256(argv) != ArgvSHA256(other) {
		errf(t, "ArgvSHA256 must hash the redacted argv, so the raw --message never influences the digest")
	}
	moved := append([]string(nil), argv...)
	moved[5] = strings.Repeat("c", 40)
	if ArgvSHA256(argv) == ArgvSHA256(moved) {
		errf(t, "ArgvSHA256 must still distinguish a different --sha")
	}

	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	bound := ComputeBoundArgvSHA256(argv, "nonce-1")
	switch {
	case !hex64.MatchString(bound):
		errf(t, "ComputeBoundArgvSHA256 = %q, want 64 lowercase hex", bound)
	case bound != ComputeBoundArgvSHA256(argv, "nonce-1"):
		errf(t, "ComputeBoundArgvSHA256 must be deterministic")
	case bound == ComputeBoundArgvSHA256(argv, "nonce-2"):
		errf(t, "the bound digest must depend on the per-run nonce")
	case bound == ComputeBoundArgvSHA256(moved, "nonce-1"):
		errf(t, "the bound digest must depend on the argv")
	case bound != ComputeBoundArgvSHA256(other, "nonce-1"):
		errf(t, "the bound digest is computed over the redacted argv, so the raw message must not matter")
	case bound == ArgvSHA256(argv):
		errf(t, "the bound digest must be domain-separated from the plain argv digest")
	}
}

// TestCommittedEvidenceRecordsDigestAndToolNeverMessageOrHostPID covers the invoking and final evidence records of
// an attached run, where the supervisor handshake is not involved.
func TestCommittedEvidenceRecordsDigestAndToolNeverMessageOrHostPID(t *testing.T) {
	sha := strings.Repeat("b", 40)
	{
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		inner := ExecuteShipSubprocessFunc
		evPath, _ := BuildEvidencePath(tmp, "050-S", "050-F")
		var invoking map[string]any
		var invokingRaw []byte
		ExecuteShipSubprocessFunc = func(a []string, cwd string, timeout time.Duration) (int, string, string, bool) {
			invokingRaw, _ = os.ReadFile(evPath)
			_ = json.Unmarshal(invokingRaw, &invoking)
			return inner(a, cwd, timeout)
		}
		resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
		origVerify := VerifyBinarySHA256Func
		VerifyBinarySHA256Func = func(string, string) error { return nil }
		t.Cleanup(func() { VerifyBinarySHA256Func = origVerify })
		out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "deploy secret-phrase", Author: "ship", Resolved: resolved, Timeout: 60})
		if out.ExitCode != ExitOK || invoking == nil {
			failf(t, "harness precondition: want exit 0 with an invoking record, got %+v", out)
		}
		j, err := LoadJournal(*out.JournalPath)
		if err != nil {
			failf(t, "journal: %v", err)
		}
		shipArgv := []string{"backlogit", "shipment", "ship", "050-S", "--sha", sha, "--message", "deploy secret-phrase", "--author", "ship"}
		if want := ArgvSHA256(shipArgv); invoking["argv_sha256"] != want || j.ArgvSHA256 != want {
			errf(t, "invoking.argv_sha256 = %v / journal %q, want the redacted-argv digest %s", invoking["argv_sha256"], j.ArgvSHA256, want)
		}
		if invoking["argv_match"] != true {
			errf(t, "invoking.argv_match = %v, want true", invoking["argv_match"])
		}
		tool, _ := invoking["tool"].(map[string]any)
		if tool["binary_path"] != resolved.Path || tool["binary_sha256"] != resolved.SHA256 {
			errf(t, "invoking.tool = %v, want the resolved binary path and digest", invoking["tool"])
		}
		finalRaw, _ := os.ReadFile(evPath)
		for label, raw := range map[string][]byte{"invoking record": invokingRaw, "final record": finalRaw} {
			for _, banned := range []string{"owner_host", "owner_pid", "secret-phrase"} {
				if strings.Contains(string(raw), banned) {
					errf(t, "the %s must not contain %q", label, banned)
				}
			}
		}
	}
}

// --- roster 9: calibration helpers consumed ---

func TestPreCloseRecordsAuthorizeCalibrationFromHelpers(t *testing.T) {
	latency := 60 * time.Second
	t.Setenv(authorizeValidityEnv, "")
	origProbe := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = origProbe })
	gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		return "1.13.0", "5d47e8d", latency, nil
	}
	sha := strings.Repeat("b", 40)

	expect := func(t *testing.T, ws string, validity int) map[string]any {
		t.Helper()
		manifest := gates.EvaluateShipmentCascadeEligibility(ws, "050-S", "").ManifestItemIDs
		return map[string]any{
			"authorize_validity_seconds": float64(validity),
			"authorize_window_seconds":   float64(DefaultAuthorizeWindowSeconds),
			"recommended_timeout_budget": float64(ComputeCascadeTimeoutBudget(len(manifest)+1, latency >= 2*time.Second)),
		}
	}
	check := func(t *testing.T, rec map[string]any, want map[string]any) {
		t.Helper()
		pre, _ := rec["pre_close"].(map[string]any)
		for k, v := range want {
			if pre[k] != v {
				errf(t, "pre_close.%s = %v, want %v", k, pre[k], v)
			}
		}
	}

	t.Run("classify-only", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false)
		if out.ExitCode != ExitOK {
			failf(t, "harness precondition: want exit 0, got %+v", out)
		}
		check(t, readEvidence(t, out), expect(t, tmp, ResolveAuthorizeValiditySeconds(latency)))
	})

	t.Run("attached mutating run", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		inner := ExecuteShipSubprocessFunc
		evPath, _ := BuildEvidencePath(tmp, "050-S", "050-F")
		var invoking map[string]any
		ExecuteShipSubprocessFunc = func(a []string, cwd string, timeout time.Duration) (int, string, string, bool) {
			invoking = loadEvidenceRecordMap(evPath)
			return inner(a, cwd, timeout)
		}
		out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
		if out.ExitCode != ExitOK || invoking == nil {
			failf(t, "harness precondition: want exit 0 with an invoking record, got %+v", out)
		}
		check(t, invoking, expect(t, tmp, ResolveAuthorizeValiditySeconds(latency)))
	})

	t.Run("env override of the validity window", func(t *testing.T) {
		t.Setenv(authorizeValidityEnv, "45")
		tmp, _, _ := engineProbeWorkspace(t)
		out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false)
		if out.ExitCode != ExitOK {
			failf(t, "harness precondition: want exit 0, got %+v", out)
		}
		check(t, readEvidence(t, out), expect(t, tmp, 45))
	})
}

func TestDetachWritesAuthorizeRecordFromCalibratedHelpers(t *testing.T) {
	t0 := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	latency := 60 * time.Second
	t.Setenv(authorizeValidityEnv, "")
	h := newDetachHarness(t, detachConfig{runSupervisor: true, gateSupervisor: true, blockShip: true, latency: latency, fixedNow: t0})
	opts := h.options()
	h.startParent(opts)
	h.waitSpawn()

	var auth AuthorizeRecord
	readJSONFile(t, filepath.Join(h.jDir(), AuthorizeFileName), &auth)
	j := h.journal()
	manifest := gates.EvaluateShipmentCascadeEligibility(h.ws, "050-S", "").ManifestItemIDs
	validity := ResolveAuthorizeValiditySeconds(latency)
	stamp := func(tm time.Time) string { return tm.Format("2006-01-02T15:04:05.000000Z") }
	checks := []struct {
		name      string
		got, want any
	}{
		{"run_id", auth.RunID, j.RunID},
		{"shipment_id", auth.ShipmentID, "050-S"},
		{"feature_id", auth.FeatureID, "050-F"},
		{"parent_pid", auth.ParentPID, os.Getpid()},
		{"validity_seconds", auth.ValiditySeconds, validity},
		{"window_seconds", auth.WindowSeconds, DefaultAuthorizeWindowSeconds},
		{"recommended_timeout_budget", auth.RecommendedTimeoutBudget, ComputeCascadeTimeoutBudget(len(manifest)+1, latency >= 2*time.Second)},
		{"timeout_seconds", auth.TimeoutSeconds, opts.Timeout},
		{"stream_cap_bytes", auth.StreamCapBytes, StreamCapBytes},
		{"quiescence_grace_seconds", auth.QuiescenceGraceSeconds, QuiescenceGraceSeconds},
		{"workspace", auth.Workspace, h.ws},
		{"binary_path", auth.BinaryPath, opts.Resolved.Path},
		{"binary_sha256", auth.BinarySHA256, opts.Resolved.SHA256},
		{"argv_sha256", auth.ArgvSHA256, j.ArgvSHA256},
		{"argv_bound_sha256", auth.ArgvBoundSHA256, ComputeBoundArgvSHA256(j.Argv, auth.Nonce)},
		{"issued_at_utc", auth.IssuedAtUTC, stamp(t0)},
		{"expires_at_utc", auth.ExpiresAtUTC, stamp(t0.Add(time.Duration(validity) * time.Second))},
	}
	for _, c := range checks {
		if c.got != c.want {
			errf(t, "authorize.json %s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if !regexp.MustCompile(`^[0-9a-f]{32,}$`).MatchString(auth.Nonce) {
		errf(t, "authorize.json nonce = %q, want a per-run random hex nonce", auth.Nonce)
	}
	if auth.ArgvBoundSHA256 == "" {
		errf(t, "authorize.json must carry the nonce-bound argv digest")
	}

	h.openSupervisor()
	h.waitResult(10*time.Second, "the detached parent never returned")
	h.releaseShipChild()
	h.waitSupervisor(10 * time.Second)
}
