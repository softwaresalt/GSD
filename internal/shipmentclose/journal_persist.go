package shipmentclose

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// NormalizeCloseJSONBytes normalizes serialized close JSON bytes for targetPath
// using safefs.NormalizeManagedTextBytesForPath.
func NormalizeCloseJSONBytes(targetPath string, data []byte) []byte {
	return safefs.NormalizeManagedTextBytesForPath(targetPath, data)
}

// Constants for journal and persistence.
const (
	JournalSuffix    = ".journal"
	MaxJSONBytes     = 64 * 1024
	StreamCapBytes   = 8 * 1024 * 1024
	TruncationMarker = "\n[gsd: journal stream truncated at the capture cap]\n"
)

var (
	// ValidJournalStates is the closed set of journal states.
	ValidJournalStates = map[string]bool{
		"pre_close": true,
		"spawned":   true,
		"complete":  true,
		"timed_out": true,
		"failed":    true,
		"abandoned": true,
		"recovered": true,
		// never_started: the detached supervisor never took the run; the evidence was rolled back to pre_close.
		"never_started": true,
	}
	TerminalJournalStates = map[string]bool{
		"complete":      true,
		"timed_out":     true,
		"failed":        true,
		"abandoned":     true,
		"recovered":     true,
		"never_started": true,
	}
	ActiveJournalStates = map[string]bool{
		"pre_close": true,
		"spawned":   true,
	}
)

// JournalError represents an error reading or writing a cascade-close journal.
type JournalError struct {
	Reason  string
	Message string
}

func (e *JournalError) Error() string { return e.Message }

// PersistError represents a persistence or lock error with an associated exit code.
type PersistError struct {
	ExitCode int
	Message  string
}

func (e *PersistError) Error() string { return e.Message }

// NewRunID generates a 32-char lowercase hex run ID.
func NewRunID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// UTCNow returns the current UTC timestamp in ISO-8601 format with 'Z'.
func UTCNow() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
}

// ArgvSHA256 computes the SHA-256 digest of the redacted form of a command argv slice, so the raw --message
// never influences a digest that is committed to evidence.
func ArgvSHA256(argv []string) string {
	b, _ := json.Marshal(RedactArgv(argv))
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func resolveDeepestExistingDir(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	head := abs
	var tail []string
	for {
		parent := filepath.Dir(head)
		name := filepath.Base(head)
		if name == "" || parent == head {
			return abs, nil
		}
		tail = append(tail, name)
		head = parent
		if resolvedHead, err := filepath.EvalSymlinks(head); err == nil {
			parts := []string{resolvedHead}
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), nil
		}
	}
}

// EnsureTrustedDirectory creates dirPath under workspaceRoot after verifying no component is a symlink/reparse point.
func EnsureTrustedDirectory(workspaceRoot, dirPath string) (string, error) {
	wsAbs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", &PersistError{ExitCode: ExitInput, Message: err.Error()}
	}
	if backlogroot.IsSymlinkOrReparsePoint(wsAbs) {
		return "", &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("workspace root %s is a symlink or reparse point", wsAbs)}
	}
	wsResolved, err := resolveDeepestExistingDir(wsAbs)
	if err != nil {
		wsResolved = wsAbs
	}
	targetRaw := dirPath
	if !filepath.IsAbs(dirPath) {
		targetRaw = filepath.Join(wsResolved, filepath.FromSlash(dirPath))
	}
	targetAbs, err := resolveDeepestExistingDir(targetRaw)
	if err != nil {
		targetAbs = targetRaw
	}
	rel, err := filepath.Rel(wsResolved, targetAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("path %s escapes workspace %s", targetAbs, wsResolved)}
	}
	cur := wsResolved
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		if backlogroot.IsSymlinkOrReparsePoint(cur) {
			return "", &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("directory component %s is a symlink or reparse point", cur)}
		}
		if info, err := os.Lstat(cur); err == nil {
			if !info.IsDir() {
				return "", &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("component %s is not a directory", cur)}
			}
		} else if os.IsNotExist(err) {
			if err := os.Mkdir(cur, 0o700); err != nil && !os.IsExist(err) {
				return "", &PersistError{ExitCode: ExitInput, Message: err.Error()}
			}
		} else {
			return "", &PersistError{ExitCode: ExitInput, Message: err.Error()}
		}
	}
	return cur, nil
}

