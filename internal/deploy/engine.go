package deploy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
)

// WorkspaceInspection is a safe, read-only snapshot of install-relevant workspace state.
type WorkspaceInspection struct {
	SchemaVersion string          `json:"schema_version"`
	Workspace     string          `json:"workspace"`
	GSDHome       string          `json:"gsd_home,omitempty"`
	PackChecklist []PackDetection `json:"pack_checklist"`
	PackRegistry  []registryEntry `json:"pack_registry"`
	options       InstallOptions
}

// PlannedBootstrapAction is an approved, immutable execution step.
type PlannedBootstrapAction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// BootstrapPlan is the sole authority consumed by ExecuteBootstrapPlan.
type BootstrapPlan struct {
	SchemaVersion       string                         `json:"schema_version"`
	Workspace           string                         `json:"workspace"`
	GSDHome             string                         `json:"gsd_home,omitempty"`
	AcquisitionPolicy   AcquisitionPolicy              `json:"acquisition_policy"`
	SelectedPacks       []string                       `json:"selected_packs"`
	PackChecklist       []PackDetection                `json:"pack_checklist"`
	RuntimeDistribution map[string]RuntimeDistribution `json:"runtime_distribution,omitempty"`
	Actions             []PlannedBootstrapAction       `json:"planned_actions"`
	Register            string                         `json:"register"`
	DryRun              bool                           `json:"dry_run"`
	options             InstallOptions
	RegisterRunner      func(string, string, io.Writer, io.Writer) int `json:"-"`
	stdout              io.Writer
	stderr              io.Writer
}

// ChecklistPrompter selects capability packs during interactive planning.
type ChecklistPrompter interface {
	SelectPacks(context.Context, *WorkspaceInspection) ([]PackDetection, []string, error)
}

// StdinChecklistPrompter selects packs by prompting on Reader.
type StdinChecklistPrompter struct {
	Reader io.Reader
	Writer io.Writer
}

// NonInteractiveChecklistPrompter accepts the inspected default selection.
type NonInteractiveChecklistPrompter struct{}

func (p StdinChecklistPrompter) SelectPacks(ctx context.Context, inspection *WorkspaceInspection) ([]PackDetection, []string, error) {
	if p.Reader == nil {
		return nil, nil, errors.New("stdin checklist prompter requires a reader")
	}
	reader := bufio.NewReader(p.Reader)
	checklist := append([]PackDetection(nil), inspection.PackChecklist...)
	var selected []string
	for i := range checklist {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		defaultYes := checklist[i].Status == "present"
		if p.Writer != nil {
			_, _ = fmt.Fprintf(p.Writer, "  Include %s in install plan? ", checklist[i].Pack)
		}
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, nil, err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		include := defaultYes
		if answer != "" {
			include = answer == "y" || answer == "yes"
		}
		checklist[i].Selected = "excluded"
		if include {
			checklist[i].Selected = "included"
			selected = append(selected, checklist[i].Pack)
		}
	}
	return checklist, selected, nil
}

func (NonInteractiveChecklistPrompter) SelectPacks(ctx context.Context, inspection *WorkspaceInspection) ([]PackDetection, []string, error) {
	checklist := append([]PackDetection(nil), inspection.PackChecklist...)
	var selected []string
	for i := range checklist {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		checklist[i].Selected = "excluded"
		if checklist[i].Status == "present" {
			checklist[i].Selected = "included"
			selected = append(selected, checklist[i].Pack)
		}
	}
	return checklist, selected, nil
}

func cloneRuntimeDistribution(in RuntimeDistribution) RuntimeDistribution {
	out := in
	out.ArchiveBinaryCandidates = append([]string(nil), in.ArchiveBinaryCandidates...)
	out.AssetPatterns = make(map[string][]string, len(in.AssetPatterns))
	for platform, patterns := range in.AssetPatterns {
		out.AssetPatterns[platform] = append([]string(nil), patterns...)
	}
	out.BaselineSHA256 = make(map[string]string, len(in.BaselineSHA256))
	for asset, digest := range in.BaselineSHA256 {
		out.BaselineSHA256[asset] = digest
	}
	return out
}

