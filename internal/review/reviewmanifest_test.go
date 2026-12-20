package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

const manifestFixtureDir = "testdata/manifests"

// liveFixtureSHA256 pins the byte-exact copies of the live docs/reviews files
// (LF-normalized so a CRLF checkout does not matter).
var liveFixtureSHA256 = map[string]string{
	"2026-09-18-operation-substrate-transport-plan-review.md":                        "10b0da094421d5be0ac892a5c89bd593dda550d2f01d0efdde67f5d301dd230f",
	"2026-10-25-stage-harvest-surface-declaration-plan-review.md":                    "bb367a0acfaedcb92dd4c1ba9b9cbcc3f7052184add6324234513cfc155c11e5",
	"2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md": "63d6072327429486b6be048eb21e4d0c002117f6619c3409c7fc5d74dd573b18",
	"2026-10-27-kbdb-capability-pack-migration-plan-review.md":                       "bee3248f0ad99e46fc0e3f66e1fbbac9def2b1e9602a8f21457d898ca79a8fc5",
}

type fixtureWant struct {
	family   ManifestFamily
	planID   string
	attempt  int // -1 = nil
	verdict  string
	revision int // -1 = nil
	attempts int
}

var fixtureWants = map[string]fixtureWant{
	"2026-09-18-operation-substrate-transport-plan-review.md":                        {ManifestFamilyL, "operation-substrate-transport", 2, "PASS", 7, 0},
	"2026-10-25-stage-harvest-surface-declaration-plan-review.md":                    {ManifestFamilyL, "stage-harvest-surface-declaration", 2, "PASS", -1, 0},
	"2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md": {ManifestFamilyL, "core-harness-consolidation-external-capability-packs", 2, "PASS", -1, 0},
	"2026-10-27-kbdb-capability-pack-migration-plan-review.md":                       {ManifestFamilyL, "kbdb-capability-pack-migration", 2, "PASS", -1, 0},
	"2026-09-01-reconstructed-family-a-roster-plan-review.md":                        {ManifestFamilyA, "reconstructed-roster-one", 3, "PASS", 4, 3},
	"2026-09-02-reconstructed-family-a-roster-plan-review.yaml":                      {ManifestFamilyA, "reconstructed-roster-two", 1, "FAIL", 2, 1},
	"2026-09-17-closure-evidence-naming-contract-plan-review.md":                     {ManifestFamilyB, "closure-evidence-naming-contract", 2, "PASS", -1, 0},
	"2026-09-18-synthetic-family-c-pre-review-plan-review.yaml":                      {ManifestFamilyC, "synthetic-pre-review", -1, "", 1, 0},
}

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(manifestFixtureDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func fixtureNames(t testing.TB) []string {
	t.Helper()
	var names []string
	for name := range fixtureWants {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// rawTopLevel independently parses a fixture's top-level mapping so the tests
// do not rely on the normalizer to describe its own input.
func rawTopLevel(t testing.TB, data []byte) map[string]any {
	t.Helper()
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if i := strings.Index(rest, "\n---\n"); i >= 0 {
			text = rest[:i]
		}
	}
	var m map[string]any
	if err := yaml.Unmarshal([]byte(text), &m); err != nil {
		t.Fatalf("independent parse: %v", err)
	}
	return m
}

func TestFixtures_LiveCopiesAreByteExactPins(t *testing.T) {
	for name := range liveFixtureSHA256 {
		sum := sha256.Sum256(bytes.ReplaceAll(readFixture(t, name), []byte("\r\n"), []byte("\n")))
		got := hex.EncodeToString(sum[:])
		want := liveFixtureSHA256[name]
		if want == "" || want != got {
			t.Errorf("%s: sha256 %s not pinned (want %q)", name, got, want)
		}
	}
}

func TestNormalizeReviewManifest_TotalOverPinnedCorpus(t *testing.T) {
	if len(fixtureWants) != 8 {
		t.Fatalf("corpus must pin exactly 8 fixtures, have %d", len(fixtureWants))
	}
	for _, name := range fixtureNames(t) {
		t.Run(name, func(t *testing.T) {
			want := fixtureWants[name]
			m, q := NormalizeReviewManifest(readFixture(t, name))
			if q != nil {
				t.Fatalf("quarantined: %s %s", q.Reason, q.Detail)
			}
			if m.NormalizerVersion != NormalizerVersion {
				t.Errorf("version = %q, want %q", m.NormalizerVersion, NormalizerVersion)
			}
			if m.Family != want.family {
				t.Errorf("family = %q, want %q", m.Family, want.family)
			}
			if m.PlanID != want.planID {
				t.Errorf("plan id = %q, want %q", m.PlanID, want.planID)
			}
			if want.attempt < 0 {
				if m.LatestAttempt != nil {
					t.Errorf("latest attempt = %d, want nil", *m.LatestAttempt)
				}
			} else if m.LatestAttempt == nil || *m.LatestAttempt != want.attempt {
				t.Errorf("latest attempt = %v, want %d", m.LatestAttempt, want.attempt)
			}
			if m.Verdict != want.verdict {
				t.Errorf("verdict = %q, want %q", m.Verdict, want.verdict)
			}
			if want.revision < 0 {
				if m.PlanRevision != nil {
					t.Errorf("plan revision = %d, want nil", *m.PlanRevision)
				}
			} else if m.PlanRevision == nil || *m.PlanRevision != want.revision {
				t.Errorf("plan revision = %v, want %d", m.PlanRevision, want.revision)
			}
			if len(m.Attempts) != want.attempts {
				t.Errorf("attempts = %d, want %d", len(m.Attempts), want.attempts)
			}
		})
	}
}

func TestNormalizeReviewManifest_FamilyKeyCounts(t *testing.T) {
	for name, n := range map[string]int{
		"2026-09-01-reconstructed-family-a-roster-plan-review.md":    21,
		"2026-09-02-reconstructed-family-a-roster-plan-review.yaml":  21,
		"2026-09-17-closure-evidence-naming-contract-plan-review.md": 17,
	} {
		if got := len(rawTopLevel(t, readFixture(t, name))); got != n {
			t.Errorf("%s has %d top-level keys, want %d", name, got, n)
		}
	}
}

func TestNormalizeReviewManifest_NoFieldSilentlyDropped(t *testing.T) {
	coreKeys := map[string]bool{"plan_id": true, "latest_attempt": true, "verdict": true, "latest_artifact": true, "attempts": true}
	for _, name := range fixtureNames(t) {
		t.Run(name, func(t *testing.T) {
			data := readFixture(t, name)
			m, q := NormalizeReviewManifest(data)
			if q != nil {
				t.Fatalf("quarantined: %v", q.Detail)
			}
			for k, v := range rawTopLevel(t, data) {
				if coreKeys[k] {
					continue
				}
				got, ok := m.Extras[k]
				if !ok {
					t.Errorf("key %q dropped from extras", k)
					continue
				}
				if !reflect.DeepEqual(got, v) {
					t.Errorf("key %q = %#v, want %#v", k, got, v)
				}
			}
		})
	}
}

func TestNormalizeReviewManifest_RoundTripsEverySourceKey(t *testing.T) {
	m, q := NormalizeReviewManifest([]byte("review_cycle: 2\nlatest_attempt: 5\ndecision: PASS\nplan_id: p\n"))
	if q != nil {
		t.Fatal(q.Detail)
	}
	core := map[string]bool{"plan_id": m.PlanID != "", "review_cycle": m.LatestAttempt != nil && *m.LatestAttempt == 2, "decision": m.Verdict == "PASS"}
	for _, k := range []string{"plan_id", "review_cycle", "decision", "latest_attempt"} {
		if _, inExtras := m.Extras[k]; !core[k] && !inExtras {
			t.Errorf("source key %q is in neither core nor Extras", k)
		}
	}
	if v, ok := m.Extras["latest_attempt"]; !ok || v != 5 {
		t.Errorf("extras[latest_attempt] = %v (present=%v), want 5", v, ok)
	}
}

func TestNormalizeReviewManifest_FamilyAExtrasSurvive(t *testing.T) {
	m, q := NormalizeReviewManifest(readFixture(t, "2026-09-02-reconstructed-family-a-roster-plan-review.yaml"))
	if q != nil {
		t.Fatal(q.Detail)
	}
	for k, want := range map[string]any{
		"gate_result":                 "FAIL",
		"p0_open":                     1,
		"review_terminal":             false,
		"awaiting_attempt":            2,
		"latest_remediation_revision": nil,
		"remediation_authorization":   "pending",
	} {
		got, ok := m.Extras[k]
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("extras[%q] = %#v (present=%v), want %#v", k, got, ok, want)
		}
	}
}

func TestNormalizeReviewManifest_AcceptsJSON(t *testing.T) {
	m, q := NormalizeReviewManifest([]byte(`{"plan_id":"j","latest_attempt":1,"verdict":"PASS","latest_artifact":"a.md","attempts":[{"attempt":1}],"gate_result":"PASS"}`))
	if q != nil {
		t.Fatal(q.Detail)
	}
	if m.Family != ManifestFamilyA || m.PlanID != "j" || m.Extras["gate_result"] != "PASS" {
		t.Errorf("unexpected canonical: %+v", m)
	}
}

func TestNormalizeReviewManifest_QuarantineCases(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		reason safefs.QuarantineReason
	}{
		{"empty", "", safefs.QuarantineEmpty},
		{"whitespace", " \n\t\n", safefs.QuarantineEmpty},
		{"binary garbage", "\x00\xff\xfe\x01", safefs.QuarantineMalformed},
		{"yaml scalar", "just some text", QuarantineWrongType},
		{"yaml list", "- a\n- b\n", QuarantineWrongType},
		{"unrecognized map", "foo: bar\nbaz: 1\n", QuarantineUnrecognized},
		{"truncated frontmatter", "---\nplan_id: x\nlatest_att", safefs.QuarantineTruncated},
		{"unclosed frontmatter with map", "---\ntitle: x\nbody text: [\n", safefs.QuarantineTruncated},
		{"broken yaml", "plan_id: [unterminated\nverdict: PASS\n", safefs.QuarantineMalformed},
		{"attempt wrong type", "plan_id: x\nlatest_attempt: [1]\nverdict: PASS\nattempts: []\n", QuarantineWrongType},
		{"attempt negative", "plan_id: x\nlatest_attempt: -3\nverdict: PASS\nattempts: []\n", QuarantineWrongType},
		{"attempts not list", "plan_id: x\nlatest_attempt: 1\nverdict: PASS\nattempts: nope\n", QuarantineWrongType},
		{"verdict not scalar", "plan_id: x\nlatest_attempt: 1\nverdict: {a: b}\nattempts: []\n", QuarantineWrongType},
		{"plan revision wrong type", "plan_id: x\nplan_revision: high\nlatest_attempt: 1\nverdict: PASS\nattempts: []\n", QuarantineWrongType},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, q := NormalizeReviewManifest([]byte(tc.in))
			if q == nil {
				t.Fatalf("expected quarantine, got canonical %+v", m)
			}
			if q.Reason != tc.reason {
				t.Errorf("reason = %q (%s), want %q", q.Reason, q.Detail, tc.reason)
			}
			if q.Detail == "" {
				t.Error("quarantine has no detail")
			}
			if !bytes.Equal(q.Raw, []byte(tc.in)) {
				t.Errorf("raw bytes not preserved")
			}
			if m.normalized {
				t.Error("quarantined input produced a normalized manifest")
			}
		})
	}
}

