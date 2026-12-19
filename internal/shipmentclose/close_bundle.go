package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

const (
	outputGuardTokens = 2400
	outputGuardBytes  = outputGuardTokens * 4
	compactReadLimit  = 8 << 20
)

// CloseBundleOptions configures the approval-gated close bundle.
type CloseBundleOptions struct {
	Workspace               string
	WorkspaceRoot           string
	ShipmentID              string
	FeatureID               string
	MergeSHA                string
	ClosureMode             string
	LastCodeAffectingHead   string
	PRModeOverride          string
	TargetRef               string
	Message                 string
	Author                  string
	OperatorReason          string
	AllowCascade            bool
	RequireCascadeApproval  bool
	NativeShipOnly          bool
	ApplyLinkedDispositions bool
	ReanchorInBranch        bool
	AllowReanchor           bool
	AnchorSHA               string
	OldAnchorSHA            string
	PreviousAnchorSHA       string
	DeltaProofPassed        bool
	DeltaTestPassed         bool
	ReviewProofPassed       bool
	ReviewPassed            bool
	Resolved                ResolvedBinary
	Timeout                 int
	CallerWaitSeconds       *int
	Detach                  bool
	DryRun                  bool
	Classification          *gates.CascadeEligibilityResult
	SelectClosePath         func(gates.CascadeEligibilityResult) gates.ClosePathSelection
	Exec                    func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error)
	VerifyBinary            func(string, string) error
	VerifyAfterEach         func(int) error
	SessionTransitionFunc   func(context.Context) error
	RunID                   string
}

// RunCloseBundleOptions is retained as the operation-oriented alias used by callers.
type RunCloseBundleOptions = CloseBundleOptions
type CloseBundleResult = CascadeCloseOutcome

// CompactContextOptions configures the P-020 candidate-threshold check.
type CompactContextOptions struct {
	Workspace     string
	WorkspaceRoot string
	Target        string
	ThresholdDays int
	MaxFiles      int
	MaxSizeKiB    int
	MaxSizeKB     int
	MaxSizeBytes  int64
	Now           time.Time
}

// CheckCompactContextThresholdsOptions is the operation-oriented alias for compact checks.
type CheckCompactContextThresholdsOptions = CompactContextOptions

// CompactContextResult is the bounded result of the P-020 threshold check.
type CompactContextResult struct {
	Target           string   `json:"target"`
	CandidatesFound  bool     `json:"candidates_found"`
	CandidatePaths   []string `json:"candidate_paths"`
	FileCount        int      `json:"file_count"`
	TotalBytes       int64    `json:"total_bytes"`
	ThresholdDays    int      `json:"threshold_days"`
	MaxFiles         int      `json:"max_files"`
	MaxSizeKiB       int      `json:"max_size_kib"`
	CompactionStatus string   `json:"compaction_status"`
	ReasonCode       string   `json:"reason_code"`
}

// CompactContextThresholdResult is an alias for callers that name the threshold operation.
type CompactContextThresholdResult = CompactContextResult

