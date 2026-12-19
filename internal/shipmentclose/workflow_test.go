package shipmentclose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/gates"
)

func testResolvedBinary() ResolvedBinary {
	return ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}
}

// The fixtures that stand in for the workspace executable use these digests; they are certified for the
// platform here so a test must opt out explicitly (an untrusted digest) to exercise the refusal.
func init() {
	for _, digest := range []string{strings.Repeat("a", 64), strings.Repeat("c", 64)} {
		backlogexec.RegisterCertifiedBuildForTest(backlogexec.CloseCommit, digest)
		backlogexec.RegisterCertifiedBuildForTest(backlogexec.CustomWindowsAMD64Commit, digest)
	}
}

// expectField checks an outcome string field: want nil means the field must be unobserved (nil).
func expectField(t *testing.T, label string, got *string, want any) {
	t.Helper()
	switch w := want.(type) {
	case nil:
		if got != nil {
			t.Errorf("%s must be nil when unobserved, got %q", label, *got)
		}
	case string:
		if got == nil || *got != w {
			t.Errorf("%s = %v, want %q", label, derefOrNil(got), w)
		}
	}
}

func derefOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func expectBool(t *testing.T, label string, got *bool, want bool) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %v", label, derefBool(got), want)
	}
}

func derefBool(p *bool) any {
	if p == nil {
		return nil
	}
	return *p
}

// writeEvidenceFixture writes an evidence record for the 050-S/050-F pair with the common identity fields filled in.
func writeEvidenceFixture(t *testing.T, tmp, phase string, extra map[string]any) string {
	t.Helper()
	rec := map[string]any{
		"schema_version": 1, "run_id": strings.Repeat("a", 32), "shipment_id": "050-S", "feature_id": "050-F",
		"merge_commit_sha": strings.Repeat("b", 40), "phase": phase,
	}
	for k, v := range extra {
		rec[k] = v
	}
	path, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// writeJournalFixture persists a journal for the 050-S/050-F pair after applying mutate.
func writeJournalFixture(t *testing.T, tmp string, mutate func(j *CloseJournal)) string {
	t.Helper()
	j, dir, err := CreateJournal(tmp, "050-S", "050-F", strings.Repeat("b", 40), "mutating", 60, nil, []string{"backlogit", "shipment", "ship"})
	if err != nil {
		t.Fatal(err)
	}
	mutate(j)
	if err := SaveJournal(dir, j); err != nil {
		t.Fatal(err)
	}
	return dir
}

func terminalJournalFixture(j *CloseJournal, exit int, outcome string) {
	j.State = "complete"
	if exit != ExitOK {
		j.State = "failed"
	}
	j.ExitCode = &exit
	j.Outcome = outcome
}

func TestPollCascadeCloseReReadsJournalAndEvidenceAfterWrapperExitsMidPoll(t *testing.T) {
	const prefix = "225.002-T"
	cases := []struct {
		name       string
		source     string
		verdict    string
		childExit  int
		timedOut   bool
		wantExit   int
		exitRecord bool
	}{
		{"journal_outcome", "journal_outcome", "pass", 0, false, ExitOK, false},
		{"exit_record", "journal_outcome", "pass", 0, false, ExitOK, true},
		{"evidence_record_pass", "evidence_record", "pass", 0, false, ExitOK, false},
		{"evidence_record_postcondition_fail", "evidence_record", "fail", 0, false, ExitPostconditionFailed, false},
		{"evidence_record_child_failure", "evidence_record", "fail", 3, false, ExitInvocationIndeterminate, false},
		{"evidence_record_timeout", "evidence_record", "fail", 124, true, ExitInvocationIndeterminate, false},
	}
	markers := make(map[string]bool)
	for _, tc := range cases {
		marker := prefix + ":" + t.Name() + "/" + tc.name
		if markers[marker] {
			t.Fatalf("cross-test marker %q", marker)
		}
		markers[marker] = true
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			evPath := writeEvidenceFixture(t, tmp, "invoking", nil)
			dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
				j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
				j.Argv = append(j.Argv, t.Name())
			})
			oldProbe := pollIsProcessAliveFunc
			t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
			probes := 0
			pollIsProcessAliveFunc = func(pid int) bool {
				probes++
				if pid != 424242 || probes != 1 {
					t.Fatalf("unexpected liveness probe pid=%d count=%d", pid, probes)
				}
				j, err := LoadJournal(dir)
				if err != nil || j.State != "running" {
					t.Fatalf("initial journal must still be running: %+v, %v", j, err)
				}
				if rec := loadEvidenceRecordMap(evPath); rec["phase"] != "invoking" {
					t.Fatalf("initial evidence must still be invoking: %v", rec)
				}
				postClose := map[string]any{"postcondition_verdict": tc.verdict}
				if tc.verdict == "fail" {
					postClose["failures"] = []string{"recorded " + tc.name}
				}
				writeEvidenceFixture(t, tmp, "post_close", map[string]any{
					"run_id":             j.RunID,
					"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
					"invocation": map[string]any{"exit_code": tc.childExit, "timed_out": tc.timedOut},
					"post_close": postClose,
				})
				if tc.source == "journal_outcome" {
					terminalJournalFixture(j, tc.wantExit, OutcomeCompleted)
					j.PhaseWritten, j.ClassifierVerdict, j.EngineVerdict = "post_close", "CASCADE", "VERIFIED"
					j.SelectedClosePath, j.PostconditionVerdict = "cascade", tc.verdict
					if err := SaveJournal(dir, j); err != nil {
						t.Fatal(err)
					}
					if tc.exitRecord {
						if err := WriteExitRecord(dir, j.State, tc.wantExit, "post_close", nil); err != nil {
							t.Fatal(err)
						}
						var exit ExitRecord
						if err := readTrustedJSON(filepath.Join(dir, ExitFileName), &exit); err != nil || exit.ExitCode != ExitOK {
							t.Fatalf("terminal exit record not persisted: %+v, %v", exit, err)
						}
					}
				} else {
					if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"state":`), 0o600); err != nil {
						t.Fatal(err)
					}
					if _, err := LoadJournal(dir); err == nil {
						t.Fatal("meta.json must be unreadable during the re-read")
					}
				}
				return false
			}
			out := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if probes != 1 {
				t.Fatalf("race was not exercised: probes=%d", probes)
			}
			if out.ExitCode != tc.wantExit || derefString(out.OutcomeSource) != tc.source ||
				derefString(out.PostconditionVerdict) != tc.verdict ||
				derefString(out.PhaseWritten) != "post_close" ||
				derefString(out.ClassifierVerdict) != "CASCADE" ||
				derefString(out.EngineVerdict) != "VERIFIED" ||
				derefString(out.SelectedClosePath) != "cascade" ||
				out.RecoveryAvailable == nil || *out.RecoveryAvailable ||
				(tc.verdict == "fail" && !strings.Contains(strings.Join(out.Failures, "\n"), "recorded "+tc.name)) {
				stubMarker := ""
				for _, failure := range out.Failures {
					if failure == marker {
						stubMarker = failure
					}
				}
				if stubMarker == "" {
					t.Fatalf("wrong-reason RED: missing production sentinel %q; outcome=%+v", marker, out)
				}
				t.Fatalf("%s: want exit=%d source=%s verdict=%s recovery=false; got %+v", stubMarker, tc.wantExit, tc.source, tc.verdict, out)
			}
		})
	}
}

// TestPollCascadeCloseReReadsExitAndEvidenceWhenJournalStillRunning covers a wrapper that wrote exit.json or the
// post_close evidence record and exited before its final SaveJournal, so meta.json still reads running.
func TestPollCascadeCloseReReadsExitAndEvidenceWhenJournalStillRunning(t *testing.T) {
	cases := []struct {
		name         string
		exitCode     *int
		foreignExit  bool
		verdict      string
		postClose    bool
		childExit    int
		wantExit     int
		wantSource   string
		wantRecovery bool
		// noExitCode writes an exit.json for this run with state complete but no exit_code field.
		noExitCode bool
		// foreignEvidence stamps the post_close evidence with another run's id.
		foreignEvidence bool
		// bundleSummary records the failure only as post_close.bundle.summary, as executeSupervisedClose does.
		bundleSummary bool
	}{
		{name: "exit_record_only", exitCode: intPtr(ExitOK), wantExit: ExitOK, wantSource: "exit_record"},
		{name: "exit_record_failure_code", exitCode: intPtr(ExitPostconditionFailed), wantExit: ExitPostconditionFailed, wantSource: "exit_record"},
		{name: "post_close_evidence_pass", postClose: true, verdict: "pass", wantExit: ExitOK, wantSource: "evidence_record"},
		{name: "post_close_evidence_postcondition_fail", postClose: true, verdict: "fail", wantExit: ExitPostconditionFailed, wantSource: "evidence_record"},
		{name: "post_close_evidence_child_failure", postClose: true, verdict: "fail", childExit: 3, wantExit: ExitInvocationIndeterminate, wantSource: "evidence_record"},
		{name: "post_close_evidence_bundle_summary", postClose: true, verdict: "fail", bundleSummary: true, wantExit: ExitPostconditionFailed, wantSource: "evidence_record"},
		{name: "exit_record_wins_over_evidence", exitCode: intPtr(ExitOK), postClose: true, verdict: "pass", wantExit: ExitOK, wantSource: "exit_record"},
		{name: "foreign_run_exit_record_ignored", exitCode: intPtr(ExitOK), foreignExit: true, wantExit: ExitLocked, wantRecovery: true},
		{name: "exit_record_without_exit_code_ignored", noExitCode: true, wantExit: ExitLocked, wantRecovery: true},
		{name: "foreign_run_post_close_evidence_ignored", postClose: true, verdict: "pass", foreignEvidence: true, wantExit: ExitLocked, wantRecovery: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeEvidenceFixture(t, tmp, "invoking", nil)
			dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
				j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
			})
			oldProbe := pollIsProcessAliveFunc
			t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
			pollIsProcessAliveFunc = func(int) bool {
				j, err := LoadJournal(dir)
				if err != nil || j.State != "running" {
					t.Fatalf("journal must stay running: %+v, %v", j, err)
				}
				if tc.noExitCode {
					raw := `{"run_id":"` + j.RunID + `","state":"complete","phase_written":"invoking"}`
					if err := os.WriteFile(filepath.Join(dir, ExitFileName), []byte(raw), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if tc.exitCode != nil {
					if tc.foreignExit {
						if err := writeExitRecordFor(dir, "other-run", "complete", *tc.exitCode, "post_close", nil); err != nil {
							t.Fatal(err)
						}
					} else if err := WriteExitRecord(dir, "complete", *tc.exitCode, "post_close", nil); err != nil {
						t.Fatal(err)
					}
				}
				if tc.postClose {
					postClose := map[string]any{"postcondition_verdict": tc.verdict}
					if tc.verdict == "fail" && tc.bundleSummary {
						postClose["bundle"] = map[string]any{"summary": "recorded " + tc.name}
					} else if tc.verdict == "fail" {
						postClose["failures"] = []string{"recorded " + tc.name}
					}
					runID := j.RunID
					if tc.foreignEvidence {
						runID = "other-run"
					}
					writeEvidenceFixture(t, tmp, "post_close", map[string]any{
						"run_id":             runID,
						"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
						"invocation": map[string]any{"exit_code": tc.childExit, "timed_out": false},
						"post_close": postClose,
					})
				}
				return false
			}
			out := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if out.ExitCode != tc.wantExit || out.RecoveryAvailable == nil || *out.RecoveryAvailable != tc.wantRecovery {
				t.Fatalf("want exit=%d recovery=%v; got %+v", tc.wantExit, tc.wantRecovery, out)
			}
			if tc.wantSource != "" && derefString(out.OutcomeSource) != tc.wantSource {
				t.Fatalf("outcome source = %q, want %q", derefString(out.OutcomeSource), tc.wantSource)
			}
			if tc.postClose && tc.wantExit != ExitLocked {
				if derefString(out.PostconditionVerdict) != tc.verdict || derefString(out.PhaseWritten) != "post_close" && tc.wantSource == "evidence_record" {
					t.Fatalf("post_close verdict/phase not preserved: %+v", out)
				}
				if tc.verdict == "fail" && !strings.Contains(strings.Join(out.Failures, "\n"), "recorded "+tc.name) {
					t.Fatalf("recorded failures not preserved: %+v", out.Failures)
				}
			}
		})
	}
}

func TestPostCloseFailuresPrefersExplicitListThenBundleSummary(t *testing.T) {
	cases := []struct {
		name string
		rec  map[string]any
		want []string
	}{
		{"explicit list", map[string]any{"post_close": map[string]any{"postcondition_verdict": "fail", "failures": []any{"a", "b"}, "bundle": map[string]any{"summary": "s"}}}, []string{"a", "b"}},
		{"bundle summary on failure", map[string]any{"post_close": map[string]any{"postcondition_verdict": "fail", "bundle": map[string]any{"summary": "postcondition failed"}}}, []string{"postcondition failed"}},
		{"passing run records none", map[string]any{"post_close": map[string]any{"postcondition_verdict": "pass", "bundle": map[string]any{"summary": "ok"}}}, nil},
		{"no post_close", map[string]any{}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := postCloseFailures(tc.rec); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("postCloseFailures = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPollCascadeCloseRejectsForeignRunEvidenceWhenJournalReloadFails(t *testing.T) {
	tmp := t.TempDir()
	writeEvidenceFixture(t, tmp, "invoking", nil)
	dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
		j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
	})
	oldProbe := pollIsProcessAliveFunc
	t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
	pollIsProcessAliveFunc = func(int) bool {
		writeEvidenceFixture(t, tmp, "post_close", map[string]any{
			"run_id":             "other-run",
			"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
			"invocation": map[string]any{"exit_code": 0, "timed_out": false},
			"post_close": map[string]any{"postcondition_verdict": "pass"},
		})
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"state":`), 0o600); err != nil {
			t.Fatal(err)
		}
		return false
	}
	out := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if out.ExitCode == ExitOK || derefString(out.OutcomeSource) == "evidence_record" {
		t.Fatalf("foreign-run passing evidence must not produce a successful exit: %+v", out)
	}
	if out.ExitCode != ExitLocked {
		t.Fatalf("want exit %d, got %+v", ExitLocked, out)
	}
}

