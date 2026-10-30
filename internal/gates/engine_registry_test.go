package gates

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const engineProbeHelperEnv = "GSD_ENGINE_PROBE_HELPER"

// TestMain lets the test binary double as a fake backlogit executable so the
// CLI probe is exercised without requiring a real backlogit install.
func TestMain(m *testing.M) {
	switch os.Getenv(engineProbeHelperEnv) {
	case "":
		os.Exit(m.Run())
	case "json":
		fmt.Println(`{"version":"1.12.0","current":"1.12.0","commit":"718e710"}`)
		fmt.Fprintln(os.Stderr, "args:", strings.Join(os.Args[1:], " "))
		os.Exit(0)
	case "current-only":
		fmt.Println(`{"current":"v1.11.7","commit":"131577c"}`)
		os.Exit(0)
	case "badjson":
		fmt.Println("not json")
		os.Exit(0)
	case "noversion":
		fmt.Println(`{"commit":"abc"}`)
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "boom")
		os.Exit(3)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	os.Exit(2)
}

func TestEngineRegistryAssessCascadeEngineSemantics(t *testing.T) {
	cases := []struct {
		name            string
		probe, expected string
		version         string
		wantVerdict     string
		wantMinor       string
	}{
		{"released 1.11.0", "cli", "cli", "1.11.0", "VERIFIED", "1.11"},
		{"v-prefixed 1.11.7", "cli", "cli", "v1.11.7", "VERIFIED", "1.11"},
		{"released 1.12.0", "cli", "cli", "1.12.0", "VERIFIED", "1.12"},
		{"mcp surface match", "mcp", "mcp", "1.12.3", "VERIFIED", "1.12"},
		{"older 1.10.1", "cli", "cli", "1.10.1", "UNVERIFIED", "1.10"},
		{"newer 1.13.0", "cli", "cli", "1.13.0", "UNVERIFIED", "1.13"},
		{"prerelease rc", "cli", "cli", "1.12.0-rc1", "UNVERIFIED", ""},
		{"dirty build", "cli", "cli", "1.12.0+dirty", "UNVERIFIED", ""},
		{"pseudo version", "cli", "cli", "v1.11.0-829-ga623b0af", "UNVERIFIED", ""},
		{"surface mismatch", "mcp", "cli", "1.12.0", "UNVERIFIED", "1.12"},
		{"empty probe surface", "", "", "1.12.0", "UNVERIFIED", "1.12"},
		{"empty version", "cli", "cli", "", "UNVERIFIED", ""},
		{"whitespace version", "cli", "cli", " 1.12.0", "UNVERIFIED", ""},
		{"two-part version", "cli", "cli", "1.12", "UNVERIFIED", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := AssessCascadeEngineSemantics(tc.probe, tc.expected, tc.version, "718e710")
			if d.EngineVerdict != tc.wantVerdict {
				t.Fatalf("verdict = %q, want %q (%+v)", d.EngineVerdict, tc.wantVerdict, d)
			}
			wantReason := "ENGINE_SEMANTICS_UNVERIFIED"
			if tc.wantVerdict == "VERIFIED" {
				wantReason = "ENGINE_SEMANTICS_VERIFIED"
			}
			if d.ReasonCode != wantReason {
				t.Errorf("reason = %q, want %q", d.ReasonCode, wantReason)
			}
			if d.MinorLine != tc.wantMinor {
				t.Errorf("minor line = %q, want %q", d.MinorLine, tc.wantMinor)
			}
			if d.Version != tc.version || d.Commit != "718e710" || d.ProbeSurface != tc.probe {
				t.Errorf("decision did not echo inputs: %+v", d)
			}
			if got := strings.Join(d.VerifiedMinorLines, ","); got != "1.11,1.12" {
				t.Errorf("verified minor lines = %q", got)
			}
		})
	}
}

