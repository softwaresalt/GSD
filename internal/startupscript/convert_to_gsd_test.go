package startupscript

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

const convertToGsdMarker = "239.002-T:TestConvertToGsdReleaseValidationAndContainedStaging"

func TestMCPBunLockUsesFrozenPublicRegistryContract(t *testing.T) {
	root := repoRootForPrePushTest(t)
	lockPath := filepath.Join(root, "scripts", "mcp", "bun.lock")
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`https?://[^"\s]+`).FindAllString(string(raw), -1)
	if len(matches) == 0 {
		t.Fatal("scripts/mcp/bun.lock contains no registry URLs")
	}
	for _, rawURL := range matches {
		parsed, err := url.Parse(rawURL)
		if err != nil || !parsed.IsAbs() || parsed.Host != "registry.npmjs.org" {
			t.Fatalf("lockfile contains non-public registry URL %q", rawURL)
		}
	}
	installRaw, err := os.ReadFile(filepath.Join(root, "scripts", "mcp", "install.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	install := string(installRaw)
	for _, contract := range []string{"--frozen-lockfile", "registry.npmjs.org", "$lockSource"} {
		if !strings.Contains(install, contract) {
			t.Fatalf("install.ps1 lost frozen public-registry contract %q", contract)
		}
	}
}

func resolvePowerShellForConvertTest(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("pwsh"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("powershell"); err == nil {
			return p
		}
		t.Fatal("PowerShell is required for Windows behavioral verification")
	}
	t.Skip("pwsh/powershell not available on non-Windows host")
	return ""
}

func copyConvertScriptForTest(t *testing.T, root string) (string, string) {
	t.Helper()
	tempRoot := t.TempDir()
	engineDir := filepath.Join(tempRoot, "engine", "scripts")
	targetDir := filepath.Join(tempRoot, "target-ws")
	for _, dir := range []string{engineDir, targetDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "scripts", "convert-to-gsd.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(engineDir, "convert-to-gsd.ps1")
	if err := os.WriteFile(copied, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return copied, targetDir
}

func buildHostNativeConvertStub(t *testing.T) string {
	t.Helper()
	tempRoot := t.TempDir()
	source := filepath.Join(tempRoot, "main.go")
	const program = `package main

func main() {}
`
	if err := os.WriteFile(source, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(tempRoot, "stub-gsd")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", output, source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: build host-native stub: %v\n%s", convertToGsdMarker, err, out)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(output, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return output
}

func runConvertPowerShellProbe(t *testing.T, pwsh, dir string, env []string, probe string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-Command", probe)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: PowerShell behavioral probe failed: %v\n%s", convertToGsdMarker, err, out)
	}
	if ctx.Err() != nil {
		t.Fatalf("%s: PowerShell behavioral probe timed out: %v\n%s", convertToGsdMarker, ctx.Err(), out)
	}
}

func requireConvertScriptToken(t *testing.T, script, token string) {
	t.Helper()
	if !strings.Contains(script, token) {
		t.Fatalf("%s: script missing required contract token %q", convertToGsdMarker, token)
	}
}

func forbidConvertScriptToken(t *testing.T, script, token string) {
	t.Helper()
	if strings.Contains(script, token) {
		t.Fatalf("%s: script contains forbidden contract token %q", convertToGsdMarker, token)
	}
}

func TestConvertToGsdReleaseValidationAndContainedStaging(t *testing.T) {
	root := repoRootForPrePushTest(t)
	scriptPath := filepath.Join(root, "scripts", "convert-to-gsd.ps1")

	t.Run("behavioral PowerShell validation and lock containment", func(t *testing.T) {
		pwsh := resolvePowerShellForConvertTest(t)
		copiedScript, targetDir := copyConvertScriptForTest(t, root)
		stubExe := buildHostNativeConvertStub(t)
		probe := `
$ErrorActionPreference = 'Stop'
. $env:GSD_CONVERT_SCRIPT
$workspaceRoot = (Resolve-Path -LiteralPath $env:GSD_CONVERT_TARGET).Path
$ReleaseRepo = 'softwaresalt/GSD'
$ReleaseTag = 'latest'
$RequireGitHubRelease = $false
$GsdBinaryPath = $env:GSD_CONVERT_STUB
$BundlePath = $env:GSD_CONVERT_STUB
$migrateTmpDir = Join-Path $workspaceRoot ('.gsd-migrate-tmp-' + $PID + '-probe-' + [Guid]::NewGuid().ToString('N'))

function Assert-Probe([bool]$Condition, [string]$Message) {
    if (-not $Condition) { throw $Message }
}
function Assert-ProbeThrows([scriptblock]$Action, [string]$Message) {
    $threw = $false
    try { & $Action } catch { $threw = $true }
    if (-not $threw) { throw $Message }
}

Assert-Probe (Test-ValidReleaseSemverTag 'v1.7.0-rc.1') 'prerelease SemVer rejected'
Assert-Probe (Test-ValidReleaseSemverTag 'v1.7.0+build.1') 'build-metadata SemVer rejected'
Assert-Probe (-not (Test-ValidReleaseSemverTag 'v01.7.0')) 'invalid SemVer accepted'
Assert-ProbeThrows { Assert-ValidReleaseRepository 'softwaresalt/GSD/extra' } 'invalid release repository accepted'

if ([System.IO.Path]::DirectorySeparatorChar -ne '\') {
    $identityFile = Join-Path $workspaceRoot 'identity-probe'
    [System.IO.File]::WriteAllText($identityFile, 'identity')
    $identity = Get-PosixFileIdentity -LiteralPath $identityFile
    Assert-Probe (-not [string]::IsNullOrWhiteSpace($identity)) 'regular file identity was not returned'
    $identityLink = Join-Path $workspaceRoot 'identity-probe-link'
    New-Item -ItemType SymbolicLink -Path $identityLink -Target $identityFile -ErrorAction Stop | Out-Null
    Assert-ProbeThrows { Get-PosixFileIdentity -LiteralPath $identityLink } 'staged symlink identity was accepted'
    Remove-Item -LiteralPath $identityLink -Force
    Remove-Item -LiteralPath $identityFile -Force
}

$assetDir = Join-Path $workspaceRoot 'strict-sums'
[System.IO.Directory]::CreateDirectory($assetDir) | Out-Null
$validSums = Join-Path $assetDir 'valid-SHA256SUMS'
$digest = 'a' * 64
[System.IO.File]::WriteAllText($validSums, "$digest  gsd-assets-v1.7.0+build.1.zip" + [char]10, (New-Object System.Text.UTF8Encoding($false)))
$parsed = Read-ValidatedReleaseSha256Sums -SumsFile $validSums -RequiredAssets @('gsd-assets-v1.7.0+build.1.zip')
Assert-Probe ($parsed['gsd-assets-v1.7.0+build.1.zip'] -eq $digest) 'plus-sign asset name was not retained'

$badCases = @(
    @{ name = 'malformed'; text = "not-a-digest  gsd-assets.zip" + [char]10 },
    @{ name = 'traversal'; text = "$digest  ../gsd-assets.zip" + [char]10 },
    @{ name = 'dot'; text = "$digest  .." + [char]10 },
    @{ name = 'duplicate'; text = "$digest  gsd-assets.zip" + [char]10 + "$digest  gsd-assets.zip" + [char]10 }
)
foreach ($case in $badCases) {
    $path = Join-Path $assetDir ($case.name + '-SHA256SUMS')
    [System.IO.File]::WriteAllText($path, $case.text, (New-Object System.Text.UTF8Encoding($false)))
    Assert-ProbeThrows { Read-ValidatedReleaseSha256Sums -SumsFile $path -RequiredAssets @('gsd-assets.zip') } "unsafe SHA256SUMS case accepted: $($case.name)"
}
$missing = Join-Path $assetDir 'missing-SHA256SUMS'
[System.IO.File]::WriteAllText($missing, "$digest  other.zip" + [char]10, (New-Object System.Text.UTF8Encoding($false)))
Assert-ProbeThrows { Read-ValidatedReleaseSha256Sums -SumsFile $missing -RequiredAssets @('gsd-assets.zip') } 'missing SHA256SUMS asset accepted'

$migrateTmpDir = Join-Path $workspaceRoot ('.gsd-migrate-tmp-' + $PID + '-fetch-' + [Guid]::NewGuid().ToString('N'))
$createdMigrateTmp = $false
function global:Get-Command {
    [CmdletBinding()]
    param([object]$Name)
    if ($Name -eq 'gh') { return $null }
    Microsoft.PowerShell.Core\Get-Command @PSBoundParameters
}
function global:Invoke-RestMethod {
    [CmdletBinding()]
    param([string]$Uri, [hashtable]$Headers, [int]$TimeoutSec)
    return [pscustomobject]@{ tag_name = $global:ReleaseTag }
}
function global:Invoke-WebRequest {
    [CmdletBinding()]
    param([string]$Uri, [string]$OutFile, [switch]$UseBasicParsing, [int]$TimeoutSec)
    $leaf = Split-Path -Leaf $OutFile
    $exeBytes = [System.Text.Encoding]::UTF8.GetBytes('verified-executable')
    $zipBytes = [System.Text.Encoding]::UTF8.GetBytes('verified-bundle')
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        if ($leaf -eq 'SHA256SUMS') {
            $exeName = if ([System.IO.Path]::DirectorySeparatorChar -eq '\') { 'gsd-windows-amd64.exe' } elseif ($IsMacOS) { 'gsd-darwin-arm64' } else { 'gsd-linux-amd64' }
            $ver = $global:ReleaseTag.TrimStart('v')
            $zipName = "gsd-assets-v$ver.zip"
            $exeHash = (([System.BitConverter]::ToString($sha.ComputeHash($exeBytes))) -replace '-', '').ToLowerInvariant()
            $zipHash = (([System.BitConverter]::ToString($sha.ComputeHash($zipBytes))) -replace '-', '').ToLowerInvariant()
            [System.IO.File]::WriteAllText($OutFile, "$exeHash  $exeName" + [char]10 + "$zipHash  $zipName" + [char]10, (New-Object System.Text.UTF8Encoding($false)))
        } elseif ($leaf -like 'gsd-assets-*') {
            [System.IO.File]::WriteAllBytes($OutFile, $zipBytes)
        } else {
            [System.IO.File]::WriteAllBytes($OutFile, $exeBytes)
        }
    } finally {
        $sha.Dispose()
    }
}
$global:GsdBinaryPath = ''
$global:BundlePath = ''
foreach ($tag in @('v1.7.0-rc.1', 'v1.7.0+build.1')) {
    $global:ReleaseTag = $tag
    $ReleaseTag = $tag
    $migrateTmpDir = Join-Path $workspaceRoot ('.gsd-migrate-tmp-' + $PID + '-fetch-' + [Guid]::NewGuid().ToString('N'))
    $createdMigrateTmp = $false
    $download = Join-Path $migrateTmpDir 'gh-release'
    $pkg = Fetch-GitHubReleasePackage -DownloadDir $download
    Assert-Probe ($pkg.Tag -eq $tag) "resolved tag mismatch for $tag"
    Assert-Probe (-not [string]::IsNullOrWhiteSpace($pkg.ExeSha256)) "retained executable digest missing for $tag"
    Assert-Probe (-not [string]::IsNullOrWhiteSpace($pkg.ZipSha256)) "retained bundle digest missing for $tag"
    Remove-Item -LiteralPath $migrateTmpDir -Recurse -Force
    $createdMigrateTmp = $false
}

Ensure-MigrateTmpDir
$stageDir = Join-Path $migrateTmpDir ('lock-stage-' + [Guid]::NewGuid().ToString('N'))
[System.IO.Directory]::CreateDirectory($stageDir) | Out-Null
$lockedExe = Join-Path $stageDir $exeLeafName
$lockedZip = Join-Path $stageDir 'bundle.zip'
[System.IO.File]::WriteAllBytes($lockedExe, [System.Text.Encoding]::UTF8.GetBytes('locked executable'))
[System.IO.File]::WriteAllBytes($lockedZip, [System.Text.Encoding]::UTF8.GetBytes('locked bundle'))
$expectedExeSha256 = Get-FileSha256Hex $lockedExe
$expectedZipSha256 = Get-FileSha256Hex $lockedZip
Open-VerifiedStagedReleaseAssets -StagedZip $lockedZip -StagedExe $lockedExe -ExpectedZipSha256 $expectedZipSha256 -ExpectedExeSha256 $expectedExeSha256 | Out-Null
try {
    if ([System.IO.Path]::DirectorySeparatorChar -eq '\') {
        foreach ($path in @($lockedExe, $lockedZip)) {
            $writeBlocked = $false
            try {
                $probe = [System.IO.File]::Open($path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Write, [System.IO.FileShare]::ReadWrite)
                $probe.Dispose()
            } catch {
                $writeBlocked = $true
            }
            $deleteBlocked = $false
            try {
                [System.IO.File]::Delete($path)
            } catch {
                $deleteBlocked = $true
            }
            Assert-Probe ($writeBlocked -and $deleteBlocked) "FileShare.Read did not block write/delete for $path"
        }
    } else {
        [System.IO.File]::AppendAllText($lockedZip, 'tampered')
        Assert-ProbeThrows { Assert-UnchangedStagedReleaseAssets } 'modified staged zip was not detected'
        Close-VerifiedStagedReleaseAssets
        [System.IO.File]::WriteAllBytes($lockedZip, [System.Text.Encoding]::UTF8.GetBytes('locked bundle'))
        Open-VerifiedStagedReleaseAssets -StagedZip $lockedZip -StagedExe $lockedExe -ExpectedZipSha256 $expectedZipSha256 -ExpectedExeSha256 $expectedExeSha256 | Out-Null
        [System.IO.File]::AppendAllText($lockedExe, 'tampered')
        Assert-ProbeThrows { Assert-UnchangedStagedReleaseAssets } 'modified staged executable was not detected'
    }
} finally {
    Close-VerifiedStagedReleaseAssets
}
Remove-Item -LiteralPath $migrateTmpDir -Recurse -Force
$createdMigrateTmp = $false
`
		runConvertPowerShellProbe(t, pwsh, targetDir, []string{
			"GSD_CONVERT_SCRIPT=" + copiedScript,
			"GSD_CONVERT_TARGET=" + targetDir,
			"GSD_CONVERT_STUB=" + stubExe,
		}, probe)
	})

	t.Run("cross-platform contract assertions", func(t *testing.T) {
		raw, err := os.ReadFile(scriptPath)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		for _, token := range []string{
			"Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $DownloadDir",
			"Ensure-MigrateTmpDir",
			"Read-ValidatedReleaseSha256Sums",
			"^v?(?:0|[1-9]\\d*)\\.(?:0|[1-9]\\d*)\\.(?:0|[1-9]\\d*)(?:-[0-9A-Za-z-]+(?:\\.[0-9A-Za-z-]+)*)?(?:\\+[0-9A-Za-z-]+(?:\\.[0-9A-Za-z-]+)*)?$",
			"^([0-9a-fA-F]{64})\\s+\\*?(\\./)?([A-Za-z0-9._+-]+)$",
			`".gsd-migrate-tmp-$PID-" + [Guid]::NewGuid().ToString('N')`,
			`New-Item -ItemType Directory -Path $script:migrateTmpDir -ErrorAction Stop`,
			`[System.IO.FileShare]::Read`,
			`Get-StreamSha256Hex $script:stagedZipStream`,
			`Get-StreamSha256Hex $script:stagedExeStream`,
			`& stat -f '%d:%i:%l' $LiteralPath`,
			`& stat -Lc '%d:%i:%h' -- $LiteralPath`,
			`& $stagedExe update --workspace $workspaceRoot --target-dir $newDir --source $stagedZip --version $gsdVer --sha256 $expectedZipSha256 --binary-sha256 $expectedExeSha256`,
			`Copy-Item -LiteralPath $stagedExe -Destination $wsBinExe`,
			`Join-Path $newDir $exeLeafName`,
			`Close-VerifiedStagedReleaseAssets`,
		} {
			requireConvertScriptToken(t, s, token)
		}
		for _, token := range []string{
			`.TrimStart('*', './')`,
			`Join-Path $scriptRepoRoot ".bin\tmp`,
			`& $gsdExe update`,
			`Copy-Item -LiteralPath $gsdExe -Destination $wsBinExe`,
			`[System.IO.FileShare]::Write`,
			`[System.IO.FileShare]::Delete`,
			`$stagedWinExe`,
			`& stat -f '%d:%i:%l' -- $LiteralPath`,
		} {
			forbidConvertScriptToken(t, s, token)
		}
	})

	t.Run("post-staging source replacement and dual-tree migration", func(t *testing.T) {
		pwsh := resolvePowerShellForConvertTest(t)
		copiedScript, targetDir := copyConvertScriptForTest(t, root)
		tempRoot := t.TempDir()
		fakeSource := filepath.Join(tempRoot, "fake-gsd.go")
		const fakeProgram = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func value(args []string, key string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key { return args[i+1] }
	}
	return ""
}

func main() {
	args := os.Args[1:]
	logPath := os.Getenv("GSD_CONVERT_LOG")
	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			fmt.Fprintln(f, strings.Join(args, "|"))
			_ = f.Close()
		}
	}
	if len(args) == 0 { os.Exit(2) }
	switch args[0] {
	case "version":
		fmt.Println("gsd v1.7.0+build.1")
	case "update":
		tampered := os.Getenv("GSD_CONVERT_TAMPERED")
		deadline := time.Now().Add(15 * time.Second)
		for {
			if _, err := os.Stat(tampered); err == nil { break }
			if time.Now().After(deadline) {
				fmt.Fprintln(os.Stderr, "source was not replaced after staging")
				os.Exit(9)
			}
			time.Sleep(20 * time.Millisecond)
		}
		self, err := os.Executable()
		if err != nil { os.Exit(10) }
		data, err := os.ReadFile(self)
		if err != nil { os.Exit(11) }
		target := value(args, "--target-dir")
		leaf := "gsd"
		if os.PathSeparator == '\\' { leaf += ".exe" }
		if err := os.MkdirAll(target, 0700); err != nil { os.Exit(12) }
		if err := os.WriteFile(filepath.Join(target, leaf), data, 0700); err != nil { os.Exit(13) }
		manifest := "gsd-assets-v" + value(args, "--version") + ".zip"
		bundle, err := os.ReadFile(value(args, "--source"))
		if err != nil { os.Exit(14) }
		if err := os.WriteFile(filepath.Join(target, manifest), bundle, 0600); err != nil { os.Exit(15) }
	case "verify-workspace":
		// No output is required for a successful verification.
	case "gate":
		if len(args) > 1 && args[1] == "line-endings" {
			for _, arg := range args {
				if arg == "--json" { fmt.Print(` + "`" + `{"files":[],"missing_eof_newline_files":[]}` + "`" + `) }
			}
		}
	}
}
`
		if err := os.WriteFile(fakeSource, []byte(fakeProgram), 0o600); err != nil {
			t.Fatal(err)
		}
		fakeExe := filepath.Join(tempRoot, "source-gsd")
		if runtime.GOOS == "windows" {
			fakeExe += ".exe"
		}
		build := exec.Command("go", "build", "-o", fakeExe, fakeSource)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%s: build fake gsd: %v\n%s", convertToGsdMarker, err, out)
		}
		bundle := filepath.Join(tempRoot, "gsd-assets-v1.7.0+build.1.zip")
		if err := os.WriteFile(bundle, []byte("verified bundle bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
		oldDir := filepath.Join(targetDir, ".autoharness")
		newDir := filepath.Join(targetDir, ".gsd")
		for _, dir := range []string{
			filepath.Join(oldDir, "runtime", "tmp", "planted-decoy"),
			newDir,
			filepath.Join(targetDir, ".bin"),
		} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		decoyLeaf := "gsd"
		if runtime.GOOS == "windows" {
			decoyLeaf += ".exe"
		}
		decoy := filepath.Join(oldDir, "runtime", "tmp", "planted-decoy", decoyLeaf)
		if err := os.WriteFile(decoy, []byte("decoy"), 0o600); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(oldDir, "harness-manifest.yaml")
		if err := os.WriteFile(manifest, []byte("gsd_version: \"1.7.0+build.1\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		existingMigrate := filepath.Join(targetDir, ".gsd-migrate-tmp-preexisting")
		if err := os.MkdirAll(existingMigrate, 0o700); err != nil {
			t.Fatal(err)
		}
		tamperedMarker := filepath.Join(tempRoot, "source-tampered")
		commandLog := filepath.Join(tempRoot, "commands.log")
		watcherDone := make(chan error, 1)
		go func() {
			deadline := time.Now().Add(30 * time.Second)
			for time.Now().Before(deadline) {
				staged, _ := filepath.Glob(filepath.Join(targetDir, ".gsd-migrate-tmp-*", "migrate-src-*", decoyLeaf))
				if len(staged) > 0 {
					writeErr := os.WriteFile(fakeExe, []byte("tampered failing source binary"), 0o600)
					if writeErr == nil {
						if err := os.WriteFile(tamperedMarker, []byte("replaced"), 0o600); err != nil {
							watcherDone <- err
							return
						}
						watcherDone <- nil
						return
					}
				}
				time.Sleep(10 * time.Millisecond)
			}
			watcherDone <- fmt.Errorf("staged executable did not appear")
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-File", copiedScript,
			"-WorkspacePath", targetDir,
			"-ReleaseTag", "v1.7.0+build.1",
			"-GsdBinaryPath", fakeExe,
			"-BundlePath", bundle,
			"-SkipKbdbConvert",
		)
		cmd.Dir = targetDir
		cmd.Env = append(os.Environ(),
			"GSD_CONVERT_TAMPERED="+tamperedMarker,
			"GSD_CONVERT_LOG="+commandLog,
		)
		out, runErr := cmd.CombinedOutput()
		watchErr := <-watcherDone
		if runErr != nil {
			t.Fatalf("%s: full migration probe failed: %v (watcher: %v)\n%s", convertToGsdMarker, runErr, watchErr, out)
		}
		if watchErr != nil {
			t.Fatalf("%s: source-replacement watcher failed: %v", convertToGsdMarker, watchErr)
		}
		if ctx.Err() != nil {
			t.Fatalf("%s: full migration probe timed out: %v\n%s", convertToGsdMarker, ctx.Err(), out)
		}
		if _, err := os.Stat(existingMigrate); err != nil {
			t.Fatalf("%s: pre-existing migration temp directory was removed: %v", convertToGsdMarker, err)
		}
		stagedDirs, err := filepath.Glob(filepath.Join(targetDir, ".gsd-migrate-tmp-*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range stagedDirs {
			if dir != existingMigrate {
				t.Fatalf("%s: invocation-owned migration directory survived cleanup: %s", convertToGsdMarker, dir)
			}
		}
		installed := filepath.Join(newDir, decoyLeaf)
		binExe := filepath.Join(targetDir, ".bin", decoyLeaf)
		for _, path := range []string{installed, binExe} {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%s: read %s: %v", convertToGsdMarker, path, err)
			}
			sum := sha256.Sum256(data)
			if got := hex.EncodeToString(sum[:]); got == "" {
				t.Fatalf("%s: empty digest for %s", convertToGsdMarker, path)
			}
			if strings.Contains(string(data), "tampered") {
				t.Fatalf("%s: source replacement contaminated %s", convertToGsdMarker, path)
			}
		}
		logBytes, err := os.ReadFile(commandLog)
		if err != nil {
			t.Fatal(err)
		}
		log := string(logBytes)
		for _, command := range []string{"update|", "verify-workspace|", "gate|line-endings"} {
			if !strings.Contains(log, command) {
				t.Fatalf("%s: staged/installed execution missing %q in log\n%s", convertToGsdMarker, command, log)
			}
		}
		movedDecoy := filepath.Join(newDir, "runtime", "tmp", "planted-decoy", decoyLeaf)
		if data, err := os.ReadFile(movedDecoy); err != nil || string(data) != "decoy" {
			t.Fatalf("%s: dual-tree decoy merge was not preserved: %v, %q", convertToGsdMarker, err, data)
		}
	})
}