func TestPollCascadeCloseNeverStartedExitRecordKeepsRecoveryVisible(t *testing.T) {
	for _, tc := range []struct {
		name, phase string
		want        bool
	}{
		{"invoking phase leaves recovery available", "invoking", true},
		{"pre_close phase needs no recovery", "pre_close", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeEvidenceFixture(t, tmp, "invoking", nil)
			dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
				j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
			})
			oldProbe := pollIsProcessAliveFunc
			t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
			pollIsProcessAliveFunc = func(int) bool {
				if err := WriteExitRecord(dir, OutcomeNeverStarted, ExitInput, tc.phase, []string{neverStartedFailure}); err != nil {
					t.Fatal(err)
				}
				return false
			}
			out := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if out.ExitCode != ExitInput || out.RecoveryAvailable == nil || *out.RecoveryAvailable != tc.want {
				t.Fatalf("want exit=%d recovery=%v; got %+v", ExitInput, tc.want, out)
			}
		})
	}
}

func TestPollCascadeCloseUnreadableJournalStillHonorsSameRunTerminalExitRecord(t *testing.T) {
	tmp := t.TempDir()
	writeEvidenceFixture(t, tmp, "invoking", nil)
	dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
		j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
	})
	oldProbe := pollIsProcessAliveFunc
	t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
	pollIsProcessAliveFunc = func(int) bool {
		if err := WriteExitRecord(dir, "failed", ExitPostconditionFailed, "post_close", []string{"recorded postcondition failure"}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"state":`), 0o600); err != nil {
			t.Fatal(err)
		}
		return false
	}
	out := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if out.ExitCode != ExitPostconditionFailed || derefString(out.OutcomeSource) != "exit_record" ||
		out.RecoveryAvailable == nil || *out.RecoveryAvailable ||
		!strings.Contains(strings.Join(out.Failures, "\n"), "recorded postcondition failure") {
		t.Fatalf("a same-run terminal exit record must survive an unreadable journal re-read: %+v", out)
	}
}

func TestPollCascadeCloseResetsDeadWrapperObservationWhenRunIDChanges(t *testing.T) {
	tmp := t.TempDir()
	writeEvidenceFixture(t, tmp, "invoking", nil)
	dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
		j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
	})
	oldProbe := pollIsProcessAliveFunc
	t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
	var pids []int
	pollIsProcessAliveFunc = func(pid int) bool {
		pids = append(pids, pid)
		if len(pids) == 1 {
			// A retry replaces the journal between the dead-PID probe and the reload.
			j, err := LoadJournal(dir)
			if err != nil {
				t.Fatal(err)
			}
			j.RunID, j.WrapperPID = strings.Repeat("d", 32), 525252
			if err := SaveJournal(dir, j); err != nil {
				t.Fatal(err)
			}
			return false
		}
		return true
	}
	out := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if !reflect.DeepEqual(pids, []int{424242, 525252}) {
		t.Fatalf("the replacement run's wrapper must be probed afresh, got pids %v", pids)
	}
	if out.ExitCode != ExitStarted || out.RecoveryAvailable == nil || *out.RecoveryAvailable {
		t.Fatalf("a running retry must report in progress without recovery: %+v", out)
	}
}

func TestPollCascadeCloseExitRecordFallbackPopulatesFieldsFromSameRunEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, evidenceRun string
		wantFilled        bool
	}{
		{"same-run evidence supplies classifier engine and close path", "", true},
		{"foreign-run evidence is never used", "other-run", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeEvidenceFixture(t, tmp, "invoking", nil)
			dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
				j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
			})
			oldProbe := pollIsProcessAliveFunc
			t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
			pollIsProcessAliveFunc = func(int) bool {
				j, err := LoadJournal(dir)
				if err != nil {
					t.Fatal(err)
				}
				runID := tc.evidenceRun
				if runID == "" {
					runID = j.RunID
				}
				writeEvidenceFixture(t, tmp, "invoking", map[string]any{
					"run_id": runID, "classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
				})
				if err := WriteExitRecord(dir, "failed", ExitInvocationIndeterminate, "", []string{"recorded failure"}); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"state":`), 0o600); err != nil {
					t.Fatal(err)
				}
				return false
			}
			out := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if out.ExitCode != ExitInvocationIndeterminate || derefString(out.OutcomeSource) != "exit_record" {
				t.Fatalf("exit record must be honored: %+v", out)
			}
			filled := derefString(out.ClassifierVerdict) == "CASCADE" && derefString(out.EngineVerdict) == "VERIFIED" &&
				derefString(out.SelectedClosePath) == "cascade" && derefString(out.PhaseWritten) == "invoking"
			unfilled := out.ClassifierVerdict == nil && out.EngineVerdict == nil && out.SelectedClosePath == nil
			if tc.wantFilled && !filled || !tc.wantFilled && !unfilled {
				t.Fatalf("wantFilled=%v but got %+v", tc.wantFilled, out)
			}
		})
	}
}

func TestPollCascadeCloseRejectsExitRecordThroughSymlinkedJournalDir(t *testing.T) {
	tmp := t.TempDir()
	writeEvidenceFixture(t, tmp, "invoking", nil)
	dir := writeJournalFixture(t, tmp, func(j *CloseJournal) {
		j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
	})
	oldProbe := pollIsProcessAliveFunc
	t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
	skipped := false
	pollIsProcessAliveFunc = func(int) bool {
		if err := WriteExitRecord(dir, "complete", ExitOK, "post_close", nil); err != nil {
			t.Fatal(err)
		}
		moved := dir + "-moved"
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, dir); err != nil {
			skipped = true
			_ = os.Rename(moved, dir)
		}
		return false
	}
	out := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if skipped {
		t.Skip("symlink creation is not permitted in this environment")
	}
	if out.ExitCode == ExitOK || derefString(out.OutcomeSource) == "exit_record" {
		t.Fatalf("a terminal record behind a linked journal directory must not produce success: %+v", out)
	}
}

func intPtr(n int) *int { return &n }

func TestPollCascadeCloseGenuineDeadWrapperRemainsRecoverable(t *testing.T) {
	tmp := t.TempDir()
	writeEvidenceFixture(t, tmp, "invoking", nil)
	writeJournalFixture(t, tmp, func(j *CloseJournal) {
		j.State, j.WrapperPID, j.PhaseWritten = "running", 424242, "invoking"
	})
	oldProbe := pollIsProcessAliveFunc
	t.Cleanup(func() { pollIsProcessAliveFunc = oldProbe })
	probes := 0
	pollIsProcessAliveFunc = func(pid int) bool {
		probes++
		if pid != 424242 {
			t.Fatalf("unexpected wrapper pid %d", pid)
		}
		return false
	}
	out := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if probes != 1 || out.ExitCode != ExitLocked {
		t.Fatalf("genuine dead wrapper must retain exit 7: probes=%d outcome=%+v", probes, out)
	}
	expectBool(t, "recovery_available", out.RecoveryAvailable, true)
	expectField(t, "phase_written", out.PhaseWritten, "invoking")
	expectField(t, "outcome_source", out.OutcomeSource, nil)
}

// --- anti-fabrication helpers and PollCascadeClose ---