func TestEngineRegistryDecisionToMap(t *testing.T) {
	m := AssessCascadeEngineSemantics("cli", "cli", "1.12.0", "718e710").ToMap()
	for k, want := range map[string]any{
		"probe_surface":  "cli",
		"version":        "1.12.0",
		"commit":         "718e710",
		"minor_line":     "1.12",
		"engine_verdict": "VERIFIED",
		"reason_code":    "ENGINE_SEMANTICS_VERIFIED",
	} {
		if m[k] != want {
			t.Errorf("ToMap[%q] = %v, want %v", k, m[k], want)
		}
	}
	if lines, ok := m["verified_minor_lines"].([]string); !ok || len(lines) != 2 {
		t.Errorf("verified_minor_lines = %#v", m["verified_minor_lines"])
	}
}

func TestEngineRegistrySelectClosePath(t *testing.T) {
	verified := AssessCascadeEngineSemantics("cli", "cli", "1.12.0", "c")
	unverified := AssessCascadeEngineSemantics("cli", "cli", "1.9.0", "c")
	cases := []struct {
		name       string
		verdict    string
		reason     string
		engine     EngineSemanticsDecision
		wantPath   string
		wantReason string
	}{
		{"cascade verified", "CASCADE", "ELIGIBLE", verified, "cascade", "ELIGIBLE"},
		{"cascade unverified", "CASCADE", "ELIGIBLE", unverified, "safe_close", "ENGINE_SEMANTICS_UNVERIFIED"},
		{"safe_close verified", "SAFE_CLOSE", "UNSAFE_EXTRA_LIVE_CHILDREN", verified, "safe_close", "UNSAFE_EXTRA_LIVE_CHILDREN"},
		{"safe_close unverified", "SAFE_CLOSE", "UNSAFE_EXTRA_LIVE_CHILDREN", unverified, "safe_close", "UNSAFE_EXTRA_LIVE_CHILDREN"},
		{"unknown classifier fails closed", "", "", verified, "safe_close", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sel := SelectClosePath(tc.verdict, tc.reason, tc.engine)
			if sel.SelectedClosePath != tc.wantPath || sel.ReasonCode != tc.wantReason {
				t.Fatalf("selection = %+v, want path=%q reason=%q", sel, tc.wantPath, tc.wantReason)
			}
			m := sel.ToMap()
			if m["selected_close_path"] != tc.wantPath || m["classifier_verdict"] != tc.verdict || m["engine_verdict"] != tc.engine.EngineVerdict || m["reason_code"] != tc.wantReason {
				t.Errorf("ToMap = %v", m)
			}
		})
	}
}

func TestEngineRegistryEntries(t *testing.T) {
	want := map[string]string{
		"shipment_ship_flat_cascade":    "1.11,1.12",
		"shipment_claim_cascade":        "1.10,1.11,1.12",
		"archive_item_single_artifact":  "1.11,1.12",
		"archived_ids_transition_log":   "1.10,1.11,1.12",
		"stash_archive_non_destructive": "1.11,1.12",
		"checkpoint_schema_v1":          "1.11,1.12",
	}
	if len(BacklogitEngineCompatibilityRegistry) != len(want) {
		t.Fatalf("registry has %d entries, want %d", len(BacklogitEngineCompatibilityRegistry), len(want))
	}
	for _, e := range BacklogitEngineCompatibilityRegistry {
		lines, ok := want[e.ID]
		if !ok {
			t.Errorf("unexpected registry entry %q", e.ID)
			continue
		}
		if got := strings.Join(e.VerifiedMinorLines, ","); got != lines {
			t.Errorf("%s verified lines = %q, want %q", e.ID, got, lines)
		}
		if e.AssumedBehavior == "" || e.FallbackOnUnverified == "" || len(e.ContractSurfaces) == 0 {
			t.Errorf("%s has incomplete metadata: %+v", e.ID, e)
		}
	}
	if got := strings.Join(VerifiedCascadeEngineMinorLines, ","); got != "1.11,1.12" {
		t.Errorf("VerifiedCascadeEngineMinorLines = %q", got)
	}
}

