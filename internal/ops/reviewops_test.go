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
	}
	res, err := reg.Invoke(context.Background(), "review", "record-result", params)
	if err != nil || !res.OK {
		t.Fatalf("record: %+v %v", res, err)
	}
	assertConsistent(t, root, false)
	if art, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(recArtifact1))); !strings.Contains(string(art), "Attempt body") {
		t.Errorf("artifact body not recorded: %q", art)
	}

	// Re-recording the same artifact is refused with a typed result, not a transport error.
	res, err = reg.Invoke(context.Background(), "review", "record-result", params)
	if err != nil || res.OK || res.Code == "" {
		t.Errorf("duplicate record: %+v %v", res, err)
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
