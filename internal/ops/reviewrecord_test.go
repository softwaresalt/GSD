package ops

import (
	"bufio"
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
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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

var recordSteps = []string{recordStepIntent, recordStepArtifact, recordStepManifest, recordStepPlan, recordStepFinish}

var errInjected = errors.New("injected failure")

func absOf(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

func intentAbsFor(root, manifestRel string) string { return absOf(root, pendingIntentRel(manifestRel)) }

// attemptFor is the attempt a fixture's next recording takes: 1 for a fresh
// manifest, 2 for a fixture that already holds attempt 1.
func attemptFor(fixture string) int {
	if fixture == "" {
		return 1
	}
	return 2
}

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

func TestRecordReviewResult_InPlaceUpdatesPlanAndManifestWithoutErrataFiles(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	r := baseResult(1, "FAIL")
	r.InPlace, r.ArtifactPath = true, ""
	if err := RecordReviewResult(root, r); err != nil {
		t.Fatalf("229.005-T:TestRecordReviewResult_InPlaceUpdatesPlanAndManifestWithoutErrataFiles: first pass: %v", err)
	}
	t.Chdir(root)
	reg := NewRegistry()
	if err := reg.Register(ReviewRecordResultSpec()); err != nil {
		t.Fatal(err)
	}
	out, err := reg.Invoke(context.Background(), "review", "record-result", map[string]any{
		"plan_path": recPlanRel, "manifest_path": recManifestRel, "in_place": true,
		"artifact_body": "Advisory follow-up: P2.\n", "attempt": 2, "verdict": "PASS",
		"plan_revision": 2, "dispatch_mode": "multi-agent",
	})
	if err != nil || !out.OK {
		t.Fatalf("transport in-place: %+v %v", out, err)
	}
	m := ReadReviewManifest(root, recManifestRel)
	if admission, reason := EvaluateHarvestAdmission(m, 2, PlanBinding{PlanID: "demo", PlanPath: recPlanRel}); admission != HarvestAdmitted {
		t.Fatalf("harvest: %s %s", admission, reason)
	}
	beforePlan, err := os.ReadFile(absOf(root, recPlanRel))
	if err != nil {
		t.Fatal(err)
	}
	beforeManifest, err := os.ReadFile(absOf(root, recManifestRel))
	if err != nil {
		t.Fatal(err)
	}
	third := baseResult(3, "PASS")
	third.InPlace, third.ArtifactPath = true, ""
	if err := RecordReviewResult(root, third); !errors.Is(err, ErrPlanReviewPassCapReached) {
		t.Fatalf("third pass must be refused: %v", err)
	}
	afterPlan, _ := os.ReadFile(absOf(root, recPlanRel))
	afterManifest, _ := os.ReadFile(absOf(root, recManifestRel))
	if string(beforePlan) != string(afterPlan) || string(beforeManifest) != string(afterManifest) {
		t.Fatal("refused third pass changed plan or manifest")
	}
	plan, err := os.ReadFile(absOf(root, recPlanRel))
	if err != nil || !strings.Contains(string(plan), "## Plan Review") {
		t.Fatalf("in-place plan review section missing: %v", err)
	}
	artifacts, err := filepath.Glob(absOf(root, recArtifactDir) + "/*-attempt-*.md")
	if err != nil || len(artifacts) != 0 {
		t.Fatalf("in-place recording created errata files: %v %v", artifacts, err)
	}
}

func TestValidatePlanReviewPassBudget_CapsAtTwoPasses(t *testing.T) {
	if err := ValidatePlanReviewPassBudget(nil, "FAIL"); err != nil {
		t.Fatalf("229.005-T:TestValidatePlanReviewPassBudget_CapsAtTwoPasses: first pass: %v", err)
	}
	one, two := 1, 2
	if err := ValidatePlanReviewPassBudget(&CanonicalReviewManifest{LatestAttempt: &one}, "PASS"); err != nil {
		t.Fatalf("second pass must allow PASS: %v", err)
	}
	if err := ValidatePlanReviewPassBudget(&CanonicalReviewManifest{LatestAttempt: &one}, "FAIL"); err != nil {
		t.Fatalf("second pass must allow FAIL so Pass 2 findings are recorded before escalation: %v", err)
	}
	if err := ValidatePlanReviewPassBudget(&CanonicalReviewManifest{LatestAttempt: &two}, "PASS"); !errors.Is(err, ErrPlanReviewPassCapReached) {
		t.Fatalf("third pass must fail: %v", err)
	}
	if err := ValidatePlanReviewPassBudget(&CanonicalReviewManifest{LatestAttempt: &two}, "FAIL"); !errors.Is(err, ErrPlanReviewPassCapReached) {
		t.Fatalf("third pass FAIL must also fail: %v", err)
	}

	// End-to-end FAIL -> FAIL in-place recording succeeds on Pass 2 and refuses Pass 3.
	root := newRecorderWorkspace(t, "")
	r1 := baseResult(1, "FAIL")
	r1.InPlace, r1.ArtifactPath = true, ""
	if err := RecordReviewResult(root, r1); err != nil {
		t.Fatalf("Pass 1 FAIL recording failed: %v", err)
	}
	r2 := baseResult(2, "FAIL")
	r2.InPlace, r2.ArtifactPath = true, ""
	if err := RecordReviewResult(root, r2); err != nil {
		t.Fatalf("Pass 2 FAIL recording must succeed: %v", err)
	}
	r3 := baseResult(3, "PASS")
	r3.InPlace, r3.ArtifactPath = true, ""
	if err := RecordReviewResult(root, r3); !errors.Is(err, ErrPlanReviewPassCapReached) {
		t.Fatalf("Pass 3 recording must be refused with ErrPlanReviewPassCapReached, got: %v", err)
	}
}

func TestRecordReviewResult_CASBackoffRecoversFromTransientLock(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	lock, err := acquireSharedFileLock(absOf(root, recManifestRel))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		time.Sleep(250 * time.Millisecond)
		_ = lock.release()
		close(done)
	}()
	defer func() { <-done }()
	r := baseResult(1, "FAIL")
	r.InPlace, r.ArtifactPath = true, ""
	if err := RecordReviewResult(root, r); err != nil {
		t.Fatalf("229.005-T:TestRecordReviewResult_CASBackoffRecoversFromTransientLock: %v", err)
	}
}

func TestInPlaceReviewRecoveryPreservesTransaction(t *testing.T) {
	for _, mode := range []string{"plan-only", "manifest-only", "both", "foreign-plan"} {
		t.Run(mode, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			oldPlan, err := CaptureFilePreState(root, recPlanRel)
			if err != nil {
				t.Fatal(err)
			}
			oldManifest, err := CaptureFilePreState(root, recManifestRel)
			if err != nil {
				t.Fatal(err)
			}
			r := baseResult(1, "PASS")
			r.InPlace, r.ArtifactPath = true, ""
			planNew, manifestNew, err := prepareInPlaceRecording(recPlanRel, recManifestRel, oldPlan, oldManifest, r)
			if err != nil {
				t.Fatal(err)
			}
			intent := reviewIntent{Version: 2, Manifest: recManifestRel, Plan: recPlanRel, Attempt: 1,
				PlanOldSHA256: oldPlan.SHA256Hex, PlanOld: oldPlan.RawBytes, PlanNew: planNew,
				ManifestOld: oldManifest.RawBytes, ManifestNew: manifestNew, ManifestExists: oldManifest.Exists,
				PlanMode: oldPlan.Mode, ManifestMode: oldManifest.Mode}
			raw, err := json.Marshal(intent)
			if err != nil {
				t.Fatal(err)
			}
			writeRel(t, root, pendingIntentRel(recManifestRel), raw)
			if mode == "plan-only" || mode == "both" {
				writeRel(t, root, recPlanRel, planNew)
			}
			if mode == "manifest-only" || mode == "both" {
				writeRel(t, root, recManifestRel, manifestNew)
			}
			if mode == "foreign-plan" {
				writeRel(t, root, recPlanRel, []byte("foreign edit\n"))
			}
			outcome, err := RecoverReviewRecording(root, recManifestRel)
			if mode == "foreign-plan" {
				if err == nil {
					t.Fatal("foreign edit must block recovery")
				}
				if _, err := os.Stat(intentAbsFor(root, recManifestRel)); err != nil {
					t.Fatalf("intent must remain: %v", err)
				}
				return
			}
			want := RecoveryRolledForward
			if mode == "plan-only" {
				want = RecoveryRolledBack
			}
			if err != nil || outcome != want {
				t.Fatalf("recover %s: %s %v", mode, outcome, err)
			}
			got, err := os.ReadFile(absOf(root, recPlanRel))
			expected := planNew
			if want == RecoveryRolledBack {
				expected = oldPlan.RawBytes
			}
			if err != nil || string(got) != string(expected) {
				t.Fatalf("recovered plan differs: %v", err)
			}
		})
	}
	// Also verify CRLF checkout plan recovery works when CAS writer normalizes to LF.
	t.Run("crlf-checkout-manifest-only", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		crlfPlan := strings.ReplaceAll(recPlanBody, "\n", "\r\n")
		writeRel(t, root, recPlanRel, []byte(crlfPlan))
		oldPlan, err := CaptureFilePreState(root, recPlanRel)
		if err != nil {
			t.Fatal(err)
		}
		oldManifest, err := CaptureFilePreState(root, recManifestRel)
		if err != nil {
			t.Fatal(err)
		}
		r := baseResult(1, "PASS")
		r.InPlace, r.ArtifactPath = true, ""
		planNew, manifestNew, err := prepareInPlaceRecording(recPlanRel, recManifestRel, oldPlan, oldManifest, r)
		if err != nil {
			t.Fatal(err)
		}
		intent := reviewIntent{Version: 2, Manifest: recManifestRel, Plan: recPlanRel, Attempt: 1,
			PlanOldSHA256: oldPlan.SHA256Hex, PlanOld: oldPlan.RawBytes, PlanNew: planNew,
			ManifestOld: oldManifest.RawBytes, ManifestNew: manifestNew, ManifestExists: oldManifest.Exists,
			PlanMode: oldPlan.Mode, ManifestMode: oldManifest.Mode}
		raw, err := json.Marshal(intent)
		if err != nil {
			t.Fatal(err)
		}
		writeRel(t, root, pendingIntentRel(recManifestRel), raw)
		if err := AtomicWriteNormalizedText(absOf(root, recManifestRel), manifestNew, 0o644); err != nil {
			t.Fatal(err)
		}
		outcome, err := RecoverReviewRecording(root, recManifestRel)
		if err != nil || outcome != RecoveryRolledForward {
			t.Fatalf("crlf checkout recovery failed: outcome=%s err=%v", outcome, err)
		}
	})
}

