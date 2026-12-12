package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/testgraph"
	"github.com/softwaresalt/GSD/internal/toon"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const (
	workflowOutputTokens                 = 2400
	workflowDigestTokens                 = 120
	workflowReadLimit                    = 4 << 20
	workflowGitBatchArgvLimit            = 15 << 10
	workflowGitBatchOutputLimit          = 16 << 20
	defaultWorkflowPrePRTimeout          = 20 * time.Minute
	workflowHistoricalMetadataEntryLimit = 64 << 10
	workflowHistoricalMetadataByteLimit  = 16 << 20
	workflowReceiptMaxBytes              = 1 << 20
	workflowReceiptMaxDepth              = 32
)

var (
	workflowTaskPattern     = regexp.MustCompile(`^[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*-T$`)
	workflowShipmentPattern = regexp.MustCompile(
		`^[A-Za-z0-9][A-Za-z0-9._-]*-S$`,
	)
	workflowHex40                   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	workflowHex64                   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	workflowGoPackagePath           = regexp.MustCompile(`^(?:\./)?[A-Za-z0-9][A-Za-z0-9._~-]*(?:/[A-Za-z0-9][A-Za-z0-9._~-]*)*$`)
	runCloseBundleFunc              = shipmentclose.RunCloseBundle
	markWorkflowInBranchClosedFunc  = session.MarkInBranchClosed
	newWorkflowPrePRImpactProvider  = testgraph.NewEngramFirstImpactProvider
	resolveWorkflowLinuxGuest       = preprci.ResolveLinuxGuest
	fingerprintWorkflowLinuxGuest   = preprci.LinuxGuestFingerprint
	workflowExecutionFingerprint    = workflowPrePRExecutionFingerprint
	workflowPrePRFinalReuseRaceHook = func() {}
	workflowExecFixedArgv           = ops.ExecFixedArgv
	workflowTemplateVariablePattern = regexp.MustCompile(`{{([A-Z0-9_]+)}}`)
	runWorkflowVerifyWorkspaceFunc  = func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runWorkflowVerifyWorkspaceContext(ctx, args, stdout, stderr)
	}
	workflowRunnerNames = []string{
		"go", "python", "python3", "pytest", "npx", "npm", "pnpm", "yarn", "bun",
		"cargo", "dotnet", "mvn", "mvnw", "gradle", "gradlew",
	}
)

type workflowTaskReceipt struct {
	SchemaVersion     string `json:"schema_version"`
	ShipmentID        string `json:"shipment_id"`
	TaskID            string `json:"task_id"`
	HeadSHA           string `json:"head_sha"`
	OwnedPathsDigest  string `json:"owned_paths_digest"`
	DocsOnly          bool   `json:"docs_only"`
	Passed            bool   `json:"passed"`
	Executed          bool   `json:"executed"`
	CreatedAtUTC      string `json:"created_at_utc"`
	Runner            string `json:"canonical_runner,omitempty"`
	ShaperTokensSaved int    `json:"shaper_tokens_saved,omitempty"`
	ToonTokensSaved   int    `json:"toon_tokens_saved,omitempty"`
}

type workflowRubberDuckReceipt struct {
	SchemaVersion    string `json:"schema_version"`
	ShipmentID       string `json:"shipment_id"`
	TaskID           string `json:"task_id"`
	HeadSHA          string `json:"head_sha"`
	OwnedPathsDigest string `json:"owned_paths_digest"`
	Verdict          string `json:"verdict"`
	P0               int    `json:"p0"`
	P1               int    `json:"p1"`
	CreatedAtUTC     string `json:"created_at_utc"`
}

type workflowSharedFileReceiptLineageRequest struct {
	Marker              string
	Workspace           string
	ShipmentID          string
	TaskID              string
	CandidateHeadSHA    string
	Receipt             workflowTaskReceipt
	ReceiptOwnedPaths   []string
	ReceiptOwnedDigest  string
	ActiveShipmentTasks []string
	SkillCEvidenceHead  string
	SkillCEvidencePaths []string
	Batch               *workflowHistoricalVerificationBatch
}

type workflowReviewReceiptWriterRequest struct {
	Marker        string
	Workspace     string
	ShipmentID    string
	FixCommitSHA  string
	ChangedPaths  []string
	ClosureSource string
}

type workflowHistoricalVerificationBatch struct {
	workspace       string
	shipmentID      string
	candidateHead   string
	taskIDs         []string
	taskReceipts    map[string]workflowTaskReceipt
	duckReceipts    map[string]workflowRubberDuckReceipt
	manifests       map[string][]string
	owned           map[string][]string
	digests         map[string]string
	ancestors       map[string]bool
	lineages        map[string][]string
	parents         map[string][]string
	changed         map[string][]string
	reviewReceipt   ops.ReviewCycleReceipt
	reviewReceiptOK bool
	metadataEntries int
	metadataBytes   int
}

func workflowHistoricalKey(commit string, values ...string) string {
	return commit + "\x00" + strings.Join(values, "\x00")
}

func newWorkflowHistoricalVerificationBatch(
	ctx context.Context,
	workspace, shipmentID, candidateHead string,
	taskIDs []string,
	skipRubber bool,
) (*workflowHistoricalVerificationBatch, error) {
	if !workflowHex40.MatchString(candidateHead) {
		return nil, errors.New("historical candidate head is not a 40-character lowercase commit")
	}
	batch := &workflowHistoricalVerificationBatch{
		workspace: workspace, shipmentID: shipmentID, candidateHead: candidateHead,
		taskIDs:      append([]string(nil), taskIDs...),
		taskReceipts: make(map[string]workflowTaskReceipt),
		duckReceipts: make(map[string]workflowRubberDuckReceipt),
		manifests:    make(map[string][]string),
		owned:        make(map[string][]string),
		digests:      make(map[string]string),
		ancestors:    make(map[string]bool),
		lineages:     make(map[string][]string),
		parents:      make(map[string][]string),
		changed:      make(map[string][]string),
	}
	if err := batch.retainHistoricalMetadata(
		"batch:"+shipmentID, append([]string{workspace, candidateHead}, taskIDs...)...,
	); err != nil {
		return nil, err
	}
	reviewReceiptPath, err := ops.ResolveContainedPath(
		workspace,
		filepath.Join(".gsd", "runtime", "receipts", "review", shipmentID+".json"),
	)
	if err != nil {
		return nil, fmt.Errorf("resolve review-cycle receipt %s: %w", shipmentID, err)
	}
	_, statErr := os.Lstat(reviewReceiptPath)
	if statErr != nil && !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("inspect review-cycle receipt %s: %w", shipmentID, statErr)
	}
	if statErr == nil {
		rel := filepath.Join(".gsd", "runtime", "receipts", "review", shipmentID+".json")
		var storedReviewReceipt ops.ReviewCycleReceipt
		if err := readWorkflowBoundedReceiptJSON(workspace, rel, &storedReviewReceipt); err != nil {
			return nil, fmt.Errorf("load review-cycle receipt %s: %w", shipmentID, err)
		}
		reviewReceipt := ops.ReviewCycleReceipt{
			SchemaVersion: storedReviewReceipt.SchemaVersion,
			ShipmentID:    storedReviewReceipt.ShipmentID,
			SubjectID:     storedReviewReceipt.SubjectID,
			BaseOID:       storedReviewReceipt.BaseOID,
			Cycle1HeadOID: storedReviewReceipt.Cycle1HeadOID,
			FixCommits:    append([]string(nil), storedReviewReceipt.FixCommits...),
		}
		batch.reviewReceipt = reviewReceipt
		batch.reviewReceiptOK = true
		if err := batch.retainHistoricalMetadata(
			"review:"+shipmentID, reviewReceipt.SchemaVersion, reviewReceipt.ShipmentID,
			reviewReceipt.SubjectID, reviewReceipt.BaseOID, reviewReceipt.Cycle1HeadOID,
			strings.Join(reviewReceipt.FixCommits, "\x00"),
		); err != nil {
			return nil, err
		}
	}
	for _, taskID := range taskIDs {
		var storedTaskReceipt workflowTaskReceipt
		rel := filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json")
		if err := readWorkflowBoundedReceiptJSON(workspace, rel, &storedTaskReceipt); err != nil {
			return nil, fmt.Errorf("load task receipt %s: %w", taskID, err)
		}
		receipt := workflowTaskReceipt{
			SchemaVersion:    storedTaskReceipt.SchemaVersion,
			ShipmentID:       storedTaskReceipt.ShipmentID,
			TaskID:           storedTaskReceipt.TaskID,
			HeadSHA:          storedTaskReceipt.HeadSHA,
			OwnedPathsDigest: storedTaskReceipt.OwnedPathsDigest,
			DocsOnly:         storedTaskReceipt.DocsOnly,
			Passed:           storedTaskReceipt.Passed,
			Executed:         storedTaskReceipt.Executed,
		}
		if !workflowHex40.MatchString(receipt.HeadSHA) {
			return nil, fmt.Errorf("task receipt %s has malformed head", taskID)
		}
		batch.taskReceipts[taskID] = receipt
		if err := batch.retainHistoricalMetadata(
			"task:"+taskID, receipt.SchemaVersion, receipt.ShipmentID,
			receipt.HeadSHA, receipt.OwnedPathsDigest,
		); err != nil {
			return nil, err
		}
		if !skipRubber {
			var storedDuckReceipt workflowRubberDuckReceipt
			rel = filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", taskID+".json")
			if err := readWorkflowBoundedReceiptJSON(workspace, rel, &storedDuckReceipt); err != nil {
				return nil, fmt.Errorf("load rubber-duck receipt %s: %w", taskID, err)
			}
			duck := workflowRubberDuckReceipt{
				SchemaVersion:    storedDuckReceipt.SchemaVersion,
				ShipmentID:       storedDuckReceipt.ShipmentID,
				TaskID:           storedDuckReceipt.TaskID,
				HeadSHA:          storedDuckReceipt.HeadSHA,
				OwnedPathsDigest: storedDuckReceipt.OwnedPathsDigest,
				Verdict:          storedDuckReceipt.Verdict,
				P0:               storedDuckReceipt.P0,
				P1:               storedDuckReceipt.P1,
			}
			if !workflowHex40.MatchString(duck.HeadSHA) {
				return nil, fmt.Errorf("rubber-duck receipt %s has malformed head", taskID)
			}
			batch.duckReceipts[taskID] = duck
			if err := batch.retainHistoricalMetadata(
				"duck:"+taskID, duck.SchemaVersion, duck.ShipmentID,
				duck.HeadSHA, duck.OwnedPathsDigest, duck.Verdict,
			); err != nil {
				return nil, err
			}
		}
	}
	if err := batch.preparePhaseA(ctx); err != nil {
		return nil, fmt.Errorf("historical Phase A (manifests): %w", err)
	}
	if err := batch.preparePhaseB(ctx); err != nil {
		return nil, fmt.Errorf("historical Phase B (task File Budgets): %w", err)
	}
	if err := batch.preparePhaseC(ctx); err != nil {
		return nil, fmt.Errorf("historical Phase C (digest and lineage inputs): %w", err)
	}
	return batch, nil
}

func (batch *workflowHistoricalVerificationBatch) retainHistoricalMetadata(
	key string,
	values ...string,
) error {
	entries := 1 + len(values)
	bytes := len(key)
	for _, value := range values {
		bytes += len(value)
	}
	if batch.metadataEntries+entries > workflowHistoricalMetadataEntryLimit ||
		batch.metadataBytes+bytes > workflowHistoricalMetadataByteLimit {
		return fmt.Errorf(
			"historical batch metadata exceeds limits (%d entries / %d bytes)",
			workflowHistoricalMetadataEntryLimit, workflowHistoricalMetadataByteLimit,
		)
	}
	batch.metadataEntries += entries
	batch.metadataBytes += bytes
	return nil
}

func (batch *workflowHistoricalVerificationBatch) receiptCommits() []string {
	commits := make([]string, 0, len(batch.taskReceipts)+len(batch.duckReceipts))
	seen := make(map[string]bool)
	for _, receipt := range batch.taskReceipts {
		if !seen[receipt.HeadSHA] {
			seen[receipt.HeadSHA] = true
			commits = append(commits, receipt.HeadSHA)
		}
	}
	for _, receipt := range batch.duckReceipts {
		if !seen[receipt.HeadSHA] {
			seen[receipt.HeadSHA] = true
			commits = append(commits, receipt.HeadSHA)
		}
	}
	sort.Strings(commits)
	return commits
}

func workflowParseHistoricalShipmentManifest(raw []byte, shipmentID, commit string) ([]string, error) {
	frontmatter, err := workflowMarkdownFrontmatter(raw)
	if err != nil {
		return nil, fmt.Errorf("parse shipment %s: %w", shipmentID, err)
	}
	var manifest struct {
		CustomFields struct {
			Items []string `yaml:"items"`
		} `yaml:"custom_fields"`
	}
	if err := yaml.Unmarshal(frontmatter, &manifest); err != nil {
		return nil, fmt.Errorf("parse shipment %s frontmatter: %w", shipmentID, err)
	}
	if len(manifest.CustomFields.Items) == 0 {
		return nil, fmt.Errorf("shipment %s has no readable member list at %s", shipmentID, commit)
	}
	return manifest.CustomFields.Items, nil
}

func (batch *workflowHistoricalVerificationBatch) preparePhaseA(ctx context.Context) error {
	backlog, err := backlogroot.Resolve(batch.workspace, nil)
	if err != nil {
		return err
	}
	relBacklog, err := filepath.Rel(batch.workspace, backlog)
	if err != nil {
		return err
	}
	relBacklog = filepath.ToSlash(relBacklog)
	for _, commit := range batch.receiptCommits() {
		paths := []string{
			path.Join(relBacklog, "queue", batch.shipmentID+".md"),
			path.Join(relBacklog, "archive", batch.shipmentID+".md"),
		}
		tree, err := workflowReadGitPathsAtRevision(
			ctx, batch.workspace, commit, paths, true,
		)
		if err != nil {
			return err
		}
		var raw []byte
		for _, rel := range paths {
			if blob, ok := tree.blob(rel); ok {
				raw = blob
				break
			}
		}
		if raw == nil {
			return fmt.Errorf("shipment %s file is not present at %s", batch.shipmentID, commit)
		}
		members, err := workflowParseHistoricalShipmentManifest(raw, batch.shipmentID, commit)
		if err != nil {
			return err
		}
		if err := batch.retainHistoricalMetadata(commit, members...); err != nil {
			return err
		}
		batch.manifests[commit] = members
	}
	return nil
}

func (batch *workflowHistoricalVerificationBatch) preparePhaseB(ctx context.Context) error {
	backlog, err := backlogroot.Resolve(batch.workspace, nil)
	if err != nil {
		return err
	}
	relBacklog, err := filepath.Rel(batch.workspace, backlog)
	if err != nil {
		return err
	}
	relBacklog = filepath.ToSlash(relBacklog)
	for _, commit := range batch.receiptCommits() {
		memberIDs := append([]string(nil), batch.manifests[commit]...)
		memberIDs = append(memberIDs, batch.taskIDs...)
		memberIDs = uniqueWorkflowStrings(memberIDs)
		paths := make([]string, 0, len(memberIDs)*2)
		for _, taskID := range memberIDs {
			if !workflowTaskPattern.MatchString(taskID) {
				continue
			}
			paths = append(paths,
				path.Join(relBacklog, "queue", taskID+".md"),
				path.Join(relBacklog, "archive", taskID+".md"),
			)
		}
		tree, err := workflowReadGitPathsAtRevision(
			ctx, batch.workspace, commit, paths, true,
		)
		if err != nil {
			return err
		}
		foundTasks := 0
		for _, taskID := range memberIDs {
			if !workflowTaskPattern.MatchString(taskID) {
				continue
			}
			var raw []byte
			for _, area := range []string{"queue", "archive"} {
				rel := path.Join(relBacklog, area, taskID+".md")
				if blob, ok := tree.blob(rel); ok {
					raw = blob
					break
				}
			}
			if raw == nil {
				continue
			}
			body, err := workflowMarkdownBody(raw)
			if err != nil {
				return fmt.Errorf("parse task %s at %s: %w", taskID, commit, err)
			}
			owned, err := parseWorkflowFileBudget(body)
			if err != nil {
				return fmt.Errorf("parse task %s at %s: %w", taskID, commit, err)
			}
			key := workflowHistoricalKey(commit, taskID)
			if err := batch.retainHistoricalMetadata(key, owned...); err != nil {
				return err
			}
			batch.owned[key] = owned
			foundTasks++
		}
		if foundTasks == 0 {
			return fmt.Errorf("shipment %s has no task files at %s", batch.shipmentID, commit)
		}
	}
	for taskID, receipt := range batch.taskReceipts {
		key := workflowHistoricalKey(receipt.HeadSHA, taskID)
		if len(batch.owned[key]) == 0 {
			return fmt.Errorf("task %s file is not present at %s", taskID, receipt.HeadSHA)
		}
	}
	for taskID, receipt := range batch.duckReceipts {
		key := workflowHistoricalKey(receipt.HeadSHA, taskID)
		if len(batch.owned[key]) == 0 {
			return fmt.Errorf("task %s file is not present at %s", taskID, receipt.HeadSHA)
		}
	}
	return nil
}

func (batch *workflowHistoricalVerificationBatch) preparePhaseC(ctx context.Context) error {
	pathsByCommit := make(map[string][]string)
	ownedByReceipt := make(map[string][]string)
	for taskID, receipt := range batch.taskReceipts {
		owned := batch.owned[workflowHistoricalKey(receipt.HeadSHA, taskID)]
		key := workflowHistoricalKey(receipt.HeadSHA, taskID)
		ownedByReceipt[key] = owned
		pathsByCommit[receipt.HeadSHA] = append(pathsByCommit[receipt.HeadSHA], owned...)
	}
	for taskID, receipt := range batch.duckReceipts {
		owned := batch.owned[workflowHistoricalKey(receipt.HeadSHA, taskID)]
		key := workflowHistoricalKey(receipt.HeadSHA, taskID)
		ownedByReceipt[key] = owned
		pathsByCommit[receipt.HeadSHA] = append(pathsByCommit[receipt.HeadSHA], owned...)
	}
	for commit, paths := range pathsByCommit {
		tree, err := workflowReadGitPathsAtRevision(
			ctx, batch.workspace, commit, paths, false,
		)
		if err != nil {
			return err
		}
		blobPaths := make([]string, 0)
		for _, rel := range paths {
			entry, ok := tree.Entries[rel]
			if !ok || entry.Type != "blob" {
				continue
			}
			if rel == ".gsd/harness-manifest.yaml" || strings.HasSuffix(rel, ".tmpl") {
				blobPaths = append(blobPaths, rel)
			}
		}
		oids := make([]string, 0, len(blobPaths))
		seen := make(map[string]bool)
		for _, rel := range blobPaths {
			oid := tree.Entries[rel].OID
			if !seen[oid] {
				seen[oid] = true
				oids = append(oids, oid)
			}
		}
		blobs, err := workflowReadGitBlobsByOID(ctx, batch.workspace, oids)
		if err != nil {
			return err
		}
		for rel, entry := range tree.Entries {
			if blob, ok := blobs[entry.OID]; ok {
				tree.Blobs[rel] = blob
			}
		}
		for key, owned := range ownedByReceipt {
			ownerCommit, _, _ := strings.Cut(key, "\x00")
			if ownerCommit != commit {
				continue
			}
			digest, err := workflowComputeOwnedPathsDigestFromTree(commit, owned, tree)
			if err != nil {
				return err
			}
			if err := batch.retainHistoricalMetadata(key, digest); err != nil {
				return err
			}
			batch.digests[key] = digest
		}
	}
	lineageKeys := make(map[string]bool)
	ancestorKeys := make(map[string]bool)
	pathsByRange := make(map[string][]string)
	for taskID, receipt := range batch.taskReceipts {
		ancestorKey := workflowHistoricalKey(receipt.HeadSHA, batch.candidateHead)
		ancestorKeys[ancestorKey] = true
		for _, rel := range batch.owned[workflowHistoricalKey(receipt.HeadSHA, taskID)] {
			key := workflowHistoricalKey(receipt.HeadSHA, batch.candidateHead, rel)
			lineageKeys[key] = true
			pathsByRange[receipt.HeadSHA] = append(pathsByRange[receipt.HeadSHA], rel)
		}
	}
	for taskID, receipt := range batch.duckReceipts {
		ancestorKey := workflowHistoricalKey(receipt.HeadSHA, batch.candidateHead)
		ancestorKeys[ancestorKey] = true
		for _, rel := range batch.owned[workflowHistoricalKey(receipt.HeadSHA, taskID)] {
			key := workflowHistoricalKey(receipt.HeadSHA, batch.candidateHead, rel)
			lineageKeys[key] = true
			pathsByRange[receipt.HeadSHA] = append(pathsByRange[receipt.HeadSHA], rel)
		}
	}
	for key := range ancestorKeys {
		parts := strings.Split(key, "\x00")
		if len(parts) != 2 {
			return errors.New("malformed historical ancestry key")
		}
		_, err := workflowGitOutput(
			ctx, batch.workspace, "merge-base", "--is-ancestor", parts[0], parts[1],
		)
		batch.ancestors[key] = err == nil
		if err := batch.retainHistoricalMetadata(
			key, strconv.FormatBool(batch.ancestors[key]),
		); err != nil {
			return err
		}
	}
	for key := range lineageKeys {
		if err := batch.retainHistoricalMetadata(key); err != nil {
			return err
		}
		batch.lineages[key] = []string{}
	}
	for start, paths := range pathsByRange {
		for _, chunk := range workflowChunkGitPathArgs(paths) {
			args := []string{
				"git", "--no-optional-locks", "--literal-pathspecs",
				"log", "--full-history", "--no-renames", "-m",
				"--format=%x00GSDLINEAGE%x00%H%x00%P%x00", "--raw", "-z",
				start + ".." + batch.candidateHead, "--",
			}
			args = append(args, chunk...)
			result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
				Allowlist: []string{"git"}, Argv: args, Dir: batch.workspace,
				Env: gates.SanitizedGitEnv(), MaxOutputBytes: workflowGitBatchOutputLimit,
				WorkspaceRoot: batch.workspace,
			})
			if err != nil {
				return err
			}
			if result.ExitCode != 0 {
				return fmt.Errorf(
					"git log historical lineage failed (exit %d): %s",
					result.ExitCode, strings.TrimSpace(string(result.Stderr)),
				)
			}
			if err := batch.parseHistoricalLineageStream(
				start, chunk, result.Stdout,
			); err != nil {
				return err
			}
		}
	}
	if err := batch.prepareHistoricalChangedPaths(ctx); err != nil {
		return err
	}
	return nil
}

func (batch *workflowHistoricalVerificationBatch) parseHistoricalLineageStream(
	start string, paths []string, raw []byte,
) error {
	const marker = "GSDLINEAGE"
	pathSet := stringSet(paths)
	records := bytes.Split(raw, []byte{0})
	for i := 0; i < len(records); {
		if len(records[i]) == 0 && i+1 >= len(records) {
			return nil
		}
		if len(records[i]) == 0 && i+1 < len(records) &&
			string(records[i+1]) == marker {
			i++
		}
		if i >= len(records) || string(records[i]) != marker ||
			i+2 >= len(records) {
			return errors.New("malformed historical lineage commit header")
		}
		commit := string(records[i+1])
		parentsRaw := string(records[i+2])
		if !workflowHex40.MatchString(commit) {
			return errors.New("malformed historical lineage commit metadata")
		}
		parents := strings.Fields(parentsRaw)
		for _, parent := range parents {
			if !workflowHex40.MatchString(parent) {
				return fmt.Errorf("malformed historical lineage parent %q", parent)
			}
		}
		batch.parents[commit] = append([]string{commit}, parents...)
		if err := batch.retainHistoricalMetadata(
			commit, batch.parents[commit]...,
		); err != nil {
			return err
		}

		i += 3
		if i >= len(records) || len(records[i]) != 0 {
			return fmt.Errorf("malformed historical lineage change separator for %s", commit)
		}
		i++
		for i < len(records) {
			if len(records[i]) == 0 {
				if i+1 >= len(records) || string(records[i+1]) == marker {
					break
				}
				return fmt.Errorf("malformed historical lineage change for %s", commit)
			}
			if i+1 >= len(records) {
				return fmt.Errorf("malformed historical lineage path for %s", commit)
			}
			metadata := bytes.TrimPrefix(records[i], []byte{'\n'})
			rel := string(records[i+1])
			if len(metadata) == 0 || metadata[0] != ':' || !pathSet[rel] {
				return fmt.Errorf("malformed historical lineage change for %s", commit)
			}
			key := workflowHistoricalKey(start, batch.candidateHead, rel)
			batch.lineages[key] = appendUniqueWorkflowString(
				batch.lineages[key], commit,
			)
			if err := batch.retainHistoricalMetadata(key, commit); err != nil {
				return err
			}
			i += 2
		}
	}
	return nil
}

func (batch *workflowHistoricalVerificationBatch) prepareHistoricalChangedPaths(
	ctx context.Context,
) error {
	commits := make([]string, 0, len(batch.parents))
	for commit := range batch.parents {
		commits = append(commits, commit)
		if err := batch.retainHistoricalMetadata(commit); err != nil {
			return err
		}
		batch.changed[commit] = []string{}
	}
	sort.Strings(commits)
	if len(commits) == 0 {
		return nil
	}
	result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"},
		Argv: []string{
			"git", "--no-optional-locks", "diff-tree", "--stdin", "--root",
			"--format=%x00GSDCHANGE%x00%H%x00", "--no-renames",
			"--name-only", "-r", "-z",
		},
		Dir: batch.workspace, Stdin: strings.NewReader(strings.Join(commits, "\n") + "\n"),
		Env: gates.SanitizedGitEnv(), MaxOutputBytes: workflowGitBatchOutputLimit,
		WorkspaceRoot: batch.workspace,
	})
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf(
			"git diff-tree historical changed paths failed (exit %d): %s",
			result.ExitCode, strings.TrimSpace(string(result.Stderr)),
		)
	}
	return batch.parseHistoricalChangedPathStream(result.Stdout)
}

func (batch *workflowHistoricalVerificationBatch) parseHistoricalChangedPathStream(
	raw []byte,
) error {
	const marker = "GSDCHANGE"
	records := bytes.Split(raw, []byte{0})
	for i := 0; i < len(records); {
		if len(records[i]) == 0 && i+1 < len(records) &&
			string(records[i+1]) == marker {
			i++
		}
		if i >= len(records) {
			return nil
		}
		if string(records[i]) != marker || i+2 >= len(records) {
			return errors.New("malformed historical diff-tree commit header")
		}
		commit := string(records[i+1])
		if !workflowHex40.MatchString(commit) {
			return errors.New("malformed historical diff-tree commit metadata")
		}
		i += 2
		if i >= len(records) || len(records[i]) != 0 {
			return fmt.Errorf("malformed historical diff-tree separator for %s", commit)
		}
		i++
		for i < len(records) {
			if len(records[i]) == 0 {
				if i+1 >= len(records) {
					return nil
				}
				if string(records[i+1]) == marker {
					break
				}
				return fmt.Errorf("malformed historical diff-tree path for %s", commit)
			}
			rel := string(bytes.TrimPrefix(records[i], []byte{'\n'}))
			if rel == marker || strings.TrimSpace(rel) == "" {
				return fmt.Errorf("malformed historical diff-tree path for %s", commit)
			}
			if _, ok := batch.changed[commit]; !ok {
				return fmt.Errorf("unexpected historical diff-tree commit %s", commit)
			}
			batch.changed[commit] = appendUniqueWorkflowString(batch.changed[commit], rel)
			if err := batch.retainHistoricalMetadata(commit, rel); err != nil {
				return err
			}
			i++
		}
	}
	return nil
}

