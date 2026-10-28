package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func parityRegistry(t *testing.T) *ops.Registry {
	t.Helper()
	r := ops.NewRegistry()
	slug := func(_ context.Context, p map[string]any) (ops.OperationResult, error) {
		s := strings.ToLower(strings.ReplaceAll(p["title"].(string), " ", "-"))
		if n, ok := p["max_len"].(int); ok && n < len(s) {
			s = s[:n]
		}
		return ops.OperationResult{Outcome: "SLUGGED", OK: true, Message: s, Data: map[string]any{"slug": s}}, nil
	}
	unlisted := func(context.Context, map[string]any) (ops.OperationResult, error) {
		return ops.OperationResult{Outcome: "DONE", OK: true}, nil
	}
	for _, s := range []ops.OperationSpec{
		{Namespace: "spike", Name: "slug", Description: "slugify a title", MCP: true, Handler: slug, Params: []ops.ParamSpec{
			{Name: "title", Type: ops.ParamString, Required: true, Description: "title to slugify"},
			{Name: "max_len", Type: ops.ParamInt, Description: "maximum slug length"},
		}},
		{Namespace: "spike", Name: "unlisted", Description: "CLI-only operation", Handler: unlisted},
	} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

type listedOp struct {
	CanonicalName string `json:"canonical_name"`
	MCP           bool   `json:"mcp"`
	Params        []struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Required bool   `json:"required"`
	} `json:"params"`
}

type mcpFrame struct {
	ID     int `json:"id"`
	Result struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Type       string `json:"type"`
				Properties map[string]struct {
					Type string `json:"type"`
				} `json:"properties"`
				Required []string `json:"required"`
			} `json:"inputSchema"`
		} `json:"tools"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent ops.OperationResult `json:"structuredContent"`
		IsError           bool                `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func cliRun(t *testing.T, reg *ops.Registry, args ...string) (int, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	rc := RunWith(append([]string{"op"}, args...), strings.NewReader(""), &out, &errBuf, reg)
	return rc, out.String()
}

func mcpRun(t *testing.T, reg *ops.Registry, frames ...string) map[int]mcpFrame {
	t.Helper()
	var out, errBuf bytes.Buffer
	rc := RunWith([]string{"mcp"}, strings.NewReader(strings.Join(frames, "\n")+"\n"), &out, &errBuf, reg)
	if rc != 0 {
		t.Fatalf("gsd mcp rc=%d stderr=%s", rc, errBuf.String())
	}
	byID := map[int]mcpFrame{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var f mcpFrame
		if err := json.Unmarshal([]byte(l), &f); err != nil {
			t.Fatalf("bad frame %q: %v", l, err)
		}
		byID[f.ID] = f
	}
	return byID
}

func listFrame(id int) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/list"}`
}

