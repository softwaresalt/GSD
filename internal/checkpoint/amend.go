package checkpoint

import (
	"bytes"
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
	"reflect"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/schemas"
)

const (
	OutcomeAmendPreviewed = "CHECKPOINT_AMEND_PREVIEWED"
	OutcomeAmendApplied   = "CHECKPOINT_AMEND_APPLIED"
	OutcomeAmendNoop      = "CHECKPOINT_AMEND_NOOP"

	amendmentSchemaRel = "checkpoint-amendment/1.0.0.schema.json"
)

var testHookBeforeAmendPublication func()

var errAmendmentPredecessorChanged = errors.New("amendment predecessor changed; restart evaluation")

// AmendmentOverlay is the terminal compatibility projection authored by Amend.
type AmendmentOverlay struct {
	Status     string         `json:"status"`
	Agent      string         `json:"agent,omitempty"`
	SessionID  string         `json:"session_id,omitempty"`
	Phase      string         `json:"phase,omitempty"`
	Context    map[string]any `json:"context,omitempty"`
	Progress   map[string]any `json:"progress,omitempty"`
	ResumeHint string         `json:"resume_hint,omitempty"`
	Provenance map[string]any `json:"provenance,omitempty"`
}

// AmendmentRecord is a compatibility record for an archived checkpoint.
type AmendmentRecord struct {
	SchemaID                  string           `json:"schema_id"`
	SchemaVersion             string           `json:"schema_version"`
	TargetPath                string           `json:"target_path"`
	TargetSHA256              string           `json:"target_sha256"`
	TargetRecordType          string           `json:"target_record_type"`
	SourceSchemaID            string           `json:"source_schema_id"`
	TargetCompatibilityView   string           `json:"target_compatibility_view"`
	Overlay                   AmendmentOverlay `json:"overlay"`
	Assumptions               []string         `json:"assumptions"`
	Evidence                  string           `json:"evidence"`
	Actor                     string           `json:"actor"`
	AppliedAtUTC              string           `json:"applied_at_utc"`
	Reason                    string           `json:"reason"`
	Note                      string           `json:"note,omitempty"`
	ProducerGeneration        string           `json:"producer_generation,omitempty"`
	SupersedesAmendmentSHA256 string           `json:"supersedes_amendment_sha256,omitempty"`
}

// AmendRequest contains the guarded amendment authoring inputs.
type AmendRequest struct {
	TargetPath   string
	Overlay      AmendmentOverlay
	Actor        string
	Reason       string
	Assumptions  []string
	Evidence     string
	Note         string
	AppliedAtUTC string
	Preview      bool
	Apply        bool
	Supersede    bool
}

