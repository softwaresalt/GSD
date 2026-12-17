package verifyworkspace

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

func TestSelfInstallShipBacklogOwnership(t *testing.T) {
	const boundary = "directly create, edit, rename, move, or delete files under `.backlogit/**` when backlogit is configured"
	for _, tc := range []struct {
		name, tools, sourceForbidden string
		ok                           bool
	}{
		{"CLI-only", "read/readFile", boundary, true},
		{"MCP scalar", "read/readFile, backlogit/backlogit_create_shipment", boundary, false},
		{"MCP list", "[read/readFile, backlogit/backlogit_move_item]", boundary, false},
		{"direct editor allowed", "read/readFile", "—", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := func(string) ([]byte, bool, error) {
				return []byte("---\nname: Ship\ntools: " + tc.tools + "\n---\n\n" +
					"## Role Boundary (NON-NEGOTIABLE)\n\n" +
					"| Backlog | mutate `.backlogit/**` only through backlogit CLI | " + boundary + " |\n" +
					"| Source code | edit source | " + tc.sourceForbidden + " |\n"), false, nil
			}
			if got := checkSelfInstallShipBacklogOwnership(read, ".backlogit"); got["ok"] != tc.ok {
				t.Fatalf("ownership check = %+v, want ok=%v", got, tc.ok)
			}
		})
	}
}

// stubBacklogitEngineProbe injects a deterministic binary lookup and version
// probe so the backlogit_engine_compatibility check never needs a real binary.
func stubBacklogitEngineProbe(t *testing.T, binary string, ver, commit string, probeErr error) {
	t.Helper()
	origLookup, origProbe := lookupBacklogitBinaryFunc, gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() {
		lookupBacklogitBinaryFunc, gates.ProbeBacklogitVersionFunc = origLookup, origProbe
	})
	lookupBacklogitBinaryFunc = func() (string, bool) { return binary, binary != "" }
	gates.ProbeBacklogitVersionFunc = func(string, time.Duration) (string, string, time.Duration, error) {
		return ver, commit, time.Millisecond, probeErr
	}
}

func backlogitEngineCheck(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	home := version.Home()
	raw, err := VerifyWorkspaceMap(home, home, t.TempDir())
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap failed: %v", err)
	}
	tc, _ := raw["targeted_checks"].(map[string]any)
	check, ok := tc["backlogit_engine_compatibility"].(map[string]any)
	if !ok {
		t.Fatalf("backlogit_engine_compatibility check missing: %v", tc)
	}
	return raw, check
}

func hasEngineDriftWarning(raw map[string]any) bool {
	warns, _ := raw["warnings"].([]map[string]any)
	for _, w := range warns {
		if w["kind"] == "backlogit-engine-version-unverified" {
			return true
		}
	}
	return false
}

func compatibilityWorkspace(t *testing.T, cascade, behaviors string) string {
	t.Helper()
	ws := t.TempDir()
	dir := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "backlog:\n  verified_cascade_minor_lines: [" + cascade + "]\n  verified_minor_lines: [" + behaviors + "]\n"
	for name, content := range map[string]string{
		"config.yaml":           config,
		"backlog-registry.yaml": "tool_name: backlogit\n",
		"harness-manifest.yaml": "artifacts: []\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func TestVerifyWorkspace_EngineCompatibilityUsesTargetWorkspaceNotCallerEnv(t *testing.T) {
	caller := compatibilityWorkspace(t, `"1.12"`, `"1.12"`)
	target := compatibilityWorkspace(t, `"1.13"`, `"1.13"`)
	t.Setenv("GSD_WORKSPACE", caller)
	stubBacklogitEngineProbe(t, "backlogit", "1.13.0", "5d47e8d", nil)
	raw, err := VerifyWorkspaceMap(target, version.Home(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	checks, _ := raw["targeted_checks"].(map[string]any)
	check, _ := checks["backlogit_engine_compatibility"].(map[string]any)
	if check["engine_verdict"] != "VERIFIED" {
		t.Fatalf("231.002-T:TestVerifyWorkspace_EngineCompatibilityUsesTargetWorkspaceNotCallerEnv: target workspace must govern probe: %v", check)
	}
}

func TestResolveBacklogitBinaryForWorkspaceHonorsContextCancellation(t *testing.T) {
	workspace := t.TempDir()
	binary := filepath.Join(workspace, ".bin", "backlogit.exe")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_BACKLOGIT_BIN", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := resolveBacklogitBinaryForWorkspaceContext(ctx, workspace)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("resolve error = %v, want context.Canceled", err)
	}
}

func TestAdversarialDepthSectionErrorsHonorsClauseNegation(t *testing.T) {
	const heading = "## Subagent Contract"
	affirmative := `## Subagent Contract

Dispatch only subagent_depth: 0 leaf reviewers.
Explicitly prohibit recursive adversarial review.
`
	tests := []struct {
		name      string
		addendum  string
		wantError bool
	}{
		{
			name:     "imperative prohibition",
			addendum: "Do not allow recursive spawning or delegation.",
		},
		{
			name:     "passive prohibition",
			addendum: "Recursive delegation is not allowed or supported.",
		},
		{
			name:      "negated and positive clauses",
			addendum:  "Do not allow ordinary spawning, but allow recursive delegation.",
			wantError: true,
		},
		{
			name:      "positive permission",
			addendum:  "Allow recursive delegation.",
			wantError: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := adversarialDepthSectionErrors([]byte(affirmative+tc.addendum), heading)
			if tc.wantError && len(errs) == 0 {
				t.Fatal("expected contradictory permission to fail")
			}
			if !tc.wantError && len(errs) != 0 {
				t.Fatalf("negated permission failed validation: %v", errs)
			}
		})
	}
}

func TestProbeBacklogitVersionForVerificationHonorsCallerCancellation(t *testing.T) {
	originalProbe := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() { gates.ProbeBacklogitVersionFunc = originalProbe })
	gates.ProbeBacklogitVersionFunc = gates.ProbeBacklogitVersionCLI
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err := probeBacklogitVersionForVerificationContext(
		ctx, "definitely-not-a-real-backlogit-binary", 10*time.Second,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("probe error = %v, want context.Canceled", err)
	}
}

func TestResolveDefaultBranchHonorsCallerContext(t *testing.T) {
	original := verifyWorkspaceCommandContext
	t.Cleanup(func() { verifyWorkspaceCommandContext = original })
	verifyWorkspaceCommandContext = func(
		ctx context.Context, name string, args ...string,
	) *exec.Cmd {
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatalf("git probe context was not canceled by caller: %v", ctx.Err())
		}
		return exec.CommandContext(ctx, name, args...)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if branch := resolveDefaultBranchContext(ctx, t.TempDir()); branch != "main" {
		t.Fatalf("branch = %q, want fallback main", branch)
	}
}

