package gates

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initSkillCGit(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	gitSkillC(t, ws, "init")
	gitSkillC(t, ws, "config", "user.email", "test@example.invalid")
	gitSkillC(t, ws, "config", "user.name", "Test")
	return ws
}

func writeSkillCFile(t *testing.T, ws, rel, content string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gitSkillC(t *testing.T, ws string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = ws
	cmd.Env = SanitizeSkillCGitEnv()
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

var _ io.Reader

func TestComputeOwnedPathsDigestEntryScopedManifest(t *testing.T) {
	ws := initSkillCGit(t)
	manifest := "schema_version: \"1.1.0\"\nvariables_used:\n  KEEP: value\n  OTHER: value\nartifacts:\n  - path: one.tmpl\n    sha256: aaa\n  - path: two.tmpl\n    sha256: bbb\n"
	writeSkillCFile(t, ws, ".gsd/harness-manifest.yaml", manifest)
	writeSkillCFile(t, ws, "one.tmpl", "{{KEEP}}\n")
	writeSkillCFile(t, ws, "two.tmpl", "{{OTHER}}\n")
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "fixture")
	head := gitSkillC(t, ws, "rev-parse", "HEAD")
	a, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil || a != b {
		t.Fatalf("digest unstable: %s %s %v", a, b, err)
	}
	other := []byte(strings.Replace(manifest, "OTHER: value", "OTHER: changed", 1))
	if err := os.WriteFile(filepath.Join(ws, ".gsd/harness-manifest.yaml"), other, 0o600); err != nil {
		t.Fatal(err)
	}
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "foreign manifest")
	head2 := gitSkillC(t, ws, "rev-parse", "HEAD")
	c, err := ComputeOwnedPathsDigest(context.Background(), ws, head2, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil || c != a {
		t.Fatalf("foreign manifest entry changed digest: %s %s %v", a, c, err)
	}
}

func TestComputeOwnedPathsDigestHandlesOwnedBlobAboveExecOutputCap(t *testing.T) {
	ws := initSkillCGit(t)
	writeSkillCFile(t, ws, "large.bin", strings.Repeat("x", 17<<20))
	gitSkillC(t, ws, "add", "large.bin")
	gitSkillC(t, ws, "commit", "-m", "large owned blob")

	head := gitSkillC(t, ws, "rev-parse", "HEAD")
	digest, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{"large.bin"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{"large.bin"})
	if err != nil || again != digest {
		t.Fatalf("large owned blob digest unstable: %q %q %v", digest, again, err)
	}
}

func TestComputeOwnedPathsDigestUsesCandidateTemplateVariables(t *testing.T) {
	ws := initSkillCGit(t)
	manifest := "schema_version: \"1.1.0\"\nvariables_used:\n  KEEP: stable\n  OTHER: candidate\nartifacts:\n  - path: one.tmpl\n    sha256: aaa\n"
	writeSkillCFile(t, ws, ".gsd/harness-manifest.yaml", manifest)
	writeSkillCFile(t, ws, "one.tmpl", "{{KEEP}}\n")
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "old template")
	oldHead := gitSkillC(t, ws, "rev-parse", "HEAD")
	oldDigest, err := ComputeOwnedPathsDigest(context.Background(), ws, oldHead, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil {
		t.Fatal(err)
	}

	manifest2 := strings.Replace(manifest, "candidate", "candidate-changed", 1)
	writeSkillCFile(t, ws, ".gsd/harness-manifest.yaml", manifest2)
	writeSkillCFile(t, ws, "one.tmpl", "{{OTHER}}\n")
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "candidate template")
	newHead := gitSkillC(t, ws, "rev-parse", "HEAD")
	writeSkillCFile(t, ws, "one.tmpl", "{{KEEP}}\n")

	manifestBlob, err := gitBlob(context.Background(), ws, newHead, ".gsd/harness-manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	projected, err := scopedManifest(context.Background(), ws, newHead, manifestBlob, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil {
		t.Fatal(err)
	}
	variables, ok := projected["variables_used"].(map[string]any)
	if !ok || variables["OTHER"] != "candidate-changed" {
		t.Fatalf("candidate variables not read from git tree: %#v", projected)
	}
	if _, stale := variables["KEEP"]; stale {
		t.Fatalf("dirty worktree template polluted candidate projection: %#v", variables)
	}

	newDigest, err := ComputeOwnedPathsDigest(context.Background(), ws, newHead, []string{".gsd/harness-manifest.yaml", "one.tmpl"})
	if err != nil {
		t.Fatal(err)
	}
	if newDigest == oldDigest {
		t.Fatal("candidate variable change was missed because the digest read the dirty worktree template")
	}
}

func TestComputeOwnedPathsDigestCanonicalizesDeletedOwnedPath(t *testing.T) {
	ws := initSkillCGit(t)
	manifest := "schema_version: \"1.1.0\"\nvariables_used: {}\nartifacts:\n  - path: deleted.md\n    sha256: aaa\n"
	writeSkillCFile(t, ws, ".gsd/harness-manifest.yaml", manifest)
	writeSkillCFile(t, ws, "deleted.md", "deleted\n")
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "before deletion")

	gitSkillC(t, ws, "rm", "deleted.md")
	gitSkillC(t, ws, "commit", "-m", "delete owned path")
	head := gitSkillC(t, ws, "rev-parse", "HEAD")

	got, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "deleted.md"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "deleted.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got != again {
		t.Fatalf("deleted-path digest unstable: %s != %s", got, again)
	}

	writeSkillCFile(t, ws, "deleted.md", "dirty recreation\n")
	dirty, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "deleted.md"})
	if err != nil {
		t.Fatal(err)
	}
	if dirty != got {
		t.Fatalf("dirty worktree changed deleted-path digest: %s != %s", dirty, got)
	}
}

