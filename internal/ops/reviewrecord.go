package ops

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Recorder errors.
var (
	ErrArtifactExists           = errors.New("review artifact already exists and is immutable")
	ErrAttemptOutOfOrder        = errors.New("review attempt is not the next attempt")
	ErrReviewResultInvalid      = errors.New("review result is invalid")
	ErrPlanRevisionMismatch     = errors.New("review result plan revision does not match the plan")
	ErrManifestNotRecordable    = errors.New("existing review manifest cannot be appended to")
	ErrRecordingPending         = errors.New("a review recording is pending; run RecoverReviewRecording")
	ErrRecordingActive          = errors.New("a review recording is currently active for this manifest")
	ErrPlanReviewPassCapReached = errors.New("plan review pass cap reached")
	// errSimulatedCrash is the test seam's "process died here" signal: the
	// recorder returns immediately without rolling back.
	errSimulatedCrash = errors.New("simulated crash")
)

// Recorder steps, in execution order. The seam hook is called before each.
const (
	recordStepIntent   = "intent"
	recordStepArtifact = "artifact"
	recordStepManifest = "manifest"
	recordStepPlan     = "plan"
	recordStepFinish   = "finish"
)

// ReviewResult is one review attempt to record. All paths are
// workspace-relative and must resolve inside the workspace root.
type ReviewResult struct {
	PlanPath     string
	ManifestPath string
	// ArtifactPath is the immutable per-attempt review artifact.
	ArtifactPath string
	ArtifactBody []byte
	Attempt      int
	Verdict      string
	PlanRevision int
	// RosterExtras are additional keys stored on the roster entry. They never
	// override attempt, artifact, verdict or plan_revision.
	RosterExtras map[string]any
	InPlace      bool
}

const MaxPlanReviewPasses = 2

func ValidatePlanReviewPassBudget(manifest *CanonicalReviewManifest, verdict string) error {
	if verdict != "PASS" && verdict != "FAIL" {
		return fmt.Errorf("%w: unsupported in-place verdict %q", ErrReviewResultInvalid, verdict)
	}
	if manifest != nil && manifest.LatestAttempt != nil {
		if *manifest.LatestAttempt >= MaxPlanReviewPasses {
			return ErrPlanReviewPassCapReached
		}
	}
	return nil
}

// RecoveryOutcome reports what RecoverReviewRecording did.
type RecoveryOutcome string

// Recovery outcomes.
const (
	RecoveryNothingPending RecoveryOutcome = "nothing_pending"
	RecoveryRolledBack     RecoveryOutcome = "rolled_back"
	RecoveryRolledForward  RecoveryOutcome = "rolled_forward"
)

// ReadContainedReviewSurface reads a workspace-contained review surface
// (plan, manifest, artifact, or intent) via single-link, no-follow handle checks.
func ReadContainedReviewSurface(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error) {
	return ReadContainedReviewFile(workspaceRoot, candidatePath, maxBytes)
}

// RecordReviewResult records one review result across the immutable artifact,
// the manifest roster entry and top-level selection fields, and the plan's
// review reference (review_manifest and source_history).
//
// DESIGN. Three files cannot be replaced in one filesystem operation, so the
// recorder makes the unavoidable window harmless instead of pretending it is
// absent:
//
//  1. Everything is computed and verified in memory first (paths contained,
//     artifact absent, attempt is next, existing manifest recordable, new
//     manifest re-normalizes and validates, plan edit re-parses). A failure here
//     writes no recording state; acquireManifestLock may already have created
//     the manifest directory and the (transient) lock file.
//  2. An intent marker (<manifest dir>/.<manifest>.review-pending.json, created
//     O_EXCL) records the pending work so ErrRecordingPending can be detected;
//     it does not provide mutual exclusion (the OS-released lock does). It names
//     the artifact, its digest, and the intended plan bytes.
//  3. The artifact is written BEFORE the manifest, so the manifest can never
//     point at a missing artifact. The manifest is the single commit point: its
//     atomic replace makes the roster entry and the selection fields appear
//     together. The plan reference follows, then the marker is removed.
//  4. Any failure short of a crash rolls back in reverse order (plan,
//     manifest, artifact, marker) from in-memory originals. If rollback itself
//     fails the marker stays.
//  5. A crash leaves the marker. An artifact with no roster entry therefore only
//     exists while the marker that names it exists, and RecoverReviewRecording
//     resolves it deterministically: roster entry present => roll forward
//     (finish the plan reference), absent => roll back (delete the artifact).
//
// Every write except the exclusive intent marker (written by createExclusive)
// goes through AtomicWriteFile, so no reader ever observes a partial file. Missing parent directories of the artifact and manifest are
// created durably (mkdirAllDurable); they are not removed on rollback. The plan,
// manifest and artifact paths must be Markdown files without dot-prefixed
// components under the plans and reviews directories configured in
// .gsd/config.yaml (default docs/plans and docs/reviews); anything else is
// refused with ErrPathEscape. A single writer per manifest is
// enforced by an OS-released exclusive lock on
// <manifest dir>/.<manifest>.review.lock (acquireManifestLock), held from before
// the in-memory snapshot until the recording finishes or rolls back; the kernel
// drops it if the process dies, so a crashed recording's marker is resolved only
// by RecoverReviewRecording.
func RecordReviewResult(root string, r ReviewResult) error {
	return recordReviewResult(root, r, nil)
}

func recordReviewResult(root string, r ReviewResult, hook func(step string) error) error {
	for _, k := range []string{"p0_open", "p1_open"} {
		if raw, ok := r.RosterExtras[k]; ok {
			n, valid := asNonNegativeInt(raw)
			if !valid || (r.Verdict == "PASS" && n != 0) {
				return fmt.Errorf("%w: verdict contradicts %s", ErrReviewResultInvalid, k)
			}
		}
	}
	if r.InPlace || strings.TrimSpace(r.ArtifactPath) == "" || r.ArtifactPath == r.ManifestPath {
		return recordInPlaceReviewResult(root, r)
	}
	release, err := acquireManifestLock(root, r.ManifestPath)
	if err != nil {
		return err
	}
	defer release()

	p, err := prepareRecording(root, r)
	if err != nil {
		return err
	}

	var wrote struct{ intent, artifact, manifest, plan bool }
	step := func(name string) error {
		if hook == nil {
			return nil
		}
		return hook(name)
	}
	rollback := func(cause error) error {
		if errors.Is(cause, errSimulatedCrash) {
			return cause
		}
		// A hard error stops the chain: later steps would delete the manifest or
		// artifact while an earlier surface still references them, so the marker
		// stays and RecoverReviewRecording rolls forward from what is on disk. A
		// parent-sync error is not hard: the rename took effect, so earlier
		// surfaces are still restored, but the marker is retained.
		var rerrs []error
		stopped := func(err error) bool {
			if err == nil {
				return false
			}
			rerrs = append(rerrs, err)
			return !errors.Is(err, ErrAtomicWriteParentSync)
		}
		hard := false
		if wrote.plan {
			hard = stopped(AtomicWriteFile(p.planAbs, p.planOld, p.planPerm))
		}
		if !hard && wrote.manifest {
			hard = stopped(restoreManifest(p))
		}
		if !hard && wrote.artifact {
			stopped(removeFileDurable(p.artifactAbs))
		}
		if joined := errors.Join(rerrs...); joined != nil {
			return fmt.Errorf("%w; rollback incomplete, intent marker retained: %w", cause, joined)
		}
		if wrote.intent {
			if err := removeIntent(p.intentAbs); err != nil {
				if errors.Is(err, ErrAtomicWriteParentSync) {
					return fmt.Errorf("%w; intent marker removed but directory sync failed: %w", cause, err)
				}
				return fmt.Errorf("%w; intent marker not removed: %w", cause, err)
			}
		}
		return cause
	}

	if err := step(recordStepIntent); err != nil {
		return rollback(err)
	}
	if err := createExclusive(p.realRoot, p.intentAbs, p.intentBytes); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrRecordingPending
		}
		_ = os.Remove(p.intentAbs) // a torn marker names nothing that was written
		return fmt.Errorf("record review: write intent: %w", err)
	}
	wrote.intent = true

	if err := step(recordStepArtifact); err != nil {
		return rollback(err)
	}
	if err := mkdirAllDurable(p.realRoot, filepath.Dir(p.artifactAbs)); err != nil {
		return rollback(fmt.Errorf("record review: mkdir artifact dir: %w", err))
	}
	// A parent-sync failure means the rename already took effect on disk, so
	// rollback must undo it.
	if err := AtomicWriteManagedTextForRelPath(p.artifactAbs, p.artifactRel, p.artifactBody, 0o644); err != nil {
		wrote.artifact = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write artifact: %w", err))
	}
	wrote.artifact = true

	if err := step(recordStepManifest); err != nil {
		return rollback(err)
	}
	if err := AtomicWriteManagedTextForRelPath(p.manifestAbs, p.manifestRel, p.manifestNew, 0o644); err != nil {
		wrote.manifest = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write manifest: %w", err))
	}
	wrote.manifest = true

	if err := step(recordStepPlan); err != nil {
		return rollback(err)
	}
	if err := AtomicWriteManagedTextForRelPath(p.planAbs, p.planRel, p.planNew, p.planPerm); err != nil {
		wrote.plan = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write plan: %w", err))
	}
	wrote.plan = true

	if err := step(recordStepFinish); err != nil {
		return rollback(err)
	}
	if err := removeIntent(p.intentAbs); err != nil {
		if errors.Is(err, ErrAtomicWriteParentSync) {
			return fmt.Errorf("record review: committed; intent marker removed but directory sync failed: %w", err)
		}
		return fmt.Errorf("record review: committed but intent marker not removed (run RecoverReviewRecording): %w", err)
	}
	return nil
}

