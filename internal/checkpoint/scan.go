package checkpoint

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
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

// ScanExitBlocking is the distinct exit condition a startup surface branches on
// when the blocking set is non-empty.
const ScanExitBlocking = 3

// Scan outcome tokens.
const (
	OutcomeScanClean    = "SCAN_CLEAN"
	OutcomeScanBlocking = "SCAN_BLOCKING"
	OutcomeScanError    = "SCAN_ERROR"
)

// scanLimits bound each historical record read.
var scanLimits = safefs.BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 64}

var testHookBeforeScanStoreOpen func(string)

// RecordResult is one classified checkpoint record.
type RecordResult struct {
	File                    string             `json:"file"`
	RecordType              RecordType         `json:"record_type,omitempty"`
	Class                   Class              `json:"class"`
	Token                   Token              `json:"token,omitempty"`
	Blocking                bool               `json:"blocking"`
	Reason                  string             `json:"reason,omitempty"`
	SchemaID                SchemaID           `json:"schema_id,omitempty"`
	CompatibilityState      CompatibilityState `json:"compatibility_state,omitempty"`
	NormalizedStatus        string             `json:"normalized_status,omitempty"`
	OriginalSHA256          string             `json:"original_sha256,omitempty"`
	CurrentSHA256           string             `json:"current_sha256,omitempty"`
	ByteLength              int64              `json:"byte_length,omitempty"`
	AmendmentPath           string             `json:"amendment_path,omitempty"`
	AmendmentSHA256         string             `json:"amendment_sha256,omitempty"`
	SourceSchema            SchemaID           `json:"source_schema,omitempty"`
	CompatibilityView       CompatibilityState `json:"compatibility_view,omitempty"`
	Actor                   string             `json:"actor,omitempty"`
	AppliedAtUTC            string             `json:"applied_at_utc,omitempty"`
	Assumptions             []string           `json:"assumptions,omitempty"`
	RepairHops              int                `json:"repair_hops,omitempty"`
	TrustAnchorVerified     bool               `json:"trust_anchor_verified"`
	RepairAttestationPath   string             `json:"repair_attestation_path,omitempty"`
	RepairAttestationSHA256 string             `json:"repair_attestation_sha256,omitempty"`
}

// Bucket enumerates a result set by filename and count so no exemption is silent.
type Bucket struct {
	Count int      `json:"count"`
	Files []string `json:"files"`
}

// Report is the machine-readable scan result shared by CLI and MCP.
type Report struct {
	Total              int               `json:"total"`
	Records            []RecordResult    `json:"records"`
	Valid              Bucket            `json:"valid"`
	Legacy             Bucket            `json:"legacy"`
	ArchivedUnresolved Bucket            `json:"archived_unresolved"`
	Blocking           Bucket            `json:"blocking"`
	Sidecars           []SidecarResult   `json:"sidecars"`
	Amendments         []AmendmentResult `json:"amendments"`
	Repairs            []RepairResult    `json:"repairs"`
}

// ExitCode is 0 for an empty blocking set and ScanExitBlocking otherwise.
func (r Report) ExitCode() int {
	if r.Blocking.Count > 0 {
		return ScanExitBlocking
	}
	for _, result := range r.Sidecars {
		if result.Blocking {
			return ScanExitBlocking
		}
	}
	for _, result := range r.Amendments {
		if result.Blocking {
			return ScanExitBlocking
		}
	}
	for _, result := range r.Repairs {
		if result.Blocking {
			return ScanExitBlocking
		}
	}
	return 0
}

type scanArea int

const (
	scanLive scanArea = iota
	scanArchive
	scanAmendments
	scanAmendmentGenerations
	scanRepairs
)

type scanArtifact struct {
	id         string
	reportPath string
	area       scanArea
	recordType RecordType
	data       []byte
	hash       string
	size       int64
	forced     *Outcome
}

type scanTarget struct {
	artifact   *scanArtifact
	outcome    Outcome
	integrity  bool
	amendment  *AmendmentRecord
	continuity ContinuityResult
	amendSHA   string
	amendPath  string
}

type scanRootFS struct {
	root *os.Root
}

func (fsRoot scanRootFS) Open(name string) (fs.File, error) {
	return fsRoot.root.Open(name)
}

// scanStabilizationPause is the pause between bounded scan retries; tests zero it.
var scanStabilizationPause = 50 * time.Millisecond

const scanStabilizationRetries = 2

// ScanWithOptions classifies the complete checkpoint corpus while applying only
// monotonic policy tightening.
//
// A scan is a point-in-time read-only snapshot that cannot take the writers'
// locks, so a pass that observes a writer mid-publication can report amendment
// blocking that is transient. When a pass reports amendment blocking it is
// re-run a bounded number of times and the first pass free of amendment
// blocking wins; otherwise the last pass is returned. Unrelated blocking is
// never retried. A publication that is observed and then rolled back cannot be
// excluded without writer locks; that residual is accepted.
func ScanWithOptions(workspace string, opts ScanOptions) (Report, error) {
	rep, err := scanOnce(workspace, opts)
	for attempt := 0; attempt < scanStabilizationRetries && err == nil && hasAmendmentBlocking(rep); attempt++ {
		time.Sleep(scanStabilizationPause)
		rep, err = scanOnce(workspace, opts)
	}
	return rep, err
}

func hasAmendmentBlocking(rep Report) bool {
	for _, result := range rep.Amendments {
		if result.Blocking {
			return true
		}
	}
	for _, record := range rep.Records {
		if record.Blocking && record.Token == TokenAmendmentIntegrityFailed {
			return true
		}
	}
	return false
}

