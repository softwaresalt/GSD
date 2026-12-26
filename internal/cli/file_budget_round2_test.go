package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGateFileBudgetsRevisionHelpValuesAreNotHelp(t *testing.T) {
	root := budgetShipFixture(t)
	for _, value := range []string{"help", "-h"} {
		t.Run(value, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"gate", "file-budgets", "--workspace", root, "--shipment", "9-S", "--revision", value, "--json"}, &out, &diagnostics)
			if rc != 1 || strings.Contains(out.String()+diagnostics.String(), "Usage:") ||
				!strings.Contains(out.String()+diagnostics.String(), "revision") {
				t.Fatalf("gate: exit %d: %s %s", rc, &out, &diagnostics)
			}
		})
	}
}

func TestGateFileBudgetsRevisionRejectsNonDirectoryParents(t *testing.T) {
	root := budgetShipFixture(t)
	queue := filepath.Join(root, ".backlogit", "queue")
	if err := os.RemoveAll(queue); err != nil {
		t.Fatal(err)
	}
	holdWriteFile(t, root, ".backlogit/queue", "not a directory")
	holdWriteFile(t, root, ".backlogit/archive/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ncustom_fields:\n  items: [9.001-T]\n---\n")
	holdWriteFile(t, root, ".backlogit/archive/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: done\n---\n\n## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", "-A", ".backlogit")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "invalid committed queue parent")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"gate", "file-budgets", "--workspace", root, "--shipment", "9-S", "--revision", "HEAD", "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "queue") ||
		!strings.Contains(out.String()+diagnostics.String(), "directory") {
		t.Fatalf("gate: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCompletedTaskRejectsMissingLiveBudget(t *testing.T) {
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
				holdWriteFile(t, root, ".backlogit/archive/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: archived\narchived_status: done\n---\n\n## Notes\nNo live budget.\n")
			} else {
				budgetShipTask(t, root, "done", "## Notes\nNo live budget.\n")
			}
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), "working tree") || strings.Contains(out.String(), `"name": "selective_tests"`) {
				t.Fatalf("ship verify: exit %d: %s %s", rc, &out, &diagnostics)
			}
		})
	}
}
