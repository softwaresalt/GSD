package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/toon"
)

func recoverTOONProjectionRED(t *testing.T, marker string) {
	t.Helper()
	value := recover()
	if value == nil {
		return
	}
	if fmt.Sprint(value) != marker {
		t.Fatalf("%s: unexpected production stub marker %q", marker, value)
	}
	t.Fatalf("%s", marker)
}

func assertAdaptiveCLIOutput(t *testing.T, stdout *bytes.Buffer) {
	t.Helper()
	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		t.Fatal("structured output is empty")
	}
	if _, err := toon.DecodeAdaptive(raw); err != nil {
		t.Fatalf("structured output is neither valid adaptive TOON nor JSON: %v\n%s", err, raw)
	}
}

func TestCLITOONFormatProjections_DAGReadiness(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_DAGReadiness"
	defer recoverTOONProjectionRED(t, marker)

	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"gate", "dag-readiness", "--workspace", t.TempDir(), "--format", "toon"}, strings.NewReader(""), &stdout, &stderr, nil)
	if rc != 0 {
		t.Fatalf("dag-readiness --format toon rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_PipelineTopology(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_PipelineTopology"
	defer recoverTOONProjectionRED(t, marker)

	for _, form := range [][]string{{"--format", "toon"}, {"--format=toon"}} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"gate", "pipeline-topology", "--workspace", t.TempDir()}, form...)
		rc := RunWith(args, strings.NewReader(""), &stdout, &stderr, nil)
		if rc != 0 && rc != 1 {
			t.Fatalf("pipeline-topology %v rc=%d stderr=%s", form, rc, stderr.String())
		}
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func TestCLITOONFormatProjections_PreReview(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_PreReview"
	defer recoverTOONProjectionRED(t, marker)

	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"gate", "pre-review", "--base", "HEAD", "--format=toon"}, strings.NewReader(""), &stdout, &stderr, nil)
	if rc != 0 {
		t.Fatalf("pre-review --format toon rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_TestGraph(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_TestGraph"
	defer recoverTOONProjectionRED(t, marker)

	workspace := t.TempDir()
	writeTestGraphFile(t, workspace, "go.mod", "module example.com/tooncli\n\ngo 1.24.0\n")
	writeTestGraphFile(t, workspace, filepath.Join("pkg", "core", "core.go"), "package core\n\nfunc Value() int { return 1 }\n")
	writeTestGraphFile(t, workspace, filepath.Join("pkg", "core", "core_test.go"), "package core\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) { if Value() != 1 { t.Fatal(\"bad\") } }\n")
	for _, subcommand := range [][]string{
		{"build", "--workspace", workspace, "--shipment", "red-S"},
		{"select", "--workspace", workspace, "--shipment", "red-S", "--files", "pkg/core/core.go"},
		{"run", "--workspace", workspace, "--shipment", "red-S", "--files", "pkg/core/core.go"},
	} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"test-graph"}, subcommand...)
		args = append(args, "--format", "toon")
		rc := RunWith(args, strings.NewReader(""), &stdout, &stderr, nil)
		if rc != 0 {
			t.Fatalf("test-graph %s rc=%d stderr=%s", subcommand[0], rc, stderr.String())
		}
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func writeTestGraphFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCLITOONFormatProjections_HarnessResolve(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_HarnessResolve"
	defer recoverTOONProjectionRED(t, marker)

	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"harness", "resolve", "--workspace", ".", "--shipment", "248-S", "--format", "toon"}, strings.NewReader(""), &stdout, &stderr, nil)
	if rc != 0 && rc != 1 && rc != 2 {
		t.Fatalf("harness resolve rc=%d stderr=%s", rc, stderr.String())
	}
	if stdout.Len() != 0 {
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func TestCLITOONFormatProjections_RoutingResolve(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_RoutingResolve"
	defer recoverTOONProjectionRED(t, marker)

	var stdout, stderr bytes.Buffer
	workspace := filepath.Clean(filepath.Join("..", ".."))
	rc := RunWith([]string{"routing", "resolve", "--workspace", workspace, "--site", "stage", "--format=toon"}, strings.NewReader(""), &stdout, &stderr, nil)
	if rc != 0 && rc != 1 {
		t.Fatalf("routing resolve rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_CheckpointScan(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_CheckpointScan"
	defer recoverTOONProjectionRED(t, marker)

	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"checkpoint", "scan", "--format", "toon"}, strings.NewReader(""), &stdout, &stderr, nil)
	if rc != 0 && rc != 1 && rc != 3 {
		t.Fatalf("checkpoint scan rc=%d stderr=%s", rc, stderr.String())
	}
	if stdout.Len() != 0 {
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func TestCLITOONFormatProjections_CheckpointForwarding(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_CheckpointForwarding"

	for _, tc := range []struct {
		name string
		args []string
		rc   int
	}{
		{"bogus-precedes-help", []string{"checkpoint", "scan", "--format", "toon", "--bogus", "--help"}, 2},
		{"origin-is-not-a-parameter", []string{"checkpoint", "scan", "--format=toon", "--origin", "x"}, 2},
		{"help", []string{"checkpoint", "scan", "--format", "toon", "--help"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer recoverTOONProjectionRED(t, marker)
			var stdout, stderr bytes.Buffer
			rc := RunWith(tc.args, strings.NewReader(""), &stdout, &stderr, nil)
			if rc != tc.rc {
				t.Fatalf("rc=%d want=%d stdout=%s stderr=%s", rc, tc.rc, stdout.String(), stderr.String())
			}
			if tc.name == "help" && !strings.Contains(stdout.String(), "gsd checkpoint") {
				t.Fatal("--help output was not preserved")
			}
		})
	}
}

func TestCLITOONFormatProjections_OpList(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_OpList"
	defer recoverTOONProjectionRED(t, marker)

	reg := ops.NewRegistry()
	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"op", "list", "--format", "toon"}, strings.NewReader(""), &stdout, &stderr, reg)
	if rc != 0 {
		t.Fatalf("op list rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_OpAllowlist(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_OpAllowlist"
	defer recoverTOONProjectionRED(t, marker)

	reg := ops.NewRegistry()
	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"op", "allowlist", "--format=toon"}, strings.NewReader(""), &stdout, &stderr, reg)
	if rc != 0 {
		t.Fatalf("op allowlist rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_OpRun(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_OpRun"
	defer recoverTOONProjectionRED(t, marker)

	reg := ops.NewRegistry()
	if err := reg.Register(ops.OperationSpec{
		Namespace: "example",
		Name:      "echo",
		Params: []ops.ParamSpec{{
			Name: "title", Type: ops.ParamString, Required: true,
		}},
		Handler: func(_ context.Context, params map[string]any) (ops.OperationResult, error) {
			return ops.OperationResult{Outcome: "OK", Data: map[string]any{"title": params["title"]}, OK: true}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"op", "run", "example", "echo", "--format", "toon", "--title", "help"}, strings.NewReader(""), &stdout, &stderr, reg)
	if rc != 0 {
		t.Fatalf("op run rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_OutputFormatValidation(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_OutputFormatValidation"
	defer recoverTOONProjectionRED(t, marker)

	for _, args := range [][]string{
		{"--format"},
		{"--format", "--json"},
		{"--format", "toon", "--format", "json"},
		{"--format=xml"},
		{"--json", "--format", "toon"},
	} {
		var stdout, stderr bytes.Buffer
		rc := runWithOutputFormat(marker, args, &stdout, &stderr, func(_ []string, _, _ io.Writer) int { return 0 })
		if rc != 2 {
			t.Fatalf("args=%q rc=%d want=2", args, rc)
		}
	}
}

func TestCLITOONFormatProjections_ProjectionFailurePreservesPayloadAndStatus(t *testing.T) {
	payload := []byte(`{"stdout":"` + strings.Repeat("x", toon.DefaultMaxInputBytes) + `"}`)
	var stdout, stderr bytes.Buffer
	const wantRC = 7

	rc := runWithOutputFormat(
		"copilot:projection-failure",
		[]string{"--format", "toon"},
		&stdout,
		&stderr,
		func(_ []string, out, _ io.Writer) int {
			_, _ = out.Write(payload)
			return wantRC
		},
	)
	if rc != wantRC {
		t.Fatalf("projection failure rc=%d, want original rc=%d", rc, wantRC)
	}
	if !bytes.Equal(stdout.Bytes(), payload) {
		t.Fatalf("projection failure changed captured payload: got %d bytes, want %d", stdout.Len(), len(payload))
	}
}

func TestCLITOONFormatProjections_JSONPreservation(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_JSONPreservation"
	defer recoverTOONProjectionRED(t, marker)

	workspace := t.TempDir()
	var jsonOut, jsonErr, formatOut, formatErr bytes.Buffer
	rcJSON := RunWith([]string{"gate", "dag-readiness", "--workspace", workspace, "--json"}, strings.NewReader(""), &jsonOut, &jsonErr, nil)
	rcFormat := RunWith([]string{"gate", "dag-readiness", "--workspace", workspace, "--format", "json"}, strings.NewReader(""), &formatOut, &formatErr, nil)
	if rcJSON != rcFormat || jsonOut.String() != formatOut.String() || jsonErr.String() != formatErr.String() {
		t.Fatalf("format=json changed the --json contract: rc %d/%d out %q/%q err %q/%q",
			rcJSON, rcFormat, jsonOut.String(), formatOut.String(), jsonErr.String(), formatErr.String())
	}
}

func TestCLITOONFormatProjections_MCPDefaultFormat(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_MCPDefaultFormat"
	defer recoverTOONProjectionRED(t, marker)

	t.Setenv("GSD_MCP_DEFAULT_FORMAT", "toon")
	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"mcp", "--default-format", "json"}, strings.NewReader(""), &stdout, &stderr, ops.NewRegistry())
	if rc != 0 {
		t.Fatalf("explicit --default-format json should override the environment: rc=%d stderr=%s", rc, stderr.String())
	}
}

func TestCLITOONFormatProjections_MCPDefaultFormatEnvironment(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_MCPDefaultFormatEnvironment"
	defer recoverTOONProjectionRED(t, marker)

	t.Setenv("GSD_MCP_DEFAULT_FORMAT", "toon")
	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"mcp"}, strings.NewReader(""), &stdout, &stderr, ops.NewRegistry())
	if rc != 0 {
		t.Fatalf("GSD_MCP_DEFAULT_FORMAT=toon rc=%d stderr=%s", rc, stderr.String())
	}
}

func TestCLITOONFormatProjections_MCPWriter(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_MCPWriter"
	defer recoverTOONProjectionRED(t, marker)

	frame := []byte(`{"jsonrpc":"2.0","id":"request-7","result":{"content":[{"type":"text","text":"{\"outcome\":\"OK\",\"items\":[{\"id\":\"a\",\"value\":1}]}"}],"structuredContent":{"outcome":"OK","items":[{"id":"a","value":1}]},"isError":false}}` + "\n")
	dst := &mcpClosingBuffer{}
	writer := &mcpTOONTextWriter{Writer: dst, marker: marker}
	n, err := writer.Write(frame)
	if err != nil || n != len(frame) {
		t.Fatalf("Write=(%d,%v) want=(%d,nil)", n, err, len(frame))
	}
	var got map[string]any
	if err := json.Unmarshal(dst.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["id"] != "request-7" {
		t.Fatalf("id changed: %#v", got["id"])
	}
	result := got["result"].(map[string]any)
	content := result["content"].([]any)[0].(map[string]any)
	if _, err := toon.DecodeAdaptive([]byte(content["text"].(string))); err != nil {
		t.Fatalf("content text is not adaptive output: %v", err)
	}
	originalStructured := map[string]any{"outcome": "OK", "items": []any{map[string]any{"id": "a", "value": float64(1)}}}
	if !reflect.DeepEqual(result["structuredContent"], originalStructured) {
		t.Fatalf("structuredContent changed: %#v", result["structuredContent"])
	}

	for _, unchanged := range []string{
		`{"jsonrpc":"2.0","id":9,"method":"notifications/tools/list_changed"}`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32601,"message":"NOT CALLABLE"}}`,
	} {
		dst.Reset()
		if _, err := writer.Write(append([]byte(unchanged), '\n')); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(dst.String()) != unchanged {
			t.Fatalf("non-tools/call frame changed: %s", dst.String())
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if !dst.closed {
		t.Fatal("MCP writer did not preserve io.Closer")
	}
}

type mcpClosingBuffer struct {
	bytes.Buffer
	closed bool
}

func (b *mcpClosingBuffer) Close() error {
	b.closed = true
	return nil
}

func TestCLITOONFormatProjections_FormatTOONStdin(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_FormatTOONStdin"
	defer recoverTOONProjectionRED(t, marker)

	input := "{\"kind\":\"one\",\"items\":[{\"id\":\"a\",\"n\":1}]}\n{\"kind\":\"two\",\"items\":[{\"id\":\"b\",\"n\":2}]}\n"
	var stdout, stderr bytes.Buffer
	rc := runFormatWithMarker(marker, []string{"toon", "--workspace", t.TempDir()}, strings.NewReader(input), &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("format stdin rc=%d stderr=%s", rc, stderr.String())
	}
	assertAdaptiveCLIOutput(t, &stdout)
}

func TestCLITOONFormatProjections_FormatTOONFile(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_FormatTOONFile"
	defer recoverTOONProjectionRED(t, marker)

	workspace := t.TempDir()
	path := filepath.Join(workspace, "input.jsonl")
	if err := os.WriteFile(path, []byte("{\"id\":\"a\"}\n{\"id\":\"b\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, inputArgs := range [][]string{{"--input", "input.jsonl"}, {"input.jsonl"}} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"toon", "--workspace", workspace}, inputArgs...)
		rc := runFormatWithMarker(marker, args, strings.NewReader("ignored"), &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("format file %v rc=%d stderr=%s", inputArgs, rc, stderr.String())
		}
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func TestCLITOONFormatProjections_FormatTOONWorkspaceAlias(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_FormatTOONWorkspaceAlias"
	defer recoverTOONProjectionRED(t, marker)

	workspace := t.TempDir()
	path := filepath.Join(workspace, "input.json")
	if err := os.WriteFile(path, []byte("{\"id\":\"a\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, workspaceArgs := range [][]string{
		{"--workspace", workspace},
		{"--workspace=" + workspace},
		{"-w", workspace},
		{"-w=" + workspace},
	} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"toon"}, workspaceArgs...)
		args = append(args, "--input", "input.json")
		rc := runFormatWithMarker(marker, args, strings.NewReader("ignored"), &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("workspace args %v rc=%d stderr=%s", workspaceArgs, rc, stderr.String())
		}
		assertAdaptiveCLIOutput(t, &stdout)
	}
}

func TestCLITOONFormatProjections_FormatTOONBounds(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_FormatTOONBounds"
	defer recoverTOONProjectionRED(t, marker)

	oversized := strings.NewReader(strings.Repeat(" ", MaxFormatInputBytes+1))
	var stdout, stderr bytes.Buffer
	rc := runFormatWithMarker(marker, []string{"toon"}, oversized, &stdout, &stderr)
	if rc != 1 {
		t.Fatalf("oversized stdin rc=%d want=1 stderr=%s", rc, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("oversized stdin emitted partial output: %q", stdout.String())
	}
}

func TestCLITOONFormatProjections_FormatTOONContainment(t *testing.T) {
	const marker = "241.002-T:TestCLITOONFormatProjections_FormatTOONContainment"
	defer recoverTOONProjectionRED(t, marker)

	workspace := t.TempDir()
	for _, tc := range []string{
		"bad\x00root",
		`\\server\share`,
		`\\?\C:\repo`,
		`C:relative`,
	} {
		var stdout, stderr bytes.Buffer
		rc := runFormatWithMarker(marker, []string{"toon", "--workspace", tc}, strings.NewReader("{}"), &stdout, &stderr)
		if rc != 2 {
			t.Fatalf("workspace %q rc=%d want=2 stderr=%s", tc, rc, stderr.String())
		}
	}
	for _, args := range [][]string{
		{"toon", "--workspace", workspace, "--input", "x.json", "y.json"},
		{"toon", "--workspace", workspace, "--bogus"},
		{"toon", "--workspace", workspace, "--input", "../outside.json"},
	} {
		var stdout, stderr bytes.Buffer
		rc := runFormatWithMarker(marker, args, strings.NewReader("{}"), &stdout, &stderr)
		if rc != 2 && rc != 1 {
			t.Fatalf("args=%q rc=%d want=1 or 2 stderr=%s", args, rc, stderr.String())
		}
	}
	target := filepath.Join(workspace, "target.json")
	link := filepath.Join(workspace, "link.json")
	if err := os.WriteFile(target, []byte("{}\n"), 0o600); err == nil {
		if err := os.Symlink(target, link); err == nil {
			var stdout, stderr bytes.Buffer
			rc := runFormatWithMarker(marker, []string{"toon", "--workspace", workspace, "--input", "link.json"}, strings.NewReader(""), &stdout, &stderr)
			if rc != 1 && rc != 2 {
				t.Fatalf("symlink input rc=%d want=1 or 2 stderr=%s", rc, stderr.String())
			}
		}
	}
}

func TestCLIOpFormatParameterRemainsOperationOwned(t *testing.T) {
	reg := ops.NewRegistry()
	if err := reg.Register(ops.OperationSpec{
		Namespace: "example",
		Name:      "owned",
		Params: []ops.ParamSpec{{
			Name: "format", Type: ops.ParamString, Required: true,
		}},
		Handler: func(_ context.Context, params map[string]any) (ops.OperationResult, error) {
			return ops.OperationResult{Outcome: "OK", Message: fmt.Sprint(params["format"]), OK: true}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	rc := RunWith([]string{"op", "example", "owned", "--format", "plain"}, strings.NewReader(""), &stdout, &stderr, reg)
	if rc != 0 || strings.TrimSpace(stdout.String()) != "OK: plain" {
		t.Fatalf("operation-owned --format changed: rc=%d out=%q err=%q", rc, stdout.String(), stderr.String())
	}
}
