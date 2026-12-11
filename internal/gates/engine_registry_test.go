package gates

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const engineProbeHelperEnv = "GSD_ENGINE_PROBE_HELPER"

func engineRegistryTestCommand(t *testing.T, timeout time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	return cmd, cancel
}

// TestMain lets the test binary double as a fake backlogit executable so the
// CLI probe is exercised without requiring a real backlogit install.
func TestMain(m *testing.M) {
	switch os.Getenv(engineProbeHelperEnv) {
	case "":
		os.Exit(m.Run())
	case "workspace-discovery":
		// Exercise normal CLI discovery without the test-only baseline guard.
		flag.CommandLine = flag.NewFlagSet("engine-discovery", flag.ContinueOnError)
		cascade, _ := LoadWorkspaceEngineCompatibility("")
		if err := json.NewEncoder(os.Stdout).Encode(struct {
			Root    string
			Cascade []string
		}{engineCompatibilityRoot(""), cascade}); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	case "json":
		fmt.Println(`{"version":"1.13.0","current":"1.13.0","commit":"5d47e8d"}`)
		fmt.Fprintln(os.Stderr, "args:", strings.Join(os.Args[1:], " "))
		os.Exit(0)
	case "without-caller-token":
		if _, present := os.LookupEnv("GITHUB_TOKEN"); present {
			fmt.Fprintln(os.Stderr, "unexpected caller token in probe environment")
			os.Exit(3)
		}
		fmt.Println(`{"version":"1.13.0","commit":"5d47e8d"}`)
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
	root := t.TempDir()
	cases := []struct {
		name            string
		probe, expected string
		version         string
		wantVerdict     string
		wantMinor       string
	}{
		{"released 1.13.0", "cli", "cli", "1.13.0", "VERIFIED", "1.13"},
		{"v-prefixed 1.13.2", "cli", "cli", "v1.13.2", "VERIFIED", "1.13"},
		{"mcp surface match", "mcp", "mcp", "1.13.3", "VERIFIED", "1.13"},
		{"older 1.10.1", "cli", "cli", "1.10.1", "UNVERIFIED", "1.10"},
		{"older 1.11.0", "cli", "cli", "1.11.0", "UNVERIFIED", "1.11"},
		{"older 1.12.0", "cli", "cli", "1.12.0", "UNVERIFIED", "1.12"},
		{"newer 1.14.0", "cli", "cli", "1.14.0", "VERIFIED", "1.14"},
		{"newer 1.15.0", "cli", "cli", "1.15.0", "VERIFIED", "1.15"},
		{"new major 2.0.0", "cli", "cli", "2.0.0", "UNVERIFIED", "2.0"},
		{"prerelease rc", "cli", "cli", "1.13.0-rc1", "UNVERIFIED", ""},
		{"newer prerelease rc", "cli", "cli", "1.14.0-rc1", "UNVERIFIED", ""},
		{"dirty build", "cli", "cli", "1.13.0+dirty", "UNVERIFIED", ""},
		{"pseudo version", "cli", "cli", "v1.13.0-829-ga623b0af", "UNVERIFIED", ""},
		{"surface mismatch", "mcp", "cli", "1.13.0", "UNVERIFIED", "1.13"},
		{"empty probe surface", "", "", "1.13.0", "UNVERIFIED", "1.13"},
		{"empty version", "cli", "cli", "", "UNVERIFIED", ""},
		{"whitespace version", "cli", "cli", " 1.13.0", "UNVERIFIED", ""},
		{"two-part version", "cli", "cli", "1.13", "UNVERIFIED", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := AssessCascadeEngineSemanticsForWorkspace(root, tc.probe, tc.expected, tc.version, "5d47e8d")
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
			if d.Version != tc.version || d.Commit != "5d47e8d" || d.ProbeSurface != tc.probe {
				t.Errorf("decision did not echo inputs: %+v", d)
			}
			if got := strings.Join(d.VerifiedMinorLines, ","); got != "1.13+" {
				t.Errorf("verified minor lines = %q", got)
			}
		})
	}
}

func TestEngineRegistryBuiltin113SameMajorFloor(t *testing.T) {
	const marker = "244.018-T:TestEngineRegistryBuiltin113SameMajorFloor (244.003-T:TestEngineRegistryBuiltin113SameMajorFloor)"
	if MinBacklogitVersion != "1.13.0" {
		t.Fatalf("%s: MinBacklogitVersion = %q", marker, MinBacklogitVersion)
	}
	if got := strings.Join(VerifiedCascadeEngineMinorLines, ","); got != "1.13+" {
		t.Fatalf("%s: VerifiedCascadeEngineMinorLines = %q", marker, got)
	}
	if got := len(BacklogitEngineCompatibilityRegistry); got != 6 {
		t.Fatalf("%s: registry has %d behaviors, want 6", marker, got)
	}
	var foundCascade bool
	for _, entry := range BacklogitEngineCompatibilityRegistry {
		if got := strings.Join(entry.VerifiedMinorLines, ","); got != "1.13+" {
			t.Fatalf("%s: %s verified lines = %q", marker, entry.ID, got)
		}
		if entry.ID == engineEntryShipFlatCascade {
			foundCascade = true
			if entry.EngineCommit != "5d47e8d" {
				t.Fatalf("%s: ship commit = %q", marker, entry.EngineCommit)
			}
		}
	}
	if !foundCascade {
		t.Fatalf("%s: registry has no flat cascade entry", marker)
	}
}

