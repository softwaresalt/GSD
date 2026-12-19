package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func TestScanCommandStrictArchiveParityAndAlwaysBlockingModes(t *testing.T) {
	ws := scanWorkspace(t, false)
	writeFile(t, ws+"/.backlogit/archive/checkpoints/old.json",
		`{"schema_version":1,"status":"active","resume_hint":"historical"}`)

	rc, out, errs := runCmd(t, ws, "checkpoint", "scan", "--json")
	if rc != 0 {
		t.Fatalf("default archive mode must remain non-blocking, rc=%d stderr=%q", rc, errs)
	}
	var defaultRep checkpoint.Report
	if err := json.Unmarshal([]byte(out), &defaultRep); err != nil {
		t.Fatal(err)
	}
	if defaultRep.ArchivedUnresolved.Count != 1 {
		t.Fatalf("default report missing archived unresolved evidence: %+v", defaultRep)
	}

	rc, out, errs = runCmd(t, ws, "checkpoint", "scan", "--strict-archive", "--json")
	if rc != checkpoint.ScanExitBlocking {
		t.Fatalf("strict archive mode must exit %d, got %d stderr=%q", checkpoint.ScanExitBlocking, rc, errs)
	}
	var strictRep checkpoint.Report
	if err := json.Unmarshal([]byte(out), &strictRep); err != nil {
		t.Fatal(err)
	}
	if strictRep.Blocking.Count != 1 {
		t.Fatalf("strict report missing archive blocking record: %+v", strictRep)
	}

	reg := ops.NewRegistry()
	if err := reg.Register(checkpoint.ScanSpec()); err != nil {
		t.Fatal(err)
	}
	frame := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"checkpoint_scan","arguments":{"strict_archive":true}}}` + "\n"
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
		t.Fatal(err)
	}
	mcpData, err := json.Marshal(resp.Result.StructuredContent.Data)
	if err != nil {
		t.Fatal(err)
	}
	var mcpRep checkpoint.Report
	if err := json.Unmarshal(mcpData, &mcpRep); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(strictRep, mcpRep) {
		t.Fatalf("CLI/MCP strict_archive reports differ:\ncli=%+v\nmcp=%+v", strictRep, mcpRep)
	}

	writeFile(t, ws+"/.backlogit/checkpoints/blocking.json",
		`{"schema_version":1,"status":"active","agent":"ship","session_id":"s","phase":"p"}`)
	if rc, _, _ := runCmd(t, ws, "checkpoint", "scan", "--json"); rc != checkpoint.ScanExitBlocking {
		t.Fatalf("live blocking must always exit %d, got %d", checkpoint.ScanExitBlocking, rc)
	}

	t.Run("R15 amendment tamper blocks every mode", func(t *testing.T) {
		ws := newWorkspace(t)
		targetPath := "archive/checkpoints/terminal.json"
		targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
		writeFile(t, targetAbs, `{"schema_version":1,"status":"resolved","resume_hint":"original"}`+"\n")
		applied := checkpoint.Amend(context.Background(), ws, checkpoint.AmendRequest{
			TargetPath: targetPath,
			Overlay:    checkpoint.AmendmentOverlay{Status: "resolved", ResumeHint: "amended"},
			Actor:      "ship", Reason: "reviewed", Assumptions: []string{"authoritative"},
			AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
		})
		if !applied.OK {
			t.Fatalf("create amendment: %s", applied.Message)
		}
		writeFile(t, targetAbs, `{"schema_version":1,"status":"resolved","resume_hint":"tampered"}`+"\n")
		for _, mode := range [][]string{{"--json"}, {"--strict-archive", "--json"}} {
			rc, _, _ := runCmd(t, ws, append([]string{"checkpoint", "scan"}, mode...)...)
			if rc != checkpoint.ScanExitBlocking {
				t.Fatalf("R15 tamper mode %v exit=%d, want %d", mode, rc, checkpoint.ScanExitBlocking)
			}
		}
	})
}

func TestCheckpointAmendLifecycleAndIntegrityCLI(t *testing.T) {
	ws := newWorkspace(t)
	targetPath := "archive/checkpoints/old/session.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	target := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"original"}` + "\n")
	if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetAbs, target, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"checkpoint", "amend", "--target", targetPath, "--status", "resolved",
		"--actor", "ship", "--reason", "recover terminal evidence",
		"--assumption", "target is authoritative", "--note", "reviewed",
	}

	if rc, out, errs := runCmd(t, ws, append(args, "--preview", "--json")...); rc != 0 || !strings.Contains(out, checkpoint.OutcomeAmendPreviewed) {
		t.Fatalf("preview failed: rc=%d stdout=%q stderr=%q", rc, out, errs)
	}
	amendment := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "old", "session.json.amendment.json")
	if _, err := os.Stat(amendment); !os.IsNotExist(err) {
		t.Fatalf("preview wrote amendment: %v", err)
	}

	if rc, out, errs := runCmd(t, ws, append(args, "--apply", "--json")...); rc != 0 || !strings.Contains(out, checkpoint.OutcomeAmendApplied) {
		t.Fatalf("apply failed: rc=%d stdout=%q stderr=%q", rc, out, errs)
	}
	applied, err := os.ReadFile(amendment)
	if err != nil {
		t.Fatal(err)
	}
	targetAfter, err := os.ReadFile(targetAbs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(target, targetAfter) {
		t.Fatal("amend changed archived checkpoint bytes")
	}

	if rc, out, errs := runCmd(t, ws, append(args, "--apply", "--json")...); rc != 0 || !strings.Contains(out, checkpoint.OutcomeAmendNoop) {
		t.Fatalf("idempotent apply failed: rc=%d stdout=%q stderr=%q", rc, out, errs)
	}

	supersede := append([]string{}, args...)
	for i, arg := range supersede {
		if arg == "recover terminal evidence" {
			supersede[i] = "corrected terminal interpretation"
		}
	}
	supersede = append(supersede, "--apply", "--supersede", "--assumption", "operator confirmed correction", "--json")
	if rc, out, errs := runCmd(t, ws, supersede...); rc != 0 || !strings.Contains(out, checkpoint.OutcomeAmendApplied) {
		t.Fatalf("supersede failed: rc=%d stdout=%q stderr=%q", rc, out, errs)
	}
	replacement, err := os.ReadFile(amendment)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(applied, replacement) {
		t.Fatal("supersede did not replace amendment")
	}
}

func TestCheckpointMCPAllowlistBijectionRemainsCLIOnlyForAmend(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Tools []string `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.MCPServers["gsd"].Tools, ops.DefaultRegistry().ProjectionAllowlist(); !reflect.DeepEqual(got, want) {
		t.Fatalf(".mcp.json tools=%v registry=%v", got, want)
	}
	if checkpoint.AmendSpec().MCP {
		t.Fatal("checkpoint amend must not enter the MCP projection")
	}
	for _, tool := range cfg.MCPServers["gsd"].Tools {
		if tool == "checkpoint_amend" {
			t.Fatal(".mcp.json must not expose checkpoint amend")
		}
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
