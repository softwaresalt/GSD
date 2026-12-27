package workflow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

// RunCloseBundle runs the legacy close-bundle command.
func RunCloseBundle(args []string, stdout, stderr io.Writer) int {
	return runCloseBundleCommand(args, false, stdout, stderr)
}

// RunWorkspaceCloseBundle runs close-bundle with the workspace-pinned backlog tool.
func RunWorkspaceCloseBundle(args []string, stdout, stderr io.Writer) int {
	return runCloseBundleCommand(args, true, stdout, stderr)
}

func runCloseBundleCommand(args []string, local bool, stdout, stderr io.Writer) int {
	values := map[string]string{}
	flags := map[string]bool{}
	valueFlags := map[string]bool{
		"--workspace": true, "-w": true, "--shipment": true, "--feature": true, "--session-id": true,
		"--sha": true, "--merge-sha": true, "--anchor-sha": true, "--base-sha": true,
		"--operator-reason": true, "--pr-mode": true, "--target-ref": true, "--message": true,
		"--author": true, "--timeout": true, "--last-code-affecting-head": true, "--format": true,
	}
	boolFlags := map[string]bool{
		"--allow-cascade": true, "--require-cascade-approval": true,
		"--reanchor-in-branch": true, "--allow-reanchor": true, "--in-branch": true,
		"--delta-proof-passed": true, "--review-proof-passed": true, "--json": true,
		"--dry-run": true,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if valueFlags[arg] {
			if i+1 >= len(args) || valueFlags[args[i+1]] || boolFlags[args[i+1]] {
				writef(stderr, "missing value for %s\n", arg)
				return 2
			}
			key := arg
			if arg == "-w" {
				key = "--workspace"
			}
			if _, exists := values[key]; exists {
				writef(stderr, "duplicate close-bundle argument: %s\n", arg)
				return 2
			}
			i++
			values[key] = args[i]
			continue
		}
		if boolFlags[arg] {
			if flags[arg] {
				writef(stderr, "duplicate close-bundle argument: %s\n", arg)
				return 2
			}
			flags[arg] = true
			continue
		}
		writef(stderr, "unknown shipment close-bundle argument: %s\n", arg)
		return 2
	}
	workspace, err := workflowWorkspace(values["--workspace"])
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	shipmentID := values["--shipment"]
	featureID := values["--feature"]
	if shipmentID == "" {
		writeln(stderr, "shipment close-bundle requires --shipment")
		return 2
	}
	if featureID == "" {
		featureID, err = ShipmentFeatureID(workspace, shipmentID)
		if err != nil {
			writef(stderr, "resolve shipment feature: %v\n", err)
			return 2
		}
	}
	ctx := context.Background()
	effectiveSessionID := workflowEffectiveSessionID(values["--session-id"])
	timeout := shipmentclose.DefaultTimeoutSeconds
	if raw := values["--timeout"]; raw != "" {
		n, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			writef(stderr, "--timeout must be an integer: %v\n", parseErr)
			return 2
		}
		timeout, err = shipmentclose.ValidateTimeout(n)
		if err != nil {
			writeln(stderr, err.Error())
			return 2
		}
	}
	resolved, err := resolveCloseCommandBacklogit(workspace, true)
	if err != nil {
		writef(stderr, "resolve backlogit: %v\n", err)
		return 2
	}

	mergeSHA := values["--merge-sha"]
	if mergeSHA == "" {
		mergeSHA = values["--sha"]
	}
	closureMode := ""
	if flags["--in-branch"] {
		closureMode = "in_branch"
	}
	prMode, recordedMode, err := session.ResolveShipmentPRMode(ctx, workspace, shipmentID, values["--pr-mode"])
	if err != nil {
		writef(stderr, "resolve PR mode: %v\n", err)
		return 2
	}
	if recordedMode != "" && values["--pr-mode"] == "" {
		values["--pr-mode"] = recordedMode
	}
	if closureMode == "in_branch" && prMode == "split" {
		writeln(stderr, "split PR mode cannot use --in-branch; supply --merge-sha instead")
		return 2
	}
	if closureMode != "in_branch" && prMode == "combined" && mergeSHA != "" {
		writeln(stderr, "combined mode closes in-branch; use --anchor-sha instead of --merge-sha")
		return 2
	}
	effectiveSessionID, mergeSHA, err = resolveCloseBundleSession(ctx, workspace, shipmentID, effectiveSessionID, closureMode, mergeSHA)
	if err != nil {
		writef(stderr, "session verification: %v\n", err)
		return 2
	}
	if closureMode != "in_branch" && mergeSHA == "" && !flags["--dry-run"] {
		if prMode == "combined" {
			writeln(stderr, "combined mode closes in-branch; use --in-branch and --anchor-sha")
			return 2
		}
		writeln(stderr, "split close-bundle requires --merge-sha merge proof")
		return 2
	}
	if !flags["--dry-run"] {
		if err := verifyCloseBundleWorkflowSession(ctx, workspace, shipmentID, effectiveSessionID, closureMode, mergeSHA); err != nil {
			writef(stderr, "session verification: %v\n", err)
			return 2
		}
		if local && mergeSHA != "" {
			if err := verifyWorkspaceCloseMerge(ctx, workspace, mergeSHA); err != nil {
				writef(stderr, "merge proof: %v\n", err)
				return 2
			}
		}
	}
	lastCodeAffectingHead := values["--last-code-affecting-head"]
	if closureMode == "in_branch" && lastCodeAffectingHead == "" {
		lastCodeAffectingHead = values["--anchor-sha"]
	}
	message, author := values["--message"], values["--author"]
	if !flags["--dry-run"] && !flags["--reanchor-in-branch"] && flags["--allow-cascade"] && (message == "" || author == "") {
		sha := mergeSHA
		if closureMode == "in_branch" {
			sha = lastCodeAffectingHead
		}
		commit, err := ResolveCommit(ctx, workspace, sha)
		if err != nil {
			writef(stderr, "resolve close commit: %v\n", err)
			return 2
		}
		payload, err := workflowGitOutput(ctx, workspace, "show", "-s", "--format=%s%x00%ae", commit, "--")
		if err != nil {
			writef(stderr, "read native close commit subject and author: %v\n", err)
			return 2
		}
		subject, email, ok := strings.Cut(payload, "\x00")
		if !ok {
			writeln(stderr, "invalid commit metadata; supply --message and --author")
			return 2
		}
		if message == "" {
			if strings.TrimSpace(subject) == "" {
				writeln(stderr, "commit subject is empty; supply --message")
				return 2
			}
			message = subject
		}
		if author == "" {
			if strings.TrimSpace(email) == "" {
				writeln(stderr, "commit author email is empty; supply --author")
				return 2
			}
			author = email
		}
	}
	opts := shipmentclose.CloseBundleOptions{
		Workspace: workspace, ShipmentID: shipmentID, FeatureID: featureID, MergeSHA: mergeSHA,
		ClosureMode: closureMode, LastCodeAffectingHead: lastCodeAffectingHead,
		PRModeOverride: values["--pr-mode"], TargetRef: values["--target-ref"],
		Message: message, Author: author, OperatorReason: values["--operator-reason"],
		AllowCascade: flags["--allow-cascade"], RequireCascadeApproval: flags["--require-cascade-approval"],
		NativeShipOnly:          local,
		ApplyLinkedDispositions: true,
		ReanchorInBranch:        flags["--reanchor-in-branch"], AllowReanchor: flags["--allow-reanchor"],
		AnchorSHA:        values["--anchor-sha"],
		DeltaProofPassed: flags["--delta-proof-passed"], ReviewProofPassed: flags["--review-proof-passed"],
		Resolved: resolved, Timeout: timeout,
		DryRun: flags["--dry-run"],
	}
	if !opts.DryRun && flags["--in-branch"] {
		validatedClosureHead := ""
		if !flags["--reanchor-in-branch"] {
			validatedClosureHead, err = precheckInBranchWorkflowReviewReceipt(
				ctx, workspace, shipmentID, opts.AnchorSHA,
			)
			if err != nil {
				writef(stderr, "pre-close review receipt eligibility: %v\n", err)
				return 2
			}
		}
		opts.SessionTransitionFunc = func(ctx context.Context) error {
			transition := session.MarkInBranchClosedOptions{
				ShipmentID: shipmentID, SessionID: effectiveSessionID,
				AnchorSHA: opts.AnchorSHA, BaseSHA: values["--base-sha"],
			}
			if opts.ReanchorInBranch {
				evPath, err := shipmentclose.BuildEvidencePath(workspace, shipmentID, featureID)
				if err != nil {
					return fmt.Errorf("resolve reanchor close evidence: %w", err)
				}
				record, _, exists, err := shipmentclose.ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
				if err != nil {
					return fmt.Errorf("read verified reanchor close evidence: %w", err)
				}
				if !exists {
					return errors.New("read verified reanchor close evidence: record is missing")
				}
				previousAnchor, ok := record["last_code_affecting_head"].(string)
				if !ok || !workflowHex40.MatchString(previousAnchor) {
					return errors.New("read verified reanchor close evidence: last_code_affecting_head is missing or invalid")
				}
				lease, err := session.Status(ctx, workspace, shipmentID)
				if err != nil {
					return fmt.Errorf("read verified reanchor session: %w", err)
				}
				if lease.AnchorSHA != previousAnchor && lease.AnchorSHA != opts.AnchorSHA {
					return errors.New("read verified reanchor close evidence: previous anchor does not match the persisted session anchor")
				}
				transition.AllowReanchor = opts.AllowReanchor
				transition.PreviousAnchorSHA = previousAnchor
			}
			if validatedClosureHead != "" {
				currentHead, err := ResolveCommit(ctx, workspace, "HEAD")
				if err != nil {
					return fmt.Errorf("resolve validated closure HEAD: %w", err)
				}
				if currentHead != validatedClosureHead {
					return errors.New("validated pre-close HEAD changed during destructive closure")
				}
			}
			if err := recordInBranchWorkflowReviewReceipt(
				ctx, workspace, shipmentID, opts.AnchorSHA,
			); err != nil {
				return fmt.Errorf("record in-branch closure receipt: %w", err)
			}
			_, transitionErr := markWorkflowInBranchClosedFunc(ctx, workspace, transition)
			return transitionErr
		}
	} else if mergeSHA != "" {
		opts.SessionTransitionFunc = func(ctx context.Context) error {
			_, transitionErr := session.Release(ctx, workspace, session.ReleaseOptions{
				ShipmentID: shipmentID, SessionID: effectiveSessionID, MergeSHA: mergeSHA, AnchorSHA: opts.AnchorSHA,
			})
			return transitionErr
		}
	}
	outcome := runCloseBundleFunc(ctx, opts)
	format := values["--format"]
	if flags["--json"] {
		format = "json"
	}
	if format == "" {
		format = "text"
	}
	return emitCloseBundleOutcome(format, outcome, stdout, stderr)
}

