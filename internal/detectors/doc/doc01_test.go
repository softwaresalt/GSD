package doc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/procexec"
)

func writeDocTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func seedClosureWorkspace(t *testing.T, closureDir, shipmentID, featureID, frontmatterExtra, body string) string {
	t.Helper()
	tmp := t.TempDir()
	return seedClosureInWorkspace(t, tmp, closureDir, shipmentID, featureID, frontmatterExtra, body)
}

func seedClosureInWorkspace(t *testing.T, tmp, closureDir, shipmentID, featureID, frontmatterExtra, body string) string {
	t.Helper()
	if body == "" {
		body = fmt.Sprintf("# Closure %s\n\n| Check | Result |\n| --- | --- |\n| CI | Pass |\n", shipmentID)
	}
	evRel := fmt.Sprintf("%s/evidence/%s-%s-close-evidence.json", closureDir, shipmentID, featureID)
	writeDocTestFile(t, tmp, evRel, fmt.Sprintf(`{"shipment_id":%q,"feature_id":%q,"merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":"cascade"}`, shipmentID, featureID))
	writeDocTestFile(t, tmp, fmt.Sprintf(".backlogit/archive/%s.md", shipmentID), fmt.Sprintf("---\nid: %s\nartifact_type: shipment\nstatus: shipped\n---\n", shipmentID))
	writeDocTestFile(t, tmp, fmt.Sprintf(".backlogit/archive/%s.md", featureID), fmt.Sprintf("---\nid: %s\nartifact_type: feature\nstatus: done\n---\n", featureID))

	fm := fmt.Sprintf(`---
shipment_id: %q
feature_id: %q
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "0123456789abcdef0123456789abcdef01234567"
close_path: "cascade"
close_evidence: %q
%s---

%s`, shipmentID, featureID, evRel, frontmatterExtra, body)
	mdRel := fmt.Sprintf("%s/%s-%s-post-merge-closure.md", closureDir, shipmentID, featureID)
	writeDocTestFile(t, tmp, mdRel, fm)
	return tmp
}

func hasFindingToken(findings []detectors.DetectorFinding, token string) bool {
	for _, f := range findings {
		if strings.Contains(f.Summary, token) {
			return true
		}
	}
	return false
}

