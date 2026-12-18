package deploy

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
)

// SourceKind identifies the authority under which an install source was selected.
type SourceKind string

const (
	sourceMissing           SourceKind = ""
	sourceExplicitArchive   SourceKind = "explicit-archive"
	sourceExplicitUnpacked  SourceKind = "explicit-unpacked"
	sourceWorkspaceArchive  SourceKind = "workspace-archive"
	sourceExecutableArchive SourceKind = "executable-archive"
)

// WorkspaceInspection is a safe, read-only snapshot of install-relevant workspace state.
type WorkspaceInspection struct {
	SchemaVersion     string                     `json:"schema_version"`
	Workspace         string                     `json:"workspace"`
	GSDHome           string                     `json:"gsd_home,omitempty"`
	SourceKind        SourceKind                 `json:"source_kind,omitempty"`
	GSDHomeProvenance *BootstrapSourceProvenance `json:"gsd_home_provenance,omitempty"`
	PackChecklist     []PackDetection            `json:"pack_checklist"`
	PackRegistry      []registryEntry            `json:"pack_registry"`
	options           InstallOptions
}

// BootstrapSourceProvenance binds a bootstrap plan to immutable source identity.
type BootstrapSourceProvenance struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Digest   string `json:"digest"`
	Identity string `json:"identity"`
}

// PlannedBootstrapAction is an approved, immutable execution step.
type PlannedBootstrapAction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// BootstrapPlan is the sole authority consumed by ExecuteBootstrapPlan.
type BootstrapPlan struct {
	SchemaVersion       string                                         `json:"schema_version"`
	PlanDigest          string                                         `json:"plan_digest"`
	PlanIdentity        string                                         `json:"plan_identity"`
	Workspace           string                                         `json:"workspace"`
	GSDHome             string                                         `json:"gsd_home,omitempty"`
	SourceKind          SourceKind                                     `json:"source_kind,omitempty"`
	GSDHomeProvenance   *BootstrapSourceProvenance                     `json:"gsd_home_provenance,omitempty"`
	Preset              string                                         `json:"preset"`
	PackRequest         string                                         `json:"pack_request,omitempty"`
	AcquisitionPolicy   AcquisitionPolicy                              `json:"acquisition_policy"`
	SelectedPacks       []string                                       `json:"selected_packs"`
	PackChecklist       []PackDetection                                `json:"pack_checklist"`
	RuntimeDistribution map[string]RuntimeDistribution                 `json:"runtime_distribution,omitempty"`
	Actions             []PlannedBootstrapAction                       `json:"planned_actions"`
	Register            string                                         `json:"register"`
	RegisterAuthority   string                                         `json:"register_authority"`
	DryRun              bool                                           `json:"dry_run"`
	Force               bool                                           `json:"force,omitempty"`
	Offline             bool                                           `json:"offline,omitempty"`
	SkipPackBinaries    bool                                           `json:"skip_pack_binaries,omitempty"`
	EmitJSON            bool                                           `json:"emit_json,omitempty"`
	ReleaseURL          string                                         `json:"release_url,omitempty"`
	PackReleaseBaseURL  string                                         `json:"pack_release_base_url,omitempty"`
	PackAuthToken       string                                         `json:"-"`
	BacklogitReleaseTag string                                         `json:"backlogit_release_tag,omitempty"`
	BacklogitSHA256     string                                         `json:"backlogit_sha256,omitempty"`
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
	out.ArchiveBinaryCandidates = slices.Clone(in.ArchiveBinaryCandidates)
	out.AssetPatterns = maps.Clone(in.AssetPatterns)
	for platform, patterns := range in.AssetPatterns {
		out.AssetPatterns[platform] = slices.Clone(patterns)
	}
	out.BaselineSHA256 = maps.Clone(in.BaselineSHA256)
	return out
}