func scanOnce(workspace string, opts ScanOptions) (Report, error) {
	rep := emptyReport()
	configStrict, err := configuredStrictArchive(workspace)
	if err != nil {
		return rep, err
	}
	effectiveStrict := configStrict || opts.StrictArchive

	root, err := resolveCheckpointStore(workspace)
	if err != nil {
		return rep, fmt.Errorf("checkpoint store unavailable: %w", err)
	}
	artifacts, err := collectScanArtifacts(workspace, root)
	if err != nil {
		return rep, err
	}

	targets := make(map[string]*scanTarget)
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area == scanArchive {
			if artifact.recordType == RecordTypeCheckpoint || artifact.recordType == RecordTypeDispositionSidecar {
				targets[artifact.id] = &scanTarget{artifact: artifact}
			}
		}
	}

	repairsByTarget, repairs, repairFailures := classifyRepairs(workspace, artifacts, targets)
	rep.Repairs = repairs
	for path := range repairFailures {
		addBlocking(&rep, path)
	}

	amendmentsByTarget, amendments, amendmentFailures := classifyAmendments(workspace, artifacts, targets, repairsByTarget)
	rep.Amendments = amendments
	for path := range amendmentFailures {
		addBlocking(&rep, path)
	}

	sidecars, sidecarFailures := classifySidecars(workspace, artifacts, targets, repairsByTarget, amendmentsByTarget)
	rep.Sidecars = sidecars
	for path := range sidecarFailures {
		addBlocking(&rep, path)
	}

	for index := range artifacts {
		artifact := &artifacts[index]
		switch artifact.area {
		case scanLive:
			switch artifact.recordType {
			case RecordTypeCheckpoint:
				rr := classifyLiveArtifact(workspace, artifact)
				appendCheckpointRecord(&rep, rr)
			default:
				if artifact.forced != nil && artifact.recordType == RecordTypeUnknownJSON {
					appendCheckpointRecord(&rep, resultFromForced(artifact, RecordTypeUnknownJSON))
					continue
				}
				appendLiveNamespaceViolation(&rep, artifact)
			}
		case scanArchive:
			switch artifact.recordType {
			case RecordTypeCheckpoint:
				target := targets[artifact.id]
				if target != nil {
					target.outcome = classifyArchivedArtifact(workspace, artifact)
					target.amendment = amendmentsByTarget[artifact.id]
					if target.amendment != nil {
						target.continuity = amendmentsContinuity(target.amendment, artifact, targets, repairsByTarget)
					}
				}
			case RecordTypeDispositionSidecar:
				// Classified above; the sidecar is never a checkpoint record.
			default:
				if artifact.forced != nil && artifact.recordType == RecordTypeUnknownJSON {
					appendCheckpointRecord(&rep, resultFromForced(artifact, RecordTypeUnknownJSON))
					continue
				}
				appendArchiveNamespaceViolation(&rep, artifact)
			}
		}
	}

	for _, artifact := range sortedTargetArtifacts(artifacts) {
		target := targets[artifact.id]
		rr := classifyTargetResult(target, effectiveStrict)
		appendCheckpointRecord(&rep, rr)
	}
	sort.Slice(rep.Records, func(i, j int) bool { return rep.Records[i].File < rep.Records[j].File })
	for _, bucket := range []*Bucket{&rep.Valid, &rep.Legacy, &rep.ArchivedUnresolved, &rep.Blocking} {
		sort.Strings(bucket.Files)
	}
	rep.Total = len(rep.Records)
	return rep, nil
}

// Scan preserves the non-strict public API and delegates to ScanWithOptions.
func Scan(workspace string) (Report, error) {
	return ScanWithOptions(workspace, ScanOptions{})
}

func emptyReport() Report {
	return Report{
		Records:            []RecordResult{},
		Valid:              Bucket{Files: []string{}},
		Legacy:             Bucket{Files: []string{}},
		ArchivedUnresolved: Bucket{Files: []string{}},
		Blocking:           Bucket{Files: []string{}},
		Sidecars:           []SidecarResult{},
		Amendments:         []AmendmentResult{},
		Repairs:            []RepairResult{},
	}
}

func collectScanArtifacts(workspace, root string) ([]scanArtifact, error) {
	type store struct {
		dir    string
		rel    string
		prefix string
		area   scanArea
	}
	generationDir := pathpkg.Join(amendmentDir, "generations", filepath.Base(root))
	stores := []store{
		{filepath.Join(root, "checkpoints"), "checkpoints", "checkpoints/", scanLive},
		{filepath.Join(root, "archive", "checkpoints"), "archive/checkpoints", "archive/checkpoints/", scanArchive},
		{filepath.Join(root, filepath.FromSlash(legacyAmendmentDir)), legacyAmendmentDir, legacyAmendmentDir + "/", scanAmendments},
		{filepath.Join(root, "archive", "checkpoint-repairs"), "archive/checkpoint-repairs", "archive/checkpoint-repairs/", scanRepairs},
		// Retained history only grows and the current head only moves forward,
		// so enumerating generations before the current store guarantees the
		// head is at least as new as every retained generation read earlier.
		{filepath.Join(workspace, filepath.FromSlash(generationDir)), generationDir, generationDir + "/", scanAmendmentGenerations},
		{filepath.Join(workspace, filepath.FromSlash(rootAmendmentDir(root))), rootAmendmentDir(root), rootAmendmentDir(root) + "/", scanAmendments},
	}
	containedRoot, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("checkpoint store root could not be opened: %w", err)
	}
	defer func() { _ = containedRoot.Close() }()
	parentHandle, err := containedRoot.Open(".")
	if err != nil {
		return nil, fmt.Errorf("checkpoint store parent could not be opened: %w", err)
	}
	parentIdentity, err := directoryIdentityFromFile(parentHandle)
	_ = parentHandle.Close()
	if err != nil {
		return nil, fmt.Errorf("checkpoint store parent identity could not be captured: %w", err)
	}
	archiveRoot, archiveIdentity, archiveExists, err := openContainedStoreDir(containedRoot, "archive", "checkpoint archive")
	if err != nil {
		return nil, err
	}
	if archiveRoot != nil {
		defer func() { _ = archiveRoot.Close() }()
	}
	workspaceRoot, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("checkpoint workspace could not be opened: %w", err)
	}
	defer func() { _ = workspaceRoot.Close() }()
	workspaceIdentity, err := directoryRootIdentity(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("checkpoint workspace identity could not be captured: %w", err)
	}
	var artifacts []scanArtifact
	for _, store := range stores {
		storeBase, storeRel := containedRoot, store.rel
		workspaceStore := store.area == scanAmendmentGenerations || store.rel == rootAmendmentDir(root)
		if workspaceStore {
			storeBase = workspaceRoot
		} else if store.area != scanLive {
			if !archiveExists {
				continue
			}
			storeBase, storeRel = archiveRoot, strings.TrimPrefix(store.rel, "archive/")
		}
		openedStore, checkedIdentity, exists, err := openContainedStoreDir(storeBase, storeRel, "checkpoint store")
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if testHookBeforeScanStoreOpen != nil {
			testHookBeforeScanStoreOpen(store.dir)
		}
		walkErr := fs.WalkDir(scanRootFS{root: openedStore}, ".", func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == "." {
				return nil
			}
			relative := filepath.ToSlash(path)
			artifact := scanArtifact{
				id:         store.prefix + relative,
				area:       store.area,
				recordType: ClassifyRecordType(store.prefix + relative),
			}
			if store.rel == legacyAmendmentDir || (artifact.recordType == RecordTypeAmendment && (store.area == scanLive || store.area == scanArchive)) {
				artifact.reportPath = pathpkg.Join(filepath.Base(root), artifact.id)
			}
			if entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
				out := malformed("a symlink or reparse point is never followed; linked history cannot be examined")
				artifact.forced = &out
				artifacts = append(artifacts, artifact)
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
				return nil
			}
			data, size, hash, out := readBoundScanArtifact(openedStore, path)
			artifact.data, artifact.size, artifact.hash = data, size, hash
			if out != nil {
				artifact.forced = out
			}
			artifacts = append(artifacts, artifact)
			return nil
		})
		currentIdentity, identityErr := directoryRootIdentity(openedStore)
		pathRoot, pathIdentity, _, pathErr := openContainedStoreDir(storeBase, storeRel, "checkpoint store")
		afterParentIdentity, parentErr := directoryIdentityFromPath(root)
		afterWorkspaceIdentity, workspaceErr := directoryRootIdentity(workspaceRoot)
		if identityErr != nil || !sameDirectoryIdentity(checkedIdentity, currentIdentity) {
			_ = openedStore.Close()
			if pathRoot != nil {
				_ = pathRoot.Close()
			}
			return nil, errors.New("checkpoint store changed identity during enumeration")
		}
		_ = openedStore.Close()
		if pathRoot != nil {
			_ = pathRoot.Close()
		}
		if pathErr != nil || !sameDirectoryIdentity(checkedIdentity, pathIdentity) {
			return nil, errors.New("checkpoint store path changed during enumeration")
		}
		if parentErr != nil || !sameDirectoryIdentity(parentIdentity, afterParentIdentity) {
			return nil, errors.New("checkpoint store parent changed identity during enumeration")
		}
		if workspaceStore && (workspaceErr != nil || !sameDirectoryIdentity(workspaceIdentity, afterWorkspaceIdentity)) {
			return nil, errors.New("checkpoint workspace changed identity during enumeration")
		}
		if walkErr != nil {
			return nil, fmt.Errorf("checkpoint store could not be enumerated: %w", walkErr)
		}
	}
	if archiveRoot != nil {
		currentArchiveIdentity, identityErr := directoryRootIdentity(archiveRoot)
		pathArchive, pathIdentity, pathExists, pathErr := openContainedStoreDir(containedRoot, "archive", "checkpoint archive")
		if pathArchive != nil {
			_ = pathArchive.Close()
		}
		if identityErr != nil || pathErr != nil || !pathExists ||
			!sameDirectoryIdentity(archiveIdentity, currentArchiveIdentity) ||
			!sameDirectoryIdentity(archiveIdentity, pathIdentity) {
			return nil, errors.New("checkpoint archive changed identity during enumeration")
		}
	}
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].id < artifacts[j].id })
	return artifacts, nil
}