func TestDOC01EvidenceAndDocumentationValidatorDetectsViolationsAndPassesValidClosure(t *testing.T) {
	t.Run("valid_ready_closure_zero_findings", func(t *testing.T) {
		tmp := seedClosureWorkspace(t, "docs/closure", "200-S", "150-F", "", "")
		if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) != 0 {
			t.Fatalf("expected 0 findings on valid closure, got %+v", findings)
		}
	})

	t.Run("valid_ready_with_conditions_closure_zero_findings", func(t *testing.T) {
		extra := `conditions:
  - condition: "Verify downstream smoke test."
    satisfied: true
    evidence: "docs/closure/200-S-150-F-post-merge-closure.md#smoke"
    due_utc: "2026-11-15T00:00:00Z"
`
		tmp := t.TempDir()
		evRel := "docs/closure/evidence/200-S-150-F-close-evidence.json"
		writeDocTestFile(t, tmp, evRel, `{"shipment_id":"200-S","feature_id":"150-F","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":"cascade"}`)
		writeDocTestFile(t, tmp, ".backlogit/archive/200-S.md", "---\nid: 200-S\nstatus: shipped\n---\n")
		writeDocTestFile(t, tmp, ".backlogit/archive/150-F.md", "---\nid: 150-F\nstatus: done\n---\n")
		writeDocTestFile(t, tmp, "docs/closure/200-S-150-F-post-merge-closure.md", fmt.Sprintf(`---
shipment_id: "200-S"
feature_id: "150-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "0123456789abcdef0123456789abcdef01234567"
close_path: "cascade"
close_evidence: %q
%s---

# Closure 200-S
`, evRel, extra))
		if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) != 0 {
			t.Fatalf("expected 0 findings on valid READY_WITH_CONDITIONS closure, got %+v", findings)
		}
	})

	t.Run("frontmatter_missing_keys_bad_sha_and_prefix_mismatch", func(t *testing.T) {
		tmp := t.TempDir()
		writeDocTestFile(t, tmp, "docs/closure/201-S-151-F-post-merge-closure.md", `---
shipment_id: "200-S"
feature_id: "150-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "not-a-sha"
close_path: "cascade"
close_evidence: "docs/closure/evidence/missing.json"
---
# Heading
`)
		findings := Detect(detectors.NewDetectorContext(tmp))
		if len(findings) < 3 {
			t.Fatalf("expected >=3 findings (prefix mismatch, bad sha, missing evidence), got %d: %+v", len(findings), findings)
		}
	})

	t.Run("closure_status_compaction_and_conditions_completeness", func(t *testing.T) {
		cases := []struct {
			name    string
			status  string
			comp    string
			conds   string
			wantErr bool
		}{
			{
				name:    "pending_compaction",
				status:  "READY",
				comp:    "pending",
				wantErr: true,
			},
			{
				name:    "ready_with_open_condition",
				status:  "READY",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"open\"\n    satisfied: false\n",
				wantErr: true,
			},
			{
				name:    "ready_with_non_list_conditions",
				status:  "READY",
				comp:    "done",
				conds:   "conditions: \"bad\"\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_empty_map_entry",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions: [{}]\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_satisfied_false",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"open\"\n    satisfied: false\n    evidence: \"docs/x.md\"\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_string_satisfied",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"ok\"\n    satisfied: \"true\"\n    evidence: \"docs/x.md\"\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_missing_evidence",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"ok\"\n    satisfied: true\n    evidence: \"   \"\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_non_utc_due_utc",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"ok\"\n    satisfied: true\n    evidence: \"docs/x.md\"\n    due_utc: \"2026-11-05T00:00:00-07:00\"\n",
				wantErr: true,
			},
			{
				name:    "ready_with_conditions_unquoted_due_utc",
				status:  "READY_WITH_CONDITIONS",
				comp:    "done",
				conds:   "conditions:\n  - condition: \"ok\"\n    satisfied: true\n    evidence: \"docs/x.md\"\n    due_utc: 2026-11-05T00:00:00Z\n",
				wantErr: true,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tmp := t.TempDir()
				evRel := "docs/closure/evidence/200-S-150-F-close-evidence.json"
				writeDocTestFile(t, tmp, evRel, `{"shipment_id":"200-S","feature_id":"150-F","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":"cascade"}`)
				writeDocTestFile(t, tmp, ".backlogit/archive/200-S.md", "---\nid: 200-S\nstatus: shipped\n---\n")
				writeDocTestFile(t, tmp, ".backlogit/archive/150-F.md", "---\nid: 150-F\nstatus: done\n---\n")
				writeDocTestFile(t, tmp, "docs/closure/200-S-150-F-post-merge-closure.md", fmt.Sprintf(`---
shipment_id: "200-S"
feature_id: "150-F"
closure_status: %q
compaction_status: %q
merge_commit_sha: "0123456789abcdef0123456789abcdef01234567"
close_path: "cascade"
close_evidence: %q
%s---

# Closure 200-S
`, tc.status, tc.comp, evRel, tc.conds))
				findings := Detect(detectors.NewDetectorContext(tmp))
				if tc.wantErr && !hasFindingToken(findings, "DOC-01/closure-status-invalid") {
					t.Fatalf("expected DOC-01/closure-status-invalid for %s, got %+v", tc.name, findings)
				}
			})
		}
	})

	t.Run("markdown_table_mismatch_and_missing_heading", func(t *testing.T) {
		body := "No heading here.\n\n| A | B |\n| --- | --- |\n| 1 | 2 | 3 |\n"
		tmp := seedClosureWorkspace(t, "docs/closure", "200-S", "150-F", "", body)
		findings := Detect(detectors.NewDetectorContext(tmp))
		if len(findings) < 2 {
			t.Fatalf("expected >=2 findings (missing heading, table mismatch), got %d: %+v", len(findings), findings)
		}
	})

	t.Run("non_default_closure_dir_and_invalid_config_dir", func(t *testing.T) {
		tmp := seedClosureWorkspace(t, "documentation/releases", "200-S", "150-F", "", "")
		writeDocTestFile(t, tmp, ".gsd/config.yaml", `docs:
  root: "documentation"
  subdirectories:
    closure: "releases"
`)
		if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) != 0 {
			t.Fatalf("expected 0 findings on valid non-default closure dir, got %+v", findings)
		}
		ctxInc := detectors.NewDetectorContext(tmp)
		ctxInc.TargetFiles = []string{"documentation/releases/200-S-150-F-post-merge-closure.md"}
		if findings := Detect(ctxInc); len(findings) != 0 {
			t.Fatalf("expected 0 findings on valid incremental non-default closure, got %+v", findings)
		}

		badTmp := t.TempDir()
		writeDocTestFile(t, badTmp, ".gsd/config.yaml", `docs:
  root: "docs"
  subdirectories:
    closure: "../escape"
`)
		findings := Detect(detectors.NewDetectorContext(badTmp))
		if !hasFindingToken(findings, "DOC-01/closure-dir-invalid") {
			t.Fatalf("expected DOC-01/closure-dir-invalid, got %+v", findings)
		}
	})

	t.Run("incremental_evidence_only_and_mixed_change_revalidation", func(t *testing.T) {
		tmp := t.TempDir()
		seedClosureInWorkspace(t, tmp, "docs/closure", "200-S", "150-F", "", "")
		seedClosureInWorkspace(t, tmp, "docs/closure", "201-S", "151-F", "", "")
		// Mutate closure B's evidence JSON to disagree on shipment_id.
		writeDocTestFile(t, tmp, "docs/closure/evidence/201-S-151-F-close-evidence.json", `{"shipment_id":"999-S","feature_id":"151-F"}`)

		// Case 1: evidence-only TargetFiles.
		ctxEvOnly := detectors.NewDetectorContext(tmp)
		ctxEvOnly.TargetFiles = []string{"docs/closure/evidence/201-S-151-F-close-evidence.json"}
		findingsEvOnly := Detect(ctxEvOnly)
		if !hasFindingToken(findingsEvOnly, "DOC-01/evidence-identity-mismatch") {
			t.Fatalf("expected DOC-01/evidence-identity-mismatch on evidence-only change, got %+v", findingsEvOnly)
		}

		// Case 2: mixed change (valid closure A .md + closure B's mutated evidence JSON).
		ctxMixed := detectors.NewDetectorContext(tmp)
		ctxMixed.TargetFiles = []string{
			"docs/closure/200-S-150-F-post-merge-closure.md",
			"docs/closure/evidence/201-S-151-F-close-evidence.json",
		}
		findingsMixed := Detect(ctxMixed)
		if !hasFindingToken(findingsMixed, "DOC-01/evidence-identity-mismatch") {
			t.Fatalf("expected DOC-01/evidence-identity-mismatch on mixed change, got %+v", findingsMixed)
		}

		// Case 3: close_evidence JSON omitting shipment_id must also trigger DOC-01/evidence-identity-mismatch.
		writeDocTestFile(t, tmp, "docs/closure/evidence/201-S-151-F-close-evidence.json", `{}`)
		findingsEmptyEv := Detect(ctxEvOnly)
		if !hasFindingToken(findingsEmptyEv, "DOC-01/evidence-identity-mismatch") {
			t.Fatalf("expected DOC-01/evidence-identity-mismatch when evidence JSON omits shipment_id, got %+v", findingsEmptyEv)
		}

		// Case 4: merge_commit_sha mismatch and close_path mismatch in evidence JSON must trigger DOC-01/evidence-identity-mismatch.
		writeDocTestFile(t, tmp, "docs/closure/evidence/201-S-151-F-close-evidence.json", `{"shipment_id":"201-S","merge_commit_sha":"ffffffffffffffffffffffffffffffffffffffff","close_path":"cascade"}`)
		findingsSHA := Detect(ctxEvOnly)
		if !hasFindingToken(findingsSHA, "DOC-01/evidence-identity-mismatch") {
			t.Fatalf("expected DOC-01/evidence-identity-mismatch on merge_commit_sha mismatch, got %+v", findingsSHA)
		}
		writeDocTestFile(t, tmp, "docs/closure/evidence/201-S-151-F-close-evidence.json", `{"shipment_id":"201-S","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":"safe_close"}`)
		findingsCP := Detect(ctxEvOnly)
		if !hasFindingToken(findingsCP, "DOC-01/evidence-identity-mismatch") {
			t.Fatalf("expected DOC-01/evidence-identity-mismatch on close_path mismatch, got %+v", findingsCP)
		}

		// Case 5: contained symlink close_evidence retargeted to mismatched shipment JSON in TargetFiles.
		seedClosureInWorkspace(t, tmp, "docs/closure", "202-S", "152-F", "", "")
		writeDocTestFile(t, tmp, "docs/closure/evidence/retargeted.json", `{"shipment_id":"999-S","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":"cascade"}`)
		evPath202 := filepath.Join(tmp, "docs", "closure", "evidence", "202-S-152-F-close-evidence.json")
		_ = os.Remove(evPath202)
		if serr := os.Symlink(filepath.Join(tmp, "docs", "closure", "evidence", "retargeted.json"), evPath202); serr == nil {
			ctxSym := detectors.NewDetectorContext(tmp)
			ctxSym.TargetFiles = []string{"docs/closure/evidence/202-S-152-F-close-evidence.json"}
			findingsSym := Detect(ctxSym)
			if !hasFindingToken(findingsSym, "DOC-01/evidence-identity-mismatch") {
				t.Fatalf("expected DOC-01/evidence-identity-mismatch when symlinked close_evidence retargets, got %+v", findingsSym)
			}

			// Case 6: deleting the symlink target leaves a broken close_evidence link that must still be flagged when the target path is in TargetFiles.
			_ = os.Remove(filepath.Join(tmp, "docs", "closure", "evidence", "retargeted.json"))
			ctxBrokenSym := detectors.NewDetectorContext(tmp)
			ctxBrokenSym.TargetFiles = []string{"docs/closure/evidence/retargeted.json"}
			if findingsBroken := Detect(ctxBrokenSym); len(findingsBroken) == 0 {
				t.Fatal("expected DOC-01 finding when close_evidence symlink target is deleted")
			}
		}

		// Case 7: missing/blank/wrong-typed SHA or close_path in close_evidence must fail DOC-01/evidence-identity-mismatch.
		for _, badEv := range []string{
			`{"shipment_id":"201-S","close_path":"cascade"}`,
			`{"shipment_id":"201-S","merge_commit_sha":"","close_path":"cascade"}`,
			`{"shipment_id":"201-S","merge_commit_sha":123,"close_path":"cascade"}`,
			`{"shipment_id":"201-S","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567"}`,
			`{"shipment_id":"201-S","merge_commit_sha":"0123456789abcdef0123456789abcdef01234567","close_path":42}`,
		} {
			writeDocTestFile(t, tmp, "docs/closure/evidence/201-S-151-F-close-evidence.json", badEv)
			if f := Detect(ctxEvOnly); !hasFindingToken(f, "DOC-01/evidence-identity-mismatch") {
				t.Fatalf("expected DOC-01/evidence-identity-mismatch for %s, got %+v", badEv, f)
			}
		}
	})
}