// Amend previews or atomically applies an amendment without changing its target.
func Amend(ctx context.Context, workspace string, req AmendRequest) ops.OperationResult {
	if req.Preview == req.Apply {
		return refuse(CodeInputAmbiguous, "supply exactly one of preview and apply")
	}
	if req.Supersede && !req.Apply {
		return refuse(CodeInputAmbiguous, "supersede is valid only when apply is enabled")
	}
	if strings.TrimSpace(req.Actor) == "" || strings.TrimSpace(req.Reason) == "" {
		return refuse(CodeInputMissing, "actor and reason are required")
	}
	if len(req.Assumptions) == 0 {
		return refuse(CodeInputMissing, "at least one assumption is required")
	}
	for _, assumption := range req.Assumptions {
		if strings.TrimSpace(assumption) == "" {
			return refuse(CodeInputMissing, "assumptions must not be empty")
		}
	}
	if !IsTerminalStatus(req.Overlay.Status) {
		return refuse(string(TokenAmendmentIntegrityFailed), "overlay status must be terminal")
	}
	targetRel, rel, err := canonicalAmendmentTarget(req.TargetPath)
	if err != nil {
		return refuse(CodePathRejected, "%v", err)
	}
	root, err := resolveCheckpointStore(workspace)
	if err != nil {
		return refuse(CodePathRejected, "checkpoint store unavailable: %v", err)
	}
	targetData, err := readAmendTarget(root, rel)
	if err != nil {
		return refuse(CodePathRejected, "target rejected: %v", err)
	}
	targetHash := sha256Hex(targetData)

	recordType, sourceSchema, compatView, err := classifyAmendTarget(workspace, req.TargetPath, targetData)
	if err != nil {
		return refuse(string(TokenAmendmentIntegrityFailed), "target cannot be amended: %v", err)
	}
	var resolvedSidecar *amendSidecarPairSet
	if recordType == RecordTypeDispositionSidecar {
		pairSet, err := validateAmendSidecarProjection(workspace, root, req.TargetPath, targetData)
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "sidecar projection cannot be amended: %v", err)
		}
		resolvedSidecar = &pairSet
	}
	appliedAt, err := resolveAppliedAt(req.AppliedAtUTC)
	if err != nil {
		return refuse(string(TokenAmendmentIntegrityFailed), "applied_at_utc is invalid: %v", err)
	}
	targetRepairs, err := readAmendTargetRepairs(workspace, root, req.TargetPath)
	if err != nil {
		return refuse(string(TokenAmendmentIntegrityFailed), "repair attestation rejected: %v", err)
	}
	if len(targetRepairs) > 0 {
		if _, err := ResolveHashContinuity(targetRepairs[0].Hops[0].PreRepairSHA256, targetHash, targetRepairs); err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "target repair continuity failed: %v", err)
		}
	}
	record := AmendmentRecord{
		SchemaID:                "checkpoint-amendment",
		SchemaVersion:           "1.0.0",
		TargetPath:              req.TargetPath,
		TargetSHA256:            targetHash,
		TargetRecordType:        string(recordType),
		SourceSchemaID:          string(sourceSchema),
		TargetCompatibilityView: string(compatView),
		Overlay:                 req.Overlay,
		Assumptions:             append([]string(nil), req.Assumptions...),
		Evidence:                req.Evidence,
		Actor:                   req.Actor,
		AppliedAtUTC:            appliedAt,
		Reason:                  req.Reason,
		Note:                    req.Note,
	}
	amendmentRel := amendmentStorePath(root, targetRel)
	legacyRel := legacyAmendmentPath(targetRel)
	if _, err := encodeAndValidateAmendment(workspace, record); err != nil {
		return refuse(string(TokenAmendmentIntegrityFailed), "authored amendment is invalid: %v", err)
	}
	if err := inspectOutputPath(workspace, amendmentRel, false); err != nil {
		return refuse(CodePathRejected, "amendment output rejected: %v", err)
	}
	legacy, legacyExists, err := readOptionalAmendment(root, legacyRel)
	if err != nil {
		return refuse(CodePathRejected, "historical amendment rejected: %v", err)
	}

	evaluate := func(existing []byte, exists, current bool) ([]byte, bool, []string, error) {
		candidate := record
		var chain []string
		if exists {
			existingRecord, err := decodeAndValidateAmendment(workspace, req.TargetPath, existing)
			if err != nil {
				return nil, false, nil, fmt.Errorf("existing amendment is invalid: %w", err)
			}
			if current {
				retained, err := retainedAmendmentFiles(workspace, root, targetRel)
				if err != nil {
					return nil, false, nil, fmt.Errorf("retained amendment history could not be inspected: %w", err)
				}
				chain, err = verifyAmendmentChain(workspace, root, req.TargetPath, existingRecord, existing, legacy, legacyExists, amendmentGenerationLookup(workspace, root, targetRel), retained)
				if err != nil {
					return nil, false, nil, err
				}
			}
			targetArtifact := &scanArtifact{
				id: req.TargetPath, area: scanArchive, recordType: recordType,
				data: targetData, hash: targetHash, size: int64(len(targetData)),
			}
			if _, err := validateAmendmentAgainstTarget(workspace, &existingRecord, targetArtifact, targetRepairs); err != nil {
				return nil, false, nil, fmt.Errorf("existing amendment target continuity failed: %w", err)
			}
			if req.AppliedAtUTC == "" {
				candidate.AppliedAtUTC = existingRecord.AppliedAtUTC
			}
			candidate.TargetSHA256 = existingRecord.TargetSHA256
			candidate.SourceSchemaID = existingRecord.SourceSchemaID
			candidate.TargetCompatibilityView = existingRecord.TargetCompatibilityView
			candidate.SupersedesAmendmentSHA256 = existingRecord.SupersedesAmendmentSHA256
			if reflect.DeepEqual(candidate, existingRecord) {
				return append([]byte(nil), existing...), true, chain, nil
			}
			if !req.Supersede {
				return nil, false, nil, errors.New("different amendment already exists; supersede is required")
			}
			candidate.AppliedAtUTC = appliedAt
			candidate.SupersedesAmendmentSHA256 = sha256Hex(existing)
		}
		encoded, err := encodeAndValidateAmendment(workspace, candidate)
		if err != nil {
			return nil, false, nil, err
		}
		return encoded, false, chain, nil
	}

	if req.Preview {
		existing, exists, err := readOptionalAmendment(workspace, amendmentRel)
		if err != nil {
			return refuse(CodePathRejected, "existing amendment rejected: %v", err)
		}
		current := exists
		if !current {
			if err := refuseOrphanedHistory(workspace, root, targetRel); err != nil {
				return refuse(string(TokenAmendmentIntegrityFailed), "%v", err)
			}
		}
		if !exists && legacyExists {
			existing, exists = legacy, true
		}
		encoded, noop, _, err := evaluate(existing, exists, current)
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "%v", err)
		}
		resultPath := amendmentRel
		if noop && !current {
			resultPath = workspaceAmendmentPath(root, legacyRel)
		}
		data, err := amendmentResultData(req.TargetPath, resultPath, encoded, targetHash, noop)
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "preview result encoding failed: %v", err)
		}
		outcome := OutcomeAmendPreviewed
		return ops.OperationResult{Outcome: outcome, OK: true, Message: "preview completed without disk writes", Data: data}
	}

	guardPaths, guardHashes, guardAbsent, err := amendmentDecisionGuards(root, req.TargetPath, rel, recordType, targetHash, resolvedSidecar)
	if err != nil {
		return refuse(string(TokenAmendmentIntegrityFailed), "decision evidence rejected: %v", err)
	}
	guardPaths = append(guardPaths, legacyRel)
	if legacyExists {
		guardHashes[legacyRel] = sha256Hex(legacy)
	} else {
		guardAbsent[legacyRel] = true
	}
	backlogRel, err := filepath.Rel(workspace, root)
	if err != nil {
		return refuse(CodePathRejected, "resolve checkpoint store relative to workspace: %v", err)
	}
	rebasedHashes, rebasedAbsent := map[string]string{}, map[string]bool{}
	for i, guard := range guardPaths {
		rebased := pathpkg.Join(filepath.ToSlash(backlogRel), guard)
		guardPaths[i] = rebased
		if hash, ok := guardHashes[guard]; ok {
			rebasedHashes[rebased] = hash
		}
		if guardAbsent[guard] {
			rebasedAbsent[rebased] = true
		}
	}
	// A historical no-op must not create even the current store directory. Use
	// a workspace-root CAS target for its lock, and guard the absent current file.
	noopTarget := ".gsd-checkpoint-amendment-noop-" + sha256Hex([]byte(amendmentRel))
	for attempt := 0; attempt < 4; attempt++ {
		existing, current, err := readOptionalAmendment(workspace, amendmentRel)
		if err != nil {
			return refuse(CodePathRejected, "existing amendment rejected: %v", err)
		}
		decisionBytes, decisionExists := existing, current
		if !current {
			if err := refuseOrphanedHistory(workspace, root, targetRel); err != nil {
				return refuse(string(TokenAmendmentIntegrityFailed), "%v", err)
			}
		}
		if !current && legacyExists {
			decisionBytes, decisionExists = legacy, true
		}
		_, initialNoop, chain, err := evaluate(decisionBytes, decisionExists, current)
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "%v", err)
		}
		legacyNoop := initialNoop && !current && legacyExists
		if !legacyNoop {
			if err := inspectOutputPath(workspace, amendmentRel, true); err != nil {
				return refuse(CodePathRejected, "amendment output rejected: %v", err)
			}
		}
		casTarget := amendmentRel
		guards := append([]string(nil), guardPaths...)
		hashes, absent := map[string]string{}, map[string]bool{}
		for name, hash := range rebasedHashes {
			hashes[name] = hash
		}
		for name, value := range rebasedAbsent {
			absent[name] = value
		}
		for _, name := range chain {
			guards = append(guards, name)
			hashes[name] = pathpkg.Base(strings.TrimSuffix(name, ".amendment.json"))
		}
		if legacyNoop {
			casTarget = noopTarget
			guards = append(guards, amendmentRel)
			absent[amendmentRel] = true
		}
		// A supersession publishes the retained predecessor and the new current
		// record in one batch, so both are written under the same locks and a
		// failed publication rolls both back.
		supersede := current && !initialNoop
		retainedRel := ""
		if supersede {
			retainedRel = generationAmendmentPath(root, targetRel, sha256Hex(existing))
			if err := inspectOutputPath(workspace, retainedRel, true); err != nil {
				return refuse(CodePathRejected, "retained amendment output rejected: %v", err)
			}
		}
		noop := false
		casConfig := safefs.CASBackoffConfig{
			MaxReadBytes:          scanLimits.MaxBytes,
			BeforeCheck2:          testHookBeforeAmendPublication,
			AdditionalGuards:      guards,
			ReadOnlyGuards:        true,
			AdditionalGuardSHA256: hashes,
			AdditionalGuardAbsent: absent,
		}
		var casResult safefs.CASWriteResult
		if supersede {
			// The retained predecessor is published before the new head, so a
			// concurrent reader never sees a head whose predecessor is missing.
			casConfig.PublishOrder = []string{retainedRel, amendmentRel}
			var encoded []byte
			err = safefs.CASBatchWriteWithBackoff(ctx, workspace, []string{amendmentRel, retainedRel}, casConfig, func(pre map[string]safefs.FilePreState) (map[string][]byte, error) {
				currentState, retainedState := pre[amendmentRel], pre[retainedRel]
				if !currentState.Exists || sha256Hex(currentState.RawBytes) != sha256Hex(existing) ||
					(retainedState.Exists && !bytes.Equal(retainedState.RawBytes, existing)) {
					return nil, errAmendmentPredecessorChanged
				}
				next, isNoop, _, err := evaluate(currentState.RawBytes, true, true)
				if err != nil {
					return nil, err
				}
				if isNoop {
					return nil, errAmendmentPredecessorChanged
				}
				encoded = next
				return map[string][]byte{amendmentRel: next, retainedRel: existing}, nil
			})
			if err == nil {
				// The batch published exactly encoded under its locks; re-reading
				// the head here would race a later valid supersession.
				casResult = safefs.CASWriteResult{SHA256Hex: sha256Hex(encoded), RawBytes: encoded}
			}
		} else {
			casResult, err = safefs.CASWriteWithBackoff(ctx, workspace, casTarget, casConfig, func(pre safefs.FilePreState) ([]byte, error) {
				if legacyNoop {
					noop = true
					return nil, safefs.ErrCASNoop
				}
				if pre.Exists != current || (pre.Exists && sha256Hex(pre.RawBytes) != sha256Hex(existing)) {
					return nil, errAmendmentPredecessorChanged
				}
				decisionBytes, decisionExists := pre.RawBytes, pre.Exists
				if !pre.Exists && legacyExists {
					decisionBytes, decisionExists = legacy, true
				}
				encoded, isNoop, _, err := evaluate(decisionBytes, decisionExists, pre.Exists)
				if err != nil {
					return nil, err
				}
				noop = isNoop
				if isNoop {
					return nil, safefs.ErrCASNoop
				}
				return encoded, nil
			})
		}
		if errors.Is(err, errAmendmentPredecessorChanged) {
			continue
		}
		if err == nil && noop {
			resultPath, resultBytes := amendmentRel, casResult.RawBytes
			if legacyNoop {
				resultPath, resultBytes = workspaceAmendmentPath(root, legacyRel), legacy
			}
			data, resultErr := amendmentResultData(req.TargetPath, resultPath, resultBytes, targetHash, true)
			if resultErr != nil {
				return refuse(string(TokenAmendmentIntegrityFailed), "idempotent result encoding failed: %v", resultErr)
			}
			return ops.OperationResult{Outcome: OutcomeAmendNoop, OK: true, Message: "identical amendment already exists", Data: data}
		}
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "amendment apply failed: %v", err)
		}
		if sha256Hex(casResult.RawBytes) != casResult.SHA256Hex {
			return refuse(string(TokenAmendmentIntegrityFailed), "amendment post-write verification failed")
		}
		data, err := amendmentResultData(req.TargetPath, amendmentRel, casResult.RawBytes, targetHash, false)
		if err != nil {
			return refuse(string(TokenAmendmentIntegrityFailed), "applied result encoding failed: %v", err)
		}
		return ops.OperationResult{Outcome: OutcomeAmendApplied, OK: true, Message: "append-only amendment applied atomically", Data: data}
	}
	return refuse(string(TokenAmendmentIntegrityFailed), "amendment predecessor changed repeatedly")
}

