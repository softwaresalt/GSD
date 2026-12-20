package checkpoint

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestVerifyCheckpointTerminalCondition_CustomClosureDirAndUnsatisfiedConditions(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
	initFinalizeGitRepo(t, ws)
	for _, dir := range []string{
		filepath.Join(ws, ".gsd"),
		filepath.Join(ws, ".backlogit", "archive"),
		filepath.Join(ws, "docs", "closure-custom"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte("docs:\n  root: docs\n  subdirectories:\n    closure: closure-custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	closureDir, err := gates.ResolveClosureDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(ws, "docs", "closure-custom"); closureDir != want {
		t.Fatalf("closure directory = %q, want %q", closureDir, want)
	}
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "archive", "237-S.md"), []byte("---\nid: 237-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	filename := "checkpoint-20261111-000000.json"
	rec := CheckpointRecord{
		SchemaVersion: 1,
		Agent:         "ship",
		SessionID:     "ship-230003-regression",
		Phase:         "post-merge-closure",
		Status:        "active",
		ResumeHint:    "Verify closure for 237-S.",
		Context:       map[string]any{"shipment_id": "237-S", "feature_id": "230-F"},
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	closureName := "237-S-230-F-post-merge-closure.md"
	for _, tc := range []struct {
		name      string
		satisfied string
		accepted  bool
	}{
		{name: "one-unsatisfied", satisfied: "false"},
		{name: "all-satisfied", satisfied: "true", accepted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closure := "---\nshipment_id: 237-S\nfeature_id: 230-F\nclosure_status: READY_WITH_CONDITIONS\ncompaction_status: done\nconditions:\n" +
				"  - condition: First verification\n    satisfied: true\n    evidence: docs/plans/test-plan.md\n" +
				"  - condition: Second verification\n    satisfied: " + tc.satisfied + "\n    evidence: docs/plans/test-plan.md\n---\n# Closure\n"
			if err := os.WriteFile(filepath.Join(closureDir, closureName), []byte(closure), 0o644); err != nil {
				t.Fatal(err)
			}
			runGit("add", "--", filepath.ToSlash(filepath.Join("docs", "closure-custom", closureName)))
			runGit("commit", "-m", tc.name)
			runGit("update-ref", "refs/remotes/origin/main", runGit("rev-parse", "HEAD"))

			proof, err := VerifyCheckpointTerminalCondition(context.Background(), ws, "ship", filename, rec)
			if !tc.accepted {
				if err == nil || !strings.Contains(err.Error(), "gates.ClosureArtifactComplete") {
					t.Fatalf("unsatisfied condition must be refused by closure predicate: proof=%+v err=%v", proof, err)
				}
				if proof.Kind != "" {
					t.Fatalf("refused closure returned terminal proof: %+v", proof)
				}
				return
			}
			if err != nil {
				t.Fatalf("satisfied closure refused: %v", err)
			}
			wantPath := "docs/closure-custom/" + closureName
			if proof.Kind != "shipment_closed" || proof.ShipmentID != "237-S" || proof.ClosureArtifactPath != wantPath || proof.Filename != filename {
				t.Fatalf("unexpected terminal proof: %+v", proof)
			}
		})
	}
}

func initFinalizeGitRepo(t *testing.T, ws string) (headSHA, mergeSHA string) {
	t.Helper()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test User")
	runGit("config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(ws, "README.md"), []byte("# base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial commit")

	runGit("checkout", "-b", "plan/test-feature")
	if err := os.MkdirAll(filepath.Join(ws, "docs", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "docs", "plans", "test-plan.md"), []byte("# plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "docs/plans/test-plan.md")
	runGit("commit", "-m", "add plan")
	headSHA = runGit("rev-parse", "HEAD")

	runGit("checkout", "main")
	runGit("merge", "--no-ff", "plan/test-feature", "-m", "Merge pull request #42")
	mergeSHA = runGit("rev-parse", "HEAD")
	runGit("update-ref", "refs/remotes/origin/main", mergeSHA)
	return headSHA, mergeSHA
}

func writeCheckpointJSON(t *testing.T, dir, filename string, doc map[string]any) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, filename)
	if err := os.WriteFile(full, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestAutoFinalize_ConfirmedMergedPRResolvesNamedPublicationCheckpoint(t *testing.T) {
	ws := t.TempDir()
	headSHA, mergeSHA := initFinalizeGitRepo(t, ws)

	ckptDir := filepath.Join(ws, ".backlogit", "checkpoints")
	ckptFile := "checkpoint-20261108-120000.json"
	ckptPath := writeCheckpointJSON(t, ckptDir, ckptFile, map[string]any{
		"schema_version": 1,
		"agent":          "stage",
		"session_id":     "stage-20261108",
		"phase":          "plan-publication-pr-review-blocked",
		"status":         "active",
		"resume_hint":    "Wait for PR #42 review and merge.",
		"context": map[string]any{
			"pr_number":   42,
			"shipment_id": "236-S",
			"feature_id":  "229-F",
		},
	})

	var delegateCalls [][]string
	restore := SetRunner(func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
		delegateCalls = append(delegateCalls, append([]string(nil), argv...))
		if len(argv) >= 4 && argv[0] == "backlogit" && argv[1] == "checkpoint" && argv[2] == "resolve" {
			target := filepath.Join(workspace, ".backlogit", "checkpoints", argv[3])
			raw, err := os.ReadFile(target)
			if err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
			m["status"] = "resolved"
			updated, _ := json.MarshalIndent(m, "", "  ")
			if err := os.WriteFile(target, append(updated, '\n'), 0o600); err != nil {
				return procexec.ExecResult{ExitCode: 1}, err
			}
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte(`{"ok":true,"status":"resolved"}`)}, nil
		}
		if len(argv) >= 2 && argv[0] == "backlogit" && argv[1] == "sync" {
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte("synced")}, nil
		}
		return procexec.ExecResult{ExitCode: 1}, nil
	})
	defer restore()

	ghStub := func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
		if len(argv) >= 3 && argv[0] == "gh" && argv[1] == "pr" && argv[2] == "view" {
			resp := map[string]any{
				"number":      42,
				"state":       "MERGED",
				"baseRefName": "main",
				"headRefOid":  headSHA,
				"mergeCommit": map[string]any{"oid": mergeSHA},
			}
			b, _ := json.Marshal(resp)
			return procexec.ExecResult{ExitCode: 0, Stdout: b}, nil
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = workspace
		out, err := cmd.CombinedOutput()
		if err != nil {
			return procexec.ExecResult{ExitCode: 1, Stderr: out}, err
		}
		return procexec.ExecResult{ExitCode: 0, Stdout: out}, nil
	}

	preBytes, err := os.ReadFile(ckptPath)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Read-only inspection must return TerminalProof and perform zero mutations.
	candidates, err := AutoFinalizeEligibleCheckpoints(context.Background(), ws, "stage", ghStub)
	if err != nil {
		t.Fatalf("AutoFinalizeEligibleCheckpoints failed: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected 1 eligible candidate, got %d", len(candidates))
	}
	if candidates[0].Filename != ckptFile || candidates[0].PRNumber != 42 || candidates[0].MergeCommitOID != mergeSHA {
		t.Fatalf("unexpected candidate proof: %+v", candidates[0])
	}
	if len(delegateCalls) != 0 {
		t.Fatalf("expected zero delegate calls during read-only inspection, got %v", delegateCalls)
	}
	afterInspectBytes, err := os.ReadFile(ckptPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(preBytes) != string(afterInspectBytes) {
		t.Fatalf("read-only inspection mutated checkpoint file")
	}

	// 2. Confirmed single-checkpoint finalization resolves the named checkpoint via delegate.
	res, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "stage", ckptFile, true, candidates[0])
	if err != nil {
		t.Fatalf("AutoFinalizeCheckpointWithCAS failed: %v", err)
	}
	if !res.Resolved || res.Filename != ckptFile {
		t.Fatalf("expected resolved result for %s, got %+v", ckptFile, res)
	}
	if len(delegateCalls) != 2 {
		t.Fatalf("expected 2 delegate calls (resolve + sync), got %v", delegateCalls)
	}
	var resolvedDoc map[string]any
	finalBytes, err := os.ReadFile(ckptPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(finalBytes, &resolvedDoc); err != nil {
		t.Fatal(err)
	}
	if resolvedDoc["status"] != "resolved" {
		t.Fatalf("expected status resolved, got %v", resolvedDoc["status"])
	}
}

func TestAutoFinalize_ConfirmedShippedArchiveWithClosureEvidenceResolvesNamedCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rootDir  string
		override string
		bothDirs bool
	}{
		{name: ".backlogit", rootDir: ".backlogit"},
		{name: ".backlog", rootDir: ".backlog"},
		{name: "BACKLOGIT_WORKSPACE_DIR-override", rootDir: ".backlog", override: ".backlog", bothDirs: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if tc.override != "" {
				t.Setenv("BACKLOGIT_WORKSPACE_DIR", tc.override)
			} else {
				_ = os.Unsetenv("BACKLOGIT_WORKSPACE_DIR")
			}
			if tc.bothDirs {
				if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			rootDir := tc.rootDir

			// Configure custom closure dir in .gsd/config.yaml to verify ResolveClosureDir integration.
			if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			cfgYAML := "docs:\n  root: \"docs\"\n  subdirectories:\n    closure: \"closure-custom\"\n"
			if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(cfgYAML), 0o644); err != nil {
				t.Fatal(err)
			}

			// Initialize git repo and commit complete closure artifact on origin/main.
			runGit := func(args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = ws
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
				}
				return strings.TrimSpace(string(out))
			}
			runGit("init", "-b", "main")
			runGit("config", "user.name", "Test User")
			runGit("config", "user.email", "test@example.com")

			closureDir := filepath.Join(ws, "docs", "closure-custom")
			if err := os.MkdirAll(closureDir, 0o755); err != nil {
				t.Fatal(err)
			}
			closureContent := "---\nshipment_id: \"236-S\"\nfeature_id: \"229-F\"\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n# Closure\n"
			closureFile := filepath.Join(closureDir, "236-S-229-F-post-merge-closure.md")
			if err := os.WriteFile(closureFile, []byte(closureContent), 0o644); err != nil {
				t.Fatal(err)
			}
			runGit("add", ".")
			runGit("commit", "-m", "commit closure artifact")
			mainSHA := runGit("rev-parse", "HEAD")
			runGit("update-ref", "refs/remotes/origin/main", mainSHA)

			// Write archived shipped shipment record.
			archiveDir := filepath.Join(ws, rootDir, "archive")
			if err := os.MkdirAll(archiveDir, 0o755); err != nil {
				t.Fatal(err)
			}
			shipmentMD := "---\nid: 236-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n# Shipment 236-S\n"
			if err := os.WriteFile(filepath.Join(archiveDir, "236-S.md"), []byte(shipmentMD), 0o644); err != nil {
				t.Fatal(err)
			}

			ckptDir := filepath.Join(ws, rootDir, "checkpoints")
			ckptFile := "checkpoint-20261108-130000.json"
			writeCheckpointJSON(t, ckptDir, ckptFile, map[string]any{
				"schema_version": 1,
				"agent":          "ship",
				"session_id":     "ship-20261108",
				"phase":          "post-merge-closure",
				"status":         "active",
				"resume_hint":    "Complete post-merge closure for 236-S.",
				"context": map[string]any{
					"shipment_id": "236-S",
					"feature_id":  "229-F",
				},
			})

			restore := SetRunner(func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
				if len(argv) >= 4 && argv[0] == "backlogit" && argv[1] == "checkpoint" && argv[2] == "resolve" {
					target := filepath.Join(ckptDir, argv[3])
					raw, err := os.ReadFile(target)
					if err != nil {
						return procexec.ExecResult{ExitCode: 1}, err
					}
					var m map[string]any
					_ = json.Unmarshal(raw, &m)
					m["status"] = "resolved"
					updated, _ := json.MarshalIndent(m, "", "  ")
					_ = os.WriteFile(target, append(updated, '\n'), 0o600)
					return procexec.ExecResult{ExitCode: 0, Stdout: []byte(`{"ok":true}`)}, nil
				}
				return procexec.ExecResult{ExitCode: 0}, nil
			})
			defer restore()

			candidates, err := AutoFinalizeEligibleCheckpoints(context.Background(), ws, "ship")
			if err != nil {
				t.Fatalf("AutoFinalizeEligibleCheckpoints failed: %v", err)
			}
			if len(candidates) != 1 || candidates[0].ShipmentID != "236-S" {
				t.Fatalf("expected 1 candidate for 236-S, got %+v", candidates)
			}

			res, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", ckptFile, true, candidates[0])
			if err != nil || !res.Resolved {
				t.Fatalf("AutoFinalizeCheckpointWithCAS failed: res=%+v err=%v", res, err)
			}
		})
	}
}

