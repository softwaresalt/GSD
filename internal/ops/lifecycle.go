package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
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

func rejectLinkOrReparseInRoot(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: non-regular file %s", safefs.ErrPathEscape, name)
	}
	return info, nil
}

func openVerifiedSubRoot(parent *os.Root, name string, createIfMissing bool) (*os.Root, os.FileInfo, error) {
	info, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		if !createIfMissing {
			return nil, nil, fs.ErrNotExist
		}
		if mkErr := parent.Mkdir(name, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
			return nil, nil, fmt.Errorf("lifecycle telemetry: mkdir %s: %w", name, mkErr)
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.IsDir() {
		return nil, nil, fmt.Errorf("%w: %s is not a regular directory", safefs.ErrPathEscape, name)
	}
	sub, err := parent.OpenRoot(name)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: open root %s: %v", safefs.ErrPathEscape, name, err)
	}
	dotStat, err := sub.Stat(".")
	if err != nil || !os.SameFile(info, dotStat) {
		_ = sub.Close()
		return nil, nil, fmt.Errorf("%w: directory identity mismatch on %s", safefs.ErrPathEscape, name)
	}
	return sub, dotStat, nil
}

func acquireLifecycleLock(lockAbs string) (func(), error) {
	for i := 0; i < lifecycleLockRetryAttempts; i++ {
		rel, err := safefs.AcquireFileLock(lockAbs)
		if err == nil {
			return rel, nil
		}
		if !errors.Is(err, safefs.ErrRecordingActive) {
			return nil, err
		}
		time.Sleep(lifecycleLockRetryDelay)
	}
	return nil, fmt.Errorf("lifecycle telemetry: lock contention timeout on %s: %w", lockAbs, safefs.ErrRecordingActive)
}

// RecordAndReadProcessLifecycleEvents records ev in workspace and reads back all recorded events
// under the same .process-lifecycle.lock held for the write so concurrent rotation cannot race.
func RecordAndReadProcessLifecycleEvents(workspace string, ev ProcessLifecycleEvent) ([]ProcessLifecycleEvent, error) {
	return recordProcessLifecycleEventWithReadback(workspace, ev, true)
}

// RecordProcessLifecycleEvent appends ev to <workspace>/.gsd/runtime/process-lifecycle.jsonl under OS lock
// with atomic rotation at DefaultMaxLifecycleLogBytes. When <workspace>/.gsd does not exist, it returns nil.
// All directory traversal, rotation, and append operations are anchored to os.Root directory handles.
func RecordProcessLifecycleEvent(workspace string, ev ProcessLifecycleEvent) error {
	_, err := recordProcessLifecycleEventWithReadback(workspace, ev, false)
	return err
}

