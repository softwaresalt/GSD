package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/detectors/art"
	"github.com/softwaresalt/GSD/internal/detectors/doc"
	"github.com/softwaresalt/GSD/internal/detectors/par"
	"github.com/softwaresalt/GSD/internal/detectors/rc"
	"github.com/softwaresalt/GSD/internal/filebudget"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/gitops"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/telemetry"
	"github.com/softwaresalt/GSD/internal/testgraph"
	"github.com/softwaresalt/GSD/internal/workflow"
)

// GateUsage is the `gsd gate` usage text.
const GateUsage = `gsd gate — deterministic lifecycle gates

Subcommands:
  check              Run deterministic validation gates on modified files (pre_task_completion).
  file-budgets       Read-only admission: --shipment ID [--revision REF] | --task ID | --stdin [--record].
  pre-review         Run detector-based pre-review analysis on the current diff.
  size               Estimate a task's T-shirt size and write it back (pre_execution).
  copilot-review     Fail-closed pre-merge gate: Copilot review complete for HEAD + threads resolved.
  pipeline-topology  Deterministic shipment/worktree topology gate.
  dag-readiness      Read-only ready-set/critical-path/downstream-dependents report.
  closure-evidence   Write-time validation of a post-merge closure artifact.
  line-endings       Fast (<30s) non-mutating newline and UTF-8 BOM preflight.
  leaf-diff          Two-point leaf dispatch snapshot capture and surface-bounds verification.
  cadence-check      Validate structured plan cadence and RED receipts.
  suite-governance   Apply pinned suite-governance policy and waivers.
  provenance-check   Validate milestone Git and receipt provenance.
  capability-reuse   Reuse or validate session/phase capability state.
  progress-report    Report deliverable vs support/repair progress.
  review-governance  Apply tiered review precedence and evidence preflight.

Copilot review:
  gsd gate copilot-review <pr> --repo <owner/name> [--enforcement auto|required|disabled]
    [--max-wait <seconds>] [--workspace <path>] [--json] [--force]
    [--gh <absolute-path>] [--operator-reason <reason> | --reason <reason>]
  --force, --enforcement disabled, and --gh require an operator reason.

Pre-review:
  gsd gate pre-review --base <ref> [--json] [--format toon|json]

Check / Line-endings:
  gsd gate check [--base <ref>] [--workspace <path>] [--json]
  gsd gate line-endings [--base <ref>] [--path <path>] [--workspace <path>] [--json]
`

func runGate(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, GateUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "check":
		return runGateCheck(rest, stdout, stderr)
	case "file-budgets":
		return runGateFileBudgets(rest, os.Stdin, stdout, stderr)
	case "pre-review":
		return runGatePreReview(rest, stdout, stderr)
	case "skillc-evidence":
		return runGateSkillCEvidence(rest, stdout, stderr)
	case "size":
		return runGateSize(rest, stdout, stderr)
	case "copilot-review":
		return runGateCopilotReview(rest, stdout, stderr)
	case "pipeline-topology":
		return runGatePipelineTopology(rest, stdout, stderr)
	case "line-endings":
		return runGateLineEndings(rest, stdout, stderr)
	case "leaf-diff":
		return runGateLeafDiff(rest, stdout, stderr)
	case "dag-readiness":
		return runGateDAGReadiness(rest, stdout, stderr)
	case "closure-evidence":
		return runGateClosureEvidence(rest, stdout, stderr)
	case "cadence-check":
		return runGateCadenceCheck(rest, stdout, stderr)
	case "suite-governance":
		return runGateSuiteGovernance(rest, stdout, stderr)
	case "provenance-check":
		return runGateProvenanceCheck(rest, stdout, stderr)
	case "capability-reuse":
		return runGateCapabilityReuse(rest, stdout, stderr)
	case "progress-report":
		return runGateProgressReport(rest, stdout, stderr)
	case "review-governance":
		return runGateReviewGovernance(rest, stdout, stderr)
	default:
		writef(stderr, "Unknown gate subcommand: %s\n", sub)
		write(stderr, GateUsage)
		return 2
	}
}

func runGateFileBudgets(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	const usage = "Usage: gsd gate file-budgets [--workspace PATH] (--shipment ID [--revision REF] | --task ID | --stdin [--task ID] [--record]) [--json|--format toon|json|text]\n"
	_, normalized, formatErr := parseExtendedOutputFormat(args)
	if formatErr == nil && fileBudgetHelp(normalized) {
		write(stdout, usage)
		return 0
	}
	flags, err := parseCommandFlags(args, map[string]bool{"--workspace": true, "--shipment": true, "--task": true, "--revision": true}, map[string]bool{"--stdin": true, "--record": true}, FormatText)
	if err == nil {
		err = allowCommandFormats(flags, FormatText, FormatJSON, FormatTOON)
	}
	if err == nil {
		shipment, task, proposed := flags.values["--shipment"], flags.values["--task"], flags.bools["--stdin"]
		switch {
		case shipment != "" && (task != "" || proposed):
			err = errors.New("--shipment cannot be combined with --task or --stdin")
		case flags.bools["--record"] && !proposed:
			err = errors.New("--record requires --stdin")
		case flags.values["--revision"] != "" && shipment == "":
			err = errors.New("--revision requires --shipment")
		case shipment == "" && task == "" && !proposed:
			err = errors.New("specify --shipment ID, --task ID, or --stdin")
		}
	}
	if err != nil {
		writeln(stderr, err)
		write(stderr, usage)
		return 2
	}
	workspace, err := lifecycleWorkspace(flags)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	type result struct {
		Status   string                 `json:"status"`
		Shipment string                 `json:"shipment,omitempty"`
		Tasks    []gates.TaskFileBudget `json:"tasks"`
		Message  string                 `json:"message,omitempty"`
	}
	report := result{Status: "pass", Shipment: flags.values["--shipment"], Tasks: []gates.TaskFileBudget{}}
	task := flags.values["--task"]
	switch {
	case flags.bools["--stdin"]:
		raw, readErr := io.ReadAll(io.LimitReader(stdin, (1<<20)+1))
		if readErr != nil {
			err = fmt.Errorf("read proposed task body: %w", readErr)
		} else if len(raw) > 1<<20 {
			err = errors.New("proposed task body exceeds 1 MiB")
		} else {
			body := string(raw)
			if !utf8.Valid(raw) {
				err = errors.New("file is not valid UTF-8")
			} else if flags.bools["--record"] {
				body, err = filebudget.Body(raw)
			}
			if err == nil {
				paths, admitErr := filebudget.Admit(body)
				entry := gates.TaskFileBudget{ID: task, Status: "pass", Paths: paths}
				if admitErr != nil {
					entry.Status, entry.Message = "fail", admitErr.Error()
					err = admitErr
				}
				report.Tasks = append(report.Tasks, entry)
			}
		}
		if err != nil && task != "" {
			err = fmt.Errorf("%s: %w", task, err)
		}
	case task != "":
		var entry gates.TaskFileBudget
		entry, err = gates.CheckTaskFileBudget(workspace, task)
		if err != nil {
			entry.Status, entry.Message = "fail", err.Error()
		}
		report.Tasks = append(report.Tasks, entry)
	default:
		if revision := flags.values["--revision"]; revision != "" {
			report.Tasks, err = gates.ShipmentFileBudgetsAtRevision(workspace, report.Shipment, revision)
		} else {
			report.Tasks, err = gates.ShipmentFileBudgets(workspace, report.Shipment)
		}
	}
	if err != nil {
		report.Status, report.Message = "fail", err.Error()
	}
	if flags.format == FormatText {
		writeln(stdout, "file-budgets: "+report.Status)
		for _, entry := range report.Tasks {
			writef(stdout, "  %s: %s", entry.ID, entry.Status)
			if entry.Message != "" {
				writef(stdout, " (%s)", entry.Message)
			}
			writeln(stdout)
		}
		if report.Message != "" {
			writeln(stderr, report.Message)
		}
	} else if rc := workflow.EmitValue(report, outputFormatName(flags.format), stdout, stderr); rc != 0 {
		return rc
	}
	if err != nil {
		return 1
	}
	return 0
}

