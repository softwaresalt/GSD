package session

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestLeaseAcquireVerifyUsageAndRecovery(t *testing.T) {
	const marker = "242.003-T:TestLeaseAcquireVerifyUsageAndRecovery"
	ws := sessionWorkspace(t)

	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S",
		SessionID:  "attempt-one",
		Role:       RoleShip,
		PID:        os.Getpid(),
		PRMode:     "combined",
		AnchorSHA:  strings.Repeat("a", 40),
	})
	if err != nil {
		t.Fatalf("%s: acquire: %v", marker, err)
	}
	if lease.Attempt != 1 || !lease.BriefEmitted || lease.BriefTokens > 320 {
		t.Fatalf("%s: unexpected first lease %+v", marker, lease)
	}
	brief, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "shipment-brief.md"))
	if err != nil {
		t.Fatal(err)
	}
	if outputshape.EstimateTokens(string(brief)) > 320 {
		t.Fatalf("%s: brief exceeds budget", marker)
	}

	usage := SessionUsage{InputTokens: 11, CacheReadTokens: 3, OutputTokens: 7, Turns: 2, AICCost: 0.25, EvidenceClass: EvidenceExact}
	updated, err := RecordUsage(context.Background(), ws, RecordUsageOptions{
		ShipmentID: "242-S", SessionID: "attempt-one", Usage: usage,
	})
	if err != nil {
		t.Fatalf("%s: record usage: %v", marker, err)
	}
	if updated.Usage != usage {
		t.Fatalf("%s: usage=%+v want %+v", marker, updated.Usage, usage)
	}
	if _, err := Verify(context.Background(), ws, VerifyOptions{ShipmentID: "242-S", SessionID: "attempt-one"}); err != nil {
		t.Fatalf("%s: verify: %v", marker, err)
	}

	originalBrief := append([]byte(nil), brief...)
	writeValidCheckpoint(t, ws, "resume.json", "attempt-one", "242-S", RoleShip)
	lease, err = Resume(context.Background(), ws, ResumeOptions{
		ShipmentID: "242-S",
		SessionID:  "attempt-two",
		Role:       RoleShip,
		PID:        os.Getpid(),
		Checkpoint: "resume.json",
	})
	if err != nil {
		t.Fatalf("%s: resume: %v", marker, err)
	}
	if lease.Attempt != 2 || len(lease.History) != 1 || lease.History[0].Usage != usage {
		t.Fatalf("%s: incomplete lineage: %+v", marker, lease)
	}
	afterBrief, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "shipment-brief.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterBrief) != string(originalBrief) {
		t.Fatalf("%s: resume changed brief", marker)
	}
}

func TestLeasePersistsAdmittedTaskSnapshot(t *testing.T) {
	ws := sessionWorkspace(t)
	opts := AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid()}
	lease, err := Acquire(context.Background(), ws, opts)
	if err != nil {
		t.Fatalf("initial admission: %+v %v", lease, err)
	}
	if err := RecordTaskAdmission(context.Background(), ws, "242-S", "attempt-one", []string{"242.001-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	lease, err = Acquire(context.Background(), ws, opts)
	if err != nil {
		t.Fatalf("reacquire overwrote intake: %+v %v", lease, err)
	}
	snapshot, err := ReadTaskAdmission(context.Background(), ws, "242-S", "attempt-one")
	if err != nil || snapshot == nil || len(snapshot.AdmittedTaskIDs) != 1 || snapshot.AdmittedTaskIDs[0] != "242.001-T" {
		t.Fatalf("persisted admission: %+v %v", snapshot, err)
	}
}

func TestLeaseReacquireRejectsRoleMismatch(t *testing.T) {
	ws := sessionWorkspace(t)
	_, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleStage, PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid()})
	requireLeaseCode(t, err, SessionMismatch, "role mismatch")
}

func TestStageTakeoverRejectsActiveClosurePhase(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleStage, PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	lease.Phase = PhaseInBranchClosed
	lease.InBranchClosedAtUTC = "2026-12-01T00:00:00Z"
	_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		return true, writeLease(root, lease)
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid(), AllowStageTransition: true})
	if err == nil || !errors.Is(err, SessionMismatch) {
		t.Fatalf("takeover accepted a finalized Stage lease: %+v %v", lease, err)
	}
	lease, err = Status(context.Background(), ws, "242-S")
	if err != nil || lease.Role != RoleStage || lease.Phase != PhaseInBranchClosed || lease.InBranchClosedAtUTC == "" {
		t.Fatalf("refused takeover changed the Stage lease: %+v %v", lease, err)
	}
}

func TestStageTakeoverRejectsClosedLeaseWithoutErasingMergeProof(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleStage, PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	lease.Status = StatusClosed
	lease.ClosedAtUTC = "2026-12-01T00:00:00Z"
	lease.MergeSHA = strings.Repeat("a", 40)
	_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		return true, writeLease(root, lease)
	})
	if err != nil {
		t.Fatal(err)
	}
	after, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid(), AllowStageTransition: true})
	if err == nil || !errors.Is(err, SessionMismatch) {
		t.Fatalf("takeover reopened a closed Stage lease: %+v %v", after, err)
	}
	after, err = Status(context.Background(), ws, "242-S")
	if err != nil || after.Status != StatusClosed || after.MergeSHA != lease.MergeSHA || after.ClosedAtUTC != lease.ClosedAtUTC {
		t.Fatalf("refused takeover changed finalized proof: %+v %v", after, err)
	}
}