// RunCloseBundle evaluates and executes the closure path selected for a shipment.
func RunCloseBundle(ctx context.Context, opts CloseBundleOptions) CascadeCloseOutcome {
	if ctx == nil {
		ctx = context.Background()
	}
	normalizeCloseBundleOptions(&opts)
	workspace, err := validateCloseBundleWorkspace(opts.Workspace)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	opts.Workspace = workspace
	opts.ApplyLinkedDispositions = opts.ApplyLinkedDispositions || opts.NativeShipOnly
	if opts.Detach && opts.ApplyLinkedDispositions {
		return closeBundleFailure(ExitInput, errors.New("detached close does not support linked deliberation dispositions"))
	}
	if err := validateCascadeIdentifiers(opts.ShipmentID, opts.FeatureID, "", false); err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	if !runIDRe.MatchString(opts.RunID) {
		return closeBundleFailure(ExitInput, errors.New("run_id must be 32 lowercase hexadecimal characters"))
	}
	for name, value := range map[string]string{
		"shipment_id": opts.ShipmentID,
		"feature_id":  opts.FeatureID,
		"anchor_sha":  opts.AnchorSHA,
		"target_ref":  opts.TargetRef,
	} {
		if value != "" && gates.IsOptionLike(value) {
			return closeBundleFailure(ExitInput, fmt.Errorf("%s must not be option-like", name))
		}
	}
	if opts.ClosureMode == "in_branch" && !opts.DryRun && !sha40Re.MatchString(opts.LastCodeAffectingHead) {
		return closeBundleFailureAt(ExitInput, "in_branch close-bundle requires a 40-character lowercase anchor", "pre_close")
	}
	if opts.ClosureMode == "in_branch" && !opts.DryRun &&
		(!sha40Re.MatchString(opts.AnchorSHA) || opts.AnchorSHA != opts.LastCodeAffectingHead) {
		return closeBundleFailureAt(ExitInput, "in_branch close-bundle requires AnchorSHA to equal LastCodeAffectingHead", "pre_close")
	}

	if opts.DryRun && opts.ReanchorInBranch {
		return closeBundleFailure(ExitInput, errors.New("close-bundle dry-run cannot reanchor"))
	}
	if opts.ReanchorInBranch {
		if !opts.AllowReanchor || strings.TrimSpace(opts.OperatorReason) == "" {
			return closeBundleFailureAt(ExitInput, "REANCHOR_APPROVAL_REQUIRED: --allow-reanchor and --operator-reason are required", "pre_close")
		}
		if err := appendCloseBundleAudit(opts, "reanchor_in_branch"); err != nil {
			return closeBundleFailure(ExitInput, err)
		}
		return reanchorCloseBundle(ctx, opts)
	}
	if !opts.DryRun {
		if !opts.ApplyLinkedDispositions {
			if outcome, handled := resumePendingSafeCloseTransition(ctx, opts); handled {
				return outcome
			}
		}
		if opts.ApplyLinkedDispositions {
			path, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
			if err != nil {
				return closeBundleFailure(ExitInput, err)
			}
			record, _, exists, err := ReadAndVerifyPairEvidenceRecord(path, opts.ShipmentID, opts.FeatureID)
			if exists && err != nil {
				return closeBundleFailure(ExitLocked, err)
			}
			if exists && record["phase"] == "invoking" {
				return operatorRecoveryRequired(path)
			}
			if exists && (hasRecoverableCascadeTransition(record) || hasPendingNativeDispositions(record) ||
				record["phase"] == "post_close" && record["selected_close_path"] == gates.ClosePathSafeClose) {
				runID, _ := record["run_id"].(string)
				lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, opts.RunID, "cascade_session_recovery:"+runID)
				if err != nil {
					code, message := pairLockFailure(err)
					return closeBundleFailure(code, errors.New(message))
				}
				defer lock.Release()
				record, _, exists, err := ReadAndVerifyPairEvidenceRecord(path, opts.ShipmentID, opts.FeatureID)
				if err != nil || !exists || record["run_id"] != runID {
					return closeBundleFailure(ExitLocked, errors.New("recoverable cascade evidence changed while acquiring the pair lock"))
				}
				if hasPendingNativeDispositions(record) {
					return resumeNativeDispositions(ctx, opts, path, record)
				}
				return resumePendingCascadeTransition(RunCascadeCloseOptions{
					Workspace: opts.Workspace, ShipmentID: opts.ShipmentID, FeatureID: opts.FeatureID,
					MergeSHA: opts.MergeSHA, ClosureMode: opts.ClosureMode, LastCodeAffectingHead: opts.LastCodeAffectingHead,
					SessionTransitionFunc: opts.SessionTransitionFunc, ApplyLinkedDispositions: true,
				}, path, record)
			}
		}
	}
	if err := verifyCloseBundleAdmission(opts); err != nil {
		return closeBundleFailureAt(ExitInput, err.Error(), "pre_close")
	}

	classification := classifyCloseBundle(opts)
	var selection gates.ClosePathSelection
	if opts.ApplyLinkedDispositions {
		resolved, err := resolveCloseBundleBinary(opts.Workspace, opts.Resolved, true)
		if err != nil {
			return closeBundleFailure(ExitInput, err)
		}
		verify := opts.VerifyBinary
		if verify == nil {
			verify = VerifyBinarySHA256Func
		}
		if err := verify(resolved.Path, resolved.SHA256); err != nil {
			return closeBundleFailure(ExitInput, err)
		}
		versionCtx, cancel := context.WithTimeout(ctx, engineProbeTimeout)
		engine, err := probeCloseBundleEngine(versionCtx, opts, resolved)
		cancel()
		if err == nil {
			err = backlogexec.VerifyCloseBuild(engine.Version, engine.Commit, resolved.SHA256)
		}
		if err != nil {
			return closeBundleFailure(ExitInput, err)
		}
		opts.Resolved = resolved
		selection = gates.SelectClosePath(classifierVerdictOf(classification), classification.ReasonCode, engine)
		plan := gates.ComputeLinkedDeliberationDisposition(opts.Workspace, opts.ShipmentID, selection.EngineVerdict, "")
		selection, _ = enforceLinkedDeliberationGate(selection, plan)
		if opts.NativeShipOnly && selection.SelectedClosePath != gates.ClosePathCascade {
			return closeBundleFailureAt(ExitInput, fmt.Sprintf(
				"native Backlogit close requires verified cascade eligibility (%s); no shipment or member was changed", selection.ReasonCode), "pre_close")
		}
		if opts.DryRun && selection.SelectedClosePath == gates.ClosePathCascade {
			root, err := backlogroot.Resolve(opts.Workspace, nil)
			if err != nil {
				return closeBundleFailure(ExitInput, err)
			}
			preflightCtx, cancel := context.WithTimeout(ctx, engineProbeTimeout)
			_, err = preflightNativeDispositions(preflightCtx, root, plan, classification.ManifestItemIDs, resolved.SHA256)
			cancel()
			if err != nil {
				return closeBundleFailure(ExitInput, fmt.Errorf("preflight backlog evidence before archival: %w", err))
			}
		}
	} else {
		selection = classifyCloseSelection(ctx, opts, classification)
	}

	if selection.SelectedClosePath == gates.ClosePathCascade && !opts.AllowCascade && (!opts.ApplyLinkedDispositions || !opts.DryRun) {
		if opts.NativeShipOnly || opts.RequireCascadeApproval || opts.ApplyLinkedDispositions {
			return cascadeApprovalRequired("CASCADE_APPROVAL_REQUIRED: --allow-cascade and --operator-reason are required")
		}
		selection.SelectedClosePath = gates.ClosePathSafeClose
		if selection.ReasonCode == "" {
			selection.ReasonCode = "CASCADE_APPROVAL_NOT_GRANTED"
		}
	}
	if opts.DryRun {
		if selection.SelectedClosePath == gates.ClosePathSafeClose && opts.ApplyLinkedDispositions {
			return unsupportedNativeSafeClose()
		}
		if selection.SelectedClosePath == gates.ClosePathSafeClose && opts.Classification == nil {
			if err := verifySafeCloseEligibility(gates.ResolveBacklogStorageRoot(opts.Workspace, nil), opts.ShipmentID, classification.ManifestItemIDs); err != nil {
				return closeBundleFailure(ExitInput, err)
			}
		}
		return CascadeCloseOutcome{
			DryRun: true, Message: "close path selected; no state changed",
			SelectedClosePath: strPtr(selection.SelectedClosePath), ClassifierVerdict: strPtr(selection.ClassifierVerdict),
			EngineVerdict: strPtr(selection.EngineVerdict),
		}
	}
	if selection.SelectedClosePath == gates.ClosePathCascade {
		if strings.TrimSpace(opts.OperatorReason) == "" {
			return cascadeApprovalRequired("CASCADE_APPROVAL_REQUIRED: --operator-reason is required with --allow-cascade")
		}
		if err := appendCloseBundleAudit(opts, "cascade"); err != nil {
			return closeBundleFailure(ExitInput, err)
		}
		return RunCascadeClose(RunCascadeCloseOptions{
			Workspace:               opts.Workspace,
			ShipmentID:              opts.ShipmentID,
			FeatureID:               opts.FeatureID,
			MergeSHA:                opts.MergeSHA,
			ClosureMode:             opts.ClosureMode,
			LastCodeAffectingHead:   opts.LastCodeAffectingHead,
			Message:                 opts.Message,
			Author:                  opts.Author,
			Resolved:                opts.Resolved,
			Timeout:                 opts.Timeout,
			CallerWaitSeconds:       opts.CallerWaitSeconds,
			Detach:                  opts.Detach,
			ApplyLinkedDispositions: opts.ApplyLinkedDispositions,
			SessionTransitionFunc:   opts.SessionTransitionFunc,
			RunID:                   opts.RunID,
		})
	}

	// The supported Backlogit engine requires shipment ship to transition to
	// shipped. The old sequence of individual archives followed by a generic
	// move could partially mutate the shipment before that move is rejected.
	if opts.ApplyLinkedDispositions {
		return unsupportedNativeSafeClose()
	}
	return runSafeCloseBundle(ctx, opts, classification, selection)
}

// linkedCloseUnprovableGuidance is the operator guidance for a native close whose evidence is still in phase
// invoking. Recovery refuses these records, so it must not be offered.
const linkedCloseUnprovableGuidance = "GSD cannot recover this close automatically; inspect the shipment and its linked deliberations with " +
	"the workspace-local backlogit CLI (.bin/backlogit) and resolve it there; do not retry the close blindly"

// operatorRecoveryRequired refuses a close whose evidence is still in phase invoking: the archival may or may not
// have run, so completion is never inferred and the shipment command is never replayed blindly.
func operatorRecoveryRequired(evPath string) CascadeCloseOutcome {
	message := "OPERATOR_RECOVERY_REQUIRED: existing evidence record is in phase invoking; the close outcome is not provable, " +
		"so completion was not inferred and the shipment was not replayed; " + linkedCloseUnprovableGuidance
	return CascadeCloseOutcome{
		ExitCode: ExitLocked, Message: message, EvidencePath: strPtr(evPath), PhaseWritten: strPtr("invoking"),
		RecoveryAvailable: boolPtr(false), Failures: []string{message},
	}
}

// cascadeApprovalRequired is the nonmutating result for an eligible cascade that lacks explicit approval.
func cascadeApprovalRequired(message string) CascadeCloseOutcome {
	return CascadeCloseOutcome{
		ExitCode:          ExitInput,
		Message:           message,
		PhaseWritten:      strPtr("pre_close"),
		SelectedClosePath: strPtr(gates.ClosePathCascade),
		Failures:          []string{message},
	}
}

func unsupportedNativeSafeClose() CascadeCloseOutcome {
	return closeBundleFailureAt(ExitInput, "Backlogit cannot safely execute SAFE_CLOSE with a generic shipment move; no changes applied and no cascade was authorized or substituted", "pre_close")
}

func classifyCloseBundle(opts CloseBundleOptions) gates.CascadeEligibilityResult {
	if opts.Classification != nil {
		return *opts.Classification
	}
	return gates.EvaluateShipmentCascadeEligibility(opts.Workspace, opts.ShipmentID, "")
}

func normalizeCloseBundleOptions(opts *CloseBundleOptions) {
	if opts.Workspace == "" {
		opts.Workspace = opts.WorkspaceRoot
	}
	if opts.OldAnchorSHA == "" {
		opts.OldAnchorSHA = opts.PreviousAnchorSHA
	}
	opts.DeltaProofPassed = opts.DeltaProofPassed || opts.DeltaTestPassed
	opts.ReviewProofPassed = opts.ReviewProofPassed || opts.ReviewPassed
	if opts.ClosureMode == "in_branch" {
		if opts.LastCodeAffectingHead == "" {
			opts.LastCodeAffectingHead = opts.AnchorSHA
		}
		if opts.AnchorSHA == "" {
			opts.AnchorSHA = opts.LastCodeAffectingHead
		}
	}
	if opts.RunID == "" {
		opts.RunID = NewRunID()
	}
}

