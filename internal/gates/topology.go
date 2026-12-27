package gates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"gopkg.in/yaml.v3"
)

const (
	TokenPreclaimActiveShipmentPresent   = "PRECLAIM_ACTIVE_SHIPMENT_PRESENT"
	TokenActiveShipmentInvariantViolated = "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"
	TokenMultipleActiveShipments         = "MULTIPLE_ACTIVE_SHIPMENTS"
	TokenClaimNotObserved                = "CLAIM_NOT_OBSERVED"
	TokenShipmentStateInconsistent       = "SHIPMENT_STATE_INCONSISTENT"
	TokenShipmentNotClaimable            = "SHIPMENT_NOT_CLAIMABLE"
	TokenShipmentReadinessUnavailable    = "SHIPMENT_READINESS_UNAVAILABLE"
	TokenPredecessorNotShipped           = "PREDECESSOR_NOT_SHIPPED"
	TokenUnsequencedShipment             = "UNSEQUENCED_SHIPMENT"
	TokenWorktreeTopologyBlocked         = "WORKTREE_TOPOLOGY_BLOCKED"
	TokenWorktreeTopologyUnavailable     = "WORKTREE_TOPOLOGY_UNAVAILABLE"
	TokenStagingManifestNotOnMain        = "STAGING_MANIFEST_NOT_ON_MAIN"
	TokenWorkflowPRModeInvalid           = "WORKFLOW_PR_MODE_INVALID"
	TokenCombinedInBranchClosurePending  = "COMBINED_IN_BRANCH_CLOSURE_PENDING_PHASE_2"
	TokenCombinedInBranchClosureInvalid  = "COMBINED_IN_BRANCH_CLOSURE_INVALID"
)

// HasConfiguredWorkflowPRMode reports whether <workspace>/.gsd/config.yaml declares
// schema_version >= 1.5.0 or explicitly declares workflow.pr_mode (including an invalid
// value so callers still fail closed on bad config).
func HasConfiguredWorkflowPRMode(workspace string) bool {
	cfgCand := filepath.Join(workspace, ".gsd", "config.yaml")
	if _, err := os.Lstat(cfgCand); err != nil {
		return false
	}
	raw, rErr := containedRegularFile(workspace, cfgCand)
	if rErr != nil {
		return true
	}
	var root map[string]any
	if uErr := yaml.Unmarshal(raw, &root); uErr != nil {
		return true
	}
	if sv, _ := root["schema_version"].(string); schemacontracts.SupportsWorkflowRefactorSchemaVersion(strings.TrimSpace(sv)) {
		return true
	}
	if wfRaw, exists := root["workflow"]; exists {
		if wfMap, ok := wfRaw.(map[string]any); ok {
			_, hasPRMode := wfMap["pr_mode"]
			if legacySessionOnlyWorkflow(wfMap) {
				return false
			}
			return hasPRMode || !schemacontracts.SupportsWorkflowRefactorSchemaVersion(strings.TrimSpace(fmt.Sprint(root["schema_version"])))
		}
		return true
	}
	return false
}

func legacySessionOnlyWorkflow(workflow map[string]any) bool {
	_, valid := workflow["enforce_session_per_shipment"].(bool)
	return len(workflow) == 1 && valid
}

// ResolveWorkflowPRMode resolves workflow.pr_mode ("combined" | "split"), preferring an explicit
// CLI override over .gsd/config.yaml and defaulting to "combined" when unset.
func ResolveWorkflowPRMode(workspace, override string) (string, error) {
	if override != "" {
		if override != "combined" && override != "split" {
			return "", fmt.Errorf("%s: invalid pr_mode %q (expected exact lowercase combined or split)", TokenWorkflowPRModeInvalid, override)
		}
		return override, nil
	}
	cfgCand := filepath.Join(workspace, ".gsd", "config.yaml")
	if _, err := os.Lstat(cfgCand); err == nil {
		raw, rErr := containedRegularFile(workspace, cfgCand)
		if rErr != nil {
			return "", fmt.Errorf("%s: unreadable .gsd/config.yaml: %w", TokenWorkflowPRModeInvalid, rErr)
		}
		var root map[string]any
		if uErr := yaml.Unmarshal(raw, &root); uErr != nil {
			return "", fmt.Errorf("%s: invalid YAML in .gsd/config.yaml: %w", TokenWorkflowPRModeInvalid, uErr)
		}
		sv, _ := root["schema_version"].(string)
		sv = strings.TrimSpace(sv)
		if wfRaw, exists := root["workflow"]; exists {
			if wfMap, ok := wfRaw.(map[string]any); ok && legacySessionOnlyWorkflow(wfMap) && !schemacontracts.SupportsWorkflowRefactorSchemaVersion(sv) {
				return "combined", nil
			}
			if !schemacontracts.SupportsWorkflowRefactorSchemaVersion(sv) {
				return "", fmt.Errorf("%s: top-level workflow block requires schema_version supporting workflow refactor (got %q)", TokenWorkflowPRModeInvalid, sv)
			}
			wfMap, ok := wfRaw.(map[string]any)
			if !ok {
				return "", fmt.Errorf("%s: workflow block in .gsd/config.yaml must be a mapping", TokenWorkflowPRModeInvalid)
			}
			if prModeRaw, hasKey := wfMap["pr_mode"]; hasKey {
				modeStr, isStr := prModeRaw.(string)
				if !isStr || (modeStr != "combined" && modeStr != "split") {
					return "", fmt.Errorf("%s: invalid workflow.pr_mode %v in .gsd/config.yaml (expected exact \"combined\" or \"split\")", TokenWorkflowPRModeInvalid, prModeRaw)
				}
				return modeStr, nil
			}
		}
	}
	return "combined", nil
}

// EvaluatePRModeStagingAdmission enforces workflow.pr_mode ("combined" vs "split") staging manifest
// admission at pre_claim: "split" requires the shipment manifest to be merged onto main (origin/<default>
// when present, else <default>), whereas "combined" admits a shipment manifest cleanly committed on
// the active branch HEAD for single-PR Stage+Ship execution.
func EvaluatePRModeStagingAdmission(workspace, shipmentID, phase, prModeOverride string) TopologyCheck {
	return evaluatePRModeStagingAdmission(workspace, shipmentID, phase, prModeOverride, false)
}

// EvaluatePRModeStagingAdmissionForDispatch also admits a verified creation source when a queued
// combined shipment's selected branch does not exist. Ship's full pre-claim check stays strict.
func EvaluatePRModeStagingAdmissionForDispatch(workspace, shipmentID, phase, prModeOverride string) TopologyCheck {
	return evaluatePRModeStagingAdmission(workspace, shipmentID, phase, prModeOverride, true)
}