func TestStageTakeoverPreservesOmittedStagePRMode(t *testing.T) {
	ws := sessionWorkspace(t)
	base := strings.Repeat("a", 40)
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "stage", Role: RoleStage, PRMode: "split", PID: os.Getpid(), BaseSHA: base}); err != nil {
		t.Fatal(err)
	}
	if err := BeginTaskAdmissionTakeover(context.Background(), ws, "242-S", "stage", os.Getpid(), base, []string{"242.001-T"}, nil, "approved"); err != nil {
		t.Fatal(err)
	}
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "stage", Role: RoleShip, PID: os.Getpid(), BaseSHA: base, AllowStageTransition: true})
	if err != nil || lease.PRMode != "split" {
		t.Fatalf("omitted mode replaced recorded Stage mode: %+v %v", lease, err)
	}
}

func TestStageTakeoverRefreshesShipBrief(t *testing.T) {
	ws := sessionWorkspace(t)
	base := strings.Repeat("a", 40)
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "stage", Role: RoleStage, PRMode: "combined", PID: os.Getpid(), BaseSHA: base}); err != nil {
		t.Fatal(err)
	}
	if err := BeginTaskAdmissionTakeover(context.Background(), ws, "242-S", "stage", os.Getpid(), base, []string{"242.001-T"}, nil, "approved"); err != nil {
		t.Fatal(err)
	}
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "stage", Role: RoleShip, PID: os.Getpid(), BaseSHA: base, AllowStageTransition: true})
	if err != nil || !lease.BriefEmitted {
		t.Fatalf("takeover did not emit Ship brief: %+v %v", lease, err)
	}
	brief, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "shipment-brief.md"))
	if err != nil || !strings.Contains(string(brief), "- role: ship") || strings.Contains(string(brief), "- role: stage") {
		t.Fatalf("takeover retained Stage brief: %s %v", brief, err)
	}
}

func TestResumePreservesRecordedPRModeAndRejectsConflictsBeforeMutation(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: RoleStage, PRMode: "split", PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	writeValidCheckpoint(t, ws, "resume.json", "old", "242-S", RoleStage)
	for _, mode := range []string{"combined", "invalid"} {
		_, err := Resume(context.Background(), ws, ResumeOptions{ShipmentID: "242-S", SessionID: "new", Role: RoleStage, PID: os.Getpid(), Checkpoint: "resume.json", PRMode: mode})
		if err == nil || !strings.Contains(err.Error(), "WORKFLOW_PR_MODE_INVALID") {
			t.Fatalf("resume accepted conflicting mode %q: %v", mode, err)
		}
		after, err := Status(context.Background(), ws, "242-S")
		if err != nil || after.SessionID != lease.SessionID || after.Attempt != lease.Attempt || len(after.History) != 0 || after.PRMode != "split" {
			t.Fatalf("refused resume mutated lease: %+v %v", after, err)
		}
	}
	resumed, err := Resume(context.Background(), ws, ResumeOptions{ShipmentID: "242-S", SessionID: "new", Role: RoleStage, PID: os.Getpid(), Checkpoint: "resume.json"})
	if err != nil || resumed.PRMode != "split" || resumed.Attempt != 2 {
		t.Fatalf("omitted resume mode lost recorded split: %+v %v", resumed, err)
	}
}

func TestResumePersistsEffectiveModeForLegacyLease(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: RoleShip, PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	lease.PRMode = ""
	_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		return true, writeLease(root, lease)
	})
	if err != nil {
		t.Fatal(err)
	}
	writeValidCheckpoint(t, ws, "resume.json", "old", "242-S", RoleShip)
	resumed, err := Resume(context.Background(), ws, ResumeOptions{ShipmentID: "242-S", SessionID: "new", Role: RoleShip, PID: os.Getpid(), Checkpoint: "resume.json"})
	if err != nil || resumed.PRMode != "combined" {
		t.Fatalf("legacy resume did not persist effective mode: %+v %v", resumed, err)
	}
	if _, err := Release(context.Background(), ws, ReleaseOptions{ShipmentID: "242-S", SessionID: "new"}); err == nil || !errors.Is(err, SessionReleasePreMerge) {
		t.Fatalf("legacy resumed lease released without proof: %v", err)
	}
}

