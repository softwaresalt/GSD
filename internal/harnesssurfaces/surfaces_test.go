package harnesssurfaces

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/harnessread"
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

func setupInstalledOnlyWorkspace(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	queueDir := filepath.Join(tmp, ".backlogit", "queue")
	if err := os.MkdirAll(queueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shipMD := "---\nid: 100-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 100.001-T\n---\n"
	taskMD := "---\nid: 100.001-T\nartifact_type: task\nlabels:\n  - harness-surface:harness-architect\n---\n"
	rendered := "# Harness Architect for Demo\n"
	sum := sha256.Sum256([]byte(rendered))
	manifest := "artifacts:\n  - path: .github/skills/harness-architect/SKILL.md\n    template: skills/harness-architect/SKILL.md.tmpl\n    checksum: " + hex.EncodeToString(sum[:]) + "\nvariables_used:\n  PROJECT_NAME: Demo\n"
	files := map[string]string{
		filepath.Join(".backlogit", "queue", "100-S.md"):                    shipMD,
		filepath.Join(".backlogit", "queue", "100.001-T.md"):                taskMD,
		filepath.Join(".github", "skills", "harness-architect", "SKILL.md"): rendered,
		filepath.Join(".gsd", "harness-manifest.yaml"):                      manifest,
	}
	for rel, body := range files {
		p := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tmp
}

const homeTemplate = "# Harness Architect for {{PROJECT_NAME}}\n"

func assertInstalledResolved(t *testing.T, ws string) {
	t.Helper()
	res, err := ResolveShipment(ws, "100-S", nil)
	if err != nil {
		t.Fatalf("ResolveShipment failed: %v", err)
	}
	if res.State != StateHarnessReady || res.ReasonCode != "ALL_SURFACES_PRESENT" {
		t.Fatalf("expected ALL_SURFACES_PRESENT, got %+v", res)
	}
}

func TestResolveShipmentInstalledWorkspaceFallsBackToGSDHomeDir(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	home := t.TempDir()
	p := filepath.Join(home, "templates", "skills", "harness-architect", "SKILL.md.tmpl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(homeTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", home)
	assertInstalledResolved(t, ws)
}

func TestResolveShipmentInstalledWorkspaceFallsBackToGSDHomeZip(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	zipPath := filepath.Join(t.TempDir(), "gsd-assets.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("templates/skills/harness-architect/SKILL.md.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(homeTemplate))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", zipPath)
	assertInstalledResolved(t, ws)
}

func TestResolveShipmentGSDHomeDirPrefersTemplatesOverStaleZip(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	home := t.TempDir()
	p := filepath.Join(home, "templates", "skills", "harness-architect", "SKILL.md.tmpl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(homeTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(home, "gsd-assets.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("templates/skills/harness-architect/SKILL.md.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("# STALE {{PROJECT_NAME}}\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", home)
	assertInstalledResolved(t, ws)
}

func TestResolveShipmentInstalledWorkspaceTemplateMissingEverywhere(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	t.Setenv("GSD_HOME", t.TempDir())
	res, err := ResolveShipment(ws, "100-S", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.ReasonCode != "TEMPLATE_NOT_FOUND" {
		t.Fatalf("expected TEMPLATE_NOT_FOUND, got %+v", res)
	}
}

func TestResolveShipmentGSDHomeZipOversizedEntryFailsClosed(t *testing.T) {
	padded := homeTemplate + strings.Repeat("x", 900) + "\n"
	for _, tc := range []struct {
		name     string
		limits   harnessread.ReadLimits
		wantCode string
	}{
		{
			name:     "per-file limit",
			limits:   harnessread.ReadLimits{MaxFiles: 256, MaxFileBytes: 512, MaxTotalBytes: 1 << 20},
			wantCode: "FILE_SIZE_LIMIT",
		},
		{
			name:     "remaining total limit",
			limits:   harnessread.ReadLimits{MaxFiles: 256, MaxFileBytes: 1 << 20, MaxTotalBytes: 1024},
			wantCode: "TOTAL_SIZE_LIMIT",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := setupInstalledOnlyWorkspace(t)
			zipPath := filepath.Join(t.TempDir(), "gsd-assets.zip")
			f, err := os.Create(zipPath)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(f)
			w, err := zw.Create("templates/skills/harness-architect/SKILL.md.tmpl")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(padded)); err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GSD_HOME", zipPath)
			limits := tc.limits
			res, err := ResolveShipment(ws, "100-S", &limits)
			if err != nil {
				t.Fatalf("ResolveShipment failed: %v", err)
			}
			if res.State != StateUnresolved || res.ReasonCode != tc.wantCode {
				t.Fatalf("expected UNRESOLVED / %s, got %+v", tc.wantCode, res)
			}
			wantDiag := "read_error_code=" + tc.wantCode
			found := false
			for _, d := range res.Diagnostics {
				if d == wantDiag {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected diagnostic %q, got %v", wantDiag, res.Diagnostics)
			}
		})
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

func TestReadSurfaceTemplateLedgersMissingWorkspaceCandidateForRecheck(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	home := t.TempDir()
	t.Setenv("GSD_HOME", home)
	reader, err := harnessread.OpenReader(ws, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ledger []ledgerEntry
	sid := "harness-architect"
	readSurfaceTemplate(reader, &ledger, "skills/harness-architect/SKILL.md.tmpl", &sid)
	if len(ledger) != 2 || ledger[0].Root != harnessread.TrustRootWorkspace || ledger[0].Error != harnessread.ErrPathNotFound || ledger[1].Root != harnessread.TrustRootGSDHome {
		t.Fatalf("missing workspace candidate must precede the home entry: %+v", ledger)
	}
	p := filepath.Join(ws, "templates", "skills", "harness-architect", "SKILL.md.tmpl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(homeTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc := runRecheck(reader, ledger); rc.ChangedStage == nil {
		t.Fatal("a workspace template appearing before recheck must be detected as a change")
	}
}

func TestRecheckDetectsHomeArchiveToDirectoryPrecedenceSwitch(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	home := t.TempDir()
	zf, err := os.Create(filepath.Join(home, "gsd-assets.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("templates/skills/harness-architect/SKILL.md.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(homeTemplate)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", home)
	reader, err := harnessread.OpenReader(ws, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ledger []ledgerEntry
	sid := "harness-architect"
	readSurfaceTemplate(reader, &ledger, "skills/harness-architect/SKILL.md.tmpl", &sid)
	if len(ledger) != 2 || ledger[1].Root != harnessread.TrustRootGSDHome || ledger[1].Error != "" {
		t.Fatalf("expected a successful archive-backed home read: %+v", ledger)
	}
	// templates/ and schemas/ appear in the formerly archive-only home: precedence
	// switches to the directory, whose template content is identical.
	for _, rel := range []string{
		filepath.Join("templates", "skills", "harness-architect", "SKILL.md.tmpl"),
		filepath.Join("schemas", "x.json"),
	} {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(homeTemplate), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if rc := runRecheck(reader, ledger); rc.ChangedStage == nil {
		t.Fatal("a directory-vs-archive home precedence switch must be detected as a change")
	}
}

func TestResolveShipmentRelativeGSDHomeDotIsBound(t *testing.T) {
	ws := setupInstalledOnlyWorkspace(t)
	home := t.TempDir()
	p := filepath.Join(home, "templates", "skills", "harness-architect", "SKILL.md.tmpl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(homeTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	t.Setenv("GSD_HOME", ".")
	assertInstalledResolved(t, ws)
}
