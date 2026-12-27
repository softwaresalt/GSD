package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/testgraph"
	"github.com/softwaresalt/GSD/internal/workflow"
)

const shipUsage = `Usage:
  gsd ship start SHIPMENT [--session-id ID] [--owner-pid PID]
                         [--migrate-admission|--takeover-stage --operator-reason REASON]
  gsd ship verify --shipment ID [--task ID | --linux-ci] [--session-id ID]
  gsd ship close SHIPMENT [--feature ID] [--dry-run] [--session-id ID]
                         [--merge-sha COMMIT | --anchor-sha COMMIT]
                         [--allow-cascade --operator-reason REASON] [--timeout SECONDS]
                         [--message SUBJECT] [--author EMAIL]

All commands accept --workspace PATH and --json or --format toon|json|text.
Start and verify also accept --base REF (default main).
`

func runShip(args []string, stdout, stderr io.Writer) int {
	_, normalized, formatErr := parseExtendedOutputFormat(args)
	if len(args) == 0 || (formatErr == nil && shipHelp(normalized)) {
		write(stdout, shipUsage)
		return 0
	}
	sub, rest := args[0], args[1:]
	values := map[string]bool{"--workspace": true, "--session-id": true}
	bools := make(map[string]bool)
	var shipment string
	switch sub {
	case "start", "close":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			writef(stderr, "ship %s requires a shipment ID\n", sub)
			return 2
		}
		shipment, rest = rest[0], rest[1:]
		if sub == "start" {
			values["--base"] = true
			values["--owner-pid"] = true
			values["--operator-reason"] = true
			bools["--migrate-admission"] = true
			bools["--takeover-stage"] = true
		} else {
			values["--feature"], values["--merge-sha"], values["--anchor-sha"] = true, true, true
			values["--operator-reason"] = true
			values["--timeout"] = true
			values["--message"], values["--author"] = true, true
			bools["--dry-run"], bools["--allow-cascade"] = true, true
		}
	case "verify":
		values["--shipment"], values["--task"], values["--base"] = true, true, true
		bools["--linux-ci"] = true
	default:
		writef(stderr, "unknown ship command %q\n", sub)
		return 2
	}
	flags, err := parseCommandFlags(rest, values, bools, FormatText)
	if err == nil {
		err = allowCommandFormats(flags, FormatText, FormatJSON, FormatTOON)
	}
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if sub == "start" && (((flags.bools["--migrate-admission"] || flags.bools["--takeover-stage"]) && strings.TrimSpace(flags.values["--operator-reason"]) == "") ||
		(!flags.bools["--migrate-admission"] && !flags.bools["--takeover-stage"] && flags.values["--operator-reason"] != "")) {
		writeln(stderr, "--migrate-admission or --takeover-stage requires --operator-reason; --operator-reason requires one of them")
		return 2
	}
	if sub == "start" && flags.bools["--migrate-admission"] && flags.bools["--takeover-stage"] {
		writeln(stderr, "--migrate-admission and --takeover-stage cannot be combined")
		return 2
	}
	if sub == "verify" {
		shipment = flags.values["--shipment"]
	}
	if _, err := gates.ValidateClosureID(shipment, "shipment_id"); err != nil {
		writeln(stderr, err)
		return 2
	}
	if task := flags.values["--task"]; task != "" && (!workflow.ValidTaskID(task) || flags.bools["--linux-ci"]) {
		writeln(stderr, "--task requires a task ID and cannot be combined with --linux-ci")
		return 2
	}
	workspace, err := lifecycleWorkspace(flags)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	report := lifecycleReport{Command: "ship " + sub, Shipment: shipment}
	sessionID := shipSessionID(shipment, flags.values["--session-id"])
	sessionExplicit := flags.values["--session-id"] != "" || strings.TrimSpace(os.Getenv("GSD_SESSION_ID")) != ""
	if sub == "close" || sub == "verify" && flags.values["--task"] == "" {
		sessionID, err = shipRecordedSessionID(ctx, workspace, shipment, sessionID, sessionExplicit)
		if err != nil {
			report.check("session_lease", nil, err)
			return report.emit(flags.format, stdout, stderr)
		}
	}
	switch sub {
	case "start":
		pid := os.Getppid()
		if raw := flags.values["--owner-pid"]; raw != "" {
			pid, err = strconv.Atoi(raw)
		}
		if err != nil || pid <= 1 {
			writeln(stderr, "ship start needs a durable owner PID greater than 1")
			return 2
		}
		shipStart(ctx, workspace, shipment, sessionID, lifecycleBase(flags), pid, flags.bools["--migrate-admission"], flags.bools["--takeover-stage"], flags.values["--operator-reason"], &report)
	case "verify":
		shipVerify(ctx, workspace, shipment, sessionID, lifecycleBase(flags), flags.values["--task"], flags.bools["--linux-ci"], sessionExplicit, &report)
	case "close":
		shipClose(ctx, workspace, shipment, sessionID, flags, &report)
	}
	return report.emit(flags.format, stdout, stderr)
}