func TestLegacyEmptyModeRequiresProofOnDirectReleaseAndNormalizesAcquisition(t *testing.T) {
	for _, tc := range []string{"release", "reacquire", "takeover"} {
		t.Run(tc, func(t *testing.T) {
			ws := sessionWorkspace(t)
			role := RoleShip
			if tc == "takeover" {
				role = RoleStage
			}
			lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: role, PID: os.Getpid()})
			if err != nil {
				t.Fatal(err)
			}
			lease.PRMode = ""
			_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
				return true, writeLease(root, lease)
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc == "release" {
				_, err = Release(context.Background(), ws, ReleaseOptions{ShipmentID: "242-S", SessionID: "old"})
				if err == nil || !errors.Is(err, SessionReleasePreMerge) {
					t.Fatalf("legacy direct release skipped proof: %v", err)
				}
				after, err := Status(context.Background(), ws, "242-S")
				if err != nil || after.Status != StatusActive {
					t.Fatalf("refused release changed legacy lease: %+v %v", after, err)
				}
				return
			}
			if tc == "takeover" {
				if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte("schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := BeginTaskAdmissionTakeover(context.Background(), ws, "242-S", "old", os.Getpid(), "", []string{"242.001-T"}, nil, "approved"); err != nil {
					t.Fatal(err)
				}
				lease, err = Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: RoleShip, PID: os.Getpid(), AllowStageTransition: true})
			} else {
				lease, err = Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: RoleShip, PID: os.Getpid()})
			}
			if err != nil || lease.PRMode == "" || tc == "takeover" && lease.PRMode != "split" {
				t.Fatalf("legacy acquisition did not normalize mode: %+v %v", lease, err)
			}
			persisted, err := Status(context.Background(), ws, "242-S")
			if err != nil || persisted.PRMode != lease.PRMode || persisted.Role != lease.Role {
				t.Fatalf("legacy acquisition did not persist normalized mode: %+v %v", persisted, err)
			}
		})
	}
}

func TestAcquireRejectsRecordedModeConflictOnRetryAndTakeover(t *testing.T) {
	ws := sessionWorkspace(t)
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: RoleStage, PRMode: "split", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, role := range []SessionRole{RoleStage, RoleShip} {
		_, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "old", Role: role, PRMode: "combined", PID: os.Getpid(), AllowStageTransition: role == RoleShip})
		if err == nil || !strings.Contains(err.Error(), "WORKFLOW_PR_MODE_INVALID") {
			t.Fatalf("%s acquisition overwrote recorded mode: %v", role, err)
		}
	}
	lease, err := Status(context.Background(), ws, "242-S")
	if err != nil || lease.Role != RoleStage || lease.PRMode != "split" {
		t.Fatalf("refused acquisition changed lease: %+v %v", lease, err)
	}
}

func TestScanArchiveBlockingModesAndSessionAttestation(t *testing.T) {
	const marker = "245.010-T:TestScanArchiveBlockingModesAndSessionAttestation"
	newResumeWorkspace := func(t *testing.T) (string, *Lease) {
		t.Helper()
		ws := sessionWorkspace(t)
		lease, err := Acquire(context.Background(), ws, AcquireOptions{
			ShipmentID: "245-S", SessionID: "checkpoint-owner", Role: RoleShip, PID: os.Getpid(),
		})
		if err != nil {
			t.Fatal(err)
		}
		writeValidCheckpoint(t, ws, "resume.json", lease.SessionID, lease.ShipmentID, RoleShip)
		return ws, lease
	}
	resume := func(ws string, lease *Lease) error {
		_, err := Resume(context.Background(), ws, ResumeOptions{
			ShipmentID: lease.ShipmentID, SessionID: "checkpoint-resumed", Role: RoleShip,
			PID: os.Getpid(), Checkpoint: "resume.json",
		})
		return err
	}

	t.Run("default archive unresolved permits attestation", func(t *testing.T) {
		ws, lease := newResumeWorkspace(t)
		archivePath := filepath.Join(ws, ".backlogit", "archive", "checkpoints", "old.json")
		if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archivePath, []byte(`{"schema_version":1,"status":"active","resume_hint":"historical"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := resume(ws, lease); err != nil {
			t.Fatalf("%s: default archive unresolved blocked resume: %v", marker, err)
		}
	})

	t.Run("live blocking record rejects attestation", func(t *testing.T) {
		ws, lease := newResumeWorkspace(t)
		blocking := filepath.Join(ws, ".backlogit", "checkpoints", "blocking.json")
		if err := os.WriteFile(blocking, []byte(`{"schema_version":1,"status":"active"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		requireLeaseCode(t, resume(ws, lease), SessionCheckpointAttestFailed, marker)
	})

	t.Run("archive amendment R15 tamper rejects attestation", func(t *testing.T) {
		ws, lease := newResumeWorkspace(t)
		targetPath := "archive/checkpoints/terminal.json"
		target := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"terminal"}` + "\n")
		if err := os.WriteFile(target, original, 0o600); err != nil {
			t.Fatal(err)
		}
		applied := checkpoint.Amend(context.Background(), ws, checkpoint.AmendRequest{
			TargetPath: targetPath,
			Overlay: checkpoint.AmendmentOverlay{
				Status: "resolved", ResumeHint: "amended",
			},
			Actor: "ship", Reason: "recover terminal evidence", Assumptions: []string{"reviewed"},
			Evidence: "operator review", AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
		})
		if !applied.OK {
			t.Fatalf("%s: create amendment: %s", marker, applied.Message)
		}
		if err := os.WriteFile(target, []byte(`{"schema_version":1,"status":"resolved","resume_hint":"tampered"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		requireLeaseCode(t, resume(ws, lease), SessionCheckpointAttestFailed, marker)
	})
}

func TestLeaseAdmissionReasonCodesAndPIDValidation(t *testing.T) {
	const marker = "242.003-T:TestLeaseAdmissionReasonCodesAndPIDValidation"
	ws := sessionWorkspace(t)
	_, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "shared", Role: RoleShip, PID: os.Getpid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "different", Role: RoleShip, PID: os.Getpid(),
	})
	requireLeaseCode(t, err, SessionAlreadyActive, marker)
	_, err = Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "243-S", SessionID: "shared", Role: RoleShip, PID: os.Getpid(),
	})
	requireLeaseCode(t, err, MultiShipmentSessionReuse, marker)
	_, err = Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "243-S", SessionID: "other", Role: RoleShip, PID: os.Getpid(),
	})
	requireLeaseCode(t, err, OtherShipmentSessionActive, marker)
	_, err = Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "243-S", SessionID: "invalid-pid", Role: RoleShip, PID: 1,
	})
	requireLeaseCode(t, err, SessionInvalidInput, marker)
}

