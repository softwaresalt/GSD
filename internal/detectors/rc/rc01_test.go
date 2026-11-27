package rc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

func TestRC01RegistrationAndShortCircuit(t *testing.T) {
	reg, err := Register(detectors.NewDetectorRegistry())
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.Get("RC-01")
	if !ok {
		t.Fatal("RC-01 not registered")
	}
	ctx := detectors.NewDetectorContext(t.TempDir())
	ctx.TargetFiles = []string{}
	if got := entry.Fn(ctx); len(got) != 0 {
		t.Fatalf("empty target files were inspected: %#v", got)
	}
}

func TestRC01MD041Docs(t *testing.T) {
	ws := t.TempDir()
	rel := "docs/reviews/bad.md"
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("---\ntitle: Bad\n---\n\n## No H1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{rel}
	findings := EntryRC01().Fn(ctx)
	if len(findings) != 1 {
		t.Fatalf("findings=%#v", findings)
	}
}

func TestRC01UnknownGraduatedRuleFailsClosed(t *testing.T) {
	ws := t.TempDir()
	indexPath := filepath.Join(ws, ".gsd", "continuous-learning", "pr-escapes.json")
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, []byte(`{"schema_version":"1.0.0","observations":[],"graduated_detectors":["UNKNOWN_RULE"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := detectors.NewDetectorContext(ws)
	ctx.TargetFiles = []string{"docs/reviews/x.md"}
	findings := EntryRC01().Fn(ctx)
	if len(findings) == 0 || findings[0].RawDetail != "unknown graduated detector" {
		t.Fatalf("unknown rule not rejected: %#v", findings)
	}
}
