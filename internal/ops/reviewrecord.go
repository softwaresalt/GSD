package ops

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	ErrArtifactExists        = errors.New("review artifact already exists and is immutable")
	ErrAttemptOutOfOrder     = errors.New("review attempt is not the next attempt")
	ErrReviewResultInvalid   = errors.New("review result is invalid")
	ErrPlanRevisionMismatch  = errors.New("review result plan revision does not match the plan")
	ErrManifestNotRecordable = errors.New("existing review manifest cannot be appended to")
	ErrRecordingPending      = errors.New("a review recording is pending; run RecoverReviewRecording")
	ErrRecordingActive       = errors.New("a review recording is currently active for this manifest")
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

var recordSteps = []string{recordStepIntent, recordStepArtifact, recordStepManifest, recordStepPlan, recordStepFinish}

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
}

// RecoveryOutcome reports what RecoverReviewRecording did.
type RecoveryOutcome string

// Recovery outcomes.
const (
	RecoveryNothingPending RecoveryOutcome = "nothing_pending"
	RecoveryRolledBack     RecoveryOutcome = "rolled_back"
	RecoveryRolledForward  RecoveryOutcome = "rolled_forward"
)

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
// created; they are not removed on rollback. A single writer per manifest is
// enforced by an OS-released exclusive lock on
// <manifest dir>/.<manifest>.review.lock (acquireManifestLock), held from before
// the in-memory snapshot until the recording finishes or rolls back; the kernel
// drops it if the process dies, so a crashed recording's marker is resolved only
// by RecoverReviewRecording.
func RecordReviewResult(root string, r ReviewResult) error {
	return recordReviewResult(root, r, nil)
}

func recordReviewResult(root string, r ReviewResult, hook func(step string) error) error {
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
		var rerrs []error
		if wrote.plan {
			rerrs = append(rerrs, AtomicWriteFile(p.planAbs, p.planOld, p.planPerm))
		}
		if wrote.manifest {
			if p.manifestOld == nil {
				if rmErr := os.Remove(p.manifestAbs); rmErr != nil {
					rerrs = append(rerrs, rmErr)
				} else {
					rerrs = append(rerrs, syncDirDurable(filepath.Dir(p.manifestAbs)))
				}
			} else {
				rerrs = append(rerrs, AtomicWriteFile(p.manifestAbs, p.manifestOld, 0o644))
			}
		}
		if wrote.artifact {
			if rmErr := os.Remove(p.artifactAbs); rmErr != nil {
				rerrs = append(rerrs, rmErr)
			} else {
				rerrs = append(rerrs, syncDirDurable(filepath.Dir(p.artifactAbs)))
			}
		}
		if joined := errors.Join(rerrs...); joined != nil {
			return fmt.Errorf("%w; rollback incomplete, intent marker retained: %w", cause, joined)
		}
		if wrote.intent {
			if err := removeIntent(p.intentAbs); err != nil {
				return fmt.Errorf("%w; intent marker not removed: %w", cause, err)
			}
		}
		return cause
	}

	if err := step(recordStepIntent); err != nil {
		return rollback(err)
	}
	if err := createExclusive(p.intentAbs, p.intentBytes); err != nil {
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
	if err := os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755); err != nil {
		return rollback(fmt.Errorf("record review: mkdir artifact dir: %w", err))
	}
	// A parent-sync failure means the rename already took effect on disk, so
	// rollback must undo it.
	if err := AtomicWriteFile(p.artifactAbs, p.artifactBody, 0o644); err != nil {
		wrote.artifact = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write artifact: %w", err))
	}
	wrote.artifact = true

	if err := step(recordStepManifest); err != nil {
		return rollback(err)
	}
	if err := AtomicWriteFile(p.manifestAbs, p.manifestNew, 0o644); err != nil {
		wrote.manifest = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write manifest: %w", err))
	}
	wrote.manifest = true

	if err := step(recordStepPlan); err != nil {
		return rollback(err)
	}
	if err := AtomicWriteFile(p.planAbs, p.planNew, p.planPerm); err != nil {
		wrote.plan = errors.Is(err, ErrAtomicWriteParentSync)
		return rollback(fmt.Errorf("record review: write plan: %w", err))
	}
	wrote.plan = true

	if err := step(recordStepFinish); err != nil {
		return rollback(err)
	}
	if err := os.Remove(p.intentAbs); err != nil {
		return fmt.Errorf("record review: committed but intent marker not removed (run RecoverReviewRecording): %w", err)
	}
	return nil
}