func TestBriefClampedAndResumeSkip(t *testing.T) {
	const marker = "242.003-T:TestBriefClampedAndResumeSkip"
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S",
		SessionID:  "brief",
		Role:       RoleShip,
		PID:        os.Getpid(),
		Brief: BriefOptions{
			Tasks:    []string{strings.Repeat("task-", 1000)},
			Roots:    []string{strings.Repeat("root-", 1000)},
			Packages: []string{strings.Repeat("package-", 1000)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := EmitShipmentBrief(context.Background(), ws, EmitBriefOptions{
		ShipmentID: lease.ShipmentID,
		Force:      false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if brief.Emitted || brief.Tokens > 320 || len(brief.Content) > 1280 {
		t.Fatalf("%s: %+v", marker, brief)
	}
	writeValidCheckpoint(t, ws, "resume.json", "brief", "242-S", RoleShip)
	lease, err = Resume(context.Background(), ws, ResumeOptions{
		ShipmentID: "242-S", SessionID: "brief-2", Role: RoleShip,
		PID: os.Getpid(), Checkpoint: "resume.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Attempt != 2 || lease.BriefEmitted {
		t.Fatalf("%s: resume brief state=%+v", marker, lease)
	}
}

func TestAcquireSurvivesUnwritableShipmentBrief(t *testing.T) {
	ws := sessionWorkspace(t)
	briefPath := filepath.Join(ws, ".gsd", "runtime", "shipment-brief.md")
	if err := os.MkdirAll(briefPath, 0o700); err != nil {
		t.Fatal(err)
	}
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "brief-blocked", Role: RoleShip, PID: os.Getpid(),
	})
	if err != nil {
		t.Fatalf("brief write failure blocked acquire: %v", err)
	}
	if lease.BriefEmitted {
		t.Fatal("failed brief write recorded as emitted")
	}
	if _, err := Status(context.Background(), ws, "242-S"); err != nil {
		t.Fatalf("lease was not persisted: %v", err)
	}
	result, err := EmitShipmentBrief(context.Background(), ws, EmitBriefOptions{ShipmentID: "242-S"})
	if err != nil || !result.Skipped || result.Warning == "" {
		t.Fatalf("brief retry should warn without failing: result=%+v err=%v", result, err)
	}
	writeValidCheckpoint(t, ws, "resume.json", "brief-blocked", "242-S", RoleShip)
	lease, err = Resume(context.Background(), ws, ResumeOptions{
		ShipmentID: "242-S", SessionID: "brief-resumed", Role: RoleShip,
		PID: os.Getpid(), Checkpoint: "resume.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err = EmitShipmentBrief(context.Background(), ws, EmitBriefOptions{ShipmentID: lease.ShipmentID})
	if err != nil || !result.Skipped || result.Warning == "" || result.Emitted {
		t.Fatalf("resumed lease should skip an unavailable brief: result=%+v err=%v", result, err)
	}

	if err := os.Remove(briefPath); err != nil {
		t.Fatal(err)
	}
	stale := "# Shipment Brief\n- shipment: 241-S\n\n## Tasks\n- Previous shipment task\n"
	if err := os.WriteFile(briefPath, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = EmitShipmentBrief(context.Background(), ws, EmitBriefOptions{ShipmentID: lease.ShipmentID})
	if err != nil || !result.Skipped || !strings.Contains(result.Warning, "shipment") || result.Content != "" || result.Emitted {
		t.Fatalf("resumed lease exposed a stale brief: result=%+v err=%v", result, err)
	}

	matching := "# Shipment Brief\n- shipment: 242-S\n\n## Tasks\n- Current shipment task\n"
	if err := os.WriteFile(briefPath, []byte(matching), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = EmitShipmentBrief(context.Background(), ws, EmitBriefOptions{ShipmentID: lease.ShipmentID})
	if err != nil || !result.Skipped || result.Warning != "" || result.Content != matching || result.Emitted {
		t.Fatalf("resumed lease should read a matching brief without rewriting it: result=%+v err=%v", result, err)
	}
}

func TestCapabilityHealthProjectionUsesCanonicalCache(t *testing.T) {
	const marker = "242.003-T:TestCapabilityHealthProjectionUsesCanonicalCache"
	ws := sessionWorkspace(t)
	health, err := ProjectCapabilityHealth(context.Background(), ws, CapabilityHealthOptions{
		SessionID: "health", PhaseID: "phase", IndexFreshnessToken: "generation",
	})
	if err != nil {
		t.Fatal(err)
	}
	if health.Engram != CapabilityUnavailable || health.KBDB != CapabilityUnavailable {
		t.Fatalf("%s: %+v", marker, health)
	}
	if got := health.Header(); !strings.Contains(got, "CAPABILITY_HEALTH:") {
		t.Fatalf("%s: header=%q", marker, got)
	}
	health, err = ProjectCapabilityHealth(context.Background(), ws, CapabilityHealthOptions{
		SessionID: "health", PhaseID: "phase", IndexFreshnessToken: "generation",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !health.Reused.Engram || !health.Reused.KBDB {
		t.Fatalf("%s: unavailable projections were re-probed: %+v", marker, health)
	}
}

func TestCapabilityHealthCacheFailureIsDegraded(t *testing.T) {
	ws := sessionWorkspace(t)
	if err := os.MkdirAll(filepath.Join(ws, ".gsd", "runtime", "capability-health-cache.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	health, err := ProjectCapabilityHealth(context.Background(), ws, CapabilityHealthOptions{})
	if err != nil {
		t.Fatalf("optional sidecar cache failure blocked health: %v", err)
	}
	if health.Engram != CapabilityUnavailable || health.KBDB != CapabilityUnavailable {
		t.Fatalf("missing sidecars should remain unavailable: %+v", health)
	}
}

func TestReleasePreservesUsageAndGuardsPreMerge(t *testing.T) {
	const marker = "242.003-T:TestReleasePreservesUsageAndGuardsPreMerge"
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "release", Role: RoleShip,
		PID: os.Getpid(), AnchorSHA: strings.Repeat("a", 40),
	})
	if err != nil {
		t.Fatal(err)
	}
	usage := SessionUsage{InputTokens: 9, OutputTokens: 4, Turns: 1, EvidenceClass: EvidenceApproximate}
	lease, err = RecordUsage(context.Background(), ws, RecordUsageOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, Usage: usage,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, marker)
	stillActive, err := Status(context.Background(), ws, lease.ShipmentID)
	if err != nil {
		t.Fatal(err)
	}
	if stillActive.Usage != usage || stillActive.Status != StatusActive {
		t.Fatalf("%s: refused release mutated lease: %+v", marker, stillActive)
	}

	executingWS := sessionWorkspace(t)
	executingMerge := prepareSplitReleaseMerge(t, executingWS)
	lease, err = Acquire(context.Background(), executingWS, AcquireOptions{
		ShipmentID: "243-S", SessionID: "release-executing", Role: RoleShip, PID: os.Getpid(), PRMode: "split",
	})
	if err != nil {
		t.Fatal(err)
	}
	usage = SessionUsage{InputTokens: 6, OutputTokens: 2, EvidenceClass: EvidenceExact}
	if _, err = RecordUsage(context.Background(), executingWS, RecordUsageOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, Usage: usage,
	}); err != nil {
		t.Fatal(err)
	}
	lease, err = Release(context.Background(), executingWS, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: executingMerge,
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Status != StatusClosed || lease.Usage != usage || lease.MergeSHA != executingMerge {
		t.Fatalf("%s: omitted usage did not preserve snapshot: %+v", marker, lease)
	}
}

func TestResumeRejectsLiveOwnerConfirmation(t *testing.T) {
	const marker = "242.003-T:TestResumeRejectsLiveOwnerConfirmation"
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "live-owner", Role: RoleShip, PID: os.Getpid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	writeValidCheckpoint(t, ws, "live.json", lease.SessionID, lease.ShipmentID, RoleShip)
	_, err = Resume(context.Background(), ws, ResumeOptions{
		ShipmentID: lease.ShipmentID, SessionID: "replacement", Role: RoleShip,
		PID: os.Getpid(), Checkpoint: "live.json", ConfirmOwnerDead: true,
	})
	requireLeaseCode(t, err, SessionAlreadyActive, marker)
}

func TestReleaseRejectsCallerAnchorDifferentFromPersistedAnchor(t *testing.T) {
	const marker = "242.003-T:TestReleaseRejectsCallerAnchorDifferentFromPersistedAnchor"
	ws := sessionWorkspace(t)
	runGitTestCommand(t, ws, "init", "-b", "main")
	runGitTestCommand(t, ws, "config", "user.email", "session@example.invalid")
	runGitTestCommand(t, ws, "config", "user.name", "Session Test")
	if err := os.WriteFile(filepath.Join(ws, "tracked.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "tracked.txt")
	runGitTestCommand(t, ws, "commit", "-m", "base")
	base := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))
	runGitTestCommand(t, ws, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(ws, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "feature.txt")
	runGitTestCommand(t, ws, "commit", "-m", "feature")
	runGitTestCommand(t, ws, "checkout", "main")
	runGitTestCommand(t, ws, "merge", "--no-ff", "feature", "-m", "merge feature")
	mergeSHA := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(ws, "after.txt"), []byte("after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "after.txt")
	runGitTestCommand(t, ws, "commit", "-m", "after merge")
	persistedAnchor := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))

	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "anchor", Role: RoleShip, PID: os.Getpid(),
		AnchorSHA: persistedAnchor,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
		MergeSHA: mergeSHA, AnchorSHA: base,
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, marker)
	lease, err = Status(context.Background(), ws, "242-S")
	if err != nil {
		t.Fatal(err)
	}
	if lease.AnchorSHA != persistedAnchor || lease.Status != StatusActive {
		t.Fatalf("%s: refused release changed persisted lease: %+v", marker, lease)
	}
}

func TestCombinedReleaseRequiresInBranchClosedPhaseAndAncestry(t *testing.T) {
	ws := sessionWorkspace(t)
	anchor := strings.Repeat("a", 40)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "244-S", SessionID: "combined-phase", Role: RoleShip,
		PID: os.Getpid(), PRMode: "combined", AnchorSHA: anchor,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: strings.Repeat("b", 40),
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, "combined phase")
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: strings.Repeat("b", 40),
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, "combined ancestry")
}

func TestSplitReleaseRequiresVerifiedMergeProof(t *testing.T) {
	ws := sessionWorkspace(t)
	runGitTestCommand(t, ws, "init", "-b", "main")
	runGitTestCommand(t, ws, "config", "user.email", "session@example.invalid")
	runGitTestCommand(t, ws, "config", "user.name", "Session Test")
	if err := os.WriteFile(filepath.Join(ws, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "base.txt")
	runGitTestCommand(t, ws, "commit", "-m", "base")
	base := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))
	runGitTestCommand(t, ws, "switch", "-c", "feature")
	if err := os.WriteFile(filepath.Join(ws, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "feature.txt")
	runGitTestCommand(t, ws, "commit", "-m", "feature")
	runGitTestCommand(t, ws, "switch", "main")
	runGitTestCommand(t, ws, "merge", "--no-ff", "feature", "-m", "merge feature")
	mergeSHA := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))
	runGitTestCommand(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	runGitTestCommand(t, ws, "update-ref", "refs/remotes/origin/main", base)
	runGitTestCommand(t, ws, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "246-S", SessionID: "split-proof", Role: RoleShip, PID: os.Getpid(), PRMode: "split",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, "missing split proof")
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: base,
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, "single-parent split proof")
	_, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: mergeSHA,
	})
	requireLeaseCode(t, err, SessionReleasePreMerge, "unreachable split proof")

	runGitTestCommand(t, ws, "update-ref", "refs/remotes/origin/main", mergeSHA)
	lease, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: mergeSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Status != StatusClosed || lease.MergeSHA != mergeSHA {
		t.Fatalf("split release did not persist verified proof: %+v", lease)
	}
	closedAt := lease.ClosedAtUTC
	lease, err = Release(context.Background(), ws, ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: mergeSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Status != StatusClosed || lease.MergeSHA != mergeSHA || lease.ClosedAtUTC != closedAt {
		t.Fatalf("split release retry was not idempotent: %+v", lease)
	}
}

func TestMarkInBranchClosedRejectsSplitLease(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "245-S", SessionID: "split-phase", Role: RoleShip,
		PID: os.Getpid(), PRMode: "split",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, AnchorSHA: strings.Repeat("a", 40),
	})
	requireLeaseCode(t, err, SessionMismatch, "split phase")
}

func TestMarkInBranchClosedRetryMatchesPersistedTransition(t *testing.T) {
	ws := sessionWorkspace(t)
	anchor := strings.Repeat("a", 40)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "247-S", SessionID: "in-branch-retry", Role: RoleShip,
		PID: os.Getpid(), PRMode: "combined", AnchorSHA: anchor,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, AnchorSHA: anchor,
		BaseSHA: strings.Repeat("b", 40),
	})
	if err != nil {
		t.Fatal(err)
	}
	closedAt := lease.InBranchClosedAtUTC
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, AnchorSHA: anchor,
		BaseSHA: strings.Repeat("b", 40),
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Phase != PhaseInBranchClosed || lease.InBranchClosedAtUTC != closedAt {
		t.Fatalf("matching in-branch retry was not idempotent: %+v", lease)
	}
	_, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, AnchorSHA: strings.Repeat("c", 40),
	})
	requireLeaseCode(t, err, SessionMismatch, "mismatched in-branch retry")
}

