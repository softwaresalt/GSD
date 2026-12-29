package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func RunPrePR(args []string, stdout, stderr io.Writer) (exitCode int) {
	opts, flags, err := parseWorkflowArgs(args, map[string]bool{
		"--skip-rubber-duck-check": true, "--linux-ci": true, "--linux-ci-full": true,
		"--no-linux-ci": true, "--require-linux-runtime": true,
	})
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	opts.skipRubber = flags["--skip-rubber-duck-check"]
	opts.linuxCI = flags["--linux-ci"]
	opts.linuxCIFull = flags["--linux-ci-full"]
	opts.noLinuxCI = flags["--no-linux-ci"]
	opts.requireLinux = flags["--require-linux-runtime"]
	if boolCount(opts.linuxCI, opts.linuxCIFull, opts.noLinuxCI) > 1 {
		return workflowFailure(stderr, "pre-PR Linux CI", "--linux-ci, --linux-ci-full, and --no-linux-ci are mutually exclusive")
	}
	workspace, err := workflowWorkspace(opts.workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	opts.workspace = workspace
	linuxCfg, err := preprci.LoadPrePRConfig(opts.workspace)
	if err != nil {
		return workflowFailure(stderr, "pre-PR Linux CI config", err.Error())
	}
	linuxCI, requireLinux, err := resolveWorkflowLinuxMode(opts, linuxCfg)
	if err != nil {
		return workflowFailure(stderr, "pre-PR Linux CI", err.Error())
	}
	linuxFull := resolveWorkflowPrePRFullMode(opts, linuxCfg)
	linuxCfg.RequireLinuxRuntime = requireLinux
	linuxCfg.Full = linuxFull
	if opts.shipment == "" {
		writeln(stderr, "workflow pre-pr requires --shipment")
		return 2
	}
	if !workflowShipmentPattern.MatchString(opts.shipment) {
		writeln(stderr, "workflow pre-pr requires a safe single-token --shipment")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.timeout)
	defer cancel()
	defer func() {
		if exitCode != 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			workflowWritePrePRTimeoutDiagnostic(stderr, opts.timeout)
		}
	}()
	if err := verifyWorkflowSession(ctx, opts.workspace, opts.shipment, opts.sessionID); err != nil {
		writef(stderr, "session verification: %v\n", err)
		return 2
	}
	argv, err := workflowPrePRRunner(opts.workspace, opts.runner, opts.runnerProvided)
	if err != nil {
		writef(stderr, "invalid pre-PR runner attestation: %v\n", err)
		return 2
	}
	hostGoTestFlags, _ := workflowApplyWindowsGoTestHostParallelism(
		runtime.GOOS, argv, workflowGoRunnerFlags(argv), os.Getenv("GOFLAGS"),
	)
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
	manifest, err := docsonlycheck.ReadManifestIDs(opts.workspace, filepath.ToSlash(relBacklog), opts.shipment)
	if err != nil {
		writef(stderr, "read shipment manifest: %v\n", err)
		return 2
	}
	head, err := ResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		writef(stderr, "resolve HEAD: %v\n", err)
		return 2
	}
	candidateTree, err := workflowGitOutput(
		ctx, opts.workspace, "rev-parse", "--verify", head+"^{tree}",
	)
	if err != nil {
		writef(stderr, "resolve candidate tree: %v\n", err)
		return 2
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		ctx, opts.workspace, opts.skipRubber, opts.operatorReason,
	); err != nil {
		writef(stderr, "pre-PR reuse prerequisites: %v\n", err)
		return 2
	}
	if opts.skipRubber {
		audit := map[string]any{
			"shipment_id": opts.shipment, "head_sha": head, "operator_reason": opts.operatorReason,
			"created_at_utc": time.Now().UTC().Format(time.RFC3339Nano),
		}
		if err := AppendJSONL(
			opts.workspace,
			filepath.Join(".gsd", "gates", "rubber-duck-override-audit.jsonl"),
			audit,
		); err != nil {
			writef(stderr, "audit rubber-duck override: %v\n", err)
			return 2
		}
	}
	codeTreeDigest, err := computeCodeRelevantTreeDigest(ctx, opts.workspace, head)
	if err != nil {
		writef(stderr, "pre-PR code-relevant tree digest: %v\n", err)
		return 2
	}
	codeTreeOID, err := CodeTreeOID(ctx, opts.workspace, head)
	if err != nil {
		writef(stderr, "pre-PR code tree OID: %v\n", err)
		return 2
	}
	mergeBase, err := workflowPrePRMergeBase(ctx, opts.workspace, opts.baseRef, opts.baseRefProvided, head)
	if err != nil {
		writef(stderr, "resolve pre-PR merge base: %v\n", err)
		return 2
	}
	linuxMode := workflowPrePRLinuxMode(linuxCI, linuxFull)
	expectedLinuxStatus := "SKIPPED_NOT_REQUESTED"
	if linuxCI {
		expectedLinuxStatus = preprci.IsolatedLinuxExecutedPass
	}
	executionFingerprint, selectedLinuxGuest, err := workflowExecutionFingerprint(
		ctx, opts.workspace, argv, linuxCI, linuxCfg,
	)
	if err != nil {
		return workflowFailure(stderr, "pre-PR Linux guest fingerprint", err.Error())
	}
	identity := workflowPrePRReuseIdentity{
		ShipmentID:            opts.shipment,
		CandidateHeadSHA:      head,
		CandidateTreeSHA:      candidateTree,
		CodeTreeOID:           codeTreeOID,
		CodeTreeDigest:        codeTreeDigest,
		MergeBaseSHA:          mergeBase,
		CanonicalRunner:       strings.Join(argv, " "),
		LinuxCIMode:           linuxMode,
		LinuxCIStatus:         expectedLinuxStatus,
		SkippedRubber:         opts.skipRubber,
		OSArchToolFingerprint: executionFingerprint,
	}
	if err := runWorkflowPrePRFastHygiene(ctx, opts.workspace, head, mergeBase); err != nil {
		writef(stderr, "pre-PR fast hygiene: %v\n", err)
		return 2
	}
	taskIDs := make([]string, 0, len(manifest))
	for _, id := range manifest {
		if workflowTaskPattern.MatchString(id) {
			taskIDs = append(taskIDs, id)
		}
	}
	sort.Strings(taskIDs)
	historical, historicalErr := newWorkflowHistoricalVerificationBatch(
		ctx, opts.workspace, opts.shipment, head, taskIDs, opts.skipRubber,
	)
	if historicalErr != nil {
		return workflowFailure(
			stderr, "pre-pr historical receipt batch", historicalErr.Error(),
		)
	}
	for _, taskID := range taskIDs {
		taskReceipt := historical.taskReceipts[taskID]
		owned := historical.owned[workflowHistoricalKey(taskReceipt.HeadSHA, taskID)]
		if err := verifyWorkflowSharedFileReceiptLineage(ctx, workflowSharedFileReceiptLineageRequest{
			Workspace: opts.workspace, ShipmentID: opts.shipment, TaskID: taskID,
			CandidateHeadSHA: head, Receipt: taskReceipt, ReceiptOwnedPaths: owned,
			ReceiptOwnedDigest: taskReceipt.OwnedPathsDigest, ActiveShipmentTasks: taskIDs,
			Batch: historical,
		}); err != nil {
			return workflowFailure(stderr, "pre-pr task receipt lineage", taskID+": "+err.Error())
		}
		if opts.skipRubber {
			continue
		}
		duck := historical.duckReceipts[taskID]
		duckOwned := historical.owned[workflowHistoricalKey(duck.HeadSHA, taskID)]
		if err := verifyWorkflowRubberDuckReceiptLineageWithBatch(
			ctx, opts.workspace, opts.shipment, taskID, head, taskIDs, duck, duckOwned,
			historical,
		); err != nil {
			return workflowFailure(stderr, "pre-pr rubber-duck receipt lineage", taskID+": "+err.Error())
		}
	}
	var reusableReceipt workflowPrePRReceipt
	receiptErr := readWorkflowJSON(
		opts.workspace,
		filepath.Join(".gsd", "runtime", "receipts", "pre-pr", opts.shipment+".json"),
		&reusableReceipt,
	)
	if receiptErr != nil && !os.IsNotExist(receiptErr) {
		writef(stderr, "read pre-PR receipt: %v\n", receiptErr)
		return 2
	}
	if receiptErr == nil {
		reusable, reusableErr := workflowPrePRReceiptReusable(
			ctx, opts.workspace, reusableReceipt, identity,
		)
		if reusableErr != nil {
			writef(stderr, "verify pre-PR receipt reuse: %v\n", reusableErr)
			return 2
		}
		if reusable {
			workflowPrePRFinalReuseRaceHook()
			finalFingerprint, _, fingerprintErr := workflowExecutionFingerprint(
				ctx, opts.workspace, argv, linuxCI, linuxCfg,
			)
			if fingerprintErr != nil {
				writef(
					stderr,
					"pre-PR reuse final execution fingerprint recheck: %v\n",
					fingerprintErr,
				)
				return 2
			}
			if finalFingerprint != identity.OSArchToolFingerprint {
				writeln(
					stderr,
					"candidate identity changed after pre-PR receipt reuse validation",
				)
				return 2
			}
			if err := validateWorkflowPrePRReusePrerequisites(
				ctx, opts.workspace, opts.skipRubber, opts.operatorReason,
			); err != nil {
				writef(stderr, "pre-PR reuse final clean-tree recheck: %v\n", err)
				return 2
			}
			finalHead, finalTree, identityErr := workflowResolveHeadAndTree(
				ctx, opts.workspace,
			)
			if identityErr != nil {
				writef(stderr, "pre-PR reuse final identity recheck: %v\n", identityErr)
				return 2
			}
			if finalHead != identity.CandidateHeadSHA ||
				finalTree != identity.CandidateTreeSHA {
				writeln(
					stderr,
					"candidate identity changed after pre-PR receipt reuse validation",
				)
				return 2
			}
			return EmitValue(map[string]any{
				"passed":                           true,
				"status":                           "PRE_PR_RECEIPT_REUSED",
				"shipment_id":                      opts.shipment,
				"head_sha":                         head,
				"candidate_tree_sha":               finalTree,
				"code_tree_digest":                 codeTreeDigest,
				"code_tree_oid":                    codeTreeOID,
				"linux_ci_status":                  reusableReceipt.LinuxCIStatus,
				"linux_backend":                    reusableReceipt.LinuxBackend,
				"canonical_runner":                 identity.CanonicalRunner,
				"os_arch_tool_fingerprint":         identity.OSArchToolFingerprint,
				"zero_edge_flake_recoveries":       reusableReceipt.ZeroEdgeRecoveries,
				"deferred_flake_stash_id":          reusableReceipt.DeferredStashID,
				"deferred_flake_stash_line_sha256": reusableReceipt.DeferredStashLineSHA,
				"deferred_flake_stash_feature_id":  reusableReceipt.DeferredStashFeature,
				"residual_risk_citation":           reusableReceipt.ResidualRiskCitation,
				"host_go_test_flags":               hostGoTestFlags,
				"output":                           "PRE_PR_RECEIPT_REUSED",
				"fast_hygiene_executed":            true,
			}, opts.format, stdout, stderr)
		}
	}
	changedPaths, err := workflowCommittedChangedPaths(ctx, opts.workspace, mergeBase, head)
	if err != nil {
		writef(stderr, "derive pre-PR delta: %v\n", err)
		return 2
	}
	selective, err := resolveWorkflowPrePRSelectivePartition(ctx, workflowPrePRSelectiveWiringOptions{
		Workspace:    opts.workspace,
		MergeBase:    mergeBase,
		Head:         head,
		ChangedPaths: changedPaths,
		Request:      buildWorkflowPrePRCheckRequest(opts, linuxCfg, mergeBase),
	})
	if err != nil {
		writef(stderr, "resolve pre-PR impact partition: %v\n", err)
		return 2
	}
	zeroDiffPackages := workflowZeroDiffPackages(
		opts.workspace,
		selective.Partition.ZeroEdgeTests,
		changedPaths,
	)
	ctx, flakeSession := workflowWithZeroEdgeFlakeSession(ctx, zeroDiffPackages)
	linuxStatus := "SKIPPED_NOT_REQUESTED"
	if linuxCI {
		linuxStatus, err = runWorkflowLinuxCIWithSelectedGuest(
			ctx, opts.workspace, head, mergeBase, linuxFull, linuxCfg,
			selectedLinuxGuest, selective.Partition,
		)
		if err != nil {
			return workflowFailure(stderr, "pre-PR Linux CI", err.Error())
		}
		if err := validateWorkflowRequiredLinuxStatus(linuxCI, linuxStatus); err != nil {
			return workflowFailure(stderr, "pre-PR Linux CI", err.Error())
		}
	}
	execResult, err := runWorkflowPrePRVerifiedHostPartition(ctx, workflowPrePRSelectiveWiringOptions{
		Workspace:  opts.workspace,
		RunnerArgv: argv,
		HostRunner: workflowNativeGuestRunner{},
		Target: preprci.AdapterTarget{
			AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod",
		},
		HostFlags: hostGoTestFlags,
	}, selective.Partition, opts.skipRubber, opts.operatorReason)
	if err != nil {
		writef(stderr, "run pre-PR suite: %v\n", err)
		return 2
	}
	shaped, shaperSaved := shapeWorkflowOutputWithSavings(string(execResult.Stdout), string(execResult.Stderr), opts.workspace)
	if execResult.ExitCode != 0 {
		writeln(stderr, shaped)
		return execResult.ExitCode
	}
	finalHead, err := ResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		writef(stderr, "re-resolve candidate HEAD: %v\n", err)
		return 2
	}
	if finalHead != head {
		writeln(stderr, "candidate HEAD changed while pre-PR verification was running")
		return 2
	}
	_, recoveries := flakeSession.values()
	if len(recoveries) > 0 && linuxCI && linuxStatus != preprci.IsolatedLinuxExecutedPass {
		return workflowFailure(stderr, "zero-edge recovery evidence", "all required test lanes must pass before recording a recovery")
	}
	finalFingerprint, _, fingerprintErr := workflowExecutionFingerprint(
		ctx, opts.workspace, argv, linuxCI, linuxCfg,
	)
	if fingerprintErr != nil {
		return workflowFailure(
			stderr,
			"pre-PR execution fingerprint",
			fingerprintErr.Error(),
		)
	}
	if finalFingerprint != identity.OSArchToolFingerprint {
		return workflowFailure(
			stderr,
			"pre-PR execution fingerprint",
			"execution environment, tools, or selected Linux guest state changed while test lanes were running",
		)
	}
	tree, err := workflowGitOutput(ctx, opts.workspace, "rev-parse", "--verify", head+"^{tree}")
	if err != nil {
		writef(stderr, "resolve candidate tree: %v\n", err)
		return 2
	}
	receipt := workflowPrePRReceipt{
		SchemaVersion: "1.0.0", ShipmentID: opts.shipment, HeadSHA: head, CandidateTree: tree,
		CodeTreeDigest: codeTreeDigest, CodeTreeOID: codeTreeOID, MergeBaseSHA: mergeBase,
		CanonicalRunner: identity.CanonicalRunner, LinuxCIMode: linuxMode,
		LinuxCIStatus: linuxStatus, SkippedRubber: opts.skipRubber,
		LinuxBackend:          preprci.LinuxGuestBackend(selectedLinuxGuest),
		OSArchToolFingerprint: identity.OSArchToolFingerprint, TaskIDs: taskIDs,
		Passed: true, CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		ShaperTokensSaved: shaperSaved, ZeroEdgeRecoveries: recoveries,
		HostGoTestFlags: hostGoTestFlags,
	}
	receipt.ToonTokensSaved = workflowTOONSavings(receipt)
	if err := writeWorkflowJSON(opts.workspace, filepath.Join(".gsd", "runtime", "receipts", "pre-pr", opts.shipment+".json"), receipt); err != nil {
		writef(stderr, "write pre-PR receipt: %v\n", err)
		return 2
	}
	return EmitValue(map[string]any{
		"passed": true, "shipment_id": opts.shipment, "head_sha": head, "candidate_tree_sha": tree,
		"code_tree_digest": codeTreeDigest, "code_tree_oid": codeTreeOID, "linux_ci_status": linuxStatus,
		"linux_backend":              receipt.LinuxBackend,
		"canonical_runner":           identity.CanonicalRunner,
		"os_arch_tool_fingerprint":   identity.OSArchToolFingerprint,
		"output":                     shaped,
		"zero_edge_flake_recoveries": recoveries,
		"host_go_test_flags":         hostGoTestFlags,
	}, opts.format, stdout, stderr)
}