// InstallObserver observes immutable plan actions during execution.
type InstallObserver interface {
	OnActionStart(context.Context, PlannedBootstrapAction)
	OnActionComplete(context.Context, PlannedBootstrapAction, error)
}

type bootstrapActionExecutor struct {
	ctx      context.Context
	plan     *BootstrapPlan
	observer InstallObserver
}

func (e bootstrapActionExecutor) run(name string, work func() error) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	var action *PlannedBootstrapAction
	if e.plan != nil {
		for i := range e.plan.Actions {
			if e.plan.Actions[i].Name == name {
				action = &e.plan.Actions[i]
				break
			}
		}
	}
	if action == nil {
		return work()
	}
	if e.observer != nil {
		e.observer.OnActionStart(e.ctx, *action)
	}
	if err := e.ctx.Err(); err != nil {
		if e.observer != nil {
			e.observer.OnActionComplete(e.ctx, *action, err)
		}
		return err
	}
	err := work()
	if e.observer != nil {
		e.observer.OnActionComplete(e.ctx, *action, err)
	}
	return err
}

// InspectWorkspace performs read-only install discovery.
func InspectWorkspace(ctx context.Context, opts InstallOptions) (*WorkspaceInspection, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, ExitPreflight, err
	}
	workspace := strings.TrimSpace(opts.Workspace)
	if workspace == "" {
		workspace = "."
	}
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, ExitPreflight, err
	}
	info, err := os.Lstat(workspaceAbs)
	if err != nil {
		return nil, ExitPreflight, fmt.Errorf("inspect workspace %s: %w", workspaceAbs, err)
	}
	if !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(workspaceAbs) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, ExitPreflight, fmt.Errorf("inspect workspace %s: not a directory", workspaceAbs)
	}
	home, err := ResolveInstallHomeE(opts.HomePath, workspaceAbs)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	if home != "" {
		b, openErr := bundle.Open(home)
		if openErr != nil {
			return nil, ExitBootstrap, openErr
		}
		completeErr := bundle.ValidateCompleteness(b)
		closeErr := b.Close()
		if completeErr != nil {
			return nil, ExitBootstrap, completeErr
		}
		if closeErr != nil {
			return nil, ExitBootstrap, closeErr
		}
	}
	entries, err := loadPackRegistry(home)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	checklist := make([]PackDetection, 0, 4)
	for _, pack := range []string{"backlogit", "engram", "kbdb", "testdrive"} {
		checklist = append(checklist, inspectPack(workspaceAbs, pack))
	}
	return &WorkspaceInspection{
		SchemaVersion: "1.0.0",
		Workspace:     workspaceAbs,
		GSDHome:       home,
		PackChecklist: checklist,
		PackRegistry:  entries,
		options:       opts,
	}, ExitOK, nil
}