func resolveCloseCommandBacklogit(workspace string, requireLocal bool) (shipmentclose.ResolvedBinary, error) {
	if requireLocal {
		return shipmentclose.ResolveConfiguredWorkspaceBacklogit(workspace)
	}
	_, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), 1<<20)
	if err == nil {
		return shipmentclose.ResolveWorkspaceBacklogit(workspace)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return shipmentclose.ResolvedBinary{}, fmt.Errorf("read close backlog registry: %w", err)
	}
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), 1<<20)
	if err == nil {
		var config struct {
			Backlog struct {
				Tool string `yaml:"tool"`
			} `yaml:"backlog"`
		}
		if err := yaml.Unmarshal(raw, &config); err != nil {
			return shipmentclose.ResolvedBinary{}, fmt.Errorf("parse close backlog configuration: %w", err)
		}
		if config.Backlog.Tool == "backlogit" {
			return shipmentclose.ResolveWorkspaceBacklogit(workspace)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return shipmentclose.ResolvedBinary{}, fmt.Errorf("read close backlog configuration: %w", err)
	}
	return shipmentclose.ResolveBacklogitBinaryFunc(workspace)
}

func RunCompactContextCheck(args []string, stdout, stderr io.Writer) int {
	workspace, target, format := ".", "all", "text"
	check := false
	jsonOutput := false
	seen := map[string]bool{}
	valueFlags := map[string]bool{"--workspace": true, "-w": true, "--target": true, "--format": true}
	thresholdDays, maxFiles, maxKiB := 0, 0, 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--check":
			check = true
		case arg == "--json":
			jsonOutput = true
		case valueFlags[arg]:
			key := arg
			if key == "-w" {
				key = "--workspace"
			}
			if seen[key] || i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				writef(stderr, "invalid or duplicate %s\n", arg)
				return 2
			}
			seen[key] = true
			i++
			switch key {
			case "--workspace":
				workspace = args[i]
			case "--target":
				target = args[i]
			case "--format":
				format = strings.ToLower(args[i])
			}
		case arg == "--threshold-days" || arg == "--max-files" || arg == "--max-size-kib":
			if i+1 >= len(args) {
				writef(stderr, "missing value for %s\n", arg)
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				writef(stderr, "%s requires a positive integer\n", arg)
				return 2
			}
			switch arg {
			case "--threshold-days":
				thresholdDays = n
			case "--max-files":
				maxFiles = n
			case "--max-size-kib":
				maxKiB = n
			}
		default:
			writef(stderr, "unknown compact-context argument: %s\n", arg)
			return 2
		}
	}
	if !check {
		writeln(stderr, "compact-context currently requires --check")
		return 2
	}
	if jsonOutput {
		format = "json"
	}
	if format != "text" && format != "json" && format != "toon" {
		writef(stderr, "--format must be toon, json, or text (got %q)\n", format)
		return 2
	}
	root, err := workflowWorkspace(workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	result, err := shipmentclose.CheckCompactContextThresholds(context.Background(), shipmentclose.CompactContextOptions{
		Workspace: root, Target: target, ThresholdDays: thresholdDays, MaxFiles: maxFiles, MaxSizeKiB: maxKiB,
	})
	if err != nil {
		writef(stderr, "compact-context check: %v\n", err)
		return 2
	}
	return EmitValue(result, format, stdout, stderr)
}