func TestDOC01ZeroFindingsOnCurrentRepository(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "..", "..", ".."))

	matches, err := filepath.Glob(filepath.Join(repoRoot, "docs", "closure", "*-post-merge-closure.md"))
	if err != nil {
		t.Fatalf("glob closures: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("expected existing closure files in docs/closure")
	}

	var completeTargets []string
	for _, m := range matches {
		rel, rerr := filepath.Rel(repoRoot, m)
		if rerr != nil {
			t.Fatalf("rel %s: %v", m, rerr)
		}
		relSlash := filepath.ToSlash(rel)
		if filepath.Base(m) == "170-S-162-F-post-merge-closure.md" {
			continue
		}
		completeTargets = append(completeTargets, relSlash)
	}
	sort.Strings(completeTargets)

	// All complete closures in the current repository must produce 0 findings.
	ctxComplete := detectors.NewDetectorContext(repoRoot)
	ctxComplete.TargetFiles = completeTargets
	if findings := Detect(ctxComplete); len(findings) != 0 {
		t.Fatalf("expected 0 DOC-01 findings across %d complete repository closures, got %d: %+v", len(completeTargets), len(findings), findings)
	}

	// Historical open-condition closure 170-S-162-F emits DOC-01/closure-status-invalid until attested.
	ctxHist := detectors.NewDetectorContext(repoRoot)
	ctxHist.TargetFiles = []string{"docs/closure/170-S-162-F-post-merge-closure.md"}
	histFindings := Detect(ctxHist)
	if !hasFindingToken(histFindings, "DOC-01/closure-status-invalid") {
		t.Fatalf("expected DOC-01/closure-status-invalid on unattested 170-S-162-F, got %+v", histFindings)
	}

	// Attesting RA-2 in an isolated temp copy yields 0 findings.
	rawHist, err := os.ReadFile(filepath.Join(repoRoot, "docs", "closure", "170-S-162-F-post-merge-closure.md"))
	if err != nil {
		t.Fatalf("read 170-S closure: %v", err)
	}
	rawEv, err := os.ReadFile(filepath.Join(repoRoot, "docs", "closure", "evidence", "170-S-162-F-close-evidence.json"))
	if err != nil {
		t.Fatalf("read 170-S evidence: %v", err)
	}
	tmp := t.TempDir()
	attested := strings.Replace(string(rawHist), "satisfied: false", "satisfied: true", 1)
	writeDocTestFile(t, tmp, "docs/closure/170-S-162-F-post-merge-closure.md", attested)
	writeDocTestFile(t, tmp, "docs/closure/evidence/170-S-162-F-close-evidence.json", string(rawEv))
	writeDocTestFile(t, tmp, ".backlogit/archive/170-S.md", "---\nid: 170-S\nstatus: shipped\n---\n")
	writeDocTestFile(t, tmp, ".backlogit/archive/162-F.md", "---\nid: 162-F\nstatus: done\n---\n")
	if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) != 0 {
		t.Fatalf("expected 0 findings once 170-S-162-F is attested in test copy, got %+v", findings)
	}
}

