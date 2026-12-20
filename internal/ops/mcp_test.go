package ops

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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

func mcpRegistry(t *testing.T) *Registry {
	t.Helper()
	r := NewRegistry()
	echo := func(_ context.Context, p map[string]any) (OperationResult, error) {
		return OperationResult{Outcome: "SLUG", OK: true, Data: p}, nil
	}
	refuse := func(context.Context, map[string]any) (OperationResult, error) {
		return OperationResult{Outcome: "REFUSED", OK: false, Code: "NO", Message: "refused"}, nil
	}
	for _, s := range []OperationSpec{
		{Namespace: "spike", Name: "slug", Description: "slugify", MCP: true, Handler: echo, Params: []ParamSpec{
			{Name: "title", Type: ParamString, Required: true, Description: "the title"},
			{Name: "max_len", Type: ParamInt, Description: "limit"},
		}},
		{Namespace: "spike", Name: "refuse", Description: "always refuses", MCP: true, Handler: refuse},
		{Namespace: "spike", Name: "unlisted", Description: "cli only", Handler: echo},
	} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

type rpcResp struct {
	ID     json.RawMessage `json:"id"`
	Result map[string]any  `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func serve(t *testing.T, reg *Registry, allow string, lines ...string) (int, []rpcResp, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	rc := ServeMCP(context.Background(), reg, strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, &errOut, allow)
	var resps []rpcResp
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var r rpcResp
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("response is not one JSON object per line: %q: %v", l, err)
		}
		resps = append(resps, r)
	}
	return rc, resps, errOut.String()
}

func TestMCPPingReturnsEmptyResult(t *testing.T) {
	rc, resps, _ := serve(t, mcpRegistry(t), "", `{"jsonrpc":"2.0","id":"p1","method":"ping"}`)
	if rc != 0 || len(resps) != 1 || resps[0].Error != nil || resps[0].Result == nil || len(resps[0].Result) != 0 || string(resps[0].ID) != `"p1"` {
		t.Fatalf("rc=%d resps=%+v", rc, resps)
	}
}

func TestMCPInitializeAndNotification(t *testing.T) {
	rc, resps, _ := serve(t, mcpRegistry(t), "",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
	)
	if rc != 0 || len(resps) != 1 {
		t.Fatalf("rc=%d responses=%d (notification must not be answered)", rc, len(resps))
	}
	res := resps[0].Result
	if res["protocolVersion"] != "2024-11-05" {
		t.Fatalf("result=%v", res)
	}
	if info, _ := res["serverInfo"].(map[string]any); info["name"] != "gsd" || info["version"] != "1.0.0" {
		t.Fatalf("serverInfo=%v", res["serverInfo"])
	}
	if caps, _ := res["capabilities"].(map[string]any); caps["tools"] == nil {
		t.Fatalf("capabilities=%v", res["capabilities"])
	}
}

func TestMCPToolsListOnlyProjected(t *testing.T) {
	_, resps, _ := serve(t, mcpRegistry(t), "", `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	if string(resps[0].ID) != `"a"` {
		t.Fatalf("id not echoed: %s", resps[0].ID)
	}
	tools, _ := resps[0].Result["tools"].([]any)
	var names []string
	for _, tl := range tools {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if want := []string{"spike_refuse", "spike_slug"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("tools=%v want %v", names, want)
	}
	slug := tools[1].(map[string]any)
	if slug["description"] != "slugify" {
		t.Fatalf("description=%v", slug["description"])
	}
	schema := slug["inputSchema"].(map[string]any)
	props := schema["properties"].(map[string]any)
	if schema["type"] != "object" || len(props) != 2 || props["max_len"].(map[string]any)["type"] != "integer" ||
		props["title"].(map[string]any)["description"] != "the title" {
		t.Fatalf("schema=%v", schema)
	}
	if !reflect.DeepEqual(schema["required"], []any{"title"}) {
		t.Fatalf("required=%v", schema["required"])
	}
	// No-param tool still has an empty (non-null) required list.
	if r := tools[0].(map[string]any)["inputSchema"].(map[string]any)["required"]; !reflect.DeepEqual(r, []any{}) {
		t.Fatalf("empty required=%#v", r)
	}
}

func TestMCPToolsListEmptyRegistry(t *testing.T) {
	_, resps, _ := serve(t, NewRegistry(), "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if tools, ok := resps[0].Result["tools"].([]any); !ok || len(tools) != 0 {
		t.Fatalf("tools=%#v want []", resps[0].Result["tools"])
	}
}

func TestMCPToolsCall(t *testing.T) {
	_, resps, _ := serve(t, mcpRegistry(t), "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_slug","arguments":{"title":"Hi","max_len":15}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"spike_refuse"}}`,
	)
	ok := resps[0].Result
	if ok["isError"] != false {
		t.Fatalf("isError=%v", ok["isError"])
	}
	sc := ok["structuredContent"].(map[string]any)
	if sc["outcome"] != "SLUG" || sc["ok"] != true || sc["data"].(map[string]any)["max_len"] != float64(15) {
		t.Fatalf("structuredContent=%v", sc)
	}
	content := ok["content"].([]any)[0].(map[string]any)
	if content["type"] != "text" || !strings.Contains(content["text"].(string), `"outcome":"SLUG"`) {
		t.Fatalf("content=%v", content)
	}
	if resps[1].Result["isError"] != true || resps[1].Error != nil {
		t.Fatalf("refusal must be a tool error result: %+v", resps[1])
	}
}

func TestMCPFailClosedNotCallable(t *testing.T) {
	_, resps, _ := serve(t, mcpRegistry(t), "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_unlisted","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"spike_nonexistent"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"*"}}`,
	)
	for i, name := range []string{"spike_unlisted", "spike_nonexistent", "*"} {
		e := resps[i].Error
		if e == nil || e.Code != -32601 || e.Message != "NOT CALLABLE: "+name {
			t.Fatalf("%s: %+v", name, resps[i])
		}
	}
}

