package gates

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// ForceAuditRelPath is the workspace-relative append-only audit log for
// operator --force overrides of a pipeline-topology BLOCK.
const ForceAuditRelPath = ".gsd/gates/pipeline-topology-force.jsonl"

const CopilotReviewForceAuditRelPath = ".gsd/gates/copilot-review-force.jsonl"

func ValidateOperatorReason(reason string) error {
	for _, r := range reason {
		if unicode.IsControl(r) {
			return errors.New("operator reason contains a control character")
		}
	}
	if len(strings.TrimSpace(reason)) < 5 {
		return errors.New("operator reason must contain at least five characters")
	}
	return nil
}

func AppendCopilotReviewForceAudit(workspace string, record map[string]any) (string, error) {
	if _, err := appendAuditJSONL(workspace, CopilotReviewForceAuditRelPath, record); err != nil {
		return "", err
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(CopilotReviewForceAuditRelPath)), nil
}

// AppendForceAudit durably appends one JSON line describing an override and
// returns the log path. Callers must fail closed when it returns an error.
func AppendForceAudit(workspace string, record map[string]any) (string, error) {
	return appendAuditJSONL(workspace, ForceAuditRelPath, record)
}

// VerifyAuditFileSingleLink checks that an open audit log handle refers to a
// single-link (nlink == 1) regular, non-reparse file.
func VerifyAuditFileSingleLink(f *os.File) error {
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		return fmt.Errorf("force audit: audit file is multiply linked or not a single-link regular file: %w", err)
	}
	return nil
}

func appendAuditJSONL(workspace, relPath string, record map[string]any) (string, error) {
	if record == nil {
		return "", errors.New("force audit: empty record")
	}
	if workspace == "" {
		return "", errors.New("force audit: empty workspace")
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
	var decoded any
	if err := json.Unmarshal(line, &decoded); err != nil {
		return "", err
	}
	var validate func(any) error
	validate = func(value any) error {
		switch v := value.(type) {
		case string:
			if strings.ContainsAny(v, "\n\r\x00") {
				return errors.New("force audit: record contains a newline or NUL")
			}
		case map[string]any:
			for key, item := range v {
				if err := validate(key); err != nil {
					return err
				}
				if err := validate(item); err != nil {
					return err
				}
			}
		case []any:
			for _, item := range v {
				if err := validate(item); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := validate(decoded); err != nil {
		return "", err
	}
	if bytes.Count(line, []byte("\n")) != 0 {
		return "", errors.New("force audit: record is not a single line")
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if _, err := safefs.ResolveContainedPath(root, relPath); err != nil {
		return "", err
	}
	dir := root
	for _, component := range []string{".gsd", "gates"} {
		dir = filepath.Join(dir, component)
		st, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
			st, err = os.Lstat(dir)
		}
		if err != nil {
			return "", err
		}
		if !st.IsDir() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(dir) {
			return "", errors.New("force audit: audit directory is a symlink, reparse point, or not a directory")
		}
		// Sync the parent so this directory's entry is durable before the audit
		// record is written into it; a sync failure fails the override closed.
		if err := safefs.SyncDirectoryDurable(filepath.Dir(dir)); err != nil {
			return "", err
		}
	}
	path := filepath.Join(dir, filepath.Base(filepath.FromSlash(relPath)))
	resolved, err := safefs.ResolveContainedPath(root, relPath)
	if err != nil {
		return "", err
	}
	if resolved != path && (runtime.GOOS != "windows" || !strings.EqualFold(resolved, path)) {
		return "", errors.New("force audit: audit path resolves away from its lexical location")
	}
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(path) {
			return "", errors.New("force audit: audit file is not a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return "", err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return "", err
	}
	leafInfo, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !leafInfo.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(path) || !os.SameFile(info, leafInfo) {
		_ = f.Close()
		return "", errors.New("force audit: audit file changed during open")
	}
	if err := VerifyAuditFileSingleLink(f); err != nil {
		_ = f.Close()
		return "", err
	}
	if size := info.Size(); size > 0 {
		// A nonempty log must end at a record boundary; an unterminated tail (an
		// interrupted or short earlier write) would swallow this record into a
		// fragment. Fail closed and leave the existing bytes untouched.
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			_ = f.Close()
			return "", fmt.Errorf("force audit: read audit tail: %w", err)
		}
		if last[0] != '\n' {
			_ = f.Close()
			return "", errors.New("force audit: audit log ends with an unterminated record; refusing to append")
		}
	}
	if n, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return "", err
	} else if n != len(line)+1 {
		_ = f.Close()
		return "", fmt.Errorf("force audit: %w", io.ErrShortWrite)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	// Sync the containing directory so a newly created log entry is durable.
	if err := safefs.SyncDirectoryDurable(dir); err != nil {
		return "", err
	}
	return path, nil
}
