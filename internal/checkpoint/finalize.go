package checkpoint

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

var hexOIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{40,64}$`)

// CommandRunner executes external CLI commands (such as gh or git) with a fixed argument vector.
type CommandRunner func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error)

func defaultCommandRunner(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
	if len(argv) == 0 {
		return procexec.ExecResult{}, errors.New("empty argv")
	}
	var (
		exe string
		err error
	)
	if argv[0] == "gh" {
		exe, err = gates.ResolveSafeGhBinary(gates.CustomGhBinaryFromContext(ctx), workspace)
		if err != nil {
			return procexec.ExecResult{}, fmt.Errorf("resolve safe gh binary: %w", err)
		}
	} else {
		exe, err = exec.LookPath(argv[0])
		if err != nil {
			return procexec.ExecResult{}, fmt.Errorf("%s is not on PATH", argv[0])
		}
	}
	resolved := append([]string{exe}, argv[1:]...)
	return procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{exe},
		Argv:      resolved,
		Dir:       workspace,
		Env:       gates.SanitizedGitEnv(),
	})
}

// CheckpointRecord represents a decoded V1 checkpoint document on disk.
type CheckpointRecord struct {
	SchemaVersion int            `json:"schema_version"`
	Agent         string         `json:"agent"`
	SessionID     string         `json:"session_id"`
	Phase         string         `json:"phase"`
	Status        string         `json:"status"`
	CreatedAt     string         `json:"created_at,omitempty"`
	UpdatedAt     string         `json:"updated_at,omitempty"`
	ResumeHint    string         `json:"resume_hint"`
	Context       map[string]any `json:"context,omitempty"`
	Progress      map[string]any `json:"progress,omitempty"`
}

// TerminalProof records verified proof that a checkpoint's work unit has reached
// a terminal merged or closed state.
type TerminalProof struct {
	Filename            string `json:"filename"`
	Agent               string `json:"agent"`
	Phase               string `json:"phase"`
	Kind                string `json:"kind"` // "pr_merged" or "shipment_closed"
	PRNumber            int    `json:"pr_number,omitempty"`
	BaseRefName         string `json:"base_ref_name,omitempty"`
	HeadRefOid          string `json:"head_ref_oid,omitempty"`
	MergeCommitOID      string `json:"merge_commit_oid,omitempty"`
	ShipmentID          string `json:"shipment_id,omitempty"`
	ClosureArtifactPath string `json:"closure_artifact_path,omitempty"`
	ExpectedSHA256      string `json:"expected_sha256"`
}

// FinalizeResult reports the outcome of AutoFinalizeCheckpointWithCAS.
type FinalizeResult struct {
	Filename       string `json:"filename"`
	Resolved       bool   `json:"resolved"`
	Retries        int    `json:"retries"`
	DelegateOutput string `json:"delegate_output,omitempty"`
}

var preMergePRPhases = map[string]bool{
	"stage-pr-publication":               true,
	"plan-publication-pr-review-blocked": true,
	"plan-publication-ci-blocked":        true,
	"plan-publication-awaiting-merge":    true,
	"pr-review-blocked":                  true,
	"pr-ci-blocked":                      true,
	"awaiting-pr-merge":                  true,
}

var shipmentClosurePhases = map[string]bool{
	"post-merge-closure":  true,
	"operational-closure": true,
	"shipment-closure":    true,
	"shipment-reconcile":  true,
	"closure":             true,
}

func validateCheckpointBasename(filename string) error {
	trimmed := strings.TrimSpace(filename)
	if trimmed == "" || trimmed != filename {
		return fmt.Errorf("checkpoint filename %q must be a non-empty basename", filename)
	}
	if strings.HasPrefix(filename, "-") || gates.IsOptionLike(filename) {
		return fmt.Errorf("checkpoint filename %q must not begin with '-'", filename)
	}
	if filepath.Base(filename) != filename || strings.ContainsAny(filename, `/\`) || filename == "." || filename == ".." {
		return fmt.Errorf("checkpoint filename %q must be a basename without path separators", filename)
	}
	if !strings.EqualFold(filepath.Ext(filename), ".json") {
		return fmt.Errorf("checkpoint filename %q must end with .json", filename)
	}
	return nil
}

func extractIntField(m map[string]any, keys ...string) (int, bool) {
	if m == nil {
		return 0, false
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case int:
			if t > 0 {
				return t, true
			}
		case int64:
			if t > 0 {
				return int(t), true
			}
		case float64:
			if t > 0 && float64(int(t)) == t {
				return int(t), true
			}
		case json.Number:
			if i, err := t.Int64(); err == nil && i > 0 {
				return int(i), true
			}
		case string:
			if i, err := strconv.Atoi(strings.TrimSpace(t)); err == nil && i > 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func extractStringField(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseMarkdownFrontmatter(raw []byte) (map[string]any, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, errors.New("missing YAML frontmatter opening delimiter")
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			idx = len(rest) - len("\n---")
		} else {
			return nil, errors.New("missing YAML frontmatter closing delimiter")
		}
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(rest[:idx]), &fm); err != nil {
		return nil, fmt.Errorf("invalid YAML frontmatter: %w", err)
	}
	if fm == nil {
		fm = map[string]any{}
	}
	return fm, nil
}

// VerifyCheckpointTerminalCondition verifies whether an active checkpoint owned
// by callerRole is linked to a verified two-parent merged PR or a shipped+closed shipment.
// isArchivedShipmentStatusValid reports whether an archived shipment record has a valid shipped status.
func isArchivedShipmentStatusValid(status, archivedStatus string) bool {
	return status == "shipped" || (status == "archived" && archivedStatus == "shipped")
}

// VerifyCheckpointTerminalCondition verifies that the named checkpoint's terminal condition is satisfied.
func VerifyCheckpointTerminalCondition(ctx context.Context, workspace, callerRole, filename string, rec CheckpointRecord, ghRunner ...CommandRunner) (TerminalProof, error) {
	if callerRole != "stage" && callerRole != "ship" {
		return TerminalProof{}, fmt.Errorf("invalid caller role %q: must be stage or ship", callerRole)
	}
	if err := validateCheckpointBasename(filename); err != nil {
		return TerminalProof{}, err
	}
	if rec.Status != "active" {
		return TerminalProof{}, fmt.Errorf("checkpoint %s status is %q, not active", filename, rec.Status)
	}
	if rec.Agent != callerRole {
		return TerminalProof{}, fmt.Errorf("checkpoint %s is owned by %q, not caller role %q (P-010)", filename, rec.Agent, callerRole)
	}

	runner := defaultCommandRunner
	customRunner := false
	if len(ghRunner) > 0 && ghRunner[0] != nil {
		runner = ghRunner[0]
		customRunner = true
	}

	var expectedSHA string
	if absWS, aerr := filepath.Abs(workspace); aerr == nil {
		if root, err := backlogroot.Resolve(absWS, nil); err == nil {
			if rawBytes, _, perr := safefs.ReadContainedReviewFile(absWS, filepath.Join(root, "checkpoints", filename), 4<<20); perr == nil {
				sum := sha256.Sum256(rawBytes)
				expectedSHA = hex.EncodeToString(sum[:])
			}
		}
	}

	// Case (a): Pre-merge PR phase linked to a GitHub PR verified MERGED with a two-parent mergeCommit.oid.
	if preMergePRPhases[rec.Phase] {
		prNum, ok := extractIntField(rec.Context, "pr_number", "pr")
		if !ok {
			return TerminalProof{}, fmt.Errorf("checkpoint %s in PR phase %q has no valid pr_number in context", filename, rec.Phase)
		}
		ghRes, err := runner(ctx, workspace, []string{
			"gh", "pr", "view", strconv.Itoa(prNum),
			"--json", "number,state,baseRefName,headRefOid,mergeCommit",
		})
		if err != nil || ghRes.ExitCode != 0 {
			return TerminalProof{}, fmt.Errorf("gh pr view %d failed: %v", prNum, err)
		}
		var prData struct {
			Number      int    `json:"number"`
			State       string `json:"state"`
			BaseRefName string `json:"baseRefName"`
			HeadRefOid  string `json:"headRefOid"`
			MergeCommit struct {
				OID string `json:"oid"`
			} `json:"mergeCommit"`
		}
		if err := json.Unmarshal(ghRes.Stdout, &prData); err != nil {
			return TerminalProof{}, fmt.Errorf("decode gh pr view %d output: %w", prNum, err)
		}
		if prData.State != "MERGED" {
			return TerminalProof{}, fmt.Errorf("PR #%d state is %q, not MERGED", prNum, prData.State)
		}
		mergeOID := strings.TrimSpace(prData.MergeCommit.OID)
		baseRef := strings.TrimSpace(prData.BaseRefName)
		if baseRef == "" {
			baseRef = "main"
		}
		if mergeOID == "" || !hexOIDPattern.MatchString(mergeOID) {
			return TerminalProof{}, fmt.Errorf("PR #%d has invalid or empty mergeCommit.oid %q", prNum, mergeOID)
		}
		if gates.ValidateBranchShortName(baseRef) != nil || gates.IsOptionLike(baseRef) {
			return TerminalProof{}, fmt.Errorf("PR #%d has invalid baseRefName %q", prNum, baseRef)
		}
		// Verify P-009: mergeCommit.oid must have at least 2 parents in git rev-list --parents -n 1.
		revRes, err := runner(ctx, workspace, []string{"git", "rev-list", "--parents", "-n", "1", mergeOID})
		if err != nil || revRes.ExitCode != 0 {
			return TerminalProof{}, fmt.Errorf("git rev-list --parents for %s failed: %v", mergeOID, err)
		}
		fields := strings.Fields(strings.TrimSpace(string(revRes.Stdout)))
		if len(fields) < 3 {
			return TerminalProof{}, fmt.Errorf("PR #%d merge commit %s has %d parent(s); P-009 requires a two-parent merge commit", prNum, mergeOID, len(fields)-1)
		}
		// Verify mergeCommit.oid is an ancestor of origin/<baseRefName>.
		ancRes, err := runner(ctx, workspace, []string{"git", "merge-base", "--is-ancestor", mergeOID, "origin/" + baseRef})
		if err != nil || ancRes.ExitCode != 0 {
			return TerminalProof{}, fmt.Errorf("merge commit %s is not an ancestor of origin/%s", mergeOID, baseRef)
		}
		headOID := strings.TrimSpace(prData.HeadRefOid)
		if headOID != "" {
			if !hexOIDPattern.MatchString(headOID) {
				return TerminalProof{}, fmt.Errorf("PR #%d has invalid headRefOid %q", prNum, headOID)
			}
			headAncRes, err := runner(ctx, workspace, []string{"git", "merge-base", "--is-ancestor", headOID, mergeOID})
			if err != nil || headAncRes.ExitCode != 0 {
				return TerminalProof{}, fmt.Errorf("headRefOid %s is not an ancestor of merge commit %s", headOID, mergeOID)
			}
		}
		return TerminalProof{
			Filename:       filename,
			Agent:          rec.Agent,
			Phase:          rec.Phase,
			Kind:           "pr_merged",
			PRNumber:       prNum,
			BaseRefName:    baseRef,
			HeadRefOid:     headOID,
			MergeCommitOID: mergeOID,
			ShipmentID:     extractStringField(rec.Context, "shipment_id"),
			ExpectedSHA256: expectedSHA,
		}, nil
	}

	// Case (b): Shipment/closure phase linked to BOTH an archived shipped shipment record AND a complete closure artifact on origin/<baseRefName>.
	if !shipmentClosurePhases[rec.Phase] {
		return TerminalProof{}, fmt.Errorf("checkpoint %s phase %q is not a terminal-finalizable PR or closure phase", filename, rec.Phase)
	}
	shipmentID := extractStringField(rec.Context, "shipment_id")
	if shipmentID == "" {
		return TerminalProof{}, fmt.Errorf("checkpoint %s in phase %q has no shipment_id in context", filename, rec.Phase)
	}
	if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
		return TerminalProof{}, fmt.Errorf("invalid shipment_id %q: %w", shipmentID, err)
	}
	featureID := extractStringField(rec.Context, "feature_id")
	if featureID != "" {
		if _, err := gates.ValidateClosureID(featureID, "feature_id"); err != nil {
			return TerminalProof{}, fmt.Errorf("invalid feature_id %q: %w", featureID, err)
		}
	}
	backlogRoot, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("resolve backlog root: %w", err)
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("resolve workspace: %w", err)
	}
	absBacklogRoot, err := filepath.Abs(backlogRoot)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("resolve backlog root path: %w", err)
	}
	archivePath := filepath.Join(absBacklogRoot, "archive", shipmentID+".md")
	archiveRel, err := filepath.Rel(absWS, archivePath)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("resolve archived shipment path: %w", err)
	}
	if strings.HasPrefix(archiveRel, "..") {
		return TerminalProof{}, fmt.Errorf("archived shipment path %s is outside workspace", archivePath)
	}
	archiveRelSlash := filepath.ToSlash(archiveRel)

	closureDir, err := gates.ResolveClosureDir(workspace)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("resolve closure dir: %w", err)
	}
	closureRel, err := filepath.Rel(absWS, closureDir)
	if err != nil || strings.HasPrefix(closureRel, "..") {
		return TerminalProof{}, fmt.Errorf("closure dir %s is outside workspace %s", closureDir, absWS)
	}
	closureRelSlash := filepath.ToSlash(closureRel)
	baseRef := extractStringField(rec.Context, "base_ref_name", "base_branch")
	if baseRef == "" {
		baseRef = "main"
	}
	if gates.ValidateBranchShortName(baseRef) != nil || gates.IsOptionLike(baseRef) || strings.Contains(baseRef, ":") {
		return TerminalProof{}, fmt.Errorf("checkpoint %s has invalid baseRef %q", filename, baseRef)
	}

	originRef := "origin/" + baseRef
	revRes, err := runner(ctx, workspace, []string{"git", "rev-parse", "--verify", originRef + "^{commit}"})
	baseResolved := err == nil && revRes.ExitCode == 0
	if !baseResolved && !customRunner {
		return TerminalProof{}, fmt.Errorf("resolve immutable base commit %s^{commit} failed", originRef)
	}
	baseCommitSHA := strings.TrimSpace(string(revRes.Stdout))
	if baseResolved && !hexOIDPattern.MatchString(baseCommitSHA) {
		return TerminalProof{}, fmt.Errorf("origin base commit %s resolved to invalid SHA %q", originRef, baseCommitSHA)
	}
	if baseResolved && featureID == "" {
		return TerminalProof{}, fmt.Errorf("checkpoint %s in phase %q has no feature_id in context", filename, rec.Phase)
	}
	if !baseResolved {
		baseCommitSHA = strings.Repeat("0", 40)
	}

	// Verify closure artifact and all supporting blobs against one immutable base commit.
	lsRes, err := runner(ctx, workspace, []string{"git", "ls-tree", "--name-only", baseCommitSHA + ":" + closureRelSlash})
	if err != nil || lsRes.ExitCode != 0 {
		return TerminalProof{}, fmt.Errorf("list closure artifacts on %s:%s failed", baseCommitSHA, closureRelSlash)
	}
	prefix := shipmentID + "-"
	type closureCandidate struct {
		name       string
		featureID  string
		isInBranch bool
	}
	var matchedNames []closureCandidate
	for _, line := range strings.Split(strings.ReplaceAll(string(lsRes.Stdout), "\r\n", "\n"), "\n") {
		name := strings.TrimSpace(line)
		matchedShipmentID, matchedFeatureID, inBranch, ok := gates.MatchCanonicalClosureFilename(name)
		if ok && matchedShipmentID == shipmentID &&
			(featureID == "" || matchedFeatureID == featureID) &&
			strings.HasPrefix(name, prefix) {
			matchedNames = append(matchedNames, closureCandidate{name: name, featureID: matchedFeatureID, isInBranch: inBranch})
		}
	}
	sort.Slice(matchedNames, func(i, j int) bool {
		if matchedNames[i].isInBranch != matchedNames[j].isInBranch {
			return matchedNames[i].isInBranch
		}
		return matchedNames[i].name < matchedNames[j].name
	})
	if len(matchedNames) == 0 {
		identity := shipmentID
		if featureID != "" {
			identity += "-" + featureID
		}
		return TerminalProof{}, fmt.Errorf("no committed closure artifact for %s found on %s:%s", identity, baseCommitSHA, closureRelSlash)
	}
	chosen := matchedNames[0]
	chosenRel := closureRelSlash + "/" + chosen.name
	closureRes, closureErr := runner(ctx, workspace, []string{"git", "show", baseCommitSHA + ":" + chosenRel})
	if closureErr != nil || closureRes.ExitCode != 0 {
		return TerminalProof{}, fmt.Errorf("read committed closure artifact %s:%s failed", baseCommitSHA, chosenRel)
	}
	closureFM, err := parseMarkdownFrontmatter(closureRes.Stdout)
	if err != nil {
		return TerminalProof{}, fmt.Errorf("parse committed closure artifact %s: %w", chosenRel, err)
	}
	declaredShipment, shipmentOK := closureFM["shipment_id"].(string)
	declaredFeature, featureOK := closureFM["feature_id"].(string)
	if !shipmentOK || declaredShipment != shipmentID {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s shipment_id must equal %q", chosenRel, shipmentID)
	}
	if !featureOK || declaredFeature != chosen.featureID || (featureID != "" && declaredFeature != featureID) {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s feature_id must equal %q", chosenRel, chosen.featureID)
	}
	declaredEvidence, declaresEvidence := closureFM["close_evidence"].(string)
	declaredEvidence = strings.TrimSpace(declaredEvidence)
	if _, present := closureFM["close_evidence"]; present && (!declaresEvidence || declaredEvidence == "") {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s has invalid close_evidence", chosenRel)
	}
	if !baseResolved && (chosen.isInBranch || declaresEvidence) {
		return TerminalProof{}, fmt.Errorf("resolve immutable base commit %s^{commit} failed", originRef)
	}
	if !gates.ClosureArtifactComplete(closureFM) {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s does not satisfy gates.ClosureArtifactComplete", chosenRel)
	}
	if conditions := gates.ValidateClosureConditions(closureFM, false); !conditions.Passed {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s does not satisfy gates.ClosureArtifactComplete: %s", chosenRel, strings.Join(conditions.Violations, "; "))
	}

	archiveRes, archiveErr := runner(ctx, workspace, []string{"git", "show", baseCommitSHA + ":" + archiveRelSlash})
	archiveRaw := []byte(nil)
	if archiveErr == nil && archiveRes.ExitCode == 0 {
		archiveRaw = archiveRes.Stdout
	} else if chosen.isInBranch {
		return TerminalProof{}, fmt.Errorf("read committed archived shipment %s:%s failed", baseCommitSHA, archiveRelSlash)
	}
	validateArchivedShipment := func(raw []byte, legacy bool) error {
		archiveFM, parseErr := parseMarkdownFrontmatter(raw)
		if parseErr != nil {
			return fmt.Errorf("parse archived shipment %s: %w", archiveRelSlash, parseErr)
		}
		id, _ := archiveFM["id"].(string)
		if id != shipmentID {
			return fmt.Errorf("archived shipment %s id must equal %q", archiveRelSlash, shipmentID)
		}
		status, _ := archiveFM["status"].(string)
		archivedStatus, _ := archiveFM["archived_status"].(string)
		if legacy && (status != "archived" || archivedStatus != "shipped") {
			return fmt.Errorf("archived shipment %s must have status=archived and archived_status=shipped", archiveRelSlash)
		}
		if !legacy && status != "shipped" && !(status == "archived" && archivedStatus == "shipped") {
			return fmt.Errorf("archived shipment %s is not shipped", archiveRelSlash)
		}
		return nil
	}
	if !chosen.isInBranch {
		legacyArchiveErr := validateArchivedShipment(archiveRaw, true)
		if legacyArchiveErr != nil {
			worktreeRaw, _, readErr := safefs.ReadContainedReviewFile(absWS, archiveRelSlash, 4<<20)
			if readErr != nil || validateArchivedShipment(worktreeRaw, true) != nil {
				return TerminalProof{}, legacyArchiveErr
			}
			archiveRaw = worktreeRaw
		}
	} else if err := validateArchivedShipment(archiveRaw, false); err != nil {
		return TerminalProof{}, err
	}

	evidenceRel := closureRelSlash + "/evidence/" + shipmentID + "-" + chosen.featureID + "-close-evidence.json"
	if declaresEvidence && declaredEvidence != evidenceRel {
		return TerminalProof{}, fmt.Errorf("committed closure artifact %s close_evidence %q must equal canonical contained path %q", chosenRel, declaredEvidence, evidenceRel)
	}
	if _, err := safefs.ResolveContainedPath(workspace, evidenceRel); err != nil {
		return TerminalProof{}, fmt.Errorf("resolve committed close evidence path %q: %w", evidenceRel, err)
	}
	evidenceRes, evidenceErr := runner(ctx, workspace, []string{"git", "show", baseCommitSHA + ":" + evidenceRel})
	evidenceRaw := []byte(nil)
	if evidenceErr == nil && evidenceRes.ExitCode == 0 {
		evidenceRaw = evidenceRes.Stdout
	} else if chosen.isInBranch || declaresEvidence {
		return TerminalProof{}, fmt.Errorf("read committed close evidence %s:%s failed", baseCommitSHA, evidenceRel)
	}

	bundle := gates.ValidateClosureBundleBytes(chosen.name, closureRes.Stdout, evidenceRaw, archiveRaw, shipmentID)
	if !bundle.Passed {
		return TerminalProof{}, fmt.Errorf("committed closure bundle %s is invalid: %s", chosenRel, strings.Join(bundle.Violations, "; "))
	}
	if bundle.LastCodeAffectingHead != "" {
		ancestorRes, err := runner(ctx, workspace, []string{"git", "merge-base", "--is-ancestor", bundle.LastCodeAffectingHead, baseCommitSHA})
		if err != nil || ancestorRes.ExitCode != 0 {
			return TerminalProof{}, fmt.Errorf("last_code_affecting_head %s is not an ancestor of immutable base commit %s", bundle.LastCodeAffectingHead, baseCommitSHA)
		}
	}

	return TerminalProof{
		Filename:            filename,
		Agent:               rec.Agent,
		Phase:               rec.Phase,
		Kind:                "shipment_closed",
		BaseRefName:         baseRef,
		ShipmentID:          shipmentID,
		ClosureArtifactPath: chosenRel,
		ExpectedSHA256:      expectedSHA,
	}, nil
}

// AutoFinalizeEligibleCheckpoints is strictly read-only and returns TerminalProof
// candidates for active checkpoints owned by callerRole.
func AutoFinalizeEligibleCheckpoints(ctx context.Context, workspace, callerRole string, ghRunner ...CommandRunner) ([]TerminalProof, error) {
	if callerRole != "stage" && callerRole != "ship" {
		return nil, fmt.Errorf("invalid caller role %q: must be stage or ship", callerRole)
	}
	backlogRoot, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("checkpoint store unavailable: %w", err)
	}
	ckptDir := filepath.Join(backlogRoot, "checkpoints")
	exists, err := inspectStoreDir(ckptDir, "checkpoint store")
	if err != nil {
		return nil, err
	}
	if !exists {
		return []TerminalProof{}, nil
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(ckptDir)
	if err != nil {
		return nil, fmt.Errorf("read checkpoint store: %w", err)
	}
	var names []string
	for _, d := range entries {
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
			continue
		}
		names = append(names, d.Name())
	}
	sort.Strings(names)

	candidates := []TerminalProof{}
	for _, name := range names {
		fullPath := filepath.Join(ckptDir, name)
		relPath, rerr := filepath.Rel(absWS, fullPath)
		if rerr != nil {
			continue
		}
		rawBytes, _, perr := safefs.ReadContainedReviewFile(absWS, relPath, 4<<20)
		if perr != nil {
			continue
		}
		if out := ClassifyBytes(rawBytes, OriginHarness); out.Blocking {
			continue
		}
		var rec CheckpointRecord
		if err := json.Unmarshal(rawBytes, &rec); err != nil {
			continue
		}
		if rec.Status != "active" || rec.Agent != callerRole {
			continue
		}
		proof, verr := VerifyCheckpointTerminalCondition(ctx, absWS, callerRole, name, rec, ghRunner...)
		if verr != nil {
			continue
		}
		sum := sha256.Sum256(rawBytes)
		proof.ExpectedSHA256 = hex.EncodeToString(sum[:])
		candidates = append(candidates, proof)
	}
	return candidates, nil
}

type finalizeLockHandle struct {
	path  string
	info  fs.FileInfo
	token string
}

func acquireFinalizeLock(workspace string) (*finalizeLockHandle, error) {
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	gsdDir := filepath.Join(absWS, ".gsd")
	runtimeDir := filepath.Join(gsdDir, "runtime")
	for _, d := range []string{gsdDir, runtimeDir} {
		if st, lerr := os.Lstat(d); lerr == nil {
			if backlogroot.IsSymlinkOrReparsePoint(d) || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st.IsDir() {
				return nil, fmt.Errorf("unsafe finalize lock directory component %q", d)
			}
		} else if !errors.Is(lerr, fs.ErrNotExist) {
			return nil, fmt.Errorf("inspect finalize lock directory %q: %w", d, lerr)
		} else {
			if merr := os.Mkdir(d, 0o755); merr != nil && !errors.Is(merr, fs.ErrExist) {
				return nil, fmt.Errorf("create runtime lock dir %q: %w", d, merr)
			}
			if st2, lerr2 := os.Lstat(d); lerr2 != nil || backlogroot.IsSymlinkOrReparsePoint(d) || st2.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st2.IsDir() {
				return nil, fmt.Errorf("unsafe finalize lock directory component after creation %q", d)
			}
		}
	}
	resolvedRuntimeDir, err := safefs.ResolveContainedPath(absWS, filepath.Join(".gsd", "runtime"))
	if err != nil {
		return nil, fmt.Errorf("resolve finalize lock dir: %w", err)
	}
	lockPath := filepath.Join(resolvedRuntimeDir, "checkpoint-finalize.lock")
	if st, lerr := os.Lstat(lockPath); lerr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(lockPath) || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe finalize lock file %q", lockPath)
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return nil, fmt.Errorf("inspect finalize lock file %q: %w", lockPath, lerr)
	}
	var rawToken [32]byte
	if _, err := rand.Read(rawToken[:]); err != nil {
		return nil, fmt.Errorf("lock token: %w", err)
	}
	sum := sha256.Sum256(rawToken[:])
	owner := hex.EncodeToString(sum[:])
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		recovered, recErr := safefs.TryRecoverStaleSharedFileLock(lockPath)
		if recErr != nil {
			return nil, recErr
		}
		if !recovered {
			return nil, safefs.ErrRecordingActive
		}
		f, err = os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return nil, safefs.ErrRecordingActive
		}
	}
	if err != nil {
		return nil, fmt.Errorf("open finalize lock: %w", err)
	}
	info, statErr := f.Stat()
	currentHost, _ := os.Hostname()
	meta, _ := json.Marshal(map[string]any{
		"owner_digest": owner,
		"pid":          os.Getpid(),
		"host":         currentHost,
		"timestamp":    time.Now().UTC().Format(time.RFC3339Nano),
	})
	_, writeErr := f.Write(append(meta, '\n'))
	syncErr := f.Sync()
	closeErr := f.Close()
	if statErr != nil || writeErr != nil || syncErr != nil || closeErr != nil {
		if cur, e := os.Lstat(lockPath); e == nil && info != nil && os.SameFile(info, cur) {
			_ = os.Remove(lockPath)
		}
		return nil, fmt.Errorf("initialize finalize lock: %w", errors.Join(statErr, writeErr, syncErr, closeErr))
	}
	return &finalizeLockHandle{path: lockPath, info: info, token: owner}, nil
}

func (l *finalizeLockHandle) release() error {
	if l == nil {
		return errors.New("invalid finalize lock handle")
	}
	return safefs.VerifyAndRemoveOwnedLockFile(l.path, l.info, l.token)
}

func finalizeBackoffDelay(retry int, randBytes func([]byte) error) time.Duration {
	if retry < 1 {
		retry = 1
	}
	if retry > safefs.MaxRetries {
		retry = safefs.MaxRetries
	}
	if randBytes == nil {
		randBytes = func(b []byte) error { _, err := rand.Read(b); return err }
	}
	var b [8]byte
	if err := randBytes(b[:]); err != nil {
		clear(b[:])
	}
	base := 100 * time.Millisecond
	for i := 1; i < retry; i++ {
		base *= 4
	}
	return base + time.Duration(binary.LittleEndian.Uint64(b[:])%uint64(50*time.Millisecond))
}

// VerifyCheckpointUnchangedBeforeResolve re-reads the checkpoint via handle-bound
// single-link containment, verifies its SHA-256 digest matches expectedSHA256,
// classifies it, and confirms active ownership by callerRole.
func VerifyCheckpointUnchangedBeforeResolve(workspace, filename, callerRole, expectedSHA256 string) (CheckpointRecord, error) {
	if callerRole != "stage" && callerRole != "ship" {
		return CheckpointRecord{}, fmt.Errorf("invalid caller role %q: must be stage or ship", callerRole)
	}
	if err := validateCheckpointBasename(filename); err != nil {
		return CheckpointRecord{}, err
	}
	if strings.TrimSpace(expectedSHA256) == "" {
		return CheckpointRecord{}, errors.New("expectedSHA256 is required")
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return CheckpointRecord{}, err
	}
	backlogRoot, err := backlogroot.Resolve(absWS, nil)
	if err != nil {
		return CheckpointRecord{}, fmt.Errorf("checkpoint store unavailable: %w", err)
	}
	ckptPath := filepath.Join(backlogRoot, "checkpoints", filename)
	if _, err := safefs.ResolveContainedPath(absWS, ckptPath); err != nil {
		return CheckpointRecord{}, err
	}
	rawBytes, _, err := safefs.ReadContainedReviewFile(absWS, ckptPath, 4<<20)
	if err != nil {
		return CheckpointRecord{}, fmt.Errorf("capture checkpoint pre-state: %w", err)
	}
	sum := sha256.Sum256(rawBytes)
	gotSHA := hex.EncodeToString(sum[:])
	if gotSHA != expectedSHA256 {
		return CheckpointRecord{}, fmt.Errorf("%w: checkpoint %s digest changed (got %s, expected %s)", safefs.ErrCASConflict, filename, gotSHA, expectedSHA256)
	}
	if out := ClassifyBytes(rawBytes, OriginHarness); out.Blocking {
		return CheckpointRecord{}, fmt.Errorf("checkpoint %s failed harness classification (%s): %s", filename, out.Token, out.Reason)
	}
	var rec CheckpointRecord
	if err := json.Unmarshal(rawBytes, &rec); err != nil {
		return CheckpointRecord{}, fmt.Errorf("decode checkpoint %s: %w", filename, err)
	}
	if rec.Status != "active" {
		return CheckpointRecord{}, fmt.Errorf("checkpoint %s status is %q, not active", filename, rec.Status)
	}
	if rec.Agent != callerRole {
		return CheckpointRecord{}, fmt.Errorf("checkpoint %s is owned by %q, not caller role %q (P-010)", filename, rec.Agent, callerRole)
	}
	return rec, nil
}

// AutoFinalizeCheckpointWithCAS resolves a single explicitly selected and confirmed
// checkpoint after re-verifying its pre-state under the cooperating-writer lock.
func AutoFinalizeCheckpointWithCAS(ctx context.Context, workspace, callerRole, filename string, confirmed bool, proof TerminalProof, cfg ...safefs.CASBackoffConfig) (FinalizeResult, error) {
	if !confirmed {
		return FinalizeResult{}, errors.New("checkpoint finalization requires explicit --confirm")
	}
	if callerRole != "stage" && callerRole != "ship" {
		return FinalizeResult{}, fmt.Errorf("invalid caller role %q: must be stage or ship", callerRole)
	}
	if err := validateCheckpointBasename(filename); err != nil {
		return FinalizeResult{}, err
	}
	if proof.Filename != filename {
		return FinalizeResult{}, fmt.Errorf("proof filename %q does not match target filename %q", proof.Filename, filename)
	}
	if proof.Agent != callerRole {
		return FinalizeResult{}, fmt.Errorf("proof agent %q does not match caller role %q (P-010)", proof.Agent, callerRole)
	}
	if strings.TrimSpace(proof.ExpectedSHA256) == "" {
		return FinalizeResult{}, errors.New("proof ExpectedSHA256 is required")
	}

	var backoffCfg safefs.CASBackoffConfig
	if len(cfg) > 0 {
		backoffCfg = cfg[0]
	}

	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return FinalizeResult{}, err
	}

	var lock *finalizeLockHandle
	var retries int
	for retry := 0; retry <= safefs.MaxRetries; retry++ {
		retries = retry
		if err := ctx.Err(); err != nil {
			return FinalizeResult{}, err
		}
		h, lerr := acquireFinalizeLock(absWS)
		if lerr == nil {
			lock = h
			break
		}
		if !errors.Is(lerr, safefs.ErrRecordingActive) {
			return FinalizeResult{}, lerr
		}
		if retry == safefs.MaxRetries {
			return FinalizeResult{}, fmt.Errorf("%w: %v", safefs.ErrCASContentionExhausted, lerr)
		}
		d := finalizeBackoffDelay(retry+1, backoffCfg.RandBytes)
		if backoffCfg.Sleep != nil {
			if serr := backoffCfg.Sleep(ctx, d); serr != nil {
				return FinalizeResult{}, serr
			}
		} else {
			timer := time.NewTimer(d)
			select {
			case <-ctx.Done():
				timer.Stop()
				return FinalizeResult{}, ctx.Err()
			case <-timer.C:
			}
		}
	}
	defer func() {
		if lock != nil {
			_ = lock.release()
		}
	}()

	if _, err := VerifyCheckpointUnchangedBeforeResolve(absWS, filename, callerRole, proof.ExpectedSHA256); err != nil {
		return FinalizeResult{}, err
	}

	res, err := activeRunner(ctx, absWS, []string{"backlogit", "checkpoint", "resolve", filename})
	if err != nil {
		return FinalizeResult{}, fmt.Errorf("delegate backlogit checkpoint resolve failed: %w", err)
	}
	if res.ExitCode != 0 {
		return FinalizeResult{}, fmt.Errorf("delegate backlogit checkpoint resolve exited %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	_, _ = activeRunner(ctx, absWS, []string{"backlogit", "sync"})

	return FinalizeResult{
		Filename:       filename,
		Resolved:       true,
		Retries:        retries,
		DelegateOutput: strings.TrimSpace(string(bytes.TrimSpace(res.Stdout))),
	}, nil
}