// ShipmentFeatureID resolves the root feature associated with a shipment.
func ShipmentFeatureID(workspace, shipmentID string) (string, error) {
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return "", err
	}
	relBacklog, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return "", fmt.Errorf("resolve shipment backlog root: %w", err)
	}
	if relBacklog == ".." || strings.HasPrefix(relBacklog, ".."+string(filepath.Separator)) {
		return "", errors.New("resolve shipment backlog root: backlog root escapes workspace")
	}
	for _, area := range []string{"queue", "archive"} {
		file := filepath.Join(backlog, area, shipmentID+".md")
		fm, _, err := gates.ParseMarkdownFrontmatter(file)
		if err == nil {
			featureID, _ := fm["parent_id"].(string)
			if featureID != "" {
				return featureID, nil
			}
			manifest, readErr := docsonlycheck.ReadManifestIDs(workspace, filepath.ToSlash(relBacklog), shipmentID)
			if readErr == nil {
				features := make([]string, 0, 1)
				for _, member := range manifest {
					if strings.HasSuffix(member, "-F") {
						features = append(features, member)
					}
				}
				features = UniqueStrings(features)
				if len(features) == 1 {
					return features[0], nil
				}
				if len(features) > 1 {
					return "", fmt.Errorf("shipment %s manifest contains multiple feature roots: %s", shipmentID, strings.Join(features, ","))
				}
			}
		}
	}
	return "", fmt.Errorf("shipment %s has no parent feature", shipmentID)
}

