package telemetry

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // Pure-Go SQLite driver
)

var segmentFilenameRe = regexp.MustCompile(`^epochs-(\d{4})\.jsonl$`)

// SegmentedJSONLSink is an append-only JSONL sink with automatic segment file rotation.
type SegmentedJSONLSink struct {
	OutputDir          string
	MaxLinesPerSegment int
	MaxBytesPerSegment int
	Enabled            bool
	epochsWritten      int
}

// NewSegmentedJSONLSink constructs a SegmentedJSONLSink.
func NewSegmentedJSONLSink(outputDir string, maxLines, maxBytes int, enabled bool) (*SegmentedJSONLSink, error) {
	if maxLines <= 0 {
		maxLines = DefaultMaxLinesPerSegment
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytesPerSegment
	}
	if maxBytes < 512 {
		return nil, errors.New("max_bytes_per_segment must be >= 512")
	}
	abs, _ := filepath.Abs(outputDir)
	return &SegmentedJSONLSink{
		OutputDir:          abs,
		MaxLinesPerSegment: maxLines,
		MaxBytesPerSegment: maxBytes,
		Enabled:            enabled,
	}, nil
}

// TotalEpochsWritten returns the count of epochs written in this sink instance.
func (s *SegmentedJSONLSink) TotalEpochsWritten() int { return s.epochsWritten }

// ListSegments returns all existing segment files sorted by segment index.
func (s *SegmentedJSONLSink) ListSegments() []string {
	entries, err := os.ReadDir(s.OutputDir)
	if err != nil {
		return nil
	}
	type indexedPath struct {
		idx  int
		path string
	}
	var matched []indexedPath
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := segmentFilenameRe.FindStringSubmatch(e.Name())
		if m != nil {
			idx, _ := strconv.Atoi(m[1])
			matched = append(matched, indexedPath{idx: idx, path: filepath.Join(s.OutputDir, e.Name())})
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].idx < matched[j].idx
	})
	out := make([]string, len(matched))
	for i, m := range matched {
		out[i] = m.path
	}
	return out
}

func (s *SegmentedJSONLSink) segmentPath(index int) string {
	return filepath.Join(s.OutputDir, fmt.Sprintf("epochs-%04d.jsonl", index))
}

func countLinesAndBytes(path string) (int, int) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return 0, len(raw)
	}
	return len(strings.Split(text, "\n")), len(raw)
}

func (s *SegmentedJSONLSink) resolveActiveSegment(incomingBytes int) string {
	segments := s.ListSegments()
	if len(segments) == 0 {
		return s.segmentPath(1)
	}
	latest := segments[len(segments)-1]
	m := segmentFilenameRe.FindStringSubmatch(filepath.Base(latest))
	latestIdx := 1
	if m != nil {
		latestIdx, _ = strconv.Atoi(m[1])
	}
	lineCount, byteSize := countLinesAndBytes(latest)
	if lineCount >= s.MaxLinesPerSegment || (lineCount > 0 && byteSize+incomingBytes > s.MaxBytesPerSegment) {
		return s.segmentPath(latestIdx + 1)
	}
	return latest
}

// Append appends a single epoch to the active JSONL segment, rotating if needed.
func (s *SegmentedJSONLSink) Append(epoch TaskTelemetryEpoch) (string, error) {
	if !s.Enabled {
		return "", nil
	}
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		return "", err
	}
	j, err := epoch.ToJSON()
	if err != nil {
		return "", err
	}
	serialized := j + "\n"
	incomingBytes := len(serialized)
	target := s.resolveActiveSegment(incomingBytes)
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(serialized); err != nil {
		return "", err
	}
	s.epochsWritten++
	return target, nil
}

// AppendBatch appends multiple epochs sequentially, rotating segments as needed.
func (s *SegmentedJSONLSink) AppendBatch(epochs []TaskTelemetryEpoch) (int, error) {
	if !s.Enabled {
		return 0, nil
	}
	count := 0
	for _, ep := range epochs {
		p, err := s.Append(ep)
		if err != nil {
			return count, err
		}
		if p != "" {
			count++
		}
	}
	return count, nil
}

// ReadAll reads and deserializes all epochs across all segments in chronological segment order.
func (s *SegmentedJSONLSink) ReadAll() ([]TaskTelemetryEpoch, error) {
	var results []TaskTelemetryEpoch
	for _, seg := range s.ListSegments() {
		raw, err := os.ReadFile(seg)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			stripped := strings.TrimSpace(line)
			if stripped == "" {
				continue
			}
			ep, err := EpochFromJSON(stripped)
			if err != nil {
				return nil, err
			}
			results = append(results, ep)
		}
	}
	return results, nil
}

