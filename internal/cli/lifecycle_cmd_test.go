package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: active\n---\n\n## File Budget\n\n- value.go\n")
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
}
