package tokenomics

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/telemetry"
	"github.com/softwaresalt/GSD/internal/testgraph"
	_ "modernc.org/sqlite"
)

func TestBuildReportSingleCountsProducerUsageAndUnavailableFallback(t *testing.T) {
	const marker = "242.007-T:TestBuildReportSingleCountsProducerUsageAndUnavailableFallback"
	ws := t.TempDir()
	writeJSON(t, ws, ".gsd/runtime/sessions/250-S.json", session.Lease{
		SchemaVersion: session.LeaseSchemaVersion,
		ShipmentID:    "250-S",
		SessionID:     "session-2",
		Attempt:       2,
		StartedAtUTC:  "2026-11-25T20:00:00Z",
		History: []session.AttemptRecord{{
			Attempt:       1,
			SessionID:     "session-1",
			StartedAtUTC:  "2026-11-25T18:00:00Z",
			ArchivedAtUTC: "2026-11-25T19:00:00Z",
			Usage: session.SessionUsage{
				InputTokens:   100,
				OutputTokens:  25,
				Turns:         3,
				EvidenceClass: session.EvidenceExact,
			},
		}},
		Usage: session.SessionUsage{EvidenceClass: session.EvidenceUnavailable},
	})

	exactEpoch := epochFixture("epoch-exact", "session-1", 1, "build", 900, 800)
	fallbackLeaf := epochFixture("epoch-leaf", "session-2", 2, "review", 40, 10)
	fallbackLeaf.Subagent = "direct"
	fallbackOrchestrator := epochFixture("epoch-orchestrator", "session-2", 2, "review", 10_000, 10_000)
	fallbackOrchestrator.Subagent = "_Orchestrator"
	writeJSONL(t, ws, ".gsd/telemetry/epochs/events.jsonl", exactEpoch, fallbackLeaf, fallbackOrchestrator)
	writeSQLiteEpochs(t, ws, exactEpoch, fallbackLeaf)
	writeJSON(t, ws, ".gsd/runtime/receipts/tasks/242.007-T.json", map[string]any{
		"shaper_tokens_saved": 17,
		"toon_tokens_saved":   9,
	})

	report, err := BuildReport(t.Context(), ReportOptions{Workspace: ws, ShipmentID: "250-S", Strict: true})
	if err != nil {
		t.Fatalf("%s: BuildReport: %v", marker, err)
	}
	if len(report.Shipments) != 1 {
		t.Fatalf("%s: shipments = %d, want 1", marker, len(report.Shipments))
	}
	billing := report.Shipments[0]
	if billing.InputTokens != 140 || billing.OutputTokens != 35 {
		t.Fatalf("%s: billed input/output = %d/%d, want 140/35", marker, billing.InputTokens, billing.OutputTokens)
	}
	if billing.EpochCount != 3 {
		t.Fatalf("%s: epoch count = %d, want 3 after cross-sink EpochID dedup", marker, billing.EpochCount)
	}
	if billing.EvidenceClass != session.EvidenceApproximate {
		t.Fatalf("%s: evidence = %q, want approximate", marker, billing.EvidenceClass)
	}
	if billing.ShaperTokensSaved != 17 || billing.ToonTokensSaved != 9 {
		t.Fatalf("%s: savings = %d/%d, want 17/9", marker, billing.ShaperTokensSaved, billing.ToonTokensSaved)
	}
	if billing.StageBreakdown["build"].InputTokens != 900 || billing.StageBreakdown["review"].InputTokens != 10040 {
		t.Fatalf("%s: unexpected stage breakdown: %+v", marker, billing.StageBreakdown)
	}
}