func TestEngineRegistrySameMajorFloorVerifiesNewer1xAndRejectsMajor2(t *testing.T) {
	const marker = "244.018-T:TestEngineRegistrySameMajorFloorVerifiesNewer1xAndRejectsMajor2"
	root := t.TempDir()
	cases := []struct{ version, want string }{
		{"1.14.0", EngineVerdictVerified},
		{"1.15.0", EngineVerdictVerified},
		{"2.0.0", EngineVerdictUnverified},
		{"1.14.0-rc1", EngineVerdictUnverified},
	}
	for _, tt := range cases {
		decision := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", tt.version, "test")
		if got := decision.EngineVerdict; got != tt.want {
			t.Fatalf("%s: version %s verdict = %q, want %q", marker, tt.version, got, tt.want)
		}
	}
}

func TestEngineRegistryDecisionToMap(t *testing.T) {
	m := AssessCascadeEngineSemantics("cli", "cli", "1.13.0", "5d47e8d").ToMap()
	for k, want := range map[string]any{
		"probe_surface":  "cli",
		"version":        "1.13.0",
		"commit":         "5d47e8d",
		"minor_line":     "1.13",
		"engine_verdict": "VERIFIED",
		"reason_code":    "ENGINE_SEMANTICS_VERIFIED",
	} {
		if m[k] != want {
			t.Errorf("ToMap[%q] = %v, want %v", k, m[k], want)
		}
	}
	if lines, ok := m["verified_minor_lines"].([]string); !ok || len(lines) != 1 || lines[0] != "1.13+" {
		t.Errorf("verified_minor_lines = %#v", m["verified_minor_lines"])
	}
}

func TestEngineRegistrySelectClosePath(t *testing.T) {
	verified := AssessCascadeEngineSemantics("cli", "cli", "1.13.0", "c")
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
		"shipment_ship_flat_cascade":    "1.13+",
		"shipment_claim_cascade":        "1.13+",
		"archive_item_single_artifact":  "1.13+",
		"archived_ids_transition_log":   "1.13+",
		"stash_archive_non_destructive": "1.13+",
		"checkpoint_schema_v1":          "1.13+",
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
	if got := strings.Join(VerifiedCascadeEngineMinorLines, ","); got != "1.13+" {
		t.Errorf("VerifiedCascadeEngineMinorLines = %q", got)
	}
}

func TestEngineRegistrySameMajorSpecsPreserveExactPins(t *testing.T) {
	const marker = "244.018-T:TestEngineRegistrySameMajorSpecsPreserveExactPins"
	root := engineLayerHarnessWorkspace(t, `backlog:
  verified_cascade_minor_lines: ["1.13"]
  verified_minor_lines: ["1.13"]
`)
	for _, version := range []string{"1.14.0", "1.15.0"} {
		if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", version, "test"); d.EngineVerdict != EngineVerdictUnverified {
			t.Fatalf("%s: exact pin authorized %s: %+v", marker, version, d)
		}
	}
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.13.9", "test"); d.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("%s: exact pin rejected matching minor: %+v", marker, d)
	}

	if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"), []byte(`backlog:
  verified_cascade_minor_lines: [">=1.14.0"]
  verified_minor_lines: [">=1.14.0"]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.14.0", "1.15.0"} {
		if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", version, "test"); d.EngineVerdict != EngineVerdictVerified {
			t.Fatalf("%s: >= floor rejected %s: %+v", marker, version, d)
		}
	}
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "2.0.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
		t.Fatalf("%s: >= floor crossed major boundary: %+v", marker, d)
	}
}