func evaluatePRModeStagingAdmission(workspace, shipmentID, phase, prModeOverride string, dispatch bool) TopologyCheck {
	mode, err := ResolveWorkflowPRMode(workspace, prModeOverride)
	check := TopologyCheck{
		Name:    "pr_mode_staging_admission",
		Status:  "pass",
		Details: map[string]any{"pr_mode": mode},
	}
	if err != nil {
		check.Status, check.Token, check.Message = "blocked", TokenWorkflowPRModeInvalid, err.Error()
		return check
	}
	check.Message = fmt.Sprintf("pr_mode=%s staging admission not applicable in phase %s", mode, phase)
	if shipmentID == "" || !safeBacklogID(shipmentID) || (phase != "pre_claim" && phase != "lifecycle") {
		return check
	}
	wsAbs, absErr := filepath.Abs(workspace)
	if absErr != nil {
		check.Status, check.Token, check.Message = "blocked", TokenStagingManifestNotOnMain, absErr.Error()
		return check
	}
	backlogDir, bErr := backlogroot.Resolve(wsAbs, nil)
	if bErr != nil {
		check.Status, check.Token, check.Message = "blocked", TokenStagingManifestNotOnMain, bErr.Error()
		return check
	}
	backlogAbs, bdAbsErr := filepath.Abs(backlogDir)
	if bdAbsErr == nil {
		backlogDir = backlogAbs
	}
	if realWS, eErr := filepath.EvalSymlinks(wsAbs); eErr == nil {
		wsAbs = realWS
	}
	if realBD, eErr := filepath.EvalSymlinks(backlogDir); eErr == nil {
		backlogDir = realBD
	}
	relBacklog, rErr := filepath.Rel(wsAbs, backlogDir)
	if rErr != nil || strings.HasPrefix(relBacklog, "..") {
		check.Status, check.Token, check.Message = "blocked", TokenStagingManifestNotOnMain, "backlog root escapes workspace"
		return check
	}
	manifestRel := filepath.ToSlash(filepath.Join(relBacklog, "queue", shipmentID+".md"))
	runGit := func(args ...string) (string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, execErr := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: append([]string{"git"}, args...), Dir: wsAbs, Env: SanitizedGitEnv(),
		})
		if execErr != nil {
			return "", 1
		}
		return strings.TrimSpace(string(res.Stdout)), res.ExitCode
	}

	defs := workspaceDefaultBranches(wsAbs)
	defBranch := "main"
	if len(defs) > 0 && defs[0] != "" {
		defBranch = defs[0]
	}
	combinedPhaseOne := mode == "combined" && phase == "lifecycle" && combinedClosurePhaseOneOnDisk(wsAbs, shipmentID)
	if mode == "combined" && phase == "lifecycle" && !combinedPhaseOne {
		proof := VerifyCombinedInBranchClosureProof(wsAbs, relBacklog, shipmentID, prModeOverride)
		proof.Name = check.Name
		if proof.Status != "pass" {
			return proof
		}
		check.Details["combined_closure_proof"] = proof.Details
		check.Message = "combined PR mode committed in-branch closure proof verified"
		return check
	}

	if mode == "split" {
		targetRef := defBranch
		if _, hasOriginRC := runGit("remote", "get-url", "origin"); hasOriginRC == 0 {
			if _, rc := runGit("rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+defBranch); rc != 0 {
				check.Status = "blocked"
				check.Token = TokenStagingManifestNotOnMain
				check.Message = fmt.Sprintf("split PR mode requires fetched remote-tracking ref origin/%s before %s", defBranch, phase)
				return check
			}
			targetRef = "origin/" + defBranch
		}
		targetBlob, rc := runGit("rev-parse", "--verify", "--quiet", targetRef+":"+manifestRel)
		if rc != 0 || targetBlob == "" {
			check.Status = "blocked"
			check.Token = TokenStagingManifestNotOnMain
			check.Message = fmt.Sprintf("split PR mode requires %s to be merged on %s before Ship %s", manifestRel, targetRef, phase)
			return check
		}
		if phase == "pre_claim" {
			headBlob, hrc := runGit("rev-parse", "--verify", "--quiet", "HEAD:"+manifestRel)
			dirty, drc := runGit("status", "--porcelain", "--", manifestRel)
			if hrc != 0 || headBlob != targetBlob || drc != 0 || dirty != "" {
				check.Status = "blocked"
				check.Token = TokenStagingManifestNotOnMain
				check.Message = fmt.Sprintf("split PR mode requires %s at HEAD (and working tree) to match merged %s before Ship pre_claim", manifestRel, targetRef)
				return check
			}
		}
		check.Message = fmt.Sprintf("split PR mode verified %s on %s", manifestRel, targetRef)
		return check
	}

	// Combined mode: enforce semantic expected branch ownership in pre_claim/lifecycle while admitting
	// Orchestrator default-branch pre_claim probes when the shipment's expected branch already carries
	// the cleanly committed manifest ref.
	var expectedBranches []string
	var selectedBranch string
	if state, found, sErr := LoadShipmentBranchState(wsAbs, shipmentID); sErr == nil && found {
		if r, rErr := ResolveExpectedBranches(state); rErr == nil {
			expectedBranches = r.ExpectedBranches
			selectedBranch = r.SelectedBranch
		} else {
			check.Status = "blocked"
			check.Token = BranchResolutionToken(rErr)
			check.Message = rErr.Error()
			return check
		}
	}

	curBranch, brc := runGit("symbolic-ref", "--short", "-q", "HEAD")
	if phase == "pre_claim" && brc == 0 && slices.Contains(defs, curBranch) {
		branchExists := false
		candidates := expectedBranches
		if dispatch && selectedBranch != "" {
			candidates = []string{selectedBranch}
		}
		for _, cand := range candidates {
			ref := "refs/heads/" + cand
			if _, rc := runGit("rev-parse", "--verify", "--quiet", ref); rc == 0 {
				branchExists = true
				if _, mrc := runGit("cat-file", "-e", ref+":"+manifestRel); mrc == 0 {
					check.Details["probed_branch"] = cand
					check.Message = fmt.Sprintf("combined PR mode verified committed %s on branch %s from default-branch probe", manifestRel, cand)
					return check
				}
			}
		}
		if dispatch && !branchExists && selectedBranch != "" {
			if _, rc := runGit("rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+selectedBranch); rc == 0 {
				check.Status = "blocked"
				check.Token = TokenStagingManifestNotOnMain
				check.Message = fmt.Sprintf("selected branch %q exists on remote origin; check it out locally before dispatch", selectedBranch)
				return check
			}
			source := "refs/heads/" + curBranch
			sha, src := runGit("rev-parse", "--verify", "--quiet", source+"^{commit}")
			if _, rc := runGit("cat-file", "-e", source+":"+manifestRel); src == 0 && sha != "" && rc == 0 {
				check.Details["creation_source"], check.Details["creation_source_sha"] = source, sha
				check.Message = fmt.Sprintf("combined PR mode verified %s at creation source %s for dispatch", manifestRel, source)
				return check
			}
		}
		check.Status = "blocked"
		check.Token = TokenStagingManifestNotOnMain
		check.Message = fmt.Sprintf("combined PR mode requires %s to be committed on semantic branch %q before Ship pre_claim (probed from %s)", manifestRel, selectedBranch, curBranch)
		return check
	}
	if brc != 0 || curBranch == "" || slices.Contains(defs, curBranch) {
		check.Status = "blocked"
		check.Token = TokenStagingManifestNotOnMain
		check.Message = fmt.Sprintf("combined PR mode requires an active non-default implementation branch (got %q) in phase %s", curBranch, phase)
		return check
	}
	if semErr := ValidateSemanticBranchSlug(curBranch); semErr != nil {
		check.Status = "blocked"
		check.Token = TokenBranchContainsBacklogID
		check.Message = semErr.Error()
		return check
	}
	if len(expectedBranches) > 0 && !slices.Contains(expectedBranches, curBranch) && !(phase == "lifecycle" && strings.HasPrefix(curBranch, "post-merge/")) {
		check.Status = "blocked"
		check.Token = TokenBranchMismatch
		check.Message = fmt.Sprintf("combined PR mode requires active branch %q to match shipment expected branches %v", curBranch, expectedBranches)
		return check
	}
	if _, rc := runGit("cat-file", "-e", "HEAD:"+manifestRel); rc != 0 {
		check.Status = "blocked"
		check.Token = TokenStagingManifestNotOnMain
		check.Message = fmt.Sprintf("combined PR mode requires %s to be committed on branch HEAD in phase %s", manifestRel, phase)
		return check
	}
	if phase == "pre_claim" || combinedPhaseOne {
		if dirty, rc := runGit("status", "--porcelain", "--", manifestRel); rc != 0 || dirty != "" {
			check.Status = "blocked"
			check.Token = TokenStagingManifestNotOnMain
			check.Message = fmt.Sprintf("combined PR mode requires clean committed %s before Ship %s", manifestRel, phase)
			return check
		}
	}
	if combinedPhaseOne {
		fetched := verifyCombinedFetchedDefaultBranch(wsAbs, check.Name)
		if fetched.Status != "pass" {
			return fetched
		}
		check.Details["combined_default_branch"] = fetched.Details
	}
	check.Message = fmt.Sprintf("combined PR mode verified committed %s on branch %s", manifestRel, curBranch)
	return check
}

type topologyBacklogRecord struct {
	id, location string
	fm           map[string]any
	err          error
}

func topologyBacklogRecords(workspace string) ([]topologyBacklogRecord, error) {
	dirs := DiscoverBacklogDirs(workspace)
	if len(dirs) == 0 {
		return nil, errors.New("no readable backlog directories")
	}
	var records []topologyBacklogRecord
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("read backlog directory: %w", err)
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".md")
			record := topologyBacklogRecord{id: id, location: filepath.Base(dir)}
			raw, err := containedRegularFile(workspace, filepath.Join(dir, entry.Name()))
			if err == nil {
				m := frontmatterRegex.FindSubmatch(raw)
				if m == nil {
					err = errors.New("missing frontmatter")
				} else {
					err = yaml.Unmarshal(m[1], &record.fm)
				}
			}
			if err == nil {
				fmID, _ := record.fm["id"].(string)
				kind, _ := record.fm["artifact_type"].(string)
				status, _ := record.fm["status"].(string)
				if fmID != id || kind == "" || status == "" {
					err = errors.New("invalid backlog record identity, type or status")
				}
			}
			record.err = err
			records = append(records, record)
		}
	}
	return records, nil
}

func topologyRecordsForID(records []topologyBacklogRecord, id string) []topologyBacklogRecord {
	var matches []topologyBacklogRecord
	for _, record := range records {
		if record.id == id || record.fm["id"] == id {
			matches = append(matches, record)
		}
	}
	return matches
}

func combinedClosurePhaseOneOnDisk(workspace, shipmentID string) bool {
	records, err := topologyBacklogRecords(workspace)
	if err != nil {
		return false
	}
	queueActive := false
	for _, record := range records {
		if record.id != shipmentID {
			continue
		}
		if record.location == "archive" {
			return false
		}
		if record.location != "queue" || record.err != nil {
			continue
		}
		if record.fm["artifact_type"] == "shipment" && record.fm["status"] == "active" {
			queueActive = true
		}
	}
	return queueActive
}

func verifyCombinedFetchedDefaultBranch(wsAbs, checkName string) TopologyCheck {
	check := TopologyCheck{
		Name: checkName, Status: "pass",
		Message: "combined PR mode fetched default branch verified",
		Details: map[string]any{},
	}
	block := func(message string) TopologyCheck {
		check.Status, check.Token, check.Message = "blocked", TokenStagingManifestNotOnMain, message
		return check
	}
	runGit := func(args ...string) (string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result, execErr := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: append([]string{"git"}, args...), Dir: wsAbs, Env: SanitizedGitEnv(),
		})
		if execErr != nil {
			return "", 1
		}
		return strings.TrimSpace(string(result.Stdout)), result.ExitCode
	}
	defs := workspaceDefaultBranches(wsAbs)
	defBranch := "main"
	if len(defs) > 0 && defs[0] != "" {
		defBranch = defs[0]
	}
	targetRef := "refs/remotes/origin/" + defBranch
	if _, rc := runGit("remote", "get-url", "origin"); rc != 0 {
		if !AllowCombinedClosureLocalOnlyProof {
			return block("combined PR mode requires an origin remote and fetched default branch")
		}
		targetRef = "refs/heads/" + defBranch
	}
	targetSHA, rc := runGit("rev-parse", "--verify", "--quiet", targetRef+"^{commit}")
	if rc != 0 && AllowCombinedClosureLocalOnlyProof {
		targetRef = "refs/heads/" + defBranch
		targetSHA, rc = runGit("rev-parse", "--verify", "--quiet", targetRef+"^{commit}")
	}
	if rc != 0 || targetSHA == "" {
		return block(fmt.Sprintf("combined PR mode requires fetched %s", targetRef))
	}
	mergeBase, rc := runGit("merge-base", "HEAD", targetSHA)
	if rc != 0 || mergeBase == "" {
		return block("combined PR mode could not resolve merge-base between HEAD and default branch")
	}
	check.Details["target_ref"] = targetRef
	check.Details["target_commit"] = targetSHA
	check.Details["merge_base"] = mergeBase
	return check
}

