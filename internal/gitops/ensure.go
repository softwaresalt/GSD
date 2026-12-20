// Package gitops implements the registered `git` safe operations. The agent
// passes a shipment identifier; the branch name is resolved, validated and
// applied inside Go and is never returned to the caller.
package gitops

import (
	"context"
	"os"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/procexec"
)

// Outcome tokens.
const (
	OutcomeEnsured = "BRANCH_ENSURED"
	OutcomeRefused = "BRANCH_REFUSED"
)

// gitAllowlist is the per-operation executable allowlist.
var gitAllowlist = []string{"git"}

func refuse(code, msg string) ops.OperationResult {
	return ops.OperationResult{Outcome: OutcomeRefused, OK: false, Code: code, Message: msg}
}

func runGit(ctx context.Context, workspace string, argv ...string) (procexec.ExecResult, error) {
	return procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: gitAllowlist,
		Argv:      append([]string{"git"}, argv...),
		Dir:       workspace,
		Env:       gates.SanitizedGitEnv(), // no GIT_DIR / GIT_WORK_TREE repository redirection
	})
}

// workspaceIsRepoTop reports whether workspace is itself the repository top
// level, so a nested directory can never make git modify an ancestor repository.
func workspaceIsRepoTop(ctx context.Context, workspace string) bool {
	top, err := runGit(ctx, workspace, "rev-parse", "--show-toplevel")
	if err != nil || top.ExitCode != 0 {
		return false
	}
	a, errA := os.Stat(workspace)
	b, errB := os.Stat(strings.TrimSpace(string(top.Stdout)))
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// EnsureBranch resolves the shipment's workspace-authoritative branch, validates
// it with `git check-ref-format --branch`, executes `git switch --create <name>`
// (or `git switch <name>` when it already exists) with the name as a plain argv
// element, and asserts the postcondition AFTER the attempt rather than checking
// beforehand (no compare-then-create window). A dirty worktree that conflicts
// is reported as a refusal; the switch is never forced.
func EnsureBranch(ctx context.Context, workspace, shipmentID string) ops.OperationResult {
	state, found, err := gates.LoadShipmentBranchState(workspace, shipmentID)
	if err != nil {
		return refuse("SHIPMENT_RECORD_UNREADABLE", "shipment record could not be read")
	}
	if !found {
		return refuse("SHIPMENT_NOT_FOUND", "no shipment record for the supplied identifier")
	}
	resolved, err := gates.ResolveExpectedBranches(state)
	if err != nil {
		return refuse(gates.BranchResolutionToken(err), "the shipment's branch contract is malformed or conflicting")
	}
	name := resolved.SelectedBranch
	if name == "" || gates.ValidateBranchShortName(name) != nil || gates.IsOptionLike(name) {
		return refuse("BRANCH_NAME_REJECTED", "resolved branch name failed validation")
	}
	if !workspaceIsRepoTop(ctx, workspace) {
		return refuse("WORKSPACE_NOT_REPO_TOP", "the workspace is not the top level of its git repository")
	}
	chk, err := runGit(ctx, workspace, "check-ref-format", "--branch", name)
	if err != nil {
		return refuse("GIT_UNAVAILABLE", "git could not be executed")
	}
	if chk.ExitCode != 0 {
		return refuse("CHECK_REF_FORMAT_REJECTED", "git check-ref-format rejected the resolved branch name")
	}
	sw, err := runGit(ctx, workspace, "switch", "--create", name)
	if err != nil {
		return refuse("GIT_UNAVAILABLE", "git could not be executed")
	}
	if sw.ExitCode != 0 {
		// The branch may already exist; switch without --create. Never forced.
		sw, err = runGit(ctx, workspace, "switch", name)
		if err != nil {
			return refuse("GIT_UNAVAILABLE", "git could not be executed")
		}
		if sw.ExitCode != 0 {
			return refuse("SWITCH_FAILED", "git could not switch to the resolved branch (dirty worktree conflict or other refusal); nothing was forced")
		}
	}
	head, err := runGit(ctx, workspace, "branch", "--show-current")
	if err != nil || head.ExitCode != 0 || strings.TrimRight(string(head.Stdout), "\r\n") != name {
		return refuse("POSTCONDITION_FAILED", "HEAD is not on the resolved branch after the attempt")
	}
	return ops.OperationResult{Outcome: OutcomeEnsured, OK: true, Message: "HEAD is on the resolved shipment branch"}
}

// Spec returns the registered operation spec for `git ensure-branch`. The
// operation is CLI-only (MCP:false), so the .mcp.json tool projection is unchanged.
func Spec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "git",
		Name:        "ensure-branch",
		Description: "Resolve the shipment's workspace-authoritative branch inside Go and switch to it; the branch name is never returned.",
		Params: []ops.ParamSpec{
			{Name: "shipment", Type: ops.ParamString, Required: true, Description: "Shipment identifier, for example 178-S."},
		},
		MCP: false,
		Handler: func(ctx context.Context, params map[string]any) (ops.OperationResult, error) {
			id, _ := params["shipment"].(string)
			ws, err := os.Getwd()
			if err != nil {
				return refuse("WORKSPACE_UNAVAILABLE", "working directory could not be determined"), nil
			}
			return EnsureBranch(ctx, ws, id), nil
		},
	}
}