func appendUniqueWorkflowString(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func workflowComputeOwnedPathsDigestFromTree(
	commit string,
	manifestOwnedPaths []string,
	tree workflowGitTreeSnapshot,
) (string, error) {
	paths := make([]string, 0, len(manifestOwnedPaths))
	for _, raw := range manifestOwnedPaths {
		normalized, err := normalizeWorkflowOwnedPath(raw)
		if err != nil {
			return "", err
		}
		paths = append(paths, normalized)
	}
	paths = uniqueWorkflowStrings(paths)
	sort.Strings(paths)
	projection := make([]map[string]string, 0, len(paths))
	const tombstone = "GSD_OWNED_PATH_TOMBSTONE_V1"
	for _, rel := range paths {
		entry, exists := tree.Entries[rel]
		if !exists {
			projection = append(projection, map[string]string{
				"path": rel, "tombstone": tombstone,
			})
			continue
		}
		if rel != ".gsd/harness-manifest.yaml" {
			projection = append(projection, map[string]string{
				"path": rel, "object_id": entry.OID,
			})
			continue
		}
		raw, ok := tree.blob(rel)
		if !ok {
			return "", fmt.Errorf("historical manifest %s:%s is not a blob", commit, rel)
		}
		scoped, err := workflowScopedManifestProjection(raw, paths, tree)
		if err != nil {
			return "", err
		}
		encoded, _ := json.Marshal(scoped)
		sum := sha256.Sum256(encoded)
		projection = append(projection, map[string]string{
			"path": rel, "sha256": fmt.Sprintf("%x", sum[:]),
		})
	}
	data, _ := json.Marshal(projection)
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum[:]), nil
}

func validateWorkflowCachedTaskEvidence(
	receipt workflowTaskReceipt,
	shipmentID, taskID, headSHA, digest string,
) error {
	switch {
	case receipt.SchemaVersion != "1.0.0":
		return fmt.Errorf("receipt schema_version %q is unsupported", receipt.SchemaVersion)
	case receipt.ShipmentID != shipmentID:
		return fmt.Errorf("receipt shipment_id %q does not match %q", receipt.ShipmentID, shipmentID)
	case receipt.TaskID != taskID:
		return fmt.Errorf("receipt task_id %q does not match %q", receipt.TaskID, taskID)
	case receipt.HeadSHA != headSHA:
		return fmt.Errorf("receipt head_sha %q does not match %q", receipt.HeadSHA, headSHA)
	case receipt.OwnedPathsDigest != digest:
		return fmt.Errorf("receipt owned_paths_digest %q does not match %q", receipt.OwnedPathsDigest, digest)
	case !receipt.Passed:
		return errors.New("receipt did not pass")
	case !receipt.Executed:
		return errors.New("receipt lacks executed test evidence")
	}
	return nil
}

func workflowScopedManifestProjection(
	raw []byte,
	owned []string,
	tree workflowGitTreeSnapshot,
) (map[string]any, error) {
	var root map[string]any
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	ownedSet := stringSet(owned)
	artifacts := []any{}
	if source, ok := root["artifacts"].([]any); ok {
		for _, artifact := range source {
			mapping, ok := artifact.(map[string]any)
			if !ok {
				continue
			}
			rel, _ := mapping["path"].(string)
			if ownedSet[rel] {
				artifacts = append(artifacts, mapping)
			}
		}
	}
	variables := make(map[string]any)
	wanted := make(map[string]bool)
	for _, rel := range owned {
		if !strings.HasSuffix(rel, ".tmpl") {
			continue
		}
		blob, ok := tree.blob(rel)
		if !ok {
			continue
		}
		for _, match := range workflowTemplateVariablePattern.FindAllSubmatch(blob, -1) {
			wanted[string(match[1])] = true
		}
	}
	if source, ok := root["variables_used"].(map[string]any); ok {
		for key, value := range source {
			if wanted[key] {
				variables[key] = value
			}
		}
	}
	return map[string]any{
		"schema_version": root["schema_version"],
		"artifacts":      artifacts,
		"variables_used": variables,
	}, nil
}

func verifyWorkflowSharedFileReceiptLineage(
	ctx context.Context,
	request workflowSharedFileReceiptLineageRequest,
) error {
	if request.Workspace == "" {
		request.Workspace = "."
	}
	if request.Receipt.ShipmentID != request.ShipmentID || request.Receipt.TaskID != request.TaskID {
		return errors.New("receipt shipment or task identity does not match the lineage request")
	}
	owned := workflowUniquePathsPreservingOrder(request.ReceiptOwnedPaths)
	if len(owned) == 0 {
		if request.Batch != nil {
			key := workflowHistoricalKey(
				request.Receipt.HeadSHA, request.TaskID,
			)
			var ok bool
			owned, ok = request.Batch.owned[key]
			if !ok || len(owned) == 0 {
				return errors.New("historical batch is missing receipt owned paths")
			}
		} else {
			var err error
			owned, err = workflowTaskOwnedPathsContext(
				ctx, request.Workspace, request.TaskID, request.Receipt.HeadSHA,
			)
			if err != nil {
				return fmt.Errorf("load historical receipt owned paths: %w", err)
			}
		}
	}
	receiptDigest := ""
	if request.Batch != nil {
		var ok bool
		receiptDigest, ok = request.Batch.digests[workflowHistoricalKey(
			request.Receipt.HeadSHA, request.TaskID,
		)]
		if !ok || receiptDigest == "" {
			return errors.New("historical batch is missing receipt digest")
		}
	}
	if receiptDigest == "" {
		var err error
		receiptDigest, err = computeOwnedPathsDigestContext(
			ctx, request.Workspace, request.Receipt.HeadSHA, owned,
		)
		if err != nil {
			return fmt.Errorf("compute historical receipt owned-path digest: %w", err)
		}
	}
	if request.ReceiptOwnedDigest != "" && request.ReceiptOwnedDigest != receiptDigest {
		return errors.New("historical receipt owned-path digest does not match the supplied owned-path set")
	}
	if request.Receipt.OwnedPathsDigest != receiptDigest {
		return errors.New("task receipt owned_paths_digest does not match its historical head")
	}
	if !request.workflowReceiptHeadIsAncestor(ctx) {
		return errors.New("task receipt head is not an ancestor of the candidate head")
	}
	if request.SkillCEvidenceHead != "" && request.SkillCEvidenceHead != request.Receipt.HeadSHA {
		return errors.New("SkillC evidence head is not bound to the historical receipt head")
	}
	if len(request.SkillCEvidencePaths) > 0 && !equalStrings(request.SkillCEvidencePaths, owned) {
		return errors.New("SkillC evidence paths are not bound to the historical receipt paths")
	}
	if request.Batch != nil {
		if err := validateWorkflowCachedTaskEvidence(
			request.Receipt, request.ShipmentID, request.TaskID,
			request.Receipt.HeadSHA, receiptDigest,
		); err != nil {
			return fmt.Errorf("historical task SkillC receipt: %w", err)
		}
	} else {
		skillC := gates.EvaluateSkillCEvidence(ctx, gates.SkillCEvidenceOptions{
			Workspace: request.Workspace, Mode: gates.ModeTaskPersisted,
			ShipmentID: request.ShipmentID, TaskID: request.TaskID,
			HeadSHA: request.Receipt.HeadSHA, OwnedPaths: owned,
			OwnedPathsDigest: request.Receipt.OwnedPathsDigest,
		})
		if !skillC.Passed {
			return fmt.Errorf("historical task SkillC receipt: %s", strings.Join(skillC.Errors, "; "))
		}
	}
	return verifyWorkflowReceiptPathLineage(ctx, request, owned)
}

func writeWorkflowReviewReceipt(
	ctx context.Context,
	request workflowReviewReceiptWriterRequest,
) error {
	if err := validateWorkflowReviewReceiptRequest(ctx, request); err != nil {
		return err
	}
	receipt, err := ops.ReadReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID)
	if err != nil {
		return fmt.Errorf("load durable review receipt: %w", err)
	}
	for _, commit := range receipt.FixCommits {
		if commit == request.FixCommitSHA {
			return nil
		}
	}
	receipt.FixCommits = append(receipt.FixCommits, request.FixCommitSHA)
	if _, err := ops.WriteReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID, receipt); err != nil {
		return fmt.Errorf("atomically append closure fix commit: %w", err)
	}
	return nil
}

func validateWorkflowReviewReceiptRequest(
	ctx context.Context,
	request workflowReviewReceiptWriterRequest,
) error {
	if request.Workspace == "" {
		request.Workspace = "."
	}
	if !workflowShipmentPattern.MatchString(request.ShipmentID) {
		return errors.New("review receipt shipment_id is invalid")
	}
	if !workflowHex40.MatchString(request.FixCommitSHA) {
		return errors.New("review receipt fix_commit_sha is invalid")
	}
	if request.ClosureSource != "in_branch_close_bundle" {
		return fmt.Errorf("unsupported review receipt closure source %q", request.ClosureSource)
	}
	changed, err := workflowSingleCommitChangedPaths(ctx, request.Workspace, request.FixCommitSHA)
	if err != nil {
		return fmt.Errorf("verify review-fix commit: %w", err)
	}
	if !equalStrings(changed, workflowUniquePathsPreservingOrder(request.ChangedPaths)) {
		return errors.New("review receipt changed paths do not match the committed closure delta")
	}
	owned, err := workflowShipmentHistoricalOwnedPathUnion(
		ctx, request.Workspace, request.ShipmentID, request.FixCommitSHA,
	)
	if err != nil {
		return fmt.Errorf("resolve shipment historical File Budget: %w", err)
	}
	for _, changedPath := range changed {
		if !owned[changedPath] {
			return fmt.Errorf("review-fix commit changes path %s outside the shipment File Budget", changedPath)
		}
	}
	return nil
}

func recordInBranchWorkflowReviewReceipt(
	ctx context.Context,
	workspace, shipmentID, anchorSHA string,
) error {
	changed, err := workflowSingleCommitChangedPaths(ctx, workspace, anchorSHA)
	if err != nil {
		return fmt.Errorf("derive immutable closure delta: %w", err)
	}
	if err := writeWorkflowReviewReceipt(ctx, workflowReviewReceiptWriterRequest{
		Workspace: workspace, ShipmentID: shipmentID, FixCommitSHA: anchorSHA,
		ChangedPaths: changed, ClosureSource: "in_branch_close_bundle",
	}); err != nil {
		return fmt.Errorf("write durable review receipt: %w", err)
	}
	return nil
}

func precheckInBranchWorkflowReviewReceipt(
	ctx context.Context,
	workspace, shipmentID, anchorSHA string,
) (string, error) {
	currentHead, err := workflowResolveCommit(ctx, workspace, "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve pre-close HEAD: %w", err)
	}
	if !workflowReceiptHeadIsAncestor(ctx, workspace, anchorSHA, currentHead) {
		return "", errors.New("immutable code anchor is not an ancestor of the pre-close HEAD")
	}
	anchorPaths, err := workflowSingleCommitChangedPaths(ctx, workspace, anchorSHA)
	if err != nil {
		return "", fmt.Errorf("derive immutable code delta: %w", err)
	}
	request := workflowReviewReceiptWriterRequest{
		Workspace: workspace, ShipmentID: shipmentID, FixCommitSHA: anchorSHA,
		ChangedPaths: anchorPaths, ClosureSource: "in_branch_close_bundle",
	}
	if err := validateWorkflowReviewReceiptRequest(ctx, request); err != nil {
		return "", err
	}
	carryForwardPaths, err := workflowCommittedChangedPaths(ctx, workspace, anchorSHA, currentHead)
	if err != nil {
		return "", fmt.Errorf("derive post-anchor carry-forward delta: %w", err)
	}
	roots, err := ops.ResolveReviewProseRoots(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve carry-forward prose roots: %w", err)
	}
	backlog, backlogErr := backlogroot.Resolve(workspace, nil)
	relBacklog := ""
	if backlogErr == nil {
		relBacklog, err = filepath.Rel(workspace, backlog)
		if err != nil {
			return "", fmt.Errorf("resolve relative carry-forward backlog root: %w", err)
		}
		relBacklog = filepath.ToSlash(relBacklog)
	}
	for _, rel := range carryForwardPaths {
		mode, err := workflowWorkingTreePathModeContext(ctx, workspace, rel)
		if err != nil {
			return "", fmt.Errorf("resolve post-anchor path %s: %w", rel, err)
		}
		if isWorkflowPureProsePath(roots, rel, mode) {
			continue
		}
		if relBacklog != "" &&
			(rel == path.Join(relBacklog, "stash.jsonl") ||
				rel == path.Join(relBacklog, "archive", "stash.jsonl")) {
			continue
		}
		return "", fmt.Errorf(
			"post-anchor carry-forward path %s is not validated documentation or flake disposition",
			rel,
		)
	}
	return currentHead, nil
}

type workflowPrePRReceipt struct {
	SchemaVersion         string                          `json:"schema_version"`
	ShipmentID            string                          `json:"shipment_id"`
	HeadSHA               string                          `json:"head_sha"`
	CandidateTree         string                          `json:"candidate_tree_sha"`
	CodeTreeDigest        string                          `json:"code_tree_digest,omitempty"`
	MergeBaseSHA          string                          `json:"merge_base_sha,omitempty"`
	CanonicalRunner       string                          `json:"canonical_runner"`
	LinuxCIMode           string                          `json:"linux_ci_mode,omitempty"`
	LinuxCIStatus         string                          `json:"linux_ci_status,omitempty"`
	SkippedRubber         bool                            `json:"skipped_rubber_duck_check,omitempty"`
	OSArchToolFingerprint string                          `json:"os_arch_tool_fingerprint,omitempty"`
	TaskIDs               []string                        `json:"task_ids"`
	Passed                bool                            `json:"passed"`
	CreatedAtUTC          string                          `json:"created_at_utc"`
	ShaperTokensSaved     int                             `json:"shaper_tokens_saved,omitempty"`
	ToonTokensSaved       int                             `json:"toon_tokens_saved,omitempty"`
	ZeroEdgeRecoveries    []workflowZeroEdgeFlakeRecovery `json:"zero_edge_flake_recoveries,omitempty"`
	DeferredStashID       string                          `json:"deferred_flake_stash_id,omitempty"`
	DeferredStashLineSHA  string                          `json:"deferred_flake_stash_line_sha256,omitempty"`
	DeferredStashFeature  string                          `json:"deferred_flake_stash_feature_id,omitempty"`
	ResidualRiskCitation  string                          `json:"residual_risk_citation,omitempty"`
	HostGoTestFlags       []string                        `json:"host_go_test_flags,omitempty"`
}

type workflowPrePRReuseIdentity struct {
	ShipmentID            string
	CandidateHeadSHA      string
	CandidateTreeSHA      string
	CodeTreeDigest        string
	MergeBaseSHA          string
	CanonicalRunner       string
	LinuxCIMode           string
	LinuxCIStatus         string
	SkippedRubber         bool
	OSArchToolFingerprint string
}

type workflowOptions struct {
	workspace       string
	shipment        string
	task            string
	head            string
	sessionID       string
	baseline        string
	ownedCSV        string
	baseRef         string
	baseRefProvided bool
	sinceRef        string
	runner          string
	verdict         string
	operatorReason  string
	format          string
	json            bool
	skipRubber      bool
	runnerProvided  bool
	p0              int
	p1              int
	linuxCI         bool
	linuxCIFull     bool
	noLinuxCI       bool
	requireLinux    bool
	timeout         time.Duration
}

// WorkflowUsage is the gsd workflow command help text.
const WorkflowUsage = `gsd workflow — task-bound completion and pre-PR composites

Usage:
  gsd workflow task-finish --shipment <id> --task <task> [--head <commit>|HEAD] [--session-id <id>]
    [--baseline <leaf-snapshot> --owned <csv>] [--base <ref>] [--since <ref>] [--runner <command>]
    [--workspace <path>] [--json|--format toon|json|text]
  gsd workflow rubber-duck-receipt --shipment <id> --task <task> --head <40-hex-commit>
    --verdict PASS|FAIL [--p0 <n>] [--p1 <n>] [--session-id <id>] [--workspace <path>]
  gsd workflow pre-pr --shipment <id> [--runner <command>] [--skip-rubber-duck-check --operator-reason <reason>]
    [--linux-ci|--linux-ci-full|--no-linux-ci] [--require-linux-runtime]
    [--timeout <duration>]
    [--session-id <id>] [--workspace <path>] [--json|--format toon|json|text]
`

func runWorkflow(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || hasHelpFlag(args) {
		write(stdout, WorkflowUsage)
		return 0
	}
	sub := args[0]
	switch sub {
	case "task-finish":
		return runWorkflowTaskFinish(args[1:], stdout, stderr)
	case "rubber-duck-receipt":
		return runWorkflowRubberDuckReceipt(args[1:], stdout, stderr)
	case "pre-pr":
		return runWorkflowPrePR(args[1:], stdout, stderr)
	default:
		writef(stderr, "Unknown workflow subcommand: %s\n", sub)
		write(stderr, WorkflowUsage)
		return 2
	}
}

func parseWorkflowArgs(args []string, allowedBool map[string]bool) (workflowOptions, map[string]bool, error) {
	opts := workflowOptions{
		workspace: ".", baseRef: "main", runner: "go test ./...", format: "text",
		timeout: defaultWorkflowPrePRTimeout,
	}
	seen := map[string]bool{}
	values := map[string]string{}
	bools := map[string]bool{}
	valueFlags := map[string]bool{
		"--workspace": true, "-w": true, "--shipment": true, "--task": true, "--head": true,
		"--session-id": true, "--baseline": true, "--owned": true, "--base": true,
		"--since": true, "--runner": true, "--verdict": true, "--operator-reason": true,
		"--format": true, "--p0": true, "--p1": true, "--timeout": true,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--timeout=") {
			if seen["--timeout"] {
				return opts, nil, errors.New("duplicate workflow argument: --timeout")
			}
			seen["--timeout"] = true
			value := strings.TrimPrefix(arg, "--timeout=")
			if value == "" {
				return opts, nil, errors.New("--timeout requires a non-empty duration")
			}
			values["--timeout"] = value
			continue
		}
		if strings.HasPrefix(arg, "--format=") {
			if seen["--format"] {
				return opts, nil, errors.New("duplicate workflow argument: --format")
			}
			seen["--format"] = true
			values["--format"] = strings.TrimPrefix(arg, "--format=")
			continue
		}
		if valueFlags[arg] {
			if seen[arg] {
				return opts, nil, fmt.Errorf("duplicate workflow argument: %s", arg)
			}
			seen[arg] = true
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("missing value for %s", arg)
			}
			i++
			value := args[i]
			if valueFlags[value] || value == "--json" || allowedBool[value] || strings.HasPrefix(value, "--") {
				return opts, nil, fmt.Errorf("missing value for %s", arg)
			}
			key := arg
			if arg == "-w" {
				key = "--workspace"
			}
			values[key] = value
			continue
		}
		if arg == "--json" {
			if opts.json {
				return opts, nil, fmt.Errorf("duplicate workflow argument: --json")
			}
			opts.json = true
			opts.format = "json"
			continue
		}
		if allowedBool[arg] {
			if bools[arg] {
				return opts, nil, fmt.Errorf("duplicate workflow argument: %s", arg)
			}
			bools[arg] = true
			continue
		}
		return opts, nil, fmt.Errorf("unknown workflow argument: %s", arg)
	}
	opts.workspace = values["--workspace"]
	if opts.workspace == "" {
		opts.workspace = "."
	}
	opts.shipment = values["--shipment"]
	opts.task = values["--task"]
	opts.head = values["--head"]
	opts.sessionID = values["--session-id"]
	opts.baseline = values["--baseline"]
	opts.ownedCSV = values["--owned"]
	if values["--base"] != "" {
		opts.baseRef = values["--base"]
		opts.baseRefProvided = true
	}
	opts.sinceRef = values["--since"]
	if values["--runner"] != "" {
		opts.runner = values["--runner"]
		opts.runnerProvided = true
	}
	opts.verdict = values["--verdict"]
	opts.operatorReason = values["--operator-reason"]
	if values["--format"] != "" {
		opts.format = strings.ToLower(values["--format"])
	}
	if opts.json && values["--format"] != "" && opts.format != "json" {
		return opts, nil, errors.New("--json cannot be combined with a non-json --format")
	}
	switch opts.format {
	case "toon", "json", "text":
	default:
		return opts, nil, fmt.Errorf("--format must be toon, json, or text (got %q)", opts.format)
	}
	for flag, dest := range map[string]*int{"--p0": &opts.p0, "--p1": &opts.p1} {
		if raw := values[flag]; raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return opts, nil, fmt.Errorf("%s must be a non-negative integer", flag)
			}
			*dest = n
		}
	}
	if raw := values["--timeout"]; raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil {
			return opts, nil, fmt.Errorf("--timeout must be a valid duration: %w", err)
		}
		if timeout <= 0 {
			return opts, nil, errors.New("--timeout must be greater than zero")
		}
		opts.timeout = timeout
	}
	return opts, bools, nil
}

