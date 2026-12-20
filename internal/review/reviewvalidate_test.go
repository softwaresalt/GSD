package review

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

func mustNormalize(t testing.TB, name string) CanonicalReviewManifest {
	t.Helper()
	m, q := NormalizeReviewManifest(readFixture(t, name))
	if q != nil {
		t.Fatalf("%s quarantined: %s", name, q.Detail)
	}
	return m
}

const (
	fixtureAPass = "2026-09-01-reconstructed-family-a-roster-plan-review.md"
	fixtureAFail = "2026-09-02-reconstructed-family-a-roster-plan-review.yaml"
	fixtureC     = "2026-09-18-synthetic-family-c-pre-review-plan-review.yaml"
)

func TestValidateCanonicalReviewManifest_AcceptsEveryNormalizedFixture(t *testing.T) {
	for _, name := range fixtureNames(t) {
		if err := ValidateCanonicalReviewManifest(mustNormalize(t, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidateCanonicalReviewManifest_RejectsRecordNotProducedByNormalizer(t *testing.T) {
	n := 3
	forged := CanonicalReviewManifest{
		NormalizerVersion: NormalizerVersion, Family: ManifestFamilyA, PlanID: "p",
		LatestAttempt: &n, Verdict: "PASS", LatestArtifact: "a.md", Attempts: []any{map[string]any{"attempt": 3}},
	}
	if err := ValidateCanonicalReviewManifest(forged); !errors.Is(err, ErrManifestNotNormalized) {
		t.Errorf("forged record: err = %v, want ErrManifestNotNormalized", err)
	}
	if err := ValidateCanonicalReviewManifest(CanonicalReviewManifest{}); !errors.Is(err, ErrManifestNotNormalized) {
		t.Errorf("zero record: err = %v, want ErrManifestNotNormalized", err)
	}
}

func TestValidateCanonicalReviewManifest_EnforcesCoreFields(t *testing.T) {
	zero := 0
	cases := []struct {
		name    string
		mutate  func(m *CanonicalReviewManifest)
		wantMsg string
	}{
		{"missing plan id", func(m *CanonicalReviewManifest) { m.PlanID = "" }, "plan_id"},
		{"missing verdict", func(m *CanonicalReviewManifest) { m.Verdict = "" }, "verdict"},
		{"missing artifact", func(m *CanonicalReviewManifest) { m.LatestArtifact = "" }, "latest_artifact"},
		{"empty roster", func(m *CanonicalReviewManifest) { m.Attempts = []any{} }, "attempts"},
		{"attempt zero", func(m *CanonicalReviewManifest) { m.LatestAttempt = &zero }, "latest_attempt"},
		{"stale normalizer version", func(m *CanonicalReviewManifest) { m.NormalizerVersion = "0" }, "normalizer_version"},
		{"unknown family", func(m *CanonicalReviewManifest) { m.Family = "Z" }, "family"},
		{"roster artifact mismatch", func(m *CanonicalReviewManifest) { m.LatestArtifact = "docs/other.md" }, "roster"},
		{"extras shadow core key", func(m *CanonicalReviewManifest) { m.Extras["verdict"] = "FAIL" }, "extras"},
		{"pre-review with artifact", func(m *CanonicalReviewManifest) { m.LatestAttempt = nil }, "latest_attempt"},
		{"roster holds a newer attempt than latest_attempt", func(m *CanonicalReviewManifest) {
			m.Attempts = append(m.Attempts, map[string]any{"attempt": *m.LatestAttempt + 1, "verdict": "FAIL", "artifact": "docs/x.md"})
		}, "newer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := mustNormalize(t, fixtureAPass)
			tc.mutate(&m)
			err := ValidateCanonicalReviewManifest(m)
			if !errors.Is(err, ErrManifestInvalid) || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("err = %v, want ErrManifestInvalid mentioning %q", err, tc.wantMsg)
			}
		})
	}
}

func TestValidateCanonicalReviewManifest_PreservesExtrasUnmodified(t *testing.T) {
	m := mustNormalize(t, fixtureAFail)
	before := map[string]any{}
	for k, v := range m.Extras {
		before[k] = v
	}
	if err := ValidateCanonicalReviewManifest(m); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, m.Extras) {
		t.Errorf("validation modified extras: %v -> %v", before, m.Extras)
	}
	for _, k := range []string{"gate_result", "p0_open", "latest_remediation_revision", "review_terminal", "awaiting_attempt"} {
		if _, ok := m.Extras[k]; !ok {
			t.Errorf("extras lost %q", k)
		}
	}
}

func TestEvaluateHarvestAdmission(t *testing.T) {
	loaded := func(name string) ReviewManifestResult { return ReviewManifestResult{Manifest: mustNormalize(t, name)} }
	live := loaded("2026-09-18-operation-substrate-transport-plan-review.md")       // PASS, revision 7
	liveNoRev := loaded("2026-10-27-kbdb-capability-pack-migration-plan-review.md") // PASS, revision unknown
	cases := []struct {
		name string
		res  ReviewManifestResult
		rev  int
		want HarvestAdmission
	}{
		{"PASS at current revision", loaded(fixtureAPass), 4, HarvestAdmitted},
		{"live PASS at current revision", live, 7, HarvestAdmitted},
		{"PASS against superseded revision", loaded(fixtureAPass), 5, HarvestRefused},
		{"PASS recorded for a newer revision than the plan", loaded(fixtureAPass), 3, HarvestRefused},
		{"PASS with unknown reviewed revision", liveNoRev, 1, HarvestRefused},
		{"non-PASS verdict", loaded(fixtureAFail), 2, HarvestRefused},
		{"pre-review manifest", loaded(fixtureC), 1, HarvestRefused},
		{"manifest absent", ReviewManifestResult{Absent: true}, 1, HarvestRefused},
		{"quarantined manifest", ReviewManifestResult{Quarantine: &safefs.QuarantineRecord{Reason: safefs.QuarantineMalformed, Detail: "x"}}, 1, ManifestQuarantined},
		{"zero value is not admission", ReviewManifestResult{}, 1, HarvestRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := EvaluateHarvestAdmission(tc.res, tc.rev, bindingOf(tc.res))
			if got != tc.want {
				t.Errorf("= %s (%s), want %s", got, reason, tc.want)
			}
			if reason == "" {
				t.Error("no reason reported")
			}
		})
	}
}

