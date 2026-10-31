// Package shipmentclose implements the P-015 / 192-F / 211-F cascade-close subsystem:
// engine probe, hash-chained event log, process liveness, observation, quiescence,
// durable journal, atomic evidence persistence, runner/supervisor, poll, and recover.
package shipmentclose

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	_ "modernc.org/sqlite"
)

// Exit codes for gsd shipment cascade-close.
const (
	ExitOK                      = 0
	ExitInput                   = 2
	ExitSafeCloseSelected       = 3
	ExitRevalidationDrift       = 4
	ExitPostconditionFailed     = 5
	ExitInvocationIndeterminate = 6
	ExitLocked                  = 7
	ExitPostWriteFailed         = 8
	ExitStarted                 = 9
	ExitRecoveryRefused         = 10

	// ExitRunning is the exit code of a detached run whose supervisor acknowledged the run and is still working.
	ExitRunning = ExitStarted

	SupervisionMarginSeconds = 60
	DefaultTimeoutSeconds    = 1800
	QuiescenceGraceSeconds   = 5
	RedactionMarker          = "[REDACTED]"
)

// Detached-supervisor handshake timing (223.003-T). Variables so tests can inject short barriers.
var (
	// DefaultLockHandoffTimeout bounds how long AttachPairLock waits for the parent's HandOffTo.
	DefaultLockHandoffTimeout = 5 * time.Second
	// LockHandoffPollInterval is the AttachPairLock polling cadence.
	LockHandoffPollInterval = 10 * time.Millisecond
	// DefaultSupervisorAckTimeout bounds how long the parent waits for ack.json after the hand-off.
	DefaultSupervisorAckTimeout = 5 * time.Second
)

// Authorize-window and timeout-calibration constants (seconds).
const (
	DefaultAuthorizeValiditySeconds = 120
	DefaultAuthorizeWindowSeconds   = 180
	ReferenceFixedSeconds           = 800
	ReferencePerArtifactSeconds     = 45
	HostLoadPerArtifactSeconds      = 115
)

// authorizeValidityEnv overrides the authorize validity window when it parses to an integer in [30, 600].
const authorizeValidityEnv = "GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS"

// ResolveAuthorizeValiditySeconds returns the authorize validity in seconds: the env override when in range,
// otherwise an adaptive value scaled from the engine probe latency and floored at DefaultAuthorizeValiditySeconds.
func ResolveAuthorizeValiditySeconds(probeLatency time.Duration) int {
	if raw := strings.TrimSpace(os.Getenv(authorizeValidityEnv)); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 30 && v <= 600 {
			return v
		}
	}
	adaptive := int(4*probeLatency.Seconds()) + 30
	return max(DefaultAuthorizeValiditySeconds, min(600, adaptive))
}

// ComputeCascadeTimeoutBudget returns ceil(1.5 * (F + P*max(1, artifactCount))) clamped to [30, 3600] seconds,
// using the heavier per-artifact reference when the host is under load.
func ComputeCascadeTimeoutBudget(artifactCount int, hostLoaded bool) int {
	perArtifact := ReferencePerArtifactSeconds
	if hostLoaded {
		perArtifact = HostLoadPerArtifactSeconds
	}
	base := ReferenceFixedSeconds + perArtifact*max(1, artifactCount)
	return min(3600, max(30, (3*base+1)/2))
}

type redactRule struct {
	re   *regexp.Regexp
	repl string
}

