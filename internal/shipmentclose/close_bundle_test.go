package shipmentclose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestCloseBundleRequiresExplicitCascadeApproval(t *testing.T) {
	workspace := t.TempDir()
	prepareCloseAdmissionWorkspace(t, workspace, nil)
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:              workspace,
		ShipmentID:             "242-S",
		FeatureID:              "242-F",
		RequireCascadeApproval: true,
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			return gates.ClosePathSelection{
				ClassifierVerdict: "CASCADE",
				EngineVerdict:     gates.EngineVerdictVerified,
				SelectedClosePath: gates.ClosePathCascade,
			}
		},
	})

	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "CASCADE_APPROVAL_REQUIRED") {
		t.Fatalf("unapproved cascade outcome = %+v", out)
	}
	if out.PhaseWritten == nil || *out.PhaseWritten != "pre_close" {
		t.Fatalf("unapproved cascade phase = %v, want pre_close", out.PhaseWritten)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".gsd", "gates", "close-bundle-audit.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("unapproved cascade unexpectedly wrote audit: %v", err)
	}
}

func TestCloseBundleCascadeApprovalBindsRunAndScope(t *testing.T) {
	workspace := t.TempDir()
	prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
	_ = RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F",
		MergeSHA: strings.Repeat("a", 40), AllowCascade: true,
		RequireCascadeApproval: true, OperatorReason: "operator approved scoped action",
		Resolved: ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
		Classification: &gates.CascadeEligibilityResult{
			ShipmentID: "242-S", ManifestItemIDs: []string{"242.001-T"},
		},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			return gates.ClosePathSelection{
				ClassifierVerdict: "CASCADE", EngineVerdict: gates.EngineVerdictVerified,
				SelectedClosePath: gates.ClosePathCascade,
			}
		},
		VerifyBinary: func(string, string) error { return nil },
	})
	raw, err := os.ReadFile(filepath.Join(workspace, ".gsd", "gates", "close-bundle-audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(raw))
	for _, field := range []string{`"action":"cascade"`, `"shipment_id":"242-S"`, `"feature_id":"242-F"`, `"run_id":`, `"anchor_sha":`} {
		if !strings.Contains(line, field) {
			t.Fatalf("approval audit missing %s: %s", field, line)
		}
	}
}

func TestRunCloseBundleAdmitsActiveInBranchShipment(t *testing.T) {
	workspace := t.TempDir()
	closeTestGit(t, workspace, "init", "-b", "main")
	closeTestGit(t, workspace, "config", "user.email", "close-test@example.invalid")
	closeTestGit(t, workspace, "config", "user.name", "Close Test")
	closeTestGit(t, workspace, "commit", "--allow-empty", "-m", "baseline")
	main := strings.TrimSpace(closeTestGitOutput(t, workspace, "rev-parse", "HEAD"))
	closeTestGit(t, workspace, "remote", "add", "origin", "https://example.invalid/repo.git")
	closeTestGit(t, workspace, "update-ref", "refs/remotes/origin/main", main)
	closeTestGit(t, workspace, "switch", "-c", "feat/test")
	closeTestWriteItem(t, workspace, "242-S", "shipment", "active", []string{"242.001-T"})
	closeTestWriteItem(t, workspace, "242.001-T", "task", "active", nil)
	closeTestGit(t, workspace, "add", ".backlogit")
	closeTestGit(t, workspace, "commit", "-m", "stage active shipment")

	selectorCalled := false
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:              workspace,
		ShipmentID:             "242-S",
		FeatureID:              "242-F",
		ClosureMode:            "in_branch",
		AnchorSHA:              strings.Repeat("a", 40),
		LastCodeAffectingHead:  strings.Repeat("a", 40),
		PRModeOverride:         "combined",
		RequireCascadeApproval: true,
		Classification: &gates.CascadeEligibilityResult{
			ShipmentID:      "242-S",
			ManifestItemIDs: []string{"242.001-T"},
		},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			selectorCalled = true
			return gates.ClosePathSelection{
				ClassifierVerdict: "CASCADE",
				EngineVerdict:     gates.EngineVerdictVerified,
				SelectedClosePath: gates.ClosePathCascade,
			}
		},
	})

	if !selectorCalled {
		t.Fatalf("active in-branch shipment blocked before selection: %+v", out)
	}
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "CASCADE_APPROVAL_REQUIRED") {
		t.Fatalf("active in-branch close outcome = %+v", out)
	}
}