func workflowWritePrePRTimeoutDiagnostic(stderr io.Writer, timeout time.Duration) {
	raw, err := json.Marshal(map[string]any{
		"event":   "WORKFLOW_PRE_PR_TIMEOUT",
		"timeout": timeout.String(),
		"error":   context.DeadlineExceeded.Error(),
	})
	if err != nil {
		writeln(stderr, "WORKFLOW_PRE_PR_TIMEOUT timeout="+timeout.String())
		return
	}
	writeln(stderr, string(raw))
}

func workflowPrePRReceiptReusable(
	ctx context.Context,
	workspace string,
	receipt workflowPrePRReceipt,
	identity workflowPrePRReuseIdentity,
) (bool, error) {
	if !receipt.Passed ||
		receipt.SchemaVersion != "1.0.0" ||
		receipt.ShipmentID != identity.ShipmentID ||
		receipt.CodeTreeDigest == "" ||
		receipt.MergeBaseSHA != identity.MergeBaseSHA ||
		receipt.CanonicalRunner != identity.CanonicalRunner ||
		receipt.LinuxCIMode != identity.LinuxCIMode ||
		receipt.LinuxCIStatus != identity.LinuxCIStatus ||
		receipt.SkippedRubber != identity.SkippedRubber ||
		receipt.OSArchToolFingerprint == "" ||
		receipt.OSArchToolFingerprint != identity.OSArchToolFingerprint {
		return false, nil
	}
	legacyFlakeDisposition := len(receipt.ZeroEdgeRecoveries) > 0 &&
		receipt.ZeroEdgeRecoveries[0].Disposition == ""
	if receipt.CodeTreeOID != "" {
		if !workflowHex64.MatchString(receipt.CodeTreeOID) ||
			(receipt.HeadSHA != identity.CandidateHeadSHA && receipt.CodeTreeOID != identity.CodeTreeOID) {
			return false, nil
		}
	} else if receipt.CodeTreeDigest != identity.CodeTreeDigest && !legacyFlakeDisposition {
		return false, nil
	}
	linuxRequired := identity.LinuxCIMode == "linux-ci" ||
		identity.LinuxCIMode == "linux-ci-full"
	switch {
	case linuxRequired:
		if identity.LinuxCIStatus != preprci.IsolatedLinuxExecutedPass ||
			receipt.LinuxCIStatus != preprci.IsolatedLinuxExecutedPass {
			return false, nil
		}
	case identity.LinuxCIMode == "disabled":
		if identity.LinuxCIStatus != "SKIPPED_NOT_REQUESTED" ||
			receipt.LinuxCIStatus != "SKIPPED_NOT_REQUESTED" {
			return false, nil
		}
	default:
		return false, nil
	}
	for _, recovery := range receipt.ZeroEdgeRecoveries {
		serialized, err := json.Marshal(recovery)
		if err != nil || len(serialized) > 2<<10 ||
			recovery.Event != "ZERO_EDGE_FLAKE_RECOVERED" ||
			!workflowGoPackagePath.MatchString(recovery.Package) {
			return false, nil
		}
		if legacyFlakeDisposition {
			if recovery.Disposition != "" ||
				recovery.StashID != receipt.DeferredStashID ||
				recovery.ResidualRiskCitation != receipt.ResidualRiskCitation {
				return false, nil
			}
		} else if recovery.Disposition != workflowFlakeReviewNotes ||
			recovery.StashID != "" || recovery.ResidualRiskCitation != "" {
			return false, nil
		}
	}
	if !legacyFlakeDisposition && (receipt.DeferredStashID != "" || receipt.DeferredStashLineSHA != "" ||
		receipt.DeferredStashFeature != "" || receipt.ResidualRiskCitation != "") {
		return false, nil
	}
	if legacyFlakeDisposition {
		if strings.TrimSpace(receipt.DeferredStashID) == "" ||
			!workflowHex64.MatchString(receipt.DeferredStashLineSHA) ||
			strings.TrimSpace(receipt.DeferredStashFeature) == "" ||
			strings.TrimSpace(receipt.ResidualRiskCitation) == "" {
			return false, nil
		}
		oldTree, err := readWorkflowGitTreeSnapshot(ctx, workspace, receipt.HeadSHA)
		if err != nil {
			return false, err
		}
		candidateTree, err := readWorkflowGitTreeSnapshot(
			ctx, workspace, identity.CandidateHeadSHA,
		)
		if err != nil {
			return false, err
		}
		committed, err := verifyWorkflowCommittedFlakeDisposition(
			ctx, workspace, receipt, oldTree, candidateTree,
		)
		if err != nil {
			return false, err
		}
		if !committed {
			return false, nil
		}
		if receipt.CodeTreeDigest != identity.CodeTreeDigest {
			changed, err := workflowCommittedChangedPaths(
				ctx, workspace, receipt.HeadSHA, identity.CandidateHeadSHA,
			)
			if err != nil {
				return false, err
			}
			backlog, err := backlogroot.Resolve(workspace, nil)
			if err != nil {
				return false, err
			}
			relBacklog, err := filepath.Rel(workspace, backlog)
			if err != nil {
				return false, err
			}
			allowedStash := []string{
				filepath.ToSlash(filepath.Join(relBacklog, "stash.jsonl")),
				filepath.ToSlash(filepath.Join(relBacklog, "archive", "stash.jsonl")),
			}
			roots, err := review.ResolveReviewProseRoots(workspace)
			if err != nil {
				return false, err
			}
			oldProseCandidates := make([]string, 0, len(changed))
			newProseCandidates := make([]string, 0, len(changed))
			for _, rel := range changed {
				oldEntry, oldExists := oldTree.Entries[rel]
				newEntry, newExists := candidateTree.Entries[rel]
				if oldExists && isWorkflowPureProsePath(roots, rel, oldEntry.Mode) {
					oldProseCandidates = append(oldProseCandidates, rel)
				}
				if newExists && isWorkflowPureProsePath(roots, rel, newEntry.Mode) {
					newProseCandidates = append(newProseCandidates, rel)
				}
			}
			if err := oldTree.loadBlobs(
				ctx, workspace, oldProseCandidates,
			); err != nil {
				return false, err
			}
			if err := candidateTree.loadBlobs(
				ctx, workspace, newProseCandidates,
			); err != nil {
				return false, err
			}
			stashChanged := false
			for _, rel := range changed {
				if slices.Contains(allowedStash, rel) {
					stashChanged = true
					continue
				}
				if !workflowCompanionPathPureProseOnExistingSides(
					roots, rel, oldTree, candidateTree,
				) {
					return false, nil
				}
			}
			if !stashChanged {
				return false, nil
			}
		}
	}
	return workflowReceiptHeadIsAncestor(
		ctx, workspace, receipt.HeadSHA, identity.CandidateHeadSHA,
	), nil
}