// JournalDir returns .gsd/gates/cascade-close/{shipmentID}-{featureID}.journal under workspaceRoot.
func JournalDir(workspaceRoot, shipmentID, featureID string) string {
	return filepath.Join(workspaceRoot, ".gsd", "gates", "cascade-close", fmt.Sprintf("%s-%s.journal", shipmentID, featureID))
}

// LockFilePath returns .gsd/gates/cascade-close/{shipmentID}-{featureID}.lock under workspaceRoot.
func LockFilePath(workspaceRoot, shipmentID, featureID string) string {
	return filepath.Join(workspaceRoot, ".gsd", "gates", "cascade-close", fmt.Sprintf("%s-%s.lock", shipmentID, featureID))
}

// CloseJournal represents the durable state of a cascade-close run.
type CloseJournal struct {
	SchemaVersion        int            `json:"schema_version"`
	RunID                string         `json:"run_id"`
	ShipmentID           string         `json:"shipment_id"`
	FeatureID            string         `json:"feature_id"`
	MergeCommitSHA       string         `json:"merge_commit_sha"`
	State                string         `json:"state"`
	Mode                 string         `json:"mode"`
	WrapperPID           int            `json:"wrapper_pid"`
	ChildPID             *int           `json:"child_pid,omitempty"`
	Host                 string         `json:"host"`
	CreatedAtUTC         string         `json:"created_at_utc"`
	UpdatedAtUTC         string         `json:"updated_at_utc"`
	StartedAtUTC         string         `json:"started_at_utc,omitempty"`
	FinishedAtUTC        string         `json:"finished_at_utc,omitempty"`
	TimeoutSeconds       int            `json:"timeout_seconds"`
	CallerWaitSeconds    *int           `json:"caller_wait_seconds,omitempty"`
	Argv                 []string       `json:"argv"`
	ArgvSHA256           string         `json:"argv_sha256"`
	ExitCode             *int           `json:"exit_code,omitempty"`
	TimedOut             bool           `json:"timed_out"`
	Outcome              string         `json:"outcome,omitempty"`
	OutcomeSource        string         `json:"outcome_source,omitempty"`
	ClassifierVerdict    string         `json:"classifier_verdict,omitempty"`
	EngineVerdict        string         `json:"engine_verdict,omitempty"`
	SelectedClosePath    string         `json:"selected_close_path,omitempty"`
	PostconditionVerdict string         `json:"postcondition_verdict,omitempty"`
	PhaseWritten         string         `json:"phase_written,omitempty"`
	EvidencePath         string         `json:"evidence_path,omitempty"`
	PreCloseSnapshot     map[string]any `json:"pre_close_snapshot,omitempty"`
	Failures             []string       `json:"failures,omitempty"`
}

// CreateJournal creates or overwrites a CloseJournal in the pair's journal directory.
func CreateJournal(workspaceRoot, shipmentID, featureID, mergeSHA, mode string, timeout int, callerWait *int, argv []string) (*CloseJournal, string, error) {
	jDirPath := JournalDir(workspaceRoot, shipmentID, featureID)
	trustedDir, err := EnsureTrustedDirectory(workspaceRoot, jDirPath)
	if err != nil {
		return nil, "", err
	}
	now := UTCNow()
	j := &CloseJournal{
		SchemaVersion:     1,
		RunID:             NewRunID(),
		ShipmentID:        shipmentID,
		FeatureID:         featureID,
		MergeCommitSHA:    mergeSHA,
		State:             "pre_close",
		Mode:              mode,
		WrapperPID:        os.Getpid(),
		Host:              CurrentHost(),
		CreatedAtUTC:      now,
		UpdatedAtUTC:      now,
		TimeoutSeconds:    timeout,
		CallerWaitSeconds: callerWait,
		Argv:              argv,
		ArgvSHA256:        ArgvSHA256(argv),
	}
	if err := SaveJournal(trustedDir, j); err != nil {
		return nil, "", err
	}
	return j, trustedDir, nil
}