func TestRunCloseBundlePreservesPostMergeAdmissionOnMain(t *testing.T) {
	workspace := t.TempDir()
	closeTestGit(t, workspace, "init", "-b", "main")
	closeTestGit(t, workspace, "config", "user.email", "close-test@example.invalid")
	closeTestGit(t, workspace, "config", "user.name", "Close Test")
	if err := os.MkdirAll(filepath.Join(workspace, ".backlogit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".backlogit", ".keep"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	closeTestWriteItem(t, workspace, "242-S", "shipment", "queued", nil)
	closeTestGit(t, workspace, "add", ".backlogit")
	closeTestGit(t, workspace, "commit", "-m", "baseline")

	selectorCalled := false
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:      workspace,
		ShipmentID:     "242-S",
		FeatureID:      "242-F",
		PRModeOverride: "split",
		Classification: &gates.CascadeEligibilityResult{ShipmentID: "242-S"},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			selectorCalled = true
			return gates.ClosePathSelection{
				ClassifierVerdict: "CASCADE",
				SelectedClosePath: gates.ClosePathCascade,
			}
		},
		RequireCascadeApproval: true,
	})
	if !selectorCalled || out.ExitCode != ExitInput || !strings.Contains(out.Message, "CASCADE_APPROVAL_REQUIRED") {
		t.Fatalf("post-merge admission on main changed: selector_called=%v outcome=%+v", selectorCalled, out)
	}
}

func TestCloseBundleDryRunDoesNotMutate(t *testing.T) {
	workspace := t.TempDir()
	prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F", DryRun: true,
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			return gates.ClosePathSelection{SelectedClosePath: gates.ClosePathCascade}
		},
		Exec: func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
			t.Fatal("dry-run attempted a backlog mutation")
			return procexec.ExecResult{}, os.ErrInvalid
		},
		SessionTransitionFunc: func(context.Context) error {
			t.Fatal("dry-run attempted to transition the session")
			return os.ErrInvalid
		},
	})
	if out.ExitCode != ExitOK || !out.DryRun || out.SelectedClosePath == nil || *out.SelectedClosePath != gates.ClosePathSafeClose {
		t.Fatalf("close preview = %+v, want a non-mutating safe-close selection", out)
	}
	evidence, err := BuildEvidencePath(workspace, "242-S", "242-F")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(evidence); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not publish close evidence: %v", err)
	}
}

func TestSafeCloseVerifyAfterEachHaltsOnDrift(t *testing.T) {
	workspace := t.TempDir()
	prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T", "242.002-T"})
	execCount := 0
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:  workspace,
		ShipmentID: "242-S",
		FeatureID:  "242-F",
		Resolved:   ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			return gates.ClosePathSelection{
				ClassifierVerdict: "SAFE_CLOSE",
				SelectedClosePath: gates.ClosePathSafeClose,
			}
		},
		Classification: &gates.CascadeEligibilityResult{
			ShipmentID:      "242-S",
			ManifestItemIDs: []string{"242.001-T", "242.002-T"},
		},
		VerifyBinary: func(string, string) error { return nil },
		Exec: func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
			execCount++
			return procexec.ExecResult{ExitCode: 0}, nil
		},
		VerifyAfterEach: func(int) error {
			return os.ErrInvalid
		},
	})

	if out.ExitCode != ExitPostconditionFailed {
		t.Fatalf("drift outcome exit = %d (%s)", out.ExitCode, out.Message)
	}
	if execCount != 1 {
		t.Fatalf("safe-close continued after drift: executions=%d", execCount)
	}
	if out.PostconditionVerdict == nil || *out.PostconditionVerdict != "fail" {
		t.Fatalf("drift verdict = %v, want fail", out.PostconditionVerdict)
	}
}

func TestCloseBundleNormalizesAnchorIntoEvidenceIdentity(t *testing.T) {
	opts := CloseBundleOptions{
		Workspace: t.TempDir(), ShipmentID: "242-S", FeatureID: "242-F",
		ClosureMode: "in_branch", AnchorSHA: strings.Repeat("a", 40),
	}
	normalizeCloseBundleOptions(&opts)
	record := map[string]any{"shipment_id": opts.ShipmentID}
	applySafeCloseIdentity(record, opts, opts.Workspace)
	if opts.LastCodeAffectingHead != opts.AnchorSHA || record["last_code_affecting_head"] != opts.AnchorSHA {
		t.Fatalf("anchor not propagated: opts=%+v record=%+v", opts, record)
	}
}

