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

func TestCloseBundleRefusesGlobalBacklogitWithoutWorkspaceConfig(t *testing.T) {
	ws := t.TempDir()
	original := shipmentclose.ResolveBacklogitBinaryFunc
	t.Cleanup(func() { shipmentclose.ResolveBacklogitBinaryFunc = original })
	fake := filepath.Join(ws, "global", "backlogit.exe")
	marker := filepath.Join(ws, "global-backlogit-invoked")
	writeWorkflowHarnessFile(t, ws, filepath.ToSlash(filepath.Join("global", "backlogit.exe")), "fake engine")
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		if err := os.WriteFile(marker, []byte("invoked"), 0o600); err != nil {
			return shipmentclose.ResolvedBinary{}, err
		}
		return shipmentclose.ResolvedBinary{Path: fake, SHA256: strings.Repeat("a", 64)}, nil
	}

	var stdout, stderr strings.Builder
	rc := Run([]string{
		"shipment", "close-bundle", "--workspace", ws,
		"--shipment", "050-S", "--feature", "050-F", "--dry-run",
	}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "workspace Backlogit") {
		t.Fatalf("unconfigured close = rc %d, stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("global Backlogit resolver was invoked: %v", err)
	}
}
