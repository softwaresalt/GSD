package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	recPlanRel     = "docs/plans/demo-plan.md"
	recManifestRel = "docs/reviews/demo-plan-review.md"
	recArtifactDir = "docs/reviews/review-history"
	recArtifact1   = recArtifactDir + "/demo-plan-review-attempt-01.md"
	recArtifact2   = recArtifactDir + "/demo-plan-review-attempt-02.md"
)

const recPlanBody = `---
title: "Demo plan"
plan_id: demo
revision: 2
source_history:
  - "created"
---

# Demo plan
`

var errInjected = errors.New("injected failure")

func newRecorderWorkspace(t *testing.T, withManifest string) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"docs/plans", recArtifactDir} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeRel(t, root, recPlanRel, []byte(recPlanBody))
	if withManifest != "" {
		writeRel(t, root, recManifestRel, rebindManifest(readFixture(t, withManifest), "demo", recPlanRel))
		if res := ReadReviewManifest(root, recManifestRel); res.Quarantine == nil && !res.Absent {
			for _, e := range res.Manifest.Attempts {
				if m, ok := e.(map[string]any); ok {
					if a, _ := m["artifact"].(string); a != "" {
						if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(a))), 0o755); err != nil {
							t.Fatal(err)
						}
						writeRel(t, root, a, []byte("prior attempt artifact\n"))
					}
				}
			}
		}
	}
	return root
}

// rebindManifest points a fixture manifest at the plan under test.
func rebindManifest(data []byte, planID, planPath string) []byte {
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "plan_id:"):
			lines[i] = "plan_id: " + planID
		case strings.HasPrefix(l, "plan_path:"):
			lines[i] = "plan_path: " + planPath
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

func TestRecordReviewResult_ForeignPlanManifestIsRefused(t *testing.T) {
	for name, tc := range map[string]struct{ id, path string }{
		"foreign plan_id":   {"other", recPlanRel},
		"foreign plan_path": {"demo", "docs/plans/other-plan.md"},
	} {
		t.Run(name, func(t *testing.T) {
			root := newRecorderWorkspace(t, fixtureAFail)
			writeRel(t, root, recManifestRel, rebindManifest(readFixture(t, fixtureAFail), tc.id, tc.path))
			before := snapshotTree(t, root)
			err := RecordReviewResult(root, baseResult(2, "PASS"))
			if !errors.Is(err, ErrManifestNotRecordable) {
				t.Fatalf("err = %v, want ErrManifestNotRecordable", err)
			}
			assertSnapshotEqual(t, snapshotTree(t, root), before)
		})
	}
}

func TestRecordReviewResult_CreatesMissingReviewHistoryDir(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(recArtifactDir))); err != nil {
		t.Fatal(err)
	}
	if err := RecordReviewResult(root, baseResult(1, "FAIL")); err != nil {
		t.Fatal(err)
	}
	assertConsistent(t, root, false)
}

func writeRel(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(b)
		rel, _ := filepath.Rel(root, p)
		snap[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func assertSnapshotEqual(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s changed or vanished", k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected new file %s", k)
		}
	}
}

func baseResult(attempt int, verdict string) ReviewResult {
	art := recArtifact1
	if attempt == 2 {
		art = recArtifact2
	}
	return ReviewResult{
		PlanPath: recPlanRel, ManifestPath: recManifestRel, ArtifactPath: art,
		ArtifactBody: []byte("# Attempt body\n\nverdict " + verdict + "\n"),
		Attempt:      attempt, Verdict: verdict, PlanRevision: 2,
	}
}

// assertConsistent is the invariant the recorder exists to protect: the manifest
// never points at a missing artifact, and an artifact without a roster entry is
// only ever visible while the intent marker that names it exists.
func assertConsistent(t *testing.T, root string, intentMayExist bool) {
	t.Helper()
	res := ReadReviewManifest(root, recManifestRel)
	referenced := map[string]bool{}
	if res.Quarantine != nil {
		t.Fatalf("manifest quarantined: %s", res.Quarantine.Detail)
	}
	if !res.Absent {
		if err := ValidateCanonicalReviewManifest(res.Manifest); err != nil {
			t.Fatalf("manifest invalid: %v", err)
		}
		paths := []string{}
		if res.Manifest.LatestArtifact != "" {
			paths = append(paths, res.Manifest.LatestArtifact)
		}
		for _, e := range res.Manifest.Attempts {
			if m, ok := e.(map[string]any); ok {
				if a, _ := m["artifact"].(string); a != "" {
					paths = append(paths, a)
				}
			}
		}
		for _, p := range paths {
			referenced[p] = true
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
				t.Errorf("manifest points at missing artifact %s", p)
			}
		}
	}
	_, intentErr := os.Stat(filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel))))
	intent := intentErr == nil
	if intent && !intentMayExist {
		t.Error("intent marker left behind")
	}
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(recArtifactDir)))
	for _, e := range entries {
		rel := recArtifactDir + "/" + e.Name()
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("stray temp file %s", rel)
		}
		if !referenced[rel] && !intent {
			t.Errorf("artifact %s has no roster entry and no pending intent", rel)
		}
	}
}

