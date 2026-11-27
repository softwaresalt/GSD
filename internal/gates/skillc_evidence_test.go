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
			name:     "docs-only receipt may skip test execution",
			receipt:  `{"schema_version":"1.0.0","task_id":"docs-only-T","docs_only":true,"passed":true,"executed":false}`,
			wantPass: true,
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

func TestWorkflowPRMode(t *testing.T) {
	if !schemacontractsWave4("1.6.0") {
		t.Fatal("1.6.0 not supported")
	}
}