func fileBudgetHelp(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "--shipment", "--task", "--revision", "--format":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
			}
		case "help", "--help", "-h":
			return true
		}
	}
	return false
}

func runGateLeafDiff(args []string, stdout, stderr io.Writer) int {
	workspace, capture, verify := ".", "", ""
	committedHead := ""
	var allowed []string
	allowedProvided, allowProduction, emitJSON := false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			emitJSON = true
		case a == "--workspace" || a == "--capture" || a == "--verify" || a == "--allowed-paths" || a == "--owned" || a == "--head":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", a)
				return 2
			}
			switch a {
			case "--workspace":
				workspace = args[i]
			case "--head":
				committedHead = args[i]
			case "--capture":
				capture = args[i]
			case "--verify":
				verify = args[i]
			case "--allowed-paths", "--owned":
				allowedProvided = true
				if args[i] != "" {
					allowed = append(allowed, strings.Split(args[i], ",")...)
				}
			}
		case strings.HasPrefix(a, "--allow-production-delta="):
			var err error
			allowProduction, err = strconv.ParseBool(strings.TrimPrefix(a, "--allow-production-delta="))
			if err != nil {
				writeln(stderr, "Invalid --allow-production-delta")
				return 2
			}
		default:
			writef(stderr, "Unknown leaf-diff argument: %s\n", a)
			return 2
		}
	}
	if (capture == "") == (verify == "") || (verify != "" && !allowedProvided) || (capture != "" && committedHead != "") {
		writeln(stderr, "Specify exactly one of --capture or --verify; verification requires --allowed-paths")
		return 2
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		writef(stderr, "workspace: %v\n", err)
		return 2
	}
	file := capture
	if verify != "" {
		file = verify
	}
	resolved, err := safefs.ResolveContainedPath(root, file)
	if err != nil {
		writef(stderr, "snapshot path: %v\n", err)
		return 2
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		writeln(stderr, "invalid snapshot path")
		return 2
	}
	rel = filepath.ToSlash(rel)
	if capture != "" {
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			writef(stderr, "snapshot directory: %v\n", err)
			return 2
		}
		pre, err := gates.CaptureLeafDispatchSnapshot(root)
		if err != nil {
			writef(stderr, "snapshot capture: %v\n", err)
			return 2
		}
		if _, exists := pre.Paths[rel]; exists {
			writeln(stderr, "snapshot path already exists")
			return 2
		}
		pre.CapturePath = rel
		raw, err := json.MarshalIndent(pre, "", "  ")
		if err != nil {
			writef(stderr, "snapshot encoding: %v\n", err)
			return 2
		}
		_, err = safefs.CASWriteWithBackoff(context.Background(), root, rel, safefs.CASBackoffConfig{}, func(state safefs.FilePreState) ([]byte, error) {
			if state.Exists {
				return nil, errors.New("snapshot path already exists")
			}
			return append(raw, '\n'), nil
		})
		if err != nil {
			writef(stderr, "snapshot write: %v\n", err)
			return 2
		}
		if emitJSON {
			b, _ := json.Marshal(map[string]any{"status": "captured", "snapshot_file": rel, "head_sha": pre.HeadSHA, "path_count": len(pre.Paths)})
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Leaf snapshot captured: %s\n", rel)
		}
		return 0
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		writeln(stderr, "snapshot is missing, unsafe, or oversized")
		return 2
	}
	before, err := safefs.CaptureFilePreState(root, rel)
	if err != nil || !before.Exists || before.Size > 64<<20 {
		writef(stderr, "snapshot read unavailable: %v\n", err)
		return 2
	}
	var pre gates.LeafDispatchSnapshot
	if err := json.Unmarshal(before.RawBytes, &pre); err != nil || pre.CapturePath != rel {
		writeln(stderr, "invalid or mismatched snapshot")
		return 2
	}
	if _, exists := pre.Paths[rel]; exists {
		writeln(stderr, "snapshot path existed before capture")
		return 2
	}
	var delta *gates.LeafDeltaReport
	if committedHead == "" {
		delta, err = gates.ComputeLeafDelta(root, &pre)
	} else {
		delta, err = gates.ComputeLeafDeltaAtHead(root, &pre, committedHead)
	}
	if err != nil {
		writef(stderr, "leaf delta: %v\n", err)
		return 2
	}
	after, err := safefs.CaptureFilePreState(root, rel)
	if err != nil || !after.Exists || before.SHA256Hex != after.SHA256Hex || before.Mode != after.Mode {
		writeln(stderr, "snapshot changed during verification")
		return 2
	}
	var changed []string
	for _, name := range delta.ChangedPaths {
		if name != rel {
			changed = append(changed, name)
		}
	}
	delta.ChangedPaths = changed
	check := gates.VerifyLeafSurfaceBounds(delta, allowed, allowProduction)
	if emitJSON {
		b, _ := json.Marshal(map[string]any{"status": check.Status, "token": check.Token, "message": check.Message, "details": check.Details, "delta": delta})
		writeln(stdout, string(b))
	} else {
		writef(stdout, "%s: %s\n", check.Token, check.Message)
	}
	if check.Status != "passed" {
		return 1
	}
	return 0
}

func parseBaseFlag(args []string, i *int, baseRef *string, baseProvided *bool, stderr io.Writer) bool {
	arg := args[*i]
	if *baseProvided {
		writeln(stderr, "Duplicate --base flag")
		return false
	}
	var val string
	if arg == "--base" {
		*i++
		if *i >= len(args) {
			writeln(stderr, "Missing value for --base")
			return false
		}
		val = args[*i]
	} else {
		val = strings.TrimPrefix(arg, "--base=")
	}
	if strings.TrimSpace(val) == "" {
		writeln(stderr, "Empty value for --base")
		return false
	}
	*baseRef = val
	*baseProvided = true
	return true
}

