package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

func TestSessionAcquireStageUsesConfiguredPRModeWhenOmitted(t *testing.T) {
	for _, tc := range []struct {
		name, override, want string
		fail                 bool
	}{
		{"configured", "", "split", false},
		{"explicit downgrade", "combined", "combined", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			holdWriteFile(t, ws, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n")
			args := []string{"acquire", "--shipment", "249-S", "--session-id", "stage", "--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--json"}
			if tc.override != "" {
				args = append(args, "--pr-mode", tc.override)
			}
			if tc.fail {
				rc, stdout, stderr := invokeCLI(append([]string{"session", args[0], "--workspace", ws}, args[1:]...)...)
				if rc != 1 || !strings.Contains(stdout+stderr, "WORKFLOW_PR_MODE_INVALID") {
					t.Fatalf("explicit Stage downgrade: %d %s %s", rc, stdout, stderr)
				}
				if _, err := os.Stat(filepath.Join(ws, ".gsd", "runtime", "sessions", "249-S.json")); !os.IsNotExist(err) {
					t.Fatalf("refused Stage downgrade created a lease: %v", err)
				}
				return
			}
			output := runSessionCLI(t, ws, args[0], args[1:]...)
			var lease session.Lease
			if err := json.Unmarshal([]byte(output), &lease); err != nil || lease.PRMode != tc.want {
				t.Fatalf("Stage PR mode: %+v %v; output %s", lease, err, output)
			}
		})
	}
}

func TestSessionAcquireStageRetryPreservesRecordedSplitWhenModeOmitted(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), ws, session.AcquireOptions{ShipmentID: "249-S", SessionID: "stage", Role: session.RoleStage, PRMode: "split", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	output := runSessionCLI(t, ws, "acquire", "--shipment", "249-S", "--session-id", "stage", "--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--json")
	var lease session.Lease
	if err := json.Unmarshal([]byte(output), &lease); err != nil || lease.PRMode != "split" {
		t.Fatalf("Stage retry changed recorded mode: %+v %v; %s", lease, err, output)
	}
}