func TestMarkInBranchClosedRequiresExplicitAuthorizedReanchor(t *testing.T) {
	ws := sessionWorkspace(t)
	previousAnchor := strings.Repeat("a", 40)
	newAnchor := strings.Repeat("b", 40)
	base := strings.Repeat("c", 40)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "249-S", SessionID: "in-branch-reanchor", Role: RoleShip,
		PID: os.Getpid(), PRMode: "combined", AnchorSHA: previousAnchor, BaseSHA: base,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	closedAt := lease.InBranchClosedAtUTC

	_, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
		AnchorSHA: newAnchor, PreviousAnchorSHA: previousAnchor,
	})
	requireLeaseCode(t, err, SessionMismatch, "unauthorized in-branch reanchor")

	_, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
		AnchorSHA: newAnchor, AllowReanchor: true, PreviousAnchorSHA: strings.Repeat("d", 40),
	})
	requireLeaseCode(t, err, SessionMismatch, "mismatched in-branch reanchor")

	lease, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
		AnchorSHA: newAnchor, AllowReanchor: true, PreviousAnchorSHA: previousAnchor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease.AnchorSHA != newAnchor || lease.BaseSHA != base ||
		lease.InBranchClosedAtUTC != closedAt || lease.Phase != PhaseInBranchClosed {
		t.Fatalf("authorized reanchor did not preserve closed transition semantics: %+v", lease)
	}
}

