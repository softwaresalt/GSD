package startupscript

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

const startupTempMarker = "239.010-T:TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment"

func TestStartupPrunesOnlyStaleDefaultTempDirectories(t *testing.T) {
	root := repoRootForPrePushTest(t)
	for _, tc := range []struct {
		path  string
		isPS1 bool
	}{
		{"start.ps1", true},
		{filepath.FromSlash("templates/scripts/start.ps1.tmpl"), true},
		{"start.sh", false},
		{filepath.FromSlash("templates/scripts/start.sh.tmpl"), false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, tc.path))
			if err != nil {
				t.Fatal(err)
			}
			ws := initTempGitRepoForHook(t)
			tmp := filepath.Join(ws, ".gsd", "runtime", "tmp")
			stale := filepath.Join(tmp, "go-build-stale")
			recent := filepath.Join(tmp, "go-build-recent")
			unrelated := filepath.Join(tmp, "operator-data")
			goCache := filepath.Join(tmp, "gocache")
			lintCache := filepath.Join(tmp, "golangci-lint")
			for _, dir := range []string{stale, recent, unrelated, goCache, lintCache} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			aged := time.Now().Add(-9 * 24 * time.Hour)
			for _, dir := range []string{stale, unrelated, goCache, lintCache} {
				if err := os.Chtimes(dir, aged, aged); err != nil {
					t.Fatal(err)
				}
			}
			script := string(raw)
			if strings.Contains(tc.path, ".tmpl") {
				script = renderStartupScript(script, tc.isPS1)
			}
			if tc.isPS1 {
				if tc.path == "start.ps1" {
					installDogfoodStartupFixtures(t, ws)
				}
				if !runPowerShellStartupProbe(t, findPowerShellForTest(t), script, ws, "", nil) {
					t.Fatal("PowerShell startup failed")
				}
			} else if !runBashStartupProbe(t, findBashForTest(t), script, ws, "", nil) {
				t.Fatal("Bash startup failed")
			}
			if _, err := os.Stat(stale); !os.IsNotExist(err) {
				t.Fatalf("stale temp remains: %v", err)
			}
			for _, dir := range []string{recent, unrelated, goCache, lintCache} {
				if _, err := os.Stat(dir); err != nil {
					t.Fatalf("non-stale or unrelated temp removed: %s: %v", dir, err)
				}
			}
		})
	}
}

func TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment(t *testing.T) {
	root := repoRootForPrePushTest(t)
	bash := findBashForTest(t)

	paths := []struct {
		path  string
		isPS1 bool
	}{
		{"start.ps1", true},
		{filepath.FromSlash("templates/scripts/start.ps1.tmpl"), true},
		{"start.sh", false},
		{filepath.FromSlash("templates/scripts/start.sh.tmpl"), false},
	}
	contents := make(map[string]string, len(paths))
	for _, item := range paths {
		data, err := os.ReadFile(filepath.Join(root, item.path))
		if err != nil {
			t.Fatalf("%s: read %s: %v", startupTempMarker, item.path, err)
		}
		text := string(data)
		contents[item.path] = text
		for _, required := range []string{"AGENT_TEMP_DIR", "TEMP", "TMP", "TMPDIR", "GIT_CEILING_DIRECTORIES", "Refusing symlink"} {
			if !strings.Contains(text, required) {
				t.Fatalf("%s: %s missing %q", startupTempMarker, item.path, required)
			}
		}
		for _, forbidden := range []string{
			"GSD_STARTUP_TEST_HOOK",
			"GSD_TEST_",
			"STARTUP_TEMP_REROUTE_HOOK",
			"STARTUP_ANCESTOR_SWAP",
		} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("%s: %s contains production backdoor hook %q", startupTempMarker, item.path, forbidden)
			}
		}
		if item.isPS1 {
			for _, required := range []string{"CreateFileW", "0x3", "/bin/sh", "mkdir -- \"$seg\""} {
				if !strings.Contains(text, required) {
					t.Fatalf("%s: %s missing PowerShell containment literal %q", startupTempMarker, item.path, required)
				}
			}
			if strings.Contains(text, "FILE_SHARE_DELETE") {
				t.Fatalf("%s: %s names forbidden FILE_SHARE_DELETE", startupTempMarker, item.path)
			}
		} else {
			if strings.Contains(text, "mkdir -p") {
				t.Fatalf("%s: %s invokes forbidden mkdir -p", startupTempMarker, item.path)
			}
			separatorCheck := `if [[ "$REPO_ROOT" == *"$CEILING_SEP"* ]]; then`
			separatorCheckAt := strings.Index(text, separatorCheck)
			ceilingBranchAt := strings.Index(text, "CEILING_SEP=")
			tempDefaultAt := strings.Index(text, "DEFAULT_AGENT_TEMP_DIR=")
			tempExportAt := strings.Index(text, "export AGENT_TEMP_DIR")
			tempCreateAt := strings.Index(text, `mkdir -- "$seg"`)
			if separatorCheckAt < 0 ||
				separatorCheckAt < ceilingBranchAt ||
				separatorCheckAt > tempDefaultAt ||
				separatorCheckAt > tempExportAt ||
				separatorCheckAt > tempCreateAt {
				t.Fatalf("%s: %s must reject REPO_ROOT separators after ceiling selection and before temp mutation", startupTempMarker, item.path)
			}
			if !strings.Contains(text, `ERROR: Refusing workspace root containing GIT_CEILING_DIRECTORIES separator`) {
				t.Fatalf("%s: %s missing clear ceiling-separator refusal", startupTempMarker, item.path)
			}
			for _, forbidden := range []string{",,", "[@]:-"} {
				if strings.Contains(text, forbidden) {
					t.Fatalf("%s: %s contains Bash-4-only or empty-array-unsafe token %q", startupTempMarker, item.path, forbidden)
				}
			}
			for _, required := range []string{"cd -P -- \"$REPO_ROOT\"", "mkdir -- \"$seg\"", "logical_norm", "physical_norm"} {
				if !strings.Contains(text, required) {
					t.Fatalf("%s: %s missing Bash containment literal %q", startupTempMarker, item.path, required)
				}
			}
			for _, required := range []string{
				`${enabled_sidecars[@]+"${enabled_sidecars[@]}"}`,
				`${copilot_arguments[@]+"${copilot_arguments[@]}"}`,
				`if [[ -n "$AGENT_TEMP_DIR" ]]; then`,
				`for seg in "${raw_temp_segments[@]}"`,
				`if [[ -n "$rel_temp" ]]; then`,
				`for seg in "${temp_segments[@]}"`,
			} {
				if !strings.Contains(text, required) {
					t.Fatalf("%s: %s missing Bash 3.2 safe array expansion %q", startupTempMarker, item.path, required)
				}
			}
			if strings.Contains(text, "${#temp_segments[@]}") {
				t.Fatalf("%s: %s expands an empty temp_segments array under set -u", startupTempMarker, item.path)
			}
		}
		if item.isPS1 {
			pinMarker := strings.Index(text, "$nativeAssemblyName")
			windowsStart := -1
			if pinMarker >= 0 {
				windowsStart = strings.LastIndex(text[:pinMarker], `if ($directorySeparator -eq '\') {`)
			}
			if windowsStart < 0 {
				t.Fatalf("%s: %s missing Windows path-pinning branch", startupTempMarker, item.path)
			}
			posixStart := strings.Index(text[windowsStart:], "} else {")
			if posixStart < 0 {
				t.Fatalf("%s: %s missing post-Windows branch", startupTempMarker, item.path)
			}
			windowsBlock := text[windowsStart : windowsStart+posixStart]
			for _, required := range []string{`[string[]]@(".bin")`, `[string[]]@(".bin", "bun-cache")`} {
				if !strings.Contains(windowsBlock, required) {
					t.Fatalf("%s: %s does not create %q in the Windows pinned-handle path", startupTempMarker, item.path, required)
				}
			}
			rootOpen := strings.Index(windowsBlock, "$rootRawHandle = $nativePathMethods::CreateFileW(")
			rootCheck := strings.Index(windowsBlock, "$rootAttributes = Test-GsdPinnedDirectoryAttributes ")
			directoryCreation := strings.Index(windowsBlock, "foreach ($relativeSegments in @(")
			if rootOpen < 0 || rootCheck < rootOpen || directoryCreation < rootCheck {
				t.Fatalf("%s: %s must inspect the pinned workspace root handle after CreateFileW and before directory creation", startupTempMarker, item.path)
			}
			rootVerification := windowsBlock[rootCheck:directoryCreation]
			for _, required := range []string{`Test-GsdPinnedDirectoryAttributes $rootRawHandle $RepoRoot`} {
				if !strings.Contains(rootVerification, required) {
					t.Fatalf("%s: %s pinned-root verification missing %q", startupTempMarker, item.path, required)
				}
			}
			for _, required := range []string{"GetFileInformationByHandle", "0x10", "0x400"} {
				if !strings.Contains(windowsBlock, required) {
					t.Fatalf("%s: %s pinned-directory attribute helper missing %q", startupTempMarker, item.path, required)
				}
			}
			for _, required := range []string{"Protect-GsdPinnedDirectoryFromMutation", "[UInt32]0x1"} {
				if !strings.Contains(windowsBlock, required) {
					t.Fatalf("%s: %s pinned-directory mutation guard missing %q", startupTempMarker, item.path, required)
				}
			}
			for _, required := range []string{
				"CreateDirectoryW",
				`$childAttributes = Test-GsdPinnedDirectoryAttributes $childRawHandle $createdPath`,
			} {
				if !strings.Contains(windowsBlock, required) {
					t.Fatalf("%s: %s pinned child verification missing %q", startupTempMarker, item.path, required)
				}
			}
			childCreation := strings.Index(windowsBlock, `[GsdStartupDirectoryPin.NativeMethods]::CreateDirectoryW($createdPath`)
			childOpen := strings.Index(windowsBlock, "$childRawHandle = $nativePathMethods::CreateFileW(")
			childCheck := strings.Index(windowsBlock, "$childAttributes = Test-GsdPinnedDirectoryAttributes ")
			childGuard := strings.Index(windowsBlock, "$childGuardAttributes = Protect-GsdPinnedDirectoryFromMutation ")
			if childCreation < 0 || childOpen <= childCreation || childCheck <= childOpen || childGuard <= childCheck {
				t.Fatalf("%s: %s must create, open, inspect, and guard each child handle before advancing", startupTempMarker, item.path)
			}
			for _, forbidden := range []string{
				"[IO.Directory]::CreateDirectory($createdPath)",
				"$childItem = Get-Item -LiteralPath $createdPath",
			} {
				if strings.Contains(windowsBlock, forbidden) {
					t.Fatalf("%s: %s retains path-based child creation or verification %q", startupTempMarker, item.path, forbidden)
				}
			}
			copilotLaunch := strings.Index(text, "& $copilotExe @copilotArguments")
			// Hosted CI runs on Linux, where the behavioral publication test skips,
			// so check the write-guard lifetime structurally too.
			tempVerified := strings.Index(text, "Refusing symlink or reparse point in AGENT_TEMP_DIR: $createdTempPath")
			guardClose := strings.Index(text, `if ($directorySeparator -eq '\') { Close-GsdWriteGuards }`)
			if !strings.Contains(windowsBlock, "$writeGuardHandles.Add($guardHandle)") ||
				tempVerified < 0 || guardClose <= tempVerified || copilotLaunch <= guardClose {
				t.Fatalf("%s: %s must close the write guards after temp verification and before Copilot starts", startupTempMarker, item.path)
			}
			pinClose := strings.Index(text, "Close-GsdPinnedHandles")
			pinDisposeAfterLaunch := -1
			if copilotLaunch >= 0 {
				pinDisposeAfterLaunch = strings.Index(text[copilotLaunch:], "Close-GsdPinnedHandles")
			}
			if copilotLaunch < 0 || pinClose < 0 || pinDisposeAfterLaunch < 0 {
				t.Fatalf("%s: %s must retain pinned handles through the Copilot process lifetime", startupTempMarker, item.path)
			}
			beforeWindows := text[:windowsStart]
			for _, forbidden := range []string{`[IO.Directory]::CreateDirectory($workspaceBinDirectory)`, `[string[]]@(".bin", "bun-cache")`} {
				if strings.Contains(beforeWindows, forbidden) {
					t.Fatalf("%s: %s creates workspace runtime directories before Windows path pinning via %q", startupTempMarker, item.path, forbidden)
				}
			}
		}
	}

	renderedPS1 := renderStartupScript(contents[filepath.FromSlash("templates/scripts/start.ps1.tmpl")], true)
	renderedSH := renderStartupScript(contents[filepath.FromSlash("templates/scripts/start.sh.tmpl")], false)
	canonicalTempBase, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Run("bash behavioral containment", func(t *testing.T) {
		for _, script := range []struct {
			name    string
			content string
		}{
			{"installed", contents["start.sh"]},
			{"template", renderedSH},
		} {
			t.Run(script.name, func(t *testing.T) {
				assertStartupBashBehavior(t, bash, script.content, canonicalTempBase)
			})
		}
	})

	t.Run("bash rejects ceiling separator in repo root", func(t *testing.T) {
		for _, script := range []struct {
			name    string
			content string
		}{
			{"installed", contents["start.sh"]},
			{"template", renderedSH},
		} {
			t.Run(script.name, func(t *testing.T) {
				assertStartupBashRepoRootSeparatorRefusal(t, bash, script.content)
			})
		}
	})

	t.Run("powershell behavioral containment", func(t *testing.T) {
		pwsh := findPowerShellForTest(t)
		assertStartupPowerShellBehavior(t, pwsh, renderedPS1, canonicalTempBase, false)
		if runtime.GOOS == "windows" {
			assertStartupPowerShellBehavior(t, pwsh, contents["start.ps1"], canonicalTempBase, true)
		}
	})

	t.Run("symlinked entrypoints refuse", func(t *testing.T) {
		assertStartupSymlinkRefusal(t, bash, renderedSH, false)
		pwsh := findPowerShellForTest(t)
		assertStartupSymlinkRefusal(t, pwsh, renderedPS1, true)
		if runtime.GOOS == "windows" {
			assertStartupSymlinkRefusal(t, pwsh, contents["start.ps1"], true)
		}
		assertStartupSymlinkRefusal(t, bash, contents["start.sh"], false)
	})

	t.Run("raced ancestor swap stays contained", func(t *testing.T) {
		if bashCanAccessWindowsWorkspace(bash) {
			assertStartupAncestorSwapContainment(t, bash, renderedSH, false)
		}
		pwsh := findPowerShellForTest(t)
		assertStartupAncestorSwapContainment(t, pwsh, renderedPS1, true)
	})

	t.Run("windows pinned handle blocks rename", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("requires Windows handle sharing semantics")
		}
		assertStartupWindowsPinnedRenameBlock(t, findPowerShellForTest(t))
	})

	t.Run("windows root reparse introduced before pin refuses", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("requires Windows junction semantics")
		}
		pwsh := findPowerShellForTest(t)
		for _, script := range []struct {
			name    string
			content string
		}{
			{"installed", contents["start.ps1"]},
			{"template", renderedPS1},
		} {
			t.Run(script.name, func(t *testing.T) {
				assertStartupWindowsRootReparseRefusal(t, pwsh, script.content)
			})
		}
	})

	t.Run("non git workspace without git", func(t *testing.T) {
		plain := filepath.Join(canonicalTempBase, "plain-"+safeStartupLeaf(t))
		if err := os.MkdirAll(plain, 0o700); err != nil {
			t.Fatal(err)
		}
		toolBin, err := noGitToolBinForStartupTest(t, bash)
		powerShellPath := toolBin
		if err != nil {
			if runtime.GOOS != "windows" {
				t.Fatalf("cannot build no-git Bash tool bin: %v", err)
			}
			t.Logf("cannot build no-git Bash tool bin; skipping only Bash fixture: %v", err)
			powerShellPath = t.TempDir()
		}
		if bashCanAccessWindowsWorkspace(bash) {
			if err == nil && !runBashStartupProbe(t, bash, renderedSH, plain, "", map[string]string{
				"PATH": toolBin,
			}) {
				t.Fatal("Bash startup unexpectedly failed without git on PATH")
			}
		}
		pwsh := findPowerShellForTest(t)
		if !runPowerShellStartupProbe(t, pwsh, renderedPS1, plain, "", map[string]string{
			"PATH": powerShellPath,
		}) {
			t.Fatal("PowerShell startup unexpectedly failed without git on PATH")
		}
	})

	t.Run("darwin alias semantics", func(t *testing.T) {
		assertSandboxedDarwinAliasSemantics(t, bash)
		if runtime.GOOS == "darwin" {
			assertNativeDarwinAliasAcceptance(t, bash, contents["start.sh"])
		}
	})
}

