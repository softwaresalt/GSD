package ops

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

// Validation errors. A raw record is never validated: only canonical output of
// NormalizeReviewManifest (or the recorder) is accepted.
var (
	ErrManifestNotNormalized = errors.New("review manifest was not produced by the normalizer")
	ErrManifestInvalid       = errors.New("review manifest violates the canonical schema")
)

// canonicalCoreKeys are the keys modelled by named fields; Extras must never
// restate them.
var canonicalCoreKeys = []string{"plan_id", "latest_attempt", "verdict", "latest_artifact", "attempts"}

// ValidateCanonicalReviewManifest strictly validates the closed core of a
// canonical manifest. It sits DOWNSTREAM of normalization: it refuses any value
// the normalizer did not produce, so historical records can never reach strict
// validation directly. Extras are not inspected beyond shadowing, and are never
// modified.
func ValidateCanonicalReviewManifest(m CanonicalReviewManifest) error {
	if !m.normalized {
		return ErrManifestNotNormalized
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrManifestInvalid, fmt.Sprintf(format, args...))
	}
	if m.NormalizerVersion != NormalizerVersion {
		return bad("normalizer_version %q, want %q", m.NormalizerVersion, NormalizerVersion)
	}
	switch m.Family {
	case ManifestFamilyA, ManifestFamilyB, ManifestFamilyC, ManifestFamilyL:
	default:
		return bad("family %q is not recognized", m.Family)
	}
	if m.PlanID == "" {
		return bad("plan_id is required")
	}
	for _, k := range canonicalCoreKeys {
		if _, shadowed := m.Extras[k]; shadowed {
			return bad("extras restates core key %q", k)
		}
	}
	if m.LatestAttempt == nil {
		if len(m.Attempts) != 0 || m.LatestArtifact != "" {
			return bad("latest_attempt is null but attempts or latest_artifact are set")
		}
		return nil
	}
	if *m.LatestAttempt < 1 {
		return bad("latest_attempt must be >= 1, got %d", *m.LatestAttempt)
	}
	if m.Verdict == "" {
		return bad("verdict is required once an attempt exists")
	}
	if m.Family != ManifestFamilyA {
		return nil
	}
	if m.LatestArtifact == "" {
		return bad("latest_artifact is required for an attempt roster")
	}
	if len(m.Attempts) == 0 {
		return bad("attempts must contain the latest attempt")
	}
	return validateRosterEntry(m, bad)
}

// validateRosterEntry checks that, when the roster is made of mappings
// carrying an attempt number, the latest attempt is present and agrees with
// the top-level selection fields.
func validateRosterEntry(m CanonicalReviewManifest, bad func(string, ...any) error) error {
	numbered := false
	seen := map[int]bool{}
	for _, e := range m.Attempts {
		if entry, ok := e.(map[string]any); ok {
			if n, ok := asNonNegativeInt(entry["attempt"]); ok {
				if seen[n] {
					return bad("roster has duplicate entry for attempt %d", n)
				}
				seen[n] = true
			}
		}
	}
	for _, e := range m.Attempts {
		if entry, ok := e.(map[string]any); ok {
			if n, ok := asNonNegativeInt(entry["attempt"]); ok && n > *m.LatestAttempt {
				return bad("roster records attempt %d, newer than latest_attempt %d", n, *m.LatestAttempt)
			}
		}
	}
	for _, e := range m.Attempts {
		entry, ok := e.(map[string]any)
		if !ok {
			continue
		}
		n, ok := asNonNegativeInt(entry["attempt"])
		if !ok {
			continue
		}
		numbered = true
		if n != *m.LatestAttempt {
			continue
		}
		if a, _ := entry["artifact"].(string); a != "" && a != m.LatestArtifact {
			return bad("roster entry %d artifact %q does not match latest_artifact %q", n, a, m.LatestArtifact)
		}
		if v, _ := entry["verdict"].(string); v != "" && v != m.Verdict {
			return bad("roster entry %d verdict %q does not match verdict %q", n, v, m.Verdict)
		}
		return nil
	}
	if numbered {
		return bad("roster has no entry for latest_attempt %d", *m.LatestAttempt)
	}
	return nil
}

// HarvestAdmission is the three-state result of the manifest gate.
type HarvestAdmission string

// Harvest admission states.
const (
	HarvestAdmitted     HarvestAdmission = "HARVEST_ADMITTED"
	HarvestRefused      HarvestAdmission = "HARVEST_REFUSED"
	ManifestQuarantined HarvestAdmission = "MANIFEST_QUARANTINED"
)

// ReviewManifestResult is what reading a manifest yields: a canonical record,
// a quarantine, or a definite absence. The zero value is none of them and is
// refused.
type ReviewManifestResult struct {
	Manifest   CanonicalReviewManifest
	Quarantine *QuarantineRecord
	Absent     bool
}