func validateLineEndingFilterPaths(paths []string) error {
	for _, raw := range paths {
		p := filepath.ToSlash(raw)
		if p == "" || path.IsAbs(p) || filepath.IsAbs(raw) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, ":") {
			return fmt.Errorf("invalid workspace path %q", raw)
		}
	}
	return nil
}

func filterPathsByPrefixes(changed, prefixes []string) []string {
	if len(prefixes) == 0 {
		return changed
	}
	var matched []string
	for _, c := range changed {
		cs := filepath.ToSlash(c)
		for _, rawP := range prefixes {
			ps := strings.TrimSuffix(filepath.ToSlash(rawP), "/")
			if ps == "." || cs == ps || strings.HasPrefix(cs, ps+"/") {
				matched = append(matched, c)
				break
			}
		}
	}
	return matched
}

func runGateLineEndings(args []string, stdout, stderr io.Writer) int {
	workspace := "."
	emitJSON := false
	var paths []string
	var baseRef string
	baseProvided := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			emitJSON = true
		case arg == "--workspace":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case arg == "--path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --path")
				return 2
			}
			paths = append(paths, args[i])
		case arg == "--base" || strings.HasPrefix(arg, "--base="):
			if !parseBaseFlag(args, &i, &baseRef, &baseProvided, stderr) {
				return 2
			}
		default:
			writef(stderr, "Unknown line-endings argument: %s\n", arg)
			return 2
		}
	}
	if err := validateLineEndingFilterPaths(paths); err != nil {
		writef(stderr, "line-ending preflight: %v\n", err)
		return 2
	}
	var report gates.LineEndingPreflightReport
	if baseProvided {
		changed, err := gates.DiscoverChangedFilesSinceBase(workspace, baseRef)
		if err != nil {
			writef(stderr, "line-ending preflight: %v\n", err)
			return 2
		}
		targetPaths := filterPathsByPrefixes(changed, paths)
		if len(targetPaths) == 0 {
			report = gates.LineEndingPreflightReport{Files: []gates.LineEndingFinding{}}
		} else {
			var rErr error
			report, rErr = gates.EvaluateLineEndingPreflight(workspace, targetPaths)
			if rErr != nil {
				writef(stderr, "line-ending preflight: %v\n", rErr)
				return 2
			}
		}
	} else {
		var err error
		report, err = gates.EvaluateLineEndingPreflight(workspace, paths)
		if err != nil {
			writef(stderr, "line-ending preflight: %v\n", err)
			return 2
		}
	}
	if emitJSON {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return 2
		}
		writeln(stdout, string(raw))
	} else {
		writef(stdout, "CRLF: %d; lone_cr: %d; mixed: %d; BOM: %d; missing_eof_newline_count: %d\n",
			report.CRLFCount, report.LoneCRCount, report.MixedNewlineCount, report.BOMCount, report.MissingEOFNewlineCount)
		for _, p := range report.LoneCRFiles {
			writef(stdout, "lone_cr_file: %s\n", p)
		}
		for _, p := range report.MissingEOFNewlineFiles {
			writef(stdout, "missing_eof_newline_file: %s\n", p)
		}
	}
	if report.HasViolations() {
		return 1
	}
	return 0
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "help" || a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

func runGateCheck(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var baseRef, taskID, shipmentID string
	baseProvided := false
	headRef := "HEAD"
	workspace := "."
	emitJSON := false
	force := false
	noCount := false
	selective := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--base" || strings.HasPrefix(arg, "--base="):
			if !parseBaseFlag(args, &i, &baseRef, &baseProvided, stderr) {
				return 2
			}
		case arg == "--task":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --task")
				return 2
			}
			taskID = args[i]
		case arg == "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentID = args[i]
		case arg == "--selective":
			selective = true
		case arg == "--head":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --head")
				return 2
			}
			headRef = args[i]
		case arg == "--workspace" || arg == "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case arg == "--json":
			emitJSON = true
		case arg == "--force":
			force = true
		case arg == "--no-count":
			noCount = true
		default:
			writef(stderr, "Unknown gate check argument: %s\n", arg)
			return 2
		}
	}
	_ = taskID
	_ = headRef
	if force && noCount {
		writeln(stderr, "--force and --no-count cannot be combined")
		write(stderr, GateUsage)
		return 2
	}
	cfg, err := gates.LoadGateConfig(workspace, "")
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	changed, dErr := gates.DiscoverChangedFilesStrict(workspace, false, baseRef)
	if dErr != nil {
		writef(stderr, "gate check changed-files discovery: %v\n", dErr)
		return 2
	}
	if len(cfg.Checks) == 0 {
		if emitJSON {
			write(stdout, gates.FormatGateReportJSON(nil, 1, cfg.AttemptCeiling))
		} else {
			writeln(stdout, "No validation gates configured; nothing to check.")
		}
		return 0
	}
	if selective || shipmentID != "" {
		if g, bErr := testgraph.Build(workspace, shipmentID, baseRef); bErr == nil {
			for idx := range cfg.Checks {
				if cfg.Checks[idx].CheckType == "test" {
					sel := testgraph.SelectImpacted(g, changed, shipmentID != "", cfg.Checks[idx].Command)
					if sel.NoTestsImpacted {
						cfg.Checks[idx].PathGlobs = []string{"__no_tests_impacted_in_dependency_graph__"}
					} else if sel.Command != "" {
						cfg.Checks[idx].Command = sel.Command
					}
				}
			}
			_, _ = testgraph.Save(g)
		}
	}
	passed, results := gates.RunAllGates(cfg, workspace, changed, nil, false)
	if emitJSON {
		write(stdout, gates.FormatGateReportJSON(results, 1, cfg.AttemptCeiling))
	} else {
		write(stdout, gates.FormatGateReport(results, 1, cfg.AttemptCeiling))
	}
	if !passed && !force {
		return 1
	}
	return 0
}

func runGatePreReview(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var baseRef string
	emitJSON := false
	workspace := "."
	failOnFindings := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--base":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --base")
				return 2
			}
			baseRef = args[i]
		case "--json":
			emitJSON = true
		case "--workspace":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--fail-on-findings":
			failOnFindings = true
		default:
			writef(stderr, "Unknown gate pre-review argument: %s\n", args[i])
			return 2
		}
	}
	if baseRef == "" {
		writeln(stderr, "gate pre-review requires --base <ref>")
		return 2
	}
	if strings.HasPrefix(baseRef, "-") {
		writef(stderr, "Invalid --base ref %q: must not start with '-'\n", baseRef)
		return 2
	}
	report, err := preReviewReport(workspace, baseRef)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		s, _ := detectors.RenderJSONReport(report)
		write(stdout, s)
	} else {
		write(stdout, detectors.RenderMarkdownSummary(report))
	}
	if failOnFindings {
		if summary, ok := report["summary"].(map[string]any); ok {
			if total, _ := summary["total_findings"].(int); total > 0 {
				return 1
			}
		}
	}
	return 0
}

