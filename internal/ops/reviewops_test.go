package ops

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRegisterReviewOperations_RegistersMCPProjectedAndIdempotent(t *testing.T) {
	reg := NewRegistry()
	for i := 0; i < 2; i++ {
		if err := RegisterReviewOperations(reg); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	want := []string{"review_record-result", "review_recover-recording"}
	for _, can := range want {
		spec, ok := reg.LookupCanonical(can)
		if !ok || !spec.MCP || spec.Namespace != "review" {
			t.Errorf("%s: registered=%v spec=%+v", can, ok, spec)
		}
	}
	got := reg.ProjectionAllowlist()
	if !reflect.DeepEqual(got, []string{"review_record-result", "review_recover-recording"}) {
		t.Errorf("allowlist = %v", got)
	}
	if len(DefaultRegistry().List()) != 0 {
		t.Error("ops package must not register into the default registry")
	}
}

func TestReviewOperations_RefuseOutOfSurfacePaths(t *testing.T) {
	// Each case gets its own workspace so an unexpected success cannot leak state into the next.
	setup := func(t *testing.T) (string, *Registry, []string) {
		t.Helper()
		root := newRecorderWorkspace(t, "")
		t.Chdir(root)
		reg := NewRegistry()
		if err := RegisterReviewOperations(reg); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "docs:\n  root: \"docs\"\n")
		writeRel(t, root, "docs/reviews/body.md", []byte("# Attempt body\n"))
		if err := os.MkdirAll(absOf(root, ".git/hooks"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeRel(t, root, ".git/hooks/pre-commit.md", []byte(recPlanBody))
		return root, reg, snapshotDirs(t, root)
	}
	base := func() map[string]any {
		return map[string]any{
			"plan_path": recPlanRel, "manifest_path": recManifestRel, "artifact_path": recArtifact1,
			"artifact_body_file": "docs/reviews/body.md", "attempt": 1, "verdict": "FAIL", "plan_revision": 2,
			"dispatch_mode": "multi-agent",
		}
	}
	cases := map[string]func(p map[string]any){
		"plan outside plans":      func(p map[string]any) { p["plan_path"] = ".git/hooks/pre-commit.md" },
		"manifest outside":        func(p map[string]any) { p["manifest_path"] = ".github/workflows/x.md" },
		"artifact outside":        func(p map[string]any) { p["artifact_path"] = "docs/plans/a.md" },
		"body file is dot-prefix": func(p map[string]any) { p["artifact_body_file"] = ".gsd/config.yaml" },
		"body file below dot dir": func(p map[string]any) { p["artifact_body_file"] = ".git/hooks/pre-commit.md" },
	}
	for name, mutate := range cases {
		t.Run("record "+name, func(t *testing.T) {
			root, reg, beforeDirs := setup(t)
			p := base()
			mutate(p)
			res, err := reg.Invoke(context.Background(), "review", "record-result", p)
			if err != nil || res.OK || res.Code != "PATH_REJECTED" {
				t.Fatalf("got %+v, %v; want PATH_REJECTED", res, err)
			}
			if got := snapshotDirs(t, root); strings.Join(got, ",") != strings.Join(beforeDirs, ",") {
				t.Errorf("directories changed: %v", got)
			}
			if _, err := os.Stat(absOf(root, recArtifact1)); err == nil {
				t.Error("an artifact was recorded")
			}
		})
	}
	for _, mp := range []string{".github/workflows/x.md", "docs/plans/m.md"} {
		t.Run("recover "+mp, func(t *testing.T) {
			_, reg, _ := setup(t)
			res, err := reg.Invoke(context.Background(), "review", "recover-recording", map[string]any{"manifest_path": mp})
			if err != nil || res.OK || res.Code != "PATH_REJECTED" {
				t.Fatalf("got %+v, %v; want PATH_REJECTED", res, err)
			}
		})
	}
	t.Run("dot-prefixed docs.root in config", func(t *testing.T) {
		root, reg, _ := setup(t)
		writeConfig(t, root, "docs:\n  root: \".docs\"\n")
		res, err := reg.Invoke(context.Background(), "review", "record-result", base())
		if err != nil || res.OK || res.Code != "PATH_REJECTED" {
			t.Fatalf("got %+v, %v; want PATH_REJECTED", res, err)
		}
	})
}

func TestReviewRecordResultOperation_RecordsRecoversAndRefuses(t *testing.T) {
	root := newRecorderWorkspace(t, "")
	t.Chdir(root)
	reg := NewRegistry()
	if err := RegisterReviewOperations(reg); err != nil {
		t.Fatal(err)
	}
	bodyFile := "docs/reviews/body.md"
	writeRel(t, root, bodyFile, []byte("# Attempt body\n"))
	params := map[string]any{
		"plan_path": recPlanRel, "manifest_path": recManifestRel, "artifact_path": recArtifact1,
		"artifact_body_file": bodyFile, "attempt": 1, "verdict": "FAIL", "plan_revision": 2,
		"dispatch_mode": "single-agent-declared-degradation",
	}
	res, err := reg.Invoke(context.Background(), "review", "record-result", params)
	if err != nil || !res.OK {
		t.Fatalf("record: %+v %v", res, err)
	}
	assertConsistent(t, root, false)
	if man, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recManifestRel))); !strings.Contains(string(man), "dispatch_mode: single-agent-declared-degradation") {
		t.Errorf("dispatch_mode missing from roster entry: %q", man)
	}
	if art, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recArtifact1))); !strings.Contains(string(art), "Attempt body") {
		t.Errorf("artifact body not recorded: %q", art)
	}

	// Re-recording the same artifact is refused with a typed result, not a transport error.
	res, err = reg.Invoke(context.Background(), "review", "record-result", params)
	if err != nil || res.OK || res.Code == "" {
		t.Errorf("duplicate record: %+v %v", res, err)
	}

	// An unsupported dispatch mode is refused before anything is recorded.
	badMode := map[string]any{}
	for k, v := range params {
		badMode[k] = v
	}
	badMode["artifact_path"] = recArtifact2
	badMode["attempt"] = 2
	badMode["dispatch_mode"] = "parallel"
	res, err = reg.Invoke(context.Background(), "review", "record-result", badMode)
	if err != nil || res.OK || res.Code != "RESULT_INVALID" {
		t.Errorf("invalid dispatch_mode: %+v %v", res, err)
	}
	delete(badMode, "dispatch_mode")
	if _, err = reg.Invoke(context.Background(), "review", "record-result", badMode); err == nil {
		t.Error("missing dispatch_mode must fail validation")
	}

	// Escaping body file is refused.
	bad := map[string]any{}
	for k, v := range params {
		bad[k] = v
	}
	bad["artifact_body_file"] = "../outside.md"
	bad["artifact_path"] = recArtifact2
	bad["attempt"] = 2
	res, err = reg.Invoke(context.Background(), "review", "record-result", bad)
	if err != nil || res.OK || res.Code != "PATH_REJECTED" {
		t.Errorf("escaping body file: %+v %v", res, err)
	}

	res, err = reg.Invoke(context.Background(), "review", "recover-recording", map[string]any{"manifest_path": recManifestRel})
	if err != nil || !res.OK || res.Outcome != string(RecoveryNothingPending) {
		t.Errorf("recover: %+v %v", res, err)
	}
	res, err = reg.Invoke(context.Background(), "review", "recover-recording", map[string]any{"manifest_path": "../x.md"})
	if err != nil || res.OK || res.Code != "PATH_REJECTED" {
		t.Errorf("recover escape: %+v %v", res, err)
	}
	if _, err = reg.Invoke(context.Background(), "review", "recover-recording", map[string]any{}); err == nil {
		t.Error("missing manifest_path must fail validation")
	}
}
