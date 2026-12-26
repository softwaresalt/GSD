package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/session"
)

func TestStageVerifyAdmitsOnlyBudgetsShipCanOwn(t *testing.T) {
	root := topoFixture(t, "main", "")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\n"+
		"title: Nine\ncustom_fields:\n  items: [9-F, 9.001-T]\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	for _, tc := range []struct {
		name, budget, want string
	}{
		{name: "table", budget: "| File |\n| --- |\n| `value.go` |\n", want: "fail"},
		{name: "bullet", budget: "- `value.go`\n", want: "pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Left untracked on purpose: harvest output is not committed yet at admission.
			holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\n"+
				"status: queued\n---\n\n## File Budget\n\n"+tc.budget)
			var out, diagnostics bytes.Buffer
			Run([]string{"stage", "verify", "--workspace", root, "--shipment", "9-S", "--json"}, &out, &diagnostics)
			var report struct {
				Checks []struct{ Name, Status, Message string } `json:"checks"`
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("decode report: %v: %s %s", err, &out, &diagnostics)
			}
			for _, check := range report.Checks {
				if check.Name == "file_budgets" {
					if check.Status != tc.want {
						t.Fatalf("file_budgets = %q (%s), want %q", check.Status, check.Message, tc.want)
					}
					return
				}
			}
			t.Fatalf("no file_budgets check: %s", &out)
		})
	}
}

func TestShipStartRejectsBudgetsBeforeClaimOrNewLease(t *testing.T) {
	for _, tc := range []struct{ name, budget, want string }{
		{"table", "| File |\n| --- |\n| `value.go` |\n", "no readable"},
		{"hidden", "", "code fence"},
		{"missing", "", "no readable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := budgetShipFixture(t)
			budget := "## File Budget\n\n" + tc.budget
			switch tc.name {
			case "hidden":
				budget = "```md\n## File Budget\n- `value.go`\n```\n"
			case "missing":
				budget = "## Notes\nNo budget.\n"
			}
			budgetShipTask(t, root, "queued", budget)
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--session-id", "budget-ship", "--json"}, &out, &diagnostics)
			if rc != 1 || !strings.Contains(out.String(), "9.001-T") || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("ship start: exit %d: %s %s", rc, &out, &diagnostics)
			}
			for _, name := range []string{"claim", "session_lease", "worktree_baseline", "test_graph"} {
				if strings.Contains(out.String(), `"name": "`+name+`"`) {
					t.Fatalf("ship ran %s before refusing budget: %s", name, &out)
				}
			}
			if _, err := os.Stat(filepath.Join(root, ".gsd", "runtime", "sessions", "9-S.json")); !os.IsNotExist(err) {
				t.Fatalf("invalid budget created a lease: %v", err)
			}
			raw, err := os.ReadFile(filepath.Join(root, ".backlogit", "queue", "9-S.md"))
			if err != nil || !strings.Contains(string(raw), "status: queued") {
				t.Fatalf("shipment mutated: %s, %v", raw, err)
			}
			if _, err := os.Stat(filepath.Join(root, ".gsd", "worktree-baseline.json")); !os.IsNotExist(err) {
				t.Fatalf("invalid budget created baseline: %v", err)
			}
		})
	}
}

func TestShipStartActiveResumptionValidatesLiveBudgetWithoutReset(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "active", "## File Budget\n\n- `value.go`\n")
	shipPath := filepath.Join(root, ".backlogit", "queue", "9-S.md")
	raw, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shipPath, []byte(strings.Replace(string(raw), "status: queued", "status: active", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	if rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--session-id", "budget-ship", "--json"}, &out, &diagnostics); rc != 0 {
		t.Fatalf("valid active start: exit %d: %s %s", rc, &out, &diagnostics)
	}
	lease, err := session.Status(t.Context(), root, "9-S")
	if err != nil {
		t.Fatal(err)
	}
	budgetShipTask(t, root, "active", "## File Budget\n\n| File |\n| --- |\n| `value.go` |\n")
	out.Reset()
	diagnostics.Reset()
	if rc := Run([]string{"ship", "start", "9-S", "--workspace", root, "--session-id", "budget-ship", "--json"}, &out, &diagnostics); rc != 1 ||
		!strings.Contains(out.String(), "9.001-T") || strings.Contains(out.String(), `"name": "session_lease"`) {
		t.Fatalf("active invalid budget: exit %d: %s %s", rc, &out, &diagnostics)
	}
	after, err := session.Status(t.Context(), root, "9-S")
	if err != nil || !reflect.DeepEqual(after, lease) {
		t.Fatalf("resumption reset lease: before=%+v after=%+v err=%v", lease, after, err)
	}
}