func shipHelp(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "--session-id", "--base", "--owner-pid", "--feature", "--merge-sha", "--anchor-sha",
			"--operator-reason", "--timeout", "--message", "--author", "--shipment", "--task":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
			}
		case "help", "--help", "-h":
			return true
		}
	}
	return false
}

func shipSessionID(shipment, supplied string) string {
	if supplied != "" {
		return supplied
	}
	if id := strings.TrimSpace(os.Getenv("GSD_SESSION_ID")); id != "" {
		return id
	}
	return "ship:" + shipment
}

func shipRecordedSessionID(ctx context.Context, workspace, shipment, supplied string, explicit bool) (string, error) {
	if explicit {
		return supplied, nil
	}
	enforced, err := workflow.SessionEnforcement(workspace)
	if err != nil || enforced {
		return supplied, err
	}
	recorded, found, err := session.RecordedShipAdmission(ctx, workspace, shipment)
	if err != nil {
		return supplied, err
	}
	if found {
		return recorded, nil
	}
	return supplied, nil
}

func shipLeasePRMode(lease *session.Lease) string {
	if lease == nil || (lease.Role != session.RoleShip && lease.Role != session.RoleStage) {
		return ""
	}
	return lease.PRMode
}

func shipEffectivePRMode(workspace string, lease *session.Lease) (string, string, error) {
	recorded := shipLeasePRMode(lease)
	mode, err := gates.ResolveWorkflowPRMode(workspace, "")
	if err != nil {
		return "", recorded, err
	}
	if recorded == "combined" && mode == "split" && gates.HasConfiguredWorkflowPRMode(workspace) {
		return "", recorded, fmt.Errorf("%s: recorded combined PR mode conflicts with explicit split workflow mode", gates.TokenWorkflowPRModeInvalid)
	}
	if recorded != "" {
		mode = recorded
	}
	return mode, recorded, nil
}

func shipExistingLease(ctx context.Context, workspace, shipment string) (*session.Lease, error) {
	if _, err := os.Stat(filepath.Join(workspace, ".gsd")); errors.Is(err, fs.ErrNotExist) {
		return nil, err
	} else if err != nil {
		return nil, err
	}
	return session.Status(ctx, workspace, shipment)
}