func TestComputeOwnedPathsDigestRejectsInvalidCommitAndPathBeforeTombstone(t *testing.T) {
	ws := initSkillCGit(t)
	writeSkillCFile(t, ws, ".gsd/harness-manifest.yaml", "schema_version: \"1.1.0\"\nartifacts: []\nvariables_used: {}\n")
	gitSkillC(t, ws, "add", ".")
	gitSkillC(t, ws, "commit", "-m", "fixture")
	head := gitSkillC(t, ws, "rev-parse", "HEAD")

	if _, err := ComputeOwnedPathsDigest(context.Background(), ws, "not-a-commit", []string{".gsd/harness-manifest.yaml", "missing.md"}); err == nil {
		t.Fatal("invalid commit accepted as a tombstone")
	}
	if _, err := ComputeOwnedPathsDigest(context.Background(), ws, head, []string{".gsd/harness-manifest.yaml", "../missing.md"}); err == nil {
		t.Fatal("invalid owned path accepted as a tombstone")
	}
}

func TestSkillCEvidenceRejectsDirtyOwnedPath(t *testing.T) {
	res := EvaluateSkillCEvidence(context.Background(), SkillCEvidenceOptions{
		Workspace: ".", Mode: ModeTaskFinishCandidate,
		OwnedPaths: []string{"missing"},
		Candidate:  &CandidateTaskReceipt{TaskID: "x-T"},
	})
	if res.Passed {
		t.Fatal("invalid candidate passed")
	}
}

func TestSkillCEvidenceDocsOnlyReceiptExecutionException(t *testing.T) {
	ws := t.TempDir()
	path := ".gsd/runtime/receipts/tasks/docs-only-T.json"
	for _, tc := range []struct {
		name     string
		receipt  string
		wantPass bool
	}{
		{
			name:     "docs-only receipt still requires complete execution evidence",
			receipt:  `{"schema_version":"1.0.0","task_id":"docs-only-T","docs_only":true,"passed":true,"executed":false}`,
			wantPass: false,
		},
		{
			name:     "code receipt requires test execution",
			receipt:  `{"schema_version":"1.0.0","task_id":"docs-only-T","docs_only":false,"passed":true,"executed":false}`,
			wantPass: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeSkillCFile(t, ws, path, tc.receipt)
			res := EvaluateSkillCEvidence(context.Background(), SkillCEvidenceOptions{
				Workspace: ws,
				Mode:      ModeTaskPersisted,
				TaskID:    "docs-only-T",
			})
			if res.Passed != tc.wantPass {
				t.Fatalf("Passed=%v want %v; errors=%v", res.Passed, tc.wantPass, res.Errors)
			}
		})
	}
}

func TestSkillCEvidenceBindsPersistedReceiptIdentity(t *testing.T) {
	ws := t.TempDir()
	path := ".gsd/runtime/receipts/tasks/242.001-T.json"
	receipt := `{"schema_version":"1.0.0","shipment_id":"242-S","task_id":"242.001-T","head_sha":"` +
		strings.Repeat("a", 40) + `","owned_paths_digest":"` + strings.Repeat("b", 64) +
		`","passed":true,"executed":true}`
	writeSkillCFile(t, ws, path, receipt)
	base := SkillCEvidenceOptions{
		Workspace: ws, Mode: ModeTaskPersisted, ShipmentID: "242-S", TaskID: "242.001-T",
		HeadSHA: strings.Repeat("a", 40), OwnedPathsDigest: strings.Repeat("b", 64),
	}
	if result := EvaluateSkillCEvidence(context.Background(), base); !result.Passed {
		t.Fatalf("matching receipt failed: %v", result.Errors)
	}
	for _, mutate := range []func(*SkillCEvidenceOptions){
		func(o *SkillCEvidenceOptions) { o.ShipmentID = "243-S" },
		func(o *SkillCEvidenceOptions) { o.HeadSHA = strings.Repeat("c", 40) },
		func(o *SkillCEvidenceOptions) { o.OwnedPathsDigest = strings.Repeat("d", 64) },
		func(o *SkillCEvidenceOptions) { o.TaskID = "242.002-T" },
	} {
		opts := base
		mutate(&opts)
		if result := EvaluateSkillCEvidence(context.Background(), opts); result.Passed {
			t.Fatalf("mismatched receipt identity passed: %+v", opts)
		}
	}
}

func TestSkillCEvidenceBindsCandidateReceiptIdentity(t *testing.T) {
	receipt := CandidateTaskReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "242-S", TaskID: "242.001-T",
		HeadSHA: strings.Repeat("a", 40), OwnedPathsDigest: strings.Repeat("b", 64),
		Passed: true, Executed: true,
	}
	result := EvaluateSkillCEvidence(context.Background(), SkillCEvidenceOptions{
		Workspace: t.TempDir(), Mode: ModeTaskFinishCandidate, ShipmentID: "wrong-S",
		TaskID: receipt.TaskID, HeadSHA: receipt.HeadSHA, OwnedPathsDigest: receipt.OwnedPathsDigest,
		OwnedPaths: []string{"."}, Candidate: &receipt,
	})
	if result.Passed {
		t.Fatal("candidate shipment mismatch passed")
	}
}

func TestWorkflowPRMode(t *testing.T) {
	if !schemacontractsWave4("1.6.0") {
		t.Fatal("1.6.0 not supported")
	}
}
