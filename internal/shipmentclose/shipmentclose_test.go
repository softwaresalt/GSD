package shipmentclose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

// TestMain keeps every test hermetic: no test may spawn a real backlogit binary for the engine probe.
func TestMain(m *testing.M) {
	orig := gates.ProbeBacklogitVersionFunc
	gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		return "1.13.0", "5d47e8d", 5 * time.Millisecond, nil
	}
	code := m.Run()
	gates.ProbeBacklogitVersionFunc = orig
	os.Exit(code)
}

type probeResult struct {
	version, commit string
	err             error
}

// stubProbe serves the given probe results in order (the last repeats) and returns a call counter.
func stubProbe(t *testing.T, results ...probeResult) *int {
	t.Helper()
	orig := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = orig })
	calls := 0
	gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		r := results[len(results)-1]
		if calls < len(results) {
			r = results[calls]
		}
		calls++
		return r.version, r.commit, 5 * time.Millisecond, r.err
	}
	return &calls
}

// stubShip replaces the ship subprocess seam, archiving the shipment like the real engine, and counts executions.
func stubShip(t *testing.T, qDir, aDir string) *int {
	t.Helper()
	orig := ExecuteShipSubprocessFunc
	t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
	execs := 0
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		execs++
		archivedShip := "---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
		_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte(archivedShip), 0o644)
		_ = os.Remove(filepath.Join(qDir, "050-S.md"))
		return 0, `{"status":"shipped"}`, "", false
	}
	return &execs
}

func engineProbeWorkspace(t *testing.T) (tmp, qDir, aDir string) {
	t.Helper()
	tmp = t.TempDir()
	qDir = filepath.Join(tmp, ".backlogit", "queue")
	aDir = filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)
	shipMD := "---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
	memMD := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "050-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(memMD), 0o644)
	return tmp, qDir, aDir
}