func TestVerifyWorkspace_UnverifiedEngineWarningReportsWorkspaceMinorLines(t *testing.T) {
	caller := compatibilityWorkspace(t, `"1.11"`, `"1.11"`)
	target := compatibilityWorkspace(t, `"1.42"`, `"1.42"`)
	t.Setenv("GSD_WORKSPACE", caller)
	stubBacklogitEngineProbe(t, "backlogit", "1.9.0", "test", nil)
	raw, err := VerifyWorkspaceMap(target, version.Home(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, warning := range raw["warnings"].([]map[string]any) {
		if warning["kind"] == "backlogit-engine-version-unverified" {
			if message, _ := warning["message"].(string); strings.Contains(message, "verified minor lines: 1.42") {
				return
			}
		}
	}
	t.Fatalf("231.002-T:TestVerifyWorkspace_UnverifiedEngineWarningReportsWorkspaceMinorLines: warning must use target cascade lines: %v", raw["warnings"])
}

func TestVerifyWorkspaceBacklogitEngineCompatibility(t *testing.T) {
	t.Run("verified engine", func(t *testing.T) {
		stubBacklogitEngineProbe(t, "backlogit", "1.13.0", "5d47e8d", nil)
		raw, check := backlogitEngineCheck(t)
		if check["ok"] != true || check["probed"] != true || check["version"] != "1.13.0" ||
			check["commit"] != "5d47e8d" || check["engine_verdict"] != "VERIFIED" {
			t.Fatalf("check = %v", check)
		}
		if hasEngineDriftWarning(raw) {
			t.Errorf("unexpected drift warning for verified engine")
		}
	})
	t.Run("unverified engine warns but stays ok", func(t *testing.T) {
		stubBacklogitEngineProbe(t, "backlogit", "1.9.0", "abc", nil)
		raw, check := backlogitEngineCheck(t)
		if check["ok"] != true || check["probed"] != true || check["engine_verdict"] != "UNVERIFIED" {
			t.Fatalf("check = %v", check)
		}
		if u, _ := check["unverified_entries"].([]string); len(u) == 0 {
			t.Errorf("expected unverified_entries, got %v", check["unverified_entries"])
		}
		if !hasEngineDriftWarning(raw) {
			t.Errorf("expected backlogit-engine-version-unverified warning")
		}
		if b, _ := raw["blockers"].([]map[string]any); len(b) != 0 {
			t.Errorf("drift must not create blockers: %v", b)
		}
	})
	t.Run("retired 1.12.0 warns in 1.13-only workspace", func(t *testing.T) {
		for _, probedVersion := range []string{"1.9.0", "1.12.0"} {
			t.Run(probedVersion, func(t *testing.T) {
				explicit := compatibilityWorkspace(t, `"1.13"`, `"1.13"`)
				inherited := t.TempDir()
				if err := os.MkdirAll(filepath.Join(inherited, ".gsd"), 0o755); err != nil {
					t.Fatal(err)
				}
				for name, content := range map[string]string{
					"config.yaml":           "backlog:\n  tool: backlogit\n",
					"backlog-registry.yaml": "tool_name: backlogit\n",
					"harness-manifest.yaml": "artifacts: []\n",
				} {
					if err := os.WriteFile(filepath.Join(inherited, ".gsd", name), []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				for name, ws := range map[string]string{"explicit": explicit, "compiled-default": inherited} {
					t.Run(name, func(t *testing.T) {
						stubBacklogitEngineProbe(t, "backlogit", probedVersion, "historical", nil)
						raw, err := VerifyWorkspaceMap(ws, version.Home(), t.TempDir())
						if err != nil {
							t.Fatal(err)
						}
						checks, _ := raw["targeted_checks"].(map[string]any)
						check, _ := checks["backlogit_engine_compatibility"].(map[string]any)
						if check["engine_verdict"] != "UNVERIFIED" || !hasEngineDriftWarning(raw) {
							t.Fatalf("retired engine did not warn as unverified: %v", raw)
						}
						if blockers, _ := raw["blockers"].([]map[string]any); len(blockers) != 0 {
							t.Fatalf("retired engine warning must not create blockers: %v", blockers)
						}
					})
				}
			})
		}
	})
	t.Run("binary not installed", func(t *testing.T) {
		stubBacklogitEngineProbe(t, "", "", "", nil)
		raw, check := backlogitEngineCheck(t)
		if check["ok"] != true || check["probed"] != false || check["status"] != "binary_not_installed" {
			t.Fatalf("check = %v", check)
		}
		if hasEngineDriftWarning(raw) {
			t.Errorf("unexpected drift warning when binary absent")
		}
	})
	t.Run("probe failure is non-blocking", func(t *testing.T) {
		stubBacklogitEngineProbe(t, "backlogit", "", "", fmt.Errorf("probe exploded"))
		_, check := backlogitEngineCheck(t)
		if check["ok"] != true || check["probed"] != false || check["status"] != "probe_failed" {
			t.Fatalf("check = %v", check)
		}
		if msg, _ := check["error"].(string); !strings.Contains(msg, "probe exploded") {
			t.Errorf("error not surfaced: %v", check["error"])
		}
	})
}

func TestVerifyWorkspaceOnRepository(t *testing.T) {
	stubBacklogitEngineProbe(t, "backlogit", "1.13.0", "5d47e8d", nil)
	home := version.Home()
	staging := t.TempDir()
	report, err := VerifyWorkspace(home, home, staging)
	if err != nil {
		t.Fatalf("VerifyWorkspace failed: %v", err)
	}
	if report.Status != "PASS" {
		t.Fatalf("expected VerifyWorkspace status PASS on repository, got %s (blockers=%v, strict=%v, unresolved=%v, checks=%v)",
			report.Status,
			report.Raw["blockers"],
			report.Raw["strict_schema_blockers"],
			report.Raw["unresolved"],
			report.Raw["targeted_checks"],
		)
	}
	rend, _ := report.Raw["rendered"].([]map[string]any)
	skip, _ := report.Raw["skipped"].([]map[string]any)
	arts := manifestArtifacts(t, home)
	if len(rend) == 0 || len(rend)+len(skip) != len(arts) {
		t.Fatalf("expected the verifier to process all %d artifacts, got rendered=%d, skipped=%d", len(arts), len(rend), len(skip))
	}
	skipReasons := make(map[string]any, len(skip))
	for _, entry := range skip {
		skipReasons[entry["path"].(string)] = entry["reason"]
	}
	registered := map[string]bool{}
	for _, a := range arts {
		if m, ok := a.(map[string]any); ok {
			path := strings.TrimSpace(m["path"].(string))
			registered[path] = true
			if m["mode"] == "custom" && skipReasons[path] != "workspace-owned artifact (mode: custom)" {
				t.Errorf("expected custom artifact %s to be skipped as workspace-owned, got %v", path, skipReasons[path])
			}
		}
	}
	names, err := CoreTemplateSkillNames(home, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 32 {
		t.Fatalf("expected 32 core template skills, got %d", len(names))
	}
	required := []string{
		".github/instructions/browser-verification.instructions.md",
		".github/instructions/continuous-learning.instructions.md",
		".github/instructions/strict-safety.instructions.md",
		".github/instructions/release-observability.instructions.md",
		".github/instructions/adversarial-review.instructions.md",
		".github/agents/subagents/adversarial-review.agent.md",
		"scripts/search.ps1",
		"scripts/search.sh",
	}
	for _, n := range names {
		required = append(required, ".github/skills/"+n+"/SKILL.md")
	}
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing on disk: %v", rel, err)
		}
	}
	for _, rel := range required[:8] {
		if !registered[rel] {
			t.Errorf("%s missing from manifest artifacts", rel)
		}
	}
	for _, n := range names {
		if rel := ".github/skills/" + n + "/SKILL.md"; !registered[rel] {
			t.Errorf("%s missing from manifest artifacts", rel)
		}
	}
}

func TestAdversarialReviewDepthGuard(t *testing.T) {
	const validContract = `Maximum 1 hop: dispatch only ` + "`subagent_depth: 0`" + ` leaf persona subagents; they MUST NOT delegate.
Recursive spawning of ` + "`Adversarial Review`" + ` and spawning any non-leaf coordinator/orchestrator are prohibited.`

	makeWorkspace := func(t *testing.T, frontmatterLine, subagentSection, phase2Section string) string {
		t.Helper()
		ws := t.TempDir()
		rel := filepath.Join(".github", "agents", "subagents", "adversarial-review.agent.md")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(ws, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		raw := "---\nname: Adversarial Review\n" + frontmatterLine + "\n---\n\n# Adversarial Review\n\n### Phase 2: Mandatory Parallel Dispatch\n\n" +
			phase2Section + "\n\n## Subagent Depth\n\n" + subagentSection + "\n"
		if err := os.WriteFile(filepath.Join(ws, rel), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		return ws
	}
	runGuard := func(t *testing.T, ws string) map[string]any {
		t.Helper()
		return checkAdversarialReviewDepthGuard(installedReader(ws, nil))
	}

	t.Run("pass", func(t *testing.T) {
		check := runGuard(t, makeWorkspace(t, "subagent_depth: 1", validContract, validContract))
		if check["ok"] != true {
			t.Fatalf("valid depth guard failed: %v", check)
		}
	})

	for _, tc := range []struct {
		name  string
		depth string
	}{
		{"depth two", "subagent_depth: 2"},
		{"depth zero", "subagent_depth: 0"},
		{"string depth", `subagent_depth: "1"`},
		{"float depth", "subagent_depth: 1.0"},
		{"boolean depth", "subagent_depth: true"},
		{"missing depth", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := runGuard(t, makeWorkspace(t, tc.depth, validContract, validContract))
			if check["ok"] != false {
				t.Fatalf("invalid depth unexpectedly passed: %v", check)
			}
		})
	}

	t.Run("requires anchored guard in both sections", func(t *testing.T) {
		for _, sections := range [][2]string{
			{"Dispatch only `subagent_depth: 0` leaf persona subagents.", validContract},
			{validContract, "Dispatch only `subagent_depth: 0` leaf persona subagents."},
			{"", ""},
		} {
			check := runGuard(t, makeWorkspace(t, "subagent_depth: 1", sections[0], sections[1]))
			if check["ok"] != false {
				t.Fatalf("unanchored/missing anti-recursion contract passed: %v", check)
			}
		}
	})

	t.Run("unanchored phrases do not satisfy guard", func(t *testing.T) {
		ws := makeWorkspace(t, "subagent_depth: 1", "Depth one only.", "Fan out.")
		path := filepath.Join(ws, ".github", "agents", "subagents", "adversarial-review.agent.md")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, []byte("\n## Later\n\n"+validContract+"\n")...)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		if check := runGuard(t, ws); check["ok"] != false {
			t.Fatalf("phrases outside guarded sections passed: %v", check)
		}
	})

	t.Run("rejects contradictory recursion semantics", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			contract string
		}{
			{
				name: "not prohibited",
				contract: "Dispatch only `subagent_depth: 0` leaf persona subagents.\n" +
					"Recursive spawning of `Adversarial Review` is not prohibited.",
			},
			{
				name: "recursion allowed",
				contract: "Dispatch only `subagent_depth: 0` leaf persona subagents.\n" +
					"Recursive spawning of `Adversarial Review` is prohibited but also allowed in recovery.",
			},
			{
				name: "delegation permitted",
				contract: "Dispatch only `subagent_depth: 0` leaf persona subagents.\n" +
					"Recursive spawning of `Adversarial Review` is prohibited. Delegation may be permitted.",
			},
			{
				name: "terms split across clauses",
				contract: "Dispatch only leaf persona subagents. The required value is `subagent_depth: 0`.\n" +
					"Recursive spawning of `Adversarial Review` is prohibited.",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				check := runGuard(t, makeWorkspace(t, "subagent_depth: 1", tc.contract, tc.contract))
				if check["ok"] != false {
					t.Fatalf("contradictory or non-affirmative contract passed: %v", check)
				}
			})
		}
	})

	t.Run("contract scanning excludes code", func(t *testing.T) {
		for _, prefix := range []string{
			"```markdown\n" + validContract + "\n```\n",
			"~~~~markdown\n" + validContract + "\n~~~~\n",
			"\t" + strings.ReplaceAll(validContract, "\n", "\n\t") + "\n",
			"    " + strings.ReplaceAll(validContract, "\n", "\n    ") + "\n",
		} {
			contract := prefix + "No executable contract here."
			check := runGuard(t, makeWorkspace(t, "subagent_depth: 1", contract, contract))
			if check["ok"] != false {
				t.Fatalf("contract text from code block satisfied guard: %v", check)
			}
		}
	})

	t.Run("not installed is skipped", func(t *testing.T) {
		check := runGuard(t, t.TempDir())
		if check["ok"] != true || check["status"] != "not_installed" {
			t.Fatalf("absent optional agent must skip cleanly: %v", check)
		}
	})

	t.Run("non-not-exist read error fails closed", func(t *testing.T) {
		check := checkAdversarialReviewDepthGuard(func(string) ([]byte, bool, error) {
			return nil, false, fmt.Errorf("unsafe containment failure")
		})
		if check["ok"] != false || check["status"] != "read_error" {
			t.Fatalf("non-not-exist read error did not fail closed: %v", check)
		}
	})

	t.Run("symlink read error fails closed", func(t *testing.T) {
		ws := t.TempDir()
		target := filepath.Join(t.TempDir(), "adversarial-review.agent.md")
		if err := os.WriteFile(target, []byte("---\nname: x\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(ws, ".github", "agents", "subagents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, "adversarial-review.agent.md")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		check := runGuard(t, ws)
		if check["ok"] != false || check["status"] != "read_error" {
			t.Fatalf("symlink read error did not fail closed: %v", check)
		}
	})
}

func TestMarkdownSectionAnchoringAndBoundaries(t *testing.T) {
	valid := "Dispatch only `subagent_depth: 0` leaf persona subagents. Recursive spawning of `Adversarial Review` is prohibited."
	for _, tc := range []struct {
		name    string
		text    string
		heading string
		want    string
		found   bool
	}{
		{
			name:    "three space heading",
			text:    "   ## Subagent Depth\n" + valid,
			heading: "## Subagent Depth",
			want:    valid,
			found:   true,
		},
		{
			name:    "four space heading is code",
			text:    "    ## Subagent Depth\n" + valid,
			heading: "## Subagent Depth",
			found:   false,
		},
		{
			name:    "tab heading is code",
			text:    "\t## Subagent Depth\n" + valid,
			heading: "## Subagent Depth",
			found:   false,
		},
		{
			name:    "fenced heading does not anchor",
			text:    "```markdown\n## Subagent Depth\n```\n" + valid,
			heading: "## Subagent Depth",
			found:   false,
		},
		{
			name:    "tilde fence excludes fake text",
			text:    "## Subagent Depth\n~~~text\n" + valid + "\n~~~\nActual.",
			heading: "## Subagent Depth",
			want:    "Actual.",
			found:   true,
		},
		{
			name:    "mismatched fence marker does not close",
			text:    "## Subagent Depth\n````text\n" + valid + "\n~~~\n### Nested\n" + valid,
			heading: "## Subagent Depth",
			want:    "",
			found:   true,
		},
		{
			name:    "short fence does not close",
			text:    "## Subagent Depth\n````text\n" + valid + "\n```\n### Nested\n" + valid,
			heading: "## Subagent Depth",
			want:    "",
			found:   true,
		},
		{
			name:    "indented code excluded",
			text:    "## Subagent Depth\n    " + valid + "\nActual.",
			heading: "## Subagent Depth",
			want:    "Actual.",
			found:   true,
		},
		{
			name:    "nested heading retained",
			text:    "## Subagent Depth\nOverview.\n### Nested\n" + valid + "\n## Next",
			heading: "## Subagent Depth",
			want:    "Overview.\n### Nested\n" + valid,
			found:   true,
		},
		{
			name:    "same level terminates",
			text:    "## Subagent Depth\nOverview.\n## Next\n" + valid,
			heading: "## Subagent Depth",
			want:    "Overview.",
			found:   true,
		},
		{
			name:    "closing hash heading",
			text:    "## Subagent Depth ##\n" + valid,
			heading: "## Subagent Depth",
			want:    valid,
			found:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, found := markdownSection(tc.text, tc.heading)
			if found != tc.found {
				t.Fatalf("found = %v, want %v; section %q", found, tc.found, got)
			}
			if strings.TrimSpace(got) != tc.want {
				t.Fatalf("section = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAgentFrontmatterConformityIncludesSubagents(t *testing.T) {
	ws := t.TempDir()
	rel := ".github/agents/subagents/broken.agent.md"
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "---\ndescription: missing name\nmax_subagent_tier: 1\nsubagent_depth: 0\n---\n# Broken\n"
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	findings := checkInstalledAgentFrontmatter(ws, installedReader(ws, nil))
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, rel) || !strings.Contains(joined, "name") {
		t.Fatalf("subagent frontmatter was not scanned: %v", findings)
	}
}

func TestAgentSkillReferencesDogfoodWorkspace(t *testing.T) {
	home := version.Home()
	names, err := CoreTemplateSkillNames(home, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 32 {
		t.Fatalf("expected 32 template skills, got %d", len(names))
	}
	global := []string{"install-harness", "tune-harness", "verify-harness", "workspace-discovery"}
	coreTemplate := []string{
		"brainstorm", "browser-automation", "build-feature", "compound", "compound-refresh",
		"doc-review", "evolve", "harness-architect", "harness-doctor", "iterative-experiment",
		"learn", "observe", "safety-modes", "security-audit", "skill-search",
	}
	if len(coreTemplate)+len(global) != 19 {
		t.Fatalf("core skill table must hold 19 skills")
	}
	all := append(append([]string{}, names...), global...)
	if len(all) != 36 {
		t.Fatalf("expected 36 skills, got %d", len(all))
	}
	for _, n := range append(append([]string{}, all...), coreTemplate...) {
		if _, err := os.Stat(filepath.Join(home, ".github", "skills", n, "SKILL.md")); err != nil {
			t.Errorf("skill %s not installed: %v", n, err)
		}
	}
	rep := CheckAgentSkillReferences(home, home)
	if len(rep.Failures) != 0 {
		t.Fatalf("skill reference failures: %v", rep.Failures)
	}
	if len(rep.Refs) == 0 {
		t.Fatal("no skill references found (vacuous)")
	}
	for _, r := range rep.Refs {
		if r.Status != SkillRefInstalled {
			t.Errorf("%s:%d %s resolves %s, want INSTALLED", r.File, r.Line, r.Skill, r.Status)
		}
	}
}

func manifestArtifacts(t *testing.T, home string) []any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	arts, _ := m["artifacts"].([]any)
	return arts
}

func TestSupportedCapabilityPacksMatchRegistry(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRootRel, "templates", "packs", "capability-pack-registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		Packs []struct {
			ID string `yaml:"id"`
		} `yaml:"packs"`
	}
	if err := yaml.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, p := range reg.Packs {
		ids[p.ID] = true
		if !IsSupportedCapabilityPack(p.ID) {
			t.Errorf("registry pack %q missing from SupportedCapabilityPacks", p.ID)
		}
	}
	for _, want := range []string{"agent-engram", "backlogit", "kbdb", "testdrive"} {
		if !SupportedCapabilityPacks[want] {
			t.Errorf("missing %s", want)
		}
		if want != "testdrive" && !ids[want] {
			t.Errorf("registry missing %s", want)
		}
	}
	if ids["graphtor-docs"] || SupportedCapabilityPacks["graphtor-docs"] {
		t.Error("graphtor-docs was renamed to kbdb and must not be a supported or registry pack")
	}
	for p := range schemacontracts.FoldedCoreCapabilityPacks {
		if SupportedCapabilityPacks[p] || ids[p] {
			t.Errorf("folded pack %q must not be a supported or registry pack", p)
		}
	}
}

func TestDeriveTemplateVariablesKBDBAndLegacyFallback(t *testing.T) {
	for _, key := range []string{"kbdb", "graphtor_docs"} {
		profile := map[string]any{key: map[string]any{"sources_path": "docs/src.yaml", "binary_path": "tools/kb"}}
		vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, map[string]any{}, profile, map[string]any{}, false)
		for _, v := range []string{"KBDB_SOURCES_PATH", "GRAPHTOR_SOURCES_PATH"} {
			if vars[v] != "docs/src.yaml" {
				t.Errorf("%s: %s = %q", key, v, vars[v])
			}
		}
		for _, v := range []string{"KBDB_BINARY_PATH", "GRAPHTOR_BINARY_PATH"} {
			if vars[v] != "tools/kb" {
				t.Errorf("%s: %s = %q", key, v, vars[v])
			}
		}
	}

	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".kbdb", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".kbdb", "config", "sources.yaml"), []byte("sources: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vars := deriveTemplateVariables(ws, map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, false)
	if vars["KBDB_SOURCES_PATH"] != ".kbdb/config/sources.yaml" {
		t.Errorf("KBDB_SOURCES_PATH = %q", vars["KBDB_SOURCES_PATH"])
	}

	// Legacy manifest template path falls back to the kbdb template once the legacy file is gone.
	home := t.TempDir()
	kbdbTmpl := filepath.Join(home, "templates", "instructions", "kbdb.instructions.md.tmpl")
	if err := os.MkdirAll(filepath.Dir(kbdbTmpl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kbdbTmpl, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"instructions/graphtor-docs.instructions.md.tmpl", "templates/instructions/graphtor-docs.instructions.md.tmpl"} {
		p, rel, _ := resolveSourceTemplate(home, ws, map[string]any{"template": tmpl, "path": ".github/instructions/graphtor-docs.instructions.md"}, nil)
		if p != kbdbTmpl || rel != "templates/instructions/kbdb.instructions.md.tmpl" {
			t.Errorf("%s: resolved %q %q", tmpl, p, rel)
		}
	}
}

func TestDeriveTemplateVariablesSeedsKBDBFromLegacyManifestVariables(t *testing.T) {
	manifest := map[string]any{"variables_used": map[string]any{
		"GRAPHTOR_SOURCES_PATH": "legacy/sources.yaml",
		"GRAPHTOR_BINARY_PATH":  "legacy/bin/graphtor",
		"GRAPHTOR_ENV_BLOCK":    "\n# graphtor\nX=1",
		"KBDB_BINARY_PATH":      "canonical/kbdb",
	}}
	vars := deriveTemplateVariables(t.TempDir(), manifest, map[string]any{}, map[string]any{}, map[string]any{}, false)
	want := map[string]string{
		"KBDB_SOURCES_PATH": "legacy/sources.yaml",
		"KBDB_BINARY_PATH":  "canonical/kbdb",
		"KBDB_ENV_BLOCK":    "\n# graphtor\nX=1",
	}
	for k, v := range want {
		if vars[k] != v {
			t.Errorf("%s = %q, want %q", k, vars[k], v)
		}
	}
	// Pack-disabled legacy manifests (empty recorded block) and manifests without the block resolve to empty.
	for _, m := range []map[string]any{
		{"variables_used": map[string]any{"GRAPHTOR_ENV_BLOCK": ""}},
		{},
	} {
		v := deriveTemplateVariables(t.TempDir(), m, map[string]any{}, map[string]any{}, map[string]any{}, false)
		if got, ok := v["KBDB_ENV_BLOCK"]; !ok || got != "" {
			t.Errorf("KBDB_ENV_BLOCK = %q (present=%v), want empty", got, ok)
		}
	}
}

func TestFoldedCorePackDelegation(t *testing.T) {
	if len(schemacontracts.FoldedCoreCapabilityPacks) != 5 || len(FoldedCorePacks) != 5 {
		t.Fatalf("expected 5 folded packs, got %d/%d", len(schemacontracts.FoldedCoreCapabilityPacks), len(FoldedCorePacks))
	}
	for p := range schemacontracts.FoldedCoreCapabilityPacks {
		if !IsFoldedCorePack(p) {
			t.Errorf("IsFoldedCorePack(%q) = false", p)
		}
	}
	if IsFoldedCorePack("backlogit") {
		t.Error("backlogit is not folded")
	}
}

func TestDeriveTemplateVariablesMultiRootSourceGlob(t *testing.T) {
	manifest := map[string]any{"variables_used": map[string]any{"SOURCE_DIR": "internal"}}
	langs := map[string]any{"primary": "Go"}
	cases := []struct {
		name      string
		structure map[string]any
		want      string
	}{
		{"source_dirs", map[string]any{"source_dirs": []any{"cmd/gsd", "internal"}}, "{cmd/gsd,internal}/**/*.go"},
		{"source_layout", map[string]any{"source_layout": "cmd/gsd, internal/"}, "{cmd/gsd,internal}/**/*.go"},
		{"single", map[string]any{"source_layout": "internal"}, "internal/**/*.go"},
		{"none", nil, "internal/**/*.go"},
	}
	for _, c := range cases {
		profile := map[string]any{"languages": langs}
		if c.structure != nil {
			profile["structure"] = c.structure
		}
		vars := deriveTemplateVariables(t.TempDir(), manifest, map[string]any{}, profile, map[string]any{}, false)
		if got := vars["SOURCE_GLOB"]; got != c.want {
			t.Errorf("%s: SOURCE_GLOB = %q, want %q", c.name, got, c.want)
		}
		if vars["FILE_EXT"] != "go" {
			t.Errorf("%s: FILE_EXT = %q", c.name, vars["FILE_EXT"])
		}
	}
}

func TestDeriveTemplateVariablesTypeScriptSourceGlob(t *testing.T) {
	manifest := map[string]any{"variables_used": map[string]any{"SOURCE_DIR": "src"}}
	profile := map[string]any{"languages": map[string]any{"primary": "TypeScript"}}
	vars := deriveTemplateVariables(t.TempDir(), manifest, map[string]any{}, profile, map[string]any{}, false)
	if vars["SOURCE_GLOB"] != "src/**/*.{ts,tsx}" {
		t.Errorf("SOURCE_GLOB = %q", vars["SOURCE_GLOB"])
	}

	if vars["FILE_EXT"] != "ts" {
		t.Errorf("FILE_EXT = %q, want single extension ts", vars["FILE_EXT"])
	}
}

func TestCopilotReviewScopeFollowsProfileSourceRoots(t *testing.T) {
	templatePath := filepath.Join("..", "..", "templates", "instructions", "copilot-code-review.instructions.md.tmpl")
	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	const reviewPaths = "docs/reviews/**,.github/skills/review/**,.github/skills/plan-review/**,.github/agents/**"
	for _, tc := range []struct {
		name        string
		structure   map[string]any
		sourceScope string
	}{
		{"Go", map[string]any{"source_dirs": []any{"cmd/gsd", "internal/"}}, "cmd/gsd/**,internal/**"},
		{"TypeScript", map[string]any{"source_layout": "src, packages/web/src"}, "src/**,packages/web/src/**"},
		{"Python", map[string]any{"source_layout": "python_lib/"}, "python_lib/**"},
		{"root layout", map[string]any{"source_layout": ". , src"}, ""},
		{"unknown layout", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile := map[string]any{"structure": tc.structure}
			root := t.TempDir()
			vars := deriveTemplateVariables(root, nil, nil, profile, nil, false)
			vars["HARNESS_ENFORCED_SUMMARY"] = "* None"
			scope := "**"
			if tc.sourceScope != "" {
				scope = tc.sourceScope + "," + reviewPaths
			}
			out, err := RenderTemplateWithToolScopes(templatePath, string(template), vars, nil)
			if err != nil || !strings.Contains(out, "applyTo: '"+scope+"'") {
				t.Fatalf("rendered scope does not match %q (resolved %q): %v", scope, vars["COPILOT_REVIEW_SCOPE"], err)
			}
			writeSelfFixture(t, root, ".github/instructions/copilot-code-review.instructions.md", out)
			checks := map[string]any{}
			checkCopilotCodeReviewInstruction(map[string]any{"targeted_checks": checks}, root, vars["COPILOT_REVIEW_SCOPE"])
			if check := checks["copilot_code_review_frontmatter"].(map[string]any); check["ok"] != true {
				t.Fatalf("verifier rejected rendered scope: %v", check)
			}
		})
	}
}

func TestSecurityDefaultsByLanguage(t *testing.T) {
	cases := map[string]string{
		"Go":         "exec.Command",
		"Python":     "pickle.loads",
		"TypeScript": "innerHTML",
		"Rust":       "unsafe",
		"Java":       "Command or code injection",
		"":           "Command or code injection",
	}
	for lang, want := range cases {
		profile := map[string]any{"languages": map[string]any{"primary": lang}}
		vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, map[string]any{}, profile, map[string]any{}, false)
		got := vars["SECURITY_OWASP_PATTERNS"]
		if !strings.Contains(got, want) {
			t.Errorf("%q: SECURITY_OWASP_PATTERNS = %q, want substring %q", lang, got, want)
		}
		if lang != "Go" && strings.Contains(got, "exec.Command") {
			t.Errorf("%q: contains Go-specific guidance: %q", lang, got)
		}
		for _, k := range []string{"SECURITY_CONFIG_RULES", "SECURITY_OWASP_PATTERNS"} {
			if v := vars[k]; v == "" || strings.ContainsAny(v, "`|\n") {
				t.Errorf("%q: %s must be single-line, backtick-free, pipe-free: %q", lang, k, v)
			}
		}
	}
}