func runWorkflowTaskFinish(args []string, stdout, stderr io.Writer) (exitCode int) {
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
	head, err := workflowResolveCommit(ctx, opts.workspace, opts.head)
	if err != nil {
		writef(stderr, "resolve --head: %v\n", err)
		return 2
	}
	currentHead, err := workflowResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		writef(stderr, "resolve current HEAD: %v\n", err)
		return 2
	}
	if head != currentHead {
		writeln(stderr, "task-finish --head must resolve to the current HEAD")
		return 2
	}
	currentOwned, err := workflowTaskOwnedPaths(opts.workspace, opts.task, head)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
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
		authoritativeOwned, ownedErr := workflowTaskOwnedPaths(opts.workspace, opts.task, snapshot.HeadSHA)
		if ownedErr != nil {
			writef(stderr, "load authoritative File Budget: %v\n", ownedErr)
			return 2
		}
		if !equalStrings(authoritativeOwned, currentOwned) {
			return workflowFailure(stderr, "workflow task-finish", "the task File Budget changed after leaf dispatch; revoke the self-expanding commit")
		}
		owned = authoritativeOwned
		changeBase = snapshot.HeadSHA
		if opts.ownedCSV == "" || !equalStrings(splitWorkflowCSV(opts.ownedCSV), authoritativeOwned) {
			return workflowFailure(stderr, "workflow task-finish", fmt.Sprintf("--owned must exactly match the pre-dispatch task File Budget: %s", strings.Join(authoritativeOwned, ",")))
		}
	}
	if changeBase == "" {
		since := strings.TrimSpace(opts.sinceRef)
		if since == "" {
			since = head + "^"
		}
		changeBase, err = workflowResolveCommit(ctx, opts.workspace, since)
		if err != nil {
			writef(stderr, "resolve change boundary for task-finish: %v\n", err)
			return 2
		}
		boundaryOwned, ownedErr := workflowTaskOwnedPaths(opts.workspace, opts.task, changeBase)
		if ownedErr != nil {
			writef(stderr, "load authoritative File Budget at change boundary: %v\n", ownedErr)
			return 2
		}
		if !equalStrings(boundaryOwned, currentOwned) {
			return workflowFailure(stderr, "workflow task-finish", "the task File Budget changed after the trusted change boundary; revoke the self-expanding commit")
		}
		owned = boundaryOwned
		if opts.ownedCSV != "" && !equalStrings(splitWorkflowCSV(opts.ownedCSV), boundaryOwned) {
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
		var leafOut, leafErr strings.Builder
		leafArgs := []string{
			"gate", "leaf-diff", "--workspace", opts.workspace, "--verify", opts.baseline,
			"--allowed-paths", strings.Join(owned, ","), "--head", head, "--json",
		}
		if rc := Run(leafArgs, &leafOut, &leafErr); rc != 0 {
			writef(stderr, "leaf-diff verification failed: %s%s\n", leafErr.String(), leafOut.String())
			return rc
		}
	}
	digest, err := computeOwnedPathsDigest(opts.workspace, head, owned)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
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
	runnerArgv, err := parseWorkflowRunner(opts.runner)
	if err != nil {
		writef(stderr, "invalid --runner: %v\n", err)
		return 2
	}
	run, err := testgraph.RunSelectiveSinceContext(ctx, opts.workspace, opts.shipment, opts.baseRef, opts.sinceRef, nil, false, opts.runner)
	if err != nil {
		writef(stderr, "selective tests: %v\n", err)
		return 2
	}
	if !run.Executed {
		result, execErr := ops.ExecFixedArgv(ctx, ops.ExecSpec{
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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	receipt := workflowTaskReceipt{
		SchemaVersion: "1.0.0", ShipmentID: opts.shipment, TaskID: opts.task, HeadSHA: head,
		OwnedPathsDigest: digest, DocsOnly: docsOnly, Passed: true, Executed: run.Executed,
		CreatedAtUTC: now, Runner: opts.runner, ShaperTokensSaved: shaperSaved,
	}
	digestPayload := map[string]any{
		"schema_version":     "1.0.0",
		"shipment_id":        opts.shipment,
		"task_id":            opts.task,
		"head_sha":           head,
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
		"passed": true, "task_id": opts.task, "head_sha": head, "owned_paths_digest": digest,
		"docs_only": docsOnly, "tests_executed": run.Executed, "output": shaped,
	}
	return emitWorkflowValue(payload, opts.format, stdout, stderr)
}

func workflowArgsContainTimeout(args []string) bool {
	return slices.Contains(args, "--timeout") ||
		slices.ContainsFunc(args, func(arg string) bool {
			return strings.HasPrefix(arg, "--timeout=")
		})
}

func runWorkflowRubberDuckReceipt(args []string, stdout, stderr io.Writer) int {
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
	owned, err := workflowTaskOwnedPaths(opts.workspace, opts.task, opts.head)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	digest, err := computeOwnedPathsDigest(opts.workspace, opts.head, owned)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	receipt := workflowRubberDuckReceipt{
		SchemaVersion: "1.0.0", ShipmentID: opts.shipment, TaskID: opts.task, HeadSHA: opts.head,
		OwnedPathsDigest: digest, Verdict: opts.verdict, P0: opts.p0, P1: opts.p1,
		CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
	}
	rel := filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", opts.task+".json")
	if err := writeWorkflowJSON(opts.workspace, rel, receipt); err != nil {
		writef(stderr, "write rubber-duck receipt: %v\n", err)
		return 2
	}
	return emitWorkflowValue(receipt, opts.format, stdout, stderr)
}

func runWorkflowPrePR(args []string, stdout, stderr io.Writer) (exitCode int) {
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
	head, err := workflowResolveCommit(ctx, opts.workspace, "HEAD")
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
		if err := appendWorkflowJSONL(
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
			return emitWorkflowValue(map[string]any{
				"passed":                           true,
				"status":                           "PRE_PR_RECEIPT_REUSED",
				"shipment_id":                      opts.shipment,
				"head_sha":                         head,
				"candidate_tree_sha":               finalTree,
				"code_tree_digest":                 codeTreeDigest,
				"linux_ci_status":                  reusableReceipt.LinuxCIStatus,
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
	finalHead, err := workflowResolveCommit(ctx, opts.workspace, "HEAD")
	if err != nil {
		writef(stderr, "re-resolve candidate HEAD: %v\n", err)
		return 2
	}
	if finalHead != head {
		writeln(stderr, "candidate HEAD changed while pre-PR verification was running")
		return 2
	}
	_, recoveries := flakeSession.values()
	var deferredCapture workflowDeferredFlakeCaptureResult
	if len(recoveries) > 0 {
		allLanesComplete := !linuxCI || linuxStatus == preprci.IsolatedLinuxExecutedPass
		if !allLanesComplete {
			return workflowFailure(stderr, "deferred flake capture", "all host and WSL lanes must pass before capture")
		}
		featureID, featureErr := workflowShipmentFeatureID(opts.workspace, opts.shipment)
		if featureErr != nil {
			return workflowFailure(stderr, "deferred flake capture", featureErr.Error())
		}
		deferredCapture, err = captureWorkflowDeferredFlake(ctx, workflowDeferredFlakeCaptureRequest{
			Workspace:        opts.workspace,
			ShipmentID:       opts.shipment,
			FeatureID:        featureID,
			TaskIDs:          taskIDs,
			PRNumber:         "N/A",
			ReviewThreadID:   "N/A",
			Head:             head,
			MergeBase:        mergeBase,
			AllLanesComplete: true,
			Recoveries:       recoveries,
		})
		if err != nil {
			return workflowFailure(stderr, "deferred flake capture", err.Error())
		}
		for i := range recoveries {
			recoveries[i].StashID = deferredCapture.StashID
			recoveries[i].ResidualRiskCitation = deferredCapture.ResidualRiskCitation
			bounded, boundErr := workflowBoundRecoveryTelemetry(recoveries[i])
			if boundErr != nil {
				return workflowFailure(stderr, "deferred flake capture", boundErr.Error())
			}
			recoveries[i] = bounded
		}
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
		CodeTreeDigest: codeTreeDigest, MergeBaseSHA: mergeBase,
		CanonicalRunner: identity.CanonicalRunner, LinuxCIMode: linuxMode,
		LinuxCIStatus: linuxStatus, SkippedRubber: opts.skipRubber,
		OSArchToolFingerprint: identity.OSArchToolFingerprint, TaskIDs: taskIDs,
		Passed: true, CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		ShaperTokensSaved: shaperSaved, ZeroEdgeRecoveries: recoveries,
		DeferredStashID:      deferredCapture.StashID,
		DeferredStashLineSHA: deferredCapture.StashLineSHA256,
		DeferredStashFeature: deferredCapture.FeatureID,
		ResidualRiskCitation: deferredCapture.ResidualRiskCitation,
		HostGoTestFlags:      hostGoTestFlags,
	}
	receipt.ToonTokensSaved = workflowTOONSavings(receipt)
	if err := writeWorkflowJSON(opts.workspace, filepath.Join(".gsd", "runtime", "receipts", "pre-pr", opts.shipment+".json"), receipt); err != nil {
		writef(stderr, "write pre-PR receipt: %v\n", err)
		return 2
	}
	return emitWorkflowValue(map[string]any{
		"passed": true, "shipment_id": opts.shipment, "head_sha": head, "candidate_tree_sha": tree,
		"code_tree_digest": codeTreeDigest, "linux_ci_status": linuxStatus,
		"canonical_runner":                 identity.CanonicalRunner,
		"os_arch_tool_fingerprint":         identity.OSArchToolFingerprint,
		"output":                           shaped,
		"zero_edge_flake_recoveries":       recoveries,
		"deferred_flake_stash_id":          deferredCapture.StashID,
		"deferred_flake_stash_line_sha256": deferredCapture.StashLineSHA256,
		"deferred_flake_stash_feature_id":  deferredCapture.FeatureID,
		"residual_risk_citation":           deferredCapture.ResidualRiskCitation,
		"host_go_test_flags":               hostGoTestFlags,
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

type workflowPrePRSelectiveWiringOptions struct {
	Workspace    string
	MergeBase    string
	Head         string
	ChangedPaths []string
	RunnerArgv   []string
	HostRunner   preprci.GuestRunner
	GuestRunner  preprci.GuestRunner
	Target       preprci.AdapterTarget
	Request      preprci.CheckRequest
	HostFlags    []string
	GuestFlags   []string
}

type workflowPrePRSelectiveWiringResult struct {
	Partition preprci.CheckRequest
	Impact    ops.ImpactNeighborhood
}

type workflowZeroEdgeFlakeLane struct {
	Name             string
	Runner           preprci.GuestRunner
	Target           preprci.AdapterTarget
	CheckRequest     preprci.CheckRequest
	Flags            []string
	SerializedDaemon bool
}

type workflowZeroEdgeFlakeRetryRequest struct {
	Marker           string
	Workspace        string
	MergeBase        string
	Head             string
	FailedPackage    string
	FailureSummary   preprci.GoTestFailureSummary
	FailureExcerpt   []byte
	ZeroEdgePackages []string
	ZeroDiffPackages []string
	Lane             workflowZeroEdgeFlakeLane
}

type workflowZeroEdgeFlakeRecovery struct {
	Event                string `json:"event"`
	Lane                 string `json:"lane"`
	Package              string `json:"package"`
	RedactedExcerpt      string `json:"redacted_excerpt,omitempty"`
	StashID              string `json:"stash_id,omitempty"`
	ResidualRiskCitation string `json:"residual_risk_citation,omitempty"`
}

type workflowZeroEdgeFlakeRetryResult struct {
	Recovered bool
	Telemetry workflowZeroEdgeFlakeRecovery
}

type workflowBoundedCauseError struct {
	message string
	cause   error
}

func (e *workflowBoundedCauseError) Error() string {
	return e.message
}

func (e *workflowBoundedCauseError) Unwrap() error {
	return e.cause
}

func runWorkflowZeroEdgeFlakeRetry(
	ctx context.Context,
	request workflowZeroEdgeFlakeRetryRequest,
) (workflowZeroEdgeFlakeRetryResult, error) {
	request.FailedPackage = strings.TrimSpace(request.FailedPackage)
	if err := validateWorkflowZeroEdgeFlakeRetry(request); err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, err
	}
	retrySummary, err := preprci.RunIsolatedPackageRetry(
		ctx,
		request.Lane.Runner,
		request.Lane.Target,
		request.Lane.CheckRequest,
		request.FailedPackage,
		request.Lane.Flags,
		request.Lane.SerializedDaemon,
	)
	if err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, errors.Join(
			workflowBoundedWrappedError("isolated zero-edge retry failed", err),
			workflowGoTestSummaryError("retry failure diagnostics", retrySummary),
		)
	}
	if retrySummary.HasDataRace || retrySummary.HasBuildOrTimeoutError || len(retrySummary.FailedPackages) != 0 {
		return workflowZeroEdgeFlakeRetryResult{}, workflowGoTestSummaryError(
			"isolated zero-edge retry remained unhealthy",
			retrySummary,
		)
	}
	telemetry, err := workflowBoundRecoveryTelemetry(workflowZeroEdgeFlakeRecovery{
		Event:           "ZERO_EDGE_FLAKE_RECOVERED",
		Lane:            request.Lane.Name,
		Package:         request.FailedPackage,
		RedactedExcerpt: workflowBoundedRecoveryExcerpt(request.FailureExcerpt),
	})
	if err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, err
	}
	return workflowZeroEdgeFlakeRetryResult{
		Recovered: true,
		Telemetry: telemetry,
	}, nil
}

func validateWorkflowZeroEdgeFlakeRetry(request workflowZeroEdgeFlakeRetryRequest) error {
	if request.Lane.Runner == nil {
		return errors.New("zero-edge flake retry requires a runner")
	}
	if request.FailureSummary.HasDataRace {
		return errors.New("data-race failure is not retryable")
	}
	if request.FailureSummary.HasBuildOrTimeoutError {
		return errors.New("build or timeout failure is not retryable")
	}
	failed := workflowUniquePathsPreservingOrder(request.FailureSummary.FailedPackages)
	if len(failed) != 1 {
		return fmt.Errorf(
			"isolated zero-edge retry requires exactly one failed package, got %d",
			len(failed),
		)
	}
	request.FailedPackage = strings.TrimSpace(request.FailedPackage)
	if request.FailedPackage == "" || request.FailedPackage != failed[0] {
		return errors.New("structured failed package does not match the retry package")
	}
	if !workflowGoPackagePath.MatchString(request.FailedPackage) {
		return fmt.Errorf(
			"invalid Go package path %q",
			request.FailedPackage,
		)
	}
	if !workflowPackageInSet(request.Workspace, request.FailedPackage, request.ZeroEdgePackages) {
		return errors.New("failed package is not zero-edge")
	}
	if !workflowPackageInSet(request.Workspace, request.FailedPackage, request.ZeroDiffPackages) {
		return errors.New("failed package has a source diff")
	}
	return nil
}

type workflowDeferredFlakeCaptureRequest struct {
	Marker           string
	Workspace        string
	ShipmentID       string
	FeatureID        string
	TaskIDs          []string
	PRNumber         string
	ReviewThreadID   string
	Head             string
	MergeBase        string
	AllLanesComplete bool
	Recoveries       []workflowZeroEdgeFlakeRecovery
	ResolveBacklogit func(string) (shipmentclose.ResolvedBinary, error)
	ExecuteBacklogit func(context.Context, ops.ExecSpec) (ops.ExecResult, error)
}

type workflowDeferredFlakeCaptureResult struct {
	StashID              string
	StashLineSHA256      string
	FeatureID            string
	ResidualRiskCitation string
}

type workflowZeroEdgeFlakeSession struct {
	mu         sync.Mutex
	zeroDiff   []string
	recoveries []workflowZeroEdgeFlakeRecovery
}

type workflowZeroEdgeFlakeSessionKey struct{}

func workflowWithZeroEdgeFlakeSession(
	ctx context.Context,
	zeroDiff []string,
) (context.Context, *workflowZeroEdgeFlakeSession) {
	session := &workflowZeroEdgeFlakeSession{
		zeroDiff: append([]string(nil), zeroDiff...),
	}
	return context.WithValue(ctx, workflowZeroEdgeFlakeSessionKey{}, session), session
}

func workflowZeroEdgeFlakeSessionFromContext(ctx context.Context) *workflowZeroEdgeFlakeSession {
	session, _ := ctx.Value(workflowZeroEdgeFlakeSessionKey{}).(*workflowZeroEdgeFlakeSession)
	return session
}

func (s *workflowZeroEdgeFlakeSession) record(recovery workflowZeroEdgeFlakeRecovery) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recoveries = append(s.recoveries, recovery)
}

func (s *workflowZeroEdgeFlakeSession) values() ([]string, []workflowZeroEdgeFlakeRecovery) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.zeroDiff...), append([]workflowZeroEdgeFlakeRecovery(nil), s.recoveries...)
}

func captureWorkflowDeferredFlake(
	ctx context.Context,
	request workflowDeferredFlakeCaptureRequest,
) (workflowDeferredFlakeCaptureResult, error) {
	if !request.AllLanesComplete {
		return workflowDeferredFlakeCaptureResult{}, errors.New("deferred flake capture requires all test lanes to complete")
	}
	if len(request.Recoveries) == 0 {
		return workflowDeferredFlakeCaptureResult{}, nil
	}
	for i, recovery := range request.Recoveries {
		if recovery.Event != "ZERO_EDGE_FLAKE_RECOVERED" ||
			!workflowGoPackagePath.MatchString(recovery.Package) {
			return workflowDeferredFlakeCaptureResult{}, errors.New("invalid deferred flake recovery record")
		}
		bounded, err := workflowBoundRecoveryTelemetry(recovery)
		if err != nil {
			return workflowDeferredFlakeCaptureResult{}, err
		}
		request.Recoveries[i] = bounded
	}
	if request.Workspace == "" {
		return workflowDeferredFlakeCaptureResult{}, errors.New("deferred flake capture requires a workspace")
	}
	workspace, err := filepath.Abs(request.Workspace)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("resolve deferred flake workspace: %w", err)
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("resolve deferred flake workspace: %w", err)
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return workflowDeferredFlakeCaptureResult{}, errors.New("deferred flake workspace is not a directory")
	}
	request.Workspace = filepath.Clean(workspace)
	if strings.TrimSpace(request.FeatureID) == "" {
		return workflowDeferredFlakeCaptureResult{}, errors.New("deferred flake capture requires a feature source ref")
	}
	taskIDs := workflowUniquePathsPreservingOrder(request.TaskIDs)
	if len(taskIDs) == 0 {
		return workflowDeferredFlakeCaptureResult{}, errors.New("deferred flake capture requires at least one task source ref")
	}
	request.TaskIDs = taskIDs
	resolver := request.ResolveBacklogit
	backlogName := ".backlogit"
	if resolver == nil {
		backlog, err := backlogroot.Resolve(request.Workspace, nil)
		if err != nil {
			return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("resolve backlog root for flake capture: %w", err)
		}
		backlogName = filepath.Base(backlog)
		resolver = workflowResolveBacklogitForDeferredCapture
	}
	resolved, err := resolver(request.Workspace)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("resolve backlogit for flake capture: %w", err)
	}
	if resolved.Path == "" {
		return workflowDeferredFlakeCaptureResult{}, errors.New("resolved backlogit path is empty")
	}
	pinnedPath, cleanupPinned, err := workflowPinBacklogitForDeferredCapture(request.Workspace, resolved)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, err
	}
	defer func() { _ = cleanupPinned() }()
	text := workflowDeferredFlakeCaptureText(request)
	execFn := request.ExecuteBacklogit
	if execFn == nil {
		execFn = ops.ExecFixedArgv
	}
	env := append(gates.SanitizedGitEnv(), backlogroot.OverrideEnv+"="+backlogName)
	result, execErr := execFn(ctx, ops.ExecSpec{
		Allowlist:      []string{pinnedPath},
		Argv:           []string{pinnedPath, "--no-update-check", "--jsonrpc", "--cwd", request.Workspace, "stash", "add", "--", text},
		Dir:            request.Workspace,
		Env:            env,
		MaxOutputBytes: 2 << 10,
		WorkspaceRoot:  request.Workspace,
	})
	cleanupErr := cleanupPinned()
	if execErr != nil {
		if cleanupErr != nil {
			return workflowDeferredFlakeCaptureResult{}, fmt.Errorf(
				"capture deferred flake: %v (cleanup pinned backlogit: %w)", execErr, cleanupErr,
			)
		}
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("capture deferred flake: %w", execErr)
	}
	if cleanupErr != nil {
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf("cleanup pinned backlogit: %w", cleanupErr)
	}
	if result.ExitCode != 0 {
		return workflowDeferredFlakeCaptureResult{}, fmt.Errorf(
			"capture deferred flake exited %d: %s",
			result.ExitCode,
			preprci.RedactOutput(result.Stderr),
		)
	}
	stashID, err := workflowParseStashID(result.Stdout)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, err
	}
	stashLineSHA, err := workflowLocalDeferredStashLineDigest(
		request.Workspace, backlogName, stashID,
	)
	if err != nil {
		return workflowDeferredFlakeCaptureResult{}, err
	}
	return workflowDeferredFlakeCaptureResult{
		StashID:         stashID,
		StashLineSHA256: stashLineSHA,
		FeatureID:       request.FeatureID,
		ResidualRiskCitation: fmt.Sprintf(
			"P-021 C3 residual risk: zero-edge flake recoveries were deferred to stash %s for Stage deliberation",
			stashID,
		),
	}, nil
}

func workflowPackageInSet(workspace, pkg string, values []string) bool {
	modulePath := workflowGoModulePath(workspace)
	pkg = strings.TrimSpace(pkg)
	pkg = workflowCanonicalGoPackage(modulePath, pkg)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == pkg || workflowCanonicalGoPackage(modulePath, value) == pkg {
			return true
		}
	}
	return false
}

func workflowBoundedWrappedError(context string, err error) error {
	detail := workflowBoundedRecoveryExcerpt([]byte(err.Error()))
	return &workflowBoundedCauseError{
		message: workflowBoundedRecoveryExcerpt([]byte(context + ": " + detail)),
		cause:   err,
	}
}

func workflowGoTestSummaryError(
	context string,
	summary preprci.GoTestFailureSummary,
) error {
	packages := strings.Join(summary.FailedPackages, ", ")
	tests := strings.Join(summary.FailedTests, ", ")
	if packages == "" {
		packages = "<none>"
	}
	if tests == "" {
		tests = "<none>"
	}
	outputPackages := make([]string, 0, len(summary.FailedPackageOutput))
	for pkg := range summary.FailedPackageOutput {
		outputPackages = append(outputPackages, pkg)
	}
	sort.Strings(outputPackages)
	var output strings.Builder
	for _, pkg := range outputPackages {
		if output.Len() > 0 {
			output.WriteByte('\n')
		}
		output.WriteString(pkg)
		output.WriteString(": ")
		output.WriteString(summary.FailedPackageOutput[pkg])
	}
	return errors.New(workflowBoundedRecoveryExcerpt([]byte(fmt.Sprintf(
		"%s; failed packages: %s; failed tests: %s; failed package output: %s",
		context,
		packages,
		tests,
		output.String(),
	))))
}

func workflowBoundedRecoveryExcerpt(raw []byte) string {
	const maxBytes = 1536
	redacted := strings.ToValidUTF8(preprci.RedactOutput(raw), "\uFFFD")
	return truncateWorkflowUTF8(redacted, maxBytes)
}

func workflowBoundRecoveryTelemetry(
	recovery workflowZeroEdgeFlakeRecovery,
) (workflowZeroEdgeFlakeRecovery, error) {
	const maxBytes = 2 << 10
	recovery.RedactedExcerpt = strings.ToValidUTF8(
		preprci.RedactOutput([]byte(recovery.RedactedExcerpt)),
		"\uFFFD",
	)
	for {
		serialized, err := json.Marshal(recovery)
		if err != nil {
			return workflowZeroEdgeFlakeRecovery{}, fmt.Errorf("serialize zero-edge recovery telemetry: %w", err)
		}
		if len(serialized) <= maxBytes {
			return recovery, nil
		}
		overflow := len(serialized) - maxBytes
		if recovery.RedactedExcerpt == "" {
			return workflowZeroEdgeFlakeRecovery{}, fmt.Errorf(
				"zero-edge recovery telemetry exceeds %d bytes without an excerpt",
				maxBytes,
			)
		}
		next := len(recovery.RedactedExcerpt) - overflow - 1
		if next < 0 {
			next = 0
		}
		recovery.RedactedExcerpt = truncateWorkflowUTF8(recovery.RedactedExcerpt, next)
	}
}

func workflowResolveBacklogitForDeferredCapture(
	workspace string,
) (shipmentclose.ResolvedBinary, error) {
	exeName := "backlogit.exe"
	if runtime.GOOS != "windows" {
		exeName = "backlogit"
	}
	var candidate string
	if configured := strings.TrimSpace(os.Getenv("GSD_BACKLOGIT_BIN")); configured != "" {
		if filepath.IsAbs(configured) {
			candidate = configured
		} else {
			candidate = configured
		}
	} else {
		candidate = filepath.Join(".bin", exeName)
	}
	raw, resolvedPath, err := workflowReadContainedBacklogitCandidate(workspace, candidate)
	if err != nil {
		return shipmentclose.ResolvedBinary{}, fmt.Errorf(
			"resolve workspace backlogit candidate: %w", err,
		)
	}
	sum := sha256.Sum256(raw)
	return shipmentclose.ResolvedBinary{
		Path:   resolvedPath,
		SHA256: fmt.Sprintf("%x", sum[:]),
	}, nil
}

func workflowReadContainedBacklogitCandidate(
	workspace, candidate string,
) ([]byte, string, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, "", fmt.Errorf("resolve workspace: %w", err)
	}
	workspaceAbs, err = filepath.EvalSymlinks(workspaceAbs)
	if err != nil {
		return nil, "", fmt.Errorf("resolve workspace target: %w", err)
	}
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(workspaceAbs, candidate)
	}
	candidate = filepath.Clean(candidate)
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("resolve backlogit target: %w", err)
	}
	rel, err := filepath.Rel(workspaceAbs, resolvedCandidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, "", errors.New("backlogit candidate escapes the workspace")
	}
	before, err := os.Lstat(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("inspect backlogit candidate: %w", err)
	}
	if before.Mode()&os.ModeSymlink != 0 || !before.Mode().IsRegular() {
		return nil, "", errors.New("backlogit candidate is not a regular non-link file")
	}
	file, err := os.Open(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("open backlogit candidate: %w", err)
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("inspect opened backlogit candidate: %w", err)
	}
	after, err := os.Lstat(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("reinspect backlogit candidate: %w", err)
	}
	if !opened.Mode().IsRegular() || !after.Mode().IsRegular() ||
		after.Mode()&os.ModeSymlink != 0 ||
		!os.SameFile(before, opened) || !os.SameFile(after, opened) {
		return nil, "", errors.New("backlogit candidate changed while it was opened")
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, "", fmt.Errorf("read backlogit candidate: %w", err)
	}
	return raw, candidate, nil
}

func workflowPinBacklogitForDeferredCapture(
	workspace string,
	resolved shipmentclose.ResolvedBinary,
) (string, func() error, error) {
	if len(resolved.SHA256) != 64 {
		return "", nil, errors.New("resolved backlogit SHA-256 is invalid")
	}
	raw, sourcePath, err := workflowReadContainedBacklogitCandidate(workspace, resolved.Path)
	if err != nil {
		return "", nil, fmt.Errorf("pin resolved backlogit: %w", err)
	}
	sum := sha256.Sum256(raw)
	actualHash := fmt.Sprintf("%x", sum[:])
	if !strings.EqualFold(resolved.SHA256, actualHash) {
		return "", nil, errors.New("resolved backlogit changed before it could be pinned")
	}
	workspaceRoot, err := filepath.Abs(workspace)
	if err != nil {
		return "", nil, fmt.Errorf("resolve workspace for pinned backlogit: %w", err)
	}
	workspaceRoot, err = filepath.EvalSymlinks(workspaceRoot)
	if err != nil {
		return "", nil, fmt.Errorf("resolve workspace for pinned backlogit: %w", err)
	}
	tempRoot, err := workflowPrepareBacklogitPinRoot(workspaceRoot)
	if err != nil {
		return "", nil, fmt.Errorf("prepare private backlogit pin directory: %w", err)
	}
	privateDir, err := os.MkdirTemp(tempRoot, "workflow-backlogit-")
	if err != nil {
		return "", nil, fmt.Errorf("create private backlogit pin directory: %w", err)
	}
	privateInfo, err := workflowValidateBacklogitPinDirectory(workspaceRoot, privateDir)
	if err != nil {
		_ = os.RemoveAll(privateDir)
		return "", nil, fmt.Errorf("validate private backlogit pin directory: %w", err)
	}
	cleanup := func() error {
		current, err := workflowValidateBacklogitPinDirectory(workspaceRoot, privateDir)
		if err != nil {
			return fmt.Errorf("revalidate private backlogit pin directory before cleanup: %w", err)
		}
		if !os.SameFile(privateInfo, current) {
			return errors.New("private backlogit pin directory changed before cleanup")
		}
		return os.RemoveAll(privateDir)
	}
	pinnedPath := filepath.Join(privateDir, filepath.Base(sourcePath))
	pinned, err := os.OpenFile(pinnedPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		_ = cleanup()
		return "", nil, fmt.Errorf("create pinned backlogit copy: %w", err)
	}
	written, err := pinned.Write(raw)
	if err != nil || written != len(raw) {
		_ = pinned.Close()
		_ = cleanup()
		if err == nil {
			err = io.ErrShortWrite
		}
		return "", nil, fmt.Errorf("write pinned backlogit copy: %w", err)
	}
	opened, err := pinned.Stat()
	if err != nil {
		_ = pinned.Close()
		_ = cleanup()
		return "", nil, fmt.Errorf("inspect pinned backlogit copy: %w", err)
	}
	if !opened.Mode().IsRegular() {
		_ = pinned.Close()
		_ = cleanup()
		return "", nil, errors.New("pinned backlogit copy is not a regular file")
	}
	if err := ops.InspectRegularSingleLinkFile(pinned); err != nil {
		_ = pinned.Close()
		_ = cleanup()
		return "", nil, fmt.Errorf("inspect pinned backlogit link count: %w", err)
	}
	if _, err := pinned.Seek(0, io.SeekStart); err != nil {
		_ = pinned.Close()
		_ = cleanup()
		return "", nil, fmt.Errorf("rewind pinned backlogit copy: %w", err)
	}
	pinnedRaw, err := io.ReadAll(pinned)
	if err != nil {
		_ = pinned.Close()
		_ = cleanup()
		return "", nil, fmt.Errorf("read pinned backlogit copy: %w", err)
	}
	if err := pinned.Close(); err != nil {
		_ = cleanup()
		return "", nil, fmt.Errorf("close pinned backlogit copy: %w", err)
	}
	pinnedSum := sha256.Sum256(pinnedRaw)
	if !strings.EqualFold(fmt.Sprintf("%x", pinnedSum[:]), actualHash) {
		_ = cleanup()
		return "", nil, errors.New("pinned backlogit hash verification failed")
	}
	if err := workflowVerifyPinnedBacklogit(workspaceRoot, pinnedPath, opened, actualHash); err != nil {
		_ = cleanup()
		return "", nil, fmt.Errorf("verify pinned backlogit copy before return: %w", err)
	}
	currentPrivateInfo, err := workflowValidateBacklogitPinDirectory(workspaceRoot, privateDir)
	if err != nil {
		_ = cleanup()
		return "", nil, fmt.Errorf("revalidate private backlogit pin directory: %w", err)
	}
	if !os.SameFile(privateInfo, currentPrivateInfo) {
		_ = cleanup()
		return "", nil, errors.New("private backlogit pin directory changed")
	}
	return pinnedPath, cleanup, nil
}

func workflowVerifyPinnedBacklogit(
	workspaceRoot, pinnedPath string,
	expected os.FileInfo,
	expectedHash string,
) error {
	before, err := os.Lstat(pinnedPath)
	if err != nil {
		return fmt.Errorf("inspect pinned path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(pinnedPath)
	if err != nil {
		return fmt.Errorf("resolve pinned path: %w", err)
	}
	if !before.Mode().IsRegular() || before.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(pinnedPath) ||
		!os.SameFile(expected, before) ||
		!workflowLexicallyContained(workspaceRoot, pinnedPath) ||
		!workflowLexicallyContained(workspaceRoot, resolved) ||
		!workflowSamePath(pinnedPath, resolved) {
		return errors.New("pinned path is not the expected contained regular non-link file")
	}
	f, err := os.Open(pinnedPath)
	if err != nil {
		return fmt.Errorf("open pinned path: %w", err)
	}
	opened, statErr := f.Stat()
	inspectErr := ops.InspectRegularSingleLinkFile(f)
	raw, readErr := io.ReadAll(f)
	after, lstatErr := os.Lstat(pinnedPath)
	closeErr := f.Close()
	if statErr != nil {
		return fmt.Errorf("inspect opened pinned path: %w", statErr)
	}
	if inspectErr != nil {
		return fmt.Errorf("inspect opened pinned link: %w", inspectErr)
	}
	if readErr != nil {
		return fmt.Errorf("read pinned path: %w", readErr)
	}
	if lstatErr != nil {
		return fmt.Errorf("reinspect pinned path: %w", lstatErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close pinned path: %w", closeErr)
	}
	if !opened.Mode().IsRegular() || !after.Mode().IsRegular() ||
		after.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		!os.SameFile(before, opened) || !os.SameFile(opened, after) {
		return errors.New("pinned path changed while it was verified")
	}
	sum := sha256.Sum256(raw)
	if !strings.EqualFold(fmt.Sprintf("%x", sum[:]), expectedHash) {
		return errors.New("pinned path hash verification failed")
	}
	return nil
}

func workflowPrepareBacklogitPinRoot(workspaceRoot string) (string, error) {
	current := workspaceRoot
	for _, component := range []string{".gsd", "runtime", "tmp"} {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", fmt.Errorf("create %s: %w", component, err)
			}
			info, err = os.Lstat(current)
		}
		if err != nil {
			return "", fmt.Errorf("inspect %s: %w", component, err)
		}
		resolved, err := filepath.EvalSymlinks(current)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", component, err)
		}
		resolvedInfo, err := os.Stat(resolved)
		if err != nil {
			return "", fmt.Errorf("inspect resolved %s: %w", component, err)
		}
		if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
			backlogroot.IsSymlinkOrReparsePoint(current) ||
			!resolvedInfo.IsDir() || !os.SameFile(info, resolvedInfo) ||
			!workflowLexicallyContained(workspaceRoot, resolved) ||
			!workflowSamePath(current, resolved) {
			return "", fmt.Errorf("%s is a symlink, reparse point, non-directory, or out-of-workspace path", component)
		}
	}
	return current, nil
}

func workflowValidateBacklogitPinDirectory(workspaceRoot, privateDir string) (os.FileInfo, error) {
	info, err := os.Lstat(privateDir)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(privateDir)
	if err != nil {
		return nil, fmt.Errorf("resolve pin directory: %w", err)
	}
	resolvedInfo, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("inspect resolved pin directory: %w", err)
	}
	private := info.Mode().Perm()&0o077 == 0
	if runtime.GOOS == "windows" {
		private = true
	}
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(privateDir) ||
		!resolvedInfo.IsDir() || !os.SameFile(info, resolvedInfo) ||
		!workflowLexicallyContained(workspaceRoot, privateDir) ||
		!workflowLexicallyContained(workspaceRoot, resolved) ||
		!workflowSamePath(privateDir, resolved) || !private {
		return nil, errors.New("pin directory is not a private contained regular directory")
	}
	return info, nil
}

