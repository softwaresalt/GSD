package shipmentclose

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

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
	}
	TerminalJournalStates = map[string]bool{
		"complete":  true,
		"timed_out": true,
		"failed":    true,
		"abandoned": true,
		"recovered": true,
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

// ArgvSHA256 computes the SHA-256 digest of a command argv slice.
func ArgvSHA256(argv []string) string {
	b, _ := json.Marshal(argv)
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
	if err := AtomicWriteBytes(metaPath, append(b, '\n')); err != nil {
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
		_ = AtomicWriteBytes(filepath.Join(journalDir, "outcome.json"), append(ob, '\n'))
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
	raw, err := os.ReadFile(metaPath)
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

// Release removes the PairLock file if owned by this process.
func (l *PairLock) Release() {
	if l != nil && l.Path != "" {
		_ = os.Remove(l.Path)
	}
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
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := os.Rename(tmpName, targetPath); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
	}
	_ = os.Remove(tmpName)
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
	if err := AtomicWriteBytes(evPath, []byte(redacted)); err != nil {
		return "", err
	}
	return evPath, nil
}