func refuseOrphanedHistory(workspace, root, targetRel string) error {
	retained, err := retainedAmendmentFiles(workspace, root, targetRel)
	if err != nil {
		return fmt.Errorf("retained amendment history could not be inspected: %w", err)
	}
	if len(retained) > 0 {
		return fmt.Errorf("retained amendment history %s has no current record", retained[0])
	}
	return nil
}

func amendmentDecisionGuards(root, targetPath, rel string, recordType RecordType, targetHash string, pairSet *amendSidecarPairSet) ([]string, map[string]string, map[string]bool, error) {
	guards := []string{rel}
	hashes := map[string]string{rel: targetHash}
	absent := make(map[string]bool)
	addOptional := func(path string) error {
		guards = append(guards, path)
		data, exists, err := readOptionalAmendment(root, path)
		if err != nil {
			return err
		}
		if exists {
			hashes[path] = sha256Hex(data)
		} else {
			absent[path] = true
		}
		return nil
	}
	targetRel := strings.TrimPrefix(targetPath, "archive/checkpoints/")
	repairRel := pathpkg.Join("archive", "checkpoint-repairs", targetRel+".repair.json")
	if err := addOptional(repairRel); err != nil {
		return nil, nil, nil, err
	}
	if recordType == RecordTypeDispositionSidecar {
		if pairSet == nil {
			return nil, nil, nil, errors.New("validated sidecar pair is unavailable")
		}
		if pairSet.sidecarCount > 1 {
			return nil, nil, nil, errors.New("multiple disposition sidecars are paired with one checkpoint target")
		}
		checkpointPath := pairSet.target.Path
		_, checkpointRel, err := canonicalAmendmentTarget(checkpointPath)
		if err != nil {
			return nil, nil, nil, err
		}
		guards = append(guards, checkpointRel)
		hashes[checkpointRel] = pairSet.target.Target.artifact.hash
		checkpointTargetRel := strings.TrimPrefix(checkpointPath, "archive/checkpoints/")
		if err := addOptional(pathpkg.Join("archive", "checkpoint-repairs", checkpointTargetRel+".repair.json")); err != nil {
			return nil, nil, nil, err
		}
	}
	return guards, hashes, absent, nil
}