func workflowLexicallyContained(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	return err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(rel)
}

func workflowSamePath(want, got string) bool {
	rel, err := filepath.Rel(filepath.Clean(want), filepath.Clean(got))
	return err == nil && rel == "."
}

func workflowDeferredFlakeCaptureText(request workflowDeferredFlakeCaptureRequest) string {
	var packages []string
	var excerpts []string
	for _, recovery := range request.Recoveries {
		location := fmt.Sprintf("%s:%s", recovery.Lane, recovery.Package)
		packages = append(packages, location)
		excerpts = append(excerpts, fmt.Sprintf(
			"%s=%s",
			location,
			truncateWorkflowUTF8(
				strings.ToValidUTF8(preprci.RedactOutput([]byte(recovery.RedactedExcerpt)), "\uFFFD"),
				512,
			),
		))
	}
	prNumber := strings.TrimSpace(request.PRNumber)
	if prNumber == "" {
		prNumber = "N/A"
	}
	reviewThreadID := strings.TrimSpace(request.ReviewThreadID)
	if reviewThreadID == "" {
		reviewThreadID = "N/A"
	}
	failureExcerpt := truncateWorkflowUTF8(strings.Join(excerpts, " | "), 1536)
	return fmt.Sprintf(
		"DEFERRED SCOPE EXPANSION. expansion statement: zero-edge package flakes required one isolated recovery during pre-PR verification (%s). P-021 C1 rationale: recurring flake remediation is outside the authorized zero-edge recovery behavior. source refs: shipment %s, feature %s, task %s, PR %s, review-thread %s, head %s, merge-base %s, packages %s. requires deliberation: true. kind: bug. provisional priority: high. bounded redacted failure excerpt: %s.",
		strings.Join(packages, ", "),
		request.ShipmentID,
		request.FeatureID,
		strings.Join(request.TaskIDs, ","),
		prNumber,
		reviewThreadID,
		request.Head,
		request.MergeBase,
		strings.Join(packages, ", "),
		failureExcerpt,
	)
}

type workflowDeferredFlakeCaptureEvidence struct {
	ExpansionStatement   string
	C1Rationale          string
	ShipmentID           string
	FeatureID            string
	TaskIDs              []string
	PRNumber             string
	ReviewThreadID       string
	Head                 string
	MergeBase            string
	Packages             []string
	RequiresDeliberation bool
	Kind                 string
	ProvisionalPriority  string
	FailureExcerpt       string
}

