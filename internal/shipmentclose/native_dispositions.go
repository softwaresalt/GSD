package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
)

const (
	nativeDispositionKey      = "native_dispositions_pending"
	nativeDispositionFinalKey = "native_dispositions_final"
	nativeDispositionAuditKey = "linked_deliberation_audit"

	// nativeStateArchivalVerified marks the durable checkpoint written once the shipment archival is verified,
	// before any later read or recheck can fail.
	nativeStateArchivalVerified = "archival_verified_dispositions_pending"
)

// newReferrerIndex builds the one live-referrer index of a close audit; tests count its use.
var newReferrerIndex = gates.NewDeliberationReferrerIndex

type nativeDispositionProgress struct {
	State       string                         `json:"state,omitempty"`
	Backlog     string                         `json:"backlog"`
	StashSHA    string                         `json:"stash_sha256"`
	Next        int                            `json:"next"`
	InFlight    bool                           `json:"in_flight"`
	Plan        gates.DispositionPlanResult    `json:"plan"`
	Snapshots   []gates.NativeDispositionState `json:"snapshots"`
	BaselineSHA string                         `json:"baseline_sha256"`
	Effects     []string                       `json:"effects,omitempty"`
	PreDigests  map[string]string              `json:"pre_digests,omitempty"`
}

func hasPendingNativeDispositions(record map[string]any) bool {
	post, _ := record["post_close"].(map[string]any)
	return record["phase"] == "post_close" && record["selected_close_path"] == "cascade" &&
		post["postcondition_verdict"] == "fail" && post[nativeDispositionKey] != nil
}

func nativeDispositionCandidate(entry gates.DeliberationDispositionEntry) bool {
	return entry.Action == "transition_and_archive" || entry.Action == "repair_archived_metadata"
}

func initializeNativeDispositionProgress(ctx context.Context, root string, p *nativeDispositionProgress, record map[string]any, cache *baselineCache) error {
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
	rawMembers, err := json.Marshal(bundle["pre_member_snapshots"])
	if err != nil {
		return err
	}
	var members []gates.MemberEvidenceSnapshot
	if err := json.Unmarshal(rawMembers, &members); err != nil {
		return err
	}
	memberIDs := make([]string, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ItemID)
	}
	effects := nativeEffectIDs(p.Plan, memberIDs)
	pre, _ := record["pre_close"].(map[string]any)
	// The cascade is expected to leave the stash untouched, so the post-cascade stash is verified against the
	// observation recorded before the irreversible call rather than adopted as a new baseline.
	want, _ := pre["stash_observation"].(map[string]any)
	wantSHA, _ := want["sha256"].(string)
	if wantSHA == "" {
		return errors.New("the pre-cascade stash observation is missing from the close evidence")
	}
	stash, err := gates.ObserveNativeStash(root, effects)
	if err != nil {
		return err
	}
	if stash.SHA256 != wantSHA {
		return fmt.Errorf("stash changed during the cascade (%s)", gates.StashLinkChange(anyStrings(want["links"]), stash.Links))
	}
	wantOutside, _ := pre["outside_shipment_sha256"].(string)
	if wantOutside == "" {
		return errors.New("the pre-cascade outside-shipment digest is missing from the close evidence")
	}
	baseline, err := cache.capture(ctx, root, effects)
	if err != nil {
		return err
	}
	if dispositionOutsideShipmentSHA(baseline, p.Plan.ShipmentID, memberIDs) != wantOutside {
		return errors.New("backlog artifacts outside the shipment changed before disposition")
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
	p.StashSHA, p.Snapshots, p.BaselineSHA = stash.SHA256, snapshots, dispositionBaselineSHA(baseline)
	cache.store(baseline)
	p.Effects, p.PreDigests = effects, expected
	return nil
}

