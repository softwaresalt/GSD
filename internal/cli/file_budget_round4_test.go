package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/session"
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
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "carry-forward") || strings.Contains(out.String(), `"name": "session_lease"`) {
		t.Fatalf("unpublished carry-forward reached intake: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCurrentCompletedTaskRequiresStrictBudget(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipLease(t, root, "main", "9.001-T")
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("completed current task used legacy admission: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartRefusesDirtyCarryForwardBeforeLease(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	budgetShipTask(t, root, "queued", "## File Budget\n- `other.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "WORKTREE_DIRTY") || strings.Contains(out.String(), `"name": "session_lease"`) {
		t.Fatalf("dirty carry-forward reached lease: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCompletedTaskUsesRecordedBaseNotSelectiveBase(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipLease(t, root, "main", "9.001-T")
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "completed current task")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--base", "HEAD", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("selective base overrode recorded intake base: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyCompletedTaskFailsClosedWithoutRecordedBase(t *testing.T) {
	for _, lease := range []bool{false, true} {
		root := budgetShipFixture(t)
		budgetShipTask(t, root, "done", "## File Budget\n- value.go\n")
		mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
		mustReviewWorkflowGit(t, root, "commit", "-qm", "completed task")
		if lease {
			if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
				t.Fatal(err)
			}
		}
		var out, diagnostics bytes.Buffer
		rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
		if rc != 1 || (!strings.Contains(out.String(), "recorded intake base") && !strings.Contains(out.String(), "intake admission snapshot")) {
			t.Fatalf("missing lease base accepted (lease %t): %d: %s %s", lease, rc, &out, &diagnostics)
		}
	}
}

func TestShipVerifyCommittedTaskDoesNotReadSiblingBlobs(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9.002-T.md", strings.Repeat("x", (4<<20)+1))
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md", ".backlogit/queue/9.002-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "task and oversized sibling")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 0 || !strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("task verification read sibling: %d: %s %s", rc, &out, &diagnostics)
	}
}

func budgetShipLease(t *testing.T, root, base string, admitted ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	sha := ""
	if base != "" {
		sha = mustReviewWorkflowGit(t, root, "rev-parse", "--verify", base+"^{commit}")
	}
	ids := append([]string{}, admitted...)
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{
		ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PRMode: "combined", BaseSHA: sha, PID: os.Getpid(),
	}); err != nil {
		t.Fatal(err)
	}
	historical := map[string]string{}
	if len(ids) == 0 {
		if digest, err := gates.TaskRecordDigest(root, "9.001-T"); err == nil {
			historical["9.001-T"] = digest
		}
	}
	if err := session.RecordTaskAdmission(t.Context(), root, "9-S", "ship:9-S", ids, historical, false); err != nil {
		t.Fatal(err)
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

func TestShipStartRecordsReopenedTaskAdmissionSeparateFromBase(t *testing.T) {
	root := budgetShipFixture(t)
	mustReviewWorkflowGit(t, root, "switch", "main")
	budgetShipTask(t, root, "done", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "historical task at base")
	mustReviewWorkflowGit(t, root, "switch", "feat/nine")
	mustReviewWorkflowGit(t, root, "merge", "--no-edit", "main")
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "reopen task on implementation branch")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 0 {
		t.Fatalf("ship intake: %d: %s %s", rc, &out, &diagnostics)
	}
	snapshot, err := session.ReadTaskAdmission(t.Context(), root, "9-S", "ship:9-S")
	if err != nil || snapshot == nil || len(snapshot.AdmittedTaskIDs) != 1 || snapshot.AdmittedTaskIDs[0] != "9.001-T" {
		t.Fatalf("intake snapshot: %+v %v", snapshot, err)
	}
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "complete reopened task with fenced budget")
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--base", "HEAD", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("reopened task was misclassified as historical: %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestSessionAcquireRejectsDirectShipLease(t *testing.T) {
	root := budgetShipFixture(t)
	for _, role := range []string{"", "ship"} {
		args := []string{"session", "acquire", "--shipment", "9-S", "--session-id", "direct-ship", "--workspace", root, "--json"}
		if role != "" {
			args = append(args, "--role", role)
		}
		var out, diagnostics bytes.Buffer
		rc := Run(args, &out, &diagnostics)
		if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "gsd ship start") {
			t.Fatalf("direct Ship acquisition accepted (%s): %d %s %s", role, rc, &out, &diagnostics)
		}
	}
}

