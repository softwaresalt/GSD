package verifyworkspace

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
)

func selfFixture(t *testing.T, template string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		".gsd/harness-manifest.yaml": `# keep this comment
profile_hash: stale
config_hash: stale
variables_used:
  PROJECT_NAME: fixture
artifacts:
  - path: .github/instructions/generated.md
    template: instructions/example.tmpl
    checksum: stale
  - path: .github/instructions/owned.md
    template: deliberately-missing.tmpl
    mode: custom
    checksum: stale
`,
		".gsd/config.yaml":                    "schema_version: '1.7.0'\r\n",
		".gsd/workspace-profile.yaml":         "{}\r\n",
		"templates/instructions/example.tmpl": template,
		"schemas/example.json":                "{}\n",
		".github/instructions/owned.md":       "dogfood {{EXAMPLE}}\r\n",
	} {
		writeSelfFixture(t, root, name, content)
	}
	return root
}

func writeSelfFixture(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readSelfFixture(t *testing.T, root, name string) []byte {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRenderSelfUpdatesGeneratedFilesAndChecksums(t *testing.T) {
	root := selfFixture(t, "Hello {{PROJECT_NAME}}\r\n")
	const generated = ".github/instructions/generated.md"
	const owned = ".github/instructions/owned.md"
	const manifest = ".gsd/harness-manifest.yaml"
	ctx := context.Background()

	if _, err := RenderSelf(ctx, root, RenderSelfOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readSelfFixture(t, root, generated); string(got) != "Hello fixture\n" {
		t.Errorf("generated output = %q", got)
	}
	if got := readSelfFixture(t, root, owned); string(got) != "dogfood {{EXAMPLE}}\r\n" {
		t.Errorf("custom output changed: %q", got)
	}
	raw := readSelfFixture(t, root, manifest)
	if !bytes.HasPrefix(raw, []byte("# keep this comment\n")) {
		t.Errorf("manifest comment lost: %s", raw)
	}
	for _, canonical := range []string{"Hello fixture\n", "dogfood {{EXAMPLE}}\n", "schema_version: '1.7.0'\n", "{}\n"} {
		if !bytes.Contains(raw, []byte(sha256Bytes([]byte(canonical)))) {
			t.Errorf("missing canonical checksum for %q", canonical)
		}
	}
	zipPath := filepath.Join(root, ".bin", bundle.DefaultBundleFilename)
	archive, err := bundle.Open(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zipped, readErr := archive.ReadFile(generated)
	closeErr := archive.Close()
	if readErr != nil || closeErr != nil || string(zipped) != "Hello fixture\n" {
		t.Fatalf("bundled generated output = %q, read: %v, close: %v", zipped, readErr, closeErr)
	}
	if report, err := RenderSelf(ctx, root, RenderSelfOptions{Check: true}); err != nil || len(report.Changes) != 0 {
		t.Fatalf("clean check report: %+v, %v", report, err)
	}
	writeSelfFixture(t, root, generated, "local edit\n")
	writeSelfFixture(t, root, owned, "local custom edit\n")
	if report, err := RenderSelf(ctx, root, RenderSelfOptions{Check: true}); err != nil ||
		!slices.Contains(report.Changes, generated) || !slices.Contains(report.Changes, manifest) {
		t.Fatalf("drift check report: %+v, %v", report, err)
	}
	if got := readSelfFixture(t, root, generated); string(got) != "local edit\n" {
		t.Errorf("check rewrote generated file: %q", got)
	}
	if got := readSelfFixture(t, root, manifest); !bytes.Equal(raw, got) {
		t.Error("check rewrote the manifest")
	}
	writeSelfFixture(t, root, "schemas/example.json", `{"changed":true}`)
	if report, err := RenderSelf(ctx, root, RenderSelfOptions{Check: true}); err != nil ||
		!slices.Contains(report.Changes, ".bin/"+bundle.DefaultBundleFilename) {
		t.Fatalf("bundle drift check report: %+v, %v", report, err)
	}
}

func TestRenderSelfRejectsUnresolvedPlaceholderBeforeWriting(t *testing.T) {
	root := selfFixture(t, "```\n{{UNBOUND}}\n```\n")
	const manifest = ".gsd/harness-manifest.yaml"
	raw := readSelfFixture(t, root, manifest)
	_, err := RenderSelf(context.Background(), root, RenderSelfOptions{})
	if err == nil || !strings.Contains(err.Error(), "{{UNBOUND}}") {
		t.Fatalf("expected unresolved-placeholder error, got %v", err)
	}

	if got := readSelfFixture(t, root, manifest); !bytes.Equal(raw, got) {
		t.Fatal("invalid render changed the manifest")
	}
	if _, err := os.Stat(filepath.Join(root, ".github", "instructions", "generated.md")); !os.IsNotExist(err) {
		t.Fatalf("invalid render created output: %v", err)
	}
}

func TestRenderSelfBundleIgnoresReadmeCheckoutLineEndings(t *testing.T) {
	root := selfFixture(t, "Hello {{PROJECT_NAME}}\n")
	ctx := context.Background()
	const readme = "README.md"
	writeSelfFixture(t, root, readme, "# Fixture\n\nBundle content.\n")
	if _, err := RenderSelf(ctx, root, RenderSelfOptions{}); err != nil {
		t.Fatal(err)
	}

	const crlf = "# Fixture\r\n\r\nBundle content.\r\n"
	writeSelfFixture(t, root, readme, crlf)
	if report, err := RenderSelf(ctx, root, RenderSelfOptions{Check: true}); err != nil || len(report.Changes) != 0 {
		t.Fatalf("checkout line endings caused bundle drift: %+v, %v", report, err)
	}
	if got := readSelfFixture(t, root, readme); string(got) != crlf {
		t.Errorf("check rewrote %s: %q", readme, got)
	}
}