func workflowCompanionPathPureProseOnExistingSides(
	roots review.ReviewProseRootConfig,
	rel string,
	oldTree, candidateTree workflowGitTreeSnapshot,
) bool {
	for _, tree := range []workflowGitTreeSnapshot{oldTree, candidateTree} {
		entry, exists := tree.Entries[rel]
		if !exists {
			continue
		}
		blob, ok := tree.blob(rel)
		if !isWorkflowPureProsePath(roots, rel, entry.Mode) ||
			!ok || workflowBytesHaveGateReadFrontmatter(blob) {
			return false
		}
	}
	_, existedBefore := oldTree.Entries[rel]
	_, existsAfter := candidateTree.Entries[rel]
	return existedBefore || existsAfter
}

func verifyWorkflowCommittedFlakeDisposition(
	ctx context.Context,
	workspace string,
	receipt workflowPrePRReceipt,
	oldTree, candidateTree workflowGitTreeSnapshot,
) (bool, error) {
	expectedCitation := fmt.Sprintf(
		"P-021 C3 residual risk: zero-edge flake recoveries were deferred to stash %s for Stage deliberation",
		receipt.DeferredStashID,
	)
	if receipt.ResidualRiskCitation != expectedCitation {
		return false, nil
	}
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return false, nil
	}
	rel, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return false, fmt.Errorf("resolve relative backlog root for flake disposition: %w", err)
	}
	stashPaths := []string{
		filepath.ToSlash(path.Join(rel, "stash.jsonl")),
		filepath.ToSlash(path.Join(rel, "archive", "stash.jsonl")),
	}
	existingStashPaths := func(tree workflowGitTreeSnapshot) []string {
		paths := make([]string, 0, len(stashPaths))
		for _, rel := range stashPaths {
			if _, ok := tree.Entries[rel]; ok {
				paths = append(paths, rel)
			}
		}
		return paths
	}
	if err := oldTree.loadBlobs(ctx, workspace, existingStashPaths(oldTree)); err != nil {
		return false, err
	}
	if err := candidateTree.loadBlobs(ctx, workspace, existingStashPaths(candidateTree)); err != nil {
		return false, err
	}
	found := 0
	var evidence []byte
	for _, stashRel := range stashPaths {
		raw, ok := candidateTree.blob(stashRel)
		if !ok {
			continue
		}
		for _, line := range bytes.Split(raw, []byte{'\n'}) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var entry struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(line, &entry); err != nil {
				return false, nil
			}
			if entry.ID == receipt.DeferredStashID {
				found++
				sum := sha256.Sum256(line)
				if fmt.Sprintf("%x", sum[:]) == receipt.DeferredStashLineSHA {
					evidence = append([]byte(nil), line...)
				}
			}
		}
	}
	if found != 1 || len(evidence) == 0 {
		return false, nil
	}
	var entry struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(evidence, &entry); err != nil ||
		entry.ID != receipt.DeferredStashID {
		return false, nil
	}
	parsed, ok := parseWorkflowDeferredFlakeCaptureText(entry.Text)
	if !ok || parsed.ShipmentID != receipt.ShipmentID ||
		parsed.FeatureID != receipt.DeferredStashFeature ||
		parsed.Head != receipt.HeadSHA ||
		parsed.MergeBase != receipt.MergeBaseSHA ||
		!EqualStrings(parsed.TaskIDs, receipt.TaskIDs) {
		return false, nil
	}
	locations := make([]string, 0, len(receipt.ZeroEdgeRecoveries))
	for _, recovery := range receipt.ZeroEdgeRecoveries {
		locations = append(locations, recovery.Lane+":"+recovery.Package)
	}
	if parsed.PRNumber != "N/A" || parsed.ReviewThreadID != "N/A" ||
		!EqualStrings(parsed.Packages, locations) {
		return false, nil
	}
	expected := workflowDeferredFlakeCaptureText(workflowDeferredFlakeCaptureRequest{
		ShipmentID:     receipt.ShipmentID,
		FeatureID:      receipt.DeferredStashFeature,
		TaskIDs:        receipt.TaskIDs,
		PRNumber:       "N/A",
		ReviewThreadID: "N/A",
		Head:           receipt.HeadSHA,
		MergeBase:      receipt.MergeBaseSHA,
		Recoveries:     receipt.ZeroEdgeRecoveries,
	})
	if entry.Text != expected {
		return false, nil
	}
	return workflowFlakeDispositionDeltaExact(oldTree, candidateTree, rel, evidence), nil
}