// SaveJournal atomically writes CloseJournal to meta.json (and outcome.json if terminal) in journalDir.
func SaveJournal(journalDir string, j *CloseJournal) error {
	j.UpdatedAtUTC = UTCNow()
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	metaPath := filepath.Join(journalDir, "meta.json")
	if err := AtomicWriteBytes(metaPath, NormalizeCloseJSONBytes(metaPath, append(b, '\n'))); err != nil {
		return err
	}
	if TerminalJournalStates[j.State] && j.ExitCode != nil {
		outcomePayload := map[string]any{
			"schema_version": 1,
			"run_id":         j.RunID,
			"exit_code":      *j.ExitCode,
			"outcome":        j.Outcome,
			"finalizer":      "wrapper",
			"written_at":     j.UpdatedAtUTC,
		}
		ob, _ := json.MarshalIndent(outcomePayload, "", "  ")
		outcomePath := filepath.Join(journalDir, "outcome.json")
		_ = AtomicWriteBytes(outcomePath, NormalizeCloseJSONBytes(outcomePath, append(ob, '\n')))
	}
	return nil
}

// LoadJournal reads CloseJournal from meta.json in journalDir.
func LoadJournal(journalDir string) (*CloseJournal, error) {
	metaPath := filepath.Join(journalDir, "meta.json")
	if backlogroot.IsSymlinkOrReparsePoint(journalDir) || backlogroot.IsSymlinkOrReparsePoint(metaPath) {
		return nil, &JournalError{Reason: "untrusted", Message: "journal path or meta.json is a symlink or reparse point"}
	}
	info, err := os.Stat(metaPath)
	if err != nil {
		return nil, &JournalError{Reason: "missing", Message: err.Error()}
	}
	if !info.Mode().IsRegular() || info.Size() > MaxJSONBytes {
		return nil, &JournalError{Reason: "invalid", Message: "meta.json is not a regular file or exceeds size cap"}
	}
	var raw []byte
	err = retryTransientFileOp(func() error {
		var readErr error
		raw, readErr = os.ReadFile(metaPath)
		return readErr
	})
	if err != nil {
		return nil, &JournalError{Reason: "io", Message: err.Error()}
	}
	var j CloseJournal
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, &JournalError{Reason: "torn", Message: "meta.json is not valid JSON"}
	}
	if j.RunID == "" {
		return nil, &JournalError{Reason: "invalid", Message: "meta.json carries no run_id"}
	}
	return &j, nil
}

// PairLock represents an exclusive single-flight lock for a (shipmentID, featureID) pair.
type PairLock struct {
	Path       string `json:"-"`
	RunID      string `json:"run_id"`
	ShipmentID string `json:"shipment_id"`
	FeatureID  string `json:"feature_id"`
	OwnerPID   int    `json:"owner_pid"`
	Host       string `json:"host"`
	AcquiredAt string `json:"acquired_at"`
	Mode       string `json:"mode"`

	handedOff bool
}

// AcquirePairLock acquires an exclusive O_CREATE|O_EXCL lock for (shipmentID, featureID).
func AcquirePairLock(workspaceRoot, shipmentID, featureID, runID, mode string) (*PairLock, error) {
	lockDir := filepath.Join(workspaceRoot, ".gsd", "gates", "cascade-close")
	if _, err := EnsureTrustedDirectory(workspaceRoot, lockDir); err != nil {
		return nil, err
	}
	lockPath := LockFilePath(workspaceRoot, shipmentID, featureID)
	if backlogroot.IsSymlinkOrReparsePoint(lockPath) {
		return nil, &PersistError{ExitCode: ExitLocked, Message: fmt.Sprintf("lock path %s is a symlink or reparse point", lockPath)}
	}
	lock := &PairLock{
		Path:       lockPath,
		RunID:      runID,
		ShipmentID: shipmentID,
		FeatureID:  featureID,
		OwnerPID:   os.Getpid(),
		Host:       CurrentHost(),
		AcquiredAt: UTCNow(),
		Mode:       mode,
	}
	b, _ := json.MarshalIndent(lock, "", "  ")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return nil, &PersistError{ExitCode: ExitLocked, Message: fmt.Sprintf("pair lock %s is already held", lockPath)}
		}
		return nil, &PersistError{ExitCode: ExitInput, Message: err.Error()}
	}
	_, writeErr := f.Write(append(b, '\n'))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(lockPath)
		return nil, &PersistError{ExitCode: ExitInput, Message: "failed to write pair lock"}
	}
	return lock, nil
}

