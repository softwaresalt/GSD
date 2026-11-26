package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Review operation outcome tokens.
const (
	OutcomeReviewRecorded = "REVIEW_RECORDED"
	OutcomeReviewRefused  = "REVIEW_REFUSED"
)

// dispatchModes lists the accepted review dispatch modes.
var dispatchModes = []string{"multi-agent", "single-agent-declared-degradation", "same-model-declared-degradation"}

var dispatchModeList = strings.Join(dispatchModes[:len(dispatchModes)-1], ", ") + ", or " + dispatchModes[len(dispatchModes)-1]

func validDispatchMode(mode string) bool { return slices.Contains(dispatchModes, mode) }

const bodyFileREDMarker = "224.004-T:TestReviewOperations_BodyFileReadSourceAllowList"

// AcquireOSLockFileInRoot acquires an OS-backed lock within dirRoot.
func AcquireOSLockFileInRoot(ctx context.Context, dirRoot *os.Root, lockLeaf string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	release, err := acquireOSLockFileInRoot(dirRoot, lockLeaf)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// ReadAllowedArtifactBodyFile validates bodyFile against the workspace docs/scratch
// allowlist on its cleaned lexical workspace-relative path and reads it via
// single-link, no-follow handle checks.
func ReadAllowedArtifactBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) ([]byte, error) {
	lexRel, err := resolveBodyFile(root, bodyFile, planPath, manifestPath, artifactPath)
	if err != nil {
		return nil, err
	}
	data, _, err := ReadContainedReviewFile(root, lexRel, maxConsumerFileBytes)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func resolveBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) (string, error) {
	realRoot, err := resolveRoot(root)
	if err != nil {
		return "", err
	}
	_, segs, err := resolveContainedRelSegments(root, bodyFile)
	if err != nil {
		return "", fmt.Errorf("%w: resolve artifact_body_file: %v", ErrPathEscape, err)
	}
	lexRel := strings.Join(segs, "/")
	abs, rel, err := containedRel(realRoot, root, bodyFile)
	if err != nil {
		return "", fmt.Errorf("%w: resolve artifact_body_file: %v", ErrPathEscape, err)
	}

	// Check the original leaf before using the symlink-resolved path.
	leaf := bodyFile
	if !filepath.IsAbs(leaf) {
		leaf = filepath.Join(root, leaf)
	}
	for _, name := range []string{leaf, abs} {
		info, statErr := os.Lstat(name)
		if statErr != nil {
			if !errors.Is(statErr, os.ErrNotExist) {
				return "", fmt.Errorf("%w: inspect artifact_body_file: %v", ErrPathEscape, statErr)
			}
		} else if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", fmt.Errorf("%w: artifact_body_file must be a regular file", ErrPathEscape)
		}
	}

	ext := strings.ToLower(path.Ext(lexRel))
	if (ext != ".md" && ext != ".txt") || len(path.Base(lexRel)) <= len(ext) {
		return "", fmt.Errorf("%w: artifact_body_file must have a .md or .txt extension", ErrPathEscape)
	}
	docsRoot, err := resolveAllowedDocsRoot(realRoot)
	if err != nil {
		return "", err
	}
	inDocs := strings.HasPrefix(lexRel, docsRoot) && rejectDotComponents(lexRel) == nil
	inScratch := (strings.HasPrefix(lexRel, ".gsd/scratch/") || strings.HasPrefix(lexRel, ".gsd/review-scratch/")) &&
		rejectDotComponents(strings.TrimPrefix(lexRel, ".gsd/")) == nil
	if !inDocs && !inScratch {
		return "", fmt.Errorf("%w: artifact_body_file is outside allowed directories", ErrPathEscape)
	}

	for _, target := range []string{planPath, manifestPath, artifactPath} {
		if strings.TrimSpace(target) == "" {
			continue
		}
		_, tSegs, tLexErr := resolveContainedRelSegments(root, target)
		targetLexRel := strings.Join(tSegs, "/")
		targetAbs, targetRel, targetErr := containedRel(realRoot, root, target)
		if (tLexErr == nil && strings.EqualFold(lexRel, targetLexRel)) ||
			(targetErr == nil && (strings.EqualFold(rel, targetRel) || sameFileAt(abs, targetAbs))) {
			return "", fmt.Errorf("%w: artifact_body_file collides with a recording target", ErrPathEscape)
		}
	}
	return lexRel, nil
}