func classifyCloseSelection(ctx context.Context, opts CloseBundleOptions, classification gates.CascadeEligibilityResult) gates.ClosePathSelection {
	if opts.SelectClosePath != nil {
		return opts.SelectClosePath(classification)
	}
	resolved, err := resolveCloseBundleBinary(opts.Workspace, opts.Resolved, false)
	engine := gates.EngineSemanticsDecision{EngineVerdict: gates.EngineVerdictUnverified, ProbeSurface: "cli"}
	if err == nil {
		verifyBinary := opts.VerifyBinary
		if verifyBinary == nil {
			verifyBinary = VerifyBinarySHA256Func
		}
		if verifyBinary(resolved.Path, resolved.SHA256) == nil {
			decision, probeErr := probeCloseBundleEngine(ctx, opts, resolved)
			if probeErr == nil {
				engine = decision
			}
		}
	}
	return gates.SelectClosePath(classifierVerdictOf(classification), classification.ReasonCode, engine)
}

func probeCloseBundleEngine(ctx context.Context, opts CloseBundleOptions, resolved ResolvedBinary) (gates.EngineSemanticsDecision, error) {
	execFn := opts.Exec
	if execFn == nil {
		execFn = procexec.ExecFixedArgv
	}
	argv := []string{resolved.Path, "version", "--no-update-check", "--format", "json"}
	started := time.Now()
	result, err := runCloseBundleExec(ctx, execFn, opts.Workspace, resolved.Path, argv)
	latency := time.Since(started)
	_ = latency
	if err != nil || result.ExitCode != 0 {
		return gates.EngineSemanticsDecision{EngineVerdict: gates.EngineVerdictUnverified},
			formatExecFailure("probe backlogit capabilities", argv, result, err)
	}
	var payload struct {
		Version string `json:"version"`
		Current string `json:"current"`
		Commit  string `json:"commit"`
	}
	raw := []byte(strings.ToValidUTF8(Redact(string(result.Stdout)), "\uFFFD"))
	if err := json.Unmarshal(raw, &payload); err != nil {
		return gates.EngineSemanticsDecision{EngineVerdict: gates.EngineVerdictUnverified}, fmt.Errorf("probe backlogit capabilities returned invalid JSON: %w", err)
	}
	version := strings.TrimSpace(payload.Version)
	if version == "" {
		version = strings.TrimSpace(payload.Current)
	}
	if version == "" {
		return gates.EngineSemanticsDecision{EngineVerdict: gates.EngineVerdictUnverified}, errors.New("probe backlogit capabilities reported no version")
	}
	return gates.AssessCascadeEngineSemanticsForWorkspace(opts.Workspace, "cli", "cli", version, strings.TrimSpace(payload.Commit)), nil
}

func runSafeCloseBundle(ctx context.Context, opts CloseBundleOptions, classification gates.CascadeEligibilityResult, selection gates.ClosePathSelection) CascadeCloseOutcome {
	resolved, err := resolveCloseBundleBinary(opts.Workspace, opts.Resolved, false)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	verifyBinary := opts.VerifyBinary
	if verifyBinary == nil {
		verifyBinary = VerifyBinarySHA256Func
	}
	if err := verifyBinary(resolved.Path, resolved.SHA256); err != nil {
		return closeBundleFailure(ExitInput, fmt.Errorf("verify pinned backlogit binary: %w", err))
	}
	execFn := opts.Exec
	if execFn == nil {
		execFn = procexec.ExecFixedArgv
	}

	runID := opts.RunID
	lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, "safe_close")
	if err != nil {
		code, message := pairLockFailure(err)
		return closeBundleFailure(code, errors.New(message))
	}
	defer lock.Release()

	storageRoot := gates.ResolveBacklogStorageRoot(opts.Workspace, nil)
	members := append([]string(nil), classification.ManifestItemIDs...)
	sort.Strings(members)
	if opts.Classification == nil {
		if err := verifySafeCloseEligibility(storageRoot, opts.ShipmentID, members); err != nil {
			return closeBundleFailure(ExitInput, err)
		}
	}
	memberSnaps := gates.CaptureMemberSnapshots(storageRoot, members)
	engine := gates.EngineSemanticsDecision{
		ProbeSurface:  "cli",
		EngineVerdict: selection.EngineVerdict,
		ReasonCode:    selection.ReasonCode,
	}
	var probeErr error
	delibPlan := gates.ComputeLinkedDeliberationDisposition(opts.Workspace, opts.ShipmentID, engine.EngineVerdict, storageRoot)
	protected, snapshotErr := captureProtectedObservationSnapshots(storageRoot, classification, engine, delibPlan)
	if snapshotErr != nil {
		return closeBundleFailure(ExitInput, snapshotErr)
	}
	preClose := buildPreClose(
		classification,
		gates.SimulateCascadeShipSemantics(opts.Workspace, opts.ShipmentID, ""),
		engine,
		probeErr,
		0,
		selection,
		delibPlan,
		memberSnaps,
		gates.CaptureMemberSnapshots(storageRoot, classification.OutOfManifestDescendantIDs),
		protected,
	)
	record := map[string]any{
		"schema_version":      1,
		"run_id":              runID,
		"shipment_id":         opts.ShipmentID,
		"feature_id":          opts.FeatureID,
		"merge_commit_sha":    opts.MergeSHA,
		"phase":               "pre_close",
		"captured_at":         UTCNow(),
		"classifier_verdict":  selection.ClassifierVerdict,
		"engine_verdict":      selection.EngineVerdict,
		"selected_close_path": gates.ClosePathSafeClose,
		"tool":                map[string]any{"binary_path": resolved.Path, "binary_sha256": resolved.SHA256},
		"pre_close":           preClose,
	}
	applySafeCloseIdentity(record, opts, storageRoot)
	evPath, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	journal, jDir, err := CreateJournal(opts.Workspace, opts.ShipmentID, opts.FeatureID, safeCloseCommandSHA(opts), "safe_close", safeCloseTimeout(opts.Timeout), nil, []string{resolved.Path, "archive", "<manifest-member>"})
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	journal.RunID = runID
	journal.State = "spawned"
	journal.SelectedClosePath = gates.ClosePathSafeClose
	journal.PhaseWritten = "pre_close"
	if err := SaveJournal(jDir, journal); err != nil {
		return closeBundleFailure(ExitInput, err)
	}

	operation := 0
	fail := func(cause error) CascadeCloseOutcome {
		return finalizeSafeCloseFailure(ctx, opts, record, evPath, journal, jDir, cause)
	}
	for _, memberID := range members {
		operation++
		argv := []string{resolved.Path, "archive", memberID, "--no-update-check"}
		result, execErr := runCloseBundleExec(ctx, execFn, opts.Workspace, resolved.Path, argv)
		if execErr != nil || result.ExitCode != 0 {
			return fail(formatExecFailure("archive member", argv, result, execErr))
		}
		if err := verifySafeCloseStep(opts, preClose, storageRoot, operation); err != nil {
			return fail(err)
		}
	}
	for _, argv := range [][]string{
		{resolved.Path, "move", opts.ShipmentID, "--no-update-check", "--status", "shipped"},
		{resolved.Path, "archive", opts.ShipmentID, "--no-update-check"},
	} {
		operation++
		result, execErr := runCloseBundleExec(ctx, execFn, opts.Workspace, resolved.Path, argv)
		if execErr != nil || result.ExitCode != 0 {
			return fail(formatExecFailure("close shipment", argv, result, execErr))
		}
		if err := verifySafeCloseStep(opts, preClose, storageRoot, operation); err != nil {
			return fail(err)
		}
	}
	if err := verifyArchiveDeletionBound(ctx, execFn, opts.Workspace); err != nil {
		return fail(err)
	}
	if err := verifySafeCloseFinalState(opts, storageRoot, members, preClose); err != nil {
		return fail(err)
	}
	record["phase"] = "post_close"
	record["mutation_state"] = "complete"
	record["post_close"] = map[string]any{
		"postcondition_verdict": "pass",
		"session_transition":    "pending",
		"bundle": map[string]any{
			"verification_mode": "safe_close_verify_after_each",
			"operations":        operation,
			"failures":          []string{},
		},
	}
	if opts.SessionTransitionFunc != nil {
		pending, err := persistPendingSafeCloseTransition(opts, record, journal, jDir, nil)
		if err != nil {
			return closeBundleFailure(ExitPostWriteFailed, err)
		}
		evPath = pending
		if err := opts.SessionTransitionFunc(ctx); err != nil {
			return finalizeSafeCloseTransitionFailure(opts, record, evPath, journal, jDir, err)
		}
		record["post_close"].(map[string]any)["session_transition"] = "complete"
	} else {
		record["post_close"].(map[string]any)["session_transition"] = "not_applicable"
	}
	record["completed_at"] = UTCNow()
	written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
	if err != nil {
		return fail(err)
	}

	journal.State = "complete"
	journal.Outcome = "completed"
	zero := ExitOK
	journal.ExitCode = &zero
	journal.PhaseWritten = "post_close"
	journal.PostconditionVerdict = "pass"
	journal.FinishedAtUTC = UTCNow()
	if err := SaveJournal(jDir, journal); err != nil {
		return closeBundleFailure(ExitPostWriteFailed, err)
	}
	return CascadeCloseOutcome{
		ExitCode:             ExitOK,
		Message:              "SAFE_CLOSE completed with verify-after-each",
		EvidencePath:         strPtr(written),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    strPtr(selection.ClassifierVerdict),
		EngineVerdict:        strPtr(selection.EngineVerdict),
		SelectedClosePath:    strPtr(gates.ClosePathSafeClose),
		PostconditionVerdict: strPtr("pass"),
		Notes:                []string{},
		Failures:             []string{},
	}
}

