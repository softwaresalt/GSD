package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LifecycleSchemaVersion is the schema_version for process-lifecycle JSONL records.
const LifecycleSchemaVersion = "1.0.0"

// DefaultMaxLifecycleLogBytes is the 1 MiB rotation threshold for process-lifecycle.jsonl.
const DefaultMaxLifecycleLogBytes int64 = 1 << 20

const (
	lifecycleLockRetryAttempts = 200
	lifecycleLockRetryDelay    = 5 * time.Millisecond
)

var validLifecycleEvents = map[string]bool{
	"start": true,
	"exit":  true,
}

var validShutdownOutcomes = map[string]bool{
	"running":                    true,
	"eof":                        true,
	"context_canceled_idle":      true,
	"context_canceled_in_flight": true,
	"idle_timeout":               true,
	"parse_error":                true,
	"write_error":                true,
	"startup_rejected":           true,
}

// ProcessLifecycleEvent is one redacted process-lifecycle JSONL record under .gsd/runtime/process-lifecycle.jsonl.
// It never serializes raw os.Args or environment variables.
type ProcessLifecycleEvent struct {
	SchemaVersion      string `json:"schema_version"`
	PID                int    `json:"pid"`
	ParentPID          int    `json:"parent_pid"`
	Role               string `json:"role"`
	CanonicalWorkspace string `json:"canonical_workspace"`
	BinaryPath         string `json:"binary_path"`
	Version            string `json:"version"`
	TransportOwner     string `json:"transport_owner"`
	LaunchReason       string `json:"launch_reason"`
	Attempt            int    `json:"attempt"`
	Event              string `json:"event"`
	ExitCode           int    `json:"exit_code"`
	ShutdownOutcome    string `json:"shutdown_outcome"`
	StartedAtUTC       string `json:"started_at_utc"`
	ExitedAtUTC        string `json:"exited_at_utc,omitempty"`
}

// ValidateProcessLifecycleEvent validates the schema version and closed enum fields of ev.
func ValidateProcessLifecycleEvent(ev ProcessLifecycleEvent) error {
	if ev.SchemaVersion != LifecycleSchemaVersion {
		return fmt.Errorf("lifecycle telemetry: unsupported schema_version %q (want %q)", ev.SchemaVersion, LifecycleSchemaVersion)
	}
	if !validLifecycleEvents[ev.Event] {
		return fmt.Errorf("lifecycle telemetry: invalid event %q", ev.Event)
	}
	if !validShutdownOutcomes[ev.ShutdownOutcome] {
		return fmt.Errorf("lifecycle telemetry: invalid shutdown_outcome %q", ev.ShutdownOutcome)
	}
	if strings.TrimSpace(ev.Role) == "" {
		return errors.New("lifecycle telemetry: role is required")
	}
	if ev.PID <= 0 {
		return fmt.Errorf("lifecycle telemetry: invalid pid %d", ev.PID)
	}
	if strings.TrimSpace(ev.StartedAtUTC) == "" {
		return errors.New("lifecycle telemetry: started_at_utc is required")
	}
	return nil
}

func rejectLinkOrReparseDir(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: non-regular directory %s", ErrPathEscape, path)
	}
	evalPath, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.EqualFold(filepath.Clean(evalPath), filepath.Clean(path)) {
		return nil, fmt.Errorf("%w: directory link or reparse point %s", ErrPathEscape, path)
	}
	return info, nil
}

func rejectLinkOrReparseFileIfPresent(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: non-regular file %s", ErrPathEscape, path)
	}
	if err := rejectUnsafeLockLeaf(path); err != nil {
		return nil, err
	}
	return info, nil
}

func acquireLifecycleLock(lockAbs string) (func(), error) {
	for i := 0; i < lifecycleLockRetryAttempts; i++ {
		rel, err := acquireOSLockFile(lockAbs)
		if err == nil {
			return rel, nil
		}
		if errors.Is(err, ErrPathEscape) {
			return nil, err
		}
		time.Sleep(lifecycleLockRetryDelay)
	}
	return nil, fmt.Errorf("lifecycle telemetry: lock contention timeout on %s: %w", lockAbs, ErrRecordingActive)
}

// RecordProcessLifecycleEvent appends ev to <workspace>/.gsd/runtime/process-lifecycle.jsonl under OS lock
// with atomic rotation at DefaultMaxLifecycleLogBytes. When <workspace>/.gsd does not exist, it returns nil.
func RecordProcessLifecycleEvent(workspace string, ev ProcessLifecycleEvent) error {
	if err := ValidateProcessLifecycleEvent(ev); err != nil {
		return err
	}
	if strings.TrimSpace(workspace) == "" {
		return errors.New("lifecycle telemetry: empty workspace")
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: resolve workspace: %w", err)
	}
	rawGSD := filepath.Join(absWS, ".gsd")
	gsdInfo, err := os.Lstat(rawGSD)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: stat .gsd: %w", err)
	}
	if gsdInfo.Mode()&os.ModeSymlink != 0 || !gsdInfo.IsDir() {
		return fmt.Errorf("%w: .gsd is not a regular directory", ErrPathEscape)
	}

	realWS, err := filepath.EvalSymlinks(absWS)
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: eval workspace symlinks: %w", err)
	}
	gsdDir := filepath.Join(realWS, ".gsd")
	if _, err := rejectLinkOrReparseDir(gsdDir); err != nil {
		return err
	}

	runtimeDir := filepath.Join(gsdDir, "runtime")
	if _, err := os.Lstat(runtimeDir); err == nil {
		if _, err := rejectLinkOrReparseDir(runtimeDir); err != nil {
			return err
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
			return fmt.Errorf("lifecycle telemetry: create runtime dir: %w", err)
		}
		if _, err := rejectLinkOrReparseDir(runtimeDir); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("lifecycle telemetry: stat runtime dir: %w", err)
	}

	if ev.CanonicalWorkspace == "" {
		ev.CanonicalWorkspace = realWS
	}

	lockPath := filepath.Join(runtimeDir, ".process-lifecycle.lock")
	release, err := acquireLifecycleLock(lockPath)
	if err != nil {
		return err
	}
	defer release()

	logPath := filepath.Join(runtimeDir, "process-lifecycle.jsonl")
	logInfo, err := rejectLinkOrReparseFileIfPresent(logPath)
	if err != nil {
		return err
	}

	b, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: marshal event: %w", err)
	}
	line := append(b, '\n')

	if logInfo != nil && logInfo.Size()+int64(len(line)) > DefaultMaxLifecycleLogBytes {
		rotPath := logPath + ".1"
		if _, err := rejectLinkOrReparseFileIfPresent(rotPath); err != nil {
			return err
		}
		if err := os.Rename(logPath, rotPath); err != nil {
			return fmt.Errorf("lifecycle telemetry: rotate log: %w", err)
		}
		if err := SyncDirectoryDurable(runtimeDir); err != nil {
			return err
		}
	}

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: open log: %w", err)
	}
	openedInfo, err := f.Stat()
	if err != nil || !openedInfo.Mode().IsRegular() {
		_ = f.Close()
		return fmt.Errorf("%w: opened lifecycle log is not a regular file", ErrPathEscape)
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return fmt.Errorf("lifecycle telemetry: write log: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("lifecycle telemetry: sync log: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("lifecycle telemetry: close log: %w", err)
	}
	return SyncDirectoryDurable(runtimeDir)
}