func TestBuildReportSkipsAmbiguousLegacyEpochFallback(t *testing.T) {
	ws := t.TempDir()
	writeJSON(t, ws, ".gsd/runtime/sessions/251-S.json", session.Lease{
		SchemaVersion: session.LeaseSchemaVersion,
		ShipmentID:    "251-S",
		SessionID:     "second",
		Attempt:       2,
		StartedAtUTC:  "2026-11-25T19:00:00Z",
		History: []session.AttemptRecord{{
			Attempt:       1,
			SessionID:     "first",
			StartedAtUTC:  "2026-11-25T18:00:00Z",
			ArchivedAtUTC: "2026-11-25T19:30:00Z",
			Usage:         session.SessionUsage{EvidenceClass: session.EvidenceUnavailable},
		}},
		Usage: session.SessionUsage{EvidenceClass: session.EvidenceUnavailable},
	})
	legacy := epochFixture("epoch-legacy", "", 0, "build", 50, 50)
	legacy.StartedAt = "2026-11-25T19:15:00Z"
	legacy.EndedAt = "2026-11-25T19:15:01Z"
	legacy.ShipmentID = "251-S"
	writeJSONL(t, ws, ".gsd/telemetry/epochs/events.jsonl", legacy)

	report, err := BuildReport(t.Context(), ReportOptions{Workspace: ws, ShipmentID: "251-S"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Shipments[0].InputTokens != 0 || report.Shipments[0].EvidenceClass != session.EvidenceUnavailable {
		t.Fatalf("ambiguous fallback billed unexpectedly: %+v", report.Shipments[0])
	}
}

func TestExportDurationTSVNearestRankFeedsSelection(t *testing.T) {
	const marker = "242.007-T:TestExportDurationTSVNearestRankFeedsSelection"
	ws := t.TempDir()
	graph := &testgraph.Graph{
		SchemaVersion: testgraph.SchemaVersion,
		ShipmentID:    "250-S",
		Workspace:     ws,
		Language:      "go",
		ModulePath:    "example.test/m",
		Nodes: map[string]*testgraph.Node{
			"./pkg": {ID: "./pkg", Language: "go", ImportPath: "example.test/m/pkg", Dir: "./pkg", HasTests: true},
		},
		FileHashes: map[string]string{},
		ExecutionLog: []testgraph.RunRecord{
			{Passed: true, PackageDurationsMs: map[string]float64{"./pkg": 100}},
			{Passed: true, PackageDurationsMs: map[string]float64{"./pkg": 200}},
			{Passed: true, PackageDurationsMs: map[string]float64{"./pkg": 300}},
			{Passed: true, PackageDurationsMs: map[string]float64{"./pkg": 400}},
		},
	}
	writeJSON(t, ws, ".gsd/test-graphs/250_S.json", graph)

	out, err := ExportDurationTSV(t.Context(), ws, "")
	if err != nil {
		t.Fatalf("%s: export: %v", marker, err)
	}
	raw, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "test-durations.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"package\tp50_ms\tp90_ms\tp99_ms\tsamples", "example.test/m/pkg\t200.000\t400.000\t400.000\t4"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%s: TSV missing %q:\n%s", marker, want, text)
		}
	}
	if len(out.Rows) != 1 || out.Rows[0].P90Ms != 400 {
		t.Fatalf("%s: unexpected export result: %+v", marker, out)
	}

	selection := testgraph.SelectImpacted(graph, []string{"pkg/a.go"}, false, "")
	if selection.EstimatedDurationSumP90Ms != 400 {
		t.Fatalf("%s: estimated duration = %v, want 400", marker, selection.EstimatedDurationSumP90Ms)
	}
	if !slices.Equal(selection.SelectedTests, []string{"./pkg"}) {
		t.Fatalf("%s: SelectedTests drifted: %v", marker, selection.SelectedTests)
	}
}

func TestRunSelectiveSinceContextCapturesCoverTimingAndRejectsShells(t *testing.T) {
	const marker = "242.007-T:TestRunSelectiveSinceContextCapturesCoverTimingAndRejectsShells"
	ws := t.TempDir()
	writeText(t, ws, "go.mod", "module example.test/selective\n\ngo 1.24.0\n")
	writeText(t, ws, "pkg/value.go", "package pkg\n\nfunc Value() int { return 1 }\n")
	writeText(t, ws, "pkg/value_test.go", "package pkg\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) { if Value() != 1 { t.Fatal(\"bad\") } }\n")

	result, err := testgraph.RunSelectiveSinceContext(
		t.Context(), ws, "250-S", "", "", []string{"pkg/value.go"}, false, "go test -cover -count=1",
	)
	if err != nil {
		t.Fatalf("%s: execute: %v", marker, err)
	}
	loaded, err := testgraph.Load(ws, "250-S")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.ExecutionLog) != 1 {
		t.Fatalf("%s: execution log = %d, want 1", marker, len(loaded.ExecutionLog))
	}
	duration, ok := loaded.ExecutionLog[0].PackageDurationsMs["./pkg"]
	if !ok || duration < 0 {
		t.Fatalf("%s: missing cover timing in %+v (output=%q)", marker, loaded.ExecutionLog[0].PackageDurationsMs, result.Stdout)
	}

	_, err = testgraph.RunSelectiveSinceContext(
		t.Context(), ws, "250-S", "", "", []string{"pkg/value.go"}, false, "sh -c echo",
	)
	if err == nil || !strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("%s: shell runner was not rejected: %v", marker, err)
	}
}

func TestBuildReportRejectsProducerAncestorSymlink(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, ".gsd", "runtime")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	writeJSON(t, outside, "sessions/250-S.json", session.Lease{
		SchemaVersion: session.LeaseSchemaVersion,
		ShipmentID:    "250-S",
		SessionID:     "session",
		Attempt:       1,
	})

	_, err := BuildReport(t.Context(), ReportOptions{Workspace: ws, ShipmentID: "250-S"})
	if err == nil || !strings.Contains(err.Error(), "ancestor") {
		t.Fatalf("producer ancestor symlink was followed: %v", err)
	}
}

