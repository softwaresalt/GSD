package shipmentclose

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

// neverStartedMessage is the failure text of a detached run whose supervisor never took the run.
const neverStartedMessage = "the supervised run ended: never_started"

// supervisorAckPollInterval is how often the parent checks for ack.json, exit.json, and supervisor liveness.
const supervisorAckPollInterval = 10 * time.Millisecond

// Bounds a supervisor enforces on the parameters read from the (untrusted) authorize.json.
const (
	minAuthorizedTimeoutSeconds = 30
	maxAuthorizedTimeoutSeconds = 3600
	minAuthorizedStreamCapBytes = 4096
	maxAuthorizedStreamCapBytes = 16 * 1024 * 1024
	minAuthorizedQuiescenceSecs = 1
	maxAuthorizedQuiescenceSecs = 60
)

// clearHandshakeFiles removes the handshake records of an earlier run in the pair's journal directory, so a stale
// ack.json or exit.json can never satisfy the new run.
func clearHandshakeFiles(jDir string) {
	for _, name := range []string{AuthorizeFileName, AckFileName, ExitFileName} {
		_ = os.Remove(filepath.Join(jDir, name))
	}
}

// buildSupervisorCommand builds the command that re-executes exe as the detached supervisor, in its own process group.
// The supervisor runs from the workspace and inherits none of the caller's stdio.
func buildSupervisorCommand(exe, workspace, shipmentID, featureID, runID string) *exec.Cmd {
	cmd := exec.Command(exe, "shipment", "cascade-close", "--supervisor-run", runID,
		"--workspace", workspace, "--shipment", shipmentID, "--feature", featureID)
	cmd.Dir = workspace
	configureDetachedSupervisor(cmd)
	return cmd
}

func spawnDetachedSupervisorDefault(workspace, shipmentID, featureID, runID string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("cannot locate the gsd executable: %w", err)
	}
	cmd := buildSupervisorCommand(exe, workspace, shipmentID, featureID, runID)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("cannot start the detached supervisor: %w", err)
	}
	trackSupervisorProcess(cmd)
	return cmd.Process.Pid, nil
}

// supervisorProcs holds the os.Process handle of every supervisor this process spawned, keyed by PID, so a
// startup-failure kill goes through the handle and can never reach an unrelated process that recycled the PID.
var supervisorProcs = struct {
	sync.Mutex
	m map[int]*os.Process
}{m: map[int]*os.Process{}}

// trackSupervisorProcess registers the started cmd's process handle and reaps the child, so a supervisor that dies
// during startup is observable as dead rather than as a zombie; the handle is removed once the child is reaped.
func trackSupervisorProcess(cmd *exec.Cmd) {
	proc := cmd.Process
	supervisorProcs.Lock()
	supervisorProcs.m[proc.Pid] = proc
	supervisorProcs.Unlock()
	go func() {
		_ = cmd.Wait()
		supervisorProcs.Lock()
		if supervisorProcs.m[proc.Pid] == proc {
			delete(supervisorProcs.m, proc.Pid)
		}
		supervisorProcs.Unlock()
	}()
}

func supervisorProcessHandle(pid int) *os.Process {
	supervisorProcs.Lock()
	defer supervisorProcs.Unlock()
	return supervisorProcs.m[pid]
}

