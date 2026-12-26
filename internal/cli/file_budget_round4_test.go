package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShipHelpIsNotAFlagValue(t *testing.T) {
	root := budgetShipFixture(t)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"start session", []string{"start", "9-S", "--session-id", "help"}},
		{"verify task", []string{"verify", "--shipment", "9-S", "--task", "help"}},
		{"verify session", []string{"verify", "--shipment", "9-S", "--session-id", "help"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			args := append([]string{"ship"}, tc.args...)
			args = append(args, "--workspace", root, "--format=json")
			rc := Run(args, &out, &diagnostics)
			if rc == 0 || strings.Contains(out.String()+diagnostics.String(), "Usage:") {
				t.Fatalf("flag value was treated as help: %d: %s %s", rc, &out, &diagnostics)
			}
		})
	}
	var out, diagnostics bytes.Buffer
	if rc := Run([]string{"ship", "start", "9-S", "--help"}, &out, &diagnostics); rc != 0 || !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("explicit help: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartRefusesUnpublishedCarryForwardBeforeLease(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "carry-forward") || strings.Contains(out.String(), `"name": "session_lease"`) {
		t.Fatalf("unpublished carry-forward reached intake: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCurrentCompletedTaskRequiresStrictBudget(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("completed current task used legacy admission: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCommittedTaskRequiresIdentityAndDirectoryParents(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{"missing frontmatter", "## File Budget\n- `value.go`\n"},
		{"wrong ID", "---\nid: 9.002-T\nartifact_type: task\nstatus: queued\n---\n\n## File Budget\n- `value.go`\n"},
		{"wrong kind", "---\nid: 9.001-T\nartifact_type: feature\nstatus: queued\n---\n\n## File Budget\n- `value.go`\n"},
		{"queue parent file", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := budgetShipFixture(t)
			if tc.name == "queue parent file" {
				holdWriteFile(t, root, ".backlogit/archive/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: queued\n---\n\n## File Budget\n- `value.go`\n")
				mustReviewWorkflowGit(t, root, "add", ".backlogit/archive/9.001-T.md")
				mustReviewWorkflowGit(t, root, "commit", "-qm", "archived task")
				if err := os.RemoveAll(filepath.Join(root, ".backlogit", "queue")); err != nil {
					t.Fatal(err)
				}
				holdWriteFile(t, root, ".backlogit/queue", "not a directory")
				mustReviewWorkflowGit(t, root, "add", "-A", ".backlogit")
				mustReviewWorkflowGit(t, root, "commit", "-qm", "invalid queue parent")
				if err := os.Remove(filepath.Join(root, ".backlogit", "queue")); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(root, ".backlogit", "archive", "9.001-T.md")); err != nil {
					t.Fatal(err)
				}
			} else {
				holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", tc.content)
				mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
				mustReviewWorkflowGit(t, root, "commit", "-qm", "invalid task identity")
			}
			budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
			holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ncustom_fields:\n  items: [9.001-T]\n---\n")
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), "HEAD") || strings.Contains(out.String(), `"name": "selective_tests"`) {
				t.Fatalf("committed task identity was not validated: %d: %s %s", rc, &out, &diagnostics)
			}
		})
	}
}

func TestPipelineTopologyPreDispatchFlagAdmitsOnlyVerifiedCreationSource(t *testing.T) {
	root := topoFixture(t, "main", "    implementation_branch: feat/queued\n    items: []\n")
	mustReviewWorkflowGit(t, root, "config", "user.name", "Budget Test")
	mustReviewWorkflowGit(t, root, "config", "user.email", "budget-test@example.invalid")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9-S.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "publish creation source")
	for _, tc := range []struct {
		name string
		flag bool
		want string
	}{{"strict", false, "blocked"}, {"dispatch", true, "pass"}} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"gate", "pipeline-topology", "--mode", "agent", "--shipment", "9-S", "--phase", "pre_claim", "--pr-mode", "combined", "--workspace", root, "--json"}
			if tc.flag {
				args = append(args, "--pre-dispatch")
			}
			var out, diagnostics bytes.Buffer
			Run(args, &out, &diagnostics)
			var report struct {
				Checks []struct {
					Name    string         `json:"name"`
					Status  string         `json:"status"`
					Details map[string]any `json:"details"`
				} `json:"checks"`
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("decode: %v: %s %s", err, &out, &diagnostics)
			}
			for _, check := range report.Checks {
				if check.Name == "pr_mode_staging_admission" {
					if check.Status != tc.want || tc.flag && check.Details["creation_source"] != "refs/heads/main" {
						t.Fatalf("staging check: %+v", check)
					}
					return
				}
			}
			t.Fatalf("missing staging check: %s %s", &out, &diagnostics)
		})
	}
}