func parseWorkflowDeferredFlakeCaptureText(text string) (workflowDeferredFlakeCaptureEvidence, bool) {
	const (
		prefix          = "DEFERRED SCOPE EXPANSION. expansion statement: "
		rationaleMarker = ". P-021 C1 rationale: "
		sourceMarker    = ". source refs: "
		requiresMarker  = ". requires deliberation: "
		kindMarker      = ". kind: "
		priorityMarker  = ". provisional priority: "
		excerptMarker   = ". bounded redacted failure excerpt: "
	)
	rest, ok := strings.CutPrefix(text, prefix)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	expansion, rest, ok := strings.Cut(rest, rationaleMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	rationale, rest, ok := strings.Cut(rest, sourceMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	sourceRefs, rest, ok := strings.Cut(rest, requiresMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	requires, rest, ok := strings.Cut(rest, kindMarker)
	if !ok || requires != "true" {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	kind, rest, ok := strings.Cut(rest, priorityMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	priority, rest, ok := strings.Cut(rest, excerptMarker)
	if !ok || !strings.HasSuffix(rest, ".") {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	excerpt := strings.TrimSuffix(rest, ".")
	source, ok := strings.CutPrefix(sourceRefs, "shipment ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	shipment, source, ok := strings.Cut(source, ", feature ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	feature, source, ok := strings.Cut(source, ", task ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	tasks, source, ok := strings.Cut(source, ", PR ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	pr, source, ok := strings.Cut(source, ", review-thread ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	thread, source, ok := strings.Cut(source, ", head ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	head, source, ok := strings.Cut(source, ", merge-base ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	mergeBase, source, ok := strings.Cut(source, ", packages ")
	if !ok || strings.TrimSpace(source) == "" ||
		strings.TrimSpace(expansion) == "" ||
		strings.TrimSpace(rationale) == "" ||
		kind != "bug" || priority != "high" {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	return workflowDeferredFlakeCaptureEvidence{
		ExpansionStatement:   expansion,
		C1Rationale:          rationale,
		ShipmentID:           shipment,
		FeatureID:            feature,
		TaskIDs:              strings.Split(tasks, ","),
		PRNumber:             pr,
		ReviewThreadID:       thread,
		Head:                 head,
		MergeBase:            mergeBase,
		Packages:             strings.Split(source, ", "),
		RequiresDeliberation: true,
		Kind:                 kind,
		ProvisionalPriority:  priority,
		FailureExcerpt:       excerpt,
	}, true
}

func workflowLocalDeferredStashLineDigest(
	workspace, backlogName, stashID string,
) (string, error) {
	rel := filepath.ToSlash(filepath.Join(backlogName, "stash.jsonl"))
	raw, _, err := ops.ReadContainedReviewFile(workspace, rel, workflowReadLimit)
	if err != nil {
		return "", fmt.Errorf("read post-capture stash file: %w", err)
	}
	var digest string
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var entry struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return "", fmt.Errorf("parse post-capture stash line: %w", err)
		}
		if entry.ID != stashID {
			continue
		}
		if digest != "" {
			return "", fmt.Errorf("post-capture stash ID %s is not unique", stashID)
		}
		sum := sha256.Sum256(line)
		digest = fmt.Sprintf("%x", sum[:])
	}
	if digest == "" {
		return "", fmt.Errorf("post-capture stash file does not contain ID %s", stashID)
	}
	return digest, nil
}

func workflowParseStashID(stdout []byte) (string, error) {
	var value any
	if err := json.Unmarshal(stdout, &value); err != nil {
		return "", fmt.Errorf("parse backlogit stash capture response: %w", err)
	}
	validID := regexp.MustCompile(`^[A-Za-z0-9_-]{4,64}$`)
	var find func(any, string) string
	find = func(node any, key string) string {
		switch typed := node.(type) {
		case map[string]any:
			if candidate, ok := typed[key].(string); ok && validID.MatchString(candidate) {
				return candidate
			}
			for _, child := range typed {
				if candidate := find(child, key); candidate != "" {
					return candidate
				}
			}
		case []any:
			for _, child := range typed {
				if candidate := find(child, key); candidate != "" {
					return candidate
				}
			}
		}
		return ""
	}
	stashID := find(value, "stash_id")
	if stashID == "" {
		stashID = find(value, "id")
	}
	if stashID == "" {
		return "", errors.New("backlogit stash capture response did not contain a stash ID")
	}
	return stashID, nil
}

func runWorkflowTwoPhaseGoTestsRecovering(
	ctx context.Context,
	lane workflowZeroEdgeFlakeLane,
	zeroEdgePackages, changedPaths []string,
) (preprci.GoTestFailureSummary, bool, error) {
	zeroDiff := workflowZeroDiffPackages(
		lane.CheckRequest.DeltaWorkspace,
		zeroEdgePackages,
		changedPaths,
	)
	if session := workflowZeroEdgeFlakeSessionFromContext(ctx); session != nil {
		zeroDiff, _ = session.values()
	}
	recovering := &workflowZeroEdgeRecoveringGuestRunner{
		delegate:         lane.Runner,
		lane:             lane,
		zeroEdgePackages: append([]string(nil), zeroEdgePackages...),
		zeroDiffPackages: append([]string(nil), zeroDiff...),
		ctx:              ctx,
	}
	summary, err := preprci.RunTwoPhaseGoTests(
		ctx, recovering, lane.Target, lane.CheckRequest, lane.Flags,
	)
	if err != nil {
		return summary, recovering.recovered, err
	}
	return summary, recovering.recovered, nil
}

type workflowZeroEdgeRecoveringGuestRunner struct {
	delegate         preprci.GuestRunner
	lane             workflowZeroEdgeFlakeLane
	zeroEdgePackages []string
	zeroDiffPackages []string
	ctx              context.Context
	recovered        bool
}

func (r *workflowZeroEdgeRecoveringGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (ops.ExecResult, error) {
	result, execErr := r.delegate.Exec(ctx, spec)
	phase2 := workflowGoTestRunSelectorBeforeArgs(spec.Argv)
	if execErr != nil || result.ExitCode == 0 || phase2 {
		return result, execErr
	}
	summary, err := preprci.ParseGoTestJSON(result.Stdout)
	if err != nil {
		return result, nil
	}
	failedPackage := ""
	if len(summary.FailedPackages) == 1 {
		failedPackage = summary.FailedPackages[0]
	}
	retryLane := r.lane
	request := workflowZeroEdgeFlakeRetryRequest{
		Workspace:        r.lane.CheckRequest.WorkspaceRoot,
		MergeBase:        r.lane.CheckRequest.MergeBase,
		FailedPackage:    failedPackage,
		FailureSummary:   summary,
		FailureExcerpt:   workflowStructuredFailureExcerpt(summary),
		ZeroEdgePackages: r.zeroEdgePackages,
		ZeroDiffPackages: r.zeroDiffPackages,
		Lane:             retryLane,
	}
	if err := validateWorkflowZeroEdgeFlakeRetry(request); err != nil {
		return result, execErr
	}
	if workflowEffectiveGoTestFailFastEnabled(spec.Argv, spec.Env) {
		return result, execErr
	}
	retry, retryErr := runWorkflowZeroEdgeFlakeRetry(r.ctx, request)
	if retryErr != nil {
		originalResult := append(append([]byte(nil), result.Stdout...), result.Stderr...)
		return result, errors.Join(
			retryErr,
			workflowGoTestSummaryError("original phase-1 failure diagnostics", summary),
			errors.New(workflowBoundedRecoveryExcerpt(originalResult)),
		)
	}
	workflowZeroEdgeFlakeSessionFromContext(r.ctx).record(retry.Telemetry)
	r.recovered = true
	return ops.ExecResult{}, nil
}

func workflowGoTestRunSelectorBeforeArgs(argv []string) bool {
	for _, arg := range argv {
		switch {
		case arg == "-args":
			return false
		case arg == "-run", strings.HasPrefix(arg, "-run="):
			return true
		}
	}
	return false
}

func workflowZeroDiffPackages(workspace string, zeroEdge, changedPaths []string) []string {
	modulePath := workflowGoModulePath(workspace)
	out := make([]string, 0, len(zeroEdge))
	for _, pkg := range zeroEdge {
		dir := pkg
		moduleRoot := pkg == "."
		switch {
		case pkg == ".":
			dir = ""
		case modulePath != "" && pkg == modulePath:
			dir = ""
			moduleRoot = true
		case modulePath != "":
			dir = strings.TrimPrefix(pkg, modulePath+"/")
			dir = strings.TrimPrefix(dir, "./")
		default:
			dir = strings.TrimPrefix(dir, "./")
		}
		prefix := strings.TrimSuffix(filepath.ToSlash(dir), "/") + "/"
		changed := false
		for _, changedPath := range changedPaths {
			normalized := filepath.ToSlash(changedPath)
			if moduleRoot {
				changed = !strings.Contains(normalized, "/")
			} else if normalized == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(normalized, prefix) {
				changed = true
			}
			if changed {
				break
			}
		}
		if !changed {
			out = append(out, workflowCanonicalGoPackage(modulePath, pkg))
		}
	}
	return out
}

func workflowGoModulePath(workspace string) string {
	raw, err := os.ReadFile(filepath.Join(workspace, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

func workflowCanonicalGoPackage(modulePath, pkg string) string {
	pkg = strings.TrimSpace(pkg)
	if pkg == "." && modulePath != "" {
		return modulePath
	}
	if modulePath != "" && strings.HasPrefix(pkg, "./") {
		relative := strings.TrimPrefix(pkg, "./")
		if relative != "" {
			return strings.TrimSuffix(modulePath, "/") + "/" + relative
		}
	}
	return pkg
}

func runWorkflowPrePRSelectiveAndDaemonWiring(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
) (workflowPrePRSelectiveWiringResult, error) {
	result, err := resolveWorkflowPrePRSelectivePartition(ctx, opts)
	if err != nil {
		return result, err
	}
	if workflowZeroEdgeFlakeSessionFromContext(ctx) == nil {
		zeroDiff := workflowZeroDiffPackages(opts.Workspace, result.Partition.ZeroEdgeTests, opts.ChangedPaths)
		ctx, _ = workflowWithZeroEdgeFlakeSession(ctx, zeroDiff)
	}
	if _, err := runWorkflowPrePRHostPartition(ctx, opts, result.Partition); err != nil {
		return result, err
	}
	if opts.GuestRunner == nil {
		return result, errors.New("pre-PR selective wiring requires a guest runner")
	}
	guestPartition := result.Partition
	guestPartition.GOOS = "linux"
	guestPartition.GOARCH = "amd64"
	_, _, err = runWorkflowTwoPhaseGoTestsRecovering(
		ctx,
		workflowZeroEdgeFlakeLane{
			Name:         "wsl",
			Runner:       opts.GuestRunner,
			Target:       opts.Target,
			CheckRequest: guestPartition,
			Flags:        opts.GuestFlags,
		},
		result.Partition.ZeroEdgeTests,
		opts.ChangedPaths,
	)
	if err != nil {
		return result, err
	}
	return result, nil
}

func resolveWorkflowPrePRSelectivePartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
) (workflowPrePRSelectiveWiringResult, error) {
	changedPaths := workflowUniquePathsPreservingOrder(opts.ChangedPaths)
	impact, err := newWorkflowPrePRImpactProvider().ResolveImpact(
		ctx, opts.Workspace, opts.MergeBase, opts.Head, changedPaths,
	)
	if err != nil {
		return workflowPrePRSelectiveWiringResult{}, fmt.Errorf("resolve impact: %w", err)
	}
	graph, err := testgraph.Build(opts.Workspace, "workflow-pre-pr", opts.MergeBase)
	if err != nil {
		return workflowPrePRSelectiveWiringResult{
			Impact: impact,
		}, fmt.Errorf("build test graph for impact partition: %w", err)
	}
	impactPaths := append(append([]string(nil), changedPaths...), impact.AffectedFiles...)
	selection := testgraph.SelectImpacted(graph, impactPaths, false, "")
	impacted := append([]string(nil), selection.SelectedTests...)
	zeroEdge := append([]string(nil), selection.SkippedTests...)
	allTests := uniqueWorkflowStrings(append(
		append([]string(nil), selection.SelectedTests...),
		selection.SkippedTests...,
	))
	if !selection.FullSuiteFallback && workflowHasHarnessNonGoTrigger(changedPaths) {
		allSet := workflowStringSet(allTests)
		for _, target := range []string{
			"./internal/verifyworkspace",
			"./internal/startupscript",
		} {
			if allSet[target] {
				impacted = append(impacted, target)
			}
		}
		impacted = uniqueWorkflowStrings(impacted)
		impactedSet := workflowStringSet(impacted)
		zeroEdge = zeroEdge[:0]
		for _, target := range allTests {
			if !impactedSet[target] {
				zeroEdge = append(zeroEdge, target)
			}
		}
	}
	partition := opts.Request
	partition.ImpactedTests = uniqueWorkflowStrings(impacted)
	partition.ZeroEdgeTests = uniqueWorkflowStrings(zeroEdge)
	partition.FullSuiteFallback = selection.FullSuiteFallback
	if selection.FullSuiteFallback {
		partition.ImpactedTests = []string{"./..."}
		partition.ZeroEdgeTests = nil
	}
	return workflowPrePRSelectiveWiringResult{
		Partition: partition,
		Impact:    impact,
	}, nil
}

func runWorkflowPrePRHostPartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
	partition preprci.CheckRequest,
) (ops.ExecResult, error) {
	if opts.HostRunner == nil {
		return ops.ExecResult{}, errors.New("pre-PR selective wiring requires a host runner")
	}
	if workflowIsGoTestRunner(opts.RunnerArgv) {
		environment, goExperiment, known := resolveWorkflowHostGoEnvironment(
			ctx, opts.Workspace, opts.HostRunner,
		)
		delegate := opts.HostRunner
		if known {
			partition.GOOS = environment.GOOS
			partition.GOARCH = environment.GOARCH
			partition.GOVERSION = environment.GOVERSION
			partition.GOFLAGS = environment.GOFLAGS
			partition.CGOEnabled = environment.CGOEnabled
			partition.GoReleaseTags = environment.ReleaseTags
			partition.GoToolTags = environment.ToolTags
			partition.GoEnvironmentResolved = true
			delegate = workflowGoEnvironmentRunner{
				delegate: opts.HostRunner,
				overrides: map[string]string{
					"GOOS":         environment.GOOS,
					"GOARCH":       environment.GOARCH,
					"GOFLAGS":      environment.GOFLAGS,
					"CGO_ENABLED":  environment.CGOEnabled,
					"GOEXPERIMENT": goExperiment,
				},
			}
		} else {
			partition.UnfilteredGoSuite = true
			partition.ZeroEdgeTests = nil
		}
		runner := &workflowCapturingGuestRunner{delegate: delegate}
		var err error
		recovered := false
		if known {
			_, recovered, err = runWorkflowTwoPhaseGoTestsRecovering(
				ctx,
				workflowZeroEdgeFlakeLane{
					Name:         "host",
					Runner:       runner,
					Target:       opts.Target,
					CheckRequest: partition,
					Flags:        opts.HostFlags,
				},
				partition.ZeroEdgeTests,
				nil,
			)
		} else {
			_, err = preprci.RunTwoPhaseGoTests(
				ctx, runner, opts.Target, partition, opts.HostFlags,
			)
		}
		result := runner.Result()
		if recovered {
			result.ExitCode = 0
		}
		if err != nil && result.ExitCode == 0 {
			result.ExitCode = 1
		}
		if err != nil || result.ExitCode != 0 {
			return result, err
		}
		targets, err := preprci.DiscoverAdapterTargets(
			opts.Workspace, []preprci.Adapter{preprci.GolangAdapter{}},
		)
		if err != nil {
			return result, fmt.Errorf("discover host adapter targets: %w", err)
		}
		for _, target := range targets {
			if target.AdapterID != "golang" || target.ModuleRootRel == "." {
				continue
			}
			nestedRequest := partition
			nestedRequest.FullSuiteFallback = true
			nestedRequest.ImpactedTests = []string{"./..."}
			nestedRequest.ZeroEdgeTests = nil
			nestedRequest.SelectedTests = nil
			nestedRunner := &workflowCapturingGuestRunner{delegate: delegate}
			_, nestedErr := preprci.RunTwoPhaseGoTests(
				ctx, nestedRunner, target, nestedRequest, opts.HostFlags,
			)
			nestedResult := nestedRunner.Result()
			result.Stdout = append(result.Stdout, nestedResult.Stdout...)
			result.Stderr = append(result.Stderr, nestedResult.Stderr...)
			if nestedResult.ExitCode != 0 {
				result.ExitCode = nestedResult.ExitCode
			}
			if nestedErr != nil {
				if result.ExitCode == 0 {
					result.ExitCode = 1
				}
				return result, nestedErr
			}
			if result.ExitCode != 0 {
				return result, nil
			}
		}
		return result, nil
	}
	return opts.HostRunner.Exec(ctx, preprci.GuestExecSpec{
		Allowlist:      workflowRunnerNames,
		Argv:           append([]string(nil), opts.RunnerArgv...),
		Dir:            opts.Workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 16 << 20,
		WorkspaceRoot:  opts.Workspace,
	})
}

type workflowHostGoEnvironmentProbe struct {
	GOOS         string `json:"GOOS"`
	GOARCH       string `json:"GOARCH"`
	GOVERSION    string `json:"GOVERSION"`
	GOFLAGS      string `json:"GOFLAGS"`
	CGOEnabled   string `json:"CGO_ENABLED"`
	GOEXPERIMENT string `json:"GOEXPERIMENT"`
	GO386        string `json:"GO386"`
	GOAMD64      string `json:"GOAMD64"`
	GOARM        string `json:"GOARM"`
	GOARM64      string `json:"GOARM64"`
	GOMIPS       string `json:"GOMIPS"`
	GOMIPS64     string `json:"GOMIPS64"`
	GOPPC64      string `json:"GOPPC64"`
	GORISCV64    string `json:"GORISCV64"`
	GOWASM       string `json:"GOWASM"`
}

func resolveWorkflowHostGoEnvironment(
	ctx context.Context,
	workspace string,
	runner preprci.GuestRunner,
) (preprci.GoGuestEnvironment, string, bool) {
	result, err := runner.Exec(ctx, preprci.GuestExecSpec{
		Allowlist: []string{"go"},
		Argv: []string{
			"go", "env", "-json", "GOOS", "GOARCH", "GOVERSION", "GOFLAGS",
			"CGO_ENABLED", "GOEXPERIMENT", "GO386", "GOAMD64", "GOARM", "GOARM64",
			"GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
		},
		Dir:            ".",
		Env:            preprci.ChildEnvironment(workspace),
		MaxOutputBytes: 1 << 20,
		WorkspaceRoot:  workspace,
	})
	if err != nil || result.ExitCode != 0 {
		return preprci.GoGuestEnvironment{}, "", false
	}
	var probe workflowHostGoEnvironmentProbe
	if err := json.Unmarshal(result.Stdout, &probe); err != nil {
		return preprci.GoGuestEnvironment{}, "", false
	}
	releaseTags, err := workflowGoReleaseTags(probe.GOVERSION)
	if err != nil || probe.GOOS == "" || probe.GOARCH == "" ||
		(probe.CGOEnabled != "0" && probe.CGOEnabled != "1") {
		return preprci.GoGuestEnvironment{}, "", false
	}
	toolTags, complete := workflowGoToolTags(probe)
	if !complete {
		return preprci.GoGuestEnvironment{}, "", false
	}
	return preprci.GoGuestEnvironment{
		GOOS: probe.GOOS, GOARCH: probe.GOARCH, GOVERSION: probe.GOVERSION,
		GOFLAGS: probe.GOFLAGS, CGOEnabled: probe.CGOEnabled,
		ReleaseTags: releaseTags, ToolTags: toolTags,
		ToolTagsComplete: true,
	}, probe.GOEXPERIMENT, true
}

func workflowGoReleaseTags(goVersion string) ([]string, error) {
	value := strings.TrimPrefix(goVersion, "devel ")
	if !strings.HasPrefix(value, "go1.") {
		return nil, fmt.Errorf("unexpected GOVERSION %q", goVersion)
	}
	value = strings.TrimPrefix(value, "go1.")
	minorEnd := 0
	for minorEnd < len(value) && value[minorEnd] >= '0' && value[minorEnd] <= '9' {
		minorEnd++
	}
	minor, err := strconv.Atoi(value[:minorEnd])
	if err != nil || minorEnd == 0 {
		return nil, fmt.Errorf("unexpected GOVERSION %q", goVersion)
	}
	tags := make([]string, minor)
	for i := 1; i <= minor; i++ {
		tags[i-1] = "go1." + strconv.Itoa(i)
	}
	return tags, nil
}

func workflowGoToolTags(probe workflowHostGoEnvironmentProbe) ([]string, bool) {
	tags := make([]string, 0)
	for _, experiment := range strings.Split(probe.GOEXPERIMENT, ",") {
		experiment = strings.TrimSpace(experiment)
		if experiment != "" && experiment != "none" {
			tags = append(tags, "goexperiment."+experiment)
		}
	}
	switch probe.GOARCH {
	case "386":
		if probe.GO386 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GO386)
	case "amd64":
		level, err := strconv.Atoi(strings.TrimPrefix(probe.GOAMD64, "v"))
		if err != nil || level < 1 || level > 4 {
			return nil, false
		}
		for i := 1; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.v%d", probe.GOARCH, i))
		}
	case "arm":
		arm, _, _ := strings.Cut(probe.GOARM, ",")
		level, err := strconv.Atoi(arm)
		if err != nil || level < 5 || level > 7 {
			return nil, false
		}
		for i := 5; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.%d", probe.GOARCH, i))
		}
	case "arm64":
		majorText, minorText, ok := strings.Cut(
			strings.TrimPrefix(probe.GOARM64, "v"), ".",
		)
		major, majorErr := strconv.Atoi(majorText)
		minor, minorErr := strconv.Atoi(minorText)
		if !ok || majorErr != nil || minorErr != nil {
			return nil, false
		}
		appendLevel := func(levelMajor, levelMinor int) {
			for i := 0; i <= levelMinor; i++ {
				tags = append(tags, fmt.Sprintf("%s.v%d.%d", probe.GOARCH, levelMajor, i))
			}
		}
		appendLevel(major, minor)
		if major == 9 {
			appendLevel(8, min(minor+5, 9))
		}
	case "mips", "mipsle":
		if probe.GOMIPS == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS)
	case "mips64", "mips64le":
		if probe.GOMIPS64 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS64)
	case "ppc64", "ppc64le":
		level, err := strconv.Atoi(strings.TrimPrefix(probe.GOPPC64, "power"))
		if err != nil || level < 8 || level > 10 {
			return nil, false
		}
		for i := 8; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.power%d", probe.GOARCH, i))
		}
	case "riscv64":
		level, err := strconv.Atoi(strings.TrimSuffix(
			strings.TrimPrefix(probe.GORISCV64, "rva"), "u64",
		))
		if err != nil || level < 20 {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+".rva20u64")
		if level >= 22 {
			tags = append(tags, probe.GOARCH+".rva22u64")
		}
		if level >= 23 {
			tags = append(tags, probe.GOARCH+".rva23u64")
		}
	case "wasm":
		for _, feature := range strings.Split(probe.GOWASM, ",") {
			feature = strings.TrimSpace(feature)
			switch feature {
			case "satconv", "signext":
				tags = append(tags, probe.GOARCH+"."+feature)
			case "":
			default:
				return nil, false
			}
		}
	case "loong64", "s390x":
	default:
		return nil, false
	}
	return tags, true
}

type workflowGoEnvironmentRunner struct {
	delegate  preprci.GuestRunner
	overrides map[string]string
}

func (r workflowGoEnvironmentRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (ops.ExecResult, error) {
	environment := append([]string(nil), spec.Env...)
	for name, value := range r.overrides {
		environment = workflowReplaceEnvironmentValue(environment, name, value)
	}
	spec.Env = environment
	return r.delegate.Exec(ctx, spec)
}

func workflowReplaceEnvironmentValue(environment []string, name, value string) []string {
	assignment := name + "=" + value
	for i, existing := range environment {
		existingName, _, _ := strings.Cut(existing, "=")
		if strings.EqualFold(existingName, name) {
			environment[i] = assignment
			return environment
		}
	}
	return append(environment, assignment)
}

func runWorkflowPrePRVerifiedHostPartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
	partition preprci.CheckRequest,
	skippedRubber bool,
	operatorReason string,
) (ops.ExecResult, error) {
	result, err := runWorkflowPrePRHostPartition(ctx, opts, partition)
	if err != nil || result.ExitCode != 0 {
		return result, err
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		ctx, opts.Workspace, skippedRubber, operatorReason,
	); err != nil {
		return result, fmt.Errorf("post-lane clean-tree recheck: %w", err)
	}
	return result, nil
}

type workflowNativeGuestRunner struct{}

func (workflowNativeGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (ops.ExecResult, error) {
	tmpRel := filepath.Join(".gsd", "runtime", "tmp")
	tmpDir, err := ops.ResolveContainedPath(spec.WorkspaceRoot, tmpRel)
	if err != nil {
		return ops.ExecResult{}, fmt.Errorf("contain Go test temp directory: %w", err)
	}
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return ops.ExecResult{}, fmt.Errorf("prepare Go test temp directory: %w", err)
	}
	tmpDir, err = ops.ResolveContainedPath(spec.WorkspaceRoot, tmpRel)
	if err != nil {
		return ops.ExecResult{}, fmt.Errorf("revalidate Go test temp directory: %w", err)
	}
	for i, assignment := range spec.Env {
		name, _, _ := strings.Cut(assignment, "=")
		switch name {
		case "TEMP", "TMP", "TMPDIR", "GOTMPDIR":
			spec.Env[i] = name + "=" + tmpDir
		}
	}
	return ops.ExecFixedArgv(ctx, spec)
}

func workflowStructuredFailureExcerpt(summary preprci.GoTestFailureSummary) []byte {
	var excerpt strings.Builder
	if len(summary.FailedPackages) > 0 {
		fmt.Fprintf(&excerpt, "failed packages: %s\n", strings.Join(summary.FailedPackages, ", "))
	}
	if len(summary.FailedTests) > 0 {
		fmt.Fprintf(&excerpt, "failed tests: %s\n", strings.Join(summary.FailedTests, ", "))
	}
	for _, pkg := range summary.FailedPackages {
		if output := strings.TrimSpace(summary.FailedPackageOutput[pkg]); output != "" {
			fmt.Fprintf(
				&excerpt,
				"%s:\n%s\n",
				pkg,
				workflowUTF8Tail(output, 768),
			)
		}
	}
	return []byte(excerpt.String())
}

func workflowUTF8Tail(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	start := len(value) - limit
	for start < len(value) && !utf8.RuneStart(value[start]) {
		start++
	}
	return strings.ToValidUTF8(value[start:], "\uFFFD")
}

func workflowGoTestFailFastEnabled(argv []string) bool {
	enabled, _ := workflowApplyGoTestFailFastFlags(false, argv)
	return enabled
}

func workflowEffectiveGoTestFailFastEnabled(argv, env []string) bool {
	enabled := false
	for _, assignment := range env {
		name, value, ok := strings.Cut(assignment, "=")
		if ok && name == "GOFLAGS" {
			enabled, _ = workflowApplyGoTestFailFastFlags(enabled, strings.Fields(value))
		}
	}
	enabled, _ = workflowApplyGoTestFailFastFlags(enabled, argv)
	return enabled
}

func workflowApplyGoTestFailFastFlags(enabled bool, argv []string) (bool, bool) {
	seen := false
	for _, arg := range argv {
		switch {
		case arg == "-args":
			return enabled, seen
		case arg == "-failfast", arg == "--failfast", arg == "-test.failfast":
			enabled = true
			seen = true
		case strings.HasPrefix(arg, "-failfast="),
			strings.HasPrefix(arg, "-test.failfast="):
			_, valueText, _ := strings.Cut(arg, "=")
			value, err := strconv.ParseBool(valueText)
			if err == nil {
				enabled = value
				seen = true
			}
		case strings.HasPrefix(arg, "--failfast="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "--failfast="))
			if err == nil {
				enabled = value
				seen = true
			}
		}
	}
	return enabled, seen
}

type workflowCapturingGuestRunner struct {
	delegate    preprci.GuestRunner
	results     []ops.ExecResult
	resultsSpec []preprci.GuestExecSpec
}

func (r *workflowCapturingGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (ops.ExecResult, error) {
	result, err := r.delegate.Exec(ctx, spec)
	r.results = append(r.results, result)
	r.resultsSpec = append(r.resultsSpec, spec)
	return result, err
}

func (r *workflowCapturingGuestRunner) Result() ops.ExecResult {
	var result ops.ExecResult
	for _, current := range r.results {
		result.Stdout = append(result.Stdout, current.Stdout...)
		result.Stderr = append(result.Stderr, current.Stderr...)
		if current.ExitCode != 0 {
			result.ExitCode = current.ExitCode
		}
	}
	return result
}

func workflowIsGoTestRunner(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "go" && argv[1] == "test"
}

func workflowApplyWindowsGoTestHostParallelism(
	goos string,
	runnerArgv, hostFlags []string,
	goflagsEnv string,
) ([]string, bool) {
	flags := append([]string(nil), hostFlags...)
	if goos != "windows" || !workflowIsGoTestRunner(runnerArgv) ||
		workflowDeclaresGoTestParallelism(runnerArgv[2:]) ||
		workflowDeclaresGoTestParallelism(flags) ||
		workflowDeclaresGoTestParallelism(strings.Fields(goflagsEnv)) {
		return flags, false
	}
	return append([]string{"-p", "2"}, flags...), true
}

func workflowDeclaresGoTestParallelism(args []string) bool {
	for _, arg := range args {
		if arg == "-args" {
			return false
		}
		if arg == "-p" || strings.HasPrefix(arg, "-p=") {
			return true
		}
	}
	return false
}

func workflowGoRunnerFlags(argv []string) []string {
	if !workflowIsGoTestRunner(argv) {
		return nil
	}
	flags := make([]string, 0, len(argv)-3)
	for _, arg := range argv[2:] {
		if arg == "./..." {
			continue
		}
		flags = append(flags, arg)
	}
	return flags
}

func workflowHasHarnessNonGoTrigger(paths []string) bool {
	for _, raw := range paths {
		name := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
		switch {
		case strings.HasPrefix(name, "templates/"),
			strings.HasPrefix(name, ".github/"),
			strings.HasPrefix(name, "schemas/"),
			strings.HasPrefix(name, ".gsd/"),
			name == ".mcp.json",
			strings.HasPrefix(path.Base(name), "start."):
			return true
		}
	}
	return false
}

func workflowStringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func workflowUniquePathsPreservingOrder(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func workflowTaskReceiptFresh(ctx context.Context, workspace string, receipt workflowTaskReceipt, shipmentID, taskID, head, digest string) bool {
	return receipt.Passed && receipt.ShipmentID == shipmentID && receipt.TaskID == taskID &&
		receipt.OwnedPathsDigest == digest && workflowReceiptHeadIsAncestor(ctx, workspace, receipt.HeadSHA, head)
}

func workflowRubberDuckReceiptFresh(ctx context.Context, workspace string, receipt workflowRubberDuckReceipt, shipmentID, taskID, head, digest string) bool {
	return receipt.Verdict == "PASS" && receipt.P0 == 0 && receipt.P1 == 0 &&
		receipt.ShipmentID == shipmentID && receipt.TaskID == taskID &&
		receipt.OwnedPathsDigest == digest && workflowReceiptHeadIsAncestor(ctx, workspace, receipt.HeadSHA, head)
}

func verifyWorkflowRubberDuckReceiptLineage(
	ctx context.Context,
	workspace, shipmentID, taskID, candidateHead string,
	activeTasks []string,
	receipt workflowRubberDuckReceipt,
	owned []string,
) error {
	return verifyWorkflowRubberDuckReceiptLineageWithBatch(
		ctx, workspace, shipmentID, taskID, candidateHead, activeTasks, receipt, owned, nil,
	)
}

func verifyWorkflowRubberDuckReceiptLineageWithBatch(
	ctx context.Context,
	workspace, shipmentID, taskID, candidateHead string,
	activeTasks []string,
	receipt workflowRubberDuckReceipt,
	owned []string,
	batch *workflowHistoricalVerificationBatch,
) error {
	if receipt.SchemaVersion != "1.0.0" ||
		receipt.ShipmentID != shipmentID ||
		receipt.TaskID != taskID ||
		receipt.Verdict != "PASS" ||
		receipt.P0 != 0 ||
		receipt.P1 != 0 {
		return errors.New("rubber-duck receipt identity or verdict is invalid")
	}
	digest := ""
	if batch != nil {
		var ok bool
		digest, ok = batch.digests[workflowHistoricalKey(receipt.HeadSHA, taskID)]
		if !ok || digest == "" {
			return errors.New("historical batch is missing rubber-duck digest")
		}
	} else {
		var err error
		digest, err = computeOwnedPathsDigestContext(
			ctx, workspace, receipt.HeadSHA, owned,
		)
		if err != nil {
			return fmt.Errorf("compute historical rubber-duck digest: %w", err)
		}
	}
	if receipt.OwnedPathsDigest != digest {
		return errors.New("rubber-duck receipt owned_paths_digest does not match its historical head")
	}
	lineageRequest := workflowSharedFileReceiptLineageRequest{
		Workspace: workspace, ShipmentID: shipmentID, TaskID: taskID,
		CandidateHeadSHA: candidateHead, ActiveShipmentTasks: activeTasks, Batch: batch,
		Receipt: workflowTaskReceipt{
			ShipmentID: receipt.ShipmentID, TaskID: receipt.TaskID,
			HeadSHA: receipt.HeadSHA, OwnedPathsDigest: receipt.OwnedPathsDigest,
		},
	}
	if !lineageRequest.workflowReceiptHeadIsAncestor(ctx) {
		return errors.New("rubber-duck receipt head is not an ancestor of the candidate head")
	}
	return verifyWorkflowReceiptPathLineage(ctx, lineageRequest, owned)
}

func (request workflowSharedFileReceiptLineageRequest) workflowReceiptHeadIsAncestor(
	ctx context.Context,
) bool {
	if request.Batch != nil {
		key := workflowHistoricalKey(request.Receipt.HeadSHA, request.CandidateHeadSHA)
		ancestor, ok := request.Batch.ancestors[key]
		return ok && ancestor
	}
	return workflowReceiptHeadIsAncestor(
		ctx, request.Workspace, request.Receipt.HeadSHA, request.CandidateHeadSHA,
	)
}

func verifyWorkflowReceiptPathLineage(
	ctx context.Context,
	request workflowSharedFileReceiptLineageRequest,
	owned []string,
) error {
	if len(owned) == 0 {
		return errors.New("historical receipt owned paths are empty")
	}
	for _, ownedPath := range owned {
		var commits []string
		if request.Batch != nil {
			key := workflowHistoricalKey(
				request.Receipt.HeadSHA, request.CandidateHeadSHA, ownedPath,
			)
			var ok bool
			commits, ok = request.Batch.lineages[key]
			if !ok {
				return fmt.Errorf("historical batch is missing lineage for %s", ownedPath)
			}
		} else {
			raw, err := workflowGitOutputBytes(
				ctx,
				request.Workspace,
				"rev-list",
				"--full-history",
				request.Receipt.HeadSHA+".."+request.CandidateHeadSHA,
				"--",
				ownedPath,
			)
			if err != nil {
				return fmt.Errorf("traverse historical lineage for %s: %w", ownedPath, err)
			}
			commits = strings.Fields(string(raw))
		}
		for _, commit := range commits {
			if err := verifyWorkflowLineageCommit(ctx, request, ownedPath, commit); err != nil {
				return fmt.Errorf("path %s commit %s: %w", ownedPath, commit, err)
			}
		}
	}
	return nil
}

func verifyWorkflowLineageCommit(
	ctx context.Context,
	request workflowSharedFileReceiptLineageRequest,
	ownedPath, commit string,
) error {
	parents := []string(nil)
	if request.Batch != nil {
		var ok bool
		parents, ok = request.Batch.parents[commit]
		if !ok {
			return fmt.Errorf("historical batch is missing parent metadata for %s", commit)
		}
	} else {
		mergeCheck, err := workflowGitOutput(
			ctx, request.Workspace, "rev-list", "--parents", "-n", "1", commit,
		)
		if err != nil {
			return err
		}
		parents = strings.Fields(mergeCheck)
		if request.Batch != nil {
			request.Batch.parents[commit] = parents
		}
	}
	if len(parents) != 2 {
		return errors.New("merge or root commit modified an owned path without verifiable single-parent lineage")
	}
	verified, err := verifyWorkflowSiblingLineageCommit(ctx, request, ownedPath, commit)
	if err != nil {
		return err
	}
	if verified {
		return nil
	}
	receipt := ops.ReviewCycleReceipt{}
	if request.Batch != nil {
		if !request.Batch.reviewReceiptOK {
			return errors.New("commit is not sibling-attested and durable review receipt is unavailable")
		}
		receipt = request.Batch.reviewReceipt
	} else {
		var err error
		receipt, err = ops.ReadReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID)
		if err != nil {
			return fmt.Errorf("commit is not sibling-attested and durable review receipt is unavailable: %w", err)
		}
	}
	attested := false
	for _, fixCommit := range receipt.FixCommits {
		if fixCommit == commit {
			attested = true
			break
		}
	}
	if !attested {
		return errors.New("commit is neither a verified same-shipment sibling receipt nor an attested fix_commit_sha")
	}
	union := make(map[string]bool)
	if request.Batch != nil {
		for _, taskID := range request.Batch.taskIDs {
			receipt := request.Batch.taskReceipts[taskID]
			owned := request.Batch.owned[workflowHistoricalKey(receipt.HeadSHA, taskID)]
			for _, rel := range owned {
				union[rel] = true
			}
		}
	} else {
		var err error
		union, err = workflowShipmentOwnedPathUnion(
			ctx, request.Workspace, request.ShipmentID, request.ActiveShipmentTasks,
		)
		if err != nil {
			return err
		}
	}
	changed := []string(nil)
	if request.Batch != nil {
		var ok bool
		changed, ok = request.Batch.changed[commit]
		if !ok {
			return fmt.Errorf("historical batch is missing changed paths for %s", commit)
		}
	} else {
		var err error
		changed, err = workflowSingleCommitChangedPaths(ctx, request.Workspace, commit)
		if err != nil {
			return err
		}
		if request.Batch != nil {
			request.Batch.changed[commit] = changed
		}
	}
	for _, changedPath := range changed {
		if !union[changedPath] {
			return fmt.Errorf("attested commit changes path %s outside the shipment File Budget", changedPath)
		}
	}
	return nil
}

func verifyWorkflowSiblingLineageCommit(
	ctx context.Context,
	request workflowSharedFileReceiptLineageRequest,
	ownedPath, commit string,
) (bool, error) {
	for _, siblingID := range request.ActiveShipmentTasks {
		if siblingID == request.TaskID {
			continue
		}
		var receipt workflowTaskReceipt
		if request.Batch != nil {
			receipt = request.Batch.taskReceipts[siblingID]
			if receipt.TaskID == "" {
				continue
			}
		} else {
			receiptPath := filepath.Join(".gsd", "runtime", "receipts", "tasks", siblingID+".json")
			if err := readWorkflowJSON(request.Workspace, receiptPath, &receipt); err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return false, fmt.Errorf("load sibling task receipt %s: %w", siblingID, err)
			}
		}
		if receipt.HeadSHA != commit ||
			receipt.ShipmentID != request.ShipmentID ||
			receipt.TaskID != siblingID ||
			!receipt.Passed ||
			!receipt.Executed {
			continue
		}
		siblingOwned := []string(nil)
		if request.Batch != nil {
			var ok bool
			siblingOwned, ok = request.Batch.owned[workflowHistoricalKey(commit, siblingID)]
			if !ok {
				return false, fmt.Errorf(
					"historical batch is missing sibling %s owned paths", siblingID,
				)
			}
		} else {
			var err error
			siblingOwned, err = workflowTaskOwnedPathsContext(
				ctx, request.Workspace, siblingID, commit,
			)
			if err != nil {
				return false, fmt.Errorf("load sibling %s historical File Budget: %w", siblingID, err)
			}
		}
		if !slices.Contains(siblingOwned, ownedPath) {
			continue
		}
		digest := ""
		if request.Batch != nil {
			var ok bool
			digest, ok = request.Batch.digests[workflowHistoricalKey(commit, siblingID)]
			if !ok || digest == "" {
				return false, fmt.Errorf(
					"historical batch is missing sibling %s digest", siblingID,
				)
			}
		} else {
			var err error
			digest, err = computeOwnedPathsDigestContext(
				ctx, request.Workspace, commit, siblingOwned,
			)
			if err != nil {
				return false, err
			}
		}
		if receipt.OwnedPathsDigest != digest {
			return false, fmt.Errorf("sibling %s receipt digest does not match its historical head", siblingID)
		}
		if request.Batch != nil {
			if err := validateWorkflowCachedTaskEvidence(
				receipt, request.ShipmentID, siblingID, commit, digest,
			); err != nil {
				return false, fmt.Errorf("sibling %s historical SkillC receipt: %w", siblingID, err)
			}
		} else {
			skillC := gates.EvaluateSkillCEvidence(ctx, gates.SkillCEvidenceOptions{
				Workspace: request.Workspace, Mode: gates.ModeTaskPersisted,
				ShipmentID: request.ShipmentID, TaskID: siblingID, HeadSHA: commit,
				OwnedPaths: siblingOwned, OwnedPathsDigest: digest,
			})
			if !skillC.Passed {
				return false, fmt.Errorf("sibling %s historical SkillC receipt: %s", siblingID, strings.Join(skillC.Errors, "; "))
			}
		}
		var duck workflowRubberDuckReceipt
		if request.Batch != nil {
			duck = request.Batch.duckReceipts[siblingID]
			if duck.TaskID == "" {
				return false, fmt.Errorf("load sibling %s rubber-duck receipt: missing", siblingID)
			}
		} else {
			duckPath := filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", siblingID+".json")
			if err := readWorkflowJSON(request.Workspace, duckPath, &duck); err != nil {
				return false, fmt.Errorf("load sibling %s rubber-duck receipt: %w", siblingID, err)
			}
		}
		if duck.SchemaVersion != "1.0.0" ||
			duck.ShipmentID != request.ShipmentID ||
			duck.TaskID != siblingID ||
			duck.HeadSHA != commit ||
			duck.Verdict != "PASS" ||
			duck.P0 != 0 ||
			duck.P1 != 0 ||
			duck.OwnedPathsDigest != digest {
			return false, fmt.Errorf("sibling %s rubber-duck receipt does not pass at its historical head", siblingID)
		}
		return true, nil
	}
	return false, nil
}

func workflowShipmentHistoricalOwnedPathUnion(
	ctx context.Context,
	workspace, shipmentID, commit string,
) (map[string]bool, error) {
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	manifest, err := workflowHistoricalShipmentManifestIDsContext(
		ctx, workspace, filepath.ToSlash(relBacklog), shipmentID, commit,
	)
	if err != nil {
		return nil, fmt.Errorf("read shipment manifest: %w", err)
	}
	union := make(map[string]bool)
	taskCount := 0
	for _, memberID := range manifest {
		if !workflowTaskPattern.MatchString(memberID) {
			continue
		}
		taskCount++
		owned, err := workflowTaskOwnedPathsContext(ctx, workspace, memberID, commit)
		if err != nil {
			return nil, fmt.Errorf("load manifest task %s File Budget at %s: %w", memberID, commit, err)
		}
		for _, ownedPath := range owned {
			union[ownedPath] = true
		}
	}
	if taskCount == 0 {
		return nil, errors.New("shipment manifest has no task members")
	}
	return union, nil
}

func workflowHistoricalShipmentManifestIDs(
	workspace, relBacklog, shipmentID, commit string,
) ([]string, error) {
	return workflowHistoricalShipmentManifestIDsContext(
		context.Background(), workspace, relBacklog, shipmentID, commit,
	)
}

func workflowHistoricalShipmentManifestIDsContext(
	ctx context.Context,
	workspace, relBacklog, shipmentID, commit string,
) ([]string, error) {
	paths := []string{
		path.Join(relBacklog, "queue", shipmentID+".md"),
		path.Join(relBacklog, "archive", shipmentID+".md"),
	}
	tree, err := workflowReadGitPathsAtRevision(ctx, workspace, commit, paths, true)
	if err != nil {
		return nil, fmt.Errorf("read shipment %s at %s: %w", shipmentID, commit, err)
	}
	var raw []byte
	for _, rel := range paths {
		if blob, ok := tree.blob(rel); ok {
			raw = blob
			break
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("shipment %s file is not present at %s", shipmentID, commit)
	}
	frontmatter, err := workflowMarkdownFrontmatter(raw)
	if err != nil {
		return nil, fmt.Errorf("parse shipment %s: %w", shipmentID, err)
	}
	var manifest struct {
		CustomFields struct {
			Items []string `yaml:"items"`
		} `yaml:"custom_fields"`
	}
	if err := yaml.Unmarshal(frontmatter, &manifest); err != nil {
		return nil, fmt.Errorf("parse shipment %s frontmatter: %w", shipmentID, err)
	}
	if len(manifest.CustomFields.Items) == 0 {
		return nil, fmt.Errorf("shipment %s has no readable member list at %s", shipmentID, commit)
	}
	return manifest.CustomFields.Items, nil
}

func workflowShipmentOwnedPathUnion(
	ctx context.Context,
	workspace, shipmentID string,
	taskIDs []string,
) (map[string]bool, error) {
	union := make(map[string]bool)
	for _, taskID := range taskIDs {
		var receipt workflowTaskReceipt
		rel := filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json")
		if err := readWorkflowJSON(workspace, rel, &receipt); err != nil {
			return nil, fmt.Errorf("load authoritative task receipt for %s: %w", taskID, err)
		}
		owned, err := workflowTaskOwnedPathsContext(
			ctx, workspace, taskID, receipt.HeadSHA,
		)
		if err != nil {
			return nil, fmt.Errorf("load shipment File Budget for %s: %w", taskID, err)
		}
		digest, err := computeOwnedPathsDigestContext(
			ctx, workspace, receipt.HeadSHA, owned,
		)
		if err != nil {
			return nil, err
		}
		skillC := gates.EvaluateSkillCEvidence(ctx, gates.SkillCEvidenceOptions{
			Workspace: workspace, Mode: gates.ModeTaskPersisted,
			ShipmentID: shipmentID, TaskID: taskID, HeadSHA: receipt.HeadSHA,
			OwnedPaths: owned, OwnedPathsDigest: digest,
		})
		if !skillC.Passed || receipt.OwnedPathsDigest != digest {
			return nil, fmt.Errorf(
				"authoritative task receipt for %s has invalid historical SkillC or digest",
				taskID,
			)
		}
		for _, ownedPath := range owned {
			union[ownedPath] = true
		}
	}
	return union, nil
}

func workflowSingleCommitChangedPaths(
	ctx context.Context,
	workspace, commit string,
) ([]string, error) {
	resolved, err := workflowResolveCommit(ctx, workspace, commit)
	if err != nil {
		return nil, err
	}
	parents, err := workflowGitOutput(
		ctx, workspace, "rev-list", "--parents", "-n", "1", resolved,
	)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(parents)
	if len(fields) != 2 {
		return nil, errors.New("commit must have exactly one parent")
	}
	changed, err := workflowCommittedChangedPaths(ctx, workspace, fields[1], resolved)
	if err != nil {
		return nil, err
	}
	return changed, nil
}

func workflowReceiptHeadIsAncestor(ctx context.Context, workspace, receiptHead, candidateHead string) bool {
	if !workflowHex40.MatchString(receiptHead) || !workflowHex40.MatchString(candidateHead) {
		return false
	}
	_, err := workflowGitOutput(ctx, workspace, "merge-base", "--is-ancestor", receiptHead, candidateHead)
	return err == nil
}

func runShipmentCloseBundle(args []string, stdout, stderr io.Writer) int {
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
		featureID, err = workflowShipmentFeatureID(workspace, shipmentID)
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
	resolved, err := shipmentclose.ResolveBacklogitBinaryFunc(workspace)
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
	} else if mergeSHA == "" {
		writeln(stderr, "split close-bundle requires --merge-sha merge proof")
		return 2
	}
	if err := verifyCloseBundleWorkflowSession(ctx, workspace, shipmentID, effectiveSessionID, closureMode, mergeSHA); err != nil {
		writef(stderr, "session verification: %v\n", err)
		return 2
	}
	lastCodeAffectingHead := values["--last-code-affecting-head"]
	if closureMode == "in_branch" && lastCodeAffectingHead == "" {
		lastCodeAffectingHead = values["--anchor-sha"]
	}
	opts := shipmentclose.CloseBundleOptions{
		Workspace: workspace, ShipmentID: shipmentID, FeatureID: featureID, MergeSHA: mergeSHA,
		ClosureMode: closureMode, LastCodeAffectingHead: lastCodeAffectingHead,
		PRModeOverride: values["--pr-mode"], TargetRef: values["--target-ref"],
		Message: values["--message"], Author: values["--author"], OperatorReason: values["--operator-reason"],
		AllowCascade: flags["--allow-cascade"], RequireCascadeApproval: flags["--require-cascade-approval"],
		ReanchorInBranch: flags["--reanchor-in-branch"], AllowReanchor: flags["--allow-reanchor"],
		AnchorSHA:        values["--anchor-sha"],
		DeltaProofPassed: flags["--delta-proof-passed"], ReviewProofPassed: flags["--review-proof-passed"],
		Resolved: resolved, Timeout: timeout,
	}
	if flags["--in-branch"] {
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
				currentHead, err := workflowResolveCommit(ctx, workspace, "HEAD")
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

func runCompactContextCheck(args []string, stdout, stderr io.Writer) int {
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
	return emitWorkflowValue(result, format, stdout, stderr)
}

func workflowWorkspace(input string) (string, error) {
	if input == "" {
		input = "."
	}
	root, err := filepath.Abs(input)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("workspace is not a directory: %s", root)
	}
	return filepath.Clean(root), nil
}

func verifyWorkflowSession(ctx context.Context, workspace, shipmentID, supplied string) error {
	enforce, err := workflowSessionEnforcement(workspace)
	if err != nil {
		return err
	}
	if !enforce {
		return nil
	}
	sessionID := workflowEffectiveSessionID(supplied)
	if sessionID == "" {
		return errors.New("--session-id or GSD_SESSION_ID is required")
	}
	_, err = session.Verify(ctx, workspace, session.VerifyOptions{ShipmentID: shipmentID, SessionID: sessionID})
	return err
}

func verifyCloseBundleWorkflowSession(ctx context.Context, workspace, shipmentID, supplied, closureMode, mergeSHA string) error {
	err := verifyWorkflowSession(ctx, workspace, shipmentID, supplied)
	if err == nil || closureMode == "in_branch" {
		return err
	}
	var leaseErr *session.LeaseError
	if !errors.As(err, &leaseErr) || leaseErr.Code != session.SessionMismatch {
		return err
	}
	sessionID := workflowEffectiveSessionID(supplied)
	lease, statusErr := session.Status(ctx, workspace, shipmentID)
	if statusErr != nil ||
		lease.Status != session.StatusClosed ||
		lease.SessionID != sessionID ||
		lease.PRMode != "split" ||
		!strings.EqualFold(lease.MergeSHA, mergeSHA) {
		return err
	}
	return nil
}

func workflowEffectiveSessionID(supplied string) string {
	sessionID := strings.TrimSpace(supplied)
	if sessionID == "" {
		sessionID = strings.TrimSpace(os.Getenv("GSD_SESSION_ID"))
	}
	return sessionID
}

func workflowResolveCommit(ctx context.Context, workspace, value string) (string, error) {
	if value == "" {
		value = "HEAD"
	}
	sha, err := workflowGitOutput(ctx, workspace, "rev-parse", "--verify", "--end-of-options", value+"^{commit}")
	if err != nil {
		return "", err
	}
	if !workflowHex40.MatchString(sha) {
		return "", fmt.Errorf("resolved head is not 40-character lowercase hex: %q", sha)
	}
	return sha, nil
}

func workflowResolveHeadAndTree(ctx context.Context, workspace string) (string, string, error) {
	raw, err := workflowGitOutput(
		ctx,
		workspace,
		"rev-parse",
		"HEAD^{commit}",
		"HEAD^{tree}",
	)
	if err != nil {
		return "", "", err
	}
	lines := strings.Fields(raw)
	if len(lines) != 2 ||
		!workflowHex40.MatchString(lines[0]) ||
		!workflowHex40.MatchString(lines[1]) {
		return "", "", fmt.Errorf("resolved HEAD and tree are not two lowercase commit object IDs: %q", raw)
	}
	return lines[0], lines[1], nil
}

func workflowGitOutput(ctx context.Context, workspace string, args ...string) (string, error) {
	argv := append([]string{"git"}, args...)
	result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: argv, Dir: workspace, Env: gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 20, WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("git %s failed (exit %d): %s", strings.Join(args, " "), result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	return strings.TrimSpace(string(result.Stdout)), nil
}

func workflowTaskOwnedPaths(workspace, taskID, commit string) ([]string, error) {
	return workflowTaskOwnedPathsContext(context.Background(), workspace, taskID, commit)
}

func workflowTaskOwnedPathsContext(
	ctx context.Context,
	workspace, taskID, commit string,
) ([]string, error) {
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog = filepath.ToSlash(relBacklog)
	paths := []string{
		path.Join(relBacklog, "queue", taskID+".md"),
		path.Join(relBacklog, "archive", taskID+".md"),
	}
	tree, err := workflowReadGitPathsAtRevision(ctx, workspace, commit, paths, true)
	if err != nil {
		return nil, fmt.Errorf("read task %s at %s: %w", taskID, commit, err)
	}
	var raw []byte
	for _, rel := range paths {
		if blob, ok := tree.blob(rel); ok {
			raw = blob
			break
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("task %s file is not present at %s", taskID, commit)
	}
	body, err := workflowMarkdownBody(raw)
	if err != nil {
		return nil, fmt.Errorf("parse task %s: %w", taskID, err)
	}
	return parseWorkflowFileBudget(body)
}

func workflowMarkdownBody(raw []byte) (string, error) {
	frontmatter, err := workflowMarkdownFrontmatter(raw)
	if err != nil {
		return "", err
	}
	if frontmatter == nil {
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !utf8.Valid(raw) {
			return "", errors.New("task file is not valid UTF-8")
		}
		return text, nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	return rest[end+5:], nil
}

func workflowMarkdownFrontmatter(raw []byte) ([]byte, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("file is not valid UTF-8")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, nil
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return nil, errors.New("unterminated frontmatter")
	}
	return []byte(rest[:end]), nil
}

func workflowGitOutputBytes(ctx context.Context, workspace string, args ...string) ([]byte, error) {
	argv := append([]string{"git"}, args...)
	result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: argv, Dir: workspace, Env: gates.SanitizedGitEnv(),
		MaxOutputBytes: workflowReadLimit, WorkspaceRoot: workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git %s failed (exit %d)", strings.Join(args, " "), result.ExitCode)
	}
	return result.Stdout, nil
}

func workflowCommittedChangedPaths(ctx context.Context, workspace, baseCommit, targetCommit string) ([]string, error) {
	base, err := workflowResolveCommit(ctx, workspace, baseCommit)
	if err != nil {
		return nil, fmt.Errorf("resolve base commit: %w", err)
	}
	target, err := workflowResolveCommit(ctx, workspace, targetCommit)
	if err != nil {
		return nil, fmt.Errorf("resolve target commit: %w", err)
	}
	if _, err := workflowGitOutput(ctx, workspace, "merge-base", "--is-ancestor", base, target); err != nil {
		return nil, errors.New("change boundary is not an ancestor of the target commit")
	}
	raw, err := workflowGitOutputBytes(ctx, workspace, "diff", "--name-only", "--no-renames", "-z", base, target, "--")
	if err != nil {
		return nil, err
	}
	changed := make([]string, 0)
	for _, item := range strings.Split(string(raw), "\x00") {
		if item == "" {
			continue
		}
		normalized, err := normalizeWorkflowOwnedPath(item)
		if err != nil {
			return nil, fmt.Errorf("invalid changed path: %w", err)
		}
		changed = append(changed, normalized)
	}
	return uniqueWorkflowStrings(changed), nil
}

func changedOutsideOwned(changed, owned []string) []string {
	allowed := stringSet(owned)
	outside := make([]string, 0)
	for _, item := range changed {
		if !allowed[item] {
			outside = append(outside, item)
		}
	}
	return outside
}

func parseWorkflowFileBudget(body string) ([]string, error) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	found := false
	var owned []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.EqualFold(line, "## File Budget") {
			found = true
			continue
		}
		if found && strings.HasPrefix(line, "#") {
			break
		}
		if !found || !strings.HasPrefix(line, "-") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "-"))
		item = strings.Trim(item, "`")
		if item == "" {
			continue
		}
		normalized, err := normalizeWorkflowOwnedPath(item)
		if err != nil {
			return nil, err
		}
		owned = append(owned, normalized)
	}
	owned = uniqueWorkflowStrings(owned)
	if !found || len(owned) == 0 {
		return nil, errors.New("task has no readable ## File Budget")
	}
	return owned, nil
}

func normalizeWorkflowOwnedPath(value string) (string, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
	if value == "" || path.IsAbs(value) || filepath.IsAbs(value) || value != path.Clean(value) ||
		value == "." || value == ".." || strings.HasPrefix(value, "../") || strings.Contains(value, ":") {
		return "", fmt.Errorf("invalid owned path %q", value)
	}
	return value, nil
}

func computeOwnedPathsDigest(workspace, commitOrHEAD string, manifestOwnedPaths []string) (string, error) {
	return computeOwnedPathsDigestContext(
		context.Background(), workspace, commitOrHEAD, manifestOwnedPaths,
	)
}

func computeOwnedPathsDigestContext(
	ctx context.Context,
	workspace, commitOrHEAD string,
	manifestOwnedPaths []string,
) (string, error) {
	paths := make([]string, 0, len(manifestOwnedPaths))
	for _, raw := range manifestOwnedPaths {
		normalized, err := normalizeWorkflowOwnedPath(raw)
		if err != nil {
			return "", err
		}
		paths = append(paths, normalized)
	}
	paths = uniqueWorkflowStrings(paths)
	return gates.ComputeOwnedPathsDigest(ctx, workspace, commitOrHEAD, paths)
}

type workflowGitTreeEntry struct {
	Mode string
	Type string
	OID  string
}

type workflowGitTreeSnapshot struct {
	Entries map[string]workflowGitTreeEntry
	Blobs   map[string][]byte
}

func workflowChunkGitPathArgs(paths []string) [][]string {
	ordered := workflowUniquePathsPreservingOrder(paths)
	chunks := make([][]string, 0, 1)
	current := make([]string, 0)
	size := 0
	for _, rel := range ordered {
		entrySize := len(rel) + 1
		if len(current) > 0 && size+entrySize > workflowGitBatchArgvLimit {
			chunks = append(chunks, current)
			current = nil
			size = 0
		}
		if entrySize > workflowGitBatchArgvLimit {
			chunks = append(chunks, []string{rel})
			continue
		}
		current = append(current, rel)
		size += entrySize
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks
}

func workflowParseGitTreeEntry(raw []byte) (string, workflowGitTreeEntry, error) {
	tab := bytes.IndexByte(raw, '\t')
	if tab < 0 {
		return "", workflowGitTreeEntry{}, errors.New("malformed git ls-tree record")
	}
	metadata := strings.Fields(string(raw[:tab]))
	if len(metadata) != 3 {
		return "", workflowGitTreeEntry{}, errors.New("malformed git ls-tree metadata")
	}
	rel, err := normalizeWorkflowOwnedPath(string(raw[tab+1:]))
	if err != nil {
		return "", workflowGitTreeEntry{}, fmt.Errorf("read git tree path: %w", err)
	}
	if !workflowHex40.MatchString(metadata[2]) {
		return "", workflowGitTreeEntry{}, fmt.Errorf("git tree path %s has malformed object ID", rel)
	}
	return rel, workflowGitTreeEntry{
		Mode: metadata[0], Type: metadata[1], OID: metadata[2],
	}, nil
}

func workflowReadGitPathsAtRevision(
	ctx context.Context,
	workspace, revision string,
	paths []string,
	loadBlobs bool,
) (workflowGitTreeSnapshot, error) {
	if strings.TrimSpace(revision) == "" || strings.HasPrefix(revision, "-") {
		return workflowGitTreeSnapshot{}, errors.New("invalid git tree revision")
	}
	tree := workflowGitTreeSnapshot{
		Entries: make(map[string]workflowGitTreeEntry),
		Blobs:   make(map[string][]byte),
	}
	for _, chunk := range workflowChunkGitPathArgs(paths) {
		args := []string{
			"git", "--no-optional-locks", "--literal-pathspecs",
			"ls-tree", "-z", revision, "--",
		}
		args = append(args, chunk...)
		result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: args, Dir: workspace,
			Env: gates.SanitizedGitEnv(), MaxOutputBytes: workflowReadLimit,
			WorkspaceRoot: workspace,
		})
		if err != nil {
			return workflowGitTreeSnapshot{}, err
		}
		if result.ExitCode != 0 {
			return workflowGitTreeSnapshot{}, fmt.Errorf(
				"git ls-tree failed (exit %d): %s",
				result.ExitCode, strings.TrimSpace(string(result.Stderr)),
			)
		}
		for _, record := range bytes.Split(result.Stdout, []byte{0}) {
			if len(record) == 0 {
				continue
			}
			rel, entry, err := workflowParseGitTreeEntry(record)
			if err != nil {
				return workflowGitTreeSnapshot{}, err
			}
			tree.Entries[rel] = entry
		}
	}
	if loadBlobs {
		seenOIDs := make(map[string]bool)
		var oids []string
		for _, entry := range tree.Entries {
			if entry.Type != "blob" ||
				(entry.Mode != "100644" && entry.Mode != "100755") ||
				seenOIDs[entry.OID] {
				continue
			}
			seenOIDs[entry.OID] = true
			oids = append(oids, entry.OID)
		}
		blobs, err := workflowReadGitBlobsByOID(ctx, workspace, oids)
		if err != nil {
			return workflowGitTreeSnapshot{}, err
		}
		for rel, entry := range tree.Entries {
			if blob, ok := blobs[entry.OID]; ok {
				tree.Blobs[rel] = blob
			}
		}
	}
	return tree, nil
}

func workflowReadGitBlobsByOID(
	ctx context.Context,
	workspace string,
	objectIDs []string,
) (map[string][]byte, error) {
	unique := uniqueWorkflowStrings(objectIDs)
	blobs := make(map[string][]byte, len(unique))
	for _, oid := range unique {
		if !workflowHex40.MatchString(oid) {
			return nil, fmt.Errorf("invalid git blob object ID %q", oid)
		}
	}
	const maxObjectsPerBatch = 256
	retainedBytes := int64(0)
	for start := 0; start < len(unique); start += maxObjectsPerBatch {
		end := min(start+maxObjectsPerBatch, len(unique))
		batch := unique[start:end]
		var input strings.Builder
		for _, oid := range batch {
			input.WriteString(oid)
			input.WriteByte('\n')
		}
		result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"},
			Argv: []string{
				"git", "--no-optional-locks", "--literal-pathspecs",
				"cat-file", "--batch",
			},
			Dir: workspace, Env: gates.SanitizedGitEnv(),
			Stdin:          strings.NewReader(input.String()),
			MaxOutputBytes: workflowGitBatchOutputLimit, WorkspaceRoot: workspace,
		})
		if err != nil {
			return nil, err
		}
		if result.ExitCode != 0 {
			return nil, fmt.Errorf(
				"git cat-file batch failed (exit %d): %s",
				result.ExitCode, strings.TrimSpace(string(result.Stderr)),
			)
		}
		offset := 0
		for _, expectedOID := range batch {
			headerEnd := bytes.IndexByte(result.Stdout[offset:], '\n')
			if headerEnd < 0 {
				return nil, fmt.Errorf("malformed git cat-file header for %s", expectedOID)
			}
			headerEnd += offset
			fields := strings.Fields(string(result.Stdout[offset:headerEnd]))
			offset = headerEnd + 1
			if len(fields) != 3 || fields[0] != expectedOID || fields[1] != "blob" {
				return nil, fmt.Errorf("malformed git cat-file header for %s", expectedOID)
			}
			size, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || size < 0 || size > workflowReadLimit ||
				size > int64(len(result.Stdout)-offset) {
				return nil, fmt.Errorf("invalid git cat-file size for %s", expectedOID)
			}
			if size > int64(workflowGitBatchOutputLimit)-retainedBytes {
				return nil, fmt.Errorf(
					"aggregate git blob retention exceeds %d bytes",
					workflowGitBatchOutputLimit,
				)
			}
			blobEnd := offset + int(size)
			blob := append([]byte(nil), result.Stdout[offset:blobEnd]...)
			retainedBytes += size
			offset = blobEnd
			if offset >= len(result.Stdout) || result.Stdout[offset] != '\n' {
				return nil, fmt.Errorf("read git cat-file separator for %s", expectedOID)
			}
			offset++
			blobs[expectedOID] = blob
		}
		if offset != len(result.Stdout) {
			return nil, errors.New("unexpected trailing git cat-file output")
		}
	}
	return blobs, nil
}