func shipStart(ctx context.Context, workspace, shipment, sessionID, base string, ownerPID int, migrate, takeover bool, reason string, report *lifecycleReport) {
	dir, err := safefs.ResolveContainedPath(workspace, filepath.Join(".gsd", "runtime"))
	if !report.check("start_lock_directory", nil, err) {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		report.check("start_lock", nil, err)
		return
	}
	runtimeRoot, err := os.OpenRoot(dir)
	if err != nil {
		report.check("start_lock", nil, err)
		return
	}
	defer runtimeRoot.Close()
	release, err := safefs.AcquireOSLockFileInRoot(ctx, runtimeRoot, "ship-start.lock")
	if !report.check("start_lock", nil, err) {
		return
	}
	defer release()

	backlog, err := backlogroot.Resolve(workspace, nil)
	if !report.check("backlog_root", nil, err) {
		return
	}
	location, _, item := gates.LocateItemFile(backlog, shipment)
	status, _ := item["status"].(string)
	if !report.check("shipment_state", status, shipStartStateError(location, status)) {
		return
	}
	existing, existingErr := shipExistingLease(ctx, workspace, shipment)
	if existingErr != nil && !errors.Is(existingErr, fs.ErrNotExist) {
		report.check("session_lease", nil, existingErr)
		return
	}
	mode, recordedMode, err := shipEffectivePRMode(workspace, existing)
	if !report.check("pr_mode", mode, err) {
		return
	}
	phase := "pre_claim"
	if status == "active" {
		phase = "post_claim"
	}
	if !shipStartTopologyWithPRMode(workspace, shipment, phase, recordedMode, report) {
		return
	}
	budgets, err := gates.ShipmentFileBudgets(workspace, shipment)
	if !report.check("file_budgets", nil, err) {
		return
	}
	admitted := make([]string, 0)
	historical := map[string]string{}
	activeWithoutLease := false
	snapshotAvailable := false
	if status == "active" {
		activeWithoutLease = errors.Is(existingErr, fs.ErrNotExist) || (existingErr == nil && takeover && existing.Role == session.RoleStage)
	}
	exactOwner := existingErr == nil && existing.SessionID == sessionID && existing.PID == ownerPID && strings.EqualFold(existing.Host, shipmentclose.CurrentHost())
	if existingErr == nil && existing.Role == session.RoleShip && exactOwner {
		snapshot, snapshotErr := session.ReadTaskAdmission(ctx, workspace, shipment, existing.SessionID)
		snapshotAvailable = snapshotErr == nil && snapshot != nil
		if snapshotErr == nil && snapshot == nil && !migrate {
			recovered, err := session.RecoverTaskAdmission(ctx, workspace, shipment, sessionID, ownerPID)
			if err != nil {
				report.check("file_budget_snapshot", nil, err)
				return
			}
			snapshotAvailable = recovered
		}
	}
	for _, budget := range budgets {
		switch budget.Status {
		case "pass":
			admitted = append(admitted, budget.ID)
		case "skipped":
			if activeWithoutLease {
				_, err := gates.AdmitTaskFileBudget(workspace, budget.ID)
				if !report.check("file_budget_history", nil, err) {
					return
				}
				admitted = append(admitted, budget.ID)
				continue
			}
			if snapshotAvailable && !migrate {
				live, err := workflow.AdmitTaskBudget(ctx, workspace, shipment, sessionID, budget.ID)
				if err != nil {
					report.check("file_budget_history", nil, err)
					return
				}
				if live.Status == "pass" {
					admitted = append(admitted, budget.ID)
					continue
				}
			}
			digest, err := gates.TaskRecordDigest(workspace, budget.ID)
			if !report.check("file_budget_history", nil, err) {
				return
			}
			historical[budget.ID] = digest
		}
	}
	if status == "queued" {
		prefix := backlogPrefixOf(workspace)
		check := gates.WorktreeCleanlinessCheck(workspace, &gates.FilesystemTopologyReaders{Workspace: workspace, ShipmentID: shipment, BacklogPrefix: prefix})
		if check.Status != "passed" && check.Status != "pass" {
			report.check("worktree_cleanliness", check, topologyCheckError(check))
			return
		}
		if paths, ok := check.Details["carry_forward_paths"].([]string); check.Token == gates.TokenCarryForwardEligible && ok && len(paths) != 0 {
			report.check("carry_forward", nil, fmt.Errorf("commit exactly the verified P-011 carry-forward paths before Ship intake: %s", strings.Join(paths, ", ")))
			return
		}
	}
	owner := shipmentclose.CheckRecordedProcessLiveness(shipmentclose.ProcessIdentity{
		PID: ownerPID, Host: shipmentclose.CurrentHost(),
	})
	if !owner.Alive && !report.check("session_owner", nil, fmt.Errorf("cannot verify durable owner PID %d: %s", ownerPID, owner.Reason)) {
		return
	}
	baseSHA, err := workflow.ResolveCommit(ctx, workspace, base)
	if !report.check("base", baseSHA, err) {
		return
	}
	if existingErr == nil {
		if takeover && existing.Role != session.RoleStage {
			snapshot, snapshotErr := session.ReadTaskAdmission(ctx, workspace, shipment, existing.SessionID)
			if existing.Role != session.RoleShip || !exactOwner || existing.Status != session.StatusActive || existing.Phase != session.PhaseExecuting ||
				snapshotErr != nil || snapshot == nil || snapshot.TakeoverReason != reason {
				report.check("session_lease", nil, errors.New("--takeover-stage requires an existing Stage-owned lease"))
				return
			}
		}
		if !takeover && existing.Role != session.RoleShip {
			report.check("session_lease", nil, errors.New("ship execution requires a Ship-owned lease"))
			return
		}
		if takeover && (existing.Status != session.StatusActive || existing.Phase != session.PhaseExecuting) {
			report.check("session_lease", nil, errors.New("stage lease must be active and executing for Ship takeover"))
			return
		}
		snapshot, snapshotErr := session.ReadTaskAdmission(ctx, workspace, shipment, existing.SessionID)
		if takeover && existing.Role == session.RoleStage && exactOwner {
			if err := session.BeginTaskAdmissionTakeover(ctx, workspace, shipment, sessionID, ownerPID, baseSHA, admitted, historical, reason); err != nil {
				report.check("file_budget_snapshot", nil, err)
				return
			}
		}
		if migrate && snapshot != nil && snapshotErr == nil {
			report.check("file_budget_snapshot", nil, errors.New("--migrate-admission requires an existing lease without a snapshot"))
			return
		}
		if existing.Role == session.RoleShip && existing.SessionID == sessionID && existing.PID == ownerPID && strings.EqualFold(existing.Host, shipmentclose.CurrentHost()) {
			if snapshotErr != nil || snapshot == nil {
				recovered := false
				if snapshotErr == nil && snapshot == nil && !migrate {
					recovered, snapshotErr = session.RecoverTaskAdmission(ctx, workspace, shipment, sessionID, ownerPID)
				}
				if !recovered && migrate && snapshotErr == nil {
					ids := make([]string, 0, len(budgets))
					for _, budget := range budgets {
						if _, err := gates.AdmitTaskFileBudget(workspace, budget.ID); err != nil {
							report.check("file_budget_migration", nil, fmt.Errorf("%s: %w", budget.ID, err))
							return
						}
						ids = append(ids, budget.ID)
					}
					if err := session.RecordTaskAdmissionMigration(ctx, workspace, shipment, sessionID, ids, reason); err != nil {
						report.check("file_budget_migration", nil, err)
						return
					}
					report.check("file_budget_migration", map[string]any{"operator_reason": reason, "admitted_tasks": ids}, nil)
					recovered = true
				}
				if !recovered {
					if snapshotErr == nil {
						snapshotErr = errors.New("existing lease has no intake snapshot")
					}
					report.check("file_budget_snapshot", nil, fmt.Errorf("existing lease intake snapshot unavailable: %w", snapshotErr))
					return
				}
			}
		}
	} else if !errors.Is(existingErr, fs.ErrNotExist) {
		report.check("session_lease", nil, existingErr)
		return
	} else if migrate {
		report.check("file_budget_migration", nil, errors.New("--migrate-admission requires an existing lease without a snapshot"))
		return
	} else if takeover {
		report.check("session_lease", nil, errors.New("--takeover-stage requires an existing Stage lease"))
		return
	} else if err := session.BeginTaskAdmission(ctx, workspace, shipment, sessionID, ownerPID, baseSHA, admitted, historical); err != nil {
		report.check("file_budget_snapshot", nil, err)
		return
	}
	lease, err := session.Acquire(ctx, workspace, session.AcquireOptions{
		ShipmentID: shipment, SessionID: sessionID, Role: session.RoleShip, PRMode: mode, BaseSHA: baseSHA, PID: ownerPID,
		AllowStageTransition: takeover,
	})
	if err == nil {
		if lease.Role != session.RoleShip || lease.Phase != session.PhaseExecuting {
			err = errors.New("shipment does not have an executing Ship lease")
		}
	}
	if !report.check("session_lease", map[string]string{"session_id": sessionID}, err) {
		return
	}
	if takeover {
		if err := session.RecordTaskAdmissionTakeover(ctx, workspace, shipment, sessionID, admitted, historical, reason); err != nil {
			report.check("file_budget_takeover", nil, err)
			return
		}
		report.check("file_budget_takeover", map[string]any{"operator_reason": reason, "admitted_tasks": admitted}, nil)
	} else if err := session.RecordTaskAdmission(ctx, workspace, shipment, sessionID, admitted, historical, status == "queued"); !report.check("file_budget_snapshot", nil, err) {
		return
	}
	if status == "queued" {
		prefix := backlogPrefixOf(workspace)
		baseline, err := gates.LoadWorktreeBaseline(workspace)
		if err == nil && (baseline == nil || baseline.ShipmentID != shipment) {
			_, err = gates.CaptureWorktreeBaselineForShipment(workspace, prefix, shipment)
		}
		if !report.check("worktree_baseline", nil, err) {
			return
		}
		check := gates.WorktreeCleanlinessCheck(workspace, &gates.FilesystemTopologyReaders{
			Workspace: workspace, ShipmentID: shipment, BacklogPrefix: prefix,
		})
		if !report.check(check.Name, check, topologyCheckError(check)) {
			return
		}
		if !report.check("claim", nil, claimWorkspaceShipment(ctx, workspace, shipment)) {
			return
		}
	}
	check := gates.EvaluateActiveShipmentInvariantWithPRMode(workspace, shipment, "post_claim", recordedMode)
	if !report.check("active_shipment", check, topologyCheckError(check)) {
		return
	}
	if status == "active" {
		report.skip("claim", "shipment already active")
	}
	graph, err := testgraph.Build(workspace, shipment, base)
	var path string
	if err == nil {
		path, err = testgraph.Save(graph)
	}
	report.check("test_graph", path, err)
}

