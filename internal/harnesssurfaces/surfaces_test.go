package harnesssurfaces

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReasonRegistryAndTaskIDSortKey(t *testing.T) {
	if len(ReasonRegistry) != 47 {
		t.Fatalf("expected 47 reason codes in ReasonRegistry, got %d", len(ReasonRegistry))
	}
	spec, ok := ReasonSpecFor("ALL_SURFACES_PRESENT")
	if !ok || spec.State != StateHarnessReady || spec.ExitCode != 0 {
		t.Fatalf("unexpected spec for ALL_SURFACES_PRESENT: %+v", spec)
	}
	if compareTaskIDs("2.9-T", "2.10-T") >= 0 {
		t.Fatal("expected 2.9-T to sort before 2.10-T")
	}
	if compareTaskIDs("99.001-T", "100.001-T") >= 0 {
		t.Fatal("expected 99.001-T to sort before 100.001-T")
	}
}

func TestResolveShipmentStates(t *testing.T) {
	tmp := t.TempDir()
	queueDir := filepath.Join(tmp, ".backlogit", "queue")
	if err := os.MkdirAll(queueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Shipment with task declaring harness-surface:none -> NO_SURFACES_REQUIRED (HARNESS_READY)
	shipMD := "---\nid: 100-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 100.001-T\n---\n"
	taskMD := "---\nid: 100.001-T\nartifact_type: task\nlabels:\n  - harness-surface:none\n---\n"
	_ = os.WriteFile(filepath.Join(queueDir, "100-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(queueDir, "100.001-T.md"), []byte(taskMD), 0o644)

	res, err := ResolveShipment(tmp, "100-S", nil)
	if err != nil {
		t.Fatalf("ResolveShipment failed: %v", err)
	}
	if res.State != StateHarnessReady || res.ReasonCode != "NO_SURFACES_REQUIRED" || res.ExitCode != 0 {
		t.Fatalf("expected HARNESS_READY / NO_SURFACES_REQUIRED, got %+v", res)
	}

	// Task declaring harness-surface:harness-architect with matching template, manifest, and installed file
	taskArchMD := "---\nid: 100.001-T\nartifact_type: task\nlabels:\n  - harness-surface:harness-architect\n---\n"
	_ = os.WriteFile(filepath.Join(queueDir, "100.001-T.md"), []byte(taskArchMD), 0o644)

	tmplContent := "# Harness Architect for {{PROJECT_NAME}}\n"
	renderedContent := "# Harness Architect for Demo\n"
	sum := sha256.Sum256([]byte(renderedContent))
	cs := hex.EncodeToString(sum[:])

	_ = os.MkdirAll(filepath.Join(tmp, "templates", "skills", "harness-architect"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "templates", "skills", "harness-architect", "SKILL.md.tmpl"), []byte(tmplContent), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, ".github", "skills", "harness-architect"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, ".github", "skills", "harness-architect", "SKILL.md"), []byte(renderedContent), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, ".gsd"), 0o755)
	manifestYAML := "artifacts:\n  - path: .github/skills/harness-architect/SKILL.md\n    template: skills/harness-architect/SKILL.md.tmpl\n    checksum: " + cs + "\nvariables_used:\n  PROJECT_NAME: Demo\n"
	_ = os.WriteFile(filepath.Join(tmp, ".gsd", "harness-manifest.yaml"), []byte(manifestYAML), 0o644)

	resReady, err := ResolveShipment(tmp, "100-S", nil)
	if err != nil {
		t.Fatalf("ResolveShipment failed: %v", err)
	}
	if resReady.State != StateHarnessReady || resReady.ReasonCode != "ALL_SURFACES_PRESENT" || len(resReady.Surfaces) != 1 {
		t.Fatalf("expected ALL_SURFACES_PRESENT, got %+v", resReady)
	}
}