// recordInPlaceReviewResult keeps a durable intent until the two-file CAS
// batch completes. Recovery can distinguish old and new states after a crash.
func recordInPlaceReviewResult(root string, r ReviewResult) error {
	if strings.EqualFold(r.Verdict, "ADVISORY") {
		p0, ok0 := asNonNegativeInt(r.RosterExtras["p0_open"])
		p1, ok1 := asNonNegativeInt(r.RosterExtras["p1_open"])
		if !ok0 || !ok1 || p0 != 0 || p1 != 0 {
			return fmt.Errorf("%w: advisory requires explicit zero P0 and P1 counts", ErrReviewResultInvalid)
		}
		r.Verdict = "PASS"
	}
	release, err := acquireManifestLock(root, r.ManifestPath)
	if err != nil {
		return err
	}
	defer release()
	realRoot, err := resolveRoot(root)
	if err != nil {
		return err
	}
	_, planRel, err := containedRel(realRoot, root, r.PlanPath)
	if err != nil {
		return err
	}
	_, manifestRel, err := containedRel(realRoot, root, r.ManifestPath)
	if err != nil {
		return err
	}
	if err := validateReviewSurfacePath(realRoot, planRel, "plan"); err != nil {
		return err
	}
	if err := validateReviewSurfacePath(realRoot, manifestRel, "manifest"); err != nil {
		return err
	}
	if strings.EqualFold(planRel, manifestRel) || sameFileAt(filepath.Join(realRoot, filepath.FromSlash(planRel)), filepath.Join(realRoot, filepath.FromSlash(manifestRel))) {
		return fmt.Errorf("%w: plan and manifest must be distinct", ErrReviewResultInvalid)
	}
	pending, err := findPendingIntentForManifest(realRoot, manifestRel)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(pending); err == nil {
		return ErrRecordingPending
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	oldPlan, err := captureContainedPreState(root, r.PlanPath)
	if err != nil {
		return err
	}
	oldManifest, err := captureContainedPreState(root, r.ManifestPath)
	if err != nil {
		return err
	}
	planNew, manifestNew, err := prepareInPlaceRecording(planRel, manifestRel, oldPlan, oldManifest, r)
	if err != nil {
		return err
	}
	intent := reviewIntent{Version: 2, Manifest: manifestRel, Plan: planRel, Attempt: r.Attempt,
		PlanOldSHA256: oldPlan.SHA256Hex, PlanOld: oldPlan.RawBytes, PlanNew: planNew,
		ManifestOld: oldManifest.RawBytes, ManifestNew: manifestNew, ManifestExists: oldManifest.Exists,
		PlanMode: oldPlan.Mode, ManifestMode: oldManifest.Mode}
	intentBytes, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	if int64(len(intentBytes)) > maxIntentBytes {
		return fmt.Errorf("%w: review intent exceeds %d bytes", ErrReviewResultInvalid, maxIntentBytes)
	}
	intentAbs := intentMarkerAbs(realRoot, manifestRel)
	if err := createExclusive(realRoot, intentAbs, intentBytes); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrRecordingPending
		}
		return fmt.Errorf("record review: write intent: %w", err)
	}
	err = casBatchContainedInPlace(context.Background(), root, realRoot, r.PlanPath, planRel, oldPlan, planNew, r.ManifestPath, manifestRel, oldManifest, manifestNew)
	if err != nil {
		nowPlan, pErr := captureContainedPreState(root, r.PlanPath)
		nowManifest, mErr := captureContainedPreState(root, r.ManifestPath)
		if pErr == nil && mErr == nil && sameCAS(nowPlan, oldPlan) && sameCAS(nowManifest, oldManifest) {
			if removeErr := removeIntent(intentAbs); removeErr != nil {
				return fmt.Errorf("%w; intent cleanup failed: %v", err, removeErr)
			}
		}
		return err
	}
	return removeIntent(intentAbs)
}

const maxIntentBytes = 4 * maxManifestBytes

func captureContainedPreState(root, candidatePath string) (FilePreState, error) {
	raw, st, err := ReadContainedReviewSurface(root, candidatePath, maxManifestBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return FilePreState{}, nil
	}
	if err != nil {
		return FilePreState{}, err
	}
	return FilePreState{
		Exists:          true,
		Size:            st.Size(),
		Mode:            st.Mode(),
		ModTimeUnixNano: st.ModTime().UnixNano(),
		SHA256Hex:       sha256Hex(raw),
		RawBytes:        raw,
	}, nil
}

