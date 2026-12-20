package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/procexec"
)

// fakeRunner records delegated create calls instead of invoking backlogit.
type fakeRunner struct {
	calls [][]string
	exit  int
}

func (f *fakeRunner) install(t *testing.T) {
	t.Helper()
	restore := checkpoint.SetRunner(func(_ context.Context, _ string, argv []string) (procexec.ExecResult, error) {
		f.calls = append(f.calls, append([]string(nil), argv...))
		return procexec.ExecResult{Stdout: []byte(`{"path":"checkpoints/x.json"}`), ExitCode: f.exit}, nil
	})
	t.Cleanup(restore)
}

// runCmd invokes the real command through the CLI entrypoint inside a temp
// workspace and returns exit code, stdout and stderr.
func runCmd(t *testing.T, ws string, argv ...string) (int, string, string) {
	t.Helper()
	t.Chdir(ws)
	var out, errb bytes.Buffer
	rc := RunWith(argv, nil, &out, &errb, nil)
	return rc, out.String(), errb.String()
}

func newWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit", "checkpoints"), 0o755); err != nil {
		t.Fatal(err)
	}
	return ws
}

const goodPayload = `{"schema_version":1,"agent":"ship","session_id":"s1","phase":"build","resume_hint":"Resume at 172.005-T.","context":{"shipment_id":"180-S"}}`

func TestCreateCommandBlockingOutcomeExitsNonZeroAndWritesNothing(t *testing.T) {
	for name, doc := range map[string]string{
		"missing hint": `{"schema_version":1,"agent":"ship","session_id":"s1","phase":"build"}`,
		"empty hint":   `{"schema_version":1,"agent":"ship","session_id":"s1","phase":"build","resume_hint":""}`,
		"blank hint":   `{"schema_version":1,"agent":"ship","session_id":"s1","phase":"build","resume_hint":"   "}`,
		"malformed":    `{"schema_version":1`,
		"no schema":    `{"agent":"ship","session_id":"s1","phase":"build","resume_hint":"h"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var f fakeRunner
			f.install(t)
			rc, _, errs := runCmd(t, newWorkspace(t), "checkpoint", "create", "--state-dump-json", doc)
			if rc == 0 {
				t.Fatal("blocking outcome must exit non-zero")
			}
			if len(f.calls) != 0 {
				t.Fatalf("delegated create must never be reached, got %v", f.calls)
			}
			if !strings.Contains(errs, "CHECKPOINT_REFUSED") {
				t.Fatalf("stderr must carry CHECKPOINT_REFUSED, got %q", errs)
			}
		})
	}
}

func TestCreateCommandCleanOutcomePerformsOfficialCreateOnly(t *testing.T) {
	var f fakeRunner
	f.install(t)
	rc, out, errs := runCmd(t, newWorkspace(t), "checkpoint", "create", "--state-dump-json", goodPayload)
	if rc != 0 {
		t.Fatalf("clean payload must exit 0, rc=%d stderr=%q", rc, errs)
	}
	if len(f.calls) != 1 {
		t.Fatalf("exactly one delegated create expected, got %v", f.calls)
	}
	argv := f.calls[0]
	if len(argv) != 5 || argv[0] != "backlogit" || argv[1] != "checkpoint" || argv[2] != "create" || argv[3] != "--state-dump" {
		t.Fatalf("unexpected delegated argv %v", argv)
	}
	if !strings.Contains(out, "CHECKPOINT_RECORDED") {
		t.Fatalf("stdout must carry CHECKPOINT_RECORDED, got %q", out)
	}
}

func TestCreateCommandDelegateFailureIsRefusal(t *testing.T) {
	f := fakeRunner{exit: 1}
	f.install(t)
	rc, _, errs := runCmd(t, newWorkspace(t), "checkpoint", "create", "--state-dump-json", goodPayload)
	if rc == 0 || !strings.Contains(errs, "CHECKPOINT_REFUSED") {
		t.Fatalf("delegate failure must refuse, rc=%d stderr=%q", rc, errs)
	}
}