func preReviewReport(workspace, baseRef string) (map[string]any, error) {
	reg, err := art.Register(nil)
	if err == nil {
		reg, err = par.Register(reg)
	}
	if err == nil {
		reg, err = doc.Register(reg)
	}
	if err == nil {
		reg, err = rc.Register(reg)
	}
	if err != nil {
		return nil, err
	}
	changed, err := gates.DiscoverChangedFilesSinceBase(workspace, baseRef)
	if err != nil {
		return nil, fmt.Errorf("gate pre-review changed-files discovery: %w", err)
	}
	ctx := detectors.NewDetectorContext(workspace)
	if changed == nil {
		changed = []string{}
	}
	ctx.TargetFiles = changed
	return detectors.AssembleSignals(reg, ctx, detectors.AssembleOptions{}), nil
}

func runGateSize(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var taskID string
	workspace := "."
	emitJSON := false
	dryRun := false
	strict := false
	backlogitBin := "backlogit"
	complexity := ""
	batchHomogeneity := ""
	filesCount := 1
	estimatedLines := 50

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--backlogit":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --backlogit")
				return 2
			}
			backlogitBin = args[i]
		case "--complexity":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --complexity")
				return 2
			}
			complexity = args[i]
		case "--batch-homogeneity":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --batch-homogeneity")
				return 2
			}
			batchHomogeneity = args[i]
		case "--files-count":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --files-count")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writeln(stderr, "Invalid --files-count")
				return 2
			}
			filesCount = n
		case "--lines":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --lines")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writeln(stderr, "Invalid --lines")
				return 2
			}
			estimatedLines = n
		case "--json":
			emitJSON = true
		case "--dry-run":
			dryRun = true
		case "--strict":
			strict = true
		default:
			if !strings.HasPrefix(arg, "-") && taskID == "" {
				taskID = arg
			} else {
				writef(stderr, "Unknown gate size argument: %s\n", arg)
				return 2
			}
		}
	}
	_ = dryRun
	_ = strict
	_ = backlogitBin
	if taskID == "" {
		writeln(stderr, "gate size requires a <task_id>")
		write(stderr, GateUsage)
		return 2
	}
	sizing, fm := telemetry.ExtractBacklogSizing(workspace, taskID)
	if complexity == "" {
		if rawComp, ok := fm["complexity"].(string); ok && strings.TrimSpace(rawComp) != "" {
			complexity = strings.TrimSpace(rawComp)
		} else if cf, ok := fm["custom_fields"].(map[string]any); ok {
			if rawComp, ok := cf["complexity"].(string); ok {
				complexity = strings.TrimSpace(rawComp)
			}
		}
	}
	if batchHomogeneity == "" {
		if rawHom, ok := fm["batch_homogeneity"].(string); ok && strings.TrimSpace(rawHom) != "" {
			batchHomogeneity = strings.TrimSpace(rawHom)
		} else if cf, ok := fm["custom_fields"].(map[string]any); ok {
			if rawHom, ok := cf["batch_homogeneity"].(string); ok && strings.TrimSpace(rawHom) != "" {
				batchHomogeneity = strings.TrimSpace(rawHom)
			}
		}
	}
	if batchHomogeneity == "" {
		for _, lbl := range sizing.Labels {
			if strings.EqualFold(strings.TrimSpace(lbl), "batch-homogeneity:mechanical") {
				batchHomogeneity = "mechanical"
				break
			}
		}
	}
	est, err := gates.EstimateTaskSizeWithHomogeneity(filesCount, estimatedLines, 1, sizing.DependencyCount, "L", complexity, batchHomogeneity)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		write(stdout, gates.FormatSizeReportJSON(est))
	} else {
		write(stdout, gates.FormatSizeReport(est))
	}
	if est.SplitRequired {
		return 1
	}
	return 0
}

// Seams for hermetic copilot-review gate tests (check, sleep, clock).
var (
	gateReviewCheckFunc                  = gates.RunGhReviewCheckContext
	gateSleepFunc                        = time.Sleep
	gateNowFunc                          = time.Now
	gateReviewPollInterval time.Duration = 15 * time.Second
)

func runGateCopilotReview(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var prStr, repo, customGh, operatorReason string
	enforcement := "auto"
	workspace := "."
	emitJSON := false
	force := false
	maxWaitSec := 0

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--repo":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --repo")
				return 2
			}
			repo = args[i]
		case "--enforcement":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --enforcement")
				return 2
			}
			enforcement = args[i]
		case "--max-wait":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --max-wait")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writef(stderr, "Invalid --max-wait %q: expected a non-negative integer number of seconds\n", args[i])
				return 2
			}
			maxWaitSec = n
		case "--gh":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", arg)
				return 2
			}
			customGh = args[i]
			if customGh == "" {
				writeln(stderr, "Missing value for --gh")
				return 2
			}
		case "--operator-reason", "--reason":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", arg)
				return 2
			}
			operatorReason = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		case "--force":
			force = true
		default:
			if !strings.HasPrefix(arg, "-") && prStr == "" {
				prStr = arg
			} else {
				writef(stderr, "Unknown gate copilot-review argument: %s\n", arg)
				return 2
			}
		}
	}
	if prStr == "" || repo == "" {
		writeln(stderr, "gate copilot-review requires <pr> and --repo <owner/name>")
		write(stderr, GateUsage)
		return 2
	}
	prNum, err := gates.ValidatePRNumberArg(prStr)
	if err != nil {
		writef(stderr, "Invalid PR number: %q: %v\n", prStr, err)
		return 2
	}
	if err := gates.ValidateRepoSlug(repo); err != nil {
		writef(stderr, "Invalid repository: %q: %v\n", repo, err)
		return 2
	}
	if enforcement != "auto" && enforcement != "required" && enforcement != "disabled" {
		writef(stderr, "Invalid --enforcement %q\n", enforcement)
		return 2
	}
	if force || enforcement == "disabled" || customGh != "" {
		if err := gates.ValidateOperatorReason(operatorReason); err != nil {
			writef(stderr, "gate copilot-review: --force, --enforcement disabled, and --gh require explicit operator authorization via --operator-reason <reason>: %v\n", err)
			return 2
		}
	}
	ctx := context.Background()
	if customGh != "" {
		resolvedGh, err := gates.ResolveSafeGhBinary(customGh, workspace)
		if err != nil {
			writef(stderr, "Invalid --gh: %v\n", err)
			return 2
		}
		ctx = gates.WithCustomGhBinary(ctx, resolvedGh)
	}
	if enforcement == "disabled" {
		res := gates.ReviewCheckResult{
			PRNumber:    prNum,
			ReviewState: "DISABLED",
			Passed:      true,
			Summary:     "Copilot review gate is disabled.",
		}
		_, auditErr := gates.AppendCopilotReviewForceAudit(workspace, map[string]any{
			"gate": "copilot-review", "override_kind": "enforcement_disabled",
			"pr_number": prNum, "repo": repo, "enforcement": enforcement,
			"force": force, "custom_gh": customGh, "operator_reason": operatorReason,
			"review_state": res.ReviewState,
		})
		if auditErr != nil {
			res.Passed = false
			res.ReviewState = "AUDIT_FAILED"
			res.Summary = fmt.Sprintf("PR #%d: copilot-review override audit failed closed: %v", prNum, auditErr)
			writeln(stderr, res.Summary)
		}
		if emitJSON {
			write(stdout, gates.FormatReviewReportJSON(res))
		} else {
			write(stdout, gates.FormatReviewReport(res))
		}
		if !res.Passed {
			return 1
		}
		return 0
	}
	required := enforcement == "required"
	var deadline time.Time
	if maxWaitSec > 0 {
		wait := time.Duration(maxWaitSec) * time.Second
		deadline = gateNowFunc().Add(wait)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, wait)
		defer cancel()
	}
	res := gateReviewCheckFunc(ctx, prNum, repo, workspace, required)
	if maxWaitSec > 0 {
		expired := func() bool { return !gateNowFunc().Before(deadline) }
		timeout := func() {
			res.ReviewState = "REVIEW_TIMEOUT"
			res.Passed = false
			res.Summary = fmt.Sprintf("Timed out after %ds waiting for a completed Copilot review of the current head: %s", maxWaitSec, res.Summary)
		}
		for {
			if expired() {
				timeout()
				break
			}
			if res.ReviewState != "WAITING_FOR_REVIEW" {
				break
			}
			gateSleepFunc(min(gateReviewPollInterval, deadline.Sub(gateNowFunc())))
			if expired() {
				timeout()
				break
			}
			res = gateReviewCheckFunc(ctx, prNum, repo, workspace, required)
		}
	}
	if force || customGh != "" {
		origState, origPassed := res.ReviewState, res.Passed
		overrideKind := "custom_gh"
		if force {
			overrideKind = "force"
			if !origPassed && customGh != "" {
				overrideKind = "force_and_custom_gh"
			} else if origPassed {
				// --force was supplied but the gate already passed: still audited,
				// while the pass override below remains conditional on a failure.
				overrideKind = "force_not_required"
				if customGh != "" {
					overrideKind = "force_not_required_and_custom_gh"
				}
			}
		}
		auditPath, auditErr := gates.AppendCopilotReviewForceAudit(workspace, map[string]any{
			"gate": "copilot-review", "override_kind": overrideKind,
			"pr_number": prNum, "repo": repo, "enforcement": enforcement,
			"force": force, "custom_gh": customGh, "operator_reason": operatorReason,
			"original_state": origState, "original_passed": origPassed,
		})
		if auditErr != nil {
			res.Passed = false
			res.ReviewState = "AUDIT_FAILED"
			res.Summary = fmt.Sprintf("PR #%d: copilot-review override audit failed closed: %v", prNum, auditErr)
			writeln(stderr, res.Summary)
		} else if force && !origPassed {
			res.Passed = true
			res.Summary += fmt.Sprintf(" [OPERATOR FORCE OVERRIDE RECORDED: %s]", auditPath)
		}
	}
	if emitJSON {
		write(stdout, gates.FormatReviewReportJSON(res))
	} else {
		write(stdout, gates.FormatReviewReport(res))
	}
	if !res.Passed {
		return 1
	}
	return 0
}