func TestMarkInBranchClosedInitialTransitionRejectsAnchorReplacement(t *testing.T) {
	ws := sessionWorkspace(t)
	previousAnchor := strings.Repeat("a", 40)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "249-S", SessionID: "initial-anchor-replacement", Role: RoleShip,
		PID: os.Getpid(), PRMode: "combined", AnchorSHA: previousAnchor,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
		AnchorSHA: strings.Repeat("b", 40), AllowReanchor: true, PreviousAnchorSHA: previousAnchor,
	})
	requireLeaseCode(t, err, SessionMismatch, "initial in-branch anchor replacement")

	persisted, err := Status(context.Background(), ws, lease.ShipmentID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Phase == PhaseInBranchClosed || persisted.AnchorSHA != previousAnchor {
		t.Fatalf("rejected initial transition mutated lease: %+v", persisted)
	}
}

func TestLeaseAdmissionWaitsThroughContentionThenReturnsSemanticCode(t *testing.T) {
	const marker = "242.003-T:TestLeaseAdmissionWaitsThroughContentionThenReturnsSemanticCode"
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "holder", Role: RoleShip, PID: os.Getpid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	sessionDir := filepath.Join(ws, filepath.FromSlash(sessionsRelPath))
	root, err := os.OpenRoot(sessionDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	releaseLock, err := safefs.AcquireOSLockFileInRoot(context.Background(), root, admissionLock)
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	var enteredOnce sync.Once
	originalHook := testHookBeforeSessionAdmissionLock
	testHookBeforeSessionAdmissionLock = func() {
		enteredOnce.Do(func() { close(entered) })
	}
	defer func() { testHookBeforeSessionAdmissionLock = originalHook }()

	result := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, acquireErr := Acquire(ctx, ws, AcquireOptions{
			ShipmentID: lease.ShipmentID, SessionID: "contender", Role: RoleShip, PID: os.Getpid(),
		})
		result <- acquireErr
	}()
	<-entered
	select {
	case early := <-result:
		releaseLock()
		t.Fatalf("%s: contended acquisition returned before lock release: %v", marker, early)
	case <-time.After(50 * time.Millisecond):
	}
	releaseLock()
	err = <-result
	requireLeaseCode(t, err, SessionAlreadyActive, marker)
}