func casBatchContainedInPlace(ctx context.Context, root, realRoot, planOrig, planRel string, oldPlan FilePreState, planNew []byte, manOrig, manRel string, oldManifest FilePreState, manNew []byte) error {
	type inPlaceTarget struct {
		orig string
		rel  string
		abs  string
		old  FilePreState
		newB []byte
	}
	planAbs := filepath.Join(realRoot, filepath.FromSlash(planRel))
	manAbs := filepath.Join(realRoot, filepath.FromSlash(manRel))
	targets := []inPlaceTarget{
		{orig: planOrig, rel: planRel, abs: planAbs, old: oldPlan, newB: planNew},
		{orig: manOrig, rel: manRel, abs: manAbs, old: oldManifest, newB: manNew},
	}
	if targets[0].rel > targets[1].rel {
		targets[0], targets[1] = targets[1], targets[0]
	}
	attemptOnce := func() (err error) {
		for _, t := range targets {
			cur, cerr := captureContainedPreState(root, t.orig)
			if cerr != nil {
				return cerr
			}
			if !sameCAS(cur, t.old) {
				return ErrCASConflict
			}
		}
		locks := make([]*sharedFileLock, 0, len(targets))
		defer func() {
			for i := len(locks) - 1; i >= 0; i-- {
				if releaseErr := locks[i].release(); releaseErr != nil {
					err = fmt.Errorf("CAS lock release failed: %v; operation: %v", releaseErr, err)
				}
			}
		}()
		for _, t := range targets {
			lock, lockErr := acquireSharedFileLock(t.abs)
			if lockErr != nil {
				return lockErr
			}
			locks = append(locks, lock)
		}
		for _, t := range targets {
			cur, cerr := captureContainedPreState(root, t.orig)
			if cerr != nil {
				return cerr
			}
			if !sameCAS(cur, t.old) {
				return ErrCASConflict
			}
		}
		written := make([]inPlaceTarget, 0, len(targets))
		post := make(map[string]FilePreState, len(targets))
		rollback := func(cause error) error {
			for i := len(written) - 1; i >= 0; i-- {
				t := written[i]
				cur, e := captureContainedPreState(root, t.orig)
				if e != nil || !sameCAS(cur, post[t.rel]) {
					return fmt.Errorf("CAS rollback refused changed target %q: %v; original: %v", t.rel, e, cause)
				}
				if t.old.Exists {
					e = AtomicWriteFile(t.abs, t.old.RawBytes, casFilePerm(t.old.Mode))
					if e == nil {
						mt := time.Unix(0, t.old.ModTimeUnixNano)
						e = os.Chtimes(t.abs, mt, mt)
					}
				} else {
					e = os.Remove(t.abs)
					if e == nil {
						e = syncDirDurable(filepath.Dir(t.abs))
					}
				}
				if e != nil {
					return fmt.Errorf("CAS rollback failed for %q: %v; original: %v", t.rel, e, cause)
				}
			}
			return cause
		}
		for _, t := range targets {
			perm := fs.FileMode(0o600)
			if t.old.Exists {
				perm = casFilePerm(t.old.Mode)
			}
			writeErr := atomicWriteManagedTextChecked(t.abs, t.rel, t.newB, perm, func() error {
				if e := ctx.Err(); e != nil {
					return e
				}
				for _, lock := range locks {
					if e := lock.checkOwnership(); e != nil {
						return fmt.Errorf("CAS lock lost: %w", e)
					}
				}
				cur, cerr := captureContainedPreState(root, t.orig)
				if cerr != nil {
					return cerr
				}
				if !sameCAS(cur, t.old) {
					return ErrCASConflict
				}
				return nil
			})
			if writeErr != nil && !errors.Is(writeErr, ErrAtomicWriteParentSync) {
				return rollback(writeErr)
			}
			after, postErr := captureContainedPreState(root, t.orig)
			if postErr != nil {
				if writeErr != nil {
					return rollback(fmt.Errorf("%w; CAS post-write verification failed for %q: %v", writeErr, t.rel, postErr))
				}
				return rollback(fmt.Errorf("CAS post-write verification failed for %q: %v", t.rel, postErr))
			}
			if after.SHA256Hex != sha256Hex(NormalizeManagedTextBytesForPath(t.rel, t.newB)) {
				if writeErr != nil {
					return rollback(fmt.Errorf("%w; CAS post-write digest mismatch", writeErr))
				}
				return rollback(errors.New("CAS post-write digest mismatch"))
			}
			post[t.rel] = after
			written = append(written, t)
			if writeErr != nil {
				return rollback(writeErr)
			}
		}
		return nil
	}
	for retry := 0; retry <= MaxRetries; retry++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := attemptOnce()
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrRecordingActive) && !errors.Is(err, ErrCASConflict) {
			return err
		}
		if retry == MaxRetries {
			return fmt.Errorf("%w: %v", ErrCASContentionExhausted, err)
		}
		if err := casSleep(ctx, CASBackoffConfig{}, retry+1); err != nil {
			return err
		}
	}
	return ErrCASContentionExhausted
}

var volatileReviewReference = regexp.MustCompile(`(?i)(\{\{[^}]*\b(?:HEAD|COMMIT|SHA|WORKTREE)[^}]*\}\}|<\s*(?:head|commit|worktree)[-_ ]?(?:sha|hash)\s*>|\$\(git\s+(?:rev-parse|status)[^)]*\))`)
var volatileLiveHash = regexp.MustCompile(`(?i)\b(?:this|own|current)\s+(?:file|commit|head|worktree)(?:\s+(?:sha|hash|commit))?\s*[:=]\s*` + "`?" + `[0-9a-f]{7,64}\b`)

func prepareInPlaceRecording(planRel, manifestRel string, plan, manifest FilePreState, r ReviewResult) ([]byte, []byte, error) {
	if !plan.Exists || r.Attempt < 1 || r.PlanRevision < 0 || len(r.ArtifactBody) == 0 {
		return nil, nil, fmt.Errorf("%w: missing plan, review body, attempt, or revision", ErrReviewResultInvalid)
	}
	artifactBody := NormalizeManagedTextBytesForPath("summary.md", r.ArtifactBody)
	if volatileReviewReference.Match(artifactBody) || volatileLiveHash.Match(artifactBody) {
		return nil, nil, fmt.Errorf("%w: non-canonical or volatile review content in %s", ErrReviewResultInvalid, "summary.md")
	}
	planRaw := NormalizeManagedTextBytesForPath(planRel, plan.RawBytes)
	manifestRaw := NormalizeManagedTextBytesForPath(manifestRel, manifest.RawBytes)
	for _, v := range []struct {
		path string
		data []byte
	}{{planRel, planRaw}, {manifestRel, manifestRaw}} {
		if volatileReviewReference.Match(v.data) || volatileLiveHash.Match(v.data) {
			return nil, nil, fmt.Errorf("%w: non-canonical or volatile review content in %s", ErrReviewResultInvalid, v.path)
		}
	}
	for _, k := range []string{"p0_open", "p1_open"} {
		if raw, ok := r.RosterExtras[k]; ok {
			n, valid := asNonNegativeInt(raw)
			if !valid || (r.Verdict == "PASS" && n != 0) {
				return nil, nil, fmt.Errorf("%w: verdict contradicts %s", ErrReviewResultInvalid, k)
			}
		}
	}
	planID, err := checkPlanRevision(planRaw, r.PlanRevision)
	if err != nil {
		return nil, nil, err
	}
	if planID == "" {
		planID = planIDFromPath(planRel)
	}
	top := map[string]any{}
	body := ""
	framed := strings.EqualFold(path.Ext(manifestRel), ".md")
	next := 1
	if manifest.Exists {
		m, q := NormalizeReviewManifest(manifestRaw)
		if q != nil {
			return nil, nil, fmt.Errorf("%w: quarantined: %s", ErrManifestNotRecordable, q.Detail)
		}
		if m.PlanID != planID || (m.PlanPath != "" && cleanPlanPath(m.PlanPath) != cleanPlanPath(planRel)) ||
			(m.Family != ManifestFamilyA && m.Family != ManifestFamilyC) {
			return nil, nil, ErrManifestNotRecordable
		}
		if err := ValidateCanonicalReviewManifest(m); err != nil {
			return nil, nil, fmt.Errorf("%w: %v", ErrManifestNotRecordable, err)
		}
		if err := ValidatePlanReviewPassBudget(&m, r.Verdict); err != nil {
			return nil, nil, err
		}
		if m.LatestAttempt != nil {
			next = *m.LatestAttempt + 1
		}
		yamlText, rest, isFramed, _ := splitFrontmatter(string(manifestRaw))
		body, framed = rest, isFramed
		if yaml.Unmarshal([]byte(yamlText), &top) != nil || top == nil {
			return nil, nil, ErrManifestNotRecordable
		}
	} else if err := ValidatePlanReviewPassBudget(nil, r.Verdict); err != nil {
		return nil, nil, err
	}
	if r.Attempt != next {
		return nil, nil, fmt.Errorf("%w: got %d, next is %d", ErrAttemptOutOfOrder, r.Attempt, next)
	}
	if top["plan_id"] == nil {
		top["plan_id"] = planID
	}
	if top["plan_path"] == nil && top["plan"] == nil {
		top["plan_path"] = planRel
	}
	for _, k := range []string{"p0_open", "p1_open"} {
		if count, ok := r.RosterExtras[k]; ok {
			top[k] = count
		} else if r.Verdict == "PASS" && top[k] != nil {
			if n, ok := asNonNegativeInt(top[k]); !ok || n != 0 {
				return nil, nil, fmt.Errorf("%w: PASS requires current zero %s", ErrReviewResultInvalid, k)
			}
		}
	}
	entry := map[string]any{}
	for k, v := range r.RosterExtras {
		entry[k] = v
	}
	entry["attempt"], entry["artifact"], entry["verdict"], entry["plan_revision"] = r.Attempt, manifestRel, r.Verdict, r.PlanRevision
	roster, _ := top["attempts"].([]any)
	top["attempts"] = append(roster, entry)
	top["latest_attempt"], top["latest_artifact"], top["verdict"], top["plan_revision"] = r.Attempt, manifestRel, r.Verdict, r.PlanRevision
	y, err := yaml.Marshal(top)
	if err != nil {
		return nil, nil, err
	}
	body = upsertReviewSection(body, "Latest Review Summary", strings.TrimSpace(string(artifactBody)))
	manifestNew := append([]byte(nil), y...)
	if framed {
		manifestNew = []byte("---\n" + string(y) + "---\n" + body)
	}
	manifestNew = NormalizeManagedTextBytesForPath(manifestRel, manifestNew)
	m, q := NormalizeReviewManifest(manifestNew)
	if q != nil || ValidateCanonicalReviewManifest(m) != nil {
		return nil, nil, fmt.Errorf("%w: invalid updated manifest", ErrReviewResultInvalid)
	}
	hist := fmt.Sprintf("review attempt %d: %s (plan revision %d) -> %s", r.Attempt, r.Verdict, r.PlanRevision, manifestRel)
	planNew, err := updatePlanReviewReference(planRaw, manifestRel, hist)
	if err != nil {
		return nil, nil, err
	}
	section := fmt.Sprintf("Review pass %d: **%s** (plan revision %d). See `%s`.", r.Attempt, r.Verdict, r.PlanRevision, manifestRel)
	planOut := NormalizeManagedTextBytesForPath(planRel, []byte(upsertReviewSection(string(planNew), "Plan Review", section)))
	return planOut, manifestNew, nil
}