func verifyBinarySHA256Default(path, wantSHA256 string) error {
	if !sha256HexRe.MatchString(wantSHA256) {
		return errors.New("the recorded binary_sha256 is not a SHA-256 digest")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot stat the resolved binary: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("the resolved binary %s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot read the resolved binary: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("cannot hash the resolved binary: %w", err)
	}
	if !hmac.Equal([]byte(hex.EncodeToString(h.Sum(nil))), []byte(wantSHA256)) {
		return fmt.Errorf("binary_sha256 mismatch: %s no longer hashes to the recorded digest", path)
	}
	return nil
}

// canonicalPath returns the absolute, symlink-resolved form of p.
func canonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs, nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// validateShipArgv requires the exact `backlogit shipment ship <id> --sha <sha> --message <m> --author <a>` shape, so a
// tampered journal cannot smuggle extra flags or a different shipment into the ship child.
func validateShipArgv(argv []string, shipmentID string) error {
	if len(argv) != 10 || argv[1] != "shipment" || argv[2] != "ship" || argv[4] != "--sha" || argv[6] != "--message" || argv[8] != "--author" {
		return errors.New("argv is not the expected backlogit shipment ship command")
	}
	if argv[3] != shipmentID {
		return errors.New("argv names a different shipment than the run")
	}
	if !sha40Re.MatchString(argv[5]) {
		return errors.New("argv carries a malformed --sha")
	}
	return nil
}

// ValidateSupervisorPreSpawn is the supervisor's fail-closed trust check before it acknowledges and spawns the ship
// child: argv/binary digests agree across authorize.json, the journal, and the invoking record; the binary still hashes
// to its recorded digest; cwd canonically equals the workspace; and the bounded parameters are in range.
// Every input is read from disk and therefore untrusted.
func ValidateSupervisorPreSpawn(workspaceRoot, cwd string, auth *AuthorizeRecord, journal *CloseJournal, invoking map[string]any, resolved ResolvedBinary) error {
	if auth == nil || journal == nil || invoking == nil {
		return errors.New("authorize.json, the journal, and the invoking record are all required")
	}
	if _, err := extractValidSupersedesRunID(invoking); err != nil {
		return err
	}
	if auth.RunID != journal.RunID || auth.ShipmentID != journal.ShipmentID || auth.FeatureID != journal.FeatureID {
		return errors.New("run_id, shipment_id, or feature_id differ between authorize.json and the journal")
	}
	if !nonceRe.MatchString(auth.Nonce) {
		return errors.New("nonce is malformed")
	}

	if !digestEqual(ArgvSHA256(journal.Argv), journal.ArgvSHA256) {
		return errors.New("argv_sha256: the journal argv does not match its recorded digest")
	}
	if !digestEqual(journal.ArgvSHA256, auth.ArgvSHA256) {
		return errors.New("argv_sha256: authorize.json disagrees with the journal")
	}
	invokingDigest, _ := invoking["argv_sha256"].(string)
	if !digestEqual(journal.ArgvSHA256, invokingDigest) {
		return errors.New("argv_sha256: the invoking evidence record disagrees with the journal")
	}
	if !digestEqual(ComputeBoundArgvSHA256(journal.Argv, auth.Nonce), auth.ArgvBoundSHA256) {
		return errors.New("argv_bound_sha256: the nonce-bound argv digest in authorize.json does not match")
	}
	if err := validateShipArgv(journal.Argv, journal.ShipmentID); err != nil {
		return err
	}
	if journal.MergeCommitSHA != "" && journal.MergeCommitSHA != journal.Argv[5] {
		return errors.New("argv carries a different --sha than the journal merge_commit_sha")
	}

	tool, _ := invoking["tool"].(map[string]any)
	invokingBinaryDigest, _ := tool["binary_sha256"].(string)
	invokingBinaryPath, _ := tool["binary_path"].(string)
	if !digestEqual(resolved.SHA256, auth.BinarySHA256) || !digestEqual(resolved.SHA256, invokingBinaryDigest) {
		return errors.New("binary_sha256: the recorded binary digests disagree across authorize.json and the invoking record")
	}
	if resolved.Path == "" || resolved.Path != auth.BinaryPath || resolved.Path != invokingBinaryPath {
		return errors.New("binary_path: the recorded binary path disagrees across authorize.json and the invoking record")
	}
	if !filepath.IsAbs(resolved.Path) {
		return fmt.Errorf("binary_sha256: the recorded binary path %q is not absolute, so the verified binary cannot be pinned", resolved.Path)
	}
	if !samePath(filepath.Clean(journal.Argv[0]), filepath.Clean(resolved.Path)) {
		return errors.New("argv: argv[0] is not the binary that binary_sha256 verifies")
	}
	if err := VerifyBinarySHA256Func(resolved.Path, resolved.SHA256); err != nil {
		return fmt.Errorf("binary_sha256: %w", err)
	}

	wsCanon, err := canonicalPath(workspaceRoot)
	if err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	cwdCanon, err := canonicalPath(cwd)
	if err != nil {
		return fmt.Errorf("cwd: %w", err)
	}
	if !samePath(cwdCanon, wsCanon) {
		return fmt.Errorf("cwd %q is not the workspace %q", cwdCanon, wsCanon)
	}
	if auth.Workspace == "" {
		return errors.New("workspace: authorize.json carries no workspace")
	}
	authWorkspace, err := canonicalPath(auth.Workspace)
	if err != nil || !samePath(authWorkspace, wsCanon) {
		return fmt.Errorf("workspace: authorize.json authorizes %q, not %q", auth.Workspace, wsCanon)
	}

	if auth.TimeoutSeconds < minAuthorizedTimeoutSeconds || auth.TimeoutSeconds > maxAuthorizedTimeoutSeconds {
		return fmt.Errorf("timeout_seconds %d is outside [%d, %d]", auth.TimeoutSeconds, minAuthorizedTimeoutSeconds, maxAuthorizedTimeoutSeconds)
	}
	if auth.StreamCapBytes < minAuthorizedStreamCapBytes || auth.StreamCapBytes > maxAuthorizedStreamCapBytes {
		return fmt.Errorf("stream_cap_bytes %d is outside [%d, %d]", auth.StreamCapBytes, minAuthorizedStreamCapBytes, maxAuthorizedStreamCapBytes)
	}
	if auth.QuiescenceGraceSeconds < minAuthorizedQuiescenceSecs || auth.QuiescenceGraceSeconds > maxAuthorizedQuiescenceSecs {
		return fmt.Errorf("quiescence_grace_seconds %d is outside [%d, %d]", auth.QuiescenceGraceSeconds, minAuthorizedQuiescenceSecs, maxAuthorizedQuiescenceSecs)
	}
	return nil
}

// --- parent side ---

// launchDetachedSupervisor authorizes, spawns, and hands the pair lock to the detached supervisor, then waits for its
// acknowledgement. The caller holds lock; after a successful hand-off its deferred Release is a no-op.
func launchDetachedSupervisor(s cascadeRunState, lock *PairLock, workspaceAbs string, probeLatency time.Duration) CascadeCloseOutcome {
	opts, journal := s.opts, s.journal
	nonce := newNonce()
	validity := ResolveAuthorizeValiditySeconds(probeLatency)
	now := SupervisorNowFunc()
	auth := AuthorizeRecord{
		SchemaVersion:            1,
		RunID:                    journal.RunID,
		Nonce:                    nonce,
		ShipmentID:               opts.ShipmentID,
		FeatureID:                opts.FeatureID,
		ParentPID:                os.Getpid(),
		IssuedAtUTC:              formatHandshakeTime(now),
		ExpiresAtUTC:             formatHandshakeTime(now.Add(time.Duration(validity) * time.Second)),
		ValiditySeconds:          validity,
		WindowSeconds:            DefaultAuthorizeWindowSeconds,
		RecommendedTimeoutBudget: recommendedTimeoutBudget(s.preClass, probeLatency),
		TimeoutSeconds:           s.timeout,
		StreamCapBytes:           StreamCapBytes,
		QuiescenceGraceSeconds:   QuiescenceGraceSeconds,
		Workspace:                workspaceAbs,
		BinaryPath:               opts.Resolved.Path,
		BinarySHA256:             opts.Resolved.SHA256,
		ArgvSHA256:               journal.ArgvSHA256,
		ArgvBoundSHA256:          ComputeBoundArgvSHA256(s.shipArgv, nonce),
	}
	fail := func(supervisorPID int, detail string) CascadeCloseOutcome {
		return failDetachedStartup(s, lock, nonce, supervisorPID, detail)
	}

	if err := WriteAuthorizeRecord(s.jDir, auth); err != nil {
		return fail(0, "cannot write authorize.json: "+err.Error())
	}
	supervisorPID, err := DetachSupervisorSpawner(workspaceAbs, opts.ShipmentID, opts.FeatureID, journal.RunID)
	if err != nil {
		return fail(0, "cannot launch the detached supervisor: "+err.Error())
	}
	if supervisorPID <= 0 {
		return fail(0, "the detached supervisor launch reported no PID")
	}
	journal.WrapperPID = supervisorPID
	if err := SaveJournal(s.jDir, journal); err != nil {
		return fail(supervisorPID, "cannot record the supervisor PID: "+err.Error())
	}
	if SupervisorBeforeHandOffHook != nil {
		SupervisorBeforeHandOffHook()
	}
	if err := lock.HandOffTo(supervisorPID); err != nil {
		return fail(supervisorPID, "cannot hand off the pair lock: "+err.Error())
	}
	if !awaitSupervisorAck(s.jDir, journal.RunID, nonce, supervisorPID) {
		return fail(supervisorPID, "")
	}
	return CascadeCloseOutcome{
		ExitCode:          ExitRunning,
		Message:           "detached cascade-close supervisor started (status: running)",
		EvidencePath:      strPtr(s.evPath),
		JournalPath:       strPtr(s.jDir),
		PhaseWritten:      strPtr("invoking"),
		ClassifierVerdict: strPtr("CASCADE"),
		EngineVerdict:     strPtr(s.engineVerdict),
		SelectedClosePath: strPtr("cascade"),
	}
}

// supervisorAcknowledged reports whether a valid ack.json for this run and nonce exists.
func supervisorAcknowledged(jDir, runID, nonce string) bool {
	var ack AckRecord
	if readTrustedJSON(filepath.Join(jDir, AckFileName), &ack) != nil {
		return false
	}
	return ack.RunID == runID && hmac.Equal([]byte(ack.Nonce), []byte(nonce))
}

// supervisorExited reports whether the supervisor already wrote exit.json for this run.
func supervisorExited(jDir, runID string) bool {
	var rec ExitRecord
	if readTrustedJSON(filepath.Join(jDir, ExitFileName), &rec) != nil {
		return false
	}
	return rec.RunID == runID
}

// awaitSupervisorAck waits up to DefaultSupervisorAckTimeout for ack.json, giving up early when the supervisor wrote
// exit.json without acknowledging or died. A final ack check follows every give-up condition.
func awaitSupervisorAck(jDir, runID, nonce string, supervisorPID int) bool {
	deadline := time.Now().Add(DefaultSupervisorAckTimeout)
	for {
		if supervisorAcknowledged(jDir, runID, nonce) {
			return true
		}
		if supervisorExited(jDir, runID) {
			return supervisorAcknowledged(jDir, runID, nonce)
		}
		if !IsProcessAlive(supervisorPID) {
			return supervisorAcknowledged(jDir, runID, nonce)
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(supervisorAckPollInterval)
	}
}

// terminateSupervisor kills a supervisor that never acknowledged and reports whether it is confirmed gone. It kills
// only that single process, never a process group, never the calling process, and it kills through the handle the
// spawner registered so a recycled PID cannot reach an unrelated process; it falls back to a PID lookup only when no
// handle is registered. An unconfirmed process (including one it refuses to signal) reports false.
func terminateSupervisor(pid int) bool {
	if pid <= 0 {
		return true
	}
	if pid == 1 || pid == os.Getpid() {
		return false
	}
	handle := supervisorProcessHandle(pid)
	tracked := handle != nil
	if handle == nil {
		if !IsProcessAlive(pid) {
			return true
		}
		p, err := os.FindProcess(pid)
		if err != nil {
			return false
		}
		handle = p
	}
	if err := handle.Kill(); errors.Is(err, os.ErrProcessDone) {
		return true
	}
	gone := func() bool {
		if tracked {
			return supervisorProcessHandle(pid) != handle
		}
		return !IsProcessAlive(pid)
	}
	deadline := time.Now().Add(KillWaitDuration)
	for !gone() && time.Now().Before(deadline) {
		time.Sleep(supervisorAckPollInterval)
	}
	return gone()
}

// leftForOperatorRecovery is the fail-closed outcome for a run whose supervisor cannot be proven gone or may already
// have spawned the ship child: nothing is rolled back and the pair lock stays in place.
func leftForOperatorRecovery(s cascadeRunState, msg string) CascadeCloseOutcome {
	return CascadeCloseOutcome{
		ExitCode:          ExitLocked,
		Message:           msg,
		EvidencePath:      strPtr(s.evPath),
		JournalPath:       strPtr(s.jDir),
		PhaseWritten:      strPtr("invoking"),
		ClassifierVerdict: strPtr("CASCADE"),
		EngineVerdict:     strPtr(s.engineVerdict),
		SelectedClosePath: strPtr("cascade"),
		RecoveryAvailable: boolPtr(true),
		Failures:          []string{msg},
	}
}

// supervisorRefusalDetail returns the cause a supervisor recorded in exit.json when it refused the run after it
// attached the lock, or "" when exit.json is absent, belongs to another run, or is a never_started record.
func supervisorRefusalDetail(jDir, runID string) string {
	var rec ExitRecord
	if readTrustedJSON(filepath.Join(jDir, ExitFileName), &rec) != nil || rec.RunID != runID || rec.State != supervisorRefusedState || len(rec.Failures) == 0 {
		return ""
	}
	return rec.Failures[0]
}

func supervisorRefusalExit(jDir, runID string) (ExitRecord, bool) {
	var rec ExitRecord
	if readTrustedJSON(filepath.Join(jDir, ExitFileName), &rec) != nil ||
		rec.RunID != runID || rec.State != supervisorRefusedState {
		return ExitRecord{}, false
	}
	return rec, true
}

// failDetachedStartup performs the startup-failure cleanup: it revokes the authorization and terminates a supervisor
// that never acknowledged, records never_started (evidence rolled back from invoking to pre_close), and reclaims the
// pair lock. If the supervisor cannot be confirmed gone, nothing is rolled back and the run is left for operator
// recovery. detail, when set, names the hard error that prevented the launch.
func failDetachedStartup(s cascadeRunState, lock *PairLock, nonce string, supervisorPID int, detail string) CascadeCloseOutcome {
	authPath := filepath.Join(s.jDir, AuthorizeFileName)
	// Revoked before the kill so a late supervisor cannot proceed, and again after it for a write that raced the kill.
	_ = os.Remove(authPath)
	if !terminateSupervisor(supervisorPID) {
		return leftForOperatorRecovery(s, fmt.Sprintf("the detached supervisor (PID %d) could not be confirmed terminated; the close may still start, so the evidence and pair lock are left intact: run `--recover --dry-run` once it is quiescent", supervisorPID))
	}
	_ = os.Remove(authPath)
	if supervisorPID > 0 && supervisorAcknowledged(s.jDir, s.journal.RunID, nonce) {
		// The supervisor acknowledged just before it was terminated, so its ship child may already be running
		// unsupervised: rolling back would be a lie, so the run is left for operator recovery with the lock intact.
		return leftForOperatorRecovery(s, "the detached supervisor acknowledged the run but was terminated; the close may still be running, so run `--recover --dry-run` once it is quiescent")
	}
	if detail == "" {
		detail = supervisorRefusalDetail(s.jDir, s.journal.RunID)
	}
	if refusal, ok := supervisorRefusalExit(s.jDir, s.journal.RunID); ok &&
		refusal.ExitCode == ExitLocked &&
		len(refusal.Failures) > 0 &&
		strings.Contains(refusal.Failures[0], "supersedes_run_id") {
		if err := lock.ReclaimAndRelease(); err != nil {
			refusal.Failures = append(refusal.Failures, "pair lock cleanup: "+err.Error())
		}
		return CascadeCloseOutcome{
			ExitCode:          ExitLocked,
			Message:           detail,
			EvidencePath:      strPtr(s.evPath),
			JournalPath:       strPtr(s.jDir),
			PhaseWritten:      strPtr("invoking"),
			ClassifierVerdict: strPtr("CASCADE"),
			EngineVerdict:     strPtr(s.engineVerdict),
			SelectedClosePath: strPtr("cascade"),
			RecoveryAvailable: boolPtr(false),
			Failures:          refusal.Failures,
		}
	}
	out := recordNeverStarted(s.opts.Workspace, s.journal, s.evPath, s.jDir, s.engineVerdict, detail)
	if err := lock.ReclaimAndRelease(); err != nil {
		out.Failures = append(out.Failures, "pair lock cleanup: "+err.Error())
	}
	return out
}

// --- never_started ---

// rollbackInvokingEvidence flips this run's invoking evidence record back to pre_close. It is idempotent and
// refuses to touch a record that belongs to another run or is in any other phase.
func rollbackInvokingEvidence(workspaceRoot, shipmentID, featureID, runID string) error {
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return err
	}
	rec, _, exists, readErr := readVerifiedEvidenceRecord(evPath)
	if readErr != nil {
		return readErr
	}
	if !exists {
		return errors.New("the evidence record is missing")
	}
	recShipment, ok := rec["shipment_id"].(string)
	if !ok || recShipment != shipmentID {
		return errors.New("the evidence record belongs to a different shipment")
	}
	recFeature, ok := rec["feature_id"].(string)
	if !ok || recFeature != featureID {
		return errors.New("the evidence record belongs to a different feature")
	}
	if _, err := extractValidSupersedesRunID(rec); err != nil {
		return err
	}
	if rec["run_id"] != runID {
		return errors.New("the evidence record belongs to a different run")
	}
	switch rec["phase"] {
	case "pre_close":
		return nil
	case "invoking":
	default:
		return fmt.Errorf("the evidence record is in phase %v, not invoking", rec["phase"])
	}
	rec["phase"] = "pre_close"
	delete(rec, "argv_sha256")
	delete(rec, "argv_match")
	_, err = WriteEvidenceRecord(workspaceRoot, shipmentID, featureID, rec)
	return err
}

// recordNeverStarted rolls the evidence back to pre_close and records never_started in the journal and exit.json.
func recordNeverStarted(workspaceRoot string, journal *CloseJournal, evPath, jDir, engineVerdict, detail string) CascadeCloseOutcome {
	message := neverStartedMessage
	if detail != "" {
		message = detail + "; " + neverStartedMessage
	}
	failures := []string{message}
	phase, recoverable := "pre_close", false
	if err := rollbackInvokingEvidence(workspaceRoot, journal.ShipmentID, journal.FeatureID, journal.RunID); err != nil {
		var pErr *PersistError
		if errors.As(err, &pErr) && pErr.ExitCode == ExitLocked {
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           err.Error(),
				EvidencePath:      strPtr(evPath),
				JournalPath:       strPtr(jDir),
				PhaseWritten:      strPtr("invoking"),
				ClassifierVerdict: strPtr("CASCADE"),
				EngineVerdict:     strPtr(engineVerdict),
				SelectedClosePath: strPtr("cascade"),
				RecoveryAvailable: boolPtr(true),
				Failures:          []string{message, "evidence rollback: " + err.Error()},
			}
		}
		// The evidence still reads invoking, so the run must not claim pre_close: it stays recoverable.
		failures = append(failures, "evidence rollback: "+err.Error())
		phase, recoverable = "invoking", true
	}
	exitCode, outcome := DeriveCloseExitCode("pre_close", false, nil, "", false, true)
	journal.State = OutcomeNeverStarted
	journal.Outcome = outcome
	journal.PhaseWritten = phase
	journal.ExitCode = &exitCode
	journal.Failures = failures
	journal.ClassifierVerdict = "CASCADE"
	journal.EngineVerdict = engineVerdict
	journal.SelectedClosePath = "cascade"
	journal.PostconditionVerdict = ""
	journal.FinishedAtUTC = UTCNow()
	if err := SaveJournal(jDir, journal); err != nil {
		failures = append(failures, "journal: "+err.Error())
	}
	if err := WriteExitRecord(jDir, OutcomeNeverStarted, exitCode, phase, failures); err != nil {
		failures = append(failures, "exit.json: "+err.Error())
	}
	return CascadeCloseOutcome{
		ExitCode:          exitCode,
		Message:           message,
		EvidencePath:      strPtr(evPath),
		JournalPath:       strPtr(jDir),
		PhaseWritten:      strPtr(phase),
		ClassifierVerdict: strPtr("CASCADE"),
		EngineVerdict:     strPtr(engineVerdict),
		SelectedClosePath: strPtr("cascade"),
		RecoveryAvailable: boolPtr(recoverable),
		Failures:          failures,
	}
}