func TestBuildReportRejectsProducerGrowthPastBound(t *testing.T) {
	ws := t.TempDir()
	path := filepath.Join(ws, ".gsd", "runtime", "sessions", "large.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate((8 << 20) + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = BuildReport(t.Context(), ReportOptions{Workspace: ws, ShipmentID: "250-S"})
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized producer was not rejected: %v", err)
	}
}

func TestExportDurationTSVRejectsOutputAncestorSymlink(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(ws, "linked-output")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := ExportDurationTSV(t.Context(), ws, filepath.Join("linked-output", "durations.tsv"))
	if err == nil || !strings.Contains(err.Error(), "ancestor") {
		t.Fatalf("output ancestor symlink was followed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "durations.tsv")); !os.IsNotExist(statErr) {
		t.Fatalf("output escaped workspace: %v", statErr)
	}
}

func TestRunSelectiveSinceContextResolvesNativeRunnerAndRejectsWrapper(t *testing.T) {
	ws := t.TempDir()
	writeText(t, ws, "go.mod", "module example.test/runners\n\ngo 1.24.0\n")
	writeText(t, ws, "pkg/value.go", "package pkg\n")
	writeText(t, ws, "pkg/value_test.go", "package pkg\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {}\n")

	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go unavailable: %v", err)
	}
	goPath, err = filepath.Abs(goPath)
	if err != nil {
		t.Fatal(err)
	}
	command := `"` + strings.ReplaceAll(goPath, `"`, `\"`) + `" test -count=1`
	if _, err := testgraph.RunSelectiveSinceContext(
		t.Context(), ws, "250-S", "", "", []string{"pkg/value.go"}, false, command,
	); err != nil {
		t.Fatalf("native runner path was not resolved: %v", err)
	}

	bin := filepath.Join(ws, "fake-bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(bin, "npm")
	content := "#!/bin/sh\nexit 0\n"
	perm := os.FileMode(0o700)
	if runtime.GOOS == "windows" {
		wrapper += ".cmd"
		content = "@exit /b 0\r\n"
		perm = 0o600
	}
	if err := os.WriteFile(wrapper, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	_, err = testgraph.RunSelectiveSinceContext(
		t.Context(), ws, "251-S", "", "", []string{"pkg/value.go"}, false, "npm test",
	)
	if err == nil || !strings.Contains(err.Error(), "shell") {
		t.Fatalf("script wrapper was not rejected honestly: %v", err)
	}
}

func epochFixture(id, sessionID string, attempt int, stage string, input, output int) telemetry.TaskTelemetryEpoch {
	return telemetry.TaskTelemetryEpoch{
		EpochID:              id,
		SchemaVersion:        telemetry.SchemaVersion,
		TaskID:               "242.007-T",
		TaskType:             "task",
		ShipmentID:           "250-S",
		SessionID:            sessionID,
		SessionAttempt:       attempt,
		StartedAt:            "2026-11-25T18:10:00Z",
		EndedAt:              "2026-11-25T18:10:01Z",
		DurationMs:           1000,
		TerminalDisposition:  "completed",
		Subagent:             "direct",
		PrimaryStage:         stage,
		ArtifactStatusBefore: "unknown",
		ArtifactStatusAfter:  "unknown",
		TokenUsage: telemetry.TokenUsage{
			InputTokens:   intPointer(input),
			OutputTokens:  intPointer(output),
			TotalTokens:   intPointer(input + output),
			EvidenceClass: "approximate",
		},
	}
}

func intPointer(value int) *int { return &value }

func writeJSON(t *testing.T, root, rel string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeJSONL(t *testing.T, root, rel string, epochs ...telemetry.TaskTelemetryEpoch) {
	t.Helper()
	var buf strings.Builder
	for _, epoch := range epochs {
		raw, err := json.Marshal(epoch)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(raw)
		buf.WriteByte('\n')
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(buf.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeText(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeSQLiteEpochs(t *testing.T, root string, epochs ...telemetry.TaskTelemetryEpoch) {
	t.Helper()
	path := filepath.Join(root, ".gsd", "telemetry", "epochs.sqlite3")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`CREATE TABLE telemetry_epochs (
		rowid INTEGER PRIMARY KEY,
		started_at TEXT,
		payload_json TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	for _, epoch := range epochs {
		raw, err := json.Marshal(epoch)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO telemetry_epochs(started_at, payload_json) VALUES (?, ?)`, epoch.StartedAt, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
}