// UpsertReviewSectionFenced updates or appends a Markdown H2 section while ignoring headings inside fenced code blocks.
func UpsertReviewSectionFenced(body, heading, replacement string) string {
	return upsertReviewSection(body, heading, replacement)
}

func upsertReviewSection(text, title, content string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	start, end, fence := -1, len(lines), ""
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			mark := trim[:3]
			switch fence {
			case "":
				fence = mark
			case mark:
				fence = ""
			}
			continue
		}
		if fence != "" || strings.HasPrefix(line, "    ") {
			continue
		}
		if start < 0 && trim == "## "+title {
			start = i
			continue
		}
		if start >= 0 && (strings.HasPrefix(trim, "# ") || strings.HasPrefix(trim, "## ")) {
			end = i
			break
		}
	}
	replacement := []string{"## " + title, "", content, ""}
	if start < 0 {
		if len(lines) == 1 && lines[0] == "" {
			lines = nil
		}
		lines = append(lines, "")
		lines = append(lines, replacement...)
	} else {
		lines = append(append(append([]string(nil), lines[:start]...), replacement...), lines[end:]...)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// restoreManifest puts the manifest back to its pre-recording state: the
// original bytes, or no file when the recording created it.
func restoreManifest(p *preparedRecording) error {
	if p.manifestOld == nil {
		return removeFileDurable(p.manifestAbs)
	}
	return AtomicWriteFile(p.manifestAbs, p.manifestOld, 0o644)
}

type preparedRecording struct {
	realRoot                                     string
	planRel, manifestRel, artifactRel            string
	planAbs, manifestAbs, artifactAbs, intentAbs string
	planOld, planNew                             []byte
	planPerm                                     os.FileMode
	manifestOld, manifestNew                     []byte // manifestOld is nil when the manifest did not exist
	artifactBody, intentBytes                    []byte
}

type reviewIntent struct {
	Version        int         `json:"version"`
	Manifest       string      `json:"manifest"`
	Plan           string      `json:"plan"`
	Artifact       string      `json:"artifact"`
	Attempt        int         `json:"attempt"`
	ArtifactSHA256 string      `json:"artifact_sha256"`
	PlanOldSHA256  string      `json:"plan_old_sha256"`
	PlanNew        []byte      `json:"plan_new"`
	PlanOld        []byte      `json:"plan_old,omitempty"`
	ManifestOld    []byte      `json:"manifest_old,omitempty"`
	ManifestNew    []byte      `json:"manifest_new,omitempty"`
	ManifestExists bool        `json:"manifest_exists,omitempty"`
	PlanMode       os.FileMode `json:"plan_mode,omitempty"`
	ManifestMode   os.FileMode `json:"manifest_mode,omitempty"`
}

func pendingIntentRel(manifestRel string) string {
	return path.Join(path.Dir(manifestRel), "."+path.Base(manifestRel)+".review-pending.json")
}

// intentMarkerAbs is the marker path for the contained manifest mRel. The leaf
// is deliberately never passed through ResolveContainedPath: that would follow
// a symlink planted at the marker and let a read or unlink reach its target.
func intentMarkerAbs(realRoot, mRel string) string {
	return filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(mRel)))
}

// rejectUnsafeIntentLeaf refuses a symlink, reparse point or any non-regular
// file at the marker leaf without opening it. An absent leaf is fine.
func rejectUnsafeIntentLeaf(intentAbs string) error {
	info, err := os.Lstat(intentAbs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("recover: stat intent marker: %w", err)
	case info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular():
		return fmt.Errorf("%w: review intent marker %s is not a regular file", ErrPathEscape, filepath.Base(intentAbs))
	}
	return nil
}

// manifestLockRel lower-cases the manifest basename so case variants of one
// manifest contend on a single lock even before the manifest exists on a
// case-insensitive filesystem. pendingIntentRel stays case-preserving.
func manifestLockRel(manifestRel string) string {
	return path.Join(path.Dir(manifestRel), "."+strings.ToLower(path.Base(manifestRel))+".review.lock")
}

// acquireManifestLock takes the per-manifest exclusive OS file lock that
// serializes RecordReviewResult and RecoverReviewRecording. The lock path is
// derived from the CANONICAL manifest identity, so a symlink alias and its
// target contend on the same lock. lockAbs itself is deliberately never passed
// through containedRel / EvalSymlinks: that would dereference a symlink planted
// at the lock leaf and let lock metadata or release touch its target.
func acquireManifestLock(root, manifestPath string) (release func(), err error) {
	realRoot, err := resolveRoot(root)
	if err != nil {
		return nil, fmt.Errorf("record review: %w", err)
	}
	manifestAbs, mRel, err := containedRel(realRoot, root, manifestPath)
	if err != nil {
		return nil, err
	}
	// A manifest that is the workspace root itself has its parent outside the
	// workspace; refuse before anything is derived, created or opened there.
	parentDirAbs := filepath.Dir(manifestAbs)
	if mRel == "." {
		return nil, fmt.Errorf("%w: manifest path resolves to the workspace root", ErrPathEscape)
	}
	if pr, relErr := filepath.Rel(realRoot, parentDirAbs); relErr != nil || pr == ".." || strings.HasPrefix(pr, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%w: manifest directory is outside the workspace", ErrPathEscape)
	}
	if err := validateReviewSurfacePath(realRoot, mRel, "manifest"); err != nil {
		return nil, err
	}
	if err := mkdirAllDurable(realRoot, parentDirAbs); err != nil {
		return nil, fmt.Errorf("record review: create manifest dir: %w", err)
	}
	if _, _, err := containedRel(realRoot, root, path.Dir(mRel)); err != nil {
		return nil, err
	}
	lockAbs := filepath.Join(parentDirAbs, path.Base(manifestLockRel(filepath.Base(manifestAbs))))
	rel, err := acquireOSLockFile(lockAbs)
	if err != nil {
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(rel) }, nil
}

// manifestPathsAlias reports whether two workspace-relative manifest spellings
// are the same filesystem entry. Only case variants of one path can alias, and
// only os.SameFile may say so: on a case-sensitive filesystem the two spellings
// are distinct manifests with distinct markers. When a manifest does not exist
// yet, the markers beside it are compared instead.
func manifestPathsAlias(realRoot, relA, relB string) bool {
	if relA == relB {
		return true
	}
	if !strings.EqualFold(relA, relB) {
		return false
	}
	if sameFileAt(filepath.Join(realRoot, filepath.FromSlash(relA)), filepath.Join(realRoot, filepath.FromSlash(relB))) {
		return true
	}
	return sameFileAt(filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(relA))), filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(relB))))
}

func sameFileAt(a, b string) bool {
	stA, errA := os.Stat(a)
	stB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(stA, stB)
}

// findPendingIntentForManifest returns the absolute path of the intent marker
// that belongs to mRel: the exact marker when it exists, otherwise a
// case-variant marker in the same directory whose manifest os.SameFile proves is
// the same entry as mRel. With no such marker it returns the exact path, which
// does not exist.
func findPendingIntentForManifest(realRoot, mRel string) (string, error) {
	exactAbs := intentMarkerAbs(realRoot, mRel)
	if _, err := os.Lstat(exactAbs); err == nil {
		return exactAbs, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("record review: stat intent marker: %w", err)
	}
	dirRel := path.Dir(mRel)
	entries, err := os.ReadDir(filepath.Join(realRoot, filepath.FromSlash(dirRel)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return exactAbs, nil
		}
		return "", fmt.Errorf("record review: scan intent markers: %w", err)
	}
	const prefix, suffix = ".", ".review-pending.json"
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || len(name) <= len(prefix)+len(suffix) || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		base := name[len(prefix) : len(name)-len(suffix)]
		if base == path.Base(mRel) || !strings.EqualFold(base, path.Base(mRel)) {
			continue
		}
		if manifestPathsAlias(realRoot, path.Join(dirRel, base), mRel) {
			return filepath.Join(realRoot, filepath.FromSlash(dirRel), name), nil
		}
	}
	return exactAbs, nil
}