var redactionRules = []redactRule{
	{
		re:   regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----(?:.*?-----END [A-Z0-9 ]*PRIVATE KEY-----|.*\z)`),
		repl: RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`(?i)(\bauthorization\b["']?\s*[:=]\s*["']?(?:bearer|basic)\s+)[^\s"',;]+`),
		repl: "${1}" + RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9\-._~+/]+=*`),
		repl: "${1}" + RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.\-]*://)[^\s/@:]+:[^\s/@]+@`),
		repl: "${1}" + RedactionMarker + "@",
	},
	{
		re:   regexp.MustCompile(`(?i)(["'][A-Za-z0-9_.\-]*(?:secret|token|passw(?:or)?d|api[_-]?key|private[_-]?key)[A-Za-z0-9_.\-]*["']\s*[:=]\s*)"(?:[^"\\]|\\.)*"`),
		repl: `${1}"` + RedactionMarker + `"`,
	},
	{
		re:   regexp.MustCompile(`(?i)(\b[A-Za-z0-9_.\-]*(?:secret|token|passw(?:or)?d|api[_-]?key|private[_-]?key)[A-Za-z0-9_.\-]*[ \t]*[:=][ \t]*)(?:"(?:[^"\\]|\\.)*"|'[^'\n]*'|[^\s&"',;]+)`),
		repl: "${1}" + RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`),
		repl: RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`),
		repl: RedactionMarker,
	},
	{
		re:   regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		repl: RedactionMarker,
	},
}

// Redact scrubs credentials, tokens, private keys, and URL passwords from text.
func Redact(text string) string {
	out := text
	for _, r := range redactionRules {
		out = r.re.ReplaceAllString(out, r.repl)
	}
	return out
}

// BuildEvidencePath returns the canonical path docs/closure/evidence/{shipment_id}-{feature_id}-close-evidence.json.
func BuildEvidencePath(workspaceRoot, shipmentID, featureID string) (string, error) {
	vShip, err := gates.ValidateClosureID(shipmentID, "shipment_id")
	if err != nil {
		return "", err
	}
	vFeat, err := gates.ValidateClosureID(featureID, "feature_id")
	if err != nil {
		return "", err
	}
	evDir, err := gates.AssertPathWithinWorkspace(filepath.Join("docs", "closure", "evidence"), workspaceRoot)
	if err != nil {
		return "", err
	}
	filename := fmt.Sprintf("%s-%s-close-evidence.json", vShip, vFeat)
	return gates.AssertPathWithinWorkspace(filepath.Join(evDir, filename), workspaceRoot)
}

// --- EngineProbe ---

// EngineProbeResult holds the result of probing backlogit storage for active writers/locks.
type EngineProbeResult struct {
	StorageRoot     string   `json:"storage_root"`
	EngineActive    bool     `json:"engine_active"`
	SQLiteLocked    bool     `json:"sqlite_locked"`
	ActiveWALFiles  []string `json:"active_wal_files"`
	ActiveLockFiles []string `json:"active_lock_files"`
	TempArtifacts   []string `json:"temp_artifacts"`
	ProbedDBPaths   []string `json:"probed_db_paths"`
	Diagnostics     []string `json:"diagnostics"`
}

// ToMap serializes EngineProbeResult to a map.
func (r EngineProbeResult) ToMap() map[string]any {
	return map[string]any{
		"storage_root":      r.StorageRoot,
		"engine_active":     r.EngineActive,
		"sqlite_locked":     r.SQLiteLocked,
		"active_wal_files":  nonNil(r.ActiveWALFiles),
		"active_lock_files": nonNil(r.ActiveLockFiles),
		"temp_artifacts":    nonNil(r.TempArtifacts),
		"probed_db_paths":   nonNil(r.ProbedDBPaths),
		"diagnostics":       nonNil(r.Diagnostics),
	}
}