func openContainedStoreDir(root *os.Root, rel, label string) (*os.Root, directoryIdentity, bool, error) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	prefix := ""
	var st fs.FileInfo
	var err error
	for index, part := range parts {
		if prefix == "" {
			prefix = part
		} else {
			prefix = pathpkg.Join(prefix, part)
		}
		st, err = root.Lstat(prefix)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, directoryIdentity{}, false, nil
		case err != nil:
			return nil, directoryIdentity{}, false, fmt.Errorf("%s could not be inspected: %w", label, err)
		case st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0:
			return nil, directoryIdentity{}, false, fmt.Errorf("%s is a symlink or reparse point and is never followed", label)
		case index < len(parts)-1 && !st.IsDir():
			return nil, directoryIdentity{}, false, fmt.Errorf("%s ancestor is not a directory", label)
		}
	}
	switch {
	case !st.IsDir():
		return nil, directoryIdentity{}, false, fmt.Errorf("%s is not a directory", label)
	}
	handle, err := root.OpenRoot(rel)
	if err != nil {
		return nil, directoryIdentity{}, false, fmt.Errorf("%s could not be opened: %w", label, err)
	}
	dot, err := handle.Open(".")
	if err != nil {
		_ = handle.Close()
		return nil, directoryIdentity{}, false, fmt.Errorf("%s handle could not be inspected: %w", label, err)
	}
	opened, statErr := dot.Stat()
	identity, identityErr := directoryIdentityFromFile(dot)
	_ = dot.Close()
	if statErr != nil || identityErr != nil || !os.SameFile(st, opened) {
		_ = handle.Close()
		return nil, directoryIdentity{}, false, fmt.Errorf("%s changed while it was being opened", label)
	}
	return handle, identity, true, nil
}

func directoryRootIdentity(root *os.Root) (directoryIdentity, error) {
	handle, err := root.Open(".")
	if err != nil {
		return directoryIdentity{}, err
	}
	defer func() { _ = handle.Close() }()
	return directoryIdentityFromFile(handle)
}