func TestGateFileBudgetsStandaloneAndReadback(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n\n- `value.go`\n")
	for _, tc := range []struct {
		name, body, want string
		args             []string
		exit             int
	}{
		{"proposed valid", "## File Budget\n- `value.go`\n", "value.go", []string{"--stdin"}, 0},
		{"proposed invalid", "## File Budget\n| File |\n| --- |\n| `value.go` |\n", "no readable", []string{"--stdin"}, 1},
		{"labelled invalid", "## File Budget\n- `value.go` (new)\n", "9.001-T", []string{"--stdin", "--task", "9.001-T"}, 1},
		{"live valid", "", "value.go", []string{"--task", "9.001-T"}, 0},
		{"shipment valid", "", "9.001-T", []string{"--shipment", "9-S"}, 0},
		{"missing task", "", "9.002-T", []string{"--task", "9.002-T"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			args := append([]string{"gate", "file-budgets", "--workspace", root, "--json"}, tc.args...)
			rc := RunWith(args, strings.NewReader(tc.body), &out, &diagnostics, nil)
			if rc != tc.exit || !strings.Contains(out.String()+diagnostics.String(), tc.want) {
				t.Fatalf("gate: exit %d: %s %s; want %d %q", rc, &out, &diagnostics, tc.exit, tc.want)
			}
			if tc.name == "proposed valid" && strings.Contains(out.String(), `"id"`) {
				t.Fatalf("proposed task invented an ID: %s", &out)
			}
		})
	}
	budgetShipTask(t, root, "queued", "## File Budget\n\n| File |\n| --- |\n| `value.go` |\n")
	for _, selector := range [][]string{{"--task", "9.001-T"}, {"--shipment", "9-S"}} {
		var out, diagnostics bytes.Buffer
		rc := Run(append([]string{"gate", "file-budgets", "--workspace", root, "--json"}, selector...), &out, &diagnostics)
		if rc != 1 || !strings.Contains(out.String()+diagnostics.String(), "9.001-T") {
			t.Fatalf("gate %v: exit %d: %s %s", selector, rc, &out, &diagnostics)
		}
	}
	budgetShipTask(t, root, "done", "## File Budget\n\n| File |\n| --- |\n| `value.go` |\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"gate", "file-budgets", "--workspace", root, "--task", "9.001-T", "--json"}, &out, &diagnostics)
	if rc != 0 || !strings.Contains(out.String(), "skipped") {
		t.Fatalf("completed task: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func budgetShipFixture(t *testing.T) string {
	t.Helper()
	emptyGitConfig := filepath.Join(t.TempDir(), "empty-gitconfig")
	if err := os.WriteFile(emptyGitConfig, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", emptyGitConfig)
	t.Setenv("GIT_CONFIG_SYSTEM", emptyGitConfig)
	root := topoFixture(t, "feat/nine", "    implementation_branch: feat/nine\n    items: [9.001-T]\n")
	mustReviewWorkflowGit(t, root, "config", "user.name", "Budget Test")
	mustReviewWorkflowGit(t, root, "config", "user.email", "budget-test@example.invalid")
	holdWriteFile(t, root, ".gitignore", ".gsd/\n")
	holdWriteFile(t, root, "go.mod", "module example.invalid/fixture\n\ngo 1.24\n")
	holdWriteFile(t, root, "value.go", "package fixture\n")
	mustReviewWorkflowGit(t, root, "add", ".")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "fixture")
	return root
}

func budgetShipTask(t *testing.T, root, status, budget string) {
	t.Helper()
	holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: "+status+"\n---\n\n"+budget)
}

func TestGateFileBudgetsReportsCanonicalOwnedPaths(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n- `value_test.go`\n\n## Notes\n- `not-owned.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"gate", "file-budgets", "--workspace", root, "--task", "9.001-T", "--json"}, &out, &diagnostics)
	var report struct {
		Tasks []struct {
			ID    string   `json:"id"`
			Paths []string `json:"paths"`
		} `json:"tasks"`
	}
	if rc != 0 || json.Unmarshal(out.Bytes(), &report) != nil || len(report.Tasks) != 1 || report.Tasks[0].ID != "9.001-T" ||
		!slices.Equal(report.Tasks[0].Paths, []string{"value.go", "value_test.go"}) {
		t.Fatalf("gate: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyTaskRefusesLiveInvalidBudget(t *testing.T) {
	root := budgetShipFixture(t)
	budgetShipTask(t, root, "queued", "## File Budget\n\n- `value.go`\n")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "committed canonical budget")
	budgetShipTask(t, root, "queued", "## File Budget\n\n| File |\n| --- |\n| `value.go` |\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "file_budget_admission") || !strings.Contains(out.String(), "9.001-T") ||
		strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("ship verify task: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestShipVerifyTaskRefusesCommittedBudgetMismatch(t *testing.T) {
	for _, tc := range []struct{ name, head, live, want string }{
		{"invalid committed layout", "## File Budget\n- `value.go` (new)\n", "## File Budget\n- `value.go`\n", "HEAD"},
		{"different canonical paths", "## File Budget\n- `other.go`\n", "## File Budget\n- `value.go`\n", "working tree"},
		{"same owned paths", "## File Budget\n- `value.go`\n", "## File Budget\n- `value.go`\n", ""},
		{"legacy committed layout with same paths", "## File Budget\n- value.go\n", "## File Budget\n- `value.go`\n", "HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := budgetShipFixture(t)
			budgetShipTask(t, root, "queued", tc.head)
			mustReviewWorkflowGit(t, root, "add", ".backlogit/queue/9.001-T.md")
			mustReviewWorkflowGit(t, root, "commit", "-qm", "committed budget")
			budgetShipTask(t, root, "queued", tc.live)
			var out, diagnostics bytes.Buffer
			rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
			if tc.want != "" {
				if rc != 1 || !strings.Contains(out.String(), "file_budget") || !strings.Contains(out.String(), tc.want) ||
					!strings.Contains(out.String(), "9.001-T") || strings.Contains(out.String(), `"name": "selective_tests"`) {
					t.Fatalf("ship verify task: exit %d: %s %s", rc, &out, &diagnostics)
				}
			} else if strings.Contains(out.String(), "differs between") {
				t.Fatalf("matching committed/live paths were rejected: %s", &out)
			} else {
				var report lifecycleReport
				if err := json.Unmarshal(out.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				checks := map[string]string{}
				for _, check := range report.Checks {
					checks[check.Name] = check.Status
				}
				if checks["file_budget_admission"] != "pass" || checks["file_budget"] != "pass" || checks["selective_tests"] != "pass" {
					t.Fatalf("matching budgets did not reach selective verification: %+v", checks)
				}
			}
		})
	}
}

func TestShipVerifyTaskRefusesNonregularCommittedQueueRecord(t *testing.T) {
	root := budgetShipFixture(t)
	holdWriteFile(t, root, ".backlogit/archive/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: done\n---\n\n## File Budget\n- `value.go`\n")
	holdWriteFile(t, root, ".backlogit/queue/9.001-T.md/marker", "tree entry")
	mustReviewWorkflowGit(t, root, "add", ".backlogit/archive/9.001-T.md", ".backlogit/queue/9.001-T.md")
	mustReviewWorkflowGit(t, root, "commit", "-qm", "tree and archive task records")
	if err := os.RemoveAll(filepath.Join(root, ".backlogit", "queue", "9.001-T.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".backlogit", "archive", "9.001-T.md")); err != nil {
		t.Fatal(err)
	}
	budgetShipTask(t, root, "queued", "## File Budget\n- `value.go`\n")
	var out, diagnostics bytes.Buffer
	rc := Run([]string{"ship", "verify", "--shipment", "9-S", "--task", "9.001-T", "--workspace", root, "--json"}, &out, &diagnostics)
	if rc != 1 || !strings.Contains(out.String(), "HEAD") || !strings.Contains(out.String(), "regular") ||
		strings.Contains(out.String(), `"name": "selective_tests"`) {
		t.Fatalf("ship verify task: exit %d: %s %s", rc, &out, &diagnostics)
	}
}

func TestGateFileBudgetsHelpOnlyAsOption(t *testing.T) {
	const invalid = "## File Budget\n| File |\n| --- |\n| `value.go` |\n"
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"workspace flag value", []string{"--workspace", "help", "--stdin", "--json"}, 2},
		{"explicit help", []string{"--help"}, 0},
		{"help after missing flag value", []string{"--workspace", "--help"}, 0},
		{"single-dash help as workspace value", []string{"--workspace", "-h", "--stdin", "--json"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			rc := RunWith(append([]string{"gate", "file-budgets"}, tc.args...), strings.NewReader(invalid), &out, &diagnostics, nil)
			if rc != tc.want || tc.want == 2 && strings.Contains(out.String(), "Usage:") {
				t.Fatalf("gate: exit %d: %s %s; want %d", rc, &out, &diagnostics, tc.want)
			}
		})
	}
}