func TestRecordReviewResult_FirstAttemptCreatesAllFourSurfaces(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if err := RecordReviewResult(root, baseResult(1, "FAIL")); err != nil {
		t.Fatal(err)
	}
	assertConsistent(t, root, false)
	res := ReadReviewManifest(root, recManifestRel)
	m := res.Manifest
	if m.Family != ManifestFamilyA || m.LatestAttempt == nil || *m.LatestAttempt != 1 || m.Verdict != "FAIL" ||
		m.LatestArtifact != recArtifact1 || m.PlanRevision == nil || *m.PlanRevision != 2 || len(m.Attempts) != 1 || m.PlanID != "demo" {
		t.Errorf("unexpected manifest: %+v", m)
	}
	art, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(recArtifact1)))
	if err != nil || !strings.Contains(string(art), "verdict FAIL") {
		t.Errorf("artifact: %q %v", art, err)
	}
	plan, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recPlanRel)))
	p := string(plan)
	if !strings.Contains(p, "review_manifest: "+recManifestRel) || !strings.Contains(p, recArtifact1) ||
		!strings.Contains(p, `  - "created"`) || !strings.HasSuffix(p, "# Demo plan\n") {
		t.Errorf("plan not updated as expected:\n%s", p)
	}
	if got, _ := EvaluateHarvestAdmission(res, 2, PlanBinding{PlanID: res.Manifest.PlanID, PlanPath: res.Manifest.PlanPath}); got != HarvestRefused {
		t.Errorf("FAIL attempt admitted: %s", got)
	}
}

func TestRecordReviewResult_SecondAttemptAppendsAndPreservesExtras(t *testing.T) {
	root := newRecorderWorkspace(t, fixtureAFail) // roster-two: attempt 1 FAIL, extras p0_open etc.
	r := baseResult(2, "PASS")
	if err := RecordReviewResult(root, r); err != nil {
		t.Fatal(err)
	}
	res := ReadReviewManifest(root, recManifestRel)
	m := res.Manifest
	if m.LatestAttempt == nil || *m.LatestAttempt != 2 || m.Verdict != "PASS" || len(m.Attempts) != 2 {
		t.Fatalf("unexpected: %+v", m)
	}
	if m.PlanID != "demo" {
		t.Errorf("existing plan_id overwritten: %s", m.PlanID)
	}
	for _, k := range []string{"gate_result", "p0_open", "review_terminal", "remediation_authorization", "latest_remediation_revision"} {
		if _, ok := m.Extras[k]; !ok {
			t.Errorf("extra %q lost on append", k)
		}
	}
	if got, _ := EvaluateHarvestAdmission(res, 2, PlanBinding{PlanID: res.Manifest.PlanID, PlanPath: res.Manifest.PlanPath}); got != HarvestAdmitted {
		t.Errorf("PASS at current revision not admitted: %s", got)
	}
}

func TestRecordReviewResult_FailureInjectionRollsBackEveryStep(t *testing.T) {
	for _, fixture := range []string{"", fixtureAFail} {
		attempt := 1
		if fixture != "" {
			attempt = 2
		}
		for _, step := range recordSteps {
			t.Run(fixture+"/"+step, func(t *testing.T) {
				root := newRecorderWorkspace(t, fixture)
				before := snapshotTree(t, root)
				err := recordReviewResult(root, baseResult(attempt, "PASS"), func(s string) error {
					if s == step {
						return errInjected
					}
					return nil
				})
				if !errors.Is(err, errInjected) {
					t.Fatalf("err = %v, want injected failure", err)
				}
				assertConsistent(t, root, false)
				assertSnapshotEqual(t, snapshotTree(t, root), before)
			})
		}
	}
}