func verifyWorkspaceCloseMerge(ctx context.Context, workspace, sha string) error {
	if !ValidCommitSHA(sha) {
		return errors.New("merge proof must be a full lowercase commit SHA")
	}
	rows, err := workflowGitOutput(ctx, workspace, "--no-replace-objects", "rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return err
	}
	if len(strings.Fields(rows)) < 3 {
		return errors.New("merge proof is not a merge commit")
	}
	_, err = workflowGitOutput(ctx, workspace, "--no-replace-objects", "merge-base", "--is-ancestor", sha, "HEAD")
	return err
}

// PrePRCloseAnchor returns the verified code commit for an in-branch close
// without treating a later operational evidence commit as the code anchor.
func PrePRCloseAnchor(ctx context.Context, workspace, shipment string) (string, error) {
	if !workflowShipmentPattern.MatchString(shipment) {
		return "", errors.New("invalid shipment ID")
	}
	var receipt workflowPrePRReceipt
	err := readWorkflowBoundedReceiptJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "pre-pr", shipment+".json"), &receipt)
	if err != nil {
		return "", fmt.Errorf("read pre-PR receipt for close anchor: %w", err)
	}
	head, err := ResolveCommit(ctx, workspace, "HEAD")
	if err != nil {
		return "", err
	}
	if !receipt.Passed || receipt.SkippedRubber || receipt.SchemaVersion != "1.0.0" || receipt.ShipmentID != shipment ||
		!workflowReceiptHeadIsAncestor(ctx, workspace, receipt.HeadSHA, head) {
		return "", errors.New("pre-PR receipt does not attest this shipment and code ancestry")
	}
	if receipt.HeadSHA != head {
		oid, err := CodeTreeOID(ctx, workspace, head)
		if err != nil {
			return "", err
		}
		if oid != receipt.CodeTreeOID {
			return "", errors.New("code changed since the passing pre-PR receipt")
		}
	}
	return receipt.HeadSHA, nil
}