func Test242005T_DOC01ValidatesInBranchClosureBundles(t *testing.T) {
	const (
		shipmentID  = "242-S"
		featureID   = "235-F"
		anchorSHA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		closureRel  = "docs/closure/242-S-235-F-closure.md"
		evidenceRel = "docs/closure/evidence/242-S-235-F-close-evidence.json"
	)
	workspace := t.TempDir()
	closureRaw := `---
shipment_id: "242-S"
feature_id: "235-F"
closure_status: "READY"
compaction_status: "done"
closure_mode: "in_branch"
last_code_affecting_head: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
merge_commit_sha: null
close_path: "safe_close"
close_evidence: "docs/closure/evidence/242-S-235-F-close-evidence.json"
---
# Closure 242-S
`
	evidenceRaw := `{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + anchorSHA + `","merge_commit_sha":null,"close_path":"safe_close","selected_close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`
	archiveRaw := "---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n"

	writeDocTestFile(t, workspace, closureRel, closureRaw)
	writeDocTestFile(t, workspace, evidenceRel, evidenceRaw)
	writeDocTestFile(t, workspace, ".backlogit/archive/242-S.md", archiveRaw)
	writeDocTestFile(t, workspace, ".backlogit/archive/235-F.md", "---\nid: 235-F\nstatus: done\n---\n")

	ctx := detectors.NewDetectorContext(workspace)
	ctx.TargetFiles = []string{evidenceRel}
	if findings := Detect(ctx); len(findings) != 0 {
		t.Fatalf("expected valid in-branch bundle to pass, got %+v", findings)
	}

	writeDocTestFile(t, workspace, evidenceRel, strings.Replace(evidenceRaw, `"postcondition_verdict":"pass"`, `"postcondition_verdict":"fail"`, 1))
	findings := Detect(ctx)
	if !hasFindingToken(findings, "DOC-01/closure-bundle-invalid") {
		t.Fatalf("expected invalid in-branch post_close verdict to be detected, got %+v", findings)
	}

	nonCanonical := strings.Replace(closureRaw, evidenceRel, "./"+evidenceRel, 1)
	writeDocTestFile(t, workspace, closureRel, nonCanonical)
	if findings := Detect(ctx); !hasFindingToken(findings, "DOC-01/closure-bundle-invalid") {
		t.Fatalf("expected non-canonical close_evidence path to be rejected, got %+v", findings)
	}
}

func Test242005T_DOC01EvidenceReadRejectsSymlinkRetargetRace(t *testing.T) {
	const (
		closureRel  = "docs/closure/242-S-235-F-post-merge-closure.md"
		evidenceRel = "docs/closure/evidence/242-S-235-F-close-evidence.json"
	)
	workspace := seedClosureWorkspace(t, "docs/closure", "242-S", "235-F", "", "")
	evidencePath := filepath.Join(workspace, filepath.FromSlash(evidenceRel))
	renamedPath := evidencePath + ".original"
	if err := os.Rename(evidencePath, renamedPath); err != nil {
		t.Fatal(err)
	}
	wrongPath := filepath.Join(workspace, "docs", "closure", "evidence", "wrong.json")
	writeDocTestFile(t, workspace, "docs/closure/evidence/wrong.json", `{"shipment_id":"999-S","feature_id":"999-F"}`)
	if err := os.Symlink(renamedPath, evidencePath); err != nil {
		os.Remove(evidencePath)
		t.Skipf("symlink unavailable: %v", err)
	}

	stop := make(chan struct{})
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		targets := []string{renamedPath, wrongPath}
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.Remove(evidencePath)
			_ = os.Symlink(targets[i%len(targets)], evidencePath)
		}
	}()

	ctx := detectors.NewDetectorContext(workspace)
	ctx.TargetFiles = []string{closureRel, evidenceRel}
	for i := 0; i < 50; i++ {
		findings := Detect(ctx)
		if !hasFindingToken(findings, "DOC-01/evidence-identity-mismatch") {
			close(stop)
			<-writerDone
			t.Fatalf("iteration %d followed retargetable symlink instead of rejecting it: %+v", i, findings)
		}
	}
	close(stop)
	<-writerDone
}

func Test242005T_CheckpointFinalizerPinsOriginBaseCommit(t *testing.T) {
	const (
		shipmentID  = "242-S"
		featureID   = "235-F"
		baseSHA     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		anchorSHA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		closureRel  = "docs/closure/242-S-235-F-closure.md"
		evidenceRel = "docs/closure/evidence/242-S-235-F-close-evidence.json"
		archiveRel  = ".backlogit/archive/242-S.md"
	)
	workspace := t.TempDir()
	archiveRaw := "---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n"
	writeDocTestFile(t, workspace, archiveRel, archiveRaw)
	closureRaw := `---
shipment_id: "242-S"
feature_id: "235-F"
closure_status: "READY"
compaction_status: "done"
closure_mode: "in_branch"
last_code_affecting_head: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
merge_commit_sha: null
close_path: "safe_close"
close_evidence: "docs/closure/evidence/242-S-235-F-close-evidence.json"
---
# Closure 242-S
`
	evidenceRaw := `{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + anchorSHA + `","merge_commit_sha":null,"close_path":"safe_close","selected_close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`

	resolveCount := 0
	showCount := 0
	ancestryCount := 0
	runner := func(_ context.Context, _ string, argv []string) (procexec.ExecResult, error) {
		joined := strings.Join(argv, " ")
		if len(argv) >= 4 && argv[0] == "git" && argv[1] == "rev-parse" && argv[2] == "--verify" && argv[3] == "origin/main^{commit}" {
			resolveCount++
			if resolveCount > 1 {
				return procexec.ExecResult{ExitCode: 1}, fmt.Errorf("origin/main resolved more than once")
			}
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte(baseSHA + "\n")}, nil
		}
		if len(argv) >= 4 && argv[0] == "git" && argv[1] == "ls-tree" {
			if argv[3] == baseSHA+":"+filepath.ToSlash("docs/closure") {
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(filepath.Base(closureRel) + "\n")}, nil
			}
			return procexec.ExecResult{ExitCode: 1}, fmt.Errorf("mutable or unexpected ls-tree: %s", joined)
		}
		if len(argv) == 3 && argv[0] == "git" && argv[1] == "show" {
			showCount++
			switch argv[2] {
			case baseSHA + ":" + archiveRel:
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(archiveRaw)}, nil
			case baseSHA + ":" + closureRel:
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(closureRaw)}, nil
			case baseSHA + ":" + evidenceRel:
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(evidenceRaw)}, nil
			}
			return procexec.ExecResult{ExitCode: 1}, fmt.Errorf("mutable or unexpected blob read: %s", joined)
		}
		if len(argv) == 5 && argv[0] == "git" && argv[1] == "merge-base" && argv[2] == "--is-ancestor" &&
			argv[3] == anchorSHA && argv[4] == baseSHA {
			ancestryCount++
			return procexec.ExecResult{ExitCode: 0}, nil
		}
		return procexec.ExecResult{ExitCode: 1}, fmt.Errorf("unexpected command: %s", joined)
	}

	rec := checkpoint.CheckpointRecord{
		Agent:  "ship",
		Phase:  "post-merge-closure",
		Status: "active",
		Context: map[string]any{
			"shipment_id": shipmentID,
			"feature_id":  featureID,
		},
	}
	proof, err := checkpoint.VerifyCheckpointTerminalCondition(context.Background(), workspace, "ship", "checkpoint.json", rec, runner)
	if err != nil {
		t.Fatalf("VerifyCheckpointTerminalCondition: %v", err)
	}
	if proof.ClosureArtifactPath != closureRel {
		t.Fatalf("closure path = %q, want %q", proof.ClosureArtifactPath, closureRel)
	}
	if resolveCount != 1 || showCount != 3 || ancestryCount != 1 {
		t.Fatalf("expected one base resolution, three pinned blob reads, and one ancestry check; got resolve=%d show=%d ancestry=%d", resolveCount, showCount, ancestryCount)
	}
}