func TestEngineRegistryMinimumVersionLayerPrecedence(t *testing.T) {
	const marker = "244.018-T:TestEngineRegistryMinimumVersionLayerPrecedence"
	tests := []struct {
		name      string
		config    string
		wantDash  []string
		wantAll   []string
		verify    string
		notVerify string
	}{
		{
			name: "flat scalar minimums normalize to same-major floors",
			config: `backlog:
  min_cascade_version: "1.14.0"
  min_version: "1.14.0"
`,
			wantDash:  []string{">=1.14.0"},
			wantAll:   []string{">=1.14.0"},
			verify:    "1.15.0",
			notVerify: "1.13.9",
		},
		{
			name: "explicit empty sequences beat minimums",
			config: `backlog:
  verified_cascade_minor_lines: []
  min_cascade_version: "1.13.0"
  verified_minor_lines: []
  min_version: "1.13.0"
`,
			wantDash:  []string{},
			wantAll:   []string{},
			verify:    "",
			notVerify: "1.15.0",
		},
		{
			name: "explicit sequences beat invalid minimum scalars",
			config: `backlog:
  verified_cascade_minor_lines: ["1.13"]
  min_cascade_version: "1.13"
  verified_minor_lines: ["1.13"]
  min_version: "1.13"
`,
			wantDash:  []string{"1.13"},
			wantAll:   []string{"1.13"},
			verify:    "1.13.9",
			notVerify: "1.14.0",
		},
		{
			name: "aliased minimums normalize independently",
			config: `floor: &floor "1.14.0"
backlog:
  min_cascade_version: *floor
  min_version: "1.15.0"
  behaviors:
    archive_item_single_artifact:
      min_version: *floor
`,
			wantDash:  []string{">=1.14.0"},
			wantAll:   []string{">=1.15.0"},
			verify:    "1.15.0",
			notVerify: "1.14.0",
		},
		{
			name: "behavior scalar minimum is isolated",
			config: `backlog:
  min_version: "1.14.0"
  behaviors:
    archive_item_single_artifact:
      min_version: "1.13.0"
`,
			wantDash:  []string{"1.13+"},
			wantAll:   []string{">=1.14.0"},
			verify:    "1.14.0",
			notVerify: "1.13.9",
		},
		{
			name: "behavior empty sequence beats its minimum",
			config: `backlog:
  min_version: "1.13.0"
  behaviors:
    archive_item_single_artifact:
      verified_minor_lines: []
      min_version: "1.13.0"
`,
			wantDash:  []string{"1.13+"},
			wantAll:   []string{">=1.13.0"},
			verify:    "",
			notVerify: "1.15.0",
		},
		{
			name: "invalid minimum discards the entire layer",
			config: `backlog:
  min_cascade_version: "1.14.0"
  min_version: "1.14"
`,
			wantDash:  []string{"1.13+"},
			wantAll:   []string{"1.13+"},
			verify:    "1.13.9",
			notVerify: "2.0.0",
		},
	}
	// Report unapplied minimums at the top level, where the canonical RED
	// runner can distinguish the task marker from a subtest-only failure.
	root := engineLayerHarnessWorkspace(t, tests[0].config)
	cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
	if !reflect.DeepEqual(cascade, tests[0].wantDash) ||
		!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], tests[0].wantAll) {
		t.Fatalf("%s: decoded cascade=%v all=%v, want %v %v",
			marker, cascade, behaviors[engineEntryShipFlatCascade], tests[0].wantDash, tests[0].wantAll)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := engineLayerHarnessWorkspace(t, tt.config)
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if !reflect.DeepEqual(cascade, tt.wantDash) ||
				!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], tt.wantAll) {
				t.Fatalf("decoded cascade=%v all=%v, want %v %v",
					cascade, behaviors[engineEntryShipFlatCascade], tt.wantDash, tt.wantAll)
			}
			switch tt.name {
			case "aliased minimums normalize independently":
				if !reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{">=1.14.0"}) ||
					!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{">=1.15.0"}) {
					t.Fatalf("aliased minimum leaked: %v", behaviors)
				}
			case "behavior scalar minimum is isolated":
				if !reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{">=1.13.0"}) ||
					!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{">=1.14.0"}) {
					t.Fatalf("behavior minimum leaked: %v", behaviors)
				}
			case "behavior empty sequence beats its minimum":
				if behaviors[engineEntryArchiveItem] == nil || len(behaviors[engineEntryArchiveItem]) != 0 {
					t.Fatalf("empty behavior sequence lost precedence: %v", behaviors[engineEntryArchiveItem])
				}
			}
			if tt.verify != "" && AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", tt.verify, "test").EngineVerdict != EngineVerdictVerified {
				t.Fatalf("%s should verify", tt.verify)
			}
			if tt.notVerify != "" && AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", tt.notVerify, "test").EngineVerdict != EngineVerdictUnverified {
				t.Fatalf("%s should be unverified", tt.notVerify)
			}
		})
	}
}

func TestEngineRegistryRejectsInvalidMinimumVersionsAtomically(t *testing.T) {
	for _, invalid := range []string{"1.13", "v1.13.0", "1.13.0-rc1", "1.13.0+dirty", "1.13.0-1-gabc"} {
		t.Run(invalid, func(t *testing.T) {
			root := engineLayerHarnessWorkspace(t, fmt.Sprintf(`backlog:
  verified_cascade_minor_lines: ["1.15"]
  min_version: %q
`, invalid))
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if !reflect.DeepEqual(cascade, VerifiedCascadeEngineMinorLines) ||
				!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{"1.13+"}) {
				t.Fatalf("invalid minimum partially applied: %v %v", cascade, behaviors)
			}
		})
	}
}

func TestEngineRegistryInvalidNestedMinimumPreservesFlatLayer(t *testing.T) {
	root := engineLayerHarnessWorkspace(t, `backlog:
  min_cascade_version: "1.14.0"
  min_version: "1.14.0"
  engine_compatibility:
    min_cascade_version: "1.15.0-rc1"
`)
	cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
	if !reflect.DeepEqual(cascade, []string{">=1.14.0"}) ||
		!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{">=1.14.0"}) {
		t.Fatalf("invalid nested minimum changed flat layer: %v %v", cascade, behaviors)
	}
}