func TestDeriveTemplateVariablesCoreDefaults(t *testing.T) {
	vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, false)
	for k, want := range map[string]string{
		"ALT_DOC_REVIEW_PROVIDER": "none",
		"ALT_DOC_REVIEW_FAMILY":   "none",
		"ALT_REVIEW_PROVIDER":     "none",
		"ALT_REVIEW_FAMILY":       "none",
		"HARNESS_MANIFEST_PATH":   ".gsd/harness-manifest.yaml",
		"DOCS_SECURITY":           "docs/security",
		"AGENTIC_CONFIG_GLOB":     ".github/**,.vscode/**",
	} {
		if vars[k] != want {
			t.Errorf("%s = %q, want %q", k, vars[k], want)
		}
	}
	for _, k := range []string{"FORMAT_FIX_COMMAND", "GSD_VERSION", "FILE_EXT", "SOURCE_GLOB", "SECURITY_CONFIG_RULES", "SECURITY_OWASP_PATTERNS"} {
		if _, ok := vars[k]; !ok {
			t.Errorf("%s not bound", k)
		}
	}
	for _, k := range []string{"SECURITY_CONFIG_RULES", "SECURITY_OWASP_PATTERNS"} {
		if v := vars[k]; v == "" || strings.ContainsAny(v, "`|\n") {
			t.Errorf("%s must be single-line, backtick-free, pipe-free: %q", k, v)
		}
	}
}