// ReadAllRaw reads all epochs as raw maps across all segments.
func (s *SegmentedJSONLSink) ReadAllRaw() ([]map[string]any, error) {
	var results []map[string]any
	for _, seg := range s.ListSegments() {
		raw, err := os.ReadFile(seg)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			stripped := strings.TrimSpace(line)
			if stripped == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(stripped), &m); err != nil {
				return nil, err
			}
			results = append(results, m)
		}
	}
	return results, nil
}

const createTableSQL = `
CREATE TABLE IF NOT EXISTS telemetry_epochs (
    epoch_id TEXT PRIMARY KEY,
    schema_version TEXT NOT NULL,
    task_id TEXT NOT NULL,
    task_type TEXT NOT NULL,
    parent_id TEXT,
    shipment_id TEXT,
    title TEXT NOT NULL,
    subagent TEXT NOT NULL,
    primary_stage TEXT NOT NULL,
    started_at TEXT NOT NULL,
    ended_at TEXT NOT NULL,
    duration_ms REAL NOT NULL,
    terminal_disposition TEXT NOT NULL,
    artifact_status_before TEXT NOT NULL,
    artifact_status_after TEXT NOT NULL,
    first_pass_success INTEGER NOT NULL,
    diff_lines_added INTEGER NOT NULL,
    diff_lines_removed INTEGER NOT NULL,
    files_changed_count INTEGER NOT NULL,
    git_end_sha TEXT,
    pr_number INTEGER,
    total_tokens INTEGER,
    token_evidence_class TEXT NOT NULL,
    total_tool_calls INTEGER NOT NULL,
    failed_tool_calls INTEGER NOT NULL,
    estimated_size TEXT,
    success_signal REAL NOT NULL,
    payload_json TEXT NOT NULL,
    recorded_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_telemetry_epochs_task_id
    ON telemetry_epochs (task_id);
CREATE INDEX IF NOT EXISTS idx_telemetry_epochs_shipment_id
    ON telemetry_epochs (shipment_id);
CREATE INDEX IF NOT EXISTS idx_telemetry_epochs_started_at
    ON telemetry_epochs (started_at);
CREATE INDEX IF NOT EXISTS idx_telemetry_epochs_disposition
    ON telemetry_epochs (terminal_disposition);
CREATE INDEX IF NOT EXISTS idx_telemetry_epochs_primary_stage
    ON telemetry_epochs (primary_stage);
`

// TelemetrySink is a local SQLite sink for TaskTelemetryEpoch records with optional JSONL dual-write.
type TelemetrySink struct {
	Config    TelemetryConfig
	JSONLSink *SegmentedJSONLSink
}

// NewTelemetrySink constructs a TelemetrySink from config and optional Workspace.
func NewTelemetrySink(config *TelemetryConfig, workspace string, enableJSONLDualWrite bool) (*TelemetrySink, error) {
	var cfg TelemetryConfig
	if config != nil {
		cfg = *config
	} else {
		var err error
		cfg, err = LoadTelemetryConfig(workspace, nil)
		if err != nil {
			return nil, err
		}
	}
	var jSink *SegmentedJSONLSink
	if enableJSONLDualWrite && cfg.JSONLOutputDir != "" {
		var err error
		jSink, err = NewSegmentedJSONLSink(cfg.JSONLOutputDir, cfg.JSONLMaxLinesPerSegment, cfg.JSONLMaxBytesPerSegment, cfg.Enabled)
		if err != nil {
			return nil, err
		}
	}
	return &TelemetrySink{
		Config:    cfg,
		JSONLSink: jSink,
	}, nil
}

// Enabled reports whether telemetry recording is enabled.
func (s *TelemetrySink) Enabled() bool { return s.Config.Enabled }

// DatabasePath returns the configured SQLite database path.
func (s *TelemetrySink) DatabasePath() string { return s.Config.DatabasePath }