func readBoundScanArtifact(root *os.Root, rel string) ([]byte, int64, string, *Outcome) {
	st, err := root.Lstat(rel)
	if err != nil {
		out := malformed("record could not be inspected")
		return nil, 0, "", &out
	}
	if !st.Mode().IsRegular() {
		out := malformed("record is not a regular file")
		return nil, 0, "", &out
	}
	if st.Size() > scanLimits.MaxBytes {
		out := malformed("record exceeds the scan size bound")
		return nil, st.Size(), "", &out
	}
	file, err := root.Open(rel)
	if err != nil {
		out := malformed("record could not be opened")
		return nil, st.Size(), "", &out
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(st, opened) {
		out := malformed("record changed before it could be read")
		return nil, st.Size(), "", &out
	}
	data, err := io.ReadAll(io.LimitReader(file, scanLimits.MaxBytes+1))
	if err != nil {
		out := malformed("record could not be read")
		return nil, st.Size(), "", &out
	}
	if int64(len(data)) > scanLimits.MaxBytes {
		out := malformed("record exceeds the scan size bound")
		return nil, int64(len(data)), "", &out
	}
	after, err := root.Lstat(rel)
	if err != nil || !os.SameFile(st, after) || st.Size() != after.Size() || !st.ModTime().Equal(after.ModTime()) {
		out := malformed("record changed while it was being read")
		return nil, int64(len(data)), "", &out
	}
	sum := sha256.Sum256(data)
	return data, int64(len(data)), hex.EncodeToString(sum[:]), nil
}

func readScanArtifact(path string) ([]byte, int64, string, *Outcome) {
	st, err := os.Lstat(path)
	if err != nil {
		out := malformed("record could not be inspected")
		return nil, 0, "", &out
	}
	if !st.Mode().IsRegular() {
		out := malformed("record is not a regular file")
		return nil, 0, "", &out
	}
	if st.Size() > scanLimits.MaxBytes {
		out := malformed("record exceeds the scan size bound")
		return nil, st.Size(), "", &out
	}
	file, err := os.Open(path)
	if err != nil {
		out := malformed("record could not be opened")
		return nil, st.Size(), "", &out
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(st, opened) {
		out := malformed("record changed before it could be read")
		return nil, st.Size(), "", &out
	}
	data, err := io.ReadAll(io.LimitReader(file, scanLimits.MaxBytes+1))
	if err != nil {
		out := malformed("record could not be read")
		return nil, st.Size(), "", &out
	}
	if int64(len(data)) > scanLimits.MaxBytes {
		out := malformed("record exceeds the scan size bound")
		return nil, int64(len(data)), "", &out
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(st, after) || st.Size() != after.Size() || !st.ModTime().Equal(after.ModTime()) {
		out := malformed("record changed while it was being read")
		return nil, int64(len(data)), "", &out
	}
	sum := sha256.Sum256(data)
	return data, int64(len(data)), hex.EncodeToString(sum[:]), nil
}

func classifyFile(path string) Outcome {
	data, _, _, forced := readScanArtifact(path)
	if forced != nil {
		return *forced
	}
	return ClassifyBytes(data, OriginHistorical)
}

func classifyLiveArtifact(workspace string, artifact *scanArtifact) RecordResult {
	if artifact.forced != nil {
		return resultFromForced(artifact, RecordTypeCheckpoint)
	}
	return checkpointResult(artifact, ClassifyBytesForWorkspace(workspace, artifact.data, OriginHistorical))
}

func classifyArchivedArtifact(workspace string, artifact *scanArtifact) Outcome {
	if artifact.forced != nil {
		return sanitizeOutcome(*artifact.forced)
	}
	return sanitizeOutcome(ClassifyBytesForWorkspace(workspace, artifact.data, OriginHistorical))
}

func classifyTargetResult(target *scanTarget, strictArchive bool) RecordResult {
	if target == nil || target.artifact == nil {
		return RecordResult{}
	}
	artifact := target.artifact
	result := checkpointResult(artifact, target.outcome)
	if artifact.area != scanArchive {
		return result
	}
	if target.integrity {
		result.Class = ClassQuarantined
		result.Token = TokenAmendmentIntegrityFailed
		result.Blocking = true
		result.Reason = "archive integrity evidence failed validation"
		return result
	}
	if artifact.forced != nil {
		return result
	}
	if target.amendment != nil {
		result.Class = ClassLegacyNoSchemaVersion
		result.Token = TokenNone
		result.Blocking = false
		result.Reason = ""
		result.SchemaID = schemaID(target.amendment.SourceSchemaID)
		result.CompatibilityState = CompatArchivedAmended
		result.NormalizedStatus = target.amendment.Overlay.Status
		result.SourceSchema = schemaID(target.amendment.SourceSchemaID)
		result.CompatibilityView = CompatibilityState(target.amendment.TargetCompatibilityView)
		result.Actor = target.amendment.Actor
		result.AppliedAtUTC = target.amendment.AppliedAtUTC
		result.Assumptions = append([]string(nil), target.amendment.Assumptions...)
		result.AmendmentPath = target.amendPath
		result.AmendmentSHA256 = target.amendSHA
		result.RepairHops = target.continuity.RepairHops
		result.TrustAnchorVerified = target.continuity.TrustAnchorVerified
		result.RepairAttestationPath = target.continuity.AttestationPath
		result.RepairAttestationSHA256 = target.continuity.AttestationSHA256
		result.OriginalSHA256 = target.amendment.TargetSHA256
		return result
	}
	if IsTerminalStatus(result.NormalizedStatus) && !result.Blocking {
		result.CompatibilityState = CompatArchivedValid
		return result
	}
	result.CompatibilityState = archivedUnresolvedState(result.SchemaID)
	result.Blocking = strictArchive
	if !strictArchive {
		result.Class = ClassQuarantined
		result.Reason = "archived checkpoint is unresolved under the default policy"
	}
	return result
}

func archivedUnresolvedState(schemaID SchemaID) CompatibilityState {
	if schemaID == SchemaUnknown || schemaID == "" {
		return CompatUnknownSchema
	}
	return CompatArchivedUnresolved
}

func classifyRepairs(workspace string, artifacts []scanArtifact, targets map[string]*scanTarget) (map[string][]*RepairAttestationRecord, []RepairResult, map[string]bool) {
	byTarget := make(map[string][]*RepairAttestationRecord)
	results := []RepairResult{}
	failures := make(map[string]bool)
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area != scanRepairs {
			continue
		}
		result := RepairResult{File: artifact.id, SchemaID: SchemaCheckpointRepairV1}
		targetPath, err := repairTargetFromPath(artifact.id)
		if artifact.forced != nil || err != nil || artifact.recordType != RecordTypeRepairAttestation {
			result.Blocking = true
			result.Reason = "repair attestation is unreadable or misplaced"
			results = append(results, result)
			failures[artifact.id] = true
			continue
		}
		record, err := DecodeRepairAttestationRecord(workspace, artifact.id, artifact.data)
		if err != nil || record.TargetPath != targetPath {
			result.Blocking = true
			result.Reason = "repair attestation fails schema or 1:1 target validation"
			results = append(results, result)
			failures[artifact.id] = true
			continue
		}
		target := targets[targetPath]
		if target == nil || target.artifact.forced != nil || target.artifact.recordType.String() != record.TargetRecordType {
			result.Blocking = true
			result.Reason = "repair attestation target is missing or mismatched"
			results = append(results, result)
			failures[artifact.id] = true
			continue
		}
		if len(record.Hops) == 0 {
			target.integrity = true
			result.Blocking = true
			result.Reason = "repair attestation contains no hops"
			results = append(results, result)
			failures[artifact.id] = true
			continue
		}
		continuity, err := ResolveHashContinuity(record.Hops[0].PreRepairSHA256, target.artifact.hash, []*RepairAttestationRecord{record})
		if err != nil {
			target.integrity = true
			result.Blocking = true
			result.Reason = "repair attestation continuity failed"
			results = append(results, result)
			failures[artifact.id] = true
			continue
		}
		result.TargetPath = targetPath
		result.AttestationSHA256 = artifact.hash
		result.RepairHops = continuity.RepairHops
		result.TrustAnchorVerified = continuity.TrustAnchorVerified
		byTarget[targetPath] = append(byTarget[targetPath], record)
		results = append(results, result)
	}
	for targetPath, records := range byTarget {
		if len(records) <= 1 {
			continue
		}
		if target := targets[targetPath]; target != nil {
			target.integrity = true
		}
		for index := range results {
			if results[index].TargetPath == targetPath {
				results[index].Blocking = true
				results[index].Reason = "conflicting repair attestations exist for one target"
				failures[results[index].File] = true
			}
		}
	}
	return byTarget, results, failures
}

func classifyAmendments(workspace string, artifacts []scanArtifact, targets map[string]*scanTarget, repairs map[string][]*RepairAttestationRecord) (map[string]*AmendmentRecord, []AmendmentResult, map[string]bool) {
	byTarget := make(map[string]*AmendmentRecord)
	results := []AmendmentResult{}
	failures := make(map[string]bool)
	type amendmentEntry struct {
		artifact *scanArtifact
		record   AmendmentRecord
		index    int
	}
	current := map[string]amendmentEntry{}
	legacy := map[string]amendmentEntry{}
	generations := map[string]*scanArtifact{}
	retainedFiles := map[string][]string{}
	currentPresent := map[string]bool{}
	roots := map[string]string{}
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area == scanAmendmentGenerations {
			result := AmendmentResult{File: artifact.id, SchemaID: SchemaCheckpointAmendmentV1}
			// Presence is recorded from the directory alone, before any validation,
			// so a malformed filename still marks the target's history as retained.
			target, _, dirErr := generationTargetFromDir(artifact.id)
			if dirErr == nil {
				retainedFiles[target] = append(retainedFiles[target], artifact.id)
			}
			_, hash, err := generationTargetFromPath(artifact.id)
			if err == nil {
				_, err = decodeAndValidateAmendment(workspace, target, artifact.data)
			}
			if artifact.forced != nil || err != nil || artifact.recordType != RecordTypeAmendment || artifact.hash != hash {
				result.TargetPath = target
				result.Blocking = true
				result.Reason = "retained amendment is unreadable, misplaced, or does not match its filename hash"
				results = append(results, result)
				failures[artifact.id] = true
				continue
			}
			generations[artifact.id] = artifact
		}
	}
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area != scanAmendments {
			continue
		}
		result := AmendmentResult{File: amendmentReportPath(artifact), SchemaID: SchemaCheckpointAmendmentV1}
		targetPath, err := amendmentTargetFromPath(artifact.id)
		if err == nil && strings.HasPrefix(artifact.id, amendmentDir+"/") {
			currentPresent[targetPath] = true
		}
		if artifact.forced != nil || err != nil || artifact.recordType != RecordTypeAmendment {
			result.Blocking = true
			result.Reason = "amendment is unreadable or misplaced"
			results = append(results, result)
			failures[result.File] = true
			continue
		}
		record, err := decodeAndValidateAmendment(workspace, targetPath, artifact.data)
		if err != nil {
			result.Blocking = true
			result.Reason = "amendment fails schema or 1:1 target validation"
			results = append(results, result)
			failures[result.File] = true
			continue
		}
		target := targets[targetPath]
		if target == nil || target.artifact.forced != nil || string(target.artifact.recordType) != record.TargetRecordType {
			result.Blocking = true
			result.Reason = "amendment target is missing or mismatched"
			results = append(results, result)
			failures[result.File] = true
			continue
		}
		if target.artifact.recordType == RecordTypeDispositionSidecar {
			sidecarOutcome := ValidateDispositionSidecarForWorkspace(workspace, target.artifact.data)
			if sidecarOutcome.Blocking || sidecarOutcome.NormalizedStatus == "resolve" {
				target.integrity = true
				result.Blocking = true
				result.Reason = "amendment targets an unsupported disposition sidecar projection"
				results = append(results, result)
				failures[result.File] = true
				continue
			}
		}
		_, err = validateAmendmentAgainstTarget(workspace, &record, target.artifact, repairs[targetPath])
		if err != nil {
			target.integrity = true
			result.Blocking = true
			result.Reason = "amendment target integrity verification failed"
			results = append(results, result)
			failures[result.File] = true
			continue
		}
		result.TargetPath = targetPath
		result.AmendmentSHA256 = artifact.hash
		entry := amendmentEntry{artifact: artifact, record: record, index: len(results)}
		if strings.HasPrefix(artifact.id, amendmentDir+"/") {
			current[targetPath] = entry
			parts := strings.Split(strings.TrimPrefix(artifact.id, amendmentDir+"/"), "/")
			roots[targetPath] = parts[0]
		} else {
			legacy[targetPath] = entry
			if artifact.reportPath != "" {
				roots[targetPath] = strings.Split(artifact.reportPath, "/")[0]
			}
		}
		results = append(results, result)
	}
	// A malformed legacy file still conflicts with current, even when it could
	// not be decoded into an entry above.
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area != scanAmendments || !strings.HasPrefix(artifact.id, legacyAmendmentDir+"/") {
			continue
		}
		target, err := amendmentTargetFromPath(artifact.id)
		if err != nil {
			continue
		}
		if _, ok := legacy[target]; !ok {
			legacy[target] = amendmentEntry{artifact: artifact, index: -1}
			if artifact.reportPath != "" {
				roots[target] = strings.Split(artifact.reportPath, "/")[0]
			}
		}
	}
	// An invalid current file or retained history without a current record
	// withholds every historical projection for that target.
	orphaned := map[string]bool{}
	for target, files := range retainedFiles {
		if currentPresent[target] {
			continue
		}
		file := ""
		for _, candidate := range files {
			if !failures[candidate] {
				file = candidate
				break
			}
		}
		orphaned[target] = true
		if targetRecord := targets[target]; targetRecord != nil {
			targetRecord.integrity = true
		}
		if file == "" {
			continue
		}
		results = append(results, AmendmentResult{
			File: file, TargetPath: target, SchemaID: SchemaCheckpointAmendmentV1,
			Blocking: true, Reason: "retained amendment history has no current amendment record",
		})
		failures[file] = true
	}
	for target := range currentPresent {
		if _, ok := current[target]; ok {
			continue
		}
		if targetRecord := targets[target]; targetRecord != nil {
			targetRecord.integrity = true
		}
	}
	for target, entry := range legacy {
		if _, exists := current[target]; !exists && !currentPresent[target] && !orphaned[target] && entry.index >= 0 {
			byTarget[target] = &entry.record
			if targetRecord := targets[target]; targetRecord != nil {
				targetRecord.amendPath = amendmentReportPath(entry.artifact)
				targetRecord.amendSHA = entry.artifact.hash
			}
		}
	}
	for target, entry := range current {
		legacyEntry, legacyExists := legacy[target]
		var legacyData []byte
		if legacyExists {
			legacyData = legacyEntry.artifact.data
		}
		targetRel := strings.TrimPrefix(target, "archive/checkpoints/")
		lookup := func(hash string) ([]byte, bool, error) {
			path := generationAmendmentPath(roots[target], targetRel, hash)
			if artifact := generations[path]; artifact != nil {
				return artifact.data, true, nil
			}
			// Generations are enumerated before the current head, so a supersession
			// published in between leaves its predecessors outside the snapshot. Retained
			// generations are immutable and content-addressed, so a live read is exact.
			return readOptionalAmendment(workspace, path)
		}
		_, err := verifyAmendmentChain(workspace, roots[target], target, entry.record, entry.artifact.data, legacyData, legacyExists, lookup, retainedFiles[target])
		if err != nil || legacyExists && legacyEntry.index < 0 {
			if targetRecord := targets[target]; targetRecord != nil {
				targetRecord.integrity = true
			}
			results[entry.index].Blocking = true
			results[entry.index].Reason = "amendment supersession chain failed verification"
			if err != nil {
				results[entry.index].Reason += ": " + err.Error()
			}
			failures[results[entry.index].File] = true
			continue
		}
		byTarget[target] = &entry.record
		if targetRecord := targets[target]; targetRecord != nil {
			targetRecord.amendPath = amendmentReportPath(entry.artifact)
			targetRecord.amendSHA = entry.artifact.hash
		}
	}
	// Retained generations are not projected, and a valid historical record is
	// not a second current amendment when a verified current record exists.
	projected := make([]AmendmentResult, 0, len(results))
	for _, result := range results {
		if !result.Blocking && result.TargetPath != "" {
			if (currentPresent[result.TargetPath] || orphaned[result.TargetPath]) && strings.HasPrefix(result.File, roots[result.TargetPath]+"/"+legacyAmendmentDir+"/") {
				continue
			}
		}
		projected = append(projected, result)
	}
	return byTarget, projected, failures
}

