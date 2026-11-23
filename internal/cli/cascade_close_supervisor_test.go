package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

// Tests for the cascade-close detached-supervisor CLI surface.

func cliFailf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Fatalf(format, args...)
}

func cliErrf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Errorf(format, args...)
}

func TestCascadeCloseSupervisorRunDispatchesToDetachedSupervisor(t *testing.T) {
	runID := strings.Repeat("a", 32)
	ws := t.TempDir()

	type call struct{ workspace, shipment, feature, runID string }
	stubSupervisor := func(t *testing.T) *[]call {
		t.Helper()
		var calls []call
		orig := runDetachedSupervisorFunc
		t.Cleanup(func() { runDetachedSupervisorFunc = orig })
		runDetachedSupervisorFunc = func(workspace, shipmentID, featureID, run string) shipmentclose.CascadeCloseOutcome {
			calls = append(calls, call{workspace, shipmentID, featureID, run})
			return shipmentclose.CascadeCloseOutcome{ExitCode: shipmentclose.ExitPostconditionFailed, Message: "stub supervisor"}
		}
		return &calls
	}

	for _, flag := range []string{"--supervisor-run", "--shim"} {
		t.Run(flag+" routes to RunDetachedSupervisor and returns its exit code", func(t *testing.T) {
			calls := stubSupervisor(t)
			var out, errBuf bytes.Buffer
			rc := Run([]string{"shipment", "cascade-close", flag, runID, "--workspace", ws, "--shipment", "050-S", "--feature", "050-F"}, &out, &errBuf)
			if rc != shipmentclose.ExitPostconditionFailed {
				cliFailf(t, "rc = %d, want the supervisor's exit code %d (stderr: %s)", rc, shipmentclose.ExitPostconditionFailed, errBuf.String())
			}
			if len(*calls) != 1 || (*calls)[0] != (call{ws, "050-S", "050-F", runID}) {
				cliErrf(t, "supervisor calls = %+v, want one call with the workspace, ids, and run id", *calls)
			}
		})
	}

	t.Run("malformed or incomplete invocations never reach the supervisor", func(t *testing.T) {
		cases := map[string][]string{
			"non-hex run id":   {"--supervisor-run", "not-a-run-id", "--workspace", ws, "--shipment", "050-S", "--feature", "050-F"},
			"missing feature":  {"--supervisor-run", runID, "--workspace", ws, "--shipment", "050-S"},
			"missing shipment": {"--supervisor-run", runID, "--workspace", ws, "--feature", "050-F"},
			"with --detach":    {"--supervisor-run", runID, "--workspace", ws, "--shipment", "050-S", "--feature", "050-F", "--detach"},
			"with --poll":      {"--supervisor-run", runID, "--workspace", ws, "--shipment", "050-S", "--feature", "050-F", "--poll"},
		}
		for name, args := range cases {
			calls := stubSupervisor(t)
			var out, errBuf bytes.Buffer
			rc := Run(append([]string{"shipment", "cascade-close"}, args...), &out, &errBuf)
			if rc != 2 || len(*calls) != 0 {
				cliErrf(t, "%s: rc = %d with %d supervisor calls, want exit 2 and none", name, rc, len(*calls))
			}
		}
		// A well-formed invocation must still dispatch, proving the rejections above are about the arguments.
		calls := stubSupervisor(t)
		var out, errBuf bytes.Buffer
		if rc := Run([]string{"shipment", "cascade-close", "--supervisor-run", runID, "--workspace", ws, "--shipment", "050-S", "--feature", "050-F"}, &out, &errBuf); len(*calls) != 1 {
			cliFailf(t, "a well-formed --supervisor-run must dispatch (rc=%d, calls=%d)", rc, len(*calls))
		}
	})
}