func callFrame(id int, name, args string) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func TestOpMCPParity(t *testing.T) {
	reg := parityRegistry(t)

	rc, listOut := cliRun(t, reg, "list", "--json")
	if rc != 0 {
		t.Fatalf("op list rc=%d", rc)
	}
	var listed struct {
		Operations []listedOp `json:"operations"`
	}
	if err := json.Unmarshal([]byte(listOut), &listed); err != nil {
		t.Fatal(err)
	}
	rc, allowOut := cliRun(t, reg, "allowlist", "--json")
	if rc != 0 {
		t.Fatalf("op allowlist rc=%d", rc)
	}
	var allow struct {
		Allowlist []string `json:"allowlist"`
	}
	if err := json.Unmarshal([]byte(allowOut), &allow); err != nil {
		t.Fatal(err)
	}

	frames := mcpRun(t, reg,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		listFrame(2),
		callFrame(3, "spike_slug", `{"title":"Hello Big World","max_len":15}`),
		callFrame(4, "spike_unlisted", `{}`),
		callFrame(5, "spike_nonexistent", `{}`),
	)

	// CLI completeness: every registered operation is listed.
	var allNames, projected []string
	projectedSpecs := map[string]listedOp{}
	for _, o := range listed.Operations {
		allNames = append(allNames, o.CanonicalName)
		if o.MCP {
			projected = append(projected, o.CanonicalName)
			projectedSpecs[o.CanonicalName] = o
		}
	}
	if want := []string{"spike_slug", "spike_unlisted"}; !reflect.DeepEqual(allNames, want) {
		t.Fatalf("PARITY_BROKEN: op list=%v want %v", allNames, want)
	}

	// Projected parity: allowlist == projected list == MCP tools/list.
	var mcpNames []string
	for _, tl := range frames[2].Result.Tools {
		mcpNames = append(mcpNames, tl.Name)
		spec, ok := projectedSpecs[tl.Name]
		if !ok {
			t.Fatalf("PARITY_BROKEN: MCP exposes unprojected tool %s", tl.Name)
		}
		props, required := map[string]string{}, []string{}
		for _, p := range spec.Params {
			props[p.Name] = p.Type
			if p.Required {
				required = append(required, p.Name)
			}
		}
		sort.Strings(required)
		gotProps := map[string]string{}
		for k, v := range tl.InputSchema.Properties {
			gotProps[k] = v.Type
		}
		if tl.InputSchema.Type != "object" || !reflect.DeepEqual(gotProps, props) || !reflect.DeepEqual(tl.InputSchema.Required, required) {
			t.Fatalf("PARITY_BROKEN: schema mismatch for %s: mcp=%+v cli props=%v required=%v", tl.Name, tl.InputSchema, props, required)
		}
	}
	if !reflect.DeepEqual(allow.Allowlist, projected) || !reflect.DeepEqual(mcpNames, projected) {
		t.Fatalf("PARITY_BROKEN: allowlist=%v projected=%v mcp=%v", allow.Allowlist, projected, mcpNames)
	}

	// Every registered operation is callable via gsd op.
	if rc, _ := cliRun(t, reg, "spike", "unlisted", "--json"); rc != 0 {
		t.Fatalf("CLI-only operation not callable: rc=%d", rc)
	}
	rc, cliOut := cliRun(t, reg, "run", "spike", "slug", "--title", "Hello Big World", "--max-len", "15", "--json")
	if rc != 0 {
		t.Fatalf("spike_slug via gsd op rc=%d", rc)
	}

	// Identical handler outcome across transports.
	var cliRes ops.OperationResult
	if err := json.Unmarshal([]byte(cliOut), &cliRes); err != nil {
		t.Fatal(err)
	}
	call := frames[3].Result
	if call.IsError || !reflect.DeepEqual(call.StructuredContent, cliRes) {
		t.Fatalf("PARITY_BROKEN: mcp=%+v cli=%+v", call.StructuredContent, cliRes)
	}
	if len(call.Content) != 1 || call.Content[0].Type != "text" || call.Content[0].Text != strings.TrimSpace(cliOut) {
		t.Fatalf("PARITY_BROKEN: payload text differs: %+v vs %q", call.Content, cliOut)
	}
	if cliRes.Data["slug"] != "hello-big-world"[:15] {
		t.Fatalf("unexpected handler result: %+v", cliRes)
	}

	// Fail-closed refusal of non-projected and unknown operations.
	for id, name := range map[int]string{4: "spike_unlisted", 5: "spike_nonexistent"} {
		e := frames[id].Error
		if e == nil || e.Code != -32601 || e.Message != "NOT CALLABLE: "+name {
			t.Fatalf("PARITY_BROKEN: %s callable over MCP: %+v", name, frames[id])
		}
	}
}

func TestOpMCPParityDefaultRegistry(t *testing.T) {
	rc, allowOut := cliRun(t, nil, "allowlist", "--json")
	if rc != 0 {
		t.Fatalf("rc=%d", rc)
	}
	var allow struct {
		Allowlist []string `json:"allowlist"`
	}
	if err := json.Unmarshal([]byte(allowOut), &allow); err != nil {
		t.Fatal(err)
	}
	frames := mcpRun(t, nil, listFrame(1))
	var names []string
	for _, tl := range frames[1].Result.Tools {
		names = append(names, tl.Name)
	}
	if len(allow.Allowlist) != len(names) || (len(names) > 0 && !reflect.DeepEqual(allow.Allowlist, names)) {
		t.Fatalf("PARITY_BROKEN on DefaultRegistry: allowlist=%v tools=%v", allow.Allowlist, names)
	}
	if !reflect.DeepEqual(allow.Allowlist, ops.DefaultRegistry().ProjectionAllowlist()) && len(allow.Allowlist) != 0 {
		t.Fatalf("allowlist diverges from registry: %v", allow.Allowlist)
	}
}