func FormatCascadeCloseJSON(mode string, outcome shipmentclose.CascadeCloseOutcome) map[string]any {
	mutationMap := map[int]string{
		0:  "yes",
		2:  "no",
		3:  "no",
		4:  "no",
		5:  "yes",
		6:  "indeterminate",
		7:  "unknown",
		8:  "yes",
		9:  "yes",
		10: "unknown",
	}
	mutation := "unknown"
	var phaseWritten any
	if outcome.PhaseWritten != nil {
		phaseWritten = *outcome.PhaseWritten
	}
	if mode == "mutating" || mode == "detach" || mode == "supervisor" || mode == "poll" || mode == "recover" {
		if m, ok := mutationMap[outcome.ExitCode]; ok {
			mutation = m
		}
	} else {
		if outcome.ExitCode == 0 || outcome.ExitCode == 2 || outcome.ExitCode == 3 || outcome.ExitCode == 4 {
			mutation = "no"
		}
		if (outcome.ExitCode == 0 || outcome.ExitCode == 3) && outcome.EvidencePath != nil {
			phaseWritten = "pre_close"
		} else {
			phaseWritten = nil
		}
	}
	if outcome.ExitCode == 2 {
		mutation = "no"
	}
	if mode == "recover" && outcome.ExitCode != 2 {
		if outcome.Recovered {
			mutation = "yes"
		} else if outcome.Action != nil && *outcome.Action == "rollback" {
			mutation = "no"
		} else {
			mutation = "unknown"
		}
	}
	failures := append([]string{}, outcome.Failures...)
	if outcome.ExitCode != 0 && outcome.ExitCode != 3 && outcome.ExitCode != 9 && outcome.Message != "" {
		found := false
		for _, f := range failures {
			if f == outcome.Message {
				found = true
				break
			}
		}
		if !found {
			failures = append(failures, outcome.Message)
		}
	}
	if failures == nil {
		failures = []string{}
	}
	opAction := "review_required"
	if outcome.ExitCode == 0 || outcome.ExitCode == 2 || outcome.ExitCode == 3 || outcome.ExitCode == 9 {
		opAction = "none"
	}

	strOrNil := func(p *string) any {
		if p == nil {
			return nil
		}
		return *p
	}

	payload := map[string]any{
		"mode":                  mode,
		"exit_code":             outcome.ExitCode,
		"evidence_path":         strOrNil(outcome.EvidencePath),
		"phase_written":         phaseWritten,
		"classifier_verdict":    strOrNil(outcome.ClassifierVerdict),
		"engine_verdict":        strOrNil(outcome.EngineVerdict),
		"selected_close_path":   strOrNil(outcome.SelectedClosePath),
		"mutation_possible":     mutation,
		"postcondition_verdict": strOrNil(outcome.PostconditionVerdict),
		"failures":              failures,
		"operator_action":       opAction,
	}
	if mode == "detach" || mode == "supervisor" || mode == "poll" || mode == "recover" {
		payload["journal_path"] = strOrNil(outcome.JournalPath)
	}
	if mode == "poll" {
		payload["outcome_source"] = strOrNil(outcome.OutcomeSource)
		if outcome.RecoveryAvailable != nil {
			payload["recovery_available"] = *outcome.RecoveryAvailable
		} else {
			payload["recovery_available"] = nil
		}
	}
	if mode == "recover" {
		payload["dry_run"] = outcome.DryRun
		payload["recovered"] = outcome.Recovered
		payload["recovery_mode"] = strOrNil(outcome.RecoveryMode)
		payload["recovery_action"] = strOrNil(outcome.Action)
		notes := outcome.Notes
		if notes == nil {
			notes = []string{}
		}
		payload["notes"] = notes
	} else if (mode == "mutating" || mode == "detach") && outcome.ExitCode == 7 && outcome.RecoveryAvailable != nil {
		payload["recovery_available"] = *outcome.RecoveryAvailable
	}
	return payload
}