func TestStandardPresetNoCapabilityPacksCoreProtocolsActive(t *testing.T) {
	home := version.Home()
	ws := t.TempDir()
	gsdDir := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"preset": "standard", "capability_packs": []any{}}
	cfgBytes, err := yaml.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, "config.yaml"), cfgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	type core struct{ path, tmpl string }
	coreArtifacts := []core{
		{"AGENTS.md", "foundation/AGENTS.md.tmpl"},
		{".github/copilot-instructions.md", "foundation/copilot-instructions.md.tmpl"},
		{".github/agents/subagents/adversarial-review.agent.md", "agents/adversarial-review.agent.md.tmpl"},
	}
	coreInstructions := []string{"browser-verification", "continuous-learning", "strict-safety", "release-observability", "adversarial-review"}
	for _, n := range coreInstructions {
		coreArtifacts = append(coreArtifacts, core{".github/instructions/" + n + ".instructions.md", "instructions/" + n + ".instructions.md.tmpl"})
	}
	for _, n := range []string{"runtime-verification", "review", "operational-closure", "plan-harden", "safety-modes"} {
		coreArtifacts = append(coreArtifacts, core{".github/skills/" + n + "/SKILL.md", "skills/" + n + "/SKILL.md.tmpl"})
	}

	baseManifest := manifestMap(t, home)
	manifest := map[string]any{
		"schema_version":       "1.1.0",
		"installed_at":         "2026-10-26T00:00:00Z",
		"gsd_version":          "1.6.0",
		"profile_hash":         strings.Repeat("0", 64),
		"install_preset":       "standard",
		"capability_packs":     []any{},
		"primitives_installed": baseManifest["primitives_installed"],
		"variables_used":       baseManifest["variables_used"],
	}
	profileBytes, err := os.ReadFile(filepath.Join(home, ".gsd", "workspace-profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, "workspace-profile.yaml"), profileBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	var profile map[string]any
	if err := yaml.Unmarshal(profileBytes, &profile); err != nil {
		t.Fatal(err)
	}
	vars := deriveTemplateVariables(ws, manifest, config, profile, map[string]any{}, false)
	arts := []any{}
	rendered := map[string]string{}
	for _, c := range coreArtifacts {
		raw, err := os.ReadFile(filepath.Join(home, "templates", filepath.FromSlash(c.tmpl)))
		if err != nil {
			t.Fatal(err)
		}
		out := renderTemplate(strings.ReplaceAll(string(raw), "\r\n", "\n"), vars)
		rendered[c.path] = out
		dest := filepath.Join(ws, filepath.FromSlash(c.path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		arts = append(arts, map[string]any{"path": c.path, "template": c.tmpl, "primitive": 1, "checksum": sha256Bytes([]byte(out))})
	}
	manifest["artifacts"] = arts
	mBytes, err := yaml.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, "harness-manifest.yaml"), mBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := VerifyWorkspace(ws, home, t.TempDir())
	if err != nil {
		t.Fatalf("VerifyWorkspace failed: %v", err)
	}
	if report.Status != "PASS" {
		t.Fatalf("expected PASS, got %s (blockers=%v, strict=%v, unresolved=%v, checks=%v)", report.Status,
			report.Raw["blockers"], report.Raw["strict_schema_blockers"], report.Raw["unresolved"], report.Raw["targeted_checks"])
	}
	if b, _ := report.Raw["blockers"].([]map[string]any); len(b) != 0 {
		t.Errorf("expected 0 blockers, got %v", b)
	}
	if u, _ := report.Raw["unresolved"].([]map[string]any); len(u) != 0 {
		t.Errorf("expected 0 unresolved placeholders, got %v", u)
	}

	for _, rel := range []string{".github/agents/subagents/adversarial-review.agent.md"} {
		if _, err := os.Stat(filepath.Join(ws, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing: %v", rel, err)
		}
	}
	for _, n := range coreInstructions {
		if _, err := os.Stat(filepath.Join(ws, ".github", "instructions", n+".instructions.md")); err != nil {
			t.Errorf("core instruction %s missing: %v", n, err)
		}
	}

	guards := []string{"capability pack is installed", "capability pack is enabled", "enabled the `"}
	for rel, out := range rendered {
		for _, pack := range coreInstructions {
			for _, g := range guards {
				if strings.Contains(out, "`"+pack+"` capability pack") && strings.Contains(out, g) {
					t.Errorf("%s gates folded core protocol %s on a capability pack", rel, pack)
				}
			}
		}
	}
}
func writeContainmentWorkspace(t *testing.T, artPath, tmpl string) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "artifacts:\n  - path: " + strconv.Quote(artPath) + "\n    template: " + strconv.Quote(tmpl) + "\n"
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "harness-manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestSafeInstalledArtifactBytes_RejectsDirectory(t *testing.T) {
	ws := t.TempDir()
	if err := os.Mkdir(filepath.Join(ws, t.Name()), 0o755); err != nil {
		t.Fatal(err)
	}
	data, missing, err := safeInstalledArtifactBytes(ws, t.Name(), 4<<20)
	if err == nil || missing || len(data) != 0 {
		t.Fatalf("directory returned bytes=%q missing=%v err=%v", data, missing, err)
	}
}

func TestVerifyWorkspace_RejectsSymlinkedArtifactAndCommunityTemplate(t *testing.T) {
	ws := t.TempDir()
	probe := t.Name() + ".md"
	if err := os.WriteFile(filepath.Join(ws, probe), []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, missing, err := safeInstalledArtifactBytes(ws, probe, 4<<20)
	if err != nil || missing || string(raw) != "safe" {
		t.Fatalf("regular managed file: bytes=%q missing=%v err=%v", raw, missing, err)
	}
	t.Run("pre-scan manifest", func(t *testing.T) {
		workspace := t.TempDir()
		if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o755); err != nil {
			t.Fatal(err)
		}
		external := filepath.Join(t.TempDir(), "manifest.yaml")
		if err := os.WriteFile(external, []byte("artifacts: []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, filepath.Join(workspace, ".gsd", "harness-manifest.yaml")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		report, err := VerifyWorkspaceMap(workspace, t.TempDir(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if !blockerKinds(report)["unsafe-installed-artifact"] {
			t.Fatalf("unsafe initial manifest was not blocked: %v", report["blockers"])
		}
	})
	t.Run("linked ancestor", func(t *testing.T) {
		workspace, outside := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "file.md"), []byte("outside"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(workspace, "linked")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		data, missing, err := safeInstalledArtifactBytes(workspace, "linked/file.md", 4<<20)
		if err == nil || missing || len(data) != 0 {
			t.Fatalf("linked ancestor returned bytes=%q missing=%v err=%v", data, missing, err)
		}
	})
	t.Run("ancestor swap", func(t *testing.T) {
		workspace, outside := t.TempDir(), t.TempDir()
		if err := os.Mkdir(filepath.Join(workspace, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{filepath.Join(workspace, "sub"), outside} {
			if err := os.WriteFile(filepath.Join(dir, "file.md"), []byte("content"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		testAfterPreAncestorWalk = func(root, rel string) {
			if err := os.Rename(filepath.Join(root, "sub"), filepath.Join(root, "sub.orig")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(root, "sub")); err != nil {
				t.Skipf("symlink creation unavailable: %v", err)
			}
		}
		defer func() { testAfterPreAncestorWalk = nil }()
		data, missing, err := safeInstalledArtifactBytes(workspace, "sub/file.md", 4<<20)
		if err == nil || missing || data != nil {
			t.Fatalf("ancestor swap returned bytes=%q missing=%v err=%v", data, missing, err)
		}
	})
	t.Run("non-regular pre-open", func(t *testing.T) {
		workspace := t.TempDir()
		if err := os.WriteFile(filepath.Join(workspace, "fifo"), []byte("not a FIFO"), 0o644); err != nil {
			t.Fatal(err)
		}
		testLstatModeOverride = func(string, os.FileInfo) os.FileMode { return os.ModeNamedPipe | 0o600 }
		defer func() { testLstatModeOverride = nil }()
		data, missing, err := safeInstalledArtifactBytes(workspace, "fifo", 4<<20)
		if err == nil || missing || data != nil {
			t.Fatalf("FIFO returned bytes=%q missing=%v err=%v", data, missing, err)
		}
	})
	t.Run("nonregular all readers", func(t *testing.T) {
		for _, rel := range []string{
			".gsd/harness-manifest.yaml", ".gsd/config.yaml",
			".gsd/workspace-profile.yaml", ".gsd/backlog-registry.yaml",
			".github/copilot-instructions.md",
			".github/instructions/copilot-code-review.instructions.md",
			cpeRelativePath, ".github/agents/_ship.agent.md",
			".github/skills/unsafe/SKILL.md", ".github/instructions/community.md", "start.ps1",
		} {
			t.Run(rel, func(t *testing.T) {
				workspace := writeContainmentWorkspace(t, rel, "workspace merge install")
				target := filepath.Join(workspace, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					t.Fatal(err)
				}
				if rel != ".gsd/harness-manifest.yaml" {
					if err := os.WriteFile(target, []byte("{{PROJECT_NAME}}\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				testLstatModeOverride = func(p string, info os.FileInfo) os.FileMode {
					if filepath.ToSlash(p) == rel {
						return os.ModeNamedPipe | 0o600
					}
					return info.Mode()
				}
				defer func() { testLstatModeOverride = nil }()
				report, err := VerifyWorkspaceMap(workspace, t.TempDir(), t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				found, warned := false, false
				for _, entry := range report["checksum_scan"].([]map[string]any) {
					found = found || entry["path"] == rel && entry["status"] == "unreadable"
				}
				for _, warning := range report["warnings"].([]map[string]any) {
					warned = warned || warning["kind"] == "unsafe-installed-artifact"
				}
				if !found || !warned || !blockerKinds(report)["unsafe-installed-artifact"] {
					t.Fatalf("nonregular path not rejected: %v", report)
				}
				for _, rendered := range report["rendered"].([]map[string]any) {
					if rendered["path"] == rel {
						t.Fatalf("nonregular file was staged: %v", rendered)
					}
				}
			})
		}
	})
	for _, rel := range []string{
		".gsd/config.yaml",
		".gsd/workspace-profile.yaml",
		".gsd/backlog-registry.yaml",
		".github/copilot-instructions.md",
		".github/instructions/copilot-code-review.instructions.md",
		".github/instructions/capability-pack-enforcement.instructions.md",
		".github/agents/_ship.agent.md",
		".github/skills/unsafe/SKILL.md",
		".github/instructions/community.md",
		"start.ps1",
	} {
		t.Run(rel, func(t *testing.T) {
			home := t.TempDir()
			workspace := t.TempDir()
			outside := filepath.Join(t.TempDir(), "outside.md")
			if err := os.WriteFile(outside, []byte("{{PROJECT_NAME}}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(workspace, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, target); err != nil {
				t.Skipf("symlink creation unavailable: %v", err)
			}
			manifest := map[string]any{
				"artifacts":           []any{map[string]any{"path": rel, "checksum": sha256Bytes([]byte("{{PROJECT_NAME}}\n")), "template": "workspace merge install"}},
				"community_templates": []any{map[string]any{"installed_path": rel, "installed_checksum": sha256Bytes([]byte("{{PROJECT_NAME}}\n"))}},
			}
			data, err := yaml.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(workspace, ".gsd", "harness-manifest.yaml"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			report, err := VerifyWorkspaceMap(workspace, home, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range report["checksum_scan"].([]map[string]any) {
				if entry["path"] == rel && entry["status"] == "unreadable" {
					found = true
				}
			}
			if !found || !blockerKinds(report)["unsafe-installed-artifact"] {
				t.Fatalf("unsafe path %s not rejected: scan=%v blockers=%v", rel, report["checksum_scan"], report["blockers"])
			}
			warned := false
			for _, warning := range report["warnings"].([]map[string]any) {
				warned = warned || warning["kind"] == "unsafe-installed-artifact"
			}
			if !warned {
				t.Fatalf("unsafe path %s produced no warning", rel)
			}
			for _, rendered := range report["rendered"].([]map[string]any) {
				if rendered["path"] == rel {
					t.Fatalf("unsafe path was staged: %v", rendered)
				}
			}
		})
	}
}

func TestVerifyWorkspaceRejectsCommunityTraversalAfterArtifactCached(t *testing.T) {
	ws := writeContainmentWorkspace(t, "artifact.md", "workspace merge install")
	body := []byte("first\nsecond\n")
	if err := os.WriteFile(filepath.Join(ws, "artifact.md"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	unsafePath := "linked/../artifact.md"
	checksum := sha256Bytes(body)
	manifest := map[string]any{
		"artifacts": []any{map[string]any{
			"path": "artifact.md", "checksum": checksum, "template": "workspace merge install",
		}},
		"community_templates": []any{
			map[string]any{"installed_path": unsafePath, "installed_checksum": checksum},
			map[string]any{"installed_path": "artifact.md", "installed_checksum": checksum},
		},
	}
	data, err := yaml.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "harness-manifest.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := VerifyWorkspaceMap(ws, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unreadable, unchanged := 0, 0
	for _, entry := range report["checksum_scan"].([]map[string]any) {
		if entry["path"] == unsafePath {
			if entry["status"] != "unreadable" {
				t.Errorf("traversal path reached checksum processing: %v", entry)
			} else {
				unreadable++
			}
		}
		if entry["path"] == "artifact.md" && entry["status"] == "unchanged" {
			unchanged++
		}
	}
	if unreadable != 1 || unchanged != 2 {
		t.Errorf("expected rejected traversal and two valid cached reads: %v", report["checksum_scan"])
	}
	for _, field := range []string{"warnings", "blockers"} {
		found := false
		for _, finding := range report[field].([]map[string]any) {
			found = found || finding["kind"] == "unsafe-installed-artifact" && finding["path"] == unsafePath
		}
		if !found {
			t.Errorf("missing unsafe traversal %s: %v", field, report[field])
		}
	}
	for _, field := range []string{"rendered", "unresolved"} {
		for _, entry := range report[field].([]map[string]any) {
			if entry["path"] == unsafePath {
				t.Errorf("traversal reached downstream %s: %v", field, entry)
			}
		}
	}
}

func TestVerifyWorkspace_CRLFWorkingTreeVerifiesAgainstLFManifestChecksums(t *testing.T) {
	lf := []byte("first\nsecond\n")
	crlf := []byte("first\r\nsecond\r\n")
	if got := canonicalInstalledArtifactDigest(t.Name()+".md", crlf); got != sha256Bytes(lf) {
		t.Fatalf("canonical digest=%s, want %s", got, sha256Bytes(lf))
	}
	for _, tc := range []struct {
		name string
		body []byte
		sum  string
		want string
	}{
		{"LF checksum", crlf, sha256Bytes(lf), "unchanged"},
		{"legacy CRLF checksum", crlf, sha256Bytes(crlf), "unchanged"},
		{"BOM injection", append([]byte{0xef, 0xbb, 0xbf}, crlf...), sha256Bytes(lf), "user-modified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := writeContainmentWorkspace(t, "artifact.md", "workspace merge install")
			if err := os.WriteFile(filepath.Join(ws, "artifact.md"), tc.body, 0o644); err != nil {
				t.Fatal(err)
			}
			manifest := map[string]any{
				"artifacts":           []any{map[string]any{"path": "artifact.md", "checksum": tc.sum, "template": "workspace merge install"}},
				"community_templates": []any{map[string]any{"installed_path": "artifact.md", "installed_checksum": tc.sum}},
			}
			data, err := yaml.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(ws, ".gsd", "harness-manifest.yaml"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			report, err := VerifyWorkspaceMap(ws, t.TempDir(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, entry := range report["checksum_scan"].([]map[string]any) {
				if entry["path"] == "artifact.md" && entry["status"] == tc.want {
					count++
				}
			}
			if count < 2 {
				t.Fatalf("artifact and community checksum results: %v", report["checksum_scan"])
			}
		})
	}
	t.Run("capability enforcement raw and LF checksums", func(t *testing.T) {
		source, err := os.ReadFile(filepath.Join(version.Home(), filepath.FromSlash(cpeRelativePath)))
		if err != nil {
			t.Fatal(err)
		}
		lfContent := strings.ReplaceAll(string(source), "\r\n", "\n")
		crlfContent := []byte(strings.ReplaceAll(lfContent, "\n", "\r\n"))
		for _, sum := range []string{sha256Bytes([]byte(lfContent)), sha256Bytes(crlfContent)} {
			ws := t.TempDir()
			target := filepath.Join(ws, filepath.FromSlash(cpeRelativePath))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, crlfContent, 0o644); err != nil {
				t.Fatal(err)
			}
			report := map[string]any{"targeted_checks": map[string]any{}}
			manifest := map[string]any{"artifacts": []any{map[string]any{"path": cpeRelativePath, "checksum": sum}}}
			checkCapabilityPackEnforcement(report, ws, manifest, map[string]any{"capability_packs": []any{"agent-engram"}})
			check := report["targeted_checks"].(map[string]any)["capability_pack_enforcement"].(map[string]any)
			if check["ok"] != true {
				t.Fatalf("checksum %s: %v", sum, check)
			}
		}
	})
}

func TestGitattributes_ExplicitPinsForCopilotInstructionsOutputTimestampsAndMCP(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(version.Home(), ".gitattributes"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for _, rel := range []string{".github/copilot-instructions.md", ".github/instructions/output-timestamps.instructions.md", ".mcp.json"} {
		found := false
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[0] == rel && fields[1] == "text" && fields[2] == "eol=lf" {
				found = true
			}
		}
		if !found {
			t.Errorf("missing explicit LF pin for %s", rel)
		}
	}
}

func blockerKinds(report map[string]any) map[string]bool {
	kinds := map[string]bool{}
	bl, _ := report["blockers"].([]map[string]any)
	for _, b := range bl {
		kinds[fmt.Sprint(b["kind"])] = true
	}
	return kinds
}

func renderedCount(report map[string]any) int {
	r, _ := report["rendered"].([]map[string]any)
	return len(r)
}

func TestVerifyWorkspaceRejectsUnsafeTemplatePaths(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "outside.tmpl"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(home, "outside.tmpl")
	for _, tmpl := range []string{"../outside.tmpl", "templates/../outside.tmpl", "sub/../../outside.tmpl", "a/../ok.tmpl", abs} {
		ws := writeContainmentWorkspace(t, "out.md", tmpl)
		report, err := VerifyWorkspaceMap(ws, home, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if !blockerKinds(report)["unsafe-template-path"] {
			t.Errorf("template %q: expected unsafe-template-path blocker, got %v", tmpl, report["blockers"])
		}
		if renderedCount(report) != 0 {
			t.Errorf("template %q: must not render", tmpl)
		}
	}
}

func TestVerifyWorkspaceRejectsUnsafeArtifactPaths(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "templates", "ok.md.tmpl"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, art := range []string{"../evil.md", "a/../evil.md", filepath.Join(t.TempDir(), "abs.md")} {
		ws := writeContainmentWorkspace(t, art, "ok.md.tmpl")
		staging := t.TempDir()
		report, err := VerifyWorkspaceMap(ws, home, staging)
		if err != nil {
			t.Fatal(err)
		}
		if !blockerKinds(report)["unsafe-artifact-path"] {
			t.Errorf("artifact %q: expected unsafe-artifact-path blocker, got %v", art, report["blockers"])
		}
		if renderedCount(report) != 0 {
			t.Errorf("artifact %q: must not render", art)
		}
	}
}

func TestVerifyWorkspaceDirectoryTemplateSymlinkEscape(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md.tmpl"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "templates", "link")); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	ws := writeContainmentWorkspace(t, "out.md", "link/secret.md.tmpl")
	report, err := VerifyWorkspaceMap(ws, home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !blockerKinds(report)["unsafe-template-path"] {
		t.Fatalf("expected unsafe-template-path blocker, got %v", report["blockers"])
	}
	if renderedCount(report) != 0 {
		t.Fatal("escaping symlinked template must not render")
	}
}

func TestVerifyWorkspaceZipGsdHome(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "gsd-assets.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("templates/ok.md.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("hello\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	ws := writeContainmentWorkspace(t, "out.md", "ok.md.tmpl")
	report, err := VerifyWorkspaceMap(ws, zipPath, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if kinds := blockerKinds(report); kinds["unsafe-template-path"] || kinds["missing-template-source"] {
		t.Fatalf("zip-backed template must resolve cleanly, got %v", report["blockers"])
	}
	if renderedCount(report) != 1 {
		t.Fatalf("expected 1 rendered artifact, got %v", report["rendered"])
	}

	ws = writeContainmentWorkspace(t, "out.md", "../outside.tmpl")
	report, err = VerifyWorkspaceMap(ws, zipPath, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !blockerKinds(report)["unsafe-template-path"] {
		t.Fatalf("expected unsafe-template-path for zip traversal, got %v", report["blockers"])
	}
}

func manifestMap(t *testing.T, home string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

const escVerifyMarker232 = "232.005-T:TestVerifyWorkspaceEscalationChainValidation"

func escLevelFamily232(family string) map[string]any {
	return map[string]any{"model_family": family}
}

func escRouting232(role string, esc map[string]any, extra map[string]any) map[string]any {
	mr := map[string]any{role: map[string]any{"escalation": esc}}
	for k, v := range extra {
		mr[k] = v
	}
	return mr
}

func escSchemaErrCount232(t *testing.T, raw []byte, doc map[string]any) int {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("%s: invalid schema JSON: %v", escVerifyMarker232, err)
	}
	return len(jsonschema.Validate(schema, doc))
}

func TestVerifyWorkspaceEscalationChainValidation(t *testing.T) {
	twoLevels := []any{escLevelFamily232("gpt-6.1-sol"), escLevelFamily232("gemini-4-argon")}

	// (a) CheckModelRoutingEscalationConfig.
	flatAndChain := escRouting232("stage", map[string]any{"chain": twoLevels}, map[string]any{"escalation": escLevelFamily232("gpt-6.1-sol")})
	for name, mr := range map[string]map[string]any{
		"chain+direct":       escRouting232("stage", map[string]any{"chain": twoLevels, "model_family": "gpt-6.1-sol"}, nil),
		"chain+legacy-flat":  flatAndChain,
		"legacy-flat+nested": escRouting232("ship", escLevelFamily232("gpt-6.1-sol"), map[string]any{"escalation": escLevelFamily232("gemini-4-argon")}),
	} {
		errs := CheckModelRoutingEscalationConfig(mr)
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "AMBIGUOUS_ESCALATION_CONFIG") {
			t.Fatalf("%s: %s must report AMBIGUOUS_ESCALATION_CONFIG, got %v", escVerifyMarker232, name, errs)
		}
	}
	for name, mr := range map[string]map[string]any{
		"max_cycles":              escRouting232("stage", map[string]any{"chain": twoLevels, "max_cycles": 2}, nil),
		"empty-chain":             escRouting232("stage", map[string]any{"chain": []any{}}, nil),
		"four-levels":             escRouting232("ship", map[string]any{"chain": []any{escLevelFamily232("a"), escLevelFamily232("b"), escLevelFamily232("c"), escLevelFamily232("d")}}, nil),
		"non-list-unavailable":    escRouting232("stage", map[string]any{"chain": twoLevels}, map[string]any{"unavailable_routes": "x"}),
		"blank-unavailable-items": escRouting232("stage", map[string]any{"chain": twoLevels}, map[string]any{"unavailable_families": []any{""}}),
	} {
		errs := CheckModelRoutingEscalationConfig(mr)
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "ROUTING_ESCALATION_CHAIN_INVALID") {
			t.Fatalf("%s: %s must report ROUTING_ESCALATION_CHAIN_INVALID, got %v", escVerifyMarker232, name, errs)
		}
	}
	for name, mr := range map[string]map[string]any{
		"valid-chain+unavailable": escRouting232("stage", map[string]any{"chain": twoLevels}, map[string]any{"unavailable_routes": []any{"architect"}, "unavailable_families": []any{"gpt-6.1-sol"}}),
		"chain-free":              escRouting232("stage", escLevelFamily232("gpt-6.1-sol"), nil),
		"empty":                   {},
	} {
		if errs := CheckModelRoutingEscalationConfig(mr); len(errs) != 0 {
			t.Fatalf("%s: %s must report 0 errors, got %v", escVerifyMarker232, name, errs)
		}
	}

	// (b) The version-selected schema and the root schema agree on 1.4.0-only features.
	home := version.Home()
	rootRaw, err := os.ReadFile(filepath.Join(home, "schemas", "harness-config.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc := func(ver string, mr map[string]any) map[string]any {
		return map[string]any{"schema_version": ver, "model_routing": mr}
	}
	validate := func(label string, d map[string]any, wantErrors bool) {
		t.Helper()
		selected, err := schemacontracts.ReadContractSchemaBytes("config", home, d)
		if err != nil {
			t.Fatalf("%s: version-selected schema for %s: %v", escVerifyMarker232, label, err)
		}
		for src, raw := range map[string][]byte{"version-selected": selected, "root": rootRaw} {
			if got := escSchemaErrCount232(t, raw, d) > 0; got != wantErrors {
				t.Fatalf("%s: %s schema: %s want errors=%v", escVerifyMarker232, src, label, wantErrors)
			}
		}
	}
	chainBlock := map[string]any{"chain": twoLevels}
	unavail := map[string]any{"unavailable_routes": []any{"architect"}, "unavailable_families": []any{"gpt-6.1-sol"}}
	validate("1.4.0 chain", doc("1.4.0", escRouting232("stage", chainBlock, nil)), false)
	validate("1.4.0 ship chain + unavailable", doc("1.4.0", escRouting232("ship", chainBlock, unavail)), false)
	validate("1.4.0 chain-free", doc("1.4.0", escRouting232("stage", escLevelFamily232("gpt-6.1-sol"), nil)), false)
	validate("1.3.0 chain-free", doc("1.3.0", escRouting232("stage", escLevelFamily232("gpt-6.1-sol"), nil)), false)
	validate("1.3.0 chain", doc("1.3.0", escRouting232("stage", chainBlock, nil)), true)
	validate("1.3.0 unavailable_routes", doc("1.3.0", map[string]any{"unavailable_routes": []any{"architect"}}), true)
	validate("1.3.0 unavailable_families", doc("1.3.0", map[string]any{"unavailable_families": []any{"gpt-6.1-sol"}}), true)
	validate("1.4.0 max_cycles", doc("1.4.0", escRouting232("stage", map[string]any{"chain": twoLevels, "max_cycles": 2}, nil)), true)
	validate("1.4.0 chain+direct", doc("1.4.0", escRouting232("stage", map[string]any{"chain": twoLevels, "model_family": "x"}, nil)), true)
	validate("1.4.0 chain+flat", doc("1.4.0", flatAndChain), true)
	validate("1.4.0 bad unavailable item", doc("1.4.0", map[string]any{"unavailable_routes": []any{""}}), true)
}

func TestVerifyWorkspaceMap_SurfacesGSDHomeBundleOpenErrorsAsBlocker(t *testing.T) {
	const marker = "237.007-T:TestVerifyWorkspaceMap_SurfacesGSDHomeBundleOpenErrorsAsBlocker"

	t.Run("missing gsdHome path", func(t *testing.T) {
		ws := writeContainmentWorkspace(t, "out.md", "ok.tmpl")
		missingHome := filepath.Join(t.TempDir(), "does-not-exist")
		report, err := VerifyWorkspaceMap(ws, missingHome, t.TempDir())
		if err != nil {
			t.Fatalf("%s: VerifyWorkspaceMap error=%v", marker, err)
		}
		if !blockerKinds(report)["invalid-gsd-home-bundle"] {
			t.Fatalf("%s: expected invalid-gsd-home-bundle blocker, got %+v", marker, report["blockers"])
		}
		if !ReportHasFailures(report) {
			t.Fatalf("%s: expected ReportHasFailures(report) == true", marker)
		}
	})

	t.Run("corrupt zip gsdHome file", func(t *testing.T) {
		ws := writeContainmentWorkspace(t, "out.md", "ok.tmpl")
		corruptZip := filepath.Join(t.TempDir(), "corrupt.zip")
		if err := os.WriteFile(corruptZip, []byte("not-a-zip"), 0o600); err != nil {
			t.Fatal(err)
		}
		report, err := VerifyWorkspaceMap(ws, corruptZip, t.TempDir())
		if err != nil {
			t.Fatalf("%s: VerifyWorkspaceMap error=%v", marker, err)
		}
		if !blockerKinds(report)["invalid-gsd-home-bundle"] {
			t.Fatalf("%s: expected invalid-gsd-home-bundle blocker, got %+v", marker, report["blockers"])
		}
		if !ReportHasFailures(report) {
			t.Fatalf("%s: expected ReportHasFailures(report) == true", marker)
		}
	})

	t.Run("symlinked zip gsdHome file", func(t *testing.T) {
		ws := writeContainmentWorkspace(t, "out.md", "ok.tmpl")
		realZip := filepath.Join(t.TempDir(), "real.zip")
		if err := os.WriteFile(realZip, []byte("PK\x05\x06"+strings.Repeat("\x00", 18)), 0o600); err != nil {
			t.Fatal(err)
		}
		linkZip := filepath.Join(t.TempDir(), "link.zip")
		if err := os.Symlink(realZip, linkZip); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		report, err := VerifyWorkspaceMap(ws, linkZip, t.TempDir())
		if err != nil {
			t.Fatalf("%s: VerifyWorkspaceMap error=%v", marker, err)
		}
		if !blockerKinds(report)["invalid-gsd-home-bundle"] {
			t.Fatalf("%s: expected invalid-gsd-home-bundle blocker, got %+v", marker, report["blockers"])
		}
		if !ReportHasFailures(report) {
			t.Fatalf("%s: expected ReportHasFailures(report) == true", marker)
		}
	})
}