func TestShipVerifyOmittedHistoricalTaskMustMatchIntakeDigest(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "done", "## File Budget\n- value.go\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "historical task")
	budgetShipLease(t, root, "main")
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "reopened and changed historical task")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("changed omitted task used legacy admission: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartRejectsExistingLeaseWithoutIntakeSnapshot(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "intake snapshot") {
		t.Fatalf("existing lease recreated snapshot: %d %s %s", rc, &out, &diagnostics)
	}
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "start", "9-S", "--session-id", "different", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "SESSION_ALREADY_ACTIVE") {
		t.Fatalf("ownership mismatch was hidden by missing snapshot: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipExecutionRejectsStageOwnedLease(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active task")
	holdWriteFile(t, root, ".gsd/config.yaml", "workflow:\n  enforce_session_per_shipment: true\n")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "Ship-owned") {
		t.Fatalf("Stage lease accepted: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipExecutionRejectsStageOwnedLeaseWithoutEnforcement(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active task")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T"},
		{"workflow", "task-finish", "--shipment", "9-S", "--task", "9.001-T"},
	} {
		var out, diagnostics bytes.Buffer
		rc := Run(append(args, "--workspace", root, "--json"), &out, &diagnostics)
		if rc == 0 || !strings.Contains(out.String()+diagnostics.String(), "Ship-owned") {
			t.Fatalf("Stage lease authorized %v: %d %s %s", args, rc, &out, &diagnostics)
		}
	}
}

func TestShipVerifyTaskRejectsClosedShipLeaseWithoutEnforcement(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "live task")
	budgetShipLease(t, root, "main", "9.001-T")
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil {
		t.Fatal(err)
	}
	lease.Status, lease.ClosedAtUTC = session.StatusClosed, "2026-12-01T00:00:00Z"
	raw, err := json.Marshal(lease)
	if err != nil {
		t.Fatal(err)
	}
	holdWriteFile(t, root, ".gsd/runtime/sessions/9-S.json", string(raw))
	for _, supplied := range []string{"", "stale"} {
		args := []string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}
		if supplied != "" {
			args = append(args, "--session-id", supplied)
		}
		var out, diagnostics bytes.Buffer
		rc := Run(args, &out, &diagnostics)
		if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "SESSION_MISMATCH") || strings.Contains(out.String(), `"name": "selective_tests"`) {
			t.Fatalf("closed Ship lease authorized task verification (%s): %d %s %s", supplied, rc, &out, &diagnostics)
		}
	}
}