func TestRecordReviewResult_CrashAtEveryStepIsRecoverable(t *testing.T) {
	for _, step := range recordSteps {
		t.Run(step, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			before := snapshotTree(t, root)
			err := recordReviewResult(root, baseResult(1, "PASS"), func(s string) error {
				if s == step {
					return errSimulatedCrash
				}
				return nil
			})
			if !errors.Is(err, errSimulatedCrash) {
				t.Fatalf("err = %v", err)
			}
			// The window itself: never a manifest pointing nowhere; orphan artifact only while marked.
			assertConsistent(t, root, true)

			outcome, rerr := RecoverReviewRecording(root, recManifestRel)
			if rerr != nil {
				t.Fatalf("recover: %v", rerr)
			}
			assertConsistent(t, root, false)

			manifestWritten := step == recordStepPlan || step == recordStepFinish
			switch {
			case step == recordStepIntent && outcome != RecoveryNothingPending,
				step != recordStepIntent && !manifestWritten && outcome != RecoveryRolledBack,
				manifestWritten && outcome != RecoveryRolledForward:
				t.Errorf("step %s: outcome %s", step, outcome)
			}
			if manifestWritten {
				plan, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recPlanRel)))
				if !strings.Contains(string(plan), recArtifact1) {
					t.Error("roll-forward did not complete the plan reference")
				}
				if res := ReadReviewManifest(root, recManifestRel); res.Manifest.LatestAttempt == nil || *res.Manifest.LatestAttempt != 1 {
					t.Error("committed attempt lost")
				}
			} else {
				assertSnapshotEqual(t, snapshotTree(t, root), before)
			}
			// Recovery is idempotent.
			if o, err := RecoverReviewRecording(root, recManifestRel); err != nil || o != RecoveryNothingPending {
				t.Errorf("second recovery = %s, %v", o, err)
			}
		})
	}
}

func TestRecordReviewResult_RefusesExistingArtifact(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	writeRel(t, root, recArtifact1, []byte("immutable original"))
	before := snapshotTree(t, root)
	if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrArtifactExists) {
		t.Fatalf("err = %v, want ErrArtifactExists", err)
	}
	assertSnapshotEqual(t, snapshotTree(t, root), before)
}

func TestRecordReviewResult_PathContainment(t *testing.T) {
	outside := t.TempDir()
	cases := map[string]func(r *ReviewResult){
		"artifact traversal": func(r *ReviewResult) { r.ArtifactPath = "../escape.md" },
		"artifact absolute":  func(r *ReviewResult) { r.ArtifactPath = filepath.Join(outside, "escape.md") },
		"manifest traversal": func(r *ReviewResult) { r.ManifestPath = "docs/../../escape.md" },
		"plan traversal":     func(r *ReviewResult) { r.PlanPath = "../plan.md" },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			before := snapshotTree(t, root)
			r := baseResult(1, "PASS")
			mut(&r)
			if err := RecordReviewResult(root, r); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
			assertSnapshotEqual(t, snapshotTree(t, root), before)
			if entries, _ := os.ReadDir(outside); len(entries) != 0 {
				t.Error("wrote outside the workspace")
			}
		})
	}
}

func TestRecordReviewResult_Preconditions(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		mutate  func(r *ReviewResult)
		want    error
	}{
		{"attempt skips ahead", "", func(r *ReviewResult) { r.Attempt = 3 }, ErrAttemptOutOfOrder},
		{"attempt repeats", fixtureAFail, func(r *ReviewResult) { r.Attempt = 1 }, ErrAttemptOutOfOrder},
		{"empty verdict", "", func(r *ReviewResult) { r.Verdict = "" }, ErrReviewResultInvalid},
		{"no artifact body", "", func(r *ReviewResult) { r.ArtifactBody = nil }, ErrReviewResultInvalid},
		{"plan revision mismatch", "", func(r *ReviewResult) { r.PlanRevision = 9 }, ErrPlanRevisionMismatch},
		{"legacy manifest not recordable", "2026-10-27-kbdb-capability-pack-migration-plan-review.md", func(r *ReviewResult) {}, ErrManifestNotRecordable},
		{"pre-review manifest accepts attempt 1", fixtureC, func(r *ReviewResult) {}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newRecorderWorkspace(t, tc.fixture)
			before := snapshotTree(t, root)
			r := baseResult(1, "PASS")
			tc.mutate(&r)
			err := RecordReviewResult(root, r)
			if tc.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				assertConsistent(t, root, false)
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			assertSnapshotEqual(t, snapshotTree(t, root), before)
		})
	}
}

func TestRecordReviewResult_QuarantinedManifestAndPendingIntentAreRefused(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	writeRel(t, root, recManifestRel, []byte("garbage: [unterminated"))
	if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrManifestNotRecordable) {
		t.Errorf("quarantined manifest: err = %v", err)
	}

	root = newRecorderWorkspace(t, "")
	writeRel(t, root, pendingIntentRel(recManifestRel), []byte("{}"))
	before := snapshotTree(t, root)
	if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrRecordingPending) {
		t.Errorf("pending intent: err = %v", err)
	}
	assertSnapshotEqual(t, snapshotTree(t, root), before)
}
