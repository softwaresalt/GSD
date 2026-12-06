package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func okHandler(context.Context, map[string]any) (OperationResult, error) {
	return OperationResult{Outcome: "OK", OK: true}, nil
}

func spec(ns, name string) OperationSpec {
	return OperationSpec{Namespace: ns, Name: name, Handler: okHandler}
}

func TestRegisterRejectsMalformedNames(t *testing.T) {
	bad := []string{"", "--help", "-h", "-x", "1a", "A", "a b", "a.b", "a/b", "_a"}
	for _, n := range bad {
		r := NewRegistry()
		if err := r.Register(spec(n, "ok")); err == nil {
			t.Errorf("namespace %q accepted", n)
		}
		if err := r.Register(spec("ok", n)); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
	for _, n := range []string{"a", "a1", "a-b", "a_b", "spike"} {
		if err := NewRegistry().Register(spec(n, n)); err != nil {
			t.Errorf("valid name %q rejected: %v", n, err)
		}
	}
}

func TestRegisterRejectsReservedNamespaces(t *testing.T) {
	for _, ns := range []string{"list", "allowlist", "run", "help"} {
		if err := NewRegistry().Register(spec(ns, "x")); err == nil {
			t.Errorf("reserved namespace %q accepted", ns)
		}
	}
	// Reserved tokens are only reserved as namespaces.
	if err := NewRegistry().Register(spec("spike", "list")); err != nil {
		t.Errorf("operation name list rejected: %v", err)
	}
}

func TestRegisterRejectsNilHandler(t *testing.T) {
	if err := NewRegistry().Register(OperationSpec{Namespace: "a", Name: "b"}); err == nil {
		t.Fatal("nil handler accepted")
	}
}

func TestRegisterParamSpecRules(t *testing.T) {
	cases := map[string][]ParamSpec{
		"hyphenated":    {{Name: "max-len", Type: ParamInt}},
		"uppercase":     {{Name: "Title", Type: ParamString}},
		"empty":         {{Name: "", Type: ParamString}},
		"leading digit": {{Name: "1a", Type: ParamString}},
		"reserved json": {{Name: "json", Type: ParamBool}},
		"reserved help": {{Name: "help", Type: ParamBool}},
		"duplicate":     {{Name: "a", Type: ParamString}, {Name: "a", Type: ParamInt}},
		"bad type":      {{Name: "a", Type: "float"}},
	}
	for name, params := range cases {
		s := spec("ns", "op")
		s.Params = params
		if err := NewRegistry().Register(s); err == nil {
			t.Errorf("%s: params accepted", name)
		}
	}
	s := spec("ns", "op")
	s.Params = []ParamSpec{{Name: "max_len", Type: ParamInt}, {Name: "title2", Type: ParamString}}
	if err := NewRegistry().Register(s); err != nil {
		t.Errorf("valid params rejected: %v", err)
	}
}

func TestRegisterRejectsDuplicatesAndCanonicalCollisions(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(spec("a_b", "c")); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(spec("a_b", "c")); err == nil {
		t.Error("duplicate (namespace, name) accepted")
	}
	if err := r.Register(spec("a", "b_c")); err == nil {
		t.Error("canonical collision a_b_c accepted")
	}
	if got := len(r.List()); got != 1 {
		t.Errorf("registry holds %d ops, want 1", got)
	}
}

func TestMCPDefaultsFalse(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(spec("a", "b")); err != nil {
		t.Fatal(err)
	}
	s, ok := r.Get("a", "b")
	if !ok || s.MCP {
		t.Fatalf("Get ok=%v MCP=%v, want found and MCP=false", ok, s.MCP)
	}
	if got := r.ProjectionAllowlist(); len(got) != 0 {
		t.Fatalf("allowlist = %v, want empty", got)
	}
}

func TestListAndAllowlistAreSorted(t *testing.T) {
	r := NewRegistry()
	for _, p := range [][2]string{{"zeta", "one"}, {"alpha", "two"}, {"alpha", "one"}} {
		s := spec(p[0], p[1])
		s.MCP = p[1] == "one"
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, s := range r.List() {
		names = append(names, s.CanonicalName())
	}
	if want := []string{"alpha_one", "alpha_two", "zeta_one"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("List = %v, want %v", names, want)
	}
	if want := []string{"alpha_one", "zeta_one"}; !reflect.DeepEqual(r.ProjectionAllowlist(), want) {
		t.Fatalf("allowlist = %v, want %v", r.ProjectionAllowlist(), want)
	}
	if empty := NewRegistry().ProjectionAllowlist(); empty == nil || len(empty) != 0 {
		t.Fatalf("empty allowlist = %#v, want non-nil empty slice", empty)
	}
}

func TestLookupCanonicalAndGet(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(spec("spike", "slug")); err != nil {
		t.Fatal(err)
	}
	if s, ok := r.LookupCanonical("spike_slug"); !ok || s.Name != "slug" {
		t.Fatal("LookupCanonical failed")
	}
	if _, ok := r.LookupCanonical("spike_nope"); ok {
		t.Fatal("unknown canonical found")
	}
	if _, ok := r.Get("spike", "nope"); ok {
		t.Fatal("unknown op found")
	}
}

func TestInvokeValidatesParamsAndOutcome(t *testing.T) {
	r := NewRegistry()
	called := 0
	s := OperationSpec{
		Namespace: "spike", Name: "slug",
		Params: []ParamSpec{{Name: "title", Type: ParamString, Required: true}, {Name: "max_len", Type: ParamInt}},
		Handler: func(_ context.Context, p map[string]any) (OperationResult, error) {
			called++
			return OperationResult{Outcome: "SLUG", OK: true, Data: p}, nil
		},
	}
	if err := r.Register(s); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.Invoke(ctx, "spike", "slug", map[string]any{"max_len": 3}); err == nil || called != 0 {
		t.Fatalf("missing required param reached handler (err=%v called=%d)", err, called)
	}
	res, err := r.Invoke(ctx, "spike", "slug", map[string]any{"title": "x", "max_len": float64(4)})
	if err != nil || !res.OK || called != 1 {
		t.Fatalf("invoke failed: %v %+v called=%d", err, res, called)
	}
	if res.Data["max_len"] != 4 {
		t.Fatalf("param not normalized to int: %#v", res.Data["max_len"])
	}
	if res2, err := r.InvokeCanonical(ctx, "spike_slug", map[string]any{"title": "x"}); err != nil || !res2.OK {
		t.Fatalf("InvokeCanonical failed: %v", err)
	}
	if _, err := r.Invoke(ctx, "spike", "nope", nil); !errors.Is(err, ErrUnknownOperation) {
		t.Fatalf("unknown op err = %v, want ErrUnknownOperation", err)
	}
	if _, err := r.InvokeCanonical(ctx, "spike_nope", nil); !errors.Is(err, ErrUnknownOperation) {
		t.Fatalf("unknown canonical err = %v, want ErrUnknownOperation", err)
	}
}

func TestInvokeRejectsEmptyOutcomeAndHandlerError(t *testing.T) {
	r := NewRegistry()
	empty := spec("a", "empty")
	empty.Handler = func(context.Context, map[string]any) (OperationResult, error) {
		return OperationResult{OK: true}, nil
	}
	boom := spec("a", "boom")
	boom.Handler = func(context.Context, map[string]any) (OperationResult, error) {
		return OperationResult{}, errors.New("boom")
	}
	for _, s := range []OperationSpec{empty, boom} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Invoke(context.Background(), "a", "empty", nil); err == nil {
		t.Error("empty outcome accepted")
	}
	if _, err := r.Invoke(context.Background(), "a", "boom", nil); err == nil {
		t.Error("handler error swallowed")
	}
}

func TestInvokeRecoversPanicAndDoesNotUnwrapHandlerParamError(t *testing.T) {
	r := NewRegistry()
	pan := spec("a", "pan")
	pan.Handler = func(context.Context, map[string]any) (OperationResult, error) { panic("kaboom") }
	perr := spec("a", "perr")
	perr.Handler = func(context.Context, map[string]any) (OperationResult, error) {
		return OperationResult{}, &ParamError{Code: "INVALID_PARAMS", Message: "handler-side"}
	}
	for _, s := range []OperationSpec{pan, perr} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Invoke(context.Background(), "a", "pan", nil); err == nil {
		t.Error("handler panic not converted to error")
	}
	_, err := r.Invoke(context.Background(), "a", "perr", nil)
	var pe *ParamError
	if err == nil || errors.As(err, &pe) {
		t.Errorf("handler-returned ParamError must not unwrap as caller param error: %v", err)
	}
}

func TestRegistryDefensiveCopies(t *testing.T) {
	r := NewRegistry()
	s := spec("a", "b")
	s.Params = []ParamSpec{{Name: "x", Type: ParamString}}
	if err := r.Register(s); err != nil {
		t.Fatal(err)
	}
	s.Params[0].Name = "mutated"
	got, _ := r.Get("a", "b")
	if got.Params[0].Name != "x" {
		t.Fatal("registry aliased caller's Params slice")
	}
	got.Params[0].Name = "mutated"
	again, _ := r.Get("a", "b")
	if again.Params[0].Name != "x" {
		t.Fatal("Get leaked internal Params slice")
	}
}

func TestDefaultRegistryIsStableAndAuthoritative(t *testing.T) {
	r1, r2 := DefaultRegistry(), DefaultRegistry()
	if r1 == nil || r1 != r2 {
		t.Fatal("DefaultRegistry must return one non-nil instance")
	}
	want := []string{"git_diff", "git_show_blob", "review_record-result", "review_recover-recording"}
	if got := DefaultRegistry().ProjectionAllowlist(); !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultRegistry projection allowlist = %v, want %v", got, want)
	}
}

func TestRegistryConcurrentUse(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = r.Register(spec("ns", fmt.Sprintf("op%d", i)))
			_ = r.List()
			_ = r.ProjectionAllowlist()
			_, _ = r.Get("ns", "op0")
		}(i)
	}
	wg.Wait()
	if got := len(r.List()); got != 20 {
		t.Fatalf("registered %d, want 20", got)
	}
}