func TestTaskFinishRejectsUncommittedLiveBudgetChange(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	holdWriteFile(t, root, ".gsd/config.yaml", "workflow:\n  enforce_session_per_shipment: true\n")
	budgetShipLease(t, root, "main", "9.001-T")
	budgetShipTask(t, root, "active", "## File Budget\n- `other.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"workflow", "task-finish", "--shipment", "9-S", "--task", "9.001-T", "--session-id", "ship:9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc == 0 || !strings.Contains(out.String()+diagnostics.String(), "working tree") {
		t.Fatalf("task-finish ignored live budget: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestTaskFinishRecordedIntakeEnforcesBudgetWithoutSessionConfig(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipLease(t, root, "main", "9.001-T")
	budgetShipTask(t, root, "active", "## File Budget\n- `other.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"workflow", "task-finish", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc == 0 || !strings.Contains(out.String()+diagnostics.String(), "working tree") {
		t.Fatalf("recorded intake did not enforce budget: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestTaskFinishClosedShipLeaseDoesNotBypassAdmission(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipLease(t, root, "main", "9.001-T")
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil {
		t.Fatal(err)
	}
	lease.Status, lease.ClosedAtUTC = session.StatusClosed, "2026-12-01T00:00:00Z"
	raw, err := json.Marshal(lease)
	if err != nil {
		t.Fatal(err)
	}
	holdWriteFile(t, root, ".gsd/runtime/sessions/9-S.json", string(raw))
	budgetShipTask(t, root, "active", "## File Budget\n- `other.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"workflow", "task-finish", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc == 0 || !strings.Contains(out.String()+diagnostics.String(), "SESSION_MISMATCH") {
		t.Fatalf("closed Ship lease bypassed task admission: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartActiveWithoutLeaseStrictlyAdmitsCompletedMembers(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment without lease")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget") || strings.Contains(out.String(), `"name": "session_lease"`) {
		t.Fatalf("active unverified history bypassed strict intake: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestTaskFinishShipLeaseWithoutSnapshotStillRequiresAdmission(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	budgetShipTask(t, root, "active", "## File Budget\n- `other.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"workflow", "task-finish", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc == 0 || !strings.Contains(out.String()+diagnostics.String(), "intake admission snapshot") {
		t.Fatalf("Ship lease without snapshot bypassed admission: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartRecoversPendingIntakeForActiveFirstLease(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := mustReviewWorkflowGit(t, root, "rev-parse", "main")
	if err := session.BeginTaskAdmission(t.Context(), root, "9-S", "ship:9-S", os.Getpid(), base, []string{"9.001-T"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid(), BaseSHA: base}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 0 {
		t.Fatalf("active pending intake was not recovered: %d %s %s", rc, &out, &diagnostics)
	}
	snapshot, err := session.ReadTaskAdmission(t.Context(), root, "9-S", "ship:9-S")
	if err != nil || snapshot == nil {
		t.Fatalf("recovered snapshot: %+v %v", snapshot, err)
	}
}

func TestShipStartMigratesExistingLeaseOnlyWithExplicitStrictApproval(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "done", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	args := []string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--migrate-admission", "--json"}
	var out, diagnostics bytes.Buffer
	if rc := Run(args, &out, &diagnostics); rc != 2 || !strings.Contains(out.String()+diagnostics.String(), "operator-reason") {
		t.Fatalf("migration without approval: %d %s %s", rc, &out, &diagnostics)
	}
	out.Reset()
	diagnostics.Reset()
	args = append(args, "--operator-reason", "approved legacy lease migration")
	if rc := Run(args, &out, &diagnostics); rc != 0 {
		t.Fatalf("approved strict migration: %d %s %s", rc, &out, &diagnostics)
	}
	snapshot, err := session.ReadTaskAdmission(t.Context(), root, "9-S", "ship:9-S")
	if err != nil || snapshot == nil || len(snapshot.AdmittedTaskIDs) != 1 || snapshot.AdmittedTaskIDs[0] != "9.001-T" {
		t.Fatalf("migration snapshot: %+v %v", snapshot, err)
	}
	if snapshot.MigrationReason != "approved legacy lease migration" || snapshot.MigrationAtUTC == "" {
		t.Fatalf("migration approval not recorded: %+v", snapshot)
	}
	out.Reset()
	diagnostics.Reset()
	if rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics); rc != 0 || !strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("migrated completed task verification: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartCanExplicitlyTakeOverStageLease(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "approved Stage handoff", "--json"}, &out, &diagnostics)
	if rc != 0 {
		t.Fatalf("explicit Stage takeover: %d %s %s", rc, &out, &diagnostics)
	}
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil || lease.Role != session.RoleShip {
		t.Fatalf("lease role: %+v %v", lease, err)
	}
	snapshot, err := session.ReadTaskAdmission(t.Context(), root, "9-S", "ship:9-S")
	if err != nil || snapshot == nil || snapshot.TakeoverReason != "approved Stage handoff" || snapshot.TakeoverAtUTC == "" {
		t.Fatalf("takeover evidence: %+v %v", snapshot, err)
	}
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "approved Stage handoff", "--json"}, &out, &diagnostics)
	if rc != 0 {
		t.Fatalf("same approved takeover retry: %d %s %s", rc, &out, &diagnostics)
	}
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "again", "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "Stage-owned") {
		t.Fatalf("Ship lease accepted takeover flag: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartTakeoverPreservesRecordedStageSplitMode(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PRMode: "split", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "approved Stage handoff", "--json"}, &out, &diagnostics)
	if rc != 0 || !strings.Contains(out.String(), `"detail": "split"`) {
		t.Fatalf("CLI takeover did not report recorded split mode: %d %s %s", rc, &out, &diagnostics)
	}
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil || lease.Role != session.RoleShip || lease.PRMode != "split" {
		t.Fatalf("CLI takeover replaced recorded Stage mode: %+v %v", lease, err)
	}
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 0 || !strings.Contains(out.String(), `"detail": "split"`) {
		t.Fatalf("plain retry did not use recorded Ship mode: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartQueuedTopologyUsesRecordedStageSplitMode(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "queued task")
	holdWriteFile(t, root, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: combined\n")
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PRMode: "split", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "approved Stage handoff", "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "STAGING_MANIFEST_NOT_ON_MAIN") || !strings.Contains(out.String(), `"detail": "split"`) {
		t.Fatalf("queued topology bypassed recorded split staging: %d %s %s", rc, &out, &diagnostics)
	}
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil || lease.Role != session.RoleStage || lease.PRMode != "split" {
		t.Fatalf("blocked queued intake mutated Stage lease: %+v %v", lease, err)
	}
}

func TestShipRecordedCombinedModeCannotDowngradeExplicitSplit(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9-F, 9.001-T]\n---\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
	holdWriteFile(t, root, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n")
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PRMode: "combined", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"ship", "start", "9-S"},
		{"ship", "close", "9-S", "--dry-run"},
	} {
		var out, diagnostics bytes.Buffer
		rc := Run(append(args, "--workspace", root, "--json"), &out, &diagnostics)
		if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "WORKFLOW_PR_MODE_INVALID") {
			t.Fatalf("recorded combined downgraded explicit split for %v: %d %s %s", args, rc, &out, &diagnostics)
		}
	}
}

func TestAgentPipelineTopologyUsesRecordedModeWithoutExplicitOverride(t *testing.T) {
	for _, tc := range []struct{ name, recorded, configured, want string }{
		{"recorded split", "split", "combined", "STAGING_MANIFEST_NOT_ON_MAIN"},
		{"recorded combined conflicts", "combined", "split", "WORKFLOW_PR_MODE_INVALID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := budgetShipFixture(t)
			holdWriteFile(t, root, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: "+tc.configured+"\n")
			if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "stage", Role: session.RoleStage, PRMode: tc.recorded, PID: os.Getpid()}); err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"gate", "pipeline-topology", "--mode", "agent", "--phase", "pre_claim", "--shipment", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), tc.want) {
				t.Fatalf("agent topology ignored recorded mode: %d %s %s", rc, &out, &diagnostics)
			}
		})
	}
}

func TestAgentPipelineTopologyExplicitModeCannotBypassRecordedOrConfiguredSplit(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n")
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "stage", Role: session.RoleStage, PRMode: "combined", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"agent", "manual", "ci"} {
		for _, args := range [][]string{
			{"--pr-mode", "combined"},
			{"--pr-mode", "invalid", "--force"},
		} {
			var out, diagnostics bytes.Buffer
			rc := Run(append([]string{"gate", "pipeline-topology", "--mode", mode, "--phase", "pre_claim", "--shipment", "9-S", "--workspace", root, "--json"}, args...), &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "WORKFLOW_PR_MODE_INVALID") {
				t.Fatalf("explicit mode bypassed policy %s %v: %d %s %s", mode, args, rc, &out, &diagnostics)
			}
			if len(args) == 3 && strings.Contains(diagnostics.String(), "STASH_HOLD_SCAN_UNAVAILABLE") {
				t.Fatalf("force reported unrelated blocker: %s", &diagnostics)
			}
		}
	}
}

func TestAgentPipelineTopologyModeLookupDoesNotCreateSessionState(t *testing.T) {
	root := budgetShipFixture(t)
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	Run([]string{"gate", "pipeline-topology", "--mode", "agent", "--phase", "pre_claim", "--shipment", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if _, err := os.Stat(filepath.Join(root, ".gsd", "runtime")); !os.IsNotExist(err) {
		t.Fatalf("read-only topology created session state: %v", err)
	}
}

func TestAgentPipelineTopologyPreservesLeaseFailureToken(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".gsd/runtime/sessions/9-S.json", "{invalid")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"gate", "pipeline-topology", "--mode", "agent", "--phase", "pre_claim", "--shipment", "9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "SESSION_PERSISTENCE_FAILURE") || strings.Contains(out.String(), "WORKFLOW_PR_MODE_INVALID") {
		t.Fatalf("lease failure was mislabeled: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartRejectsFinalizedStageLeaseBeforePendingTakeover(t *testing.T) {
	for _, phase := range []string{"in_branch_closed", "closed"} {
		t.Run(phase, func(t *testing.T) {
			root := budgetShipFixture(t)
			budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
			holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
			mustReviewWorkflowGit(t, root, "add", ".backlogit/queue")
			mustReviewWorkflowGit(t, root, "commit", "-qm", "active shipment")
			head := mustReviewWorkflowGit(t, root, "rev-parse", "HEAD")
			if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			lease, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleStage, PRMode: "combined", PID: os.Getpid(), AnchorSHA: head})
			if err != nil {
				t.Fatal(err)
			}
			if phase == "in_branch_closed" {
				_, err = session.MarkInBranchClosed(t.Context(), root, session.MarkInBranchClosedOptions{ShipmentID: "9-S", SessionID: "ship:9-S", AnchorSHA: head})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				lease.Status, lease.ClosedAtUTC, lease.MergeSHA = session.StatusClosed, "2026-12-01T00:00:00Z", head
				raw, err := json.Marshal(lease)
				if err != nil {
					t.Fatal(err)
				}
				holdWriteFile(t, root, ".gsd/runtime/sessions/9-S.json", string(raw))
			}
			leasePath := filepath.Join(root, ".gsd", "runtime", "sessions", "9-S.json")
			before, err := os.ReadFile(leasePath)
			if err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--takeover-stage", "--operator-reason", "approved Stage handoff", "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), "active and executing") {
				t.Fatalf("finalized takeover: exit %d %s %s", rc, &out, &diagnostics)
			}
			after, err := os.ReadFile(leasePath)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("refused takeover mutated lease: %s %v", after, err)
			}
			if _, err := os.Stat(filepath.Join(root, ".gsd", "runtime", "sessions", "9-S.admission-pending")); !os.IsNotExist(err) {
				t.Fatalf("refused takeover persisted pending approval: %v", err)
			}
		})
	}
}