func shipStartStateError(location, status string) error {
	if location == "queue" && (status == "queued" || status == "active") {
		return nil
	}
	return fmt.Errorf("shipment must be queued or active (location %q, status %q)", location, status)
}

func shipStartTopology(workspace, shipment, phase string, report *lifecycleReport) bool {
	return shipStartTopologyWithPRMode(workspace, shipment, phase, "", report)
}

func shipStartTopologyWithPRMode(workspace, shipment, phase, recordedMode string, report *lifecycleReport) bool {
	current := currentGitBranch(workspace)
	branch := gates.EvaluateBranchTopology(workspace, shipment, "post_claim", current)
	var branchErr error
	if branch.Status == "block" {
		branchErr = fmt.Errorf("%s: %s", branch.Token, branch.Message)
	} else if current == "HEAD" || current == "" || current != branch.SelectedBranch {
		branchErr = fmt.Errorf("ship start requires the selected implementation branch %q (current %q)", branch.SelectedBranch, current)
	}
	report.check("branch_ownership", branch, branchErr)
	_, checks := pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, recordedMode)
	if recordedMode != "" || gates.HasConfiguredWorkflowPRMode(workspace) {
		checks = append(checks, gates.EvaluatePRModeStagingAdmission(workspace, shipment, phase, recordedMode))
	}
	for _, check := range checks {
		report.check(check.Name, check, topologyCheckError(check))
	}
	holds, err := gates.EvaluateWorkspaceHolds(workspace)
	if err == nil && len(holds[shipment]) != 0 {
		err = fmt.Errorf("shipment %s is held", shipment)
	}
	report.check("hold_eligibility", nil, err)
	if phase == "pre_claim" {
		pass, token, message, err := gates.EvaluatePredecessorClosureComplete(workspace, shipment)
		if err == nil && !pass {
			err = fmt.Errorf("%s: %s", token, message)
		}
		report.check("predecessor_closure", nil, err)
	}
	return report.Status != "FAIL"
}

