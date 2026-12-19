package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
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
			stashObservation, err := gates.ObserveNativeStash(root, []string{"050-S", "100-DL"})
			if err != nil {
				t.Fatal(err)
			}
			record := map[string]any{
				"schema_version": 1, "run_id": journal.RunID, "shipment_id": "050-S", "feature_id": "050-F",
				"phase": "post_close", "selected_close_path": "cascade", "engine_verdict": "VERIFIED",
				"classifier_verdict": "CASCADE", "merge_commit_sha": commit,
				"tool":      map[string]any{"binary_sha256": binary.SHA256},
				"pre_close": map[string]any{"stash_observation": stashObservation.ToMap()},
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
			baseline, err := captureDispositionBaseline(t.Context(), root, nativeEffectIDs(plan, nil), binary.SHA256)
			if err != nil {
				t.Fatal(err)
			}
			record["pre_close"].(map[string]any)["outside_shipment_sha256"] = dispositionOutsideShipmentSHA(baseline, "050-S", nil)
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
			run := func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
				args := spec.Argv[4:]
				action := args[0]
				switch action {
				case "--log-level":
					return procexec.ExecResult{Stdout: []byte(`[{"active_links":0}]`)}, nil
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
					return procexec.ExecResult{}, errors.New("simulated interrupted response")
				}
				return procexec.ExecResult{}, nil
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

// nativeCloseFixture drives RunCascadeClose end to end against fake shipment and disposition engines.
type nativeCloseFixture struct {
	t           *testing.T
	ws          string
	root        string
	queue       string
	archive     string
	ship        *int
	commands    []string
	created     map[string]bool
	afterShip   func()
	onCommand   func(action string)
	transitions int
	sessionErr  error
	onSession   func()
}

func newNativeCloseFixture(t *testing.T) *nativeCloseFixture {
	t.Helper()
	if !backlogexec.CloseBaselineSupported() {
		t.Skip("this platform has no certified Backlogit close build")
	}
	ws, queue, archive := linkedDeliberationWorkspace(t)
	f := &nativeCloseFixture{t: t, ws: ws, root: filepath.Dir(queue), queue: queue, archive: archive, created: map[string]bool{}}
	stubProbe(t, probeResult{version: backlogexec.CloseVersion, commit: backlogexec.CloseCommit})
	origVerify := VerifyBinarySHA256Func
	VerifyBinarySHA256Func = func(string, string) error { return nil }
	t.Cleanup(func() { VerifyBinarySHA256Func = origVerify })
	f.ship = stubShip(t, queue, archive)
	base := ExecuteShipSubprocessFunc
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		rc, stdout, stderr, timedOut := base(argv, cwd, timeout)
		if f.afterShip != nil {
			f.afterShip()
		}
		return rc, stdout, stderr, timedOut
	}
	t.Cleanup(func() { ExecuteShipSubprocessFunc = base })
	origExec := nativeDispositionExec
	nativeDispositionExec = f.engine
	t.Cleanup(func() { nativeDispositionExec = origExec })
	for rel, content := range map[string]string{
		"config.yaml":       "tool: backlogit\n",
		"templates/task.md": "# task template\n",
		"archive/checkpoints/checkpoint-001.json": `{"state":"before"}`,
		"reconcile/050-S-pre.md":                  "---\nshipment_id: 050-S\n---\n",
		"logs/777-T.jsonl":                        "{\"event\":\"created\"}\n",
		"stash.jsonl":                             `{"id":"S1","state":"active","text":"follow-up for 050.001-T"}` + "\n",
		"backlogit.db":                            "db-v1",
	} {
		f.write(rel, content)
	}
	f.created = map[string]bool{}
	return f
}

