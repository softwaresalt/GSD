package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewCLIValidation(t *testing.T) {
	for _, argv := range [][]string{
		{"harvest-pr", "0", "--repo", "owner/repo"},
		{"harvest-pr", "1", "--repo", "-bad/repo"},
		{"escape-prompt", "--max-tokens", "151"},
	} {
		var stdout, stderr strings.Builder
		if rc := runReview(argv, &stdout, &stderr); rc == 0 {
			t.Fatalf("argv accepted: %v", argv)
		}
	}
}

func TestReviewEscapePromptAcceptsFilesAndSinceSelection(t *testing.T) {
	workspace := t.TempDir()
	indexPath := filepath.Join(workspace, ".gsd", "continuous-learning", "pr-escapes.json")
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	index := `{"schema_version":"1.0.0","observations":[{"id":"one","pr_number":1,"source_kind":"inline","source_id":"c1","rc_class":"RC-01","rule_slug":"role-boundary-drift","occurrences":1,"path_globs":["internal/cli/**"]}]}`
	if err := os.WriteFile(indexPath, []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"escape-prompt", "--workspace", workspace, "--files", "internal/cli/review_cmd.go", "--format", "json"},
	} {
		var stdout, stderr strings.Builder
		if rc := runReview(args, &stdout, &stderr); rc != 0 {
			t.Fatalf("rc=%d stderr=%q", rc, stderr.String())
		}
		var payload struct {
			Checks []string `json:"checks"`
		}
		if err := json.Unmarshal([]byte(stdout.String()), &payload); err != nil || len(payload.Checks) != 1 {
			t.Fatalf("payload=%q err=%v", stdout.String(), err)
		}
	}

	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "review_cmd.go"), []byte("package cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "review_cmd.go"), []byte("package cli\n\nconst changed = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "change")
	// Recreate the ignored learning index after the fixture's second commit.
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if rc := runReview([]string{"escape-prompt", "--workspace", workspace, "--since", base, "--format", "json"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("since rc=%d stderr=%q", rc, stderr.String())
	}
}

func TestGateSkillCEvidenceFiltersManifestTasksAndFailsWithJSON(t *testing.T) {
	workspace := t.TempDir()
	shipmentPath := filepath.Join(workspace, ".backlogit", "queue", "250-S.md")
	if err := os.MkdirAll(filepath.Dir(shipmentPath), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := "---\nid: 250-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 243-F\n    - 243.001-T\n---\n"
	if err := os.WriteFile(shipmentPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	rc := runGateSkillCEvidence([]string{"--shipment", "250-S", "--workspace", workspace, "--format", "json"}, &stdout, &stderr)
	if rc == 0 {
		t.Fatalf("SkillC failure returned success: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	var payload struct {
		Passed bool   `json:"passed"`
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &payload); err != nil {
		t.Fatalf("failure body is not JSON: %v %q", err, stdout.String())
	}
	if payload.Passed || payload.TaskID != "243.001-T" {
		t.Fatalf("unexpected filtered failure payload: %#v", payload)
	}
}