func readWorkflowGitTreeSnapshot(
	ctx context.Context,
	workspace, revision string,
) (workflowGitTreeSnapshot, error) {
	raw, err := workflowGitOutputBytes(
		ctx, workspace, "ls-tree", "-r", "-z", "--full-tree", revision,
	)
	if err != nil {
		return workflowGitTreeSnapshot{}, err
	}
	tree := workflowGitTreeSnapshot{
		Entries: make(map[string]workflowGitTreeEntry),
		Blobs:   make(map[string][]byte),
	}
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		rel, entry, err := workflowParseGitTreeEntry(record)
		if err != nil {
			return workflowGitTreeSnapshot{}, err
		}
		tree.Entries[rel] = entry
	}
	return tree, nil
}

func (tree *workflowGitTreeSnapshot) loadBlobs(
	ctx context.Context,
	workspace string,
	paths []string,
) error {
	ordered := workflowUniquePathsPreservingOrder(paths)
	requestOIDs := make([]string, 0, len(ordered))
	seenOIDs := make(map[string]bool)
	for _, rel := range ordered {
		if _, ok := tree.Blobs[rel]; ok {
			continue
		}
		entry, ok := tree.Entries[rel]
		if !ok || entry.Type != "blob" {
			return fmt.Errorf("git tree path %s is not a blob", rel)
		}
		if !seenOIDs[entry.OID] {
			requestOIDs = append(requestOIDs, entry.OID)
			seenOIDs[entry.OID] = true
		}
	}
	if len(requestOIDs) == 0 {
		return nil
	}
	byOID, err := workflowReadGitBlobsByOID(ctx, workspace, requestOIDs)
	if err != nil {
		return err
	}
	for _, rel := range ordered {
		entry, ok := tree.Entries[rel]
		if !ok {
			continue
		}
		if blob, ok := byOID[entry.OID]; ok {
			tree.Blobs[rel] = blob
		}
	}
	return nil
}

func (tree workflowGitTreeSnapshot) blob(rel string) ([]byte, bool) {
	blob, ok := tree.Blobs[rel]
	return blob, ok
}

func computeCodeRelevantTreeDigest(ctx context.Context, workspace, head string) (string, error) {
	resolvedHead, err := workflowResolveCommit(ctx, workspace, head)
	if err != nil {
		return "", fmt.Errorf("resolve code-relevant tree head: %w", err)
	}
	roots, err := ops.ResolveReviewProseRoots(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve code-relevant prose roots: %w", err)
	}
	tree, err := readWorkflowGitTreeSnapshot(ctx, workspace, resolvedHead)
	if err != nil {
		return "", fmt.Errorf("read code-relevant tree: %w", err)
	}
	prose := make([]string, 0)
	for rel, entry := range tree.Entries {
		if isWorkflowPureProsePath(roots, rel, entry.Mode) {
			prose = append(prose, rel)
		}
	}
	sort.Strings(prose)
	if err := tree.loadBlobs(ctx, workspace, prose); err != nil {
		return "", fmt.Errorf("read code-relevant prose blobs: %w", err)
	}
	digest := sha256.New()
	paths := make([]string, 0, len(tree.Entries))
	for rel := range tree.Entries {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		entry := tree.Entries[rel]
		mode, oid := entry.Mode, entry.OID
		gateReadFrontmatter := false
		if isWorkflowPureProsePath(roots, rel, mode) {
			blob, _ := tree.blob(rel)
			gateReadFrontmatter = workflowBytesHaveGateReadFrontmatter(blob)
		}
		if isWorkflowPureProsePath(roots, rel, mode) && !gateReadFrontmatter {
			continue
		}
		_, _ = digest.Write([]byte(mode))
		_, _ = digest.Write([]byte{0})
		_, _ = digest.Write([]byte(oid))
		_, _ = digest.Write([]byte{0})
		_, _ = digest.Write([]byte(rel))
		_, _ = digest.Write([]byte{0})
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), nil
}

type workflowWorkingTreeBatchState struct {
	Modes        map[string]string
	HeadEntries  map[string]workflowGitTreeEntry
	IndexEntries map[string]workflowGitTreeEntry
	HeadBlobs    map[string][]byte
	IndexBlobs   map[string][]byte
	Exists       map[string]bool
}

func workflowParseGitIndexEntries(raw []byte) (map[string]workflowGitTreeEntry, error) {
	entries := make(map[string]workflowGitTreeEntry)
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			return nil, errors.New("malformed git ls-files record")
		}
		fields := bytes.Fields(record[:tab])
		if len(fields) != 3 || !workflowHex40.MatchString(string(fields[1])) {
			return nil, errors.New("malformed git ls-files metadata")
		}
		rel, err := normalizeWorkflowOwnedPath(string(record[tab+1:]))
		if err != nil {
			return nil, fmt.Errorf("read git index path: %w", err)
		}
		if string(fields[2]) != "0" {
			return nil, fmt.Errorf("git index path %s is unmerged", rel)
		}
		entries[rel] = workflowGitTreeEntry{
			Mode: string(fields[0]), Type: "blob", OID: string(fields[1]),
		}
	}
	return entries, nil
}

func workflowParseGitIndexModes(raw []byte) (map[string]string, error) {
	entries, err := workflowParseGitIndexEntries(raw)
	if err != nil {
		return nil, err
	}
	modes := make(map[string]string, len(entries))
	for rel, entry := range entries {
		modes[rel] = entry.Mode
	}
	return modes, nil
}

func workflowReadWorkingTreeBatchState(
	ctx context.Context,
	workspace string,
	paths []string,
) (workflowWorkingTreeBatchState, error) {
	state := workflowWorkingTreeBatchState{
		Modes: make(map[string]string), HeadEntries: make(map[string]workflowGitTreeEntry),
		IndexEntries: make(map[string]workflowGitTreeEntry),
		HeadBlobs:    make(map[string][]byte), IndexBlobs: make(map[string][]byte),
		Exists: make(map[string]bool),
	}
	ordered := workflowUniquePathsPreservingOrder(paths)
	indexModes := make(map[string]string)
	needsIndex := make([]string, 0, len(ordered))
	for _, rel := range ordered {
		abs, err := ops.ResolveContainedPath(workspace, rel)
		if err != nil {
			return state, err
		}
		info, statErr := os.Lstat(abs)
		switch {
		case statErr == nil:
			state.Exists[rel] = true
			if info.Mode()&os.ModeSymlink != 0 {
				state.Modes[rel] = "120000"
				continue
			}
			needsIndex = append(needsIndex, rel)
		case errors.Is(statErr, os.ErrNotExist):
			needsIndex = append(needsIndex, rel)
		default:
			return state, statErr
		}
	}
	for _, chunk := range workflowChunkGitPathArgs(needsIndex) {
		args := []string{
			"git", "--no-optional-locks", "--literal-pathspecs",
			"ls-files", "-s", "-z", "--",
		}
		args = append(args, chunk...)
		result, err := workflowExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: args, Dir: workspace,
			Env: gates.SanitizedGitEnv(), MaxOutputBytes: workflowReadLimit,
			WorkspaceRoot: workspace,
		})
		if err != nil {
			return state, err
		}
		if result.ExitCode != 0 {
			return state, fmt.Errorf(
				"git ls-files failed (exit %d): %s",
				result.ExitCode, strings.TrimSpace(string(result.Stderr)),
			)
		}
		entries, err := workflowParseGitIndexEntries(result.Stdout)
		if err != nil {
			return state, err
		}
		for rel, entry := range entries {
			state.IndexEntries[rel] = entry
			indexModes[rel] = entry.Mode
		}
	}
	needsHead := make([]string, 0, len(ordered))
	for _, rel := range ordered {
		if mode := state.Modes[rel]; mode != "" {
			continue
		}
		abs, err := ops.ResolveContainedPath(workspace, rel)
		if err != nil {
			return state, err
		}
		info, statErr := os.Lstat(abs)
		switch {
		case statErr == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0:
			state.Modes[rel] = "100755"
		case indexModes[rel] != "":
			state.Modes[rel] = indexModes[rel]
		case statErr == nil && info.Mode().IsRegular():
			state.Modes[rel] = "100644"
		default:
			state.Modes[rel] = "100644"
		}
		needsHead = append(needsHead, rel)
	}
	if len(needsHead) > 0 {
		tree, err := workflowReadGitPathsAtRevision(ctx, workspace, "HEAD", needsHead, false)
		if err != nil {
			return state, err
		}
		for rel, entry := range tree.Entries {
			state.HeadEntries[rel] = entry
			if state.Modes[rel] == "" || !state.Exists[rel] && state.IndexEntries[rel].OID == "" {
				state.Modes[rel] = entry.Mode
			}
		}
	}
	return state, nil
}

func (state *workflowWorkingTreeBatchState) loadDeletedBlobs(
	ctx context.Context,
	workspace string,
	paths []string,
) error {
	return state.loadVersionBlobs(ctx, workspace, paths)
}

func (state *workflowWorkingTreeBatchState) loadVersionBlobs(
	ctx context.Context,
	workspace string,
	paths []string,
) error {
	oids := make([]string, 0, len(paths))
	seen := make(map[string]bool)
	for _, rel := range paths {
		for _, entry := range []workflowGitTreeEntry{
			state.HeadEntries[rel],
			state.IndexEntries[rel],
		} {
			if entry.OID == "" || entry.Type != "blob" ||
				(entry.Mode != "100644" && entry.Mode != "100755") ||
				seen[entry.OID] {
				continue
			}
			seen[entry.OID] = true
			oids = append(oids, entry.OID)
		}
	}
	blobs, err := workflowReadGitBlobsByOID(ctx, workspace, oids)
	if err != nil {
		return err
	}
	for rel, entry := range state.HeadEntries {
		if blob, ok := blobs[entry.OID]; ok {
			state.HeadBlobs[rel] = blob
		}
	}
	for rel, entry := range state.IndexEntries {
		if blob, ok := blobs[entry.OID]; ok {
			state.IndexBlobs[rel] = blob
		}
	}
	return nil
}

func validateWorkflowPrePRReusePrerequisites(
	ctx context.Context, workspace string, skippedRubber bool, operatorReason string,
) error {
	if skippedRubber {
		if err := gates.ValidateOperatorReason(operatorReason); err != nil {
			return fmt.Errorf("--skip-rubber-duck-check requires a valid --operator-reason: %w", err)
		}
	}
	raw, err := workflowGitOutputBytes(
		ctx, workspace, "status", "--porcelain=v1", "-z",
		"--untracked-files=all", "--no-renames",
	)
	if err != nil {
		return fmt.Errorf("check code-relevant working tree: %w", err)
	}
	ignored, err := workflowGitOutputBytes(
		ctx, workspace, append([]string{
			"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--",
		}, workflowIgnoredUntrackedPathspecsForWorkspace(workspace)...)...,
	)
	if err != nil {
		return fmt.Errorf("check ignored untracked working tree: %w", err)
	}
	roots, err := ops.ResolveReviewProseRoots(workspace)
	if err != nil {
		return fmt.Errorf("resolve code-relevant prose roots: %w", err)
	}
	checkpointPrefix, err := resolveWorkflowBacklogCheckpointPrefix(workspace)
	if err != nil {
		return fmt.Errorf("resolve backlog checkpoint prefix: %w", err)
	}
	trackedPaths := make([]string, 0)
	untrackedPaths := make([]string, 0)
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		if len(record) < 4 || record[2] != ' ' {
			return errors.New("check code-relevant working tree: malformed git status record")
		}
		if string(record[:2]) == "??" {
			untrackedPaths = append(untrackedPaths, string(record[3:]))
		} else {
			trackedPaths = append(trackedPaths, string(record[3:]))
		}
	}
	type pathCheck struct {
		rel                 string
		allowIgnoredRuntime bool
		ignored             bool
	}
	checks := make([]pathCheck, 0, len(trackedPaths)+len(untrackedPaths))
	normalizeCheck := func(rawPath string, allowIgnoredRuntime, ignored bool) (pathCheck, bool, error) {
		rel, err := normalizeWorkflowOwnedPath(rawPath)
		if err != nil {
			return pathCheck{}, false, err
		}
		if allowIgnoredRuntime && isWorkflowEditorLocalArtifact(rel) {
			return pathCheck{}, false, nil
		}
		if allowIgnoredRuntime && checkpointPrefix != "" {
			checkpointJSON, err := isWorkflowUntrackedBacklogCheckpointJSON(
				workspace, checkpointPrefix, rel,
			)
			if err != nil {
				return pathCheck{}, false, err
			}
			if checkpointJSON {
				return pathCheck{}, false, nil
			}
		}
		if allowIgnoredRuntime && isWorkflowIgnoredRuntimePath(rel) {
			if isWorkflowIgnoredSourceSniffPath(rel) {
				if err := inspectWorkflowIgnoredSourceMarker(workspace, rel); err != nil {
					return pathCheck{}, false, err
				}
				return pathCheck{}, false, nil
			}
			return pathCheck{}, false, nil
		}
		if ignored {
			rootRuntimeArtifact, err := isWorkflowRootIgnoredRuntimeArtifact(workspace, rel)
			if err != nil {
				return pathCheck{}, false, fmt.Errorf(
					"check ignored untracked root artifact: %w", err,
				)
			}
			if rootRuntimeArtifact {
				return pathCheck{}, false, nil
			}
		}
		return pathCheck{
			rel: rel, allowIgnoredRuntime: allowIgnoredRuntime, ignored: ignored,
		}, true, nil
	}
	for _, rawPath := range trackedPaths {
		check, include, err := normalizeCheck(rawPath, false, false)
		if err != nil {
			return fmt.Errorf("check code-relevant working tree: %w", err)
		}
		if include {
			checks = append(checks, check)
		}
	}
	for _, rawPath := range untrackedPaths {
		check, include, err := normalizeCheck(rawPath, true, false)
		if err != nil {
			return fmt.Errorf("check code-relevant working tree: %w", err)
		}
		if include {
			checks = append(checks, check)
		}
	}
	appendIgnoredRecord := func(rawPath string) error {
		if len(rawPath) == 0 || rawPath[len(rawPath)-1] != '/' {
			check, include, err := normalizeCheck(rawPath, true, true)
			if err != nil {
				return fmt.Errorf("check ignored untracked path: %w", err)
			}
			if include {
				checks = append(checks, check)
			}
			return nil
		}
		rel, err := normalizeWorkflowOwnedPath(strings.TrimSuffix(rawPath, "/"))
		if err != nil {
			return fmt.Errorf("check ignored untracked directory: %w", err)
		}
		if isWorkflowIgnoredRuntimePath(rel) && !isWorkflowIgnoredSourceSniffPath(rel) {
			return nil
		}
		root, err := ops.ResolveContainedPath(workspace, rel)
		if err != nil {
			return fmt.Errorf("resolve ignored untracked directory %s: %w", rel, err)
		}
		return filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf("inspect ignored untracked directory %s: %w", rel, walkErr)
			}
			currentRel, err := filepath.Rel(workspace, current)
			if err != nil {
				return fmt.Errorf("resolve ignored untracked path under %s: %w", rel, err)
			}
			currentRel = filepath.ToSlash(currentRel)
			if entry.IsDir() {
				if workflowPathHasIgnoredDependencyOrVCSMetadata(currentRel) {
					return filepath.SkipDir
				}
				if currentRel != rel &&
					isWorkflowIgnoredRuntimePath(currentRel) &&
					!isWorkflowIgnoredSourceSniffPath(currentRel) {
					return filepath.SkipDir
				}
				return nil
			}
			check, include, checkErr := normalizeCheck(currentRel, true, true)
			if checkErr != nil {
				return fmt.Errorf("check ignored untracked path: %w", checkErr)
			}
			if include {
				checks = append(checks, check)
			}
			return nil
		})
	}
	for _, record := range bytes.Split(ignored, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		if err := appendIgnoredRecord(string(record)); err != nil {
			return err
		}
	}
	paths := make([]string, 0, len(checks))
	for _, check := range checks {
		paths = append(paths, check.rel)
	}
	state, err := workflowReadWorkingTreeBatchState(ctx, workspace, paths)
	if err != nil {
		return fmt.Errorf("check code-relevant working tree: %w", err)
	}
	pureProseVersions := make([]string, 0)
	for _, check := range checks {
		modes := []string{state.Modes[check.rel]}
		if entry, ok := state.HeadEntries[check.rel]; ok {
			modes = append(modes, entry.Mode)
		}
		if entry, ok := state.IndexEntries[check.rel]; ok {
			modes = append(modes, entry.Mode)
		}
		for _, mode := range modes {
			if isWorkflowPureProsePath(roots, check.rel, mode) {
				pureProseVersions = appendUniqueWorkflowString(
					pureProseVersions, check.rel,
				)
				break
			}
		}
	}
	if err := state.loadVersionBlobs(ctx, workspace, pureProseVersions); err != nil {
		return fmt.Errorf("inspect code-relevant staged or historical frontmatter: %w", err)
	}
	for _, check := range checks {
		mode := state.Modes[check.rel]
		if mode == "" {
			mode = "100644"
		}
		excluded := isWorkflowCodeTreeExcludedPathWithRuntime(
			roots, check.rel, mode, check.allowIgnoredRuntime,
		)
		if excluded && isWorkflowPureProsePath(roots, check.rel, mode) {
			versions := []struct {
				name string
				mode string
				blob []byte
				ok   bool
			}{}
			if entry, ok := state.HeadEntries[check.rel]; ok {
				blob := state.HeadBlobs[check.rel]
				versions = append(versions, struct {
					name string
					mode string
					blob []byte
					ok   bool
				}{"HEAD", entry.Mode, blob, blob != nil})
			}
			if entry, ok := state.IndexEntries[check.rel]; ok {
				blob := state.IndexBlobs[check.rel]
				versions = append(versions, struct {
					name string
					mode string
					blob []byte
					ok   bool
				}{"index", entry.Mode, blob, blob != nil})
			}
			if state.Exists[check.rel] {
				blob, _, err := ops.ReadContainedReviewFile(
					workspace, check.rel, workflowReadLimit,
				)
				if err != nil {
					return fmt.Errorf("inspect code-relevant worktree frontmatter: %w", err)
				}
				versions = append(versions, struct {
					name string
					mode string
					blob []byte
					ok   bool
				}{"worktree", mode, blob, true})
			}
			for _, version := range versions {
				if !isWorkflowPureProsePath(roots, check.rel, version.mode) {
					return fmt.Errorf(
						"code-relevant %s version is not pure prose: %s",
						version.name, check.rel,
					)
				}
				if !version.ok {
					return fmt.Errorf(
						"code-relevant %s version is unreadable: %s",
						version.name, check.rel,
					)
				}
				if workflowBytesHaveGateReadFrontmatter(version.blob) {
					excluded = false
					break
				}
			}
		}
		if !excluded {
			return fmt.Errorf("code-relevant working tree is dirty: %s", check.rel)
		}
	}
	return nil
}