// ObservePairLock reads an existing PairLock without modifying it.
func ObservePairLock(workspaceRoot, shipmentID, featureID string) (*PairLock, bool, error) {
	lockPath := LockFilePath(workspaceRoot, shipmentID, featureID)
	if backlogroot.IsSymlinkOrReparsePoint(lockPath) {
		return nil, true, &PersistError{ExitCode: ExitLocked, Message: "lock file is a symlink or reparse point"}
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, true, err
	}
	var lock PairLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return nil, true, err
	}
	lock.Path = lockPath
	return &lock, true, nil
}

// Release removes the PairLock file when this process still holds it. It is a no-op after HandOffTo, and it never
// removes a lock that has since been taken over by a different run.
func (l *PairLock) Release() {
	if l == nil || l.Path == "" || l.handedOff {
		return
	}
	if l.RunID != "" {
		var raw []byte
		gone := false
		err := retryTransientFileOp(func() error {
			var rerr error
			raw, rerr = os.ReadFile(l.Path)
			if os.IsNotExist(rerr) {
				gone = true
				return nil
			}
			return rerr
		})
		switch {
		case err == nil && gone:
			return // the lock file no longer exists
		case err == nil:
			var cur PairLock
			if json.Unmarshal(raw, &cur) == nil && cur.RunID != "" && cur.RunID != l.RunID {
				return
			}
		default:
			// Ownership cannot be verified, so the lock is left for the operator rather than removed blindly.
			return
		}
	}
	_ = removeLockFile(l.Path)
}