func EvaluateShipmentSequencingAndReadiness(workspace, shipmentID, phase string) (string, TopologyCheck) {
	records, scanErr := topologyBacklogRecords(workspace)
	matches := topologyRecordsForID(records, shipmentID)
	var fm map[string]any
	total := 0
	for _, record := range records {
		if shipmentIDSuffixRe.MatchString(record.id) || record.fm["artifact_type"] == "shipment" {
			total++
		}
	}
	if len(matches) == 1 && matches[0].err == nil && matches[0].fm["artifact_type"] == "shipment" {
		fm = matches[0].fm
	}
	provenance := "unsequenced"
	switch {
	case fm != nil && len(shipmentDependencyIDs(fm)) > 0:
		provenance = "explicit"
	case fm != nil && containsString(normalizeStringList(fm["labels"]), "dag-root"):
		provenance = "declared_root"
	case fm != nil && total == 1:
		provenance = "genesis"
	}
	check := TopologyCheck{Name: "shipment_readiness", Status: "pass",
		Message: fmt.Sprintf("shipment %s readiness verified (predecessor_provenance=%s)", shipmentID, provenance),
		Details: map[string]any{"predecessor_provenance": provenance}}
	block := func(token, message string) (string, TopologyCheck) {
		check.Status, check.Token, check.Message = "blocked", token, message
		return provenance, check
	}
	if phase != "pre_claim" {
		return provenance, check
	}
	if scanErr != nil {
		return block(TokenShipmentReadinessUnavailable, scanErr.Error())
	}
	if len(matches) != 1 {
		return block(TokenShipmentNotClaimable, "target shipment has no unique live record")
	}
	target := matches[0]
	if target.err != nil {
		return block(TokenShipmentReadinessUnavailable, "target shipment is unreadable or malformed: "+target.err.Error())
	}
	if !safeBacklogID(shipmentID) || target.location != "queue" || target.id != shipmentID ||
		target.fm["artifact_type"] != "shipment" || target.fm["status"] != "queued" {
		return block(TokenShipmentNotClaimable, "target shipment must be a queued shipment in the live queue")
	}
	for _, dep := range shipmentDependencyIDs(fm) {
		deps := topologyRecordsForID(records, dep)
		check.Details["unshipped_predecessor"] = dep
		if !safeBacklogID(dep) || len(deps) != 1 || deps[0].err != nil {
			return block(TokenPredecessorNotShipped, fmt.Sprintf("shipment %s blocked: predecessor %s has no unambiguous terminal record", shipmentID, dep))
		}
		record := deps[0]
		st, archived := record.fm["status"], record.fm["archived_status"]
		terminal := false
		switch {
		case shipmentIDSuffixRe.MatchString(dep) || record.fm["artifact_type"] == "shipment":
			terminal = record.location == "archive" && (st == "shipped" || (st == "archived" && archived == "shipped"))
		case strings.HasSuffix(strings.ToUpper(dep), "-T") || record.fm["artifact_type"] == "task":
			terminal = st == "done" || (record.location == "archive" && archived == "done")
		}
		if !terminal {
			return block(TokenPredecessorNotShipped, fmt.Sprintf("shipment %s blocked: predecessor %s has not shipped/completed", shipmentID, dep))
		}
	}
	delete(check.Details, "unshipped_predecessor")
	if provenance == "unsequenced" {
		return block(TokenUnsequencedShipment, fmt.Sprintf("shipment %s has no explicit blocks predecessor and no dag-root label in a multi-shipment workspace", shipmentID))
	}
	return provenance, check
}

// ambientBacklogLayoutAbsent reports whether the workspace has a cleanly resolved backlog configuration that
// provides no backlogit queue/ or archive/ directories (for example a backlog-md layout), so the ambient shipment
// invariant has nothing to evaluate. An unresolvable or conflicting backlog root is not "absent" and still fails
// closed in the caller.
func ambientBacklogLayoutAbsent(workspace string) bool {
	if _, err := backlogroot.Resolve(workspace, nil); err != nil {
		var unavailable *backlogroot.UnavailableError
		// Only "no backlog directory exists at all" is absence; an ambiguous, symlinked, or explicitly
		// configured-but-missing root stays a fail-closed error.
		return errors.As(err, &unavailable) && !unavailable.Ambiguous && unavailable.Reason == "backlog directory is unavailable"
	}
	return len(DiscoverBacklogDirs(workspace)) == 0
}

// AllowCombinedClosureLocalOnlyProof is an explicit test seam for hermetic
// repositories that intentionally have no origin remote. Production callers
// must leave it false so unfetched origin refs fail closed.
var AllowCombinedClosureLocalOnlyProof bool

// VerifyCombinedInBranchClosureProof verifies the committed, branch-bound
// Phase-3 closure bundle used by combined PR mode.
func VerifyCombinedInBranchClosureProof(wsAbs, relBacklog, shipmentID, prModeOverride string) TopologyCheck {
	check := TopologyCheck{
		Name: "combined_in_branch_closure_proof", Status: "pass",
		Message: "combined in-branch closure proof verified",
		Details: map[string]any{},
	}
	block := func(token, message string) TopologyCheck {
		check.Status, check.Token, check.Message = "blocked", token, message
		return check
	}
	mode, err := ResolveWorkflowPRMode(wsAbs, prModeOverride)
	if err != nil {
		return block(TokenWorkflowPRModeInvalid, err.Error())
	}
	if mode != "combined" {
		check.Status, check.Message = "pass", "combined in-branch proof not applicable to "+mode+" PR mode"
		return check
	}
	if !safeBacklogID(shipmentID) {
		return block(TokenCombinedInBranchClosureInvalid, "shipment ID is not a safe backlog identifier")
	}
	if relBacklog == "" || filepath.IsAbs(relBacklog) || strings.HasPrefix(relBacklog, "..") {
		return block(TokenCombinedInBranchClosureInvalid, "backlog path is not workspace-relative")
	}
	runGit := func(args ...string) (string, int, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result, execErr := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: append([]string{"git"}, args...), Dir: wsAbs, Env: SanitizedGitEnv(),
		})
		if execErr != nil {
			return "", 1, execErr
		}
		return strings.TrimSpace(string(result.Stdout)), result.ExitCode, nil
	}
	resolveCommit := func(ref string) (string, error) {
		out, rc, runErr := runGit("rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if runErr != nil || rc != 0 || !regexp.MustCompile(`^[0-9a-fA-F]{40,64}$`).MatchString(out) {
			return "", fmt.Errorf("resolve %s: git rev-parse failed", ref)
		}
		return out, nil
	}
	defs := workspaceDefaultBranches(wsAbs)
	defBranch := "main"
	if len(defs) > 0 && defs[0] != "" {
		defBranch = defs[0]
	}
	remoteRef := "refs/remotes/origin/" + defBranch
	targetRef := remoteRef
	if _, rc, _ := runGit("remote", "get-url", "origin"); rc != 0 {
		if !AllowCombinedClosureLocalOnlyProof {
			return block(TokenStagingManifestNotOnMain, "combined PR mode requires an origin remote and fetched default branch")
		}
		targetRef = "refs/heads/" + defBranch
	}
	if AllowCombinedClosureLocalOnlyProof {
		if _, rc, _ := runGit("rev-parse", "--verify", "--quiet", remoteRef+"^{commit}"); rc != 0 {
			targetRef = "refs/heads/" + defBranch
		}
	}
	targetSHA, err := resolveCommit(targetRef)
	if err != nil {
		return block(TokenStagingManifestNotOnMain, fmt.Sprintf("combined PR mode requires fetched %s: %v", targetRef, err))
	}
	mergeBase, rc, runErr := runGit("merge-base", "HEAD", targetSHA)
	if runErr != nil || rc != 0 || mergeBase == "" {
		return block(TokenStagingManifestNotOnMain, "combined PR mode could not resolve merge-base between HEAD and default branch")
	}
	check.Details["target_ref"] = targetRef
	check.Details["target_commit"] = targetSHA
	check.Details["merge_base"] = mergeBase

	archiveRel := filepath.ToSlash(filepath.Join(relBacklog, "archive", shipmentID+".md"))
	queueRel := filepath.ToSlash(filepath.Join(relBacklog, "queue", shipmentID+".md"))
	ensureAbsent := func(commit string) TopologyCheck {
		out, lsRC, lsErr := runGit("ls-tree", "-r", "--name-only", commit, "--", archiveRel)
		if lsErr != nil || lsRC != 0 {
			return block(TokenStagingManifestNotOnMain, fmt.Sprintf("cannot prove %s absent from %s", archiveRel, commit))
		}
		if strings.TrimSpace(out) != "" {
			return block(TokenStagingManifestNotOnMain, fmt.Sprintf("%s already exists in resolved %s tree", archiveRel, commit))
		}
		return TopologyCheck{Status: "pass"}
	}
	for _, commit := range []string{targetSHA, mergeBase} {
		if absent := ensureAbsent(commit); absent.Status != "pass" {
			return absent
		}
	}
	if localDefault, rc, _ := runGit("rev-parse", "--verify", "--quiet", "refs/heads/"+defBranch+"^{commit}"); rc == 0 && localDefault != targetSHA {
		if absent := ensureAbsent(localDefault); absent.Status != "pass" {
			return absent
		}
	}
	history, rc, runErr := runGit("log", "-n", "1", "--format=%H", mergeBase+"..HEAD", "--", queueRel)
	if runErr != nil || rc != 0 || history == "" {
		return block(TokenStagingManifestNotOnMain, fmt.Sprintf("%s is not evidenced in %s..HEAD history", queueRel, mergeBase))
	}

	archiveAtHEAD, rc, runErr := runGit("ls-tree", "-r", "--name-only", "HEAD", "--", archiveRel)
	if runErr != nil || rc != 0 {
		return block(TokenCombinedInBranchClosureInvalid, "cannot inspect committed archive record at HEAD")
	}
	if strings.TrimSpace(archiveAtHEAD) == "" {
		return block(TokenCombinedInBranchClosurePending, "Phase 2 is pending: committed in-branch closure bundle is not yet at HEAD")
	}
	queueAtHEAD, rc, runErr := runGit("ls-tree", "-r", "--name-only", "HEAD", "--", queueRel)
	if runErr != nil || rc != 0 {
		return block(TokenCombinedInBranchClosureInvalid, "cannot inspect committed queue record at HEAD")
	}
	if strings.TrimSpace(queueAtHEAD) != "" {
		return block(TokenCombinedInBranchClosureInvalid, "queue shipment record remains committed at HEAD after in-branch closure")
	}
	closureDir, err := ResolveClosureDir(wsAbs)
	if err != nil {
		return block(TokenCombinedInBranchClosureInvalid, "cannot resolve closure directory: "+err.Error())
	}
	closureRel, err := filepath.Rel(wsAbs, closureDir)
	if err != nil || strings.HasPrefix(closureRel, "..") {
		return block(TokenCombinedInBranchClosureInvalid, "closure directory escapes workspace")
	}
	closureRel = filepath.ToSlash(closureRel)
	closureNames, rc, runErr := runGit("ls-tree", "-r", "--name-only", "HEAD", "--", closureRel)
	if runErr != nil || rc != 0 {
		return block(TokenCombinedInBranchClosureInvalid, "cannot list committed closure artifacts at HEAD")
	}
	var closureMatches []string
	for _, name := range strings.Split(closureNames, "\n") {
		name = strings.TrimSpace(name)
		if name == "" || filepath.ToSlash(filepath.Dir(name)) != closureRel {
			continue
		}
		matchedShipment, _, isInBranch, ok := MatchCanonicalClosureFilename(filepath.Base(name))
		if ok && isInBranch && matchedShipment == shipmentID {
			closureMatches = append(closureMatches, name)
		}
	}
	if len(closureMatches) != 1 {
		return block(TokenCombinedInBranchClosureInvalid, fmt.Sprintf("HEAD requires exactly one committed in-branch closure for %s; found %d", shipmentID, len(closureMatches)))
	}
	readHEAD := func(path string) ([]byte, TopologyCheck) {
		out, rc, runErr := runGit("show", "HEAD:"+path)
		if runErr != nil || rc != 0 {
			return nil, block(TokenCombinedInBranchClosureInvalid, "cannot read committed HEAD:"+path)
		}
		return []byte(out), TopologyCheck{Status: "pass"}
	}
	closureRaw, readCheck := readHEAD(closureMatches[0])
	if readCheck.Status != "pass" {
		return readCheck
	}
	_, featureID, _, _ := MatchCanonicalClosureFilename(filepath.Base(closureMatches[0]))
	evidenceRel := closureRel + "/evidence/" + shipmentID + "-" + featureID + "-close-evidence.json"
	evidenceRaw, readCheck := readHEAD(evidenceRel)
	if readCheck.Status != "pass" {
		return readCheck
	}
	archivedRaw, readCheck := readHEAD(archiveRel)
	if readCheck.Status != "pass" {
		return readCheck
	}
	bundle := ValidateClosureBundleBytes(filepath.Base(closureMatches[0]), closureRaw, evidenceRaw, archivedRaw, shipmentID)
	if !bundle.Passed {
		return block(TokenCombinedInBranchClosureInvalid, "committed closure bundle invalid: "+strings.Join(bundle.Violations, "; "))
	}
	ancestor, rc, runErr := runGit("merge-base", "--is-ancestor", bundle.LastCodeAffectingHead, "HEAD")
	if runErr != nil || rc != 0 || ancestor != "" {
		return block(TokenCombinedInBranchClosureInvalid, "last_code_affecting_head is not an ancestor of committed HEAD")
	}
	return check
}

