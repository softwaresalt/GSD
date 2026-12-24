package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
)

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
	MembershipRef string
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
	reviewReceipt   review.ReviewCycleReceipt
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
	reviewReceiptPath, err := safefs.ResolveContainedPath(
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
		var storedReviewReceipt review.ReviewCycleReceipt
		if err := readWorkflowBoundedReceiptJSON(workspace, rel, &storedReviewReceipt); err != nil {
			return nil, fmt.Errorf("load review-cycle receipt %s: %w", shipmentID, err)
		}
		validatedReviewReceipt, err := review.ReadReviewCycleReceipt(ctx, workspace, shipmentID)
		if err != nil {
			return nil, fmt.Errorf("load review-cycle receipt %s: %w", shipmentID, err)
		}
		if !reflect.DeepEqual(storedReviewReceipt, validatedReviewReceipt) {
			return nil, fmt.Errorf("load review-cycle receipt %s: bounded and semantic projections differ", shipmentID)
		}
		batch.reviewReceipt = validatedReviewReceipt
		batch.reviewReceiptOK = true
		if err := batch.retainHistoricalMetadata(
			"review:"+shipmentID, validatedReviewReceipt.SchemaVersion, validatedReviewReceipt.ShipmentID,
			validatedReviewReceipt.SubjectID, validatedReviewReceipt.BaseOID, validatedReviewReceipt.Cycle1HeadOID,
			strings.Join(validatedReviewReceipt.FixCommits, "\x00"),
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
		rel = filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", taskID+".json")
		var storedDuckReceipt workflowRubberDuckReceipt
		if err := readWorkflowBoundedReceiptJSON(workspace, rel, &storedDuckReceipt); err != nil {
			if !skipRubber || !os.IsNotExist(err) {
				return nil, fmt.Errorf("load rubber-duck receipt %s: %w", taskID, err)
			}
		} else {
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
		memberIDs = UniqueStrings(memberIDs)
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
			result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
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
	result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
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
		normalized, err := NormalizeOwnedPath(raw)
		if err != nil {
			return "", err
		}
		paths = append(paths, normalized)
	}
	paths = UniqueStrings(paths)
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
	if len(request.SkillCEvidencePaths) > 0 && !EqualStrings(request.SkillCEvidencePaths, owned) {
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
	receipt, err := review.ReadReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID)
	if err != nil {
		return fmt.Errorf("load durable review receipt: %w", err)
	}
	for _, commit := range receipt.FixCommits {
		if commit == request.FixCommitSHA {
			return nil
		}
	}
	receipt.FixCommits = append(receipt.FixCommits, request.FixCommitSHA)
	if _, err := review.WriteReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID, receipt); err != nil {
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
	if !EqualStrings(changed, workflowUniquePathsPreservingOrder(request.ChangedPaths)) {
		return errors.New("review receipt changed paths do not match the committed closure delta")
	}
	owned, err := workflowShipmentHistoricalOwnedPathUnion(
		ctx, request.Workspace, request.ShipmentID, request.FixCommitSHA,
		request.MembershipRef,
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
	currentHead, err := ResolveCommit(ctx, workspace, "HEAD")
	if err != nil {
		return fmt.Errorf("resolve receipt HEAD: %w", err)
	}
	if err := writeWorkflowReviewReceipt(ctx, workflowReviewReceiptWriterRequest{
		Workspace: workspace, ShipmentID: shipmentID, FixCommitSHA: anchorSHA,
		MembershipRef: currentHead, ChangedPaths: changed,
		ClosureSource: "in_branch_close_bundle",
	}); err != nil {
		return fmt.Errorf("write durable review receipt: %w", err)
	}
	return nil
}

func precheckInBranchWorkflowReviewReceipt(
	ctx context.Context,
	workspace, shipmentID, anchorSHA string,
) (string, error) {
	currentHead, err := ResolveCommit(ctx, workspace, "HEAD")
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
		MembershipRef: currentHead, ChangedPaths: anchorPaths,
		ClosureSource: "in_branch_close_bundle",
	}
	if err := validateWorkflowReviewReceiptRequest(ctx, request); err != nil {
		return "", err
	}
	carryForwardPaths, err := workflowCommittedChangedPaths(ctx, workspace, anchorSHA, currentHead)
	if err != nil {
		return "", fmt.Errorf("derive post-anchor carry-forward delta: %w", err)
	}
	roots, err := review.ResolveReviewProseRoots(workspace)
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
	var residualBacklogPaths []string
	for _, rel := range carryForwardPaths {
		if relBacklog != "" &&
			(rel == path.Join(relBacklog, "stash.jsonl") ||
				rel == path.Join(relBacklog, "archive", "stash.jsonl")) {
			continue
		}
		if relBacklog != "" &&
			(rel == relBacklog || strings.HasPrefix(rel, relBacklog+"/")) {
			residualBacklogPaths = append(residualBacklogPaths, rel)
			continue
		}
		mode, err := workflowWorkingTreePathModeContext(ctx, workspace, rel)
		if err != nil {
			return "", fmt.Errorf("resolve post-anchor path %s: %w", rel, err)
		}
		if isWorkflowPureProsePath(roots, rel, mode) {
			continue
		}
		return "", fmt.Errorf(
			"post-anchor carry-forward path %s is not validated documentation or flake disposition",
			rel,
		)
	}
	if err := workflowLifecycleCarryForwardCheck(
		ctx, workspace, relBacklog, anchorSHA, currentHead, residualBacklogPaths,
	); err != nil {
		refusedPath := ""
		var refusal *workflowLifecycleRefusal
		if errors.As(err, &refusal) {
			refusedPath = refusal.path
		} else if len(residualBacklogPaths) > 0 {
			refusedPath = residualBacklogPaths[0]
		}
		return "", fmt.Errorf(
			"post-anchor carry-forward path %q is not validated documentation or flake disposition: %w",
			refusedPath, err,
		)
	}
	return currentHead, nil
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
	receipt := review.ReviewCycleReceipt{}
	if request.Batch != nil {
		if !request.Batch.reviewReceiptOK {
			return errors.New("commit is not sibling-attested and durable review receipt is unavailable")
		}
		receipt = request.Batch.reviewReceipt
	} else {
		var err error
		receipt, err = review.ReadReviewCycleReceipt(ctx, request.Workspace, request.ShipmentID)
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
				continue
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
	workspace, shipmentID, commit, membershipRef string,
) (map[string]bool, error) {
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog = filepath.ToSlash(relBacklog)
	manifest, err := workflowHistoricalShipmentManifestIDsContext(
		ctx, workspace, relBacklog, shipmentID, commit,
	)
	if err != nil {
		return nil, fmt.Errorf("read shipment manifest: %w", err)
	}
	union := make(map[string]bool)
	taskCount := 0
	if membershipRef == "" {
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

	membershipManifest, err := workflowHistoricalShipmentManifestIDsContext(
		ctx, workspace, relBacklog, shipmentID, membershipRef,
	)
	if err != nil {
		return nil, fmt.Errorf("read shipment membership manifest: %w", err)
	}
	anchorMembers := stringSet(manifest)
	for _, memberID := range membershipManifest {
		if !workflowTaskPattern.MatchString(memberID) {
			continue
		}
		_, anchorMember := anchorMembers[memberID]
		found, _, raw, err := workflowHistoricalTaskRecord(
			ctx, workspace, relBacklog, memberID, commit, !anchorMember,
		)
		if err != nil {
			return nil, fmt.Errorf("read manifest task %s at %s: %w", memberID, commit, err)
		}
		if !found {
			if anchorMember {
				return nil, fmt.Errorf(
					"load manifest task %s File Budget at %s: task %s file is not present at %s",
					memberID, commit, memberID, commit,
				)
			}
			continue
		}
		if !anchorMember {
			// The anchor commit must not author or change the record that
			// would authorize its own delta: the record has to exist, unchanged,
			// at the anchor's parent (before the code).
			parentFound, _, parentRaw, err := workflowHistoricalTaskRecord(
				ctx, workspace, relBacklog, memberID, commit+"^", true,
			)
			if err != nil {
				return nil, fmt.Errorf("read manifest task %s at the parent of %s: %w", memberID, commit, err)
			}
			if !parentFound || !bytes.Equal(parentRaw, raw) {
				continue
			}
			frontmatter, err := workflowMarkdownFrontmatter(raw)
			if err != nil {
				return nil, fmt.Errorf("parse manifest task %s at %s: %w", memberID, commit, err)
			}
			var record struct {
				Status string `yaml:"status"`
			}
			if err := yaml.Unmarshal(frontmatter, &record); err != nil {
				return nil, fmt.Errorf("parse manifest task %s frontmatter at %s: %w", memberID, commit, err)
			}
			switch strings.ToLower(strings.TrimSpace(record.Status)) {
			case "queued", "active", "blocked", "review":
				// A recognized non-terminal status: the planned budget existed
				// before the code. Missing or unknown statuses fail closed.
			default:
				continue
			}
		}
		taskCount++
		body, err := workflowMarkdownBody(raw)
		if err != nil {
			return nil, fmt.Errorf("parse manifest task %s at %s: %w", memberID, commit, err)
		}
		owned, err := parseWorkflowFileBudget(body)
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

func workflowHistoricalTaskRecord(
	ctx context.Context,
	workspace, relBacklog, taskID, commit string,
	queueOnlyRegular bool,
) (found bool, location string, raw []byte, err error) {
	paths := []string{
		path.Join(relBacklog, "queue", taskID+".md"),
		path.Join(relBacklog, "archive", taskID+".md"),
	}
	tree, err := workflowReadGitPathsAtRevision(ctx, workspace, commit, paths, true)
	if err != nil {
		return false, "", nil, err
	}
	for _, rel := range paths {
		entry, exists := tree.Entries[rel]
		if !exists {
			continue
		}
		location = path.Base(path.Dir(rel))
		if queueOnlyRegular &&
			(location != "queue" || entry.Type != "blob" || entry.Mode != "100644") {
			return false, location, nil, nil
		}
		blob, ok := tree.blob(rel)
		if !ok {
			if !queueOnlyRegular {
				continue
			}
			return false, location, nil, nil
		}
		return true, location, blob, nil
	}
	return false, "", nil, nil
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
	resolved, err := ResolveCommit(ctx, workspace, commit)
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