// removeLockFile removes path, retrying transient failures (an antivirus or indexer briefly holding the file open on
// Windows) with the same bounded helper AtomicWriteBytes uses. A file that is already gone is success.
func removeLockFile(path string) error {
	return retryTransientFileOp(func() error {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
}

// Sentinel failures of the detached-supervisor handshake.
var (
	// ErrLockHandoffTimeout means the parent never completed HandOffTo within DefaultLockHandoffTimeout.
	ErrLockHandoffTimeout = errors.New("pair lock hand-off barrier timed out")
	// ErrLockHandoffRunMismatch means the pair lock belongs to a different run.
	ErrLockHandoffRunMismatch = errors.New("pair lock run_id does not match the supervised run")
	// ErrLockHandoffLockLost means the pair lock disappeared, or became unreadable, during the barrier.
	ErrLockHandoffLockLost = errors.New("pair lock disappeared during the hand-off barrier")
	// ErrLockHandoffOwnerMismatch means the pair lock is owned by neither the parent nor the supervisor.
	ErrLockHandoffOwnerMismatch = errors.New("pair lock is owned by neither the parent nor the supervisor")
	// ErrAuthorizeExpired means the authorization validity window elapsed before acknowledgement.
	ErrAuthorizeExpired = errors.New("authorization validity window expired")
)

// readLock re-reads the lock file, reporting whether it is present.
func (l *PairLock) readLock() (cur *PairLock, present bool, err error) {
	if backlogroot.IsSymlinkOrReparsePoint(l.Path) {
		return nil, true, &PersistError{ExitCode: ExitLocked, Message: "lock file is a symlink or reparse point"}
	}
	raw, err := os.ReadFile(l.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, true, err
	}
	var parsed PairLock
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, true, err
	}
	return &parsed, true, nil
}

// readLockForRun re-reads the lock file and reports whether it still belongs to l's run.
func (l *PairLock) readLockForRun() (present, ours bool, err error) {
	cur, present, err := l.readLock()
	if cur == nil {
		return present, false, err
	}
	return true, cur.RunID != "" && cur.RunID == l.RunID, nil
}

// verifyOwnedBy re-reads the lock file and fails unless it still names l's run and pid as its owner.
func (l *PairLock) verifyOwnedBy(pid int) error {
	cur, present, err := l.readLock()
	switch {
	case err != nil:
		return fmt.Errorf("%w: %v", ErrLockHandoffLockLost, err)
	case !present:
		return ErrLockHandoffLockLost
	case cur.RunID == "" || cur.RunID != l.RunID:
		return fmt.Errorf("%w: lock is held by run %q", ErrLockHandoffRunMismatch, cur.RunID)
	case cur.OwnerPID != pid:
		return fmt.Errorf("%w: owner PID %d, want %d", ErrLockHandoffOwnerMismatch, cur.OwnerPID, pid)
	}
	return nil
}

// HandOffTo transfers pair-lock ownership to newOwnerPID: the lock file is atomically rewritten with the new owner
// and the receiver is marked handed off, so the foreground caller's deferred Release no longer removes the lock.
func (l *PairLock) HandOffTo(newOwnerPID int) error {
	if l == nil || l.Path == "" {
		return errors.New("pair lock has no backing file")
	}
	if newOwnerPID <= 0 {
		return fmt.Errorf("invalid lock hand-off PID %d", newOwnerPID)
	}
	present, ours, err := l.readLockForRun()
	if err != nil {
		return fmt.Errorf("cannot verify pair lock before hand-off: %w", err)
	}
	if !present || !ours {
		return fmt.Errorf("%w: the lock no longer belongs to run %s", ErrLockHandoffRunMismatch, l.RunID)
	}
	prev := l.OwnerPID
	l.OwnerPID = newOwnerPID
	b, err := json.MarshalIndent(l, "", "  ")
	if err == nil {
		err = AtomicWriteBytes(l.Path, append(b, '\n'))
	}
	if err != nil {
		l.OwnerPID = prev
		return fmt.Errorf("cannot rewrite pair lock for hand-off: %w", err)
	}
	l.handedOff = true
	return nil
}

// ReclaimAndRelease takes the lock back from a supervisor that never started, re-arming Release, and removes it.
// It is idempotent, and it leaves a lock that belongs to a different run untouched.
func (l *PairLock) ReclaimAndRelease() error {
	if l == nil || l.Path == "" {
		return nil
	}
	l.handedOff = false
	present, ours, err := l.readLockForRun()
	switch {
	case err != nil:
		return fmt.Errorf("cannot verify pair lock before reclaim: %w", err)
	case !present:
		return nil
	case !ours:
		return fmt.Errorf("%w: refusing to remove a lock held by another run", ErrLockHandoffRunMismatch)
	}
	return removeLockFile(l.Path)
}

// AttachPairLock is the supervisor side of the hand-off barrier. It polls the lock while it still belongs to runID
// and parentPID until supervisorPID owns it, failing closed on timeout, run mismatch, or a vanished lock.
func AttachPairLock(workspaceRoot, shipmentID, featureID, runID string, parentPID, supervisorPID int) (*PairLock, error) {
	if supervisorPID <= 0 || parentPID <= 0 {
		return nil, fmt.Errorf("%w: invalid parent PID %d or supervisor PID %d", ErrLockHandoffOwnerMismatch, parentPID, supervisorPID)
	}
	deadline := time.Now().Add(DefaultLockHandoffTimeout)
	for {
		lock, locked, err := ObservePairLock(workspaceRoot, shipmentID, featureID)
		unreadable := false
		switch {
		case !locked:
			return nil, ErrLockHandoffLockLost
		case lock == nil:
			var pErr *PersistError
			if errors.As(err, &pErr) {
				return nil, fmt.Errorf("%w: %s", ErrLockHandoffLockLost, pErr.Message)
			}
			// A concurrent hand-off rewrite can briefly make the file unreadable on some platforms; keep polling.
			unreadable = true
		case lock.RunID != runID:
			return nil, fmt.Errorf("%w: lock is held by run %q", ErrLockHandoffRunMismatch, lock.RunID)
		case lock.OwnerPID == supervisorPID:
			return lock, nil
		case lock.OwnerPID != parentPID:
			return nil, fmt.Errorf("%w: owner PID %d", ErrLockHandoffOwnerMismatch, lock.OwnerPID)
		}
		if !time.Now().Before(deadline) {
			if unreadable {
				return nil, fmt.Errorf("%w: the lock stayed unreadable", ErrLockHandoffLockLost)
			}
			return nil, ErrLockHandoffTimeout
		}
		time.Sleep(LockHandoffPollInterval)
	}
}

// Detached-supervisor handshake records, written beside meta.json in the journal directory.
const (
	AuthorizeFileName = "authorize.json"
	AckFileName       = "ack.json"
	ExitFileName      = "exit.json"
)

// AuthorizeRecord (authorize.json) is the parent's bounded, nonce-bound authorization for one supervised run.
type AuthorizeRecord struct {
	SchemaVersion            int    `json:"schema_version"`
	RunID                    string `json:"run_id"`
	Nonce                    string `json:"nonce"`
	ShipmentID               string `json:"shipment_id"`
	FeatureID                string `json:"feature_id"`
	ParentPID                int    `json:"parent_pid"`
	IssuedAtUTC              string `json:"issued_at_utc"`
	ExpiresAtUTC             string `json:"expires_at_utc"`
	ValiditySeconds          int    `json:"validity_seconds"`
	WindowSeconds            int    `json:"window_seconds"`
	RecommendedTimeoutBudget int    `json:"recommended_timeout_budget"`
	TimeoutSeconds           int    `json:"timeout_seconds"`
	StreamCapBytes           int    `json:"stream_cap_bytes"`
	QuiescenceGraceSeconds   int    `json:"quiescence_grace_seconds"`
	Workspace                string `json:"workspace"`
	BinaryPath               string `json:"binary_path"`
	BinarySHA256             string `json:"binary_sha256"`
	ArgvSHA256               string `json:"argv_sha256"`
	ArgvBoundSHA256          string `json:"argv_bound_sha256"`
}

// AckRecord (ack.json) proves the supervisor attached the pair lock, passed the pre-spawn checks, and took the run.
type AckRecord struct {
	RunID                string `json:"run_id"`
	Nonce                string `json:"nonce"`
	AcknowledgedAtUTC    string `json:"acknowledged_at_utc"`
	ExtendedExpiresAtUTC string `json:"extended_expires_at_utc"`
}

// ExitRecord (exit.json) is the supervisor's terminal record for the run.
type ExitRecord struct {
	RunID        string   `json:"run_id"`
	State        string   `json:"state"`
	ExitCode     int      `json:"exit_code"`
	PhaseWritten string   `json:"phase_written"`
	Failures     []string `json:"failures"`
	WrittenAtUTC string   `json:"written_at_utc"`
}

var (
	nonceRe     = regexp.MustCompile(`^[0-9a-f]{32,128}$`)
	sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

const handshakeTimeLayout = "2006-01-02T15:04:05.000000Z"

func formatHandshakeTime(t time.Time) string { return t.UTC().Format(handshakeTimeLayout) }

// newNonce returns a fresh random per-run nonce of 64 lowercase hex characters.
func newNonce() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// digestEqual compares two lowercase hex SHA-256 digests in constant time; malformed digests never match.
func digestEqual(a, b string) bool {
	return sha256HexRe.MatchString(a) && sha256HexRe.MatchString(b) && hmac.Equal([]byte(a), []byte(b))
}

// readTrustedJSON decodes a size-capped regular, non-linked JSON file written by a handshake peer. The file is
// untrusted input: a symlink, reparse point, non-regular file, or an oversized or malformed document is refused.
func readTrustedJSON(path string, v any) error {
	linfo, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) || !linfo.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(linfo, info) {
		return fmt.Errorf("%s changed while it was opened", filepath.Base(path))
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxJSONBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxJSONBytes {
		return fmt.Errorf("%s exceeds the %d byte size cap", filepath.Base(path), MaxJSONBytes)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", filepath.Base(path), err)
	}
	return nil
}

// writeHandshakeJSON atomically writes v as indented JSON; temp files are created 0600 by AtomicWriteBytes.
func writeHandshakeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWriteBytes(path, NormalizeCloseJSONBytes(path, append(b, '\n')))
}

// WriteAuthorizeRecord atomically writes authorize.json into jDir.
func WriteAuthorizeRecord(jDir string, auth AuthorizeRecord) error {
	return writeHandshakeJSON(filepath.Join(jDir, AuthorizeFileName), auth)
}

// LoadAuthorizeRecord reads and validates authorize.json from jDir.
func LoadAuthorizeRecord(jDir string) (*AuthorizeRecord, error) {
	var auth AuthorizeRecord
	if err := readTrustedJSON(filepath.Join(jDir, AuthorizeFileName), &auth); err != nil {
		return nil, err
	}
	switch {
	case auth.SchemaVersion != 1:
		return nil, fmt.Errorf("%s: unsupported schema_version %d", AuthorizeFileName, auth.SchemaVersion)
	case !runIDRe.MatchString(auth.RunID):
		return nil, fmt.Errorf("%s: invalid run_id", AuthorizeFileName)
	case !nonceRe.MatchString(auth.Nonce):
		return nil, fmt.Errorf("%s: invalid nonce", AuthorizeFileName)
	case auth.ParentPID <= 0:
		return nil, fmt.Errorf("%s: invalid parent_pid %d", AuthorizeFileName, auth.ParentPID)
	}
	if err := validateCascadeIdentifiers(auth.ShipmentID, auth.FeatureID, "", false); err != nil {
		return nil, fmt.Errorf("%s: %w", AuthorizeFileName, err)
	}
	for field, value := range map[string]string{"issued_at_utc": auth.IssuedAtUTC, "expires_at_utc": auth.ExpiresAtUTC} {
		if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
			return nil, fmt.Errorf("%s: invalid %s", AuthorizeFileName, field)
		}
	}
	return &auth, nil
}