// stampLockOwner replaces the lock file content with fresh diagnostic owner
// metadata, calling release when that fails so the lock is not leaked.
func stampLockOwner(f *os.File, release func()) error {
	if err := f.Truncate(0); err != nil {
		release()
		return fmt.Errorf("record review: truncate lock file: %w", err)
	}
	if _, err := f.WriteAt(lockOwnerMetadata(), 0); err != nil {
		release()
		return fmt.Errorf("record review: write lock metadata: %w", err)
	}
	return nil
}

// rejectUnsafeLockLeaf refuses a symlink, reparse point or any non-regular file
// at the lock leaf without opening it. An absent leaf is fine.
func rejectUnsafeLockLeaf(lockAbs string) error {
	info, err := os.Lstat(lockAbs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("record review: stat lock file: %w", err)
	case info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular():
		return fmt.Errorf("%w: review lock file %s is not a regular file", ErrPathEscape, filepath.Base(lockAbs))
	}
	return nil
}

// lockOwnerMetadata is diagnostic only; ownership is the kernel lock itself, so
// the rand.Read and json.Marshal errors are intentionally ignored.
func lockOwnerMetadata() []byte {
	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	b, _ := json.Marshal(struct {
		PID       int    `json:"pid"`
		StartedAt string `json:"started_at"`
		Token     string `json:"token"`
	}{os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano), hex.EncodeToString(tok)})
	return b
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// containedRel resolves rel inside root and returns the absolute path plus the
// workspace-relative slash form recorded in manifests.
func containedRel(realRoot, root, rel string) (abs, slashRel string, err error) {
	if rel == "" {
		return "", "", fmt.Errorf("%w: empty path", ErrReviewResultInvalid)
	}
	abs, err = ResolveContainedPath(root, rel)
	if err != nil {
		return "", "", err
	}
	r, err := filepath.Rel(realRoot, abs)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrPathEscape, err)
	}
	return abs, filepath.ToSlash(r), nil
}

func prepareRecording(root string, r ReviewResult) (*preparedRecording, error) {
	switch {
	case strings.TrimSpace(r.Verdict) == "":
		return nil, fmt.Errorf("%w: verdict is required", ErrReviewResultInvalid)
	case len(r.ArtifactBody) == 0:
		return nil, fmt.Errorf("%w: artifact body is empty", ErrReviewResultInvalid)
	case r.Attempt < 1:
		return nil, fmt.Errorf("%w: attempt must be >= 1", ErrReviewResultInvalid)
	case r.PlanRevision < 0:
		return nil, fmt.Errorf("%w: plan revision must be >= 0", ErrReviewResultInvalid)
	}
	realRoot, err := resolveRoot(root)
	if err != nil {
		return nil, fmt.Errorf("record review: %w", err)
	}
	p := &preparedRecording{realRoot: realRoot, artifactBody: r.ArtifactBody}
	var planRel, manifestRel, artifactRel string
	if p.planAbs, planRel, err = containedRel(realRoot, root, r.PlanPath); err != nil {
		return nil, err
	}
	if p.manifestAbs, manifestRel, err = containedRel(realRoot, root, r.ManifestPath); err != nil {
		return nil, err
	}
	if p.artifactAbs, artifactRel, err = containedRel(realRoot, root, r.ArtifactPath); err != nil {
		return nil, err
	}
	p.planRel, p.manifestRel, p.artifactRel = planRel, manifestRel, artifactRel
	for _, s := range []struct{ rel, role string }{{planRel, "plan"}, {manifestRel, "manifest"}, {artifactRel, "artifact"}} {
		if err := validateReviewSurfacePath(realRoot, s.rel, s.role); err != nil {
			return nil, err
		}
	}
	if planRel == manifestRel || planRel == artifactRel || manifestRel == artifactRel {
		return nil, fmt.Errorf("%w: plan, manifest and artifact paths must be distinct", ErrReviewResultInvalid)
	}
	p.intentAbs = intentMarkerAbs(realRoot, manifestRel)
	pendingAbs, err := findPendingIntentForManifest(realRoot, manifestRel)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(pendingAbs); err == nil {
		return nil, ErrRecordingPending
	}

	planBytes, st, err := ReadContainedReviewSurface(root, r.PlanPath, maxManifestBytes)
	if err != nil {
		if errors.Is(err, ErrPathEscape) {
			return nil, err
		}
		return nil, fmt.Errorf("record review: read plan: %w", err)
	}
	p.planPerm = st.Mode().Perm()
	p.planOld = planBytes
	planID, err := checkPlanRevision(p.planOld, r.PlanRevision)
	if err != nil {
		return nil, err
	}

	existing := ReadReviewManifest(root, r.ManifestPath)
	next := 1
	var top map[string]any
	var body string
	framed := strings.EqualFold(path.Ext(manifestRel), ".md")
	switch {
	case existing.Quarantine != nil:
		return nil, fmt.Errorf("%w: quarantined (%s): %s", ErrManifestNotRecordable, existing.Quarantine.Reason, existing.Quarantine.Detail)
	case existing.Absent:
		top = map[string]any{}
	default:
		m := existing.Manifest
		targetPlanID := planID
		if targetPlanID == "" {
			targetPlanID = planIDFromPath(planRel)
		}
		if m.PlanID != targetPlanID || (m.PlanPath != "" && cleanPlanPath(m.PlanPath) != cleanPlanPath(planRel)) {
			return nil, fmt.Errorf("%w: existing manifest belongs to plan %q (%q), not %q (%q)", ErrManifestNotRecordable, m.PlanID, m.PlanPath, targetPlanID, planRel)
		}
		if m.Family != ManifestFamilyA && m.Family != ManifestFamilyC {
			return nil, fmt.Errorf("%w: family %s is a historical shape; only attempt-roster manifests accept new attempts", ErrManifestNotRecordable, m.Family)
		}
		if err := ValidateCanonicalReviewManifest(m); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrManifestNotRecordable, err)
		}
		if m.LatestAttempt != nil {
			next = *m.LatestAttempt + 1
		}
		if p.manifestOld, _, err = ReadContainedReviewSurface(root, r.ManifestPath, maxManifestBytes); err != nil {
			if errors.Is(err, ErrPathEscape) {
				return nil, err
			}
			return nil, fmt.Errorf("record review: read manifest: %w", err)
		}
		var yamlText string
		var isFramed bool
		yamlText, body, isFramed, _ = splitFrontmatter(strings.ReplaceAll(strings.TrimPrefix(string(p.manifestOld), "\uFEFF"), "\r\n", "\n"))
		framed = isFramed
		if err := yaml.Unmarshal([]byte(yamlText), &top); err != nil || top == nil {
			return nil, fmt.Errorf("%w: cannot re-read manifest mapping", ErrManifestNotRecordable)
		}
	}
	if r.Attempt != next {
		return nil, fmt.Errorf("%w: got %d, next is %d", ErrAttemptOutOfOrder, r.Attempt, next)
	}
	if _, err := os.Lstat(p.artifactAbs); err == nil {
		return nil, fmt.Errorf("%w: %s", ErrArtifactExists, artifactRel)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("record review: stat artifact: %w", err)
	}

	if s, _ := top["plan_id"].(string); s == "" {
		if planID == "" {
			planID = planIDFromPath(planRel)
		}
		top["plan_id"] = planID
	}
	if s, _ := top["plan_path"].(string); s == "" && top["plan"] == nil {
		top["plan_path"] = planRel
	}
	entry := map[string]any{}
	for k, v := range r.RosterExtras {
		entry[k] = v
	}
	entry["attempt"], entry["artifact"], entry["verdict"], entry["plan_revision"] = r.Attempt, artifactRel, r.Verdict, r.PlanRevision
	roster, _ := top["attempts"].([]any)
	top["attempts"] = append(roster, entry)
	top["latest_attempt"], top["latest_artifact"], top["verdict"], top["plan_revision"] = r.Attempt, artifactRel, r.Verdict, r.PlanRevision

	out, err := yaml.Marshal(top)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal manifest: %v", ErrReviewResultInvalid, err)
	}
	if framed {
		p.manifestNew = []byte("---\n" + string(out) + "---\n" + body)
	} else {
		p.manifestNew = out
	}
	p.artifactBody = NormalizeManagedTextBytesForPath(artifactRel, r.ArtifactBody)
	p.manifestNew = NormalizeManagedTextBytesForPath(manifestRel, p.manifestNew)
	if m, q := NormalizeReviewManifest(p.manifestNew); q != nil {
		return nil, fmt.Errorf("%w: new manifest does not re-normalize: %s", ErrReviewResultInvalid, q.Detail)
	} else if err := ValidateCanonicalReviewManifest(m); err != nil || m.LatestAttempt == nil || *m.LatestAttempt != r.Attempt || m.LatestArtifact != artifactRel {
		return nil, fmt.Errorf("%w: new manifest fails validation: %v", ErrReviewResultInvalid, err)
	}

	histEntry := fmt.Sprintf("review attempt %d: %s (plan revision %d) -> %s", r.Attempt, r.Verdict, r.PlanRevision, artifactRel)
	if p.planNew, err = updatePlanReviewReference(p.planOld, manifestRel, histEntry); err != nil {
		return nil, err
	}
	p.planNew = NormalizeManagedTextBytesForPath(planRel, p.planNew)

	intent := reviewIntent{Version: 1, Manifest: manifestRel, Plan: planRel, Artifact: artifactRel, Attempt: r.Attempt,
		ArtifactSHA256: sha256Hex(p.artifactBody), PlanOldSHA256: sha256Hex(p.planOld), PlanNew: p.planNew}
	if p.intentBytes, err = json.Marshal(intent); err != nil {
		return nil, err
	}
	return p, nil
}

