package checkpoint

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
)

// ScanExitBlocking is the distinct exit condition a startup surface branches on
// when the blocking set is non-empty.
const ScanExitBlocking = 3

// Scan outcome tokens.
const (
	OutcomeScanClean    = "SCAN_CLEAN"
	OutcomeScanBlocking = "SCAN_BLOCKING"
	OutcomeScanError    = "SCAN_ERROR"
)

// scanLimits bound each historical record read.
var scanLimits = ops.BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 64}

// RecordResult is one classified record.
type RecordResult struct {
	File     string `json:"file"`
	Class    Class  `json:"class"`
	Token    Token  `json:"token,omitempty"`
	Blocking bool   `json:"blocking"`
	Reason   string `json:"reason,omitempty"`
}

// Bucket enumerates a result set by filename and count so no exemption is silent.
type Bucket struct {
	Count int      `json:"count"`
	Files []string `json:"files"`
}

// Report is the machine-readable scan result shared by CLI and MCP.
type Report struct {
	Total    int            `json:"total"`
	Records  []RecordResult `json:"records"`
	Valid    Bucket         `json:"valid"`
	Legacy   Bucket         `json:"legacy"`
	Blocking Bucket         `json:"blocking"`
}

// ExitCode is 0 for an empty blocking set and ScanExitBlocking otherwise.
func (r Report) ExitCode() int {
	if r.Blocking.Count > 0 {
		return ScanExitBlocking
	}
	return 0
}

// classifyFile reads a record ONCE under the scan bounds (never following a
// symlinked record) and classifies exactly those bytes.
func classifyFile(path string) Outcome {
	st, err := os.Lstat(path)
	if err != nil {
		return malformed("record could not be inspected: %v", err)
	}
	if !st.Mode().IsRegular() {
		return malformed("record is not a regular file (a symlink or special file is never followed)")
	}
	f, err := os.Open(path)
	if err != nil {
		return malformed("record could not be opened: %v", err)
	}
	defer f.Close()
	if fst, serr := f.Stat(); serr != nil || !os.SameFile(st, fst) {
		return malformed("record changed while it was being read")
	}
	data, err := io.ReadAll(io.LimitReader(f, scanLimits.MaxBytes+1))
	if err != nil {
		return malformed("record could not be read: %v", err)
	}
	if res := ops.ParseBoundedJSON(data, path, scanLimits); res.Quarantine != nil {
		q := res.Quarantine
		return malformed("unreadable or unparseable record (%s): %s", q.Reason, q.Detail)
	}
	return ClassifyBytes(data, OriginHistorical)
}

// Scan classifies EVERY record (every *.json file; the store holds no other
// record type) under the workspace's checkpoint store with the origin bound
// internally to "historical". No record is skipped, none is left unclassified,
// and none is rewritten. A missing store is an empty corpus. A store that cannot
// be enumerated is an error, and the caller must treat any scan error as
// fail-closed (the CLI exits 1, distinct from the blocking exit 3).
func Scan(workspace string) (Report, error) {
	rep := Report{Records: []RecordResult{}, Valid: Bucket{Files: []string{}}, Legacy: Bucket{Files: []string{}}, Blocking: Bucket{Files: []string{}}}
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return rep, fmt.Errorf("checkpoint store unavailable: %w", err)
	}
	dir := filepath.Join(root, "checkpoints")
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return rep, nil
	}
	var rels []string
	walkErr := filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	})
	if walkErr != nil {
		return rep, fmt.Errorf("checkpoint store could not be enumerated: %w", walkErr)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		out := classifyFile(filepath.Join(dir, filepath.FromSlash(rel)))
		rep.Records = append(rep.Records, RecordResult{File: rel, Class: out.Class, Token: out.Token, Blocking: out.Blocking, Reason: out.Reason})
		switch {
		case out.Blocking:
			rep.Blocking.Files = append(rep.Blocking.Files, rel)
		case out.Class == ClassLegacyNoSchemaVersion:
			rep.Legacy.Files = append(rep.Legacy.Files, rel)
		default:
			rep.Valid.Files = append(rep.Valid.Files, rel)
		}
	}
	rep.Total = len(rep.Records)
	rep.Valid.Count, rep.Legacy.Count, rep.Blocking.Count = len(rep.Valid.Files), len(rep.Legacy.Files), len(rep.Blocking.Files)
	return rep, nil
}

// ToMap renders the report as the JSON object both front ends emit.
func (r Report) ToMap() map[string]any {
	b, _ := json.Marshal(r)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ScanSpec is the guarded, read-only scan operation (MCP-projectable). It accepts
// no parameters: origin is not a parameter.
func ScanSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "checkpoint",
		Name:        "scan",
		Description: "Classify every checkpoint record under the store (read-only); reports valid, legacy and blocking sets.",
		MCP:         true,
		Handler: func(_ context.Context, _ map[string]any) (ops.OperationResult, error) {
			ws, err := os.Getwd()
			if err != nil {
				return ops.OperationResult{Outcome: OutcomeScanError, Code: "WORKSPACE_UNAVAILABLE", Message: "working directory could not be determined"}, nil
			}
			rep, err := Scan(ws)
			if err != nil {
				return ops.OperationResult{Outcome: OutcomeScanError, Code: "STORE_UNAVAILABLE", Message: err.Error()}, nil
			}
			res := ops.OperationResult{Outcome: OutcomeScanClean, OK: true, Data: rep.ToMap()}
			if rep.Blocking.Count > 0 {
				res.Outcome, res.OK = OutcomeScanBlocking, false
				res.Message = fmt.Sprintf("%d blocking record(s); startup must fail closed to operator handoff", rep.Blocking.Count)
			}
			return res, nil
		},
	}
}