func (s *TelemetrySink) openDB() (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(s.Config.DatabasePath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", s.Config.DatabasePath)
	if err != nil {
		return nil, err
	}
	_, _ = db.Exec("PRAGMA journal_mode=WAL;")
	_, _ = db.Exec("PRAGMA synchronous=NORMAL;")
	if _, err := db.Exec(createTableSQL); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func insertEpochTx(tx *sql.Tx, epoch TaskTelemetryEpoch) error {
	nowISO := time.Now().UTC().Format(time.RFC3339Nano)
	payloadJSON, err := epoch.ToJSON()
	if err != nil {
		return err
	}
	fps := 0
	if epoch.FirstPassSuccess {
		fps = 1
	}
	var parentID, shipmentID, gitEndSHA, estSize any
	if epoch.ParentID != "" {
		parentID = epoch.ParentID
	}
	if epoch.ShipmentID != "" {
		shipmentID = epoch.ShipmentID
	}
	if epoch.GitEndSHA != "" {
		gitEndSHA = epoch.GitEndSHA
	}
	if epoch.BacklogSizing.EstimatedSize != "" {
		estSize = epoch.BacklogSizing.EstimatedSize
	}
	var prNum, totTokens any
	if epoch.PRNumber != nil {
		prNum = *epoch.PRNumber
	}
	if epoch.TokenUsage.TotalTokens != nil {
		totTokens = *epoch.TokenUsage.TotalTokens
	}
	_, err = tx.Exec(`
		INSERT OR REPLACE INTO telemetry_epochs (
			epoch_id, schema_version, task_id, task_type, parent_id,
			shipment_id, title, subagent, primary_stage, started_at,
			ended_at, duration_ms, terminal_disposition,
			artifact_status_before, artifact_status_after,
			first_pass_success, diff_lines_added, diff_lines_removed,
			files_changed_count, git_end_sha, pr_number,
			total_tokens, token_evidence_class, total_tool_calls,
			failed_tool_calls, estimated_size, success_signal,
			payload_json, recorded_at
		) VALUES (
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?,
			?, ?,
			?, ?, ?,
			?, ?, ?,
			?, ?, ?,
			?, ?, ?,
			?, ?
		)`,
		epoch.EpochID,
		epoch.SchemaVersion,
		epoch.TaskID,
		epoch.TaskType,
		parentID,
		shipmentID,
		epoch.Title,
		epoch.Subagent,
		epoch.PrimaryStage,
		epoch.StartedAt,
		epoch.EndedAt,
		epoch.DurationMs,
		epoch.TerminalDisposition,
		epoch.ArtifactStatusBefore,
		epoch.ArtifactStatusAfter,
		fps,
		epoch.DiffLinesAdded,
		epoch.DiffLinesRemoved,
		epoch.FilesChangedCount,
		gitEndSHA,
		prNum,
		totTokens,
		epoch.TokenUsage.EvidenceClass,
		epoch.ToolCalls.TotalCalls,
		epoch.ToolCalls.FailedCalls,
		estSize,
		epoch.SuccessSignal,
		payloadJSON,
		nowISO,
	)
	return err
}

// RecordEpoch persists a single TaskTelemetryEpoch if telemetry is enabled.
func (s *TelemetrySink) RecordEpoch(epoch TaskTelemetryEpoch) (bool, error) {
	if !s.Config.Enabled {
		return false, nil
	}
	if err := epoch.Validate(); err != nil {
		return false, err
	}
	db, err := s.openDB()
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	if err := insertEpochTx(tx, epoch); err != nil {
		_ = tx.Rollback()
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if s.JSONLSink != nil {
		if _, err := s.JSONLSink.Append(epoch); err != nil {
			return false, err
		}
	}
	return true, nil
}

// RecordBatch persists a batch of epochs atomically if telemetry is enabled.
func (s *TelemetrySink) RecordBatch(epochs []TaskTelemetryEpoch) (int, error) {
	if !s.Config.Enabled || len(epochs) == 0 {
		return 0, nil
	}
	for i := range epochs {
		if err := epochs[i].Validate(); err != nil {
			return 0, err
		}
	}
	db, err := s.openDB()
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	for _, ep := range epochs {
		if err := insertEpochTx(tx, ep); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if s.JSONLSink != nil {
		if _, err := s.JSONLSink.AppendBatch(epochs); err != nil {
			return 0, err
		}
	}
	return len(epochs), nil
}

// CountEpochs returns the total number of stored epochs.
func (s *TelemetrySink) CountEpochs() int {
	if _, err := os.Stat(s.Config.DatabasePath); err != nil {
		return 0
	}
	db, err := s.openDB()
	if err != nil {
		return 0
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM telemetry_epochs").Scan(&n); err != nil {
		return 0
	}
	return n
}

// GetEpoch retrieves a single epoch by epoch_id.
func (s *TelemetrySink) GetEpoch(epochID string) (*TaskTelemetryEpoch, error) {
	if _, err := os.Stat(s.Config.DatabasePath); err != nil {
		return nil, nil
	}
	db, err := s.openDB()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	var payload string
	err = db.QueryRow("SELECT payload_json FROM telemetry_epochs WHERE epoch_id = ?", epochID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ep, err := EpochFromJSON(payload)
	if err != nil {
		return nil, err
	}
	return &ep, nil
}

// QueryFilter specifies filters for QueryEpochs.
type QueryFilter struct {
	TaskID              string
	ShipmentID          string
	TerminalDisposition string
	PrimaryStage        string
	Subagent            string
	EstimatedSize       string
	Limit               int
}

// QueryEpochs queries stored epochs with optional filters, ordered by started_at ASC.
func (s *TelemetrySink) QueryEpochs(f QueryFilter) ([]TaskTelemetryEpoch, error) {
	if _, err := os.Stat(s.Config.DatabasePath); err != nil {
		return nil, nil
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 500
	}
	var clauses []string
	var params []any
	if f.TaskID != "" {
		clauses = append(clauses, "task_id = ?")
		params = append(params, f.TaskID)
	}
	if f.ShipmentID != "" {
		clauses = append(clauses, "shipment_id = ?")
		params = append(params, f.ShipmentID)
	}
	if f.TerminalDisposition != "" {
		clauses = append(clauses, "terminal_disposition = ?")
		params = append(params, f.TerminalDisposition)
	}
	if f.PrimaryStage != "" {
		clauses = append(clauses, "primary_stage = ?")
		params = append(params, f.PrimaryStage)
	}
	if f.Subagent != "" {
		clauses = append(clauses, "subagent = ?")
		params = append(params, f.Subagent)
	}
	if f.EstimatedSize != "" {
		clauses = append(clauses, "estimated_size = ?")
		params = append(params, f.EstimatedSize)
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}
	query := fmt.Sprintf("SELECT payload_json FROM telemetry_epochs %s ORDER BY started_at ASC LIMIT ?", whereSQL)
	params = append(params, limit)

	db, err := s.openDB()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(query, params...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var results []TaskTelemetryEpoch
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		ep, err := EpochFromJSON(payload)
		if err != nil {
			return nil, err
		}
		results = append(results, ep)
	}
	return results, rows.Err()
}

// PurgeExpired deletes epochs older than retentionDays (or configured RetentionDays).
func (s *TelemetrySink) PurgeExpired(retentionDays int) (int, error) {
	if _, err := os.Stat(s.Config.DatabasePath); err != nil {
		return 0, nil
	}
	days := retentionDays
	if days <= 0 {
		days = s.Config.RetentionDays
	}
	if days < 1 {
		return 0, fmt.Errorf("retention days must be >= 1, got %d", days)
	}
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour).Format(time.RFC3339Nano)
	db, err := s.openDB()
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	res, err := db.Exec("DELETE FROM telemetry_epochs WHERE recorded_at < ?", cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ExportJSONL exports stored epochs to a newline-delimited JSONL file.
func (s *TelemetrySink) ExportJSONL(targetPath string, f QueryFilter) (int, error) {
	if f.Limit <= 0 {
		f.Limit = 10000
	}
	epochs, err := s.QueryEpochs(f)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return 0, err
	}
	file, err := os.Create(targetPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	w := bufio.NewWriter(file)
	for _, ep := range epochs {
		j, err := ep.ToJSON()
		if err != nil {
			return 0, err
		}
		if _, err := w.WriteString(j + "\n"); err != nil {
			return 0, err
		}
	}
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return len(epochs), nil
}

// ImportJSONL imports epochs from a JSONL file into the SQLite sink (requires sink enabled).
func (s *TelemetrySink) ImportJSONL(sourcePath string) (int, error) {
	if !s.Config.Enabled {
		return 0, nil
	}
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return 0, err
	}
	var epochs []TaskTelemetryEpoch
	for _, line := range strings.Split(string(raw), "\n") {
		stripped := strings.TrimSpace(line)
		if stripped == "" {
			continue
		}
		ep, err := EpochFromJSON(stripped)
		if err != nil {
			return 0, err
		}
		epochs = append(epochs, ep)
	}
	return s.RecordBatch(epochs)
}
