package gates

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// ForceAuditRelPath is the workspace-relative append-only audit log for
// operator --force overrides of a pipeline-topology BLOCK.
const ForceAuditRelPath = ".gsd/gates/pipeline-topology-force.jsonl"

// AppendForceAudit durably appends one JSON line describing an override and
// returns the log path. Callers must fail closed when it returns an error.
func AppendForceAudit(workspace string, record map[string]any) (string, error) {
	if record == nil {
		return "", errors.New("force audit: empty record")
	}
	path := filepath.Join(workspace, filepath.FromSlash(ForceAuditRelPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	rec := make(map[string]any, len(record)+1)
	for k, v := range record {
		rec[k] = v
	}
	rec["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	line, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, nil
}