func resumePendingSafeCloseTransition(ctx context.Context, opts CloseBundleOptions) (CascadeCloseOutcome, bool) {
	evPath, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	if err != nil {
		return closeBundleFailure(ExitInput, err), true
	}
	record, _, exists, err := ReadAndVerifyPairEvidenceRecord(evPath, opts.ShipmentID, opts.FeatureID)
	if err != nil || !exists {
		return CascadeCloseOutcome{}, false
	}
	post, _ := record["post_close"].(map[string]any)
	transition, _ := post["session_transition"].(string)
	transitionComplete := transition == "complete"
	if record["phase"] != "post_close" ||
		record["selected_close_path"] != gates.ClosePathSafeClose ||
		post["postcondition_verdict"] != "pass" ||
		(!transitionComplete && transition != "pending") {
		return CascadeCloseOutcome{}, false
	}
	if !transitionComplete && opts.SessionTransitionFunc == nil {
		return CascadeCloseOutcome{}, false
	}
	if opts.ClosureMode == "in_branch" {
		anchor, _ := record["last_code_affecting_head"].(string)
		if anchor != opts.LastCodeAffectingHead {
			return closeBundleFailure(ExitPostconditionFailed, errors.New("pending SAFE_CLOSE anchor does not match supplied anchor")), true
		}
	} else {
		merge, _ := record["merge_commit_sha"].(string)
		if merge != opts.MergeSHA {
			return closeBundleFailure(ExitPostconditionFailed, errors.New("pending SAFE_CLOSE merge SHA does not match supplied merge SHA")), true
		}
	}
	if !transitionComplete {
		classification := classifyCloseBundle(opts)
		storageRoot := gates.ResolveBacklogStorageRoot(opts.Workspace, nil)
		pre, _ := record["pre_close"].(map[string]any)
		if err := verifySafeCloseFinalState(opts, storageRoot, classification.ManifestItemIDs, pre); err != nil {
			return closeBundleFailure(ExitPostconditionFailed, fmt.Errorf("resume pending SAFE_CLOSE: %w", err)), true
		}
	}
	runID, _ := record["run_id"].(string)
	jDir := JournalDir(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	journal, err := LoadJournal(jDir)
	if err != nil || journal.RunID != runID ||
		(journal.State != "transition_pending" && journal.State != "spawned" && journal.State != "complete") {
		message := "pending SAFE_CLOSE journal does not match durable evidence"
		if err != nil {
			message += ": " + err.Error()
		}
		return CascadeCloseOutcome{
			ExitCode: ExitLocked, Message: message, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			RecoveryAvailable: boolPtr(true), Failures: []string{message},
		}, true
	}
	if transitionComplete && journal.State == "complete" {
		return CascadeCloseOutcome{
			ExitCode: ExitOK, Message: "SAFE_CLOSE already completed",
			EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir), PhaseWritten: strPtr("post_close"),
			SelectedClosePath: strPtr(gates.ClosePathSafeClose), PostconditionVerdict: strPtr("pass"),
		}, true
	}
	lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, "safe_close_recovery")
	if err != nil {
		code, message := pairLockFailure(err)
		return closeBundleFailure(code, errors.New(message)), true
	}
	defer lock.Release()
	written := evPath
	if !transitionComplete {
		if err := opts.SessionTransitionFunc(ctx); err != nil {
			return finalizeSafeCloseTransitionFailure(opts, record, evPath, journal, jDir, err), true
		}
		post["session_transition"] = "complete"
		delete(post, "session_transition_error")
		delete(post, "failures")
		record["completed_at"] = UTCNow()
		written, err = WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		if err != nil {
			return closeBundleFailure(ExitPostWriteFailed, err), true
		}
	}
	zero := ExitOK
	journal.State = "complete"
	journal.Outcome = "completed"
	journal.ExitCode = &zero
	journal.PhaseWritten = "post_close"
	journal.PostconditionVerdict = "pass"
	journal.FinishedAtUTC = UTCNow()
	journal.EvidencePath = written
	journal.Failures = nil
	if err := SaveJournal(jDir, journal); err != nil {
		return closeBundleFailure(ExitPostWriteFailed, err), true
	}
	return CascadeCloseOutcome{
		ExitCode: ExitOK, Message: "SAFE_CLOSE session transition recovered",
		EvidencePath: strPtr(written), JournalPath: strPtr(jDir), PhaseWritten: strPtr("post_close"),
		SelectedClosePath: strPtr(gates.ClosePathSafeClose), PostconditionVerdict: strPtr("pass"),
		Recovered: true,
	}, true
}

func verifyCloseBundleAdmission(opts CloseBundleOptions) error {
	phase := "pre_claim"
	if opts.ClosureMode == "in_branch" {
		phase = "lifecycle"
	}
	staging := gates.EvaluatePRModeStagingAdmission(opts.Workspace, opts.ShipmentID, phase, opts.PRModeOverride)
	if staging.Status != "pass" {
		return fmt.Errorf("close-bundle blocked by %s: %s", staging.Token, staging.Message)
	}
	active := gates.EvaluateActiveShipmentInvariantWithPRMode(opts.Workspace, opts.ShipmentID, phase, opts.PRModeOverride)
	if active.Status != "pass" {
		return fmt.Errorf("close-bundle blocked by %s: %s", active.Token, active.Message)
	}
	return nil
}

func verifySafeCloseStep(opts CloseBundleOptions, preClose map[string]any, storageRoot string, operation int) error {
	if opts.VerifyAfterEach != nil {
		if err := opts.VerifyAfterEach(operation); err != nil {
			return fmt.Errorf("verify-after-each operation %d: %w", operation, err)
		}
	}
	if mutations := verifyObservationSetInvariance(storageRoot, preClose); len(mutations) > 0 {
		return fmt.Errorf("verify-after-each operation %d: %s", operation, strings.Join(mutations, "; "))
	}
	return nil
}

