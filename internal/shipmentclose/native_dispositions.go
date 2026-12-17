package shipmentclose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

const (
	nativeDispositionKey      = "native_dispositions_pending"
	nativeDispositionFinalKey = "native_dispositions_final"
)

type nativeDispositionProgress struct {
	Backlog     string                         `json:"backlog"`
	StashSHA    string                         `json:"stash_sha256"`
	Next        int                            `json:"next"`
	InFlight    bool                           `json:"in_flight"`
	Plan        gates.DispositionPlanResult    `json:"plan"`
	Snapshots   []gates.NativeDispositionState `json:"snapshots"`
	BaselineSHA string                         `json:"baseline_sha256"`
}

func hasPendingNativeDispositions(record map[string]any) bool {
	post, _ := record["post_close"].(map[string]any)
	return record["phase"] == "post_close" && record["selected_close_path"] == "cascade" &&
		post["postcondition_verdict"] == "fail" && post[nativeDispositionKey] != nil
}

func nativeDispositionCandidate(entry gates.DeliberationDispositionEntry) bool {
	return entry.Action == "transition_and_archive" || entry.Action == "repair_archived_metadata"
}

func initializeNativeDispositionProgress(ctx context.Context, root string, p *nativeDispositionProgress, record map[string]any) error {
	post, _ := record["post_close"].(map[string]any)
	bundle, _ := post["bundle"].(map[string]any)
	raw, err := json.Marshal(bundle["pre_deliberation_snapshots"])
	if err != nil {
		return err
	}
	var original []gates.MemberEvidenceSnapshot
	if err := json.Unmarshal(raw, &original); err != nil {
		return err
	}
	expected := make(map[string]string, len(original))
	for _, snapshot := range original {
		expected[snapshot.ItemID] = snapshot.SHA256
	}
	stash, err := gates.NativeDispositionStashSHA(root)
	if err != nil {
		return err
	}
	baseline, err := captureDispositionBaseline(ctx, root)
	if err != nil {
		return err
	}
	if pre, _ := record["pre_close"].(map[string]any); pre["outside_shipment_sha256"] != nil {
		rawMembers, err := json.Marshal(bundle["pre_member_snapshots"])
		if err != nil {
			return err
		}
		var members []gates.MemberEvidenceSnapshot
		if err := json.Unmarshal(rawMembers, &members); err != nil {
			return err
		}
		ids := make([]string, 0, len(members))
		for _, member := range members {
			ids = append(ids, member.ItemID)
		}
		if dispositionOutsideShipmentSHA(baseline, p.Plan.ShipmentID, ids) != pre["outside_shipment_sha256"] {
			return errors.New("backlog artifacts outside the shipment changed before disposition")
		}
	}
	snapshots := make([]gates.NativeDispositionState, len(p.Plan.Entries))
	for i, entry := range p.Plan.Entries {
		if nativeDispositionCandidate(entry) {
			snapshots[i], err = gates.ObserveNativeDisposition(root, entry.DeliberationID)
			if err != nil {
				return err
			}
			if want := expected[entry.DeliberationID]; want == "" || snapshots[i].RecordSHA256 != want {
				return fmt.Errorf("deliberation %s no longer matches its verified pre-cascade digest", entry.DeliberationID)
			}
			if baseline[snapshots[i].Location+"/"+entry.DeliberationID+".md"] != snapshots[i].RecordSHA256 {
				return fmt.Errorf("deliberation %s changed while initializing the disposition baseline", entry.DeliberationID)
			}
		}
	}
	p.StashSHA, p.Snapshots, p.BaselineSHA = stash, snapshots, dispositionBaselineSHA(baseline)
	return nil
}