func TestInPlaceReviewAdvisoryAndVolatileContent(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	r := baseResult(1, "ADVISORY")
	r.InPlace, r.ArtifactPath = true, ""
	r.RosterExtras = map[string]any{"p0_open": 0, "p1_open": 0}
	if err := RecordReviewResult(root, r); err != nil {
		t.Fatal(err)
	}
	res := ReadReviewManifest(root, recManifestRel)
	if admission, reason := EvaluateHarvestAdmission(res, 2, PlanBinding{PlanID: "demo", PlanPath: recPlanRel}); admission != HarvestAdmitted {
		t.Fatalf("advisory with no blockers must be PASS: %s %s", admission, reason)
	}
	for _, body := range []string{"Current commit: {{COMMIT_SHA}}\n", "Current commit: abcdef123456\n"} {
		root = newRecorderWorkspace(t, "")
		r.ArtifactBody = []byte(body)
		if err := RecordReviewResult(root, r); !errors.Is(err, ErrReviewResultInvalid) {
			t.Fatalf("volatile self-reference must be refused: %v", err)
		}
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
		attempt := attemptFor(fixture)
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

const lockTestTimeout = 30 * time.Second

func lockAbsFor(root, manifestRel string) string {
	return filepath.Join(root, filepath.FromSlash(manifestLockRel(manifestRel)))
}

func readIfExists(t *testing.T, p string) ([]byte, bool) {
	t.Helper()
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return b, true
}

func assertNoLockFile(t *testing.T, root, manifestRel string) {
	t.Helper()
	if _, err := os.Lstat(lockAbsFor(root, manifestRel)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lock file %s left behind: %v", manifestLockRel(manifestRel), err)
	}
}

// pausedRecorder runs recordReviewResult in a goroutine that blocks inside its
// hook at pauseAt, i.e. while holding the per-manifest lock.
type pausedRecorder struct {
	reached chan struct{}
	proceed chan struct{}
	once    sync.Once
	done    chan error
	exited  chan struct{}
}

func startPausedRecorder(t *testing.T, root string, r ReviewResult, pauseAt string) *pausedRecorder {
	t.Helper()
	pr := &pausedRecorder{reached: make(chan struct{}), proceed: make(chan struct{}), done: make(chan error, 1), exited: make(chan struct{})}
	t.Cleanup(func() {
		pr.resume()
		select {
		case <-pr.exited:
		case <-time.After(lockTestTimeout):
			t.Error("paused recorder goroutine did not exit during cleanup")
		}
	})
	go func() {
		defer close(pr.exited)
		pr.done <- recordReviewResult(root, r, func(step string) error {
			if step == pauseAt {
				close(pr.reached)
				select {
				case <-pr.proceed:
				case <-time.After(lockTestTimeout):
				}
			}
			return nil
		})
	}()
	select {
	case <-pr.reached:
	case err := <-pr.done:
		t.Fatalf("recorder finished before reaching step %q: %v", pauseAt, err)
	case <-time.After(lockTestTimeout):
		t.Fatalf("recorder never reached step %q", pauseAt)
	}
	return pr
}

func (pr *pausedRecorder) resume() { pr.once.Do(func() { close(pr.proceed) }) }

func (pr *pausedRecorder) finish(t *testing.T) error {
	t.Helper()
	pr.resume()
	select {
	case err := <-pr.done:
		return err
	case <-time.After(lockTestTimeout):
		t.Fatal("paused recorder did not finish after resume")
		return nil
	}
}

func TestRecordReviewResult_ConcurrentRecorderIsRejectedBeforeValidation(t *testing.T) {
	root := newRecorderWorkspace(t, fixtureAFail)
	pr := startPausedRecorder(t, root, baseResult(2, "PASS"), recordStepIntent)

	intentAbs := filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))
	manifestBefore, _ := readIfExists(t, filepath.Join(root, filepath.FromSlash(recManifestRel)))
	// The contender is deliberately invalid (no verdict): it must be rejected
	// as active, proving the lock is taken before request validation.
	invalid := baseResult(2, "")
	if err := RecordReviewResult(root, invalid); !errors.Is(err, ErrRecordingActive) || errors.Is(err, ErrReviewResultInvalid) {
		t.Fatalf("second recorder err = %v, want ErrRecordingActive (not a validation error)", err)
	}
	if _, ok := readIfExists(t, intentAbs); ok {
		t.Error("rejected recorder wrote an intent marker")
	}
	if _, ok := readIfExists(t, filepath.Join(root, filepath.FromSlash(recArtifact2))); ok {
		t.Error("rejected recorder wrote an artifact")
	}
	if got, _ := readIfExists(t, filepath.Join(root, filepath.FromSlash(recManifestRel))); string(got) != string(manifestBefore) {
		t.Error("rejected recorder changed the manifest")
	}

	if err := pr.finish(t); err != nil {
		t.Fatalf("paused recorder: %v", err)
	}
	assertConsistent(t, root, false)
	assertNoLockFile(t, root, recManifestRel)
	res := ReadReviewManifest(root, recManifestRel)
	if res.Manifest.Verdict != "PASS" || res.Manifest.LatestAttempt == nil || *res.Manifest.LatestAttempt != 2 {
		t.Errorf("first recorder's result was overwritten: %+v", res.Manifest)
	}
}

func TestRecoverReviewRecording_RefusesWhileRecorderIsActive(t *testing.T) {
	for _, pauseAt := range []string{recordStepArtifact, recordStepManifest} {
		t.Run(pauseAt, func(t *testing.T) {
			root := newRecorderWorkspace(t, fixtureAFail)
			pr := startPausedRecorder(t, root, baseResult(2, "PASS"), pauseAt)

			intentAbs := filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))
			artifactAbs := filepath.Join(root, filepath.FromSlash(recArtifact2))
			intentBefore, intentOK := readIfExists(t, intentAbs)
			artifactBefore, artifactOK := readIfExists(t, artifactAbs)
			if !intentOK {
				t.Fatal("paused recorder has no intent marker")
			}
			if artifactOK != (pauseAt == recordStepManifest) {
				t.Fatalf("artifact present = %v at step %s", artifactOK, pauseAt)
			}

			outcome, err := RecoverReviewRecording(root, recManifestRel)
			if !errors.Is(err, ErrRecordingActive) || outcome != "" {
				t.Fatalf("recover = %q, %v; want ErrRecordingActive", outcome, err)
			}
			intentAfter, ok := readIfExists(t, intentAbs)
			if !ok || string(intentAfter) != string(intentBefore) {
				t.Error("recover touched the active recorder's intent marker")
			}
			artifactAfter, ok := readIfExists(t, artifactAbs)
			if ok != artifactOK || string(artifactAfter) != string(artifactBefore) {
				t.Error("recover touched the active recorder's in-flight artifact")
			}

			if err := pr.finish(t); err != nil {
				t.Fatalf("paused recorder: %v", err)
			}
			assertConsistent(t, root, false)
			assertNoLockFile(t, root, recManifestRel)
			if o, err := RecoverReviewRecording(root, recManifestRel); err != nil || o != RecoveryNothingPending {
				t.Errorf("post-commit recovery = %s, %v", o, err)
			}
		})
	}
}

func TestReviewRecording_AliasAndTargetShareOneLock(t *testing.T) {
	const aliasRel = "docs/reviews/alias.md"
	t.Run("holder-target-contender-alias", func(t *testing.T) {
		root := newRecorderWorkspace(t, fixtureAFail)
		if err := os.Symlink(filepath.Base(recManifestRel), filepath.Join(root, filepath.FromSlash(aliasRel))); err != nil {
			t.Skipf("symlink creation not permitted on this host: %v", err)
		}
		holder := baseResult(2, "PASS")
		holder.ManifestPath = recManifestRel
		pr := startPausedRecorder(t, root, holder, recordStepManifest)

		intentAbs := filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))
		artifactAbs := filepath.Join(root, filepath.FromSlash(recArtifact2))
		intentBefore, _ := readIfExists(t, intentAbs)
		artifactBefore, _ := readIfExists(t, artifactAbs)

		if _, err := RecoverReviewRecording(root, aliasRel); !errors.Is(err, ErrRecordingActive) {
			t.Errorf("recover via %s: err = %v, want ErrRecordingActive", aliasRel, err)
		}
		rival := baseResult(2, "FAIL")
		rival.ManifestPath = aliasRel
		if err := RecordReviewResult(root, rival); !errors.Is(err, ErrRecordingActive) {
			t.Errorf("record via %s: err = %v, want ErrRecordingActive", aliasRel, err)
		}
		if got, ok := readIfExists(t, intentAbs); !ok || string(got) != string(intentBefore) {
			t.Error("contender deleted or changed the active writer's intent marker")
		}
		if got, ok := readIfExists(t, artifactAbs); !ok || string(got) != string(artifactBefore) {
			t.Error("contender deleted or changed the active writer's in-flight artifact")
		}
		if _, err := os.Lstat(filepath.Join(root, "docs", "reviews", ".alias.md.review.lock")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a lock keyed on the alias name was created: %v", err)
		}

		if err := pr.finish(t); err != nil {
			t.Fatalf("paused recorder: %v", err)
		}
		assertConsistent(t, root, false)
		assertNoLockFile(t, root, recManifestRel)
	})
	t.Run("holder-alias-rejected-by-no-follow-surface-read", func(t *testing.T) {
		root := newRecorderWorkspace(t, fixtureAFail)
		if err := os.Symlink(filepath.Base(recManifestRel), filepath.Join(root, filepath.FromSlash(aliasRel))); err != nil {
			t.Skipf("symlink creation not permitted on this host: %v", err)
		}
		holder := baseResult(2, "PASS")
		holder.ManifestPath = aliasRel
		if err := RecordReviewResult(root, holder); err == nil || (!errors.Is(err, ErrPathEscape) && !errors.Is(err, ErrManifestNotRecordable)) || !strings.Contains(err.Error(), ErrPathEscape.Error()) {
			t.Fatalf("symlinked manifest RecordReviewResult = %v, want ErrPathEscape/ErrManifestNotRecordable", err)
		}
		assertNoLockFile(t, root, recManifestRel)
	})
}

// TestHelperHoldReviewRecording is the child half of the killed-subprocess
// test: it records a review and parks inside the lock window until killed or
// until its stdin reaches EOF (the parent died), so it can never outlive the
// parent for long.
func TestHelperHoldReviewRecording(t *testing.T) {
	root := os.Getenv("GSD_REVIEW_LOCK_HELPER_ROOT")
	if root == "" {
		t.Skip("helper process for TestRecoverReviewRecording_AfterKilledRecorderProcess")
	}
	err := recordReviewResult(root, baseResult(1, "PASS"), func(step string) error {
		if step == recordStepArtifact {
			fmt.Println("READY")
			eof := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, os.Stdin)
				close(eof)
			}()
			select {
			case <-eof:
			case <-time.After(2 * time.Minute):
			}
			os.Exit(3)
		}
		return nil
	})
	t.Fatalf("helper recorder was never killed: %v", err)
}

func TestRecoverReviewRecording_AfterKilledRecorderProcess(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperHoldReviewRecording$")
	cmd.Env = append(os.Environ(), "GSD_REVIEW_LOCK_HELPER_ROOT="+root)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close() // EOF lets an orphaned helper exit on its own
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	ready := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if sc.Text() == "READY" {
				ready <- true
				return
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("helper process exited before signalling readiness")
		}
	case <-time.After(lockTestTimeout):
		t.Fatal("helper process never signalled readiness")
	}

	intentAbs := filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))
	if _, ok := readIfExists(t, intentAbs); !ok {
		t.Fatal("helper did not leave an intent marker")
	}
	if _, err := RecoverReviewRecording(root, recManifestRel); !errors.Is(err, ErrRecordingActive) {
		t.Fatalf("recover while the child is alive: err = %v, want ErrRecordingActive", err)
	}
	if _, ok := readIfExists(t, intentAbs); !ok {
		t.Fatal("recover removed the live child's intent marker")
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	if _, err := os.Lstat(lockAbsFor(root, recManifestRel)); err != nil {
		t.Fatalf("killed child should leave its lock file behind (no deferred release ran): %v", err)
	}
	outcome, err := RecoverReviewRecording(root, recManifestRel)
	if err != nil || outcome != RecoveryRolledBack {
		t.Fatalf("recover after kill = %s, %v", outcome, err)
	}
	assertConsistent(t, root, false)
	if err := RecordReviewResult(root, baseResult(1, "PASS")); err != nil {
		t.Fatalf("record after recovery: %v", err)
	}
	assertConsistent(t, root, false)
	assertNoLockFile(t, root, recManifestRel)
}

type lockAttempt struct {
	release func()
	err     error
}