func canonicalAmendmentTarget(target string) (string, string, error) {
	slash := filepath.ToSlash(target)
	if target == "" || strings.Contains(target, `\`) || strings.HasPrefix(target, "/") || filepath.IsAbs(target) ||
		slash != target || pathpkg.Clean(slash) != slash || !strings.HasPrefix(slash, "archive/checkpoints/") {
		return "", "", errors.New("target must be a canonical archive/checkpoints/ path")
	}
	rel := strings.TrimPrefix(slash, "archive/checkpoints/")
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || rel == ".." {
		return "", "", errors.New("target path is empty or escapes archive/checkpoints")
	}
	for _, part := range strings.Split(rel, "/") {
		if unsafePortablePathComponent(part) {
			return "", "", errors.New("target path contains a non-portable path component")
		}
	}
	return rel, slash, nil
}

func classifyAmendTarget(workspace, targetPath string, data []byte) (RecordType, SchemaID, CompatibilityState, error) {
	recordType := ClassifyRecordType(targetPath)
	switch recordType {
	case RecordTypeCheckpoint:
		out := ClassifyBytesForWorkspace(workspace, data, OriginHistorical)
		if out.SchemaID == "" {
			out.SchemaID = SchemaUnknown
		}
		compatibility := CompatArchivedValid
		if !IsTerminalStatus(out.NormalizedStatus) || out.Blocking {
			compatibility = archivedUnresolvedState(out.SchemaID)
		}
		return recordType, out.SchemaID, compatibility, nil
	case RecordTypeDispositionSidecar:
		out := ValidateDispositionSidecarForWorkspace(workspace, data)
		if out.Blocking {
			return "", "", "", errors.New("disposition sidecar is malformed")
		}
		if out.NormalizedStatus == "resolve" {
			return "", "", "", errors.New("resolved disposition sidecar has no unresolved projection to amend")
		}
		return recordType, SchemaCheckpointDispositionV1, CompatArchivedUnresolved, nil
	default:
		return "", "", "", errors.New("target record type is not amendable")
	}
}

func validateAmendSidecarProjection(workspace, root, sidecarPath string, data []byte) (amendSidecarPairSet, error) {
	pairSet, err := resolveAmendSidecarPairSet(root, sidecarPath, data)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	checkpointPath := pairSet.target.Path
	checkpointData := pairSet.target.Target.artifact.data
	pair, err := decodeDispositionSidecarPair(data)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	repairs, err := readAmendTargetRepairs(workspace, root, checkpointPath)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	actual := sha256Hex(checkpointData)
	for _, expected := range []string{pair.OriginalSHA256, pair.SHA256} {
		if expected == "" {
			continue
		}
		if _, err := ResolveHashContinuity(expected, actual, repairs); err != nil {
			return amendSidecarPairSet{}, fmt.Errorf("sidecar checkpoint hash continuity failed: %w", err)
		}
	}
	if pairSet.sidecarCount > 1 {
		return amendSidecarPairSet{}, errors.New("multiple disposition sidecars are paired with one checkpoint target")
	}
	return pairSet, nil
}

type amendSidecarPairSet struct {
	target       sidecarTargetCandidate
	sidecarCount int
}

func resolveAmendSidecarPairSet(root, sidecarPath string, data []byte) (amendSidecarPairSet, error) {
	checkpointPath := dispositionTargetPath(sidecarPath)
	_, _, err := canonicalAmendmentTarget(checkpointPath)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	contained, err := os.OpenRoot(root)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	defer func() { _ = contained.Close() }()
	candidates := make([]sidecarTargetCandidate, 0)
	sidecars := make([]sidecarPairCandidate, 0)
	err = fs.WalkDir(scanRootFS{root: contained}, "archive/checkpoints", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		sibling := filepath.ToSlash(path)
		switch ClassifyRecordType(sibling) {
		case RecordTypeCheckpoint:
			if !strings.EqualFold(sibling, checkpointPath) {
				return nil
			}
			data, err := readAmendTarget(root, sibling)
			if err != nil {
				return fmt.Errorf("sibling checkpoint %q cannot be read: %w", sibling, err)
			}
			candidates = append(candidates, sidecarTargetCandidate{
				Path: sibling,
				Target: &scanTarget{artifact: &scanArtifact{
					id: sibling, area: scanArchive, recordType: RecordTypeCheckpoint,
					data: data, hash: sha256Hex(data), size: int64(len(data)),
				}},
			})
		case RecordTypeDispositionSidecar:
			if !strings.EqualFold(dispositionTargetPath(sibling), checkpointPath) {
				return nil
			}
			siblingData := data
			if sibling != sidecarPath {
				siblingData, err = readAmendTarget(root, sibling)
				if err != nil {
					return fmt.Errorf("sibling sidecar %q cannot be read: %w", sibling, err)
				}
			}
			sidecars = append(sidecars, sidecarPairCandidate{Path: sibling, Data: siblingData})
		}
		return nil
	})
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	var expectedSidecar *sidecarPairCandidate
	for index := range sidecars {
		if sidecars[index].Path == sidecarPath {
			expectedSidecar = &sidecars[index]
			break
		}
	}
	if expectedSidecar == nil {
		for index := range sidecars {
			if strings.EqualFold(sidecars[index].Path, sidecarPath) {
				expectedSidecar = &sidecars[index]
				break
			}
		}
	}
	if expectedSidecar == nil {
		return amendSidecarPairSet{}, errors.New("amendment sidecar is missing from the paired sibling set")
	}
	resolvedPath, target, err := resolveSidecarCheckpointPair(expectedSidecar.Path, expectedSidecar.Data, candidates)
	if err != nil {
		return amendSidecarPairSet{}, err
	}
	resolved := sidecarTargetCandidate{Path: resolvedPath, Target: target}
	return amendSidecarPairSet{
		target:       resolved,
		sidecarCount: len(sidecars),
	}, nil
}

func readAmendTarget(root, rel string) ([]byte, error) {
	if _, err := safefs.ResolveContainedPath(root, rel); err != nil {
		return nil, err
	}
	contained, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = contained.Close() }()
	st, err := inspectExistingFilePath(contained, rel)
	if err != nil {
		return nil, err
	}
	if st.Size() > scanLimits.MaxBytes {
		return nil, fmt.Errorf("target exceeds the %d-byte bound before hashing", scanLimits.MaxBytes)
	}
	f, err := contained.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, errors.New("target changed between inspection and open")
	}
	data, err := io.ReadAll(io.LimitReader(f, scanLimits.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > scanLimits.MaxBytes {
		return nil, fmt.Errorf("target exceeds the %d-byte bound before hashing", scanLimits.MaxBytes)
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(st, after) || st.Size() != after.Size() || !st.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("target changed while it was being read")
	}
	return data, nil
}

func inspectExistingFilePath(root *os.Root, rel string) (fs.FileInfo, error) {
	parts, err := safeSlashSegments(rel)
	if err != nil {
		return nil, err
	}
	prefix := ""
	for _, part := range parts {
		if prefix == "" {
			prefix = part
		} else {
			prefix = pathpkg.Join(prefix, part)
		}
		st, err := root.Lstat(prefix)
		if err != nil {
			return nil, err
		}
		if st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, errors.New("a symlink, junction, or reparse-point component is forbidden")
		}
		if part != parts[len(parts)-1] && !st.IsDir() {
			return nil, errors.New("a target ancestor is not a directory")
		}
		if part == parts[len(parts)-1] {
			if !st.Mode().IsRegular() {
				return nil, errors.New("target is not a regular file")
			}
			return st, nil
		}
	}
	return nil, errors.New("empty path")
}

func inspectOutputPath(root, rel string, create bool) error {
	if _, err := safefs.ResolveContainedPath(root, rel); err != nil {
		return err
	}
	parts, err := safeSlashSegments(rel)
	if err != nil {
		return err
	}
	contained, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = contained.Close() }()
	cur := ""
	for index, part := range parts {
		cur = pathpkg.Join(cur, part)
		st, err := contained.Lstat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !create {
				return nil
			}
			if index == len(parts)-1 {
				return nil
			}
			if err := contained.Mkdir(cur, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			st, err = contained.Lstat(cur)
			if err != nil {
				return err
			}
		case err != nil:
			return err
		}
		if st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return errors.New("a symlink, junction, or reparse-point component is forbidden")
		}
		if index < len(parts)-1 && !st.IsDir() {
			return errors.New("an output ancestor is not a directory")
		}
		if index == len(parts)-1 && !st.Mode().IsRegular() {
			return errors.New("existing amendment is not a regular file")
		}
	}
	return nil
}

func safeSlashSegments(rel string) ([]string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, `\`) || pathpkg.Clean(rel) != rel {
		return nil, errors.New("path is not a safe relative slash path")
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || unsafePortablePathComponent(part) {
			return nil, errors.New("path contains an unsafe segment")
		}
	}
	return parts, nil
}

func unsafePortablePathComponent(component string) bool {
	if strings.ContainsRune(component, ':') || strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
		return true
	}
	stem := component
	if index := strings.IndexByte(stem, '.'); index >= 0 {
		stem = stem[:index]
	}
	stem = strings.ToUpper(strings.TrimSpace(stem))
	if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" {
		return true
	}
	return len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) &&
		stem[3] >= '1' && stem[3] <= '9'
}

func readOptionalAmendment(root, rel string) ([]byte, bool, error) {
	contained, err := os.OpenRoot(root)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = contained.Close() }()
	st, err := inspectExistingFilePath(contained, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if st.Size() > scanLimits.MaxBytes {
		return nil, false, fmt.Errorf("existing amendment exceeds the %d-byte bound", scanLimits.MaxBytes)
	}
	data, err := readAmendTarget(root, rel)
	return data, true, err
}

func readAmendTargetRepairs(workspace, root, targetPath string) ([]*RepairAttestationRecord, error) {
	rel, _, err := canonicalAmendmentTarget(targetPath)
	if err != nil {
		return nil, err
	}
	repairRel := pathpkg.Join("archive", "checkpoint-repairs", rel+".repair.json")
	data, exists, err := readOptionalAmendment(root, repairRel)
	if err != nil || !exists {
		return nil, err
	}
	record, err := DecodeRepairAttestationRecord(workspace, repairRel, data)
	if err != nil {
		return nil, err
	}
	if record.TargetPath != targetPath {
		return nil, errors.New("repair attestation is not bound to the amendment target")
	}
	if record.TargetRecordType != string(ClassifyRecordType(targetPath)) {
		return nil, errors.New("repair attestation record type does not match the amendment target")
	}
	return []*RepairAttestationRecord{record}, nil
}

func loadCatalogSchema(workspace, relSchemaPath string) ([]byte, error) {
	rel := filepath.ToSlash(relSchemaPath)
	rel = strings.TrimPrefix(rel, "checkpoints/")
	if strings.TrimSpace(workspace) == "" {
		return fs.ReadFile(schemas.CheckpointSchemasFS, pathpkg.Join("checkpoints", rel))
	}
	segments, err := safeSlashSegments(rel)
	if err != nil {
		return nil, fmt.Errorf("schema path: %w", err)
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	parts := append([]string{".gsd", "schemas", "checkpoints"}, segments...)
	candidate := filepath.Join(append([]string{absWS}, parts...)...)
	if _, err := safefs.ResolveContainedPath(absWS, candidate); err != nil {
		return nil, err
	}
	cur := absWS
	for _, part := range parts {
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return fs.ReadFile(schemas.CheckpointSchemasFS, pathpkg.Join("checkpoints", rel))
		}
		if err != nil {
			return nil, err
		}
		if backlogroot.IsSymlinkOrReparsePoint(cur) || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, fmt.Errorf("schema catalog component %q is a symlink or reparse point", part)
		}
	}
	st, err := os.Lstat(cur)
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("pinned schema catalog entry is not a regular file")
	}
	if st.Size() > scanLimits.MaxBytes {
		return nil, errors.New("pinned schema catalog entry is oversized")
	}
	f, err := os.Open(cur)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
		return nil, errors.New("pinned schema catalog changed between inspection and open")
	}
	data, err := io.ReadAll(io.LimitReader(f, scanLimits.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > scanLimits.MaxBytes {
		return nil, errors.New("pinned schema catalog entry is oversized")
	}
	return data, nil
}

func validateCatalogRecord(workspace, relSchemaPath string, data []byte) error {
	if int64(len(data)) > scanLimits.MaxBytes {
		return errors.New("record exceeds the schema validation size bound")
	}
	if _, dup := firstDuplicateKey(data); dup {
		return errors.New("record contains a duplicate key")
	}
	var instance any
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&instance); err != nil {
		return fmt.Errorf("record is not valid JSON: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("record contains trailing JSON")
	}
	schemaData, err := loadCatalogSchema(workspace, relSchemaPath)
	if err != nil {
		return fmt.Errorf("load schema: %w", err)
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaData, &schema); err != nil {
		return fmt.Errorf("decode schema: %w", err)
	}
	if validation := jsonschema.Validate(schema, instance); len(validation) != 0 {
		return fmt.Errorf("record does not satisfy %s: %s", relSchemaPath, validation[0].Path)
	}
	return nil
}

func encodeAndValidateAmendment(workspace string, record AmendmentRecord) ([]byte, error) {
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if err := validateCanonicalAmendmentRecord(data, &record); err != nil {
		return nil, err
	}
	if err := validateEmbeddedCatalogRecord(amendmentSchemaRel, data); err != nil {
		return nil, err
	}
	if err := validateCatalogRecord(workspace, amendmentSchemaRel, data); err != nil {
		return nil, err
	}
	return data, nil
}

func decodeAndValidateAmendment(workspace, targetPath string, data []byte) (AmendmentRecord, error) {
	var record AmendmentRecord
	if err := validateEmbeddedCatalogRecord(amendmentSchemaRel, data); err != nil {
		return record, err
	}
	if err := validateCatalogRecord(workspace, amendmentSchemaRel, data); err != nil {
		return record, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return record, err
	}
	if err := validateCanonicalAmendmentRecord(data, &record); err != nil {
		return record, err
	}
	_, expectedPath, err := canonicalAmendmentTarget(record.TargetPath)
	if err != nil || expectedPath != targetPath {
		return record, errors.New("amendment target_path does not match its target")
	}
	return record, nil
}

func validateCanonicalAmendmentRecord(raw []byte, record *AmendmentRecord) error {
	if _, duplicate := firstDuplicateKey(raw); duplicate {
		return errors.New("record contains a duplicate key")
	}
	if record == nil {
		return errors.New("amendment is nil")
	}
	if _, expected, err := canonicalAmendmentTarget(record.TargetPath); err != nil || expected != record.TargetPath {
		return errors.New("amendment target_path is not canonical")
	}
	if !validSHA256(record.TargetSHA256) {
		return errors.New("amendment target_sha256 is not canonical")
	}
	switch RecordType(record.TargetRecordType) {
	case RecordTypeCheckpoint, RecordTypeDispositionSidecar:
	default:
		return errors.New("amendment target_record_type is invalid")
	}
	if !IsTerminalStatus(record.Overlay.Status) {
		return errors.New("amendment overlay status must be terminal")
	}
	if strings.TrimSpace(record.Actor) == "" || strings.TrimSpace(record.Reason) == "" ||
		strings.TrimSpace(record.SourceSchemaID) == "" || strings.TrimSpace(record.TargetCompatibilityView) == "" {
		return errors.New("amendment required runtime fields are empty")
	}
	if len(record.Assumptions) == 0 {
		return errors.New("amendment assumptions are empty")
	}
	for _, assumption := range record.Assumptions {
		if strings.TrimSpace(assumption) == "" {
			return errors.New("amendment assumption is empty")
		}
	}
	parsed, err := time.Parse(time.RFC3339, record.AppliedAtUTC)
	if err != nil || !strings.HasSuffix(record.AppliedAtUTC, "Z") || parsed.Location() != time.UTC {
		return errors.New("amendment applied_at_utc is not canonical UTC")
	}
	return nil
}

func resolveAppliedAt(raw string) (string, error) {
	if raw == "" {
		return time.Now().UTC().Format(time.RFC3339), nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(raw, "Z") || parsed.Location() != time.UTC {
		return "", errors.New("timestamp must use the UTC Z suffix")
	}
	return raw, nil
}

func amendmentResultData(targetPath, amendmentPath string, encoded []byte, targetHash string, noop bool) (map[string]any, error) {
	var record AmendmentRecord
	if err := json.Unmarshal(encoded, &record); err != nil {
		return nil, err
	}
	if record.TargetSHA256 != "" {
		targetHash = record.TargetSHA256
	}
	return map[string]any{
		"target_path":       targetPath,
		"target_sha256":     targetHash,
		"amendment_path":    amendmentPath,
		"amendment_sha256":  sha256Hex(encoded),
		"amendment":         record,
		"canonical_overlay": record.Overlay,
		"noop":              noop,
	}, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// AmendSpec is the CLI-only guarded checkpoint amendment operation.
func AmendSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "checkpoint",
		Name:        "amend",
		Description: "Preview or apply an append-only amendment to an archived terminal checkpoint.",
		Params: []ops.ParamSpec{
			{Name: "target_path", Type: ops.ParamString, Required: true},
			{Name: "status", Type: ops.ParamString, Required: true},
			{Name: "actor", Type: ops.ParamString, Required: true},
			{Name: "reason", Type: ops.ParamString, Required: true},
			{Name: "assumption", Type: ops.ParamString, Required: true},
			{Name: "evidence", Type: ops.ParamString},
			{Name: "note", Type: ops.ParamString},
			{Name: "preview", Type: ops.ParamBool},
			{Name: "apply", Type: ops.ParamBool},
			{Name: "supersede", Type: ops.ParamBool},
		},
		MCP: false,
		Handler: func(ctx context.Context, params map[string]any) (ops.OperationResult, error) {
			ws, err := os.Getwd()
			if err != nil {
				return refuse(CodePathRejected, "working directory could not be determined"), nil
			}
			stringValue := func(name string) string {
				value, _ := params[name].(string)
				return value
			}
			boolValue := func(name string) bool {
				value, _ := params[name].(bool)
				return value
			}
			assumption := stringValue("assumption")
			req := AmendRequest{
				TargetPath:  stringValue("target_path"),
				Overlay:     AmendmentOverlay{Status: stringValue("status")},
				Actor:       stringValue("actor"),
				Reason:      stringValue("reason"),
				Assumptions: []string{assumption},
				Evidence:    stringValue("evidence"),
				Note:        stringValue("note"),
				Preview:     boolValue("preview"),
				Apply:       boolValue("apply"),
				Supersede:   boolValue("supersede"),
			}
			return Amend(ctx, ws, req), nil
		},
	}
}