func validateAmendmentAgainstTarget(workspace string, record *AmendmentRecord, artifact *scanArtifact, repairs []*RepairAttestationRecord) (ContinuityResult, error) {
	if record == nil || artifact == nil {
		return ContinuityResult{}, errors.New("amendment target is unavailable")
	}
	if record.TargetPath != artifact.id {
		return ContinuityResult{}, errors.New("amendment target_path mismatch")
	}
	if record.TargetRecordType != string(artifact.recordType) {
		return ContinuityResult{}, errors.New("amendment target record type mismatch")
	}
	continuity, err := ResolveHashContinuity(record.TargetSHA256, artifact.hash, repairs)
	if err != nil {
		return ContinuityResult{}, err
	}
	sourceSchema, compatibilityView := archiveTargetIdentity(workspace, artifact)
	if continuity.RepairHops == 0 {
		if record.SourceSchemaID != string(sourceSchema) {
			return ContinuityResult{}, errors.New("amendment source schema mismatch")
		}
		if record.TargetCompatibilityView != string(compatibilityView) {
			return ContinuityResult{}, errors.New("amendment compatibility view mismatch")
		}
	}
	return continuity, nil
}

func archiveTargetIdentity(workspace string, artifact *scanArtifact) (SchemaID, CompatibilityState) {
	if artifact.recordType == RecordTypeDispositionSidecar {
		out := ValidateDispositionSidecarForWorkspace(workspace, artifact.data)
		if out.Blocking {
			return SchemaUnknown, CompatArchivedUnresolved
		}
		if out.NormalizedStatus == "resolve" {
			return out.SchemaID, CompatArchivedValid
		}
		return out.SchemaID, CompatArchivedUnresolved
	}
	out := sanitizeOutcome(ClassifyBytesForWorkspace(workspace, artifact.data, OriginHistorical))
	if IsTerminalStatus(out.NormalizedStatus) && !out.Blocking {
		return out.SchemaID, CompatArchivedValid
	}
	if out.SchemaID == "" {
		out.SchemaID = SchemaUnknown
	}
	return out.SchemaID, archivedUnresolvedState(out.SchemaID)
}