func recordProcessLifecycleEventWithReadback(workspace string, ev ProcessLifecycleEvent, readback bool) ([]ProcessLifecycleEvent, error) {
	if err := ValidateProcessLifecycleEvent(ev); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspace) == "" {
		return nil, errors.New("lifecycle telemetry: empty workspace")
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: resolve workspace: %w", err)
	}
	realWS, err := filepath.EvalSymlinks(absWS)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: eval workspace symlinks: %w", err)
	}
	wsRoot, err := os.OpenRoot(realWS)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: open workspace root: %w", err)
	}
	defer func() { _ = wsRoot.Close() }()

	gsdRoot, _, err := openVerifiedSubRoot(wsRoot, ".gsd", false)
	if errors.Is(err, fs.ErrNotExist) {
		if readback {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = gsdRoot.Close() }()

	rtRoot, rtDotStat, err := openVerifiedSubRoot(gsdRoot, "runtime", true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rtRoot.Close() }()

	runtimeDir := filepath.Join(realWS, ".gsd", "runtime")
	if ev.CanonicalWorkspace == "" {
		ev.CanonicalWorkspace = realWS
	}

	lockPath := filepath.Join(runtimeDir, ".process-lifecycle.lock")
	release, err := acquireLifecycleLock(lockPath)
	if err != nil {
		return nil, err
	}
	defer release()

	// Verify the runtime directory path was not swapped while acquiring the lock.
	if curRtInfo, lerr := gsdRoot.Lstat("runtime"); lerr != nil || !os.SameFile(rtDotStat, curRtInfo) {
		return nil, fmt.Errorf("%w: runtime directory changed during lock acquisition", safefs.ErrPathEscape)
	}

	const logName = "process-lifecycle.jsonl"
	const rotName = "process-lifecycle.jsonl.1"
	logInfo, err := rejectLinkOrReparseInRoot(rtRoot, logName)
	if err != nil {
		return nil, err
	}

	b, err := json.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: marshal event: %w", err)
	}
	line := append(b, '\n')

	needTruncate := false
	if logInfo != nil && logInfo.Size()+int64(len(line)) > DefaultMaxLifecycleLogBytes {
		if _, err := rejectLinkOrReparseInRoot(rtRoot, rotName); err != nil {
			return nil, err
		}
		srcFile, err := rtRoot.Open(logName)
		if err != nil {
			return nil, fmt.Errorf("lifecycle telemetry: open log for rotation: %w", err)
		}
		if err := safefs.InspectRegularSingleLinkFile(srcFile); err != nil {
			_ = srcFile.Close()
			return nil, err
		}
		srcBytes, err := io.ReadAll(srcFile)
		_ = srcFile.Close()
		if err != nil {
			return nil, fmt.Errorf("lifecycle telemetry: read log for rotation: %w", err)
		}
		rotFile, err := rtRoot.OpenFile(rotName, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("%w: open rotated lifecycle log: %v", safefs.ErrPathEscape, err)
		}
		if err := safefs.InspectRegularSingleLinkFile(rotFile); err != nil {
			_ = rotFile.Close()
			return nil, err
		}
		if err := rotFile.Truncate(0); err != nil {
			_ = rotFile.Close()
			return nil, fmt.Errorf("lifecycle telemetry: truncate rotated log: %w", err)
		}
		if _, err := rotFile.Write(srcBytes); err != nil {
			_ = rotFile.Close()
			return nil, fmt.Errorf("lifecycle telemetry: write rotated log: %w", err)
		}
		if err := rotFile.Sync(); err != nil {
			_ = rotFile.Close()
			return nil, fmt.Errorf("lifecycle telemetry: sync rotated log: %w", err)
		}
		if err := rotFile.Close(); err != nil {
			return nil, fmt.Errorf("lifecycle telemetry: close rotated log: %w", err)
		}
		if err := safefs.SyncDirectoryDurable(runtimeDir); err != nil {
			return nil, err
		}
		needTruncate = true
	}

	openFlags := os.O_CREATE | os.O_WRONLY
	if !needTruncate {
		openFlags |= os.O_APPEND
	}
	f, err := rtRoot.OpenFile(logName, openFlags, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w: open lifecycle log: %v", safefs.ErrPathEscape, err)
	}
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	fdStat, err := f.Stat()
	if err != nil || !fdStat.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: opened lifecycle log is not a regular file", safefs.ErrPathEscape)
	}
	pathStat, err := rtRoot.Lstat(logName)
	if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() || !os.SameFile(fdStat, pathStat) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: lifecycle log changed or is not regular", safefs.ErrPathEscape)
	}
	if needTruncate {
		if err := f.Truncate(0); err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("lifecycle telemetry: truncate log after rotation: %w", err)
		}
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lifecycle telemetry: write log: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lifecycle telemetry: sync log: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: close log: %w", err)
	}
	if err := safefs.SyncDirectoryDurable(runtimeDir); err != nil {
		return nil, err
	}
	if !readback {
		return nil, nil
	}
	rf, err := rtRoot.Open(logName)
	if err != nil {
		return nil, fmt.Errorf("%w: open lifecycle log for readback: %v", safefs.ErrPathEscape, err)
	}
	if err := safefs.InspectRegularSingleLinkFile(rf); err != nil {
		_ = rf.Close()
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(rf, DefaultMaxLifecycleLogBytes+1))
	if cerr := rf.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	var events []ProcessLifecycleEvent
	for _, recLine := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		recLine = strings.TrimSpace(recLine)
		if recLine == "" {
			continue
		}
		var item ProcessLifecycleEvent
		if err := json.Unmarshal([]byte(recLine), &item); err != nil {
			return nil, err
		}
		events = append(events, item)
	}
	return events, nil
}
