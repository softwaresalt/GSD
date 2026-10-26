package verifyworkspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var placeholderRe = regexp.MustCompile(`\{\{[A-Z0-9_]+\}\}`)

func renderPrePush(t *testing.T, name string, vars map[string]string) string {
	t.Helper()
	root, _ := filepath.Abs(repoRootRel)
	raw, err := os.ReadFile(filepath.Join(root, "templates", "scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	// Remaining gate placeholders default to empty (gate omitted).
	for _, k := range []string{"LINT_TOOL", "LINT_COMMAND", "FORMAT_TOOL", "FORMAT_CHECK_COMMAND", "TYPECHECK_TOOL", "TYPECHECK_COMMAND", "TEST_TOOL", "TEST_COMMAND", "BUILD_TOOL", "BUILD_CHECK_COMMAND"} {
		out = strings.ReplaceAll(out, "{{"+k+"}}", "")
	}
	out = strings.ReplaceAll(out, "{{DEFAULT_BRANCH}}", "main")
	return out
}

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init failed: %v %s", err, out)
	}
	return dir
}

func runHook(t *testing.T, interp []string, script, repo string) (string, int) {
	t.Helper()
	bin, err := exec.LookPath(interp[0])
	if err != nil {
		t.Skipf("%s not available", interp[0])
	}
	if interp[0] == "bash" {
		// Prefer Git for Windows bash; a WSL launcher in System32 cannot run Windows paths.
		if git, gerr := exec.LookPath("git"); gerr == nil {
			cand := filepath.Join(filepath.Dir(filepath.Dir(git)), "bin", "bash.exe")
			if _, serr := os.Stat(cand); serr == nil {
				bin = cand
			}
		}
		if strings.Contains(strings.ToLower(bin), "system32") {
			t.Skip("only the WSL bash launcher is available")
		}
	}
	name := "hook"
	if interp[0] == "pwsh" {
		name = "hook.ps1"
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, append(interp[1:], path)...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run hook: %v", err)
	}
	return string(out), code
}

type hookVariant struct {
	name, tmpl string
	interp     []string
	requiredFn string
	body       string
	call       func(label, tool, install, cmd string) string
	skipGate   func(tool, cmd string) map[string]string
	pipeline   string
}

func hookVariants() []hookVariant {
	return []hookVariant{
		{
			name: "sh", tmpl: "pre-push-quality-gates.sh.tmpl", interp: []string{"bash"},
			requiredFn: "run_required_gate()", body: "echo hi",
			call: func(l, tool, inst, cmd string) string {
				return `run_required_gate "` + l + `" "` + tool + `" "` + inst + `" "` + cmd + `"` + "\n"
			},
			skipGate: func(tool, cmd string) map[string]string {
				return map[string]string{"LINT_TOOL": tool, "LINT_COMMAND": cmd}
			},
			pipeline: "# Pipeline-topology gate",
		},
		{
			name: "ps1", tmpl: "pre-push-quality-gates.ps1.tmpl", interp: []string{"pwsh", "-NoProfile", "-File"},
			requiredFn: "function Invoke-RequiredGate", body: "{ echo hi }",
			call: func(l, tool, inst, cmd string) string {
				return `Invoke-RequiredGate "` + l + `" "` + tool + `" "` + inst + `" ` + cmd + "\n"
			},
			skipGate: func(tool, cmd string) map[string]string {
				return map[string]string{"LINT_TOOL": tool, "LINT_COMMAND": cmd}
			},
			pipeline: "# Pipeline-topology gate",
		},
	}
}

// H8 (iii): no unresolved placeholders in either render.
func TestPrePushRenderNoUnresolvedPlaceholders(t *testing.T) {
	for _, v := range hookVariants() {
		out := renderPrePush(t, v.tmpl, nil)
		if m := placeholderRe.FindAllString(out, -1); len(m) != 0 {
			t.Errorf("%s: unresolved placeholders %v", v.name, m)
		}
		if strings.Contains(out, "DEFAULT_BRANCH") {
			t.Errorf("%s: branch names must be resolved at run time, never rendered into the hook", v.name)
		}
		if !strings.Contains(out, v.requiredFn) {
			t.Errorf("%s: required-gate helper missing", v.name)
		}
	}
}