func TestAutoFinalize_RefusesUnconfirmedBatchOrInterruptedPostArchiveOrCrossRoleCheckpoints(t *testing.T) {
	ws := t.TempDir()
	headSHA, mergeSHA := initFinalizeGitRepo(t, ws)

	// Archive 236-S as shipped, but write an INCOMPLETE closure artifact (READY_WITH_CONDITIONS with satisfied: false).
	archiveDir := filepath.Join(ws, ".backlogit", "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archiveDir, "236-S.md"), []byte("---\nid: 236-S\nstatus: archived\narchived_status: shipped\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	closureDir := filepath.Join(ws, "docs", "closure")
	if err := os.MkdirAll(closureDir, 0o755); err != nil {
		t.Fatal(err)
	}
	incompleteClosure := "---\nshipment_id: \"236-S\"\nfeature_id: \"229-F\"\nclosure_status: \"READY_WITH_CONDITIONS\"\ncompaction_status: \"done\"\nconditions:\n  - condition: \"follow up\"\n    satisfied: false\n---\n"
	if err := os.WriteFile(filepath.Join(closureDir, "236-S-229-F-post-merge-closure.md"), []byte(incompleteClosure), 0o644); err != nil {
		t.Fatal(err)
	}

	ckptDir := filepath.Join(ws, ".backlogit", "checkpoints")
	// 1. Interrupted post-archive checkpoint (incomplete closure)
	interruptedFile := "checkpoint-20261108-140000.json"
	writeCheckpointJSON(t, ckptDir, interruptedFile, map[string]any{
		"schema_version": 1,
		"agent":          "ship",
		"session_id":     "ship-interrupted",
		"phase":          "post-merge-closure",
		"status":         "active",
		"resume_hint":    "Finish closure for 236-S.",
		"context": map[string]any{
			"shipment_id": "236-S",
			"feature_id":  "229-F",
		},
	})

	// 2. Stage-owned merged PR checkpoint inspected by ship (cross-role)
	stageFile := "checkpoint-20261108-140001.json"
	writeCheckpointJSON(t, ckptDir, stageFile, map[string]any{
		"schema_version": 1,
		"agent":          "stage",
		"session_id":     "stage-pr",
		"phase":          "plan-publication-awaiting-merge",
		"status":         "active",
		"resume_hint":    "Await PR #42 merge.",
		"context": map[string]any{
			"pr_number": 42,
		},
	})

	ghStub := func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
		if len(argv) >= 3 && argv[0] == "gh" && argv[1] == "pr" && argv[2] == "view" {
			resp := map[string]any{
				"number":      42,
				"state":       "MERGED",
				"baseRefName": "main",
				"headRefOid":  headSHA,
				"mergeCommit": map[string]any{"oid": mergeSHA},
			}
			b, _ := json.Marshal(resp)
			return procexec.ExecResult{ExitCode: 0, Stdout: b}, nil
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = workspace
		out, err := cmd.CombinedOutput()
		if err != nil {
			return procexec.ExecResult{ExitCode: 1, Stderr: out}, err
		}
		return procexec.ExecResult{ExitCode: 0, Stdout: out}, nil
	}

	// Ship inspection must find 0 candidates (interrupted closure is rejected, stage checkpoint is cross-role).
	shipCandidates, err := AutoFinalizeEligibleCheckpoints(context.Background(), ws, "ship", ghStub)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shipCandidates) != 0 {
		t.Fatalf("expected 0 eligible ship candidates, got %+v", shipCandidates)
	}

	// Stage inspection finds stageFile, but unconfirmed AutoFinalizeCheckpointWithCAS or empty filename or cross-role call must fail closed.
	stageCandidates, err := AutoFinalizeEligibleCheckpoints(context.Background(), ws, "stage", ghStub)
	if err != nil || len(stageCandidates) != 1 {
		t.Fatalf("expected 1 stage candidate, got %+v (err=%v)", stageCandidates, err)
	}
	if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "stage", stageFile, false, stageCandidates[0]); err == nil {
		t.Fatalf("expected error when confirmed == false")
	}
	if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "stage", "", true, stageCandidates[0]); err == nil {
		t.Fatalf("expected error when filename is empty")
	}
	if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", stageFile, true, stageCandidates[0]); err == nil {
		t.Fatalf("expected error on cross-role finalization attempt")
	}

	// 3. Squash-merged PR (single parent, P-009 violation) and non-PR/non-closure build phase must be refused.
	squashStub := func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
		if len(argv) >= 3 && argv[0] == "gh" && argv[1] == "pr" && argv[2] == "view" {
			// Return headSHA (a single-parent commit) as mergeCommit.oid to simulate a squash merge.
			resp := map[string]any{
				"number":      42,
				"state":       "MERGED",
				"baseRefName": "main",
				"headRefOid":  headSHA,
				"mergeCommit": map[string]any{"oid": headSHA},
			}
			b, _ := json.Marshal(resp)
			return procexec.ExecResult{ExitCode: 0, Stdout: b}, nil
		}
		return ghStub(ctx, workspace, argv)
	}
	squashCandidates, err := AutoFinalizeEligibleCheckpoints(context.Background(), ws, "stage", squashStub)
	if err != nil {
		t.Fatalf("unexpected error on squash check: %v", err)
	}
	if len(squashCandidates) != 0 {
		t.Fatalf("expected 0 candidates when PR was squash-merged (single-parent commit), got %+v", squashCandidates)
	}
}