func TestAcquireManifestLock_TwoReclaimersNeverBothHoldIt(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	crashed := recordReviewResult(root, baseResult(1, "PASS"), func(s string) error {
		if s == recordStepArtifact {
			return errSimulatedCrash
		}
		return nil
	})
	if !errors.Is(crashed, errSimulatedCrash) {
		t.Fatalf("setup crash: %v", crashed)
	}
	lockAbs := lockAbsFor(root, recManifestRel)

	for i := 0; i < 25; i++ {
		// The surviving, unheld lock file an abrupt crash leaves behind.
		if err := os.WriteFile(lockAbs, []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		results := make(chan lockAttempt, 2)
		for j := 0; j < 2; j++ {
			go func() {
				<-start
				rel, err := acquireManifestLock(root, recManifestRel)
				results <- lockAttempt{rel, err}
			}()
		}
		close(start)

		var winners, losers int
		var held []func()
		var unexpected error
		for j := 0; j < 2; j++ {
			select {
			case a := <-results:
				switch {
				case a.err == nil:
					winners++
					held = append(held, a.release)
				case errors.Is(a.err, ErrRecordingActive):
					losers++
				default:
					unexpected = a.err
				}
			case <-time.After(lockTestTimeout):
				pending := 2 - j
				go func() {
					for k := 0; k < pending; k++ {
						if a := <-results; a.release != nil {
							a.release()
						}
					}
				}()
				for _, rel := range held {
					rel()
				}
				t.Fatalf("iteration %d: reclaimer did not return", i)
			}
		}
		// Both attempts have returned while the winner still holds the lock.
		for _, rel := range held {
			rel()
		}
		if unexpected != nil {
			t.Fatalf("iteration %d: unexpected error %v", i, unexpected)
		}
		if winners != 1 || losers != 1 {
			t.Fatalf("iteration %d: winners=%d losers=%d, want exactly one of each", i, winners, losers)
		}
	}

	if o, err := RecoverReviewRecording(root, recManifestRel); err != nil || o != RecoveryRolledBack {
		t.Fatalf("recovery after the race = %s, %v", o, err)
	}
	assertConsistent(t, root, false)
}

func TestRecoverReviewRecording_ConcurrentReclaimersRecoverOnce(t *testing.T) {
	for i := 0; i < 20; i++ {
		root := newRecorderWorkspace(t, "")
		_ = recordReviewResult(root, baseResult(1, "PASS"), func(s string) error {
			if s == recordStepArtifact {
				return errSimulatedCrash
			}
			return nil
		})
		start := make(chan struct{})
		type outcome struct {
			o   RecoveryOutcome
			err error
		}
		results := make(chan outcome, 2)
		for j := 0; j < 2; j++ {
			go func() {
				<-start
				o, err := RecoverReviewRecording(root, recManifestRel)
				results <- outcome{o, err}
			}()
		}
		close(start)
		rolledBack := 0
		for j := 0; j < 2; j++ {
			select {
			case r := <-results:
				switch {
				case r.err == nil && r.o == RecoveryRolledBack:
					rolledBack++
				case r.err == nil && r.o == RecoveryNothingPending:
				case errors.Is(r.err, ErrRecordingActive):
				default:
					t.Fatalf("iteration %d: unexpected recovery result %q, %v", i, r.o, r.err)
				}
			case <-time.After(lockTestTimeout):
				t.Fatalf("iteration %d: reclaimer did not return", i)
			}
		}
		if rolledBack != 1 {
			t.Fatalf("iteration %d: %d reclaimers rolled back, want exactly 1", i, rolledBack)
		}
		assertConsistent(t, root, false)
		assertNoLockFile(t, root, recManifestRel)
	}
}

func TestReviewRecording_SymlinkedLockLeafIsRejectedAndTargetUntouched(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	const targetRel = "docs/reviews/lock-target.txt"
	targetAbs := filepath.Join(root, filepath.FromSlash(targetRel))
	content := []byte("precious\n")
	if err := os.WriteFile(targetAbs, content, 0o644); err != nil {
		t.Fatal(err)
	}
	lockAbs := lockAbsFor(root, recManifestRel)
	if err := os.Symlink(filepath.Base(targetRel), lockAbs); err != nil {
		t.Skipf("symlink creation not permitted on this host: %v", err)
	}

	check := func(label string, err error) {
		t.Helper()
		if !errors.Is(err, ErrPathEscape) {
			t.Errorf("%s: err = %v, want ErrPathEscape", label, err)
		}
		if got, rerr := os.ReadFile(targetAbs); rerr != nil || string(got) != string(content) {
			t.Errorf("%s: symlink target changed or vanished: %q, %v", label, got, rerr)
		}
		if info, lerr := os.Lstat(lockAbs); lerr != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s: lock-leaf symlink was removed or replaced: %v", label, lerr)
		}
		if _, ok := readIfExists(t, filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))); ok {
			t.Errorf("%s: wrote an intent marker", label)
		}
	}
	check("record", RecordReviewResult(root, baseResult(1, "PASS")))
	_, err := RecoverReviewRecording(root, recManifestRel)
	check("recover", err)
}

func TestReviewRecording_HardLinkedLockLeafIsRejectedAndTargetUntouched(t *testing.T) {
	for name, outside := range map[string]bool{"inside workspace": false, "outside workspace": true} {
		t.Run(name, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			targetAbs := filepath.Join(root, "docs", "reviews", "lock-target.txt")
			if outside {
				targetAbs = filepath.Join(t.TempDir(), "lock-target.txt")
			}
			content := []byte("precious\n")
			if err := os.WriteFile(targetAbs, content, 0o644); err != nil {
				t.Fatal(err)
			}
			lockAbs := lockAbsFor(root, recManifestRel)
			if err := os.Link(targetAbs, lockAbs); err != nil {
				t.Skipf("hard link creation not permitted on this host: %v", err)
			}

			check := func(label string, err error) {
				t.Helper()
				if !errors.Is(err, ErrPathEscape) {
					t.Errorf("%s: err = %v, want ErrPathEscape", label, err)
				}
				if got, rerr := os.ReadFile(targetAbs); rerr != nil || string(got) != string(content) {
					t.Errorf("%s: hard-link target changed or vanished: %q, %v", label, got, rerr)
				}
				// A release that unlinked the leaf would have dropped the link count.
				leaf, lerr := os.Lstat(lockAbs)
				target, terr := os.Lstat(targetAbs)
				if lerr != nil || terr != nil || !os.SameFile(leaf, target) {
					t.Errorf("%s: planted hard link was removed or replaced: %v, %v", label, lerr, terr)
				}
				if _, ok := readIfExists(t, filepath.Join(root, filepath.FromSlash(pendingIntentRel(recManifestRel)))); ok {
					t.Errorf("%s: wrote an intent marker", label)
				}
			}
			check("record", RecordReviewResult(root, baseResult(1, "PASS")))
			_, err := RecoverReviewRecording(root, recManifestRel)
			check("recover", err)
		})
	}
}

func TestRecoverReviewRecording_SymlinkedIntentMarkerIsRejectedAndTargetUntouched(t *testing.T) {
	for _, targetRel := range []string{"docs/plans/other.md", "docs/plans/.hidden", "docs/reviews/notes.md"} {
		t.Run(targetRel, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			targetAbs := absOf(root, targetRel)
			content := []byte("precious\n")
			writeRel(t, root, targetRel, content)
			markerAbs := intentAbsFor(root, recManifestRel)
			linkTo, err := filepath.Rel(filepath.Dir(markerAbs), targetAbs)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(linkTo, markerAbs); err != nil {
				t.Skipf("symlink creation not permitted on this host: %v", err)
			}

			outcome, rerr := RecoverReviewRecording(root, recManifestRel)
			if !errors.Is(rerr, ErrPathEscape) || outcome != "" {
				t.Errorf("recover = %q, %v; want ErrPathEscape", outcome, rerr)
			}
			if got, err := os.ReadFile(targetAbs); err != nil || string(got) != string(content) {
				t.Errorf("symlink target changed or vanished: %q, %v", got, err)
			}
			if info, err := os.Lstat(markerAbs); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("planted marker symlink was removed or replaced: %v", err)
			}
			if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrRecordingPending) {
				t.Errorf("record err = %v, want ErrRecordingPending", err)
			}
			if got, err := os.ReadFile(targetAbs); err != nil || string(got) != string(content) {
				t.Errorf("record: symlink target changed or vanished: %q, %v", got, err)
			}
		})
	}
}

func TestRecoverReviewRecording_SymlinkedCaseVariantMarkerIsRejectedAndTargetUntouched(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews")) {
		t.Skip("case-insensitive filesystem: the exact-name lookup already finds the variant")
	}
	writeRel(t, root, recManifestRel, []byte("x"))
	if err := os.Symlink(filepath.Base(recManifestRel), absOf(root, recUpperManifestRel)); err != nil {
		t.Skipf("symlink creation not permitted on this host: %v", err)
	}
	const targetRel = "docs/plans/other.md"
	content := []byte("precious\n")
	writeRel(t, root, targetRel, content)
	markerAbs := intentAbsFor(root, recUpperManifestRel)
	if err := os.Symlink("../plans/other.md", markerAbs); err != nil {
		t.Skipf("symlink creation not permitted on this host: %v", err)
	}

	if _, err := RecoverReviewRecording(root, recManifestRel); !errors.Is(err, ErrPathEscape) {
		t.Errorf("recover err = %v, want ErrPathEscape", err)
	}
	if got, err := os.ReadFile(absOf(root, targetRel)); err != nil || string(got) != string(content) {
		t.Errorf("symlink target changed or vanished: %q, %v", got, err)
	}
	if info, err := os.Lstat(markerAbs); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("planted marker symlink was removed or replaced: %v", err)
	}
}

func TestManifestLockRel_CaseFoldsBasenameButIntentMarkerPreservesCase(t *testing.T) {
	const mixed = "docs/reviews/Demo-Plan-Review.md"
	if got, want := manifestLockRel(mixed), "docs/reviews/.demo-plan-review.md.review.lock"; got != want {
		t.Errorf("manifestLockRel = %q, want %q", got, want)
	}
	if manifestLockRel(mixed) != manifestLockRel(recManifestRel) {
		t.Error("case variants of one manifest must share a lock name")
	}
	if got, want := pendingIntentRel(mixed), "docs/reviews/.Demo-Plan-Review.md.review-pending.json"; got != want {
		t.Errorf("pendingIntentRel = %q, want %q", got, want)
	}
	if got, want := manifestLockRel("docs/Reviews/Demo.md"), "docs/Reviews/.demo.md.review.lock"; got != want {
		t.Errorf("manifestLockRel must keep the directory case: %q, want %q", got, want)
	}
}

const recUpperManifestRel = "docs/reviews/Demo-Plan-Review.md"

func filesystemIsCaseInsensitive(t *testing.T, dir string) bool {
	t.Helper()
	probe := filepath.Join(dir, "CaseProbe.tmp")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(probe) }()
	_, err := os.Lstat(filepath.Join(dir, "caseprobe.tmp"))
	return err == nil
}

func TestManifestPathsAlias(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if !manifestPathsAlias(realRoot, recManifestRel, recManifestRel) {
		t.Error("identical paths must alias")
	}
	if manifestPathsAlias(realRoot, "docs/reviews/a.md", "docs/reviews/b.md") {
		t.Error("differently named paths must not alias")
	}
	if manifestPathsAlias(realRoot, recUpperManifestRel, recManifestRel) {
		t.Error("case variants must not alias when neither exists")
	}
	writeRel(t, root, recUpperManifestRel, []byte("x"))
	insensitive := filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews"))
	if got := manifestPathsAlias(realRoot, recUpperManifestRel, recManifestRel); got != insensitive {
		t.Errorf("one existing case variant: alias = %v, want %v (case-insensitive fs = %v)", got, insensitive, insensitive)
	}
	if !insensitive {
		writeRel(t, root, recManifestRel, []byte("y"))
		if manifestPathsAlias(realRoot, recUpperManifestRel, recManifestRel) {
			t.Error("distinct files on a case-sensitive filesystem must not alias")
		}
	}
}

func TestFindPendingIntentForManifest(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	exact := filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(recManifestRel)))
	got, err := findPendingIntentForManifest(realRoot, recManifestRel)
	if err != nil || got != exact {
		t.Fatalf("no marker: got %q, %v; want the exact marker path %q", got, err, exact)
	}

	writeRel(t, root, pendingIntentRel(recUpperManifestRel), []byte("{}"))
	writeRel(t, root, recUpperManifestRel, []byte("x"))
	got, err = findPendingIntentForManifest(realRoot, recManifestRel)
	if err != nil {
		t.Fatal(err)
	}
	if filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews")) {
		a, aerr := os.Stat(got)
		b, berr := os.Stat(filepath.Join(root, filepath.FromSlash(pendingIntentRel(recUpperManifestRel))))
		if aerr != nil || berr != nil || !os.SameFile(a, b) {
			t.Errorf("aliased variant marker not found: %q, %v, %v", got, aerr, berr)
		}
	} else if got != exact {
		t.Errorf("distinct manifests must keep distinct markers: got %q, want %q", got, exact)
	}
}

func TestFindPendingIntentForManifest_MatchesVariantMarkerWhenSameFileProvesAlias(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews")) {
		t.Skip("case-insensitive filesystem: the exact-name lookup already finds the variant")
	}
	writeRel(t, root, recUpperManifestRel, []byte("x"))
	if err := os.Symlink(filepath.Base(recUpperManifestRel), filepath.Join(root, filepath.FromSlash(recManifestRel))); err != nil {
		t.Skipf("symlink creation not permitted on this host: %v", err)
	}
	writeRel(t, root, pendingIntentRel(recUpperManifestRel), []byte("{}"))
	got, err := findPendingIntentForManifest(realRoot, recManifestRel)
	want := filepath.Join(realRoot, filepath.FromSlash(pendingIntentRel(recUpperManifestRel)))
	if err != nil || got != want {
		t.Errorf("got %q, %v; want the SameFile-proven variant marker %q", got, err, want)
	}
}