func TestOpsCaptureFilePreStateAndDriveRelativeContainment(t *testing.T) {
	const marker = "234.013-T:TestOpsCaptureFilePreStateAndDriveRelativeContainment"

	ws := t.TempDir()
	target := filepath.Join(ws, "sample.txt")
	if err := os.WriteFile(target, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	pre, err := CaptureFilePreState(ws, "sample.txt")
	if err != nil || !pre.Exists || pre.SHA256Hex == "" {
		t.Fatalf("%s: CaptureFilePreState = %+v, %v", marker, pre, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatalf("%s: os.Remove(target) failed (handle leaked): %v", marker, err)
	}

	for _, tc := range []struct {
		cand      string
		wantDrive bool
		wantAmbig bool
	}{
		{"C:foo", true, true},
		{"Z:", true, true},
		{`\\server\share`, false, true},
		{`C:\foo`, false, false},
		{"C:/foo", false, false},
	} {
		if got := ClassifyDriveRelativeCandidate(tc.cand); got != tc.wantDrive {
			t.Fatalf("%s: ClassifyDriveRelativeCandidate(%q) = %t, want %t", marker, tc.cand, got, tc.wantDrive)
		}
		if got := isWindowsNonLocalOrAmbiguous(tc.cand); got != tc.wantAmbig {
			t.Fatalf("%s: isWindowsNonLocalOrAmbiguous(%q) = %t, want %t", marker, tc.cand, got, tc.wantAmbig)
		}
	}
}