func TestShipVerifyExplicitDefaultLookingSessionIDIsNotReplaced(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active task")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "recorded", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	if err := session.RecordTaskAdmission(t.Context(), root, "9-S", "recorded", []string{"9.001-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--session-id", "ship:9-S", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "SESSION_MISMATCH") {
		t.Fatalf("explicit stale ID was replaced: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipShipmentCommandsResolveOmittedRecordedSessionID(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"verify", []string{"verify", "--shipment", "9-S"}},
		{"close", []string{"close", "9-S"}},
	} {
		for _, explicit := range []string{"omitted", "explicit matching", "explicit mismatch", "environment matching", "environment mismatch"} {
			t.Run(tc.name+"/"+explicit, func(t *testing.T) {
				root := budgetShipFixture(t)
				budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
				mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
				mustReviewWorkflowGit(t, root, "commit", "-qm", "active task")
				holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
				holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9-F, 9.001-T]\n---\n")
				holdWriteFile(t, root, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/backlogit-test\n")
				holdWriteFile(t, root, ".bin/backlogit-test", "not executed: session verification or review receipt stops first")
				if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
					t.Fatal(err)
				}
				head := mustReviewWorkflowGit(t, root, "rev-parse", "HEAD")
				if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "recorded", Role: session.RoleShip, PRMode: "combined", PID: os.Getpid(), AnchorSHA: head}); err != nil {
					t.Fatal(err)
				}
				if err := session.RecordTaskAdmission(t.Context(), root, "9-S", "recorded", []string{"9.001-T"}, nil, false); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GSD_SESSION_ID", "")
				args := append([]string{"ship"}, tc.args...)
				args = append(args, "--workspace", root, "--json")
				if tc.name == "close" {
					args = append(args, "--anchor-sha", head)
				}
				switch explicit {
				case "explicit matching":
					args = append(args, "--session-id", "recorded")
				case "explicit mismatch":
					args = append(args, "--session-id", "ship:9-S")
				case "environment matching":
					t.Setenv("GSD_SESSION_ID", "recorded")
				case "environment mismatch":
					t.Setenv("GSD_SESSION_ID", "ship:9-S")
				}
				var out, diagnostics bytes.Buffer
				rc := Run(args, &out, &diagnostics)
				wantMismatch := explicit == "explicit mismatch" || explicit == "environment mismatch"
				if rc != 1 || strings.Contains(out.String()+diagnostics.String(), "SESSION_MISMATCH") != wantMismatch {
					t.Fatalf("session %s: exit %d: %s %s", explicit, rc, &out, &diagnostics)
				}
				if tc.name == "close" && !wantMismatch && !strings.Contains(out.String(), "pre-close review receipt eligibility") {
					t.Fatalf("close did not reach review receipt with the recorded session: %s %s", &out, &diagnostics)
				}
			})
		}
	}
}

