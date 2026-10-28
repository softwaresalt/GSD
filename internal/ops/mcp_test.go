package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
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