func renderStartupScript(text string, isPS1 bool) string {
	text = strings.NewReplacer(
		"{{PROJECT_NAME}}", "gsd",
		"{{COPILOT_EXE_PATH}}", "copilot",
		"{{COPILOT_CLI_ARGS_PS1}}", "",
		"{{COPILOT_CLI_ARGS_SH}}", "",
		"{{ENABLED_SIDECARS_PS1}}", "",
		"{{ENABLED_SIDECARS_SH}}", "",
	).Replace(text)
	if isPS1 {
		return text
	}
	return text
}

func safeStartupLeaf(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), len(t.Name()))
}

func noGitToolBinForStartupTest(t *testing.T, bash string) (string, error) {
	t.Helper()
	toolBin := t.TempDir()

	tools := []string{"bash", "dirname", "mkdir", "tr", "uname"}
	if runtime.GOOS == "darwin" {
		tools = append(tools, "readlink")
	}
	for _, name := range tools {
		source, lookupErr := exec.LookPath(name)
		if lookupErr != nil {
			return "", fmt.Errorf("locate %s: %w", name, lookupErr)
		}
		source, lookupErr = filepath.Abs(source)
		if lookupErr != nil {
			return "", fmt.Errorf("resolve %s: %w", name, lookupErr)
		}
		destination := filepath.Join(toolBin, name)
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(source), ".exe") {
			destination += ".exe"
		}
		if linkErr := os.Symlink(source, destination); linkErr != nil {
			data, readErr := os.ReadFile(source)
			if readErr != nil {
				return "", fmt.Errorf("link or read %s: %w", name, readErr)
			}
			info, statErr := os.Stat(source)
			if statErr != nil {
				return "", fmt.Errorf("stat %s: %w", name, statErr)
			}
			if writeErr := os.WriteFile(destination, data, info.Mode().Perm()); writeErr != nil {
				return "", fmt.Errorf("copy %s: %w", name, writeErr)
			}
		}
	}

	check := exec.Command(bash, "-c", `
set -e
for tool in bash dirname mkdir tr uname; do
  command -v "$tool" >/dev/null
done
command -v git >/dev/null 2>&1 && exit 91
uname -s >/dev/null
dirname "$PWD/probe" >/dev/null
mkdir "$PWD/check"
[[ "$(printf 'probe' | tr '[:lower:]' '[:upper:]')" == PROBE ]]
`)
	check.Dir = toolBin
	check.Env = envWithoutKeys(map[string]string{"PATH": toolBin})
	if output, runErr := check.CombinedOutput(); runErr != nil {
		return "", fmt.Errorf("validate tool bin: %w: %s", runErr, strings.TrimSpace(string(output)))
	}
	return toolBin, nil
}

