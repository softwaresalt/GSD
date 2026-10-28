package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func testRegistry(t *testing.T) *ops.Registry {
	t.Helper()
	r := ops.NewRegistry()
	echo := func(_ context.Context, p map[string]any) (ops.OperationResult, error) {
		return ops.OperationResult{Outcome: "SLUG", OK: true, Message: "ok", Data: p}, nil
	}
	refuse := func(context.Context, map[string]any) (ops.OperationResult, error) {
		return ops.OperationResult{Outcome: "REFUSED", OK: false, Code: "NO", Message: "refused"}, nil
	}
	for _, s := range []ops.OperationSpec{
		{Namespace: "spike", Name: "slug", Description: "slugify", MCP: true, Handler: echo, Params: []ops.ParamSpec{
			{Name: "title", Type: ops.ParamString, Required: true},
			{Name: "max_len", Type: ops.ParamInt},
			{Name: "force", Type: ops.ParamBool},
		}},
		{Namespace: "spike", Name: "unlisted", Description: "cli only", Handler: refuse},
	} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func runOpCmd(t *testing.T, r *ops.Registry, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	rc := RunWith(append([]string{"op"}, args...), strings.NewReader(""), &out, &errBuf, r)
	return rc, out.String(), errBuf.String()
}

func TestOpListJSONSorted(t *testing.T) {
	rc, out, _ := runOpCmd(t, testRegistry(t), "list", "--json")
	if rc != 0 {
		t.Fatalf("rc=%d", rc)
	}
	var doc struct {
		Operations []struct {
			Namespace     string `json:"namespace"`
			Name          string `json:"name"`
			CanonicalName string `json:"canonical_name"`
			Description   string `json:"description"`
			MCP           bool   `json:"mcp"`
			Params        []struct {
				Name     string `json:"name"`
				Type     string `json:"type"`
				Required bool   `json:"required"`
			} `json:"params"`
		} `json:"operations"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	if len(doc.Operations) != 2 || doc.Operations[0].CanonicalName != "spike_slug" || doc.Operations[1].CanonicalName != "spike_unlisted" {
		t.Fatalf("unexpected list: %+v", doc.Operations)
	}
	if !doc.Operations[0].MCP || doc.Operations[1].MCP || len(doc.Operations[0].Params) != 3 || doc.Operations[0].Params[1].Name != "max_len" {
		t.Fatalf("unexpected fields: %+v", doc.Operations)
	}
}

func TestOpListEmptyJSONIsArray(t *testing.T) {
	_, out, _ := runOpCmd(t, ops.NewRegistry(), "list", "--json")
	if !strings.Contains(out, `"operations":[]`) && !strings.Contains(strings.ReplaceAll(out, " ", ""), `"operations":[]`) {
		t.Fatalf("empty list must be [] not null: %q", out)
	}
}

func TestOpAllowlist(t *testing.T) {
	r := testRegistry(t)
	rc, out, _ := runOpCmd(t, r, "allowlist", "--json")
	if rc != 0 {
		t.Fatalf("rc=%d", rc)
	}
	var doc struct {
		Allowlist []string `json:"allowlist"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Allowlist, []string{"spike_slug"}) {
		t.Fatalf("allowlist=%v", doc.Allowlist)
	}
	_, empty, _ := runOpCmd(t, ops.NewRegistry(), "allowlist", "--json")
	if !strings.Contains(strings.ReplaceAll(empty, " ", ""), `"allowlist":[]`) {
		t.Fatalf("empty allowlist must be []: %q", empty)
	}
	if _, text, _ := runOpCmd(t, r, "allowlist"); strings.TrimSpace(text) != "spike_slug" {
		t.Fatalf("text allowlist=%q", text)
	}
}

func TestOpRunAndShorthandAreEquivalent(t *testing.T) {
	r := testRegistry(t)
	rc1, out1, _ := runOpCmd(t, r, "run", "spike", "slug", "--title", "Hello", "--max-len", "15", "--json")
	rc2, out2, _ := runOpCmd(t, r, "spike", "slug", "--title=Hello", "--max_len=15", "--json")
	if rc1 != 0 || rc2 != 0 || out1 != out2 {
		t.Fatalf("rc=%d/%d\n%s\n%s", rc1, rc2, out1, out2)
	}
	var res ops.OperationResult
	if err := json.Unmarshal([]byte(out1), &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Outcome != "SLUG" || res.Data["title"] != "Hello" || res.Data["max_len"] != float64(15) {
		t.Fatalf("result=%+v", res)
	}
	if _, text, _ := runOpCmd(t, r, "spike", "slug", "--title", "x"); strings.TrimSpace(text) != "SLUG: ok" {
		t.Fatalf("text=%q", text)
	}
}

func TestOpRunBoolFlag(t *testing.T) {
	rc, out, _ := runOpCmd(t, testRegistry(t), "spike", "slug", "--title", "x", "--force", "true", "--json")
	if rc != 0 || !strings.Contains(out, `"force":true`) {
		t.Fatalf("rc=%d out=%s", rc, out)
	}
}

func TestOpHandlerErrorEmitsTypedJSONResult(t *testing.T) {
	r := ops.NewRegistry()
	boom := func(context.Context, map[string]any) (ops.OperationResult, error) {
		return ops.OperationResult{}, context.DeadlineExceeded
	}
	pan := func(context.Context, map[string]any) (ops.OperationResult, error) { panic("kaboom") }
	for _, s := range []ops.OperationSpec{
		{Namespace: "x", Name: "boom", Handler: boom},
		{Namespace: "x", Name: "pan", Handler: pan},
	} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"boom", "pan"} {
		rc, out, _ := runOpCmd(t, r, "x", name, "--json")
		if rc != 1 || !strings.Contains(out, `"outcome":"ERROR"`) || !strings.Contains(out, `"code":"HANDLER_ERROR"`) {
			t.Fatalf("%s: rc=%d out=%s", name, rc, out)
		}
	}
}

func TestOpRefusalExitsOne(t *testing.T) {
	rc, out, _ := runOpCmd(t, testRegistry(t), "spike", "unlisted", "--json")
	if rc != 1 || !strings.Contains(out, `"outcome":"REFUSED"`) {
		t.Fatalf("rc=%d out=%s", rc, out)
	}
}

func TestOpUsageErrorsExitTwoWithoutInvoking(t *testing.T) {
	calls := 0
	r := ops.NewRegistry()
	_ = r.Register(ops.OperationSpec{Namespace: "n", Name: "o", Params: []ops.ParamSpec{
		{Name: "title", Type: ops.ParamString, Required: true},
		{Name: "max_len", Type: ops.ParamInt},
		{Name: "force", Type: ops.ParamBool},
	}, Handler: func(context.Context, map[string]any) (ops.OperationResult, error) {
		calls++
		return ops.OperationResult{Outcome: "X", OK: true}, nil
	}})
	bad := [][]string{
		{},
		{"n"},
		{"nope", "o"},
		{"n", "nope"},
		{"run"},
		{"run", "n"},
		{"n", "o"},
		{"n", "o", "--title"},
		{"n", "o", "--title", "t", "--bogus", "1"},
		{"n", "o", "--title", "a", "--title", "b"},
		{"n", "o", "--title", "a", "--max-len", "1", "--max_len", "2"},
		{"n", "o", "--title", "a", "--max-len", "1.5"},
		{"n", "o", "--title", "a", "--max-len", "abc"},
		{"n", "o", "--title", "a", "--force", "maybe"},
		{"n", "o", "--title", "--json"},
		{"n", "o", "--title", "a", "stray"},
		{"n", "o", "--title", "a", "--json", "--json"},
		{"n", "o", "--=x"},
		{"n", "o", "--"},
		{"list", "--bogus"},
		{"allowlist", "extra"},
	}
	for _, args := range bad {
		if rc, _, _ := runOpCmd(t, r, args...); rc != 2 {
			t.Errorf("args %v: rc=%d, want 2", args, rc)
		}
	}
	if calls != 0 {
		t.Fatalf("handler invoked %d times on invalid input", calls)
	}
}

func TestOpHelp(t *testing.T) {
	for _, a := range []string{"help", "--help", "-h"} {
		rc, out, _ := runOpCmd(t, testRegistry(t), a)
		if rc != 0 || out != OpUsage {
			t.Errorf("%s: rc=%d", a, rc)
		}
	}
}

func TestExistingCommandsUnchanged(t *testing.T) {
	var out, errBuf bytes.Buffer
	if rc := RunWith([]string{"version"}, nil, &out, &errBuf, nil); rc != 0 || out.Len() == 0 {
		t.Fatalf("version rc=%d", rc)
	}
	out.Reset()
	if rc := Run([]string{"help"}, &out, &errBuf); rc != 0 || out.String() != Usage {
		t.Fatalf("help rc=%d", rc)
	}
	if !strings.Contains(Usage, "gsd op") {
		t.Fatal("Usage must list gsd op")
	}
	out.Reset()
	if rc := Run([]string{"op", "list"}, &out, &errBuf); rc != 0 {
		t.Fatalf("op list on default registry rc=%d", rc)
	}
}