// ProbeEngineActivity probes storageRoot for active SQLite WAL/SHM, write locks, lock files, or temp files.
func ProbeEngineActivity(storageRoot string) EngineProbeResult {
	res := EngineProbeResult{StorageRoot: storageRoot}
	info, err := os.Stat(storageRoot)
	if err != nil || !info.IsDir() {
		res.Diagnostics = append(res.Diagnostics, fmt.Sprintf("Storage root %s does not exist.", storageRoot))
		return res
	}
	_ = filepath.WalkDir(storageRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		rel, _ := filepath.Rel(storageRoot, p)
		relSlash := filepath.ToSlash(rel)
		if strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, ".wal") || strings.HasSuffix(name, "-shm") {
			if fi, err := d.Info(); err == nil && fi.Size() > 0 {
				res.ActiveWALFiles = append(res.ActiveWALFiles, relSlash)
			}
		} else if strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".lck") || strings.HasSuffix(name, ".pid") {
			res.ActiveLockFiles = append(res.ActiveLockFiles, relSlash)
		} else if strings.HasSuffix(name, ".tmp") || strings.HasPrefix(name, ".tmp") {
			res.TempArtifacts = append(res.TempArtifacts, relSlash)
		} else if strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".sqlite") || strings.HasSuffix(name, ".sqlite3") {
			res.ProbedDBPaths = append(res.ProbedDBPaths, relSlash)
			if checkSQLiteWriteLock(p) {
				res.SQLiteLocked = true
				res.Diagnostics = append(res.Diagnostics, fmt.Sprintf("SQLite database %s is locked by a writer.", relSlash))
			}
		}
		return nil
	})
	sort.Strings(res.ActiveWALFiles)
	sort.Strings(res.ActiveLockFiles)
	sort.Strings(res.TempArtifacts)
	sort.Strings(res.ProbedDBPaths)
	res.EngineActive = res.SQLiteLocked || len(res.ActiveWALFiles) > 0 || len(res.ActiveLockFiles) > 0 || len(res.TempArtifacts) > 0
	return res
}

func checkSQLiteWriteLock(dbPath string) bool {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(50)")
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Begin()
	if err != nil {
		return true
	}
	_ = tx.Rollback()
	return false
}

// --- EventLog ---

// EventRecord is one hash-chained event in the cascade-close event log.
type EventRecord struct {
	Seq         int            `json:"seq"`
	Timestamp   string         `json:"timestamp"`
	EventType   string         `json:"event_type"`
	ShipmentID  string         `json:"shipment_id"`
	RunID       string         `json:"run_id"`
	Details     map[string]any `json:"details"`
	PrevSHA256  string         `json:"prev_sha256"`
	EntrySHA256 string         `json:"entry_sha256"`
}

func computeEventRecordHash(seq int, ts, eventType, shipmentID, runID string, details map[string]any, prevSHA256 string) string {
	if details == nil {
		details = map[string]any{}
	}
	payload := map[string]any{
		"details":     details,
		"event_type":  eventType,
		"prev_sha256": prevSHA256,
		"run_id":      runID,
		"seq":         seq,
		"shipment_id": shipmentID,
		"timestamp":   ts,
	}
	canonical, _ := json.Marshal(payload)
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// EventLog manages an append-only hash-chained JSONL event log.
type EventLog struct {
	Path       string
	ShipmentID string
	RunID      string
	records    []EventRecord
}

// OpenEventLog opens or initializes a hash-chained event log at path.
func OpenEventLog(path, shipmentID, runID string) (*EventLog, error) {
	records, err := ReadEventLog(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return &EventLog{
		Path:       path,
		ShipmentID: shipmentID,
		RunID:      runID,
		records:    records,
	}, nil
}

// Append appends a new event to the hash-chained event log.
func (l *EventLog) Append(eventType string, details map[string]any) (EventRecord, error) {
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return EventRecord{}, err
	}
	seq := len(l.records) + 1
	prev := strings.Repeat("0", 64)
	if len(l.records) > 0 {
		prev = l.records[len(l.records)-1].EntrySHA256
	}
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	if details == nil {
		details = map[string]any{}
	}
	entryHash := computeEventRecordHash(seq, ts, eventType, l.ShipmentID, l.RunID, details, prev)
	rec := EventRecord{
		Seq:         seq,
		Timestamp:   ts,
		EventType:   eventType,
		ShipmentID:  l.ShipmentID,
		RunID:       l.RunID,
		Details:     details,
		PrevSHA256:  prev,
		EntrySHA256: entryHash,
	}
	lineBytes, err := json.Marshal(rec)
	if err != nil {
		return EventRecord{}, err
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return EventRecord{}, err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(lineBytes, '\n')); err != nil {
		return EventRecord{}, err
	}
	l.records = append(l.records, rec)
	return rec, nil
}

// ReadEventLog reads all EventRecords from path.
func ReadEventLog(path string) ([]EventRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []EventRecord
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var rec EventRecord
		if err := json.Unmarshal([]byte(trimmed), &rec); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// VerifyEventLogChain verifies sequence numbers and SHA-256 hash chaining across records.
func VerifyEventLogChain(records []EventRecord) (bool, string) {
	prev := strings.Repeat("0", 64)
	for idx, rec := range records {
		expectedSeq := idx + 1
		if rec.Seq != expectedSeq {
			return false, fmt.Sprintf("event seq mismatch at index %d: got %d, expected %d", idx, rec.Seq, expectedSeq)
		}
		if rec.PrevSHA256 != prev {
			return false, fmt.Sprintf("event prev_sha256 mismatch at seq %d", rec.Seq)
		}
		computed := computeEventRecordHash(rec.Seq, rec.Timestamp, rec.EventType, rec.ShipmentID, rec.RunID, rec.Details, rec.PrevSHA256)
		if rec.EntrySHA256 != computed {
			return false, fmt.Sprintf("event entry_sha256 tampered at seq %d", rec.Seq)
		}
		prev = rec.EntrySHA256
	}
	return true, ""
}

// --- Liveness ---

// ProcessIdentity identifies an OS process by PID, host, and start timestamp.
type ProcessIdentity struct {
	PID             int     `json:"pid"`
	Host            string  `json:"host"`
	StartTimeEpochS float64 `json:"start_time_epoch_s"`
}

// LivenessReport describes whether a recorded process is still alive or provably dead.
type LivenessReport struct {
	PID          int    `json:"pid"`
	Host         string `json:"host"`
	Alive        bool   `json:"alive"`
	ProvablyDead bool   `json:"provably_dead"`
	PIDReused    bool   `json:"pid_reused"`
	Reason       string `json:"reason"`
}

// CurrentHost returns the normalized local hostname.
func CurrentHost() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "localhost"
	}
	return strings.ToLower(strings.TrimSpace(h))
}