// AcknowledgeAndExtendAuthorize writes ack.json and extends the authorization to now+windowSeconds, or fails with
// ErrAuthorizeExpired (writing nothing) when now is already past the issued expiry.
func AcknowledgeAndExtendAuthorize(jDir string, auth *AuthorizeRecord, now time.Time, windowSeconds int) (*AckRecord, error) {
	if auth == nil {
		return nil, errors.New("no authorization to acknowledge")
	}
	if windowSeconds <= 0 {
		return nil, fmt.Errorf("invalid authorization window %d", windowSeconds)
	}
	expires, err := time.Parse(time.RFC3339Nano, auth.ExpiresAtUTC)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid expires_at_utc", AuthorizeFileName)
	}
	if now.After(expires) {
		return nil, ErrAuthorizeExpired
	}
	extended := formatHandshakeTime(now.Add(time.Duration(windowSeconds) * time.Second))
	ack := &AckRecord{
		RunID:                auth.RunID,
		Nonce:                auth.Nonce,
		AcknowledgedAtUTC:    formatHandshakeTime(now),
		ExtendedExpiresAtUTC: extended,
	}
	// The extended authorization is persisted before ack.json, the signal the parent waits on.
	extendedAuth := *auth
	extendedAuth.ExpiresAtUTC = extended
	if err := WriteAuthorizeRecord(jDir, extendedAuth); err != nil {
		return nil, err
	}
	if err := writeHandshakeJSON(filepath.Join(jDir, AckFileName), ack); err != nil {
		return nil, err
	}
	auth.ExpiresAtUTC = extended
	return ack, nil
}