func resolveWorkflowBacklogCheckpointPrefix(workspace string) (string, error) {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return "", nil
	}
	rel, err := filepath.Rel(workspace, root)
	if err != nil {
		return "", fmt.Errorf("relativize backlog root: %w", err)
	}
	normalized, err := normalizeWorkflowOwnedPath(filepath.ToSlash(rel))
	if err != nil {
		return "", fmt.Errorf("normalize backlog root: %w", err)
	}
	prefix := path.Join(normalized, "checkpoints")
	if _, err := ops.ResolveContainedPath(workspace, filepath.FromSlash(prefix)); err != nil {
		return "", fmt.Errorf("contain checkpoint directory %s: %w", prefix, err)
	}
	checkpointAbs := filepath.Join(workspace, filepath.FromSlash(prefix))
	info, err := os.Lstat(checkpointAbs)
	if err == nil && !info.IsDir() {
		return "", fmt.Errorf("checkpoint path is not a directory: %s", prefix)
	}
	if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect checkpoint directory %s: %w", prefix, err)
	}
	if err == nil && backlogroot.IsSymlinkOrReparsePoint(checkpointAbs) {
		return "", fmt.Errorf("checkpoint directory is a symlink or reparse point: %s", prefix)
	}
	return prefix + "/", nil
}

func isWorkflowUntrackedBacklogCheckpointJSON(
	workspace, checkpointPrefix, rel string,
) (bool, error) {
	normalized, err := normalizeWorkflowOwnedPath(rel)
	if err != nil {
		return false, fmt.Errorf("normalize checkpoint path: %w", err)
	}
	if !strings.HasPrefix(normalized, checkpointPrefix) {
		return false, nil
	}
	name := strings.TrimPrefix(normalized, checkpointPrefix)
	if name == "" || strings.Contains(name, "/") || path.Ext(name) != ".json" {
		return false, nil
	}
	if _, err := ops.ResolveContainedPath(workspace, filepath.FromSlash(normalized)); err != nil {
		return false, fmt.Errorf("contain checkpoint path %s: %w", normalized, err)
	}
	info, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(normalized)))
	if err != nil {
		return false, fmt.Errorf("inspect checkpoint path %s: %w", normalized, err)
	}
	return info.Mode().IsRegular(), nil
}

func workflowIgnoredUntrackedPathspecs() []string {
	return []string{
		":(glob)**",
		":(glob,exclude)**/.env",
		":(glob,exclude)**/.env.*",
		":(glob,exclude)**/*.code-workspace",
		":(glob,exclude)**/*.copilot",
		":(glob,exclude)**/*.prj",
		":(glob,exclude)**/*.pui",
		":(glob,exclude).copilot/**",
		":(glob,exclude).github/copilot/**",
		":(glob,exclude).vscode/mcp.json",
		":(glob,exclude).cursor/mcp.json",
		":(glob,exclude).claude/mcp.json",
		":(glob,exclude).worktrees/**",
		":(glob,exclude)**/.*.lock",
		":(glob,exclude)**/.proof-scratch/**",
		":(glob,exclude).backlogit/.locks/**",
		":(glob,exclude).backlogit/hooks_queue.jsonl",
		":(glob,exclude).backlogit/runtime/**",
		":(glob,exclude).backlogit/logs/**",
		":(glob,exclude).backlogit/*.db",
		":(glob,exclude).backlogit/*.db-shm",
		":(glob,exclude).backlogit/*.db-wal",
		":(glob,exclude).gsd/staging/**",
		":(glob,exclude).gsd/metrics/**",
		":(glob,exclude).gsd/test-graphs/**",
		":(glob,exclude)**/.gsd/runtime/**",
		":(glob,exclude)**/.gsd/gates/**",
		":(glob,exclude).gsd/gsd",
		":(glob,exclude).gsd/gsd.exe",
		":(glob,exclude).gsd/*.exe",
		":(glob,exclude).gsd/*.old",
		":(glob,exclude).gsd/*.bak",
		":(glob,exclude).gsd/*.zip",
		":(glob,exclude).gsd/SHA256SUMS",
		":(glob,exclude).gsd/runtime-manifest.json",
		":(glob,exclude).gsd/activation-intent.json",
		":(glob,exclude).gsd/worktree-baseline.json",
		":(glob,exclude)**/.gsd/logs/**",
		":(glob,exclude)**/.gsd/sessions/**",
		":(glob,exclude)**/.gsd/state/**",
		":(glob,exclude).bin/bun-cache/**",
		":(glob,exclude).bin/mcp/**",
		":(glob,exclude).bin/mingit/**",
		":(glob,exclude).bin/py/**",
		":(glob,exclude).bin/tmp/**",
		":(glob,exclude)**/node_modules/**",
		":(glob,exclude)**/.yarn/**",
		":(glob,exclude)**/.pnpm-store/**",
		":(glob,exclude)**/Pods/**",
		":(glob,exclude)**/.gradle/**",
		":(glob,exclude)**/__pycache__/**",
		":(glob,exclude)**/.pytest_cache/**",
		":(glob,exclude)**/.mypy_cache/**",
		":(glob,exclude)**/.ruff_cache/**",
		":(glob,exclude)**/.tox/**",
		":(glob,exclude)**/.nox/**",
		":(glob,exclude)**/.venv/**",
		":(glob,exclude)**/venv/**",
		":(glob,exclude)**/.engram/**",
		":(glob,exclude)**/.kbdb/**",
	}
}

func workflowIgnoredUntrackedPathspecsForWorkspace(workspace string) []string {
	specs := workflowIgnoredUntrackedPathspecs()
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return specs
	}
	rel, err := filepath.Rel(workspace, root)
	if err != nil {
		return specs
	}
	rel = filepath.ToSlash(rel)
	specs = slices.DeleteFunc(specs, func(spec string) bool {
		return strings.Contains(spec, ".backlogit/")
	})
	for _, suffix := range []string{
		"/.locks/**", "/hooks_queue.jsonl", "/runtime/**", "/logs/**",
		"/*.db", "/*.db-shm", "/*.db-wal",
	} {
		specs = append(specs, ":(glob,exclude)"+rel+suffix)
	}
	return specs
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
	if receipt.CodeTreeDigest != identity.CodeTreeDigest &&
		len(receipt.ZeroEdgeRecoveries) == 0 {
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
	if len(receipt.ZeroEdgeRecoveries) > 0 {
		if strings.TrimSpace(receipt.DeferredStashID) == "" ||
			!workflowHex64.MatchString(receipt.DeferredStashLineSHA) ||
			strings.TrimSpace(receipt.DeferredStashFeature) == "" ||
			strings.TrimSpace(receipt.ResidualRiskCitation) == "" {
			return false, nil
		}
		for _, recovery := range receipt.ZeroEdgeRecoveries {
			serialized, marshalErr := json.Marshal(recovery)
			if marshalErr != nil || len(serialized) > 2<<10 {
				return false, nil
			}
			if recovery.Event != "ZERO_EDGE_FLAKE_RECOVERED" ||
				!workflowGoPackagePath.MatchString(recovery.Package) ||
				strings.TrimSpace(recovery.StashID) == "" ||
				recovery.StashID != receipt.DeferredStashID ||
				strings.TrimSpace(recovery.ResidualRiskCitation) == "" ||
				recovery.ResidualRiskCitation != receipt.ResidualRiskCitation {
				return false, nil
			}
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
			roots, err := ops.ResolveReviewProseRoots(workspace)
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
	roots ops.ReviewProseRootConfig,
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
		!equalStrings(parsed.TaskIDs, receipt.TaskIDs) {
		return false, nil
	}
	locations := make([]string, 0, len(receipt.ZeroEdgeRecoveries))
	for _, recovery := range receipt.ZeroEdgeRecoveries {
		locations = append(locations, recovery.Lane+":"+recovery.Package)
	}
	if parsed.PRNumber != "N/A" || parsed.ReviewThreadID != "N/A" ||
		!equalStrings(parsed.Packages, locations) {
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
	return workflowWorkingTreeFrontmatterBlobContext(context.Background(), workspace, rel)
}

func workflowWorkingTreeFrontmatterBlobContext(
	ctx context.Context,
	workspace, rel string,
) ([]byte, error) {
	abs, err := ops.ResolveContainedPath(workspace, rel)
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
	blob, _, err := workflowGitBlobAt(ctx, workspace, "HEAD", rel)
	return blob, err
}

func workflowBytesHaveGateReadFrontmatter(raw []byte) bool {
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return false
	}
	frontmatter := rest[:end]
	var values map[string]any
	if err := yaml.Unmarshal([]byte(frontmatter), &values); err == nil {
		for _, key := range []string{
			"closure_status", "compaction_status", "compaction", "conditions",
			"closure_mode", "last_code_affecting_head", "merge_commit_sha",
			"close_path", "close_evidence",
		} {
			if _, ok := values[key]; ok {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(frontmatter, "\n") {
		key, _, ok := strings.Cut(strings.TrimSpace(line), ":")
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		if ok && slices.Contains([]string{
			"closure_status", "compaction_status", "compaction", "conditions",
			"closure_mode", "last_code_affecting_head", "merge_commit_sha",
			"close_path", "close_evidence",
		}, key) {
			return true
		}
	}
	return false
}

func runWorkflowPrePRFastHygiene(ctx context.Context, workspace, head, mergeBase string) error {
	if err := runWorkflowPrePRVerifyWorkspace(ctx, workspace); err != nil {
		return err
	}
	generic, err := preprci.RunGenericCIGates(ctx, workspace, mergeBase)
	if err != nil {
		return err
	}
	if !generic.Pass {
		return fmt.Errorf("fast pre-PR hygiene failed: %s", strings.Join(generic.Errors, "; "))
	}
	paths, err := workflowPrePRFastHygienePaths(ctx, workspace, mergeBase, head)
	if err != nil {
		return fmt.Errorf("list fast pre-PR hygiene paths: %w", err)
	}
	report, err := gates.EvaluateLineEndingPreflightContext(ctx, workspace, paths)
	if err != nil {
		return fmt.Errorf("fast pre-PR line-ending check: %w", err)
	}
	if report.HasViolations() {
		return fmt.Errorf(
			"fast pre-PR line-ending check failed: crlf=%d lone_cr=%d mixed=%d bom=%d missing_eof_newline=%d",
			report.CRLFCount,
			report.LoneCRCount,
			report.MixedNewlineCount,
			report.BOMCount,
			report.MissingEOFNewlineCount,
		)
	}
	return nil
}

func workflowPrePRFastHygienePaths(ctx context.Context, workspace, mergeBase, head string) ([]string, error) {
	rawPaths, err := workflowGitOutputBytes(
		ctx,
		workspace,
		"diff",
		"--name-only",
		"--diff-filter=ACMRT",
		"-z",
		mergeBase+"..."+head,
		"--",
	)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0)
	for _, raw := range bytes.Split(rawPaths, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		rel, err := normalizeWorkflowOwnedPath(string(raw))
		if err != nil {
			return nil, err
		}
		paths = append(paths, rel)
	}
	return uniqueWorkflowStrings(paths), nil
}

const workflowVerifyWorkspaceOutputLimit = 16 << 10

type workflowBoundedOutput struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (w *workflowBoundedOutput) Write(p []byte) (int, error) {
	original := len(p)
	remaining := w.limit - w.buffer.Len()
	if remaining > 0 {
		_, _ = w.buffer.Write(p[:min(remaining, len(p))])
	}
	if len(p) > remaining {
		w.truncated = true
	}
	return original, nil
}

func (w *workflowBoundedOutput) String() string {
	output := w.buffer.String()
	if w.truncated {
		output += "\n[output truncated]"
	}
	return output
}

func runWorkflowPrePRVerifyWorkspace(ctx context.Context, workspace string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fast pre-PR verify-workspace: %w", err)
	}
	stdout := workflowBoundedOutput{limit: workflowVerifyWorkspaceOutputLimit}
	stderr := workflowBoundedOutput{limit: workflowVerifyWorkspaceOutputLimit}
	exitCode := runWorkflowVerifyWorkspaceFunc(
		ctx,
		[]string{"--workspace", workspace, "--json"},
		&stdout,
		&stderr,
	)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fast pre-PR verify-workspace: %w", err)
	}
	if exitCode == 0 {
		return nil
	}
	raw := strings.TrimSpace(strings.Join([]string{stdout.String(), stderr.String()}, "\n"))
	excerpt := truncateWorkflowUTF8(
		strings.TrimSpace(preprci.RedactOutput([]byte(raw))),
		workflowVerifyWorkspaceOutputLimit,
	)
	if excerpt == "" {
		excerpt = "no output"
	}
	return fmt.Errorf(
		"fast pre-PR verify-workspace failed (exit %d): %s",
		exitCode,
		excerpt,
	)
}

func runWorkflowVerifyWorkspaceContext(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
) int {
	workspace := ""
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace":
			if i+1 >= len(args) {
				writeln(stderr, "verify-workspace requires --workspace <path>")
				return 2
			}
			i++
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown verify-workspace argument: %s\n", args[i])
			return 2
		}
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	report, err := verifyworkspace.VerifyWorkspaceMapContext(ctx, workspace, home, "")
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		raw, _ := json.MarshalIndent(report, "", "  ")
		writeln(stdout, string(raw))
	} else {
		writeln(stdout, report["status"])
	}
	if verifyworkspace.ReportHasFailures(report) {
		return 1
	}
	return 0
}

func isWorkflowPureProsePath(roots ops.ReviewProseRootConfig, rel, mode string) bool {
	if mode != "100644" {
		return false
	}
	rel = filepath.ToSlash(rel)
	lower := strings.ToLower(rel)
	switch {
	case rel == "AGENTS.md",
		strings.HasPrefix(lower, ".github/"),
		strings.HasPrefix(lower, "templates/"),
		strings.HasPrefix(lower, "schemas/"),
		strings.HasPrefix(lower, ".backlogit/"),
		strings.HasPrefix(lower, ".backlog/"):
		return false
	}
	ext := strings.ToLower(path.Ext(lower))
	if ext != ".md" {
		return false
	}
	return ops.ClassifyReviewFindingTier(
		roots, ops.ReviewFindingInput{Path: rel},
	) == ops.ReviewTierSemantic
}

func isWorkflowCodeTreeExcludedPathWithRuntime(
	roots ops.ReviewProseRootConfig, rel, mode string, ignoredUntracked bool,
) bool {
	if ignoredUntracked && isWorkflowIgnoredRuntimePath(rel) {
		return true
	}
	return isWorkflowPureProsePath(roots, rel, mode)
}

func isWorkflowIgnoredRuntimePath(rel string) bool {
	// These roots are execution-owned, disposable state, not product source.
	// Excluding them must not broaden into source directories: build-like roots
	// are still enumerated and sniffed for source markers by the caller.
	rel = filepath.ToSlash(rel)
	lower := strings.ToLower(rel)
	if rel == ".copilot/kbdb-mcp-shim.cjs" {
		return false
	}
	switch {
	case strings.HasPrefix(lower, ".copilot/"),
		strings.HasPrefix(lower, ".github/copilot/"),
		lower == ".vscode/mcp.json",
		lower == ".cursor/mcp.json",
		lower == ".claude/mcp.json",
		strings.HasPrefix(lower, ".worktrees/"),
		strings.HasPrefix(lower, ".proof-scratch/"),
		strings.HasPrefix(lower, "docs/scratch/"),
		isWorkflowBacklogRuntimePath(lower),
		strings.HasPrefix(lower, ".gsd/staging/"),
		strings.HasPrefix(lower, ".gsd/metrics/"),
		strings.HasPrefix(lower, ".gsd/test-graphs/"),
		strings.HasPrefix(lower, ".gsd/runtime/"),
		strings.HasPrefix(lower, ".gsd/gates/"),
		strings.HasPrefix(lower, ".gsd/cache/"),
		strings.HasPrefix(lower, ".gsd/logs/"),
		strings.HasPrefix(lower, ".gsd/sessions/"),
		strings.HasPrefix(lower, ".gsd/state/"),
		lower == ".gsd/gsd",
		lower == ".gsd/gsd.exe",
		lower == ".gsd/sha256sums",
		lower == ".gsd/runtime-manifest.json",
		lower == ".gsd/activation-intent.json",
		lower == ".gsd/worktree-baseline.json":
		return true
	}
	if base := path.Base(lower); base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	for _, dir := range []string{
		".git", ".cache", "cache", "node_modules", ".yarn", ".pnpm-store", "bun-cache", "vendor", "pods",
		".gradle", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
		".tox", ".nox", ".venv", "venv", ".bin", "bin", "obj", "build", "dist",
		"target", "out", "coverage", ".engram", ".kbdb",
	} {
		if workflowPathHasSegment(lower, dir) {
			return true
		}
	}
	switch path.Base(lower) {
	case ".backlogit.db", "backlogit.db", "hooks_queue.jsonl":
		return isWorkflowBacklogRootPath(lower)
	}
	if strings.HasPrefix(path.Base(lower), ".") && strings.HasSuffix(lower, ".lock") {
		return true
	}
	if isWorkflowBacklogRootPath(lower) {
		base := path.Base(lower)
		if strings.HasSuffix(base, ".db") || strings.HasSuffix(base, ".db-shm") ||
			strings.HasSuffix(base, ".db-wal") {
			return true
		}
	}
	if !strings.HasPrefix(lower, ".gsd/") || strings.Contains(strings.TrimPrefix(lower, ".gsd/"), "/") {
		return false
	}
	ext := strings.ToLower(path.Ext(lower))
	return ext == ".exe" || ext == ".old" || ext == ".bak" || ext == ".zip"
}

func isWorkflowBacklogRootPath(lower string) bool {
	return strings.HasPrefix(lower, ".backlog/") ||
		strings.HasPrefix(lower, ".backlogit/")
}

func isWorkflowBacklogRuntimePath(lower string) bool {
	for _, root := range backlogroot.CandidateNames {
		prefix := root + "/"
		if strings.HasPrefix(lower, prefix+".locks/") ||
			lower == prefix+"hooks_queue.jsonl" ||
			strings.HasPrefix(lower, prefix+"runtime/") ||
			strings.HasPrefix(lower, prefix+"logs/") {
			return true
		}
	}
	return false
}

func workflowPathHasSegment(rel, segment string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	for _, part := range strings.Split(rel, "/") {
		if part == segment {
			return true
		}
	}
	return false
}

func isWorkflowRootIgnoredRuntimeArtifact(workspace, rel string) (bool, error) {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	if rel == "" || strings.Contains(rel, "/") {
		return false, nil
	}
	lower := strings.ToLower(rel)
	knownArtifact := false
	for _, suffix := range []string{
		".exe", ".exe~", ".dll", ".so", ".dylib", ".test", ".out", ".zip",
	} {
		if strings.HasSuffix(lower, suffix) {
			knownArtifact = true
			break
		}
	}
	if !knownArtifact {
		return false, nil
	}
	abs, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", rel, err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return false, fmt.Errorf("inspect %s: %w", rel, err)
	}
	return info.Mode().IsRegular(), nil
}

func isWorkflowEditorLocalArtifact(rel string) bool {
	switch strings.ToLower(path.Ext(strings.Trim(filepath.ToSlash(rel), "/"))) {
	case ".code-workspace", ".copilot", ".prj", ".pui":
		return true
	}
	return false
}

func isWorkflowIgnoredSourceSniffPath(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	lower := strings.ToLower(rel)
	if isWorkflowManagedBinRuntimePath(lower) {
		return false
	}
	if workflowPathHasIgnoredDependencyOrVCSMetadata(lower) {
		return false
	}
	if strings.HasPrefix(lower, "docs/scratch/") {
		return true
	}
	for _, dir := range []string{
		".cache", "cache", "vendor", ".bin", "bin", "obj", "build",
		"dist", "target", "out", "coverage",
	} {
		if workflowPathHasSegment(lower, dir) {
			return true
		}
	}
	return false
}

func isWorkflowManagedBinRuntimePath(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	lower := strings.ToLower(rel)
	for _, dir := range []string{"bun-cache", "mcp", "mingit", "py", "tmp"} {
		root := ".bin/" + dir
		if lower == root || strings.HasPrefix(lower, root+"/") {
			return true
		}
	}
	return false
}

func workflowPathHasIgnoredDependencyOrVCSMetadata(rel string) bool {
	for _, dir := range []string{
		".git", ".hg", ".svn", "node_modules", ".yarn", ".pnpm-store", "bun-cache", "pods",
		".gradle", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
		".tox", ".nox", ".venv", "venv",
	} {
		if workflowPathHasSegment(strings.ToLower(rel), dir) {
			return true
		}
	}
	return false
}

func inspectWorkflowIgnoredSourceMarker(workspace, rel string) error {
	rel, err := normalizeWorkflowOwnedPath(rel)
	if err != nil {
		return fmt.Errorf("inspect ignored source marker: %w", err)
	}
	if workflowPathHasIgnoredDependencyOrVCSMetadata(rel) {
		return nil
	}
	base := path.Base(strings.ToLower(rel))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return nil
	}
	if workflowIsKnownSourceExtension(path.Ext(strings.ToLower(rel))) {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	parent, err := ops.ResolveContainedPath(workspace, filepath.FromSlash(path.Dir(rel)))
	if err != nil {
		return fmt.Errorf("resolve ignored runtime path %s: %w", rel, err)
	}
	abs := filepath.Join(parent, filepath.FromSlash(path.Base(rel)))
	info, err := os.Lstat(abs)
	if err != nil {
		return fmt.Errorf("inspect ignored runtime path %s: %w", rel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	if isWorkflowIgnoredDocsScratchPath(rel) {
		ext := strings.ToLower(path.Ext(rel))
		if info.Mode()&0o111 != 0 || ext == ".exe" || ext == ".com" {
			return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
		}
	}
	file, err := os.Open(abs)
	if err != nil {
		return fmt.Errorf("inspect ignored runtime path %s: %w", rel, err)
	}
	var prefix [2]byte
	n, readErr := io.ReadFull(file, prefix[:])
	closeErr := file.Close()
	if readErr != nil && readErr != io.ErrUnexpectedEOF && readErr != io.EOF {
		readErr = fmt.Errorf("inspect ignored runtime path %s: %w", rel, readErr)
		if closeErr != nil {
			return errors.Join(readErr, fmt.Errorf("close ignored runtime path %s: %w", rel, closeErr))
		}
		return readErr
	}
	if closeErr != nil {
		return fmt.Errorf("close ignored runtime path %s: %w", rel, closeErr)
	}
	if n == len(prefix) && prefix == [2]byte{'#', '!'} {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	return nil
}

func isWorkflowIgnoredDocsScratchPath(rel string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.ToSlash(rel)), "docs/scratch/")
}

func workflowIsKnownSourceExtension(ext string) bool {
	switch ext {
	case ".go", ".py", ".pyi", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx",
		".mts", ".cts", ".rs", ".c", ".h", ".cc", ".cpp", ".cxx", ".hh",
		".hpp", ".hxx", ".java", ".kt", ".kts", ".cs", ".csx", ".fs", ".fsx",
		".vb", ".vbs", ".sh", ".bash", ".zsh", ".fish", ".ksh", ".ps1",
		".psm1", ".psd1", ".bat", ".cmd", ".rb", ".rake", ".php", ".pl",
		".pm", ".lua", ".swift", ".scala", ".sc", ".dart", ".ex", ".exs",
		".erl", ".hrl", ".hs", ".lhs", ".clj", ".cljs", ".cljc", ".edn",
		".groovy", ".gradle", ".s", ".asm", ".sql", ".vue", ".svelte":
		return true
	default:
		return false
	}
}

func workflowWorkingTreePathMode(workspace, rel string) (string, error) {
	return workflowWorkingTreePathModeContext(context.Background(), workspace, rel)
}

func workflowWorkingTreePathModeContext(
	ctx context.Context,
	workspace, rel string,
) (string, error) {
	normalized, err := normalizeWorkflowOwnedPath(rel)
	if err != nil {
		return "", err
	}
	state, err := workflowReadWorkingTreeBatchState(ctx, workspace, []string{normalized})
	if err != nil {
		return "", err
	}
	return state.Modes[normalized], nil
}

func workflowGitEntryMode(raw []byte) string {
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		meta := record
		if tab := bytes.IndexByte(meta, '\t'); tab >= 0 {
			meta = meta[:tab]
		}
		fields := bytes.Fields(meta)
		if len(fields) > 0 {
			return string(fields[0])
		}
	}
	return ""
}

func boolCount(values ...bool) int {
	count := 0
	for _, value := range values {
		if value {
			count++
		}
	}
	return count
}

func workflowPrePRMergeBase(
	ctx context.Context,
	workspace, baseRef string,
	_ bool,
	head string,
) (string, error) {
	mergeBase, err := workflowGitOutput(ctx, workspace, "merge-base", baseRef, head)
	if err == nil && workflowHex40.MatchString(mergeBase) {
		return mergeBase, nil
	}
	if err == nil {
		return "", fmt.Errorf(
			"resolve base ref %q: git merge-base did not return one full OID; pass --base <ref>: %q",
			baseRef, mergeBase,
		)
	}
	return "", fmt.Errorf(
		"resolve base ref %q for %s: %w; pass --base <ref> pointing to a related commit",
		baseRef, head, err,
	)
}

func workflowPrePRLinuxMode(enabled, full bool) string {
	if !enabled {
		return "disabled"
	}
	if full {
		return "linux-ci-full"
	}
	return "linux-ci"
}

func workflowPrePROSArchToolFingerprint(argv []string) string {
	return workflowPrePROSArchToolFingerprintForWorkspace(".", argv)
}