func Test242005T_CheckpointFinalizerSelectsExactInBranchClosureIdentity(t *testing.T) {
	const (
		shipmentID = "242-S"
		featureID  = "235-F"
		baseSHA    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		anchorSHA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		legacyName = "242-S-235-F-post-merge-closure.md"
		branchName = "242-S-235-F-closure.md"
	)
	workspace := t.TempDir()
	archiveRel := ".backlogit/archive/242-S.md"
	closureDirRel := "docs/closure"
	branchRel := closureDirRel + "/" + branchName
	evidenceRel := closureDirRel + "/evidence/" + shipmentID + "-" + featureID + "-close-evidence.json"
	archiveRaw := "---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n"
	writeDocTestFile(t, workspace, archiveRel, archiveRaw)
	branchRaw := `---
shipment_id: "242-S"
feature_id: "235-F"
closure_status: "READY"
compaction_status: "done"
closure_mode: "in_branch"
last_code_affecting_head: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
merge_commit_sha: null
close_path: "safe_close"
close_evidence: "docs/closure/evidence/242-S-235-F-close-evidence.json"
---
# Closure 242-S
`
	evidenceRaw := `{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + anchorSHA + `","merge_commit_sha":null,"close_path":"safe_close","selected_close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`
	readClosures := 0
	runner := func(_ context.Context, _ string, argv []string) (procexec.ExecResult, error) {
		joined := strings.Join(argv, " ")
		if len(argv) >= 4 && argv[0] == "git" && argv[1] == "rev-parse" {
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte(baseSHA + "\n")}, nil
		}
		if len(argv) >= 4 && argv[0] == "git" && argv[1] == "ls-tree" {
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte(legacyName + "\n" + branchName + "\n242-S-999-F-closure.md\n")}, nil
		}
		if len(argv) == 3 && argv[0] == "git" && argv[1] == "show" {
			switch argv[2] {
			case baseSHA + ":" + branchRel:
				readClosures++
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(branchRaw)}, nil
			case baseSHA + ":" + archiveRel:
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(archiveRaw)}, nil
			case baseSHA + ":" + evidenceRel:
				return procexec.ExecResult{ExitCode: 0, Stdout: []byte(evidenceRaw)}, nil
			}
		}
		if len(argv) == 5 && argv[0] == "git" && argv[1] == "merge-base" &&
			argv[3] == anchorSHA && argv[4] == baseSHA {
			return procexec.ExecResult{ExitCode: 0}, nil
		}
		return procexec.ExecResult{ExitCode: 1}, fmt.Errorf("unexpected command: %s", joined)
	}
	rec := checkpoint.CheckpointRecord{
		Agent:  "ship",
		Phase:  "post-merge-closure",
		Status: "active",
		Context: map[string]any{
			"shipment_id": shipmentID,
			"feature_id":  featureID,
		},
	}
	proof, err := checkpoint.VerifyCheckpointTerminalCondition(context.Background(), workspace, "ship", "checkpoint.json", rec, runner)
	if err != nil {
		t.Fatalf("select exact in-branch closure: %v", err)
	}
	if proof.ClosureArtifactPath != branchRel || readClosures != 1 {
		t.Fatalf("selected proof=%+v, closure reads=%d; want in-branch %q exactly once", proof, readClosures, branchRel)
	}

	rec.Context["feature_id"] = "999-F"
	if _, err := checkpoint.VerifyCheckpointTerminalCondition(context.Background(), workspace, "ship", "checkpoint.json", rec, runner); err == nil {
		t.Fatal("expected mismatched feature selection to fail before accepting another feature's closure")
	}
}