func TestCheckpointReadStateDumpAndDiscoverMarkersCloseHandles(t *testing.T) {
	const marker = "234.015-T:TestCheckpointReadStateDumpAndDiscoverMarkersCloseHandles"
	tmp := t.TempDir()

	scanDir := filepath.Join(tmp, "templates", "agents")
	if err := os.MkdirAll(scanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	markerFile := filepath.Join(scanDir, "ship.md")
	if err := os.WriteFile(markerFile, []byte("<!-- checkpoint-producer: id=ship-test via=adapter -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDump := filepath.Join(tmp, "state-dump.json")
	if err := os.WriteFile(stateDump, []byte(`{"phase":"build"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	markers, bad, err := DiscoverMarkersInWorkspace(tmp, []string{"templates/agents"})
	if err != nil {
		t.Fatalf("%s: DiscoverMarkersInWorkspace failed: %v", marker, err)
	}
	if len(bad) != 0 || len(markers) != 1 || markers[0].ID != "ship-test" || markers[0].Via != "adapter" {
		t.Fatalf("%s: unexpected markers=%+v bad=%+v", marker, markers, bad)
	}

	directMarkers, directBad, err := DiscoverMarkers(tmp, []string{"templates/agents"})
	if err != nil || len(directBad) != 0 || len(directMarkers) != 1 {
		t.Fatalf("%s: DiscoverMarkers = %+v, %+v, %v", marker, directMarkers, directBad, err)
	}
	if err := os.Remove(markerFile); err != nil {
		t.Fatalf("%s: os.Remove(markerFile) failed (handle leaked): %v", marker, err)
	}

	gotBytes, res := readContainedFile(tmp, "state-dump.json")
	if res != nil || string(gotBytes) != `{"phase":"build"}` {
		t.Fatalf("%s: readContainedFile = %q, %+v", marker, string(gotBytes), res)
	}
	if err := os.Remove(stateDump); err != nil {
		t.Fatalf("%s: os.Remove(stateDump) failed (handle leaked): %v", marker, err)
	}
}

func TestVerifyCheckpointUnchangedBeforeResolve_RejectsDigestDriftAndHardLinks(t *testing.T) {
	setup := func(t *testing.T) (ws, ckptPath, ckptFile, wantSHA string) {
		t.Helper()
		ws = t.TempDir()
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
		ckptDir := filepath.Join(ws, ".backlogit", "checkpoints")
		ckptFile = "checkpoint-20261115-010000.json"
		writeCheckpointJSON(t, ckptDir, ckptFile, map[string]any{
			"schema_version": 1,
			"agent":          "ship",
			"session_id":     "ship-u8",
			"phase":          "post-merge-closure",
			"status":         "active",
			"resume_hint":    "Verify pre-resolve guard.",
			"context": map[string]any{
				"shipment_id": "236-S",
				"feature_id":  "229-F",
			},
		})
		ckptPath = filepath.Join(ckptDir, ckptFile)
		raw, err := os.ReadFile(ckptPath)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		return ws, ckptPath, ckptFile, hex.EncodeToString(sum[:])
	}

	t.Run("valid_unchanged_checkpoint", func(t *testing.T) {
		ws, _, ckptFile, wantSHA := setup(t)
		rec, err := VerifyCheckpointUnchangedBeforeResolve(ws, ckptFile, "ship", wantSHA)
		if err != nil || rec.Agent != "ship" || rec.Status != "active" {
			t.Fatalf("valid VerifyCheckpointUnchangedBeforeResolve = (%+v, %v)", rec, err)
		}
	})

	t.Run("digest_drift_and_AutoFinalizeCheckpointWithCAS_end_to_end", func(t *testing.T) {
		ws, ckptPath, ckptFile, wantSHA := setup(t)
		if err := os.WriteFile(ckptPath, []byte(`{"schema_version":1,"agent":"ship","session_id":"ship-u8","phase":"post-merge-closure","status":"active","resume_hint":"Drifted!","context":{"shipment_id":"236-S"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyCheckpointUnchangedBeforeResolve(ws, ckptFile, "ship", wantSHA); !errors.Is(err, safefs.ErrCASConflict) {
			t.Fatalf("digest drift err = %v, want ErrCASConflict", err)
		}

		// End-to-end AutoFinalizeCheckpointWithCAS must fail before invoking backlogit and release lock.
		called := false
		restore := SetRunner(func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
			called = true
			return procexec.ExecResult{ExitCode: 0}, nil
		})
		defer restore()
		proof := TerminalProof{Filename: ckptFile, Agent: "ship", ExpectedSHA256: wantSHA}
		if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", ckptFile, true, proof); !errors.Is(err, safefs.ErrCASConflict) {
			t.Fatalf("AutoFinalizeCheckpointWithCAS(drift) = %v, want ErrCASConflict", err)
		}
		if called {
			t.Fatal("delegate runner invoked despite digest drift")
		}
		if _, err := os.Lstat(filepath.Join(ws, ".gsd", "runtime", "checkpoint-finalize.lock")); !os.IsNotExist(err) {
			t.Fatalf("finalize lock leaked: %v", err)
		}
	})

	t.Run("hard_link_nlink_gt_1_rejected_in_guard_and_AutoFinalizeCheckpointWithCAS", func(t *testing.T) {
		ws, ckptPath, ckptFile, wantSHA := setup(t)
		outside := filepath.Join(t.TempDir(), "outside.json")
		raw, err := os.ReadFile(ckptPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(outside, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(ckptPath)
		if err := os.Link(outside, ckptPath); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		if _, err := VerifyCheckpointUnchangedBeforeResolve(ws, ckptFile, "ship", wantSHA); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("hard-linked checkpoint err = %v, want ErrPathEscape", err)
		}
		called := false
		restore := SetRunner(func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
			called = true
			return procexec.ExecResult{ExitCode: 0}, nil
		})
		defer restore()
		proof := TerminalProof{Filename: ckptFile, Agent: "ship", ExpectedSHA256: wantSHA}
		if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", ckptFile, true, proof); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("AutoFinalizeCheckpointWithCAS(hardlink) = %v, want ErrPathEscape", err)
		}
		if called {
			t.Fatal("delegate runner invoked on hard-linked checkpoint")
		}
	})

	t.Run("oversized_gt_4MiB_checkpoint_rejected_in_AutoFinalizeCheckpointWithCAS", func(t *testing.T) {
		ws, ckptPath, ckptFile, wantSHA := setup(t)
		big := append([]byte(`{"schema_version":1,"pad":"`), bytes.Repeat([]byte("a"), 4<<20)...)
		big = append(big, []byte(`"}`)...)
		if err := os.WriteFile(ckptPath, big, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyCheckpointUnchangedBeforeResolve(ws, ckptFile, "ship", wantSHA); !errors.Is(err, safefs.ErrReadContainedOversized) {
			t.Fatalf("oversized checkpoint err = %v, want ErrReadContainedOversized", err)
		}
		proof := TerminalProof{Filename: ckptFile, Agent: "ship", ExpectedSHA256: wantSHA}
		if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", ckptFile, true, proof); !errors.Is(err, safefs.ErrReadContainedOversized) {
			t.Fatalf("AutoFinalizeCheckpointWithCAS(oversized) = %v, want ErrReadContainedOversized", err)
		}
	})

	t.Run("non_regular_or_fifo_checkpoint_rejected_without_blocking", func(t *testing.T) {
		ws, ckptPath, ckptFile, wantSHA := setup(t)
		_ = os.Remove(ckptPath)
		if runtime.GOOS != "windows" {
			if err := exec.Command("mkfifo", ckptPath).Run(); err != nil {
				t.Skipf("mkfifo unavailable: %v", err)
			}
		} else {
			if err := os.Mkdir(ckptPath, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		proof := TerminalProof{Filename: ckptFile, Agent: "ship", ExpectedSHA256: wantSHA}
		if _, err := AutoFinalizeCheckpointWithCAS(context.Background(), ws, "ship", ckptFile, true, proof); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("AutoFinalizeCheckpointWithCAS(non-regular/FIFO) = %v, want ErrPathEscape", err)
		}
	})
}

func TestVerifyCheckpointTerminalCondition_CaseBRejectsInvalidBaseRef(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
	archiveDir := filepath.Join(ws, ".backlogit", "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archiveDir, "236-S.md"), []byte("---\nid: 236-S\nstatus: archived\narchived_status: shipped\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, badRef := range []string{"--upload-pack=evil", "main:evil", "../escape"} {
		t.Run(badRef, func(t *testing.T) {
			gitCalled := false
			stub := func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
				gitCalled = true
				return procexec.ExecResult{ExitCode: 0}, nil
			}
			rec := CheckpointRecord{
				SchemaVersion: 1,
				Agent:         "ship",
				Phase:         "post-merge-closure",
				Status:        "active",
				ResumeHint:    "Close 236-S",
				Context: map[string]any{
					"shipment_id":   "236-S",
					"base_ref_name": badRef,
				},
			}
			if _, err := VerifyCheckpointTerminalCondition(context.Background(), ws, "ship", "checkpoint-20261115-010000.json", rec, stub); err == nil || !strings.Contains(err.Error(), "baseRef") {
				t.Fatalf("expected invalid baseRef error for %q, got %v", badRef, err)
			}
			if gitCalled {
				t.Fatalf("git runner invoked for invalid baseRef %q", badRef)
			}
		})
	}
}

func TestVerifyCheckpointTerminalCondition_CaseBRelativeWorkspaceResolvesArchivePath(t *testing.T) {
	parent := t.TempDir()
	ws := filepath.Join(parent, "repo")
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "archive", "236-S.md"), []byte("---\nid: 236-S\nstatus: archived\narchived_status: shipped\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	rec := CheckpointRecord{
		SchemaVersion: 1,
		Agent:         "ship",
		Phase:         "post-merge-closure",
		Status:        "active",
		ResumeHint:    "Close 236-S",
		Context: map[string]any{
			"shipment_id":   "236-S",
			"base_ref_name": "main",
		},
	}
	stub := func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
		if len(argv) >= 2 && argv[0] == "git" && argv[1] == "ls-tree" {
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte("236-S-229-F-post-merge-closure.md\n")}, nil
		}
		if len(argv) >= 2 && argv[0] == "git" && argv[1] == "show" {
			return procexec.ExecResult{ExitCode: 0, Stdout: []byte("---\nshipment_id: \"236-S\"\nfeature_id: \"229-F\"\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n")}, nil
		}
		return procexec.ExecResult{ExitCode: 1}, nil
	}
	proof, err := VerifyCheckpointTerminalCondition(context.Background(), "repo", "ship", "checkpoint-20261115-010000.json", rec, stub)
	if err != nil {
		t.Fatalf("Case (b) with relative workspace failed: %v", err)
	}
	if proof.Kind != "shipment_closed" || proof.ShipmentID != "236-S" {
		t.Fatalf("unexpected proof: %+v", proof)
	}
}