func TestEngineRegistryEvaluateCompatibility(t *testing.T) {
	// Legacy wrappers discover the workspace; pin this defaults test to an
	// empty workspace so repository YAML cannot change its expectations.
	t.Setenv("GSD_WORKSPACE", t.TempDir())
	t.Run("all verified on 1.13.0", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.13.0", "5d47e8d", "cli")
		if r.EngineVerdict != "VERIFIED" || len(r.UnverifiedEntries) != 0 {
			t.Fatalf("report = %+v", r)
		}
		if len(r.Entries) != len(BacklogitEngineCompatibilityRegistry) {
			t.Errorf("entries = %d", len(r.Entries))
		}
		if r.Version != "1.13.0" || r.Commit != "5d47e8d" || r.MinorLine != "1.13" {
			t.Errorf("report did not carry probe facts: %+v", r)
		}
	})
	t.Run("older 1.12.0 is unverified across all entries", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.12.0", "x", "cli")
		if r.EngineVerdict != "UNVERIFIED" {
			t.Fatalf("verdict = %q", r.EngineVerdict)
		}
		got := strings.Join(r.UnverifiedEntries, ",")
		want := "shipment_ship_flat_cascade,shipment_claim_cascade,archive_item_single_artifact,archived_ids_transition_log,stash_archive_non_destructive,checkpoint_schema_v1"
		if got != want {
			t.Errorf("unverified = %q, want %q", got, want)
		}
	})
	t.Run("unreleased build is wholly unverified", func(t *testing.T) {
		r := EvaluateEngineRegistryCompatibility("1.13.0-rc1", "x", "cli")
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
		m := EvaluateEngineRegistryCompatibility("1.12.0", "x", "cli").ToMap()
		if m["engine_verdict"] != "UNVERIFIED" || m["version"] != "1.12.0" {
			t.Errorf("ToMap = %v", m)
		}
		if u, ok := m["unverified_entries"].([]string); !ok || len(u) != len(BacklogitEngineCompatibilityRegistry) {
			t.Errorf("unverified_entries = %#v", m["unverified_entries"])
		}
	})
}

func TestEngineRegistry_YAMLConfigDecouplesAcceptedVersions(t *testing.T) {
	if d := AssessCascadeEngineSemanticsForWorkspace(version.Home(), "cli", "cli", "1.13.0", "5d47e8d"); d.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("repository YAML cascade declaration not honored: %+v", d)
	}
	if r := EvaluateEngineRegistryCompatibilityForWorkspace(version.Home(), "1.13.0", "5d47e8d", "cli"); r.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("repository YAML behavior declaration not honored: %+v", r)
	}
	root := t.TempDir()
	dir := filepath.Join(root, ".gsd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := `backlog:
  verified_cascade_minor_lines: ["1.11", "1.12", "1.13", "1.14"]
  verified_minor_lines: ["1.10", "1.11", "1.12", "1.13", "1.14"]
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
	if !reflect.DeepEqual(cascade, []string{"1.11", "1.12", "1.13", "1.14"}) ||
		!containsString(behaviors[engineEntryShipFlatCascade], "1.14") {
		t.Fatalf("U4:TestEngineRegistry_YAMLConfigDecouplesAcceptedVersions: loader stub/unresolved YAML: %v %v", cascade, behaviors)
	}
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.14.0", "configured"); d.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("YAML cascade override not honored: %+v", d)
	}
	if r := EvaluateEngineRegistryCompatibilityForWorkspace(root, "1.14.0", "configured", "cli"); r.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("YAML behavior override not honored: %+v", r)
	}
	t.Setenv("GSD_WORKSPACE", root)
	if d := AssessCascadeEngineSemantics("cli", "cli", "1.14.0", "configured"); d.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("legacy cascade wrapper did not discover workspace: %+v", d)
	}
	if r := EvaluateEngineRegistryCompatibility("1.14.0", "configured", "cli"); r.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("legacy registry wrapper did not discover workspace: %+v", r)
	}
}

func TestEngineRegistryWorkspaceLayers(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".gsd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.yaml", `backlog:
  verified_cascade_minor_lines: ["1.14"]
  verified_minor_lines: ["1.14"]
  engine_compatibility:
    verified_cascade_minor_lines: ["1.15"]
    verified_minor_lines: ["1.15"]
    behaviors:
      archive_item_single_artifact: ["1.16"]
`)
	cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
	if !reflect.DeepEqual(cascade, []string{"1.15"}) ||
		!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{"1.15"}) ||
		!reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{"1.16"}) {
		t.Fatalf("nested overrides: %v %v", cascade, behaviors)
	}
	write("backlog-registry.yaml", `engine_compatibility:
  verified_cascade_minor_lines: ["1.16"]
  verified_minor_lines: ["1.16"]
  behaviors:
    shipment_ship_flat_cascade:
      verified_minor_lines: []
`)
	d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.16.0", "test")
	if d.EngineVerdict != EngineVerdictUnverified || !reflect.DeepEqual(d.VerifiedMinorLines, []string{"1.16"}) {
		t.Fatalf("explicit empty behavior must block cascade: %+v", d)
	}
	r := EvaluateEngineRegistryCompatibilityForWorkspace(root, "1.16.0", "test", "cli")
	if !reflect.DeepEqual(r.UnverifiedEntries, []string{engineEntryShipFlatCascade}) {
		t.Fatalf("registry-specific restriction not honored: %+v", r)
	}
	write("backlog-registry.yaml", `engine_compatibility:
  verified_cascade_minor_lines: []
  behaviors:
    shipment_ship_flat_cascade: ["1.16"]
`)
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.16.0", "test"); d.EngineVerdict != EngineVerdictUnverified || len(d.VerifiedMinorLines) != 0 {
		t.Fatalf("explicit empty cascade list must block: %+v", d)
	}
	write("config.yaml", "backlog: [malformed")
	write("backlog-registry.yaml", "engine_compatibility: [malformed")
	cascade, behaviors = LoadWorkspaceEngineCompatibility(root)
	if !reflect.DeepEqual(cascade, VerifiedCascadeEngineMinorLines) || !reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{"1.13+"}) {
		t.Fatalf("malformed files must retain defaults: %v %v", cascade, behaviors)
	}
	cascade[0] = "changed"
	behaviors[engineEntryArchiveItem][0] = "changed"
	cascade, behaviors = LoadWorkspaceEngineCompatibility(root)
	if cascade[0] != "1.13+" || behaviors[engineEntryArchiveItem][0] != "1.13+" {
		t.Fatal("returned lists alias shared state")
	}
}