func createExclusive(realRoot, p string, data []byte) error {
	if err := mkdirAllDurable(realRoot, filepath.Dir(p)); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// The marker must be durable in its directory before anything it describes is
	// created, or a crash could leave an artifact no marker names.
	if err := syncParentDir(filepath.Dir(p)); err != nil {
		return fmt.Errorf("create exclusive: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)
	}
	return nil
}

// removeIntent deletes the intent marker and syncs its directory so the
// removal is durable.
func removeIntent(intentAbs string) error {
	return removeFileDurable(intentAbs)
}

// removeFileDurable unlinks p and syncs its directory. A removal failure is
// returned as is; a failed directory sync is typed ErrAtomicWriteParentSync and
// the unlink still stands.
func removeFileDurable(p string) error {
	if err := os.Remove(p); err != nil {
		return err
	}
	return syncDirDurable(filepath.Dir(p))
}

// resolveRoot returns the absolute, symlink-resolved workspace root.
func resolveRoot(root string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	return realRoot, nil
}

// mkdirAllDurable creates dirAbs and any missing ancestors below realRoot.
// Each new directory's entry is synced in its parent before descending, so a
// crash cannot lose a directory that files were already written into.
func mkdirAllDurable(realRoot, dirAbs string) error {
	rel, err := filepath.Rel(realRoot, dirAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%w: %s is outside the workspace", ErrPathEscape, dirAbs)
	}
	if rel == "." {
		return nil
	}
	cur := realRoot
	for _, comp := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, comp)
		if st, err := os.Stat(cur); err == nil {
			if !st.IsDir() {
				return fmt.Errorf("mkdir %s: exists and is not a directory", cur)
			}
			continue
		}
		created := true
		if err := os.Mkdir(cur, 0o755); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				return err
			}
			created = false
		}
		if err := syncDirDurable(filepath.Dir(cur)); err != nil {
			// Without removing a directory whose entry never became durable, a
			// retry would see it as existing and never sync its parent.
			if created {
				_ = os.Remove(cur)
			}
			return err
		}
	}
	return nil
}

// reviewSurfaceConfig mirrors the docs layout keys read from .gsd/config.yaml.
// Values stay untyped so a non-string value is rejected rather than coerced.
type reviewSurfaceConfig struct {
	Docs struct {
		Root           any `yaml:"root"`
		Subdirectories struct {
			Plans   any `yaml:"plans"`
			Reviews any `yaml:"reviews"`
		} `yaml:"subdirectories"`
	} `yaml:"docs"`
}

const docsRootREDMarker = "224.004-T:TestRecordReviewResult_AllowedDocsRoot"

func resolveAllowedDocsRoot(realRoot string) (string, error) {
	docsRoot, _, _, err := resolveReviewDocLayout(realRoot)
	if err != nil {
		return "", err
	}
	return docsRoot + "/", nil
}

// resolveAllowedReviewDocRoots derives the workspace-relative prefixes under
// which plans and review artifacts may be read or written from the trusted
// .gsd/config.yaml (docs.root, docs.subdirectories.plans and .reviews), falling
// back to docs/plans/ and docs/reviews/ when the file is absent. Any other
// failure to read or validate the configuration fails closed.
func resolveAllowedReviewDocRoots(realRoot string) (plansPrefix, reviewsPrefix string, err error) {
	docsRoot, plans, reviews, err := resolveReviewDocLayout(realRoot)
	if err != nil {
		return "", "", err
	}
	return docsRoot + "/" + plans + "/", docsRoot + "/" + reviews + "/", nil
}

func resolveReviewDocLayout(realRoot string) (docsRoot, plans, reviews string, err error) {
	docsRoot, plans, reviews = "docs", "plans", "reviews"
	raw, _, err := ReadContainedReviewFile(realRoot, filepath.Join(".gsd", "config.yaml"), maxConsumerFileBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", "", "", fmt.Errorf("%w: read .gsd/config.yaml: %v", ErrPathEscape, err)
	default:
		var cfg reviewSurfaceConfig
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return "", "", "", fmt.Errorf("%w: parse .gsd/config.yaml: %v", ErrPathEscape, err)
		}
		for _, f := range []struct {
			name string
			val  any
			dst  *string
		}{
			{"docs.root", cfg.Docs.Root, &docsRoot},
			{"docs.subdirectories.plans", cfg.Docs.Subdirectories.Plans, &plans},
			{"docs.subdirectories.reviews", cfg.Docs.Subdirectories.Reviews, &reviews},
		} {
			if f.val == nil {
				continue
			}
			s, ok := f.val.(string)
			if !ok || s == "" || strings.ContainsAny(s, "\\\x00") || path.Clean(s) != s {
				return "", "", "", fmt.Errorf("%w: .gsd/config.yaml %s must be a clean relative slash path", ErrPathEscape, f.name)
			}
			if err := rejectDotComponents(s); err != nil {
				return "", "", "", fmt.Errorf("%w: .gsd/config.yaml %s is unsafe", ErrPathEscape, f.name)
			}
			*f.dst = s
		}
	}
	return docsRoot, plans, reviews, nil
}

// rejectDotComponents refuses an empty or dot-prefixed path component, which
// keeps writes out of .git, .github, .gsd and similar tool-owned locations.
func rejectDotComponents(slashRel string) error {
	for _, comp := range strings.Split(slashRel, "/") {
		if comp == "" || strings.HasPrefix(comp, ".") {
			return fmt.Errorf("%w: %q has an empty or dot-prefixed component", ErrPathEscape, slashRel)
		}
	}
	return nil
}

// validateReviewSurfacePath restricts slashRel, a workspace-relative slash
// path, to a Markdown file under the configured plans directory (role "plan")
// or reviews directory (roles "manifest" and "artifact").
func validateReviewSurfacePath(realRoot, slashRel, role string) error {
	plansPrefix, reviewsPrefix, err := resolveAllowedReviewDocRoots(realRoot)
	if err != nil {
		return err
	}
	if err := rejectDotComponents(slashRel); err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(slashRel), ".md") || len(path.Base(slashRel)) <= len(".md") {
		return fmt.Errorf("%w: %s path %q is not a Markdown file", ErrPathEscape, role, slashRel)
	}
	var prefix string
	switch role {
	case "plan":
		prefix = plansPrefix
	case "manifest", "artifact":
		prefix = reviewsPrefix
	default:
		return fmt.Errorf("%w: unknown review surface role %q", ErrPathEscape, role)
	}
	if !strings.HasPrefix(slashRel, prefix) {
		return fmt.Errorf("%w: %s path %q is outside %s", ErrPathEscape, role, slashRel, prefix)
	}
	return nil
}