func TestReplaceFrontmatterValueNormalizesCRLF(t *testing.T) {
	input := []byte("---\r\nlast_code_affecting_head: old\r\nclose_path: \"safe_close\"\r\n---\r\n\r\nbody\r\n")
	got := replaceFrontmatterValue(input, "last_code_affecting_head", strings.Repeat("a", 40))
	if bytes.Contains(got, []byte{'\r'}) {
		t.Fatalf("replacement retained CRLF: %q", got)
	}
	if !bytes.Contains(got, []byte("last_code_affecting_head: "+strings.Repeat("a", 40)+"\n")) {
		t.Fatalf("replacement omitted canonical anchor: %q", got)
	}
}

func TestCloseBundleRejectsMismatchedInBranchAnchors(t *testing.T) {
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:             t.TempDir(),
		ShipmentID:            "242-S",
		FeatureID:             "242-F",
		ClosureMode:           "in_branch",
		AnchorSHA:             strings.Repeat("a", 40),
		LastCodeAffectingHead: strings.Repeat("b", 40),
	})
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "AnchorSHA") {
		t.Fatalf("mismatched anchors were not rejected: %+v", out)
	}
}

func TestReanchorInBranchRequiresApproval(t *testing.T) {
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:        t.TempDir(),
		ShipmentID:       "242-S",
		FeatureID:        "242-F",
		ReanchorInBranch: true,
		AnchorSHA:        strings.Repeat("b", 40),
	})
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "REANCHOR_APPROVAL_REQUIRED") {
		t.Fatalf("unapproved reanchor outcome = %+v", out)
	}
}