// This function never invokes the shipment command. Each write to the evidence
// file advances the cursor only after the Backlogit postcondition was verified.
func finishNativeDispositions(ctx context.Context, opts RunCascadeCloseOptions, root, evPath string, record map[string]any, p *nativeDispositionProgress, run func(context.Context, ops.ExecSpec) (ops.ExecResult, error)) CascadeCloseOutcome {
	jDir := JournalDir(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	failed := func(err error) CascadeCloseOutcome {
		message := shapeCloseBundleOutput("linked dispositions pending: "+Redact(err.Error()), opts.Workspace)
		return CascadeCloseOutcome{
			ExitCode: ExitPostconditionFailed, Message: message, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			PhaseWritten: strPtr("post_close"), SelectedClosePath: recordString(record, "selected_close_path"),
			PostconditionVerdict: strPtr("fail"), RecoveryAvailable: boolPtr(true), Failures: []string{message},
		}
	}
	runID, _ := record["run_id"].(string)
	journal, err := LoadJournal(jDir)
	if err != nil || journal.RunID != runID || journal.State != "spawned" {
		return failed(errors.New("native disposition journal does not match the verified shipment invocation"))
	}
	uninitialized := p.StashSHA == "" && p.BaselineSHA == "" && len(p.Snapshots) == 0 && p.Next == 0 && !p.InFlight
	if p.Plan.ShipmentID != opts.ShipmentID || p.Backlog != filepath.Base(root) ||
		p.Next < 0 || p.Next > len(p.Plan.Entries) ||
		(!uninitialized && (p.StashSHA == "" || p.BaselineSHA == "" || len(p.Plan.Entries) != len(p.Snapshots))) ||
		(p.InFlight && p.Next == len(p.Plan.Entries)) {
		return failed(errors.New("invalid native disposition checkpoint identity or cursor"))
	}
	post, _ := record["post_close"].(map[string]any)
	if err := verifyNativeArchive(root, opts.ShipmentID, record); err != nil {
		return failed(err)
	}
	checkStash := func() error {
		if sum, err := gates.NativeDispositionStashSHA(root); err != nil || sum != p.StashSHA {
			return errors.New("stash no longer matches the pre-disposition snapshot")
		}
		return nil
	}
	persist := func() error {
		post[nativeDispositionKey] = p
		_, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		return err
	}
	if err := persist(); err != nil {
		return failed(err)
	}
	if uninitialized {
		if err := initializeNativeDispositionProgress(ctx, root, p, record); err != nil {
			return failed(fmt.Errorf("initialize linked disposition snapshots: %w", err))
		}
		if err := persist(); err != nil {
			return failed(err)
		}
	}
	var inFlightID string
	var inFlightState gates.NativeDispositionState
	if p.InFlight {
		inFlightID, inFlightState = p.Plan.Entries[p.Next].DeliberationID, p.Snapshots[p.Next]
	}
	if _, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, inFlightID, inFlightState); err != nil {
		return failed(err)
	}
	for i := 0; i < p.Next; i++ {
		if p.Snapshots[i].RecordSHA256 == "" {
			continue
		}
		actual, err := gates.ObserveNativeDisposition(root, p.Plan.Entries[i].DeliberationID)
		if err != nil || actual != p.Snapshots[i] {
			return failed(fmt.Errorf("completed disposition %s changed", p.Plan.Entries[i].DeliberationID))
		}
	}
	for p.Next < len(p.Plan.Entries) {
		i := p.Next
		entry := p.Plan.Entries[i]
		if !nativeDispositionCandidate(entry) {
			p.Next++
			continue
		}
		if err := ctx.Err(); err != nil {
			return failed(err)
		}
		if err := checkStash(); err != nil {
			return failed(err)
		}
		before := p.Snapshots[i]
		actual, err := gates.ObserveNativeDisposition(root, entry.DeliberationID)
		if err != nil {
			return failed(err)
		}
		resumed := p.InFlight && actual != before
		entry, finished, err := gates.ResumeNativeDisposition(root, entry, before, actual, p.InFlight)
		if err != nil {
			return failed(err)
		}
		if !finished {
			p.InFlight = true
			if err := persist(); err != nil {
				return failed(err)
			}
			single := gates.DispositionPlanResult{ShipmentID: opts.ShipmentID, Entries: []gates.DeliberationDispositionEntry{entry}}
			checkedRun := func(ctx context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
				if _, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, entry.DeliberationID, before); err != nil {
					return ops.ExecResult{}, err
				}
				if err := checkStash(); err != nil {
					return ops.ExecResult{}, err
				}
				result, runErr := run(ctx, spec)
				if _, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, entry.DeliberationID, before); err != nil {
					return result, errors.Join(runErr, err)
				}
				if runErr == nil && result.ExitCode == 0 && len(spec.Argv) > 4 && spec.Argv[4] == "move" {
					moved, err := gates.ObserveNativeDisposition(root, entry.DeliberationID)
					if err != nil || moved.ContentSHA256 != before.ContentSHA256 {
						return result, fmt.Errorf("backlogit move changed deliberation body or metadata: %s", entry.DeliberationID)
					}
				}
				return result, errors.Join(runErr, checkStash())
			}
			result, err := gates.ApplyBacklogitDeliberationPlan(ctx, opts.Workspace, root, opts.Resolved.Path, single, checkedRun)
			if err != nil {
				return failed(err)
			}
			entry = result.Entries[0]
			finished = result.AppliedCount == 1
			if resumed && !finished {
				return failed(fmt.Errorf("partially changed deliberation %s no longer meets disposition requirements", entry.DeliberationID))
			}
			actual, err = gates.ObserveNativeDisposition(root, entry.DeliberationID)
			if err != nil {
				return failed(err)
			}
		}
		if err := checkStash(); err != nil {
			return failed(err)
		}
		after, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, entry.DeliberationID, before)
		if err != nil {
			return failed(err)
		}
		verified, err := gates.ObserveNativeDisposition(root, entry.DeliberationID)
		if err != nil || verified != actual {
			return failed(fmt.Errorf("deliberation %s changed after verification", entry.DeliberationID))
		}
		p.BaselineSHA = after
		if finished {
			p.Plan.AppliedCount++
			_, entry.FilePath, _ = gates.LocateItemFile(root, entry.DeliberationID)
		}
		p.Plan.Entries[i], p.Snapshots[i] = entry, actual
		p.Next++
		p.InFlight = false
		if err := persist(); err != nil {
			return failed(err)
		}
	}
	if err := checkStash(); err != nil {
		return failed(err)
	}
	if err := verifyNativeArchive(root, opts.ShipmentID, record); err != nil {
		return failed(err)
	}
	if _, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, "", gates.NativeDispositionState{}); err != nil {
		return failed(err)
	}
	p.Plan.DryRun = false
	delete(post, nativeDispositionKey)
	post[nativeDispositionFinalKey] = p
	post["linked_deliberation_disposition"] = p.Plan.ToMap()
	post["postcondition_verdict"] = "pass"
	record["mutation_state"] = "completed"
	if opts.SessionTransitionFunc == nil {
		post["session_transition"] = "not_applicable"
		delete(post, nativeDispositionFinalKey)
		record["completed_at"] = UTCNow()
		written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		if err != nil {
			return failed(err)
		}
		exit := ExitOK
		journal.State, journal.Outcome, journal.ExitCode = "complete", OutcomeCompleted, &exit
		journal.FinishedAtUTC, journal.PhaseWritten = UTCNow(), "post_close"
		journal.PostconditionVerdict, journal.EvidencePath = "pass", written
		if err := SaveJournal(jDir, journal); err != nil {
			return failed(err)
		}
		return CascadeCloseOutcome{
			ExitCode: ExitOK, Message: "verified close and linked deliberation dispositions",
			EvidencePath: strPtr(written), JournalPath: strPtr(jDir), PhaseWritten: strPtr("post_close"),
			SelectedClosePath: recordString(record, "selected_close_path"), PostconditionVerdict: strPtr("pass"),
		}
	}
	if _, err := persistPendingCascadeTransition(opts, record, journal, jDir, nil); err != nil {
		return failed(err)
	}
	return resumePendingCascadeTransition(opts, evPath, record)
}