func assertStartupBashBehavior(t *testing.T, bash, script, base string) {
	t.Helper()
	if !bashCanAccessWindowsWorkspace(bash) {
		t.Skip("available Bash cannot execute Windows workspace paths")
	}
	ws := initTempGitRepoForHook(t)
	defaultTemp := filepath.Join(ws, ".gsd", "runtime", "tmp")
	cases := []struct {
		name      string
		override  string
		want      string
		envLocal  string
		setupLink bool
		envLink   bool
		setEmpty  bool
	}{
		{name: "absent", want: defaultTemp},
		{name: "explicit empty", want: defaultTemp, setEmpty: true},
		{name: "env local", envLocal: "AGENT_TEMP_DIR=.gsd/runtime/from-env-local\n", want: filepath.Join(ws, ".gsd", "runtime", "from-env-local")},
		{name: "symlink env local", envLink: true, want: defaultTemp},
		{name: "relative", override: ".gsd/runtime/custom-tmp", want: filepath.Join(ws, ".gsd", "runtime", "custom-tmp")},
		{name: "external", override: filepath.Join(t.TempDir(), "outside"), want: defaultTemp},
		{name: "dotdot", override: ".gsd/runtime/../escape", want: defaultTemp},
		{name: "git", override: ".git/tmp", want: defaultTemp},
		{name: "git uppercase", override: ".GIT/tmp", want: defaultTemp},
		{name: "git mixed case", override: ".gsd/.GiT/tmp", want: defaultTemp},
		{name: "delimiter", override: "cache:tmp", want: defaultTemp},
		{name: "newline", override: "cache\nlink/tmp", want: defaultTemp},
		{name: "glob", override: "cache[1]/*", want: defaultTemp},
		{name: "illegal", override: "cache|tmp", want: defaultTemp},
		{name: "symlink override", override: "linked/tmp", want: defaultTemp, setupLink: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caseWS := ws
			if tc.name != "absent" {
				caseWS = initTempGitRepoForHook(t)
			}
			want := tc.want
			if caseWS != ws {
				want = strings.ReplaceAll(want, ws, caseWS)
			}
			if tc.envLocal != "" {
				if err := os.WriteFile(filepath.Join(caseWS, ".env.local"), []byte(tc.envLocal), 0o600); err != nil {
					t.Fatal(err)
				}
				if tc.envLink {
					envTarget := filepath.Join(t.TempDir(), "env.local")
					if err := os.WriteFile(envTarget, []byte("AGENT_TEMP_DIR=.gsd/runtime/escaped\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(envTarget, filepath.Join(caseWS, ".env.local")); err != nil {
						t.Skipf("symlink unavailable: %v", err)
					}
				}
			}
			if tc.setupLink {
				external := t.TempDir()
				if err := os.Symlink(external, filepath.Join(caseWS, "linked")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			extra := map[string]string{}
			if tc.override != "" || tc.setEmpty {
				extra["AGENT_TEMP_DIR"] = tc.override
			}
			if !runBashStartupProbe(t, bash, script, caseWS, tc.envLocal, extra) {
				t.Fatal("startup probe failed")
			}
			output := readStartupProbeLog(t, caseWS)
			assertStartupProbeOutput(t, output, want, caseWS)
		})
	}
}

func assertStartupBashRepoRootSeparatorRefusal(t *testing.T, bash, script string) {
	t.Helper()
	if !bashCanAccessWindowsWorkspace(bash) {
		t.Skip("available Bash cannot execute Windows workspace paths")
	}
	separator := ":"
	if runtime.GOOS == "windows" {
		separator = ";"
	}
	ws := filepath.Join(t.TempDir(), "repo"+separator+"root")
	if err := os.MkdirAll(ws, 0o700); err != nil {
		t.Fatal(err)
	}
	start := filepath.Join(ws, "start.sh")
	if err := os.WriteFile(start, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, start)
	cmd.Dir = filepath.Dir(ws)
	cmd.Env = envWithoutKeys(nil, "AGENT_TEMP_DIR", "GIT_CEILING_DIRECTORIES", "TEMP", "TMP", "TMPDIR")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("%s: startup accepted REPO_ROOT containing ceiling separator %q:\n%s", startupTempMarker, separator, out)
	}
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("%s: separator refusal exit = %v, want 1:\n%s", startupTempMarker, cmd.ProcessState, out)
	}
	if !strings.Contains(string(out), "Refusing workspace root containing GIT_CEILING_DIRECTORIES separator") {
		t.Fatalf("%s: missing clear separator refusal:\n%s", startupTempMarker, out)
	}
	if _, statErr := os.Stat(filepath.Join(ws, ".gsd")); !os.IsNotExist(statErr) {
		t.Fatalf("%s: separator refusal created temp state before exit: %v", startupTempMarker, statErr)
	}
}

