package review

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestRegisterReviewOperations_RegistersMCPProjectedAndIdempotent(t *testing.T) {
	reg := ops.NewRegistry()
	for i := 0; i < 2; i++ {
		if err := RegisterReviewOperations(reg); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
}

func TestReviewOperations_BodyFileReadSourceAllowList(t *testing.T) {
	tests := []struct {
		name, body, plan, manifest, artifact, config, link string
		allow                                              bool
	}{
		{name: "docs markdown", body: "docs/reviews/body.md", allow: true},
		{name: "docs text", body: "docs/reviews/body.txt", allow: true},
		{name: "mixed-case extension", body: "docs/reviews/body.MD", allow: true},
		{name: "scratch", body: ".gsd/scratch/body.md", allow: true},
		{name: "review scratch", body: ".gsd/review-scratch/body.txt", allow: true},
		{name: "json", body: "docs/reviews/credentials.json"},
		{name: "key", body: "docs/reviews/prod.key"},
		{name: "script", body: "docs/reviews/script.sh"},
		{name: "no extension", body: "docs/reviews/noext"},
		{name: "empty stem", body: "docs/reviews/.md"},
		{name: "outside docs", body: "secrets/notes.md"},
		{name: "root readme", body: "README.md"},
		{name: "source tree", body: "internal/ops/notes.txt"},
		{name: "config", body: ".gsd/config.yaml"},
		{name: "other gsd file", body: ".gsd/notes.md"},
		{name: "prefix sibling", body: "docs-extra/body.md"},
		{name: "hidden docs component", body: "docs/.hidden/body.md"},
		{name: "hidden scratch component", body: ".gsd/scratch/.hidden/body.md"},
		{name: "configured docs", config: customLayoutConfig, body: "knowledge/reviews/body.md", allow: true},
		{name: "old docs under configured root", config: customLayoutConfig, body: "docs/reviews/body.md"},
		{name: "unsafe configured root", config: "docs:\n  root: .hidden\n", body: "docs/reviews/body.md"},
		{name: "malformed config", config: "docs: [unterminated\n", body: "docs/reviews/body.md"},
		{name: "plan collision", body: recPlanRel},
		{name: "manifest collision", body: recManifestRel},
		{name: "artifact collision", body: recArtifact1},
		{name: "case folded target", body: "docs/reviews/body.md", plan: "docs/reviews/BODY.md"},
		{name: "hard linked plan", body: "docs/reviews/hardlink.md", link: "hardlink"},
		{name: "leaf symlink", body: "docs/reviews/link.md", link: "leaf"},
		{name: "parent symlink escape", body: "docs/reviews/linkdir/body.md", link: "parent"},
		{name: "directory", body: "docs/reviews/directory.md", link: "directory"},
	}
	for _, tc := range tests {
		root := newRecorderWorkspace(t, "")
		plan, manifest, artifact := recPlanRel, recManifestRel, recArtifact1
		if tc.config != "" {
			writeConfig(t, root, tc.config)
		}
		if tc.config == customLayoutConfig {
			plan, manifest, artifact = knPlanRel, knManifestRel, knArtifactRel
			if err := os.MkdirAll(filepath.Dir(absOf(root, plan)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeRel(t, root, plan, []byte(strings.Replace(recPlanBody, "plan_id: demo", "plan_id: example-plan", 1)))
		}
		if tc.plan != "" {
			plan = tc.plan
		}
		if tc.manifest != "" {
			manifest = tc.manifest
		}
		if tc.artifact != "" {
			artifact = tc.artifact
		}
		bodyAbs := absOf(root, tc.body)
		if err := os.MkdirAll(filepath.Dir(bodyAbs), 0o755); err != nil {
			t.Fatal(err)
		}
		switch tc.link {
		case "hardlink":
			if err := os.Link(absOf(root, recPlanRel), bodyAbs); err != nil {
				t.Logf("%s: hard links unavailable: %v", tc.name, err)
				continue
			}
		case "leaf":
			safe := absOf(root, "docs/reviews/safe.md")
			if err := os.WriteFile(safe, []byte("safe"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(safe, bodyAbs); err != nil {
				t.Logf("%s: symlinks unavailable: %v", tc.name, err)
				continue
			}
		case "parent":
			if err := os.Remove(filepath.Dir(bodyAbs)); err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "body.md"), []byte("outside"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Dir(bodyAbs)); err != nil {
				t.Logf("%s: directory symlinks unavailable: %v", tc.name, err)
				continue
			}
		case "directory":
			if err := os.Mkdir(bodyAbs, 0o755); err != nil {
				t.Fatal(err)
			}
		default:
			if _, err := os.Lstat(bodyAbs); errors.Is(err, os.ErrNotExist) {
				writeRel(t, root, tc.body, []byte("# Review body\n"))
			} else if err != nil {
				t.Fatal(err)
			}
		}

		got, err := resolveBodyFile(root, tc.body, plan, manifest, artifact)
		if tc.allow {
			if err != nil || got == "" {
				t.Fatalf("%s: resolve = %q, %v; want allowed", tc.name, got, err)
			}
		} else if !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("%s: resolve = %q, %v; want ErrPathEscape", tc.name, got, err)
		}

		t.Chdir(root)
		res, invokeErr := ReviewRecordResultSpec().Handler(context.Background(), map[string]any{
			"plan_path": plan, "manifest_path": manifest, "artifact_path": artifact,
			"artifact_body_file": tc.body, "attempt": 1, "verdict": "PASS", "plan_revision": 2,
			"dispatch_mode": "multi-agent",
		})
		if invokeErr != nil || (tc.allow && (!res.OK || res.Outcome != OutcomeReviewRecorded)) ||
			(!tc.allow && (res.OK || res.Code != "PATH_REJECTED")) {
			t.Fatalf("%s: operation = %+v, %v", tc.name, res, invokeErr)
		}
	}
}

func TestReviewOperations_REDMarkersAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, marker := range []string{bodyFileREDMarker, docsRootREDMarker} {
		if marker == "" || seen[marker] {
			t.Fatalf("empty or duplicate RED marker: %q", marker)
		}
		seen[marker] = true
	}
}

func TestRegisterReviewOperations_VerifyProjection(t *testing.T) {
	reg := ops.NewRegistry()
	if err := RegisterReviewOperations(reg); err != nil {
		t.Fatal(err)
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
	for _, canonical := range want {
		if _, ok := ops.DefaultRegistry().LookupCanonical(canonical); !ok {
			t.Errorf("%s missing from DefaultRegistry", canonical)
		}
	}
}

func TestReviewOperations_RefuseOutOfSurfacePaths(t *testing.T) {
	// Each case gets its own workspace so an unexpected success cannot leak state into the next.
	setup := func(t *testing.T) (string, *ops.Registry, []string) {
		t.Helper()
		root := newRecorderWorkspace(t, "")
		t.Chdir(root)
		reg := ops.NewRegistry()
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
	reg := ops.NewRegistry()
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

func TestReviewRecordResult_RejectsHardLinkedArtifactBodyFile(t *testing.T) {
	t.Run("a_hard_linked_artifact_body_file_rejected_with_PATH_REJECTED", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		outside := t.TempDir()
		secret := filepath.Join(outside, "secret.md")
		if err := os.WriteFile(secret, []byte("# Secret body\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		bodyRel := "docs/reviews/hardlink-body.md"
		bodyAbs := absOf(ws, bodyRel)
		if err := os.MkdirAll(filepath.Dir(bodyAbs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(secret, bodyAbs); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		if _, err := ReadAllowedArtifactBodyFile(ws, bodyRel, recPlanRel, recManifestRel, recArtifact1); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("ReadAllowedArtifactBodyFile(hardlink) = %v, want ErrPathEscape", err)
		}
		t.Chdir(ws)
		res, err := ReviewRecordResultSpec().Handler(context.Background(), map[string]any{
			"plan_path": recPlanRel, "manifest_path": recManifestRel, "artifact_path": recArtifact1,
			"artifact_body_file": bodyRel, "attempt": 1, "verdict": "PASS", "plan_revision": 2,
			"dispatch_mode": "multi-agent",
		})
		if err != nil || res.OK || res.Code != "PATH_REJECTED" {
			t.Fatalf("ReviewRecordResultSpec(hardlink) = (%+v, %v), want PATH_REJECTED", res, err)
		}
	})

	t.Run("b_validation_to_read_disallowed_lexical_prefix_swap_rejected", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		docsReviews := filepath.Join(ws, "docs", "reviews")
		if err := os.MkdirAll(docsReviews, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(docsReviews, "review.txt"), []byte("# Review\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		privateDir := filepath.Join(ws, "private")
		if err := os.Symlink(docsReviews, privateDir); err != nil {
			if !makeJunction(t, privateDir, docsReviews) {
				t.Skipf("cannot create symlink or junction: %v", err)
			}
		}
		if _, err := ReadAllowedArtifactBodyFile(ws, "private/review.txt", recPlanRel, recManifestRel, recArtifact1); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("disallowed lexical prefix private/review.txt (with private->docs/reviews) err = %v, want ErrPathEscape", err)
		}
		_ = os.Remove(privateDir)
		if err := os.MkdirAll(privateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(privateDir, "review.txt"), []byte("# Private\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadAllowedArtifactBodyFile(ws, "private/review.txt", recPlanRel, recManifestRel, recArtifact1); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("disallowed lexical prefix private/review.txt after swap err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("c_DiscoverReviewVerdictConsumers_and_ReadAllowedArtifactBodyFile_succeed_when_cwd_differs_from_ws", func(t *testing.T) {
		ws := newRecorderWorkspace(t, "")
		skill := filepath.Join(ws, ".github", "skills", "a", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(skill, []byte("decision: PASS\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		body := filepath.Join(ws, ".gsd", "review-scratch", "body.txt")
		if err := os.MkdirAll(filepath.Dir(body), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(body, []byte("# Scratch body\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-q"}, {"add", ".github"}} {
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
		}

		t.Chdir(t.TempDir())

		consumers, err := DiscoverReviewVerdictConsumers(ws)
		if err != nil {
			t.Fatalf("DiscoverReviewVerdictConsumers(ws) with cwd!=ws = %v", err)
		}
		if !reflect.DeepEqual(consumers, []string{".github/skills/a/SKILL.md"}) {
			t.Fatalf("consumers = %v", consumers)
		}
		got, err := ReadAllowedArtifactBodyFile(ws, ".gsd/review-scratch/body.txt", recPlanRel, recManifestRel, recArtifact1)
		if err != nil || string(got) != "# Scratch body\n" {
			t.Fatalf("ReadAllowedArtifactBodyFile(ws) with cwd!=ws = (%q, %v)", got, err)
		}
	})
}