// BuildBootstrapPlan freezes the approved workspace bootstrap decision.
func BuildBootstrapPlan(ctx context.Context, inspection *WorkspaceInspection, opts InstallOptions, prompter ChecklistPrompter) (*BootstrapPlan, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, ExitPreflight, err
	}
	if inspection == nil {
		return nil, ExitPreflight, errors.New("workspace inspection is required")
	}
	if opts.Preset == "" {
		opts.Preset = "full"
	}
	if opts.Register == "" {
		opts.Register = "workspace"
	}
	if opts.Workspace == "" {
		opts.Workspace = inspection.Workspace
	}
	if !validatePreset(opts.Preset) {
		return nil, ExitPreflight, fmt.Errorf("invalid --preset %q", opts.Preset)
	}
	if !validateRegister(opts.Register) {
		return nil, ExitPreflight, fmt.Errorf("invalid --register %q", opts.Register)
	}
	policy, err := installAcquisitionPolicy(opts)
	if err != nil {
		return nil, ExitPreflight, err
	}
	entries := append([]registryEntry(nil), inspection.PackRegistry...)
	if len(entries) == 0 {
		entries, err = loadPackRegistry(inspection.GSDHome)
		if err != nil {
			return nil, ExitBootstrap, err
		}
	}
	byID := make(map[string]registryEntry, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	checklist := append([]PackDetection(nil), inspection.PackChecklist...)
	var selected []string
	switch trimmed := strings.TrimSpace(opts.Packs); {
	case trimmed != "":
		if trimmed == "all" {
			ids := make([]string, 0, len(entries))
			for _, entry := range entries {
				if !isRetiredPack(entry.ID) && !isFoldedCorePack(entry.ID) {
					ids = append(ids, entry.ID)
				}
			}
			sort.Strings(ids)
			selected = ids
		} else {
			seen := make(map[string]bool)
			for _, raw := range strings.Split(trimmed, ",") {
				pack := strings.TrimSpace(raw)
				if pack == "" || isRetiredPack(pack) || isFoldedCorePack(pack) {
					continue
				}
				if pack == "graphtor-docs" {
					pack = "kbdb"
				}
				if _, ok := byID[pack]; !ok {
					return nil, ExitScaffold, fmt.Errorf("unknown pack %q", pack)
				}
				if !seen[pack] {
					selected = append(selected, pack)
					seen[pack] = true
				}
			}
		}
	case opts.Interactive:
		if prompter == nil {
			return nil, ExitPreflight, errors.New("interactive bootstrap planning requires a ChecklistPrompter")
		}
		var promptErr error
		checklist, selected, promptErr = prompter.SelectPacks(ctx, inspection)
		if promptErr != nil {
			return nil, ExitPreflight, promptErr
		}
	default:
		for _, entry := range entries {
			for _, preset := range entry.DefaultInPreset {
				if preset == opts.Preset {
					selected = append(selected, entry.ID)
					break
				}
			}
		}
	}
	for i, pack := range selected {
		switch pack {
		case "engram":
			selected[i] = "agent-engram"
		case "graphtor-docs":
			selected[i] = "kbdb"
		}
	}
	runtimeDistributions := make(map[string]RuntimeDistribution)
	for _, pack := range selected {
		entry, ok := byID[pack]
		if !ok {
			return nil, ExitScaffold, fmt.Errorf("selected pack %q is absent from the frozen registry", pack)
		}
		if entry.RuntimeDistribution != nil {
			runtimeDistributions[pack] = cloneRuntimeDistribution(*entry.RuntimeDistribution)
		} else if policy.ProvisionPacks && pack != "testdrive" {
			return nil, ExitBootstrap, fmt.Errorf("selected pack %q is missing runtime_distribution", pack)
		}
	}
	actions := []PlannedBootstrapAction{{Name: "write-runtime-ignore", Description: "Write workspace runtime ignore rules before activation"}}
	if inspection.GSDHome == "" {
		actions = append(actions, PlannedBootstrapAction{Name: "bootstrap-runtime", Description: "Acquire and activate the verified GSD runtime"})
	} else {
		actions = append(actions, PlannedBootstrapAction{Name: "activate-runtime", Description: "Activate the frozen GSD runtime source"})
	}
	for _, pack := range selected {
		if _, ok := runtimeDistributions[pack]; ok {
			actions = append(actions, PlannedBootstrapAction{Name: "provision-pack:" + pack, Description: "Retain or provision the selected pack binary"})
		}
	}
	if opts.Register != "none" {
		actions = append(actions, PlannedBootstrapAction{Name: "register:" + opts.Register, Description: "Register the frozen workspace target"})
	}
	actions = append(actions,
		PlannedBootstrapAction{Name: "scaffold-config", Description: "Write or preserve .gsd/config.yaml"},
		PlannedBootstrapAction{Name: "scaffold-runtime-surfaces", Description: "Create runnable env, startup, MCP, and bootstrap files"},
		PlannedBootstrapAction{Name: "verify-workspace", Description: "Verify the installed workspace when a manifest exists"},
	)
	plan := &BootstrapPlan{
		SchemaVersion:       "1.0.0",
		Workspace:           inspection.Workspace,
		GSDHome:             inspection.GSDHome,
		AcquisitionPolicy:   policy,
		SelectedPacks:       append([]string(nil), selected...),
		PackChecklist:       append([]PackDetection(nil), checklist...),
		RuntimeDistribution: runtimeDistributions,
		Actions:             actions,
		Register:            opts.Register,
		DryRun:              opts.DryRun,
		options:             opts,
		RegisterRunner:      opts.RegisterFn,
	}
	plan.options.planned = plan
	return plan, ExitOK, nil
}