func verifySafeCloseEligibility(storageRoot, shipmentID string, members []string) error {
	// Injected, non-filesystem selection hooks are used by unit tests; production safe close
	// always has at least one explicit manifest member.
	if len(members) == 0 {
		return errors.New("safe-close refused: shipment manifest has no explicit members")
	}
	for _, id := range append(append([]string(nil), members...), shipmentID) {
		if gates.IsOptionLike(id) {
			return fmt.Errorf("safe-close refused: option-like manifest member %q", id)
		}
		location, _, fm := gates.LocateItemFile(storageRoot, id)
		if location == "missing" || location == "corrupt" || location == "ambiguous" {
			return fmt.Errorf("safe-close refused: %s is %s", id, location)
		}
		if _, ok := fm["id"].(string); !ok {
			return fmt.Errorf("safe-close refused: %s has no valid id", id)
		}
	}
	return nil
}

func verifySafeCloseFinalState(opts CloseBundleOptions, storageRoot string, members []string, preClose map[string]any) error {
	for _, id := range append(append([]string(nil), members...), opts.ShipmentID) {
		location, _, fm := gates.LocateItemFile(storageRoot, id)
		if location != "archive" {
			return fmt.Errorf("safe-close final state: %s is %s, want archive", id, location)
		}
		status, _ := fm["status"].(string)
		archivedStatus, _ := fm["archived_status"].(string)
		if status != "archived" && status != "shipped" {
			return fmt.Errorf("safe-close final state: %s status=%q", id, status)
		}
		if id == opts.ShipmentID && archivedStatus != "shipped" {
			return fmt.Errorf("safe-close final state: shipment archived_status=%q, want shipped", archivedStatus)
		}
	}
	if mutations := verifyObservationSetInvariance(storageRoot, preClose); len(mutations) > 0 {
		return fmt.Errorf("safe-close final observation drift: %s", strings.Join(mutations, "; "))
	}
	return nil
}

func verifyArchiveDeletionBound(ctx context.Context, execFn func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error), workspace string) error {
	backlogDir, err := backlogroot.Resolve(workspace, nil)
	if err != nil || !directoryExists(filepath.Join(workspace, ".git")) {
		return nil
	}
	rel, err := filepath.Rel(workspace, filepath.Join(backlogDir, "archive"))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("P-007 archive deletion check: backlog archive escapes workspace")
	}
	res, execErr := execFn(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "diff", "HEAD", "--name-only", "--diff-filter=D", "--", filepath.ToSlash(rel)},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: procexec.DefaultMaxExecOutputBytes,
		WorkspaceRoot:  workspace,
	})
	if execErr != nil {
		return fmt.Errorf("P-007 archive deletion check: %w", execErr)
	}
	if res.ExitCode != 0 {
		return formatExecFailure("P-007 archive deletion check", []string{"git", "diff"}, res, nil)
	}
	deletions := strings.TrimSpace(shapeCloseBundleOutput(string(res.Stdout), workspace))
	if deletions != "" {
		return fmt.Errorf("P-007 archive deletion check failed: %s", deletions)
	}
	return nil
}

func finalizeSafeCloseFailure(ctx context.Context, opts CloseBundleOptions, record map[string]any, evPath string, journal *CloseJournal, jDir string, cause error) CascadeCloseOutcome {
	_ = ctx
	message := shapeCloseBundleOutput(Redact(cause.Error()), opts.Workspace)
	record["phase"] = "post_close"
	record["mutation_state"] = "indeterminate"
	record["completed_at"] = UTCNow()
	record["post_close"] = map[string]any{
		"postcondition_verdict": "fail",
		"failures":              []string{message},
	}
	if _, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record); err != nil {
		message += "; cannot publish failure evidence: " + err.Error()
	}
	journal.State = "failed"
	journal.Outcome = "postcondition_failed"
	exitCode := ExitPostconditionFailed
	journal.ExitCode = &exitCode
	journal.PhaseWritten = "post_close"
	journal.PostconditionVerdict = "fail"
	journal.FinishedAtUTC = UTCNow()
	_ = SaveJournal(jDir, journal)
	return CascadeCloseOutcome{
		ExitCode:             ExitPostconditionFailed,
		Message:              message,
		EvidencePath:         strPtr(evPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		SelectedClosePath:    strPtr(gates.ClosePathSafeClose),
		PostconditionVerdict: strPtr("fail"),
		Failures:             []string{message},
	}
}

func persistPendingSafeCloseTransition(opts CloseBundleOptions, record map[string]any, journal *CloseJournal, jDir string, transitionErr error) (string, error) {
	post, ok := record["post_close"].(map[string]any)
	if !ok {
		return "", errors.New("pending SAFE_CLOSE evidence is missing post_close")
	}
	post["session_transition"] = "pending"
	delete(record, "completed_at")
	message := ""
	if transitionErr != nil {
		message = shapeCloseBundleOutput(Redact(transitionErr.Error()), opts.Workspace)
		post["session_transition_error"] = message
		post["failures"] = []string{message}
	} else {
		delete(post, "session_transition_error")
		delete(post, "failures")
	}
	written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
	if err != nil {
		return "", err
	}
	if journal != nil {
		journal.State = "transition_pending"
		journal.Outcome = "session_transition_pending"
		journal.ExitCode = nil
		journal.PhaseWritten = "post_close"
		journal.EvidencePath = written
		journal.SelectedClosePath = gates.ClosePathSafeClose
		journal.PostconditionVerdict = "pass"
		journal.FinishedAtUTC = ""
		journal.Failures = nil
		if message != "" {
			journal.Failures = []string{message}
		}
		if err := SaveJournal(jDir, journal); err != nil {
			return written, err
		}
	}
	return written, nil
}

func finalizeSafeCloseTransitionFailure(opts CloseBundleOptions, record map[string]any, evPath string, journal *CloseJournal, jDir string, cause error) CascadeCloseOutcome {
	message := shapeCloseBundleOutput(Redact(cause.Error()), opts.Workspace)
	written, err := persistPendingSafeCloseTransition(opts, record, journal, jDir, cause)
	if err != nil {
		message += "; cannot preserve pending transition: " + err.Error()
	} else {
		evPath = written
	}
	return CascadeCloseOutcome{
		ExitCode:             ExitPostconditionFailed,
		Message:              "SAFE_CLOSE session transition pending: " + message,
		EvidencePath:         strPtr(evPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		SelectedClosePath:    strPtr(gates.ClosePathSafeClose),
		PostconditionVerdict: strPtr("pass"),
		RecoveryAvailable:    boolPtr(true),
		Failures:             []string{message},
	}
}

func applySafeCloseIdentity(record map[string]any, opts CloseBundleOptions, storageRoot string) {
	if opts.ClosureMode == "in_branch" {
		anchor := safeCloseCommandSHA(opts)
		record["closure_mode"] = "in_branch"
		record["last_code_affecting_head"] = anchor
		record["merge_commit_sha"] = nil
	}
	_ = storageRoot
	existing, _, exists, err := ReadAndVerifyPairEvidenceRecord(recordEvidencePath(opts), opts.ShipmentID, opts.FeatureID)
	if err == nil && exists {
		if prior, priorErr := extractValidSupersedesRunID(existing); priorErr == nil && prior != "" {
			record["supersedes_run_id"] = prior
		} else if old, ok := existing["run_id"].(string); ok && runIDRe.MatchString(old) {
			record["supersedes_run_id"] = old
		}
	}
}

func recordEvidencePath(opts CloseBundleOptions) string {
	path, _ := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	return path
}

func safeCloseTimeout(timeout int) int {
	if timeout <= 0 {
		return DefaultTimeoutSeconds
	}
	return timeout
}

func safeCloseCommandSHA(opts CloseBundleOptions) string {
	if opts.ClosureMode == "in_branch" && opts.LastCodeAffectingHead != "" {
		return opts.LastCodeAffectingHead
	}
	return opts.MergeSHA
}

func runCloseBundleExec(ctx context.Context, execFn func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error), workspace, resolvedPath string, argv []string) (procexec.ExecResult, error) {
	return execFn(ctx, procexec.ExecSpec{
		Allowlist:      []string{resolvedPath},
		Argv:           argv,
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: procexec.DefaultMaxExecOutputBytes,
		WorkspaceRoot:  workspace,
	})
}