// ReadReviewManifest reads the manifest at the workspace-relative path rel. The
// path must resolve inside root. An absent file is Absent; every other failure
// (escape, directory, oversized, unreadable, unnormalizable) is a Quarantine,
// never absence.
func ReadReviewManifest(root, rel string) ReviewManifestResult {
	abs, err := ResolveContainedPath(root, rel)
	if err != nil {
		return ReviewManifestResult{Quarantine: &QuarantineRecord{Reason: QuarantineReadError, Path: rel, Detail: err.Error()}}
	}
	st, err := os.Stat(abs)
	switch {
	case os.IsNotExist(err):
		return ReviewManifestResult{Absent: true}
	case err != nil:
		return ReviewManifestResult{Quarantine: &QuarantineRecord{Reason: QuarantineReadError, Path: rel, Detail: err.Error()}}
	case !st.Mode().IsRegular():
		return ReviewManifestResult{Quarantine: &QuarantineRecord{Reason: QuarantineReadError, Path: rel, Detail: "path is not a regular file"}}
	case st.Size() > maxManifestBytes:
		return ReviewManifestResult{Quarantine: &QuarantineRecord{Reason: QuarantineOversized, Path: rel, ByteLen: st.Size(), Detail: "manifest exceeds size bound"}}
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return ReviewManifestResult{Quarantine: &QuarantineRecord{Reason: QuarantineReadError, Path: rel, Detail: err.Error()}}
	}
	m, q := NormalizeReviewManifest(data)
	if q != nil {
		q.Path = rel
		return ReviewManifestResult{Quarantine: q}
	}
	return ReviewManifestResult{Manifest: m}
}

// PlanBinding identifies the plan being harvested.
type PlanBinding struct {
	PlanID   string
	PlanPath string // workspace-relative, slash or OS separators
}

// EvaluateHarvestAdmission applies the manifest gate against the plan's current
// revision and binds the manifest to the plan being harvested: the manifest's
// plan_id must equal expect.PlanID (always required), and when the manifest
// declares a plan_path it must equal expect.PlanPath after path cleaning. An
// empty expected value never skips a check the manifest declares; it refuses,
// so a copied plan cannot inherit another plan's PASS. HARVEST_ADMITTED requires verdict PASS at a real latest_attempt
// that reviewed exactly planRevision; a PASS whose reviewed revision is
// unknown or differs is refused. A quarantine is MANIFEST_QUARANTINED, a fail
// state distinct from absence. The second result is a human-readable reason.
func EvaluateHarvestAdmission(res ReviewManifestResult, planRevision int, expect PlanBinding) (HarvestAdmission, string) {
	if res.Quarantine != nil {
		return ManifestQuarantined, fmt.Sprintf("manifest quarantined (%s): %s", res.Quarantine.Reason, res.Quarantine.Detail)
	}
	if res.Absent {
		return HarvestRefused, "review manifest is absent"
	}
	m := res.Manifest
	if !m.normalized {
		return HarvestRefused, "no normalized manifest was provided"
	}
	if err := ValidateCanonicalReviewManifest(m); err != nil {
		return HarvestRefused, fmt.Sprintf("manifest is not canonically valid: %v", err)
	}
	if expect.PlanID == "" || m.PlanID != expect.PlanID {
		return HarvestRefused, fmt.Sprintf("manifest plan_id %q does not match the plan being harvested (%q)", m.PlanID, expect.PlanID)
	}
	if m.PlanPath != "" && cleanPlanPath(m.PlanPath) != cleanPlanPath(expect.PlanPath) {
		return HarvestRefused, fmt.Sprintf("manifest plan_path %q does not match the plan being harvested (%q)", m.PlanPath, expect.PlanPath)
	}
	planRev := m.PlanRevision
	if m.Family == ManifestFamilyA && m.LatestAttempt != nil {
		entry := rosterEntry(m.Attempts, *m.LatestAttempt)
		if entry == nil {
			return HarvestRefused, fmt.Sprintf("roster has no entry for latest attempt %d", *m.LatestAttempt)
		}
		if v, _ := entry["verdict"].(string); strings.TrimSpace(v) != "PASS" {
			return HarvestRefused, fmt.Sprintf("roster verdict for attempt %d is %q, not PASS", *m.LatestAttempt, v)
		}
		if a, _ := entry["artifact"].(string); a == "" {
			return HarvestRefused, fmt.Sprintf("roster entry for attempt %d has no artifact", *m.LatestAttempt)
		}
		rev, ok := asNonNegativeInt(entry["plan_revision"])
		switch {
		case !ok:
			planRev = nil
		case m.PlanRevision != nil && *m.PlanRevision != rev:
			return HarvestRefused, fmt.Sprintf("top-level plan_revision %d disagrees with roster revision %d for attempt %d", *m.PlanRevision, rev, *m.LatestAttempt)
		default:
			planRev = &rev
		}
	}
	switch {
	case m.LatestAttempt == nil:
		return HarvestRefused, "plan has not been reviewed (no latest attempt)"
	case m.Verdict != "PASS":
		return HarvestRefused, fmt.Sprintf("latest attempt %d verdict is %q, not PASS", *m.LatestAttempt, m.Verdict)
	case planRev == nil:
		return HarvestRefused, fmt.Sprintf("attempt %d PASS does not record the plan revision it reviewed", *m.LatestAttempt)
	case *planRev != planRevision:
		return HarvestRefused, fmt.Sprintf("attempt %d PASS reviewed revision %d, plan is at revision %d", *m.LatestAttempt, *planRev, planRevision)
	}
	return HarvestAdmitted, fmt.Sprintf("attempt %d PASS reviewed plan revision %d", *m.LatestAttempt, planRevision)
}

func cleanPlanPath(p string) string {
	if p == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(p, "\\", "/"))
}

func rosterEntry(attempts []any, attempt int) map[string]any {
	for _, e := range attempts {
		entry, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := asNonNegativeInt(entry["attempt"]); ok && n == attempt {
			return entry
		}
	}
	return nil
}