func anyStrings(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// This function never invokes the shipment command. Each write to the evidence
// file advances the cursor only after the Backlogit postcondition was verified.
func finishNativeDispositions(ctx context.Context, opts RunCascadeCloseOptions, root, evPath string, record map[string]any, p *nativeDispositionProgress, run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error)) CascadeCloseOutcome {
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
	uninitialized := p.StashSHA == "" && p.BaselineSHA == "" && len(p.Snapshots) == 0 && p.Next == 0 && !p.InFlight
	if p.Plan.ShipmentID != opts.ShipmentID || p.Backlog != filepath.Base(root) ||
		p.Next < 0 || p.Next > len(p.Plan.Entries) ||
		(!uninitialized && (p.StashSHA == "" || p.BaselineSHA == "" || len(p.Plan.Entries) != len(p.Snapshots))) ||
		(p.InFlight && p.Next == len(p.Plan.Entries)) {
		return failed(errors.New("invalid native disposition checkpoint identity or cursor"))
	}
	post, _ := record["post_close"].(map[string]any)
	cache := &baselineCache{pinnedSHA: opts.Resolved.SHA256}
	if bundle, _ := post["bundle"].(map[string]any); bundle["passed"] != true {
		return failed(errors.New("shipment archival is not verified; linked dispositions cannot start"))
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
	// Archival is verified, so make that fact durable with the dispositions pending before any later read or
	// recheck can fail; a retry then resumes the dispositions and never replays the archival.
	if p.State == "" {
		p.State = nativeStateArchivalVerified
	}
	if err := persist(); err != nil {
		return failed(err)
	}
	journal, err := LoadJournal(jDir)
	if err != nil || journal.RunID != runID || journal.State != "spawned" {
		return failed(errors.New("native disposition journal does not match the verified shipment invocation"))
	}
	if err := verifyNativeArchive(root, opts.ShipmentID, record); err != nil {
		return failed(err)
	}
	if uninitialized {
		if err := initializeNativeDispositionProgress(ctx, root, p, record, cache); err != nil {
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
	if _, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, inFlightID, inFlightState, cache); err != nil {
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
			checkedRun := func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
				if _, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, entry.DeliberationID, before, cache); err != nil {
					return procexec.ExecResult{}, err
				}
				if err := checkStash(); err != nil {
					return procexec.ExecResult{}, err
				}
				cache.invalidate()
				result, runErr := run(ctx, spec)
				if _, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, entry.DeliberationID, before, cache); err != nil {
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
		after, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, entry.DeliberationID, before, cache)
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
	if _, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, "", gates.NativeDispositionState{}, cache); err != nil {
		return failed(err)
	}
	// The audit record is made durable and read back while the checkpoint is still pending, so a failure to
	// retain it leaves the close resumable instead of reporting success or finalizing the session.
	audit, err := buildNativeDispositionAudit(ctx, root, p)
	if err != nil {
		return failed(err)
	}
	post[nativeDispositionAuditKey] = audit
	if err := persist(); err != nil {
		return failed(err)
	}
	if err := verifyDurableNativeAudit(opts.Workspace, opts.ShipmentID, opts.FeatureID, p); err != nil {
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
	tool, _ := record["tool"].(map[string]any)
	pinned, _ := tool["binary_sha256"].(string)
	if _, err := verifyDispositionBaseline(ctx, root, p.Effects, p.BaselineSHA, "", gates.NativeDispositionState{}, &baselineCache{pinnedSHA: pinned}); err != nil {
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
	post, _ := record["post_close"].(map[string]any)
	return checkNativeAudit(post, p)
}

// buildNativeDispositionAudit records, per linked deliberation, the digest before the cascade, the digest now,
// and every live referrer. The record is retained in the GSD evidence file, never in the backlog root. One
// index read serves all entries, retained ones included, and ctx bounds that read.
func buildNativeDispositionAudit(ctx context.Context, root string, p *nativeDispositionProgress) (map[string]any, error) {
	index, err := newReferrerIndex(ctx, root, p.Plan.ShipmentID)
	if err != nil {
		return nil, fmt.Errorf("index live deliberation referrers: %w", err)
	}
	entries := make([]map[string]any, 0, len(p.Plan.Entries))
	for _, entry := range p.Plan.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		postSHA := ""
		if state, err := gates.ObserveNativeDisposition(root, entry.DeliberationID); err == nil {
			postSHA = state.RecordSHA256
		}
		referrers, complete := index.Referrers(entry.DeliberationID)
		entries = append(entries, nativeDispositionAuditEntry(
			entry, p.PreDigests[entry.DeliberationID], postSHA, referrers, complete,
		))
	}
	return nativeDispositionAuditMap(p.Plan.ShipmentID, UTCNow(), entries), nil
}

func nativeDispositionAuditEntry(entry gates.DeliberationDispositionEntry, preSHA, postSHA string, referrers []string, complete bool) map[string]any {
	return map[string]any{
		"deliberation_id": entry.DeliberationID, "action": entry.Action, "outcome": string(entry.Outcome),
		"pre_record_sha256": preSHA, "post_record_sha256": postSHA,
		"live_referrer_ids": referrers, "live_referrer_count": len(referrers), "referrer_scan_complete": complete,
	}
}

func nativeDispositionAuditMap(shipmentID, recordedAt string, entries []map[string]any) map[string]any {
	return map[string]any{
		"schema_version": 1, "shipment_id": shipmentID, "recorded_at": recordedAt, "entries": entries,
	}
}

// projectNativeDispositionAuditSize builds the live-referrer index once and conservatively serializes the
// audit with full-size digests. The envelope matches the audit's nesting in the final evidence record, so the
// result includes the referrer IDs, digests, and per-entry JSON framing and is an upper bound on the audit's
// contribution to post_close.
func projectNativeDispositionAuditSize(ctx context.Context, root string, plan gates.DispositionPlanResult) (int, error) {
	index, err := newReferrerIndex(ctx, root, plan.ShipmentID)
	if err != nil {
		return 0, fmt.Errorf("index live deliberation referrers for evidence projection: %w", err)
	}
	upperDigest := strings.Repeat("0", sha256.Size*2)
	entries := make([]map[string]any, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		referrers, complete := index.Referrers(entry.DeliberationID)
		entries = append(entries, nativeDispositionAuditEntry(entry, upperDigest, upperDigest, referrers, complete))
	}
	audit := nativeDispositionAuditMap(plan.ShipmentID, UTCNow(), entries)
	encoded, err := json.MarshalIndent(map[string]any{
		"post_close": map[string]any{nativeDispositionAuditKey: audit},
	}, "", "  ")
	if err != nil {
		return 0, err
	}
	return len(encoded) + 1, nil
}

// checkNativeAudit requires one audit entry per planned deliberation whose digests match the verified progress.
func checkNativeAudit(post map[string]any, p *nativeDispositionProgress) error {
	raw, err := json.Marshal(post[nativeDispositionAuditKey])
	if err != nil {
		return err
	}
	var audit struct {
		Entries []struct {
			ID       string   `json:"deliberation_id"`
			Pre      string   `json:"pre_record_sha256"`
			Post     string   `json:"post_record_sha256"`
			Related  []string `json:"live_referrer_ids"`
			Complete bool     `json:"referrer_scan_complete"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &audit); err != nil || len(audit.Entries) != len(p.Plan.Entries) {
		return errors.New("linked deliberation audit evidence is missing or incomplete")
	}
	for i, entry := range p.Plan.Entries {
		got := audit.Entries[i]
		if !got.Complete {
			return fmt.Errorf("linked deliberation audit referrer scan for %s is incomplete", entry.DeliberationID)
		}
		if got.ID != entry.DeliberationID || got.Related == nil || got.Pre != p.PreDigests[entry.DeliberationID] ||
			(p.Snapshots[i].RecordSHA256 != "" && got.Post != p.Snapshots[i].RecordSHA256) {
			return fmt.Errorf("linked deliberation audit evidence for %s does not match the verified disposition", entry.DeliberationID)
		}
	}
	return nil
}

// verifyDurableNativeAudit reads the evidence record back from disk before the close may be finalized.
func verifyDurableNativeAudit(workspace, shipment, feature string, p *nativeDispositionProgress) error {
	path, err := BuildEvidencePath(workspace, shipment, feature)
	if err != nil {
		return err
	}
	record, _, exists, err := ReadAndVerifyPairEvidenceRecord(path, shipment, feature)
	if err != nil || !exists {
		return fmt.Errorf("read back linked deliberation audit evidence: %v", err)
	}
	post, _ := record["post_close"].(map[string]any)
	return checkNativeAudit(post, p)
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
		run = procexec.ExecFixedArgv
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