// splitPlan splits a plan into its frontmatter lines (without line endings) and
// the rest, which starts at the closing fence and is returned byte-for-byte.
// eol is the line ending of the opening fence and is used for the frontmatter
// only.
func splitPlan(plan []byte) (eol string, fm []string, rest string, err error) {
	text := string(plan)
	switch {
	case strings.HasPrefix(text, "---\r\n"):
		eol = "\r\n"
	case strings.HasPrefix(text, "---\n"):
		eol = "\n"
	default:
		return "", nil, "", fmt.Errorf("%w: plan has no frontmatter", ErrReviewResultInvalid)
	}
	text = text[3+len(eol):]
	for pos := 0; pos < len(text); {
		end, next := len(text), len(text)
		if nl := strings.IndexByte(text[pos:], '\n'); nl >= 0 {
			end, next = pos+nl, pos+nl+1
		}
		line := strings.TrimSuffix(text[pos:end], "\r")
		if line == "---" {
			return eol, fm, text[pos:], nil
		}
		fm = append(fm, line)
		pos = next
	}
	return "", nil, "", fmt.Errorf("%w: plan frontmatter is not closed", ErrReviewResultInvalid)
}

func checkPlanRevision(plan []byte, want int) (planID string, err error) {
	_, fm, _, err := splitPlan(plan)
	if err != nil {
		return "", err
	}
	var top map[string]any
	if err := yaml.Unmarshal([]byte(strings.Join(fm, "\n")), &top); err != nil {
		return "", fmt.Errorf("%w: plan frontmatter: %v", ErrReviewResultInvalid, err)
	}
	v, ok := top["revision"]
	if !ok {
		v, ok = top["plan_revision"]
	}
	if !ok {
		return "", fmt.Errorf("%w: plan frontmatter is missing revision", ErrReviewResultInvalid)
	}
	if n, ok := asNonNegativeInt(v); !ok || n != want {
		return "", fmt.Errorf("%w: plan revision is %v, result says %d", ErrPlanRevisionMismatch, v, want)
	}
	planID, _ = top["plan_id"].(string)
	return planID, nil
}