func pipelineTopologyShipmentChecks(workspace, shipment, phase string) (any, []gates.TopologyCheck) {
	return pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, "")
}

func pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, prModeOverride string) (any, []gates.TopologyCheck) {
	var provenance any
	readiness := gates.TopologyCheck{Name: "shipment_readiness", Status: "pass", Message: "no target shipment in ambient mode"}
	if shipment != "" {
		provenance, readiness = gates.EvaluateShipmentSequencingAndReadiness(workspace, shipment, phase)
	}
	return provenance, []gates.TopologyCheck{
		gates.EvaluateActiveShipmentInvariantWithPRMode(workspace, shipment, phase, prModeOverride),
		gates.EvaluateDetectBeforeConsistency(workspace, shipment, phase),
		readiness,
		gates.EvaluateWorktreeTopology(workspace),
	}
}

func runGatePipelineTopology(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	mode := "manual"
	var shipment, phase, grantInvocation, prModeOverride, sessionID string
	workspace := "."
	emitJSON := false
	force := false
	captureBaseline := false
	preDispatch := false
	var ownedPaths []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--mode":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --mode")
				return 2
			}
			mode = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipment = args[i]
		case "--phase":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --phase")
				return 2
			}
			phase = args[i]
		case "--bootstrap-grant-invocation":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --bootstrap-grant-invocation")
				return 2
			}
			grantInvocation = args[i]
		case "--json":
			emitJSON = true
		case "--capture-baseline":
			captureBaseline = true
		case "--pre-dispatch":
			preDispatch = true
		case "--owned-path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --owned-path")
				return 2
			}
			ownedPaths = append(ownedPaths, args[i])
		case "--pr-mode":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --pr-mode")
				return 2
			}
			prModeOverride = args[i]
		case "--session-id":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --session-id")
				return 2
			}
			sessionID = args[i]
		case "--force":
			force = true
		default:
			if strings.HasPrefix(args[i], "--session-id=") {
				if sessionID != "" {
					writeln(stderr, "duplicate --session-id")
					return 2
				}
				sessionID = strings.TrimPrefix(args[i], "--session-id=")
				if sessionID == "" {
					writeln(stderr, "--session-id requires a value")
					return 2
				}
			} else {
				writef(stderr, "Unknown gate pipeline-topology argument: %s\n", args[i])
				return 2
			}
		}
	}
	if force && grantInvocation != "" {
		writeln(stderr, "--force and --bootstrap-grant-invocation cannot be combined")
		return 2
	}
	if grantInvocation != "" && (mode != "agent" || phase != "pre_claim") {
		writeln(stderr, "--bootstrap-grant-invocation requires --mode agent --phase pre_claim")
		return 2
	}
	if preDispatch && (mode != "agent" || phase != "pre_claim") {
		writeln(stderr, "--pre-dispatch requires --mode agent --phase pre_claim")
		return 2
	}
	if phase == "" {
		if mode == "agent" {
			writeln(stderr, "agent mode requires --phase")
			return 2
		}
		phase = "ambient"
	}
	if (mode != "manual" && mode != "agent" && mode != "ci") ||
		(phase != "ambient" && phase != "pre_claim" && phase != "post_claim" && phase != "lifecycle") {
		writeln(stderr, "invalid pipeline-topology mode or phase")
		return 2
	}
	if (mode == "agent" || phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle") && shipment == "" {
		writeln(stderr, "this mode/phase requires --shipment <id>")
		return 2
	}
	var modeErr error
	modeToken := gates.TokenWorkflowPRModeInvalid
	if shipment != "" {
		_, recorded, err := session.ResolveShipmentPRMode(context.Background(), workspace, shipment, prModeOverride)
		if err != nil {
			modeErr = err
			var leaseErr *session.LeaseError
			if errors.As(err, &leaseErr) {
				modeToken = string(leaseErr.Code)
			}
		}
		if prModeOverride == "" {
			prModeOverride = recorded
		}
	} else {
		_, _, modeErr = session.ResolveLeasePRMode(workspace, nil, prModeOverride)
	}
	var shipVal any
	if shipment != "" {
		shipVal = shipment
	}
	// Single resolver: every phase obtains its branch expectation from
	// gates.EvaluateBranchTopology (never a second derivation path).
	br := gates.EvaluateBranchTopology(workspace, shipment, phase, currentGitBranch(workspace))
	status, exitCode, message := "pass", 0, "pipeline topology check passed"
	var forceAuditLog any
	checks := []any{}
	var worktreeCleanliness map[string]any
	type blockingCheck struct{ name, token, message string }
	var blocking []blockingCheck
	brStatus := br.Status
	if brStatus == "block" {
		brStatus = "blocked"
	}
	checks = append(checks, map[string]any{"name": "branch_ownership", "status": brStatus, "token": br.Token, "message": br.Message})
	if br.Status == "block" {
		blocking = append(blocking, blockingCheck{"branch_ownership", br.Token, br.Message})
	}
	provenance, shipmentChecks := pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, prModeOverride)
	appendCheck := func(check gates.TopologyCheck) {
		value := map[string]any{"name": check.Name, "status": check.Status, "message": check.Message, "details": check.Details}
		if check.Token != "" {
			value["token"] = check.Token
		}
		checks = append(checks, value)
		if check.Status == "blocked" {
			blocking = append(blocking, blockingCheck{check.Name, check.Token, check.Message})
		}
	}
	claimNotObserved := shipmentChecks[0].Status == "retry_required" && shipmentChecks[0].Token == gates.TokenClaimNotObserved
	sessionBlocked := false
	if modeErr != nil {
		appendCheck(gates.TopologyCheck{Name: "pr_mode", Status: "blocked", Token: modeToken, Message: modeErr.Error()})
	}
	for _, check := range shipmentChecks[:3] {
		appendCheck(check)
	}
	if phase == "lifecycle" && shipment != "" {
		enforced, configErr := workflow.SessionEnforcement(workspace)
		switch {
		case configErr != nil:
			check := gates.TopologyCheck{Name: "session_lease", Status: "blocked", Token: "SESSION_CONFIGURATION_INVALID", Message: configErr.Error()}
			appendCheck(check)
			sessionBlocked = true
		case enforced:
			if sessionID == "" {
				sessionID = strings.TrimSpace(os.Getenv("GSD_SESSION_ID"))
			}
			check := gates.TopologyCheck{Name: "session_lease", Status: "pass", Message: "active shipment lease verified"}
			if sessionID == "" {
				check.Status = "blocked"
				check.Token = string(session.SessionMismatch)
				check.Message = "lifecycle topology requires --session-id or GSD_SESSION_ID"
			} else if _, err := session.Verify(context.Background(), workspace, session.VerifyOptions{ShipmentID: shipment, SessionID: sessionID}); err != nil {
				check.Status = "blocked"
				check.Message = err.Error()
				check.Token = string(session.SessionPersistenceFailure)
				var leaseErr *session.LeaseError
				if errors.As(err, &leaseErr) {
					check.Token = string(leaseErr.Code)
				}
			}
			appendCheck(check)
			sessionBlocked = check.Status == "blocked"
		}
	}
	if preDispatch || prModeOverride != "" || gates.HasConfiguredWorkflowPRMode(workspace) {
		if preDispatch {
			appendCheck(gates.EvaluatePRModeStagingAdmissionForDispatch(workspace, shipment, phase, prModeOverride))
		} else {
			appendCheck(gates.EvaluatePRModeStagingAdmission(workspace, shipment, phase, prModeOverride))
		}
	}
	// Holds are evaluated independently of the branch verdict: a forced branch
	// block must never skip hold detection.
	holdUnavailable := false
	if phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle" {
		holds, herr := gates.EvaluateWorkspaceHolds(workspace)
		switch {
		case herr != nil:
			holdUnavailable = true
			blocking = append(blocking, blockingCheck{"hold_eligibility", gates.TokenStashHoldScanUnavailable, herr.Error()})
		case len(holds[shipment]) > 0:
			var srcs []string
			for _, r := range holds[shipment] {
				srcs = append(srcs, r.Source)
			}
			blocking = append(blocking, blockingCheck{"hold_eligibility", gates.TokenShipmentOnHold, "shipment " + shipment + " is on hold: " + strings.Join(srcs, ", ")})
		default:
			checks = append(checks, map[string]any{"name": "hold_eligibility", "status": "pass"})
		}
		if n := len(blocking); n > 0 && blocking[n-1].name == "hold_eligibility" {
			checks = append(checks, map[string]any{"name": "hold_eligibility", "status": "blocked", "token": blocking[n-1].token, "message": blocking[n-1].message})
		}
	} else {
		appendCheck(gates.TopologyCheck{Name: "hold_eligibility", Status: "pass", Message: "no claim or lifecycle hold scan in ambient mode"})
	}
	if phase == "pre_claim" {
		// Predecessor closure completeness (220-F, P2/P5): a successor must not be claimed
		// while a predecessor shipment's closure artifact is incomplete or one of its open
		// closure conditions still has a non-terminal backlog task.
		passed, ptoken, pmsg, perr := gates.EvaluatePredecessorClosureComplete(workspace, shipment)
		switch {
		case perr != nil:
			msg := "predecessor closure completeness could not be evaluated: " + perr.Error()
			blocking = append(blocking, blockingCheck{"backlog_state", gates.TokenPredecessorClosureIncomplete, msg})
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "blocked", "token": gates.TokenPredecessorClosureIncomplete, "message": msg})
		case !passed:
			blocking = append(blocking, blockingCheck{"backlog_state", ptoken, pmsg})
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "blocked", "token": ptoken, "message": pmsg})
		default:
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "pass", "message": pmsg})
		}
	} else {
		appendCheck(gates.TopologyCheck{Name: "backlog_state", Status: "pass", Message: "predecessor closure completeness applies before claim"})
	}
	appendCheck(shipmentChecks[3])
	if phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle" {
		readers := &gates.FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefixOf(workspace), ShipmentID: shipment, OwnedPaths: ownedPaths, AllowOwnedPending: phase == "post_claim" || phase == "lifecycle"}
		var captureErr error
		capture := gates.ShouldCaptureWorktreeBaseline(captureBaseline)
		if capture {
			_, captureErr = gates.CaptureWorktreeBaselineForShipment(workspace, readers.BacklogPrefix, shipment)
		}
		wc := gates.WorktreeCleanlinessCheck(workspace, readers)
		if captureErr != nil {
			token := gates.TokenWorktreeStatusUnavailable
			if strings.Contains(captureErr.Error(), "BASELINE_SHIPMENT_MISMATCH") {
				token = "BASELINE_SHIPMENT_MISMATCH"
			}
			wc = gates.TopologyCheck{Name: "worktree_cleanliness", Status: "blocked", Token: token,
				Message: "worktree baseline could not be captured: " + captureErr.Error(), Details: map[string]any{}}
		}
		wcStatus := wc.Status
		if wcStatus == "passed" {
			wcStatus = "pass"
		}
		wcMap := map[string]any{"name": wc.Name, "status": wcStatus, "message": wc.Message, "details": wc.Details}
		if wc.Token != "" {
			wcMap["token"] = wc.Token
		}
		checks = append(checks, wcMap)
		worktreeCleanliness = wcMap
		if wc.Status == "blocked" {
			blocking = append(blocking, blockingCheck{"worktree_cleanliness", wc.Token, wc.Message})
		}
	}
	primary := blockingCheck{}
	if len(blocking) > 0 {
		primary = blocking[0]
		invalidMode := modeErr != nil
		for _, b := range blocking {
			if b.token == gates.TokenStashHoldScanUnavailable && primary.token != gates.TokenWorkflowPRModeInvalid && primary.token != modeToken {
				primary = b
			}
			if b.token == gates.TokenWorkflowPRModeInvalid {
				invalidMode = true
				primary = b
			}
		}
		message = primary.message
		if force && !holdUnavailable && !sessionBlocked && !invalidMode {
			// An override of a real BLOCK must leave durable evidence; fail closed otherwise.
			var tokens []string
			var overridden []map[string]string
			for _, b := range blocking {
				tokens = append(tokens, b.token)
				overridden = append(overridden, map[string]string{"check": b.name, "token": b.token, "message": b.message})
			}
			path, err := gates.AppendForceAudit(workspace, map[string]any{
				"gate": "pipeline-topology", "phase": phase, "mode": mode, "shipment": shipment,
				"overridden_token": tokens[0], "overridden_tokens": tokens, "overridden_checks": overridden,
				"message":           blocking[0].message,
				"resolution_source": br.ResolutionSource, "selected_branch": br.SelectedBranch,
			})
			if err != nil {
				writef(stderr, "force audit could not be written (%v); the BLOCK stands\n", err)
				status, exitCode = "block", 1
			} else {
				forceAuditLog = path
			}
		} else {
			if force {
				if invalidMode {
					writef(stderr, "--force cannot override %s; the BLOCK stands\n", modeToken)
				} else if sessionBlocked {
					writeln(stderr, "--force cannot override the session lease check; the BLOCK stands")
				} else {
					writeln(stderr, "--force cannot override "+gates.TokenStashHoldScanUnavailable+"; the BLOCK stands")
				}
			}
			status, exitCode = "block", 1
		}
	}
	if exitCode == 0 && claimNotObserved {
		status, exitCode, message = "retry_required", 3, shipmentChecks[0].Message
	}
	payload := map[string]any{
		"status":                 status,
		"exit_code":              exitCode,
		"mode":                   mode,
		"phase":                  phase,
		"target_shipment_id":     shipVal,
		"forced":                 force,
		"message":                message,
		"checks":                 checks,
		"telemetry_log":          nil,
		"resolution_source":      br.ResolutionSource,
		"selected_branch":        br.SelectedBranch,
		"expected_branches":      br.ExpectedBranches,
		"predecessor_provenance": provenance,
	}
	if forceAuditLog != nil {
		payload["force_audit_log"] = forceAuditLog
	}
	if worktreeCleanliness != nil {
		payload["worktree_cleanliness"] = worktreeCleanliness
	}
	if status == "retry_required" {
		payload["token"] = gates.TokenClaimNotObserved
	} else if primary.token != "" {
		payload["token"] = primary.token
	} else if br.Token != "" {
		payload["token"] = br.Token
	}
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		label := "PASS"
		if exitCode != 0 {
			label = "BLOCK"
		}
		writef(stdout, "Pipeline-topology gate — %s\n  mode=%s phase=%s target=%v\n  %s\n", label, mode, phase, shipVal, message)
	}
	return exitCode
}