func workflowPrePROSArchToolFingerprintForWorkspace(workspace string, argv []string) string {
	return workflowPrePROSArchToolFingerprintForWorkspaceContext(context.Background(), workspace, argv)
}

func workflowPrePROSArchToolFingerprintForWorkspaceContext(
	ctx context.Context,
	workspace string,
	argv []string,
) string {
	executable, _ := os.Executable()
	runnerPath := ""
	if len(argv) > 0 {
		runnerPath = workflowResolveFingerprintTool(workspace, argv[0])
	}
	linterPath := workflowResolveFingerprintTool(workspace, "golangci-lint")
	goPath := workflowResolveFingerprintTool(workspace, "go")
	values := []string{
		"goos=" + runtime.GOOS,
		"goarch=" + runtime.GOARCH,
		"gsd=" + workflowFingerprintToolStateContext(ctx, executable, nil),
		"runner=" + workflowFingerprintToolStateContext(ctx, runnerPath, []string{"--version"}),
		"linter=" + workflowFingerprintToolStateContext(ctx, linterPath, []string{"version"}),
		"go=" + workflowFingerprintToolStateContext(ctx, goPath, []string{"version"}),
		strings.Join(argv, "\x00"),
	}
	environment := os.Environ()
	sort.Strings(environment)
	for _, entry := range environment {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			name, value = entry, ""
		}
		if workflowSensitiveEnvironmentName(name) {
			sum := sha256.Sum256([]byte(value))
			value = "sha256:" + fmt.Sprintf("%x", sum[:])
		}
		values = append(values, "env="+name+"="+value)
	}
	goenv := strings.TrimSpace(os.Getenv("GOENV"))
	if goenv == "" {
		if configDir, err := os.UserConfigDir(); err == nil {
			goenv = filepath.Join(configDir, "go", "env")
		}
	}
	if goenv != "" && goenv != "off" {
		values = append(values, "GOENV_FILE="+workflowFileBytesFingerprint(goenv))
	}
	sum := sha256.Sum256([]byte(strings.Join(values, "\x00")))
	return fmt.Sprintf("%x", sum[:])
}

func workflowPrePRExecutionFingerprint(
	ctx context.Context,
	workspace string,
	argv []string,
	linuxEnabled bool,
	cfg preprci.PrePRConfig,
) (string, preprci.GuestRunner, error) {
	hostFingerprint := workflowPrePROSArchToolFingerprintForWorkspaceContext(ctx, workspace, argv)
	if !linuxEnabled {
		return hostFingerprint, nil, nil
	}
	guest, err := resolveWorkflowLinuxGuest(ctx, workspace, cfg)
	if err != nil {
		return "", nil, fmt.Errorf("resolve selected Linux guest: %w", err)
	}
	guestFingerprint, err := fingerprintWorkflowLinuxGuest(ctx, workspace, guest)
	if err != nil {
		return "", nil, fmt.Errorf("fingerprint selected Linux guest: %w", err)
	}
	if !workflowHex64.MatchString(guestFingerprint) {
		return "", nil, errors.New("selected Linux guest fingerprint is not a SHA-256 digest")
	}
	sum := sha256.Sum256([]byte(
		"host-os-arch-tool\x00" + hostFingerprint + "\x00linux-guest\x00" + guestFingerprint,
	))
	return fmt.Sprintf("%x", sum[:]), guest, nil
}

func workflowResolveFingerprintTool(workspace, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	resolved, err := exec.LookPath(name)
	if err != nil && (strings.ContainsAny(name, `/\`) || filepath.IsAbs(name)) {
		candidate := name
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(workspace, candidate)
		}
		resolved, err = filepath.Abs(candidate)
	}
	if err != nil {
		return ""
	}
	absolute, err := filepath.Abs(resolved)
	if err == nil {
		resolved = absolute
	}
	if actual, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = actual
	}
	return filepath.Clean(resolved)
}

func workflowFingerprintToolState(filename string, versionArgs []string) string {
	return workflowFingerprintToolStateContext(context.Background(), filename, versionArgs)
}

func workflowFingerprintToolStateContext(
	parent context.Context,
	filename string,
	versionArgs []string,
) string {
	bytesFingerprint := workflowFileBytesFingerprint(filename)
	if filename == "" || len(versionArgs) == 0 {
		return bytesFingerprint
	}
	return bytesFingerprint + ":version=" + workflowToolVersionFingerprint(parent, filename, versionArgs)
}

func workflowToolVersionFingerprint(parent context.Context, filename string, args []string) string {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	argv := append([]string{filename}, args...)
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{filename},
		Argv:           argv,
		Dir:            ".",
		MaxOutputBytes: 16 << 10,
		WorkspaceRoot:  ".",
	})
	limited := truncateWorkflowUTF8(string(append(result.Stdout, result.Stderr...)), 16<<10)
	status := "ok"
	if ctx.Err() != nil {
		status = ctx.Err().Error()
	} else if err != nil {
		status = err.Error()
	}
	sum := sha256.Sum256([]byte(status + "\x00" + limited))
	return fmt.Sprintf("%x", sum[:])
}

func workflowSensitiveEnvironmentName(name string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(name))
	for _, marker := range []string{
		"TOKEN",
		"SECRET",
		"PASSWORD",
		"PASSWD",
		"CREDENTIAL",
		"PRIVATE_KEY",
		"API_KEY",
		"ACCESS_KEY",
		"_KEY",
		"AUTH",
		"AUTHORIZATION",
		"BEARER",
		"COOKIE",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func workflowFileBytesFingerprint(filename string) string {
	if strings.TrimSpace(filename) == "" {
		return "unresolved"
	}
	file, err := os.Open(filename)
	if err != nil {
		return filename + ":unreadable:" + err.Error()
	}
	defer func() { _ = file.Close() }()
	digest := sha256.New()
	size, err := io.Copy(digest, file)
	if err != nil {
		return filename + ":unreadable:" + err.Error()
	}
	return fmt.Sprintf("%s:%d:%x", filename, size, digest.Sum(nil))
}

func validateWorkflowRequiredLinuxStatus(enabled bool, status string) error {
	if enabled && status == preprci.IsolatedLinuxUnavailable {
		return errors.New("enabled isolated Linux runtime returned ISOLATED_LINUX_UNAVAILABLE")
	}
	return nil
}

func resolveWorkflowLinuxMode(opts workflowOptions, cfg preprci.PrePRConfig) (bool, bool, error) {
	requireRuntime := opts.requireLinux || cfg.RequireLinuxRuntime
	enabled := cfg.LinuxCI
	if opts.linuxCI || opts.linuxCIFull {
		enabled = true
	} else if opts.noLinuxCI {
		enabled = false
	}
	if requireRuntime && opts.noLinuxCI {
		return false, false, errors.New("runtime is required by CLI or workflow.pre_pr, so --no-linux-ci is contradictory")
	}
	return enabled || requireRuntime, requireRuntime, nil
}

func resolveWorkflowPrePRFullMode(opts workflowOptions, cfg preprci.PrePRConfig) bool {
	return opts.linuxCIFull || cfg.Full
}

func buildWorkflowPrePRCheckRequest(
	opts workflowOptions,
	cfg preprci.PrePRConfig,
	mergeBase string,
) preprci.CheckRequest {
	return preprci.CheckRequest{
		WorkspaceRoot:  opts.workspace,
		DeltaWorkspace: opts.workspace,
		MergeBase:      mergeBase,
		Full:           resolveWorkflowPrePRFullMode(opts, cfg),
	}
}

func runWorkflowLinuxCIWithSelectedGuest(
	ctx context.Context,
	workspace, head, baseRef string,
	full bool,
	cfg preprci.PrePRConfig,
	guest preprci.GuestRunner,
	partitions ...preprci.CheckRequest,
) (string, error) {
	if guest == nil {
		return preprci.IsolatedLinuxUnavailable, errors.New("selected Linux guest is nil")
	}
	full = full || cfg.Full
	cfg.Full = full
	snapshot, err := preprci.CreateContainedSnapshot(ctx, workspace, head, cfg)
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	defer func() { _ = preprci.RemoveContainedSnapshot(workspace, snapshot) }()
	if err := runWorkflowLinuxHostCI(ctx, workspace, snapshot, baseRef, full, cfg); err != nil {
		return preprci.IsolatedLinuxExecutedFail, err
	}
	return runWorkflowLinuxCIPreparedGuestWithConfig(
		ctx, workspace, snapshot, baseRef, full, cfg, guest, partitions...,
	)
}

func runWorkflowLinuxCIInGuest(ctx context.Context, workspace, head string, full, requireRuntime bool, guest preprci.GuestRunner) (string, error) {
	cfg := preprci.PrePRConfig{RequireLinuxRuntime: requireRuntime, Full: full}
	snapshot, err := preprci.CreateContainedSnapshot(ctx, workspace, head, cfg)
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	defer func() { _ = preprci.RemoveContainedSnapshot(workspace, snapshot) }()
	if err := runWorkflowLinuxHostCI(ctx, workspace, snapshot, "HEAD", full, cfg); err != nil {
		return preprci.IsolatedLinuxExecutedFail, err
	}
	return runWorkflowLinuxCIPreparedGuestWithConfig(ctx, workspace, snapshot, "HEAD", full, cfg, guest)
}

func runWorkflowLinuxHostCI(ctx context.Context, workspace, snapshot, baseRef string, full bool, cfg preprci.PrePRConfig) error {
	generic, err := preprci.RunGenericCIGates(ctx, workspace, baseRef)
	if err != nil {
		return err
	}
	if !generic.Pass {
		return fmt.Errorf("generic CI gates failed: %s", strings.Join(generic.Errors, "; "))
	}
	targets, err := preprci.DiscoverAdapterTargets(snapshot, []preprci.Adapter{preprci.GolangAdapter{}})
	if err != nil {
		return err
	}
	for _, target := range targets {
		if target.AdapterID != "golang" || !preprci.AdapterEnabled(cfg, "golang") {
			continue
		}
		adapter := preprci.GolangAdapter{}
		req := preprci.CheckRequest{WorkspaceRoot: snapshot, DeltaWorkspace: workspace, MergeBase: baseRef, Full: full}
		host, err := adapter.RunHostChecks(ctx, target, req)
		if err != nil {
			return err
		}
		if !host.HostPass {
			return errors.New("go host CI checks failed")
		}
	}
	return nil
}

func runWorkflowLinuxCIPreparedGuestWithConfig(
	ctx context.Context,
	workspace, snapshot, baseRef string,
	full bool,
	cfg preprci.PrePRConfig,
	guest preprci.GuestRunner,
	partitions ...preprci.CheckRequest,
) (string, error) {
	targets, err := preprci.DiscoverAdapterTargets(snapshot, []preprci.Adapter{preprci.GolangAdapter{}})
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	ran := false
	for _, target := range targets {
		if target.AdapterID != "golang" || !preprci.AdapterEnabled(cfg, "golang") {
			continue
		}
		ran = true
		if len(partitions) == 0 {
			argv := []string{"go", "test", "-race", "-count=1", "./..."}
			result, execErr := guest.Exec(ctx, preprci.GuestExecSpec{
				Allowlist:     []string{"go"},
				Argv:          argv,
				Dir:           target.ModuleRootRel,
				Env:           preprci.ChildEnvironment(snapshot),
				WorkspaceRoot: snapshot,
			})
			if execErr != nil {
				status := preprci.IsolatedLinuxUnavailable
				if !cfg.RequireLinuxRuntime {
					return status, nil
				}
				return status, execErr
			}
			if result.ExitCode != 0 {
				return preprci.IsolatedLinuxExecutedFail, fmt.Errorf("isolated Linux Go tests exited %d", result.ExitCode)
			}
			continue
		}
		req := partitions[0]
		req.WorkspaceRoot = snapshot
		req.DeltaWorkspace = workspace
		req.MergeBase = baseRef
		req.Full = full
		environment, known, err := preprci.ResolveLinuxGuestGoEnvironment(
			ctx, snapshot, guest,
		)
		if err != nil {
			return preprci.IsolatedLinuxUnavailable, fmt.Errorf(
				"resolve selected Linux guest Go environment: %w", err,
			)
		}
		if known {
			req.GOOS = environment.GOOS
			req.GOARCH = environment.GOARCH
			req.GOVERSION = environment.GOVERSION
			req.GOFLAGS = environment.GOFLAGS
			req.CGOEnabled = environment.CGOEnabled
			req.GoReleaseTags = environment.ReleaseTags
			req.GoToolTags = environment.ToolTags
			req.GoEnvironmentResolved = true
		} else {
			req.UnfilteredGoSuite = true
		}
		if target.ModuleRootRel != "." {
			req.FullSuiteFallback = true
			req.ImpactedTests = []string{"./..."}
			req.ZeroEdgeTests = nil
			req.SelectedTests = nil
		}
		failureSummary, _, err := runWorkflowTwoPhaseGoTestsRecovering(
			ctx,
			workflowZeroEdgeFlakeLane{
				Name:         "wsl",
				Runner:       guest,
				Target:       target,
				CheckRequest: req,
				Flags:        []string{"-race"},
			},
			req.ZeroEdgeTests,
			nil,
		)
		if err != nil {
			status := preprci.IsolatedLinuxExecutedFail
			if len(failureSummary.FailedPackages) == 0 &&
				!failureSummary.HasDataRace &&
				!failureSummary.HasBuildOrTimeoutError &&
				!strings.Contains(err.Error(), ": exit ") {
				status = preprci.IsolatedLinuxUnavailable
			}
			if status == preprci.IsolatedLinuxUnavailable && !cfg.RequireLinuxRuntime {
				return status, nil
			}
			return status, err
		}
	}
	if !ran {
		if cfg.RequireLinuxRuntime {
			return preprci.IsolatedLinuxUnavailable, errors.New("no isolated Linux adapter target found")
		}
		return preprci.IsolatedLinuxUnavailable, nil
	}
	return preprci.IsolatedLinuxExecutedPass, nil
}

func workflowTaskReceipts(workspace string) ([]*os.Root, error) {
	paths := []string{
		filepath.Join(workspace, ".gsd", "runtime", "task-digests"),
		filepath.Join(workspace, ".gsd", "runtime", "receipts"),
	}
	roots := make([]*os.Root, 0, len(paths))
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o700); err != nil {
			for _, r := range roots {
				_ = r.Close()
			}
			return nil, err
		}
		root, err := os.OpenRoot(p)
		if err != nil {
			for _, r := range roots {
				_ = r.Close()
			}
			return nil, err
		}
		roots = append(roots, root)
	}
	return roots, nil
}

func writeWorkflowTaskArtifacts(workspace, taskID string, digest any, receipt workflowTaskReceipt) error {
	roots, err := workflowTaskReceipts(workspace)
	if err != nil {
		return err
	}
	for _, root := range roots {
		defer func(r *os.Root) { _ = r.Close() }(root)
	}
	encoded, _, err := toon.EncodeAdaptive(digest)
	if err != nil {
		return err
	}
	if outputshape.EstimateTokens(string(encoded)) > workflowDigestTokens {
		m := map[string]any{
			"schema_version": "1.0.0", "shipment_id": receipt.ShipmentID, "task_id": receipt.TaskID,
			"head_sha": receipt.HeadSHA, "owned_paths_digest": receipt.OwnedPathsDigest,
			"passed": receipt.Passed, "docs_only": receipt.DocsOnly,
		}
		encoded, _, err = toon.EncodeAdaptive(m)
		if err != nil {
			return err
		}
	}
	if outputshape.EstimateTokens(string(encoded)) > workflowDigestTokens {
		return fmt.Errorf("task digest exceeds %d-token budget", workflowDigestTokens)
	}
	if _, err := toon.DecodeAdaptive(encoded); err != nil {
		return fmt.Errorf("verify task digest: %w", err)
	}
	digestPath := filepath.Join(workspace, ".gsd", "runtime", "task-digests", taskID+".toon")
	if err := ops.AtomicWriteFile(digestPath, append(encoded, '\n'), 0o600); err != nil {
		return err
	}
	return writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json"), receipt)
}

func writeWorkflowJSON(workspace, rel string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	resolved, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return err
	}
	return ops.AtomicWriteFile(resolved, raw, 0o600)
}

func readWorkflowJSON(workspace, rel string, value any) error {
	raw, _, err := ops.ReadContainedReviewFile(workspace, rel, workflowReadLimit)
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return errors.New("receipt is not valid UTF-8")
	}
	return json.Unmarshal(raw, value)
}

func readWorkflowBoundedReceiptJSON(workspace, rel string, value any) error {
	raw, _, err := ops.ReadContainedReviewFile(workspace, rel, workflowReceiptMaxBytes)
	if err != nil {
		return err
	}
	parsed := ops.ParseBoundedJSON(
		raw,
		rel,
		ops.BoundedLimits{
			MaxBytes: workflowReceiptMaxBytes,
			MaxDepth: workflowReceiptMaxDepth,
		},
	)
	if parsed.Quarantine != nil {
		return fmt.Errorf(
			"receipt JSON quarantined (%s): %s",
			parsed.Quarantine.Reason,
			parsed.Quarantine.Detail,
		)
	}
	canonical, err := json.Marshal(parsed.Value)
	if err != nil {
		return fmt.Errorf("encode validated receipt JSON: %w", err)
	}
	if err := json.Unmarshal(canonical, value); err != nil {
		return fmt.Errorf("decode validated receipt JSON: %w", err)
	}
	return nil
}

func appendWorkflowJSONL(workspace, rel string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	resolved, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(resolved))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(filepath.Base(resolved), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := ops.InspectRegularSingleLinkFile(file); err != nil {
		_ = file.Close()
		return err
	}
	_, writeErr := file.Write(append(raw, '\n'))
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

func shapeWorkflowOutput(stdout, stderr, workspace string) string {
	shaped, _ := shapeWorkflowOutputWithSavings(stdout, stderr, workspace)
	return shaped
}

func shapeWorkflowOutputWithSavings(stdout, stderr, workspace string) (string, int) {
	raw := strings.TrimSpace(stdout)
	if stderr != "" {
		if raw != "" {
			raw += "\n"
		}
		raw += stderr
	}
	safe := strings.ToValidUTF8(shipmentclose.Redact(raw), "\uFFFD")
	shaped := outputshape.Shape(safe, outputshape.Options{
		Kind: outputshape.ToolKindGoTest, MaxTokens: workflowOutputTokens,
		DisableSpill: true, WorkspaceRoot: workspace,
	})
	out := strings.ToValidUTF8(shaped.Shaped, "\uFFFD")
	if len(out) > workflowOutputTokens*4 {
		out = truncateWorkflowUTF8(out, workflowOutputTokens*4)
	}
	for outputshape.EstimateTokens(out) > workflowOutputTokens && len(out) > 0 {
		limit := len(out) - minWorkflow(4, len(out))
		out = truncateWorkflowUTF8(out, limit)
	}
	return out, max(outputshape.EstimateTokens(safe)-outputshape.EstimateTokens(out), 0)
}

func workflowTOONSavings(value any) int {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	encoded, _, err := toon.EncodeAdaptive(value)
	if err != nil {
		return 0
	}
	return max(outputshape.EstimateTokens(string(raw))-outputshape.EstimateTokens(string(encoded)), 0)
}

func truncateWorkflowUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func parseWorkflowRunner(command string) ([]string, error) {
	argv, err := gates.SplitCommandArgv(command)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, errors.New("runner command must not be empty")
	}
	allowed := false
	for _, name := range workflowRunnerNames {
		if argv[0] == name {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("runner executable %q is not allowlisted", argv[0])
	}
	return argv, nil
}

func workflowPrePRRunner(workspace, requested string, requestedProvided bool) ([]string, error) {
	configured, err := workflowConfiguredTestCommand(workspace)
	if err != nil {
		return nil, err
	}
	expected, err := parseWorkflowRunner(configured)
	if err != nil {
		return nil, fmt.Errorf("configured test.command: %w", err)
	}
	if err := validateWorkflowFullSuiteRunner(expected); err != nil {
		return nil, fmt.Errorf("configured test.command: %w", err)
	}
	if !requestedProvided {
		return expected, nil
	}
	actual, err := parseWorkflowRunner(requested)
	if err != nil {
		return nil, err
	}
	if err := validateWorkflowFullSuiteRunner(actual); err != nil {
		return nil, err
	}
	if !workflowArgvEqual(actual, expected) {
		return nil, fmt.Errorf("--runner must match configured test.command argv exactly: %q", configured)
	}
	return actual, nil
}

func workflowArgvEqual(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	for i := range actual {
		if actual[i] != expected[i] {
			return false
		}
	}
	return true
}

func workflowConfiguredTestCommand(workspace string) (string, error) {
	const rel = ".gsd/workspace-profile.yaml"
	profilePath, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return "", err
	}
	info, statErr := os.Lstat(profilePath)
	if errors.Is(statErr, os.ErrNotExist) {
		return "go test ./...", nil
	}
	if statErr != nil {
		return "", statErr
	}
	if !info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(profilePath) {
		return "", errors.New("workspace profile is not a safe regular file")
	}
	raw, _, err := ops.ReadContainedReviewFile(workspace, rel, workflowReadLimit)
	if err != nil {
		return "", err
	}
	var profile struct {
		Test struct {
			Command string `yaml:"command"`
		} `yaml:"test"`
	}
	if err := yaml.Unmarshal(raw, &profile); err != nil {
		return "", fmt.Errorf("parse workspace profile: %w", err)
	}
	command := strings.TrimSpace(profile.Test.Command)
	if command == "" {
		return "", errors.New("workspace profile test.command is missing")
	}
	return command, nil
}

func validateWorkflowFullSuiteRunner(argv []string) error {
	if len(argv) == 0 {
		return errors.New("runner command is empty")
	}
	for i, arg := range argv[1:] {
		lower := strings.ToLower(arg)
		pythonModule := (argv[0] == "python" || argv[0] == "python3") && i == 0 && lower == "-m"
		if strings.ContainsAny(arg, ";&|`") || strings.HasPrefix(lower, "$(") ||
			lower == "-c" || lower == "--eval" || lower == "--list-tests" || lower == "--listtests" ||
			lower == "--collect-only" || lower == "--passwithnotests" ||
			lower == "--only-changed" || lower == "--onlychanged" || lower == "--watch" ||
			lower == "--findrelatedtests" || lower == "--run-tests-by-path" || lower == "--runtestsbypath" ||
			lower == "--filter" || strings.HasPrefix(lower, "--filter=") || lower == "--exact" ||
			lower == "--deselect" || strings.HasPrefix(lower, "--deselect=") ||
			lower == "--ignore" || strings.HasPrefix(lower, "--ignore=") ||
			lower == "--lf" || lower == "--ff" || lower == "--failed-first" || lower == "--last-failed" ||
			lower == "--testnamepattern" || lower == "--testpathpattern" || lower == "--test-name-pattern" ||
			lower == "--test-path-pattern" || lower == "-t" || strings.HasPrefix(lower, "-t=") ||
			lower == "--test" || strings.HasPrefix(lower, "--test=") || lower == "--tests" || strings.HasPrefix(lower, "--tests=") ||
			strings.HasPrefix(lower, "-dtest=") || strings.HasPrefix(lower, "-dit.test=") ||
			lower == "-k" || strings.HasPrefix(lower, "-k=") || (!pythonModule && lower == "-m") || strings.HasPrefix(lower, "-m=") ||
			lower == "--grep" || strings.HasPrefix(lower, "--grep=") {
			return fmt.Errorf("runner contains shell, eval, filtered, or no-op syntax %q", arg)
		}
	}
	switch argv[0] {
	case "go":
		if len(argv) < 3 || argv[1] != "test" {
			return errors.New("Go pre-PR runner must be a full `go test ./...` command")
		}
		foundAll := false
		allowValue := false
		for _, arg := range argv[2:] {
			lower := strings.ToLower(arg)
			if allowValue {
				allowValue = false
				continue
			}
			switch {
			case arg == "./...":
				foundAll = true
			case arg == "-count", arg == "-timeout", arg == "-tags":
				allowValue = true
			case strings.HasPrefix(lower, "-run"), strings.HasPrefix(lower, "-skip"), strings.HasPrefix(lower, "-list"):
				return fmt.Errorf("Go runner contains a test selector %q", arg)
			case strings.HasPrefix(arg, "-"):
				continue
			default:
				return fmt.Errorf("Go runner contains a scoped package or operand %q", arg)
			}
		}
		if !foundAll {
			return errors.New("Go pre-PR runner must include ./...")
		}
	case "python", "python3":
		if len(argv) < 3 || argv[1] != "-m" || argv[2] != "pytest" {
			return errors.New("Python pre-PR runner must execute pytest as a module")
		}
		for _, arg := range argv[3:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("Python runner contains a scoped test operand %q", arg)
			}
		}
	case "pytest":
		for _, arg := range argv[1:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("pytest runner contains a scoped test operand %q", arg)
			}
		}
	case "npm", "pnpm", "yarn", "bun":
		if len(argv) < 2 {
			return errors.New("JavaScript pre-PR runner is missing its test command")
		}
		testIndex := 1
		if argv[0] == "npm" && argv[1] == "run" {
			testIndex = 2
		}
		if testIndex >= len(argv) || argv[testIndex] != "test" {
			return errors.New("JavaScript pre-PR runner must execute the test script")
		}
		for _, arg := range argv[testIndex+1:] {
			if arg != "--" && !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("JavaScript runner contains a scoped test operand %q", arg)
			}
		}
	case "npx":
		if len(argv) < 3 || argv[1] != "vitest" || argv[2] != "run" {
			return errors.New("npx pre-PR runner must execute `vitest run`")
		}
		for _, arg := range argv[3:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("Vitest runner contains a scoped test operand %q", arg)
			}
		}
	case "cargo":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("Cargo pre-PR runner must execute `cargo test`")
		}
	case "dotnet":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("dotnet pre-PR runner must execute `dotnet test`")
		}
	case "mvn", "mvnw":
		if len(argv) < 2 || (argv[1] != "test" && argv[1] != "verify") {
			return errors.New("Maven pre-PR runner must execute test or verify")
		}
	case "gradle", "gradlew":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("Gradle pre-PR runner must execute the test task")
		}
	}
	return nil
}

func workflowShipmentFeatureID(workspace, shipmentID string) (string, error) {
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
				features = uniqueWorkflowStrings(features)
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

func emitWorkflowValue(value any, format string, stdout, stderr io.Writer) int {
	var raw []byte
	var err error
	switch format {
	case "toon":
		raw, _, err = toon.EncodeAdaptive(value)
	case "json":
		raw, err = json.MarshalIndent(value, "", "  ")
	case "text":
		raw, err = json.Marshal(value)
	default:
		err = fmt.Errorf("unsupported format %q", format)
	}
	if err != nil {
		writef(stderr, "encode workflow output: %v\n", err)
		return 2
	}
	writeln(stdout, string(raw))
	return 0
}

func emitCloseBundleOutcome(format string, outcome shipmentclose.CascadeCloseOutcome, stdout, stderr io.Writer) int {
	payload := formatCascadeCloseJSON("close-bundle", outcome)
	switch format {
	case "json":
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
		return outcome.ExitCode
	case "toon":
		raw, _, err := toon.EncodeAdaptive(payload)
		if err != nil {
			writeln(stderr, err.Error())
			return 2
		}
		writeln(stdout, string(raw))
		return outcome.ExitCode
	case "text":
		stream := stdout
		if outcome.ExitCode != 0 && outcome.ExitCode != 3 && outcome.ExitCode != 9 {
			stream = stderr
		}
		writef(stream, "close-bundle — exit %d: %s\n", outcome.ExitCode, outcome.Message)
		return outcome.ExitCode
	default:
		writef(stderr, "--format must be toon, json, or text (got %q)\n", format)
		return 2
	}
}

func splitWorkflowCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
		if p != "" {
			out = append(out, p)
		}
	}
	return uniqueWorkflowStrings(out)
}

func uniqueWorkflowStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	a = uniqueWorkflowStrings(a)
	b = uniqueWorkflowStrings(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

func minWorkflow(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func workflowFailure(stderr io.Writer, phase, message string) int {
	writef(stderr, "%s: %s\n", phase, shipmentclose.Redact(message))
	return 1
}
