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

func TestFinalizeTaskEpochAppliesSessionAttributionFromEnvironment(t *testing.T) {
	t.Setenv("GSD_SESSION_ID", "new-session")
	t.Setenv("GSD_SESSION_ATTEMPT", "3")

	epoch, err := FinalizeTaskEpoch(testTelemetryEpoch())
	if err != nil {
		t.Fatalf("FinalizeTaskEpoch failed: %v", err)
	}
	if epoch.SessionID != "new-session" {
		t.Fatalf("SessionID = %q, want new-session", epoch.SessionID)
	}
	if epoch.SessionAttempt != 3 {
		t.Fatalf("SessionAttempt = %d, want 3", epoch.SessionAttempt)
	}
}

func TestFinalizeTaskEpochDoesNotPartiallyPopulateSessionAttribution(t *testing.T) {
	t.Setenv("GSD_SESSION_ID", "session-only")
	t.Setenv("GSD_SESSION_ATTEMPT", "")

	epoch, err := FinalizeTaskEpoch(testTelemetryEpoch())
	if err != nil {
		t.Fatalf("FinalizeTaskEpoch failed: %v", err)
	}
	if epoch.SessionID != "" || epoch.SessionAttempt != 0 {
		t.Fatalf("partial environment attribution was applied: SessionID=%q SessionAttempt=%d", epoch.SessionID, epoch.SessionAttempt)
	}

	t.Setenv("GSD_SESSION_ID", "different-session")
	t.Setenv("GSD_SESSION_ATTEMPT", "4")
	existing := testTelemetryEpoch()
	existing.SessionID = "explicit-session"
	epoch, err = FinalizeTaskEpoch(existing)
	if err != nil {
		t.Fatalf("FinalizeTaskEpoch with explicit attribution failed: %v", err)
	}
	if epoch.SessionID != "explicit-session" || epoch.SessionAttempt != 0 {
		t.Fatalf("environment mixed with explicit attribution: SessionID=%q SessionAttempt=%d", epoch.SessionID, epoch.SessionAttempt)
	}
}

func TestHistoricalEpochValidationIgnoresSessionAttributionEnvironment(t *testing.T) {
	t.Setenv("GSD_SESSION_ID", "new-session")
	t.Setenv("GSD_SESSION_ATTEMPT", "invalid")

	epoch := testTelemetryEpoch()
	if err := epoch.Validate(); err != nil {
		t.Fatalf("Validate failed because of creation-time environment: %v", err)
	}
	if epoch.SessionID != "" || epoch.SessionAttempt != 0 {
		t.Fatalf("Validate populated historical attribution: SessionID=%q SessionAttempt=%d", epoch.SessionID, epoch.SessionAttempt)
	}

	data := testTelemetryEpoch().ToMap()
	delete(data, "session_id")
	delete(data, "session_attempt")
	decoded, err := EpochFromMap(data)
	if err != nil {
		t.Fatalf("EpochFromMap failed because of creation-time environment: %v", err)
	}
	if decoded.SessionID != "" || decoded.SessionAttempt != 0 {
		t.Fatalf("EpochFromMap populated historical attribution: SessionID=%q SessionAttempt=%d", decoded.SessionID, decoded.SessionAttempt)
	}
}

func testTelemetryEpoch() TaskTelemetryEpoch {
	return TaskTelemetryEpoch{
		TaskID:               "100.001-T",
		TaskType:             "task",
		Title:                "Test historical epoch",
		Subagent:             "direct",
		PrimaryStage:         "build",
		StartedAt:            "2026-04-12T10:00:00Z",
		EndedAt:              "2026-04-12T10:05:00Z",
		DurationMs:           300000,
		TerminalDisposition:  "completed",
		ArtifactStatusBefore: "active",
		ArtifactStatusAfter:  "done",
		FirstPassSuccess:     true,
	}
}
