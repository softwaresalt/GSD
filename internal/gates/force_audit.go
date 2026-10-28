package gates

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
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
	path, err := ops.ResolveContainedPath(workspace, ForceAuditRelPath)
	if err != nil {
		return "", err
	}
	dir, err := ops.ResolveContainedPath(workspace, filepath.ToSlash(filepath.Dir(filepath.FromSlash(ForceAuditRelPath))))
	if err != nil {
		return "", err
	}
	// The resolved leaf must be the lexical leaf, and the leaf itself must not be
	// a link even when its target is contained.
	lexicalPath := filepath.Join(dir, filepath.Base(ForceAuditRelPath))
	if path != lexicalPath {
		return "", errors.New("force audit: audit path resolves away from its lexical location")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if st, lerr := os.Lstat(lexicalPath); lerr == nil {
		if st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(lexicalPath) {
			return "", errors.New("force audit: audit file is a symlink or reparse point")
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return "", lerr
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
