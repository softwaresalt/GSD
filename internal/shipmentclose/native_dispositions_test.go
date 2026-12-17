package shipmentclose

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

func TestNativeDispositionsResumeWithoutReplayingShipment(t *testing.T) {
	for _, test := range []struct {
		name     string
		fail     string
		expected []string
		drift    string
	}{
		{"interrupted after activation", "active", []string{"done", "archive"}, ""},
		{"interrupted after archive", "archive", nil, ""},
		{"refuses an edited pending record", "active", nil, "in-flight"},
		{"initialization retries a temporary stash read error", "initialize", []string{"active", "done", "archive"}, ""},
		{"initialization refuses drift from original digest", "initialize", nil, "pre-initialization"},
		{"session retry accepts unchanged proof", "session", nil, ""},
		{"session retry rejects changed deliberation", "session", nil, "deliberation"},
		{"session retry rejects changed shipment", "session", nil, "shipment"},
		{"session retry rejects changed member", "session", nil, "member"},
		{"session retry rejects changed stash", "session", nil, "stash"},
		{"unexpected delegated mutation halts the run", "foreign mutation", nil, "foreign"},
		{"target body change during move halts the run", "body mutation", nil, "in-flight"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ws, queue, archive := engineProbeWorkspace(t)
			root := filepath.Dir(queue)
			write := func(dir, id, extra string) {
				t.Helper()
				raw := "---\nid: " + id + "\n" + extra + "\n---\n\n# Record\n"
				if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(raw), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Remove(filepath.Join(queue, "050-S.md")); err != nil {
				t.Fatal(err)
			}
			write(archive, "050-S", "artifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items: [050.001-T]")
			write(archive, "050.001-T", "artifact_type: task\nstatus: archived\narchived_status: done\ncustom_fields:\n  source_deliberation_id: 100-DL")
			write(queue, "100-DL", "artifact_type: deliberation\nstatus: queued")
			plan, err := gates.PlanLinkedDeliberationDispositions(ws, "050-S", "", root)
			if err != nil || len(plan.Entries) != 1 {
				t.Fatalf("plan = %+v, err = %v", plan, err)
			}
			p := &nativeDispositionProgress{Backlog: filepath.Base(root), Plan: plan}
			commit := strings.Repeat("a", 40)
			journal, jDir, err := CreateJournal(ws, "050-S", "050-F", commit, "mutating", 60, nil, []string{"backlogit", "shipment", "ship"})
			if err != nil {
				t.Fatal(err)
			}
			journal.State = "spawned"
			if err := SaveJournal(jDir, journal); err != nil {
				t.Fatal(err)
			}
			evPath, err := BuildEvidencePath(ws, "050-S", "050-F")
			if err != nil {
				t.Fatal(err)
			}
			binary := testResolvedBinary()
			record := map[string]any{
				"schema_version": 1, "run_id": journal.RunID, "shipment_id": "050-S", "feature_id": "050-F",
				"phase": "post_close", "selected_close_path": "cascade", "engine_verdict": "VERIFIED",
				"classifier_verdict": "CASCADE", "merge_commit_sha": commit,
				"tool": map[string]any{"binary_sha256": binary.SHA256},
				"post_close": map[string]any{
					"postcondition_verdict": "fail",
					"bundle": map[string]any{
						"passed": true, "post_shipment_sha256": ObserveShipmentState(root, "050-S", nil).ShipmentSHA256,
						"pre_deliberation_snapshots": snapshotMaps(gates.CaptureMemberSnapshots(root, []string{"100-DL"})),
						"post_member_snapshots":      snapshotMaps(gates.CaptureMemberSnapshots(root, []string{"050.001-T"})),
					},
				},
			}
			stashPath := filepath.Join(root, "stash.jsonl")
			if test.fail == "initialize" {
				if test.drift == "pre-initialization" {
					write(queue, "100-DL", "artifact_type: deliberation\nstatus: queued\npriority: low")
				} else if err := os.Mkdir(stashPath, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			transitionCalls := 0
			failSession := test.fail == "session"
			cascade := RunCascadeCloseOptions{
				Workspace: ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: commit, Resolved: binary,
				SessionTransitionFunc: func(context.Context) error {
					transitionCalls++
					if failSession {
						return errors.New("session callback unavailable")
					}
					return nil
				},
			}
			var commands []string
			failAt := test.fail
			run := func(_ context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
				args := spec.Argv[4:]
				action := args[0]
				switch action {
				case "--log-level":
					return ops.ExecResult{Stdout: []byte(`[{"active_links":0}]`)}, nil
				case "move":
					action = args[3]
					write(queue, "100-DL", "artifact_type: deliberation\nstatus: "+action)
					if failAt == "foreign mutation" {
						write(queue, "999-T", "artifact_type: task\nstatus: queued")
					}
					if failAt == "body mutation" {
						write(queue, "100-DL", "artifact_type: deliberation\nstatus: "+action+"\npriority: low")
					}
				case "archive":
					write(archive, "100-DL", "artifact_type: deliberation\nstatus: archived\narchived_status: done\narchived_from: .backlogit/queue/100-DL.md")
					if err := os.Remove(filepath.Join(queue, "100-DL.md")); err != nil {
						t.Fatal(err)
					}
				default:
					t.Fatalf("unexpected command, including shipment replay: %v", spec.Argv)
				}
				if snapshot := loadEvidenceRecordMap(evPath); !hasPendingNativeDispositions(snapshot) {
					t.Fatalf("native command started without a durable checkpoint: %+v", snapshot)
				}
				commands = append(commands, action)
				if action == failAt {
					return ops.ExecResult{}, errors.New("simulated interrupted response")
				}
				return ops.ExecResult{}, nil
			}
			first := finishNativeDispositions(t.Context(), cascade, root, evPath, record, p, run)
			wantCalls := 0
			if failSession {
				wantCalls = 1
			}
			if first.ExitCode != ExitPostconditionFailed || transitionCalls != wantCalls {
				t.Fatalf("interrupted close = %+v, session transitions = %d", first, transitionCalls)
			}
			if (test.drift == "foreign" || test.fail == "body mutation") && !reflect.DeepEqual(commands, []string{"active"}) {
				t.Fatalf("unexpected mutation did not stop before the next command: %v", commands)
			}
			if test.fail == "initialize" {
				if len(commands) != 0 || !hasPendingNativeDispositions(loadEvidenceRecordMap(evPath)) {
					t.Fatalf("initialization failure lost the archive boundary or ran commands: %v", commands)
				}
				if test.drift == "" {
					if err := os.Remove(stashPath); err != nil {
						t.Fatal(err)
					}
				}
			}
			if test.fail == "archive" || test.name == "session retry accepts unchanged proof" {
				lock, err := AcquirePairLock(ws, "050-S", "050-F", journal.RunID, "mutating")
				if err != nil {
					t.Fatal(err)
				}
				if out := RecoverCascadeClose(ws, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true}); out.ExitCode != ExitRecoveryRefused {
					t.Fatalf("live owner recovery should refuse: %+v", out)
				}
				lock.OwnerPID = 0
				raw, err := json.Marshal(lock)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(lock.Path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				if out := RecoverCascadeClose(ws, "050-S", "050-F", RecoverOptions{}); out.ExitCode != ExitRecoveryRefused {
					t.Fatalf("unconfirmed child exit should refuse: %+v", out)
				}
				if out := RecoverCascadeClose(ws, "050-S", "050-F", RecoverOptions{DryRun: true, ConfirmEngineStopped: true}); out.ExitCode != ExitOK {
					t.Fatalf("could not preview lock recovery: %+v", out)
				}
				if _, locked, err := ObservePairLock(ws, "050-S", "050-F"); err != nil || !locked {
					t.Fatalf("preview changed the lock: locked=%v, err=%v", locked, err)
				}
				if out := RecoverCascadeClose(ws, "050-S", "050-F", RecoverOptions{ConfirmEngineStopped: true}); out.ExitCode != ExitOK || out.Recovered {
					t.Fatalf("did not release the dead owner's lock without finalizing: %+v", out)
				}
				snapshot := loadEvidenceRecordMap(evPath)
				if !hasPendingNativeDispositions(snapshot) && !hasPendingCascadeTransition(snapshot) {
					t.Fatal("lock recovery finalized the pending dispositions")
				}
			}
			switch test.drift {
			case "in-flight":
				write(queue, "100-DL", "artifact_type: deliberation\nstatus: active\npriority: low")
			case "deliberation":
				write(archive, "100-DL", "artifact_type: deliberation\nstatus: archived\narchived_status: done\narchived_from: .backlogit/queue/100-DL.md\npriority: low")
			case "shipment":
				write(archive, "050-S", "artifact_type: shipment\nstatus: archived\narchived_status: shipped\ntitle: edited")
			case "member":
				write(archive, "050.001-T", "artifact_type: task\nstatus: archived\narchived_status: done\ntitle: edited")
			case "stash":
				if err := os.WriteFile(stashPath, []byte("{}\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			commands, failAt, failSession = nil, "", false
			retry := CloseBundleOptions{
				Workspace: ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: commit, NativeShipOnly: true,
				Resolved: binary, Exec: run, VerifyBinary: func(string, string) error { return nil },
				SessionTransitionFunc: cascade.SessionTransitionFunc,
			}
			if test.fail != "session" {
				if out := RunCloseBundle(t.Context(), retry); out.ExitCode != ExitInput || !strings.Contains(out.Message, "CASCADE_APPROVAL_REQUIRED") || len(commands) != 0 {
					t.Fatalf("unapproved retry = %+v, commands = %v", out, commands)
				}
			}
			retry.AllowCascade, retry.OperatorReason = true, "operator verified recovery"
			resumed := RunCloseBundle(t.Context(), retry)
			if test.drift != "" {
				if resumed.ExitCode != ExitPostconditionFailed || transitionCalls != wantCalls {
					t.Fatalf("retry accepted an edited pending item: %+v", resumed)
				}
			} else if resumed.ExitCode != ExitOK || !resumed.Recovered || transitionCalls != wantCalls+1 {
				t.Fatalf("approved restart = %+v, session transitions = %d", resumed, transitionCalls)
			}
			if !reflect.DeepEqual(commands, test.expected) {
				t.Fatalf("retry commands = %v, want %v", commands, test.expected)
			}
		})
	}
}