// H8 (i): a required gate with an absent tool exits non-zero and names the
// install command and the --no-verify escape.
func TestPrePushRequiredGateAbsentToolFails(t *testing.T) {
	for _, v := range hookVariants() {
		t.Run(v.name, func(t *testing.T) {
			script := renderPrePush(t, v.tmpl, nil)
			inject := v.call("Docs", "absent-tool-xyz-gsd", "install-it-now", v.body) + v.pipeline
			script = strings.Replace(script, v.pipeline, inject, 1)
			out, code := runHook(t, v.interp, script, gitRepo(t))
			if code == 0 {
				t.Fatalf("required gate with absent tool must exit non-zero; output:\n%s", out)
			}
			for _, want := range []string{"install-it-now", "--no-verify"} {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// H8 (ii) / H7 preserved: a non-required gate with an absent tool still warns
// and skips.
func TestPrePushNonRequiredGateAbsentToolStillSkips(t *testing.T) {
	for _, v := range hookVariants() {
		t.Run(v.name, func(t *testing.T) {
			script := renderPrePush(t, v.tmpl, v.skipGate("absent-tool-xyz-gsd", "echo hi"))
			out, code := runHook(t, v.interp, script, gitRepo(t))
			if code != 0 {
				t.Fatalf("non-required absent tool must still skip (exit 0), got %d:\n%s", code, out)
			}
			if !strings.Contains(strings.ToLower(out), "skipping") {
				t.Errorf("expected a skip warning:\n%s", out)
			}
		})
	}
}

// H11 drift classification, both directions.
func TestRequiredGateDriftClassification(t *testing.T) {
	for _, v := range hookVariants() {
		t.Run(v.name+"/conformant", func(t *testing.T) {
			if requiredGateDrift(renderPrePush(t, v.tmpl, nil)) {
				t.Fatal("hook with required-gate fail-on-missing branch must NOT be drift")
			}
		})
		t.Run(v.name+"/reverted", func(t *testing.T) {
			out := renderPrePush(t, v.tmpl, nil)
			out = strings.ReplaceAll(out, "run_required_gate", "run_gate")
			out = strings.ReplaceAll(out, "Invoke-RequiredGate", "Invoke-Gate")
			if !requiredGateDrift(out) {
				t.Fatal("hook with required gate reverted to warn-and-skip MUST be drift")
			}
		})
	}
}

// S1 consistency: generated hooks pin the same markdownlint version and config
// as scripts/markdownlint-changed.sh.
func TestPrePushHooksHonourSharedScopeS1(t *testing.T) {
	root, _ := filepath.Abs(repoRootRel)
	shared, err := os.ReadFile(filepath.Join(root, "scripts", "markdownlint-changed.sh"))
	if err != nil {
		t.Fatal(err)
	}
	ver := regexp.MustCompile(`MARKDOWNLINT_VERSION="([0-9.]+)"`).FindStringSubmatch(string(shared))
	if ver == nil {
		t.Fatal("pinned version not found in shared scope script")
	}
	for _, v := range hookVariants() {
		out := renderPrePush(t, v.tmpl, nil)
		if !strings.Contains(out, "markdownlint-cli@"+ver[1]) {
			t.Errorf("%s: hook does not pin markdownlint-cli@%s", v.name, ver[1])
		}
		if !strings.Contains(out, ".markdownlint.json") || !strings.Contains(out, "merge-base") {
			t.Errorf("%s: hook does not follow S1 (config + merge-base)", v.name)
		}
	}
}

// requiredGateDrift classifies a rendered pre-push hook against the P-019
// required-gate carve-out. It returns true (DRIFT) when the hook has reverted
// the required markdownlint gate to warn-and-skip, i.e. it lacks the
// fail-on-missing required-gate branch or invokes the markdown gate through the
// skip-on-absence helper. A hook carrying the required-gate branch is
// conformant (false). The carve-out is narrow: only this branch is examined.
func requiredGateDrift(rendered string) bool {
	hasRequiredFn := strings.Contains(rendered, "run_required_gate()") || strings.Contains(rendered, "function Invoke-RequiredGate")
	if !hasRequiredFn {
		return true
	}
	for _, line := range strings.Split(rendered, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if strings.Contains(t, "markdownlint") && (strings.HasPrefix(t, "run_gate ") || strings.HasPrefix(t, "Invoke-Gate ")) {
			return true
		}
	}
	return !(strings.Contains(rendered, `run_required_gate "Docs"`) || strings.Contains(rendered, `Invoke-RequiredGate "Docs"`))
}