var topLevelKey = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):(.*)$`)

// updatePlanReviewReference sets review_manifest and appends histEntry to
// source_history with line-level edits, so the rest of the frontmatter and the
// body stay byte-identical.
func updatePlanReviewReference(plan []byte, manifestRel, histEntry string) ([]byte, error) {
	eol, fm, rest, err := splitPlan(plan)
	if err != nil {
		return nil, err
	}
	quoted, _ := json.Marshal(histEntry)
	item := "  - " + string(quoted)

	keyIdx := func(key string) int {
		for i, l := range fm {
			if m := topLevelKey.FindStringSubmatch(l); m != nil && m[1] == key {
				return i
			}
		}
		return -1
	}
	if i := keyIdx("review_manifest"); i >= 0 {
		fm[i] = "review_manifest: " + manifestRel
	} else {
		fm = append(fm, "review_manifest: "+manifestRel)
	}
	i := keyIdx("source_history")
	switch {
	case i < 0:
		fm = append(fm, "source_history:", item)
	default:
		val := strings.TrimSpace(topLevelKey.FindStringSubmatch(fm[i])[2])
		if val != "" && val != "[]" {
			return nil, fmt.Errorf("%w: source_history has an unsupported inline form", ErrReviewResultInvalid)
		}
		fm[i] = "source_history:"
		last := i
		for j := i + 1; j < len(fm); j++ {
			l := fm[j]
			if strings.TrimSpace(l) == "" {
				continue
			}
			if !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, "- ") {
				break
			}
			last = j
		}
		if last > i {
			if ws := leadingSpace(fm[last]); ws != "" || strings.HasPrefix(fm[last], "- ") {
				item = ws + "- " + string(quoted)
			}
		}
		fm = append(fm[:last+1], append([]string{item}, fm[last+1:]...)...)
	}

	out := "---" + eol + strings.Join(fm, eol) + eol + rest
	var check map[string]any
	_, fm2, _, err := splitPlan([]byte(out))
	if err != nil || yaml.Unmarshal([]byte(strings.Join(fm2, "\n")), &check) != nil {
		return nil, fmt.Errorf("%w: edited plan frontmatter does not parse", ErrReviewResultInvalid)
	}
	hist, _ := check["source_history"].([]any)
	if check["review_manifest"] != manifestRel || len(hist) == 0 || hist[len(hist)-1] != histEntry {
		return nil, fmt.Errorf("%w: edited plan frontmatter lost the review reference", ErrReviewResultInvalid)
	}
	return []byte(out), nil
}

func leadingSpace(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

// RecoverReviewRecording resolves a recording interrupted by a crash. It is the
// only path that acts on a pending intent marker. With a roster entry for the
// intent's attempt in the manifest the recording is rolled forward (the plan
// reference is completed); otherwise it is rolled back (the artifact and the
// marker are removed). It is idempotent.
func RecoverReviewRecording(root, manifestRel string) (RecoveryOutcome, error) {
	release, err := acquireManifestLock(root, manifestRel)
	if err != nil {
		return "", err
	}
	defer release()

	realRoot, err := resolveRoot(root)
	if err != nil {
		return "", fmt.Errorf("recover: %w", err)
	}
	manifestAbs, mRel, err := containedRel(realRoot, root, manifestRel)
	if err != nil {
		return "", err
	}
	// The exact or case-variant marker path is built from the contained
	// directory plus the marker basename, so the leaf is never dereferenced.
	intentAbs, err := findPendingIntentForManifest(realRoot, mRel)
	if err != nil {
		return "", err
	}
	if err := rejectUnsafeIntentLeaf(intentAbs); err != nil {
		return "", err
	}
	raw, _, err := ReadContainedReviewSurface(realRoot, intentAbs, maxIntentBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return RecoveryNothingPending, nil
	}
	if err != nil {
		if errors.Is(err, ErrPathEscape) {
			return "", err
		}
		return "", fmt.Errorf("recover: read intent: %w", err)
	}
	var in reviewIntent
	if json.Unmarshal(raw, &in) != nil || (in.Version != 1 && in.Version != 2) || (in.Manifest != mRel && !manifestPathsAlias(realRoot, in.Manifest, mRel)) {
		// The marker is created before anything else is written, so a torn or
		// foreign one names no work to undo.
		return RecoveryRolledBack, removeIntent(intentAbs)
	}
	if in.Version == 2 {
		return recoverInPlaceRecording(realRoot, mRel, manifestAbs, intentAbs, in)
	}
	artifactAbs, artifactRel, err := containedRel(realRoot, root, in.Artifact)
	if err != nil {
		return "", err
	}
	planAbs, planRel, err := containedRel(realRoot, root, in.Plan)
	if err != nil {
		return "", err
	}
	// The marker's contents are not trusted: a forged one must not make
	// recovery rewrite or unlink anything outside the allowed roots.
	if err := validateReviewSurfacePath(realRoot, artifactRel, "artifact"); err != nil {
		return "", err
	}
	if err := validateReviewSurfacePath(realRoot, planRel, "plan"); err != nil {
		return "", err
	}

	if _, _, err := ReadContainedReviewSurface(root, manifestRel, maxManifestBytes); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	manRes := ReadReviewManifest(root, manifestRel)
	if !manRes.Absent && manRes.Quarantine != nil {
		return "", fmt.Errorf("%w: manifest %s is quarantined (%s)", ErrManifestNotRecordable, manifestRel, manRes.Quarantine.Reason)
	}
	if rosterHas(manRes, in.Attempt, in.Artifact) {
		art, _, err := ReadContainedReviewSurface(root, in.Artifact, maxManifestBytes)
		if err != nil || sha256Hex(art) != in.ArtifactSHA256 {
			if errors.Is(err, ErrPathEscape) {
				return "", err
			}
			return "", fmt.Errorf("recover: manifest references %s but the artifact is missing or altered; manual repair required", in.Artifact)
		}
		plan, st, err := ReadContainedReviewSurface(root, in.Plan, maxManifestBytes)
		if err != nil {
			if errors.Is(err, ErrPathEscape) {
				return "", err
			}
			return "", fmt.Errorf("recover: read plan: %w", err)
		}
		switch sha256Hex(plan) {
		case sha256Hex(in.PlanNew):
		case in.PlanOldSHA256:
			perm := os.FileMode(0o644)
			if st != nil {
				perm = st.Mode().Perm()
			}
			if err := AtomicWriteFile(planAbs, in.PlanNew, perm); err != nil {
				return "", fmt.Errorf("recover: complete plan reference: %w", err)
			}
		default:
			return "", errors.New("recover: plan changed since the recording started; manual repair required")
		}
		// The plan may already hold PlanNew from an earlier attempt whose directory
		// sync failed, so durability is proven again before the marker goes.
		if err := syncDirsDurable(filepath.Dir(planAbs), filepath.Dir(manifestAbs), filepath.Dir(artifactAbs)); err != nil {
			return "", fmt.Errorf("recover: roll forward not durable, intent marker retained: %w", err)
		}
		return RecoveryRolledForward, removeIntent(intentAbs)
	}

	unlinked := false
	art, _, err := ReadContainedReviewSurface(root, in.Artifact, maxManifestBytes)
	switch {
	case err == nil:
		if sha256Hex(art) != in.ArtifactSHA256 {
			return "", fmt.Errorf("recover: %s exists with different content than the interrupted recording; manual repair required", in.Artifact)
		}
		if err := os.Remove(artifactAbs); err != nil {
			return "", fmt.Errorf("recover: remove orphan artifact: %w", err)
		}
		unlinked = true
	case errors.Is(err, ErrPathEscape):
		return "", fmt.Errorf("recover: read orphan artifact: %w", err)
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("recover: read orphan artifact: %w", err)
	}
	// An earlier rollback or recovery may have changed these directories without
	// a durable sync. A never-created artifact directory (crash before MkdirAll)
	// has nothing to sync.
	if err := syncRollbackDirs(artifactAbs, unlinked, manifestAbs, planAbs); err != nil {
		return "", fmt.Errorf("recover: roll back not durable, intent marker retained: %w", err)
	}
	return RecoveryRolledBack, removeIntent(intentAbs)
}

func recoverInPlaceRecording(root, manifestRel, manifestAbs, intentAbs string, in reviewIntent) (RecoveryOutcome, error) {
	planAbs, planRel, err := containedRel(root, root, in.Plan)
	if err != nil {
		return "", err
	}
	if err := validateReviewSurfacePath(root, planRel, "plan"); err != nil {
		return "", err
	}
	if strings.EqualFold(planRel, manifestRel) || len(in.PlanOld) == 0 || len(in.PlanNew) == 0 ||
		len(in.ManifestNew) == 0 || sha256Hex(in.PlanOld) != in.PlanOldSHA256 {
		return "", errors.New("recover: invalid in-place intent")
	}
	m, q := NormalizeReviewManifest(in.ManifestNew)
	if q != nil || ValidateCanonicalReviewManifest(m) != nil || m.LatestAttempt == nil ||
		*m.LatestAttempt != in.Attempt || m.LatestArtifact != manifestRel || cleanPlanPath(m.PlanPath) != cleanPlanPath(planRel) {
		return "", errors.New("recover: invalid in-place manifest")
	}
	planBytes, planFi, err := ReadContainedReviewSurface(root, in.Plan, maxManifestBytes)
	if err != nil {
		if errors.Is(err, ErrPathEscape) {
			return "", err
		}
		return "", errors.New("recover: plan is unavailable or changed")
	}
	if planFi.Mode() != in.PlanMode {
		return "", errors.New("recover: plan is unavailable or changed")
	}
	manBytes, manFi, err := ReadContainedReviewSurface(root, manifestRel, maxManifestBytes)
	manExists := true
	if errors.Is(err, fs.ErrNotExist) {
		manExists = false
	} else if err != nil {
		return "", err
	}
	planOld := sha256Hex(planBytes) == in.PlanOldSHA256
	planNew := sha256Hex(planBytes) == sha256Hex(in.PlanNew)
	manifestNew := manExists && sha256Hex(manBytes) == sha256Hex(in.ManifestNew)
	manifestOld := (!in.ManifestExists && !manExists) ||
		(in.ManifestExists && manExists && manFi.Mode() == in.ManifestMode && sha256Hex(manBytes) == sha256Hex(in.ManifestOld))
	if !planOld && !planNew || !manifestOld && !manifestNew {
		return "", errors.New("recover: in-place targets changed; manual repair required")
	}
	if manifestNew && in.ManifestExists && manFi.Mode() != in.ManifestMode {
		return "", errors.New("recover: manifest mode changed")
	}
	target, expected := in.PlanOld, sha256Hex(in.PlanNew)
	outcome := RecoveryRolledBack
	if manifestNew {
		target, expected, outcome = in.PlanNew, in.PlanOldSHA256, RecoveryRolledForward
	}
	if (manifestNew && !planNew) || (!manifestNew && !planOld) {
		var lock *sharedFileLock
		for attempt := 0; attempt <= MaxRetries; attempt++ {
			if attempt > 0 {
				if serr := casSleep(context.Background(), CASBackoffConfig{}, attempt); serr != nil {
					return "", serr
				}
			}
			var lerr error
			lock, lerr = acquireSharedFileLock(planAbs)
			if lerr == nil {
				break
			}
			if !errors.Is(lerr, ErrRecordingActive) {
				return "", fmt.Errorf("recover: in-place plan lock: %w", lerr)
			}
		}
		if lock == nil {
			return "", fmt.Errorf("recover: in-place plan: %w", ErrCASContentionExhausted)
		}
		released := false
		defer func() {
			if !released {
				_ = lock.release()
			}
		}()
		preBytes, preFi, err := ReadContainedReviewSurface(root, in.Plan, maxManifestBytes)
		if err != nil {
			return "", fmt.Errorf("recover: in-place plan: %w", err)
		}
		if preFi.Mode() != in.PlanMode || sha256Hex(preBytes) != expected {
			return "", fmt.Errorf("recover: in-place plan: %w", ErrCASConflict)
		}
		writeErr := atomicWriteFuncChecked(planAbs, casFilePerm(preFi.Mode()), func(w io.Writer) error {
			_, werr := w.Write(target)
			return werr
		}, func() error {
			if cerr := lock.checkOwnership(); cerr != nil {
				return cerr
			}
			curBytes, curFi, rerr := ReadContainedReviewSurface(root, in.Plan, maxManifestBytes)
			if rerr != nil {
				return rerr
			}
			if curFi.Mode() != preFi.Mode() || !os.SameFile(preFi, curFi) || sha256Hex(curBytes) != expected {
				return ErrCASConflict
			}
			return nil
		})
		relErr := lock.release()
		released = true
		if writeErr != nil {
			return "", fmt.Errorf("recover: in-place plan: %w", writeErr)
		}
		if relErr != nil {
			return "", fmt.Errorf("recover: in-place plan lock release: %w", relErr)
		}
	}
	if err := syncDirsDurable(filepath.Dir(planAbs), filepath.Dir(manifestAbs)); err != nil {
		return "", fmt.Errorf("recover: in-place state not durable: %w", err)
	}
	return outcome, removeIntent(intentAbs)
}

func syncRollbackDirs(artifactAbs string, artifactUnlinked bool, manifestAbs, planAbs string) error {
	artifactDir := filepath.Dir(artifactAbs)
	if !artifactUnlinked {
		if _, err := os.Stat(artifactDir); errors.Is(err, fs.ErrNotExist) {
			return syncDirsDurable(filepath.Dir(manifestAbs), filepath.Dir(planAbs))
		}
	}
	return syncDirsDurable(artifactDir, filepath.Dir(manifestAbs), filepath.Dir(planAbs))
}

// syncDirsDurable syncs each distinct directory, stopping at the first failure.
func syncDirsDurable(dirs ...string) error {
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			continue
		}
		seen[d] = true
		if err := syncDirDurable(d); err != nil {
			return err
		}
	}
	return nil
}

func rosterHas(res ReviewManifestResult, attempt int, artifact string) bool {
	if res.Quarantine != nil || res.Absent {
		return false
	}
	for _, e := range res.Manifest.Attempts {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := asNonNegativeInt(m["attempt"]); ok && n == attempt && m["artifact"] == artifact {
			return true
		}
	}
	return false
}