func cloneBootstrapPlan(plan *BootstrapPlan) *BootstrapPlan {
	frozen := *plan
	if plan.GSDHomeProvenance != nil {
		provenance := *plan.GSDHomeProvenance
		frozen.GSDHomeProvenance = &provenance
	}
	frozen.SelectedPacks = slices.Clone(plan.SelectedPacks)
	frozen.PackChecklist = slices.Clone(plan.PackChecklist)
	frozen.Actions = slices.Clone(plan.Actions)
	frozen.RuntimeDistribution = maps.Clone(plan.RuntimeDistribution)
	for id, distribution := range plan.RuntimeDistribution {
		frozen.RuntimeDistribution[id] = cloneRuntimeDistribution(distribution)
	}
	return &frozen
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
	last     int
}

func (e *bootstrapActionExecutor) run(name string, work func(context.Context) error) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	if e.plan == nil {
		return nil
	}
	var action *PlannedBootstrapAction
	for i := range e.plan.Actions {
		if e.plan.Actions[i].Name == name {
			if i < e.last {
				return fmt.Errorf("bootstrap action %q executed out of order", name)
			}
			action = &e.plan.Actions[i]
			e.last = i + 1
			break
		}
	}
	if action == nil {
		return nil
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
	if err := revalidateBootstrapSource(e.ctx, e.plan); err != nil {
		if e.observer != nil {
			e.observer.OnActionComplete(e.ctx, *action, err)
		}
		return err
	}
	err := work(e.ctx)
	if e.observer != nil {
		e.observer.OnActionComplete(e.ctx, *action, err)
	}
	return err
}

func (p *BootstrapPlan) installOptions() InstallOptions {
	return InstallOptions{
		Workspace: p.Workspace,
		Preset:    p.Preset,
		Packs:     p.PackRequest,
		// Keep the frozen selected set authoritative; PackRequest only preserves
		// operator-facing compatibility aliases for warning emission.
		Register:            p.Register,
		HomePath:            p.GSDHome,
		DryRun:              p.DryRun,
		Force:               p.Force,
		Offline:             p.Offline,
		SkipPackBinaries:    p.SkipPackBinaries,
		EmitJSON:            p.EmitJSON,
		ReleaseURL:          p.ReleaseURL,
		PackReleaseBaseURL:  p.PackReleaseBaseURL,
		PackAuthToken:       p.PackAuthToken,
		BacklogitReleaseTag: p.BacklogitReleaseTag,
		BacklogitSHA256:     p.BacklogitSHA256,
		RegisterFn:          p.RegisterRunner,
		planned:             p,
	}
}

func captureBootstrapSourceProvenance(home string) (*BootstrapSourceProvenance, error) {
	home = strings.TrimSpace(home)
	if home == "" {
		return nil, nil
	}
	abs, err := filepath.Abs(home)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(abs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, fmt.Errorf("bootstrap source %s is not a regular file or safe directory", abs)
	}
	b, err := bundle.Open(abs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.Close() }()
	kind := "directory"
	roots := append([]string(nil), bundle.BundledRoots...)
	if b.IsZip() {
		kind = "archive"
		roots = []string{""}
	}
	seen := make(map[string]bool)
	var paths []string
	for _, root := range roots {
		listed, err := b.List(root)
		if err != nil {
			return nil, err
		}
		for _, rel := range listed {
			if !seen[rel] {
				seen[rel] = true
				paths = append(paths, rel)
			}
		}
	}
	sort.Strings(paths)
	digest := ""
	if kind == "archive" {
		digest, err = sha256FileHex(abs)
		if err != nil {
			return nil, err
		}
	} else {
		h := sha256.New()
		for _, rel := range paths {
			raw, err := b.ReadFile(rel)
			if err != nil {
				return nil, err
			}
			_, _ = fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(raw))
			_, _ = h.Write(raw)
		}
		digest = hex.EncodeToString(h.Sum(nil))
	}
	identitySum := sha256.Sum256([]byte(kind + "\x00" + abs + "\x00" + digest))
	return &BootstrapSourceProvenance{
		Path: abs, Kind: kind, Digest: digest,
		Identity: hex.EncodeToString(identitySum[:]),
	}, nil
}