func TestLoadEvidenceRecordMap(t *testing.T) {
	tmp, _, _ := engineProbeWorkspace(t)

	if got := loadEvidenceRecordMap(filepath.Join(tmp, "absent.json")); got != nil {
		t.Errorf("a missing record must load as nil, got %v", got)
	}

	evPath := writeEvidenceFixture(t, tmp, "invoking", map[string]any{"engine_verdict": "VERIFIED"})
	got := loadEvidenceRecordMap(evPath)
	if got == nil || got["phase"] != "invoking" || got["engine_verdict"] != "VERIFIED" {
		t.Errorf("a regular JSON record must load with its fields, got %v", got)
	}

	bad := filepath.Join(tmp, "malformed.json")
	if err := os.WriteFile(bad, []byte(`{"phase":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadEvidenceRecordMap(bad); got != nil {
		t.Errorf("malformed JSON must load as nil, got %v", got)
	}
	if got := loadEvidenceRecordMap(tmp); got != nil {
		t.Errorf("a directory must load as nil, got %v", got)
	}

	link := filepath.Join(tmp, "link.json")
	if err := os.Symlink(evPath, link); err != nil {
		t.Logf("symlink subcase skipped: %v", err)
		return
	}
	if got := loadEvidenceRecordMap(link); got != nil {
		t.Errorf("a symlink must load as nil, got %v", got)
	}
}

func TestResolvePollPhaseWritten(t *testing.T) {
	invoking := map[string]any{"phase": "invoking"}
	postClose := map[string]any{"phase": "post_close"}
	cases := []struct {
		name string
		j    *CloseJournal
		rec  map[string]any
		want any
	}{
		{"never started rolls back to pre_close", &CloseJournal{State: "never_started"}, invoking, "pre_close"},
		{"post_write_failed outcome means only invoking exists", &CloseJournal{Outcome: OutcomePostWriteFailed}, nil, "invoking"},
		{"post_write_failed beats a recorded post_close phase", &CloseJournal{Outcome: OutcomePostWriteFailed, PhaseWritten: "post_close"}, nil, "invoking"},
		{"invoking record on disk", &CloseJournal{State: "spawned"}, invoking, "invoking"},
		{"journal recorded phase", &CloseJournal{PhaseWritten: "post_close"}, nil, "post_close"},
		{"legacy journal falls back to the record phase", &CloseJournal{State: "complete"}, postClose, "post_close"},
		{"nothing observed", &CloseJournal{State: "spawned"}, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectField(t, "phase_written", resolvePollPhaseWritten(tc.j, tc.rec), tc.want)
		})
	}
}

func TestInspectLockedPairRecoveryAvailable(t *testing.T) {
	runID := strings.Repeat("a", 32)
	cases := []struct {
		name  string
		setup func(t *testing.T, f recoverFixture)
		want  bool
	}{
		{"invoking record with a live lock owner", func(t *testing.T, f recoverFixture) {
			f.writeLock(t, os.Getpid(), CurrentHost(), "mutating", runID)
		}, false},
		{"invoking record with a provably dead lock owner", func(t *testing.T, f recoverFixture) {
			f.writeLock(t, 0, CurrentHost(), "mutating", runID)
		}, true},
		{"invoking record with a lock owned by another host (unknown liveness)", func(t *testing.T, f recoverFixture) {
			f.writeLock(t, 0, "some-other-host-"+CurrentHost(), "mutating", runID)
		}, false},
		{"invoking record with a torn lock", func(t *testing.T, f recoverFixture) {
			if err := os.MkdirAll(filepath.Dir(f.lockPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f.lockPath, []byte(`{"owner_pid":`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"invoking record without a lock", func(*testing.T, recoverFixture) {}, true},
		{"post_close record", func(t *testing.T, f recoverFixture) {
			writePostClose(t, f.tmp, runID, "completed")
		}, false},
		{"no record", func(t *testing.T, f recoverFixture) {
			if err := os.Remove(f.evPath); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRecoverFixture(t)
			tc.setup(t, f)
			if got := inspectLockedPairRecoveryAvailable(f.tmp, "050-S", "050-F", f.evPath); got != tc.want {
				t.Errorf("inspectLockedPairRecoveryAvailable = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPollCascadeCloseKeepsPollingWhenLockOwnerLivenessUnverified(t *testing.T) {
	t.Run("lock owned by another host is not reported recoverable", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.writeLock(t, 0, "some-other-host-"+CurrentHost(), "mutating", f.runID)
		out := PollCascadeClose(f.tmp, "050-S", "050-F", 0)
		if out.ExitCode != ExitStarted || out.RecoveryAvailable == nil || *out.RecoveryAvailable {
			t.Fatalf("an owner on another host may still be mutating: want exit %d with recovery_available=false, got %+v", ExitStarted, out)
		}
	})
	t.Run("provably dead same-host owner is still recoverable", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.writeLock(t, 0, CurrentHost(), "mutating", f.runID)
		out := PollCascadeClose(f.tmp, "050-S", "050-F", 0)
		if out.ExitCode != ExitLocked || out.RecoveryAvailable == nil || !*out.RecoveryAvailable {
			t.Fatalf("want exit %d with recovery_available=true, got %+v", ExitLocked, out)
		}
	})
}

func TestPollCascadeCloseNeverFabricatesUnobservedVerdictsOrPhase(t *testing.T) {
	type want struct {
		exit                                   int
		phase, classifier, engine, selected, v any
	}
	check := func(t *testing.T, out CascadeCloseOutcome, w want) {
		t.Helper()
		if out.ExitCode != w.exit {
			t.Errorf("exit = %d, want %d (%s)", out.ExitCode, w.exit, out.Message)
		}
		expectField(t, "phase_written", out.PhaseWritten, w.phase)
		expectField(t, "classifier_verdict", out.ClassifierVerdict, w.classifier)
		expectField(t, "engine_verdict", out.EngineVerdict, w.engine)
		expectField(t, "selected_close_path", out.SelectedClosePath, w.selected)
		expectField(t, "postcondition_verdict", out.PostconditionVerdict, w.v)
	}
	cascadeFields := map[string]any{"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade"}
	cleanInvocation := map[string]any{"exit_code": 0, "timed_out": false}

	t.Run("terminal journal without recorded verdicts", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeJournalFixture(t, tmp, func(j *CloseJournal) { terminalJournalFixture(j, ExitOK, OutcomeCompleted) })
		check(t, PollCascadeClose(tmp, "050-S", "050-F", 0), want{exit: ExitOK})
	})

	t.Run("post_write_failed journal with only the invoking record on disk", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "invoking", cascadeFields)
		writeJournalFixture(t, tmp, func(j *CloseJournal) {
			terminalJournalFixture(j, ExitPostWriteFailed, OutcomePostWriteFailed)
			j.PhaseWritten, j.ClassifierVerdict, j.EngineVerdict, j.SelectedClosePath = "invoking", "CASCADE", "VERIFIED", "cascade"
		})
		check(t, PollCascadeClose(tmp, "050-S", "050-F", 0), want{exit: ExitPostWriteFailed, phase: "invoking", classifier: "CASCADE", engine: "VERIFIED", selected: "cascade"})
	})

	t.Run("legacy post_write_failed journal falls back to the invoking record", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "invoking", cascadeFields)
		writeJournalFixture(t, tmp, func(j *CloseJournal) { terminalJournalFixture(j, ExitPostWriteFailed, OutcomePostWriteFailed) })
		check(t, PollCascadeClose(tmp, "050-S", "050-F", 0), want{exit: ExitPostWriteFailed, phase: "invoking", classifier: "CASCADE", engine: "VERIFIED", selected: "cascade"})
	})

	t.Run("post_close record without a journal or recorded verdicts", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "post_close", map[string]any{"invocation": cleanInvocation, "post_close": map[string]any{}})
		check(t, PollCascadeClose(tmp, "050-S", "050-F", 0), want{exit: ExitPostconditionFailed, phase: "post_close"})
	})

	t.Run("invoking record without a journal reports its recorded verdicts", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "invoking", cascadeFields)
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		check(t, out, want{exit: ExitLocked, phase: "invoking", classifier: "CASCADE", engine: "VERIFIED", selected: "cascade"})
		expectBool(t, "recovery_available", out.RecoveryAvailable, true)
	})

	t.Run("active wrapper with unobserved verdicts", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "invoking", nil)
		writeJournalFixture(t, tmp, func(j *CloseJournal) { j.State, j.WrapperPID = "spawned", os.Getpid() })
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		check(t, out, want{exit: ExitStarted, phase: "invoking"})
		expectBool(t, "recovery_available", out.RecoveryAvailable, false)
	})

	t.Run("dead wrapper with unobserved verdicts", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "invoking", nil)
		writeJournalFixture(t, tmp, func(j *CloseJournal) { j.State, j.WrapperPID = "spawned", 0 })
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		check(t, out, want{exit: ExitLocked, phase: "invoking"})
		expectBool(t, "recovery_available", out.RecoveryAvailable, true)
	})
}

// TestPollCascadeCloseRecordedFieldsAndRecoveryParity characterizes behavior that must survive the anti-fabrication
// change: recorded fields are read through, and recovery availability matches EvaluateRecoveryAvailability.
func TestPollCascadeCloseRecordedFieldsAndRecoveryParity(t *testing.T) {
	t.Run("terminal journal reads recorded fields through", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeJournalFixture(t, tmp, func(j *CloseJournal) {
			terminalJournalFixture(j, ExitOK, OutcomeCompleted)
			j.PhaseWritten, j.ClassifierVerdict, j.EngineVerdict, j.SelectedClosePath, j.PostconditionVerdict = "post_close", "CASCADE", "VERIFIED", "cascade", "pass"
		})
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		if out.ExitCode != ExitOK || out.OutcomeSource == nil || *out.OutcomeSource != "journal_outcome" ||
			out.PhaseWritten == nil || *out.PhaseWritten != "post_close" ||
			out.ClassifierVerdict == nil || *out.ClassifierVerdict != "CASCADE" ||
			out.EngineVerdict == nil || *out.EngineVerdict != "VERIFIED" ||
			out.SelectedClosePath == nil || *out.SelectedClosePath != "cascade" ||
			out.PostconditionVerdict == nil || *out.PostconditionVerdict != "pass" {
			t.Fatalf("recorded journal fields must be read through, got %+v", out)
		}
	})

	t.Run("post_close record with a passing verdict", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		writeEvidenceFixture(t, tmp, "post_close", map[string]any{
			"classifier_verdict": "CASCADE", "engine_verdict": "VERIFIED", "selected_close_path": "cascade",
			"invocation": map[string]any{"exit_code": 0, "timed_out": false},
			"post_close": map[string]any{"postcondition_verdict": "pass"},
		})
		out := PollCascadeClose(tmp, "050-S", "050-F", 0)
		if out.ExitCode != ExitOK || out.OutcomeSource == nil || *out.OutcomeSource != "evidence_record" ||
			out.PostconditionVerdict == nil || *out.PostconditionVerdict != "pass" {
			t.Fatalf("want exit 0 from the evidence record, got %+v", out)
		}
	})

	t.Run("post_close record derives the exit code from its recorded invocation facts", func(t *testing.T) {
		cases := []struct {
			name       string
			invocation any
			verdict    string
			recovered  bool
			want       int
		}{
			{"timed out with a passing verdict", map[string]any{"exit_code": 124, "timed_out": true}, "pass", false, ExitInvocationIndeterminate},
			{"timed out with a failing verdict", map[string]any{"exit_code": 124, "timed_out": true}, "fail", false, ExitInvocationIndeterminate},
			{"non-zero child exit", map[string]any{"exit_code": 3, "timed_out": false}, "fail", false, ExitInvocationIndeterminate},
			{"postcondition failure with a clean child", map[string]any{"exit_code": 0, "timed_out": false}, "fail", false, ExitPostconditionFailed},
			{"clean child and passing verdict", map[string]any{"exit_code": 0, "timed_out": false}, "pass", false, ExitOK},
			{"missing invocation object", nil, "pass", false, ExitInvocationIndeterminate},
			{"missing exit code", map[string]any{"timed_out": false}, "fail", false, ExitInvocationIndeterminate},
			{"missing timed_out", map[string]any{"exit_code": 0}, "pass", false, ExitInvocationIndeterminate},
			{"unknown facts", map[string]any{"exit_code": "unknown", "timed_out": "unknown"}, "pass", false, ExitInvocationIndeterminate},
			{"recovered record with unknown facts keeps the observed verdict", map[string]any{"exit_code": "unknown", "timed_out": "unknown"}, "pass", true, ExitOK},
			{"recovered record with a recorded timeout", map[string]any{"exit_code": 124, "timed_out": true}, "pass", true, ExitInvocationIndeterminate},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tmp, _, _ := engineProbeWorkspace(t)
				extra := map[string]any{"post_close": map[string]any{"postcondition_verdict": tc.verdict}}
				if tc.invocation != nil {
					extra["invocation"] = tc.invocation
				}
				if tc.recovered {
					extra["recovery"] = map[string]any{"recovered": true}
				}
				writeEvidenceFixture(t, tmp, "post_close", extra)
				if out := PollCascadeClose(tmp, "050-S", "050-F", 0); out.ExitCode != tc.want {
					t.Errorf("exit = %d, want %d (%s)", out.ExitCode, tc.want, out.Message)
				}
			})
		}
	})

	owners := map[string]func(t *testing.T, f recoverFixture){
		"live owner": func(t *testing.T, f recoverFixture) {
			f.writeLock(t, os.Getpid(), CurrentHost(), "mutating", f.runID)
		},
		"dead owner": func(t *testing.T, f recoverFixture) { f.writeLock(t, 0, CurrentHost(), "mutating", f.runID) },
		"torn lock": func(t *testing.T, f recoverFixture) {
			if err := os.MkdirAll(filepath.Dir(f.lockPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f.lockPath, []byte(`{"owner_pid":`), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"no lock": func(*testing.T, recoverFixture) {},
	}
	for name, setup := range owners {
		t.Run("invoking record with "+name, func(t *testing.T) {
			f := newRecoverFixture(t)
			setup(t, f)
			lock, locked, _ := ObservePairLock(f.tmp, "050-S", "050-F")
			var liveness LivenessReport
			if lock != nil {
				liveness = CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
			}
			wantAvail, _ := EvaluateRecoveryAvailability("invoking", locked, lock, liveness, nil)
			out := PollCascadeClose(f.tmp, "050-S", "050-F", 0)
			if out.RecoveryAvailable == nil || *out.RecoveryAvailable != wantAvail {
				t.Fatalf("recovery_available = %v, want %v (%+v)", derefBool(out.RecoveryAvailable), wantAvail, out)
			}
			wantExit := ExitLocked
			if !wantAvail && locked {
				wantExit = ExitStarted
			}
			if out.ExitCode != wantExit {
				t.Fatalf("exit = %d, want %d (%+v)", out.ExitCode, wantExit, out)
			}
		})
	}
}

// --- torn-lock refusal in RunClassifyOnly ---

func TestRunClassifyOnlyFailsClosedOnTornOrSymlinkLock(t *testing.T) {
	plants := map[string]func(t *testing.T, lockPath string){
		"truncated json": func(t *testing.T, lockPath string) {
			if err := os.WriteFile(lockPath, []byte(`{"run_id":`), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"empty file": func(t *testing.T, lockPath string) {
			if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"directory in place of the lock": func(t *testing.T, lockPath string) {
			if err := os.Mkdir(lockPath, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"symlink": func(t *testing.T, lockPath string) {
			target := lockPath + ".target"
			if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, lockPath); err != nil {
				t.Skipf("cannot create a symlink on this host: %v", err)
			}
		},
	}
	for name, plant := range plants {
		for _, replace := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/classify-only", true: "/replace-pre-close"}[replace], func(t *testing.T) {
				tmp, _, _ := engineProbeWorkspace(t)
				lockPath := LockFilePath(tmp, "050-S", "050-F")
				if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
					t.Fatal(err)
				}
				plant(t, lockPath)
				if lock, locked, _ := ObservePairLock(tmp, "050-S", "050-F"); !locked || lock != nil {
					t.Fatalf("harness precondition: lock must observe as locked with no readable lock, got locked=%v lock=%+v", locked, lock)
				}

				out := RunClassifyOnly(tmp, "050-S", "050-F", strings.Repeat("b", 40), testResolvedBinary(), replace)
				if out.ExitCode != ExitLocked {
					t.Errorf("exit = %d, want %d (%s)", out.ExitCode, ExitLocked, out.Message)
				}
				if !strings.Contains(out.Message, "unreadable, torn, or a symlink") {
					t.Errorf("message must name the unreadable/torn/symlink lock, got %q", out.Message)
				}
				evPath, _ := BuildEvidencePath(tmp, "050-S", "050-F")
				if _, err := os.Stat(evPath); !os.IsNotExist(err) {
					t.Errorf("no evidence record may be written while the lock is unreadable (stat err=%v)", err)
				}
			})
		}
	}
}

// TestRunClassifyOnlyRefusesLiveLockCharacterization pins the existing refusal for a readable live lock.
func TestRunClassifyOnlyRefusesLiveLockCharacterization(t *testing.T) {
	f := newRecoverFixture(t)
	before := f.writeLock(t, os.Getpid(), CurrentHost(), "mutating", f.runID)
	evBefore, _ := os.ReadFile(f.evPath)

	out := RunClassifyOnly(f.tmp, "050-S", "050-F", strings.Repeat("b", 40), testResolvedBinary(), true)
	if out.ExitCode != ExitLocked || !strings.Contains(out.Message, "already held by PID") {
		t.Fatalf("want exit 7 naming the holder, got %+v", out)
	}
	if after, err := os.ReadFile(f.lockPath); err != nil || string(after) != string(before) {
		t.Fatalf("a refused run must leave the foreign lock byte-identical (err=%v)", err)
	}
	if evAfter, _ := os.ReadFile(f.evPath); string(evAfter) != string(evBefore) {
		t.Fatalf("a refused run must leave the evidence record untouched")
	}
}

// --- lock-first ordering ---

func TestRunClassifyOnlyHoldsPairLockWhileClassifying(t *testing.T) {
	cases := []struct {
		name     string
		replace  bool
		prior    bool
		wantMode string
	}{
		{"classify-only", false, false, "classify_only"},
		{"replace-pre-close over a pre_close record", true, true, "replace_pre_close"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp, _, _ := engineProbeWorkspace(t)
			sha := strings.Repeat("b", 40)
			if tc.prior {
				if out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false); out.ExitCode != ExitOK {
					t.Fatalf("harness precondition: prior pre_close record, got %+v", out)
				}
			}

			orig := gates.ProbeBacklogitVersionFunc
			t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = orig })
			probes := 0
			gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
				probes++
				lock, locked, _ := ObservePairLock(tmp, "050-S", "050-F")
				if !locked || lock == nil || lock.OwnerPID != os.Getpid() || lock.Mode != tc.wantMode {
					t.Errorf("the pair lock must be held (mode %q) while classifying, observed locked=%v lock=%+v", tc.wantMode, locked, lock)
				}
				return "1.13.0", "5d47e8d", 5 * time.Millisecond, nil
			}

			out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), tc.replace)
			if out.ExitCode != ExitOK || probes == 0 {
				t.Fatalf("harness precondition: want exit 0 with an engine probe, got %+v (probes=%d)", out, probes)
			}
			if _, locked, _ := ObservePairLock(tmp, "050-S", "050-F"); locked {
				t.Errorf("the pair lock must be released when classification returns")
			}
		})
	}
}

func TestRunCascadeCloseRefusesOnLockBeforeReadingEvidence(t *testing.T) {
	type tc struct {
		name         string
		ownerPID     int
		prepare      func(t *testing.T, f recoverFixture)
		wantRecovery bool
		wantLockMsg  bool
	}
	malformed := func(t *testing.T, f recoverFixture) {
		if err := os.WriteFile(f.evPath, []byte(`{"phase":`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	postClose := func(t *testing.T, f recoverFixture) { writePostClose(t, f.tmp, f.runID, "completed") }
	keep := func(*testing.T, recoverFixture) {}
	cases := []tc{
		{"live owner with a malformed record", os.Getpid(), malformed, false, true},
		{"live owner with an invoking record", os.Getpid(), keep, false, true},
		{"live owner with a finalized post_close record", os.Getpid(), postClose, false, true},
		{"dead owner with an invoking record", 0, keep, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRecoverFixture(t)
			c.prepare(t, f)
			lockBefore := f.writeLock(t, c.ownerPID, CurrentHost(), "mutating", f.runID)
			evBefore, _ := os.ReadFile(f.evPath)
			qDir := filepath.Join(f.tmp, ".backlogit", "queue")
			aDir := filepath.Join(f.tmp, ".backlogit", "archive")
			execs := stubShip(t, qDir, aDir)

			out := RunCascadeClose(RunCascadeCloseOptions{Workspace: f.tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
			if out.ExitCode != ExitLocked || *execs != 0 {
				t.Errorf("want exit 7 without executing the ship, got %+v (execs=%d)", out, *execs)
			}
			if c.wantLockMsg && !strings.Contains(out.Message, "already held") {
				t.Errorf("the refusal must come from the pair lock, got %q", out.Message)
			}
			expectBool(t, "recovery_available", out.RecoveryAvailable, c.wantRecovery)
			if after, err := os.ReadFile(f.lockPath); err != nil || string(after) != string(lockBefore) {
				t.Errorf("the foreign lock must stay byte-identical (err=%v)", err)
			}
			if evAfter, _ := os.ReadFile(f.evPath); string(evAfter) != string(evBefore) {
				t.Errorf("the evidence record must stay untouched")
			}
		})
	}
}

// TestRunCascadeCloseRefusesFinalizedOrInvokingRecordAndLeavesNoLock characterizes the refusal and lock hygiene
// for an unlocked pair, which must hold once the lock is taken first.
func TestRunCascadeCloseRefusesFinalizedOrInvokingRecordAndLeavesNoLock(t *testing.T) {
	cases := map[string]struct {
		prepare      func(t *testing.T, f recoverFixture)
		wantRecovery bool
	}{
		"invoking":   {func(*testing.T, recoverFixture) {}, true},
		"post_close": {func(t *testing.T, f recoverFixture) { writePostClose(t, f.tmp, f.runID, "completed") }, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newRecoverFixture(t)
			c.prepare(t, f)
			evBefore, _ := os.ReadFile(f.evPath)
			execs := stubShip(t, filepath.Join(f.tmp, ".backlogit", "queue"), filepath.Join(f.tmp, ".backlogit", "archive"))

			out := RunCascadeClose(RunCascadeCloseOptions{Workspace: f.tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
			if out.ExitCode != ExitLocked || *execs != 0 || out.RecoveryAvailable == nil || *out.RecoveryAvailable != c.wantRecovery {
				t.Fatalf("want exit 7 with recovery_available=%v and no execution, got %+v (execs=%d)", c.wantRecovery, out, *execs)
			}
			if evAfter, _ := os.ReadFile(f.evPath); string(evAfter) != string(evBefore) {
				t.Fatalf("the evidence record must stay untouched")
			}
			if _, err := os.Stat(f.lockPath); !os.IsNotExist(err) {
				t.Fatalf("no pair lock may remain after a refusal (stat err=%v)", err)
			}
		})
	}
}

// --- journal phase and finalization wiring ---

func TestRunCascadeCloseRecordsJournalPhaseWritten(t *testing.T) {
	sha := strings.Repeat("b", 40)
	run := func(tmp string) CascadeCloseOutcome {
		return RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
	}

	t.Run("finalized post_close", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		out := run(tmp)
		if out.ExitCode != ExitOK || out.JournalPath == nil {
			t.Fatalf("harness precondition: want exit 0, got %+v", out)
		}
		j, err := LoadJournal(*out.JournalPath)
		if err != nil {
			t.Fatal(err)
		}
		if j.PhaseWritten != "post_close" {
			t.Errorf("journal.phase_written = %q, want post_close", j.PhaseWritten)
		}
	})

	t.Run("post_close write failure leaves only invoking and records no postcondition verdict", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		stubShip(t, qDir, aDir)
		inner := ExecuteShipSubprocessFunc
		evPath, _ := BuildEvidencePath(tmp, "050-S", "050-F")
		ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
			rc, so, se, to := inner(argv, cwd, timeout)
			// A directory in place of the record makes the post_close write fail.
			_ = os.Remove(evPath)
			_ = os.Mkdir(evPath, 0o755)
			return rc, so, se, to
		}

		out := run(tmp)
		if out.ExitCode != ExitPostWriteFailed || out.JournalPath == nil {
			t.Fatalf("harness precondition: want exit 8, got %+v", out)
		}
		j, err := LoadJournal(*out.JournalPath)
		if err != nil {
			t.Fatal(err)
		}
		if j.PhaseWritten != "invoking" || j.ClassifierVerdict != "CASCADE" || j.EngineVerdict != "VERIFIED" ||
			j.SelectedClosePath != "cascade" || j.PostconditionVerdict != "" || j.Outcome != OutcomePostWriteFailed {
			t.Errorf("journal must record phase invoking with the cascade verdicts and no postcondition verdict, got %+v", j)
		}

		poll := PollCascadeClose(tmp, "050-S", "050-F", 0)
		if poll.ExitCode != ExitPostWriteFailed {
			t.Errorf("poll exit = %d, want %d", poll.ExitCode, ExitPostWriteFailed)
		}
		expectField(t, "poll phase_written", poll.PhaseWritten, "invoking")
		expectField(t, "poll postcondition_verdict", poll.PostconditionVerdict, nil)
	})
}

func TestRunCascadeCloseInvokesSessionTransition(t *testing.T) {
	tmp, qDir, aDir := engineProbeWorkspace(t)
	stubShip(t, qDir, aDir)
	called := false
	out := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
		MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship",
		Resolved: testResolvedBinary(), Timeout: 60,
		SessionTransitionFunc: func(context.Context) error {
			called = true
			return nil
		},
	})
	if out.ExitCode != ExitOK || !called {
		t.Fatalf("cascade transition called=%v outcome=%+v", called, out)
	}
}

func TestRunCascadeClosePersistsFailedSessionTransition(t *testing.T) {
	tmp, qDir, aDir := engineProbeWorkspace(t)
	execs := stubShip(t, qDir, aDir)
	opts := RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
		MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship",
		Resolved: testResolvedBinary(), Timeout: 60,
		SessionTransitionFunc: func(context.Context) error {
			return errors.New("lease transition failed")
		},
	}
	out := RunCascadeClose(opts)
	if out.ExitCode != ExitPostconditionFailed || out.PostconditionVerdict == nil || *out.PostconditionVerdict != "pass" ||
		out.RecoveryAvailable == nil || !*out.RecoveryAvailable {
		t.Fatalf("failed cascade transition outcome=%+v", out)
	}
	evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
	if err != nil {
		t.Fatal(err)
	}
	record := loadEvidenceRecordMap(evPath)
	post, _ := record["post_close"].(map[string]any)
	if post["session_transition"] != "pending" {
		t.Fatalf("cascade transition was not retained as pending: %+v", record)
	}
	journal, err := LoadJournal(JournalDir(tmp, "050-S", "050-F"))
	if err != nil {
		t.Fatal(err)
	}
	if journal.State != "transition_pending" || journal.PhaseWritten != "post_close" || journal.PostconditionVerdict != "pass" {
		t.Fatalf("cascade journal is not recoverable: %+v", journal)
	}

	transitionCalls := 0
	opts.SessionTransitionFunc = func(context.Context) error {
		transitionCalls++
		return nil
	}
	retry := RunCascadeClose(opts)
	if retry.ExitCode != ExitOK || !retry.Recovered || transitionCalls != 1 || *execs != 1 {
		t.Fatalf("pending cascade transition did not recover without remutation: retry=%+v calls=%d execs=%d", retry, transitionCalls, *execs)
	}
	recovered := loadEvidenceRecordMap(evPath)
	recoveredPost, _ := recovered["post_close"].(map[string]any)
	if recoveredPost["session_transition"] != "complete" {
		t.Fatalf("recovered cascade transition is not complete: %+v", recovered)
	}
}

func TestDetachedCloseWithDispositionsHasNoSideEffects(t *testing.T) {
	ws := t.TempDir()
	for _, out := range []CascadeCloseOutcome{
		RunCascadeClose(RunCascadeCloseOptions{Workspace: ws, Detach: true, ApplyLinkedDispositions: true}),
		RunCloseBundle(t.Context(), CloseBundleOptions{Workspace: ws, Detach: true, ApplyLinkedDispositions: true}),
	} {
		if out.ExitCode != ExitInput || !strings.Contains(out.Message, "detached close") {
			t.Fatalf("unsupported detached close = %+v", out)
		}
	}
	entries, err := os.ReadDir(ws)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unsupported close wrote state: %v, %v", entries, err)
	}
}

func TestNativeCloseRejectsUncertifiedEngineOrUnreadableBaselineBeforeArchival(t *testing.T) {
	if !backlogexec.CloseBaselineSupported() {
		t.Skip("this platform has no certified Backlogit close build")
	}
	for _, tt := range []struct {
		name, want string
	}{
		{"version drift", "requires workspace Backlogit"},
		{"unreadable stash", "preflight backlog evidence"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ws, queue, archive := linkedDeliberationWorkspace(t)
			execs := stubShip(t, queue, archive)
			if tt.name == "version drift" {
				stubProbe(t, probeResult{version: "1.14.0", commit: backlogexec.CloseCommit})
			} else {
				stubProbe(t, probeResult{version: backlogexec.CloseVersion, commit: backlogexec.CloseCommit})
				if err := os.Mkdir(filepath.Join(filepath.Dir(queue), "stash.jsonl"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			result := RunCascadeClose(RunCascadeCloseOptions{
				Workspace: ws, ShipmentID: "050-S", FeatureID: "050-F",
				MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship",
				Resolved: testResolvedBinary(), Timeout: 60, ApplyLinkedDispositions: true,
			})
			if result.ExitCode != ExitInput || !strings.Contains(result.Message, tt.want) || *execs != 0 {
				t.Fatalf("preflight = %+v, engine invocations = %d", result, *execs)
			}
		})
	}
}

func TestNativeCloseRefusesAnUncertifiedExecutableBeforeAnyMutation(t *testing.T) {
	if !backlogexec.CloseBaselineSupported() {
		t.Skip("this platform has no certified Backlogit close build")
	}
	blob := filepath.Join(t.TempDir(), "backlogit")
	if err := os.WriteFile(blob, []byte("fake bytes, not a Backlogit build"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, want, sha string
		probe           func(string, time.Duration) (string, string, time.Duration, error)
	}{
		{"unidentifiable byte blob", "probe workspace Backlogit for close", "c", gates.ProbeBacklogitVersionCLI},
		{"certified version with an uncertified commit", "requires workspace Backlogit", "c", func(string, time.Duration) (string, string, time.Duration, error) {
			return backlogexec.CloseVersion, "deadbee", time.Millisecond, nil
		}},
		{"certified version and commit with an untrusted digest", "not a certified build", "d", func(string, time.Duration) (string, string, time.Duration, error) {
			return backlogexec.CloseVersion, backlogexec.CloseCommit, time.Millisecond, nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ws, queue, archive := linkedDeliberationWorkspace(t)
			execs := stubShip(t, queue, archive)
			orig := gates.ProbeBacklogitVersionFunc
			t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = orig })
			gates.ProbeBacklogitVersionFunc = tt.probe
			resolved := ResolvedBinary{Path: blob, SHA256: strings.Repeat(tt.sha, 64)}
			out := RunCascadeClose(RunCascadeCloseOptions{
				Workspace: ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
				Message: "Ship", Author: "ship", Resolved: resolved, Timeout: 60, ApplyLinkedDispositions: true,
			})
			if out.ExitCode != ExitInput || !strings.Contains(out.Message, tt.want) || *execs != 0 {
				t.Fatalf("close = %+v, engine invocations = %d", out, *execs)
			}
		})
	}
}

func TestNativeCloseBundleRefusesOlderPendingEvidenceWithoutReplaying(t *testing.T) {
	tmp, qDir, aDir := engineProbeWorkspace(t)
	execs := stubShip(t, qDir, aDir)
	merge := strings.Repeat("b", 40)
	first := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
		MergeSHA: merge, Message: "Ship", Author: "ship",
		Resolved: testResolvedBinary(), Timeout: 60,
		SessionTransitionFunc: func(context.Context) error { return errors.New("session transition interrupted") },
	})
	if first.ExitCode != ExitPostconditionFailed {
		t.Fatalf("first close = %+v", first)
	}
	transitioned := 0
	out := RunCloseBundle(t.Context(), CloseBundleOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: merge, NativeShipOnly: true,
		SessionTransitionFunc: func(context.Context) error { transitioned++; return nil },
	})
	if out.ExitCode != ExitPostconditionFailed || !strings.Contains(out.Message, "lacks verified linked dispositions") ||
		transitioned != 0 || *execs != 1 {
		t.Fatalf("old evidence was not refused: %+v, session transitions = %d, engine invocations = %d", out, transitioned, *execs)
	}
}

func TestRunCascadeCloseRecoversDurableCompleteTransitionWithStaleJournal(t *testing.T) {
	for _, staleState := range []string{"transition_pending", "spawned"} {
		t.Run(staleState, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			execs := stubShip(t, qDir, aDir)
			opts := RunCascadeCloseOptions{
				Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
				MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship",
				Resolved: testResolvedBinary(), Timeout: 60,
				SessionTransitionFunc: func(context.Context) error {
					return errors.New("leave transition recoverable")
				},
			}
			first := RunCascadeClose(opts)
			if first.ExitCode != ExitPostconditionFailed {
				t.Fatalf("first close = %+v", first)
			}
			evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
			if err != nil {
				t.Fatal(err)
			}
			record := loadEvidenceRecordMap(evPath)
			post := record["post_close"].(map[string]any)
			post["session_transition"] = "complete"
			delete(post, "session_transition_error")
			delete(post, "failures")
			record["completed_at"] = UTCNow()
			if _, err := WriteEvidenceRecord(tmp, "050-S", "050-F", record); err != nil {
				t.Fatal(err)
			}
			jDir := JournalDir(tmp, "050-S", "050-F")
			journal, err := LoadJournal(jDir)
			if err != nil {
				t.Fatal(err)
			}
			journal.State = staleState
			journal.Outcome = "session_transition_pending"
			journal.ExitCode = nil
			if err := SaveJournal(jDir, journal); err != nil {
				t.Fatal(err)
			}

			transitionCalls := 0
			opts.SessionTransitionFunc = func(context.Context) error {
				transitionCalls++
				return errors.New("completed transition must not replay")
			}
			retry := RunCascadeClose(opts)
			if retry.ExitCode != ExitOK || !retry.Recovered || transitionCalls != 0 || *execs != 1 {
				t.Fatalf("durable complete recovery = %+v, transition calls = %d, execs = %d", retry, transitionCalls, *execs)
			}
			finalJournal, err := LoadJournal(jDir)
			if err != nil {
				t.Fatal(err)
			}
			if finalJournal.State != "complete" || finalJournal.Outcome != OutcomeCompleted ||
				finalJournal.ExitCode == nil || *finalJournal.ExitCode != ExitOK {
				t.Fatalf("stale journal was not finalized: %+v", finalJournal)
			}
		})
	}
}

func TestRunCascadeCloseRecoversAfterSuccessfulSessionTransitionCrash(t *testing.T) {
	for _, tc := range []struct {
		name        string
		closureMode string
		sha         string
	}{
		{name: "split", sha: strings.Repeat("b", 40)},
		{name: "in_branch", closureMode: "in_branch", sha: strings.Repeat("c", 40)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			execs := stubShip(t, qDir, aDir)
			transitionCompleted := false
			opts := RunCascadeCloseOptions{
				Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F",
				MergeSHA: tc.sha, ClosureMode: tc.closureMode, LastCodeAffectingHead: tc.sha,
				Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60,
				SessionTransitionFunc: func(context.Context) error {
					transitionCompleted = true
					panic("simulated crash after session transition")
				},
			}
			func() {
				defer func() {
					if recover() != "simulated crash after session transition" {
						t.Fatal("missing simulated crash")
					}
				}()
				RunCascadeClose(opts)
			}()

			transitionCalls := 0
			opts.SessionTransitionFunc = func(context.Context) error {
				transitionCalls++
				if !transitionCompleted {
					return errors.New("session transition did not survive crash")
				}
				return nil
			}
			out := RunCascadeClose(opts)
			if out.ExitCode != ExitOK || !out.Recovered || transitionCalls != 1 || *execs != 1 {
				t.Fatalf("successful transition crash did not recover idempotently: outcome=%+v calls=%d execs=%d", out, transitionCalls, *execs)
			}
		})
	}
}

// TestCascadeCloseExitAndOutcomeMatchDeriveCloseExitCode characterizes the exit/outcome mapping that
// RunCascadeClose must keep when it adopts DeriveCloseExitCode.
func TestCascadeCloseExitAndOutcomeMatchDeriveCloseExitCode(t *testing.T) {
	sha := strings.Repeat("b", 40)
	zero, two, timeoutRC := 0, 2, 124
	cases := []struct {
		name      string
		ship      func(t *testing.T, qDir, aDir string)
		timedOut  bool
		childExit *int
		verdict   string
	}{
		{"timed out", func(t *testing.T, _, _ string) {
			ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) { return 124, "", "", true }
		}, true, &timeoutRC, "fail"},
		{"child failed", func(t *testing.T, _, _ string) {
			ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) { return 2, "", "boom", false }
		}, false, &two, "fail"},
		{"postcondition failed", func(t *testing.T, _, _ string) {
			ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) { return 0, "{}", "", false }
		}, false, &zero, "fail"},
		{"completed", func(t *testing.T, qDir, aDir string) { stubShip(t, qDir, aDir) }, false, &zero, "pass"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp, qDir, aDir := engineProbeWorkspace(t)
			orig := ExecuteShipSubprocessFunc
			t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
			c.ship(t, qDir, aDir)
			wantExit, wantOutcome := DeriveCloseExitCode("post_close", c.timedOut, c.childExit, c.verdict, false, false)

			out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
			if out.ExitCode != wantExit || out.JournalPath == nil {
				t.Fatalf("exit = %d, want %d (%+v)", out.ExitCode, wantExit, out)
			}
			j, err := LoadJournal(*out.JournalPath)
			if err != nil {
				t.Fatal(err)
			}
			if j.Outcome != wantOutcome || j.ExitCode == nil || *j.ExitCode != wantExit {
				t.Fatalf("journal outcome=%q exit=%v, want %q/%d", j.Outcome, j.ExitCode, wantOutcome, wantExit)
			}
			poll := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if poll.ExitCode != wantExit {
				t.Fatalf("poll exit = %d, want %d (%+v)", poll.ExitCode, wantExit, poll)
			}
		})
	}
}

// --- subprocess group and WaitDelay ---

func TestNewShipCommandSetsWaitDelay(t *testing.T) {
	cmd := newShipCommand(t.Context(), []string{"backlogit", "shipment", "ship", "050-S"}, "some-dir")
	if cmd.Dir != "some-dir" || len(cmd.Args) != 4 {
		t.Fatalf("harness precondition: argv and cwd must be forwarded, got dir=%q args=%v", cmd.Dir, cmd.Args)
	}
	if cmd.WaitDelay != KillWaitDuration {
		t.Errorf("cmd.WaitDelay = %v, want KillWaitDuration (%v) so pipe-inheriting children cannot hang Wait", cmd.WaitDelay, KillWaitDuration)
	}
}

const (
	shipHelperEnv        = "GSD_SHIPMENTCLOSE_SHIP_HELPER"
	shipHelperPIDFileEnv = "GSD_SHIPMENTCLOSE_SHIP_HELPER_PIDFILE"
)

// TestShipSubprocessHelperProcess is the child body for the subprocess tests; it is a no-op unless the helper env
// var selects a role.
func TestShipSubprocessHelperProcess(t *testing.T) {
	startGrandchild := func(role string) {
		grandchild := exec.Command(os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$")
		grandchild.Env = append(os.Environ(), shipHelperEnv+"="+role)
		grandchild.Stdout, grandchild.Stderr = os.Stdout, os.Stderr
		if err := grandchild.Start(); err != nil {
			t.Fatal(err)
		}
	}
	switch os.Getenv(shipHelperEnv) {
	case "parent":
		startGrandchild("grandchild")
		time.Sleep(60 * time.Second)
	case "grandchild":
		if p := os.Getenv(shipHelperPIDFileEnv); p != "" {
			_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o600)
		}
		time.Sleep(15 * time.Second)
	case "parent-exits":
		startGrandchild("grandchild-short")
	case "parent-fails":
		startGrandchild("grandchild")
		os.Exit(3)
	case "parent-succeeds-quiet":
		// The grandchild's stdio is not inherited, so the parent exits 0 without any pipe keeping Wait open.
		grandchild := exec.Command(os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$")
		grandchild.Env = append(os.Environ(), shipHelperEnv+"=grandchild")
		if err := grandchild.Start(); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(os.Getenv(shipHelperPIDFileEnv)); err == nil {
				break
			}
		}
	case "grandchild-short":
		if p := os.Getenv(shipHelperPIDFileEnv); p != "" {
			_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o600)
		}
		time.Sleep(8 * time.Second)
	}
}

func TestExecuteShipSubprocessKillsChildHoldingPipesOnTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv(shipHelperEnv, "parent")
	t.Setenv(shipHelperPIDFileEnv, pidFile)
	timeout := 5 * time.Second
	type result struct {
		rc       int
		timedOut bool
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		rc, _, _, timedOut := executeShipSubprocessDefault([]string{os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$"}, ".", timeout)
		done <- result{rc, timedOut}
	}()

	// The grandchild must be running before the timeout fires for the tree kill to be observable.
	var grandchildPID int
	for deadline := time.Now().Add(timeout - time.Second); grandchildPID == 0; time.Sleep(20 * time.Millisecond) {
		if raw, err := os.ReadFile(pidFile); err == nil {
			grandchildPID, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		}
		if grandchildPID == 0 && time.Now().After(deadline) {
			t.Fatalf("harness defect: the grandchild never recorded its PID")
		}
	}

	select {
	case r := <-done:
		limit := timeout + KillWaitDuration/2
		if elapsed := time.Since(start); elapsed > limit {
			t.Errorf("returned after %v, want within %v: killing the whole tree must close the pipes without waiting out WaitDelay", elapsed, limit)
		}
		if !r.timedOut || r.rc != 124 {
			t.Errorf("want timed-out exit 124, got rc=%d timedOut=%v", r.rc, r.timedOut)
		}
	case <-time.After(timeout + KillWaitDuration + 2*time.Second):
		t.Fatalf("a child holding the stdout/stderr pipes kept the call blocked past timeout+KillWaitDuration")
	}
	for deadline := time.Now().Add(3 * time.Second); IsProcessAlive(grandchildPID); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the grandchild (PID %d) survived the timeout: the whole process tree must be killed", grandchildPID)
		}
	}
}

func TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild-short.pid")
	t.Setenv(shipHelperEnv, "parent-exits")
	t.Setenv(shipHelperPIDFileEnv, pidFile)
	t.Cleanup(func() {
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			t.Errorf("read grandchild PID: %v", err)
			return
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || pid <= 0 {
			t.Errorf("invalid grandchild PID %q", raw)
			return
		}
		if IsProcessAlive(pid) {
			process, err := os.FindProcess(pid)
			if err != nil {
				t.Errorf("find grandchild: %v", err)
				return
			}
			if err := process.Kill(); err != nil && IsProcessAlive(pid) {
				t.Errorf("kill grandchild: %v", err)
			}
		}
		for deadline := time.Now().Add(3 * time.Second); IsProcessAlive(pid); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Errorf("grandchild PID %d survived cleanup", pid)
				break
			}
		}
	})
	type result struct {
		rc       int
		timedOut bool
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		rc, _, _, timedOut := executeShipSubprocessDefault([]string{os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$"}, ".", time.Minute)
		done <- result{rc, timedOut}
	}()
	select {
	case r := <-done:
		if r.rc != 0 || r.timedOut {
			t.Errorf("a ship child that exited 0 must report success even though a descendant held the pipes, got rc=%d timedOut=%v", r.rc, r.timedOut)
		}
		if elapsed := time.Since(start); elapsed > KillWaitDuration+4*time.Second {
			t.Errorf("returned after %v, want about WaitDelay (%v)", elapsed, KillWaitDuration)
		}
	case <-time.After(KillWaitDuration + 10*time.Second):
		t.Fatalf("the call stayed blocked on a descendant holding the pipes")
	}
}

// --- 223.004-T (883C5ABE): INV-12 corrupt/dual-homed linked-deliberation pre-invocation gate ---

const linkedDeliberationCorruptCode = "LINKED_DELIBERATION_CORRUPT_OR_AMBIGUOUS"

// linkedDeliberationWorkspace is the engine-inert 050-S fixture whose archived member 050.001-T links a clean,
// queued deliberation 100-DL (disposition: transition_and_archive).
func linkedDeliberationWorkspace(t *testing.T) (tmp, qDir, aDir string) {
	t.Helper()
	tmp, qDir, aDir = engineProbeWorkspace(t)
	member := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  source_deliberation_id: 100-DL\n---\nBody\n"
	if err := os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(member), 0o644); err != nil {
		t.Fatal(err)
	}
	cleanDL := "---\nid: 100-DL\nartifact_type: deliberation\nstatus: Completed\n---\nDL\n"
	if err := os.WriteFile(filepath.Join(qDir, "100-DL.md"), []byte(cleanDL), 0o644); err != nil {
		t.Fatal(err)
	}
	return tmp, qDir, aDir
}

// breakLinkedDeliberation turns the clean 100-DL into a corrupt (duplicate-key) or dual-homed (queue + archive) file.
func breakLinkedDeliberation(t *testing.T, kind, qDir, aDir string) {
	t.Helper()
	switch kind {
	case "corrupt":
		raw := "---\nid: 100-DL\nstatus: queued\nstatus: queued\n---\nDL\n"
		if err := os.WriteFile(filepath.Join(qDir, "100-DL.md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	case "dual-homed":
		raw := "---\nid: 100-DL\nartifact_type: deliberation\nstatus: archived\n---\nDL\n"
		if err := os.WriteFile(filepath.Join(aDir, "100-DL.md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown corruption kind %q", kind)
	}
}

func assertSafeCloseForced(t *testing.T, label string, out CascadeCloseOutcome, execs *int, tmp string) {
	t.Helper()
	if out.ExitCode != ExitSafeCloseSelected {
		t.Errorf("%s: exit = %d, want %d (safe_close) for a corrupt/dual-homed linked deliberation: %+v", label, out.ExitCode, ExitSafeCloseSelected, out)
	}
	expectField(t, label+" selected_close_path", out.SelectedClosePath, gates.ClosePathSafeClose)
	if execs != nil && *execs != 0 {
		t.Errorf("%s: the cascade must not be invoked before the gate, ship ran %d time(s)", label, *execs)
	}
	if !strings.Contains(out.Message, "100-DL") {
		t.Errorf("%s: the message must name the offending deliberation 100-DL, got %q", label, out.Message)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".backlogit", "queue", "050-S.md")); err != nil {
		t.Errorf("%s: the shipment must still be in queue/ (no mutation): %v", label, err)
	}
	if out.EvidencePath == nil {
		t.Errorf("%s: a pre_close evidence record must be written", label)
		return
	}
	rec := readEvidence(t, out)
	pre, _ := rec["pre_close"].(map[string]any)
	sel, _ := pre["close_path_selection"].(map[string]any)
	if rec["phase"] != "pre_close" || rec["selected_close_path"] != gates.ClosePathSafeClose || sel["selected_close_path"] != gates.ClosePathSafeClose || sel["reason_code"] != linkedDeliberationCorruptCode {
		t.Errorf("%s: evidence must record a pre_close safe_close selection with reason_code %s, got phase=%v selected=%v selection=%v",
			label, linkedDeliberationCorruptCode, rec["phase"], rec["selected_close_path"], sel)
	}
}

func TestCorruptOrDualHomedLinkedDeliberationForcesSafeClosePreMutation(t *testing.T) {
	sha := strings.Repeat("b", 40)
	for _, kind := range []string{"corrupt", "dual-homed"} {
		t.Run("classify-only/"+kind, func(t *testing.T) {
			tmp, qDir, aDir := linkedDeliberationWorkspace(t)
			breakLinkedDeliberation(t, kind, qDir, aDir)
			out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false)
			assertSafeCloseForced(t, "classify-only "+kind, out, nil, tmp)
		})
		t.Run("cascade-close/"+kind, func(t *testing.T) {
			tmp, qDir, aDir := linkedDeliberationWorkspace(t)
			breakLinkedDeliberation(t, kind, qDir, aDir)
			execs := stubShip(t, qDir, aDir)
			out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
			assertSafeCloseForced(t, "cascade-close "+kind, out, execs, tmp)
		})
	}
}

func TestLinkedDeliberationBodyDriftHaltsBeforeCascadeInvocation(t *testing.T) {
	ws, queue, archive := linkedDeliberationWorkspace(t)
	probe := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = probe })
	calls := 0
	gates.ProbeBacklogitVersionFunc = func(path string, timeout time.Duration) (string, string, time.Duration, error) {
		calls++
		if calls == 2 {
			path := filepath.Join(queue, "100-DL.md")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, append(raw, []byte("\nDecision text changed without changing status.\n")...), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return probe(path, timeout)
	}
	execs := stubShip(t, queue, archive)
	out := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: ws, ShipmentID: "050-S", FeatureID: "050-F",
		MergeSHA: strings.Repeat("b", 40), Message: "Ship", Author: "ship",
		Resolved: testResolvedBinary(), Timeout: 60,
	})
	if calls != 2 || out.ExitCode != ExitRevalidationDrift || *execs != 0 {
		t.Fatalf("body drift did not block the engine: probes=%d execs=%d outcome=%+v", calls, *execs, out)
	}
}

func TestCorruptLinkedDeliberationAfterPreCloseHaltsOnDriftBeforeInvocation(t *testing.T) {
	sha := strings.Repeat("b", 40)
	for _, kind := range []string{"corrupt", "dual-homed"} {
		t.Run(kind, func(t *testing.T) {
			tmp, qDir, aDir := linkedDeliberationWorkspace(t)
			if out := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false); out.ExitCode != ExitOK {
				t.Fatalf("harness precondition: a clean linked deliberation must select the cascade, got %+v", out)
			}
			evPath, _ := BuildEvidencePath(tmp, "050-S", "050-F")
			evBefore, err := os.ReadFile(evPath)
			if err != nil {
				t.Fatal(err)
			}
			breakLinkedDeliberation(t, kind, qDir, aDir)
			execs := stubShip(t, qDir, aDir)

			out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60})
			if out.ExitCode != ExitRevalidationDrift || *execs != 0 {
				t.Errorf("%s: want exit %d (revalidation drift) with no ship invocation, got exit=%d execs=%d (%s)", kind, ExitRevalidationDrift, out.ExitCode, *execs, out.Message)
			}
			if evAfter, _ := os.ReadFile(evPath); string(evAfter) != string(evBefore) {
				t.Errorf("%s: the pre_close record must be untouched by a drift halt", kind)
			}
			if _, err := os.Stat(filepath.Join(qDir, "050-S.md")); err != nil {
				t.Errorf("%s: the shipment must still be in queue/ (halt before mutation): %v", kind, err)
			}
		})
	}
}

func TestCorruptOrDualHomedGateHelperForcesSafeClose(t *testing.T) {
	cascadeSel := gates.ClosePathSelection{ClassifierVerdict: "CASCADE", EngineVerdict: "VERIFIED", SelectedClosePath: gates.ClosePathCascade, ReasonCode: "ELIGIBLE"}
	corruptPlan := gates.DispositionPlanResult{Entries: []gates.DeliberationDispositionEntry{
		{DeliberationID: "100-DL", Action: "corrupt", Location: "corrupt", Outcome: gates.LinkedOutcomeRetainedAmbiguous},
	}}
	cleanPlan := gates.DispositionPlanResult{Entries: []gates.DeliberationDispositionEntry{
		{DeliberationID: "100-DL", Action: "transition_and_archive", Location: "queue", Outcome: gates.LinkedOutcomeArchived},
	}}

	got, ids := enforceLinkedDeliberationGate(cascadeSel, corruptPlan)
	if got.SelectedClosePath != gates.ClosePathSafeClose || got.ReasonCode != linkedDeliberationCorruptCode ||
		got.ClassifierVerdict != "CASCADE" || got.EngineVerdict != "VERIFIED" || len(ids) != 1 || ids[0] != "100-DL" {
		t.Errorf("a cascade selection over a corrupt plan must become safe_close/%s keeping the verdicts and naming 100-DL, got %+v ids=%v", linkedDeliberationCorruptCode, got, ids)
	}

	if got, _ := enforceLinkedDeliberationGate(cascadeSel, cleanPlan); got != cascadeSel {
		t.Errorf("a clean plan must leave the selection unchanged, got %+v", got)
	}
	safeSel := gates.ClosePathSelection{ClassifierVerdict: "SAFE_CLOSE", EngineVerdict: "VERIFIED", SelectedClosePath: gates.ClosePathSafeClose, ReasonCode: "NOT_ELIGIBLE"}
	if got, _ := enforceLinkedDeliberationGate(safeSel, corruptPlan); got != safeSel {
		t.Errorf("an already-safe_close selection must keep its own reason code, got %+v", got)
	}
}

func TestCascadeCloseEnforcesProtectedObservationSetInvariance(t *testing.T) {
	const marker = "234.009-T:TestCascadeCloseEnforcesProtectedObservationSetInvariance"
	sha := strings.Repeat("b", 40)

	t.Run("RunCascadeClose_fails_closed_when_non_manifest_parent_mutated", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		parentMD := "---\nid: 050-F\nartifact_type: feature\nstatus: active\n---\nParent Feature\n"
		if err := os.WriteFile(filepath.Join(qDir, "050-F.md"), []byte(parentMD), 0o644); err != nil {
			t.Fatal(err)
		}
		orig := ExecuteShipSubprocessFunc
		t.Cleanup(func() { ExecuteShipSubprocessFunc = orig })
		ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
			archivedShip := "---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
			_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte(archivedShip), 0o644)
			_ = os.Remove(filepath.Join(qDir, "050-S.md"))
			// Simulate cascade unexpectedly archiving non-manifest parent 050-F.
			_ = os.WriteFile(filepath.Join(aDir, "050-F.md"), []byte("---\nid: 050-F\nartifact_type: feature\nstatus: archived\narchived_status: shipped\n---\nParent Feature\n"), 0o644)
			_ = os.Remove(filepath.Join(qDir, "050-F.md"))
			return 0, `{"status":"shipped"}`, "", false
		}

		out := RunCascadeClose(RunCascadeCloseOptions{
			Workspace:  tmp,
			ShipmentID: "050-S",
			FeatureID:  "050-F",
			MergeSHA:   sha,
			Message:    "Ship",
			Author:     "ship",
			Resolved:   testResolvedBinary(),
			Timeout:    60,
		})
		if out.ExitCode != ExitPostconditionFailed {
			t.Fatalf("%s: want ExitPostconditionFailed (%d), got %d (%+v)", marker, ExitPostconditionFailed, out.ExitCode, out)
		}
		expectField(t, marker+" postcondition_verdict", out.PostconditionVerdict, "fail")
		rec := readEvidence(t, out)
		if rec["mutation_state"] != "indeterminate" {
			t.Fatalf("%s: mutation_state = %v, want indeterminate", marker, rec["mutation_state"])
		}
		pc, _ := rec["post_close"].(map[string]any)
		bundle, _ := pc["bundle"].(map[string]any)
		if bundle["failure_diagnosis_code"] != "POSTCONDITION_MEMBER_MUTATED" {
			t.Fatalf("%s: failure_diagnosis_code = %v, want POSTCONDITION_MEMBER_MUTATED", marker, bundle["failure_diagnosis_code"])
		}
		muts, _ := bundle["member_mutations_detected"].([]any)
		if len(muts) == 0 || !strings.Contains(fmt.Sprint(muts), "050-F") {
			t.Fatalf("%s: expected 050-F in member_mutations_detected, got %v", marker, muts)
		}
	})

	t.Run("RecoverCascadeClose_fails_closed_when_observation_set_mutated", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		parentMD := "---\nid: 050-F\nartifact_type: feature\nstatus: active\n---\nParent Feature\n"
		if err := os.WriteFile(filepath.Join(qDir, "050-F.md"), []byte(parentMD), 0o644); err != nil {
			t.Fatal(err)
		}
		// Capture pre_close with 050-F in observation_set via RunClassifyOnly.
		cls := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), false)
		if cls.ExitCode != ExitOK {
			t.Fatalf("%s: classify-only precondition failed: %+v", marker, cls)
		}
		rec := readEvidence(t, cls)
		rec["phase"] = "invoking"
		if _, err := WriteEvidenceRecord(tmp, "050-S", "050-F", rec); err != nil {
			t.Fatal(err)
		}
		// Archive 050-S cleanly, AND mutate 050-F (protected observation_set member).
		_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte("---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\nBody\n"), 0o644)
		_ = os.Remove(filepath.Join(qDir, "050-S.md"))
		_ = os.WriteFile(filepath.Join(qDir, "050-F.md"), []byte("---\nid: 050-F\nartifact_type: feature\nstatus: active\n---\nMUTATED\n"), 0o644)

		out := RecoverCascadeClose(tmp, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true})
		if out.ExitCode != ExitPostconditionFailed {
			t.Fatalf("%s: RecoverCascadeClose exit = %d, want %d (%+v)", marker, out.ExitCode, ExitPostconditionFailed, out)
		}
		expectField(t, marker+" recover postcondition_verdict", out.PostconditionVerdict, "fail")
		postRec := readEvidence(t, out)
		pc, _ := postRec["post_close"].(map[string]any)
		if pc["failure_diagnosis_code"] != "POSTCONDITION_MEMBER_MUTATED" {
			t.Fatalf("%s: recover post_close failure_diagnosis_code = %v, want POSTCONDITION_MEMBER_MUTATED", marker, pc["failure_diagnosis_code"])
		}
	})
}

func TestCascadeCloseWorkflow_RejectsSymlinkedAndMismatchedPairEvidenceRecords(t *testing.T) {
	const marker = "237.003-T:TestCascadeCloseWorkflow_RejectsSymlinkedAndMismatchedPairEvidenceRecords"
	sha := strings.Repeat("b", 40)

	t.Run("rejects symlinked evidence record across classify, cascade-close, poll, and recover", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(evPath), 0o755); err != nil {
			t.Fatal(err)
		}
		// Use a replaceable pre_close target inside the workspace so RunClassifyOnly(--replace-pre-close)
		// and RunCascadeClose would succeed if symlink rejection were bypassed.
		insideTarget := filepath.Join(tmp, "inside-target.json")
		preCloseJSON := fmt.Sprintf(`{"schema_version":1,"run_id":"run-sym","phase":"pre_close","shipment_id":"050-S","feature_id":"050-F","merge_commit_sha":%q,"classifier_verdict":"CASCADE","engine_verdict":"VERIFIED","selected_close_path":"cascade","pre_close":{"engine_semantics":{"engine_verdict":"VERIFIED","binary_sha256":"%s","probe_command":["backlogit","version"]}}}`+"\n",
			sha, strings.Repeat("c", 64))
		if err := os.WriteFile(insideTarget, []byte(preCloseJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(insideTarget, evPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}

		if _, _, _, err := ReadAndVerifyPairEvidenceRecord(evPath, "050-S", "050-F"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
			t.Fatalf("%s: ReadAndVerifyPairEvidenceRecord symlink err=%v, want symlink error", marker, err)
		}
		if cls := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), true); cls.ExitCode != ExitLocked || cls.EvidencePath == nil || !strings.Contains(strings.ToLower(cls.Message), "symlink") {
			t.Fatalf("%s: classify-only symlink outcome=%+v, want ExitLocked with EvidencePath and symlink message", marker, cls)
		}
		if out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60}); out.ExitCode != ExitLocked || out.EvidencePath == nil || !strings.Contains(strings.ToLower(out.Message), "symlink") {
			t.Fatalf("%s: cascade-close symlink outcome=%+v, want ExitLocked with EvidencePath and symlink message", marker, out)
		}
		if poll := PollCascadeClose(tmp, "050-S", "050-F", 0); poll.ExitCode != ExitLocked || poll.EvidencePath == nil || !strings.Contains(strings.ToLower(poll.Message), "symlink") {
			t.Fatalf("%s: poll symlink outcome=%+v, want ExitLocked with EvidencePath and symlink message", marker, poll)
		}
		if rec := RecoverCascadeClose(tmp, "050-S", "050-F", RecoverOptions{DryRun: true}); rec.ExitCode != ExitRecoveryRefused || rec.EvidencePath == nil || !strings.Contains(strings.ToLower(rec.Message), "symlink") {
			t.Fatalf("%s: recover symlink outcome=%+v, want ExitRecoveryRefused with EvidencePath and symlink message", marker, rec)
		}
	})

	t.Run("rejects oversized evidence record while preserving EvidencePath", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(evPath), 0o755); err != nil {
			t.Fatal(err)
		}
		oversized := fmt.Sprintf(`{"phase":"pre_close","shipment_id":"050-S","feature_id":"050-F","pad":"%s"}`+"\n", strings.Repeat("x", MaxEvidenceJSONBytes+128))
		if err := os.WriteFile(evPath, []byte(oversized), 0o644); err != nil {
			t.Fatal(err)
		}

		if cls := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), true); cls.ExitCode != ExitLocked || cls.EvidencePath == nil {
			t.Fatalf("%s: classify-only oversized outcome=%+v, want ExitLocked with EvidencePath", marker, cls)
		}
		if out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60}); out.ExitCode != ExitLocked || out.EvidencePath == nil {
			t.Fatalf("%s: cascade-close oversized outcome=%+v, want ExitLocked with EvidencePath", marker, out)
		}
		if poll := PollCascadeClose(tmp, "050-S", "050-F", 0); poll.ExitCode != ExitLocked || poll.EvidencePath == nil {
			t.Fatalf("%s: poll oversized outcome=%+v, want ExitLocked with EvidencePath", marker, poll)
		}
		if rec := RecoverCascadeClose(tmp, "050-S", "050-F", RecoverOptions{DryRun: true}); rec.ExitCode != ExitRecoveryRefused || rec.EvidencePath == nil {
			t.Fatalf("%s: recover oversized outcome=%+v, want ExitRecoveryRefused with EvidencePath", marker, rec)
		}
		// Absent evidence record during RecoverCascadeClose must preserve EvidencePath == nil.
		_ = os.Remove(evPath)
		if rec := RecoverCascadeClose(tmp, "050-S", "050-F", RecoverOptions{DryRun: true}); rec.ExitCode != ExitRecoveryRefused || rec.EvidencePath != nil {
			t.Fatalf("%s: recover absent outcome=%+v, want ExitRecoveryRefused with nil EvidencePath", marker, rec)
		}
	})

	t.Run("rejects mismatched shipment_id or feature_id and refuses orphaned recovery lock cleanup", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			payload string
		}{
			{
				name:    "mismatched-shipment",
				payload: `{"phase":"post_close","run_id":"run-mismatch","shipment_id":"999-S","feature_id":"050-F","post_close":{"postcondition_verdict":"pass"}}` + "\n",
			},
			{
				name:    "mismatched-feature",
				payload: `{"phase":"post_close","run_id":"run-mismatch","shipment_id":"050-S","feature_id":"999-F","post_close":{"postcondition_verdict":"pass"}}` + "\n",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tmp, _, _ := engineProbeWorkspace(t)
				evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(evPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(evPath, []byte(tc.payload), 0o644); err != nil {
					t.Fatal(err)
				}
				// Plant a dead recover lock matching run_id="run-mismatch"; RecoverCascadeClose must refuse before cleaning it.
				lockPath := LockFilePath(tmp, "050-S", "050-F")
				if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(lockPath, []byte(`{"shipment_id":"050-S","feature_id":"050-F","run_id":"run-mismatch","mode":"recover","owner_pid":999999,"host":"localhost"}`+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}

				if cls := RunClassifyOnly(tmp, "050-S", "050-F", sha, testResolvedBinary(), true); cls.ExitCode != ExitLocked {
					t.Fatalf("%s: classify-only %s exit=%d, want %d", marker, tc.name, cls.ExitCode, ExitLocked)
				}
				if out := RunCascadeClose(RunCascadeCloseOptions{Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha, Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60}); out.ExitCode != ExitLocked {
					t.Fatalf("%s: cascade-close %s exit=%d, want %d", marker, tc.name, out.ExitCode, ExitLocked)
				}
				if poll := PollCascadeClose(tmp, "050-S", "050-F", 0); poll.ExitCode != ExitLocked || poll.EvidencePath == nil {
					t.Fatalf("%s: poll %s outcome=%+v, want ExitLocked with EvidencePath", marker, tc.name, poll)
				}
				rec := RecoverCascadeClose(tmp, "050-S", "050-F", RecoverOptions{})
				if rec.ExitCode != ExitRecoveryRefused || rec.EvidencePath == nil {
					t.Fatalf("%s: recover %s outcome=%+v, want ExitRecoveryRefused with EvidencePath", marker, tc.name, rec)
				}
				if _, err := os.Lstat(lockPath); err != nil {
					t.Fatalf("%s: %s cleaned orphaned lock despite mismatched pair IDs: %v", marker, tc.name, err)
				}
			})
		}
	})

	t.Run("rejects snapshot-heavy invoking record whose projected post_close exceeds 4MiB before invoking ship", func(t *testing.T) {
		tmp, qDir, aDir := engineProbeWorkspace(t)
		evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
		if err != nil {
			t.Fatal(err)
		}
		// 1.5 MiB pre_close fits under MaxPreCloseEvidenceJSONBytes (2 MiB) but projects > 4 MiB in post_close.
		heavyPre := map[string]any{"pad": strings.Repeat("s", 1536*1024)}
		heavyInv := map[string]any{"phase": "invoking", "shipment_id": "050-S", "feature_id": "050-F", "pre_close": heavyPre}
		if err := checkPreClosePayloadBudget(evPath, heavyInv); err != nil {
			t.Fatalf("%s: 1.5 MiB invoking record unexpectedly failed pre-close budget: %v", marker, err)
		}
		if err := checkCascadeFinalSizeBudget(evPath, heavyInv, heavyPre, 0); err == nil {
			t.Fatalf("%s: checkCascadeFinalSizeBudget must reject 1.5 MiB snapshot-heavy invoking record projecting > 4 MiB post_close", marker)
		}

		origEst := cascadeFinalOverheadEstimate
		cascadeFinalOverheadEstimate = MaxEvidenceJSONBytes
		t.Cleanup(func() { cascadeFinalOverheadEstimate = origEst })
		execs := stubShip(t, qDir, aDir)
		out := RunCascadeClose(RunCascadeCloseOptions{
			Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: sha,
			Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60,
		})
		if out.ExitCode != ExitInput || *execs != 0 {
			t.Fatalf("%s: expected ExitInput and 0 ship invocations for >4MiB projected post_close, got exit=%d execs=%d (%s)", marker, out.ExitCode, *execs, out.Message)
		}
		if _, jErr := LoadJournal(JournalDir(tmp, "050-S", "050-F")); jErr == nil {
			t.Fatalf("%s: RunCascadeClose must reject oversized projection before creating journal", marker)
		}
	})

	t.Run("PollCascadeClose retries transient atomic evidence replacement while rejecting symlinks", func(t *testing.T) {
		tmp, _, _ := engineProbeWorkspace(t)
		evPath, err := BuildEvidencePath(tmp, "050-S", "050-F")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(evPath), 0o755); err != nil {
			t.Fatal(err)
		}
		runID := strings.Repeat("a", 32)
		jDir := JournalDir(tmp, "050-S", "050-F")
		if err := os.MkdirAll(jDir, 0o755); err != nil {
			t.Fatal(err)
		}
		j := &CloseJournal{
			SchemaVersion: 1,
			RunID:         runID,
			ShipmentID:    "050-S",
			FeatureID:     "050-F",
			State:         "complete",
			Outcome:       "shipped",
			PhaseWritten:  "post_close",
			WrapperPID:    os.Getpid(),
		}
		zero := 0
		j.ExitCode = &zero
		if err := SaveJournal(jDir, j); err != nil {
			t.Fatal(err)
		}
		evRec := map[string]any{
			"schema_version": 1,
			"run_id":         runID,
			"shipment_id":    "050-S",
			"feature_id":     "050-F",
			"phase":          "post_close",
			"post_close":     map[string]any{"postcondition_verdict": "pass"},
		}
		if _, err := WriteEvidenceRecord(tmp, "050-S", "050-F", evRec); err != nil {
			t.Fatal(err)
		}
		// Concurrent writer atomically replacing evPath during PollCascadeClose must converge cleanly.
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := 0; i < 15; i++ {
				_, _ = WriteEvidenceRecord(tmp, "050-S", "050-F", evRec)
				time.Sleep(5 * time.Millisecond)
			}
		}()
		for i := 0; i < 5; i++ {
			poll := PollCascadeClose(tmp, "050-S", "050-F", 0)
			if poll.ExitCode != ExitOK {
				<-done
				t.Fatalf("%s: PollCascadeClose during concurrent atomic replacement got exit=%d (%s), want ExitOK", marker, poll.ExitCode, poll.Message)
			}
		}
		<-done
	})
}