func TestMCPInvalidParams(t *testing.T) {
	_, resps, _ := serve(t, mcpRegistry(t), "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_slug","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"spike_slug","arguments":{"title":"x","bogus":1}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"spike_slug","arguments":{"title":"x","max_len":1.5}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"spike_slug","arguments":[1]}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call"}`,
	)
	for i, r := range resps {
		if r.Error == nil || r.Error.Code != -32602 {
			t.Errorf("case %d: %+v", i+1, r)
		}
	}
}

func TestMCPProtocolErrors(t *testing.T) {
	_, resps, _ := serve(t, mcpRegistry(t), "",
		`{not json`,
		`{"jsonrpc":"2.0","id":7,"method":"nope/nope"}`,
		`{"jsonrpc":"1.0","id":8,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":9}`,
		`[{"jsonrpc":"2.0","id":10,"method":"tools/list"}]`,
		`{"jsonrpc":"2.0","id":{"x":1},"method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"nope/notification"}`,
	)
	wantCodes := []int{-32700, -32601, -32600, -32600, -32600, -32600}
	if len(resps) != len(wantCodes) {
		t.Fatalf("got %d responses, want %d (unknown notification must be silent)", len(resps), len(wantCodes))
	}
	for i, c := range wantCodes {
		if resps[i].Error == nil || resps[i].Error.Code != c {
			t.Errorf("case %d: %+v want %d", i, resps[i].Error, c)
		}
	}
	if string(resps[0].ID) != "null" {
		t.Errorf("parse error id=%s want null", resps[0].ID)
	}
	if resps[1].Error.Message != "Method not found: nope/nope" {
		t.Errorf("message=%q", resps[1].Error.Message)
	}
}

func TestMCPStartupRejectsWildcardAndUnprojectedOverrides(t *testing.T) {
	cases := map[string]string{
		"*":                            "wildcard tool authority rejected",
		" * ":                          "wildcard tool authority rejected",
		"spike_slug,*":                 "wildcard tool authority rejected",
		"spike_unlisted":               "unprojected tool authority rejected: spike_unlisted",
		"spike_slug,spike_nonexistent": "unprojected tool authority rejected: spike_nonexistent",
	}
	for allow, want := range cases {
		rc, resps, errOut := serve(t, mcpRegistry(t), allow, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		if rc != 2 || len(resps) != 0 || strings.TrimSpace(errOut) != want {
			t.Errorf("allow=%q: rc=%d resps=%d stderr=%q", allow, rc, len(resps), errOut)
		}
	}
	for _, ok := range []string{"", "  ", "spike_slug", "spike_slug, spike_refuse"} {
		if rc, _, errOut := serve(t, mcpRegistry(t), ok, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); rc != 0 {
			t.Errorf("allow=%q rejected: rc=%d %s", ok, rc, errOut)
		}
	}
}

func TestMCPEmptyAllowlistRefusesEverything(t *testing.T) {
	rc, resps, _ := serve(t, NewRegistry(), "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_slug"}}`)
	if rc != 0 || resps[0].Error == nil || resps[0].Error.Code != -32601 {
		t.Fatalf("rc=%d %+v", rc, resps)
	}
}

func TestServeMCPContextCancellationAndActiveHandler(t *testing.T) {
	// 1. Idle pipe cancellation unblocks io.Closer reader and returns context_canceled_idle quickly.
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	ctxIdle, cancelIdle := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancelIdle()
	}()
	var outIdle, errIdle bytes.Buffer
	t0 := time.Now()
	resIdle := ServeMCPWithOptions(ctxIdle, mcpRegistry(t), pr, &outIdle, &errIdle, "", MCPServerOptions{})
	if resIdle.ShutdownOutcome != "context_canceled_idle" {
		t.Fatalf("expected context_canceled_idle, got %q (exit=%d)", resIdle.ShutdownOutcome, resIdle.ExitCode)
	}
	if time.Since(t0) > 500*time.Millisecond {
		t.Fatalf("idle cancellation took too long: %v", time.Since(t0))
	}

	// 2. Active-handler cancellation awaits the in-flight handler, does not dispatch subsequent queued frames,
	// and reports context_canceled_in_flight.
	reg := NewRegistry()
	started := make(chan struct{})
	var calls int32
	slowHandler := func(hctx context.Context, _ map[string]any) (OperationResult, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(started)
			<-hctx.Done()
			time.Sleep(20 * time.Millisecond)
		}
		return OperationResult{Outcome: "SLOW_DONE", OK: true}, nil
	}
	if err := reg.Register(OperationSpec{Namespace: "spike", Name: "slow", Description: "slow op", MCP: true, Handler: slowHandler}); err != nil {
		t.Fatal(err)
	}

	pr2, pw2 := io.Pipe()
	ctxInFlight, cancelInFlight := context.WithCancel(context.Background())
	go func() {
		_, _ = pw2.Write([]byte(
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_slow"}}` + "\n" +
				`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"spike_slow"}}` + "\n",
		))
		<-started
		cancelInFlight()
	}()
	var outInFlight, errInFlight bytes.Buffer
	var starts, completes int32
	resInFlight := ServeMCPWithOptions(ctxInFlight, reg, pr2, &outInFlight, &errInFlight, "", MCPServerOptions{
		OnFrameStart:    func() { atomic.AddInt32(&starts, 1) },
		OnFrameComplete: func() { atomic.AddInt32(&completes, 1) },
	})
	_ = pw2.Close()
	if resInFlight.ShutdownOutcome != "context_canceled_in_flight" {
		t.Fatalf("expected context_canceled_in_flight, got %q", resInFlight.ShutdownOutcome)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected exactly 1 handler call (second queued frame not dispatched), got %d", got)
	}
	if atomic.LoadInt32(&starts) != 1 || atomic.LoadInt32(&completes) != 1 {
		t.Fatalf("expected OnFrameStart=1 and OnFrameComplete=1, got %d/%d", starts, completes)
	}
	if !strings.Contains(outInFlight.String(), `"SLOW_DONE"`) {
		t.Fatalf("expected active handler response to be written before exit, got %q", outInFlight.String())
	}

	// 3. Non-draining stdout pipe: cancelling ctx while enc(resp) is blocked on out.Write closes out and returns context_canceled_in_flight.
	prIn3, pwIn3 := io.Pipe()
	prOut3, pwOut3 := io.Pipe()
	defer func() { _ = prIn3.Close() }()
	defer func() { _ = pwIn3.Close() }()
	defer func() { _ = prOut3.Close() }()
	ctxBlockedWrite, cancelBlockedWrite := context.WithCancel(context.Background())
	go func() {
		_, _ = pwIn3.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"))
		time.Sleep(30 * time.Millisecond)
		cancelBlockedWrite()
	}()
	tWrite0 := time.Now()
	var errBlocked bytes.Buffer
	resBlocked := ServeMCPWithOptions(ctxBlockedWrite, mcpRegistry(t), prIn3, pwOut3, &errBlocked, "", MCPServerOptions{})
	if resBlocked.ShutdownOutcome != "context_canceled_in_flight" {
		t.Fatalf("expected context_canceled_in_flight on blocked stdout write, got %q", resBlocked.ShutdownOutcome)
	}
	if time.Since(tWrite0) > 500*time.Millisecond {
		t.Fatalf("blocked stdout write cancellation took too long: %v", time.Since(tWrite0))
	}
}