func registrationAuthority(register string, runner func(string, string, io.Writer, io.Writer) int) string {
	if register == "none" || runner == nil {
		return ""
	}
	pc := reflect.ValueOf(runner).Pointer()
	name := "anonymous"
	if fn := runtime.FuncForPC(pc); fn != nil {
		name = fn.Name()
	}
	sum := sha256.Sum256([]byte(register + "\x00" + name + "\x00" + fmt.Sprintf("%x", pc)))
	return hex.EncodeToString(sum[:])
}

func revalidateBootstrapSource(ctx context.Context, plan *BootstrapPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if plan.GSDHome == "" {
		if plan.GSDHomeProvenance != nil || plan.SourceKind != sourceMissing {
			return errors.New("empty bootstrap source must retain empty kind and provenance")
		}
		return nil
	}
	if plan.GSDHomeProvenance == nil {
		return errors.New("bootstrap plan is missing frozen source provenance")
	}
	current, err := captureBootstrapSourceProvenance(plan.GSDHome)
	if err != nil {
		return err
	}
	want := plan.GSDHomeProvenance
	if current == nil || current.Identity != want.Identity ||
		current.Path != want.Path || current.Kind != want.Kind || current.Digest != want.Digest {
		return errors.New("bootstrap source changed after planning")
	}
	switch plan.SourceKind {
	case sourceExplicitUnpacked:
		if current.Kind == "directory" {
			return nil
		}
	case sourceExplicitArchive, sourceWorkspaceArchive, sourceExecutableArchive:
		if current.Kind == "archive" {
			return nil
		}
	}
	return errors.New("bootstrap source kind does not match frozen provenance")
}