func (f *nativeCloseFixture) write(rel, content string) {
	f.t.Helper()
	path := filepath.Join(f.root, filepath.FromSlash(rel))
	if _, err := os.Stat(path); os.IsNotExist(err) {
		f.created[rel] = true
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *nativeCloseFixture) engine(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
	f.t.Helper()
	args := spec.Argv[4:]
	if args[0] == "--log-level" {
		return procexec.ExecResult{Stdout: []byte(`[{"active_links":0}]`)}, nil
	}
	if record := loadEvidenceRecordMap(f.evidencePath()); !hasPendingNativeDispositions(record) {
		f.t.Errorf("native command started without a durable pending checkpoint: %+v", record)
	}
	raw, err := os.ReadFile(filepath.Join(f.queue, "100-DL.md"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(f.archive, "100-DL.md"))
	}
	if err != nil {
		f.t.Fatal(err)
	}
	statusLine := regexp.MustCompile(`(?m)^status:.*$`)
	action := args[0]
	switch action {
	case "move":
		action = args[3]
		f.write("queue/100-DL.md", statusLine.ReplaceAllString(string(raw), "status: "+action))
	case "archive":
		archived := "status: archived\narchived_status: done\narchived_from: .backlogit/queue/100-DL.md"
		f.write("archive/100-DL.md", statusLine.ReplaceAllString(string(raw), archived))
		if err := os.Remove(filepath.Join(f.queue, "100-DL.md")); err != nil {
			f.t.Fatal(err)
		}
	default:
		f.t.Fatalf("unexpected linked-disposition command, including shipment replay: %v", spec.Argv)
	}
	f.write("backlogit.db", "db-"+action)
	f.write("logs/100-DL.jsonl", "{\"event\":\""+action+"\"}\n")
	f.write("hooks_queue.jsonl", "{\"event\":\""+action+"\"}\n")
	f.commands = append(f.commands, action)
	if f.onCommand != nil {
		f.onCommand(action)
	}
	return procexec.ExecResult{}, nil
}

func (f *nativeCloseFixture) evidencePath() string {
	path, err := BuildEvidencePath(f.ws, "050-S", "050-F")
	if err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f *nativeCloseFixture) jDir() string { return JournalDir(f.ws, "050-S", "050-F") }

func (f *nativeCloseFixture) session(context.Context) error {
	f.transitions++
	if f.onSession != nil {
		f.onSession()
	}
	return f.sessionErr
}

func (f *nativeCloseFixture) closeRun() CascadeCloseOutcome {
	return RunCascadeClose(RunCascadeCloseOptions{
		Workspace: f.ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
		Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60,
		ApplyLinkedDispositions: true, SessionTransitionFunc: f.session,
	})
}

func (f *nativeCloseFixture) retry() CascadeCloseOutcome {
	return RunCloseBundle(f.t.Context(), CloseBundleOptions{
		Workspace: f.ws, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
		NativeShipOnly: true, AllowCascade: true, OperatorReason: "operator verified recovery",
		Resolved: testResolvedBinary(), Exec: f.engine, VerifyBinary: func(string, string) error { return nil },
		SessionTransitionFunc: f.session,
	})
}

func (f *nativeCloseFixture) postClose() map[string]any {
	f.t.Helper()
	post, _ := loadEvidenceRecordMap(f.evidencePath())["post_close"].(map[string]any)
	return post
}

func fileSHA(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestNativeCloseArchivalBoundaryIsDurableBeforeAnyFallibleRead(t *testing.T) {
	t.Run("transient failure is resumed without archiving again", func(t *testing.T) {
		f := newNativeCloseFixture(t)
		f.afterShip = func() {
			journal, err := LoadJournal(f.jDir())
			if err != nil {
				t.Error(err)
				return
			}
			journal.State = "unreadable"
			if err := SaveJournal(f.jDir(), journal); err != nil {
				t.Error(err)
			}
		}
		first := f.closeRun()
		if first.ExitCode != ExitPostconditionFailed || f.transitions != 0 || len(f.commands) != 0 {
			t.Fatalf("transient failure = %+v, session transitions = %d, commands = %v", first, f.transitions, f.commands)
		}
		record := loadEvidenceRecordMap(f.evidencePath())
		post, _ := record["post_close"].(map[string]any)
		progress, _ := post[nativeDispositionKey].(map[string]any)
		bundle, _ := post["bundle"].(map[string]any)
		if !hasPendingNativeDispositions(record) || progress["state"] != "archival_verified_dispositions_pending" || bundle["passed"] != true {
			t.Fatalf("verified archival and pending dispositions were not durable: %+v", record)
		}
		journal, err := LoadJournal(f.jDir())
		if err != nil {
			t.Fatal(err)
		}
		journal.State = "spawned"
		if err := SaveJournal(f.jDir(), journal); err != nil {
			t.Fatal(err)
		}
		f.afterShip = nil
		resumed := f.retry()
		if resumed.ExitCode != ExitOK || *f.ship != 1 || !reflect.DeepEqual(f.commands, []string{"done", "archive"}) || f.transitions != 1 {
			t.Fatalf("resume = %+v, archival calls = %d, commands = %v, transitions = %d", resumed, *f.ship, f.commands, f.transitions)
		}
	})

	t.Run("an invoking record is never inferred complete or replayed", func(t *testing.T) {
		f := newNativeCloseFixture(t)
		var invoking []byte
		f.afterShip = func() {
			var err error
			if invoking, err = os.ReadFile(f.evidencePath()); err != nil {
				t.Error(err)
			}
		}
		if first := f.closeRun(); first.ExitCode != ExitOK {
			t.Fatalf("setup close = %+v", first)
		}
		if err := os.WriteFile(f.evidencePath(), invoking, 0o600); err != nil {
			t.Fatal(err)
		}
		f.commands, f.transitions = nil, 0
		out := f.retry()
		if out.ExitCode != ExitLocked || !strings.HasPrefix(out.Message, "OPERATOR_RECOVERY_REQUIRED") ||
			*f.ship != 1 || len(f.commands) != 0 || f.transitions != 0 {
			t.Fatalf("invoking resume = %+v, archival calls = %d, commands = %v, transitions = %d", out, *f.ship, f.commands, f.transitions)
		}
		if after, err := os.ReadFile(f.evidencePath()); err != nil || string(after) != string(invoking) {
			t.Fatalf("refusal changed the unprovable invoking record: %v", err)
		}
	})

	t.Run("session finalization waits for verified dispositions and audit evidence", func(t *testing.T) {
		f := newNativeCloseFixture(t)
		f.onSession = func() {
			post := f.postClose()
			if post["linked_deliberation_audit"] == nil || post["linked_deliberation_disposition"] == nil {
				t.Errorf("session finalized before the audit evidence was durable: %+v", post)
			}
		}
		if out := f.closeRun(); out.ExitCode != ExitOK || f.transitions != 1 {
			t.Fatalf("close = %+v, transitions = %d", out, f.transitions)
		}

		f = newNativeCloseFixture(t)
		f.sessionErr = errors.New("session store unavailable")
		if out := f.closeRun(); out.ExitCode != ExitPostconditionFailed || f.transitions != 1 {
			t.Fatalf("pending session = %+v, transitions = %d", out, f.transitions)
		}
		record := loadEvidenceRecordMap(f.evidencePath())
		post, _ := record["post_close"].(map[string]any)
		if post["linked_deliberation_audit"] == nil {
			t.Fatalf("pending session record lacks the audit evidence: %+v", post)
		}
		delete(post, "linked_deliberation_audit")
		if _, err := WriteEvidenceRecord(f.ws, "050-S", "050-F", record); err != nil {
			t.Fatal(err)
		}
		f.sessionErr = nil
		if out := f.retry(); out.ExitCode == ExitOK || f.transitions != 1 {
			t.Fatalf("session was finalized without verified audit evidence: %+v, transitions = %d", out, f.transitions)
		}
	})
}

func TestNativeCloseDoesNotFinalizeIncompleteReferrerAudit(t *testing.T) {
	f := newNativeCloseFixture(t)
	original := newReferrerIndex
	t.Cleanup(func() { newReferrerIndex = original })
	injectIncomplete := false
	newReferrerIndex = func(ctx context.Context, root, shipment string) (*gates.DeliberationReferrerIndex, error) {
		if !injectIncomplete {
			return original(ctx, root, shipment)
		}
		bad := filepath.Join(f.queue, "unreadable.md")
		if err := os.Mkdir(bad, 0o700); err != nil {
			return nil, err
		}
		index, err := original(ctx, root, shipment)
		removeErr := os.Remove(bad)
		return index, errors.Join(err, removeErr)
	}
	f.afterShip = func() { injectIncomplete = true }

	first := f.closeRun()
	if first.ExitCode != ExitPostconditionFailed || !strings.Contains(first.Message, "referrer scan") ||
		!strings.Contains(first.Message, "is incomplete") ||
		*f.ship != 1 || f.transitions != 0 {
		t.Fatalf("incomplete audit finalized: %+v, archival calls=%d, transitions=%d", first, *f.ship, f.transitions)
	}
	record := loadEvidenceRecordMap(f.evidencePath())
	audit, _ := record["post_close"].(map[string]any)[nativeDispositionAuditKey].(map[string]any)
	entries, _ := audit["entries"].([]any)
	entry, _ := entries[0].(map[string]any)
	if !hasPendingNativeDispositions(record) || entry["referrer_scan_complete"] != false {
		t.Fatalf("incomplete audit was not retained as resumable: %+v", record)
	}

	injectIncomplete = false
	resumed := f.retry()
	if resumed.ExitCode != ExitOK || *f.ship != 1 || !reflect.DeepEqual(f.commands, []string{"done", "archive"}) || f.transitions != 1 {
		t.Fatalf("repaired retry = %+v, archival calls=%d, commands=%v, transitions=%d", resumed, *f.ship, f.commands, f.transitions)
	}
}

func TestNativeCloseRetainsPerEntryAuditEvidenceOutsideBacklog(t *testing.T) {
	for _, tt := range []struct {
		name      string
		referrer  bool
		applied   bool
		referrers []any
	}{
		{"applied disposition", false, true, []any{}},
		{"retained disposition with a live referrer", true, false, []any{"300-T"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newNativeCloseFixture(t)
			if tt.referrer {
				f.write("queue/300-T.md", "---\nid: 300-T\nartifact_type: task\nstatus: queued\n---\nFollow up on 100-DL\n")
			}
			before := fileSHA(t, filepath.Join(f.queue, "100-DL.md"))
			files := map[string]bool{}
			if err := filepath.WalkDir(f.root, func(path string, entry os.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					rel, _ := filepath.Rel(f.root, path)
					files[filepath.ToSlash(rel)] = true
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if out := f.closeRun(); out.ExitCode != ExitOK || f.transitions != 1 {
				t.Fatalf("close = %+v, transitions = %d", out, f.transitions)
			}
			post := f.postClose()
			if post[nativeDispositionFinalKey] != nil || post[nativeDispositionKey] != nil {
				t.Fatalf("session cleanup left the working checkpoint: %+v", post)
			}
			audit, _ := post["linked_deliberation_audit"].(map[string]any)
			entries, _ := audit["entries"].([]any)
			if len(entries) != 1 {
				t.Fatalf("audit evidence = %+v", audit)
			}
			entry, _ := entries[0].(map[string]any)
			wantPost := before
			if tt.applied {
				wantPost = fileSHA(t, filepath.Join(f.archive, "100-DL.md"))
			}
			if entry["deliberation_id"] != "100-DL" || entry["pre_record_sha256"] != before || entry["post_record_sha256"] != wantPost ||
				!reflect.DeepEqual(entry["live_referrer_ids"], tt.referrers) || (before == wantPost) == tt.applied {
				t.Fatalf("audit entry = %+v, want pre %s post %s referrers %v", entry, before, wantPost, tt.referrers)
			}
			if rel, err := filepath.Rel(f.root, f.evidencePath()); err == nil && !strings.HasPrefix(rel, "..") {
				t.Fatalf("audit evidence %s lives under the backlog root", f.evidencePath())
			}
			filepath.WalkDir(f.root, func(path string, entry os.DirEntry, err error) error {
				rel, _ := filepath.Rel(f.root, path)
				rel = filepath.ToSlash(rel)
				if err == nil && !entry.IsDir() && !files[rel] && !f.created[rel] && rel != "archive/050-S.md" {
					t.Errorf("GSD wrote %s under the backlog root", rel)
				}
				return nil
			})
		})
	}
}

func TestNativeCloseVerifiesStashAgainstPreCascadeObservation(t *testing.T) {
	t.Run("matching stash is recorded before and verified after the cascade", func(t *testing.T) {
		f := newNativeCloseFixture(t)
		if out := f.closeRun(); out.ExitCode != ExitOK {
			t.Fatalf("close = %+v", out)
		}
		pre, _ := loadEvidenceRecordMap(f.evidencePath())["pre_close"].(map[string]any)
		observation, _ := pre["stash_observation"].(map[string]any)
		if observation["sha256"] == nil || observation["sha256"] == "" || !reflect.DeepEqual(observation["links"], []any{"S1->050.001-T"}) {
			t.Fatalf("pre-cascade stash observation = %+v", observation)
		}
	})
	for name, mutate := range map[string]string{
		"new link":     `{"id":"S1","state":"active","text":"follow-up for 050.001-T"}` + "\n" + `{"id":"S2","state":"active","text":"also 050.001-T"}` + "\n",
		"changed link": `{"id":"S1","state":"archived","text":"follow-up for 050.001-T"}` + "\n",
	} {
		t.Run("cascade changing the stash is refused: "+name, func(t *testing.T) {
			f := newNativeCloseFixture(t)
			f.afterShip = func() { f.write("stash.jsonl", mutate) }
			out := f.closeRun()
			if out.ExitCode != ExitPostconditionFailed || !strings.Contains(out.Message, "stash") || len(f.commands) != 0 || f.transitions != 0 {
				t.Fatalf("stash mutation = %+v, commands = %v, transitions = %d", out, f.commands, f.transitions)
			}
		})
	}
}

func TestNativeCloseBindsEveryProtectedBacklogRecord(t *testing.T) {
	for _, tt := range []struct {
		name     string
		rel      string
		content  string
		during   bool
		commands int
	}{
		{"unrelated config change by the shipment engine", "config.yaml", "tool: other\n", false, 0},
		{"checkpoint change by the shipment engine", "archive/checkpoints/checkpoint-001.json", `{"state":"after"}`, false, 0},
		{"reconcile record change by the shipment engine", "reconcile/050-S-pre.md", "---\nshipment_id: 999-S\n---\n", false, 0},
		{"unrelated item log change", "logs/777-T.jsonl", "{\"event\":\"rewritten\"}\n", false, 0},
		{"template change during a disposition", "templates/task.md", "# changed\n", true, 1},
		{"checkpoint change during a disposition", "archive/checkpoints/checkpoint-001.json", `{"state":"during"}`, true, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newNativeCloseFixture(t)
			if tt.during {
				f.onCommand = func(string) { f.write(tt.rel, tt.content) }
			} else {
				f.afterShip = func() { f.write(tt.rel, tt.content) }
			}
			out := f.closeRun()
			if out.ExitCode != ExitPostconditionFailed || len(f.commands) != tt.commands || f.transitions != 0 {
				t.Fatalf("protected change = %+v, commands = %v, transitions = %d", out, f.commands, f.transitions)
			}
		})
	}

	t.Run("manifest-linked effects and engine runtime writes are accepted", func(t *testing.T) {
		f := newNativeCloseFixture(t)
		f.afterShip = func() {
			f.write("backlogit.db", "db-ship")
			f.write("backlogit.db-wal", "wal")
			f.write("hooks_queue.jsonl", "{\"event\":\"ship\"}\n")
			f.write(".locks/artifacts/050-S.lock", "")
			f.write("logs/050-S.jsonl", "{\"event\":\"shipped\"}\n")
			f.write("logs/050.001-T.jsonl", "{\"event\":\"archived\"}\n")
		}
		if out := f.closeRun(); out.ExitCode != ExitOK || !reflect.DeepEqual(f.commands, []string{"done", "archive"}) || f.transitions != 1 {
			t.Fatalf("legitimate effects = %+v, commands = %v, transitions = %d", out, f.commands, f.transitions)
		}
	})
}

func TestPreflightRejectsUnsupportedBacklogSizeBeforeAnyMutation(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files int
		bytes int64
		want  string
	}{
		{"file count", 3, MaxBaselineBytes, "files"},
		{"total bytes", MaxBaselineFiles, 64, "bytes"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newNativeCloseFixture(t)
			files, bytes := maxBaselineFiles, maxBaselineBytes
			maxBaselineFiles, maxBaselineBytes = tt.files, tt.bytes
			t.Cleanup(func() { maxBaselineFiles, maxBaselineBytes = files, bytes })
			out := f.closeRun()
			if out.ExitCode != ExitInput || !strings.Contains(out.Message, "BACKLOG_SIZE_UNSUPPORTED") ||
				!strings.Contains(out.Message, tt.want) || !strings.Contains(out.Message, fmt.Sprint(tt.files)) ||
				*f.ship != 0 || len(f.commands) != 0 {
				t.Fatalf("oversized backlog = %+v, archival calls = %d, commands = %v", out, *f.ship, f.commands)
			}
			if _, err := os.Stat(f.evidencePath()); !os.IsNotExist(err) {
				t.Fatalf("oversized backlog wrote close evidence: %v", err)
			}
			if _, err := os.Stat(f.jDir()); !os.IsNotExist(err) {
				t.Fatalf("oversized backlog wrote a close journal: %v", err)
			}
		})
	}
}

func TestNativeDispositionInitializationFailsClosedWithoutTheOutsideShipmentDigest(t *testing.T) {
	for name, outside := range map[string]any{"missing": nil, "empty": "", "not a string": 42} {
		t.Run(name, func(t *testing.T) {
			ws, queue, _ := linkedDeliberationWorkspace(t)
			root := filepath.Dir(queue)
			plan := gates.DispositionPlanResult{ShipmentID: "050-S"}
			stash, err := gates.ObserveNativeStash(root, []string{"050-S"})
			if err != nil {
				t.Fatal(err)
			}
			pre := map[string]any{"stash_observation": stash.ToMap()}
			if outside != nil {
				pre["outside_shipment_sha256"] = outside
			}
			record := map[string]any{
				"pre_close": pre,
				"post_close": map[string]any{"bundle": map[string]any{
					"pre_deliberation_snapshots": []map[string]any{}, "pre_member_snapshots": []map[string]any{},
				}},
			}
			err = initializeNativeDispositionProgress(t.Context(), root, &nativeDispositionProgress{Plan: plan}, record, &baselineCache{})
			if err == nil || !strings.Contains(err.Error(), "outside-shipment digest") {
				t.Fatalf("a close without a usable outside-shipment digest was not refused: %v", err)
			}
			_ = ws
		})
	}
}

func TestOperatorRecoveryMessageDoesNotPromiseAnUnavailableRecovery(t *testing.T) {
	check := func(label, message string) {
		t.Helper()
		for _, want := range []string{"OPERATOR_RECOVERY_REQUIRED", ".bin/backlogit", "linked deliberations", "do not retry the close blindly"} {
			if !strings.Contains(message, want) {
				t.Errorf("%s message lacks %q: %s", label, want, message)
			}
		}
		if strings.Contains(message, "cascade-close --recover") {
			t.Errorf("%s message points to a recovery that refuses this record: %s", label, message)
		}
	}
	check("close bundle", operatorRecoveryRequired("evidence.json").Message)

	tmp, _, _ := engineProbeWorkspace(t)
	writeEvidenceFixture(t, tmp, "invoking", map[string]any{"linked_disposition_pending": true})
	out := RunCascadeClose(RunCascadeCloseOptions{
		Workspace: tmp, ShipmentID: "050-S", FeatureID: "050-F", MergeSHA: strings.Repeat("b", 40),
		Message: "Ship", Author: "ship", Resolved: testResolvedBinary(), Timeout: 60, ApplyLinkedDispositions: true,
	})
	if out.ExitCode != ExitLocked {
		t.Fatalf("rerun over an invoking record = %+v", out)
	}
	check("cascade close", out.Message)
}