func TestShipCloseSplitRetryUsesReleasedCustomSessionAndProof(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n  enforce_session_per_shipment: false\n")
	holdWriteFile(t, root, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/backlogit-test\n")
	holdWriteFile(t, root, ".bin/backlogit-test", "not executed by this dry-run")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9-F, 9.001-T]\n---\n")
	head := mustReviewWorkflowGit(t, root, "rev-parse", "HEAD")
	lease, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "custom-released", Role: session.RoleShip, PRMode: "split", PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	lease.Status, lease.ClosedAtUTC, lease.MergeSHA = session.StatusClosed, "2026-12-01T00:00:00Z", head
	raw, err := json.Marshal(lease)
	if err != nil {
		t.Fatal(err)
	}
	holdWriteFile(t, root, ".gsd/runtime/sessions/9-S.json", string(raw))
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "close", "9-S", "--dry-run", "--workspace", root, "--json"}, &out, &diagnostics)
	if !strings.Contains(out.String(), `"name": "close_bundle"`) || strings.Contains(out.String()+diagnostics.String(), "requires --merge-sha") ||
		strings.Contains(out.String()+diagnostics.String(), "SESSION_MISMATCH") {
		t.Fatalf("released split retry did not forward recorded proof: %d %s %s", rc, &out, &diagnostics)
	}
	out.Reset()
	diagnostics.Reset()
	rc = Run([]string{"ship", "close", "9-S", "--dry-run", "--session-id", "wrong", "--merge-sha", head, "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "SESSION_MISMATCH") {
		t.Fatalf("released split retry replaced explicit wrong session: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipCloseUsesRecordedSplitModeInsteadOfWorkspaceDefault(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/backlogit-test\n")
	holdWriteFile(t, root, ".bin/backlogit-test", "not executed by this dry-run")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9-F, 9.001-T]\n---\n")
	head := mustReviewWorkflowGit(t, root, "rev-parse", "HEAD")
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PRMode: "split", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--merge-sha", head},
		{},
	} {
		var out, diagnostics bytes.Buffer
		command := append([]string{"ship", "close", "9-S", "--dry-run", "--workspace", root, "--json"}, args...)
		rc := Run(command, &out, &diagnostics)
		if !strings.Contains(out.String(), `"detail": "split"`) || !strings.Contains(out.String(), `"name": "close_bundle"`) ||
			!strings.Contains(out.String(), "STAGING_MANIFEST_NOT_ON_MAIN") || strings.Contains(out.String()+diagnostics.String(), "combined mode closes in-branch") {
			t.Fatalf("close did not use recorded split mode %v: %d %s %s", args, rc, &out, &diagnostics)
		}
	}
}