func TestEvaluateHarvestAdmission_RosterIsAuthoritative(t *testing.T) {
	entryFor := func(m *CanonicalReviewManifest) map[string]any {
		for _, e := range m.Attempts {
			if en, ok := e.(map[string]any); ok && en["attempt"] == *m.LatestAttempt {
				return en
			}
		}
		t.Fatal("no roster entry for latest attempt")
		return nil
	}
	cases := []struct {
		name   string
		mutate func(m *CanonicalReviewManifest)
		rev    int
	}{
		{"roster FAIL with top-level PASS", func(m *CanonicalReviewManifest) { entryFor(m)["verdict"] = "FAIL" }, 4},
		{"roster entry missing", func(m *CanonicalReviewManifest) {
			n := 9
			m.LatestAttempt = &n
		}, 4},
		{"roster entry without attempt numbers", func(m *CanonicalReviewManifest) { m.Attempts = []any{"x"} }, 4},
		{"roster entry has no artifact", func(m *CanonicalReviewManifest) { delete(entryFor(m), "artifact") }, 4},
		{"stale top-level plan_revision", func(m *CanonicalReviewManifest) { r := 5; m.PlanRevision = &r }, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := mustNormalize(t, fixtureAPass)
			tc.mutate(&m)
			got, reason := EvaluateHarvestAdmission(ReviewManifestResult{Manifest: m}, tc.rev, bindingOf(ReviewManifestResult{Manifest: m}))
			if got != HarvestRefused {
				t.Errorf("= %s (%s), want %s", got, reason, HarvestRefused)
			}
		})
	}
}

func TestDuplicateAttemptNumbersAreRejected(t *testing.T) {
	m := mustNormalize(t, fixtureAPass)
	dup := map[string]any{}
	for _, e := range m.Attempts {
		if en, ok := e.(map[string]any); ok && en["attempt"] == *m.LatestAttempt {
			for k, v := range en {
				dup[k] = v
			}
		}
	}
	m.Attempts = append(append([]any{}, m.Attempts...), dup)
	if err := ValidateCanonicalReviewManifest(m); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("validate err = %v, want duplicate-attempt rejection", err)
	}
	res := ReviewManifestResult{Manifest: m}
	if got, reason := EvaluateHarvestAdmission(res, 4, bindingOf(res)); got != HarvestRefused {
		t.Errorf("admission = %s (%s), want %s", got, reason, HarvestRefused)
	}
}