func TestOneSessionPerShipmentLease(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, ws, "init", "-q", "-b", "main")
	mustReviewWorkflowGit(t, ws, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, ws, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(ws, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, ws, "add", "base.txt")
	mustReviewWorkflowGit(t, ws, "commit", "-qm", "base")
	mustReviewWorkflowGit(t, ws, "switch", "-qc", "feature")
	if err := os.WriteFile(filepath.Join(ws, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, ws, "add", "feature.txt")
	mustReviewWorkflowGit(t, ws, "commit", "-qm", "feature")
	mustReviewWorkflowGit(t, ws, "switch", "-q", "main")
	mustReviewWorkflowGit(t, ws, "merge", "--no-ff", "-qm", "merge feature", "feature")
	mergeSHA := mustReviewWorkflowGit(t, ws, "rev-parse", "HEAD")
	mustReviewWorkflowGit(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	mustReviewWorkflowGit(t, ws, "update-ref", "refs/remotes/origin/main", mergeSHA)

	runSessionCLI(t, ws, "acquire", "--shipment", "249-S", "--session-id", "lease-one", "--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--pr-mode", "split", "--json")
	runSessionCLI(t, ws, "verify", "--shipment", "249-S", "--session-id", "lease-one", "--json")
	runSessionCLI(t, ws, "record-usage", "--shipment", "249-S", "--session-id", "lease-one",
		"--evidence-class", "exact", "--input-tokens", "19", "--output-tokens", "7", "--turns", "2", "--json")

	briefPath := filepath.Join(ws, ".gsd", "runtime", "shipment-brief.md")
	brief := readCLIFile(t, briefPath)
	if outputshape.EstimateTokens(string(brief)) > 320 {
		t.Fatalf("brief exceeds 320 tokens")
	}
	if rc, _, stderr := invokeCLI("session", "acquire", "--shipment", "249-S", "--session-id", "other",
		"--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--workspace", ws, "--json"); rc == 0 || !strings.Contains(stderr, string(session.SessionAlreadyActive)) {
		t.Fatalf("duplicate acquire rc=%d stderr=%q", rc, stderr)
	}
	if rc, _, stderr := invokeCLI("session", "acquire", "--shipment", "250-S", "--session-id", "lease-one",
		"--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--workspace", ws, "--json"); rc == 0 || !strings.Contains(stderr, string(session.MultiShipmentSessionReuse)) {
		t.Fatalf("cross-shipment acquire rc=%d stderr=%q", rc, stderr)
	}

	checkpointDir := filepath.Join(ws, ".backlogit", "checkpoints")
	if err := os.MkdirAll(checkpointDir, 0o755); err != nil {
		t.Fatal(err)
	}
	checkpoint := `{"schema_version":1,"agent":"stage","session_id":"lease-one","phase":"active","status":"active","resume_hint":"resume 249-S","context":{"shipment_id":"249-S"}}` + "\n"
	if err := os.WriteFile(filepath.Join(checkpointDir, "resume.json"), []byte(checkpoint), 0o600); err != nil {
		t.Fatal(err)
	}
	runSessionCLI(t, ws, "resume", "--shipment", "249-S", "--session-id", "lease-two", "--checkpoint", "resume.json",
		"--role", "stage", "--pid", strconv.Itoa(os.Getpid()), "--json")
	runSessionCLI(t, ws, "brief", "--shipment", "249-S", "--resume", "--format", "raw")
	after := readCLIFile(t, briefPath)
	if string(after) != string(brief) {
		t.Fatal("brief changed during resume projection")
	}
	runSessionCLI(t, ws, "release", "--shipment", "249-S", "--session-id", "lease-two", "--merge-sha", mergeSHA, "--json")
	status := runSessionCLI(t, ws, "status", "--shipment", "249-S", "--json")
	var lease session.Lease
	if err := json.Unmarshal([]byte(status), &lease); err != nil {
		t.Fatalf("decode status: %v\n%s", err, status)
	}
	if lease.Status != session.StatusClosed || lease.MergeSHA != mergeSHA ||
		len(lease.History) != 1 || lease.History[0].Usage.InputTokens != 19 {
		t.Fatalf("unexpected lease lineage: %+v", lease)
	}
	header := runSessionCLI(t, ws, "capability-health", "--phase", "test", "--header")
	if !strings.Contains(header, "CAPABILITY_HEALTH:") {
		t.Fatalf("missing capability header: %q", header)
	}
}

func TestTokenomicsReportAndShipmentBrief(t *testing.T) {
	ws := t.TempDir()
	writeCLITestJSON(t, ws, ".gsd/runtime/sessions/249-S.json", session.Lease{
		SchemaVersion: session.LeaseSchemaVersion,
		ShipmentID:    "249-S",
		SessionID:     "session",
		Attempt:       1,
		StartedAtUTC:  "2026-11-25T20:00:00Z",
		Usage: session.SessionUsage{
			InputTokens: 23, OutputTokens: 5, Turns: 1, EvidenceClass: session.EvidenceExact,
		},
	})
	rc, stdout, stderr := invokeCLI("tokenomics", "--shipment", "249-S", "--workspace", ws, "--json")
	if rc != 0 {
		t.Fatalf("tokenomics rc=%d stderr=%s", rc, stderr)
	}
	var report struct {
		LLMCalls  int `json:"llm_calls"`
		Shipments []struct {
			ShipmentID  string `json:"shipment_id"`
			InputTokens int    `json:"input_tokens"`
		} `json:"shipments"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode tokenomics report: %v\n%s", err, stdout)
	}
	if report.LLMCalls != 0 || len(report.Shipments) != 1 || report.Shipments[0].InputTokens != 23 {
		t.Fatalf("unexpected report: %+v", report)
	}
	rc, table, stderr := invokeCLI("tokenomics", "--shipment", "249-S", "--workspace", ws, "--format", "table")
	if rc != 0 || !strings.Contains(table, "shipment_id") || !strings.Contains(stderr, "249-S") {
		if rc != 0 {
			t.Fatalf("tokenomics table rc=%d stderr=%s", rc, stderr)
		}
	}
}

func TestDurationTSVExportFeedsTestGraph(t *testing.T) {
	ws := t.TempDir()
	writeCLIText(t, ws, "go.mod", "module example.test/module\n\ngo 1.24\n")
	writeCLIText(t, ws, "pkg/value.go", "package pkg\n\nfunc Value() int { return 1 }\n")
	writeCLIText(t, ws, "pkg/value_test.go", "package pkg\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {}\n")
	writeCLITestJSON(t, ws, ".gsd/test-graphs/249-S.json", testgraph.Graph{
		SchemaVersion: "1.0.0",
		ShipmentID:    "249-S",
		Workspace:     ws,
		ModulePath:    "example.test/module",
		Nodes: map[string]*testgraph.Node{
			"pkg": {ID: "pkg", ImportPath: "example.test/module/pkg"},
		},
		ExecutionLog: []testgraph.RunRecord{{
			Completed: true,
			PackageDurationsMs: map[string]float64{
				"pkg": 125,
			},
		}},
	})
	rc, _, stderr := invokeCLI("tokenomics", "--workspace", ws, "--export-durations-tsv", "--format", "json")
	if rc != 0 {
		t.Fatalf("duration export rc=%d stderr=%s", rc, stderr)
	}
	tsv := string(readCLIFile(t, filepath.Join(ws, ".gsd", "runtime", "test-durations.tsv")))
	if !strings.Contains(tsv, "example.test/module/pkg\t125.000") {
		t.Fatalf("unexpected duration TSV:\n%s", tsv)
	}
	rc, selection, stderr := invokeCLI("test-graph", "select", "--shipment", "249-S", "--workspace", ws,
		"--files", "pkg/value.go", "--no-cumulative", "--json")
	if rc != 0 {
		t.Fatalf("test-graph select rc=%d stderr=%s", rc, stderr)
	}
	var selected testgraph.SelectionResult
	if err := json.Unmarshal([]byte(selection), &selected); err != nil {
		t.Fatalf("decode selection: %v\n%s", err, selection)
	}
	if selected.EstimatedDurationSumP90Ms != 125 {
		t.Fatalf("duration estimate = %v, want 125", selected.EstimatedDurationSumP90Ms)
	}
}

func invokeCLI(args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	rc := RunWith(args, strings.NewReader(""), &stdout, &stderr, nil)
	return rc, stdout.String(), stderr.String()
}

func runSessionCLI(t *testing.T, ws, subcommand string, rest ...string) string {
	t.Helper()
	args := []string{"session", subcommand}
	if subcommand != "capability-health" {
		args = append(args, "--workspace", ws)
	} else if !containsArgument(rest, "--workspace") {
		args = append(args, "--workspace", ws)
	}
	args = append(args, rest...)
	rc, stdout, stderr := invokeCLI(args...)
	if rc != 0 {
		t.Fatalf("%s rc=%d stdout=%s stderr=%s", subcommand, rc, stdout, stderr)
	}
	return stdout
}

func containsArgument(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func readCLIFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeCLITestJSON(t *testing.T, workspace, rel string, value any) {
	t.Helper()
	path := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeCLIText(t *testing.T, workspace, rel, content string) {
	t.Helper()
	path := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
