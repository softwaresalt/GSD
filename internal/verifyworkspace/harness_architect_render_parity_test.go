package verifyworkspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	harnessArchitectTemplatePath  = "templates/skills/harness-architect/SKILL.md.tmpl"
	harnessArchitectInstalledPath = ".github/skills/harness-architect/SKILL.md"
)

var harnessArchitectPlaceholderRE = regexp.MustCompile(`\{\{[^{}]*\}\}`)

func harnessArchitectRepoRoot(t *testing.T) string {
	t.Helper()
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return repo
}

// TestInstalledEqualsTemplateRenderByteExact asserts that the installed
// harness-architect mirror is the byte-exact render of its template, resolved
// only from the manifest's top-level variables_used map, and that the manifest
// checksum equals the SHA-256 of the installed bytes (IM-10). It deliberately
// shares renderTemplate and loadYAMLFile with verify-workspace and renders from
// variables_used only (no derived defaults). On failure after a legitimate
// template edit, re-render the mirror from the template with the manifest
// variables_used and refresh the manifest checksum (SHA-256 of the LF bytes).
func TestInstalledEqualsTemplateRenderByteExact(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)

	tmplRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(harnessArchitectTemplatePath)))
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	installed, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(harnessArchitectInstalledPath)))
	if err != nil {
		t.Fatalf("read installed mirror: %v", err)
	}

	manifest, err := loadYAMLFile(filepath.Join(repo, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	vars := map[string]string{}
	vu, ok := manifest["variables_used"].(map[string]any)
	if !ok {
		t.Fatalf("manifest has no top-level variables_used map")
	}
	for k, v := range vu {
		if v != nil {
			vars[k] = fmt.Sprintf("%v", v)
		}
	}

	rendered := []byte(renderTemplate(string(tmplRaw), vars))
	if left := harnessArchitectPlaceholderRE.FindAllString(string(rendered), -1); len(left) != 0 {
		t.Errorf("rendered template has %d unresolved placeholders: %v", len(left), left)
	}

	if !bytes.Equal(rendered, installed) {
		off := 0
		for off < len(rendered) && off < len(installed) && rendered[off] == installed[off] {
			off++
		}
		t.Errorf("installed mirror differs from template render: first difference at byte offset %d (rendered %d bytes, installed %d bytes)",
			off, len(rendered), len(installed))
	}

	var checksum string
	found := false
	artifacts, _ := manifest["artifacts"].([]any)
	for _, a := range artifacts {
		m, _ := a.(map[string]any)
		if m != nil && fmt.Sprintf("%v", m["path"]) == harnessArchitectInstalledPath {
			checksum = fmt.Sprintf("%v", m["checksum"])
			found = true
		}
	}
	if !found {
		t.Fatalf("manifest has no artifact entry for %s", harnessArchitectInstalledPath)
	}
	sum := sha256.Sum256(installed)
	if want := hex.EncodeToString(sum[:]); checksum != want {
		t.Errorf("manifest checksum %q != SHA-256 of installed bytes %q", checksum, want)
	}
}

// TestHarnessArchitectTemplatePinnedLF characterizes the explicit per-path LF
// pin for the harness-architect template (IM-10). The broader templates/** glob
// currently also satisfies it; the explicit pin is kept intentionally so the
// byte-exact render-parity surface does not depend on that glob. Do not delete
// it as redundant.
func TestHarnessArchitectTemplatePinnedLF(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}
	repo := harnessArchitectRepoRoot(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "check-attr", "text", "eol", "--", harnessArchitectTemplatePath)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git check-attr failed: %v", err)
	}

	got := string(out)
	for _, want := range []string{
		harnessArchitectTemplatePath + ": text: set",
		harnessArchitectTemplatePath + ": eol: lf",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("check-attr output missing %q; got:\n%s", want, got)
		}
	}
}
