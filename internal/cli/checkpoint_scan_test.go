package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/ops"
)

func scanWorkspace(t *testing.T, blocking bool) string {
	t.Helper()
	ws := newWorkspace(t)
	dir := ws + "/.backlogit/checkpoints/"
	writeFile(t, dir+"a.json", `{"schema_version":1,"status":"resolved","agent":"ship","session_id":"s","phase":"p","resume_hint":"h"}`)
	writeFile(t, dir+"b.json", `{"schema_version":1,"status":"shipped","agent":"ship","session_id":"s","phase":"p"}`)
	if blocking {
		writeFile(t, dir+"c.json", `{"schema_version":1,"status":"active","agent":"ship","session_id":"s","phase":"p"}`)
		writeFile(t, dir+"d.json", `{"schema_version":1,"stat`)
	}
	return ws
}

func TestScanCommandIsInvocableAndEmitsJSON(t *testing.T) {
	rc, out, errs := runCmd(t, scanWorkspace(t, false), "checkpoint", "scan", "--json")
	if rc != 0 {
		t.Fatalf("clean corpus must exit 0, rc=%d stderr=%q", rc, errs)
	}
	var rep checkpoint.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("stdout must be machine-readable JSON: %v\n%s", err, out)
	}
	if rep.Total != 2 || rep.Valid.Count != 1 || rep.Legacy.Count != 1 || rep.Legacy.Files[0] != "checkpoints/b.json" {
		t.Fatalf("unexpected report %+v", rep)
	}
}

func TestScanCommandBlockingSetIsDistinctExit(t *testing.T) {
	rc, out, _ := runCmd(t, scanWorkspace(t, true), "checkpoint", "scan", "--json")
	if rc != checkpoint.ScanExitBlocking {
		t.Fatalf("blocking set must exit %d, got %d", checkpoint.ScanExitBlocking, rc)
	}
	var rep checkpoint.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	toks := map[checkpoint.Token]bool{}
	for _, r := range rep.Records {
		toks[r.Token] = true
	}
	if !toks[checkpoint.TokenActiveHintless] || !toks[checkpoint.TokenRecordMalformed] || rep.Blocking.Count != 2 {
		t.Fatalf("both blocking branches must be surfaced: %+v", rep)
	}
}

func TestScanOriginUnreachableFromEitherFrontEnd(t *testing.T) {
	ws := scanWorkspace(t, false)
	if rc, _, _ := runCmd(t, ws, "checkpoint", "scan", "--json", "--origin", "harness"); rc != 2 {
		t.Fatalf("--origin must be an unknown option (2), got %d", rc)
	}
	reg := ops.NewRegistry()
	if err := reg.Register(checkpoint.ScanSpec()); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Invoke(context.Background(), "checkpoint", "scan", map[string]any{"origin": "harness"}); err == nil {
		t.Fatal("MCP operation must reject an origin parameter")
	}
}

// TestScanCLIMCPParity: identical structured tokens and identical JSON over one corpus.
func TestScanCLIMCPParity(t *testing.T) {
	ws := scanWorkspace(t, true)
	_, cliOut, _ := runCmd(t, ws, "checkpoint", "scan", "--json")
	var cliRep map[string]any
	if err := json.Unmarshal([]byte(cliOut), &cliRep); err != nil {
		t.Fatal(err)
	}

	reg := ops.NewRegistry()
	if err := reg.Register(checkpoint.ScanSpec()); err != nil {
		t.Fatal(err)
	}
	frame := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"checkpoint_scan","arguments":{}}}` + "\n"
	var mcpOut, mcpErr bytes.Buffer
	if rc := ops.ServeMCP(context.Background(), reg, strings.NewReader(frame), &mcpOut, &mcpErr, ""); rc != 0 {
		t.Fatalf("mcp rc=%d %s", rc, mcpErr.String())
	}
	var resp struct {
		Result struct {
			StructuredContent ops.OperationResult `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(mcpOut.Bytes(), &resp); err != nil {
		t.Fatalf("%v: %s", err, mcpOut.String())
	}
	if !reflect.DeepEqual(cliRep, map[string]any(resp.Result.StructuredContent.Data)) {
		t.Fatalf("CLI and MCP JSON diverge:\ncli=%v\nmcp=%v", cliRep, resp.Result.StructuredContent.Data)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestCurrentGitBranchResolution(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	t.Run("unborn branch reports its name", func(t *testing.T) {
		ws := t.TempDir()
		gitIn(t, ws, "init", "-b", "main")
		if got := currentGitBranch(ws); got != "main" {
			t.Fatalf("an unborn HEAD is not a detached HEAD: %q", got)
		}
	})
	t.Run("detached HEAD yields HEAD", func(t *testing.T) {
		ws := t.TempDir()
		gitIn(t, ws, "init", "-b", "main")
		gitIn(t, ws, "commit", "--allow-empty", "-m", "init")
		gitIn(t, ws, "checkout", "--detach")
		if got := currentGitBranch(ws); got != "HEAD" {
			t.Fatalf("detached HEAD must report HEAD, got %q", got)
		}
	})
	t.Run("tag sharing the branch name and U+00A0 are verbatim", func(t *testing.T) {
		ws := t.TempDir()
		gitIn(t, ws, "init", "-b", "main")
		gitIn(t, ws, "commit", "--allow-empty", "-m", "init")
		gitIn(t, ws, "tag", "feat/x\u00a0")
		gitIn(t, ws, "switch", "--create", "feat/x\u00a0")
		if got := currentGitBranch(ws); got != "feat/x\u00a0" {
			t.Fatalf("got %q", got)
		}
	})
}