// cliCascadeWorkspace lays out an eligible shipment for 050-S, like the shipmentclose fixtures.
func cliCascadeWorkspace(t *testing.T) (ws, qDir, aDir string) {
	t.Helper()
	ws = t.TempDir()
	qDir = filepath.Join(ws, ".backlogit", "queue")
	aDir = filepath.Join(ws, ".backlogit", "archive")
	for _, d := range []string{qDir, aDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ship := "---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
	member := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\n---\nBody\n"
	if err := os.WriteFile(filepath.Join(qDir, "050-S.md"), []byte(ship), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(member), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws, qDir, aDir
}

func TestCascadeCloseDetachReturnsRunningAndPollCompletesViaCLI(t *testing.T) {
	ws, qDir, aDir := cliCascadeWorkspace(t)
	sha := strings.Repeat("b", 40)

	origProbe := gates.ProbeBacklogitVersionFunc
	origResolve := shipmentclose.ResolveBacklogitBinaryFunc
	origShip := shipmentclose.ExecuteShipSubprocessFunc
	origSpawner := shipmentclose.DetachSupervisorSpawner
	origVerify := shipmentclose.VerifyBinarySHA256Func
	origGetwd := shipmentclose.SupervisorGetwdFunc
	t.Cleanup(func() {
		gates.ProbeBacklogitVersionFunc = origProbe
		shipmentclose.ResolveBacklogitBinaryFunc = origResolve
		shipmentclose.ExecuteShipSubprocessFunc = origShip
		shipmentclose.DetachSupervisorSpawner = origSpawner
		shipmentclose.VerifyBinarySHA256Func = origVerify
		shipmentclose.SupervisorGetwdFunc = origGetwd
	})
	gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		return "1.13.0", "5d47e8d", 5 * time.Millisecond, nil
	}
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: filepath.Join(ws, "backlogit"), SHA256: strings.Repeat("c", 64)}, nil
	}
	shipmentclose.VerifyBinarySHA256Func = func(string, string) error { return nil }
	shipmentclose.SupervisorGetwdFunc = func() (string, error) { return ws, nil }
	shipmentclose.ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
		archived := "---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
		_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte(archived), 0o644)
		_ = os.Remove(filepath.Join(qDir, "050-S.md"))
		return 0, `{"status":"shipped"}`, "", false
	}

	var wg sync.WaitGroup
	t.Cleanup(wg.Wait)
	var spawned []string
	shipmentclose.DetachSupervisorSpawner = func(workspace, shipmentID, featureID, runID string) (int, error) {
		spawned = append(spawned, runID)
		wg.Add(1)
		go func() {
			defer wg.Done()
			shipmentclose.RunDetachedSupervisor(workspace, shipmentID, featureID, runID)
		}()
		return os.Getpid(), nil
	}

	var out, errBuf bytes.Buffer
	rc := Run([]string{"shipment", "cascade-close", "--detach", "--json", "--workspace", ws, "--shipment", "050-S", "--feature", "050-F",
		"--sha", sha, "--message", "Ship 050-S", "--author", "ship"}, &out, &errBuf)
	if rc != shipmentclose.ExitRunning {
		cliFailf(t, "--detach rc = %d, want %d (running) (stdout: %s stderr: %s)", rc, shipmentclose.ExitRunning, out.String(), errBuf.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		cliFailf(t, "--detach --json output is not JSON: %v (%s)", err, out.String())
	}
	if payload["mode"] != "detach" || payload["exit_code"] != float64(shipmentclose.ExitRunning) || payload["phase_written"] != "invoking" ||
		payload["journal_path"] == nil || payload["operator_action"] != "none" {
		cliErrf(t, "--detach payload = %v, want mode detach / exit 9 / phase invoking / journal_path set / operator_action none", payload)
	}
	if len(spawned) != 1 {
		cliErrf(t, "the detached supervisor must be spawned exactly once, got %d", len(spawned))
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"shipment", "cascade-close", "--poll", "--wait", "10", "--json", "--workspace", ws, "--shipment", "050-S", "--feature", "050-F"}, &out, &errBuf)
	if rc != 0 {
		cliFailf(t, "--poll rc = %d, want 0 once the supervised close finishes (stdout: %s)", rc, out.String())
	}
	payload = nil
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		cliFailf(t, "--poll --json output is not JSON: %v (%s)", err, out.String())
	}
	if payload["mode"] != "poll" || payload["phase_written"] != "post_close" || payload["postcondition_verdict"] != "pass" {
		cliErrf(t, "--poll payload = %v, want mode poll / phase post_close / verdict pass", payload)
	}
}