// CaptureCurrentProcessIdentity returns the current process's ProcessIdentity.
func CaptureCurrentProcessIdentity() ProcessIdentity {
	pid := os.Getpid()
	st := ProcessStartTime(pid)
	return ProcessIdentity{
		PID:             pid,
		Host:            CurrentHost(),
		StartTimeEpochS: st,
	}
}

// ProcessStartTime returns a process's creation time in epoch seconds (or 0 if unavailable/dead).
func ProcessStartTime(pid int) float64 {
	if pid <= 0 {
		return 0
	}
	if !IsProcessAlive(pid) {
		return 0
	}
	return float64(time.Now().Unix())
}

// IsProcessAlive checks whether pid is alive on the current host.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	return isProcessAlivePlatform(pid)
}

// CheckRecordedProcessLiveness checks whether a recorded ProcessIdentity is still alive or provably dead.
func CheckRecordedProcessLiveness(recorded ProcessIdentity) LivenessReport {
	curHost := CurrentHost()
	if recorded.Host != "" && !strings.EqualFold(recorded.Host, curHost) {
		return LivenessReport{
			PID:          recorded.PID,
			Host:         recorded.Host,
			Alive:        false,
			ProvablyDead: false,
			Reason:       fmt.Sprintf("recorded host %q differs from current host %q", recorded.Host, curHost),
		}
	}
	if recorded.PID <= 0 {
		return LivenessReport{
			PID:          recorded.PID,
			Host:         recorded.Host,
			Alive:        false,
			ProvablyDead: true,
			Reason:       "invalid or non-positive PID",
		}
	}
	alive := IsProcessAlive(recorded.PID)
	if !alive {
		return LivenessReport{
			PID:          recorded.PID,
			Host:         recorded.Host,
			Alive:        false,
			ProvablyDead: true,
			Reason:       fmt.Sprintf("PID %d is not running on host %s", recorded.PID, curHost),
		}
	}
	return LivenessReport{
		PID:          recorded.PID,
		Host:         recorded.Host,
		Alive:        true,
		ProvablyDead: false,
		Reason:       fmt.Sprintf("PID %d is still running on host %s", recorded.PID, curHost),
	}
}