// backlogPrefixOf returns the workspace-relative slash prefix (with trailing slash) of the resolved
// backlog storage root, or "" so readers fall back to their default.
func backlogPrefixOf(workspace string) string {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil || root == "" {
		return ""
	}
	absWS, werr := filepath.Abs(workspace)
	absRoot, rerr := filepath.Abs(root)
	if werr != nil || rerr != nil {
		return ""
	}
	rel, err := filepath.Rel(absWS, absRoot)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel) + "/"
}

// currentGitBranch returns the checked-out branch name of workspace, "HEAD" for
// a detached HEAD, or "" when it cannot be determined (not a repository, git
// missing, unborn or invalid HEAD). Fixed argv, no shell; only the trailing
// line terminator is stripped so legal non-ASCII branch characters survive.
func currentGitBranch(workspace string) string {
	git := func(argv ...string) (procexec.ExecResult, bool) {
		res, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"},
			Argv:      append([]string{"git"}, argv...),
			Dir:       workspace,
			Env:       gates.SanitizedGitEnv(),
		})
		return res, err == nil
	}
	res, ok := git("branch", "--show-current")
	if !ok || res.ExitCode != 0 {
		return ""
	}
	if name := strings.TrimRight(string(res.Stdout), "\r\n"); name != "" {
		return name
	}
	// Empty output is a detached HEAD only when HEAD is not a symbolic ref and
	// still resolves to a commit.
	if sym, ok := git("symbolic-ref", "-q", "HEAD"); !ok || sym.ExitCode == 0 {
		return ""
	}
	if ver, ok := git("rev-parse", "--verify", "-q", "HEAD"); ok && ver.ExitCode == 0 {
		return "HEAD"
	}
	return ""
}
func init() {
	// git/ensure-branch and git/sync-main are CLI-only (MCP:false): .mcp.json tools stays unchanged.
	if err := ops.DefaultRegistry().Register(gitops.Spec()); err != nil {
		panic(err)
	}
	if err := ops.DefaultRegistry().Register(gitops.SyncMainSpec()); err != nil {
		panic(err)
	}
	// checkpoint/create (CLI-only) and checkpoint/scan (MCP-projected) register
	// themselves from the checkpoint package's init.
}

