package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

func TestCloseUsesRegistryPinnedBacklogitWithoutGlobalFallback(t *testing.T) {
	ws := t.TempDir()
	original := shipmentclose.ResolveBacklogitBinaryFunc
	t.Cleanup(func() { shipmentclose.ResolveBacklogitBinaryFunc = original })
	legacyCalls := 0
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		legacyCalls++
		return shipmentclose.ResolvedBinary{Path: "global-backlogit"}, nil
	}
	writeWorkflowHarnessFile(t, ws, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/pinned-backlogit.exe\n")
	path := filepath.Join(ws, ".bin", "pinned-backlogit.exe")
	if _, err := resolveCloseCommandBacklogit(ws, false); err == nil || legacyCalls != 0 {
		t.Fatalf("missing pinned engine fell back to a global tool: calls=%d, err=%v", legacyCalls, err)
	}
	writeWorkflowHarnessFile(t, ws, ".bin/pinned-backlogit.exe", "pinned engine bytes")
	got, err := resolveCloseCommandBacklogit(ws, false)
	if err != nil || !strings.EqualFold(got.Path, path) || len(got.SHA256) != 64 || legacyCalls != 0 {
		t.Fatalf("default close resolved %+v, legacy calls=%d, err=%v", got, legacyCalls, err)
	}
	if err := os.Remove(filepath.Join(ws, ".gsd", "backlog-registry.yaml")); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveCloseCommandBacklogit(ws, false); err != nil || got.Path != "global-backlogit" || legacyCalls != 1 {
		t.Fatalf("legacy workspace resolution = %+v, calls=%d, err=%v", got, legacyCalls, err)
	}
}