func TestEngineRegistryMergedLayers(t *testing.T) {
	tests := []struct {
		name, config, registry string
		cascade, ship, archive []string
	}{
		{
			name: "flat inherited restrictions",
			config: `defaults: &defaults
  verified_cascade_minor_lines: []
  verified_minor_lines: ["1.11"]
backlog:
  <<: *defaults
`,
			cascade: []string{}, ship: []string{"1.11"}, archive: []string{"1.11"},
		},
		{
			name: "nested layer inherited by backlog",
			config: `defaults: &defaults
  engine_compatibility:
    verified_cascade_minor_lines: []
    behaviors:
      shipment_ship_flat_cascade: []
backlog:
  <<: *defaults
  verified_minor_lines: ["1.14"]
`,
			cascade: []string{}, ship: []string{}, archive: []string{"1.14"},
		},
		{
			name: "registry merge sequence and explicit override",
			config: `backlog:
  verified_cascade_minor_lines: ["1.14"]
  verified_minor_lines: ["1.14"]
`,
			registry: `first: &first
  verified_cascade_minor_lines: []
  verified_minor_lines: ["1.11"]
  behaviors:
    shipment_ship_flat_cascade: []
second: &second
  verified_minor_lines: ["1.12"]
engine_compatibility:
  <<: [*first, *second]
  verified_minor_lines: ["1.13"]
`,
			cascade: []string{}, ship: []string{}, archive: []string{"1.13"},
		},
		{
			name: "first merged mapping takes precedence",
			registry: `first: &first
  verified_minor_lines: ["1.11"]
second: &second
  verified_minor_lines: ["1.12"]
engine_compatibility:
  <<: [*first, *second]
`,
			cascade: []string{"1.13+"}, ship: []string{"1.11"}, archive: []string{"1.11"},
		},
		{
			name: "merge within behaviors and behavior mapping",
			registry: `behavior: &behavior
  verified_minor_lines: []
behaviors: &behaviors
  shipment_ship_flat_cascade:
    <<: *behavior
engine_compatibility:
  verified_minor_lines: ["1.14"]
  behaviors:
    <<: *behaviors
`,
			cascade: []string{"1.13+"}, ship: []string{}, archive: []string{"1.14"},
		},
		{
			name: "explicit null overrides merged field and inherits previous layer",
			config: `defaults: &defaults
  verified_cascade_minor_lines: []
  verified_minor_lines: []
backlog:
  verified_cascade_minor_lines: ["1.14"]
  verified_minor_lines: ["1.14"]
  engine_compatibility:
    <<: *defaults
    verified_cascade_minor_lines: null
    verified_minor_lines: null
`,
			cascade: []string{"1.14"}, ship: []string{"1.14"}, archive: []string{"1.14"},
		},
		{
			name: "malformed inherited field rejects only its layer",
			config: `defaults: &defaults
  verified_cascade_minor_lines: ["1.14"]
  verified_minor_lines: invalid
backlog:
  <<: *defaults
  engine_compatibility:
    verified_cascade_minor_lines: []
`,
			cascade: []string{}, ship: []string{"1.13+"}, archive: []string{"1.13+"},
		},
		{
			name: "malformed merged nested layer preserves flat",
			config: `defaults: &defaults
  verified_cascade_minor_lines: ["1.14"]
  behaviors: invalid
backlog:
  verified_cascade_minor_lines: []
  verified_minor_lines: ["1.11"]
  engine_compatibility:
    <<: *defaults
`,
			cascade: []string{}, ship: []string{"1.11"}, archive: []string{"1.11"},
		},
		{
			name: "duplicate malformed flat field preserves nested",
			config: `backlog:
  verified_minor_lines: ["1.14"]
  verified_minor_lines: ["1.15"]
  engine_compatibility:
    verified_cascade_minor_lines: []
`,
			cascade: []string{}, ship: []string{"1.13+"}, archive: []string{"1.13+"},
		},
		{
			name: "duplicate unrelated field does not invalidate flat",
			config: `backlog:
  unrelated: first
  unrelated: second
  verified_cascade_minor_lines: []
`,
			cascade: []string{}, ship: []string{"1.13+"}, archive: []string{"1.13+"},
		},
		{
			name: "cyclic flat merge preserves explicit nested layer",
			config: `cycle: &cycle
  <<: *cycle
backlog:
  <<: *cycle
  engine_compatibility:
    verified_cascade_minor_lines: []
`,
			cascade: []string{}, ship: []string{"1.13+"}, archive: []string{"1.13+"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := engineLayerHarnessWorkspace(t, tt.config)
			if tt.registry != "" {
				if err := os.WriteFile(filepath.Join(root, ".gsd", "backlog-registry.yaml"), []byte(tt.registry), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if !reflect.DeepEqual(cascade, tt.cascade) ||
				!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], tt.ship) ||
				!reflect.DeepEqual(behaviors[engineEntryArchiveItem], tt.archive) {
				t.Fatalf("got cascade=%v ship=%v archive=%v; want %v %v %v",
					cascade, behaviors[engineEntryShipFlatCascade], behaviors[engineEntryArchiveItem],
					tt.cascade, tt.ship, tt.archive)
			}
			if len(tt.cascade) == 0 && len(tt.ship) == 0 {
				if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.12.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
					t.Fatalf("merged restrictions must block verification: %+v", d)
				}
			}
		})
	}
}