func verifyFinalNativeDispositions(ctx context.Context, workspace, shipment string, record map[string]any, raw any) error {
	p, err := decodeNativeDispositionProgress(raw)
	if err != nil {
		return err
	}
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return err
	}
	if p.Backlog != filepath.Base(root) || p.Plan.ShipmentID != shipment || p.StashSHA == "" ||
		p.InFlight || p.Next != len(p.Plan.Entries) || len(p.Snapshots) != p.Next {
		return errors.New("invalid final native disposition checkpoint")
	}
	if err := verifyNativeArchive(root, shipment, record); err != nil {
		return err
	}
	if _, err := verifyDispositionBaseline(ctx, root, p.BaselineSHA, "", gates.NativeDispositionState{}); err != nil {
		return err
	}
	if stash, err := gates.NativeDispositionStashSHA(root); err != nil || stash != p.StashSHA {
		return errors.New("stash changed after linked dispositions")
	}
	for i, entry := range p.Plan.Entries {
		if p.Snapshots[i].RecordSHA256 == "" {
			continue
		}
		actual, err := gates.ObserveNativeDisposition(root, entry.DeliberationID)
		if err != nil || actual != p.Snapshots[i] {
			return fmt.Errorf("completed disposition %s changed before session finalization", entry.DeliberationID)
		}
	}
	return nil
}