func formatExecFailure(operation string, argv []string, result procexec.ExecResult, err error) error {
	diag := ""
	if len(result.Stderr) > 0 {
		diag = string(result.Stderr)
	}
	if diag == "" && len(result.Stdout) > 0 {
		diag = string(result.Stdout)
	}
	diag = shapeCloseBundleOutput(diag, "")
	if err != nil {
		return fmt.Errorf("%s (%s): %w%s", operation, strings.Join(RedactArgv(argv), " "), err, suffixDiagnostic(diag))
	}
	return fmt.Errorf("%s (%s) exited %d%s", operation, strings.Join(RedactArgv(argv), " "), result.ExitCode, suffixDiagnostic(diag))
}

func suffixDiagnostic(diag string) string {
	if diag == "" {
		return ""
	}
	return ": " + diag
}

func resolveCloseBundleBinary(workspace string, resolved ResolvedBinary, requireWorkspace bool) (ResolvedBinary, error) {
	if resolved.Path == "" {
		if requireWorkspace {
			return ResolveConfiguredWorkspaceBacklogit(workspace)
		}
		return ResolveBacklogitBinaryFunc(workspace)
	}
	abs, err := filepath.Abs(resolved.Path)
	if err == nil {
		resolved.Path = abs
	}
	if resolved.SHA256 == "" {
		return ResolvedBinary{}, errors.New("resolved backlogit binary_sha256 is required")
	}
	return resolved, nil
}

func reanchorCloseBundle(ctx context.Context, opts CloseBundleOptions) CascadeCloseOutcome {
	if !opts.DeltaProofPassed || !opts.ReviewProofPassed {
		return closeBundleFailureAt(ExitInput, "reanchor requires passing delta test and review proof", "pre_close")
	}
	anchorOnly := opts
	anchorOnly.OldAnchorSHA = opts.OldAnchorSHA
	if opts.OldAnchorSHA == "" {
		evPath, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
		if err != nil {
			return closeBundleFailureAt(ExitInput, err.Error(), "pre_close")
		}
		existing, _, exists, err := ReadAndVerifyPairEvidenceRecord(evPath, opts.ShipmentID, opts.FeatureID)
		if err != nil || !exists {
			return closeBundleFailureAt(ExitInput, "reanchor cannot resolve predecessor anchor from close evidence", "pre_close")
		}
		anchorOnly.OldAnchorSHA, _ = existing["last_code_affecting_head"].(string)
		opts.OldAnchorSHA = anchorOnly.OldAnchorSHA
	}
	if err := validateReanchorSHAs(anchorOnly); err != nil {
		return closeBundleFailureAt(ExitInput, err.Error(), "pre_close")
	}
	if err := verifyCloseBundleAdmissionForReanchor(opts); err != nil {
		return closeBundleFailureAt(ExitInput, err.Error(), "pre_close")
	}
	execFn := opts.Exec
	if execFn == nil {
		execFn = procexec.ExecFixedArgv
	}
	lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, opts.RunID, "reanchor_in_branch")
	if err != nil {
		code, message := pairLockFailure(err)
		return closeBundleFailure(code, errors.New(message))
	}
	defer lock.Release()
	if out := reanchorGitChecks(ctx, execFn, opts); out.ExitCode != ExitOK {
		return out
	}

	evPath, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	existing, raw, exists, err := ReadAndVerifyPairEvidenceRecord(evPath, opts.ShipmentID, opts.FeatureID)
	if err != nil || !exists {
		if err == nil {
			err = errors.New("close evidence record is missing")
		}
		return closeBundleFailure(ExitInput, err)
	}
	oldRunID, err := reanchorPredecessorRunID(existing, opts.OldAnchorSHA, opts.AnchorSHA)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	backupPath := strings.TrimSuffix(evPath, ".json") + ".superseded-" + oldRunID + ".json"
	predecessor, predecessorRaw, err := createOrVerifyExclusiveBackup(existing, evPath, backupPath, raw)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	if priorAnchor, ok := predecessor["last_code_affecting_head"].(string); !ok || priorAnchor != opts.OldAnchorSHA {
		return closeBundleFailure(ExitInput, errors.New("old_anchor_sha does not match predecessor close evidence"))
	}

	refreshed, closureRaw, closurePath, archiveRaw, err := buildReanchoredBundle(opts, predecessor, predecessorRaw)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	evidenceRaw, err := marshalCloseRecord(evPath, refreshed)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	validation := gates.ValidateClosureBundleBytes(filepath.Base(closurePath), closureRaw, evidenceRaw, archiveRaw, opts.ShipmentID)
	if !validation.Passed {
		return closeBundleFailure(ExitInput, fmt.Errorf("reanchor closure bundle invalid: %s", strings.Join(validation.Violations, "; ")))
	}
	if opts.SessionTransitionFunc != nil {
		if err := opts.SessionTransitionFunc(ctx); err != nil {
			return closeBundleFailure(ExitPostconditionFailed, fmt.Errorf("session transition: %w", err))
		}
	}
	if err := AtomicWriteBytes(evPath, evidenceRaw); err != nil {
		return closeBundleFailure(ExitPostWriteFailed, err)
	}
	if err := AtomicWriteBytes(closurePath, closureRaw); err != nil {
		return closeBundleFailure(ExitPostWriteFailed, err)
	}
	return CascadeCloseOutcome{
		ExitCode:             ExitOK,
		Message:              "reanchor-in-branch refreshed close evidence and closure record",
		EvidencePath:         strPtr(evPath),
		PhaseWritten:         strPtr("post_close"),
		SelectedClosePath:    strPtr(gates.ClosePathSafeClose),
		PostconditionVerdict: strPtr("pass"),
	}
}

func reanchorPredecessorRunID(existing map[string]any, oldAnchor, newAnchor string) (string, error) {
	existingAnchor, _ := existing["last_code_affecting_head"].(string)
	switch existingAnchor {
	case newAnchor:
		immutablePrior, _ := existing["supersedes_run_id"].(string)
		if !runIDRe.MatchString(immutablePrior) {
			return "", errors.New("existing reanchor evidence has invalid immutable predecessor")
		}
		return immutablePrior, nil
	case oldAnchor:
		runID, _ := existing["run_id"].(string)
		if !runIDRe.MatchString(runID) {
			return "", errors.New("existing close evidence has invalid run_id")
		}
		return runID, nil
	default:
		return "", errors.New("old_anchor_sha does not match predecessor close evidence")
	}
}

func verifyCloseBundleAdmissionForReanchor(opts CloseBundleOptions) error {
	staging := gates.EvaluatePRModeStagingAdmission(opts.Workspace, opts.ShipmentID, "lifecycle", opts.PRModeOverride)
	if staging.Status != "pass" {
		return fmt.Errorf("reanchor blocked by %s: %s", staging.Token, staging.Message)
	}
	active := gates.EvaluateActiveShipmentInvariantWithPRMode(opts.Workspace, opts.ShipmentID, "lifecycle", opts.PRModeOverride)
	if active.Status != "pass" {
		return fmt.Errorf("reanchor blocked by %s: %s", active.Token, active.Message)
	}
	return nil
}

