package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGateFileBudgetsBodyAndRecordModes(t *testing.T) {
	root := budgetShipFixture(t)
	for _, tc := range []struct {
		name, body, want string
		args             []string
		exit             int
	}{
		{"leading rule body", "---\n## File Budget\n- `value.go`\n", "value.go", []string{"--stdin"}, 0},
		{"second budget in body", "---\n## File Budget\n- `old.go`\n---\n## File Budget\n- `value.go`\n", "more than one", []string{"--stdin"}, 1},
		{"full record explicit", "---\nid: 9.001-T\nartifact_type: task\n---\n\n## File Budget\n- `value.go`\n", "value.go", []string{"--stdin", "--record"}, 0},
		{"record without stdin", "", "--record requires --stdin", []string{"--record"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			args := append([]string{"gate", "file-budgets", "--workspace", root, "--json"}, tc.args...)
			rc := RunWith(args, strings.NewReader(tc.body), &out, &diagnostics, nil)
			if rc != tc.exit || !strings.Contains(out.String()+diagnostics.String(), tc.want) {
				t.Fatalf("gate: exit %d: %s %s; want %d %q", rc, &out, &diagnostics, tc.exit, tc.want)
			}
		})
	}
}

func TestGateFileBudgetsHelpAfterNormalizedFormat(t *testing.T) {
	root := budgetShipFixture(t)
	var out, diagnostics bytes.Buffer
	rc := RunWith([]string{"gate", "file-budgets", "--workspace", root, "--task", "--format=json", "help", "--stdin", "--json"},
		strings.NewReader("## File Budget\n| File |\n| --- |\n| `value.go` |\n"), &out, &diagnostics, nil)
	if rc != 1 || !strings.Contains(out.String(), "help") || strings.Contains(out.String(), "Usage:") {
		t.Fatalf("gate: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCompletedTaskBindsLiveBudget(t *testing.T) {
	for _, location := range []string{"queue", "archive"} {
		t.Run(location, func(t *testing.T) {
			root := budgetShipFixture(t)
			budgetShipTask(t, root, "queued", "## File Budget\n- `old.go`\n")
			mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
			mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted old budget")
			budgetShipLease(t, root, "main", "9.001-T")
			if location == "archive" {
				if err := os.Remove(filepath.Join(root, ".backlogit", "queue", "9.001-T.md")); err != nil {
					t.Fatal(err)
				}
				holdWriteFile(t, root, ".backlogit/archive/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: archived\narchived_status: done\n---\n\n## File Budget\n- `new.go`\n")
			} else {
				budgetShipTask(t, root, "done", "## File Budget\n- `new.go`\n")
			}
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), "working tree") || !strings.Contains(out.String(), "HEAD") ||
				strings.Contains(out.String(), `"name": "selective_tests"`) {
				t.Fatalf("ship verify: exit %d: %s %s", rc, &out, &diagnostics)
			}
		})
	}
}

func TestShipVerifyHistoricalCompletedTaskKeepsLegacyBudget(t *testing.T) {
	root := budgetShipFixture(t)
	mustReviewWorkflowGit(t, root, "switch", "main")
	budgetShipTask(t, root, "done", "## File Budget\n- value.go\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "historical legacy budget")
	mustReviewWorkflowGit(t, root, "switch", "feat/nine")
	mustReviewWorkflowGit(t, root, "merge", "--no-edit", "main")
	budgetShipLease(t, root, "main")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 0 || !strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("ship verify: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestGateFileBudgetsReadsSelectedRevision(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n| File |\n| --- |\n| `value.go` |\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "invalid default branch budget")
	mustReviewWorkflowGit(t, root, "switch", "-c", "feat/budget-correction")
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "correct selected branch budget")
	mustReviewWorkflowGit(t, root, "switch", "feat/nine")
	mustReviewWorkflowGit(t, root, "tag", "feat/budget-correction", "feat/nine")
	for _, tc := range []struct {
		revision string
		exit     int
	}{
		{"refs/heads/feat/budget-correction", 0},
		{"refs/tags/feat/budget-correction", 1},
		{"feat/nine", 1},
	} {
		var out, diagnostics bytes.Buffer
		rc := Run([]string{"gate", "file-budgets", "--workspace", root, "--shipment", "9-S", "--revision", tc.revision, "--json"}, &out, &diagnostics)
		if rc != tc.exit || !strings.Contains(out.String(), "9.001-T") {
			t.Fatalf("revision %s: exit %d: %s %s", tc.revision, rc, &out, &diagnostics)
		}
	}
}
