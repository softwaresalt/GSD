package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

func RunTaskFinish(args []string, stdout, stderr io.Writer) (exitCode int) {
	if workflowArgsContainTimeout(args) {
		writeln(stderr, "--timeout is only supported by workflow pre-pr")
		return 2
	}
	opts, _, err := parseWorkflowArgs(args, nil)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace, err := workflowWorkspace(opts.workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	opts.workspace = workspace
	ctx := context.Background()
	if !workflowTaskPattern.MatchString(opts.task) {
		writeln(stderr, "--task must match [A-Za-z0-9]+(?:.[A-Za-z0-9]+)*-T")
		return 2
	}
	if strings.TrimSpace(opts.shipment) == "" {
		writeln(stderr, "workflow task-finish requires --shipment")
		return 2
	}
	if err := verifyWorkflowSession(ctx, opts.workspace, opts.shipment, opts.sessionID); err != nil {
		writef(stderr, "session verification: %v\n", err)
		return 2
	}
	head, err := ResolveCommit(ctx, opts.workspace, opts.head)
	if err != nil {
		writef(stderr, "resolve --head: %v\n", err)
		return 2
	}
	currentHead, err := ResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		writef(stderr, "resolve current HEAD: %v\n", err)
		return 2
	}
	if head != currentHead {
		writeln(stderr, "task-finish --head must resolve to the current HEAD")
		return 2
	}
	currentOwned, err := TaskOwnedPaths(opts.workspace, opts.task, head)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	enforced, err := SessionEnforcement(opts.workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	sessionID := workflowEffectiveSessionID(opts.sessionID)
	if !enforced {
		recordedSession, found, lookupErr := session.RecordedShipAdmission(ctx, opts.workspace, opts.shipment)
		err = lookupErr
		if err != nil {
			writeln(stderr, err.Error())
			return 2
		}
		if found {
			if sessionID == "" {
				sessionID = recordedSession
			}
			if _, err := session.VerifyShip(ctx, opts.workspace, opts.shipment, sessionID); err != nil {
				writeln(stderr, err.Error())
				return 2
			}
			enforced = true
		} else {
			lease, statusErr := session.Status(ctx, opts.workspace, opts.shipment)
			if statusErr == nil && lease.Role == session.RoleShip && lease.Status == session.StatusClosed {
				_, err := session.ReadTaskAdmission(ctx, opts.workspace, opts.shipment, lease.SessionID)
				if err == nil {
					err = errors.New("closed Ship lease cannot authorize task-finish")
				}
				writeln(stderr, err.Error())
				return 2
			}
			if statusErr != nil && !errors.Is(statusErr, os.ErrNotExist) {
				writeln(stderr, statusErr.Error())
				return 2
			}
		}
	}
	if enforced {
		currentOwned, err = TaskAdmissionPaths(ctx, opts.workspace, opts.shipment, sessionID, opts.task)
		if err != nil {
			writeln(stderr, err.Error())
			return 2
		}
	}
	codeTreeOID, err := CodeTreeOID(ctx, opts.workspace, head)
	if err != nil {
		writef(stderr, "task code tree OID: %v\n", err)
		return 2
	}
	digest, err := ComputeOwnedPathsDigest(opts.workspace, head, currentOwned)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	runnerArgv, err := parseWorkflowRunner(opts.runner)
	if err != nil {
		writef(stderr, "invalid --runner: %v\n", err)
		return 2
	}
	fingerprint := workflowPrePROSArchToolFingerprintForWorkspaceContext(ctx, opts.workspace, runnerArgv)
	if opts.baseline == "" && opts.ownedCSV == "" && opts.sinceRef == "" && !opts.baseRefProvided {
		receipt, err := reusableTaskFinishReceipt(ctx, opts, head, codeTreeOID, digest, fingerprint)
		if err != nil {
			writef(stderr, "task receipt reuse: %v\n", err)
			return 2
		}
		if receipt != nil {
			return EmitValue(map[string]any{
				"passed": true, "status": "TASK_FINISH_RECEIPT_REUSED", "task_id": opts.task,
				"head_sha": head, "code_tree_oid": codeTreeOID, "owned_paths_digest": digest,
				"docs_only": receipt.DocsOnly, "tests_executed": false, "output": "TASK_FINISH_RECEIPT_REUSED",
			}, opts.format, stdout, stderr)
		}
	}
	owned := currentOwned
	var snapshot *gates.LeafDispatchSnapshot
	changeBase := ""
	if opts.baseline != "" {
		snapshot, err = gates.LoadLeafDispatchSnapshot(opts.workspace, opts.baseline)
		if err != nil {
			writef(stderr, "load leaf snapshot: %v\n", err)
			return 2
		}
		authoritativeOwned, ownedErr := TaskOwnedPaths(opts.workspace, opts.task, snapshot.HeadSHA)
		if ownedErr != nil {
			writef(stderr, "load authoritative File Budget: %v\n", ownedErr)
			return 2
		}
		if !EqualStrings(authoritativeOwned, currentOwned) {
			return workflowFailure(stderr, "workflow task-finish", "the task File Budget changed after leaf dispatch; revoke the self-expanding commit")
		}
		owned = authoritativeOwned
		changeBase = snapshot.HeadSHA
		if opts.ownedCSV == "" || !EqualStrings(SplitCSV(opts.ownedCSV), authoritativeOwned) {
			return workflowFailure(stderr, "workflow task-finish", fmt.Sprintf("--owned must exactly match the pre-dispatch task File Budget: %s", strings.Join(authoritativeOwned, ",")))
		}
	}
	if changeBase == "" {
		since := strings.TrimSpace(opts.sinceRef)
		if since == "" {
			since = head + "^"
		}
		changeBase, err = ResolveCommit(ctx, opts.workspace, since)
		if err != nil {
			writef(stderr, "resolve change boundary for task-finish: %v\n", err)
			return 2
		}
		boundaryOwned, ownedErr := TaskOwnedPaths(opts.workspace, opts.task, changeBase)
		if ownedErr != nil {
			writef(stderr, "load authoritative File Budget at change boundary: %v\n", ownedErr)
			return 2
		}
		if !EqualStrings(boundaryOwned, currentOwned) {
			return workflowFailure(stderr, "workflow task-finish", "the task File Budget changed after the trusted change boundary; revoke the self-expanding commit")
		}
		owned = boundaryOwned
		if opts.ownedCSV != "" && !EqualStrings(SplitCSV(opts.ownedCSV), boundaryOwned) {
			return workflowFailure(stderr, "workflow task-finish", fmt.Sprintf("--owned must exactly match the change-boundary task File Budget: %s", strings.Join(boundaryOwned, ",")))
		}
	}
	changed, err := workflowCommittedChangedPaths(ctx, opts.workspace, changeBase, head)
	if err != nil {
		writef(stderr, "derive committed task delta: %v\n", err)
		return 2
	}
	outsideOwned := changedOutsideOwned(changed, owned)
	if len(outsideOwned) > 0 {
		return workflowFailure(stderr, "workflow task-finish", fmt.Sprintf("committed paths outside the authoritative File Budget: %s", strings.Join(outsideOwned, ",")))
	}
	classificationPaths := changed
	if len(classificationPaths) == 0 {
		classificationPaths = append(classificationPaths, owned...)
	}
	backlog, err := backlogroot.Resolve(opts.workspace, nil)
	if err != nil {
		writef(stderr, "resolve backlog root: %v\n", err)
		return 2
	}
	relBacklog, err := filepath.Rel(opts.workspace, backlog)
	if err != nil {
		writef(stderr, "resolve backlog root: %v\n", err)
		return 2
	}
	docsCheck := docsonlycheck.CheckOwnedPaths(opts.workspace, classificationPaths, "docs", filepath.ToSlash(relBacklog))
	docsOnly := docsCheck.Status() == "pass"
	if !docsOnly {
		if snapshot == nil || opts.baseline == "" || opts.ownedCSV == "" {
			writeln(stderr, "code tasks require --baseline and --owned so leaf-diff verification cannot be skipped")
			return 2
		}
		delta, err := gates.ComputeLeafDeltaAtHead(opts.workspace, snapshot, head)
		if err != nil {
			writef(stderr, "leaf-diff verification failed: %v\n", err)
			return 2
		}
		delta.ChangedPaths = slices.DeleteFunc(delta.ChangedPaths, func(path string) bool { return path == snapshot.CapturePath })
		if check := gates.VerifyLeafSurfaceBounds(delta, owned, false); check.Status != "passed" {
			raw, _ := json.Marshal(map[string]any{"status": check.Status, "token": check.Token, "message": check.Message, "details": check.Details, "delta": delta})
			writef(stderr, "leaf-diff verification failed: %s\n", raw)
			return 1
		}
	}
	lineReport, err := gates.EvaluateLineEndingPreflightContext(ctx, opts.workspace, owned)
	if err != nil {
		writef(stderr, "line-ending preflight: %v\n", err)
		return 2
	}
	if lineReport.HasViolations() {
		raw, _ := json.Marshal(lineReport)
		writef(stderr, "line-ending preflight failed: %s\n", raw)
		return 1
	}
	run, err := testgraph.RunSelectiveSinceContext(ctx, opts.workspace, opts.shipment, opts.baseRef, opts.sinceRef, nil, false, opts.runner)
	if err != nil {
		writef(stderr, "selective tests: %v\n", err)
		return 2
	}
	if !run.Executed {
		result, execErr := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: workflowRunnerNames, Argv: runnerArgv, Dir: opts.workspace,
			Env: gates.SanitizedGitEnv(), MaxOutputBytes: 16 << 20, WorkspaceRoot: opts.workspace,
		})
		if execErr != nil {
			writef(stderr, "execute receipt runner: %v\n", execErr)
			return 2
		}
		run.Executed = true
		run.Passed = result.ExitCode == 0
		run.ExitCode = result.ExitCode
		run.Stdout = string(result.Stdout)
		run.Stderr = string(result.Stderr)
	}
	shaped, shaperSaved := shapeWorkflowOutputWithSavings(run.Stdout, run.Stderr, opts.workspace)
	if !run.Passed {
		writeln(stderr, shaped)
		return run.ExitCode
	}
	if workflowPrePROSArchToolFingerprintForWorkspaceContext(ctx, opts.workspace, runnerArgv) != fingerprint {
		return workflowFailure(stderr, "task-finish", "execution environment changed during verification")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	receipt := workflowTaskReceipt{
		SchemaVersion: "1.0.0", ShipmentID: opts.shipment, TaskID: opts.task, HeadSHA: head,
		CodeTreeOID: codeTreeOID, OwnedPathsDigest: digest, DocsOnly: docsOnly, Passed: true, Executed: run.Executed,
		CreatedAtUTC: now, Runner: opts.runner, ExecutionFingerprint: fingerprint, ShaperTokensSaved: shaperSaved,
	}
	digestPayload := map[string]any{
		"schema_version":     "1.0.0",
		"shipment_id":        opts.shipment,
		"task_id":            opts.task,
		"head_sha":           head,
		"code_tree_oid":      codeTreeOID,
		"owned_paths_digest": digest,
		"passed":             true,
		"docs_only":          docsOnly,
		"summary":            shaped,
	}
	receipt.ToonTokensSaved = workflowTOONSavings(digestPayload)
	skillC := gates.EvaluateSkillCEvidence(ctx, gates.SkillCEvidenceOptions{
		Workspace: opts.workspace, Mode: gates.ModeTaskFinishCandidate,
		ShipmentID: opts.shipment, TaskID: opts.task, HeadSHA: head, OwnedPaths: owned,
		OwnedPathsDigest: digest, Candidate: &gates.CandidateTaskReceipt{
			SchemaVersion: receipt.SchemaVersion, ShipmentID: receipt.ShipmentID, TaskID: receipt.TaskID,
			HeadSHA: receipt.HeadSHA, OwnedPathsDigest: receipt.OwnedPathsDigest,
			Passed: receipt.Passed, Executed: receipt.Executed, DocsOnly: receipt.DocsOnly,
		},
	})
	if !skillC.Passed {
		return workflowFailure(stderr, "SkillC candidate receipt", strings.Join(skillC.Errors, "; "))
	}
	if err := writeWorkflowTaskArtifacts(opts.workspace, opts.task, digestPayload, receipt); err != nil {
		writef(stderr, "write task artifacts: %v\n", err)
		return 2
	}
	payload := map[string]any{
		"passed": true, "task_id": opts.task, "head_sha": head, "code_tree_oid": codeTreeOID, "owned_paths_digest": digest,
		"docs_only": docsOnly, "tests_executed": run.Executed, "output": shaped,
	}
	return EmitValue(payload, opts.format, stdout, stderr)
}