type preparedRecording struct {
	planAbs, manifestAbs, artifactAbs, intentAbs string
	planOld, planNew                             []byte
	planPerm                                     os.FileMode
	manifestOld, manifestNew                     []byte // manifestOld is nil when the manifest did not exist
	artifactBody, intentBytes                    []byte
}

type reviewIntent struct {
	Version        int    `json:"version"`
	Manifest       string `json:"manifest"`
	Plan           string `json:"plan"`
	Artifact       string `json:"artifact"`
	Attempt        int    `json:"attempt"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	PlanOldSHA256  string `json:"plan_old_sha256"`
	PlanNew        []byte `json:"plan_new"`
}

func pendingIntentRel(manifestRel string) string {
	return path.Join(path.Dir(manifestRel), "."+path.Base(manifestRel)+".review-pending.json")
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
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("record review: resolve root: %w", err)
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
	if err := os.MkdirAll(parentDirAbs, 0o755); err != nil {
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
	exactAbs := filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(mRel)))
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
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("record review: resolve root: %w", err)
	}
	p := &preparedRecording{artifactBody: r.ArtifactBody}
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
	if planRel == manifestRel || planRel == artifactRel || manifestRel == artifactRel {
		return nil, fmt.Errorf("%w: plan, manifest and artifact paths must be distinct", ErrReviewResultInvalid)
	}
	intentRel := pendingIntentRel(manifestRel)
	if p.intentAbs, _, err = containedRel(realRoot, root, intentRel); err != nil {
		return nil, err
	}
	pendingAbs, err := findPendingIntentForManifest(realRoot, manifestRel)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(pendingAbs); err == nil {
		return nil, ErrRecordingPending
	}

	st, err := os.Stat(p.planAbs)
	if err != nil {
		return nil, fmt.Errorf("record review: read plan: %w", err)
	}
	p.planPerm = st.Mode().Perm()
	if p.planOld, err = os.ReadFile(p.planAbs); err != nil {
		return nil, fmt.Errorf("record review: read plan: %w", err)
	}
	planID, err := checkPlanRevision(p.planOld, r.PlanRevision)
	if err != nil {
		return nil, err
	}

	existing := ReadReviewManifest(root, manifestRel)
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
		if p.manifestOld, err = os.ReadFile(p.manifestAbs); err != nil {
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
	if m, q := NormalizeReviewManifest(p.manifestNew); q != nil {
		return nil, fmt.Errorf("%w: new manifest does not re-normalize: %s", ErrReviewResultInvalid, q.Detail)
	} else if err := ValidateCanonicalReviewManifest(m); err != nil || m.LatestAttempt == nil || *m.LatestAttempt != r.Attempt || m.LatestArtifact != artifactRel {
		return nil, fmt.Errorf("%w: new manifest fails validation: %v", ErrReviewResultInvalid, err)
	}

	histEntry := fmt.Sprintf("review attempt %d: %s (plan revision %d) -> %s", r.Attempt, r.Verdict, r.PlanRevision, artifactRel)
	if p.planNew, err = updatePlanReviewReference(p.planOld, manifestRel, histEntry); err != nil {
		return nil, err
	}

	intent := reviewIntent{Version: 1, Manifest: manifestRel, Plan: planRel, Artifact: artifactRel, Attempt: r.Attempt,
		ArtifactSHA256: sha256Hex(r.ArtifactBody), PlanOldSHA256: sha256Hex(p.planOld), PlanNew: p.planNew}
	if p.intentBytes, err = json.Marshal(intent); err != nil {
		return nil, err
	}
	return p, nil
}

func createExclusive(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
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
	if err := os.Remove(intentAbs); err != nil {
		return err
	}
	return syncDirDurable(filepath.Dir(intentAbs))
}

// frontmatterLines splits a plan into its frontmatter lines (LF) and the rest.
func splitPlan(plan []byte) (eol string, fm []string, rest string, err error) {
	text := string(plan)
	eol = "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	if !strings.HasPrefix(text, "---\n") {
		return "", nil, "", fmt.Errorf("%w: plan has no frontmatter", ErrReviewResultInvalid)
	}
	lines := strings.Split(text[4:], "\n")
	for i, l := range lines {
		if l == "---" {
			return eol, lines[:i], strings.Join(lines[i:], "\n"), nil
		}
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
	if v, ok := top["revision"]; ok {
		if n, ok := asNonNegativeInt(v); !ok || n != want {
			return "", fmt.Errorf("%w: plan revision is %v, result says %d", ErrPlanRevisionMismatch, v, want)
		}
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

	out := "---\n" + strings.Join(fm, "\n") + "\n" + rest
	var check map[string]any
	_, fm2, _, err := splitPlan([]byte(out))
	if err != nil || yaml.Unmarshal([]byte(strings.Join(fm2, "\n")), &check) != nil {
		return nil, fmt.Errorf("%w: edited plan frontmatter does not parse", ErrReviewResultInvalid)
	}
	hist, _ := check["source_history"].([]any)
	if check["review_manifest"] != manifestRel || len(hist) == 0 || hist[len(hist)-1] != histEntry {
		return nil, fmt.Errorf("%w: edited plan frontmatter lost the review reference", ErrReviewResultInvalid)
	}
	if eol == "\r\n" {
		out = strings.ReplaceAll(out, "\n", "\r\n")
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

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("recover: resolve root: %w", err)
	}
	manifestAbs, mRel, err := containedRel(realRoot, root, manifestRel)
	if err != nil {
		return "", err
	}
	intentAbs, _, err := containedRel(realRoot, root, pendingIntentRel(mRel))
	if err != nil {
		return "", err
	}
	variantAbs, err := findPendingIntentForManifest(realRoot, mRel)
	if err != nil {
		return "", err
	}
	if variantAbs != intentAbs {
		// A case-variant marker proven to alias this manifest is read and
		// removed under the same containment rules as the exact one.
		variantRel, rerr := filepath.Rel(realRoot, variantAbs)
		if rerr != nil {
			return "", fmt.Errorf("%w: %v", ErrPathEscape, rerr)
		}
		if intentAbs, _, err = containedRel(realRoot, root, filepath.ToSlash(variantRel)); err != nil {
			return "", err
		}
	}
	raw, err := os.ReadFile(intentAbs)
	if os.IsNotExist(err) {
		return RecoveryNothingPending, nil
	}
	if err != nil {
		return "", fmt.Errorf("recover: read intent: %w", err)
	}
	var in reviewIntent
	if json.Unmarshal(raw, &in) != nil || in.Version != 1 || (in.Manifest != mRel && !manifestPathsAlias(realRoot, in.Manifest, mRel)) {
		// The marker is created before anything else is written, so a torn or
		// foreign one names no work to undo.
		return RecoveryRolledBack, removeIntent(intentAbs)
	}
	artifactAbs, _, err := containedRel(realRoot, root, in.Artifact)
	if err != nil {
		return "", err
	}
	planAbs, _, err := containedRel(realRoot, root, in.Plan)
	if err != nil {
		return "", err
	}

	if rosterHas(ReadReviewManifest(root, mRel), in.Attempt, in.Artifact) {
		art, err := os.ReadFile(artifactAbs)
		if err != nil || sha256Hex(art) != in.ArtifactSHA256 {
			return "", fmt.Errorf("recover: manifest references %s but the artifact is missing or altered; manual repair required", in.Artifact)
		}
		plan, err := os.ReadFile(planAbs)
		if err != nil {
			return "", fmt.Errorf("recover: read plan: %w", err)
		}
		switch sha256Hex(plan) {
		case sha256Hex(in.PlanNew):
		case in.PlanOldSHA256:
			perm := os.FileMode(0o644)
			if st, serr := os.Stat(planAbs); serr == nil {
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
	if art, err := os.ReadFile(artifactAbs); err == nil {
		if !bytes.Equal([]byte(sha256Hex(art)), []byte(in.ArtifactSHA256)) {
			return "", fmt.Errorf("recover: %s exists with different content than the interrupted recording; manual repair required", in.Artifact)
		}
		if err := os.Remove(artifactAbs); err != nil {
			return "", fmt.Errorf("recover: remove orphan artifact: %w", err)
		}
		unlinked = true
	}
	// An earlier rollback or recovery may have changed these directories without
	// a durable sync. A never-created artifact directory (crash before MkdirAll)
	// has nothing to sync.
	if err := syncRollbackDirs(artifactAbs, unlinked, manifestAbs, planAbs); err != nil {
		return "", fmt.Errorf("recover: roll back not durable, intent marker retained: %w", err)
	}
	return RecoveryRolledBack, removeIntent(intentAbs)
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