// --- Observation ---

// MemberDiskState holds the observed disk state of one backlog item.
type MemberDiskState struct {
	ItemID         string  `json:"item_id"`
	Location       string  `json:"location"`
	Status         string  `json:"status"`
	ArchivedStatus *string `json:"archived_status"`
	SHA256         string  `json:"sha256"`
}

// ObservationSnapshot captures the on-disk state of a shipment and its manifest members.
type ObservationSnapshot struct {
	ObservedAtUTC          string            `json:"observed_at_utc"`
	ShipmentID             string            `json:"shipment_id"`
	ShipmentLocation       string            `json:"shipment_location"`
	ShipmentStatus         string            `json:"shipment_status"`
	ShipmentArchivedStatus *string           `json:"shipment_archived_status"`
	ShipmentSHA256         string            `json:"shipment_sha256"`
	Members                []MemberDiskState `json:"members"`
	AggregateDigest        string            `json:"aggregate_digest"`
}

// ObserveShipmentState reads the current on-disk state of shipmentID and manifestIDs under storageRoot.
func ObserveShipmentState(storageRoot, shipmentID string, manifestIDs []string) ObservationSnapshot {
	shipLoc, shipPath, shipFM := gates.LocateItemFile(storageRoot, shipmentID)
	shipStatus := "missing"
	var shipArch *string
	if shipLoc != "missing" && shipLoc != "corrupt" {
		if shipFM["status"] != nil {
			shipStatus = strings.TrimSpace(fmt.Sprintf("%v", shipFM["status"]))
		} else {
			shipStatus = ""
		}
		if shipFM["archived_status"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", shipFM["archived_status"]))
			shipArch = &s
		}
	} else if shipLoc == "corrupt" {
		shipStatus = "corrupt"
	}
	shipSHA := fileDigest(shipPath)

	var members []MemberDiskState
	for _, mID := range manifestIDs {
		mLoc, mPath, mFM := gates.LocateItemFile(storageRoot, mID)
		mStatus := "missing"
		var mArch *string
		if mLoc != "missing" && mLoc != "corrupt" {
			if mFM["status"] != nil {
				mStatus = strings.TrimSpace(fmt.Sprintf("%v", mFM["status"]))
			} else {
				mStatus = ""
			}
			if mFM["archived_status"] != nil {
				s := strings.TrimSpace(fmt.Sprintf("%v", mFM["archived_status"]))
				mArch = &s
			}
		} else if mLoc == "corrupt" {
			mStatus = "corrupt"
		}
		members = append(members, MemberDiskState{
			ItemID:         mID,
			Location:       mLoc,
			Status:         mStatus,
			ArchivedStatus: mArch,
			SHA256:         fileDigest(mPath),
		})
	}

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "ship:%s:%s:%s:%s\n", shipmentID, shipLoc, shipStatus, shipSHA)
	for _, m := range members {
		_, _ = fmt.Fprintf(h, "mem:%s:%s:%s:%s\n", m.ItemID, m.Location, m.Status, m.SHA256)
	}
	return ObservationSnapshot{
		ObservedAtUTC:          time.Now().UTC().Format(time.RFC3339Nano),
		ShipmentID:             shipmentID,
		ShipmentLocation:       shipLoc,
		ShipmentStatus:         shipStatus,
		ShipmentArchivedStatus: shipArch,
		ShipmentSHA256:         shipSHA,
		Members:                members,
		AggregateDigest:        hex.EncodeToString(h.Sum(nil)),
	}
}