func reusableTaskFinishReceipt(ctx context.Context, opts workflowOptions, head, codeTreeOID, ownedDigest, fingerprint string) (*workflowTaskReceipt, error) {
	var receipt workflowTaskReceipt
	err := readWorkflowBoundedReceiptJSON(opts.workspace, filepath.Join(".gsd", "runtime", "receipts", "tasks", opts.task+".json"), &receipt)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != "1.0.0" || !receipt.Executed || receipt.Runner != opts.runner ||
		receipt.ExecutionFingerprint == "" || receipt.ExecutionFingerprint != fingerprint ||
		(receipt.HeadSHA != head && receipt.CodeTreeOID != codeTreeOID) ||
		!workflowTaskReceiptFresh(ctx, opts.workspace, receipt, opts.shipment, opts.task, head, ownedDigest) {
		return nil, nil
	}
	if err := validateWorkflowPrePRReusePrerequisites(ctx, opts.workspace, false, ""); err != nil {
		return nil, err
	}
	final, err := ResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		return nil, err
	}
	if final != head {
		return nil, errors.New("HEAD changed while validating task receipt reuse")
	}
	return &receipt, nil
}

func workflowArgsContainTimeout(args []string) bool {
	return slices.Contains(args, "--timeout") ||
		slices.ContainsFunc(args, func(arg string) bool {
			return strings.HasPrefix(arg, "--timeout=")
		})
}