func reviewRefusal(code, msg string) OperationResult {
	return OperationResult{Outcome: OutcomeReviewRefused, OK: false, Code: code, Message: msg}
}

// reviewWorkspaceRoot returns the workspace (the process working directory), or
// the refusal to report when it cannot be determined.
func reviewWorkspaceRoot() (string, *OperationResult) {
	root, err := os.Getwd()
	if err != nil {
		res := reviewRefusal("WORKSPACE_UNAVAILABLE", "working directory could not be determined")
		return "", &res
	}
	return root, nil
}

func reviewErrorResult(err error) OperationResult {
	code := "RECORDING_FAILED"
	switch {
	case errors.Is(err, ErrPathEscape):
		code = "PATH_REJECTED"
	case errors.Is(err, ErrArtifactExists):
		code = "ARTIFACT_EXISTS"
	case errors.Is(err, ErrAttemptOutOfOrder):
		code = "ATTEMPT_OUT_OF_ORDER"
	case errors.Is(err, ErrReviewResultInvalid):
		code = "RESULT_INVALID"
	case errors.Is(err, ErrPlanRevisionMismatch):
		code = "PLAN_REVISION_MISMATCH"
	case errors.Is(err, ErrManifestNotRecordable):
		code = "MANIFEST_NOT_RECORDABLE"
	case errors.Is(err, ErrRecordingPending):
		code = "RECORDING_PENDING"
	case errors.Is(err, ErrRecordingActive):
		code = "RECORDING_ACTIVE"
	case errors.Is(err, ErrPlanReviewPassCapReached):
		code = "PLAN_REVIEW_PASS_CAP_REACHED"
	}
	return reviewRefusal(code, err.Error())
}

