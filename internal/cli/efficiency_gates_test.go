package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func TestEfficiencyGatesCLI(t *testing.T) {
	const marker = "240.010-T:TestEfficiencyGatesCLI"
	for _, subcommand := range []string{
		"cadence-check", "suite-governance", "provenance-check",
		"capability-reuse", "progress-report", "review-governance",
	} {
		t.Run(subcommand, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gate", subcommand, "--help"}, &stdout, &stderr)
			if code != 0 {
				t.Errorf("%s:%s: exit=%d stderr=%q", marker, subcommand, code, stderr.String())
			}
		})
	}

	writeInput := func(t *testing.T, root, name string, value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	runJSON := func(args []string) (int, map[string]any, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(append(args, "--json"), &stdout, &stderr)
		payload := map[string]any{}
		_ = json.Unmarshal(stdout.Bytes(), &payload)
		return code, payload, stderr.String()
	}
	t.Run("cadence pre-approval", func(t *testing.T) {
		root := t.TempDir()
		plan := `---
plan_id: cli-cadence
plan_revision: 1
review_manifest: docs/reviews/cli-cadence-review.md
---
### U1 (240.001-T): first
* **Wave**: A
* **Cadence**: per_task_full
* **Depends On**: none
`
		if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(plan), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr := runJSON([]string{"gate", "cadence-check", "--workspace", root, "--mode", "plan-simulation", "--phase", "pre_approval", "--plan", "plan.md"})
		if code != 0 || payload["status"] != "pass" || payload["plan_graph_digest_sha256"] == "" {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		digest, _ := payload["plan_graph_digest_sha256"].(string)
		manifest := "---\nplan_id: cli-cadence\nplan_revision: 1\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: review.md\nattempts:\n  - attempt: 1\n    verdict: PASS\n    plan_revision: 1\n    artifact: review.md\n---\n\n## Latest Review Summary\n\n* `plan_graph_digest_sha256: " + digest + "`\n"
		artifacts := map[string]string{
			"docs/reviews/cli-cadence-review.md": manifest,
			".backlogit/queue/247-S.md":          "---\nid: 247-S\nartifact_type: shipment\ncustom_fields:\n  items: [240.001-T]\n---\n",
			".backlogit/queue/240.001-T.md":      "---\nid: 240.001-T\nartifact_type: task\n---\n# U1\n",
		}
		for name, content := range artifacts {
			abs := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		code, payload, stderr = runJSON([]string{"gate", "cadence-check", "--workspace", root, "--mode", "plan-simulation", "--phase", "pre_claim", "--plan", "plan.md", "--shipment", "247-S"})
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("pre-claim code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("suite governance ordinary", func(t *testing.T) {
		root := t.TempDir()
		input := writeInput(t, root, "suite.json", map[string]any{"request": map[string]any{
			"scope": "all", "timeout_seconds": 600, "mandatory_full_suite_ci_enabled": true,
		}})
		code, payload, stderr := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", input})
		if code != 0 || payload["passed"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("capability reuse and trace", func(t *testing.T) {
		root := t.TempDir()
		args := []string{"gate", "capability-reuse", "--workspace", root, "--mode", "probe-or-reuse",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v1", "--surface", "engram"}
		code, first, stderr := runJSON(args)
		if code != 0 || first["reused"] == true {
			t.Fatalf("first code=%d payload=%v stderr=%q", code, first, stderr)
		}
		code, second, stderr := runJSON(args)
		if code != 0 || second["reused"] != true {
			t.Fatalf("second code=%d payload=%v stderr=%q", code, second, stderr)
		}
		verify := []string{"gate", "capability-reuse", "--workspace", root, "--mode", "verify-trace",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v1", "--surface", "engram"}
		code, payload, stderr := runJSON(verify)
		if code != 0 || payload["valid"] != true {
			t.Fatalf("trace code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("progress report and unknown JSON field", func(t *testing.T) {
		root := t.TempDir()
		input := writeInput(t, root, "progress.json", map[string]any{
			"items": []any{
				map[string]any{"id": "a", "origin": "original_deliverable", "done": true},
				map[string]any{"id": "b", "origin": "support_or_repair", "done": true},
			},
		})
		code, payload, stderr := runJSON([]string{"gate", "progress-report", "--workspace", root, "--input", input})
		if code != 0 || payload["feature_complete"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		if err := os.WriteFile(filepath.Join(root, "bad.json"), []byte("{\"unknown\":true}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderrBuf bytes.Buffer
		code = Run([]string{"gate", "progress-report", "--workspace", root, "--input", "bad.json", "--json"}, &stdout, &stderrBuf)
		if code != 2 {
			t.Fatalf("unknown-field exit=%d stderr=%q", code, stderrBuf.String())
		}
	})
	t.Run("review governance caller authority", func(t *testing.T) {
		root := t.TempDir()
		contextPath := writeInput(t, root, "context.json", ReviewAuthorityContext{
			SubjectID: "subject", CandidateHeadOrTreeOID: "tree", Cycle: 1, ExpectedReviewID: "review",
		})
		input := writeInput(t, root, "coverage.json", map[string]any{
			"adversarial": true, "cycle": 99, "model_routes": []string{"a", "b", "c"},
			"changed_files": []string{"internal/a.go"},
		})
		code, payload, stderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "coverage-matrix", "--context-file", contextPath, "--input", input})
		if code != 0 || payload["complete"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		tier := writeInput(t, root, "tier.json", map[string]any{
			"subject_id": "wrong-subject", "cycle": 1, "tier_a_behavioral_gates_verified": true,
		})
		code, _, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", contextPath, "--input", tier})
		if code != 1 {
			t.Fatalf("mismatched subject exit=%d stderr=%q", code, stderr)
		}
	})
}

func TestEfficiencyGatesProjectionAllowlistCharacterization(t *testing.T) {
	before := append([]string(nil), ops.DefaultRegistry().ProjectionAllowlist()...)
	var stdout, stderr bytes.Buffer
	_ = Run([]string{"gate", "unknown-efficiency-gate"}, &stdout, &stderr)
	after := ops.DefaultRegistry().ProjectionAllowlist()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("CLI dispatch changed MCP projection allowlist: before=%v after=%v", before, after)
	}
	if strings.Contains(stderr.String(), "review-governance") == false {
		t.Fatal("gate usage must list review-governance")
	}
}