// WriteExitRecord atomically writes exit.json into jDir; the run_id is taken from the journal beside it.
func WriteExitRecord(jDir string, state string, exitCode int, phaseWritten string, failures []string) error {
	runID := ""
	if j, err := LoadJournal(jDir); err == nil {
		runID = j.RunID
	}
	return writeExitRecordFor(jDir, runID, state, exitCode, phaseWritten, failures)
}

// writeExitRecordFor writes exit.json for an explicit run id, for callers whose journal may not be readable.
func writeExitRecordFor(jDir, runID, state string, exitCode int, phaseWritten string, failures []string) error {
	return writeHandshakeJSON(filepath.Join(jDir, ExitFileName), ExitRecord{
		RunID:        runID,
		State:        state,
		ExitCode:     exitCode,
		PhaseWritten: phaseWritten,
		Failures:     nonNil(failures),
		WrittenAtUTC: UTCNow(),
	})
}

// RedactArgv returns a copy of argv with the value after "--message" replaced by "[REDACTED_MESSAGE]" and every
// other element passed through Redact.
func RedactArgv(argv []string) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		if i > 0 && argv[i-1] == "--message" {
			out[i] = "[REDACTED_MESSAGE]"
			continue
		}
		out[i] = Redact(a)
	}
	return out
}

// argvBindingDomain separates the nonce-bound argv digest from every other digest in the package.
const argvBindingDomain = "gsd.cascade-close.argv-binding.v1\x00"

