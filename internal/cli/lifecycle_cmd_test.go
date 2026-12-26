package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLifecycleHelp(t *testing.T) {
	for _, command := range []string{"stage", "ship"} {
		var out, errOut bytes.Buffer
		if rc := Run([]string{command, "--help"}, &out, &errOut); rc != 0 ||
			!strings.Contains(out.String(), "gsd "+command+" verify") {
			t.Fatalf("%s help: exit %d: %s %s", command, rc, &out, &errOut)
		}
	}
}

func TestStageVerifyRejectsAmbiguousBacklog(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
	holdWriteFile(t, root, ".backlogit/queue/.keep", "")
	holdWriteFile(t, root, ".backlog/queue/.keep", "")
	if err := os.Unsetenv("BACKLOGIT_WORKSPACE_DIR"); err != nil {
		t.Fatal(err)
	}
	report := lifecycleReport{}
	stageDAGCheck(root, "", &report)
	if report.Status != "FAIL" || !strings.Contains(report.Checks[0].Message, "multiple backlog directories") {
		t.Fatalf("ambiguous root was not rejected: %+v", report)
	}
}

func TestStageVerifyRejectsInvalidPendingMarkdown(t *testing.T) {
	root := topoFixture(t, "main", "")
	for _, layer := range []string{"untracked", "staged", "unstaged"} {
		t.Run(layer, func(t *testing.T) {
			rel := layer + ".md"
			if layer == "unstaged" {
				holdWriteFile(t, root, rel, "# Valid\n")
				mustReviewWorkflowGit(t, root, "add", rel)
			}
			holdWriteFile(t, root, rel, "---\nvalue: [bad\n---\n# Invalid\n")
			if layer == "staged" {
				mustReviewWorkflowGit(t, root, "add", rel)
				holdWriteFile(t, root, rel, "# Valid working copy\n")
			}
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"stage", "verify", "--workspace", root, "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), layer+" document") {
				t.Fatalf("stage accepted invalid %s content: exit %d: %s %s", layer, rc, &out, &diagnostics)
			}
			holdWriteFile(t, root, rel, "# Valid\n")
			mustReviewWorkflowGit(t, root, "add", rel)
		})
	}
}

func TestShipStartTopologyRejectsWrongPreClaimBranch(t *testing.T) {
	root := topoFixture(t, "main", "    implementation_branch: feat/nine\n")
	report := lifecycleReport{}
	shipStartTopology(root, "9-S", "pre_claim", &report)
	if report.Checks[0].Name != "branch_ownership" || report.Checks[0].Status != "fail" {
		t.Fatalf("pre-claim branch check accepted main: %+v", report.Checks[0])
	}
}

func TestStageVerifyBlocksDependencyCycle(t *testing.T) {
	root := t.TempDir()
	mustReviewWorkflowGit(t, root, "init", "-q", "-b", "main")
	mustReviewWorkflowGit(t, root, "config", "user.name", "test")
	mustReviewWorkflowGit(t, root, "config", "user.email", "test@example.invalid")
	queue := filepath.Join(root, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tuple := range [][2]string{{"101.001-T", "101.002-T"}, {"101.002-T", "101.001-T"}} {
		raw := "---\nid: " + tuple[0] + "\nartifact_type: task\nstatus: queued\ndependencies:\n" +
			"  - " + tuple[1] + "\n---\n\n# Task\n"
		if err := os.WriteFile(filepath.Join(queue, tuple[0]+".md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustReviewWorkflowGit(t, root, "add", ".")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "test cycle")
	var out, errOut bytes.Buffer
	rc := Run([]string{"stage", "verify", "--workspace", root, "--json"}, &out, &errOut)
	var report struct {
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if rc != 1 || json.Unmarshal(out.Bytes(), &report) != nil {
		t.Fatalf("stage verify: exit %d: %s %s", rc, &out, &errOut)
	}
	for _, check := range report.Checks {
		if check.Name == "dag_readiness" && check.Status == "fail" {
			return
		}
	}
	t.Fatalf("stage verify missed the cycle: %s", &out)
}

func TestShipStartReusesActiveShipmentWithoutBacklogit(t *testing.T) {
	root := topoFixture(t, "feat/nine", "    implementation_branch: feat/nine\n    items: [9.001-T]\n")
	holdWriteFile(t, root, ".gitignore", ".gsd/\n")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: active\n"+
		"title: Nine\ncustom_fields:\n  implementation_branch: feat/nine\n  items: [9.001-T]\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: active\n---\n\n## File Budget\n\n- `value.go`\n")
	holdWriteFile(t, root, "go.mod", "module example.invalid/fixture\n\ngo 1.24\n")
	holdWriteFile(t, root, "value.go", "package fixture\n")
	mustReviewWorkflowGit(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "add", ".")
	mustReviewWorkflowGit(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "active fixture")
	for i := 0; i < 2; i++ {
		var out, errOut bytes.Buffer
		rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--session-id", "test-ship", "--json"}, &out, &errOut)
		if rc != 0 || !strings.Contains(out.String(), "shipment already active") {
			t.Fatalf("ship start attempt %d: exit %d: %s %s", i+1, rc, &out, &errOut)
		}
	}
	var out, errOut bytes.Buffer
	if rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--session-id", "test-ship",
		"--owner-pid", strconv.Itoa(os.Getpid()), "--json"}, &out, &errOut); os.Getpid() != os.Getppid() &&
		(rc != 1 || !strings.Contains(out.String(), "SESSION_ALREADY_ACTIVE")) {
		t.Fatalf("ship start accepted a copied session ID from a different owner: exit %d: %s %s", rc, &out, &errOut)
	}
}
