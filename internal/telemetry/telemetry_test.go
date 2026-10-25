package telemetry

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEpochSinkReaderAndToolEventComposition(t *testing.T) {
	tmp := t.TempDir()
	cfg := TelemetryConfig{
		Enabled:                 true,
		DatabasePath:            filepath.Join(tmp, "epochs.sqlite3"),
		RetentionDays:           90,
		JSONLOutputDir:          filepath.Join(tmp, "epochs"),
		JSONLMaxLinesPerSegment: 2,
		JSONLMaxBytesPerSegment: 4096,
	}

	sink, err := NewTelemetrySink(&cfg, tmp, true)
	if err != nil {
		t.Fatalf("NewTelemetrySink failed: %v", err)
	}

	inTok, outTok := 1000, 500
	ep1 := TaskTelemetryEpoch{
		TaskID:              "100.001-T",
		TaskType:            "task",
		Title:               "Implement telemetry",
		Subagent:            "_Ship",
		PrimaryStage:        "build",
		StartedAt:           "2026-04-12T10:00:00Z",
		EndedAt:             "2026-04-12T10:05:00Z",
		DurationMs:          300000,
		TerminalDisposition: "completed",
		FirstPassSuccess:    true,
		ModelAttributions: []ModelAttribution{
			{
				ModelID:     "claude-sonnet-5",
				Provider:    "anthropic",
				PersonaTier: "standard",
				Subagent:    "_Ship",
				TokenUsage: TokenUsage{
					InputTokens:   &inTok,
					OutputTokens:  &outTok,
					EvidenceClass: "exact",
				},
			},
		},
		TokenUsage: TokenUsage{
			InputTokens:   &inTok,
			OutputTokens:  &outTok,
			EvidenceClass: "exact",
		},
	}

	events := []ToolTelemetryEvent{
		{
			TaskID:       "100.001-T",
			ToolName:     "gate-check",
			ToolCategory: "gate_validation",
			GateName:     "pytest",
			Outcome:      "success",
			StartedAt:    "2026-04-12T10:01:00Z",
			EndedAt:      "2026-04-12T10:01:05Z",
			DurationMs:   5000,
			ErrorPayload: "token=ghp_1234567890abcdefghijklmnopqrstuv",
		},
	}
	if _, err := AppendToolEventsBatch(events, "", tmp); err != nil {
		t.Fatalf("AppendToolEventsBatch failed: %v", err)
	}
	loadedEvents, err := LoadToolEvents(filepath.Join(tmp, filepath.FromSlash(DefaultToolEventsRelPath)), "100.001-T", "", true)
	if err != nil || len(loadedEvents) != 1 {
		t.Fatalf("LoadToolEvents failed: %v, %v", loadedEvents, err)
	}
	if strings.Contains(loadedEvents[0].ErrorPayload, "ghp_") || !strings.Contains(loadedEvents[0].ErrorPayload, "[REDACTED_GH_TOKEN]") {
		t.Fatalf("expected secret token to be redacted, got %q", loadedEvents[0].ErrorPayload)
	}

	composedEpoch, err := AttachEventsToEpoch(ep1, loadedEvents, false)
	if err != nil {
		t.Fatalf("AttachEventsToEpoch failed: %v", err)
	}
	if composedEpoch.ToolCalls.TotalCalls != 1 || len(composedEpoch.GateChecks) != 1 {
		t.Fatalf("unexpected composed epoch: %+v", composedEpoch)
	}

	ok, err := sink.RecordEpoch(composedEpoch)
	if err != nil || !ok {
		t.Fatalf("RecordEpoch failed: %v, %v", ok, err)
	}
	if sink.CountEpochs() != 1 {
		t.Fatalf("expected CountEpochs() == 1, got %d", sink.CountEpochs())
	}

	batch, err := LoadFromSQLite(cfg.DatabasePath, true, 100)
	if err != nil || batch.TotalLoaded() != 1 {
		t.Fatalf("LoadFromSQLite failed: %+v, %v", batch, err)
	}
	summary := BuildFullSummary(batch.Epochs)
	if summary["overall"].(map[string]any)["epoch_count"] != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	md := RenderMarkdownReport(batch.Epochs, 0, "", "")
	if !strings.Contains(md, "claude-sonnet-5") {
		t.Fatalf("expected model in markdown report: %s", md)
	}
}
