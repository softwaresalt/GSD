package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
)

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
	rel, err := NormalizeOwnedPath(string(raw[tab+1:]))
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
		result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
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
	unique := UniqueStrings(objectIDs)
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
		result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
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
			blob := make([]byte, blobEnd-offset)
			copy(blob, result.Stdout[offset:blobEnd])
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

// CodeTreeOID hashes canonical Git tree entries, ignoring only operational evidence.
// Each entry retains its path, object ID and mode, so renames and mode changes matter.
func CodeTreeOID(ctx context.Context, workspace, head string) (string, error) {
	if !workflowHex40.MatchString(head) {
		return "", errors.New("code tree requires a resolved commit SHA")
	}
	roots, err := review.ResolveReviewProseRoots(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve code tree evidence roots: %w", err)
	}
	backlogRoots := UniqueStrings(append([]string{".backlog", ".backlogit"}, roots.BacklogRoots...))
	evidenceRoots := UniqueStrings(append(slices.Clone(backlogRoots), roots.DocsClosureRoot,
		path.Join(roots.DocsRoot, "memory"), path.Join(roots.DocsRoot, "reviews")))
	raw, err := workflowGitOutputBytes(ctx, workspace, "--no-replace-objects", "ls-tree", "-r", "-z", "--full-tree", head, "--")
	if err != nil {
		return "", fmt.Errorf("read code tree: %w", err)
	}
	digest := sha256.New()
	rows := bytes.Split(raw, []byte{0})
	entries := make(map[string]workflowGitTreeEntry)
	var candidates []string
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		rel, entry, err := workflowParseGitTreeEntry(row)
		if err != nil {
			return "", err
		}
		if entry.Mode == "100644" && codeTreeEvidenceMarkdown(rel, evidenceRoots) {
			entries[rel] = entry
			candidates = append(candidates, rel)
		}
	}
	prose := make(map[string]bool, len(candidates))
	for batch := range slices.Chunk(candidates, 32) {
		tree := workflowGitTreeSnapshot{Entries: entries, Blobs: make(map[string][]byte, len(batch))}
		if err := tree.loadBlobs(ctx, workspace, batch); err != nil {
			return "", fmt.Errorf("classify code tree evidence: %w", err)
		}
		for _, path := range batch {
			if blob, ok := tree.blob(path); ok && !workflowBytesHaveGateReadFrontmatter(blob) {
				prose[path] = true
			}
		}
	}
	_, _ = digest.Write([]byte("gsd-code-tree-v3\x00" + strings.Join(evidenceRoots, "\x00") + "\x00"))
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		rel, entry, _ := workflowParseGitTreeEntry(row) // All rows were validated above.
		if entry.Mode == "100644" {
			if prose[rel] || slices.ContainsFunc(backlogRoots, func(root string) bool {
				return rel == path.Join(root, "stash.jsonl") || rel == path.Join(root, "archive", "stash.jsonl")
			}) {
				continue
			}
		}
		_, _ = digest.Write(row)
		_, _ = digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func codeTreeEvidenceMarkdown(rel string, roots []string) bool {
	if filepath.Ext(rel) != ".md" {
		return false
	}
	first, _, _ := strings.Cut(rel, "/")
	if slices.Contains([]string{"cmd", "internal", "templates", ".github", ".gsd", "schemas", "scripts"}, first) {
		return false
	}
	for _, root := range roots {
		if root != "" && strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

func computeCodeRelevantTreeDigest(ctx context.Context, workspace, head string) (string, error) {
	resolvedHead, err := ResolveCommit(ctx, workspace, head)
	if err != nil {
		return "", fmt.Errorf("resolve code-relevant tree head: %w", err)
	}
	roots, err := review.ResolveReviewProseRoots(workspace)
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
		rel, err := NormalizeOwnedPath(string(record[tab+1:]))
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
		abs, err := safefs.ResolveContainedPath(workspace, rel)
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
		result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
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
		abs, err := safefs.ResolveContainedPath(workspace, rel)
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
	roots, err := review.ResolveReviewProseRoots(workspace)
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
		rel, err := NormalizeOwnedPath(rawPath)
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
			backlogitBinary, err := isWorkflowIgnoredBacklogitBinary(workspace, rel)
			if err != nil {
				return pathCheck{}, false, fmt.Errorf("check ignored Backlogit binary: %w", err)
			}
			if backlogitBinary {
				return pathCheck{}, false, nil
			}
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
		rel, err := NormalizeOwnedPath(strings.TrimSuffix(rawPath, "/"))
		if err != nil {
			return fmt.Errorf("check ignored untracked directory: %w", err)
		}
		if isWorkflowIgnoredRuntimePath(rel) && !isWorkflowIgnoredSourceSniffPath(rel) {
			return nil
		}
		root, err := safefs.ResolveContainedPath(workspace, rel)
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
				blob, ok := state.HeadBlobs[check.rel]
				versions = append(versions, struct {
					name string
					mode string
					blob []byte
					ok   bool
				}{"HEAD", entry.Mode, blob, ok})
			}
			if entry, ok := state.IndexEntries[check.rel]; ok {
				blob, ok := state.IndexBlobs[check.rel]
				versions = append(versions, struct {
					name string
					mode string
					blob []byte
					ok   bool
				}{"index", entry.Mode, blob, ok})
			}
			if state.Exists[check.rel] {
				blob, _, err := safefs.ReadContainedReviewFile(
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
	normalized, err := NormalizeOwnedPath(filepath.ToSlash(rel))
	if err != nil {
		return "", fmt.Errorf("normalize backlog root: %w", err)
	}
	prefix := path.Join(normalized, "checkpoints")
	if _, err := safefs.ResolveContainedPath(workspace, filepath.FromSlash(prefix)); err != nil {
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
	normalized, err := NormalizeOwnedPath(rel)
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
	if _, err := safefs.ResolveContainedPath(workspace, filepath.FromSlash(normalized)); err != nil {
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