func EvaluateActiveShipmentInvariant(workspace, shipmentID, phase string) TopologyCheck {
	return EvaluateActiveShipmentInvariantWithPRMode(workspace, shipmentID, phase, "")
}

func evaluateActiveShipmentInvariantLegacy(workspace, shipmentID, phase string) TopologyCheck {
	check := TopologyCheck{Name: "active_shipment_invariant", Status: "pass", Message: "active shipment invariant verified"}
	block := func(token, message string) TopologyCheck {
		check.Status, check.Token, check.Message = "blocked", token, message
		return check
	}
	if phase == "ambient" && ambientBacklogLayoutAbsent(workspace) {
		check.Message = "no backlogit queue/archive layout in this workspace; ambient shipment invariant not applicable"
		check.Details = map[string]any{"active_shipments": []string{}, "target_status": ""}
		return check
	}
	records, err := topologyBacklogRecords(workspace)
	if err != nil {
		return block(TokenActiveShipmentInvariantViolated, err.Error())
	}
	var active []string
	targetStatus := ""
	targetCount := 0
	for _, record := range records {
		if record.location != "queue" {
			continue
		}
		if record.fm["artifact_type"] != "shipment" && !shipmentIDSuffixRe.MatchString(record.id) {
			continue
		}
		if record.err != nil || record.fm["artifact_type"] != "shipment" {
			return block(TokenActiveShipmentInvariantViolated, "shipment state cannot be read unambiguously")
		}
		switch record.fm["status"] {
		case "queued", "active", "shipped", "abandoned":
		default:
			return block(TokenActiveShipmentInvariantViolated, fmt.Sprintf("live shipment %s has an unsupported status; expected queued, active, shipped or abandoned", record.id))
		}
		if record.id == shipmentID {
			targetCount++
			targetStatus, _ = record.fm["status"].(string)
		}
		if record.fm["status"] == "active" {
			active = append(active, record.id)
		}
	}
	check.Details = map[string]any{"active_shipments": active, "target_status": targetStatus}
	if phase == "pre_claim" {
		if len(active) > 0 {
			return block(TokenPreclaimActiveShipmentPresent, "active shipment present before claim")
		}
		return check
	}
	if len(active) > 1 {
		return block(TokenMultipleActiveShipments, "multiple active shipments present in queue")
	}
	if phase == "ambient" && (len(active) == 0 || shipmentID == "" || active[0] == shipmentID) {
		return check
	}
	if len(active) == 1 && active[0] == shipmentID && targetCount == 1 {
		return check
	}
	if phase == "post_claim" && len(active) == 0 && targetCount == 1 && targetStatus == "queued" {
		check.Status, check.Token = "retry_required", TokenClaimNotObserved
		check.Message = fmt.Sprintf("shipment %s is still queued with zero active shipments; claim not yet observed", shipmentID)
		return check
	}
	return block(TokenActiveShipmentInvariantViolated, fmt.Sprintf("target shipment %s is not the sole active shipment", shipmentID))
}

// EvaluateActiveShipmentInvariantWithPRMode applies the active-shipment legacy
// invariant and the committed combined-mode in-branch closure proof at external
// lifecycle and ambient checkpoints.
func EvaluateActiveShipmentInvariantWithPRMode(workspace, shipmentID, phase, prModeOverride string) TopologyCheck {
	mode, err := ResolveWorkflowPRMode(workspace, prModeOverride)
	if err != nil {
		return TopologyCheck{
			Name: "active_shipment_invariant", Status: "blocked",
			Token: TokenWorkflowPRModeInvalid, Message: err.Error(),
		}
	}
	strictCombinedProof := HasConfiguredWorkflowPRMode(workspace) || prModeOverride != ""
	if strictCombinedProof && mode == "combined" && shipmentID != "" && (phase == "lifecycle" || phase == "ambient") {
		legacy := evaluateActiveShipmentInvariantLegacy(workspace, shipmentID, phase)
		if combinedClosurePhaseOneOnDisk(workspace, shipmentID) {
			staging := EvaluatePRModeStagingAdmission(workspace, shipmentID, phase, prModeOverride)
			if staging.Status != "pass" {
				staging.Name = "active_shipment_invariant"
				return staging
			}
			if legacy.Status != "pass" {
				return legacy
			}
			fetched := verifyCombinedFetchedDefaultBranch(workspace, "active_shipment_invariant")
			if fetched.Status != "pass" {
				return fetched
			}
			legacy.Details["combined_default_branch"] = fetched.Details
			return legacy
		}
		wsAbs, absErr := filepath.Abs(workspace)
		if absErr != nil {
			return TopologyCheck{
				Name: "active_shipment_invariant", Status: "blocked",
				Token: TokenCombinedInBranchClosureInvalid, Message: absErr.Error(),
			}
		}
		backlogDir, rootErr := backlogroot.Resolve(wsAbs, nil)
		if rootErr != nil {
			return TopologyCheck{
				Name: "active_shipment_invariant", Status: "blocked",
				Token: TokenCombinedInBranchClosureInvalid, Message: rootErr.Error(),
			}
		}
		relBacklog, relErr := filepath.Rel(wsAbs, backlogDir)
		if relErr != nil || relBacklog == ".." || strings.HasPrefix(relBacklog, ".."+string(filepath.Separator)) {
			return TopologyCheck{
				Name: "active_shipment_invariant", Status: "blocked",
				Token: TokenCombinedInBranchClosureInvalid, Message: "backlog root escapes workspace",
			}
		}
		proof := VerifyCombinedInBranchClosureProof(wsAbs, relBacklog, shipmentID, prModeOverride)
		proof.Name = "active_shipment_invariant"
		if proof.Status != "pass" {
			return proof
		}
		records, scanErr := topologyBacklogRecords(workspace)
		if scanErr != nil {
			proof.Status, proof.Token = "blocked", TokenActiveShipmentInvariantViolated
			proof.Message = scanErr.Error()
			return proof
		}
		for _, record := range records {
			if record.location != "queue" || (record.fm["artifact_type"] != "shipment" && !shipmentIDSuffixRe.MatchString(record.id)) {
				continue
			}
			if record.err != nil || record.fm["status"] == "active" {
				proof.Status, proof.Token = "blocked", TokenActiveShipmentInvariantViolated
				proof.Message = fmt.Sprintf("queue contains an unresolved active or ambiguous shipment %s after combined close", record.id)
				return proof
			}
		}
		return proof
	}
	return evaluateActiveShipmentInvariantLegacy(workspace, shipmentID, phase)
}

func EvaluateDetectBeforeConsistency(workspace, shipmentID, phase string) TopologyCheck {
	check := TopologyCheck{Name: "detect_before_consistency", Status: "pass", Message: "shipment manifest task states consistent with shipment status"}
	if phase != "pre_claim" {
		return check
	}
	records, err := topologyBacklogRecords(workspace)
	block := func(message string) TopologyCheck {
		check.Status, check.Token, check.Message = "blocked", TokenShipmentStateInconsistent, message
		return check
	}
	if err != nil {
		return block(err.Error())
	}
	matches := topologyRecordsForID(records, shipmentID)
	// Target-record validity is owned by shipment_readiness.
	if len(matches) != 1 || matches[0].err != nil || matches[0].fm["status"] != "queued" {
		return check
	}
	for _, id := range extractShipmentManifestIDs(matches[0].fm) {
		if !strings.HasSuffix(strings.ToUpper(id), "-T") {
			continue
		}
		for _, record := range topologyRecordsForID(records, id) {
			if record.err != nil {
				return block(fmt.Sprintf("manifest task %s is unreadable or malformed", id))
			}
			st := record.fm["status"]
			if (record.location == "queue" && (st == "active" || st == "done")) ||
				(record.location == "archive" && (st == "done" || record.fm["archived_status"] == "done")) {
				return block(fmt.Sprintf("shipment %s is queued but manifest task %s is already %v", shipmentID, id, st))
			}
		}
	}
	return check
}

func EvaluateWorktreeTopology(workspace string) TopologyCheck {
	git := func(dir string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: append([]string{"git"}, args...), Dir: dir, Env: SanitizedGitEnv(),
		})
		if err != nil {
			return "", err
		}
		if result.ExitCode != 0 {
			return "", fmt.Errorf("git exited %d", result.ExitCode)
		}
		return string(result.Stdout), nil
	}
	return evaluateWorktreeTopologyWithReaders(workspace,
		func(dir string) (string, error) { return git(dir, "worktree", "list", "--porcelain") },
		func(dir string) (string, error) { return git(dir, "status", "--porcelain", "--untracked-files=all") })
}