func claimWorkspaceShipment(ctx context.Context, workspace, shipment string) error {
	binary, err := shipmentclose.ResolveWorkspaceBacklogit(workspace)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{binary.Path}, Argv: []string{binary.Path, "--cwd", workspace, "--no-update-check", "shipment", "claim", shipment},
		Dir: workspace, WorkspaceRoot: workspace, Env: gates.SanitizedGitEnv(),
		MaxOutputBytes: 64 << 10,
	})
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("backlogit claim failed (exit %d): %s", result.ExitCode, preprci.RedactOutput(result.Stderr))
	}
	return nil
}

func shipVerify(ctx context.Context, workspace, shipment, sessionID, base, task string, linuxCI, sessionExplicit bool, report *lifecycleReport) {
	if task != "" {
		shipVerifyTask(ctx, workspace, shipment, sessionID, base, task, sessionExplicit, report)
		return
	}
	args := []string{"--workspace", workspace, "--shipment", shipment, "--session-id", sessionID, "--base", base, "--json"}
	if linuxCI {
		args = append(args, "--linux-ci")
	}
	var out, diagnostics bytes.Buffer
	rc := workflow.RunPrePR(args, &out, &diagnostics)
	reportWorkflowOutcome(report, "pre_pr", rc, &out, &diagnostics)
	signals, err := preReviewReport(workspace, base)
	report.check("pre_review", signals, err)
}