var engineLayerHarnessMarkers = map[string]bool{}

func decodeEngineLayerHarness(t *testing.T, node *yaml.Node) (engineCompatibilityYAML, bool) {
	t.Helper()
	marker := "231.001-T:" + t.Name()
	if engineLayerHarnessMarkers[marker] {
		t.Fatalf("duplicate harness marker %q", marker)
	}
	engineLayerHarnessMarkers[marker] = true
	node.HeadComment = marker
	defer func() {
		if got := recover(); got != nil {
			if got != marker {
				t.Fatalf("wrong stub panic: %v; want %s", got, marker)
			}
			t.Fatalf("unimplemented production stub: %s", got)
		}
	}()
	return decodeEngineCompatibilityLayer(node)
}

func engineLayerHarnessNode(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Content[0]
}

func engineLayerHarnessWorkspace(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".gsd")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestEngineRegistry_MalformedNestedBlockPreservesValidFlatRestriction(t *testing.T) {
	engineLayerHarnessMarkers = map[string]bool{}
	for _, tc := range []struct{ name, nested string }{
		{"scalar", `"invalid"`},
		{"sequence", `["invalid"]`},
		{"all_scalar", `{verified_minor_lines: 42}`},
		{"cascade_mapping", `{verified_cascade_minor_lines: {bad: 1}}`},
		{"behaviors_scalar", `{behaviors: bad}`},
		{"behavior_malformed", `{behaviors: {shipment_ship_flat_cascade: {verified_minor_lines: bad}}}`},
		{"behaviors_cycle", `{behaviors: &cycle {shipment_ship_flat_cascade: *cycle}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := decodeEngineLayerHarness(t, engineLayerHarnessNode(t, tc.nested)); ok {
				t.Fatal("malformed nested layer accepted")
			}
			root := engineLayerHarnessWorkspace(t, "backlog:\n  verified_cascade_minor_lines: []\n  verified_minor_lines: [\"1.11\"]\n  engine_compatibility: "+tc.nested+"\n")
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if len(cascade) != 0 || !reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{"1.11"}) ||
				!reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{"1.11"}) {
				t.Fatalf("flat restrictions lost: cascade=%v behaviors=%v", cascade, behaviors)
			}
			if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.12.0", "test"); d.EngineVerdict != EngineVerdictUnverified || len(d.VerifiedMinorLines) != 0 {
				t.Fatalf("cascade restriction lost: %+v", d)
			}
			if r := EvaluateEngineRegistryCompatibilityForWorkspace(root, "1.12.0", "test", "cli"); r.EngineVerdict != EngineVerdictUnverified || len(r.UnverifiedEntries) != len(BacklogitEngineCompatibilityRegistry) {
				t.Fatalf("behavior restriction lost: %+v", r)
			}
		})
	}
}

func TestEngineRegistry_DuplicateNestedLayerPreservesFlatRestriction(t *testing.T) {
	root := engineLayerHarnessWorkspace(t, `backlog:
  verified_cascade_minor_lines: []
  engine_compatibility:
    verified_cascade_minor_lines: ["1.12"]
  engine_compatibility:
    verified_cascade_minor_lines: ["1.11"]
`)
	cascade, _ := LoadWorkspaceEngineCompatibility(root)
	if len(cascade) != 0 {
		t.Fatalf("duplicate nested layer must not override flat restriction: %v", cascade)
	}
}

func TestEngineRegistry_MalformedFlatFieldPreservesValidNestedLayer(t *testing.T) {
	engineLayerHarnessMarkers = map[string]bool{}
	for _, tc := range []struct{ name, flat string }{
		{"cascade_scalar", "verified_cascade_minor_lines: bad\n  verified_minor_lines: [\"1.14\"]"},
		{"all_mapping", "verified_cascade_minor_lines: [\"1.14\"]\n  verified_minor_lines: {bad: 1}"},
		{"behaviors_scalar", "verified_minor_lines: [\"1.14\"]\n  behaviors: bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := decodeEngineLayerHarness(t, engineLayerHarnessNode(t, strings.ReplaceAll(tc.flat, "\n  ", "\n"))); ok {
				t.Fatal("malformed flat layer accepted")
			}
			root := engineLayerHarnessWorkspace(t, "backlog:\n  "+tc.flat+"\n  engine_compatibility:\n    verified_cascade_minor_lines: [\"1.11\"]\n")
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if !reflect.DeepEqual(cascade, []string{"1.11"}) ||
				!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{"1.13+"}) ||
				!reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{"1.13+"}) {
				t.Fatalf("malformed flat layer was not rejected atomically: %v %v", cascade, behaviors)
			}
			if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.12.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
				t.Fatalf("nested cascade restriction lost: %+v", d)
			}
			if r := EvaluateEngineRegistryCompatibilityForWorkspace(root, "1.12.0", "test", "cli"); r.EngineVerdict != EngineVerdictUnverified {
				t.Fatalf("malformed flat behavior restriction applied: %+v", r)
			}
		})
	}
}

func TestEngineRegistry_DecodeLayerAliases(t *testing.T) {
	engineLayerHarnessMarkers = map[string]bool{}
	for _, field := range []string{"root", "verified_cascade_minor_lines", "verified_minor_lines", "behaviors"} {
		for _, cyclic := range []bool{false, true} {
			name := field + "_valid"
			if cyclic {
				name = field + "_cycle"
			}
			t.Run(name, func(t *testing.T) {
				target := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				if field == "verified_cascade_minor_lines" || field == "verified_minor_lines" {
					target = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
				}
				alias := &yaml.Node{Kind: yaml.AliasNode, Alias: target}
				if cyclic {
					alias.Alias = alias
				}
				node := alias
				if field != "root" {
					node = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
						{Kind: yaml.ScalarNode, Tag: "!!str", Value: field}, alias,
					}}
				}
				if _, ok := decodeEngineLayerHarness(t, node); ok == cyclic {
					t.Fatalf("alias layer accepted=%t, want %t", ok, !cyclic)
				}
			})
		}
	}
}

func TestEngineRegistry_DecodeLayerSharedAliasGraph(t *testing.T) {
	t.Run("large acyclic graph", func(t *testing.T) {
		node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "leaf"}
		for i := 0; i < 32; i++ {
			node = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{
				{Kind: yaml.AliasNode, Alias: node},
				{Kind: yaml.AliasNode, Alias: node},
			}}
		}
		layer := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "behaviors"}, node,
		}}
		if _, ok := decodeEngineCompatibilityLayer(layer); ok {
			t.Fatal("sequence-valued behaviors must be rejected")
		}
	})

	t.Run("shared graph with back edge", func(t *testing.T) {
		shared := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "leaf"}
		root := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		root.Content = []*yaml.Node{
			{Kind: yaml.AliasNode, Alias: shared},
			{Kind: yaml.SequenceNode, Content: []*yaml.Node{
				{Kind: yaml.AliasNode, Alias: shared},
				{Kind: yaml.AliasNode, Alias: root},
			}},
		}
		layer := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "verified_minor_lines"}, root,
		}}
		if _, ok := decodeEngineCompatibilityLayer(layer); ok {
			t.Fatal("cyclic alias graph must be rejected")
		}
	})

	t.Run("valid shared aliases", func(t *testing.T) {
		layer := engineLayerHarnessNode(t, "verified_minor_lines: [&line '1.11', *line]\n")
		got, ok := decodeEngineCompatibilityLayer(layer)
		if !ok || !reflect.DeepEqual(got.All, []string{"1.11", "1.11"}) {
			t.Fatalf("shared aliases: got %v, accepted=%t", got.All, ok)
		}
	})
}

func TestEngineRegistryWorkspaceDiscovery(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".gsd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("backlog:\n  verified_cascade_minor_lines: [\"1.14\"]\n  verified_minor_lines: [\"1.14\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "nested")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_WORKSPACE", "")
	t.Chdir(child)
	if got := engineCompatibilityRoot(""); got != "" {
		t.Fatalf("unbound test caller discovered workspace %q", got)
	}
	if d := AssessCascadeEngineSemantics("cli", "cli", "1.14.0", "test"); d.EngineVerdict != EngineVerdictVerified || !reflect.DeepEqual(d.VerifiedMinorLines, []string{"1.13+"}) {
		t.Fatalf("unbound test caller must retain built-in baseline: %+v", d)
	}
	t.Setenv("GSD_WORKSPACE", root)
	if d := AssessCascadeEngineSemantics("cli", "cli", "1.14.0", "test"); d.EngineVerdict != EngineVerdictVerified {
		t.Fatalf("explicit environment binding not honored: %+v", d)
	}
	t.Setenv("GSD_WORKSPACE", t.TempDir())
	if d := AssessCascadeEngineSemantics("cli", "cli", "2.0.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
		t.Fatalf("environment binding must not fall through to cwd: %+v", d)
	}
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.14.0-rc1", "test"); d.EngineVerdict != EngineVerdictUnverified {
		t.Fatalf("configured minor line must not authorize prerelease: %+v", d)
	}
	if d := AssessCascadeEngineSemanticsForWorkspace(root, "mcp", "cli", "1.14.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
		t.Fatalf("configured minor line must not authorize surface mismatch: %+v", d)
	}
}

func TestEngineRegistryRegistryOnlyDiscovery(t *testing.T) {
	t.Setenv("GSD_WORKSPACE", "")
	for _, nested := range []bool{false, true} {
		t.Run(fmt.Sprintf("nested=%t", nested), func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".gsd", "backlog-registry.yaml"),
				[]byte("engine_compatibility:\n  verified_cascade_minor_lines: []\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cwd := root
			if nested {
				cwd = filepath.Join(root, "nested", "child")
				if err := os.MkdirAll(cwd, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd, cancel := engineRegistryTestCommand(t, 30*time.Second, self)
			defer cancel()
			cmd.Dir = cwd
			cmd.Env = append(os.Environ(), engineProbeHelperEnv+"=workspace-discovery")
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Root    string
				Cascade []string
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("decode discovery: %v: %s", err, out)
			}
			if got.Root != root || got.Cascade == nil || len(got.Cascade) != 0 {
				t.Fatalf("registry-only workspace restriction ignored: %+v; want root %q and empty cascade", got, root)
			}
		})
	}
}

func TestEngineRegistryBehaviorAliases(t *testing.T) {
	for _, value := range []string{"[]", "[\"1.14\"]", "{verified_minor_lines: []}", "{verified_minor_lines: [\"1.14\"]}"} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".gsd")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			write := func(aliased bool) map[string][]string {
				t.Helper()
				target := value
				if aliased {
					target = "*restriction"
				}
				text := fmt.Sprintf("engine_compatibility:\n  behaviors:\n    checkpoint_schema_v1: &restriction %s\n    shipment_ship_flat_cascade: %s\n", value, target)
				if err := os.WriteFile(filepath.Join(dir, "backlog-registry.yaml"), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				_, behaviors := LoadWorkspaceEngineCompatibility(root)
				return behaviors
			}
			literal, aliased := write(false), write(true)
			if !reflect.DeepEqual(literal, aliased) {
				t.Fatalf("alias differs from literal: literal=%v alias=%v", literal, aliased)
			}
			if containsString(aliased[engineEntryShipFlatCascade], "1.13+") {
				t.Fatal("explicit alias restriction retained previously allowed line")
			}
		})
	}
}

func TestEngineRegistryMalformedBehaviorLayerIsAtomic(t *testing.T) {
	for _, value := range []string{
		"{verified_minor_lines: disabled}",
		"disabled",
		"[{bad: value}]",
	} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".gsd")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			text := fmt.Sprintf("engine_compatibility:\n  verified_cascade_minor_lines: [\"1.14\"]\n  verified_minor_lines: [\"1.14\"]\n  behaviors:\n    shipment_ship_flat_cascade: %s\n", value)
			if err := os.WriteFile(filepath.Join(dir, "backlog-registry.yaml"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			cascade, behaviors := LoadWorkspaceEngineCompatibility(root)
			if !reflect.DeepEqual(cascade, VerifiedCascadeEngineMinorLines) ||
				!reflect.DeepEqual(behaviors[engineEntryShipFlatCascade], []string{"1.13+"}) ||
				!reflect.DeepEqual(behaviors[engineEntryArchiveItem], []string{"1.13+"}) {
				t.Fatalf("malformed layer applied partially: %v %v", cascade, behaviors)
			}
			if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.14.0", "test"); d.EngineVerdict != EngineVerdictVerified {
				t.Fatalf("malformed layer authorized cascade: %+v", d)
			}
		})
	}
	for _, value := range []string{"null", "{}", "{verified_minor_lines: null}"} {
		t.Run("inherit "+value, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".gsd")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			text := fmt.Sprintf("engine_compatibility:\n  verified_cascade_minor_lines: [\"1.14\"]\n  verified_minor_lines: [\"1.14\"]\n  behaviors:\n    shipment_ship_flat_cascade: %s\n", value)
			if err := os.WriteFile(filepath.Join(dir, "backlog-registry.yaml"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "1.14.0", "test"); d.EngineVerdict != EngineVerdictVerified {
				t.Fatalf("absent/null override must inherit: %+v", d)
			}
		})
	}
}

func TestEngineRegistryRejectsUnsafeYAML(t *testing.T) {
	const declaration = "backlog:\n  verified_cascade_minor_lines: [\"2.0\"]\n  verified_minor_lines: [\"2.0\"]\nengine_compatibility:\n  verified_cascade_minor_lines: [\"2.0\"]\n  verified_minor_lines: [\"2.0\"]\n"
	assertBaseline := func(t *testing.T, root string) {
		t.Helper()
		if d := AssessCascadeEngineSemanticsForWorkspace(root, "cli", "cli", "2.0.0", "test"); d.EngineVerdict != EngineVerdictUnverified {
			t.Fatalf("unsafe YAML authorized engine: %+v", d)
		}
	}
	for _, name := range []string{"config.yaml", "backlog-registry.yaml"} {
		t.Run(name+" symlink", func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(outside, name)
			if err := os.WriteFile(target, []byte(declaration), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(root, ".gsd", name)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			assertBaseline(t, root)
		})
		t.Run(name+" oversized", func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			data := declaration + "#" + strings.Repeat("x", 4<<20)
			if err := os.WriteFile(filepath.Join(root, ".gsd", name), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			assertBaseline(t, root)
		})
		t.Run(name+" nonregular", func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".gsd", name), 0o755); err != nil {
				t.Fatal(err)
			}
			assertBaseline(t, root)
		})
	}
	t.Run("symlinked parent", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "config.yaml"), []byte(declaration), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, ".gsd")); err != nil {
			t.Skipf("directory symlinks unavailable: %v", err)
		}
		assertBaseline(t, root)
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
		if err != nil || v != "1.13.0" || c != "5d47e8d" {
			t.Fatalf("got (%q, %q, %v, %v)", v, c, lat, err)
		}
		if lat <= 0 {
			t.Errorf("latency = %v, want > 0", lat)
		}
	})
	t.Run("strips caller token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "test-caller-token")
		t.Setenv(engineProbeHelperEnv, "without-caller-token")
		v, c, _, err := ProbeBacklogitVersionCLI(self, 10*time.Second)
		if err != nil || v != "1.13.0" || c != "5d47e8d" {
			t.Fatalf("probe with sanitized environment = (%q, %q, %v)", v, c, err)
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
		return "1.13.0", "5d47e8d", time.Millisecond, nil
	}
	v, c, _, err := ProbeBacklogitVersionFunc("backlogit", time.Second)
	if err != nil || v != "1.13.0" || c != "5d47e8d" {
		t.Fatalf("stub not honored: %q %q %v", v, c, err)
	}
}