func evaluateWorktreeTopologyWithReaders(workspace string, worktrees, status func(string) (string, error)) TopologyCheck {
	check := TopologyCheck{Name: "worktree_topology", Status: "blocked", Token: TokenWorktreeTopologyUnavailable}
	unavailable := func(message string) TopologyCheck {
		check.Message = message
		return check
	}
	raw, err := worktrees(workspace)
	if err != nil {
		return unavailable("git worktree list failed: " + err.Error())
	}
	primary, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return unavailable("workspace path could not be resolved")
	}
	primary, err = filepath.Abs(primary)
	if err != nil {
		return unavailable("workspace path could not be made absolute")
	}
	var paths []string
	for _, block := range strings.Split(strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n")), "\n\n") {
		lines := strings.Split(block, "\n")
		if len(lines) < 2 || !strings.HasPrefix(lines[0], "worktree ") {
			return unavailable("git worktree list returned unparseable output")
		}
		path := strings.TrimPrefix(lines[0], "worktree ")
		head := false
		for _, line := range lines[1:] {
			switch {
			case strings.HasPrefix(line, "HEAD "):
				head = regexp.MustCompile(`^HEAD [0-9a-fA-F]{40,64}$`).MatchString(line)
				if !head {
					return unavailable("git worktree list returned an invalid HEAD")
				}
			case strings.HasPrefix(line, "branch "), line == "detached", line == "bare",
				strings.HasPrefix(line, "locked"), strings.HasPrefix(line, "prunable"):
			default:
				return unavailable("git worktree list returned unparseable output")
			}
		}
		if path == "" || !head {
			return unavailable("git worktree list returned incomplete output")
		}
		paths = append(paths, path)
	}
	found := false
	seen := map[string]bool{}
	for _, path := range paths {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			resolved, err = filepath.Abs(resolved)
		}
		if err != nil || seen[resolved] {
			return unavailable("worktree paths could not be resolved uniquely")
		}
		seen[resolved] = true
		if resolved == primary {
			found = true
			continue
		}
		check.Token = TokenWorktreeTopologyBlocked
		check.Message = "prohibited or ambiguous parallel worktree detected"
		// Read-only Stage worktrees may be inspected, never mutated or admitted by naming alone.
		marker, err := containedRegularFile(resolved, filepath.Join(resolved, ".gsd", "stage-worktree-marker.yaml"))
		if err != nil {
			return check
		}
		var fm map[string]any
		if err := yaml.Unmarshal(marker, &fm); err != nil || fm["owner"] != "stage" ||
			(fm["purpose"] != "spike" && fm["purpose"] != "research") {
			return check
		}
		var expires string
		switch value := fm["expires_at"].(type) {
		case string:
			expires = value
		case time.Time:
			expires = value.Format(time.RFC3339)
		}
		deadline, err := time.Parse(time.RFC3339, expires)
		if err != nil || !strings.HasSuffix(expires, "Z") || !deadline.After(time.Now().UTC()) {
			return check
		}
		dirty, err := status(resolved)
		if err != nil {
			return check
		}
		for _, line := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(dirty, "\r\n", "\n"), "\n"), "\n") {
			if line != "" && line != "?? .gsd/stage-worktree-marker.yaml" {
				return check
			}
		}
		check.Token = TokenWorktreeTopologyUnavailable
	}
	if !found {
		return unavailable("primary workspace worktree is missing from git worktree list")
	}
	check.Status, check.Token, check.Message = "pass", "", "worktree topology verified"
	return check
}

// Pipeline stages and transitions.
var (
	ValidPipelineStages = []string{
		"stage",
		"ship",
		"shipment-reconcile",
		"compact-context",
		"operational-closure",
		"pr-lifecycle",
	}
	validPipelineStageSet = map[string]bool{
		"stage":               true,
		"ship":                true,
		"shipment-reconcile":  true,
		"compact-context":     true,
		"operational-closure": true,
		"pr-lifecycle":        true,
	}
	ShipmentRequiredPredecessorStage = map[string]string{
		"compact-context":     "shipment-reconcile",
		"operational-closure": "compact-context",
		"pr-lifecycle":        "operational-closure",
	}
)

// PipelineTransitionResult is the result of verifying a pipeline stage transition.
type PipelineTransitionResult struct {
	TargetStage         string   `json:"target_stage"`
	CompletedStages     []string `json:"completed_stages"`
	ShipmentMode        bool     `json:"shipment_mode"`
	Passed              bool     `json:"passed"`
	RequiredPredecessor string   `json:"required_predecessor"`
	MissingPredecessors []string `json:"missing_predecessors"`
	Violations          []string `json:"violations"`
}

// VerifyPipelineTransition verifies that transitioning into targetStage respects pipeline topology invariants.
func VerifyPipelineTransition(targetStage string, completedStages []string, shipmentMode bool) (PipelineTransitionResult, error) {
	normTarget := strings.ToLower(strings.TrimSpace(targetStage))
	if !validPipelineStageSet[normTarget] {
		return PipelineTransitionResult{}, fmt.Errorf("invalid target_stage %q; must be one of %v", targetStage, ValidPipelineStages)
	}
	normCompleted := make([]string, len(completedStages))
	completedSet := make(map[string]bool, len(completedStages))
	for i, s := range completedStages {
		ns := strings.ToLower(strings.TrimSpace(s))
		normCompleted[i] = ns
		completedSet[ns] = true
	}

	var violations []string
	var missing []string
	reqPred := ""

	if shipmentMode {
		reqPred = ShipmentRequiredPredecessorStage[normTarget]
		if reqPred != "" {
			chain := []string{"shipment-reconcile", "compact-context", "operational-closure", "pr-lifecycle"}
			targetIdx := -1
			for i, st := range chain {
				if st == normTarget {
					targetIdx = i
					break
				}
			}
			if targetIdx >= 0 {
				for _, prior := range chain[:targetIdx] {
					if !completedSet[prior] {
						missing = append(missing, prior)
					}
				}
			}
			if len(missing) > 0 {
				violations = append(violations, fmt.Sprintf(
					"Stage '%s' cannot execute before completing predecessor stage(s): %s. Canonical shipment sequence is: shipment-reconcile -> compact-context -> operational-closure -> pr-lifecycle.",
					normTarget, strings.Join(missing, " -> "),
				))
			}
		}
	}

	if normTarget == "ship" && completedSet["stage"] {
		for idx, st := range normCompleted {
			if st == "ship" {
				hasStageAfter := false
				for _, after := range normCompleted[idx+1:] {
					if after == "stage" {
						hasStageAfter = true
						break
					}
				}
				if hasStageAfter {
					violations = append(violations, "Out-of-order transition detected: 'stage' executed after 'ship' within the same shipment lifecycle.")
				}
				break
			}
		}
	}

	return PipelineTransitionResult{
		TargetStage:         normTarget,
		CompletedStages:     normCompleted,
		ShipmentMode:        shipmentMode,
		Passed:              len(violations) == 0,
		RequiredPredecessor: reqPred,
		MissingPredecessors: missing,
		Violations:          violations,
	}, nil
}