func TestClassifyOnlyRejectsUnreadableObservationDirectory(t *testing.T) {
	root := t.TempDir()
	queue := filepath.Join(root, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	ship := "---\nid: 050-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items: [050.001-T]\n---\n"
	if err := os.WriteFile(filepath.Join(queue, "050-S.md"), []byte(ship), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".backlogit", "archive"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
	out := RunClassifyOnly(root, "050-S", "050-F", strings.Repeat("b", 40), resolved, false)
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "observation") || out.EvidencePath != nil {
		t.Fatalf("unreadable observation directory must halt without evidence: %+v", out)
	}
}

func TestCascadeCloseRejectsUnreadableObservationDirectoryBeforeInvocation(t *testing.T) {
	root := t.TempDir()
	queue := filepath.Join(root, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	ship := "---\nid: 050-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items: [050.001-T]\n---\n"
	if err := os.WriteFile(filepath.Join(queue, "050-S.md"), []byte(ship), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, ".backlogit", "archive")
	if err := os.WriteFile(archive, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	execs := stubShip(t, queue, archive)
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
	out := RunCascadeClose(RunCascadeCloseOptions{Workspace: root, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60})
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "observation") || *execs != 0 {
		t.Fatalf("unreadable observation directory must halt before invocation: %+v, execs=%d", out, *execs)
	}
}

func TestShipmentClose_EngineProbeUsesTargetWorkspaceNotCallerEnv(t *testing.T) {
	const marker = "231.003-T:TestShipmentClose_EngineProbeUsesTargetWorkspaceNotCallerEnv"
	caller, target := t.TempDir(), t.TempDir()
	for _, entry := range []struct {
		root, line string
	}{{caller, "1.11"}, {target, "1.14"}} {
		dir := filepath.Join(entry.root, ".gsd")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		config := "backlog:\n  verified_cascade_minor_lines: [\"" + entry.line + "\"]\n  verified_minor_lines: [\"" + entry.line + "\"]\n"
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GSD_WORKSPACE", caller)
	stubProbe(t, probeResult{version: "1.14.0", commit: "abc1234"})
	decision, _, err := probeEngineSemantics(target, "unused")
	if err != nil || decision.EngineVerdict != gates.EngineVerdictVerified {
		t.Fatalf("%s: target workspace must authorize 1.14, got %+v err=%v", marker, decision, err)
	}
}

func TestBuildPreClose_SeparatesManifestMembersFromProtectedObservationSet(t *testing.T) {
	const marker = "231.003-T:TestBuildPreClose_SeparatesManifestMembersFromProtectedObservationSet"
	root := t.TempDir()
	queue := filepath.Join(root, "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"050-F":     "id: 050-F\nartifact_type: feature\nstatus: active\nchildren: [050.001-T, 050.002-T]\n",
		"050.001-T": "id: 050.001-T\nartifact_type: task\nstatus: done\nparent_id: 050-F\n",
		"050.002-T": "id: 050.002-T\nartifact_type: task\nstatus: queued\nparent_id: 050-F\n",
		"050.003-T": "id: 050.003-T\nartifact_type: task\nstatus: queued\nparent_id: 050-F\n",
		"100-DL":    "id: 100-DL\nartifact_type: deliberation\nstatus: queued\n",
	}
	for id, body := range files {
		if err := os.WriteFile(filepath.Join(queue, id+".md"), []byte("---\n"+body+"---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	parent := "050-F"
	class := gates.CascadeEligibilityResult{
		ShipmentID: "050-S", ManifestItemIDs: []string{"050.001-T"},
		Members: []gates.ShipmentMemberEntry{{ItemID: "050.001-T", ParentID: &parent}},
	}
	plan := gates.DispositionPlanResult{Entries: []gates.DeliberationDispositionEntry{{DeliberationID: "100-DL", Location: "queue"}}}
	engine := gates.EngineSemanticsDecision{EngineVerdict: gates.EngineVerdictUnverified}
	protected, err := captureProtectedObservationSnapshots(root, class, engine, plan)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, snap := range protected {
		ids = append(ids, snap.ItemID)
	}
	want := []string{"050-F", "050.002-T", "050.003-T", "100-DL"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("%s: protected IDs = %v, want %v", marker, ids, want)
	}
	members := gates.CaptureMemberSnapshots(root, class.ManifestItemIDs)
	pre := buildPreClose(class, gates.EngineSemanticsSimulation{}, engine, nil, 0, gates.ClosePathSelection{}, plan, members, nil, protected)
	if !reflect.DeepEqual(pre["manifest_members"], snapshotMaps(members)) ||
		!reflect.DeepEqual(pre["observation_set"], snapshotMaps(protected)) {
		t.Errorf("%s: manifest and observation snapshots must be recorded separately: %#v", marker, pre)
	}
}

func TestProtectedObservationSetIncludesSiblingDescendants(t *testing.T) {
	root := t.TempDir()
	queue := filepath.Join(root, "queue")
	archive := filepath.Join(root, "archive")
	for _, dir := range []string{queue, archive} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct{ dir, id, fields string }{
		{queue, "050-F", "children: [050.001-T, 050.002-T]\n"},
		{queue, "050.001-T", "parent_id: 050-F\n"},
		{queue, "050.002-T", "parent_id: 050-F\nchildren: [050.002.001-ST, 050-F]\n"},
		{archive, "050.002.001-ST", ""},
		{queue, "050.002.002-ST", "parent_id: 050.002-T\n"},
	} {
		content := "---\nid: " + item.id + "\nstatus: queued\n" + item.fields + "---\n"
		if err := os.WriteFile(filepath.Join(item.dir, item.id+".md"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	parent := "050-F"
	class := gates.CascadeEligibilityResult{
		ShipmentID: "050-S", ManifestItemIDs: []string{"050.001-T"},
		Members: []gates.ShipmentMemberEntry{{ItemID: "050.001-T", ParentID: &parent}},
	}
	var ids []string
	snapshots, err := captureProtectedObservationSnapshots(root, class, gates.EngineSemanticsDecision{}, gates.DispositionPlanResult{})
	if err != nil {
		t.Fatal(err)
	}
	for _, snap := range snapshots {
		ids = append(ids, snap.ItemID)
	}
	want := []string{"050-F", "050.002-T", "050.002.001-ST", "050.002.002-ST"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("protected IDs = %v, want %v", ids, want)
	}
}

func TestProtectedObservationSetIncludesUnlinkedHierarchySiblings(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"queue", "archive"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct{ dir, id, fields string }{
		{"queue", "050-F", "children: [050.004-T]\n"},
		{"queue", "050.001-T", ""},
		{"queue", "050.002-T", ""},
		{"archive", "050.003-T", "archived_status: shipped\n"},
		{"queue", "050.005-T", "id: duplicate\n"},
		{"queue", "050.006-T", ""},
		{"archive", "050.006-T", ""},
		{"queue", "050.009.001-T", ""},
		{"queue", "0500.007-T", ""},
		{"queue", "050.008-DL", ""},
	} {
		content := "---\nid: " + item.id + "\nstatus: queued\n" + item.fields + "---\n"
		if err := os.WriteFile(filepath.Join(root, item.dir, item.id+".md"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	class := gates.CascadeEligibilityResult{
		ShipmentID: "050-S", ManifestItemIDs: []string{"050.001-T"},
		Members: []gates.ShipmentMemberEntry{{ItemID: "050.001-T"}},
	}
	snapshots, err := captureProtectedObservationSnapshots(root, class, gates.EngineSemanticsDecision{}, gates.DispositionPlanResult{})
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, snap := range snapshots {
		got[snap.ItemID] = snap.Location
	}
	want := map[string]string{
		"050-F": "queue", "050.002-T": "queue", "050.003-T": "archive",
		"050.004-T": "missing", "050.005-T": "corrupt", "050.006-T": "corrupt",
		"050.009.001-T": "queue",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("protected locations = %v, want %v", got, want)
	}
}

func TestProtectedObservationSetSupportsAlphanumericAndManifestFeatures(t *testing.T) {
	root := t.TempDir()
	queue := filepath.Join(root, "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ABC-F", "ABC.001-T", "ABC.002-T"} {
		if err := os.WriteFile(filepath.Join(queue, id+".md"), []byte("---\nid: "+id+"\nstatus: queued\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	class := gates.CascadeEligibilityResult{
		ShipmentID: "123-S", ManifestItemIDs: []string{"ABC-F", "ABC.001-T"},
	}
	snapshots, err := captureProtectedObservationSnapshots(root, class, gates.EngineSemanticsDecision{}, gates.DispositionPlanResult{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 1 || snapshots[0].ItemID != "ABC.002-T" {
		t.Errorf("protected siblings = %+v, want only ABC.002-T", snapshots)
	}
}

func readEvidence(t *testing.T, out CascadeCloseOutcome) map[string]any {
	t.Helper()
	if out.EvidencePath == nil {
		t.Fatalf("expected an evidence path, got %+v", out)
	}
	raw, err := os.ReadFile(*out.EvidencePath)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func assertPreCloseContract(t *testing.T, rec map[string]any, classifier, engine, path string) {
	t.Helper()
	pre, _ := rec["pre_close"].(map[string]any)
	if pre == nil {
		t.Fatalf("pre_close missing: %+v", rec)
	}
	if pre["classifier_verdict"] != classifier {
		t.Fatalf("pre_close.classifier_verdict = %v, want %s", pre["classifier_verdict"], classifier)
	}
	if _, ok := pre["qualifying_feature_ids"].([]any); !ok {
		t.Fatalf("pre_close.qualifying_feature_ids must be a list, got %#v", pre["qualifying_feature_ids"])
	}
	if _, ok := pre["out_of_manifest_descendants"].([]any); !ok {
		t.Fatalf("pre_close.out_of_manifest_descendants must be a list, got %#v", pre["out_of_manifest_descendants"])
	}
	if d, _ := pre["linked_deliberation_disposition"].(map[string]any); d == nil {
		t.Fatalf("pre_close.linked_deliberation_disposition missing")
	}
	sem, _ := pre["engine_semantics"].(map[string]any)
	if sem == nil || sem["engine_verdict"] != engine || sem["probe_surface"] != "cli" {
		t.Fatalf("pre_close.engine_semantics unexpected: %#v", pre["engine_semantics"])
	}
	sel, _ := pre["close_path_selection"].(map[string]any)
	if sel == nil || sel["selected_close_path"] != path || sel["engine_verdict"] != engine || sel["classifier_verdict"] != classifier {
		t.Fatalf("pre_close.close_path_selection unexpected: %#v", pre["close_path_selection"])
	}
	if rec["engine_verdict"] != engine || rec["selected_close_path"] != path || rec["classifier_verdict"] != classifier {
		t.Fatalf("top-level verdicts unexpected: %v/%v/%v", rec["classifier_verdict"], rec["engine_verdict"], rec["selected_close_path"])
	}
}

func TestEngineProbeVerifiedSelectsCascade(t *testing.T) {
	for _, version := range []string{"1.13.0", "v1.13.2", "1.14.0", "1.15.0"} {
		t.Run(version, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			stubProbe(t, probeResult{version: version, commit: "5d47e8d"})
			execs := stubShip(t, qDir, aDir)
			sha := strings.Repeat("b", 40)
			resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

			cOut := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
			if cOut.ExitCode != ExitOK || cOut.EngineVerdict == nil || *cOut.EngineVerdict != "VERIFIED" {
				t.Fatalf("classify-only: want exit 0 VERIFIED, got %+v", cOut)
			}
			rec := readEvidence(t, cOut)
			assertPreCloseContract(t, rec, "CASCADE", "VERIFIED", "cascade")
			if sem := rec["pre_close"].(map[string]any)["engine_semantics"].(map[string]any); sem["version"] != version {
				t.Fatalf("engine_semantics.version = %v, want %s", sem["version"], version)
			}

			mOut := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60})
			if mOut.ExitCode != ExitOK || *execs != 1 {
				t.Fatalf("mutating: want exit 0 with one execution, got %+v (execs=%d)", mOut, *execs)
			}
			assertPreCloseContract(t, readEvidence(t, mOut), "CASCADE", "VERIFIED", "cascade")
		})
	}
}

func TestEngineProbeVerifiedSelectsCascadeSameMajorFloor(t *testing.T) {
	const marker = "244.018-T:TestEngineProbeVerifiedSelectsCascadeSameMajorFloor"
	for _, version := range []string{"1.14.0", "1.15.0"} {
		tmp, _, _ := engineProbeWorkspace(t)
		stubProbe(t, probeResult{version: version, commit: "5d47e8d"})
		sha := strings.Repeat("b", 40)
		resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
		out := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
		if out.ExitCode == ExitSafeCloseSelected && out.EngineVerdict != nil &&
			*out.EngineVerdict == "UNVERIFIED" && out.SelectedClosePath != nil && *out.SelectedClosePath == "safe_close" {
			t.Fatalf("%s: verified same-major release %s unexpectedly selected safe_close", marker, version)
		}
		if out.ExitCode != ExitOK || out.EngineVerdict == nil || *out.EngineVerdict != "VERIFIED" {
			t.Fatalf("release %s: classify-only want exit 0 VERIFIED, got %+v", version, out)
		}
		assertPreCloseContract(t, readEvidence(t, out), "CASCADE", "VERIFIED", "cascade")
	}
}

func TestEngineProbeUnverifiedFailsClosedToSafeClose(t *testing.T) {
	cases := map[string]probeResult{
		"older minor line": {version: "1.12.0", commit: "718e710"},
		"new major":        {version: "2.0.0", commit: "abc1234"},
		"prerelease":       {version: "1.13.0-rc1", commit: "5d47e8d"},
		"newer prerelease": {version: "1.14.0-rc1", commit: "5d47e8d"},
		"dirty build":      {version: "1.13.0+dirty", commit: "5d47e8d"},
		"pseudo version":   {version: "v1.13.0-829-ga623b0af", commit: "5d47e8d"},
		"probe error":      {err: errors.New("exec: backlogit not found")},
	}
	for name, pr := range cases {
		t.Run(name, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			stubProbe(t, pr)
			execs := stubShip(t, qDir, aDir)
			sha := strings.Repeat("b", 40)
			resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

			cOut := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
			if cOut.ExitCode != ExitSafeCloseSelected {
				t.Fatalf("classify-only: want exit 3, got %+v", cOut)
			}
			if cOut.ClassifierVerdict == nil || *cOut.ClassifierVerdict != "CASCADE" ||
				cOut.EngineVerdict == nil || *cOut.EngineVerdict != "UNVERIFIED" ||
				cOut.SelectedClosePath == nil || *cOut.SelectedClosePath != "safe_close" {
				t.Fatalf("classify-only verdicts unexpected: %+v", cOut)
			}
			assertPreCloseContract(t, readEvidence(t, cOut), "CASCADE", "UNVERIFIED", "safe_close")

			mOut := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60})
			if mOut.ExitCode != ExitSafeCloseSelected || *execs != 0 {
				t.Fatalf("mutating: want exit 3 with no execution, got %+v (execs=%d)", mOut, *execs)
			}
			assertPreCloseContract(t, readEvidence(t, mOut), "CASCADE", "UNVERIFIED", "safe_close")
		})
	}
}

func TestEngineProbeReprobeDriftHaltsBeforeInvocation(t *testing.T) {
	initial := probeResult{version: "1.13.0", commit: "5d47e8d"}
	cases := map[string]probeResult{
		"version drift": {version: "1.13.1", commit: "5d47e8d"},
		"commit drift":  {version: "1.13.0", commit: "deadbee"},
		"probe error":   {err: errors.New("probe timed out")},
	}
	for name, second := range cases {
		t.Run(name, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			calls := stubProbe(t, initial, second)
			execs := stubShip(t, qDir, aDir)
			out := RunCascadeClose(RunCascadeCloseOptions{
				Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
				Message: "Ship", Author: "ship", Resolved: ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}, Timeout: 60,
			})
			if out.ExitCode != ExitRevalidationDrift || *execs != 0 || *calls < 2 {
				t.Fatalf("want exit 4, no execution, 2 probes; got %+v (execs=%d, probes=%d)", out, *execs, *calls)
			}
		})
	}
}

func TestEngineProbePriorCascadeRecordDriftHaltsWithoutWriting(t *testing.T) {
	tmp, qDir, aDir := engineProbeWorkspace(t)
	stubProbe(t, probeResult{version: "1.13.0", commit: "5d47e8d"})
	execs := stubShip(t, qDir, aDir)
	sha := strings.Repeat("b", 40)
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

	cOut := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
	if cOut.ExitCode != ExitOK {
		t.Fatalf("classify-only: want exit 0, got %+v", cOut)
	}
	before, err := os.ReadFile(*cOut.EvidencePath)
	if err != nil {
		t.Fatal(err)
	}

	stubProbe(t, probeResult{version: "1.14.0", commit: "5d47e8d"})
	out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60})
	if out.ExitCode != ExitRevalidationDrift || *execs != 0 {
		t.Fatalf("want exit 4 with no execution, got %+v (execs=%d)", out, *execs)
	}
	after, err := os.ReadFile(*cOut.EvidencePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("prior pre_close record must be left untouched on drift")
	}
}

func TestRedactEventLogAndProbe(t *testing.T) {
	raw := `Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9 api_key="secret12345" ghp_1234567890abcdefghijklmnopqrstuv`
	redacted := Redact(raw)
	if strings.Contains(redacted, "eyJhbGci") || strings.Contains(redacted, "secret12345") || strings.Contains(redacted, "ghp_") {
		t.Fatalf("expected all secrets redacted, got %q", redacted)
	}

	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "events.jsonl")
	el, err := OpenEventLog(logPath, "100-S", "run123")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = el.Append("pre_close", map[string]any{"step": 1})
	_, _ = el.Append("post_close", map[string]any{"step": 2})

	records, err := ReadEventLog(logPath)
	if err != nil || len(records) != 2 {
		t.Fatalf("ReadEventLog failed: %v, %v", records, err)
	}
	if ok, reason := VerifyEventLogChain(records); !ok {
		t.Fatalf("VerifyEventLogChain failed: %s", reason)
	}

	probe := ProbeEngineActivity(tmp)
	if probe.EngineActive {
		t.Fatalf("expected idle engine in empty dir, got %+v", probe)
	}
}

func TestClassifyOnlyMutatingPollAndRecover(t *testing.T) {
	tmp := t.TempDir()
	qDir := filepath.Join(tmp, ".backlogit", "queue")
	aDir := filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)

	shipMD := "---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
	memMD := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "050-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(memMD), 0o644)

	sha := strings.Repeat("b", 40)
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

	// 1. Classify-only selects CASCADE (exit 0)
	cOut := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
	if cOut.ExitCode != ExitOK || cOut.SelectedClosePath == nil || *cOut.SelectedClosePath != "cascade" {
		t.Fatalf("expected classify-only exit 0 cascade, got %+v", cOut)
	}

	// 2. Mutating run with mocked subprocess that moves 050-S to archive/
	origExec := ExecuteShipSubprocessFunc
	defer func() { ExecuteShipSubprocessFunc = origExec }()
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		archivedShip := "---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
		_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte(archivedShip), 0o644)
		_ = os.Remove(filepath.Join(qDir, "050-S.md"))
		return 0, `{"status":"shipped"}`, "", false
	}

	mOut := RunCascadeClose(RunCascadeCloseOptions{
		Workspace:  tmp,
		ShipmentID: "050-S",
		FeatureID:  "050-F",
		MergeSHA:   sha,
		Message:    "Ship 050-S",
		Author:     "ship",
		Resolved:   resolved,
		Timeout:    60,
	})
	if mOut.ExitCode != ExitOK || mOut.PostconditionVerdict == nil || *mOut.PostconditionVerdict != "pass" {
		t.Fatalf("expected mutating cascade-close exit 0 pass, got %+v", mOut)
	}

	// 3. Poll completed run returns exit 0 from journal_outcome
	pOut := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if pOut.ExitCode != ExitOK || pOut.OutcomeSource == nil || *pOut.OutcomeSource != "journal_outcome" {
		t.Fatalf("expected poll exit 0 journal_outcome, got %+v", pOut)
	}
}