func shipVerifyTask(ctx context.Context, workspace, shipment, sessionID, base, task string, sessionExplicit bool, report *lifecycleReport) {
	enforced, err := workflow.SessionEnforcement(workspace)
	if err == nil && enforced {
		_, err = session.VerifyShip(ctx, workspace, shipment, sessionID)
	}
	if err == nil && !enforced {
		recordedSession, found, lookupErr := session.RecordedShipAdmission(ctx, workspace, shipment)
		if lookupErr != nil {
			err = lookupErr
		} else if found {
			if !sessionExplicit {
				sessionID = recordedSession
			}
			_, err = session.VerifyShip(ctx, workspace, shipment, sessionID)
		}
	}
	if !report.check("session_lease", nil, err) {
		return
	}
	backlog, err := backlogroot.Resolve(workspace, nil)
	if !report.check("backlog_root", nil, err) {
		return
	}
	prefix, err := filepath.Rel(workspace, backlog)
	if !report.check("backlog_prefix", nil, err) {
		return
	}
	members, err := docsonlycheck.ReadManifestIDs(workspace, filepath.ToSlash(prefix), shipment)
	if err == nil && !slices.Contains(members, task) {
		err = fmt.Errorf("task %s is not a member of shipment %s", task, shipment)
	}
	if !report.check("shipment_task", task, err) {
		return
	}
	live, err := workflow.AdmitTaskBudget(ctx, workspace, shipment, sessionID, task)
	if !report.check("file_budget_admission", nil, err) {
		return
	}
	owned, err := workflow.TaskBudgetPaths(workspace, task, live)
	if !report.check("file_budget", owned, err) {
		return
	}
	line, err := gates.EvaluateLineEndingPreflightContext(ctx, workspace, owned)
	if err == nil && line.HasViolations() {
		err = errors.New("task File Budget has line-ending violations")
	}
	if !report.check("line_endings", line, err) {
		return
	}
	runner, err := workflow.ConfiguredTestCommand(workspace)
	if !report.check("test_runner", runner, err) {
		return
	}
	result, err := testgraph.RunSelectiveSinceContext(ctx, workspace, shipment, base, "", owned, false, runner)
	var detail any
	if err == nil {
		detail = map[string]any{"executed": result.Executed, "exit_code": result.ExitCode, "selection": result.Selection}
		if !result.Passed {
			err = fmt.Errorf("selective tests exited %d: %s", result.ExitCode, preprci.RedactOutput([]byte(result.Stdout+result.Stderr)))
		}
	}
	report.check("selective_tests", detail, err)
}

func reportWorkflowOutcome(report *lifecycleReport, name string, rc int, out, diagnostics *bytes.Buffer) {
	var detail json.RawMessage
	var err error
	if out.Len() != 0 {
		err = json.Unmarshal(out.Bytes(), &detail)
	}
	if rc != 0 {
		err = fmt.Errorf("%s exited %d: %s", name, rc, strings.TrimSpace(diagnostics.String()))
	}
	report.check(name, detail, err)
}