// FormatTopologyReport formats a PipelineTransitionResult as Markdown.
func FormatTopologyReport(result PipelineTransitionResult) string {
	statusLabel := "FAIL"
	if result.Passed {
		statusLabel = "PASS"
	}
	compStr := "(none)"
	if len(result.CompletedStages) > 0 {
		compStr = strings.Join(result.CompletedStages, ", ")
	}
	reqStr := "(none)"
	if result.RequiredPredecessor != "" {
		reqStr = result.RequiredPredecessor
	}
	lines := []string{
		"# Pipeline Topology Transition Gate",
		"",
		fmt.Sprintf("- **Target Stage**: `%s`", result.TargetStage),
		fmt.Sprintf("- **Shipment Mode**: `%v`", result.ShipmentMode),
		fmt.Sprintf("- **Completed Stages**: `%s`", compStr),
		fmt.Sprintf("- **Required Immediate Predecessor**: `%s`", reqStr),
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
	}
	if len(result.Violations) > 0 {
		lines = append(lines, "", "## Topology Violations")
		for _, v := range result.Violations {
			lines = append(lines, fmt.Sprintf("- %s", v))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatTopologyReportJSON formats a PipelineTransitionResult as JSON.
func FormatTopologyReportJSON(result PipelineTransitionResult) string {
	status := "FAIL"
	if result.Passed {
		status = "PASS"
	}
	payload := map[string]any{
		"status":               status,
		"target_stage":         result.TargetStage,
		"shipment_mode":        result.ShipmentMode,
		"completed_stages":     nonNilStrs(result.CompletedStages),
		"required_predecessor": result.RequiredPredecessor,
		"missing_predecessors": nonNilStrs(result.MissingPredecessors),
		"violations":           nonNilStrs(result.Violations),
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

// DAGNode is a single backlog work item node in a dependency DAG.
type DAGNode struct {
	ItemID       string   `json:"item_id"`
	ArtifactType string   `json:"artifact_type"`
	Status       string   `json:"status"`
	ParentID     string   `json:"parent_id"`
	Dependencies []string `json:"dependencies"`
	Children     []string `json:"children"`
	Title        string   `json:"title"`
}

// DAGValidationResult is the structured result of validating a backlog dependency DAG.
type DAGValidationResult struct {
	Passed           bool       `json:"passed"`
	TotalNodes       int        `json:"total_nodes"`
	TaskNodesCount   int        `json:"task_nodes_count"`
	Cycles           [][]string `json:"cycles"`
	MissingTargets   []string   `json:"missing_targets"`
	SelfDependencies []string   `json:"self_dependencies"`
	OrphanTasks      []string   `json:"orphan_tasks"`
	TopologicalWaves [][]string `json:"topological_waves"`
	Violations       []string   `json:"violations"`
}

// EligibilityResult is the structured result of selecting next eligible (unblocked) tasks.
type EligibilityResult struct {
	EligibleTasks   []string            `json:"eligible_tasks"`
	BlockedTasks    map[string][]string `json:"blocked_tasks"`
	CompletedTasks  []string            `json:"completed_tasks"`
	InProgressTasks []string            `json:"in_progress_tasks"`
}

var terminalCompletedStatuses = map[string]bool{
	"done":      true,
	"shipped":   true,
	"completed": true,
	"harvested": true,
}

var activePendingStatuses = map[string]bool{
	"pending": true,
	"queued":  true,
	"ready":   true,
	"open":    true,
}

// LoadDAGFromDicts constructs a mapping of item_id -> DAGNode from frontmatter dictionaries.
func LoadDAGFromDicts(items []map[string]any) (map[string]DAGNode, error) {
	nodes := make(map[string]DAGNode, len(items))
	for _, raw := range items {
		itemID := strings.TrimSpace(fmt.Sprintf("%v", raw["id"]))
		if raw["id"] == nil || itemID == "" {
			return nil, errors.New("every backlog item dictionary must have a non-empty 'id'")
		}
		if _, dup := nodes[itemID]; dup {
			return nil, fmt.Errorf("duplicate backlog item id: %q", itemID)
		}
		artType := "task"
		if at, ok := raw["artifact_type"].(string); ok && strings.TrimSpace(at) != "" {
			artType = strings.ToLower(strings.TrimSpace(at))
		}
		status := "pending"
		if st, ok := raw["status"].(string); ok && strings.TrimSpace(st) != "" {
			status = strings.ToLower(strings.TrimSpace(st))
		}
		parentID := ""
		if p := raw["parent_id"]; p != nil {
			parentID = strings.TrimSpace(fmt.Sprintf("%v", p))
		}
		var deps []string
		if rawDeps, ok := raw["dependencies"].([]any); ok {
			for _, d := range rawDeps {
				if d != nil {
					if ds := strings.TrimSpace(fmt.Sprintf("%v", d)); ds != "" {
						deps = append(deps, ds)
					}
				}
			}
		} else if rawDepsStr, ok := raw["dependencies"].([]string); ok {
			for _, d := range rawDepsStr {
				if ds := strings.TrimSpace(d); ds != "" {
					deps = append(deps, ds)
				}
			}
		}
		var children []string
		if rawCh, ok := raw["children"].([]any); ok {
			for _, c := range rawCh {
				if c != nil {
					if cs := strings.TrimSpace(fmt.Sprintf("%v", c)); cs != "" {
						children = append(children, cs)
					}
				}
			}
		} else if rawChStr, ok := raw["children"].([]string); ok {
			for _, c := range rawChStr {
				if cs := strings.TrimSpace(c); cs != "" {
					children = append(children, cs)
				}
			}
		}
		title := ""
		if t := raw["title"]; t != nil {
			title = strings.TrimSpace(fmt.Sprintf("%v", t))
		}
		nodes[itemID] = DAGNode{
			ItemID:       itemID,
			ArtifactType: artType,
			Status:       status,
			ParentID:     parentID,
			Dependencies: deps,
			Children:     children,
			Title:        title,
		}
	}
	return nodes, nil
}

// LoadDAGFromDirectory loads backlog markdown files with YAML frontmatter from a directory into a DAGNode map.
func LoadDAGFromDirectory(queueDir string) (map[string]DAGNode, error) {
	info, err := os.Stat(queueDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("backlog directory not found: %s", queueDir)
	}
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		return nil, err
	}
	var mdFiles []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		path := filepath.Join(queueDir, e.Name())
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		resolved, err := safefs.ResolveContainedPath(filepath.Dir(queueDir), absPath)
		if err != nil {
			continue
		}
		mdFiles = append(mdFiles, resolved)
	}
	sort.Strings(mdFiles)

	var items []map[string]any
	for _, mdPath := range mdFiles {
		raw, err := os.ReadFile(mdPath)
		if err != nil {
			continue
		}
		m := frontmatterRegex.FindSubmatch(raw)
		if m == nil {
			continue
		}
		var parsed map[string]any
		if err := yaml.Unmarshal(m[1], &parsed); err != nil || parsed == nil {
			continue
		}
		if parsed["id"] != nil {
			items = append(items, parsed)
		}
	}
	return LoadDAGFromDicts(items)
}

// DetectCycles detects directed dependency cycles among nodes using deterministic DFS coloring.
func DetectCycles(nodes map[string]DAGNode) [][]string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(nodes))
	var pathStack []string
	var cycles [][]string
	seenRotations := make(map[string]bool)

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	var dfs func(u string)
	dfs = func(u string) {
		color[u] = gray
		pathStack = append(pathStack, u)
		node := nodes[u]
		deps := append([]string{}, node.Dependencies...)
		sort.Strings(deps)
		for _, v := range deps {
			if _, exists := nodes[v]; !exists {
				continue
			}
			c := color[v]
			if c == gray {
				idx := -1
				for i, item := range pathStack {
					if item == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycleRing := append([]string{}, pathStack[idx:]...)
					minIdx := 0
					for i, item := range cycleRing {
						if item < cycleRing[minIdx] {
							minIdx = i
						}
					}
					rotated := append(append([]string{}, cycleRing[minIdx:]...), cycleRing[:minIdx]...)
					key := strings.Join(rotated, "\x00")
					if !seenRotations[key] {
						seenRotations[key] = true
						cycles = append(cycles, append(rotated, rotated[0]))
					}
				}
			} else if c == white {
				dfs(v)
			}
		}
		pathStack = pathStack[:len(pathStack)-1]
		color[u] = black
	}

	for _, nid := range sortedIDs {
		if color[nid] == white {
			dfs(nid)
		}
	}
	return cycles
}

// ComputeTopologicalWaves computes parallel execution waves via Kahn's algorithm over task/subtask nodes.
func ComputeTopologicalWaves(nodes map[string]DAGNode) [][]string {
	taskIDs := make(map[string]bool)
	for id, n := range nodes {
		if n.ArtifactType == "task" || n.ArtifactType == "subtask" {
			taskIDs[id] = true
		}
	}
	if len(taskIDs) == 0 {
		for id := range nodes {
			taskIDs[id] = true
		}
	}

	inDegree := make(map[string]int, len(taskIDs))
	dependents := make(map[string][]string, len(taskIDs))
	for tid := range taskIDs {
		inDegree[tid] = 0
	}
	for tid := range taskIDs {
		for _, dep := range nodes[tid].Dependencies {
			if taskIDs[dep] && dep != tid {
				inDegree[tid]++
				dependents[dep] = append(dependents[dep], tid)
			}
		}
	}

	remaining := make(map[string]bool, len(taskIDs))
	for tid := range taskIDs {
		remaining[tid] = true
	}

	var waves [][]string
	for len(remaining) > 0 {
		var ready []string
		for tid := range remaining {
			if inDegree[tid] == 0 {
				ready = append(ready, tid)
			}
		}
		sort.Strings(ready)
		if len(ready) == 0 {
			break
		}
		waves = append(waves, ready)
		for _, tid := range ready {
			delete(remaining, tid)
			for _, nxt := range dependents[tid] {
				if remaining[nxt] {
					inDegree[nxt]--
				}
			}
		}
	}
	return waves
}

// ValidateDAGReadiness validates a backlog dependency DAG for harvest/shipment readiness.
func ValidateDAGReadiness(nodes map[string]DAGNode, archivedIDs map[string]bool, requireParentForTasks bool) DAGValidationResult {
	var violations []string
	var selfDeps []string
	var missingTargets []string
	var orphanTasks []string

	knownIDs := make(map[string]bool, len(nodes)+len(archivedIDs))
	for id := range nodes {
		knownIDs[id] = true
	}
	for id := range archivedIDs {
		knownIDs[id] = true
	}

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	hasFeatures := false
	for _, n := range nodes {
		if n.ArtifactType == "feature" {
			hasFeatures = true
			break
		}
	}

	taskNodesCount := 0
	for _, nid := range sortedIDs {
		node := nodes[nid]
		if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
			taskNodesCount++
		}
		for _, dep := range node.Dependencies {
			if dep == nid {
				selfDeps = append(selfDeps, nid)
				violations = append(violations, fmt.Sprintf("Self-dependency detected: '%s' depends on itself.", nid))
			} else if !knownIDs[dep] {
				ref := fmt.Sprintf("%s -> %s", nid, dep)
				missingTargets = append(missingTargets, ref)
				violations = append(violations, fmt.Sprintf("Missing dependency target: '%s' depends on unknown item '%s'.", nid, dep))
			}
		}
		if requireParentForTasks && hasFeatures && (node.ArtifactType == "task" || node.ArtifactType == "subtask") {
			if node.ParentID == "" {
				orphanTasks = append(orphanTasks, nid)
				violations = append(violations, fmt.Sprintf("Orphan %s '%s': missing parent_id.", node.ArtifactType, nid))
			} else if !knownIDs[node.ParentID] {
				orphanTasks = append(orphanTasks, nid)
				violations = append(violations, fmt.Sprintf("Orphan %s '%s': parent_id '%s' does not exist.", node.ArtifactType, nid, node.ParentID))
			}
		}
	}

	cycles := DetectCycles(nodes)
	for _, cyc := range cycles {
		violations = append(violations, fmt.Sprintf("Dependency cycle detected: %s", strings.Join(cyc, " -> ")))
	}

	var waves [][]string
	if len(cycles) == 0 {
		waves = ComputeTopologicalWaves(nodes)
	}

	return DAGValidationResult{
		Passed:           len(violations) == 0,
		TotalNodes:       len(nodes),
		TaskNodesCount:   taskNodesCount,
		Cycles:           cycles,
		MissingTargets:   missingTargets,
		SelfDependencies: selfDeps,
		OrphanTasks:      orphanTasks,
		TopologicalWaves: waves,
		Violations:       violations,
	}
}

// SelectNextEligibleTasks selects the next eligible (unblocked) tasks from a DAG given current node statuses.
func SelectNextEligibleTasks(nodes map[string]DAGNode, archivedCompletedIDs map[string]bool) EligibilityResult {
	completedSet := make(map[string]bool, len(archivedCompletedIDs))
	for id := range archivedCompletedIDs {
		completedSet[id] = true
	}
	var completedTasks []string
	var inProgressTasks []string
	var eligibleTasks []string
	blockedTasks := make(map[string][]string)

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	for _, nid := range sortedIDs {
		node := nodes[nid]
		if terminalCompletedStatuses[node.Status] {
			completedSet[nid] = true
			if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
				completedTasks = append(completedTasks, nid)
			}
		} else if node.Status == "in_progress" || node.Status == "active" {
			if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
				inProgressTasks = append(inProgressTasks, nid)
			}
		}
	}

	for _, nid := range sortedIDs {
		node := nodes[nid]
		if node.ArtifactType != "task" && node.ArtifactType != "subtask" {
			continue
		}
		if completedSet[nid] || inProgressTasksContains(inProgressTasks, nid) {
			continue
		}
		if !activePendingStatuses[node.Status] {
			blockedTasks[nid] = []string{fmt.Sprintf("status=%s", node.Status)}
			continue
		}
		var unmet []string
		for _, dep := range node.Dependencies {
			if !completedSet[dep] {
				unmet = append(unmet, dep)
			}
		}
		if len(unmet) > 0 {
			blockedTasks[nid] = unmet
		} else {
			eligibleTasks = append(eligibleTasks, nid)
		}
	}

	return EligibilityResult{
		EligibleTasks:   eligibleTasks,
		BlockedTasks:    blockedTasks,
		CompletedTasks:  completedTasks,
		InProgressTasks: inProgressTasks,
	}
}