// ReviewRecordResultSpec declares `review record-result`. Paths are
// workspace-relative; the workspace is the process working directory.
func ReviewRecordResultSpec() OperationSpec {
	return OperationSpec{
		Namespace:   "review",
		Name:        "record-result",
		Description: "Record one plan-review attempt (immutable artifact, manifest roster entry, plan review reference) atomically with crash recovery.",
		Params: []ParamSpec{
			{Name: "plan_path", Type: ParamString, Required: true, Description: "Workspace-relative path of the reviewed plan."},
			{Name: "manifest_path", Type: ParamString, Required: true, Description: "Workspace-relative path of the review manifest."},
			{Name: "artifact_path", Type: ParamString, Description: "Workspace-relative path of the new immutable review artifact; omitted in in-place mode."},
			{Name: "in_place", Type: ParamBool, Description: "Update the plan and review manifest in place."},
			{Name: "artifact_body", Type: ParamString, Description: "Artifact content (mutually exclusive with artifact_body_file)."},
			{Name: "artifact_body_file", Type: ParamString, Description: "Markdown or text file under the configured docs root or review scratch directory (mutually exclusive with artifact_body)."},
			{Name: "attempt", Type: ParamInt, Required: true, Description: "Attempt number; must be the next attempt."},
			{Name: "verdict", Type: ParamString, Required: true, Description: "Review verdict."},
			{Name: "plan_revision", Type: ParamInt, Required: true, Description: "Plan revision that was reviewed."},
			{Name: "dispatch_mode", Type: ParamString, Required: true, Description: "Review dispatch mode: " + dispatchModeList + "."},
			{Name: "p0_open", Type: ParamInt, Description: "Current open P0 count for in-place review."},
			{Name: "p1_open", Type: ParamInt, Description: "Current open P1 count for in-place review."},
		},
		MCP: true,
		Handler: func(_ context.Context, p map[string]any) (OperationResult, error) {
			root, refusal := reviewWorkspaceRoot()
			if refusal != nil {
				return *refusal, nil
			}
			str := func(k string) string { s, _ := p[k].(string); return s }
			num := func(k string) int { n, _ := p[k].(int); return n }
			inPlace, hasInPlace := p["in_place"].(bool)
			artifactPath := strings.TrimSpace(str("artifact_path"))
			if !hasInPlace && artifactPath == "" {
				inPlace = true
			}
			if !inPlace && artifactPath == "" {
				return reviewRefusal("RESULT_INVALID", "artifact_path is required outside in-place mode"), nil
			}
			verdict := str("verdict")
			for _, k := range []string{"p0_open", "p1_open"} {
				if raw, ok := p[k]; ok {
					n, valid := asNonNegativeInt(raw)
					if !valid || (verdict == "PASS" && n != 0) {
						return reviewRefusal("RESULT_INVALID", fmt.Sprintf("verdict %q contradicts %s", verdict, k)), nil
					}
				}
			}
			body, hasBody := p["artifact_body"].(string)
			bodyFile, hasFile := p["artifact_body_file"].(string)
			if hasBody == hasFile {
				return reviewRefusal("ARTIFACT_BODY_INVALID", "exactly one of artifact_body or artifact_body_file is required"), nil
			}
			content := []byte(body)
			if hasFile {
				var err error
				content, err = ReadAllowedArtifactBodyFile(root, bodyFile, str("plan_path"), str("manifest_path"), str("artifact_path"))
				if err != nil {
					if errors.Is(err, ErrPathEscape) {
						return reviewRefusal("PATH_REJECTED", "artifact_body_file is not an allowed workspace-contained file"), nil
					}
					return reviewRefusal("ARTIFACT_BODY_UNREADABLE", "artifact_body_file could not be read"), nil
				}
			}
			mode := str("dispatch_mode")
			if !validDispatchMode(mode) {
				return reviewRefusal("RESULT_INVALID", "dispatch_mode must be "+dispatchModeList), nil
			}
			extras := map[string]any{"dispatch_mode": mode}
			for _, k := range []string{"p0_open", "p1_open"} {
				if value, ok := p[k]; ok {
					extras[k] = value
				}
			}
			err := RecordReviewResult(root, ReviewResult{
				PlanPath: str("plan_path"), ManifestPath: str("manifest_path"), ArtifactPath: str("artifact_path"),
				ArtifactBody: content, Attempt: num("attempt"), Verdict: str("verdict"), PlanRevision: num("plan_revision"),
				RosterExtras: extras, InPlace: inPlace,
			})
			if err != nil {
				return reviewErrorResult(err), nil
			}
			return OperationResult{Outcome: OutcomeReviewRecorded, OK: true, Message: "review result recorded"}, nil
		},
	}
}

// ReviewRecoverRecordingSpec declares `review recover-recording`.
func ReviewRecoverRecordingSpec() OperationSpec {
	return OperationSpec{
		Namespace:   "review",
		Name:        "recover-recording",
		Description: "Resolve a review recording interrupted by a crash (roll forward or back); idempotent.",
		Params: []ParamSpec{
			{Name: "manifest_path", Type: ParamString, Required: true, Description: "Workspace-relative path of the review manifest."},
		},
		MCP: true,
		Handler: func(_ context.Context, p map[string]any) (OperationResult, error) {
			root, refusal := reviewWorkspaceRoot()
			if refusal != nil {
				return *refusal, nil
			}
			manifest, _ := p["manifest_path"].(string)
			out, err := RecoverReviewRecording(root, manifest)
			if err != nil {
				return reviewErrorResult(err), nil
			}
			return OperationResult{Outcome: string(out), OK: true, Message: strings.ReplaceAll(string(out), "_", " ")}, nil
		},
	}
}

// RegisterReviewOperations registers the review operations on reg. It is
// idempotent and is called by the binaries' init, never by package ops itself.
func RegisterReviewOperations(reg *Registry) error {
	for _, spec := range []OperationSpec{ReviewRecordResultSpec(), ReviewRecoverRecordingSpec()} {
		if _, ok := reg.Get(spec.Namespace, spec.Name); ok {
			continue
		}
		if err := reg.Register(spec); err != nil {
			return err
		}
	}
	return nil
}
