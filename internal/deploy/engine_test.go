package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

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
}

func (m *mockInstallObserver) OnActionStart(_ context.Context, action PlannedBootstrapAction) {
	m.started = append(m.started, action.Name)
}

func (m *mockInstallObserver) OnActionComplete(_ context.Context, action PlannedBootstrapAction, err error) {
	m.completed = append(m.completed, action.Name)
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
	plan.options.PackAuthToken = "synthetic-secret-token"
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
		Packs: "backlogit",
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