func classifySidecars(workspace string, artifacts []scanArtifact, targets map[string]*scanTarget, repairs map[string][]*RepairAttestationRecord, amendments map[string]*AmendmentRecord) ([]SidecarResult, map[string]bool) {
	results := []SidecarResult{}
	failures := make(map[string]bool)
	candidates := make([]sidecarTargetCandidate, 0, len(targets))
	for _, target := range targets {
		if isSidecarTargetCandidate(target) {
			candidates = append(candidates, sidecarTargetCandidate{Path: target.artifact.id, Target: target})
		}
	}
	sidecars := make([]sidecarPairCandidate, 0)
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area == scanArchive && artifact.recordType == RecordTypeDispositionSidecar {
			sidecars = append(sidecars, sidecarPairCandidate{Path: artifact.id, Data: artifact.data})
		}
	}
	duplicateSidecars := groupedDuplicateDispositionSidecars(sidecars, candidates)
	appendResult := func(result SidecarResult) {
		if duplicateSidecars[result.File] {
			result.Blocking = true
			result.Reason = "multiple disposition sidecars are paired with one checkpoint target"
		}
		if result.Blocking {
			clearBlockedSidecarOverlay(&result)
			failures[result.File] = true
		}
		results = append(results, result)
	}
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area != scanArchive || artifact.recordType != RecordTypeDispositionSidecar {
			continue
		}
		result := SidecarResult{File: artifact.id, SchemaID: SchemaCheckpointDispositionV1}
		targetPath, target, pairErr := resolveSidecarCheckpointPair(artifact.id, artifact.data, candidates)
		if artifact.forced != nil || pairErr != nil || target == nil || target.artifact.forced != nil {
			result.Blocking = true
			result.Reason = "disposition sidecar is unreadable or has no regular target"
			appendResult(result)
			continue
		}
		out := ValidateDispositionSidecarForWorkspace(workspace, artifact.data)
		if out.Blocking {
			result.Blocking = true
			result.Reason = "disposition sidecar fails schema validation"
			result.Disposition = out.NormalizedStatus
			appendResult(result)
			continue
		}

		sidecar, err := decodeDispositionSidecarPair(artifact.data)
		if err != nil {
			result.Blocking = true
			result.Reason = "disposition sidecar cannot be decoded"
			appendResult(result)
			continue
		}
		hashes := []string{sidecar.OriginalSHA256, sidecar.SHA256}
		for _, expected := range hashes {
			if expected == "" {
				continue
			}
			if _, err := ResolveHashContinuity(expected, target.artifact.hash, repairs[targetPath]); err != nil {
				target.integrity = true
				result.Blocking = true
				result.Reason = "disposition sidecar hash continuity failed"
				break
			}
		}
		result.TargetPath = targetPath
		result.Disposition = out.NormalizedStatus
		result.EffectiveDisposition = result.Disposition
		result.OriginalSHA256 = sidecar.OriginalSHA256
		result.SHA256 = sidecar.SHA256
		if !result.Blocking {
			amendment := amendments[artifact.id]
			if amendment != nil {
				result.EffectiveDisposition = amendment.Overlay.Status
				amendTarget := targets[artifact.id]
				result.EffectiveAmendment = &SidecarAmendmentSummary{
					Path:          amendTarget.amendPath,
					SHA256:        amendTarget.amendSHA,
					Actor:         amendment.Actor,
					AppliedAtUTC:  amendment.AppliedAtUTC,
					Assumptions:   append([]string(nil), amendment.Assumptions...),
					OverlayStatus: amendment.Overlay.Status,
				}
			}
		}
		appendResult(result)
	}
	return results, failures
}

func dispositionTargetPath(sidecarPath string) string {
	target := trimFoldSuffix(sidecarPath, ".disposition.json")
	if len(target) == len(sidecarPath) {
		return sidecarPath
	}
	if !strings.HasSuffix(strings.ToLower(target), ".json") {
		target += ".json"
	}
	return target
}

func sidecarTargetsMatch(targetPath, checkpointFile, expected string) bool {
	if strings.TrimSpace(targetPath) == "" && strings.TrimSpace(checkpointFile) == "" {
		return false
	}
	relative := strings.TrimPrefix(expected, "archive/checkpoints/")
	base := pathpkg.Base(expected)
	matches := func(value string) bool {
		return value == "" || strings.EqualFold(value, expected) ||
			strings.EqualFold(value, relative) || strings.EqualFold(value, base)
	}
	return matches(targetPath) && matches(checkpointFile)
}

func trimFoldSuffix(value, suffix string) string {
	if len(value) >= len(suffix) && strings.EqualFold(value[len(value)-len(suffix):], suffix) {
		return value[:len(value)-len(suffix)]
	}
	return value
}

type dispositionSidecarPair struct {
	TargetPath     string `json:"target_path"`
	CheckpointFile string `json:"checkpoint_file"`
	OriginalSHA256 string `json:"original_sha256"`
	SHA256         string `json:"sha256"`
}

type sidecarTargetCandidate struct {
	Path   string
	Target *scanTarget
}

type sidecarPairCandidate struct {
	Path string
	Data []byte
}

func clearBlockedSidecarOverlay(result *SidecarResult) {
	result.EffectiveAmendment = nil
	result.EffectiveDisposition = result.Disposition
}

func isSidecarTargetCandidate(target *scanTarget) bool {
	return target != nil && target.artifact != nil &&
		target.artifact.recordType == RecordTypeCheckpoint
}

func groupedDuplicateDispositionSidecars(sidecars []sidecarPairCandidate, candidates []sidecarTargetCandidate) map[string]bool {
	paired := pairedDispositionSidecarGroups(sidecars, candidates)
	duplicates := make(map[string]bool)
	for _, paths := range paired {
		if len(paths) < 2 {
			continue
		}
		for _, sidecarPath := range paths {
			duplicates[sidecarPath] = true
		}
	}
	return duplicates
}