func TestRecordProcessLifecycleConcurrencyRotationAndContainment(t *testing.T) {
	// 1. Non-GSD directory (no .gsd) is a clean no-op.
	emptyWS := t.TempDir()
	baseEv := ProcessLifecycleEvent{
		SchemaVersion:      LifecycleSchemaVersion,
		PID:                1234,
		ParentPID:          5678,
		Role:               "gsd_mcp",
		CanonicalWorkspace: emptyWS,
		BinaryPath:         "gsd",
		Version:            "1.0.0",
		TransportOwner:     "client_stdio",
		LaunchReason:       "mcp_serve",
		Attempt:            1,
		Event:              "start",
		ExitCode:           0,
		ShutdownOutcome:    "running",
		StartedAtUTC:       "2026-11-01T18:00:00Z",
	}
	if err := RecordProcessLifecycleEvent(emptyWS, baseEv); err != nil {
		t.Fatalf("expected clean no-op when .gsd absent, got %v", err)
	}

	// 2. Schema validation rejects bad schema_version or unknown event/outcome.
	badEv := baseEv
	badEv.SchemaVersion = "9.9.9"
	if err := ValidateProcessLifecycleEvent(badEv); err == nil {
		t.Fatal("expected error for invalid schema_version")
	}

	// 3. Concurrent appends across 1 MiB rotation threshold produce valid JSONL and rotated .1 file.
	ws := t.TempDir()
	gsdRuntime := filepath.Join(ws, ".gsd", "runtime")
	if err := os.MkdirAll(gsdRuntime, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(gsdRuntime, "process-lifecycle.jsonl")
	seed := bytes.Repeat([]byte(`{"schema_version":"1.0.0","pid":1,"event":"start","shutdown_outcome":"running"}`+"\n"), int(DefaultMaxLifecycleLogBytes)/80)
	if err := os.WriteFile(logPath, seed, 0o600); err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			ev := baseEv
			ev.CanonicalWorkspace = ws
			ev.PID = 1000 + id
			ev.Event = "exit"
			ev.ShutdownOutcome = "eof"
			ev.ExitedAtUTC = "2026-11-01T18:00:01Z"
			if err := RecordProcessLifecycleEvent(ws, ev); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent RecordProcessLifecycleEvent error: %v", err)
	}
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("expected rotated %s.1 to exist: %v", logPath, err)
	}
	for _, p := range []string{logPath, logPath + ".1"} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(line), &obj); err != nil {
				t.Fatalf("corrupted JSONL line in %s: %v", p, err)
			}
		}
	}

	// 4. Symlink / reparse point at process-lifecycle.jsonl is refused.
	wsLink := t.TempDir()
	rtLink := filepath.Join(wsLink, ".gsd", "runtime")
	if err := os.MkdirAll(rtLink, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.jsonl")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(rtLink, "process-lifecycle.jsonl")); err == nil {
		ev := baseEv
		ev.CanonicalWorkspace = wsLink
		if err := RecordProcessLifecycleEvent(wsLink, ev); err == nil {
			t.Fatal("expected error when process-lifecycle.jsonl is a symlink")
		}
	}
}