func runGateDAGReadiness(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown gate dag-readiness argument: %s\n", args[i])
			return 2
		}
	}
	dirs := gates.DiscoverBacklogDirs(workspace)
	if len(dirs) == 0 {
		payload := map[string]any{
			"status":                          "degraded",
			"ready_set":                       []string{},
			"critical_path":                   []string{},
			"downstream_dependents":           map[string]any{},
			"cycle_detected":                  false,
			"cycle_nodes":                     []string{},
			"authorizes_claim":                false,
			"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
			"degraded_reason":                 "backlog storage root not found",
			"next_eligible":                   nil,
			"next_eligible_reason":            "degraded",
			"next_eligible_authorizes_claim":  false,
			"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
			"next_eligible_detail":            map[string]any{"candidate_ids": []string{}, "offending_ids": []string{}},
		}
		if emitJSON {
			b, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "DAG readiness — DEGRADED (advisory only; non-authorizing; pre_claim remains the sole claim authority)")
		}
		return 0
	}
	nodes, dagErr := gates.LoadDAGFromDirectory(dirs[0])
	dagRes := gates.ValidateDAGReadiness(nodes, nil, false)
	holds, herr := gates.EvaluateWorkspaceHolds(workspace)
	var cov map[string][]string
	if herr == nil {
		cov, herr = gates.LoadShipmentCoverageChecked(workspace)
	}
	if dagErr != nil && herr == nil {
		herr = fmt.Errorf("dag load: %w", dagErr)
	}
	if herr != nil {
		payload := map[string]any{
			"status": "degraded", "ready_set": []string{}, "critical_path": []string{},
			"downstream_dependents": map[string]any{}, "cycle_detected": len(dagRes.Cycles) > 0, "cycle_nodes": []string{},
			"authorizes_claim":                false,
			"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
			"degraded_reason":                 herr.Error(),
			"next_eligible":                   nil,
			"next_eligible_reason":            "degraded",
			"next_eligible_authorizes_claim":  false,
			"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
			"next_eligible_detail":            map[string]any{"candidate_ids": []string{}, "offending_ids": []string{}},
			"held_items":                      map[string]any{},
		}
		if emitJSON {
			b, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "DAG readiness — DEGRADED (%v)\n", herr)
		}
		return 0
	}
	elRes, heldItems := gates.SelectNextEligibleTasksWithHolds(nodes, nil, holds, cov)
	if elRes.EligibleTasks == nil {
		elRes.EligibleTasks = []string{}
	}
	var nextEl any
	nextReason := "none_ready"
	if len(elRes.EligibleTasks) > 0 {
		nextEl = elRes.EligibleTasks[0]
		nextReason = "selected"
	} else if len(heldItems) > 0 {
		nextReason = "held"
	}
	payload := map[string]any{
		"held_items":                      heldItems,
		"status":                          "ok",
		"ready_set":                       elRes.EligibleTasks,
		"critical_path":                   []string{},
		"downstream_dependents":           map[string]any{},
		"cycle_detected":                  len(dagRes.Cycles) > 0,
		"cycle_nodes":                     []string{},
		"authorizes_claim":                false,
		"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
		"degraded_reason":                 nil,
		"next_eligible":                   nextEl,
		"next_eligible_reason":            nextReason,
		"next_eligible_authorizes_claim":  false,
		"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
		"next_eligible_detail":            map[string]any{"candidate_ids": elRes.EligibleTasks, "offending_ids": []string{}},
	}
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "DAG readiness — OK\n  ready-set: %v\n  next eligible: %v (%s)\n", elRes.EligibleTasks, nextEl, nextReason)
	}
	return 0
}