func sealBootstrapPlan(plan *BootstrapPlan) error {
	if plan == nil {
		return errors.New("bootstrap plan is required")
	}
	plan.RegisterAuthority = registrationAuthority(plan.Register, plan.RegisterRunner)
	payload := struct {
		SchemaVersion       string
		Workspace           string
		GSDHome             string
		SourceKind          SourceKind
		GSDHomeProvenance   *BootstrapSourceProvenance
		Preset              string
		PackRequest         string
		AcquisitionPolicy   AcquisitionPolicy
		SelectedPacks       []string
		PackChecklist       []PackDetection
		RuntimeDistribution map[string]RuntimeDistribution
		Actions             []PlannedBootstrapAction
		Register            string
		RegisterAuthority   string
		DryRun              bool
		Force               bool
		Offline             bool
		SkipPackBinaries    bool
		EmitJSON            bool
		ReleaseURL          string
		PackReleaseBaseURL  string
		BacklogitReleaseTag string
		BacklogitSHA256     string
		SecretDigest        string
	}{
		SchemaVersion:       plan.SchemaVersion,
		Workspace:           plan.Workspace,
		GSDHome:             plan.GSDHome,
		SourceKind:          plan.SourceKind,
		GSDHomeProvenance:   plan.GSDHomeProvenance,
		Preset:              plan.Preset,
		PackRequest:         plan.PackRequest,
		AcquisitionPolicy:   plan.AcquisitionPolicy,
		SelectedPacks:       plan.SelectedPacks,
		PackChecklist:       plan.PackChecklist,
		RuntimeDistribution: plan.RuntimeDistribution,
		Actions:             plan.Actions,
		Register:            plan.Register,
		RegisterAuthority:   plan.RegisterAuthority,
		DryRun:              plan.DryRun,
		Force:               plan.Force,
		Offline:             plan.Offline,
		SkipPackBinaries:    plan.SkipPackBinaries,
		EmitJSON:            plan.EmitJSON,
		ReleaseURL:          plan.ReleaseURL,
		PackReleaseBaseURL:  plan.PackReleaseBaseURL,
		BacklogitReleaseTag: plan.BacklogitReleaseTag,
		BacklogitSHA256:     plan.BacklogitSHA256,
	}
	secretSum := sha256.Sum256([]byte(plan.PackAuthToken))
	payload.SecretDigest = hex.EncodeToString(secretSum[:])
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	plan.PlanDigest = hex.EncodeToString(sum[:])
	identity := sha256.Sum256([]byte(plan.SchemaVersion + "\x00" + plan.PlanDigest))
	plan.PlanIdentity = hex.EncodeToString(identity[:])
	return nil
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
	home, sourceKind, err := resolveInstallHomeSource(opts.HomePath, workspaceAbs)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	sourceBefore, err := captureBootstrapSourceProvenance(home)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	entries, err := loadPackRegistry(home)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	sourceAfter, err := captureBootstrapSourceProvenance(home)
	if err != nil {
		return nil, ExitBootstrap, err
	}
	if (sourceBefore == nil) != (sourceAfter == nil) ||
		(sourceBefore != nil && (sourceBefore.Identity != sourceAfter.Identity ||
			sourceBefore.Path != sourceAfter.Path ||
			sourceBefore.Kind != sourceAfter.Kind ||
			sourceBefore.Digest != sourceAfter.Digest)) {
		return nil, ExitBootstrap, errors.New("bootstrap source changed during registry inspection")
	}
	checklist := make([]PackDetection, 0, 4)
	for _, pack := range []string{"backlogit", "engram", "kbdb", "testdrive"} {
		if pack == "backlogit" && opts.SkipPackBinaries {
			checklist = append(checklist, skippedBacklogitDetection())
			continue
		}
		checklist = append(checklist, inspectPack(workspaceAbs, pack))
	}
	return &WorkspaceInspection{
		SchemaVersion:     "1.0.0",
		Workspace:         workspaceAbs,
		GSDHome:           home,
		SourceKind:        sourceKind,
		GSDHomeProvenance: sourceAfter,
		PackChecklist:     checklist,
		PackRegistry:      entries,
		options:           opts,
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
	sourceKind := inspection.SourceKind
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
	approval, err := resolveBacklogitApproval(opts, selected)
	if err != nil {
		return nil, ExitPreflight, err
	}
	runtimeDistributions := make(map[string]RuntimeDistribution)
	for _, pack := range selected {
		entry, ok := byID[pack]
		if !ok {
			return nil, ExitScaffold, fmt.Errorf("selected pack %q is absent from the frozen registry", pack)
		}
		switch {
		case entry.RuntimeDistribution == nil:
			if pack != "testdrive" {
				return nil, ExitBootstrap, fmt.Errorf("selected pack %q is missing runtime_distribution", pack)
			}
		case pack == "backlogit":
			runtimeDistributions[pack] = *compiledBacklogitDistribution()
		default:
			if err := validatePackDestination(pack, entry.RuntimeDistribution); err != nil {
				return nil, ExitBootstrap, err
			}
			runtimeDistributions[pack] = cloneRuntimeDistribution(*entry.RuntimeDistribution)
		}
	}
	actions := []PlannedBootstrapAction{{Name: "write-runtime-ignore", Description: "Write workspace runtime ignore rules before activation"}}
	if inspection.GSDHome == "" {
		actions = append(actions, PlannedBootstrapAction{Name: "bootstrap-runtime", Description: "Acquire and activate the verified GSD runtime"})
	} else {
		actions = append(actions, PlannedBootstrapAction{Name: "activate-runtime", Description: "Activate the frozen GSD runtime source"})
	}
	if opts.Register != "none" {
		actions = append(actions, PlannedBootstrapAction{Name: "register:" + opts.Register, Description: "Register the frozen workspace target"})
	}
	for _, pack := range selected {
		if _, ok := runtimeDistributions[pack]; ok {
			actions = append(actions, PlannedBootstrapAction{Name: "provision-pack:" + pack, Description: "Retain or provision the selected pack binary"})
		}
	}
	actions = append(actions,
		PlannedBootstrapAction{Name: "scaffold-config", Description: "Write or preserve .gsd/config.yaml"},
		PlannedBootstrapAction{Name: "scaffold-runtime-surfaces", Description: "Create runnable env, startup, MCP, and bootstrap files"},
		PlannedBootstrapAction{Name: "verify-workspace", Description: "Verify the installed workspace when a manifest exists"},
	)
	provenance, err := captureBootstrapSourceProvenance(inspection.GSDHome)
	if err != nil {
		return nil, ExitBootstrap, fmt.Errorf("freeze bootstrap source provenance: %w", err)
	}
	if (provenance == nil) != (inspection.GSDHomeProvenance == nil) ||
		(provenance != nil && inspection.GSDHomeProvenance != nil &&
			(provenance.Identity != inspection.GSDHomeProvenance.Identity ||
				provenance.Path != inspection.GSDHomeProvenance.Path ||
				provenance.Kind != inspection.GSDHomeProvenance.Kind ||
				provenance.Digest != inspection.GSDHomeProvenance.Digest)) {
		return nil, ExitBootstrap, errors.New("bootstrap source changed after registry inspection")
	}
	plan := &BootstrapPlan{
		SchemaVersion:       "1.0.0",
		Workspace:           inspection.Workspace,
		GSDHome:             inspection.GSDHome,
		SourceKind:          sourceKind,
		GSDHomeProvenance:   provenance,
		Preset:              opts.Preset,
		PackRequest:         opts.Packs,
		AcquisitionPolicy:   policy,
		SelectedPacks:       append([]string(nil), selected...),
		PackChecklist:       append([]PackDetection(nil), checklist...),
		RuntimeDistribution: runtimeDistributions,
		Actions:             actions,
		Register:            opts.Register,
		RegisterAuthority:   registrationAuthority(opts.Register, opts.RegisterFn),
		DryRun:              opts.DryRun,
		Force:               opts.Force,
		Offline:             opts.Offline,
		SkipPackBinaries:    opts.SkipPackBinaries,
		EmitJSON:            opts.EmitJSON,
		ReleaseURL:          opts.ReleaseURL,
		PackReleaseBaseURL:  opts.PackReleaseBaseURL,
		PackAuthToken:       opts.PackAuthToken,
		BacklogitReleaseTag: approval.Tag,
		BacklogitSHA256:     approval.SHA256,
		RegisterRunner:      opts.RegisterFn,
	}
	if err := sealBootstrapPlan(plan); err != nil {
		return nil, ExitBootstrap, fmt.Errorf("seal bootstrap plan: %w", err)
	}
	return plan, ExitOK, nil
}

func validateBootstrapPlanActions(plan *BootstrapPlan) error {
	allowed := map[string]bool{
		"write-runtime-ignore":      true,
		"bootstrap-runtime":         true,
		"activate-runtime":          true,
		"scaffold-config":           true,
		"scaffold-runtime-surfaces": true,
		"verify-workspace":          true,
	}
	allowed["register:"+plan.Register] = true
	for _, pack := range plan.SelectedPacks {
		allowed["provision-pack:"+pack] = true
	}
	actionRank := func(name string) int {
		switch {
		case name == "write-runtime-ignore":
			return 0
		case name == "bootstrap-runtime" || name == "activate-runtime":
			return 1
		case name == "register:"+plan.Register:
			return 2
		case strings.HasPrefix(name, "provision-pack:"):
			return 3
		case name == "scaffold-config":
			return 4
		case name == "scaffold-runtime-surfaces":
			return 5
		case name == "verify-workspace":
			return 6
		default:
			return -1
		}
	}
	seen := make(map[string]bool)
	lastRank := -1
	runtimeActionSeen := false
	lastProvisionPack := -1
	planPackRank := make(map[string]int, len(plan.SelectedPacks))
	for i, pack := range plan.SelectedPacks {
		planPackRank[pack] = i
		if dist, ok := plan.RuntimeDistribution[pack]; ok {
			if err := validatePackDestination(pack, &dist); err != nil {
				return err
			}
			if pack == "backlogit" {
				if err := validateBacklogitDistribution(dist); err != nil {
					return err
				}
			}
		}
	}
	for _, action := range plan.Actions {
		if strings.TrimSpace(action.Name) == "" {
			return errors.New("bootstrap plan contains an empty action")
		}
		if !allowed[action.Name] {
			return fmt.Errorf("unknown bootstrap plan action %q", action.Name)
		}
		if seen[action.Name] {
			return fmt.Errorf("duplicate bootstrap plan action %q", action.Name)
		}
		if strings.HasPrefix(action.Name, "provision-pack:") {
			pack := strings.TrimPrefix(action.Name, "provision-pack:")
			if _, ok := plan.RuntimeDistribution[pack]; !ok {
				return fmt.Errorf("bootstrap plan action %q is missing frozen pack authority", action.Name)
			}
			packRank, ok := planPackRank[pack]
			if !ok || packRank < lastProvisionPack {
				return fmt.Errorf("bootstrap plan action %q is out of canonical pack order", action.Name)
			}
			lastProvisionPack = packRank
		}
		rank := actionRank(action.Name)
		if rank < lastRank {
			return fmt.Errorf("bootstrap plan action %q is out of canonical order", action.Name)
		}
		lastRank = rank
		if action.Name == "bootstrap-runtime" || action.Name == "activate-runtime" {
			if runtimeActionSeen {
				return errors.New("bootstrap plan has multiple runtime activation actions")
			}
			runtimeActionSeen = true
		}
		seen[action.Name] = true
	}
	return nil
}

// ExecuteBootstrapPlan executes only the immutable plan authority.
func ExecuteBootstrapPlan(ctx context.Context, plan *BootstrapPlan, observer InstallObserver) (*InstallReport, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, ExitPreflight, err
	}
	if plan == nil || plan.SchemaVersion != "1.0.0" {
		return nil, ExitPreflight, errors.New("invalid bootstrap plan")
	}
	// Verify and execute the same private snapshot. In particular, observer
	// callbacks may hold and edit the caller's plan while actions are running.
	plan = cloneBootstrapPlan(plan)
	if strings.TrimSpace(plan.PlanDigest) == "" || strings.TrimSpace(plan.PlanIdentity) == "" {
		return nil, ExitPreflight, errors.New("bootstrap plan is not sealed")
	}
	if plan.RegisterAuthority != registrationAuthority(plan.Register, plan.RegisterRunner) {
		return nil, ExitPreflight, errors.New("bootstrap plan registration authority changed after sealing")
	}
	wantDigest, wantIdentity := plan.PlanDigest, plan.PlanIdentity
	if err := sealBootstrapPlan(plan); err != nil {
		return nil, ExitPreflight, err
	}
	if plan.PlanDigest != wantDigest || plan.PlanIdentity != wantIdentity {
		return nil, ExitPreflight, errors.New("bootstrap plan changed after sealing")
	}
	if err := validateBootstrapPlanActions(plan); err != nil {
		return nil, ExitPreflight, err
	}
	info, err := os.Lstat(plan.Workspace)
	if err != nil || !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(plan.Workspace) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, ExitPreflight, fmt.Errorf("bootstrap workspace is unavailable: %v", err)
	}
	if plan.GSDHome != "" {
		if plan.GSDHomeProvenance == nil {
			return nil, ExitBootstrap, errors.New("bootstrap plan is missing frozen source provenance")
		}
		current, provenanceErr := captureBootstrapSourceProvenance(plan.GSDHome)
		if provenanceErr != nil {
			return nil, ExitBootstrap, provenanceErr
		}
		if current == nil || current.Identity != plan.GSDHomeProvenance.Identity ||
			current.Path != plan.GSDHomeProvenance.Path ||
			current.Kind != plan.GSDHomeProvenance.Kind ||
			current.Digest != plan.GSDHomeProvenance.Digest {
			return nil, ExitBootstrap, errors.New("bootstrap source changed after planning")
		}
		b, openErr := bundle.Open(plan.GSDHome)
		if openErr != nil {
			return nil, ExitBootstrap, openErr
		}
		completeErr := bundle.ValidateInstallCompleteness(b)
		closeErr := b.Close()
		if completeErr != nil {
			return nil, ExitBootstrap, completeErr
		}
		if closeErr != nil {
			return nil, ExitBootstrap, closeErr
		}
	}
	if err := revalidateBootstrapSource(ctx, plan); err != nil {
		return nil, ExitBootstrap, err
	}
	stdout, stderr := plan.stdout, plan.stderr
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	report, code := runInstallExecution(ctx, plan.installOptions(), stdout, stderr, observer)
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