func TestRecoverReviewRecording_CaseVariantManifestsOnCaseSensitiveFS(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews")) {
		t.Skip("case-insensitive filesystem cannot hold two case-variant manifests; see the aliased-recovery test")
	}
	r := baseResult(1, "PASS")
	r.ManifestPath = recUpperManifestRel
	err := recordReviewResult(root, r, atStep(recordStepPlan, func() error { return errSimulatedCrash }))
	if !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("err = %v", err)
	}
	upperIntent := filepath.Join(root, filepath.FromSlash(pendingIntentRel(recUpperManifestRel)))
	if _, ok := readIfExists(t, upperIntent); !ok {
		t.Fatal("crashed recorder left no intent marker")
	}
	before := snapshotTree(t, root)

	outcome, rerr := RecoverReviewRecording(root, recManifestRel)
	if rerr != nil || outcome != RecoveryNothingPending {
		t.Fatalf("recover lower-case manifest = %s, %v; want %s", outcome, rerr, RecoveryNothingPending)
	}
	assertSnapshotEqual(t, snapshotTree(t, root), before)

	if outcome, rerr = RecoverReviewRecording(root, recUpperManifestRel); rerr != nil || outcome != RecoveryRolledForward {
		t.Fatalf("recover original manifest = %s, %v; want %s", outcome, rerr, RecoveryRolledForward)
	}
}

func TestRecoverReviewRecording_CaseVariantSpellingSharesIntentOnCaseInsensitiveFS(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if !filesystemIsCaseInsensitive(t, filepath.Join(root, "docs", "reviews")) {
		t.Skip("case-sensitive filesystem: case variants are distinct manifests")
	}
	r := baseResult(1, "PASS")
	r.ManifestPath = recUpperManifestRel
	err := recordReviewResult(root, r, atStep(recordStepPlan, func() error { return errSimulatedCrash }))
	if !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("err = %v", err)
	}
	if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrRecordingPending) {
		t.Errorf("case-variant recorder err = %v, want ErrRecordingPending", err)
	}
	outcome, rerr := RecoverReviewRecording(root, recManifestRel)
	if rerr != nil || outcome != RecoveryRolledForward {
		t.Fatalf("recover via case variant = %s, %v; want %s", outcome, rerr, RecoveryRolledForward)
	}
	if intentExistsAt(root, recUpperManifestRel) {
		t.Error("intent marker left behind")
	}
	plan, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recPlanRel)))
	if !strings.Contains(string(plan), recArtifact1) {
		t.Error("roll-forward did not complete the plan reference")
	}
}

func TestUpsertReviewSectionFenced(t *testing.T) {
	const marker = "234.011-T:TestUpsertReviewSectionFenced"
	body := strings.Join([]string{
		"# Plan",
		"",
		"```markdown",
		"## Plan Review",
		"",
		"Inside backtick fence.",
		"```",
		"",
		"~~~markdown",
		"## Plan Review",
		"",
		"Inside tilde fence.",
		"~~~",
		"",
		"## Plan Review",
		"",
		"Old verdict.",
		"",
	}, "\n")

	got := UpsertReviewSectionFenced(body, "Plan Review", "New verdict.")
	if !strings.Contains(got, "Inside backtick fence.") || !strings.Contains(got, "Inside tilde fence.") {
		t.Fatalf("%s: UpsertReviewSectionFenced disturbed fenced blocks:\n%s", marker, got)
	}
	if !strings.Contains(got, "New verdict.") || strings.Contains(got, "Old verdict.") {
		t.Fatalf("%s: UpsertReviewSectionFenced did not replace real ## Plan Review section:\n%s", marker, got)
	}
}

func intentExistsAt(root, manifestRel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(pendingIntentRel(manifestRel))))
	return err == nil
}

func TestStampLockOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owner.lock")
	if err := os.WriteFile(path, []byte(strings.Repeat("stale owner metadata ", 20)), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	released := 0
	if err := stampLockOwner(f, func() { released++ }); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if released != 0 {
		t.Errorf("release called %d times on success", released)
	}
	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), `{"pid":`) || strings.Contains(string(got), "stale") || !strings.Contains(string(got), `"token"`) {
		t.Errorf("owner metadata not stamped over the old content: %q", got)
	}

	closed, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	released = 0
	if err := stampLockOwner(closed, func() { released++ }); err == nil {
		t.Error("stamping a closed file must fail")
	}
	if released != 1 {
		t.Errorf("release called %d times on failure, want 1", released)
	}
}

func TestReviewRecording_ManifestAtWorkspaceRootIsRejectedBeforeLock(t *testing.T) {
	for _, mp := range []string{".", "./", "docs/.."} {
		t.Run(mp, func(t *testing.T) {
			outer := t.TempDir()
			root := filepath.Join(outer, "ws")
			for _, d := range []string{"docs/plans", recArtifactDir} {
				if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeRel(t, root, recPlanRel, []byte(recPlanBody))
			// The lock path an unchecked derivation would pick: the workspace's parent.
			escaped := filepath.Join(outer, ".ws.review.lock")
			content := []byte("must survive\n")
			if err := os.WriteFile(escaped, content, 0o644); err != nil {
				t.Fatal(err)
			}
			beforeFiles := snapshotTree(t, outer)
			beforeEntries := dirNames(t, outer)

			check := func(label string, err error) {
				t.Helper()
				if !errors.Is(err, ErrPathEscape) {
					t.Errorf("%s: err = %v, want ErrPathEscape", label, err)
				}
				if got, rerr := os.ReadFile(escaped); rerr != nil || string(got) != string(content) {
					t.Errorf("%s: file outside the workspace changed or vanished: %q, %v", label, got, rerr)
				}
				assertSnapshotEqual(t, snapshotTree(t, outer), beforeFiles)
				if got := dirNames(t, outer); strings.Join(got, ",") != strings.Join(beforeEntries, ",") {
					t.Errorf("%s: entries outside the workspace changed: %v, want %v", label, got, beforeEntries)
				}
			}
			r := baseResult(1, "PASS")
			r.ManifestPath = mp
			check("record", RecordReviewResult(root, r))
			_, err := RecoverReviewRecording(root, mp)
			check("recover", err)
		})
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

const (
	relReviewsDir = "docs/reviews"
	relPlansDir   = "docs/plans"
)

// syncInjector replaces syncParentDir. Like the real helper it fails for a
// directory that does not exist; fail[rel] lets tests make syncs of a directory
// (matched by workspace-relative suffix) fail n times, or always when n < 0.
type syncInjector struct {
	mu    sync.Mutex
	fail  map[string]int
	calls []string
}

func installSyncInjector(t *testing.T) *syncInjector {
	t.Helper()
	s := &syncInjector{fail: map[string]int{}}
	orig := syncParentDir
	syncParentDir = s.sync
	t.Cleanup(func() { syncParentDir = orig })
	return s
}

func (s *syncInjector) sync(dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := filepath.ToSlash(dir)
	s.calls = append(s.calls, d)
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	for rel, n := range s.fail {
		if n != 0 && strings.HasSuffix(d, "/"+rel) {
			if n > 0 {
				s.fail[rel] = n - 1
			}
			return fmt.Errorf("sync %s: %w", rel, errInjected)
		}
	}
	return nil
}

func (s *syncInjector) failDir(rel string, times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail[rel] = times
}

func (s *syncInjector) clearFailures() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = map[string]int{}
}

func (s *syncInjector) resetCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = nil
}

func (s *syncInjector) called(rel string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.calls {
		if strings.HasSuffix(d, "/"+rel) {
			return true
		}
	}
	return false
}

func intentExists(root string) bool {
	_, err := os.Lstat(intentAbsFor(root, recManifestRel))
	return err == nil
}

func atStep(step string, do func() error) func(string) error {
	return func(s string) error {
		if s == step {
			return do()
		}
		return nil
	}
}

func TestRecordReviewResult_IntentParentSyncFailureAbortsBeforeArtifactWrite(t *testing.T) {
	for _, fixture := range []string{"", fixtureAFail} {
		attempt := attemptFor(fixture)
		t.Run("fixture="+fixture, func(t *testing.T) {
			root := newRecorderWorkspace(t, fixture)
			before := snapshotTree(t, root)
			inj := installSyncInjector(t)
			inj.failDir(relReviewsDir, -1) // intent lives in docs/reviews, artifact in docs/reviews/review-history
			err := RecordReviewResult(root, baseResult(attempt, "PASS"))
			if !errors.Is(err, ErrAtomicWriteParentSync) {
				t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
			}
			if inj.called(recArtifactDir) {
				t.Error("recorder reached the artifact directory after the intent sync failed")
			}
			if intentExists(root) {
				t.Error("intent marker retained after a failed intent sync")
			}
			assertSnapshotEqual(t, snapshotTree(t, root), before)
		})
	}
}

func TestRecordReviewResult_RollbackRetainsIntentUntilDirectorySyncsSucceed(t *testing.T) {
	cases := []struct {
		name    string
		step    string // hook step at which the failure is armed and injected
		failDir string
	}{
		{"deleted artifact in review-history", recordStepManifest, recArtifactDir},
		{"deleted new manifest in reviews dir", recordStepPlan, relReviewsDir},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			before := snapshotTree(t, root)
			inj := installSyncInjector(t)
			err := recordReviewResult(root, baseResult(1, "PASS"), atStep(tc.step, func() error {
				inj.failDir(tc.failDir, -1)
				return errInjected
			}))
			if !errors.Is(err, errInjected) || !strings.Contains(err.Error(), "intent marker retained") {
				t.Fatalf("err = %v, want injected cause with retained intent marker", err)
			}
			if !intentExists(root) {
				t.Fatal("rollback cleared the recovery marker although a directory sync failed")
			}
			assertConsistent(t, root, true)

			if outcome, rerr := RecoverReviewRecording(root, recManifestRel); !errors.Is(rerr, ErrAtomicWriteParentSync) || outcome == RecoveryRolledBack {
				t.Fatalf("recovery with failing sync = %q, %v; want ErrAtomicWriteParentSync", outcome, rerr)
			}
			if !intentExists(root) {
				t.Fatal("failed recovery cleared the recovery marker")
			}

			inj.clearFailures()
			if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledBack {
				t.Fatalf("recovery retry = %q, %v; want rolled_back", outcome, rerr)
			}
			assertConsistent(t, root, false)
			assertSnapshotEqual(t, snapshotTree(t, root), before)
		})
	}
}

func TestRecordReviewResult_RollbackPlanRestoreSyncFailureRetriedByRecovery(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	before := snapshotTree(t, root)
	inj := installSyncInjector(t)
	err := recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepFinish, func() error {
		inj.failDir(relPlansDir, -1) // docs/plans is a different directory from the intent and manifest
		return errInjected
	}))
	if !errors.Is(err, errInjected) || !strings.Contains(err.Error(), "intent marker retained") {
		t.Fatalf("err = %v, want retained intent marker", err)
	}
	if plan, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recPlanRel))); string(plan) != recPlanBody {
		t.Fatal("rollback did not restore the plan bytes")
	}
	if !intentExists(root) {
		t.Fatal("intent cleared although the plan directory was never synced")
	}

	inj.resetCalls()
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); !errors.Is(rerr, ErrAtomicWriteParentSync) || outcome != "" {
		t.Fatalf("recovery with failing plan-dir sync = %q, %v", outcome, rerr)
	}
	if !inj.called(relPlansDir) || !intentExists(root) {
		t.Fatalf("recovery skipped the plan directory sync (called=%v) or cleared the marker", inj.called(relPlansDir))
	}

	inj.clearFailures()
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledBack {
		t.Fatalf("recovery retry = %q, %v; want rolled_back", outcome, rerr)
	}
	assertConsistent(t, root, false)
	assertSnapshotEqual(t, snapshotTree(t, root), before)
}