func TestOpsLifecycleEventAndProcessLivenessHandles(t *testing.T) {
	const marker = "234.014-T:TestOpsLifecycleEventAndProcessLivenessHandles"
	ws := t.TempDir()
	rtDir := filepath.Join(ws, ".gsd", "runtime")
	if err := os.MkdirAll(rtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ev := ProcessLifecycleEvent{
		SchemaVersion:      LifecycleSchemaVersion,
		PID:                os.Getpid(),
		ParentPID:          os.Getppid(),
		Role:               "gsd_mcp",
		CanonicalWorkspace: ws,
		BinaryPath:         "gsd",
		Version:            "1.6.0",
		TransportOwner:     "client_stdio",
		LaunchReason:       "mcp_serve",
		Attempt:            1,
		Event:              "start",
		ExitCode:           0,
		ShutdownOutcome:    "running",
		StartedAtUTC:       "2026-11-14T20:00:00Z",
	}
	events, err := RecordAndReadProcessLifecycleEvents(ws, ev)
	if err != nil {
		t.Fatalf("%s: RecordAndReadProcessLifecycleEvents failed: %v", marker, err)
	}
	if len(events) != 1 || events[0].PID != ev.PID {
		t.Fatalf("%s: unexpected events: %+v", marker, events)
	}
	if err := RecordProcessLifecycleEvent(ws, ev); err != nil {
		t.Fatalf("%s: RecordProcessLifecycleEvent failed: %v", marker, err)
	}
	if !safefs.IsProcessAlive(os.Getpid()) {
		t.Fatalf("%s: IsProcessAlive(os.Getpid()) = false, want true", marker)
	}
	_ = safefs.FindDescendantPIDs(os.Getpid())
}

func TestRecordAndReadProcessLifecycleEventsConcurrentRotation(t *testing.T) {
	ws := t.TempDir()
	rtDir := filepath.Join(ws, ".gsd", "runtime")
	if err := os.MkdirAll(rtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(rtDir, "process-lifecycle.jsonl")
	seedLine := strings.Repeat("x", 1024)
	seedEv := ProcessLifecycleEvent{
		SchemaVersion:      LifecycleSchemaVersion,
		PID:                os.Getpid(),
		ParentPID:          os.Getppid(),
		Role:               "gsd_mcp",
		CanonicalWorkspace: ws,
		BinaryPath:         seedLine,
		Version:            "1.6.0",
		TransportOwner:     "client_stdio",
		LaunchReason:       "mcp_serve",
		Attempt:            1,
		Event:              "start",
		ExitCode:           0,
		ShutdownOutcome:    "running",
		StartedAtUTC:       "2026-11-14T20:00:00Z",
	}
	seedRaw, err := json.Marshal(seedEv)
	if err != nil {
		t.Fatal(err)
	}
	seedLineRaw := append(seedRaw, '\n')
	prefill := bytes.Repeat(seedLineRaw, int(DefaultMaxLifecycleLogBytes/int64(len(seedLineRaw))))
	if err := os.WriteFile(logPath, prefill, 0o600); err != nil {
		t.Fatal(err)
	}

	const workers = 6
	const iters = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers*iters)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				ev := seedEv
				ev.Attempt = worker*100 + i + 1
				events, rerr := RecordAndReadProcessLifecycleEvents(ws, ev)
				if rerr != nil {
					errCh <- fmt.Errorf("worker %d iter %d: %w", worker, i, rerr)
					return
				}
				if len(events) == 0 {
					errCh <- fmt.Errorf("worker %d iter %d: empty readback", worker, i)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errCh)
	for rerr := range errCh {
		t.Fatal(rerr)
	}
}