func runGateClosureEvidence(args []string, stdout, stderr io.Writer) int {
	for i := 0; i < len(args); i++ {
		if args[i] == "help" || args[i] == "--help" || args[i] == "-h" {
			write(stdout, GateUsage)
			return 0
		}
		if args[i] == "--path" || args[i] == "--shipment" || args[i] == "--workspace" || args[i] == "-w" {
			i++
		}
	}
	var pathArg, shipmentArg string
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --path")
				return 2
			}
			pathArg = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentArg = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown gate closure-evidence argument: %s\n", args[i])
			return 2
		}
	}
	if pathArg == "" {
		writeln(stderr, "gate closure-evidence requires --path <file>")
		write(stderr, GateUsage)
		return 2
	}
	payload := evaluateClosureEvidenceCLI(pathArg, shipmentArg, workspace)
	exitCode, _ := payload["exit_code"].(int)
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		label := "INVALID"
		switch exitCode {
		case 0:
			label = "PASS"
		case 1:
			label = "FAIL"
		}
		writef(stdout, "Closure-evidence gate — %s: %v\n", label, payload["message"])
	}
	return exitCode
}

func evaluateClosureEvidenceCLI(pathArg, shipmentArg, workspace string) map[string]any {
	wsAbs, _ := filepath.Abs(workspace)
	var shipVal any
	if shipmentArg != "" {
		shipVal = shipmentArg
	}
	finish := func(ec int, failedCheck any, msg string, warnings []string) map[string]any {
		if warnings == nil {
			warnings = []string{}
		}
		return map[string]any{
			"gate":              "closure-evidence",
			"path":              pathArg,
			"workspace":         wsAbs,
			"shipment_id":       shipVal,
			"canonical_pattern": gates.CanonicalClosurePatternDoc,
			"passed":            ec == 0,
			"exit_code":         ec,
			"failed_check":      failedCheck,
			"message":           msg,
			"warnings":          warnings,
		}
	}
	resolved, err := gates.AssertPathWithinWorkspace(pathArg, wsAbs)
	if err != nil {
		return finish(2, "workspace_containment", fmt.Sprintf("closure artifact rejected: %v", err), nil)
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return finish(2, "input", fmt.Sprintf("closure artifact '%s' does not exist or is not a regular file", resolved), nil)
	}
	if shipmentArg != "" {
		if _, err := gates.ValidateClosureID(shipmentArg, "shipment_id"); err != nil {
			return finish(2, "input", fmt.Sprintf("invalid --shipment: %v", err), nil)
		}
	}
	filename := filepath.Base(resolved)
	encodedShipment, encodedFeature, inBranch, canonical := gates.MatchCanonicalClosureFilename(filename)
	if !canonical {
		pattern := gates.CanonicalClosurePatternDoc
		return finish(1, "filename", fmt.Sprintf("closure artifact filename '%s' does not match the canonical write pattern %s", filename, pattern), nil)
	}
	pattern := gates.CanonicalClosurePatternDoc
	if inBranch {
		pattern = gates.CanonicalInBranchClosurePatternDoc
	}
	declaredShipment := shipmentArg
	if declaredShipment == "" {
		declaredShipment = encodedShipment
	}
	shipVal = declaredShipment
	fm, _, _ := gates.ParseMarkdownFrontmatter(resolved)
	if !gates.ClosureArtifactComplete(fm) {
		return finish(1, "frontmatter_predicate", fmt.Sprintf("closure artifact '%s' was rejected by the authoritative acceptance predicate; requirement: %s", resolved, gates.ClosurePredicateRequirementDoc), nil)
	}
	if encodedShipment != declaredShipment {
		return finish(1, "discoverability", fmt.Sprintf("closure artifact '%s' encodes shipment %s in its filename but the declared shipment is %s", resolved, encodedShipment, declaredShipment), nil)
	}
	if inBranch {
		evidencePath, _ := fm["close_evidence"].(string)
		archivedPath := ""
		if backlogDir, err := backlogroot.Resolve(wsAbs, nil); err == nil {
			archivedPath = filepath.Join(backlogDir, "archive", encodedShipment+".md")
		}
		validation := gates.ValidateClosureArtifactOnDisk(wsAbs, resolved, evidencePath, archivedPath, declaredShipment)
		if !validation.Passed {
			return finish(1, "closure_bundle", fmt.Sprintf("closure artifact '%s' rejected single-branch bundle: %s", resolved, strings.Join(validation.Violations, "; ")), nil)
		}
		if encodedFeature != validation.FeatureID {
			return finish(1, "discoverability", "closure filename and validated feature identity differ", nil)
		}
	}
	payload := finish(0, nil, fmt.Sprintf("closure artifact '%s' satisfies the closure-evidence contract for shipment %s", resolved, declaredShipment), nil)
	payload["canonical_pattern"] = pattern
	return payload
}
