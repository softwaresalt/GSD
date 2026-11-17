package startupscript

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRootForPrePushTest(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func envWithoutKeys(extra map[string]string, omit ...string) []string {
	omitSet := make(map[string]bool, len(omit))
	for _, k := range omit {
		omitSet[strings.ToUpper(k)] = true
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		uk := strings.ToUpper(k)
		if omitSet[uk] {
			continue
		}
		if _, replaced := extra[k]; replaced {
			continue
		}
		if _, replaced := extra[uk]; replaced {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

func initTempGitRepoForHook(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(ws, "README.md"), []byte("# Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-q", "-m", "init")
	return ws
}

func renderPrePushTemplateForProbe(raw, probeTool, probeCmd string) string {
	replacer := strings.NewReplacer(
		"{{LINT_TOOL}}", probeTool,
		"{{LINT_COMMAND}}", probeCmd,
		"{{FORMAT_TOOL}}", "",
		"{{FORMAT_CHECK_COMMAND}}", "",
		"{{TYPECHECK_TOOL}}", "",
		"{{TYPECHECK_COMMAND}}", "",
		"{{TEST_TOOL}}", "",
		"{{TEST_COMMAND}}", "",
		"{{BUILD_TOOL}}", "",
		"{{BUILD_CHECK_COMMAND}}", "",
	)
	return replacer.Replace(raw)
}

func findPowerShellForTest(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("pwsh"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("powershell"); err == nil {
			return p
		}
	}
	t.Skip("pwsh/powershell not available")
	return ""
}

func findBashForTest(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		for _, cand := range []string{
			`C:\Program Files\Git\bin\bash.exe`,
			`C:\Program Files\Git\usr\bin\bash.exe`,
		} {
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	p, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	return p
}

func TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment(t *testing.T) {
	const marker = "238.008-T:TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment"
	root := repoRootForPrePushTest(t)

	scripts := []struct {
		rel    string
		isBash bool
		isTmpl bool
	}{
		{rel: ".githooks/pre-push.ps1", isBash: false, isTmpl: false},
		{rel: ".githooks/pre-push.sh", isBash: true, isTmpl: false},
		{rel: "templates/scripts/pre-push-quality-gates.ps1.tmpl", isBash: false, isTmpl: true},
		{rel: "templates/scripts/pre-push-quality-gates.sh.tmpl", isBash: true, isTmpl: true},
	}

	contents := make(map[string]string, len(scripts))
	for _, sc := range scripts {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(sc.rel)))
		if err != nil {
			t.Fatalf("%s: read %s: %v", marker, sc.rel, err)
		}
		s := string(raw)
		contents[sc.rel] = s
		for _, req := range []string{"AGENT_TEMP_DIR", ".gsd", "runtime", "tmp", "TEMP", "TMP", "TMPDIR", "GIT_CEILING_DIRECTORIES"} {
			if !strings.Contains(s, req) {
				t.Fatalf("%s: %s missing required containment token %q", marker, sc.rel, req)
			}
		}
		if sc.isBash {
			initIdx := strings.Index(s, `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"`)
			crIdx := strings.Index(s, `AGENT_TEMP_DIR="${AGENT_TEMP_DIR%$'\r'}"`)
			if initIdx < 0 || crIdx < 0 || initIdx > crIdx {
				t.Fatalf("%s: %s must initialize AGENT_TEMP_DIR=\"${AGENT_TEMP_DIR:-}\" before \\r normalization", marker, sc.rel)
			}
		}
	}

	t.Run("powershell template behavioral containment", func(t *testing.T) {
		pwsh := findPowerShellForTest(t)
		tmpl := contents["templates/scripts/pre-push-quality-gates.ps1.tmpl"]

		probeScript := `$child = Join-Path $env:TEMP 'probe-child'
New-Item -ItemType Directory -Force -Path $child | Out-Null
$out = (& git -C $child rev-parse --git-dir 2>&1)
if ($LASTEXITCODE -eq 0) {
    Write-Error "ceiling breach: $out"
    exit 1
}
Write-Output "PROBE_AGENT=$env:AGENT_TEMP_DIR"
Write-Output "PROBE_TEMP=$env:TEMP"
Write-Output "PROBE_TMP=$env:TMP"
Write-Output "PROBE_TMPDIR=$env:TMPDIR"
Write-Output "PROBE_CEIL=$env:GIT_CEILING_DIRECTORIES"
`
		rendered := renderPrePushTemplateForProbe(tmpl, filepath.Base(pwsh), filepath.Base(pwsh)+" -NoProfile -ExecutionPolicy Bypass -File ./probe.ps1")

		// 1. Absent AGENT_TEMP_DIR + pre-existing GIT_CEILING_DIRECTORIES entry.
		ws := initTempGitRepoForHook(t)
		if err := os.WriteFile(filepath.Join(ws, "probe.ps1"), []byte(probeScript), 0o755); err != nil {
			t.Fatal(err)
		}
		hookPath := filepath.Join(ws, "pre-push.ps1")
		if err := os.WriteFile(hookPath, []byte(rendered), 0o755); err != nil {
			t.Fatal(err)
		}
		priorCeiling := filepath.Join(t.TempDir(), "existing-ceiling")
		cmd := exec.Command(pwsh, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", hookPath)
		cmd.Dir = ws
		cmd.Env = envWithoutKeys(map[string]string{
			"GIT_CEILING_DIRECTORIES": priorCeiling,
		}, "AGENT_TEMP_DIR", "TEMP", "TMP", "TMPDIR")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: ps1 absent AGENT_TEMP_DIR failed: %v\n%s", marker, err, out)
		}
		wantDefault, _ := filepath.EvalSymlinks(filepath.Join(ws, ".gsd", "runtime", "tmp"))
		if wantDefault == "" {
			wantDefault = filepath.Join(ws, ".gsd", "runtime", "tmp")
		}
		outStr := string(out)
		for _, wantLine := range []string{
			"PROBE_AGENT=" + wantDefault,
			"PROBE_TEMP=" + wantDefault,
			"PROBE_TMP=" + wantDefault,
			"PROBE_TMPDIR=" + wantDefault,
		} {
			if !strings.Contains(strings.ToLower(outStr), strings.ToLower(wantLine)) {
				t.Fatalf("%s: ps1 output missing %q:\n%s", marker, wantLine, outStr)
			}
		}
		if !strings.Contains(strings.ToLower(outStr), strings.ToLower(priorCeiling+string(os.PathListSeparator)+wantDefault)) {
			t.Fatalf("%s: ps1 GIT_CEILING_DIRECTORIES did not append with prior entry:\n%s", marker, outStr)
		}
		if st, sErr := os.Lstat(filepath.Join(ws, ".gsd", "runtime", "tmp")); sErr != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("%s: default tmp dir missing or symlink: st=%v err=%v", marker, st, sErr)
		}

		// 2. Valid relative override is canonicalized to absolute path.
		cmdRel := exec.Command(pwsh, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", hookPath)
		cmdRel.Dir = ws
		cmdRel.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": ".gsd/runtime/custom-tmp",
		}, "GIT_CEILING_DIRECTORIES")
		outRel, errRel := cmdRel.CombinedOutput()
		if errRel != nil {
			t.Fatalf("%s: ps1 relative AGENT_TEMP_DIR failed: %v\n%s", marker, errRel, outRel)
		}
		wantCustom := filepath.Join(filepath.Dir(wantDefault), "custom-tmp")
		if !strings.Contains(strings.ToLower(string(outRel)), strings.ToLower("PROBE_AGENT="+wantCustom)) {
			t.Fatalf("%s: ps1 relative override not canonicalized to %s:\n%s", marker, wantCustom, outRel)
		}

		// 3. External override resets to default .gsd/runtime/tmp.
		extOverride := t.TempDir()
		cmdExt := exec.Command(pwsh, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", hookPath)
		cmdExt.Dir = ws
		cmdExt.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": extOverride,
		}, "GIT_CEILING_DIRECTORIES")
		outExt, errExt := cmdExt.CombinedOutput()
		if errExt != nil {
			t.Fatalf("%s: ps1 external override failed: %v\n%s", marker, errExt, outExt)
		}
		if !strings.Contains(strings.ToLower(string(outExt)), strings.ToLower("PROBE_AGENT="+wantDefault)) {
			t.Fatalf("%s: ps1 external override did not reset to %s:\n%s", marker, wantDefault, outExt)
		}

		// 4. Pre-creation symlinked .gsd rejected before New-Item runs and leaves external target untouched.
		wsSym := initTempGitRepoForHook(t)
		extTarget := t.TempDir()
		if err := os.Symlink(extTarget, filepath.Join(wsSym, ".gsd")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		hookSym := filepath.Join(wsSym, "pre-push.ps1")
		if err := os.WriteFile(hookSym, []byte(rendered), 0o755); err != nil {
			t.Fatal(err)
		}
		cmdSym := exec.Command(pwsh, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", hookSym)
		cmdSym.Dir = wsSym
		cmdSym.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": extOverride,
		}, "GIT_CEILING_DIRECTORIES")
		if outSym, errSym := cmdSym.CombinedOutput(); errSym == nil {
			t.Fatalf("%s: ps1 expected exit 1 on symlinked .gsd, got 0:\n%s", marker, outSym)
		}
		if _, err := os.Stat(filepath.Join(extTarget, "runtime")); err == nil {
			t.Fatalf("%s: ps1 created runtime inside external symlink target", marker)
		}
	})

	t.Run("bash template behavioral containment", func(t *testing.T) {
		bash := findBashForTest(t)
		tmpl := contents["templates/scripts/pre-push-quality-gates.sh.tmpl"]

		probeScript := `#!/usr/bin/env bash
set -euo pipefail
child="$TEMP/probe-child"
mkdir -p "$child"
if git -C "$child" rev-parse --git-dir >/dev/null 2>&1; then
  echo "ceiling breach" >&2
  exit 1
fi
printf "PROBE_AGENT=%s\nPROBE_TEMP=%s\nPROBE_TMP=%s\nPROBE_TMPDIR=%s\nPROBE_CEIL=%s\n" \
  "$AGENT_TEMP_DIR" "$TEMP" "$TMP" "$TMPDIR" "$GIT_CEILING_DIRECTORIES"
`
		rendered := renderPrePushTemplateForProbe(tmpl, "bash", "bash ./probe.sh")

		// 1. Completely absent AGENT_TEMP_DIR under set -uo pipefail + prior GIT_CEILING_DIRECTORIES.
		ws := initTempGitRepoForHook(t)
		if err := os.WriteFile(filepath.Join(ws, "probe.sh"), []byte(probeScript), 0o755); err != nil {
			t.Fatal(err)
		}
		hookPath := filepath.Join(ws, "pre-push.sh")
		if err := os.WriteFile(hookPath, []byte(rendered), 0o755); err != nil {
			t.Fatal(err)
		}
		priorCeiling := "/tmp/existing-ceiling"
		cmd := exec.Command(bash, "./pre-push.sh")
		cmd.Dir = ws
		cmd.Env = envWithoutKeys(map[string]string{
			"GIT_CEILING_DIRECTORIES": priorCeiling,
		}, "AGENT_TEMP_DIR")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: bash absent AGENT_TEMP_DIR failed: %v\n%s", marker, err, out)
		}
		outStr := string(out)
		if !strings.Contains(outStr, "/.gsd/runtime/tmp") {
			t.Fatalf("%s: bash output missing /.gsd/runtime/tmp:\n%s", marker, outStr)
		}
		if !strings.Contains(outStr, "PROBE_CEIL="+priorCeiling) {
			t.Fatalf("%s: bash GIT_CEILING_DIRECTORIES lost prior ceiling:\n%s", marker, outStr)
		}
		if st, sErr := os.Lstat(filepath.Join(ws, ".gsd", "runtime", "tmp")); sErr != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("%s: bash default tmp dir missing or symlink: st=%v err=%v", marker, st, sErr)
		}

		// 2. Valid relative override is canonicalized under $REPO_ROOT.
		cmdRel := exec.Command(bash, "./pre-push.sh")
		cmdRel.Dir = ws
		cmdRel.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": ".gsd/runtime/custom-tmp",
		}, "GIT_CEILING_DIRECTORIES")
		outRel, errRel := cmdRel.CombinedOutput()
		if errRel != nil {
			t.Fatalf("%s: bash relative AGENT_TEMP_DIR failed: %v\n%s", marker, errRel, outRel)
		}
		if !strings.Contains(string(outRel), "/.gsd/runtime/custom-tmp") {
			t.Fatalf("%s: bash relative override not canonicalized:\n%s", marker, outRel)
		}

		// 3. External override resets to /.gsd/runtime/tmp.
		cmdExt := exec.Command(bash, "./pre-push.sh")
		cmdExt.Dir = ws
		cmdExt.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": "/tmp/outside-repo-override",
		}, "GIT_CEILING_DIRECTORIES")
		outExt, errExt := cmdExt.CombinedOutput()
		if errExt != nil {
			t.Fatalf("%s: bash external override failed: %v\n%s", marker, errExt, outExt)
		}
		if !strings.Contains(string(outExt), "PROBE_AGENT=") || !strings.Contains(string(outExt), "/.gsd/runtime/tmp") {
			t.Fatalf("%s: bash external override did not reset to default:\n%s", marker, outExt)
		}

		// 4. Pre-creation symlinked .gsd rejected before mkdir -p runs and leaves external target untouched.
		wsSym := initTempGitRepoForHook(t)
		extTarget := t.TempDir()
		if err := os.Symlink(extTarget, filepath.Join(wsSym, ".gsd")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		hookSym := filepath.Join(wsSym, "pre-push.sh")
		if err := os.WriteFile(hookSym, []byte(rendered), 0o755); err != nil {
			t.Fatal(err)
		}
		cmdSym := exec.Command(bash, "./pre-push.sh")
		cmdSym.Dir = wsSym
		cmdSym.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": "/tmp/outside-repo-override",
		}, "GIT_CEILING_DIRECTORIES")
		if outSym, errSym := cmdSym.CombinedOutput(); errSym == nil {
			t.Fatalf("%s: bash expected exit 1 on symlinked .gsd, got 0:\n%s", marker, outSym)
		}
		if _, err := os.Stat(filepath.Join(extTarget, "runtime")); err == nil {
			t.Fatalf("%s: bash created runtime inside external symlink target", marker)
		}

		// 5. Glob-metacharacter path (cache[1]/tmp) with sibling cache1/ does not glob-expand past symlinked cache[1].
		wsGlob := initTempGitRepoForHook(t)
		extGlobTarget := t.TempDir()
		if err := os.MkdirAll(filepath.Join(wsGlob, "cache1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(extGlobTarget, filepath.Join(wsGlob, "cache[1]")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if err := os.WriteFile(filepath.Join(wsGlob, "pre-push.sh"), []byte(rendered), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wsGlob, "probe.sh"), []byte(probeScript), 0o755); err != nil {
			t.Fatal(err)
		}
		cmdGlob := exec.Command(bash, "./pre-push.sh")
		cmdGlob.Dir = wsGlob
		cmdGlob.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": "cache[1]/tmp",
		}, "GIT_CEILING_DIRECTORIES")
		outGlob, errGlob := cmdGlob.CombinedOutput()
		if errGlob != nil {
			t.Fatalf("%s: bash glob-safe cache[1]/tmp fallback failed: %v\n%s", marker, errGlob, outGlob)
		}
		if _, err := os.Stat(filepath.Join(extGlobTarget, "tmp")); err == nil {
			t.Fatalf("%s: bash glob expansion allowed mkdir inside symlinked cache[1] external target", marker)
		}
		if !strings.Contains(string(outGlob), "/.gsd/runtime/tmp") {
			t.Fatalf("%s: bash symlinked cache[1]/tmp did not fall back to default tmp:\n%s", marker, outGlob)
		}

		// 6. Newline-containing AGENT_TEMP_DIR ($'cache\nlink/tmp') is rejected before ancestor walk / mkdir -p.
		cmdNL := exec.Command(bash, "./pre-push.sh")
		cmdNL.Dir = wsGlob
		cmdNL.Env = envWithoutKeys(map[string]string{
			"AGENT_TEMP_DIR": "cache\nlink/tmp",
		}, "GIT_CEILING_DIRECTORIES")
		outNL, errNL := cmdNL.CombinedOutput()
		if errNL != nil {
			t.Fatalf("%s: bash newline AGENT_TEMP_DIR fallback failed: %v\n%s", marker, errNL, outNL)
		}
		if !strings.Contains(string(outNL), "/.gsd/runtime/tmp") {
			t.Fatalf("%s: bash newline AGENT_TEMP_DIR did not fall back to default tmp:\n%s", marker, outNL)
		}
		if _, statErr := os.Stat(filepath.Join(wsGlob, "cache\nlink")); statErr == nil {
			t.Fatalf("%s: bash created directory for newline-containing AGENT_TEMP_DIR", marker)
		}
	})
}