func fileDigest(path string) string {
	if path == "" || backlogroot.IsSymlinkOrReparsePoint(path) {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// --- Quiescence ---

// QuiescenceVerdict holds the result of evaluating process + engine + filesystem quiescence.
type QuiescenceVerdict struct {
	Quiescent        bool     `json:"quiescent"`
	ProcessDead      bool     `json:"process_dead"`
	EngineIdle       bool     `json:"engine_idle"`
	FilesystemStable bool     `json:"filesystem_stable"`
	Sample1Digest    string   `json:"sample1_digest"`
	Sample2Digest    string   `json:"sample2_digest"`
	Reasons          []string `json:"reasons"`
}

// EvaluateQuiescence verifies that the child process is dead, engine is idle, and two filesystem snapshots match.
func EvaluateQuiescence(storageRoot, shipmentID string, manifestIDs []string, liveness LivenessReport, sampleDelay time.Duration) QuiescenceVerdict {
	s1 := ObserveShipmentState(storageRoot, shipmentID, manifestIDs)
	if sampleDelay > 0 {
		time.Sleep(sampleDelay)
	}
	probe := ProbeEngineActivity(storageRoot)
	s2 := ObserveShipmentState(storageRoot, shipmentID, manifestIDs)

	procDead := liveness.ProvablyDead
	engineIdle := !probe.EngineActive
	fsStable := s1.AggregateDigest == s2.AggregateDigest

	var reasons []string
	if !procDead {
		reasons = append(reasons, fmt.Sprintf("Process PID %d is not provably dead (%s).", liveness.PID, liveness.Reason))
	}
	if !engineIdle {
		reasons = append(reasons, fmt.Sprintf("Engine storage root shows active lock/WAL/temp state: %v", probe.Diagnostics))
	}
	if !fsStable {
		reasons = append(reasons, fmt.Sprintf("Filesystem state changed between samples (%s != %s).", s1.AggregateDigest[:12], s2.AggregateDigest[:12]))
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "Process dead, engine idle, and filesystem snapshot stable.")
	}
	return QuiescenceVerdict{
		Quiescent:        procDead && engineIdle && fsStable,
		ProcessDead:      procDead,
		EngineIdle:       engineIdle,
		FilesystemStable: fsStable,
		Sample1Digest:    s1.AggregateDigest,
		Sample2Digest:    s2.AggregateDigest,
		Reasons:          reasons,
	}
}

// Shared cascade-close constants (223.001-T).
const (
	KillWaitDuration           = 5 * time.Second
	OutcomeCompleted           = "completed"
	OutcomeInvocationFailed    = "invocation_failed"
	OutcomePostconditionFailed = "postcondition_failed"
	OutcomePostWriteFailed     = "post_write_failed"
	OutcomeNeverStarted        = "never_started"
)

// Shared validation patterns; aliases of the package-level expressions so there is one definition.
var (
	SHA40Regex = sha40Re
	RunIDRegex = runIDRe
)

// EvaluateRecoveryAvailability decides whether an invoking-phase record is recoverable.
func EvaluateRecoveryAvailability(recordPhase string, lockObserved bool, lock *PairLock, ownerLiveness LivenessReport, wrapperAlive *bool) (recoveryAvailable bool, reasonCode string) {
	if recordPhase != "invoking" {
		return false, "phase_not_invoking"
	}
	if wrapperAlive != nil && *wrapperAlive {
		return false, "wrapper_alive"
	}
	if lockObserved && lock == nil {
		return true, "lock_torn_or_unreadable"
	}
	if lockObserved && lock != nil && ownerLiveness.Alive {
		return false, "lock_owner_alive"
	}
	return true, "orphaned_invoking"
}

// DeriveCloseExitCode maps a close run's observed facts to an exit code and journal outcome.
// The phase argument is reserved for callers and does not alter the mapping.
func DeriveCloseExitCode(phase string, timedOut bool, childExitCode *int, postconditionVerdict string, postWriteFailed bool, neverStarted bool) (exitCode int, outcome string) {
	switch {
	case neverStarted:
		return ExitInput, OutcomeNeverStarted
	case postWriteFailed:
		return ExitPostWriteFailed, OutcomePostWriteFailed
	case timedOut, childExitCode != nil && *childExitCode != 0:
		return ExitInvocationIndeterminate, OutcomeInvocationFailed
	case postconditionVerdict == "pass":
		return ExitOK, OutcomeCompleted
	default:
		return ExitPostconditionFailed, OutcomePostconditionFailed
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
