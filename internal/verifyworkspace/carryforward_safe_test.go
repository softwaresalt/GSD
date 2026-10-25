package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeCarryForwardBytesRejectsOversizedAndNonRegular(t *testing.T) {
	ws := t.TempDir()
	gsd := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(gsd, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(gsd, "carry-forward.yaml")
	if err := os.WriteFile(p, []byte("schema_version: \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := safeCarryForwardBytes(ws, p); err != nil {
		t.Fatalf("small regular file rejected: %v", err)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("a", carryForwardMaxBytes+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := safeCarryForwardBytes(ws, p); err == nil {
		t.Fatal("oversized file accepted")
	}
	if _, err := loadCarryForwardYAML(ws, gsd); err == nil {
		t.Fatal("directory accepted as carry-forward file")
	}
	if err := os.WriteFile(p, []byte("a: 1\n---\nb: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCarryForwardYAML(ws, p); err == nil {
		t.Fatal("multi-document file accepted")
	}
}