// --- supervisor side ---

// supervisorRefusedState is the exit.json state of a supervisor that attached the pair lock but refused the run.
const supervisorRefusedState = "refused"

// RunDetachedSupervisor is the body of the detached supervisor process for one handed-off run.
func RunDetachedSupervisor(workspaceRoot, shipmentID, featureID, runID string) CascadeCloseOutcome {
	var jDir string
	attached := false
	refuse := func(code int, format string, args ...any) CascadeCloseOutcome {
		msg := fmt.Sprintf(format, args...)
		if attached {
			// The parent is waiting on this run: persist the cause so its never_started record and --poll carry it.
			_ = writeExitRecordFor(jDir, runID, supervisorRefusedState, code, "invoking", []string{msg})
		}
		return CascadeCloseOutcome{ExitCode: code, Message: msg, Failures: []string{msg}}
	}
	if err := validateCascadeIdentifiers(shipmentID, featureID, "", false); err != nil {
		return refuse(ExitInput, "%v", err)
	}
	if !runIDRe.MatchString(runID) {
		return refuse(ExitInput, "--supervisor-run must be a 32-character lowercase hex run id")
	}
	jDir = JournalDir(workspaceRoot, shipmentID, featureID)
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return refuse(ExitInput, "%v", err)
	}
	if _, err := EnsureTrustedDirectory(workspaceRoot, jDir); err != nil {
		return refuse(ExitInput, "untrusted journal directory: %v", err)
	}
	auth, err := LoadAuthorizeRecord(jDir)
	if err != nil {
		return refuse(ExitInput, "cannot load the authorization: %v", err)
	}
	if auth.RunID != runID || auth.ShipmentID != shipmentID || auth.FeatureID != featureID {
		return refuse(ExitInput, "authorize.json does not belong to run %s", runID)
	}

	supervisorPID := SupervisorPIDFunc()
	supLock, err := AttachPairLock(workspaceRoot, shipmentID, featureID, runID, auth.ParentPID, supervisorPID)
	if err != nil {
		return refuse(ExitLocked, "cannot attach the pair lock: %v", err)
	}
	attached = true
	defer supLock.Release()

	// stillHeld re-verifies, immediately before an irreversible step, that the parent did not revoke the authorization
	// and that this supervisor still owns the pair lock for this run.
	stillHeld := func() error {
		cur, err := LoadAuthorizeRecord(jDir)
		if err != nil {
			return fmt.Errorf("authorize.json is no longer readable: %w", err)
		}
		if cur.RunID != runID || !hmac.Equal([]byte(cur.Nonce), []byte(auth.Nonce)) || cur.ExpiresAtUTC != auth.ExpiresAtUTC ||
			!digestEqual(cur.ArgvSHA256, auth.ArgvSHA256) || !digestEqual(cur.ArgvBoundSHA256, auth.ArgvBoundSHA256) {
			return errors.New("authorize.json no longer matches the authorization this supervisor accepted")
		}
		return supLock.verifyOwnedBy(supervisorPID)
	}

	// The parent finishes writing the journal before it hands the lock off, so the records are read only now.
	journal, err := LoadJournal(jDir)
	if err != nil {
		return refuse(ExitInput, "cannot load the journal: %v", err)
	}
	if journal.RunID != runID {
		return refuse(ExitInput, "the journal belongs to a different run")
	}
	invoking, _, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
	if readErr != nil || !exists || invoking == nil || invoking["phase"] != "invoking" || invoking["run_id"] != runID {
		return refuse(ExitInput, "the evidence record is not this run's invoking record")
	}
	supersedesRunID, lineageErr := extractValidSupersedesRunID(invoking)
	if lineageErr != nil {
		return refuse(ExitLocked, "%v", lineageErr)
	}
	if invoking["closure_mode"] == "in_branch" {
		return refuse(ExitInput, `closure_mode "in_branch" cannot run in the detached supervisor`)
	}
	tool, _ := invoking["tool"].(map[string]any)
	binaryPath, _ := tool["binary_path"].(string)
	binarySHA, _ := tool["binary_sha256"].(string)
	resolved := ResolvedBinary{Path: binaryPath, SHA256: binarySHA}
	engineVerdict, _ := invoking["engine_verdict"].(string)
	if engineVerdict == "" || len(engineVerdict) > 64 {
		return refuse(ExitInput, "the invoking record carries no usable engine_verdict")
	}

	cwd, err := SupervisorGetwdFunc()
	if err != nil {
		return refuse(ExitInput, "cannot determine the working directory: %v", err)
	}
	if err := ValidateSupervisorPreSpawn(workspaceRoot, cwd, auth, journal, invoking, resolved); err != nil {
		code := ExitInput
		var pErr *PersistError
		if errors.As(err, &pErr) {
			code = pErr.ExitCode
		}
		return refuse(code, "supervisor pre-spawn trust check failed: %v", err)
	}

	// Pre-invocation state is captured here, after the parent's last classification but before any mutation.
	preClass := gates.EvaluateShipmentCascadeEligibility(workspaceRoot, shipmentID, "")
	if !preClass.EligibleForCascadeShip {
		return refuse(ExitRevalidationDrift, "HALT — cascade pre-invocation revalidation drift detected before the ship child spawned")
	}
	sim := gates.SimulateCascadeShipSemantics(workspaceRoot, shipmentID, "")
	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	delibPlan := gates.ComputeLinkedDeliberationDisposition(workspaceRoot, shipmentID, engineVerdict, storageRoot)
	if corrupt, ids := delibPlan.HasCorruptOrAmbiguous(); corrupt {
		return refuse(ExitRevalidationDrift, "HALT — cascade pre-invocation revalidation drift detected before the ship child spawned: linked deliberation(s) %s are corrupt or dual-homed (INV-12)", strings.Join(ids, ", "))
	}

	if err := stillHeld(); err != nil {
		return refuse(ExitLocked, "the authorization or pair lock was lost before the acknowledgement: %v", err)
	}
	ack, err := AcknowledgeAndExtendAuthorize(jDir, auth, SupervisorNowFunc(), DefaultAuthorizeWindowSeconds)
	if errors.Is(err, ErrAuthorizeExpired) {
		return recordNeverStarted(workspaceRoot, journal, evPath, jDir, engineVerdict, "")
	}
	if err != nil {
		return refuse(ExitInput, "cannot acknowledge the authorization: %v", err)
	}
	if extended, err := time.Parse(time.RFC3339Nano, ack.ExtendedExpiresAtUTC); err != nil || SupervisorNowFunc().After(extended) {
		return recordNeverStarted(workspaceRoot, journal, evPath, jDir, engineVerdict, "")
	}
	if err := stillHeld(); err != nil {
		return refuse(ExitLocked, "the authorization or pair lock was lost before the ship child spawned: %v", err)
	}

	journal.WrapperPID = supervisorPID
	closureMode, _ := invoking["closure_mode"].(string)
	lastCodeAffectingHead, _ := invoking["last_code_affecting_head"].(string)
	out := executeSupervisedClose(cascadeRunState{
		opts: RunCascadeCloseOptions{
			Workspace: workspaceRoot, ShipmentID: shipmentID, FeatureID: featureID,
			MergeSHA: journal.Argv[5], ClosureMode: closureMode, LastCodeAffectingHead: lastCodeAffectingHead,
			Resolved: resolved, Timeout: auth.TimeoutSeconds, Detach: true,
		},
		shipArgv: journal.Argv, timeout: auth.TimeoutSeconds, journal: journal, jDir: jDir, evPath: evPath,
		engineVerdict: engineVerdict, capturedAt: invoking["captured_at"], preCloseRecord: invoking["pre_close"],
		preClass: preClass, sim: sim, delibPlan: delibPlan,
		preSnaps:        gates.CaptureMemberSnapshots(storageRoot, preClass.ManifestItemIDs),
		outSnaps:        gates.CaptureMemberSnapshots(storageRoot, preClass.OutOfManifestDescendantIDs),
		delibSnaps:      gates.CaptureMemberSnapshots(storageRoot, delibPlan.DeliberationIDs()),
		storageRoot:     storageRoot,
		supersedesRunID: supersedesRunID,
	})
	if err := WriteExitRecord(jDir, journal.State, out.ExitCode, derefString(out.PhaseWritten), out.Failures); err != nil {
		out.Failures = append(out.Failures, "exit.json: "+err.Error())
	}
	return out
}