func pairedDispositionSidecarGroups(sidecars []sidecarPairCandidate, candidates []sidecarTargetCandidate) map[string][]string {
	filtered := make([]sidecarTargetCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if isSidecarTargetCandidate(candidate.Target) {
			filtered = append(filtered, candidate)
		}
	}
	paired := make(map[string][]string)
	for _, sidecar := range sidecars {
		derived := dispositionTargetPath(sidecar.Path)
		if strings.EqualFold(sidecar.Path, derived) {
			continue
		}
		for _, candidate := range filtered {
			if strings.EqualFold(candidate.Path, derived) {
				key := strings.ToLower(candidate.Path)
				paired[key] = append(paired[key], sidecar.Path)
				break
			}
		}
	}
	return paired
}

func decodeDispositionSidecarPair(data []byte) (dispositionSidecarPair, error) {
	var pair dispositionSidecarPair
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	if err := decoder.Decode(&pair); err != nil {
		return pair, err
	}
	return pair, nil
}

func resolveSidecarCheckpointPair(sidecarPath string, data []byte, candidates []sidecarTargetCandidate) (string, *scanTarget, error) {
	pair, err := decodeDispositionSidecarPair(data)
	if err != nil {
		return "", nil, err
	}
	derived := dispositionTargetPath(sidecarPath)
	if strings.EqualFold(sidecarPath, derived) ||
		!sidecarTargetsMatch(pair.TargetPath, pair.CheckpointFile, derived) {
		return "", nil, errors.New("sidecar is not paired 1:1 with a distinct checkpoint")
	}
	var matchedPath string
	var matchedTarget *scanTarget
	for _, candidate := range candidates {
		if candidate.Target == nil || candidate.Target.artifact == nil ||
			candidate.Target.artifact.recordType != RecordTypeCheckpoint ||
			!strings.EqualFold(candidate.Path, derived) {
			continue
		}
		if matchedTarget != nil {
			return "", nil, errors.New("multiple checkpoint targets match sidecar")
		}
		matchedPath, matchedTarget = candidate.Path, candidate.Target
	}
	if matchedTarget == nil {
		return "", nil, errors.New("sidecar checkpoint target is missing")
	}
	return matchedPath, matchedTarget, nil
}

func amendmentsContinuity(amendment *AmendmentRecord, target *scanArtifact, _ map[string]*scanTarget, repairs map[string][]*RepairAttestationRecord) ContinuityResult {
	result, err := ResolveHashContinuity(amendment.TargetSHA256, target.hash, repairs[amendment.TargetPath])
	if err != nil {
		return ContinuityResult{}
	}
	return result
}

func amendmentReportPath(artifact *scanArtifact) string {
	if artifact.reportPath != "" {
		return artifact.reportPath
	}
	return artifact.id
}

func amendmentArtifactForTarget(artifacts []scanArtifact, targetPath string) *scanArtifact {
	var fallback *scanArtifact
	for index := range artifacts {
		artifact := &artifacts[index]
		if artifact.area != scanAmendments || artifact.forced != nil {
			continue
		}
		target, err := amendmentTargetFromPath(artifact.id)
		if err != nil || target != targetPath {
			continue
		}
		if _, err := decodeAndValidateAmendment("", target, artifact.data); err != nil {
			continue
		}
		if strings.HasPrefix(artifact.id, amendmentDir+"/") {
			return artifact
		}
		fallback = artifact
	}
	return fallback
}

func amendmentPathForTarget(artifacts []scanArtifact, targetPath string) string {
	if artifact := amendmentArtifactForTarget(artifacts, targetPath); artifact != nil {
		return amendmentReportPath(artifact)
	}
	return ""
}

func amendmentSHAForTarget(artifacts []scanArtifact, targetPath string) string {
	if artifact := amendmentArtifactForTarget(artifacts, targetPath); artifact != nil {
		return artifact.hash
	}
	return ""
}

func checkpointResult(artifact *scanArtifact, out Outcome) RecordResult {
	out = sanitizeOutcome(out)
	return RecordResult{
		File:               artifact.id,
		RecordType:         RecordTypeCheckpoint,
		Class:              out.Class,
		Token:              out.Token,
		Blocking:           out.Blocking,
		Reason:             out.Reason,
		SchemaID:           out.SchemaID,
		CompatibilityState: out.CompatibilityState,
		NormalizedStatus:   safeStatus(out.NormalizedStatus),
		OriginalSHA256:     artifact.hash,
		CurrentSHA256:      artifact.hash,
		ByteLength:         artifact.size,
	}
}

func resultFromForced(artifact *scanArtifact, recordType RecordType) RecordResult {
	out := sanitizeOutcome(*artifact.forced)
	result := checkpointResult(artifact, out)
	result.RecordType = recordType
	return result
}

func sanitizeOutcome(out Outcome) Outcome {
	if !IsTerminalStatus(out.NormalizedStatus) && !IsNonTerminalStatus(out.NormalizedStatus) {
		out.NormalizedStatus = ""
	}
	return out
}

func safeStatus(status string) string {
	if IsTerminalStatus(status) || IsNonTerminalStatus(status) {
		return status
	}
	return ""
}

func schemaID(value string) SchemaID {
	switch value {
	case string(SchemaGSDCheckpointV1):
		return SchemaGSDCheckpointV1
	case string(SchemaGSDCheckpointV0):
		return SchemaGSDCheckpointV0
	case string(SchemaAutoHarnessLegacy):
		return SchemaAutoHarnessLegacy
	default:
		return SchemaID(value)
	}
}

func appendLiveNamespaceViolation(rep *Report, artifact *scanArtifact) {
	result := SidecarResult{File: artifact.id, Blocking: true, Reason: "archive-only record type is forbidden in live checkpoints"}
	switch artifact.recordType {
	case RecordTypeDispositionSidecar:
		result.SchemaID = SchemaCheckpointDispositionV1
		rep.Sidecars = append(rep.Sidecars, result)
	case RecordTypeAmendment:
		rep.Amendments = append(rep.Amendments, AmendmentResult{File: amendmentReportPath(artifact), Blocking: true, Reason: result.Reason, SchemaID: SchemaCheckpointAmendmentV1})
		addBlocking(rep, amendmentReportPath(artifact))
		return
	case RecordTypeRepairAttestation:
		rep.Repairs = append(rep.Repairs, RepairResult{File: artifact.id, Blocking: true, Reason: result.Reason, SchemaID: SchemaCheckpointRepairV1})
	default:
		rep.Sidecars = append(rep.Sidecars, result)
	}
	addBlocking(rep, artifact.id)
}

func appendArchiveNamespaceViolation(rep *Report, artifact *scanArtifact) {
	switch artifact.recordType {
	case RecordTypeAmendment:
		rep.Amendments = append(rep.Amendments, AmendmentResult{File: amendmentReportPath(artifact), Blocking: true, Reason: "amendment is misplaced outside a checkpoint amendment store", SchemaID: SchemaCheckpointAmendmentV1})
		addBlocking(rep, amendmentReportPath(artifact))
		return
	case RecordTypeRepairAttestation:
		rep.Repairs = append(rep.Repairs, RepairResult{File: artifact.id, Blocking: true, Reason: "repair attestation is misplaced outside archive/checkpoint-repairs", SchemaID: SchemaCheckpointRepairV1})
	default:
		rep.Sidecars = append(rep.Sidecars, SidecarResult{File: artifact.id, Blocking: true, Reason: "record type is invalid in archive/checkpoints"})
	}
	addBlocking(rep, artifact.id)
}

