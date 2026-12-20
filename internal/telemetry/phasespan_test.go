package telemetry

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestPhaseSpanValidationAndContiguousTrancheAccounting(t *testing.T) {
	const marker = "238.009-T:TestPhaseSpanValidationAndContiguousTrancheAccounting"
	const validHead = "0123456789abcdef0123456789abcdef01234567"

	t.Run("all 10 phases validate, default unknown metrics, and reject wall-clock CPU falsification", func(t *testing.T) {
		phases := []PhaseName{
			PhaseIntake, PhasePlanning, PhaseHarness, PhaseImplementation, PhaseTests,
			PhaseReviews, PhaseRemediation, PhaseCoordination, PhaseBlocked, PhaseSuspended,
		}
		for _, ph := range phases {
			sp := PhaseSpan{
				SchemaVersion:       PhaseSpanSchemaVersion,
				SpanID:              "sp-" + string(ph),
				Phase:               ph,
				CommandOrReviewerID: "cmd-" + string(ph),
				HeadSHA:             validHead,
				Scope:               "internal/telemetry",
				StartedAtUTC:        "2026-11-16T10:00:00Z",
				EndedAtUTC:          "2026-11-16T10:01:00Z",
				DurationMs:          60_000,
			}.withDefaults()
			if err := sp.Validate(); err != nil {
				t.Fatalf("%s: phase %q failed Validate(): %v", marker, ph, err)
			}
			if sp.ActiveCPUMs != UnknownMetricValue || sp.TokenCount != UnknownMetricValue {
				t.Fatalf("%s: expected unknown defaults, got cpu=%v token=%v", marker, sp.ActiveCPUMs, sp.TokenCount)
			}
		}

		badCPU := PhaseSpan{
			SchemaVersion:        PhaseSpanSchemaVersion,
			SpanID:               "sp-bad-cpu",
			Phase:                PhaseTests,
			CommandOrReviewerID:  "go-test",
			HeadSHA:              validHead,
			Scope:                "internal/telemetry",
			StartedAtUTC:         "2026-11-16T10:00:00Z",
			EndedAtUTC:           "2026-11-16T10:01:00Z",
			DurationMs:           60_000,
			ActiveCPUMs:          60_000,
			TokenCount:           1200,
			WallClockIsActiveCPU: true,
		}
		if err := badCPU.Validate(); err == nil {
			t.Fatalf("%s: expected WallClockIsActiveCPU=true to be rejected", marker)
		}

		badPhase := badCPU
		badPhase.WallClockIsActiveCPU = false
		badPhase.Phase = "unknown_phase"
		if err := badPhase.Validate(); err == nil {
			t.Fatalf("%s: expected invalid phase name to be rejected", marker)
		}

		badTS := badCPU
		badTS.WallClockIsActiveCPU = false
		badTS.StartedAtUTC = "2026-11-16T10:00:00-08:00"
		if err := badTS.Validate(); err == nil {
			t.Fatalf("%s: expected non-UTC-Z timestamp to be rejected", marker)
		}

		badHead := badCPU
		badHead.WallClockIsActiveCPU = false
		badHead.HeadSHA = "not-a-sha"
		if err := badHead.Validate(); err == nil {
			t.Fatalf("%s: expected invalid head_sha to be rejected", marker)
		}
	})

	t.Run("contiguous tranche accounting excludes task-window markers and rejects gaps/overlaps", func(t *testing.T) {
		contiguous := []PhaseSpan{
			{
				SchemaVersion:       PhaseSpanSchemaVersion,
				SpanID:              "s1",
				Phase:               PhaseIntake,
				CommandOrReviewerID: "intake",
				HeadSHA:             validHead,
				Scope:               "238.009-T",
				StartedAtUTC:        "2026-11-16T10:00:00Z",
				EndedAtUTC:          "2026-11-16T10:02:00Z",
				DurationMs:          120_000,
			},
			{
				SchemaVersion:       PhaseSpanSchemaVersion,
				SpanID:              "task-window-1",
				Phase:               PhaseImplementation,
				CommandOrReviewerID: "WORK_STARTED",
				HeadSHA:             validHead,
				Scope:               "238.009-T",
				StartedAtUTC:        "2026-11-16T10:00:30Z",
				EndedAtUTC:          "2026-11-16T10:04:30Z",
				DurationMs:          240_000,
				OverlapsTaskWindow:  true,
			},
			{
				SchemaVersion:       PhaseSpanSchemaVersion,
				SpanID:              "s2",
				Phase:               PhaseImplementation,
				CommandOrReviewerID: "edit",
				HeadSHA:             validHead,
				Scope:               "238.009-T",
				StartedAtUTC:        "2026-11-16T10:02:00Z",
				EndedAtUTC:          "2026-11-16T10:05:00Z",
				DurationMs:          180_000,
			},
		}
		rep, err := ValidateContiguousPhaseSpans(contiguous, "2026-11-16T10:00:00Z", "2026-11-16T10:05:00Z")
		if err != nil {
			t.Fatalf("%s: expected contiguous spans to pass: %v", marker, err)
		}
		if rep.TrancheDurationMs != 300_000 || rep.ContiguousTotalMs != 300_000 || rep.ContiguousSpanCount != 2 || rep.TaskWindowSpanCount != 1 || rep.TaskWindowExcludedMs != 240_000 || rep.OverlapMs != 0 || rep.GapMs != 0 {
			t.Fatalf("%s: unexpected report: %+v", marker, rep)
		}

		// Overlap must fail closed.
		overlapping := []PhaseSpan{contiguous[0], contiguous[2]}
		overlapping[1].StartedAtUTC = "2026-11-16T10:01:30Z"
		overlapping[1].DurationMs = 210_000
		if _, err := ValidateContiguousPhaseSpans(overlapping, "2026-11-16T10:00:00Z", "2026-11-16T10:05:00Z"); err == nil {
			t.Fatalf("%s: expected overlap to fail closed", marker)
		}

		// Gap must fail closed.
		gapped := []PhaseSpan{contiguous[0], contiguous[2]}
		gapped[1].StartedAtUTC = "2026-11-16T10:02:30Z"
		gapped[1].DurationMs = 150_000
		if _, err := ValidateContiguousPhaseSpans(gapped, "2026-11-16T10:00:00Z", "2026-11-16T10:05:00Z"); err == nil {
			t.Fatalf("%s: expected gap to fail closed", marker)
		}
	})

	t.Run("AppendPhaseSpan and LoadPhaseSpans round-trip LF JSONL", func(t *testing.T) {
		ws := t.TempDir()
		ctx := context.Background()
		sp1 := PhaseSpan{
			SpanID:              "s1",
			Phase:               PhaseIntake,
			CommandOrReviewerID: "intake",
			HeadSHA:             validHead,
			Scope:               "internal/telemetry",
			StartedAtUTC:        "2026-11-16T10:00:00Z",
			EndedAtUTC:          "2026-11-16T10:01:00Z",
			DurationMs:          60_000,
		}
		sp2 := PhaseSpan{
			SpanID:              "s2",
			Phase:               PhaseTests,
			CommandOrReviewerID: "go-test",
			HeadSHA:             validHead,
			Scope:               "internal/telemetry",
			StartedAtUTC:        "2026-11-16T10:01:00Z",
			EndedAtUTC:          "2026-11-16T10:02:00Z",
			DurationMs:          60_000,
			ActiveCPUMs:         123,
			TokenCount:          456,
		}
		if err := AppendPhaseSpan(ctx, ws, DefaultPhaseSpansRelPath, sp1); err != nil {
			t.Fatalf("%s: AppendPhaseSpan sp1 failed: %v", marker, err)
		}
		if err := AppendPhaseSpan(ctx, ws, DefaultPhaseSpansRelPath, sp2); err != nil {
			t.Fatalf("%s: AppendPhaseSpan sp2 failed: %v", marker, err)
		}
		raw, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(DefaultPhaseSpansRelPath)))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("\r\n")) {
			t.Fatalf("%s: phase-spans.jsonl must be LF-only", marker)
		}
		loaded, err := LoadPhaseSpans(ws, DefaultPhaseSpansRelPath)
		if err != nil {
			t.Fatalf("%s: LoadPhaseSpans failed: %v", marker, err)
		}
		if len(loaded) != 2 || loaded[0].SpanID != "s1" || loaded[1].SpanID != "s2" || loaded[0].ActiveCPUMs != UnknownMetricValue {
			t.Fatalf("%s: unexpected loaded spans: %+v", marker, loaded)
		}
	})

	t.Run("ancestor swap of .gsd to external symlink fails closed without creating telemetry in external target", func(t *testing.T) {
		ws := t.TempDir()
		extTarget := t.TempDir()
		gsdDir := filepath.Join(ws, ".gsd")
		origGsd := filepath.Join(ws, ".gsd-orig")
		if err := os.MkdirAll(gsdDir, 0o755); err != nil {
			t.Fatal(err)
		}

		swapped := false
		prev := testHookBeforePhaseSpanDirWalk
		t.Cleanup(func() {
			testHookBeforePhaseSpanDirWalk = prev
			if swapped {
				_ = os.Remove(gsdDir)
				_ = os.Rename(origGsd, gsdDir)
			}
		})
		testHookBeforePhaseSpanDirWalk = func(wsAbs, relParent string) {
			if swapped || !strings.Contains(relParent, ".gsd") {
				return
			}
			if err := os.Rename(gsdDir, origGsd); err != nil {
				return
			}
			if err := os.Symlink(extTarget, gsdDir); err != nil {
				_ = os.Rename(origGsd, gsdDir)
				return
			}
			swapped = true
		}

		err := AppendPhaseSpan(context.Background(), ws, DefaultPhaseSpansRelPath, PhaseSpan{
			SpanID:              "swap-test",
			Phase:               PhaseTests,
			CommandOrReviewerID: "go-test",
			HeadSHA:             validHead,
			Scope:               "internal/telemetry",
			StartedAtUTC:        "2026-11-16T10:00:00Z",
			EndedAtUTC:          "2026-11-16T10:01:00Z",
			DurationMs:          60_000,
		})
		if !swapped {
			t.Skipf("directory symlink unavailable for ancestor-swap regression")
		}
		if !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on .gsd ancestor swap, got %v", marker, err)
		}
		if _, statErr := os.Stat(filepath.Join(extTarget, "telemetry")); statErr == nil {
			t.Fatalf("%s: external target directory was mutated: telemetry/ created inside %s", marker, extTarget)
		}
	})
}