// TestNormalizeReviewManifest_NeverPanics feeds every prefix of every fixture
// plus byte-mutated copies; each input must yield exactly one of canonical or
// quarantine and must never panic.
func TestNormalizeReviewManifest_NeverPanics(t *testing.T) {
	for _, name := range fixtureNames(t) {
		data := readFixture(t, name)
		check := func(label string, in []byte) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s %s: panic %v", name, label, r)
				}
			}()
			m, q := NormalizeReviewManifest(in)
			if (q == nil) == !m.normalized {
				t.Fatalf("%s %s: canonical/quarantine not exclusive (normalized=%v quarantine=%v)", name, label, m.normalized, q != nil)
			}
		}
		for n := 0; n <= len(data); n += 5 {
			check(fmt.Sprintf("prefix %d", n), data[:n])
		}
		for i := 0; i < len(data); i += 17 {
			mut := append([]byte(nil), data...)
			mut[i] ^= 0xFF
			check(fmt.Sprintf("flip %d", i), mut)
		}
	}
}

// closedEightKeyValidator is the defect 180-F exists to avoid: a closed format
// that requires exactly eight top-level keys.
func closedEightKeyValidator(m map[string]any) error {
	allowed := []string{"plan_id", "latest_attempt", "verdict", "latest_artifact", "attempts", "plan_revision", "review_terminal", "awaiting_attempt"}
	if len(m) != len(allowed) {
		return fmt.Errorf("want exactly %d keys, have %d", len(allowed), len(m))
	}
	for _, k := range allowed {
		if _, ok := m[k]; !ok {
			return fmt.Errorf("missing %s", k)
		}
	}
	return nil
}

func TestClosedEightKeyFormatRejectsEveryPinnedManifest(t *testing.T) {
	for _, name := range fixtureNames(t) {
		data := readFixture(t, name)
		if err := closedEightKeyValidator(rawTopLevel(t, data)); err == nil {
			t.Errorf("%s: closed eight-key format unexpectedly accepted it", name)
		}
		if _, q := NormalizeReviewManifest(data); q != nil {
			t.Errorf("%s: normalizer rejected what it must accept: %s", name, q.Detail)
		}
	}
}