func workflowFlakeDispositionDeltaExact(
	oldTree, newTree workflowGitTreeSnapshot,
	backlogRel string,
	line []byte,
) bool {
	paths := []string{
		filepath.ToSlash(path.Join(backlogRel, "stash.jsonl")),
		filepath.ToSlash(path.Join(backlogRel, "archive", "stash.jsonl")),
	}
	for i, addedPath := range paths {
		other := paths[1-i]
		oldAdded, _ := oldTree.blob(addedPath)
		newAdded, _ := newTree.blob(addedPath)
		oldOther, _ := oldTree.blob(other)
		newOther, _ := newTree.blob(other)
		expected := append([]byte(nil), oldAdded...)
		if len(expected) > 0 && expected[len(expected)-1] != '\n' {
			expected = append(expected, '\n')
		}
		expected = append(expected, line...)
		if len(expected) == 0 || expected[len(expected)-1] != '\n' {
			expected = append(expected, '\n')
		}
		if bytes.Equal(newAdded, expected) && bytes.Equal(newOther, oldOther) {
			return true
		}
	}
	return false
}

func workflowGitBlobAt(
	ctx context.Context,
	workspace, revision, rel string,
) ([]byte, bool, error) {
	tree, err := workflowReadGitPathsAtRevision(
		ctx, workspace, revision, []string{rel}, true,
	)
	if err != nil {
		return nil, false, err
	}
	entry, ok := tree.Entries[rel]
	if !ok {
		return nil, false, nil
	}
	if entry.Type != "blob" ||
		(entry.Mode != "100644" && entry.Mode != "100755") {
		return nil, false, errors.New("git tree path is not a regular blob")
	}
	blob, ok := tree.blob(rel)
	return blob, ok, nil
}

func workflowWorkingTreeFrontmatterBlob(workspace, rel string) ([]byte, error) {
	abs, err := safefs.ResolveContainedPath(workspace, rel)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(abs)
	if err == nil {
		return raw, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	blob, _, err := workflowGitBlobAt(context.Background(), workspace, "HEAD", rel)
	return blob, err
}