func TestReanchorInBranchRecoversExclusiveBackupByHash(t *testing.T) {
	workspace := t.TempDir()
	evidencePath, err := BuildEvidencePath(workspace, "242-S", "242-F")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(evidencePath), 0o755); err != nil {
		t.Fatal(err)
	}
	original := map[string]any{
		"run_id":                   strings.Repeat("c", 32),
		"shipment_id":              "242-S",
		"feature_id":               "242-F",
		"phase":                    "post_close",
		"last_code_affecting_head": strings.Repeat("a", 40),
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	backup := strings.TrimSuffix(evidencePath, ".json") + ".superseded-" + strings.Repeat("c", 32) + ".json"

	predecessor, predecessorRaw, err := createOrVerifyExclusiveBackup(original, evidencePath, backup, raw)
	if err != nil {
		t.Fatal(err)
	}
	if predecessor["run_id"] != original["run_id"] || string(predecessorRaw) != string(raw) {
		t.Fatalf("first backup result = %v / %q", predecessor, predecessorRaw)
	}
	sum := sha256.Sum256(raw)
	refreshed := map[string]any{
		"run_id":                   strings.Repeat("d", 32),
		"supersedes_run_id":        strings.Repeat("c", 32),
		"superseded_sha256":        hex.EncodeToString(sum[:]),
		"last_code_affecting_head": strings.Repeat("b", 40),
	}
	predecessorID, err := reanchorPredecessorRunID(refreshed, strings.Repeat("a", 40), strings.Repeat("b", 40))
	if err != nil {
		t.Fatal(err)
	}
	if predecessorID != original["run_id"] {
		t.Fatalf("retry predecessor run = %q, want %q", predecessorID, original["run_id"])
	}
	recovered, recoveredRaw, err := createOrVerifyExclusiveBackup(refreshed, evidencePath, backup, []byte(`{"different":"current"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(recoveredRaw) != string(raw) || recovered["run_id"] != original["run_id"] {
		t.Fatalf("retry did not resume from immutable backup: %v / %q", recovered, recoveredRaw)
	}
}

func TestCompactContextThresholdsNoopAndBounded(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "docs", "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := CheckCompactContextThresholds(context.Background(), CompactContextOptions{
		Workspace:  workspace,
		Target:     "all",
		MaxFiles:   40,
		MaxSizeKiB: 500,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.CandidatesFound || got.CompactionStatus != "done" || got.ReasonCode != "threshold_noop" {
		t.Fatalf("compact result = %+v", got)
	}
}

func TestCompactContextThresholdsIncludesFreshCompletedWork(t *testing.T) {
	workspace := t.TempDir()
	now := time.Now().UTC()
	files := map[string]string{
		"docs/memory/fresh-complete.md": `---
phase: in_branch_closed
shipment_id: 249-S
---
`,
		"docs/closure/fresh-closure.md": `---
closure_status: READY
shipment_id: 249-S
---
`,
	}
	for rel, content := range files {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := CheckCompactContextThresholds(context.Background(), CompactContextOptions{
		Workspace:     workspace,
		Target:        "all",
		ThresholdDays: 14,
		MaxFiles:      40,
		MaxSizeKiB:    500,
		Now:           now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.CandidatesFound || got.ReasonCode != "threshold_candidates" || len(got.CandidatePaths) != 2 {
		t.Fatalf("fresh completed-work candidates missing: %+v", got)
	}
}

func TestCompactContextThresholdsNormalizesTargetBeforeScanning(t *testing.T) {
	workspace := t.TempDir()
	memoryDir := filepath.Join(workspace, "docs", "memory")
	if err := os.MkdirAll(memoryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(memoryDir, "candidate.md")
	if err := os.WriteFile(path, []byte("---\nphase: in_branch_closed\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := CheckCompactContextThresholds(context.Background(), CompactContextOptions{
		Workspace:     workspace,
		Target:        "  MeMoRy  ",
		ThresholdDays: 1,
		MaxSizeBytes:  1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Target != "memory" {
		t.Fatalf("target = %q, want normalized memory", got.Target)
	}
	if !got.CandidatesFound || got.FileCount != 1 || len(got.CandidatePaths) != 1 {
		t.Fatalf("normalized compact result = %+v", got)
	}
}

func TestCompactContextThresholdsExcludeUnresolvedCompletedWorkCandidates(t *testing.T) {
	workspace := t.TempDir()
	files := map[string]string{
		"docs/memory/active.md": `---
phase: in_branch_closed
status: active
shipment_id: 249-S
---
`,
		"docs/memory/completed.md": `---
phase: in_branch_closed
shipment_id: 249-S
---
`,
		"docs/closure/blocked.md": `---
closure_status: BLOCKED
shipment_id: 249-S
---
`,
		"docs/closure/open.md": `---
closure_status: READY_WITH_CONDITIONS
conditions:
  - condition: pending
    satisfied: false
shipment_id: 249-S
---
`,
		"docs/closure/ready-with-open-list.md": `---
closure_status: READY
conditions:
  - condition: already complete but malformed for READY
    satisfied: true
shipment_id: 249-S
---
`,
		"docs/closure/satisfied.md": `---
closure_status: READY_WITH_CONDITIONS
conditions:
  - condition: complete
    satisfied: true
shipment_id: 249-S
---
`,
	}
	for rel, content := range files {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := CheckCompactContextThresholds(context.Background(), CompactContextOptions{
		Workspace:    workspace,
		Target:       "all",
		MaxFiles:     1,
		MaxSizeBytes: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"docs/closure/satisfied.md", "docs/memory/completed.md"}
	if !got.CandidatesFound || strings.Join(got.CandidatePaths, ",") != strings.Join(want, ",") {
		t.Fatalf("over-threshold candidates = %v, want only completed work %v", got.CandidatePaths, want)
	}
}

func TestCloseBundleHooksCannotBypassAdmission(t *testing.T) {
	selectorCalled := false
	out := RunCloseBundle(context.Background(), CloseBundleOptions{
		Workspace:  t.TempDir(),
		ShipmentID: "242-S",
		FeatureID:  "242-F",
		Classification: &gates.CascadeEligibilityResult{
			ShipmentID:      "242-S",
			ManifestItemIDs: []string{"242.001-T"},
		},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			selectorCalled = true
			return gates.ClosePathSelection{
				ClassifierVerdict: "SAFE_CLOSE",
				SelectedClosePath: gates.ClosePathSafeClose,
			}
		},
	})
	if out.ExitCode != ExitInput || selectorCalled {
		t.Fatalf("admission was bypassed by classification hooks: selector_called=%v outcome=%+v", selectorCalled, out)
	}
}

func TestSafeClosePublishesPassOnlyAfterSessionTransition(t *testing.T) {
	for _, tc := range []struct {
		name          string
		transitionErr error
		wantVerdict   string
		wantExit      int
	}{
		{name: "success", wantVerdict: "pass", wantExit: ExitOK},
		{name: "failure", transitionErr: errors.New("transition failed"), wantVerdict: "fail", wantExit: ExitPostconditionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
			evidencePath, err := BuildEvidencePath(workspace, "242-S", "242-F")
			if err != nil {
				t.Fatal(err)
			}
			transitionCalled := false
			opts := CloseBundleOptions{
				Workspace:  workspace,
				ShipmentID: "242-S",
				FeatureID:  "242-F",
				Resolved:   ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
				SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
					return gates.ClosePathSelection{
						ClassifierVerdict: "SAFE_CLOSE",
						SelectedClosePath: gates.ClosePathSafeClose,
					}
				},
				Classification: &gates.CascadeEligibilityResult{
					ShipmentID:      "242-S",
					ManifestItemIDs: []string{"242.001-T"},
				},
				VerifyBinary: func(string, string) error { return nil },
				Exec:         closeTestSafeExec(t, workspace),
				SessionTransitionFunc: func(context.Context) error {
					transitionCalled = true
					record := readCloseTestRecord(t, evidencePath)
					if phase, _ := record["phase"].(string); phase != "post_close" {
						t.Fatalf("transition did not observe durable pending phase, got %q", phase)
					}
					post, ok := record["post_close"].(map[string]any)
					if !ok || post["session_transition"] != "pending" {
						t.Fatalf("transition did not observe pending evidence: %+v", record)
					}
					return tc.transitionErr
				},
			}
			out := RunCloseBundle(context.Background(), opts)
			if !transitionCalled {
				t.Fatal("session transition was not called")
			}
			if out.ExitCode != tc.wantExit {
				t.Fatalf("close exit = %d (%s), want %d", out.ExitCode, out.Message, tc.wantExit)
			}
			record := readCloseTestRecord(t, evidencePath)
			post, ok := record["post_close"].(map[string]any)
			if !ok {
				t.Fatalf("durable post_close missing: %+v", record)
			}
			if verdict, _ := post["postcondition_verdict"].(string); verdict != "pass" {
				t.Fatalf("durable post_close verdict = %q, want pass (%+v)", verdict, record)
			}
			transition, _ := post["session_transition"].(string)
			wantTransition := "complete"
			if tc.transitionErr != nil {
				wantTransition = "pending"
			}
			if transition != wantTransition {
				t.Fatalf("session_transition = %q, want %q", transition, wantTransition)
			}
			if tc.transitionErr != nil {
				journal, err := LoadJournal(JournalDir(workspace, "242-S", "242-F"))
				if err != nil {
					t.Fatal(err)
				}
				if journal.State != "transition_pending" || journal.PhaseWritten != "post_close" {
					t.Fatalf("failed transition journal is not recoverable: %+v", journal)
				}
				opts.SessionTransitionFunc = func(context.Context) error { return nil }
				retry := RunCloseBundle(context.Background(), opts)
				if retry.ExitCode != ExitOK || !retry.Recovered {
					t.Fatalf("failed transition could not be retried: %+v", retry)
				}
				recoveredPost, _ := readCloseTestRecord(t, evidencePath)["post_close"].(map[string]any)
				if recoveredPost["session_transition"] != "complete" {
					t.Fatalf("retry did not complete transition: %+v", recoveredPost)
				}
			}
		})
	}
}

func TestSafeCloseRecoversPendingSessionTransitionAfterCrash(t *testing.T) {
	workspace := t.TempDir()
	prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
	main := strings.TrimSpace(closeTestGitOutput(t, workspace, "rev-parse", "HEAD"))
	opts := CloseBundleOptions{
		Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F",
		MergeSHA: main,
		Resolved: ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
		SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
			return gates.ClosePathSelection{
				ClassifierVerdict: "SAFE_CLOSE", SelectedClosePath: gates.ClosePathSafeClose,
			}
		},
		Classification: &gates.CascadeEligibilityResult{
			ShipmentID: "242-S", ManifestItemIDs: []string{"242.001-T"},
		},
		VerifyBinary: func(string, string) error { return nil },
		Exec:         closeTestSafeExec(t, workspace),
	}
	transitionCompleted := false
	opts.SessionTransitionFunc = func(context.Context) error {
		transitionCompleted = true
		panic("simulated crash")
	}
	func() {
		defer func() {
			if recover() != "simulated crash" {
				t.Fatal("missing simulated crash")
			}
		}()
		RunCloseBundle(context.Background(), opts)
	}()
	transitionCalls := 0
	opts.SessionTransitionFunc = func(context.Context) error {
		transitionCalls++
		if !transitionCompleted {
			return errors.New("session transition did not survive crash")
		}
		return nil
	}
	out := RunCloseBundle(context.Background(), opts)
	if out.ExitCode != ExitOK || !out.Recovered || transitionCalls != 1 {
		t.Fatalf("pending transition recovery=%+v calls=%d", out, transitionCalls)
	}
}

func TestSafeCloseRecoversDurableCompleteTransitionWithStaleJournal(t *testing.T) {
	for _, staleState := range []string{"transition_pending", "spawned"} {
		t.Run(staleState, func(t *testing.T) {
			workspace := t.TempDir()
			prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
			execCount := 0
			safeExec := closeTestSafeExec(t, workspace)
			opts := CloseBundleOptions{
				Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F",
				Resolved: ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
				SelectClosePath: func(gates.CascadeEligibilityResult) gates.ClosePathSelection {
					return gates.ClosePathSelection{
						ClassifierVerdict: "SAFE_CLOSE", SelectedClosePath: gates.ClosePathSafeClose,
					}
				},
				Classification: &gates.CascadeEligibilityResult{
					ShipmentID: "242-S", ManifestItemIDs: []string{"242.001-T"},
				},
				VerifyBinary: func(string, string) error { return nil },
				Exec: func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
					execCount++
					return safeExec(ctx, spec)
				},
				SessionTransitionFunc: func(context.Context) error {
					return errors.New("leave transition recoverable")
				},
			}
			first := RunCloseBundle(context.Background(), opts)
			if first.ExitCode != ExitPostconditionFailed {
				t.Fatalf("first close = %+v", first)
			}
			evPath, err := BuildEvidencePath(workspace, "242-S", "242-F")
			if err != nil {
				t.Fatal(err)
			}
			record := readCloseTestRecord(t, evPath)
			post := record["post_close"].(map[string]any)
			post["session_transition"] = "complete"
			delete(post, "session_transition_error")
			delete(post, "failures")
			record["completed_at"] = UTCNow()
			if _, err := WriteEvidenceRecord(workspace, "242-S", "242-F", record); err != nil {
				t.Fatal(err)
			}
			jDir := JournalDir(workspace, "242-S", "242-F")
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
			execsBeforeRetry := execCount
			retry := RunCloseBundle(context.Background(), opts)
			if retry.ExitCode != ExitOK || !retry.Recovered || transitionCalls != 0 || execCount != execsBeforeRetry {
				t.Fatalf("durable complete recovery = %+v, transition calls = %d, execs = %d", retry, transitionCalls, execCount)
			}
			finalJournal, err := LoadJournal(jDir)
			if err != nil {
				t.Fatal(err)
			}
			if finalJournal.State != "complete" || finalJournal.Outcome != "completed" ||
				finalJournal.ExitCode == nil || *finalJournal.ExitCode != ExitOK {
				t.Fatalf("stale journal was not finalized: %+v", finalJournal)
			}
		})
	}
}

func TestVerifyArchiveDeletionBoundDetectsIndexAndWorktreeDeletions(t *testing.T) {
	workspace := t.TempDir()
	archive := filepath.Join(workspace, ".backlogit", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"staged.md", "unstaged.md"} {
		if err := os.WriteFile(filepath.Join(archive, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	closeTestGit(t, workspace, "init", "-b", "main")
	closeTestGit(t, workspace, "config", "user.email", "close-test@example.invalid")
	closeTestGit(t, workspace, "config", "user.name", "Close Test")
	closeTestGit(t, workspace, "add", ".backlogit")
	closeTestGit(t, workspace, "commit", "-m", "baseline")
	closeTestGit(t, workspace, "rm", ".backlogit/archive/staged.md")
	if err := os.Remove(filepath.Join(archive, "unstaged.md")); err != nil {
		t.Fatal(err)
	}

	err := verifyArchiveDeletionBound(context.Background(), procexec.ExecFixedArgv, workspace)
	if err == nil {
		t.Fatal("archive deletion check passed with staged and unstaged tracked deletions")
	}
	if message := err.Error(); !strings.Contains(message, "staged.md") || !strings.Contains(message, "unstaged.md") {
		t.Fatalf("archive deletion check missed a deletion class: %v", err)
	}
}

func TestCloseBundleRedactsBeforeShaping(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a", 32)
	raw := "Error token=" + secret + "\n" + strings.Repeat("x", 20_000)
	got := shapeCloseBundleOutput(raw, t.TempDir())
	if strings.Contains(got, secret) || strings.Contains(got, "ghp_") {
		t.Fatalf("shaped output leaked secret: %q", got[:min(len(got), 200)])
	}
	if Estimate := len(got); Estimate > outputGuardBytes {
		t.Fatalf("shaped output bytes=%d, guard=%d", Estimate, outputGuardBytes)
	}
}

func prepareCloseAdmissionWorkspace(t *testing.T, workspace string, members []string) {
	t.Helper()
	closeTestGit(t, workspace, "init", "-b", "main")
	closeTestGit(t, workspace, "config", "user.email", "close-test@example.invalid")
	closeTestGit(t, workspace, "config", "user.name", "Close Test")
	closeTestGit(t, workspace, "switch", "-c", "feat/test")
	closeTestWriteItem(t, workspace, "242-S", "shipment", "queued", members)
	for _, member := range members {
		closeTestWriteItem(t, workspace, member, "task", "queued", nil)
	}
	closeTestGit(t, workspace, "add", ".backlogit")
	closeTestGit(t, workspace, "commit", "-m", "stage shipment")
}

func closeTestWriteItem(t *testing.T, workspace, id, artifactType, status string, members []string) {
	t.Helper()
	queue := filepath.Join(workspace, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: " + id + "\nartifact_type: " + artifactType + "\nstatus: " + status + "\ntitle: test\n"
	if len(members) > 0 {
		body += "custom_fields:\n  items: [\"" + strings.Join(members, "\", \"") + "\"]\n"
	}
	body += "---\n"
	if err := os.WriteFile(filepath.Join(queue, id+".md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func closeTestGit(t *testing.T, workspace string, args ...string) {
	t.Helper()
	_ = closeTestGitOutput(t, workspace, args...)
}

func closeTestGitOutput(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	argv := append([]string{"git"}, args...)
	result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           argv,
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: procexec.DefaultMaxExecOutputBytes,
		WorkspaceRoot:  workspace,
	})
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("%s failed: exit=%d err=%v stdout=%s stderr=%s", strings.Join(argv, " "), result.ExitCode, err, result.Stdout, result.Stderr)
	}
	return string(result.Stdout)
}

func closeTestSafeExec(t *testing.T, workspace string) func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
	t.Helper()
	return func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		argv := spec.Argv
		if len(argv) == 0 {
			return procexec.ExecResult{ExitCode: 2}, errors.New("empty argv")
		}
		if argv[0] == "git" {
			return procexec.ExecResult{ExitCode: 0}, nil
		}
		if len(argv) < 3 || argv[1] != "archive" && argv[1] != "move" {
			return procexec.ExecResult{ExitCode: 2}, fmt.Errorf("unexpected close argv %q", argv)
		}
		switch argv[1] {
		case "move":
			path := filepath.Join(workspace, ".backlogit", "queue", argv[2]+".md")
			if err := closeTestSetFrontmatter(path, "status", argv[len(argv)-1], ""); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
		case "archive":
			id := argv[2]
			queuePath := filepath.Join(workspace, ".backlogit", "queue", id+".md")
			archiveDir := filepath.Join(workspace, ".backlogit", "archive")
			if err := os.MkdirAll(archiveDir, 0o755); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
			status := "archived"
			archivedStatus := ""
			if id == "242-S" {
				status = "shipped"
				archivedStatus = "shipped"
			}
			if err := closeTestSetFrontmatter(queuePath, "status", status, archivedStatus); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
			if err := os.Rename(queuePath, filepath.Join(archiveDir, id+".md")); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
		}
		return procexec.ExecResult{ExitCode: 0}, nil
	}
}

func closeTestSetFrontmatter(path, key, value, archivedStatus string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	found := false
	for i := range lines {
		if strings.HasPrefix(lines[i], key+":") {
			lines[i] = key + ": " + value
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("%s has no %s field", path, key)
	}
	if archivedStatus != "" {
		insert := len(lines) - 2
		lines = append(lines, "")
		copy(lines[insert+1:], lines[insert:])
		lines[insert] = "archived_status: " + archivedStatus
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

func TestUnapprovedEligibleCascadeReturnsNonmutatingApprovalRequired(t *testing.T) {
	if !backlogexec.CloseBaselineSupported() {
		t.Skip("this platform has no certified Backlogit close build")
	}
	for _, tt := range []struct {
		name   string
		native bool
		allow  bool
		want   string
	}{
		{"ship close", true, false, "CASCADE_APPROVAL_REQUIRED: --allow-cascade and --operator-reason are required"},
		{"close-bundle", false, false, "CASCADE_APPROVAL_REQUIRED: --allow-cascade and --operator-reason are required"},
		{"approval without a reason stays distinct", false, true, "CASCADE_APPROVAL_REQUIRED: --operator-reason is required with --allow-cascade"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
			var mutations []string
			exec := func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
				if len(spec.Argv) > 1 && spec.Argv[1] == "version" {
					payload := fmt.Sprintf(`{"version":%q,"commit":%q}`, backlogexec.CloseVersion, backlogexec.CloseCommit)
					return procexec.ExecResult{Stdout: []byte(payload)}, nil
				}
				mutations = append(mutations, strings.Join(spec.Argv, " "))
				return procexec.ExecResult{ExitCode: 2}, errors.New("unapproved close reached the engine")
			}
			out := RunCloseBundle(context.Background(), CloseBundleOptions{
				Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F", MergeSHA: strings.Repeat("a", 40),
				NativeShipOnly: tt.native, ApplyLinkedDispositions: true, AllowCascade: tt.allow,
				Resolved: ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)},
				Classification: &gates.CascadeEligibilityResult{
					ShipmentID: "242-S", ManifestItemIDs: []string{"242.001-T"}, EligibleForCascadeShip: true, ReasonCode: "ELIGIBLE",
				},
				Exec:         exec,
				VerifyBinary: func(string, string) error { return nil },
				SessionTransitionFunc: func(context.Context) error {
					t.Error("unapproved close transitioned the session")
					return nil
				},
			})
			if out.ExitCode != ExitInput || !strings.HasPrefix(out.Message, tt.want) ||
				out.SelectedClosePath == nil || *out.SelectedClosePath != gates.ClosePathCascade {
				t.Fatalf("unapproved eligible cascade = %+v, want %q without a SAFE_CLOSE downgrade", out, tt.want)
			}
			if len(mutations) != 0 {
				t.Fatalf("unapproved cascade reached the engine: %v", mutations)
			}
			if evidence, err := BuildEvidencePath(workspace, "242-S", "242-F"); err != nil {
				t.Fatal(err)
			} else if _, err := os.Stat(evidence); !os.IsNotExist(err) {
				t.Fatalf("unapproved cascade wrote close evidence: %v", err)
			}
		})
	}
}

func TestCloseBundleRefusesAnUncertifiedExecutableBeforeAnyMutation(t *testing.T) {
	if !backlogexec.CloseBaselineSupported() {
		t.Skip("this platform has no certified Backlogit close build")
	}
	blob := filepath.Join(t.TempDir(), "backlogit")
	if err := os.WriteFile(blob, []byte("fake bytes, not a Backlogit build"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		sha     string
		version func() ([]byte, error)
	}{
		{"unidentifiable byte blob", "a", func() ([]byte, error) { return nil, errors.New("not a Backlogit executable") }},
		{"certified version with an uncertified commit", "a", func() ([]byte, error) {
			return []byte(fmt.Sprintf(`{"version":%q,"commit":"deadbee"}`, backlogexec.CloseVersion)), nil
		}},
		{"certified version and commit with an untrusted digest", "e", func() ([]byte, error) {
			return []byte(fmt.Sprintf(`{"version":%q,"commit":%q}`, backlogexec.CloseVersion, backlogexec.CloseCommit)), nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			prepareCloseAdmissionWorkspace(t, workspace, []string{"242.001-T"})
			var mutations []string
			exec := func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
				if len(spec.Argv) > 1 && spec.Argv[1] == "version" {
					stdout, err := tt.version()
					return procexec.ExecResult{Stdout: stdout}, err
				}
				mutations = append(mutations, strings.Join(spec.Argv, " "))
				return procexec.ExecResult{ExitCode: 2}, errors.New("uncertified engine reached")
			}
			out := RunCloseBundle(context.Background(), CloseBundleOptions{
				Workspace: workspace, ShipmentID: "242-S", FeatureID: "242-F", MergeSHA: strings.Repeat("a", 40),
				ApplyLinkedDispositions: true, AllowCascade: true, OperatorReason: "test",
				Resolved: ResolvedBinary{Path: blob, SHA256: strings.Repeat(tt.sha, 64)},
				Classification: &gates.CascadeEligibilityResult{
					ShipmentID: "242-S", ManifestItemIDs: []string{"242.001-T"}, EligibleForCascadeShip: true, ReasonCode: "ELIGIBLE",
				},
				Exec:         exec,
				VerifyBinary: func(string, string) error { return nil },
				SessionTransitionFunc: func(context.Context) error {
					t.Error("uncertified close transitioned the session")
					return nil
				},
			})
			if out.ExitCode != ExitInput || len(mutations) != 0 || out.PostconditionVerdict != nil || !strings.Contains(out.Message, "Backlogit") {
				t.Fatalf("uncertified executable close = %+v, engine mutations = %v", out, mutations)
			}
			if evidence, err := BuildEvidencePath(workspace, "242-S", "242-F"); err != nil {
				t.Fatal(err)
			} else if _, err := os.Stat(evidence); !os.IsNotExist(err) {
				t.Fatalf("refused close wrote close evidence: %v", err)
			}
		})
	}
}

func readCloseTestRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	return record
}
