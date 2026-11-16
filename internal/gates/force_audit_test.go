package gates

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAppendForceAudit_RejectsHardLinkedAuditFileOutsideWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name    string
		relPath string
		append  func(ws string, rec map[string]any) (string, error)
	}{
		{
			name:    "copilot_review_force_audit",
			relPath: CopilotReviewForceAuditRelPath,
			append:  AppendCopilotReviewForceAudit,
		},
		{
			name:    "pipeline_topology_force_audit",
			relPath: ForceAuditRelPath,
			append:  AppendForceAudit,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			outsideDir := t.TempDir()
			outsideTarget := filepath.Join(outsideDir, "target.jsonl")
			initial := []byte("{\"existing\":\"record\"}\n")
			if err := os.WriteFile(outsideTarget, initial, 0o600); err != nil {
				t.Fatal(err)
			}
			auditPath := filepath.Join(ws, filepath.FromSlash(tc.relPath))
			if err := os.MkdirAll(filepath.Dir(auditPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(outsideTarget, auditPath); err != nil {
				t.Skipf("hard link unavailable: %v", err)
			}
			if _, err := tc.append(ws, map[string]any{"event": "override", "reason": "testing"}); err == nil {
				t.Fatalf("%s accepted hard-linked audit file outside workspace", tc.name)
			}
			after, err := os.ReadFile(outsideTarget)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, initial) {
				t.Fatalf("outside target modified: got %q, want %q", after, initial)
			}
		})
	}
}
