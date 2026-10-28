package checkpoint

import (
	"context"

	"github.com/softwaresalt/GSD/internal/ops"
)

// ScanExitBlocking is the distinct exit condition a startup surface branches on
// when the blocking set is non-empty.
const ScanExitBlocking = 3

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

// Scan classifies every record under the workspace's checkpoint store with
// origin bound internally to "historical". It never rewrites a record.
//
// RED-phase structural stub (172.012-T); implemented by 172.013-T.
func Scan(workspace string) (Report, error) {
	panic("not implemented:Scan")
}

// ScanSpec is the guarded, read-only scan operation (MCP-projectable). It accepts
// no parameters: origin is not a parameter.
func ScanSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "checkpoint",
		Name:        "scan",
		Description: "Classify every checkpoint record under the store (read-only); reports valid, legacy and blocking sets.",
		MCP:         true,
		Handler: func(ctx context.Context, _ map[string]any) (ops.OperationResult, error) {
			panic("not implemented:ScanSpec.Handler")
		},
	}
}