func shipClose(ctx context.Context, workspace, shipment, sessionID string, flags commandFlags, report *lifecycleReport) {
	existing, existingErr := shipExistingLease(ctx, workspace, shipment)
	if existingErr != nil && !errors.Is(existingErr, fs.ErrNotExist) {
		report.check("session_lease", nil, existingErr)
		return
	}
	mode, recordedMode, err := shipEffectivePRMode(workspace, existing)
	if !report.check("pr_mode", mode, err) {
		return
	}
	feature, err := workflow.ShipmentFeatureID(workspace, shipment)
	if supplied := flags.values["--feature"]; err == nil && supplied != "" && supplied != feature {
		err = fmt.Errorf("requested feature %q does not match shipment feature %q", supplied, feature)
	}
	if !report.check("shipment_feature", feature, err) {
		return
	}
	dryRun := flags.bools["--dry-run"]
	merge, anchor := flags.values["--merge-sha"], flags.values["--anchor-sha"]
	if mode == "combined" && merge != "" {
		report.check("close_proof", nil, errors.New("combined mode closes in-branch; use --anchor-sha instead of --merge-sha"))
		return
	}
	if mode == "split" {
		enforced, err := workflow.SessionEnforcement(workspace)
		if !report.check("session_lease", nil, err) {
			return
		}
		if !enforced {
			supplied := ""
			if flags.values["--session-id"] != "" || strings.TrimSpace(os.Getenv("GSD_SESSION_ID")) != "" {
				supplied = sessionID
			}
			lease, found, err := session.ClosedSplitShipLease(ctx, workspace, shipment, supplied, merge)
			if err != nil {
				report.check("session_lease", nil, err)
				return
			}
			if found {
				if supplied == "" {
					sessionID = lease.SessionID
				}
				if merge == "" {
					merge = lease.MergeSHA
				}
			}
		}
	}
	if merge == "" || anchor == "" {
		if existingErr == nil && existing.Role != session.RoleShip {
			report.check("session_lease", nil, fmt.Errorf("ship close requires a Ship-owned lease: %w", session.SessionMismatch))
			return
		}
		if existingErr == nil && existing.SessionID == sessionID {
			if mode == "split" && merge == "" {
				merge = existing.MergeSHA
			}
			if anchor == "" {
				anchor = existing.AnchorSHA
			}
		}
	}
	args := []string{"--workspace", workspace, "--shipment", shipment, "--feature", feature, "--session-id", sessionID, "--json"}
	if recordedMode != "" {
		args = append(args, "--pr-mode", recordedMode)
	}
	if dryRun {
		args = append(args, "--dry-run")
	}
	if flags.bools["--allow-cascade"] {
		args = append(args, "--allow-cascade")
	}
	if reason := flags.values["--operator-reason"]; reason != "" {
		args = append(args, "--operator-reason", reason)
	}
	if timeout := flags.values["--timeout"]; timeout != "" {
		args = append(args, "--timeout", timeout)
	}
	for _, name := range []string{"--message", "--author"} {
		if value := flags.values[name]; value != "" {
			args = append(args, name, value)
		}
	}
	switch {
	case merge != "":
		args = append(args, "--merge-sha", merge)
		if anchor != "" {
			args = append(args, "--anchor-sha", anchor)
		}
	case mode == "combined":
		args = append(args, "--in-branch")
		if anchor == "" && !dryRun {
			anchor, err = workflow.PrePRCloseAnchor(ctx, workspace, shipment)
			if !report.check("close_anchor", anchor, err) {
				return
			}
		}
		if anchor != "" {
			args = append(args, "--anchor-sha", anchor, "--last-code-affecting-head", anchor)
		}
	}
	var out, diagnostics bytes.Buffer
	rc := workflow.RunWorkspaceCloseBundle(args, &out, &diagnostics)
	reportWorkflowOutcome(report, "close_bundle", rc, &out, &diagnostics)
	if rc == 0 {
		// Native close has its own execution budget and may outlast the
		// outer Ship command's deadline. Compaction is a separate advisory.
		compactionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		compaction, err := shipmentclose.CheckCompactContextThresholds(compactionCtx, shipmentclose.CompactContextOptions{Workspace: workspace, Target: "all"})
		if err != nil {
			report.skip("compact_context", "closure succeeded; compaction scan unavailable: "+err.Error())
		} else {
			report.check("compact_context", compaction, nil)
		}
	}
}