// ComputeBoundArgvSHA256 returns a domain-separated HMAC-SHA256 over RedactArgv(argv) keyed by the per-run nonce.
func ComputeBoundArgvSHA256(argv []string, nonce string) string {
	payload, _ := json.Marshal(RedactArgv(argv))
	mac := hmac.New(sha256.New, []byte(nonce))
	mac.Write([]byte(argvBindingDomain))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// TombstonePairLock moves a stale PairLock to a .tombstone file.
func TombstonePairLock(workspaceRoot, shipmentID, featureID string) (string, error) {
	lockPath := LockFilePath(workspaceRoot, shipmentID, featureID)
	if _, err := os.Stat(lockPath); err != nil {
		return "", err
	}
	tombPath := fmt.Sprintf("%s.tombstone.%d", lockPath, time.Now().UTC().UnixNano())
	if err := os.Rename(lockPath, tombPath); err != nil {
		return "", err
	}
	return tombPath, nil
}

// WriteCappedStream atomically writes data to path, keeping at most StreamCapBytes of it and appending
// TruncationMarker when the data was cut. It reports whether truncation occurred.
func WriteCappedStream(path string, data string) (bool, error) {
	if len(data) <= StreamCapBytes {
		return false, AtomicWriteBytes(path, []byte(data))
	}
	cut := StreamCapBytes
	for cut > 0 && !utf8.RuneStart(data[cut]) {
		cut--
	}
	return true, AtomicWriteBytes(path, []byte(data[:cut]+TruncationMarker))
}

// streamTruncated reports whether a persisted stream file exceeds the cap or ends with the truncation marker.
// A missing stream is neither truncated nor untrusted. Symlinks, reparse points, non-regular files, identity
// mismatches and any stat/read failure on an existing stream are reported untrusted (fail closed), and
// non-regular or linked streams are never opened.
func streamTruncated(path string) (truncated bool, untrusted bool) {
	linfo, err := os.Lstat(path)
	if err != nil {
		return false, !os.IsNotExist(err)
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) || !linfo.Mode().IsRegular() {
		return false, true
	}
	f, err := os.Open(path)
	if err != nil {
		return false, true
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(linfo, info) {
		return false, true
	}
	if info.Size() > StreamCapBytes {
		return true, false
	}
	if info.Size() < int64(len(TruncationMarker)) {
		return false, false
	}
	tail := make([]byte, len(TruncationMarker))
	if _, err := f.ReadAt(tail, info.Size()-int64(len(TruncationMarker))); err != nil {
		return false, true
	}
	return string(tail) == TruncationMarker, false
}

// AtomicWriteBytes atomically writes data to targetPath via a temp file in the same directory.
func AtomicWriteBytes(targetPath string, data []byte) error {
	if backlogroot.IsSymlinkOrReparsePoint(targetPath) {
		return &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("refusing to write through symlink/reparse point: %s", targetPath)}
	}
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(dir) {
		return &PersistError{ExitCode: ExitInput, Message: fmt.Sprintf("parent directory is a symlink/reparse point: %s", dir)}
	}
	tmpFile, err := os.CreateTemp(dir, ".tmp-cascade-*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := retryTransientFileOp(func() error { return os.Rename(tmpName, targetPath) }); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// Bounds of retryTransientFileOp: on Windows a rename or remove fails with a sharing violation or "Access is
// denied" while another process (a polling reader, an antivirus scanner, an indexer) briefly holds the file open.
const (
	transientFileOpAttempts = 10
	transientFileOpDelay    = 20 * time.Millisecond
)

// retryTransientFileOp runs op up to transientFileOpAttempts times, pausing between failures, and returns the last
// error once the bound is exhausted (fail closed).
func retryTransientFileOp(op func() error) error {
	var lastErr error
	for attempt := 0; attempt < transientFileOpAttempts; attempt++ {
		if lastErr = op(); lastErr == nil {
			return nil
		}
		if attempt < transientFileOpAttempts-1 {
			time.Sleep(transientFileOpDelay)
		}
	}
	return lastErr
}

// WriteEvidenceRecord serializes and atomically writes an evidence record JSON to evidencePath after redacting free text.
func WriteEvidenceRecord(workspaceRoot, shipmentID, featureID string, record map[string]any) (string, error) {
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return "", &PersistError{ExitCode: ExitInput, Message: err.Error()}
	}
	if _, err := EnsureTrustedDirectory(workspaceRoot, filepath.Dir(evPath)); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return "", err
	}
	redacted := Redact(string(b)) + "\n"
	normalized := NormalizeCloseJSONBytes(evPath, []byte(redacted))
	phase, _ := record["phase"].(string)
	if (phase == "pre_close" || phase == "invoking") && len(normalized) > MaxPreCloseEvidenceJSONBytes {
		return "", fmt.Errorf("evidence record (%s) exceeds %d-byte pre-close limit (%d bytes)", phase, MaxPreCloseEvidenceJSONBytes, len(normalized))
	}
	if len(normalized) > MaxEvidenceJSONBytes {
		return "", fmt.Errorf("evidence record exceeds %d-byte limit (%d bytes)", MaxEvidenceJSONBytes, len(normalized))
	}
	if err := AtomicWriteBytes(evPath, normalized); err != nil {
		return "", err
	}
	return evPath, nil
}