// ExecuteBootstrapPlan executes only the immutable plan authority.
func ExecuteBootstrapPlan(ctx context.Context, plan *BootstrapPlan, observer InstallObserver) (*InstallReport, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, ExitPreflight, err
	}
	if plan == nil || plan.SchemaVersion != "1.0.0" {
		return nil, ExitPreflight, errors.New("invalid bootstrap plan")
	}
	info, err := os.Lstat(plan.Workspace)
	if err != nil || !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(plan.Workspace) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, ExitPreflight, fmt.Errorf("bootstrap workspace is unavailable: %v", err)
	}
	plan.options.Workspace = plan.Workspace
	plan.options.RegisterFn = plan.RegisterRunner
	plan.options.planned = plan
	if plan.GSDHome != "" {
		currentHome, resolveErr := ResolveInstallHomeE(plan.options.HomePath, plan.Workspace)
		if resolveErr != nil {
			return nil, ExitBootstrap, resolveErr
		}
		if currentHome == "" || filepath.Clean(currentHome) != filepath.Clean(plan.GSDHome) {
			return nil, ExitBootstrap, errors.New("bootstrap source changed after planning")
		}
		b, openErr := bundle.Open(currentHome)
		if openErr != nil {
			return nil, ExitBootstrap, openErr
		}
		completeErr := bundle.ValidateCompleteness(b)
		closeErr := b.Close()
		if completeErr != nil {
			return nil, ExitBootstrap, completeErr
		}
		if closeErr != nil {
			return nil, ExitBootstrap, closeErr
		}
	}
	stdout, stderr := plan.stdout, plan.stderr
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	report, code := runInstallExecution(ctx, plan.options, stdout, stderr, observer)
	if err := ctx.Err(); err != nil {
		return report, ExitPreflight, err
	}
	var executionErr error
	if code != ExitOK {
		executionErr = fmt.Errorf("bootstrap plan execution failed (exit %d)", code)
		if report != nil && report.Error != "" {
			executionErr = fmt.Errorf("%s: %w", report.Error, executionErr)
		}
	}
	if executionErr != nil {
		return report, code, executionErr
	}
	return report, code, nil
}

// RunInstall is the CLI-facing thin adapter over inspect, plan, and execute.
func RunInstall(opts InstallOptions, stdout, stderr io.Writer) (*InstallReport, int) {
	inspection, code, err := InspectWorkspace(context.Background(), opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "  [FAIL] inspect workspace: %v\n", err)
		return failedInstallReport(opts, inspection, code, err), code
	}
	prompter := ChecklistPrompter(NonInteractiveChecklistPrompter{})
	if opts.Interactive {
		prompter = StdinChecklistPrompter{Reader: opts.Stdin, Writer: stdout}
	}
	plan, code, err := BuildBootstrapPlan(context.Background(), inspection, opts, prompter)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "  [FAIL] build bootstrap plan: %v\n", err)
		return failedInstallReport(opts, inspection, code, err), code
	}
	plan.stdout, plan.stderr = stdout, stderr
	report, code, execErr := ExecuteBootstrapPlan(context.Background(), plan, nil)
	if execErr != nil && report == nil {
		return failedInstallReport(opts, inspection, code, execErr), code
	}
	return report, code
}

func failedInstallReport(opts InstallOptions, inspection *WorkspaceInspection, code int, err error) *InstallReport {
	workspace := opts.Workspace
	if inspection != nil && inspection.Workspace != "" {
		workspace = inspection.Workspace
	}
	return &InstallReport{
		Workspace:     workspace,
		Preset:        opts.Preset,
		Register:      opts.Register,
		SelectedPacks: []string{},
		PackChecklist: []PackDetection{},
		Status:        "failed",
		ExitCode:      code,
		Phase:         "bootstrap-plan",
		Error:         err.Error(),
	}
}