func TestEvaluateHarvestAdmission_PassWithoutAttemptIsRefused(t *testing.T) {
	m := mustNormalize(t, fixtureC)
	m.Verdict = "PASS"
	if got, _ := EvaluateHarvestAdmission(ReviewManifestResult{Manifest: m}, 1, bindingOf(ReviewManifestResult{Manifest: m})); got != HarvestRefused {
		t.Errorf("PASS with no attempt = %s, want %s", got, HarvestRefused)
	}
}

func TestQuarantineIsNeverAbsence(t *testing.T) {
	q, _ := EvaluateHarvestAdmission(ReviewManifestResult{Quarantine: &safefs.QuarantineRecord{Reason: safefs.QuarantineEmpty, Detail: "d"}}, 1, PlanBinding{})
	a, _ := EvaluateHarvestAdmission(ReviewManifestResult{Absent: true}, 1, PlanBinding{})
	if q == a {
		t.Errorf("quarantine and absence collapsed to %s", q)
	}
}

func TestReadReviewManifest(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "reviews"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel string, data []byte) {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/reviews/ok.md", readFixture(t, fixtureAPass))
	write("docs/reviews/garbage.md", []byte("\x00\xff"))
	if err := os.MkdirAll(filepath.Join(root, "docs", "reviews", "dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	if r := ReadReviewManifest(root, "docs/reviews/ok.md"); r.Quarantine != nil || r.Absent || r.Manifest.PlanID != "reconstructed-roster-one" {
		t.Errorf("ok: %+v", r)
	}
	if r := ReadReviewManifest(root, "docs/reviews/missing.md"); !r.Absent || r.Quarantine != nil {
		t.Errorf("missing: %+v", r)
	}
	for _, rel := range []string{"docs/reviews/garbage.md", "docs/reviews/dir.md", "../outside.md", "docs/../../outside.md"} {
		if r := ReadReviewManifest(root, rel); r.Quarantine == nil || r.Absent {
			t.Errorf("%s: want quarantine, got %+v", rel, r)
		}
	}
	missingRoot := filepath.Join(t.TempDir(), "missing-ws")
	if r := ReadReviewManifest(missingRoot, "docs/reviews/missing.md"); r.Quarantine == nil || r.Absent {
		t.Errorf("missing workspace root: want quarantine (not Absent), got %+v", r)
	}
}

// bindingOf returns the binding a caller that harvests exactly the manifest's
// own plan would supply.
func bindingOf(res ReviewManifestResult) PlanBinding {
	return PlanBinding{PlanID: res.Manifest.PlanID, PlanPath: res.Manifest.PlanPath}
}

func TestEvaluateHarvestAdmission_BindsManifestToPlan(t *testing.T) {
	m := mustNormalize(t, fixtureAPass)
	m.PlanPath = "docs/plans/original.md"
	res := ReviewManifestResult{Manifest: m}
	cases := []struct {
		name string
		b    PlanBinding
		want HarvestAdmission
	}{
		{"matching plan", PlanBinding{PlanID: m.PlanID, PlanPath: "docs/plans/original.md"}, HarvestAdmitted},
		{"matching plan, non-canonical path", PlanBinding{PlanID: m.PlanID, PlanPath: `docs\plans\.\original.md`}, HarvestAdmitted},
		{"copied plan, other path", PlanBinding{PlanID: m.PlanID, PlanPath: "docs/plans/copy.md"}, HarvestRefused},
		{"copied plan, other id", PlanBinding{PlanID: "other", PlanPath: "docs/plans/original.md"}, HarvestRefused},
		{"no expected id", PlanBinding{PlanPath: "docs/plans/original.md"}, HarvestRefused},
		{"no expected path while manifest declares one", PlanBinding{PlanID: m.PlanID}, HarvestRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, reason := EvaluateHarvestAdmission(res, 4, tc.b); got != tc.want {
				t.Errorf("= %s (%s), want %s", got, reason, tc.want)
			}
		})
	}
}
