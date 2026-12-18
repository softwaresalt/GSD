package deploy

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/version"
)

type mockChecklistPrompter struct {
	selected []string
	called   int
	err      error
}

func (p *mockChecklistPrompter) SelectPacks(_ context.Context, inspection *WorkspaceInspection) ([]PackDetection, []string, error) {
	p.called++
	if p.err != nil {
		return nil, nil, p.err
	}
	return append([]PackDetection(nil), inspection.PackChecklist...), append([]string(nil), p.selected...), nil
}

type mockInstallObserver struct {
	started   []string
	completed []string
	events    []string
	onStart   func()
}

func (m *mockInstallObserver) OnActionStart(_ context.Context, action PlannedBootstrapAction) {
	m.started = append(m.started, action.Name)
	m.events = append(m.events, "start:"+action.Name)
	if len(m.started) == 1 && m.onStart != nil {
		m.onStart()
	}
}

func (m *mockInstallObserver) OnActionComplete(_ context.Context, action PlannedBootstrapAction, err error) {
	m.completed = append(m.completed, action.Name)
	m.events = append(m.events, "complete:"+action.Name)
}

func TestBootstrapPlanDryRunActionParity(t *testing.T) {
	const marker = "244.011-T:TestBootstrapPlanDryRunActionParity"
	opts := InstallOptions{
		Workspace:        t.TempDir(),
		Preset:           "full",
		Register:         "none",
		HomePath:         version.Home(),
		DryRun:           true,
		SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("%s: inspect code=%d err=%v", marker, code, err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK || plan == nil {
		t.Fatalf("%s: build code=%d plan=%+v err=%v", marker, code, plan, err)
	}
	if len(plan.Actions) == 0 {
		t.Fatalf("%s: plan contains no actions", marker)
	}
	plan.PackAuthToken = "synthetic-secret-token"
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "synthetic-secret-token") {
		t.Fatal("bootstrap plan leaked PackAuthToken")
	}
}

func TestBootstrapPlanFreezesPrompterSelectionAndExecution(t *testing.T) {
	opts := InstallOptions{
		Workspace:        t.TempDir(),
		Preset:           "starter",
		Register:         "none",
		HomePath:         version.Home(),
		Interactive:      true,
		DryRun:           true,
		SkipPackBinaries: true,
		Stdin:            strings.NewReader("n\nn\nn\nn\n"),
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	prompter := &mockChecklistPrompter{selected: []string{"kbdb"}}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, prompter)
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	if prompter.called != 1 || !reflect.DeepEqual(plan.SelectedPacks, []string{"kbdb"}) {
		t.Fatalf("prompter called=%d selected=%v", prompter.called, plan.SelectedPacks)
	}
	observer := &mockInstallObserver{}
	plan.stdout, plan.stderr = io.Discard, io.Discard
	report, code, err := ExecuteBootstrapPlan(context.Background(), plan, observer)
	if err != nil || code != ExitOK || report == nil {
		t.Fatalf("execute code=%d report=%+v err=%v", code, report, err)
	}
	if !reflect.DeepEqual(plan.SelectedPacks, report.SelectedPacks) {
		t.Fatalf("selected packs changed during execution: plan=%v report=%v", plan.SelectedPacks, report.SelectedPacks)
	}
	if !reflect.DeepEqual(observer.started, observer.completed) {
		t.Fatalf("observer start=%v complete=%v", observer.started, observer.completed)
	}
	var wantEvents []string
	for _, action := range plan.Actions {
		wantEvents = append(wantEvents, "start:"+action.Name, "complete:"+action.Name)
	}
	if !reflect.DeepEqual(observer.events, wantEvents) {
		t.Fatalf("observer events=%v, want per-action pairs %v", observer.events, wantEvents)
	}
}

func TestBootstrapPlanIgnoresObserverMutationOfCallerPlan(t *testing.T) {
	ctx := context.Background()
	opts := InstallOptions{
		Workspace: t.TempDir(), Preset: "starter", Register: "none",
		HomePath: version.Home(), Packs: "kbdb", DryRun: true, SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(ctx, opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	plan, code, err := BuildBootstrapPlan(ctx, inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	wantActions := append([]PlannedBootstrapAction(nil), plan.Actions...)
	wantChecklist := append([]PackDetection(nil), plan.PackChecklist...)
	wantPacks := append([]string(nil), plan.SelectedPacks...)
	if len(wantActions) < 2 || len(wantChecklist) == 0 || len(wantPacks) == 0 || plan.GSDHomeProvenance == nil {
		t.Fatal("expected a sealed plan with source provenance, packs and multiple actions")
	}
	observer := &mockInstallObserver{onStart: func() {
		plan.GSDHomeProvenance.Digest = "observer changed caller-owned provenance"
		plan.Actions[len(plan.Actions)-1].Name = "observer changed a future action"
		plan.PackChecklist[0].Pack = "observer changed a checklist entry"
		plan.SelectedPacks[0] = "observer changed a selected pack"
	}}
	report, code, err := ExecuteBootstrapPlan(ctx, plan, observer)
	if err != nil || code != ExitOK || report == nil {
		t.Fatalf("observer changed execution: code=%d err=%v", code, err)
	}
	if len(observer.completed) == 0 || !reflect.DeepEqual(observer.started, observer.completed) ||
		observer.completed[len(observer.completed)-1] != wantActions[len(wantActions)-1].Name {
		t.Fatalf("observer changed action execution: start=%v complete=%v", observer.started, observer.completed)
	}
	if !reflect.DeepEqual(report.PlannedActions, wantActions) ||
		!reflect.DeepEqual(report.PackChecklist, wantChecklist) ||
		!reflect.DeepEqual(report.SelectedPacks, wantPacks) {
		t.Fatal("observer changed the sealed actions, checklist or selected packs in the report")
	}
}

func TestBootstrapPlanExplicitPacksBypassPrompterAndFailOnMissingDistribution(t *testing.T) {
	inspection := &WorkspaceInspection{
		SchemaVersion: "1.0.0",
		Workspace:     t.TempDir(),
		PackRegistry:  []registryEntry{{ID: "backlogit", DefaultInPreset: []string{"full"}}},
	}
	prompter := &mockChecklistPrompter{err: errors.New("must not run")}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, InstallOptions{
		Workspace: inspection.Workspace, Preset: "full", Register: "none",
		Packs: "backlogit", SkipPackBinaries: true,
	}, prompter)
	if err == nil || plan != nil || code != ExitBootstrap {
		t.Fatalf("missing runtime distribution plan=%+v code=%d err=%v", plan, code, err)
	}
	if prompter.called != 0 {
		t.Fatal("explicit --packs consulted the interactive prompter")
	}
}

func TestBootstrapPlanExecutionHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, code, err := ExecuteBootstrapPlan(ctx, &BootstrapPlan{SchemaVersion: "1.0.0"}, nil); err == nil || code != ExitPreflight {
		t.Fatalf("cancelled execution code=%d err=%v", code, err)
	}
}

func compilePackMarkerBinary(t *testing.T, version, markerEnv string) string {
	t.Helper()
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "main.go")
	source := `package main
import (
  "os"
  "fmt"
)
func main() {
  if marker := os.Getenv(` + fmt.Sprintf("%q", markerEnv) + `); marker != "" {
    _ = os.WriteFile(marker, []byte("executed"), 0600)
  }
  fmt.Println(` + fmt.Sprintf("%q", version) + `)
}
`
	if err := os.WriteFile(src, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(srcDir, platformPackExecutableName("probe"))
	cmd := exec.Command("go", "build", "-o", out, src)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build marker binary: %v\n%s", err, raw)
	}
	return out
}

func TestInspectAndDryRunDoNotExecutePackBinaries(t *testing.T) {
	ws := t.TempDir()
	marker := filepath.Join(t.TempDir(), "probe-ran")
	t.Setenv("GSD_PACK_PROBE_MARKER", marker)
	probe := compilePackMarkerBinary(t, "backlogit 1.14.0", "GSD_PACK_PROBE_MARKER")
	target := filepath.Join(ws, ".bin", platformPackExecutableName("backlogit"))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(probe, target, 0o755); err != nil {
		t.Fatal(err)
	}
	envKey := "U251S_DRY_RUN_PASSIVE"
	if err := os.WriteFile(filepath.Join(ws, ".env.local"), []byte(envKey+"=mutated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Unsetenv(envKey)
	t.Cleanup(func() { _ = os.Unsetenv(envKey) })

	opts := InstallOptions{
		Workspace: ws, Preset: "starter", Register: "none", HomePath: version.Home(),
		DryRun: true, Interactive: true, SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inspection executed installed pack binary: %v", err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	if !slices.Contains(plan.SelectedPacks, "backlogit") {
		t.Fatal("skipping binary provisioning deselected an installed Backlogit pack")
	}
	plan.stdout, plan.stderr = io.Discard, io.Discard
	if _, _, err := ExecuteBootstrapPlan(context.Background(), plan, nil); err != nil {
		t.Fatalf("dry-run execute err=%v", err)
	}
	if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run executed installed pack binary: %v", err)
	}
	if os.Getenv(envKey) != "" {
		t.Fatalf("dry-run mutated process environment: %s=%q", envKey, os.Getenv(envKey))
	}
	if _, err := os.Lstat(filepath.Join(ws, ".gitignore")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run wrote .gitignore: %v", err)
	}
}

func TestInstallBacklogitOptOutDoesNotProbeDuringVerification(t *testing.T) {
	ws := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "git", "init", "-q", ws)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	gsdDir := filepath.Join(ws, ".gsd")
	if err := os.Mkdir(gsdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version: "1.3.0"
installed_at: "2026-12-18T00:00:00Z"
gsd_version: "1.6.0"
primitives_installed: []
artifacts: []
profile_hash: "` + strings.Repeat("a", 64) + "\"\n"
	for name, content := range map[string]string{
		"harness-manifest.yaml": manifest,
		"backlog-registry.yaml": "tool_name: backlogit\n",
	} {
		if err := os.WriteFile(filepath.Join(gsdDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const markerEnv = "GSD_ENGINE_PROBE_HELPER"
	marker := filepath.Join(ws, "probe-ran")
	t.Setenv(markerEnv, marker)
	t.Setenv("GSD_BACKLOGIT_BIN", "")
	binDir := filepath.Join(ws, ".bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	probe := compilePackMarkerBinary(t, `{"version":"1.14.0"}`, markerEnv)
	if err := copyFile(probe, filepath.Join(binDir, platformPackExecutableName("backlogit")), 0o755); err != nil {
		t.Fatal(err)
	}
	_, zipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, bundle.NormalizeSemver(version.Version))
	rep, code := RunInstall(InstallOptions{
		Workspace: ws, Preset: "starter", Register: "none", HomePath: zipPath,
		Packs: "backlogit", Offline: true, SkipPackBinaries: true,
	}, io.Discard, io.Discard)
	if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opted-out Backlogit ran during install verification: %v", err)
	}
	if code != ExitOK {
		t.Fatalf("install code=%d report=%+v", code, rep)
	}
}

func TestBootstrapPlanExecutionUsesFrozenRuntimeDistribution(t *testing.T) {
	ws := t.TempDir()
	custom := RuntimeDistribution{
		Repo:                "example.invalid/kbdb",
		BinaryName:          "kbdb",
		MinSupportedVersion: "9.9.9",
		BaselineTag:         "v9.9.9",
		ArchiveFormat:       "raw",
		AssetPatterns: map[string][]string{
			runtime.GOOS + "/" + runtime.GOARCH: {"kbdb-" + runtime.GOOS + "-" + runtime.GOARCH},
		},
		BaselineSHA256: map[string]string{"kbdb": strings.Repeat("a", 64)},
	}
	inspection := &WorkspaceInspection{
		SchemaVersion: "1.0.0",
		Workspace:     ws,
		PackRegistry: []registryEntry{{
			ID: "kbdb", DefaultInPreset: []string{"full"}, RuntimeDistribution: &custom,
		}},
	}
	opts := InstallOptions{
		Workspace: ws, Preset: "full", Register: "none", Packs: "kbdb", Offline: true,
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	_, err = ProvisionSelectedPackBinaries(context.Background(), ws, plan.installOptions(), plan.SelectedPacks)
	if err == nil || !strings.Contains(err.Error(), "minimum 9.9.9") {
		t.Fatalf("execution did not use frozen distribution: %v", err)
	}
}

func TestBootstrapPlanBindsBacklogitApprovalAndUsesCompiledCatalog(t *testing.T) {
	ws := t.TempDir()
	custom := compiledBacklogitDistribution()
	custom.Repo = "example.invalid/backlogit"
	custom.BaselineTag = "v9.9.9"
	custom.MinSupportedVersion = "9.9.9"
	for asset := range custom.BaselineSHA256 {
		custom.BaselineSHA256[asset] = strings.Repeat("b", 64)
	}
	inspection := &WorkspaceInspection{
		Workspace:    ws,
		PackRegistry: []registryEntry{{ID: "backlogit", RuntimeDistribution: custom}},
	}
	opts := InstallOptions{
		Workspace: ws, Preset: "full", Register: "none", Packs: "backlogit",
		BacklogitReleaseTag: "v1.14.0", BacklogitSHA256: strings.Repeat("a", 64),
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, nil)
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	if got := plan.installOptions(); got.BacklogitReleaseTag != opts.BacklogitReleaseTag || got.BacklogitSHA256 != opts.BacklogitSHA256 {
		t.Fatal("execution lost explicit approval")
	}
	if !reflect.DeepEqual(plan.RuntimeDistribution["backlogit"], *compiledBacklogitDistribution()) {
		t.Fatal("plan used mutable registry data instead of the compiled Backlogit catalog")
	}
	for _, field := range []string{"tag", "digest"} {
		mutated := *plan
		if field == "tag" {
			mutated.BacklogitReleaseTag = "v1.15.0"
		} else {
			mutated.BacklogitSHA256 = strings.Repeat("b", 64)
		}
		if _, _, err := ExecuteBootstrapPlan(context.Background(), &mutated, nil); err == nil || !strings.Contains(err.Error(), "changed after sealing") {
			t.Errorf("execution accepted a mutated approval %s: %v", field, err)
		}
	}
}

type cancelOnActionObserver struct {
	cancel context.CancelFunc
}

func (o cancelOnActionObserver) OnActionStart(_ context.Context, action PlannedBootstrapAction) {
	if action.Name == "write-runtime-ignore" {
		o.cancel()
	}
}

func (cancelOnActionObserver) OnActionComplete(context.Context, PlannedBootstrapAction, error) {}

func TestBootstrapPlanCancelsAtActionBoundary(t *testing.T) {
	opts := InstallOptions{
		Workspace: t.TempDir(), Preset: "starter", Register: "none",
		HomePath: version.Home(), DryRun: true, SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	plan.stdout, plan.stderr = io.Discard, io.Discard
	ctx, cancel := context.WithCancel(context.Background())
	_, code, err = ExecuteBootstrapPlan(ctx, plan, cancelOnActionObserver{cancel: cancel})
	if !errors.Is(err, context.Canceled) || code != ExitPreflight {
		t.Fatalf("action-boundary cancellation code=%d err=%v", code, err)
	}
}

func TestInspectWorkspaceDefersInstallerInputValidationToActivation(t *testing.T) {
	homeDir := t.TempDir()
	zipPath := filepath.Join(homeDir, bundle.VersionedBundleFilename(version.Version))
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"templates/packs/capability-pack-registry.yaml", []byte("schema_version: \"1.0.0\"\npacks: []\n")},
		{"templates/scripts/start.ps1.tmpl", []byte("# incomplete")},
	} {
		w, err := zw.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(entry.data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	inspection, code, err := InspectWorkspace(context.Background(), InstallOptions{
		Workspace: t.TempDir(), HomePath: zipPath, Preset: "starter",
		Register: "none", SkipPackBinaries: true,
	})
	if err != nil || code != ExitOK {
		t.Fatalf("low-level inspection rejected synthetic bundle: code=%d err=%v", code, err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, InstallOptions{
		Workspace: inspection.Workspace, HomePath: zipPath, Preset: "starter",
		Register: "none", SkipPackBinaries: true, DryRun: true,
	}, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	_, code, err = ExecuteBootstrapPlan(context.Background(), plan, nil)
	if err == nil || code != ExitBootstrap ||
		!strings.Contains(err.Error(), "templates/foundation/AGENTS.md.tmpl") {
		t.Fatalf("activation did not enforce complete installer bundle: code=%d err=%v", code, err)
	}
}

func TestBootstrapPlanRevalidatesFrozenSourceProvenance(t *testing.T) {
	ws := t.TempDir()
	home := t.TempDir()
	template := filepath.Join(home, "templates", "harness-config.yaml.tmpl")
	if err := os.MkdirAll(filepath.Dir(template), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(template, []byte("schema_version: 1.3.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provenance, err := captureBootstrapSourceProvenance(home)
	if err != nil {
		t.Fatal(err)
	}
	plan := &BootstrapPlan{
		SchemaVersion: "1.0.0", Workspace: ws, GSDHome: home,
		GSDHomeProvenance: provenance, Preset: "starter", Register: "none",
		AcquisitionPolicy: AcquisitionPolicy{}, Actions: nil,
	}
	if err := sealBootstrapPlan(plan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(template, []byte("schema_version: 9.9.9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, code, err := ExecuteBootstrapPlan(context.Background(), plan, nil)
	if err == nil || code != ExitBootstrap || !strings.Contains(err.Error(), "source changed") {
		t.Fatalf("tampered source code=%d err=%v", code, err)
	}
}

func TestBootstrapPlanBindsRegistryToInspectionSource(t *testing.T) {
	opts := InstallOptions{
		Workspace: t.TempDir(), Preset: "starter", Register: "none",
		HomePath: version.Home(), DryRun: true, SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	inspection.GSDHomeProvenance.Path = filepath.Join(inspection.GSDHomeProvenance.Path, "changed")
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err == nil || code != ExitBootstrap || plan != nil {
		t.Fatalf("changed registry source plan=%+v code=%d err=%v", plan, code, err)
	}
}

func TestBootstrapPlanOmittedIgnoreActionCannotMutateIgnoreFile(t *testing.T) {
	opts := InstallOptions{
		Workspace: t.TempDir(), Preset: "starter", Register: "none",
		HomePath: version.Home(), SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	plan.Actions = []PlannedBootstrapAction{{
		Name: "scaffold-runtime-surfaces", Description: "planned scaffold only",
	}}
	plan.PlanDigest, plan.PlanIdentity = "", ""
	if err := sealBootstrapPlan(plan); err != nil {
		t.Fatal(err)
	}
	plan.stdout, plan.stderr = io.Discard, io.Discard
	_, _, _ = ExecuteBootstrapPlan(context.Background(), plan, nil)
	if _, statErr := os.Lstat(filepath.Join(plan.Workspace, ".gitignore")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("nested scaffold wrote .gitignore without plan authority: %v", statErr)
	}
}

func TestBootstrapPlanEmptySourceAndApprovedActionsFailClosed(t *testing.T) {
	ws := t.TempDir()
	plan := &BootstrapPlan{
		SchemaVersion: "1.0.0", Workspace: ws, Preset: "starter", Register: "none",
		AcquisitionPolicy: AcquisitionPolicy{}, Actions: []PlannedBootstrapAction{{
			Name: "unknown-action",
		}},
	}
	if _, code, err := ExecuteBootstrapPlan(context.Background(), plan, nil); err == nil || code != ExitPreflight {
		t.Fatalf("unknown action code=%d err=%v", code, err)
	}

	plan.Actions = nil
	plan.DryRun = true
	plan.stdout, plan.stderr = io.Discard, io.Discard
	if err := sealBootstrapPlan(plan); err != nil {
		t.Fatal(err)
	}
	report, code, err := ExecuteBootstrapPlan(context.Background(), plan, nil)
	if err != nil || code != ExitOK || report == nil {
		t.Fatalf("empty-source nil-action execution code=%d report=%+v err=%v", code, report, err)
	}
	if plan.GSDHome != "" || plan.GSDHomeProvenance != nil {
		t.Fatalf("empty source was fabricated: home=%q provenance=%+v", plan.GSDHome, plan.GSDHomeProvenance)
	}
}

func TestBootstrapPlanRejectsPostSealMutation(t *testing.T) {
	opts := InstallOptions{
		Workspace: t.TempDir(), Preset: "starter", Register: "none",
		HomePath: version.Home(), DryRun: true, SkipPackBinaries: true,
	}
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil || code != ExitOK {
		t.Fatalf("inspect code=%d err=%v", code, err)
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, NonInteractiveChecklistPrompter{})
	if err != nil || code != ExitOK {
		t.Fatalf("build code=%d err=%v", code, err)
	}
	plan.Force = !plan.Force
	if _, code, err := ExecuteBootstrapPlan(context.Background(), plan, nil); err == nil ||
		code != ExitPreflight || !strings.Contains(err.Error(), "changed after sealing") {
		t.Fatalf("post-seal mutation code=%d err=%v", code, err)
	}
}