func RunRubberDuckReceipt(args []string, stdout, stderr io.Writer) int {
	if workflowArgsContainTimeout(args) {
		writeln(stderr, "--timeout is only supported by workflow pre-pr")
		return 2
	}
	opts, _, err := parseWorkflowArgs(args, nil)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace, err := workflowWorkspace(opts.workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	opts.workspace = workspace
	if !workflowTaskPattern.MatchString(opts.task) {
		writeln(stderr, "--task must be a valid task identifier")
		return 2
	}
	if opts.shipment == "" {
		writeln(stderr, "rubber-duck-receipt requires --shipment")
		return 2
	}
	if !workflowHex40.MatchString(opts.head) {
		writeln(stderr, "rubber-duck-receipt requires a 40-character lowercase --head")
		return 2
	}
	opts.verdict = strings.ToUpper(strings.TrimSpace(opts.verdict))
	if opts.verdict != "PASS" && opts.verdict != "FAIL" {
		writeln(stderr, "--verdict must be PASS or FAIL")
		return 2
	}
	ctx := context.Background()
	if err := verifyWorkflowSession(ctx, opts.workspace, opts.shipment, opts.sessionID); err != nil {
		writef(stderr, "session verification: %v\n", err)
		return 2
	}
	ancestor, err := workflowGitOutput(ctx, opts.workspace, "merge-base", "--is-ancestor", opts.head, "HEAD")
	_ = ancestor
	if err != nil {
		writeln(stderr, "--head must resolve to an ancestor of HEAD")
		return 2
	}
	owned, err := TaskOwnedPaths(opts.workspace, opts.task, opts.head)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	digest, err := ComputeOwnedPathsDigest(opts.workspace, opts.head, owned)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	codeTreeOID, err := CodeTreeOID(ctx, opts.workspace, opts.head)
	if err != nil {
		writef(stderr, "rubber-duck code tree OID: %v\n", err)
		return 2
	}
	receipt := workflowRubberDuckReceipt{
		SchemaVersion: "1.0.0", ShipmentID: opts.shipment, TaskID: opts.task, HeadSHA: opts.head,
		CodeTreeOID: codeTreeOID, OwnedPathsDigest: digest, Verdict: opts.verdict, P0: opts.p0, P1: opts.p1,
		CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
	}
	rel := filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", opts.task+".json")
	if err := writeWorkflowJSON(opts.workspace, rel, receipt); err != nil {
		writef(stderr, "write rubber-duck receipt: %v\n", err)
		return 2
	}
	return EmitValue(receipt, opts.format, stdout, stderr)
}