func spawnDeadFinalizeHelperPID(t *testing.T) int {
	t.Helper()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/C", "exit 0")
	} else {
		cmd = exec.Command("true")
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait helper process: %v", err)
	}
	return pid
}

func TestFinalizeLock_DeadPIDRecoveryAndReleaseOwnerDigestVerification(t *testing.T) {
	const marker = "237.002-T:TestFinalizeLock_DeadPIDRecoveryAndReleaseOwnerDigestVerification"

	t.Run("recovers dead-PID stale finalize lock in acquireFinalizeLock", func(t *testing.T) {
		ws := t.TempDir()
		runtimeDir := filepath.Join(ws, ".gsd", "runtime")
		if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		deadPID := spawnDeadFinalizeHelperPID(t)
		host, _ := os.Hostname()
		lockPath := filepath.Join(runtimeDir, "checkpoint-finalize.lock")
		meta, err := json.Marshal(map[string]any{
			"owner_digest": "dead-finalize-owner",
			"pid":          deadPID,
			"host":         host,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lockPath, append(meta, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		handle, err := acquireFinalizeLock(ws)
		if err != nil {
			t.Fatalf("%s: acquireFinalizeLock failed on dead-PID lock: %v", marker, err)
		}
		defer func() { _ = handle.release() }()
		if _, err := os.Lstat(lockPath + ".recover"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: leftover recover file exists: %v", marker, err)
		}
	})

	t.Run("refuses live PID, self PID, and foreign host", func(t *testing.T) {
		ws := t.TempDir()
		runtimeDir := filepath.Join(ws, ".gsd", "runtime")
		if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		host, _ := os.Hostname()
		lockPath := filepath.Join(runtimeDir, "checkpoint-finalize.lock")

		selfMeta, _ := json.Marshal(map[string]any{"owner_digest": "self", "pid": os.Getpid(), "host": host})
		if err := os.WriteFile(lockPath, selfMeta, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := acquireFinalizeLock(ws); !errors.Is(err, safefs.ErrRecordingActive) {
			t.Fatalf("%s: self-PID lock err=%v, want ErrRecordingActive", marker, err)
		}

		deadPID := spawnDeadFinalizeHelperPID(t)
		foreignMeta, _ := json.Marshal(map[string]any{"owner_digest": "foreign", "pid": deadPID, "host": "other-host.invalid"})
		if err := os.WriteFile(lockPath, foreignMeta, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := acquireFinalizeLock(ws); !errors.Is(err, safefs.ErrRecordingActive) {
			t.Fatalf("%s: foreign host lock err=%v, want ErrRecordingActive", marker, err)
		}
	})

	t.Run("release fails closed when owner_digest tampered or nlink > 1", func(t *testing.T) {
		ws := t.TempDir()
		handle, err := acquireFinalizeLock(ws)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(handle.path, []byte(`{"owner_digest":"tampered","pid":1}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := handle.release(); err == nil {
			t.Fatalf("%s: release succeeded despite tampered owner_digest", marker)
		}
		if _, err := os.Lstat(handle.path); err != nil {
			t.Fatalf("%s: tampered finalize lock was removed: %v", marker, err)
		}

		ws2 := t.TempDir()
		handle2, err := acquireFinalizeLock(ws2)
		if err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join(filepath.Dir(handle2.path), "finalize-alias.lock")
		if err := os.Link(handle2.path, alias); err == nil {
			if err := handle2.release(); err == nil {
				t.Fatalf("%s: release succeeded despite nlink > 1", marker)
			}
			if _, err := os.Lstat(handle2.path); err != nil {
				t.Fatalf("%s: multiply-linked finalize lock was removed: %v", marker, err)
			}
		}
	})
}