func TestResumeUsesPinnedCheckpointBytesAfterPathReplacement(t *testing.T) {
	const marker = "242.003-T:TestResumeUsesPinnedCheckpointBytesAfterPathReplacement"
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "checkpoint-owner", Role: RoleShip, PID: os.Getpid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	writeValidCheckpoint(t, ws, "pinned.json", lease.SessionID, lease.ShipmentID, RoleShip)
	checkpointPath := filepath.Join(ws, ".backlogit", "checkpoints", "pinned.json")
	originalHook := testHookAfterCheckpointScan
	testHookAfterCheckpointScan = func() {
		if err := os.Rename(checkpointPath, checkpointPath+".saved"); err != nil {
			t.Errorf("%s: rename pinned checkpoint: %v", marker, err)
			return
		}
		if err := os.WriteFile(checkpointPath, []byte(`{"replacement":true}`), 0o600); err != nil {
			t.Errorf("%s: replace checkpoint pathname: %v", marker, err)
		}
	}
	defer func() { testHookAfterCheckpointScan = originalHook }()

	resumed, err := Resume(context.Background(), ws, ResumeOptions{
		ShipmentID: lease.ShipmentID, SessionID: "checkpoint-resumed", Role: RoleShip,
		PID: os.Getpid(), Checkpoint: "pinned.json",
	})
	if err != nil {
		t.Fatalf("%s: resume from pinned checkpoint: %v", marker, err)
	}
	if resumed.SessionID != "checkpoint-resumed" || resumed.Attempt != 2 {
		t.Fatalf("%s: unexpected resumed lease: %+v", marker, resumed)
	}
}

func TestSessionDirectoryReplacementIsRejectedDuringOpen(t *testing.T) {
	const marker = "242.003-T:TestSessionDirectoryReplacementIsRejectedDuringOpen"
	ws := sessionWorkspace(t)
	originalHook := testHookAfterSessionPathCheck
	testHookAfterSessionPathCheck = func() {
		sessionDir := filepath.Join(ws, ".gsd", "runtime", "sessions")
		if err := os.Rename(sessionDir, sessionDir+".saved"); err != nil {
			t.Errorf("%s: rename checked session directory: %v", marker, err)
			return
		}
		if err := os.Mkdir(sessionDir, 0o700); err != nil {
			t.Errorf("%s: replace session directory: %v", marker, err)
		}
	}
	defer func() { testHookAfterSessionPathCheck = originalHook }()

	_, err := Acquire(context.Background(), ws, AcquireOptions{
		ShipmentID: "242-S", SessionID: "swapped", Role: RoleShip, PID: os.Getpid(),
	})
	requireLeaseCode(t, err, SessionWorkspaceRejected, marker)
}