func TestRecoverReviewRecording_MissingArtifactDirectoryIsANoOp(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(recArtifactDir))); err != nil {
		t.Fatal(err)
	}
	inj := installSyncInjector(t)
	err := recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepArtifact, func() error { return errSimulatedCrash }))
	if !errors.Is(err, errSimulatedCrash) || !intentExists(root) {
		t.Fatalf("setup: err = %v, intent = %v", err, intentExists(root))
	}
	if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(recArtifactDir))); !os.IsNotExist(serr) {
		t.Fatal("setup: review-history exists")
	}

	inj.resetCalls()
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledBack {
		t.Fatalf("recovery = %q, %v; want rolled_back", outcome, rerr)
	}
	if intentExists(root) {
		t.Fatal("intent marker retained")
	}
	if !inj.called(relReviewsDir) {
		t.Error("recovery did not sync the intent parent after removing the marker")
	}
	if err := RecordReviewResult(root, baseResult(1, "PASS")); err != nil {
		t.Fatalf("recording after recovery: %v", err)
	}
	assertConsistent(t, root, false)
}

func TestRecordReviewResult_ArtifactRenameThenSyncFailureIsRolledBack(t *testing.T) {
	t.Run("sync keeps failing: artifact removed, intent retained", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		before := snapshotTree(t, root)
		inj := installSyncInjector(t)
		inj.failDir(recArtifactDir, -1)
		err := RecordReviewResult(root, baseResult(1, "PASS"))
		if !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(recArtifact1))); !os.IsNotExist(serr) {
			t.Error("renamed artifact was not rolled back")
		}
		if !intentExists(root) {
			t.Error("intent cleared although the artifact directory could not be synced")
		}
		inj.clearFailures()
		if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledBack {
			t.Fatalf("recovery = %q, %v", outcome, rerr)
		}
		assertSnapshotEqual(t, snapshotTree(t, root), before)
	})
	t.Run("transient sync failure: fully rolled back", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		before := snapshotTree(t, root)
		inj := installSyncInjector(t)
		inj.failDir(recArtifactDir, 1)
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		assertConsistent(t, root, false)
		assertSnapshotEqual(t, snapshotTree(t, root), before)
	})
}

func TestRecordReviewResult_ManifestRenameThenSyncFailureIsRolledBack(t *testing.T) {
	for _, fixture := range []string{"", fixtureAFail} {
		attempt := attemptFor(fixture)
		t.Run("fixture="+fixture, func(t *testing.T) {
			root := newRecorderWorkspace(t, fixture)
			before := snapshotTree(t, root)
			inj := installSyncInjector(t)
			err := recordReviewResult(root, baseResult(attempt, "PASS"), atStep(recordStepManifest, func() error {
				inj.failDir(relReviewsDir, 1) // fails the manifest rename's directory sync once
				return nil
			}))
			if !errors.Is(err, ErrAtomicWriteParentSync) {
				t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
			}
			assertConsistent(t, root, false)
			assertSnapshotEqual(t, snapshotTree(t, root), before)
		})
	}
}

func TestRecoverReviewRecording_RollForwardRetriesPlanDirectorySync(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	inj := installSyncInjector(t)
	err := recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepPlan, func() error { return errSimulatedCrash }))
	if !errors.Is(err, errSimulatedCrash) {
		t.Fatal(err)
	}
	planAbs := filepath.Join(root, filepath.FromSlash(recPlanRel))
	inj.failDir(relPlansDir, -1)

	// Recovery #1 renames PlanNew onto the plan, then its directory sync fails.
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); !errors.Is(rerr, ErrAtomicWriteParentSync) || outcome != "" {
		t.Fatalf("recovery #1 = %q, %v; want ErrAtomicWriteParentSync", outcome, rerr)
	}
	if plan, _ := os.ReadFile(planAbs); !strings.Contains(string(plan), recArtifact1) {
		t.Fatal("recovery #1 did not rename PlanNew onto the plan")
	}
	if !intentExists(root) {
		t.Fatal("recovery #1 cleared the marker")
	}

	// Recovery #2 takes the matching-hash branch and must still prove durability.
	inj.resetCalls()
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); !errors.Is(rerr, ErrAtomicWriteParentSync) || outcome != "" {
		t.Fatalf("recovery #2 = %q, %v; want ErrAtomicWriteParentSync", outcome, rerr)
	}
	if !inj.called(relPlansDir) || !intentExists(root) {
		t.Fatalf("recovery #2 skipped the plan directory sync (called=%v) or cleared the marker", inj.called(relPlansDir))
	}

	inj.clearFailures()
	inj.resetCalls()
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledForward {
		t.Fatalf("recovery #3 = %q, %v; want rolled_forward", outcome, rerr)
	}
	for _, rel := range []string{relPlansDir, relReviewsDir, recArtifactDir} {
		if !inj.called(rel) {
			t.Errorf("roll-forward never synced %s", rel)
		}
	}
	assertConsistent(t, root, false)
}