func TestEngineRegistryEvaluateCompatibility(t *testing.T) {
	t.Run("all verified on 1.12.0", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.12.0", "718e710", "cli")
		if r.EngineVerdict != "VERIFIED" || len(r.UnverifiedEntries) != 0 {
			t.Fatalf("report = %+v", r)
		}
		if len(r.Entries) != len(BacklogitEngineCompatibilityRegistry) {
			t.Errorf("entries = %d", len(r.Entries))
		}
		if r.Version != "1.12.0" || r.Commit != "718e710" || r.MinorLine != "1.12" {
			t.Errorf("report did not carry probe facts: %+v", r)
		}
	})
	t.Run("1.10.2 verifies only 1.10 entries", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.10.2", "x", "cli")
		if r.EngineVerdict != "UNVERIFIED" {
			t.Fatalf("verdict = %q", r.EngineVerdict)
		}
		got := strings.Join(r.UnverifiedEntries, ",")
		want := "shipment_ship_flat_cascade,archive_item_single_artifact,stash_archive_non_destructive,checkpoint_schema_v1"
		if got != want {
			t.Errorf("unverified = %q, want %q", got, want)
		}
	})
	t.Run("unreleased build is wholly unverified", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.12.0-rc1", "x", "cli")
		if r.EngineVerdict != "UNVERIFIED" || len(r.UnverifiedEntries) != len(BacklogitEngineCompatibilityRegistry) {
			t.Fatalf("report = %+v", r)
		}
	})
	t.Run("empty version", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("", "", "cli")
		if r.EngineVerdict != "UNVERIFIED" {
			t.Fatalf("verdict = %q", r.EngineVerdict)
		}
	})
	t.Run("ToMap shape", func(t *testing.T) {
		m := EvaluateEngineRegistryCompatibility("1.10.2", "x", "cli").ToMap()
		if m["engine_verdict"] != "UNVERIFIED" || m["version"] != "1.10.2" {
			t.Errorf("ToMap = %v", m)
		}
		if u, ok := m["unverified_entries"].([]string); !ok || len(u) != 4 {
			t.Errorf("unverified_entries = %#v", m["unverified_entries"])
		}
	})
}

func TestEngineRegistryProbeBacklogitVersionCLI(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("version and commit", func(t *testing.T) {
		t.Setenv(engineProbeHelperEnv, "json")
		v, c, lat, err := ProbeBacklogitVersionCLI(self, 10*time.Second)
		if err != nil || v != "1.12.0" || c != "718e710" {
			t.Fatalf("got (%q, %q, %v, %v)", v, c, lat, err)
		}
		if lat <= 0 {
			t.Errorf("latency = %v, want > 0", lat)
		}
	})
	t.Run("falls back to current", func(t *testing.T) {
		t.Setenv(engineProbeHelperEnv, "current-only")
		v, c, _, err := ProbeBacklogitVersionCLI(self, 10*time.Second)
		if err != nil || v != "v1.11.7" || c != "131577c" {
			t.Fatalf("got (%q, %q, %v)", v, c, err)
		}
	})
	for _, mode := range []string{"badjson", "noversion", "fail"} {
		t.Run("error "+mode, func(t *testing.T) {
			t.Setenv(engineProbeHelperEnv, mode)
			if _, _, _, err := ProbeBacklogitVersionCLI(self, 10*time.Second); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	t.Run("timeout", func(t *testing.T) {
		t.Setenv(engineProbeHelperEnv, "sleep")
		start := time.Now()
		if _, _, _, err := ProbeBacklogitVersionCLI(self, 300*time.Millisecond); err == nil {
			t.Fatal("expected timeout error")
		}
		if time.Since(start) > 20*time.Second {
			t.Errorf("probe did not honor timeout")
		}
	})
	t.Run("missing binary", func(t *testing.T) {
		if _, _, _, err := ProbeBacklogitVersionCLI("definitely-not-a-real-backlogit-binary", time.Second); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("empty path", func(t *testing.T) {
		if _, _, _, err := ProbeBacklogitVersionCLI("", time.Second); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestEngineRegistryProbeFuncIsInjectable(t *testing.T) {
	orig := ProbeBacklogitVersionFunc
	t.Cleanup(func() { ProbeBacklogitVersionFunc = orig })
	ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		return "1.12.0", "718e710", time.Millisecond, nil
	}
	v, c, _, err := ProbeBacklogitVersionFunc("backlogit", time.Second)
	if err != nil || v != "1.12.0" || c != "718e710" {
		t.Fatalf("stub not honored: %q %q %v", v, c, err)
	}
}