func TestShipCloseDryRunDoesNotCreateSessionState(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/backlogit-test\n")
	holdWriteFile(t, root, ".bin/backlogit-test", "not executed by this dry-run")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9-F, 9.001-T]\n---\n")
	var out, diagnostics bytes.Buffer
	Run([]string{"ship", "close", "9-S", "--dry-run", "--session-id", "explicit", "--workspace", root, "--json"}, &out, &diagnostics)
	if _, err := os.Stat(filepath.Join(root, ".gsd", "runtime")); !os.IsNotExist(err) {
		t.Fatalf("outer Ship dry-run created session state: %v", err)
	}
}

func TestShipStartRejectsCombinedMigrationAndTakeover(t *testing.T) {
	root := budgetShipFixture(t)
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--migrate-admission", "--takeover-stage", "--operator-reason", "approved", "--json"}, &out, &diagnostics)
	if rc != 2 || !strings.Contains(out.String()+diagnostics.String(), "cannot be combined") {
		t.Fatalf("combined flags: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyExistingShipLeaseWithoutSnapshotFailsWhenEnforcementOff(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "active task")
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "ship:9-S", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "intake admission snapshot") {
		t.Fatalf("existing Ship lease bypassed admission: %d %s %s", rc, &out, &diagnostics)
	}
}

func TestShipStartQueuedRetryUsesExistingAdmissionSnapshot(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "admitted task")
	budgetShipLease(t, root, "main", "9.001-T")
	budgetShipTask(t, root, "done", "## File Budget\n```\n- `value.go`\n```\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "changed completed retry")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "start", "9-S", "--owner-pid", strconv.Itoa(os.Getpid()), "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || (!strings.Contains(out.String(), "file_budget_history") && !strings.Contains(out.String(), "SHIPMENT_STATE_INCONSISTENT")) || strings.Contains(out.String(), `"name": "claim"`) {
		t.Fatalf("queued retry ignored snapshot: %d %s %s", rc, &out, &diagnostics)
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
			args := []string{"gate", "pipeline-topology", "--mode", "agent", "--shipment", "9-S", "--phase", "pre_claim", "--workspace", root, "--json"}
			if tc.flag {
				args = append(args, "--pre-dispatch")
			} else {
				args = append(args, "--pr-mode", "combined")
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