func appendCheckpointRecord(rep *Report, result RecordResult) {
	if result.File == "" {
		return
	}
	rep.Records = append(rep.Records, result)
	switch {
	case result.Blocking:
		addBlocking(rep, result.File)
	case result.CompatibilityState == CompatArchivedUnresolved || result.CompatibilityState == CompatUnknownSchema:
		rep.ArchivedUnresolved.Files = append(rep.ArchivedUnresolved.Files, result.File)
		rep.ArchivedUnresolved.Count++
	case result.Class == ClassLegacyNoSchemaVersion:
		rep.Legacy.Files = append(rep.Legacy.Files, result.File)
		rep.Legacy.Count++
	default:
		rep.Valid.Files = append(rep.Valid.Files, result.File)
		rep.Valid.Count++
	}
}

func addBlocking(rep *Report, path string) {
	for _, existing := range rep.Blocking.Files {
		if existing == path {
			return
		}
	}
	rep.Blocking.Files = append(rep.Blocking.Files, path)
	rep.Blocking.Count++
}

func sortedTargetArtifacts(artifacts []scanArtifact) []scanArtifact {
	var targets []scanArtifact
	for _, artifact := range artifacts {
		if artifact.recordType == RecordTypeCheckpoint && artifact.area == scanArchive {
			targets = append(targets, artifact)
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].id < targets[j].id })
	return targets
}

func (recordType RecordType) String() string {
	return string(recordType)
}

func amendmentTargetFromPath(artifactPath string) (string, error) {
	dirs := []string{legacyAmendmentDir}
	for _, root := range backlogroot.CandidateNames {
		dirs = append(dirs, rootAmendmentDir(root))
	}
	for _, dir := range dirs {
		if rel, ok := strings.CutPrefix(artifactPath, dir+"/"); ok && strings.HasSuffix(rel, ".amendment.json") {
			_, target, err := canonicalAmendmentTarget("archive/checkpoints/" + strings.TrimSuffix(rel, ".amendment.json"))
			return target, err
		}
	}
	return "", errors.New("amendment path is invalid")
}

func repairTargetFromPath(artifactPath string) (string, error) {
	const prefix = "archive/checkpoint-repairs/"
	if !strings.HasPrefix(artifactPath, prefix) || !strings.HasSuffix(artifactPath, ".repair.json") {
		return "", errors.New("repair path is invalid")
	}
	rel := strings.TrimSuffix(strings.TrimPrefix(artifactPath, prefix), ".repair.json")
	_, target, err := canonicalAmendmentTarget(pathpkg.Join("archive", "checkpoints", rel))
	return target, err
}

func configuredStrictArchive(workspace string) (bool, error) {
	gsdDir := filepath.Join(workspace, ".gsd")
	exists, err := inspectStoreDir(gsdDir, ".gsd directory")
	if err != nil || !exists {
		return false, err
	}
	configPath := filepath.Join(gsdDir, "config.yaml")
	st, err := os.Lstat(configPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf(".gsd/config.yaml could not be inspected: %w", err)
	case backlogroot.IsSymlinkOrReparsePoint(configPath) || !st.Mode().IsRegular():
		return false, errors.New(".gsd/config.yaml must be a regular non-linked file")
	case st.Size() > scanLimits.MaxBytes:
		return false, errors.New(".gsd/config.yaml exceeds the scan size bound")
	}
	data, _, _, readOutcome := readScanArtifact(configPath)
	if readOutcome != nil {
		return false, errors.New(".gsd/config.yaml could not be safely read")
	}
	var config struct {
		Checkpoints *struct {
			StrictArchive *bool `yaml:"strict_archive"`
		} `yaml:"checkpoints"`
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return false, errors.New(".gsd/config.yaml is invalid YAML")
	}
	return config.Checkpoints != nil && config.Checkpoints.StrictArchive != nil && *config.Checkpoints.StrictArchive, nil
}

// inspectStoreDir reports whether dir exists as a real directory. Only a missing
// directory is (false, nil); links and non-directories fail closed.
func inspectStoreDir(dir, label string) (bool, error) {
	_, exists, err := inspectStoreDirIdentity(dir, label)
	return exists, err
}

func inspectStoreDirIdentity(dir, label string) (directoryIdentity, bool, error) {
	st, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return directoryIdentity{}, false, nil
	case err != nil:
		return directoryIdentity{}, false, fmt.Errorf("%s could not be inspected: %w", label, err)
	case backlogroot.IsSymlinkOrReparsePoint(dir) || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0:
		return directoryIdentity{}, false, fmt.Errorf("%s is a symlink or reparse point and is never followed", label)
	case !st.IsDir():
		return directoryIdentity{}, false, fmt.Errorf("%s is not a directory", label)
	}
	identity, err := directoryIdentityFromPath(dir)
	if err != nil {
		return directoryIdentity{}, false, fmt.Errorf("%s identity could not be captured: %w", label, err)
	}
	return identity, true, nil
}

// ToMap renders the report as the JSON object both front ends emit.
func (r Report) ToMap() map[string]any {
	data, _ := json.Marshal(r)
	var result map[string]any
	_ = json.Unmarshal(data, &result)
	return result
}

// ScanSpec is the guarded, read-only scan operation projected over MCP.
func ScanSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "checkpoint",
		Name:        "scan",
		Description: "Classify every checkpoint record under the store (read-only); reports valid, legacy, archived-unresolved, and blocking sets.",
		MCP:         true,
		Params: []ops.ParamSpec{{
			Name:        "strict_archive",
			Type:        ops.ParamBool,
			Description: "Optionally tighten archive-unresolved policy; configured strictness cannot be downgraded.",
		}},
		Handler: func(_ context.Context, params map[string]any) (ops.OperationResult, error) {
			ws, err := os.Getwd()
			if err != nil {
				return ops.OperationResult{Outcome: OutcomeScanError, Code: "WORKSPACE_UNAVAILABLE", Message: "working directory could not be determined"}, nil
			}
			strictArchive, _ := params["strict_archive"].(bool)
			rep, err := ScanWithOptions(ws, ScanOptions{StrictArchive: strictArchive})
			if err != nil {
				return ops.OperationResult{Outcome: OutcomeScanError, Code: "STORE_UNAVAILABLE", Message: err.Error()}, nil
			}
			result := ops.OperationResult{Outcome: OutcomeScanClean, OK: true, Data: rep.ToMap()}
			if rep.ExitCode() == ScanExitBlocking {
				result.Outcome, result.OK = OutcomeScanBlocking, false
				result.Message = fmt.Sprintf("%d blocking record(s); startup must fail closed to operator handoff", rep.Blocking.Count)
			}
			return result, nil
		},
	}
}
