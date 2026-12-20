package review

import (
	"bytes"
	"fmt"
	"math"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

// NormalizerVersion identifies the normalization contract. It is stamped onto
// every canonical manifest so a stored canonical record can be recognized and
// re-normalized when the contract changes.
const NormalizerVersion = "1"

// Additional quarantine reasons used by the review-manifest normalizer.
const (
	QuarantineUnrecognized safefs.QuarantineReason = "unrecognized"
	QuarantineWrongType    safefs.QuarantineReason = "wrong_type"
)

// ManifestFamily names the historical shape a manifest was recognized as.
type ManifestFamily string

// Recognized manifest families.
const (
	// ManifestFamilyA is the attempt-roster shape (latest_attempt + attempts).
	ManifestFamilyA ManifestFamily = "A"
	// ManifestFamilyB is the cycle-record shape (review_cycle + decision).
	ManifestFamilyB ManifestFamily = "B"
	// ManifestFamilyC is the pre-review shape: no attempt, no artifact, empty roster.
	ManifestFamilyC ManifestFamily = "C"
	// ManifestFamilyL is the live docs/reviews frontmatter record (decision/verdict
	// with no roster).
	ManifestFamilyL ManifestFamily = "L"
)

// CanonicalReviewManifest is OPEN at the boundary and CLOSED at the core. The
// named fields are the fixed core; every other top-level key of the source
// record is preserved verbatim in Extras. Keys the normalizer derives core
// values from (decision, review_cycle, cycles, plan, plan_path, ...) are also
// kept in Extras, so nothing in the source is ever dropped.
//
// Only NormalizeReviewManifest (and the recorder in this package) can produce
// a value the strict validator accepts.
type CanonicalReviewManifest struct {
	NormalizerVersion string
	Family            ManifestFamily
	PlanID            string
	PlanPath          string
	// PlanRevision is the plan revision the latest attempt reviewed, or nil when
	// the source does not record it.
	PlanRevision *int
	// LatestAttempt is nil when the plan has not been reviewed.
	LatestAttempt  *int
	Verdict        string
	LatestArtifact string
	// Attempts is the roster as authored; entries are preserved untouched.
	Attempts []any
	Extras   map[string]any
	// Body is the markdown that followed a frontmatter block, if any.
	Body string

	normalized bool
}

// maxManifestBytes bounds untrusted manifest input.
const maxManifestBytes = safefs.DefaultMaxBytes

// NormalizeReviewManifest maps a raw historical or newly authored manifest
// (markdown with YAML frontmatter, pure YAML, or JSON) to its canonical form.
// It is total: it never panics and never returns an error; every input that
// cannot be normalized yields a typed QuarantineRecord carrying the reason and
// the untouched input bytes. Exactly one of the two results is meaningful.
func NormalizeReviewManifest(raw []byte) (m CanonicalReviewManifest, q *safefs.QuarantineRecord) {
	defer func() {
		if r := recover(); r != nil {
			m, q = CanonicalReviewManifest{}, newManifestQuarantine(safefs.QuarantineMalformed, raw, fmt.Sprintf("normalizer panic: %v", r))
		}
	}()
	return normalizeReviewManifest(raw)
}

func newManifestQuarantine(reason safefs.QuarantineReason, raw []byte, detail string) *safefs.QuarantineRecord {
	return &safefs.QuarantineRecord{Reason: reason, ByteLen: int64(len(raw)), Detail: detail, Raw: append([]byte(nil), raw...)}
}

func normalizeReviewManifest(raw []byte) (CanonicalReviewManifest, *safefs.QuarantineRecord) {
	fail := func(reason safefs.QuarantineReason, format string, args ...any) (CanonicalReviewManifest, *safefs.QuarantineRecord) {
		return CanonicalReviewManifest{}, newManifestQuarantine(reason, raw, fmt.Sprintf(format, args...))
	}
	if int64(len(raw)) > maxManifestBytes {
		return fail(safefs.QuarantineOversized, "size %d exceeds max %d", len(raw), maxManifestBytes)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return fail(safefs.QuarantineEmpty, "no content")
	}
	if !utf8.Valid(raw) {
		return fail(safefs.QuarantineMalformed, "invalid UTF-8 in input")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\uFEFF"), "\r\n", "\n")

	yamlText, body, framed, closed := splitFrontmatter(text)
	var doc any
	if err := yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		if framed && !closed {
			return fail(safefs.QuarantineTruncated, "frontmatter is not closed and its content does not parse: %v", err)
		}
		return fail(safefs.QuarantineMalformed, "yaml: %v", err)
	}
	top, ok := doc.(map[string]any)
	if !ok {
		if doc == nil {
			return fail(QuarantineUnrecognized, "no top-level mapping")
		}
		return fail(QuarantineWrongType, "top-level value is %T, want a mapping with string keys", doc)
	}

	has := func(k string) bool { _, ok := top[k]; return ok }
	var family ManifestFamily
	switch {
	case has("attempts") || has("latest_artifact"):
		family = ManifestFamilyA
	case has("review_cycle"):
		family = ManifestFamilyB
	case has("decision") || has("verdict"):
		family = ManifestFamilyL
	case has("latest_attempt"):
		family = ManifestFamilyA
	default:
		return fail(QuarantineUnrecognized, "no review-state keys (latest_attempt, attempts, review_cycle, decision, verdict)")
	}

	c := CanonicalReviewManifest{NormalizerVersion: NormalizerVersion, Family: family, Body: body, Extras: map[string]any{}}
	var err error
	if c.PlanID, err = optString(top, "plan_id"); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.PlanPath, err = optString(top, "plan_path"); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.PlanPath == "" {
		if c.PlanPath, err = optString(top, "plan"); err != nil {
			return fail(QuarantineWrongType, "%v", err)
		}
	}
	if c.PlanID == "" {
		c.PlanID = planIDFromPath(c.PlanPath)
	}
	if c.PlanRevision, err = optInt(top, "plan_revision"); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.LatestArtifact, err = optString(top, "latest_artifact"); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.Verdict, err = optString(top, "verdict"); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.Verdict == "" {
		if c.Verdict, err = optString(top, "decision"); err != nil {
			return fail(QuarantineWrongType, "%v", err)
		}
	}
	c.Verdict = strings.TrimSpace(c.Verdict)

	switch v, present := top["attempts"]; {
	case !present || v == nil:
		c.Attempts = []any{}
	default:
		list, ok := v.([]any)
		if !ok {
			return fail(QuarantineWrongType, "attempts is %T, want a list", v)
		}
		c.Attempts = list
	}

	attemptKey := "latest_attempt"
	switch family {
	case ManifestFamilyB:
		attemptKey = "review_cycle"
	case ManifestFamilyL:
		if !has("latest_attempt") {
			attemptKey = "cycles"
		}
	}
	if c.LatestAttempt, err = optInt(top, attemptKey); err != nil {
		return fail(QuarantineWrongType, "%v", err)
	}
	if c.LatestAttempt != nil && *c.LatestAttempt == 0 {
		if family == ManifestFamilyA {
			return fail(QuarantineWrongType, "latest_attempt must be >= 1, got 0")
		}
		c.LatestAttempt = nil // a cycle counter of zero means not yet reviewed
	}

	if c.PlanRevision == nil && c.LatestAttempt != nil {
		c.PlanRevision = rosterRevision(c.Attempts, *c.LatestAttempt)
	}
	if family == ManifestFamilyA && c.LatestAttempt == nil && len(c.Attempts) == 0 && c.LatestArtifact == "" {
		c.Family = ManifestFamilyC
	}
	// Only keys that populated a core field leave Extras; a latest_attempt
	// that lost to review_cycle/cycles is preserved there.
	consumed := map[string]bool{
		"plan_id": true, "latest_artifact": true, "verdict": true, "attempts": true,
		"latest_attempt": attemptKey == "latest_attempt",
	}
	for k, v := range top {
		if !consumed[k] {
			c.Extras[k] = v
		}
	}
	c.normalized = true
	return c, nil
}

// splitFrontmatter separates a leading "---" frontmatter block from its body.
// When no frontmatter is present the whole text is the YAML document. An
// opening delimiter with no closing one returns closed=false and the remainder
// as the YAML text, so a pure YAML file that starts with a document marker is
// still accepted.
func splitFrontmatter(text string) (yamlText, body string, framed, closed bool) {
	if text != "---" && !strings.HasPrefix(text, "---\n") {
		return text, "", false, false
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(text, "---"), "\n")
	lines := strings.SplitAfter(rest, "\n")
	off := 0
	for _, l := range lines {
		if strings.TrimRight(l, "\n") == "---" {
			return rest[:off], rest[off+len(l):], true, true
		}
		off += len(l)
	}
	return rest, "", true, false
}

func optString(m map[string]any, key string) (string, error) {
	switch v := m[key].(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("%s is %T, want a string", key, v)
	}
}

func optInt(m map[string]any, key string) (*int, error) {
	v, present := m[key]
	if !present || v == nil {
		return nil, nil
	}
	n, ok := asNonNegativeInt(v)
	if !ok {
		return nil, fmt.Errorf("%s is %#v, want a non-negative integer", key, v)
	}
	return &n, nil
}

func asNonNegativeInt(v any) (int, bool) {
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	case uint64:
		if x > math.MaxInt32 {
			return 0, false
		}
		n = int64(x)
	case float64:
		if x != math.Trunc(x) || math.IsInf(x, 0) || math.IsNaN(x) {
			return 0, false
		}
		n = int64(x)
	default:
		return 0, false
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, false
	}
	return int(n), true
}

// rosterRevision returns the plan_revision recorded on the roster entry for
// attempt, when the roster is made of mappings that carry one.
func rosterRevision(attempts []any, attempt int) *int {
	for _, e := range attempts {
		entry, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := asNonNegativeInt(entry["attempt"]); !ok || n != attempt {
			continue
		}
		if rev, ok := asNonNegativeInt(entry["plan_revision"]); ok {
			return &rev
		}
	}
	return nil
}

// planIDFromPath derives a plan id from a plan path:
// docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md -> kbdb-capability-pack-migration.
func planIDFromPath(p string) string {
	if p == "" {
		return ""
	}
	base := strings.TrimSuffix(path.Base(strings.ReplaceAll(p, "\\", "/")), path.Ext(p))
	base = strings.TrimSuffix(base, "-plan")
	if len(base) > 11 && base[4] == '-' && base[7] == '-' && base[10] == '-' {
		base = base[11:]
	}
	return base
}
