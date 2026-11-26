package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

func TestWorkflowCompositeOwnedPathsDigestStableForUnchangedBlob(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "one"), 0o755); err != nil {
		t.Fatal(err)
	}
	owned := filepath.Join(workspace, "internal", "one", "owned.go")
	if err := os.WriteFile(owned, []byte("package one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture")
	blob := mustWorkflowGit(t, workspace, "rev-parse", "HEAD:internal/one/owned.go")

	got, err := computeOwnedPathsDigest(workspace, "HEAD", []string{
		"internal/one/owned.go",
		"internal/one/missing.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("internal/one/missing.go\x00MISSING\ninternal/one/owned.go\x00" + blob + "\n"))
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("digest = %q, want %q", got, want)
	}
}

func TestWorkflowCompositeRejectsMalformedTaskBeforeMutation(t *testing.T) {
	workspace := t.TempDir()
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"workflow", "task-finish",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--task", "../242.009-T",
	}, &stdout, &stderr)
	if rc != 2 {
		t.Fatalf("rc = %d, stderr = %q", rc, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, ".gsd")); !os.IsNotExist(err) {
		t.Fatalf("malformed task mutated workspace: %v", err)
	}
}

func TestCompactContextCheckFormats(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "docs", "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"text", "json", "toon"} {
		var stdout, stderr strings.Builder
		rc := Run([]string{
			"compact-context", "--check",
			"--workspace", workspace,
			"--target", "memory",
			"--format", format,
		}, &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("format %s: rc=%d stdout=%q stderr=%q", format, rc, stdout.String(), stderr.String())
		}
		if strings.TrimSpace(stdout.String()) == "" {
			t.Fatalf("format %s emitted no output", format)
		}
	}
}

func TestCloseBundleWiresApprovalFlags(t *testing.T) {
	workspace := t.TempDir()
	originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
	originalRun := runCloseBundleFunc
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)}, nil
	}
	t.Cleanup(func() {
		shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
		runCloseBundleFunc = originalRun
	})
	var captured shipmentclose.CloseBundleOptions
	runCloseBundleFunc = func(_ context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		captured = opts
		return shipmentclose.CloseBundleResult{ExitCode: 2, Message: "approval required"}
	}
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"shipment", "close-bundle",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--feature", "242-F",
		"--require-cascade-approval",
		"--operator-reason", "operator approved",
		"--allow-cascade",
		"--reanchor-in-branch",
		"--allow-reanchor",
		"--json",
	}, &stdout, &stderr)
	if rc != 2 {
		t.Fatalf("rc = %d, stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if !captured.AllowCascade || !captured.RequireCascadeApproval ||
		!captured.ReanchorInBranch || !captured.AllowReanchor ||
		captured.OperatorReason != "operator approved" {
		t.Fatalf("approval flags not wired: %+v", captured)
	}
}

func TestWorkflowCompositeRejectsShellRunner(t *testing.T) {
	_, err := parseWorkflowRunner(`sh -c "go test ./..."`)
	if err == nil {
		t.Fatal("shell runner unexpectedly accepted")
	}
}

func mustWorkflowGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