func reanchorGitChecks(ctx context.Context, execFn func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error), opts CloseBundleOptions) CascadeCloseOutcome {
	spec := func(argv ...string) procexec.ExecSpec {
		return procexec.ExecSpec{
			Allowlist:      []string{"git"},
			Argv:           argv,
			Dir:            opts.Workspace,
			Env:            gates.SanitizedGitEnv(),
			MaxOutputBytes: procexec.DefaultMaxExecOutputBytes,
			WorkspaceRoot:  opts.Workspace,
		}
	}
	head, err := execFn(ctx, spec("git", "rev-parse", "--verify", "HEAD^{commit}"))
	if err != nil || head.ExitCode != 0 {
		return closeBundleFailure(ExitInput, formatExecFailure("verify current HEAD", []string{"git", "rev-parse"}, head, err))
	}
	if strings.TrimSpace(string(head.Stdout)) != opts.AnchorSHA {
		return closeBundleFailure(ExitInput, errors.New("reanchor anchor_sha does not equal verified HEAD"))
	}
	ancestorArgv := []string{"git", "merge-base", "--is-ancestor", opts.OldAnchorSHA, opts.AnchorSHA}
	ancestor, err := execFn(ctx, spec(ancestorArgv...))
	if err != nil || ancestor.ExitCode != 0 {
		return closeBundleFailure(ExitInput, formatExecFailure("verify reanchor ancestry", ancestorArgv, ancestor, err))
	}
	targetRef := opts.TargetRef
	if targetRef == "" {
		targetRef = "origin/main"
	}
	storageRoot, err := backlogroot.Resolve(opts.Workspace, nil)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	rel, err := filepath.Rel(opts.Workspace, storageRoot)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return closeBundleFailure(ExitInput, errors.New("backlog root escapes workspace"))
	}
	archiveRefPath := filepath.ToSlash(filepath.Join(rel, "archive", opts.ShipmentID+".md"))
	argv := []string{"git", "cat-file", "-e", targetRef + ":" + archiveRefPath}
	present, execErr := execFn(ctx, spec(argv...))
	if execErr != nil {
		return closeBundleFailure(ExitInput, formatExecFailure("inspect target archive state", argv, present, execErr))
	}
	if present.ExitCode == 0 {
		return closeBundleFailure(ExitInput, fmt.Errorf("reanchor refused: %s already contains archive/%s.md", targetRef, opts.ShipmentID))
	}
	return CascadeCloseOutcome{ExitCode: ExitOK}
}

func validateReanchorSHAs(opts CloseBundleOptions) error {
	if !sha40Re.MatchString(opts.AnchorSHA) {
		return errors.New("anchor_sha must be 40 lowercase hex characters")
	}
	if !sha40Re.MatchString(opts.OldAnchorSHA) {
		return errors.New("old_anchor_sha must be 40 lowercase hex characters")
	}
	return nil
}

func buildReanchoredBundle(opts CloseBundleOptions, predecessor map[string]any, predecessorRaw []byte) (map[string]any, []byte, string, []byte, error) {
	refreshed := cloneRecord(predecessor)
	oldHash := sha256.Sum256(predecessorRaw)
	refreshed["run_id"] = opts.RunID
	if oldRunID, ok := predecessor["run_id"].(string); ok {
		refreshed["supersedes_run_id"] = oldRunID
	}
	refreshed["phase"] = "post_close"
	refreshed["closure_mode"] = "in_branch"
	refreshed["last_code_affecting_head"] = opts.AnchorSHA
	refreshed["merge_commit_sha"] = nil
	refreshed["reanchored_at"] = UTCNow()
	refreshed["superseded_sha256"] = hex.EncodeToString(oldHash[:])
	post, _ := refreshed["post_close"].(map[string]any)
	if post == nil {
		post = map[string]any{}
		refreshed["post_close"] = post
	}
	post["postcondition_verdict"] = "pass"

	closurePath := filepath.Join(opts.Workspace, "docs", "closure", opts.ShipmentID+"-"+opts.FeatureID+"-closure.md")
	closureRaw, _, _, err := readSafeCloseFile(closurePath)
	if err != nil {
		return nil, nil, "", nil, err
	}
	closureRaw = replaceFrontmatterValue(closureRaw, "closure_mode", "in_branch")
	closureRaw = replaceFrontmatterValue(closureRaw, "last_code_affecting_head", opts.AnchorSHA)
	closureRaw = replaceFrontmatterValue(closureRaw, "merge_commit_sha", "null")
	closureRaw = replaceFrontmatterValue(closureRaw, "close_evidence", filepath.ToSlash(mustRel(opts.Workspace, mustEvidencePath(opts))))
	storageRoot := gates.ResolveBacklogStorageRoot(opts.Workspace, nil)
	archivePath := filepath.Join(storageRoot, "archive", opts.ShipmentID+".md")
	archiveRaw, _, _, err := readSafeCloseFile(archivePath)
	return refreshed, closureRaw, closurePath, archiveRaw, err
}

func createOrVerifyExclusiveBackup(current map[string]any, evPath, backupPath string, currentRaw []byte) (map[string]any, []byte, error) {
	parent, leaf := filepath.Dir(backupPath), filepath.Base(backupPath)
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(leaf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, writeErr := file.Write(currentRaw)
		syncErr := file.Sync()
		closeErr := file.Close()
		if writeErr != nil || syncErr != nil || closeErr != nil {
			_ = root.Remove(leaf)
			if writeErr != nil {
				return nil, nil, writeErr
			}
			if syncErr != nil {
				return nil, nil, syncErr
			}
			return nil, nil, closeErr
		}
		return current, currentRaw, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return nil, nil, fmt.Errorf("create immutable predecessor backup: %w", err)
	}
	existing, err := os.ReadFile(backupPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read existing predecessor backup: %w", err)
	}
	actualHash := sha256.Sum256(existing)
	if expected, ok := current["superseded_sha256"].(string); ok && expected != "" {
		if expected != hex.EncodeToString(actualHash[:]) {
			return nil, nil, errors.New("existing predecessor backup hash does not match recorded immutable close evidence")
		}
	} else {
		expectedCurrent := sha256.Sum256(currentRaw)
		if !equalHash(expectedCurrent, actualHash) {
			return nil, nil, errors.New("existing predecessor backup does not match the predecessor close evidence")
		}
	}
	var predecessor map[string]any
	if err := json.Unmarshal(existing, &predecessor); err != nil {
		return nil, nil, fmt.Errorf("existing predecessor backup is malformed: %w", err)
	}
	return predecessor, existing, nil
}

func equalHash(a, b [sha256.Size]byte) bool {
	return a == b
}

func marshalCloseRecord(path string, record map[string]any) ([]byte, error) {
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return nil, err
	}
	raw = []byte(strings.ToValidUTF8(Redact(string(raw)), "\uFFFD"))
	raw = NormalizeCloseJSONBytes(path, append(raw, '\n'))
	if len(raw) > MaxEvidenceJSONBytes {
		return nil, fmt.Errorf("close evidence exceeds %d-byte limit", MaxEvidenceJSONBytes)
	}
	return raw, nil
}

func mustEvidencePath(opts CloseBundleOptions) string {
	path, _ := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	return path
}

func mustRel(root, path string) string {
	rel, _ := filepath.Rel(root, path)
	return rel
}

func cloneRecord(in map[string]any) map[string]any {
	raw, _ := json.Marshal(in)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func replaceFrontmatterValue(markdown []byte, key, value string) []byte {
	text := strings.ReplaceAll(string(markdown), "\r\n", "\n")
	start, end := frontmatterBounds(text)
	if start < 0 {
		return markdown
	}
	block := text[start:end]
	line := key + ": " + value
	lines := strings.Split(block, "\n")
	for i := range lines {
		if strings.HasPrefix(lines[i], key+":") {
			lines[i] = line
			return []byte(text[:start] + strings.Join(lines, "\n") + text[end:])
		}
	}
	lines = append(lines, line)
	return []byte(text[:start] + strings.Join(lines, "\n") + text[end:])
}

func frontmatterBounds(text string) (int, int) {
	if !strings.HasPrefix(text, "---\n") {
		return -1, -1
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return -1, -1
	}
	return 4, end + 4
}

func readSafeCloseFile(path string) ([]byte, fs.FileInfo, fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) || !info.Mode().IsRegular() {
		return nil, nil, nil, fmt.Errorf("%s is not a regular file", path)
	}
	raw, openedInfo, err := safefs.ReadContainedReviewFile(filepath.Dir(path), filepath.Base(path), compactReadLimit)
	return raw, info, openedInfo, err
}