func inProgressTasksContains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

// FormatDAGReport formats a DAGValidationResult as Markdown.
func FormatDAGReport(result DAGValidationResult) string {
	statusLabel := "FAIL"
	if result.Passed {
		statusLabel = "PASS"
	}
	lines := []string{
		"# Backlog DAG Readiness Gate",
		"",
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
		fmt.Sprintf("- **Total Nodes**: %d (%d task/subtask nodes)", result.TotalNodes, result.TaskNodesCount),
		fmt.Sprintf("- **Cycles Detected**: %d", len(result.Cycles)),
		fmt.Sprintf("- **Missing Dependency Targets**: %d", len(result.MissingTargets)),
		fmt.Sprintf("- **Orphan Tasks**: %d", len(result.OrphanTasks)),
	}
	if len(result.TopologicalWaves) > 0 {
		lines = append(lines, "", "## Topological Execution Waves")
		for idx, wave := range result.TopologicalWaves {
			lines = append(lines, fmt.Sprintf("- **Wave %d**: %s", idx+1, strings.Join(wave, ", ")))
		}
	}
	if len(result.Violations) > 0 {
		lines = append(lines, "", "## DAG Violations")
		for _, v := range result.Violations {
			lines = append(lines, fmt.Sprintf("- %s", v))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatDAGReportJSON formats a DAGValidationResult as JSON.
func FormatDAGReportJSON(result DAGValidationResult) string {
	status := "FAIL"
	if result.Passed {
		status = "PASS"
	}
	cycles := result.Cycles
	if cycles == nil {
		cycles = [][]string{}
	}
	waves := result.TopologicalWaves
	if waves == nil {
		waves = [][]string{}
	}
	payload := map[string]any{
		"status":            status,
		"total_nodes":       result.TotalNodes,
		"task_nodes_count":  result.TaskNodesCount,
		"cycles":            cycles,
		"missing_targets":   nonNilStrs(result.MissingTargets),
		"self_dependencies": nonNilStrs(result.SelfDependencies),
		"orphan_tasks":      nonNilStrs(result.OrphanTasks),
		"topological_waves": waves,
		"violations":        nonNilStrs(result.Violations),
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

// FormatEligibilityReport formats an EligibilityResult as Markdown.
func FormatEligibilityReport(result EligibilityResult) string {
	elStr := "(none)"
	if len(result.EligibleTasks) > 0 {
		elStr = strings.Join(result.EligibleTasks, ", ")
	}
	ipStr := "(none)"
	if len(result.InProgressTasks) > 0 {
		ipStr = strings.Join(result.InProgressTasks, ", ")
	}
	compStr := "(none)"
	if len(result.CompletedTasks) > 0 {
		compStr = strings.Join(result.CompletedTasks, ", ")
	}
	lines := []string{
		"# Next-Eligible Task Selector",
		"",
		fmt.Sprintf("- **Eligible Tasks (%d)**: %s", len(result.EligibleTasks), elStr),
		fmt.Sprintf("- **In-Progress Tasks (%d)**: %s", len(result.InProgressTasks), ipStr),
		fmt.Sprintf("- **Completed Tasks (%d)**: %s", len(result.CompletedTasks), compStr),
		fmt.Sprintf("- **Blocked Tasks (%d)**:", len(result.BlockedTasks)),
	}
	var bKeys []string
	for k := range result.BlockedTasks {
		bKeys = append(bKeys, k)
	}
	sort.Strings(bKeys)
	for _, tid := range bKeys {
		lines = append(lines, fmt.Sprintf("  - `%s` waiting on: %s", tid, strings.Join(result.BlockedTasks[tid], ", ")))
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatEligibilityReportJSON formats an EligibilityResult as JSON.
func FormatEligibilityReportJSON(result EligibilityResult) string {
	bt := result.BlockedTasks
	if bt == nil {
		bt = map[string][]string{}
	}
	payload := map[string]any{
		"eligible_tasks":    nonNilStrs(result.EligibleTasks),
		"in_progress_tasks": nonNilStrs(result.InProgressTasks),
		"completed_tasks":   nonNilStrs(result.CompletedTasks),
		"blocked_tasks":     bt,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

func nonNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// --- 220-F Closure-Condition Lifecycle (RED-phase stubs, 220.001-T) ---

// TokenPredecessorClosureIncomplete is the pre_claim blocking token emitted when a
// predecessor shipment's closure artifact is not complete or an open closure
// condition's backlog task is still non-terminal.
const TokenPredecessorClosureIncomplete = "PREDECESSOR_CLOSURE_INCOMPLETE"

// ClosureConditionEntry is one validated entry of a closure artifact's conditions list.
type ClosureConditionEntry struct {
	Condition           string
	Satisfied           bool
	Evidence            string
	Owner               string
	DueUTC              string
	AttestationEvidence string
	EscalationPath      string
	BacklogItemID       string
}

// ClosureConditionValidationResult is the structured result of ValidateClosureConditions.
type ClosureConditionValidationResult struct {
	Passed         bool
	OpenCount      int
	SatisfiedCount int
	Conditions     []ClosureConditionEntry
	Violations     []string
}

// OpenClosureConditionSummary describes one open (satisfied: false) closure condition.
type OpenClosureConditionSummary struct {
	File                string
	ShipmentID          string
	FeatureID           string
	Condition           string
	Owner               string
	DueUTC              string
	AttestationEvidence string
	EscalationPath      string
	BacklogItemID       string
	Evidence            string
}

// closureConditionText returns the condition text of one entry: the canonical
// `condition` key or, for historical records, the legacy `description` key.
func closureConditionText(entry map[string]any, allowLegacyDescription bool) string {
	if s, ok := entry["condition"].(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	if allowLegacyDescription {
		if s, ok := entry["description"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// closureDueUTC normalizes a due_utc value. present reports a non-empty value;
// valid reports a strict UTC ISO-8601 `Z` timestamp. due_utc must be a quoted
// string: an unquoted YAML timestamp decodes to time.Time and is invalid.
func closureDueUTC(raw any) (value string, present, valid bool) {
	switch v := raw.(type) {
	case nil:
		return "", false, false
	case string:
		if strings.TrimSpace(v) == "" {
			return "", false, false
		}
		return v, true, IsStrictUTCTimestampZ(v)
	case time.Time:
		// An unquoted YAML timestamp loses its original text (date-only, +00:00
		// and similar forms all decode to a time.Time), so it can never be proven
		// to be a strict UTC `Z` value: it is invalid and must be quoted.
		return v.Format(time.RFC3339Nano), true, false
	default:
		return fmt.Sprintf("%v", v), true, false
	}
}

func closureStringField(entry map[string]any, key string) (string, bool) {
	s, ok := entry[key].(string)
	return s, ok && strings.TrimSpace(s) != ""
}

// ValidateClosureConditions validates the closure-condition governance schema of a closure frontmatter.
//
// Every entry needs a non-empty condition, a strict boolean satisfied and a
// non-empty evidence reference. An open entry (satisfied: false), or any entry
// when requireGovernanceOnSatisfied is set, also needs owner, due_utc (strict
// UTC `Z`), attestation_evidence and escalation_path. Historical satisfied: true
// entries may omit the governance fields (backward compatible).
func ValidateClosureConditions(frontmatter map[string]any, requireGovernanceOnSatisfied bool) ClosureConditionValidationResult {
	result := ClosureConditionValidationResult{Conditions: []ClosureConditionEntry{}, Violations: []string{}}
	status, _ := frontmatter["closure_status"].(string)
	rawConds, present := frontmatter["conditions"]
	if status != "READY_WITH_CONDITIONS" {
		if !present || rawConds == nil {
			result.Passed = true
			return result
		}
	}
	conds, isList := rawConds.([]any)
	if !isList && present && rawConds != nil {
		result.Violations = append(result.Violations, "conditions must be a list")
		return result
	}
	if status == "READY_WITH_CONDITIONS" && len(conds) == 0 {
		result.Violations = append(result.Violations, "conditions must be a non-empty list when closure_status is READY_WITH_CONDITIONS")
		return result
	}
	for i, raw := range conds {
		prefix := fmt.Sprintf("conditions[%d]", i)
		entry, ok := raw.(map[string]any)
		if !ok {
			result.Violations = append(result.Violations, prefix+" must be a mapping")
			continue
		}
		satVal, satIsBool := entry["satisfied"].(bool)
		if !satIsBool {
			result.Violations = append(result.Violations, prefix+".satisfied must be the literal boolean true or false")
		}
		out := ClosureConditionEntry{Satisfied: satVal}
		needGovernance := (satIsBool && !satVal) || requireGovernanceOnSatisfied
		out.Condition = closureConditionText(entry, satIsBool && satVal && !requireGovernanceOnSatisfied)
		if out.Condition == "" {
			result.Violations = append(result.Violations, prefix+".condition must be a non-empty string")
		}
		if s, ok := closureStringField(entry, "evidence"); ok {
			out.Evidence = s
		} else {
			result.Violations = append(result.Violations, prefix+".evidence must be a non-empty string")
		}
		if s, ok := closureStringField(entry, "owner"); ok {
			out.Owner = s
		} else if needGovernance {
			result.Violations = append(result.Violations, prefix+".owner must be a non-empty string")
		}
		due, duePresent, dueValid := closureDueUTC(entry["due_utc"])
		out.DueUTC = due
		switch {
		case duePresent && !dueValid:
			result.Violations = append(result.Violations, fmt.Sprintf("%s.due_utc %q must be a quoted UTC ISO-8601 timestamp ending in Z", prefix, due))
		case !duePresent && needGovernance:
			result.Violations = append(result.Violations, prefix+".due_utc must be a UTC ISO-8601 timestamp ending in Z")
		}
		if s, ok := closureStringField(entry, "attestation_evidence"); ok {
			out.AttestationEvidence = s
		} else if needGovernance {
			result.Violations = append(result.Violations, prefix+".attestation_evidence must be a non-empty string")
		}
		if s, ok := closureStringField(entry, "escalation_path"); ok {
			out.EscalationPath = s
		} else if needGovernance {
			result.Violations = append(result.Violations, prefix+".escalation_path must be a non-empty string")
		}
		if rawID, has := entry["backlog_item_id"]; has && rawID != nil {
			if s, ok := rawID.(string); ok && strings.TrimSpace(s) != "" {
				out.BacklogItemID = strings.TrimSpace(s)
			} else {
				result.Violations = append(result.Violations, prefix+".backlog_item_id must be a non-empty string when present")
			}
		}
		if satIsBool {
			if satVal {
				result.SatisfiedCount++
			} else {
				result.OpenCount++
			}
		}
		result.Conditions = append(result.Conditions, out)
	}
	result.Passed = len(result.Violations) == 0
	return result
}

// closureFrontmatterOf reads path and parses its leading YAML frontmatter.
// framed is false when the file has no frontmatter block.
func closureFrontmatterOf(path string) (fm map[string]any, framed bool, err error) {
	// Never follow a symlink or reparse point: a link could point outside the
	// workspace at a file that makes a predecessor look complete.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	m := frontmatterRegex.FindSubmatch(raw)
	if m == nil {
		return nil, false, nil
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(m[1], &parsed); err != nil {
		return nil, true, fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return parsed, true, nil
}

// closureMarkdownFiles lists the regular .md files directly in dir, sorted by name.
func closureMarkdownFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, path)
	}
	sort.Strings(files)
	return files, nil
}

// LintClosureConditionsInDir lints every closure artifact in closureDir: each
// READY_WITH_CONDITIONS conditions list must satisfy ValidateClosureConditions.
// Violations are prefixed with the file name and returned sorted; an absent
// directory is not an error.
func LintClosureConditionsInDir(closureDir string) ([]string, error) {
	files, err := closureMarkdownFiles(closureDir)
	if err != nil {
		return nil, err
	}
	violations := []string{}
	for _, path := range files {
		name := filepath.Base(path)
		fm, framed, perr := closureFrontmatterOf(path)
		if perr != nil {
			violations = append(violations, fmt.Sprintf("%s: %v", name, perr))
			continue
		}
		if !framed {
			continue
		}
		for _, v := range ValidateClosureConditions(fm, false).Violations {
			violations = append(violations, fmt.Sprintf("%s: %s", name, v))
		}
	}
	sort.Strings(violations)
	return violations, nil
}

// ScanOpenClosureConditions collects every open (satisfied: false) closure
// condition in closureDir, ordered by file name then list position. A closure
// artifact whose frontmatter cannot be parsed is an error, never silently skipped.
func ScanOpenClosureConditions(closureDir string) ([]OpenClosureConditionSummary, error) {
	files, err := closureMarkdownFiles(closureDir)
	if err != nil {
		return nil, err
	}
	open := []OpenClosureConditionSummary{}
	for _, path := range files {
		fm, framed, perr := closureFrontmatterOf(path)
		if perr != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), perr)
		}
		if !framed {
			continue
		}
		shipmentID, _ := fm["shipment_id"].(string)
		featureID, _ := fm["feature_id"].(string)
		if matchedShipment, matchedFeature, _, ok := MatchCanonicalClosureFilename(filepath.Base(path)); ok {
			if shipmentID == "" {
				shipmentID = matchedShipment
			}
			if featureID == "" {
				featureID = matchedFeature
			}
		}
		for _, c := range ValidateClosureConditions(fm, false).Conditions {
			if c.Satisfied {
				continue
			}
			open = append(open, OpenClosureConditionSummary{
				File: path, ShipmentID: shipmentID, FeatureID: featureID, Condition: c.Condition,
				Owner: c.Owner, DueUTC: c.DueUTC, AttestationEvidence: c.AttestationEvidence,
				EscalationPath: c.EscalationPath, BacklogItemID: c.BacklogItemID, Evidence: c.Evidence,
			})
		}
	}
	return open, nil
}

var shipmentIDSuffixRe = regexp.MustCompile(`-[Ss]$`)

// shipmentDependencyIDs extracts dependency IDs from a shipment frontmatter. An
// entry is a bare ID or a mapping with an id and an optional type; only blocking
// (default) dependencies are returned.
func shipmentDependencyIDs(fm map[string]any) []string {
	var ids []string
	raw, _ := fm["dependencies"].([]any)
	for _, d := range raw {
		switch v := d.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				ids = append(ids, s)
			}
		case map[string]any:
			id, _ := v["id"].(string)
			typ, _ := v["type"].(string)
			if id = strings.TrimSpace(id); id != "" && (typ == "" || typ == "blocks") {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

var terminalBacklogStatuses = map[string]bool{
	"done": true, "shipped": true, "completed": true, "harvested": true, "archived": true,
	"cancelled": true, "abandoned": true, "closed": true, "accepted": true, "rejected": true,
}

// safeBacklogIDRe is the conservative grammar of a backlog item id used to build
// a queue file name: no separators, drive designators or traversal.
var safeBacklogIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func safeBacklogID(id string) bool {
	return safeBacklogIDRe.MatchString(id) && !strings.Contains(id, "..")
}

// backlogItemUnresolved reports whether itemID is a live queue record whose
// status is not terminal. A record found only in archive/, or absent, is resolved.
func backlogItemUnresolved(workspace, itemID string) (status string, unresolved bool, err error) {
	for _, d := range DiscoverBacklogDirs(workspace) {
		if filepath.Base(d) != "queue" {
			continue
		}
		path := filepath.Join(d, itemID+".md")
		if info, serr := os.Lstat(path); serr != nil || !info.Mode().IsRegular() {
			continue
		}
		fm, _, perr := closureFrontmatterOf(path)
		if perr != nil {
			return "", true, fmt.Errorf("backlog item %s: %w", itemID, perr)
		}
		st, _ := fm["status"].(string)
		st = strings.ToLower(strings.TrimSpace(st))
		return st, !terminalBacklogStatuses[st], nil
	}
	return "", false, nil
}

// EvaluatePredecessorClosureComplete reports whether every predecessor of
// shipmentID has a complete closure. It blocks (passed=false with
// TokenPredecessorClosureIncomplete) when a predecessor shipment's closure
// artifact fails ClosureArtifactComplete, when a closure condition's
// backlog_item_id task is still non-terminal in queue/, or when the shipment
// itself depends on a non-terminal queue task. A missing shipment record or a
// predecessor with no closure artifact is not a blocker here (other gate checks
// own those). An unreadable record is returned as an error so callers fail closed.
func EvaluatePredecessorClosureComplete(workspace, shipmentID string) (bool, string, string, error) {
	if strings.TrimSpace(shipmentID) == "" {
		return false, "", "", errors.New("shipment id is required")
	}
	if !safeBacklogID(shipmentID) {
		return false, "", "", fmt.Errorf("shipment id %q is not a valid backlog id", shipmentID)
	}
	var fm map[string]any
	found := false
	for _, d := range DiscoverBacklogDirs(workspace) {
		path := filepath.Join(d, shipmentID+".md")
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		parsed, _, err := closureFrontmatterOf(path)
		if err != nil {
			return false, "", "", fmt.Errorf("shipment %s: %w", shipmentID, err)
		}
		fm, found = parsed, true
		break
	}
	if !found {
		return true, "", fmt.Sprintf("shipment %s has no backlog record to evaluate; predecessor closure not checked", shipmentID), nil
	}
	closureDir, cerr := ResolveClosureDir(workspace)
	if cerr != nil {
		return false, "", "", fmt.Errorf("closure directory could not be resolved: %w", cerr)
	}
	block := func(format string, args ...any) (bool, string, string, error) {
		return false, TokenPredecessorClosureIncomplete, fmt.Sprintf("shipment %s blocked: ", shipmentID) + fmt.Sprintf(format, args...), nil
	}
	for _, dep := range shipmentDependencyIDs(fm) {
		if !safeBacklogID(dep) {
			return block("dependency id %q is not a valid backlog id", dep)
		}
		if !shipmentIDSuffixRe.MatchString(dep) {
			if st, unresolved, err := backlogItemUnresolved(workspace, dep); err != nil {
				return false, "", "", err
			} else if unresolved {
				return block("dependency %s is still %s in the backlog queue", dep, st)
			}
			continue
		}
		discovery, err := ClassifyClosureCandidates(closureDir, dep)
		if err != nil {
			return false, "", "", err
		}
		if discovery.Outcome == "unrecognized" {
			return block("predecessor %s has closure candidate file(s) that do not match a recognized closure naming pattern: %s", dep, strings.Join(discovery.UnrecognizedCandidates, ", "))
		}
		for _, path := range discovery.EvaluationOrder() {
			name := filepath.Base(path)
			cfm, _, perr := closureFrontmatterOf(path)
			if perr != nil {
				return block("predecessor %s closure artifact %s is unreadable: %v", dep, name, perr)
			}
			if !ClosureArtifactComplete(cfm) {
				cs, _ := cfm["closure_status"].(string)
				return block("predecessor %s closure artifact %s is not complete (closure_status=%q, open conditions=%d)", dep, name, cs, ValidateClosureConditions(cfm, false).OpenCount)
			}
			vr := ValidateClosureConditions(cfm, false)
			if !vr.Passed {
				// A malformed condition (for example a non-string backlog_item_id) must not
				// let a tracking task escape the lookup below: block on any violation.
				return block("predecessor %s closure artifact %s has invalid closure conditions: %s", dep, name, strings.Join(vr.Violations, "; "))
			}
			for _, c := range vr.Conditions {
				if c.BacklogItemID == "" {
					continue
				}
				if !safeBacklogID(c.BacklogItemID) {
					return block("predecessor %s closure condition backlog_item_id %q is not a valid backlog id", dep, c.BacklogItemID)
				}
				if st, unresolved, err := backlogItemUnresolved(workspace, c.BacklogItemID); err != nil {
					return false, "", "", err
				} else if unresolved {
					return block("predecessor %s closure condition task %s is still %s", dep, c.BacklogItemID, st)
				}
			}
		}
	}
	return true, "", fmt.Sprintf("no incomplete predecessor closure for shipment %s", shipmentID), nil
}