func writeConfig(t *testing.T, root, yamlText string) {
	t.Helper()
	if err := os.MkdirAll(absOf(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRel(t, root, ".gsd/config.yaml", []byte(yamlText))
}

func realTempDir(t *testing.T) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func snapshotDirs(t *testing.T, root string) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			dirs = append(dirs, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

func TestResolveAllowedReviewDocRoots(t *testing.T) {
	cases := []struct {
		name, config, plans, reviews string
		absent                       bool
	}{
		{name: "absent config uses defaults", absent: true, plans: "docs/plans/", reviews: "docs/reviews/"},
		{name: "empty config uses defaults", config: "", plans: "docs/plans/", reviews: "docs/reviews/"},
		{name: "config without docs section", config: "backlog:\n  tool: backlogit\n", plans: "docs/plans/", reviews: "docs/reviews/"},
		{name: "explicit defaults", config: "docs:\n  root: \"docs\"\n  subdirectories:\n    plans: \"plans\"\n", plans: "docs/plans/", reviews: "docs/reviews/"},
		{name: "custom root and plans", config: customLayoutConfig, plans: "knowledge/design/", reviews: "knowledge/reviews/"},
		{name: "root only", config: "docs:\n  root: \"knowledge\"\n", plans: "knowledge/plans/", reviews: "knowledge/reviews/"},
		{name: "nested root and reviews subdir", config: "docs:\n  root: \"a/b\"\n  subdirectories:\n    plans: \"p/q\"\n    reviews: \"r\"\n", plans: "a/b/p/q/", reviews: "a/b/r/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := realTempDir(t)
			if !tc.absent {
				writeConfig(t, root, tc.config)
			}
			plans, reviews, err := resolveAllowedReviewDocRoots(root)
			if err != nil || plans != tc.plans || reviews != tc.reviews {
				t.Fatalf("got %q, %q, %v; want %q, %q", plans, reviews, err, tc.plans, tc.reviews)
			}
		})
	}
}

func TestResolveAllowedReviewDocRoots_FailsClosedOnUnsafeOrMalformedConfig(t *testing.T) {
	root := func(v string) string { return "docs:\n  root: " + v + "\n" }
	sub := func(k, v string) string { return "docs:\n  subdirectories:\n    " + k + ": " + v + "\n" }
	cases := map[string]string{
		"dot-prefixed root":          root(`".hidden"`),
		"github root":                root(`".github"`),
		"dot segment below root":     root(`"docs/.sub"`),
		"dot-prefixed plans":         sub("plans", `".plans"`),
		"dot-prefixed reviews":       sub("reviews", `".reviews"`),
		"parent root":                root(`".."`),
		"parent traversal root":      root(`"../x"`),
		"embedded traversal root":    root(`"docs/../x"`),
		"absolute root":              root(`"/abs"`),
		"empty segment root":         root(`"a//b"`),
		"dot segment root":           root(`"a/./b"`),
		"trailing slash root":        root(`"docs/"`),
		"backslash root":             root(`'a\b'`),
		"traversal plans":            sub("plans", `"../x"`),
		"absolute reviews":           sub("reviews", `"/x"`),
		"empty root":                 root(`""`),
		"empty plans":                sub("plans", `""`),
		"non-string root":            root("5"),
		"list root":                  root("[a]"),
		"docs is a scalar":           "docs: x\n",
		"malformed yaml":             "docs: [unterminated\n",
		"subdirectories is a scalar": "docs:\n  subdirectories: x\n",
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			ws := realTempDir(t)
			writeConfig(t, ws, cfg)
			if _, _, err := resolveAllowedReviewDocRoots(ws); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
		})
	}
	t.Run("config path is a directory", func(t *testing.T) {
		ws := realTempDir(t)
		if err := os.MkdirAll(absOf(ws, ".gsd/config.yaml"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := resolveAllowedReviewDocRoots(ws); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
}

func TestValidateReviewSurfacePath(t *testing.T) {
	cases := []struct {
		role, rel string
		ok        bool
	}{
		{"plan", "docs/plans/x.md", true},
		{"plan", "docs/plans/sub/x.md", true},
		{"plan", "docs/plans/X.MD", true},
		{"manifest", "docs/reviews/m.md", true},
		{"artifact", "docs/reviews/review-history/a.md", true},
		{"plan", "docs/reviews/x.md", false},
		{"manifest", "docs/plans/m.md", false},
		{"artifact", "docs/plans/a.md", false},
		{"plan", "docs/plansx/x.md", false},
		{"plan", "docs/plans", false},
		{"plan", "docs/plans/x.txt", false},
		{"plan", "docs/plans/x", false},
		{"plan", "docs/plans/.md", false},
		{"plan", "docs/plans/.hidden.md", false},
		{"plan", "docs/plans/.hidden/x.md", false},
		{"manifest", ".git/hooks/pre-commit.md", false},
		{"artifact", ".github/workflows/x.md", false},
		{"plan", ".gsd/x.md", false},
		{"plan", "docs/plans/../x.md", false},
		{"plan", "docs//plans/x.md", false},
		{"plan", "docs/plans/", false},
		{"plan", "", false},
		{"plan", "/docs/plans/x.md", false},
		{"other", "docs/plans/x.md", false},
	}
	for _, tc := range cases {
		t.Run(tc.role+"/"+tc.rel, func(t *testing.T) {
			err := validateReviewSurfacePath(realTempDir(t), tc.rel, tc.role)
			switch {
			case tc.ok && err != nil:
				t.Fatalf("unexpected rejection: %v", err)
			case !tc.ok && !errors.Is(err, ErrPathEscape):
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
		})
	}
	t.Run("custom layout", func(t *testing.T) {
		ws := realTempDir(t)
		writeConfig(t, ws, customLayoutConfig)
		if err := validateReviewSurfacePath(ws, "knowledge/design/example-plan.md", "plan"); err != nil {
			t.Errorf("custom plan rejected: %v", err)
		}
		if err := validateReviewSurfacePath(ws, "knowledge/reviews/example-plan-review.md", "manifest"); err != nil {
			t.Errorf("custom manifest rejected: %v", err)
		}
		if err := validateReviewSurfacePath(ws, "docs/plans/x.md", "plan"); !errors.Is(err, ErrPathEscape) {
			t.Errorf("default plans dir accepted under a custom layout: %v", err)
		}
	})
}

func TestRecordReviewResult_WriteSurfaceAllowList(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *ReviewResult)
		seed   string // a plan-shaped file planted so only the allow-list can refuse it
	}{
		{"plan under reviews dir", func(r *ReviewResult) { r.PlanPath = "docs/reviews/demo-plan.md" }, "docs/reviews/demo-plan.md"},
		{"plan under .git", func(r *ReviewResult) { r.PlanPath = ".git/hooks/pre-commit.md" }, ".git/hooks/pre-commit.md"},
		{"plan under .github", func(r *ReviewResult) { r.PlanPath = ".github/workflows/x.md" }, ".github/workflows/x.md"},
		{"plan under .gsd", func(r *ReviewResult) { r.PlanPath = ".gsd/x.md" }, ".gsd/x.md"},
		{"plan not markdown", func(r *ReviewResult) { r.PlanPath = "docs/plans/demo-plan.txt" }, "docs/plans/demo-plan.txt"},
		{"plan outside docs", func(r *ReviewResult) { r.PlanPath = "notes/plan.md" }, "notes/plan.md"},
		{"plan dot component", func(r *ReviewResult) { r.PlanPath = "docs/plans/.hidden/demo-plan.md" }, "docs/plans/.hidden/demo-plan.md"},
		{"manifest under plans", func(r *ReviewResult) { r.ManifestPath = "docs/plans/demo-review.md" }, ""},
		{"manifest under .github", func(r *ReviewResult) { r.ManifestPath = ".github/workflows/x.md" }, ""},
		{"manifest dot component", func(r *ReviewResult) { r.ManifestPath = "docs/reviews/.hidden/m.md" }, ""},
		{"manifest not markdown", func(r *ReviewResult) { r.ManifestPath = "docs/reviews/demo.txt" }, ""},
		{"artifact under plans", func(r *ReviewResult) { r.ArtifactPath = "docs/plans/a.md" }, ""},
		{"artifact under .git", func(r *ReviewResult) { r.ArtifactPath = ".git/hooks/pre-commit.md" }, ""},
		{"artifact dot component", func(r *ReviewResult) { r.ArtifactPath = "docs/reviews/review-history/.a.md" }, ""},
		{"artifact not markdown", func(r *ReviewResult) { r.ArtifactPath = "docs/reviews/review-history/a.txt" }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			if tc.seed != "" {
				if err := os.MkdirAll(filepath.Dir(absOf(root, tc.seed)), 0o755); err != nil {
					t.Fatal(err)
				}
				writeRel(t, root, tc.seed, []byte(recPlanBody))
			}
			beforeFiles, beforeDirs := snapshotTree(t, root), snapshotDirs(t, root)
			r := baseResult(1, "PASS")
			tc.mutate(&r)
			if err := RecordReviewResult(root, r); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
			assertSnapshotEqual(t, snapshotTree(t, root), beforeFiles)
			if got := snapshotDirs(t, root); strings.Join(got, ",") != strings.Join(beforeDirs, ",") {
				t.Errorf("directories changed: %v, want %v", got, beforeDirs)
			}
		})
	}
}

func TestRecoverReviewRecording_WriteSurfaceAllowList(t *testing.T) {
	for _, mp := range []string{".github/workflows/x.md", "docs/plans/m.md", "docs/reviews/.hidden/m.md", "docs/reviews/m.txt"} {
		t.Run("manifest "+mp, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			beforeDirs := snapshotDirs(t, root)
			if _, err := RecoverReviewRecording(root, mp); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
			if got := snapshotDirs(t, root); strings.Join(got, ",") != strings.Join(beforeDirs, ",") {
				t.Errorf("directories changed: %v, want %v", got, beforeDirs)
			}
		})
	}

	// A forged marker must not make recovery unlink or rewrite a path outside the allowed roots.
	const victimRel = ".git/hooks/pre-commit.md"
	victim := []byte("hook content\n")
	for name, forged := range map[string]func(in *reviewIntent){
		"artifact outside reviews": func(in *reviewIntent) { in.Artifact = victimRel; in.ArtifactSHA256 = sha256Hex(victim) },
		"plan outside plans":       func(in *reviewIntent) { in.Plan = victimRel },
	} {
		t.Run(name, func(t *testing.T) {
			root := newRecorderWorkspace(t, "")
			if err := os.MkdirAll(filepath.Dir(absOf(root, victimRel)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeRel(t, root, victimRel, victim)
			in := reviewIntent{Version: 1, Manifest: recManifestRel, Plan: recPlanRel, Artifact: recArtifact1, Attempt: 1, ArtifactSHA256: sha256Hex([]byte("x"))}
			forged(&in)
			raw, err := json.Marshal(in)
			if err != nil {
				t.Fatal(err)
			}
			writeRel(t, root, pendingIntentRel(recManifestRel), raw)
			if _, err := RecoverReviewRecording(root, recManifestRel); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("err = %v, want ErrPathEscape", err)
			}
			if got, rerr := os.ReadFile(absOf(root, victimRel)); rerr != nil || string(got) != string(victim) {
				t.Errorf("recovery touched a path outside the allowed roots: %q, %v", got, rerr)
			}
			if !intentExists(root) {
				t.Error("rejected recovery removed the marker")
			}
		})
	}
}

const (
	customLayoutConfig = "docs:\n  root: \"knowledge\"\n  subdirectories:\n    plans: \"design\"\n"
	knPlanRel          = "knowledge/design/example-plan.md"
	knManifestRel      = "knowledge/reviews/example-plan-review.md"
	knArtifactRel      = "knowledge/reviews/review-history/example-plan-review-attempt-01.md"
)

func newCustomLayoutWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeConfig(t, root, customLayoutConfig)
	for _, d := range []string{"knowledge/design", "knowledge/reviews/review-history"} {
		if err := os.MkdirAll(absOf(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeRel(t, root, knPlanRel, []byte(strings.Replace(recPlanBody, "plan_id: demo", "plan_id: example-plan", 1)))
	return root
}

func customLayoutResult() ReviewResult {
	return ReviewResult{PlanPath: knPlanRel, ManifestPath: knManifestRel, ArtifactPath: knArtifactRel,
		ArtifactBody: []byte("# Attempt body\n"), Attempt: 1, Verdict: "PASS", PlanRevision: 2}
}

func TestRecordReviewResult_ConfiguredDocsLayout(t *testing.T) {
	t.Run("records under the configured roots", func(t *testing.T) {
		root := newCustomLayoutWorkspace(t)
		if err := RecordReviewResult(root, customLayoutResult()); err != nil {
			t.Fatal(err)
		}
		if plan, _ := os.ReadFile(absOf(root, knPlanRel)); !strings.Contains(string(plan), "review_manifest: "+knManifestRel) {
			t.Errorf("plan not updated:\n%s", plan)
		}
	})
	t.Run("recovers under the configured roots", func(t *testing.T) {
		root := newCustomLayoutWorkspace(t)
		err := recordReviewResult(root, customLayoutResult(), atStep(recordStepPlan, func() error { return errSimulatedCrash }))
		if !errors.Is(err, errSimulatedCrash) {
			t.Fatalf("err = %v", err)
		}
		if outcome, rerr := RecoverReviewRecording(root, knManifestRel); rerr != nil || outcome != RecoveryRolledForward {
			t.Fatalf("recover = %q, %v; want rolled_forward", outcome, rerr)
		}
	})
	t.Run("default roots are refused under a custom layout", func(t *testing.T) {
		root := newCustomLayoutWorkspace(t)
		for _, d := range []string{recArtifactDir, relPlansDir} {
			if err := os.MkdirAll(absOf(root, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeRel(t, root, recPlanRel, []byte(recPlanBody))
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
	t.Run("unsafe or malformed config fails closed", func(t *testing.T) {
		for name, cfg := range map[string]string{
			"dot-prefixed root": "docs:\n  root: \".docs\"\n",
			"malformed":         "docs: [unterminated\n",
		} {
			t.Run(name, func(t *testing.T) {
				root := newRecorderWorkspace(t, "")
				writeConfig(t, root, cfg)
				before := snapshotTree(t, root)
				if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrPathEscape) {
					t.Fatalf("record err = %v, want ErrPathEscape", err)
				}
				if _, err := RecoverReviewRecording(root, recManifestRel); !errors.Is(err, ErrPathEscape) {
					t.Fatalf("recover err = %v, want ErrPathEscape", err)
				}
				assertSnapshotEqual(t, snapshotTree(t, root), before)
			})
		}
	})
}

func TestRecordReviewResult_AllowedDocsRoot(t *testing.T) {
	tests := []struct {
		name, config, want string
		reject             bool
	}{
		{name: "default", want: "docs/"},
		{name: "configured", config: customLayoutConfig, want: "knowledge/"},
		{name: "nested", config: "docs:\n  root: knowledge/guides\n", want: "knowledge/guides/"},
		{name: "dot root", config: "docs:\n  root: .hidden\n", reject: true},
		{name: "traversal", config: "docs:\n  root: ../outside\n", reject: true},
		{name: "absolute", config: "docs:\n  root: /outside\n", reject: true},
		{name: "wrong type", config: "docs:\n  root: 42\n", reject: true},
		{name: "malformed", config: "docs: [unterminated\n", reject: true},
	}
	for _, tc := range tests {
		root := newRecorderWorkspace(t, "")
		if tc.config != "" {
			writeConfig(t, root, tc.config)
		}
		realRoot, err := resolveRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		got, err := resolveAllowedDocsRoot(realRoot)
		if tc.reject {
			if !errors.Is(err, ErrPathEscape) {
				t.Fatalf("%s: got %q, %v; want ErrPathEscape", tc.name, got, err)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("%s: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestMkdirAllDurable(t *testing.T) {
	t.Run("syncs the parent of every newly created component only", func(t *testing.T) {
		root := realTempDir(t)
		if err := os.MkdirAll(absOf(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		inj := installSyncInjector(t)
		if err := mkdirAllDurable(root, absOf(root, "docs/a/b/c")); err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(absOf(root, "docs/a/b/c")); err != nil || !st.IsDir() {
			t.Fatalf("directory not created: %v", err)
		}
		for _, rel := range []string{"docs", "docs/a", "docs/a/b"} {
			if !inj.called(rel) {
				t.Errorf("parent %s of a new directory was not synced", rel)
			}
		}
		if inj.called("docs/a/b/c") {
			t.Error("synced the leaf itself rather than its parent")
		}
		inj.resetCalls()
		if err := mkdirAllDurable(root, absOf(root, "docs/a/b/c")); err != nil || len(inj.calls) != 0 {
			t.Errorf("existing directories: err = %v, syncs = %v", err, inj.calls)
		}
	})
	t.Run("a parent sync failure fails closed before descending", func(t *testing.T) {
		root := realTempDir(t)
		inj := installSyncInjector(t)
		inj.failDir("a", -1)
		if err := mkdirAllDurable(root, absOf(root, "a/b/c")); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		if _, err := os.Stat(absOf(root, "a/b/c")); err == nil {
			t.Error("descended past a directory whose creation was not durable")
		}
	})
	t.Run("a failed parent sync removes the new directory so a retry re-syncs it", func(t *testing.T) {
		root := realTempDir(t)
		inj := installSyncInjector(t)
		inj.failDir("a", 1)
		if err := mkdirAllDurable(root, absOf(root, "a/b")); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		if _, err := os.Stat(absOf(root, "a/b")); err == nil {
			t.Error("directory whose entry was never made durable was left behind")
		}
		inj.resetCalls()
		if err := mkdirAllDurable(root, absOf(root, "a/b")); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if !inj.called("a") {
			t.Error("retry never synced the parent of the re-created directory")
		}
	})
	t.Run("the root itself is a no-op", func(t *testing.T) {
		root := realTempDir(t)
		if err := mkdirAllDurable(root, root); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("outside the root is refused", func(t *testing.T) {
		root := realTempDir(t)
		if err := mkdirAllDurable(root, filepath.Join(filepath.Dir(root), "elsewhere")); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
	t.Run("a file in the way is an error", func(t *testing.T) {
		root := realTempDir(t)
		writeRel(t, root, "f", []byte("x"))
		if err := mkdirAllDurable(root, absOf(root, "f")); err == nil {
			t.Error("expected an error for a regular file in the way")
		}
	})
}

func TestRecordReviewResult_SyncsParentsOfNewlyCreatedDirectories(t *testing.T) {
	t.Run("missing manifest directory", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		if err := os.RemoveAll(absOf(root, relReviewsDir)); err != nil {
			t.Fatal(err)
		}
		inj := installSyncInjector(t)
		if err := RecordReviewResult(root, baseResult(1, "PASS")); err != nil {
			t.Fatal(err)
		}
		if !inj.called("docs") {
			t.Error("the parent of the newly created manifest directory was never synced")
		}
		assertConsistent(t, root, false)
	})
	t.Run("missing manifest directory sync failure", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		if err := os.RemoveAll(absOf(root, relReviewsDir)); err != nil {
			t.Fatal(err)
		}
		inj := installSyncInjector(t)
		inj.failDir("docs", -1)
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		if _, ok := readIfExists(t, absOf(root, recManifestRel)); ok {
			t.Error("manifest written after the directory creation could not be made durable")
		}
	})
	t.Run("nested artifact directory", func(t *testing.T) {
		const nested = "docs/reviews/sub/history/attempt-01.md"
		root := newRecorderWorkspace(t, "")
		inj := installSyncInjector(t)
		r := baseResult(1, "PASS")
		r.ArtifactPath = nested
		if err := RecordReviewResult(root, r); err != nil {
			t.Fatal(err)
		}
		if !inj.called("docs/reviews/sub") {
			t.Error("the parent of the newly created history directory was never synced")
		}
		if _, ok := readIfExists(t, absOf(root, nested)); !ok {
			t.Error("artifact missing")
		}
	})
	t.Run("nested artifact directory sync failure", func(t *testing.T) {
		const nested = "docs/reviews/sub/history/attempt-01.md"
		root := newRecorderWorkspace(t, "")
		before := snapshotTree(t, root)
		inj := installSyncInjector(t)
		inj.failDir("docs/reviews/sub", -1)
		r := baseResult(1, "PASS")
		r.ArtifactPath = nested
		if err := RecordReviewResult(root, r); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
		}
		if intentExists(root) {
			t.Error("intent marker retained after a clean rollback")
		}
		assertSnapshotEqual(t, snapshotTree(t, root), before)

		inj.clearFailures()
		if err := RecordReviewResult(root, r); err != nil {
			t.Fatalf("retry after the sync recovered: %v", err)
		}
	})
}

// replaceWithNonEmptyDir makes abs a non-empty directory so that every later
// restore or removal of that file fails with a hard error on any platform.
func replaceWithNonEmptyDir(t *testing.T, abs string) {
	t.Helper()
	if err := os.Remove(abs); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(abs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(abs, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func restoreFile(t *testing.T, abs string, data []byte) {
	t.Helper()
	if err := os.RemoveAll(abs); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecordReviewResult_RollbackStopsAtFirstHardError(t *testing.T) {
	cases := []struct {
		name, fixture, step, victimRel string
	}{
		{"plan restore fails", "", recordStepFinish, recPlanRel},
		{"new manifest removal fails", "", recordStepPlan, recManifestRel},
		{"manifest restore fails", fixtureAFail, recordStepPlan, recManifestRel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			attempt := attemptFor(tc.fixture)
			artifactRel := map[int]string{1: recArtifact1, 2: recArtifact2}[attempt]
			root := newRecorderWorkspace(t, tc.fixture)
			victimAbs := absOf(root, tc.victimRel)
			var victimBytes []byte
			err := recordReviewResult(root, baseResult(attempt, "PASS"), atStep(tc.step, func() error {
				var rerr error
				if victimBytes, rerr = os.ReadFile(victimAbs); rerr != nil {
					t.Fatal(rerr)
				}
				replaceWithNonEmptyDir(t, victimAbs)
				return errInjected
			}))
			if !errors.Is(err, errInjected) || !strings.Contains(err.Error(), "intent marker retained") {
				t.Fatalf("err = %v, want injected cause with retained intent marker", err)
			}
			if !intentExists(root) {
				t.Fatal("rollback cleared the recovery marker after a hard error")
			}
			if _, ok := readIfExists(t, absOf(root, artifactRel)); !ok {
				t.Error("rollback went on to delete the artifact after a hard error")
			}
			if tc.victimRel != recManifestRel {
				if _, ok := readIfExists(t, absOf(root, recManifestRel)); !ok {
					t.Error("rollback went on to delete the manifest after a hard error")
				}
			}

			restoreFile(t, victimAbs, victimBytes)
			if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledForward {
				t.Fatalf("recover = %q, %v; want rolled_forward", outcome, rerr)
			}
			assertConsistent(t, root, false)
			if plan, _ := os.ReadFile(absOf(root, recPlanRel)); !strings.Contains(string(plan), artifactRel) {
				t.Error("roll-forward did not complete the plan reference")
			}
		})
	}
}

func TestRecoverReviewRecording_RollBackReadErrorRetainsIntent(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	err := recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepManifest, func() error { return errSimulatedCrash }))
	if !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("setup: %v", err)
	}
	artifactAbs := absOf(root, recArtifact1)
	artifact, err := os.ReadFile(artifactAbs)
	if err != nil {
		t.Fatal(err)
	}
	replaceWithNonEmptyDir(t, artifactAbs) // reading it fails with an error that is not ErrNotExist

	outcome, rerr := RecoverReviewRecording(root, recManifestRel)
	if rerr == nil || outcome == RecoveryRolledBack || !strings.Contains(rerr.Error(), "read orphan artifact") {
		t.Fatalf("recover = %q, %v; want a read error", outcome, rerr)
	}
	if !intentExists(root) {
		t.Fatal("recovery removed the marker although the artifact could not be read")
	}

	restoreFile(t, artifactAbs, artifact)
	if outcome, rerr := RecoverReviewRecording(root, recManifestRel); rerr != nil || outcome != RecoveryRolledBack {
		t.Fatalf("recover retry = %q, %v; want rolled_back", outcome, rerr)
	}
	assertConsistent(t, root, false)
}

func TestRecordReviewResult_CommitPathRemovesIntentDurably(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	inj := installSyncInjector(t)
	err := recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepFinish, func() error {
		inj.resetCalls()
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !inj.called(relReviewsDir) {
		t.Error("the intent directory was not synced after the marker was removed on the commit path")
	}

	root = newRecorderWorkspace(t, "")
	inj = installSyncInjector(t)
	err = recordReviewResult(root, baseResult(1, "PASS"), atStep(recordStepFinish, func() error {
		inj.failDir(relReviewsDir, -1)
		return nil
	}))
	if !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Fatalf("err = %v, want ErrAtomicWriteParentSync from the intent directory sync", err)
	}
	if !strings.Contains(err.Error(), "intent marker removed but directory sync failed") || strings.Contains(err.Error(), "not removed") {
		t.Errorf("err = %q, want wording that the marker was removed and only the directory sync failed", err)
	}
	if intentExists(root) {
		t.Error("intent marker still exists although the unlink succeeded")
	}
}

const frontmatterWithoutRevision = "---\ntitle: x\nplan_id: demo\n---\n\nbody\n"

func TestCheckPlanRevision(t *testing.T) {
	cases := []struct {
		name string
		plan string
		want int
		err  error
	}{
		{"revision matches", "---\nplan_id: demo\nrevision: 2\n---\n", 2, nil},
		{"revision mismatch", "---\nplan_id: demo\nrevision: 2\n---\n", 3, ErrPlanRevisionMismatch},
		{"plan_revision fallback matches", "---\nplan_id: demo\nplan_revision: 3\n---\n", 3, nil},
		{"plan_revision fallback mismatch", "---\nplan_id: demo\nplan_revision: 3\n---\n", 2, ErrPlanRevisionMismatch},
		{"revision wins over plan_revision", "---\nplan_id: demo\nrevision: 2\nplan_revision: 9\n---\n", 2, nil},
		{"missing revision", frontmatterWithoutRevision, 0, ErrReviewResultInvalid},
		{"non-integer revision", "---\nplan_id: demo\nrevision: two\n---\n", 2, ErrPlanRevisionMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planID, err := checkPlanRevision([]byte(tc.plan), tc.want)
			if tc.err == nil {
				if err != nil || planID != "demo" {
					t.Fatalf("planID = %q, err = %v", planID, err)
				}
				return
			}
			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
		})
	}
}

func TestRecordReviewResult_PlanWithoutRevisionIsRefused(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	writeRel(t, root, recPlanRel, []byte(frontmatterWithoutRevision))
	before := snapshotTree(t, root)
	if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrReviewResultInvalid) {
		t.Fatalf("err = %v, want ErrReviewResultInvalid", err)
	}
	assertSnapshotEqual(t, snapshotTree(t, root), before)
}

func TestUpdatePlanReviewReference_PreservesBodyLineEndings(t *testing.T) {
	const hist = "review attempt 1: PASS (plan revision 2) -> " + recArtifact1
	cases := map[string]struct{ head, tail string }{
		"CRLF frontmatter and mixed body": {
			"---\r\ntitle: x\r\nplan_id: demo\r\nrevision: 2\r\nsource_history:\r\n  - \"created\"\r\n",
			"---\r\n\r\n# Body\r\nlf only line\nmixed\r\nend\n",
		},
		"LF frontmatter and CRLF body": {
			"---\ntitle: x\nplan_id: demo\nrevision: 2\nsource_history:\n  - \"created\"\n",
			"---\n\nbody\r\nmore\r\nlast line lf\n",
		},
		"CRLF frontmatter and LF body": {
			"---\r\ntitle: x\r\nplan_id: demo\r\nrevision: 2\r\n",
			"---\n# Body\nonly lf\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := updatePlanReviewReference([]byte(tc.head+tc.tail), recManifestRel, hist)
			if err != nil {
				t.Fatal(err)
			}
			got := string(out)
			if !strings.HasSuffix(got, tc.tail) {
				t.Fatalf("body not preserved byte-for-byte:\n%q\nwant suffix %q", got, tc.tail)
			}
			fm := strings.TrimSuffix(got, tc.tail)
			eol := "\n"
			if strings.HasPrefix(tc.head, "---\r\n") {
				eol = "\r\n"
			}
			if strings.Count(fm, "\n") != strings.Count(fm, eol) {
				t.Errorf("frontmatter lines mix endings: %q", fm)
			}
			if !strings.Contains(fm, "review_manifest: "+recManifestRel+eol) || !strings.Contains(fm, "review attempt 1: PASS") {
				t.Errorf("review reference missing: %q", fm)
			}
		})
	}
}

func TestResolveRoot(t *testing.T) {
	real := realTempDir(t)
	got, err := resolveRoot(real)
	if err != nil || got != real {
		t.Fatalf("resolveRoot(%q) = %q, %v", real, got, err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink creation not permitted on this host: %v", err)
	}
	if got, err := resolveRoot(link); err != nil || got != real {
		t.Errorf("resolveRoot(symlink) = %q, %v; want %q", got, err, real)
	}
	if _, err := resolveRoot(filepath.Join(real, "missing")); err == nil {
		t.Error("a missing root must fail")
	}
}

func TestRemoveFileDurable(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	target := absOf(root, recArtifactDir+"/gone.md")
	writeRel(t, root, recArtifactDir+"/gone.md", []byte("x"))
	inj := installSyncInjector(t)
	if err := removeFileDurable(target); err != nil {
		t.Fatal(err)
	}
	if _, ok := readIfExists(t, target); ok {
		t.Error("file not removed")
	}
	if !inj.called(recArtifactDir) {
		t.Error("parent directory not synced after the removal")
	}
	if err := removeFileDurable(target); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrAtomicWriteParentSync) {
		t.Errorf("missing file: err = %v, want a plain not-exist error", err)
	}
	writeRel(t, root, recArtifactDir+"/gone.md", []byte("x"))
	inj.failDir(recArtifactDir, -1)
	if err := removeFileDurable(target); !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Errorf("sync failure: err = %v, want ErrAtomicWriteParentSync", err)
	}
	if _, ok := readIfExists(t, target); ok {
		t.Error("the unlink must stand even when the directory sync fails")
	}
}

func TestRecordReviewResultAndReadReviewManifest_RejectHardLinkedSurfaces(t *testing.T) {
	t.Run("rejects_hard_linked_manifest_plan_and_intent", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		outside := t.TempDir()

		// Hard-linked manifest in ReadReviewManifest and RecordReviewResult.
		secretManifest := filepath.Join(outside, "manifest.md")
		if err := os.WriteFile(secretManifest, []byte("---\nplan_id: demo\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		manPath := absOf(ws, recManifestRel)
		if err := os.MkdirAll(filepath.Dir(manPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(secretManifest, manPath); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		res := ReadReviewManifest(ws, recManifestRel)
		if res.Quarantine == nil || res.Quarantine.Reason != QuarantineReadError {
			t.Fatalf("hard-linked manifest ReadReviewManifest = %+v, want QuarantineReadError", res)
		}
		r := baseResult(1, "PASS")
		r.InPlace, r.ArtifactPath = true, ""
		if err := RecordReviewResult(ws, r); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("hard-linked manifest RecordReviewResult = %v, want ErrPathEscape", err)
		}

		// Hard-linked plan.
		wsPlan := newRecorderWorkspace(t, "")
		secretPlan := filepath.Join(outside, "plan.md")
		if err := os.WriteFile(secretPlan, []byte(recPlanBody), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(absOf(wsPlan, recPlanRel))
		if err := os.Link(secretPlan, absOf(wsPlan, recPlanRel)); err != nil {
			t.Fatal(err)
		}
		if err := RecordReviewResult(wsPlan, r); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("hard-linked plan RecordReviewResult = %v, want ErrPathEscape", err)
		}

		// Hard-linked intent marker during RecoverReviewRecording.
		wsIntent := newRecorderWorkspace(t, "")
		intentAbs := intentMarkerAbs(wsIntent, recManifestRel)
		if err := os.MkdirAll(filepath.Dir(intentAbs), 0o755); err != nil {
			t.Fatal(err)
		}
		secretIntent := filepath.Join(outside, "intent.json")
		if err := os.WriteFile(secretIntent, []byte(`{"version":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(secretIntent, intentAbs); err != nil {
			t.Fatal(err)
		}
		if _, err := RecoverReviewRecording(wsIntent, recManifestRel); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("hard-linked intent RecoverReviewRecording = %v, want ErrPathEscape", err)
		}
	})

	t.Run("rejects_in_root_symlink_surface", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		otherDir := filepath.Join(ws, "docs", "other-reviews")
		if err := os.MkdirAll(otherDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(otherDir, "m.md"), []byte("---\nplan_id: demo\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		linkDirOrSkip(t, filepath.Join(ws, "docs", "reviews"), otherDir)
		res := ReadReviewManifest(ws, "docs/reviews/m.md")
		if res.Quarantine == nil || res.Quarantine.Reason != QuarantineReadError {
			t.Fatalf("in-root symlink ReadReviewManifest = %+v, want QuarantineReadError", res)
		}
	})

	t.Run("default_in_place_normalizes_lone_cr_crlf_bom_and_surplus_newlines", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		// Seed plan with BOM + CRLF + lone CR + surplus trailing newlines.
		dirtyPlan := "\xef\xbb\xbf" + strings.ReplaceAll(recPlanBody, "\n", "\r\n") + "\r# Extra\r\n\n\n"
		writeRel(t, ws, recPlanRel, []byte(dirtyPlan))

		r := baseResult(1, "PASS")
		r.InPlace, r.ArtifactPath = true, ""
		r.ArtifactBody = []byte("\xef\xbb\xbf# Summary\r\nLine 1\rLine 2\n\n\n")
		if err := RecordReviewResult(ws, r); err != nil {
			t.Fatalf("RecordReviewResult(in-place): %v", err)
		}
		for _, rel := range []string{recPlanRel, recManifestRel} {
			got, err := os.ReadFile(absOf(ws, rel))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.HasPrefix(got, []byte{0xef, 0xbb, 0xbf}) {
				t.Fatalf("%s retained UTF-8 BOM", rel)
			}
			if bytes.Contains(got, []byte("\r")) {
				t.Fatalf("%s retained CR or CRLF: %q", rel, got)
			}
			if !bytes.HasSuffix(got, []byte("\n")) || bytes.HasSuffix(got, []byte("\n\n")) {
				t.Fatalf("%s does not end with exactly one LF: %q", rel, got)
			}
		}
	})

	t.Run("legacy_v1_and_non_canonical_v2_intent_replay_and_containment", func(t *testing.T) {
		// 1. Interrupted legacy v1 intent with non-canonical PlanNew bytes.
		wsV1 := newRecorderWorkspace(t, "")
		nonCanonicalPlanNew := []byte("\xef\xbb\xbf" + strings.ReplaceAll(recPlanBody, "\n", "\r\n") + "review_manifest: " + recManifestRel + "\r\n\r\n")
		artBytes := []byte("# Legacy artifact\n")
		writeRel(t, wsV1, recArtifact1, artBytes)
		writeRel(t, wsV1, recManifestRel, []byte("---\nplan_id: demo\nplan_path: "+recPlanRel+"\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: "+recArtifact1+"\nattempts:\n  - attempt: 1\n    artifact: "+recArtifact1+"\n    verdict: PASS\n    plan_revision: 2\n---\n"))
		v1Intent := reviewIntent{
			Version:        1,
			Manifest:       recManifestRel,
			Plan:           recPlanRel,
			Artifact:       recArtifact1,
			Attempt:        1,
			ArtifactSHA256: sha256Hex(artBytes),
			PlanOldSHA256:  sha256Hex([]byte(recPlanBody)),
			PlanNew:        nonCanonicalPlanNew,
		}
		rawV1, _ := json.Marshal(v1Intent)
		writeRel(t, wsV1, pendingIntentRel(recManifestRel), rawV1)
		outcome, err := RecoverReviewRecording(wsV1, recManifestRel)
		if err != nil || outcome != RecoveryRolledForward {
			t.Fatalf("v1 recover: outcome=%s err=%v", outcome, err)
		}
		gotV1, _ := os.ReadFile(absOf(wsV1, recPlanRel))
		if sha256Hex(gotV1) != sha256Hex(nonCanonicalPlanNew) {
			t.Fatalf("v1 PlanNew not replayed byte-for-byte: got %s want %s", sha256Hex(gotV1), sha256Hex(nonCanonicalPlanNew))
		}

		// 2. Non-canonical v2 intent roll-forward (in.PlanNew) and rollback (in.PlanOld).
		for _, rollForward := range []bool{true, false} {
			wsV2 := newRecorderWorkspace(t, "")
			planOldBytes := []byte("\xef\xbb\xbf" + strings.ReplaceAll(recPlanBody, "\n", "\r\n") + "\r\n")
			planNewBytes := []byte("\xef\xbb\xbf" + strings.ReplaceAll(recPlanBody, "\n", "\r\n") + "\n# New v2\r\n\r\n")
			writeRel(t, wsV2, recPlanRel, planOldBytes)
			fi, err := os.Stat(absOf(wsV2, recPlanRel))
			if err != nil {
				t.Fatal(err)
			}
			manNewBytes := []byte("---\nplan_id: demo\nplan_path: " + recPlanRel + "\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: " + recManifestRel + "\nattempts:\n  - attempt: 1\n    artifact: " + recManifestRel + "\n    verdict: PASS\n    plan_revision: 2\n---\n")
			if rollForward {
				writeRel(t, wsV2, recManifestRel, manNewBytes)
			} else {
				writeRel(t, wsV2, recPlanRel, planNewBytes)
			}
			v2Intent := reviewIntent{
				Version:        2,
				Manifest:       recManifestRel,
				Plan:           recPlanRel,
				Attempt:        1,
				PlanOldSHA256:  sha256Hex(planOldBytes),
				PlanOld:        planOldBytes,
				PlanNew:        planNewBytes,
				ManifestNew:    manNewBytes,
				ManifestExists: false,
				PlanMode:       fi.Mode(),
			}
			rawV2, _ := json.Marshal(v2Intent)
			writeRel(t, wsV2, pendingIntentRel(recManifestRel), rawV2)
			outV2, err := RecoverReviewRecording(wsV2, recManifestRel)
			if err != nil {
				t.Fatalf("v2 recover (rollForward=%t): %v", rollForward, err)
			}
			gotV2, _ := os.ReadFile(absOf(wsV2, recPlanRel))
			if rollForward {
				if outV2 != RecoveryRolledForward || sha256Hex(gotV2) != sha256Hex(planNewBytes) {
					t.Fatalf("v2 roll-forward mismatch: out=%s sha=%s want=%s", outV2, sha256Hex(gotV2), sha256Hex(planNewBytes))
				}
			} else {
				if outV2 != RecoveryRolledBack || sha256Hex(gotV2) != v2Intent.PlanOldSHA256 {
					t.Fatalf("v2 rollback mismatch: out=%s sha=%s want=%s", outV2, sha256Hex(gotV2), v2Intent.PlanOldSHA256)
				}
			}
		}

		// 3. Deterministic v2 recovery containment/pre-state regression (hard-linked plan refused).
		wsHard := newRecorderWorkspace(t, "")
		outsidePlan := filepath.Join(t.TempDir(), "outside-plan.md")
		if err := os.WriteFile(outsidePlan, []byte(recPlanBody), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(absOf(wsHard, recPlanRel))
		if err := os.Link(outsidePlan, absOf(wsHard, recPlanRel)); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		fi, _ := os.Stat(absOf(wsHard, recPlanRel))
		manNewBytes := []byte("---\nplan_id: demo\nplan_path: " + recPlanRel + "\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: " + recManifestRel + "\nattempts:\n  - attempt: 1\n    artifact: " + recManifestRel + "\n    verdict: PASS\n    plan_revision: 2\n---\n")
		writeRel(t, wsHard, recManifestRel, manNewBytes)
		v2HardIntent := reviewIntent{
			Version:       2,
			Manifest:      recManifestRel,
			Plan:          recPlanRel,
			Attempt:       1,
			PlanOldSHA256: sha256Hex([]byte(recPlanBody)),
			PlanOld:       []byte(recPlanBody),
			PlanNew:       []byte(recPlanBody + "\n"),
			ManifestNew:   manNewBytes,
			PlanMode:      fi.Mode(),
		}
		rawHard, _ := json.Marshal(v2HardIntent)
		writeRel(t, wsHard, pendingIntentRel(recManifestRel), rawHard)
		if _, err := RecoverReviewRecording(wsHard, recManifestRel); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("v2 recovery hard-linked plan = %v, want ErrPathEscape", err)
		}

		// 4. Quarantined manifest in v1 recovery retains committed artifact and intent marker.
		wsQuar := newRecorderWorkspace(t, "")
		artBody := []byte("# Artifact\n")
		writeRel(t, wsQuar, recArtifact1, artBody)
		writeRel(t, wsQuar, recManifestRel, []byte("---\nplan_id: [\n---\n"))
		v1QuarIntent := reviewIntent{
			Version:        1,
			Manifest:       recManifestRel,
			Artifact:       recArtifact1,
			ArtifactSHA256: sha256Hex(artBody),
			Plan:           recPlanRel,
			PlanOldSHA256:  sha256Hex([]byte(recPlanBody)),
			PlanNew:        []byte(recPlanBody + "\n"),
			Attempt:        1,
		}
		rawQuar, _ := json.Marshal(v1QuarIntent)
		writeRel(t, wsQuar, pendingIntentRel(recManifestRel), rawQuar)
		if _, err := RecoverReviewRecording(wsQuar, recManifestRel); !errors.Is(err, ErrManifestNotRecordable) {
			t.Fatalf("v1 recovery on quarantined manifest = %v, want ErrManifestNotRecordable", err)
		}
		if _, err := os.Stat(absOf(wsQuar, recArtifact1)); err != nil {
			t.Fatalf("quarantined manifest recovery deleted artifact: %v", err)
		}
		if _, err := os.Stat(absOf(wsQuar, pendingIntentRel(recManifestRel))); err != nil {
			t.Fatalf("quarantined manifest recovery deleted intent: %v", err)
		}
	})

	t.Run("resolveReviewDocLayout_and_RecordReviewResult_succeed_when_cwd_differs_from_ws", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		writeConfig(t, ws, customLayoutConfig)
		for _, d := range []string{"knowledge/design", "knowledge/reviews"} {
			if err := os.MkdirAll(filepath.Join(ws, filepath.FromSlash(d)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeRel(t, ws, "knowledge/design/example-plan.md", []byte(recPlanBody))
		t.Chdir(t.TempDir())
		docsRoot, plans, reviews, err := resolveReviewDocLayout(ws)
		if err != nil || docsRoot != "knowledge" || plans != "design" || reviews != "reviews" {
			t.Fatalf("resolveReviewDocLayout(ws) with cwd!=ws = (%q,%q,%q,%v)", docsRoot, plans, reviews, err)
		}
		r := ReviewResult{
			PlanPath:     "knowledge/design/example-plan.md",
			ManifestPath: "knowledge/reviews/example-manifest.md",
			ArtifactBody: []byte("# Review\n"),
			Attempt:      1,
			Verdict:      "PASS",
			PlanRevision: 2,
			InPlace:      true,
		}
		if err := RecordReviewResult(ws, r); err != nil {
			t.Fatalf("RecordReviewResult(ws) with cwd!=ws = %v", err)
		}
	})

	t.Run("casBatchContainedInPlace_rolls_back_both_targets_on_ErrAtomicWriteParentSync", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		planBefore, err := os.ReadFile(absOf(ws, recPlanRel))
		if err != nil {
			t.Fatal(err)
		}
		inj := installSyncInjector(t)
		inj.failDir(relReviewsDir, 1)
		r := baseResult(1, "PASS")
		r.InPlace, r.ArtifactPath = true, ""
		if err := RecordReviewResult(ws, r); !errors.Is(err, ErrAtomicWriteParentSync) {
			t.Fatalf("RecordReviewResult(parent sync fail) = %v, want ErrAtomicWriteParentSync", err)
		}
		planAfter, err := os.ReadFile(absOf(ws, recPlanRel))
		if err != nil || !bytes.Equal(planAfter, planBefore) {
			t.Fatalf("plan was not rolled back after manifest parent sync failure: err=%v", err)
		}
		if _, err := os.Lstat(absOf(ws, recManifestRel)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("manifest was left behind after parent sync failure: err=%v", err)
		}
	})
}