func TestWriteRootedFileUsesChildRootRelativeRename(t *testing.T) {
	parentPath := filepath.Join(t.TempDir(), "parent")
	childPath := filepath.Join(parentPath, "runtime")
	if err := os.MkdirAll(childPath, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parentPath)
	parent, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = parent.Close() }()
	child, err := parent.OpenRoot("runtime")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Close() }()
	if filepath.IsAbs(child.Name()) {
		t.Fatalf("child root name = %q, want relative name", child.Name())
	}

	processCWD := filepath.Join(t.TempDir(), "process-cwd")
	if err := os.MkdirAll(filepath.Join(processCWD, "runtime"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(processCWD)

	const leaf = "lease.json"
	for _, content := range []string{`{"shipment":"249-S"}`, `{"shipment":"250-S"}`} {
		if err := writeRootedFile(child, leaf, []byte(content), 0o600); err != nil {
			t.Fatalf("writeRootedFile through relative child root: %v", err)
		}
		got, err := os.ReadFile(filepath.Join(childPath, leaf))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != content {
			t.Fatalf("rooted content = %q, want %q", got, content)
		}
	}
	entries, err := os.ReadDir(childPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != leaf {
		t.Fatalf("rooted directory entries = %v, want only %q", entries, leaf)
	}
	if entries, err := os.ReadDir(filepath.Join(processCWD, "runtime")); err != nil {
		t.Fatal(err)
	} else if len(entries) != 0 {
		t.Fatalf("process-relative runtime directory changed: %v", entries)
	}
}

func TestWriteRootedFileDoesNotFollowRootPathReplacement(t *testing.T) {
	base := t.TempDir()
	rootPath := filepath.Join(base, "runtime")
	pinnedPath := filepath.Join(base, "runtime-pinned")
	replacementPath := filepath.Join(base, "runtime-replacement")
	if err := os.Mkdir(pinnedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(replacementPath, 0o700); err != nil {
		t.Fatal(err)
	}
	const leaf = "lease.json"
	const original = `{"shipment":"original"}`
	if err := os.WriteFile(filepath.Join(pinnedPath, leaf), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	const replacement = `{"shipment":"replacement"}`
	if err := os.WriteFile(filepath.Join(replacementPath, leaf), []byte(replacement), 0o600); err != nil {
		t.Fatal(err)
	}

	linkRoot := func(target string) {
		t.Helper()
		var err error
		if runtime.GOOS == "windows" {
			var output []byte
			output, err = exec.Command("cmd", "/c", "mklink", "/J", rootPath, target).CombinedOutput()
			if err != nil {
				t.Fatalf("create Windows root junction: %v: %s", err, output)
			}
			return
		}
		err = os.Symlink(target, rootPath)
		if err != nil {
			t.Fatalf("create root symlink: %v", err)
		}
	}
	linkRoot(pinnedPath)
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	if err := os.Remove(rootPath); err != nil {
		t.Fatal(err)
	}
	linkRoot(replacementPath)

	const updated = `{"shipment":"updated"}`
	if err := writeRootedFile(root, leaf, []byte(updated), 0o600); err != nil {
		t.Fatalf("writeRootedFile through replaced root path: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(pinnedPath, leaf))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != updated {
		t.Fatalf("pinned root content = %q, want %q", got, updated)
	}
	got, err = os.ReadFile(filepath.Join(rootPath, leaf))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != replacement {
		t.Fatalf("replacement root content = %q, want %q", got, replacement)
	}
}

func requireLeaseCode(t *testing.T, err error, code ReasonCode, marker string) {
	t.Helper()
	var leaseErr *LeaseError
	if !errors.As(err, &leaseErr) || leaseErr.Code != code {
		t.Fatalf("%s: err=%v, want %s", marker, err, code)
	}
}

func sessionWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	return ws
}

func prepareSplitReleaseMerge(t *testing.T, ws string) string {
	t.Helper()
	runGitTestCommand(t, ws, "init", "-b", "main")
	runGitTestCommand(t, ws, "config", "user.email", "session@example.invalid")
	runGitTestCommand(t, ws, "config", "user.name", "Session Test")
	if err := os.WriteFile(filepath.Join(ws, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "base.txt")
	runGitTestCommand(t, ws, "commit", "-m", "base")
	runGitTestCommand(t, ws, "switch", "-c", "feature")
	if err := os.WriteFile(filepath.Join(ws, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, ws, "add", "feature.txt")
	runGitTestCommand(t, ws, "commit", "-m", "feature")
	runGitTestCommand(t, ws, "switch", "main")
	runGitTestCommand(t, ws, "merge", "--no-ff", "feature", "-m", "merge feature")
	mergeSHA := strings.TrimSpace(runGitTestCommand(t, ws, "rev-parse", "HEAD"))
	runGitTestCommand(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	runGitTestCommand(t, ws, "update-ref", "refs/remotes/origin/main", mergeSHA)
	return mergeSHA
}

func writeValidCheckpoint(t *testing.T, ws, name, sessionID, shipmentID string, role SessionRole) {
	t.Helper()
	dir := filepath.Join(ws, ".backlogit", "checkpoints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"schema_version":1,"agent":"` + string(role) + `","session_id":"` + sessionID +
		`","phase":"active","status":"active","resume_hint":"resume shipment ` + shipmentID +
		`","context":{"shipment_id":"` + shipmentID + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGitTestCommand(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", workspace}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}