func decodeNativeDispositionProgress(value any) (*nativeDispositionProgress, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var p nativeDispositionProgress
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func verifyNativeArchive(root, shipment string, record map[string]any) error {
	post, _ := record["post_close"].(map[string]any)
	bundle, _ := post["bundle"].(map[string]any)
	obs := ObserveShipmentState(root, shipment, nil)
	if bundle["passed"] != true || obs.ShipmentLocation != "archive" || obs.ShipmentSHA256 == "" ||
		bundle["post_shipment_sha256"] != obs.ShipmentSHA256 {
		return errors.New("shipment archive no longer matches verified native closure")
	}
	for _, observed := range []any{record["pre_close"], map[string]any{"observation_set": bundle["post_member_snapshots"]}} {
		if drift := verifyObservationSetInvariance(root, observed); len(drift) != 0 {
			return errors.New(strings.Join(drift, "; "))
		}
	}
	return nil
}

func resumeNativeDispositions(ctx context.Context, opts CloseBundleOptions, evPath string, record map[string]any) CascadeCloseOutcome {
	if !opts.AllowCascade || strings.TrimSpace(opts.OperatorReason) == "" {
		return closeBundleFailure(ExitInput, errors.New("CASCADE_APPROVAL_REQUIRED: resume linked dispositions with --allow-cascade and --operator-reason"))
	}
	if (opts.ClosureMode == "in_branch" && record["last_code_affecting_head"] != opts.LastCodeAffectingHead) ||
		(opts.ClosureMode != "in_branch" && record["merge_commit_sha"] != opts.MergeSHA) {
		return closeBundleFailure(ExitLocked, errors.New("native disposition checkpoint does not match the supplied close commit"))
	}
	tool, _ := record["tool"].(map[string]any)
	if opts.Resolved.Path == "" || opts.Resolved.SHA256 == "" || tool["binary_sha256"] != opts.Resolved.SHA256 {
		return closeBundleFailure(ExitLocked, errors.New("workspace Backlogit binary does not match the native disposition checkpoint"))
	}
	verify := opts.VerifyBinary
	if verify == nil {
		verify = VerifyBinarySHA256Func
	}
	if err := verify(opts.Resolved.Path, opts.Resolved.SHA256); err != nil {
		return closeBundleFailure(ExitLocked, err)
	}
	root, err := backlogroot.Resolve(opts.Workspace, nil)
	if err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	post, _ := record["post_close"].(map[string]any)
	p, err := decodeNativeDispositionProgress(post[nativeDispositionKey])
	if err != nil {
		return closeBundleFailure(ExitLocked, err)
	}
	if err := appendCloseBundleAudit(opts, "resume_native_dispositions"); err != nil {
		return closeBundleFailure(ExitInput, err)
	}
	ctx, cancel := context.WithTimeout(ctx, nativeDispositionBudget(p.Plan))
	defer cancel()
	run := opts.Exec
	if run == nil {
		run = ops.ExecFixedArgv
	}
	return finishNativeDispositions(ctx, RunCascadeCloseOptions{
		Workspace: opts.Workspace, ShipmentID: opts.ShipmentID, FeatureID: opts.FeatureID, MergeSHA: opts.MergeSHA,
		ClosureMode: opts.ClosureMode, LastCodeAffectingHead: opts.LastCodeAffectingHead, Resolved: opts.Resolved,
		SessionTransitionFunc: opts.SessionTransitionFunc, ApplyLinkedDispositions: true,
	}, root, evPath, record, p, run)
}

func recoverNativeDispositionLock(workspace, shipment, feature, evPath string, record map[string]any, opts RecoverOptions) CascadeCloseOutcome {
	out := CascadeCloseOutcome{
		ExitCode: ExitRecoveryRefused, EvidencePath: strPtr(evPath), JournalPath: strPtr(JournalDir(workspace, shipment, feature)),
		DryRun: opts.DryRun, RecoveryAvailable: boolPtr(true), Action: strPtr("resume_native_dispositions"),
	}
	refuse := func(message string) CascadeCloseOutcome {
		out.Message, out.Failures = message, []string{message}
		return out
	}
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return refuse(err.Error())
	}
	if err := verifyNativeArchive(root, shipment, record); err != nil {
		return refuse(err.Error())
	}
	lock, locked, err := ObservePairLock(workspace, shipment, feature)
	if err != nil {
		return refuse(fmt.Sprintf("inspect pending native disposition lock: %v", err))
	}
	if locked {
		runID, _ := record["run_id"].(string)
		if lock == nil || runID == "" ||
			!((lock.RunID == runID && lock.Mode == "mutating") || lock.Mode == "cascade_session_recovery:"+runID) ||
			!CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host}).ProvablyDead {
			return refuse("pending native disposition lock does not belong to a provably dead owner of this run")
		}
		if !opts.ConfirmEngineStopped {
			return refuse("confirm the Backlogit child has stopped before releasing the pending disposition lock")
		}
		if !opts.DryRun {
			lock.Release()
			if _, locked, err := ObservePairLock(workspace, shipment, feature); err != nil || locked {
				return refuse("pending native disposition lock could not be safely released")
			}
		}
	}
	out.ExitCode = ExitOK
	out.Message = "shipment archival is verified; rerun gsd ship close with --allow-cascade and --operator-reason to resume linked dispositions"
	if opts.DryRun && locked {
		out.Notes = []string{"dry-run: a live recovery would release the dead owner's pair lock before retry"}
	}
	return out
}