// CheckCompactContextThresholds scans selected documentation roots without mutating them.
func CheckCompactContextThresholds(ctx context.Context, opts CompactContextOptions) (CompactContextResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Workspace == "" {
		opts.Workspace = opts.WorkspaceRoot
	}
	workspace, err := validateCloseBundleWorkspace(opts.Workspace)
	if err != nil {
		return CompactContextResult{}, err
	}
	targets, err := compactTargets(opts.Target)
	if err != nil {
		return CompactContextResult{}, err
	}
	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = 40
	}
	maxKiB := opts.MaxSizeKiB
	if maxKiB <= 0 {
		maxKiB = opts.MaxSizeKB
	}
	if maxKiB <= 0 {
		maxKiB = 500
	}
	thresholdDays := opts.ThresholdDays
	if thresholdDays <= 0 {
		thresholdDays = 14
	}
	result := CompactContextResult{
		Target:           strings.TrimSpace(strings.ToLower(opts.Target)),
		ThresholdDays:    thresholdDays,
		MaxFiles:         maxFiles,
		MaxSizeKiB:       maxKiB,
		CompactionStatus: "done",
		CandidatePaths:   []string{},
	}
	if result.Target == "" {
		result.Target = "all"
	}
	var candidates []string
	for _, target := range targets {
		root := filepath.Join(workspace, "docs", target)
		walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 || backlogroot.IsSymlinkOrReparsePoint(path) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			raw, readErr := io.ReadAll(io.LimitReader(file, compactReadLimit+1))
			closeErr := file.Close()
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
			if len(raw) > compactReadLimit {
				return fmt.Errorf("%s exceeds %d-byte compact read limit", path, compactReadLimit)
			}
			if !utf8.Valid(raw) {
				return fmt.Errorf("%s is not valid UTF-8", path)
			}
			result.FileCount++
			result.TotalBytes += int64(len(raw))
			rel, relErr := filepath.Rel(workspace, path)
			if relErr != nil {
				return relErr
			}
			if compactCompletedWork(raw, target) {
				candidates = append(candidates, filepath.ToSlash(rel))
			}
			return nil
		})
		if walkErr != nil && !errors.Is(walkErr, os.ErrNotExist) {
			return CompactContextResult{}, walkErr
		}
	}
	sort.Strings(candidates)
	candidates = compactUnique(candidates)
	result.CandidatePaths = candidates
	result.CandidatesFound = len(candidates) > 0
	if !result.CandidatesFound {
		result.ReasonCode = "threshold_noop"
		return result, nil
	}
	result.ReasonCode = "threshold_candidates"
	return result, nil
}

func compactCompletedWork(raw []byte, target string) bool {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	start, end := frontmatterBounds(text)
	if start < 0 {
		return false
	}
	values := map[string]any{}
	if err := yaml.Unmarshal([]byte(text[start:end]), &values); err != nil || values == nil {
		return false
	}
	switch target {
	case "memory":
		phase, _ := values["phase"].(string)
		if !strings.EqualFold(strings.TrimSpace(phase), "in_branch_closed") {
			return false
		}
		statusValue, hasStatus := values["status"]
		if !hasStatus {
			return true
		}
		status, ok := statusValue.(string)
		if !ok {
			return false
		}
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "complete", "completed", "closed", "resolved", "shipped", "done":
			return true
		default:
			return false
		}
	case "closure":
		status, ok := values["closure_status"].(string)
		if !ok {
			return false
		}
		conditions, hasConditions := values["conditions"]
		switch strings.ToUpper(strings.TrimSpace(status)) {
		case "READY":
			if !hasConditions {
				return true
			}
			list, ok := conditions.([]any)
			return ok && len(list) == 0
		case "READY_WITH_CONDITIONS":
			list, ok := conditions.([]any)
			if !ok || len(list) == 0 {
				return false
			}
			for _, item := range list {
				entry, ok := item.(map[string]any)
				if !ok {
					return false
				}
				satisfied, ok := entry["satisfied"].(bool)
				if !ok || !satisfied {
					return false
				}
			}
			return true
		}
	case "plans":
		status, _ := values["status"].(string)
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "complete", "completed", "closed":
			return true
		}
	}
	return false
}

func compactUnique(items []string) []string {
	if len(items) < 2 {
		return items
	}
	out := items[:0]
	for _, item := range items {
		if len(out) == 0 || out[len(out)-1] != item {
			out = append(out, item)
		}
	}
	return out
}

func compactTargets(target string) ([]string, error) {
	normalized := strings.TrimSpace(strings.ToLower(target))
	switch normalized {
	case "", "all":
		return []string{"memory", "plans", "closure"}, nil
	case "memory", "plans", "closure":
		return []string{normalized}, nil
	default:
		return nil, fmt.Errorf("compact target must be memory, plans, closure, or all (got %q)", target)
	}
}

func validateCloseBundleWorkspace(workspace string) (string, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(abs) {
		return "", errors.New("workspace must be a real directory")
	}
	return abs, nil
}

func appendCloseBundleAudit(opts CloseBundleOptions, action string) error {
	reason := strings.TrimSpace(opts.OperatorReason)
	if reason == "" || len(reason) > 4096 {
		return errors.New("operator reason must be 1..4096 characters")
	}
	dir, err := EnsureTrustedDirectory(opts.Workspace, filepath.Join(opts.Workspace, ".gsd", "gates"))
	if err != nil {
		return err
	}
	entry, err := json.Marshal(map[string]any{
		"timestamp":       UTCNow(),
		"run_id":          opts.RunID,
		"action":          action,
		"shipment_id":     opts.ShipmentID,
		"feature_id":      opts.FeatureID,
		"anchor_sha":      safeCloseCommandSHA(opts),
		"operator_reason": Redact(reason),
	})
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "close-bundle-audit.jsonl")
	if backlogroot.IsSymlinkOrReparsePoint(path) {
		return errors.New("close-bundle audit path is a symlink or reparse point")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(entry, '\n'))
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func closeBundleFailure(exit int, err error) CascadeCloseOutcome {
	message := shapeCloseBundleOutput(err.Error(), "")
	return CascadeCloseOutcome{ExitCode: exit, Message: message, Failures: []string{message}}
}

func closeBundleFailureAt(exit int, message, phase string) CascadeCloseOutcome {
	message = shapeCloseBundleOutput(message, "")
	return CascadeCloseOutcome{
		ExitCode:     exit,
		Message:      message,
		PhaseWritten: strPtr(phase),
		Failures:     []string{message},
	}
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// shapeCloseBundleOutput redacts and UTF-8-normalizes before shaping and then enforces the post-shape guard.
func shapeCloseBundleOutput(raw, workspace string) string {
	safe := strings.ToValidUTF8(Redact(raw), "\uFFFD")
	shaped := outputshape.Shape(safe, outputshape.Options{
		Kind:          outputshape.ToolKindUnknown,
		MaxTokens:     outputGuardTokens,
		DisableSpill:  true,
		WorkspaceRoot: workspace,
	})
	out := strings.ToValidUTF8(shaped.Shaped, "\uFFFD")
	if len(out) > outputGuardBytes {
		out = truncateUTF8Runes(out, outputGuardBytes)
	}
	if outputshape.EstimateTokens(out) > outputGuardTokens {
		out = truncateUTF8Runes(out, outputGuardBytes)
	}
	return out
}

func truncateUTF8Runes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}