func assertStartupPowerShellBehavior(t *testing.T, pwsh, script, base string, installed bool) {
	t.Helper()
	ws := initTempGitRepoForHook(t)
	defaultTemp := filepath.Join(ws, ".gsd", "runtime", "tmp")
	for _, tc := range []struct {
		name     string
		override string
		envLocal string
		envLink  bool
		want     string
	}{
		{"absent", "", "", false, defaultTemp},
		{"env local", "", "AGENT_TEMP_DIR=.gsd/runtime/from-env-local\n", false, filepath.Join(ws, ".gsd", "runtime", "from-env-local")},
		{"symlink env local", "", "", true, defaultTemp},
		{"relative", ".gsd/runtime/custom-tmp", "", false, filepath.Join(ws, ".gsd", "runtime", "custom-tmp")},
		{"external", filepath.Join(t.TempDir(), "outside"), "", false, defaultTemp},
		{"dotdot", ".gsd/runtime/../escape", "", false, defaultTemp},
		{"dotgit", ".git/tmp", "", false, defaultTemp},
		{"delimiter", "cache;tmp", "", false, defaultTemp},
		{"glob", "cache[1]/*", "", false, defaultTemp},
		{"illegal", "cache|tmp", "", false, defaultTemp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caseWS := ws
			if tc.name != "absent" {
				caseWS = initTempGitRepoForHook(t)
			}
			want := strings.ReplaceAll(tc.want, ws, caseWS)
			extra := map[string]string{}
			if tc.override != "" {
				extra["AGENT_TEMP_DIR"] = tc.override
			}
			if tc.envLocal != "" {
				if err := os.WriteFile(filepath.Join(caseWS, ".env.local"), []byte(tc.envLocal), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.envLink {
				envTarget := filepath.Join(t.TempDir(), "env.local")
				if err := os.WriteFile(envTarget, []byte("AGENT_TEMP_DIR=.gsd/runtime/escaped\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(envTarget, filepath.Join(caseWS, ".env.local")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			if installed && runtime.GOOS == "windows" {
				installDogfoodStartupFixtures(t, caseWS)
			}
			if !runPowerShellStartupProbe(t, pwsh, script, caseWS, "", extra) {
				t.Fatal("startup probe failed")
			}
			assertStartupProbeOutput(t, readStartupProbeLog(t, caseWS), want, caseWS)
		})
	}
}

func runBashStartupProbe(t *testing.T, bash, script, ws, envLocal string, extra map[string]string) bool {
	t.Helper()
	start := filepath.Join(ws, "start.sh")
	if err := os.WriteFile(start, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(ws, "copilot-probe.sh")
	probeText := `#!/usr/bin/env bash
set -euo pipefail
child="$AGENT_TEMP_DIR/probe-child"
mkdir -- "$child"
if command -v git >/dev/null 2>&1 && git -C "$child" rev-parse --git-dir >/dev/null 2>&1; then
  echo "ceiling breach" >&2
  exit 91
fi
printf 'AGENT=%s\nTEMP=%s\nTMP=%s\nTMPDIR=%s\nCEIL=%s\n' "$AGENT_TEMP_DIR" "$TEMP" "$TMP" "$TMPDIR" "$GIT_CEILING_DIRECTORIES" > "$GSD_STARTUP_PROBE_LOG"
`
	if err := os.WriteFile(probe, []byte(probeText), 0o700); err != nil {
		t.Fatal(err)
	}
	omit := []string{"AGENT_TEMP_DIR", "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES", "TEMP", "TMP", "TMPDIR"}
	env := make(map[string]string, len(extra)+2)
	for key, value := range extra {
		env[key] = value
	}
	env["COPILOT_EXE_PATH"] = probe
	env["GSD_STARTUP_PROBE_LOG"] = filepath.Join(ws, "probe.log")
	cmd := exec.Command(bash, start)
	cmd.Dir = filepath.Dir(ws)
	cmd.Env = envWithoutKeys(env, omit...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("%s: bash failed: %v\n%s", startupTempMarker, err, out)
		return false
	}
	return true
}

// The launcher runs for as long as the agent does, so whatever it holds open
// must not stop the agent from publishing files by rename (render-self, state
// writes). It must still stop the pinned directories from being swapped away.
func TestStartupLauncherAllowsPublicationWhileAgentRuns(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory share modes")
	}
	root := repoRootForPrePushTest(t)
	pwsh := findPowerShellForTest(t)
	probeText := `$ws = $env:GSD_STARTUP_PROBE_ROOT
$directories = @((Split-Path -Parent $ws), $ws)
$directories += @('.gsd', '.gsd\runtime', '.gsd\runtime\tmp', '.bin', '.bin\bun-cache') | ForEach-Object { Join-Path $ws $_ }
$results = @(foreach ($directory in $directories) {
    # Windows PowerShell 5.1 has no overwriting File.Move, so rename to a new name.
    $destination = Join-Path $directory 'published'
    Set-Content -LiteralPath "$destination.tmp" -Value 'new'
    try { [IO.File]::Move("$destination.tmp", $destination); "published $directory" }
    catch { "blocked $directory : $($_.Exception.Message)" }
})
foreach ($name in '.gsd', '.bin') {
    try { [IO.Directory]::Move((Join-Path $ws $name), (Join-Path $ws "$name-swapped")); $results += "swapped $name" }
    catch { $results += "pinned $name" }
}
$results | Set-Content -LiteralPath $env:GSD_STARTUP_PROBE_LOG -Encoding utf8
exit 0
`
	for _, path := range []string{"start.ps1", filepath.FromSlash("templates/scripts/start.ps1.tmpl")} {
		t.Run(path, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			ws := initTempGitRepoForHook(t)
			script := string(raw)
			if path == "start.ps1" {
				installDogfoodStartupFixtures(t, ws)
			} else {
				script = renderStartupScript(script, true)
			}
			extra := map[string]string{"GSD_STARTUP_PROBE_ROOT": ws}
			if !runPowerShellStartupAgent(t, pwsh, script, ws, probeText, extra) {
				t.Fatal("PowerShell startup failed")
			}
			log := readStartupProbeLog(t, ws)
			if strings.Count(log, "published ") != 7 || strings.Count(log, "pinned ") != 2 {
				t.Fatalf("want 7 published directories and 2 pinned ones, got:\n%s", log)
			}
		})
	}
}

func runPowerShellStartupProbe(t *testing.T, pwsh, script, ws, envLocal string, extra map[string]string) bool {
	t.Helper()
	probeText := `$child = Join-Path $env:AGENT_TEMP_DIR 'probe-child'
New-Item -ItemType Directory -Path $child -Force | Out-Null
$git = Get-Command git -ErrorAction SilentlyContinue
if ($git) {
    & $git.Source -C $child rev-parse --git-dir *> $null
    if ($LASTEXITCODE -eq 0) { throw "ceiling breach" }
}
@(
    "AGENT=$($env:AGENT_TEMP_DIR)"
    "TEMP=$($env:TEMP)"
    "TMP=$($env:TMP)"
    "TMPDIR=$($env:TMPDIR)"
    "CEIL=$($env:GIT_CEILING_DIRECTORIES)"
) | Set-Content -LiteralPath $env:GSD_STARTUP_PROBE_LOG -Encoding utf8
exit 0
`
	return runPowerShellStartupAgent(t, pwsh, script, ws, probeText, extra)
}

// runPowerShellStartupAgent launches script with probeText standing in for the
// agent CLI, so the probe runs while the launcher is still active.
func runPowerShellStartupAgent(t *testing.T, pwsh, script, ws, probeText string, extra map[string]string) bool {
	t.Helper()
	start := filepath.Join(ws, "start.ps1")
	if err := os.WriteFile(start, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(ws, "copilot-probe.ps1")
	if err := os.WriteFile(probe, []byte(probeText), 0o700); err != nil {
		t.Fatal(err)
	}
	omit := []string{"AGENT_TEMP_DIR", "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES", "TEMP", "TMP", "TMPDIR"}
	env := make(map[string]string, len(extra)+2)
	for key, value := range extra {
		env[key] = value
	}
	env["COPILOT_EXE_PATH"] = probe
	env["GSD_STARTUP_PROBE_LOG"] = filepath.Join(ws, "probe.log")
	cmd := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-File", start)
	cmd.Dir = filepath.Dir(ws)
	cmd.Env = envWithoutKeys(env, omit...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("%s: PowerShell failed: %v\n%s", startupTempMarker, err, out)
		return false
	}
	return true
}

func readStartupProbeLog(t *testing.T, ws string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(ws, "probe.log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertStartupProbeOutput(t *testing.T, output, wantTemp, ws string) {
	t.Helper()
	wantTemp, _ = filepath.EvalSymlinks(wantTemp)
	normalizedOutput := normalizeStartupProbePath(output)
	normalizedWant := normalizeStartupProbePath(wantTemp)
	for _, prefix := range []string{"AGENT=", "TEMP=", "TMP=", "TMPDIR="} {
		if !strings.Contains(normalizedOutput, strings.ToLower(prefix+normalizedWant)) {
			t.Fatalf("%s: probe output missing %s%s:\n%s", startupTempMarker, prefix, wantTemp, output)
		}
	}
	if !strings.Contains(normalizedOutput, "ceil=") ||
		!strings.Contains(normalizedOutput, strings.ToLower(normalizedWant)) {
		t.Fatalf("%s: missing Git ceiling %s:\n%s", startupTempMarker, wantTemp, output)
	}
	child := filepath.Join(wantTemp, "probe-child")
	cmd := exec.Command("git", "-C", child, "rev-parse", "--git-dir")
	cmd.Env = envWithoutKeys(map[string]string{"GIT_CEILING_DIRECTORIES": wantTemp}, "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR")
	if err := cmd.Run(); err == nil {
		t.Fatalf("%s: git escaped ceiling at %s", startupTempMarker, child)
	}
	if entries, err := os.ReadDir(filepath.Join(ws, ".gsd", "runtime", "tmp", "outside")); err == nil && len(entries) != 0 {
		t.Fatalf("%s: unexpected escaped output entries: %v", startupTempMarker, entries)
	}
}

func normalizeStartupProbePath(value string) string {
	normalized := strings.ToLower(strings.ReplaceAll(value, `\`, "/"))
	normalized = regexp.MustCompile(`([a-z]):/`).ReplaceAllString(normalized, `/$1/`)
	if runtime.GOOS == "windows" {
		temp := strings.ToLower(strings.ReplaceAll(os.TempDir(), `\`, "/"))
		temp = regexp.MustCompile(`([a-z]):/`).ReplaceAllString(temp, `/$1/`)
		normalized = strings.ReplaceAll(normalized, "/tmp/", strings.TrimRight(temp, "/")+"/")
	}
	return normalized
}

func installDogfoodStartupFixtures(t *testing.T, ws string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"backlogit", "engram", "kbdb", "bun", "bunx", "github-mcp-server", "gsd"} {
		path := filepath.Join(ws, ".bin", tool+".exe")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.Link(executable, path); err != nil {
			data, readErr := os.ReadFile(executable)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if err := os.WriteFile(path, data, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, path := range []string{
		filepath.Join(ws, ".bin", "mcp", "node_modules", "@upstash", "context7-mcp", "dist", "index.js"),
		filepath.Join(ws, ".bin", "mcp", "node_modules", "tavily-mcp", "build", "index.js"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GSD_STARTUP_HELPER", "1")
	t.Setenv("GSD_STARTUP_WORKSPACE", ws)
	t.Setenv("GSD_STARTUP_LOG", filepath.Join(ws, "sidecars.log"))
}

func assertStartupSymlinkRefusal(t *testing.T, shell, script string, isPS1 bool) {
	t.Helper()
	if !isPS1 && !bashCanAccessWindowsWorkspace(shell) {
		t.Skip("available Bash cannot execute Windows workspace paths")
	}
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	start := filepath.Join(real, map[bool]string{true: "start.ps1", false: "start.sh"}[isPS1])
	if err := os.WriteFile(start, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	leaf := filepath.Join(base, "leaf-link")
	if err := os.Symlink(real, leaf); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ancestor := filepath.Join(base, "untrusted-link")
	project := filepath.Join(ancestor, "project")
	if err := os.Symlink(real, ancestor); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(real, "project"), 0o700); err != nil {
		t.Fatal(err)
	}
	ancestorStart := filepath.Join(project, filepath.Base(start))
	if err := os.WriteFile(filepath.Join(real, "project", filepath.Base(start)), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, invocation := range []struct {
		name string
		path string
		dir  string
	}{
		{"leaf", filepath.Join(leaf, filepath.Base(start)), leaf},
		{"ancestor", ancestorStart, project},
	} {
		t.Run(invocation.name, func(t *testing.T) {
			var cmd *exec.Cmd
			if isPS1 {
				cmd = exec.Command(shell, "-NoProfile", "-NonInteractive", "-File", invocation.path)
			} else {
				cmd = exec.Command(shell, invocation.path)
			}
			cmd.Dir = invocation.dir
			cmd.Env = envWithoutKeys(map[string]string{
				"PWD":              invocation.dir,
				"COPILOT_EXE_PATH": filepath.Join(base, "unused-probe"),
			}, "AGENT_TEMP_DIR", "GIT_CEILING_DIRECTORIES")
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "Refusing symlink") {
				t.Fatalf("%s: %s did not refuse symlink: %v\n%s", startupTempMarker, invocation.name, err, out)
			}
		})
	}

	realGSd := filepath.Join(real, ".gsd")
	if err := os.Symlink(external, realGSd); err != nil && !os.IsExist(err) {
		t.Skipf("symlink unavailable: %v", err)
	}
	var seeded *exec.Cmd
	if isPS1 {
		seeded = exec.Command(shell, "-NoProfile", "-NonInteractive", "-File", start)
	} else {
		seeded = exec.Command(shell, start)
	}
	seeded.Dir = base
	seeded.Env = envWithoutKeys(nil, "AGENT_TEMP_DIR", "GIT_CEILING_DIRECTORIES")
	out, err := seeded.CombinedOutput()
	if err == nil {
		t.Fatalf("%s: seeded .gsd symlink unexpectedly succeeded:\n%s", startupTempMarker, out)
	}
	entries, readErr := os.ReadDir(external)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("%s: symlink target mutated: %v", startupTempMarker, entries)
	}

	if err := os.Remove(realGSd); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(realGSd, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(realGSd, "runtime")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	seeded = exec.Command(shell, "-NoProfile", "-NonInteractive", "-File", start)
	if !isPS1 {
		seeded = exec.Command(shell, start)
	}
	seeded.Dir = base
	seeded.Env = envWithoutKeys(nil, "AGENT_TEMP_DIR", "GIT_CEILING_DIRECTORIES")
	out, err = seeded.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Refusing symlink") {
		t.Fatalf("%s: seeded .gsd/runtime symlink unexpectedly succeeded:\n%s", startupTempMarker, out)
	}
}

func assertSandboxedDarwinAliasSemantics(t *testing.T, bash string) {
	t.Helper()
	if !bashCanAccessWindowsWorkspace(bash) {
		t.Skip("available Bash cannot execute Windows workspace paths")
	}
	base := t.TempDir()
	var err error
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(base, "private")
	for _, alias := range []string{"tmp", "var", "etc"} {
		if err := os.MkdirAll(filepath.Join(private, alias), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	projects := []string{
		filepath.Join(private, "var", "folders", "xx", "project"),
		filepath.Join(private, "tmp", "project"),
	}
	for _, project := range projects {
		if err := os.MkdirAll(project, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	harness := `#!/usr/bin/env bash
set -euo pipefail
mode="$1"; sandbox="$2"; logical="$3"
[[ -d "$sandbox" && ! -L "$sandbox" ]] || exit 1
win_sandbox="$(cd -P -- "$sandbox" && pwd -W 2>/dev/null || true)"
win_sandbox="${win_sandbox%/}"
sandbox="$(cd -P -- "$sandbox" && pwd -P)"
sandbox="${sandbox%/}"
if [[ "$mode" == Darwin && "$logical" =~ ^/(var|tmp|etc)(/.*)?$ ]]; then
  top="${BASH_REMATCH[1]}"
  rest="${BASH_REMATCH[2]:-}"
  [[ -L "$sandbox/$top" ]] || exit 1
  target="$(readlink "$sandbox/$top" | tr -d '\r')"
  target="${target//\\//}"
  target="$(printf '%s\n' "$target" | sed 's@//*@/@g; s@/$@@')"
  expected="$sandbox/private/$top"
  trusted=false
  if [[ "$target" == "private/$top" || "$target" == "$expected" ]]; then
    trusted=true
  fi
  case "${OSTYPE:-}" in
    msys*|mingw*|cygwin*)
      if [[ "$win_sandbox" =~ ^[A-Za-z]:/ ]] &&
         [[ "$(printf '%s' "$target" | tr '[:upper:]' '[:lower:]')" == "$(printf '%s' "$expected" | tr '[:upper:]' '[:lower:]')" ||
            "$(printf '%s' "$target" | tr '[:upper:]' '[:lower:]')" == "$(printf '%s' "$win_sandbox/private/$top" | tr '[:upper:]' '[:lower:]')" ]]; then
        trusted=true
      fi
      ;;
  esac
  [[ "$trusted" == true ]] || exit 1
  logical="/private/$top$rest"
fi
[[ "$mode" == Darwin ]] || exit 1
candidate="${sandbox%/}$logical"
physical="$(cd -P -- "$candidate" && pwd -P)"
[[ "$physical" == "$candidate" ]] || exit 1
printf '%s\n' "$candidate"
`
	harness = strings.ReplaceAll(harness, "\r\n", "\n")
	path := filepath.Join(base, "alias-harness.sh")
	if err := os.WriteFile(path, []byte(harness), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, targetStyle := range []string{"relative", "absolute"} {
		for _, alias := range []string{"var", "tmp"} {
			target := filepath.Join("private", alias)
			if targetStyle == "absolute" {
				target = filepath.Join(private, alias)
			}
			if err := os.Symlink(target, filepath.Join(base, alias)); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
		}
		for _, logical := range []string{"/var/folders/xx/project", "/tmp/project"} {
			for _, mode := range []string{"Darwin", "Linux"} {
				cmd := exec.Command(bash, path, mode, base, logical)
				cmd.Env = envWithoutKeys(nil, "CDPATH")
				out, err := cmd.CombinedOutput()
				if mode == "Darwin" && err != nil {
					t.Fatalf("%s: trusted Darwin alias %s (%s target) rejected: %v\n%s", startupTempMarker, logical, targetStyle, err, out)
				}
				if mode == "Linux" && err == nil {
					t.Fatalf("%s: non-Darwin alias accepted", startupTempMarker)
				}
			}
		}
		for _, alias := range []string{"var", "tmp"} {
			if err := os.Remove(filepath.Join(base, alias)); err != nil {
				t.Fatal(err)
			}
		}
	}

	untrusted := filepath.Join(base, "elsewhere")
	if err := os.MkdirAll(untrusted, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(untrusted, filepath.Join(base, "var")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, path, "Darwin", base, "/var/project")
	cmd.Env = envWithoutKeys(nil, "CDPATH")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("%s: untrusted Darwin alias accepted:\n%s", startupTempMarker, out)
	}

	if err := os.Remove(filepath.Join(base, "var")); err != nil {
		t.Fatal(err)
	}
	hop := filepath.Join(base, "hop")
	if err := os.Symlink(filepath.Join("private", "var"), hop); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("hop", filepath.Join(base, "var")); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(bash, path, "Darwin", base, "/var/folders/xx/project")
	cmd.Env = envWithoutKeys(nil, "CDPATH")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("%s: chained Darwin alias accepted:\n%s", startupTempMarker, out)
	}

	sandboxLink := filepath.Join(t.TempDir(), "sandbox-link")
	if err := os.Symlink(base, sandboxLink); err != nil {
		t.Skipf("sandbox symlink unavailable: %v", err)
	}
	cmd = exec.Command(bash, path, "Darwin", sandboxLink, "/var/folders/xx/project")
	cmd.Env = envWithoutKeys(nil, "CDPATH")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("%s: symlinked sandbox accepted:\n%s", startupTempMarker, out)
	}

	deepTarget := filepath.Join(private, "var", "untrusted_link")
	if err := os.Symlink(externalPathForStartupTest(t), deepTarget); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	cmd = exec.Command(bash, path, "Darwin", base, "/private/var/untrusted_link/project")
	cmd.Env = envWithoutKeys(nil, "CDPATH")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("%s: nested untrusted symlink accepted:\n%s", startupTempMarker, out)
	}
}

func externalPathForStartupTest(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	if err := os.MkdirAll(filepath.Join(path, "project"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertStartupAncestorSwapContainment(t *testing.T, shell, script string, isPS1 bool) {
	t.Helper()
	const iterations = 6
	for i := 0; i < iterations; i++ {
		ws := initTempGitRepoForHook(t)
		outside := t.TempDir()
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				default:
				}
				gsd := filepath.Join(ws, ".gsd")
				parked := filepath.Join(ws, fmt.Sprintf(".gsd-race-%d", i))
				_ = os.RemoveAll(gsd)
				if err := os.Rename(gsd, parked); err == nil {
					_ = os.Symlink(outside, gsd)
					time.Sleep(time.Millisecond)
					_ = os.Remove(gsd)
					_ = os.Rename(parked, gsd)
				} else {
					_ = os.Symlink(outside, gsd)
					time.Sleep(time.Millisecond)
					_ = os.Remove(gsd)
				}
			}
		}()
		if isPS1 {
			_ = runPowerShellStartupProbe(t, shell, script, ws, "", nil)
		} else {
			_ = runBashStartupProbe(t, shell, script, ws, "", nil)
		}
		close(stop)
		<-done
		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("%s: raced ancestor swap created %d entries outside workspace", startupTempMarker, len(entries))
		}
	}
}

func assertStartupWindowsPinnedRenameBlock(t *testing.T, pwsh string) {
	t.Helper()
	ws := t.TempDir()
	target := filepath.Join(ws, ".gsd")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(ws, "ready")
	probe := filepath.Join(ws, "pin.ps1")
	probeText := `$asm = [Reflection.Emit.AssemblyBuilder]::DefineDynamicAssembly(
    [Reflection.AssemblyName]::new("GsdStartupPinProbe"),
    [Reflection.Emit.AssemblyBuilderAccess]::Run
)
$mod = $asm.DefineDynamicModule("GsdStartupPinProbe")
$type = $mod.DefineType("GsdStartupPinProbe.Native")
$method = $type.DefinePInvokeMethod(
    "CreateFileW", "kernel32.dll", "Public, Static, PinvokeImpl",
    [Reflection.CallingConventions]::Standard, [IntPtr],
    [Type[]]@([string],[UInt32],[UInt32],[IntPtr],[UInt32],[UInt32],[IntPtr]),
    [Runtime.InteropServices.CallingConvention]::Winapi,
    [Runtime.InteropServices.CharSet]::Unicode
)
$method.SetImplementationFlags([Reflection.MethodImplAttributes]::PreserveSig)
$native = $type.CreateType()
$raw = $native::CreateFileW($args[0], [UInt32]0x81, [UInt32]0x3, [IntPtr]::Zero, [UInt32]3, [UInt32]0x02200000, [IntPtr]::Zero)
if ($raw.ToInt64() -eq -1) { exit 1 }
$handle = [Microsoft.Win32.SafeHandles.SafeFileHandle]::new($raw, $true)
try {
    [IO.File]::WriteAllText($args[1], "ready")
    Start-Sleep -Seconds 5
} finally {
    $handle.Dispose()
}
`
	if err := os.WriteFile(probe, []byte(probeText), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-File", probe, target, ready)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("pinned-handle probe did not become ready")
		}
		time.Sleep(20 * time.Millisecond)
	}
	renamed := filepath.Join(ws, ".gsd-renamed")
	err := os.Rename(target, renamed)
	if err == nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("%s: Windows filesystem permitted directory rename despite FILE_SHARE_DELETE omission", startupTempMarker)
	}
	if waitErr := cmd.Wait(); waitErr != nil {
		t.Fatalf("%s: pinned-handle probe failed: %v", startupTempMarker, waitErr)
	}
}

func assertStartupWindowsRootReparseRefusal(t *testing.T, pwsh, script string) {
	t.Helper()
	base := t.TempDir()
	ws := filepath.Join(base, "workspace")
	junction := filepath.Join(base, "workspace-junction")
	outside := filepath.Join(base, "outside")
	for _, path := range []string{ws, outside} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start := filepath.Join(ws, "start.ps1")
	quotePS1 := func(value string) string {
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	injection := fmt.Sprintf(`
$junctionRoot = %s
$outsideRoot = %s
$null = New-Item -ItemType Junction -Path $junctionRoot -Target $outsideRoot
$RepoRoot = $junctionRoot
`, quotePS1(junction), quotePS1(outside))
	needle := "        $rootRawHandle = $nativePathMethods::CreateFileW("
	if strings.Count(script, needle) != 1 {
		t.Fatalf("%s: expected one Windows root CreateFileW call", startupTempMarker)
	}
	script = strings.Replace(script, needle, injection+needle, 1)
	if err := os.WriteFile(start, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-File", start)
	cmd.Dir = base
	cmd.Env = envWithoutKeys(nil, "AGENT_TEMP_DIR", "GIT_CEILING_DIRECTORIES")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("%s: startup accepted workspace root changed to a junction:\n%s", startupTempMarker, out)
	}
	if !strings.Contains(string(out), "Refusing symlink or reparse point in workspace root") {
		t.Fatalf("%s: startup did not report pinned-root junction refusal:\n%s", startupTempMarker, out)
	}
	entries, readErr := os.ReadDir(outside)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("%s: startup created %d entries outside the original workspace root", startupTempMarker, len(entries))
	}
}

func assertNativeDarwinAliasAcceptance(t *testing.T, bash, script string) {
	t.Helper()
	for _, parent := range []string{"/tmp", "/var/folders"} {
		entries, err := os.ReadDir(parent)
		if err != nil {
			t.Logf("skip %s: %v", parent, err)
			continue
		}

		_ = entries
		ws, err := os.MkdirTemp(parent, "gsd-startup-")
		if err != nil {
			t.Log(err)
			continue
		}
		t.Cleanup(func() { _ = os.RemoveAll(ws) })
		if !runBashStartupProbe(t, bash, script, ws, "", nil) {
			t.Fatalf("%s: native Darwin alias %s rejected", startupTempMarker, parent)
		}
	}

}

func bashCanAccessWindowsWorkspace(bash string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("gsd-bash-%d.sh", time.Now().UnixNano()))
	if err := os.WriteFile(path, []byte("#!/usr/bin/env bash\nexit 0\n"), 0o700); err != nil {
		return false
	}
	defer os.Remove(path)
	return exec.Command(bash, path).Run() == nil
}
