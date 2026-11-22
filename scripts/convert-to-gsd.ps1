#Requires -Version 5.1
<#
.SYNOPSIS
    Migrates an existing autoharness workspace installation to GSD (.gsd and gsd.exe).

.DESCRIPTION
    Performs a full, deterministic in-place migration of a target workspace from
    `autoharness` (`.autoharness/`) to `gsd` (`.gsd/`):
      1. Pulls the latest release of GSD (`gsd-windows-amd64.exe`,
         `gsd-assets-v<version>.zip`, and `SHA256SUMS`) from GitHub Releases
         (`softwaresalt/GSD`), verifying SHA-256 checksums before activation
         (with automatic fallback to a local build only when no GitHub Release
         is published yet and `-RequireGitHubRelease` is not set).
      2. Renames or merges `.autoharness` -> `.gsd` (using `git mv` for Git-tracked
         files and `Move-Item` for untracked state), and removes obsolete Python
         runtime artifacts (`.venv`, `__pycache__`, `*.whl`, `autoharness*.exe`).
      3. Cleans up local workspace `.copilot/plugins/autoharness` artifacts
         (plus `.copilot/installed-plugins/*autoharness*`, `.copilot/marketplaces/*autoharness*`,
         and stale `autoharness` entries in `.copilot/installed-plugins.lock`,
         `.copilot/config.json`, and `.copilot/settings.json`).
      4. Optionally runs `scripts/convert-to-kbdb.ps1` if `.graphtor` is present.
      5. Provisions the workspace-local `.gsd/` Go runtime (`gsd.exe`,
         `gsd-assets-v<version>.zip`, `gsd-assets.zip`, `SHA256SUMS`, and
         `runtime-manifest.json`) and updates `.bin\gsd.exe` when `.bin\` exists.
      6. Upgrades `.gsd/config.yaml` (strips retired `agent-intercom` and folded
         core packs from `capability_packs`, maps `graphtor-docs` -> `kbdb`, bumps
         `schema_version` to `1.3.0` or `1.4.0`, and writes a `.bak` backup),
         `.gsd/workspace-profile.yaml`, `.gsd/backlog-registry.yaml`, and
         `.gsd/carry-forward.yaml`.
      7. Rewrites `.gitignore`, `.mcp.json` (and editor MCP configs), `.env.local`,
         `start.ps1`/`start.sh`, `.githooks/*`, `scripts/*`, `.github/workflows/*.yml`,
         `AGENTS.md`, `CLAUDE.md`, and `.github/**` from `autoharness`/`.autoharness`
         to `gsd`/`.gsd`, removing retired `agent-intercom.instructions.md`.
      8. Updates `.gsd/harness-manifest.yaml` (`autoharness_version` -> `gsd_version`,
         `autoharness_home` -> `gsd_home`, pack lists, artifact paths) and recomputes
         canonical LF SHA-256 digests (`profile_hash`, `config_hash`, and `artifacts[].checksum`).
      9. Runs `gsd verify-workspace` and `gsd gate line-endings` to confirm a clean
         migration.

    Every path touched is validated against the workspace root; symlinks or junctions
    on the workspace root or any ancestor segment are refused before any change.

.PARAMETER WorkspacePath
    Root directory of the target workspace to migrate. Defaults to the current directory.

.PARAMETER ReleaseRepo
    GitHub `owner/repo` from which to pull the latest GSD release. Defaults to `softwaresalt/GSD`.

.PARAMETER ReleaseTag
    Release tag to pull from GitHub (`latest` or a specific tag like `v1.6.0`). Defaults to `latest`.

.PARAMETER RequireGitHubRelease
    Fail closed if the GitHub release cannot be downloaded (disables fallback to local GSD repo build).

.PARAMETER GsdBinaryPath
    Optional local override path to `gsd.exe` (used only when explicitly passed or as fallback).

.PARAMETER BundlePath
    Optional local override path to `gsd-assets-v<version>.zip` (used only when explicitly passed or as fallback).

.PARAMETER SchemaVersion
    Target `.gsd/config.yaml` schema version (`1.3.0` or `1.4.0`). Defaults to `1.3.0`
    (preserves `1.4.0` if already declared).

.PARAMETER Register
    Optional IDE/CLI agent registration target (`vscode`, `copilot-cli`, `claude`,
    `codex`, or `none`). Defaults to `none`.

.PARAMETER SkipKbdbConvert
    Skip automatic `.graphtor` -> `.kbdb` conversion via `convert-to-kbdb.ps1`.

.PARAMETER SkipVerify
    Skip running `gsd verify-workspace` and `gsd gate line-endings` at completion.

.EXAMPLE
    .\scripts\convert-to-gsd.ps1 -WorkspacePath C:\Source\GitHub\backlogit -WhatIf
    Previews all migration steps without modifying any files.

.EXAMPLE
    .\scripts\convert-to-gsd.ps1 -WorkspacePath C:\Source\GitHub\backlogit
    Pulls the latest GSD release from GitHub, migrates the workspace, cleans up
    .copilot/plugins/autoharness, and verifies the result.
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [Parameter(Position = 0)]
    [string]$WorkspacePath = (Get-Location).Path,

    [Parameter()]
    [string]$ReleaseRepo = 'softwaresalt/GSD',

    [Parameter()]
    [string]$ReleaseTag = 'latest',

    [Parameter()]
    [switch]$RequireGitHubRelease,

    [Parameter()]
    [string]$GsdBinaryPath,

    [Parameter()]
    [string]$BundlePath,

    [Parameter()]
    [ValidateSet('1.3.0', '1.4.0')]
    [string]$SchemaVersion = '1.3.0',

    [Parameter()]
    [ValidateSet('vscode', 'copilot-cli', 'claude', 'codex', 'none')]
    [string]$Register = 'none',

    [Parameter()]
    [switch]$SkipKbdbConvert,

    [Parameter()]
    [switch]$SkipVerify
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$scriptRepoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path

function Write-Step([string]$Message) {
    Write-Host "[gsd-migrate] $Message" -ForegroundColor Cyan
}

function Write-Ok([string]$Message) {
    Write-Host "[gsd-migrate] OK: $Message" -ForegroundColor Green
}

function Write-WarnMsg([string]$Message) {
    Write-Host "[gsd-migrate] WARNING: $Message" -ForegroundColor Yellow
}

function Test-IsReparsePoint([string]$LiteralPath) {
    $item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction SilentlyContinue
    if ($null -eq $item) {
        return $false
    }
    return [bool]($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint)
}

function Test-DirectoryCaseSensitive([string]$LiteralPath) {
    if ([System.IO.Path]::DirectorySeparatorChar -ne '\') {
        return $true
    }
    try {
        $info = & fsutil.exe file queryCaseSensitiveInfo $LiteralPath 2>$null
        return ($LASTEXITCODE -eq 0 -and (($info -join ' ') -match '(?i)\benabled\b'))
    } catch {
        return $false
    }
}

function Assert-WorkspaceContainedPath {
    param(
        [Parameter(Mandatory = $true)][string]$WorkspaceRoot,
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [switch]$AllowRoot
    )
    if (Test-IsReparsePoint $WorkspaceRoot) {
        throw "Refusing to operate on symlink or junction workspace root: $WorkspaceRoot"
    }
    $separator = [System.IO.Path]::DirectorySeparatorChar
    $fullRoot = [System.IO.Path]::GetFullPath($WorkspaceRoot).TrimEnd('\', '/')
    $fullTarget = [System.IO.Path]::GetFullPath($LiteralPath).TrimEnd('\', '/')
    $comparison = if (Test-DirectoryCaseSensitive $WorkspaceRoot) {
        [System.StringComparison]::Ordinal
    } else {
        [System.StringComparison]::OrdinalIgnoreCase
    }

    if ($fullTarget.Equals($fullRoot, $comparison)) {
        if ($AllowRoot) {
            return
        }
        throw "Refusing to operate on the workspace root itself: $LiteralPath"
    }
    if (-not $fullTarget.StartsWith($fullRoot + $separator, $comparison)) {
        throw "Refusing to operate on path outside workspace root '$WorkspaceRoot': $LiteralPath"
    }

    $current = $fullRoot
    $relative = $fullTarget.Substring($fullRoot.Length + 1)
    foreach ($segment in @($relative -split '[\\/]' | Where-Object { $_ -ne '' })) {
        $current = Join-Path $current $segment
        if (Test-IsReparsePoint $current) {
            throw "Refusing to operate on symlink or junction along path: $current"
        }
        if (-not (Test-Path -LiteralPath $current)) {
            break
        }
    }
}

function Write-Utf8NoBomLf([string]$LiteralPath, [string]$Content) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $LiteralPath
    $lfContent = $Content.TrimStart([char]0xFEFF) -replace "`r`n", "`n" -replace "`r", "`n"
    if ($lfContent.Length -gt 0) {
        $lfContent = $lfContent.TrimEnd("`n") + "`n"
    }
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($LiteralPath, $lfContent, $utf8NoBom)
}

function Get-CanonicalLfSha256([string]$LiteralPath) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $LiteralPath
    $rawBytes = [System.IO.File]::ReadAllBytes($LiteralPath)
    # Normalize CRLF (0x0D 0x0A) -> LF (0x0A) matching canonicalGitBlobDigest
    $out = New-Object System.IO.MemoryStream($rawBytes.Length)
    for ($i = 0; $i -lt $rawBytes.Length; $i++) {
        if ($rawBytes[$i] -eq 0x0D -and ($i + 1) -lt $rawBytes.Length -and $rawBytes[$i + 1] -eq 0x0A) {
            continue
        }
        $out.WriteByte($rawBytes[$i])
    }
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $hashBytes = $sha.ComputeHash($out.ToArray())
        return ([System.BitConverter]::ToString($hashBytes) -replace '-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
        $out.Dispose()
    }
}

function Test-GitTracked([string]$RepoRoot, [string]$RelativePath) {
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
        return $false
    }
    $previousPreference = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $insideWorkTree = & git -C $RepoRoot rev-parse --is-inside-work-tree 2>$null
        if ($LASTEXITCODE -ne 0 -or $insideWorkTree -ne 'true') {
            return $false
        }
        $tracked = & git -C $RepoRoot ls-files -- $RelativePath 2>$null
        return ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace(($tracked -join '')))
    } finally {
        $ErrorActionPreference = $previousPreference
    }
}

function Get-FileSha256Hex([string]$LiteralPath) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $bytes = [System.IO.File]::ReadAllBytes($LiteralPath)
        return ([System.BitConverter]::ToString($sha.ComputeHash($bytes)) -replace '-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
    }
}

function Test-ValidReleaseSemverTag([string]$Tag) {
    if ([string]::IsNullOrWhiteSpace($Tag) -or $Tag -cnotmatch '^[\x21-\x7E]+$') {
        return $false
    }
    $pattern = '^v?(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$'
    return [System.Text.RegularExpressions.Regex]::IsMatch(
        $Tag,
        $pattern,
        [System.Text.RegularExpressions.RegexOptions]::ECMAScript
    )
}

function Assert-ValidReleaseRepository([string]$Repository) {
    if ($Repository -cnotmatch '^[A-Za-z0-9](?:[A-Za-z0-9_.-]*[A-Za-z0-9])?/[A-Za-z0-9](?:[A-Za-z0-9_.-]*[A-Za-z0-9])?$') {
        throw "Invalid GitHub release repository '$Repository'; expected owner/repo."
    }
    $parts = $Repository -split '/', 0, 'SimpleMatch'
    if ($parts.Count -ne 2 -or $parts -contains '.' -or $parts -contains '..') {
        throw "Invalid GitHub release repository '$Repository'; expected owner/repo."
    }
}

function Set-PrivatePosixMode([string]$LiteralPath, [string]$OctalMode) {
    if ([System.IO.Path]::DirectorySeparatorChar -eq '\') {
        return
    }
    & chmod $OctalMode -- $LiteralPath
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to set mode $OctalMode on $LiteralPath."
    }
}

function Get-WindowsExecutablePath([string]$LiteralPath) {
    if ([System.IO.Path]::DirectorySeparatorChar -ne '\') {
        return $LiteralPath
    }
    if ($null -eq ('GsdKernel32ShortPath' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;

public static class GsdKernel32ShortPath
{
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    public static extern uint GetShortPathName(
        string longPath,
        StringBuilder shortPath,
        uint bufferSize);
}
'@
    }
    $buffer = New-Object System.Text.StringBuilder(32768)
    $apiPath = if ($LiteralPath.StartsWith('\\?\')) { $LiteralPath } else { '\\?\' + $LiteralPath }
    $length = [GsdKernel32ShortPath]::GetShortPathName($apiPath, $buffer, $buffer.Capacity)
    if ($length -eq 0 -or $length -ge $buffer.Capacity) {
        return $LiteralPath
    }
    return $buffer.ToString()
}

function Ensure-MigrateTmpDir {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $script:migrateTmpDir
    if ($script:createdMigrateTmp) {
        if (-not (Test-Path -LiteralPath $script:migrateTmpDir -PathType Container) -or
            (Test-IsReparsePoint $script:migrateTmpDir)) {
            throw "Owned migration staging directory disappeared or changed: $script:migrateTmpDir"
        }
        Set-PrivatePosixMode -LiteralPath $script:migrateTmpDir -OctalMode '0700'
        return
    }
    New-Item -ItemType Directory -Path $script:migrateTmpDir -ErrorAction Stop | Out-Null
    $script:createdMigrateTmp = $true
    Set-PrivatePosixMode -LiteralPath $script:migrateTmpDir -OctalMode '0700'
}

function Assert-NoReparsePointsUnderDirectory([string]$LiteralPath) {
    if (-not (Test-Path -LiteralPath $LiteralPath -PathType Container)) {
        return
    }
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $LiteralPath
    $pending = New-Object System.Collections.Generic.Queue[string]
    $pending.Enqueue($LiteralPath)
    while ($pending.Count -gt 0) {
        $current = $pending.Dequeue()
        if (Test-IsReparsePoint $current) {
            throw "Refusing to migrate directory tree containing a symlink or junction: $current"
        }
        foreach ($entry in @(Get-ChildItem -LiteralPath $current -Force -ErrorAction Stop)) {
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $entry.FullName
            if (Test-IsReparsePoint $entry.FullName) {
                throw "Refusing to migrate directory tree containing a symlink or junction: $($entry.FullName)"
            }
            if ($entry.PSIsContainer) {
                $pending.Enqueue($entry.FullName)
            }
        }
    }
}

function Read-ValidatedReleaseSha256Sums([string]$SumsFile, [string[]]$RequiredAssets) {
    if (-not (Test-Path -LiteralPath $SumsFile -PathType Leaf) -or (Test-IsReparsePoint $SumsFile)) {
        throw "SHA256SUMS is not a regular file: $SumsFile"
    }
    $linePattern = '^([0-9a-fA-F]{64})\s+\*?(\./)?([A-Za-z0-9._+-]+)$'
    $result = @{}
    foreach ($line in [System.IO.File]::ReadAllLines($SumsFile)) {
        if ($line.Length -eq 0) {
            throw "Malformed SHA256SUMS line: blank lines are not allowed."
        }
        $match = [System.Text.RegularExpressions.Regex]::Match(
            $line,
            $linePattern,
            [System.Text.RegularExpressions.RegexOptions]::ECMAScript
        )
        if (-not $match.Success) {
            throw "Malformed SHA256SUMS line: $line"
        }
        $name = $match.Groups[3].Value
        if ($name -eq '.' -or $name -eq '..' -or $name.Contains('..') -or
            $name.Contains('/') -or $name.Contains('\') -or $name.Contains(':') -or
            $name -cnotmatch '^[A-Za-z0-9._+-]+$') {
            throw "Unsafe asset name in SHA256SUMS: $name"
        }
        if ($result.ContainsKey($name)) {
            throw "Duplicate SHA256SUMS asset key: $name"
        }
        $result[$name] = $match.Groups[1].Value.ToLowerInvariant()
    }
    foreach ($required in $RequiredAssets) {
        if (-not $result.ContainsKey($required)) {
            throw "SHA256SUMS is missing required asset: $required"
        }
    }
    return $result
}

function Get-StreamSha256Hex([System.IO.FileStream]$Stream) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $Stream.Position = 0
        $hash = $sha.ComputeHash($Stream)
        return ([System.BitConverter]::ToString($hash) -replace '-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
        $Stream.Position = 0
    }
}

function Get-PosixFileIdentity([string]$LiteralPath) {
    if ([System.IO.Path]::DirectorySeparatorChar -eq '\') {
        return $null
    }
    $item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction Stop
    if (($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0 -or $item.PSIsContainer) {
        throw "Staged release asset must be a regular file, not a symlink or reparse point: $LiteralPath"
    }
    if ([System.Runtime.InteropServices.RuntimeInformation]::IsOSPlatform([System.Runtime.InteropServices.OSPlatform]::OSX)) {
        $identity = (& stat -f '%d:%i:%l' $LiteralPath 2>$null | Out-String).Trim()
    } else {
        $identity = (& stat -Lc '%d:%i:%h' -- $LiteralPath 2>$null | Out-String).Trim()
    }
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($identity)) {
        throw "Failed to inspect staged release identity: $LiteralPath"
    }
    $parts = $identity -split ':'
    if ($parts.Count -ne 3 -or $parts[2] -ne '1') {
        throw "Staged release asset must be a single-link regular file: $LiteralPath"
    }
    return ($parts[0] + ':' + $parts[1])
}

function Assert-UnchangedStagedReleaseAssets {
    if ($null -eq $script:stagedExeStream -or $null -eq $script:stagedZipStream) {
        throw "Verified staged release streams are not open."
    }
    if ((Get-StreamSha256Hex $script:stagedZipStream) -ne $script:expectedZipSha256 -or
        (Get-StreamSha256Hex $script:stagedExeStream) -ne $script:expectedExeSha256) {
        throw "Verified staged release artifact changed after verification."
    }
    if ([System.IO.Path]::DirectorySeparatorChar -ne '\') {
        $zipIdentityNow = Get-PosixFileIdentity -LiteralPath $script:stagedZip
        $exeIdentityNow = Get-PosixFileIdentity -LiteralPath $script:stagedExe
        if ($zipIdentityNow -ne $script:stagedZipIdentity -or $exeIdentityNow -ne $script:stagedExeIdentity) {
            throw "Staged release artifact identity changed after verification."
        }
    }
}

function Open-VerifiedStagedExecutable([string]$StagedExe, [string]$ExpectedExeSha256) {
    if ($null -eq $script:stagedExeStream) {
        $script:stagedExe = $StagedExe
        $script:expectedExeSha256 = $ExpectedExeSha256
        $script:stagedExeStream = [System.IO.File]::Open(
            $StagedExe,
            [System.IO.FileMode]::Open,
            [System.IO.FileAccess]::Read,
            [System.IO.FileShare]::Read
        )
        $script:stagedExeIdentity = Get-PosixFileIdentity -LiteralPath $StagedExe
    }
    try {
        if ((Get-StreamSha256Hex $script:stagedExeStream) -ne $ExpectedExeSha256) {
            throw "SHA-256 mismatch for staged executable $StagedExe."
        }
        if ([System.IO.Path]::DirectorySeparatorChar -ne '\' -and
            (Get-PosixFileIdentity -LiteralPath $StagedExe) -ne $script:stagedExeIdentity) {
            throw "Staged executable identity changed during verification: $StagedExe"
        }
    } catch {
        if ($null -ne $script:stagedExeStream) {
            $script:stagedExeStream.Dispose()
            $script:stagedExeStream = $null
        }
        throw
    }
}

function Open-VerifiedStagedReleaseAssets([string]$StagedZip, [string]$StagedExe, [string]$ExpectedZipSha256, [string]$ExpectedExeSha256) {
    $exeStream = $null
    $zipStream = $null
    try {
        $script:stagedZip = $StagedZip
        $script:stagedExe = $StagedExe
        $script:expectedZipSha256 = $ExpectedZipSha256
        $script:expectedExeSha256 = $ExpectedExeSha256
        Open-VerifiedStagedExecutable -StagedExe $StagedExe -ExpectedExeSha256 $ExpectedExeSha256
        $exeStream = $script:stagedExeStream
        $zipStream = [System.IO.File]::Open(
            $StagedZip,
            [System.IO.FileMode]::Open,
            [System.IO.FileAccess]::Read,
            [System.IO.FileShare]::Read
        )
        $script:stagedZipStream = $zipStream
        $script:stagedZipIdentity = Get-PosixFileIdentity -LiteralPath $StagedZip
        if ((Get-StreamSha256Hex $zipStream) -ne $ExpectedZipSha256) {
            throw "SHA-256 mismatch for staged bundle $StagedZip."
        }
        $script:stagedExeStream = $exeStream
        $script:stagedZipStream = $zipStream
        Assert-UnchangedStagedReleaseAssets
        return @{
            ExeStream = $exeStream
            ZipStream = $zipStream
        }
    } catch {
        if ($null -ne $zipStream) {
            $zipStream.Dispose()
        }
        if ($null -ne $exeStream) {
            $exeStream.Dispose()
        }
        $script:stagedExeStream = $null
        $script:stagedZipStream = $null
        throw
    }
}

function Close-VerifiedStagedReleaseAssets {
    if ($null -ne $script:stagedZipStream) {
        $script:stagedZipStream.Dispose()
        $script:stagedZipStream = $null
    }
    if ($null -ne $script:stagedExeStream) {
        $script:stagedExeStream.Dispose()
        $script:stagedExeStream = $null
    }
}

function Resolve-LocalFallbackGsdExecutable {
    if (-not [string]::IsNullOrWhiteSpace($GsdBinaryPath)) {
        if (-not (Test-Path -LiteralPath $GsdBinaryPath -PathType Leaf)) {
            throw "Specified -GsdBinaryPath does not exist: $GsdBinaryPath"
        }
        return (Resolve-Path -LiteralPath $GsdBinaryPath).Path
    }
    $candidates = @(
        (Join-Path $scriptRepoRoot '.bin\gsd.exe'),
        (Join-Path $scriptRepoRoot '.gsd\gsd.exe'),
        (Join-Path $scriptRepoRoot 'gsd.exe'),
        (Join-Path $HOME '.gsd\gsd.exe')
    )
    foreach ($cand in $candidates) {
        if (Test-Path -LiteralPath $cand -PathType Leaf) {
            return (Resolve-Path -LiteralPath $cand).Path
        }
    }
    $cmd = Get-Command 'gsd.exe', 'gsd' -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($null -ne $cmd) {
        return $cmd.Source
    }
    throw "Could not locate gsd.exe from GitHub Release or local fallback. Pass -GsdBinaryPath or publish a release to $ReleaseRepo."
}

function Fetch-GitHubReleasePackage([string]$DownloadDir) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $DownloadDir
    Assert-ValidReleaseRepository -Repository $ReleaseRepo
    if ($ReleaseTag -ne 'latest' -and -not (Test-ValidReleaseSemverTag $ReleaseTag)) {
        throw "Invalid GitHub release tag '$ReleaseTag'; expected a SemVer 2.0 tag."
    }
    if (-not [string]::IsNullOrWhiteSpace($GsdBinaryPath) -and -not [string]::IsNullOrWhiteSpace($BundlePath)) {
        return $null
    }
    Write-Step "Querying GitHub release ($ReleaseTag) from $ReleaseRepo..."
    $resolvedTag = $null

    $ghCmd = Get-Command gh -ErrorAction SilentlyContinue
    if ($null -ne $ghCmd) {
        $prevPref = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            $ghArgs = @('release', 'view')
            if ($ReleaseTag -ne 'latest') {
                $ghArgs += $ReleaseTag
            }
            $ghArgs += @('--repo', $ReleaseRepo, '--json', 'tagName', '--jq', '.tagName')
            $tagOut = (& $ghCmd.Source @ghArgs 2>$null | Out-String).Trim()
            if ($LASTEXITCODE -eq 0 -and (Test-ValidReleaseSemverTag $tagOut)) {
                $resolvedTag = $tagOut
            }
        } finally {
            $ErrorActionPreference = $prevPref
        }
    }

    if ([string]::IsNullOrWhiteSpace($resolvedTag)) {
        try {
            $apiUrl = if ($ReleaseTag -eq 'latest') {
                "https://api.github.com/repos/$ReleaseRepo/releases/latest"
            } else {
                $tagNorm = if ($ReleaseTag.StartsWith('v')) { $ReleaseTag } else { "v$ReleaseTag" }
                "https://api.github.com/repos/$ReleaseRepo/releases/tags/$tagNorm"
            }
            $headers = @{ 'Accept' = 'application/vnd.github+json'; 'User-Agent' = 'gsd-migrate-script' }
            if ($env:GITHUB_TOKEN) {
                $headers['Authorization'] = "Bearer $($env:GITHUB_TOKEN)"
            }
            $relInfo = Invoke-RestMethod -Uri $apiUrl -Headers $headers -TimeoutSec 20 -ErrorAction Stop
            if ($relInfo -and $relInfo.tag_name) {
                $candidateTag = [string]$relInfo.tag_name
                if (Test-ValidReleaseSemverTag $candidateTag) {
                    $resolvedTag = $candidateTag
                }
            }
        } catch {
            $resolvedTag = $null
        }
    }

    if ([string]::IsNullOrWhiteSpace($resolvedTag)) {
        if ($RequireGitHubRelease) {
            throw "Failed to resolve release ($ReleaseTag) from GitHub repository $ReleaseRepo (and -RequireGitHubRelease was specified)."
        }
        Write-WarnMsg "No published GitHub Release ($ReleaseTag) found on $ReleaseRepo; falling back to local GSD binary/bundle."
        return $null
    }

    $ver = $resolvedTag.TrimStart('v')
    $verZipName = "gsd-assets-v$ver.zip"
    $binAssetName = if ([System.IO.Path]::DirectorySeparatorChar -eq '\') {
        'gsd-windows-amd64.exe'
    } elseif ($IsMacOS) {
        'gsd-darwin-arm64'
    } else {
        'gsd-linux-amd64'
    }

    if ($WhatIfPreference) {
        Write-Step "[WhatIf] Would download $resolvedTag ($binAssetName, $verZipName, SHA256SUMS) from https://github.com/$ReleaseRepo/releases/download/$resolvedTag"
        return @{
            Version    = $ver
            Tag        = $resolvedTag
            ExePath    = $null
            BundlePath = $null
            ZipSha256  = $null
            ExeSha256  = $null
            WhatIf     = $true
        }
    }

    $downloadDirCreated = $false
    try {
        if ($null -ne $script:migrateTmpDir) {
            Ensure-MigrateTmpDir
        }
        New-Item -ItemType Directory -Path $DownloadDir -ErrorAction Stop | Out-Null
        $downloadDirCreated = $true
        $downloadedViaGh = $false
        if ($null -ne $ghCmd) {
            $prevPref = $ErrorActionPreference
            $ErrorActionPreference = 'Continue'
            try {
                Write-Step "Downloading release $resolvedTag assets from $ReleaseRepo via 'gh release download'..."
                & $ghCmd.Source release download $resolvedTag --repo $ReleaseRepo --dir $DownloadDir --pattern 'SHA256SUMS' --pattern $binAssetName --pattern $verZipName 2>$null
                if ($LASTEXITCODE -eq 0 -and (Test-Path -LiteralPath (Join-Path $DownloadDir 'SHA256SUMS') -PathType Leaf)) {
                    $downloadedViaGh = $true
                }
            } finally {
                $ErrorActionPreference = $prevPref
            }
        }

        if (-not $downloadedViaGh) {
            $baseDownloadUrl = "https://github.com/$ReleaseRepo/releases/download/$resolvedTag"
            Write-Step "Downloading release $resolvedTag assets from $baseDownloadUrl..."
            foreach ($asset in @('SHA256SUMS', $binAssetName, $verZipName)) {
                $assetUrl = "$baseDownloadUrl/$asset"
                $destFile = Join-Path $DownloadDir $asset
                Invoke-WebRequest -Uri $assetUrl -OutFile $destFile -UseBasicParsing -TimeoutSec 60 -ErrorAction Stop
            }
        }

        $sumsFile = Join-Path $DownloadDir 'SHA256SUMS'
        $dlExe = Join-Path $DownloadDir $binAssetName
        $dlZip = Join-Path $DownloadDir $verZipName
        if (-not (Test-Path -LiteralPath $sumsFile -PathType Leaf) -or
            -not (Test-Path -LiteralPath $dlExe -PathType Leaf) -or
            -not (Test-Path -LiteralPath $dlZip -PathType Leaf)) {
            throw "Downloaded GitHub release $resolvedTag is missing one or more required assets (SHA256SUMS, $binAssetName, $verZipName)."
        }

        $expectedSums = Read-ValidatedReleaseSha256Sums -SumsFile $sumsFile -RequiredAssets @($binAssetName, $verZipName)
        $expectedExeSha256 = $expectedSums[$binAssetName]
        $expectedZipSha256 = $expectedSums[$verZipName]
        $actualExeSha = Get-FileSha256Hex $dlExe
        $actualZipSha = Get-FileSha256Hex $dlZip
        if ($expectedExeSha256 -ne $actualExeSha) {
            throw "SHA-256 mismatch for downloaded $binAssetName (expected $expectedExeSha256, got $actualExeSha)."
        }
        if ($expectedZipSha256 -ne $actualZipSha) {
            throw "SHA-256 mismatch for downloaded $verZipName (expected $expectedZipSha256, got $actualZipSha)."
        }

        $localGsdExe = Join-Path $DownloadDir $exeLeafName
        Copy-Item -LiteralPath $dlExe -Destination $localGsdExe -Force
        Set-PrivatePosixMode -LiteralPath $localGsdExe -OctalMode '0500'
        if ((Get-FileSha256Hex $localGsdExe) -ne $expectedExeSha256) {
            throw "SHA-256 mismatch after copying verified release executable."
        }
        Write-Ok "Downloaded and verified GitHub Release $resolvedTag from $ReleaseRepo"

        return @{
            Version    = $ver
            Tag        = $resolvedTag
            ExePath    = $localGsdExe
            BundlePath = $dlZip
            ZipSha256  = $expectedZipSha256
            ExeSha256  = $expectedExeSha256
            WhatIf     = $false
        }
    } catch {
        if ($downloadDirCreated -and (Test-Path -LiteralPath $DownloadDir)) {
            Remove-Item -LiteralPath $DownloadDir -Recurse -Force -ErrorAction SilentlyContinue
        }
        throw
    }
}

$exeLeafName = if ([System.IO.Path]::DirectorySeparatorChar -eq '\') { 'gsd.exe' } else { 'gsd' }
$workspaceRoot = $null
$migrateTmpDir = $null
$createdMigrateTmp = $false
$expectedExeSha256 = $null
$expectedZipSha256 = $null
$stagedExe = $null
$stagedZip = $null
$stagedExeStream = $null
$stagedZipStream = $null
$stagedExeIdentity = $null
$stagedZipIdentity = $null

if ($MyInvocation.InvocationName -eq '.') {
    return
}

# ── 0. Validate Workspace & Pull Latest GSD Release from GitHub ──────────────
if (-not (Test-Path -LiteralPath $WorkspacePath -PathType Container)) {
    throw "Workspace directory not found: $WorkspacePath"
}
if (Test-IsReparsePoint $WorkspacePath) {
    throw "Refusing to migrate a workspace root that is a symlink or junction: $WorkspacePath"
}

$workspaceRoot = (Resolve-Path -LiteralPath $WorkspacePath).Path
Write-Step "Target workspace: $workspaceRoot"

$oldDir = Join-Path $workspaceRoot '.autoharness'
$newDir = Join-Path $workspaceRoot '.gsd'
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $oldDir
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newDir

$migrateTmpDir = Join-Path $workspaceRoot (".gsd-migrate-tmp-$PID-" + [Guid]::NewGuid().ToString('N'))
$ghDownloadDir = Join-Path $migrateTmpDir 'gh-release'
$stageSrcDir = $null
$tempBuiltZip = $null

try {
    Assert-NoReparsePointsUnderDirectory -LiteralPath $oldDir
    Assert-NoReparsePointsUnderDirectory -LiteralPath $newDir
    $ghReleasePkg = Fetch-GitHubReleasePackage -DownloadDir $ghDownloadDir

    $gsdExe = $null
    $gsdVer = '1.6.0'
    $resolvedBundle = $null

    if ($null -ne $ghReleasePkg) {
        $gsdVer = $ghReleasePkg.Version
        if (-not $ghReleasePkg.WhatIf) {
            $gsdExe = $ghReleasePkg.ExePath
            $resolvedBundle = $ghReleasePkg.BundlePath
            $expectedExeSha256 = $ghReleasePkg.ExeSha256
            $expectedZipSha256 = $ghReleasePkg.ZipSha256
        } else {
            $gsdExe = Resolve-LocalFallbackGsdExecutable
        }
    } else {
        $gsdExe = Resolve-LocalFallbackGsdExecutable
        $verOutput = (& $gsdExe version 2>$null | Out-String).Trim()
        $versionCandidate = $null
        if ($verOutput -match '(?i)(?:gsd\s+)?(v?(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?)') {
            $versionCandidate = $Matches[1]
        }
        if (-not [string]::IsNullOrWhiteSpace($versionCandidate) -and (Test-ValidReleaseSemverTag $versionCandidate)) {
            $gsdVer = $versionCandidate.TrimStart('v')
        }
        Write-Step "Using local gsd binary: $gsdExe (version $gsdVer)"
        $expectedExeSha256 = Get-FileSha256Hex $gsdExe
    }

# ── 1. Rename or Merge .autoharness -> .gsd ──────────────────────────────────
if (Test-Path -LiteralPath $oldDir -PathType Container) {
    if (-not (Test-Path -LiteralPath $newDir -PathType Container)) {
        $useGitMv = Test-GitTracked -RepoRoot $workspaceRoot -RelativePath '.autoharness'
        if ($PSCmdlet.ShouldProcess($oldDir, "Rename .autoharness to .gsd")) {
            if ($useGitMv) {
                Write-Step "Renaming tracked files in .autoharness -> .gsd via 'git mv'..."
                & git -C $workspaceRoot mv -- '.autoharness' '.gsd'
                if ($LASTEXITCODE -ne 0) {
                    throw "'git mv .autoharness .gsd' failed with exit code $LASTEXITCODE."
                }
                # Move any remaining untracked/ignored files from .autoharness into .gsd
                if (Test-Path -LiteralPath $oldDir -PathType Container) {
                    Get-ChildItem -LiteralPath $oldDir -Force | ForEach-Object {
                        $dest = Join-Path $newDir $_.Name
                        Move-Item -LiteralPath $_.FullName -Destination $dest -Force
                    }
                    Remove-Item -LiteralPath $oldDir -Force -Recurse
                }
            } else {
                Write-Step "Moving untracked .autoharness -> .gsd..."
                Move-Item -LiteralPath $oldDir -Destination $newDir -Force
            }
            Write-Ok "Migrated directory .autoharness -> .gsd"
        }
    } else {
        Write-Step "Both .autoharness and .gsd exist; merging contents from .autoharness into .gsd..."
        $items = @(Get-ChildItem -LiteralPath $oldDir -Recurse -File -Force)
        foreach ($item in $items) {
            $relFromOld = $item.FullName.Substring($oldDir.Length + 1)
            $relOldGit = ('.autoharness/' + ($relFromOld -replace '\\', '/'))
            $relNewGit = ('.gsd/' + ($relFromOld -replace '\\', '/'))
            $destPath = Join-Path $newDir $relFromOld
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $destPath
            if ($PSCmdlet.ShouldProcess($item.FullName, "Move to $destPath")) {
                $destParent = Split-Path -Parent $destPath
                if (-not (Test-Path -LiteralPath $destParent -PathType Container)) {
                    New-Item -ItemType Directory -Path $destParent -Force | Out-Null
                }
                if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $relOldGit) {
                    & git -C $workspaceRoot mv -f -- $relOldGit $relNewGit
                    if ($LASTEXITCODE -ne 0) {
                        throw "'git mv -f $relOldGit $relNewGit' failed with exit code $LASTEXITCODE."
                    }
                } else {
                    Move-Item -LiteralPath $item.FullName -Destination $destPath -Force
                }
            }
        }
        if ($PSCmdlet.ShouldProcess($oldDir, "Remove emptied .autoharness directory")) {
            Remove-Item -LiteralPath $oldDir -Recurse -Force -ErrorAction SilentlyContinue
            Write-Ok "Merged and removed legacy .autoharness directory"
        }
    }
} elseif (Test-Path -LiteralPath $newDir -PathType Container) {
    Write-Step "Directory .gsd already exists (no .autoharness directory found)."
} else {
    if ($PSCmdlet.ShouldProcess($newDir, "Create .gsd directory")) {
        New-Item -ItemType Directory -Path $newDir -Force | Out-Null
    }
}

# Remove obsolete Python / autoharness runtime files inside .gsd/
if (Test-Path -LiteralPath $newDir -PathType Container) {
    $obsoleteNames = @('.venv', 'venv', '__pycache__', 'autoharness.exe', 'autoharness', 'autoharness-assets.zip')
    foreach ($obs in $obsoleteNames) {
        $obsPath = Join-Path $newDir $obs
        if (Test-Path -LiteralPath $obsPath) {
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $obsPath
            if ($PSCmdlet.ShouldProcess($obsPath, "Remove obsolete autoharness runtime artifact")) {
                Remove-Item -LiteralPath $obsPath -Recurse -Force
                Write-Step "Removed obsolete $obsPath"
            }
        }
    }
    Get-ChildItem -LiteralPath $newDir -Filter 'autoharness-assets-*.zip' -File -ErrorAction SilentlyContinue | ForEach-Object {
        if ($PSCmdlet.ShouldProcess($_.FullName, "Remove obsolete autoharness bundle archive")) {
            Remove-Item -LiteralPath $_.FullName -Force
        }
    }
}

# ── 1b. Clean Up Local Workspace .copilot/plugins/autoharness Artifacts ──────
$copilotDir = Join-Path $workspaceRoot '.copilot'
if (Test-Path -LiteralPath $copilotDir -PathType Container) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $copilotDir

    # Explicit .copilot/plugins/autoharness and related plugin/marketplace paths
    $explicitPluginRelPaths = @(
        '.copilot/plugins/autoharness',
        '.copilot/installed-plugins/autoharness',
        '.copilot/installed-plugins/_direct/autoharness',
        '.copilot/marketplaces/autoharness'
    )
    foreach ($relPlug in $explicitPluginRelPaths) {
        $plugPath = Join-Path $workspaceRoot ($relPlug -replace '/', '\')
        if (Test-Path -LiteralPath $plugPath) {
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $plugPath
            if ($PSCmdlet.ShouldProcess($plugPath, "Remove legacy Copilot plugin artifact $relPlug")) {
                if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $relPlug) {
                    & git -C $workspaceRoot rm -rf -- $relPlug | Out-Null
                }
                if (Test-Path -LiteralPath $plugPath) {
                    Remove-Item -LiteralPath $plugPath -Recurse -Force
                }
                Write-Ok "Removed legacy Copilot plugin path: $relPlug"
            }
        }
    }

    # Also remove any wildcard *autoharness* entries under .copilot/plugins, .copilot/installed-plugins, and .copilot/marketplaces
    foreach ($subDirName in @('plugins', 'installed-plugins', 'installed-plugins\_direct', 'marketplaces')) {
        $subDir = Join-Path $copilotDir $subDirName
        if (-not (Test-Path -LiteralPath $subDir -PathType Container)) { continue }
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $subDir
        Get-ChildItem -LiteralPath $subDir -Filter '*autoharness*' -Force -ErrorAction SilentlyContinue | ForEach-Object {
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $_.FullName
            $relItem = ($_.FullName.Substring($workspaceRoot.Length + 1) -replace '\\', '/')
            if ($PSCmdlet.ShouldProcess($_.FullName, "Remove legacy autoharness Copilot plugin entry $relItem")) {
                if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $relItem) {
                    & git -C $workspaceRoot rm -rf -- $relItem | Out-Null
                }
                if (Test-Path -LiteralPath $_.FullName) {
                    Remove-Item -LiteralPath $_.FullName -Recurse -Force
                }
                Write-Ok "Removed legacy Copilot plugin entry: $relItem"
            }
        }
        # Remove .copilot/plugins if now empty
        if ($subDirName -eq 'plugins' -and (Test-Path -LiteralPath $subDir -PathType Container)) {
            $remaining = @(Get-ChildItem -LiteralPath $subDir -Force -ErrorAction SilentlyContinue)
            if ($remaining.Count -eq 0 -and $PSCmdlet.ShouldProcess($subDir, "Remove empty .copilot/plugins directory")) {
                Remove-Item -LiteralPath $subDir -Force -ErrorAction SilentlyContinue
            }
        }
    }

    # Clean stale autoharness plugin entries in .copilot/installed-plugins.lock, config.json, and settings.json
    $lockPath = Join-Path $copilotDir 'installed-plugins.lock'
    if (Test-Path -LiteralPath $lockPath -PathType Leaf) {
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $lockPath
        $rawLock = [System.IO.File]::ReadAllText($lockPath)
        if ($rawLock -match 'autoharness') {
            $updatedLock = ($rawLock -replace "`r`n", "`n") `
                -replace '(?m)^\s*"[^"]*autoharness[^"]*"\s*:\s*\{[^{}]*\}\s*,?\n?', '' `
                -replace ',\s*"[^"]*autoharness[^"]*"', '' `
                -replace '"[^"]*autoharness[^"]*"\s*,\s*', '' `
                -replace '"[^"]*autoharness[^"]*"', ''
            if ($updatedLock -ne ($rawLock -replace "`r`n", "`n")) {
                if ($PSCmdlet.ShouldProcess($lockPath, "Remove autoharness plugin entries from .copilot/installed-plugins.lock")) {
                    Write-Utf8NoBomLf -LiteralPath $lockPath -Content $updatedLock
                    Write-Ok "Removed legacy autoharness entries from .copilot/installed-plugins.lock"
                }
            }
        }
    }

    foreach ($copilotJsonName in @('config.json', 'settings.json')) {
        $cJsonPath = Join-Path $copilotDir $copilotJsonName
        if (-not (Test-Path -LiteralPath $cJsonPath -PathType Leaf)) { continue }
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $cJsonPath
        $rawCJson = [System.IO.File]::ReadAllText($cJsonPath)
        if ($rawCJson -match 'autoharness') {
            $updatedCJson = ($rawCJson -replace "`r`n", "`n") `
                -replace '(?m)^\s*"[^"]*plugins[/\\]+autoharness[^"]*"\s*,?\n?', '' `
                -replace '\.autoharness\b', '.gsd' `
                -replace '\bautoharness\b', 'gsd'
            if ($updatedCJson -ne ($rawCJson -replace "`r`n", "`n")) {
                if ($PSCmdlet.ShouldProcess($cJsonPath, "Clean legacy autoharness references in .copilot/$copilotJsonName")) {
                    Write-Utf8NoBomLf -LiteralPath $cJsonPath -Content $updatedCJson
                    Write-Ok "Cleaned legacy autoharness references in .copilot/$copilotJsonName"
                }
            }
        }
    }
}

# ── 2. Optional .graphtor -> .kbdb Conversion ────────────────────────────────
$graphtorDir = Join-Path $workspaceRoot '.graphtor'
$kbdbScript = Join-Path $PSScriptRoot 'convert-to-kbdb.ps1'
if ((-not $SkipKbdbConvert) -and (Test-Path -LiteralPath $graphtorDir -PathType Container) -and (Test-Path -LiteralPath $kbdbScript -PathType Leaf)) {
    if ($PSCmdlet.ShouldProcess($graphtorDir, "Convert .graphtor to .kbdb via convert-to-kbdb.ps1")) {
        Write-Step "Running convert-to-kbdb.ps1 on $workspaceRoot..."
        & $kbdbScript -WorkspacePath $workspaceRoot
    }
}

# ── 3. Provision Local .gsd/ Runtime (gsd.exe + gsd-assets-v<ver>.zip) ───────
$tempBuiltZip = $null
if (-not $WhatIfPreference) {
    Ensure-MigrateTmpDir
    $stageSrcDir = Join-Path $migrateTmpDir ("migrate-src-$PID-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $stageSrcDir -ErrorAction Stop | Out-Null
    Set-PrivatePosixMode -LiteralPath $stageSrcDir -OctalMode '0700'
    $stagedExe = Join-Path $stageSrcDir $exeLeafName
    if ([string]::IsNullOrWhiteSpace($expectedExeSha256)) {
        $expectedExeSha256 = Get-FileSha256Hex $gsdExe
    }
    Copy-Item -LiteralPath $gsdExe -Destination $stagedExe -ErrorAction Stop
    Set-PrivatePosixMode -LiteralPath $stagedExe -OctalMode '0500'
    $stagedExe = Get-WindowsExecutablePath -LiteralPath $stagedExe
    Open-VerifiedStagedExecutable -StagedExe $stagedExe -ExpectedExeSha256 $expectedExeSha256

    if ($null -eq $resolvedBundle) {
        if (-not [string]::IsNullOrWhiteSpace($BundlePath)) {
            if (-not (Test-Path -LiteralPath $BundlePath -PathType Leaf)) {
                throw "Specified -BundlePath does not exist: $BundlePath"
            }
            $resolvedBundle = (Resolve-Path -LiteralPath $BundlePath).Path
        } else {
            $bundleCandidates = @(
                (Join-Path $scriptRepoRoot ".gsd\gsd-assets-v$gsdVer.zip"),
                (Join-Path $scriptRepoRoot ".bin\gsd-assets-v$gsdVer.zip"),
                (Join-Path $scriptRepoRoot '.gsd\gsd-assets.zip'),
                (Join-Path $HOME ".gsd\gsd-assets-v$gsdVer.zip")
            )
            foreach ($bc in $bundleCandidates) {
                if (Test-Path -LiteralPath $bc -PathType Leaf) {
                    $resolvedBundle = (Resolve-Path -LiteralPath $bc).Path
                    break
                }
            }
            if ($null -eq $resolvedBundle -and (Test-Path -LiteralPath (Join-Path $scriptRepoRoot 'templates') -PathType Container)) {
                $tmpBuildDir = Join-Path $migrateTmpDir 'bundle-build'
                New-Item -ItemType Directory -Path $tmpBuildDir -ErrorAction Stop | Out-Null
                Set-PrivatePosixMode -LiteralPath $tmpBuildDir -OctalMode '0700'
                $builtZip = Join-Path $tmpBuildDir "gsd-assets-v$gsdVer.zip"
                Write-Step "Building release asset bundle $builtZip via verified '$stagedExe'..."
                & $stagedExe bundle build --source $scriptRepoRoot --output $builtZip | Out-Null
                if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $builtZip -PathType Leaf)) {
                    throw "Failed to build gsd asset bundle at $builtZip"
                }
                $resolvedBundle = $builtZip
                $tempBuiltZip = $builtZip
            }
        }
    }
}

if ($null -ne $resolvedBundle) {
    if ($PSCmdlet.ShouldProcess($newDir, "Provision gsd.exe and gsd-assets-v$gsdVer.zip from $resolvedBundle")) {
        $verZipName = "gsd-assets-v$gsdVer.zip"
        $stagedZip = Join-Path $stageSrcDir $verZipName
        Copy-Item -LiteralPath $resolvedBundle -Destination $stagedZip -ErrorAction Stop
        Set-PrivatePosixMode -LiteralPath $stagedZip -OctalMode '0400'
        if ([string]::IsNullOrWhiteSpace($expectedZipSha256)) {
            $expectedZipSha256 = Get-FileSha256Hex $resolvedBundle
        }
        Open-VerifiedStagedReleaseAssets -StagedZip $stagedZip -StagedExe $stagedExe -ExpectedZipSha256 $expectedZipSha256 -ExpectedExeSha256 $expectedExeSha256 | Out-Null

        & $stagedExe update --workspace $workspaceRoot --target-dir $newDir --source $stagedZip --version $gsdVer --sha256 $expectedZipSha256 --binary-sha256 $expectedExeSha256 --force --register $Register
        if ($LASTEXITCODE -ne 0) {
            throw "'gsd update' failed with exit code $LASTEXITCODE."
        }
        Assert-UnchangedStagedReleaseAssets
        $installedGsdExe = Join-Path $newDir $exeLeafName
        if ((Get-FileSha256Hex $installedGsdExe) -ne $expectedExeSha256) {
            throw "Post-update executable SHA-256 verification failed for $installedGsdExe."
        }
        Write-Ok "Provisioned .gsd\$exeLeafName, .gsd\$verZipName, and .gsd\runtime-manifest.json"

        $wsBinDir = Join-Path $workspaceRoot '.bin'
        if (Test-Path -LiteralPath $wsBinDir -PathType Container) {
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $wsBinDir
            $wsBinExe = Join-Path $wsBinDir $exeLeafName
            if ([System.IO.Path]::GetFullPath($stagedExe) -ne [System.IO.Path]::GetFullPath($wsBinExe)) {
                Copy-Item -LiteralPath $stagedExe -Destination $wsBinExe -Force
                if ((Get-FileSha256Hex $wsBinExe) -ne $expectedExeSha256) {
                    throw "Post-copy executable SHA-256 verification failed for $wsBinExe."
                }
                Write-Step "Updated $wsBinExe"
            }
            Assert-UnchangedStagedReleaseAssets
            $oldBinAh = Join-Path $wsBinDir 'autoharness.exe'
            if (Test-Path -LiteralPath $oldBinAh -PathType Leaf) {
                Remove-Item -LiteralPath $oldBinAh -Force
                Write-Step "Removed obsolete $oldBinAh"
            }
        }
    }
} else {
    Write-WarnMsg "No gsd-assets.zip bundle found; skipping .gsd runtime bundle provisioning."
}

# ── 4. Upgrade .gsd/config.yaml, workspace-profile.yaml, backlog-registry.yaml, carry-forward.yaml ──
$retiredOrFoldedPacks = @(
    'agent-intercom',
    'browser-verification',
    'continuous-learning',
    'strict-safety',
    'release-observability',
    'adversarial-review'
)

function Update-PackListText([string]$YamlText) {
    $lines = $YamlText -replace "`r`n", "`n" -split "`n"
    $outLines = New-Object System.Collections.Generic.List[string]
    $seenKbdb = $false
    foreach ($line in $lines) {
        if ($line -match '^(\s*capability_packs\s*:\s*)\[(.*?)(\]\s*(?:#.*)?)$') {
            $prefix = $Matches[1]
            $inner = $Matches[2]
            $suffix = $Matches[3]
            $kept = New-Object System.Collections.Generic.List[string]
            $seenInlineKbdb = $false
            foreach ($rawItem in ($inner -split ',')) {
                $clean = $rawItem.Trim().Trim('"', "'")
                if ([string]::IsNullOrWhiteSpace($clean)) { continue }
                if ($retiredOrFoldedPacks -contains $clean) { continue }
                if ($clean -eq 'graphtor-docs' -or $clean -eq 'kbdb') {
                    if ($seenInlineKbdb) { continue }
                    $seenInlineKbdb = $true
                    $kept.Add('"kbdb"')
                    continue
                }
                $kept.Add("`"$clean`"")
            }
            $outLines.Add("$prefix[$($kept -join ', ')$suffix")
            continue
        }
        if ($line -match '^\s*[a-zA-Z0-9_]+\s*:') {
            $seenKbdb = $false
        }
        if ($line -match '^\s*-\s*["'']?([a-z0-9_-]+)["'']?\s*(?:#.*)?$') {
            $packCandidate = $Matches[1]
            if ($retiredOrFoldedPacks -contains $packCandidate) {
                continue
            }
            if ($packCandidate -eq 'graphtor-docs') {
                if ($seenKbdb) { continue }
                $seenKbdb = $true
                $outLines.Add(($line -replace 'graphtor-docs', 'kbdb'))
                continue
            }
            if ($packCandidate -eq 'kbdb') {
                if ($seenKbdb) { continue }
                $seenKbdb = $true
            }
        }
        $outLines.Add($line)
    }
    return ($outLines -join "`n")
}

function Update-RecommendationReasonsPackList([string]$YamlText) {
    $lines = $YamlText -replace "`r`n", "`n" -split "`n"
    $outLines = New-Object System.Collections.Generic.List[string]
    $skipIndent = -1
    foreach ($line in $lines) {
        if ($skipIndent -ge 0) {
            if ($line -match '^\s*$') {
                continue
            }
            if ($line -match '^(\s*)\S') {
                $curIndent = $Matches[1].Length
                if ($curIndent -gt $skipIndent) {
                    continue
                }
                $skipIndent = -1
            }
        }
        if ($line -match '^(\s*)-\s*item\s*:\s*["'']?([a-z0-9_-]+)["'']?\s*(?:#.*)?$') {
            $itemIndent = $Matches[1].Length
            $itemName = $Matches[2]
            if ($retiredOrFoldedPacks -contains $itemName) {
                $skipIndent = $itemIndent
                continue
            }
            if ($itemName -eq 'graphtor-docs') {
                $outLines.Add(($line -replace 'graphtor-docs', 'kbdb'))
                continue
            }
        }
        $outLines.Add($line)
    }
    return ($outLines -join "`n")
}

function Update-ManifestOverlays([string]$YamlText) {
    $lines = $YamlText -replace "`r`n", "`n" -split "`n"
    $outLines = New-Object System.Collections.Generic.List[string]
    $skipIndent = -1
    foreach ($line in $lines) {
        if ($skipIndent -ge 0) {
            if ($line -match '^\s*$') {
                continue
            }
            if ($line -match '^(\s*)\S') {
                $curIndent = $Matches[1].Length
                if ($curIndent -gt $skipIndent) {
                    continue
                }
                $skipIndent = -1
            }
        }
        if ($line -match '^(\s*)-\s*pack\s*:\s*["'']?([a-z0-9_-]+)["'']?\s*(?:#.*)?$') {
            $packIndent = $Matches[1].Length
            $packName = $Matches[2]
            if ($retiredOrFoldedPacks -contains $packName) {
                $skipIndent = $packIndent
                continue
            }
            if ($packName -eq 'graphtor-docs') {
                $outLines.Add(($line -replace 'graphtor-docs', 'kbdb'))
                continue
            }
        }
        $outLines.Add($line)
    }
    return ($outLines -join "`n")
}

$configPath = Join-Path $newDir 'config.yaml'
if (Test-Path -LiteralPath $configPath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $configPath
    $rawCfg = [System.IO.File]::ReadAllText($configPath)
    $updatedCfg = Update-PackListText $rawCfg
    $targetSchema = $SchemaVersion
    if ($updatedCfg -match '(?m)^\s*chain\s*:' -or $updatedCfg -match '(?m)^\s*unavailable_(?:routes|families)\s*:') {
        $targetSchema = '1.4.0'
    }
    $updatedCfg = $updatedCfg `
        -replace '(?m)^(\s*schema_version\s*:\s*)["'']?1\.[012]\.0["'']?', "`${1}`"$targetSchema`"" `
        -replace '(?m)^(\s*)graphtor_docs\s*:', '${1}kbdb:' `
        -replace '\bgraphtor-docs\.exe\b', 'kbdb.exe' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\b', 'gsd' `
        -replace '\bgraphtor-docs\b', 'kbdb' `
        -replace '\.graphtor\b', '.kbdb'
    if ($updatedCfg -match '(?m)^\s*tool\s*:\s*["'']?backlogit["'']?' -and $updatedCfg -notmatch '(?m)^\s*verified_cascade_minor_lines\s*:') {
        $minorLinesBlock = @(
            '  verified_cascade_minor_lines:',
            '    - "1.11"',
            '    - "1.12"',
            '    - "1.13"',
            '  verified_minor_lines:',
            '    - "1.10"',
            '    - "1.11"',
            '    - "1.12"',
            '    - "1.13"'
        ) -join "`n"
        $updatedCfg = $updatedCfg -replace '(?m)^(\s*directory\s*:\s*["'']?\.backlogit["'']?\s*)$', "`$1`n$minorLinesBlock"
    }
    if ($updatedCfg -ne ($rawCfg -replace "`r`n", "`n")) {
        if ($PSCmdlet.ShouldProcess($configPath, "Upgrade .gsd/config.yaml to schema $targetSchema and GSD naming")) {
            $stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
            Write-Utf8NoBomLf -LiteralPath "$configPath.$stamp.bak" -Content $rawCfg
            Write-Utf8NoBomLf -LiteralPath $configPath -Content $updatedCfg
            Write-Ok "Upgraded .gsd/config.yaml (backup: config.yaml.$stamp.bak)"
        }
    }
}

$profilePath = Join-Path $newDir 'workspace-profile.yaml'
if (Test-Path -LiteralPath $profilePath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $profilePath
    $rawProf = [System.IO.File]::ReadAllText($profilePath)
    $updatedProf = Update-PackListText $rawProf
    $updatedProf = Update-RecommendationReasonsPackList $updatedProf
    # Remove top-level or nested agent_intercom block if present
    $updatedProf = $updatedProf `
        -replace '(?ms)^  agent_intercom:\n(?:    .*\n)*', '' `
        -replace '(?m)^(\s*schema_version\s*:\s*)["'']?1\.0\.0["'']?', '${1}"1.1.0"' `
        -replace '(?m)^(\s*)graphtor_docs\s*:', '${1}kbdb:' `
        -replace '\bautoharness_install_command\b', 'gsd_install_command' `
        -replace 'pip\s+install\s+autoharness==([0-9.]+)', 'gsd update --version $1' `
        -replace '(?i)\bautoharness-generated\b', 'GSD-generated' `
        -replace '\bgraphtor-docs\.exe\b', 'kbdb.exe' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\b', 'gsd' `
        -replace '\bgraphtor-docs\b', 'kbdb' `
        -replace '\.graphtor\b', '.kbdb'
    if ($updatedProf -ne ($rawProf -replace "`r`n", "`n")) {
        if ($PSCmdlet.ShouldProcess($profilePath, "Upgrade .gsd/workspace-profile.yaml")) {
            Write-Utf8NoBomLf -LiteralPath $profilePath -Content $updatedProf
            Write-Ok "Upgraded .gsd/workspace-profile.yaml"
        }
    }
}

foreach ($metaRel in @('backlog-registry.yaml', 'carry-forward.yaml')) {
    $metaPath = Join-Path $newDir $metaRel
    if (Test-Path -LiteralPath $metaPath -PathType Leaf) {
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $metaPath
        $rawMeta = [System.IO.File]::ReadAllText($metaPath)
        $updatedMeta = ($rawMeta -replace "`r`n", "`n") `
            -replace '\.autoharness\b', '.gsd' `
            -replace '\bautoharness\b', 'gsd' `
            -replace '\bgraphtor-docs\b', 'kbdb' `
            -replace '\.graphtor\b', '.kbdb'
        if ($updatedMeta -ne ($rawMeta -replace "`r`n", "`n")) {
            if ($PSCmdlet.ShouldProcess($metaPath, "Update $metaRel to GSD naming")) {
                Write-Utf8NoBomLf -LiteralPath $metaPath -Content $updatedMeta
                Write-Ok "Updated .gsd/$metaRel"
            }
        }
    }
}

# ── 5. Update .gitignore, .mcp.json, .env.local, Hooks, Scripts, Workflows & Docs ──
$gitignorePath = Join-Path $workspaceRoot '.gitignore'
if (Test-Path -LiteralPath $gitignorePath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $gitignorePath
    $rawGi = [System.IO.File]::ReadAllText($gitignorePath)
    $updatedGi = ($rawGi -replace "`r`n", "`n") `
        -replace '(?m)^# autoharness-runtime-ignore$', '# gsd-runtime-ignore' `
        -replace '\.autoharness/autoharness(\.exe)?', '.gsd/gsd$1' `
        -replace '\.autoharness/autoharness-assets', '.gsd/gsd-assets' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\b', 'gsd'
    $requiredGiEntries = @(
        '.gsd/gsd',
        '.gsd/gsd.exe',
        '.gsd/*.exe',
        '.gsd/*.old',
        '.gsd/*.bak',
        '.gsd/*.zip',
        '.gsd/SHA256SUMS',
        '.gsd/runtime-manifest.json',
        '.gsd/activation-intent.json',
        '.gsd/runtime/',
        '.gsd/worktree-baseline.json'
    )
    $existingGiLines = @($updatedGi -split "`n" | ForEach-Object { $_.Trim() })
    $missingGiEntries = @($requiredGiEntries | Where-Object { $existingGiLines -notcontains $_ })
    if ($missingGiEntries.Count -gt 0) {
        $giBlock = (@('', '# gsd-runtime-ignore') + $missingGiEntries) -join "`n"
        $updatedGi = $updatedGi.TrimEnd("`n") + "`n$giBlock`n"
    }
    if ($updatedGi -ne ($rawGi -replace "`r`n", "`n")) {
        if ($PSCmdlet.ShouldProcess($gitignorePath, "Update .gitignore from .autoharness to .gsd")) {
            Write-Utf8NoBomLf -LiteralPath $gitignorePath -Content $updatedGi
            Write-Ok "Updated .gitignore"
        }
    }
}

foreach ($relMcp in @('.mcp.json', '.vscode/mcp.json', '.cursor/mcp.json', '.github/copilot/mcp.json')) {
    $mcpPath = Join-Path $workspaceRoot $relMcp
    if (-not (Test-Path -LiteralPath $mcpPath -PathType Leaf)) { continue }
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $mcpPath
    $rawMcp = [System.IO.File]::ReadAllText($mcpPath)
    $updatedMcp = ($rawMcp -replace "`r`n", "`n") `
        -replace '"autoharness"\s*:', '"gsd":' `
        -replace '"x-autoharness-managed"\s*:', '"x-gsd-managed":' `
        -replace 'autoharness-review_', 'gsd-review_' `
        -replace 'autoharness-checkpoint_', 'gsd-checkpoint_' `
        -replace '\.autoharness([/\\]+)', '.gsd$1' `
        -replace 'autoharness(\.exe)?', 'gsd$1'
    if ($updatedMcp -ne ($rawMcp -replace "`r`n", "`n")) {
        if ($PSCmdlet.ShouldProcess($mcpPath, "Update MCP configuration in $relMcp")) {
            Write-Utf8NoBomLf -LiteralPath $mcpPath -Content $updatedMcp
            Write-Ok "Updated $relMcp"
        }
    }
}

$envLocalPath = Join-Path $workspaceRoot '.env.local'
if (Test-Path -LiteralPath $envLocalPath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $envLocalPath
    $rawEnv = [System.IO.File]::ReadAllText($envLocalPath)
    $updatedEnv = ($rawEnv -replace "`r`n", "`n") `
        -replace '(?m)^AUTOHARNESS_HOME=', 'GSD_HOME=' `
        -replace '\bAUTOHARNESS_', 'GSD_' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\b', 'gsd'
    if ($updatedEnv -ne ($rawEnv -replace "`r`n", "`n")) {
        if ($PSCmdlet.ShouldProcess($envLocalPath, "Update .env.local to GSD_* variables")) {
            Write-Utf8NoBomLf -LiteralPath $envLocalPath -Content $updatedEnv
            Write-Ok "Updated .env.local"
        }
    }
}

# Remove retired agent-intercom instruction if present
$intercomInstrRel = '.github/instructions/agent-intercom.instructions.md'
$intercomInstrPath = Join-Path $workspaceRoot $intercomInstrRel
if (Test-Path -LiteralPath $intercomInstrPath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $intercomInstrPath
    if ($PSCmdlet.ShouldProcess($intercomInstrPath, "Remove retired agent-intercom.instructions.md")) {
        if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $intercomInstrRel) {
            & git -C $workspaceRoot rm -f -- $intercomInstrRel | Out-Null
        } else {
            Remove-Item -LiteralPath $intercomInstrPath -Force
        }
        Write-Ok "Removed retired $intercomInstrRel"
    }
}

# Rename .github/instructions/graphtor-docs.instructions.md -> kbdb.instructions.md if present
$oldGdInstrRel = '.github/instructions/graphtor-docs.instructions.md'
$newKbdbInstrRel = '.github/instructions/kbdb.instructions.md'
$oldGdInstrPath = Join-Path $workspaceRoot $oldGdInstrRel
$newKbdbInstrPath = Join-Path $workspaceRoot $newKbdbInstrRel
if (Test-Path -LiteralPath $oldGdInstrPath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $oldGdInstrPath
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newKbdbInstrPath
    if ($PSCmdlet.ShouldProcess($oldGdInstrPath, "Rename to $newKbdbInstrRel")) {
        if (Test-Path -LiteralPath $newKbdbInstrPath -PathType Leaf) {
            if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $oldGdInstrRel) {
                & git -C $workspaceRoot rm -f -- $oldGdInstrRel | Out-Null
            } else {
                Remove-Item -LiteralPath $oldGdInstrPath -Force
            }
        } elseif (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $oldGdInstrRel) {
            & git -C $workspaceRoot mv -- $oldGdInstrRel $newKbdbInstrRel | Out-Null
        } else {
            Move-Item -LiteralPath $oldGdInstrPath -Destination $newKbdbInstrPath -Force
        }
        Write-Ok "Migrated $oldGdInstrRel -> $newKbdbInstrRel"
    }
}

# Rewrite harness files (AGENTS.md, CLAUDE.md, start.ps1, start.sh, .githooks/*, scripts/*, .github/**)
$textCandidateDirs = @(
    (Join-Path $workspaceRoot '.github'),
    (Join-Path $workspaceRoot '.githooks'),
    (Join-Path $workspaceRoot 'scripts')
)
$targetFiles = New-Object System.Collections.Generic.List[string]
foreach ($rootFile in @('AGENTS.md', 'CLAUDE.md', 'start.ps1', 'start.sh')) {
    $rfPath = Join-Path $workspaceRoot $rootFile
    if (Test-Path -LiteralPath $rfPath -PathType Leaf) {
        $targetFiles.Add($rfPath)
    }
}
foreach ($dir in $textCandidateDirs) {
    if (Test-Path -LiteralPath $dir -PathType Container) {
        Get-ChildItem -LiteralPath $dir -Recurse -File -ErrorAction SilentlyContinue | ForEach-Object {
            # Skip this script itself if run inside the GSD repo
            if ([System.IO.Path]::GetFullPath($_.FullName) -ne [System.IO.Path]::GetFullPath($PSCommandPath)) {
                $targetFiles.Add($_.FullName)
            }
        }
    }
}

$rewrittenCount = 0
foreach ($filePath in $targetFiles) {
    if (Test-IsReparsePoint $filePath) { continue }
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $filePath
    $rawText = [System.IO.File]::ReadAllText($filePath)
    $normText = $rawText -replace "`r`n", "`n"
    $updatedText = $normText `
        -replace 'uv\s+tool\s+run\s+--from\s+["'']autoharness[^"'']*["'']\s+autoharness', 'gsd' `
        -replace 'uv\s+run\s+autoharness\b', 'gsd' `
        -replace 'python(?:3)?\s+-m\s+autoharness\b', 'gsd' `
        -replace '\bAUTOHARNESS_HOME\b', 'GSD_HOME' `
        -replace '\bAUTOHARNESS_CALLER_WAIT_SECONDS\b', 'GSD_CALLER_WAIT_SECONDS' `
        -replace '\bAUTOHARNESS_', 'GSD_' `
        -replace '\bautoharness_home\b', 'gsd_home' `
        -replace '\bautoharness_version\b', 'gsd_version' `
        -replace '\bautoharness-assets', 'gsd-assets' `
        -replace '\bautoharness-review_', 'gsd-review_' `
        -replace '\bautoharness-checkpoint_', 'gsd-checkpoint_' `
        -replace '\bgraphtor-docs\.exe\b', 'kbdb.exe' `
        -replace '\bgraphtor-docs\b', 'kbdb' `
        -replace '\.graphtor\b', '.kbdb' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\.exe\b', 'gsd.exe' `
        -replace '\bautoharness\b', 'gsd' `
        -replace '\bAutoHarness\b', 'GSD'
    if ($updatedText -ne $normText) {
        if ($PSCmdlet.ShouldProcess($filePath, "Rewrite autoharness references to gsd")) {
            Write-Utf8NoBomLf -LiteralPath $filePath -Content $updatedText
            $rewrittenCount++
        }
    }
}
if ($rewrittenCount -gt 0) {
    Write-Ok "Rewrote autoharness -> gsd references across $rewrittenCount harness/workflow/script file(s)"
}

# ── 6. Update .gsd/harness-manifest.yaml & Recompute Canonical LF Checksums ──
function Refresh-ManifestText([string]$RawManifestText) {
    $updatedMan = Update-PackListText $RawManifestText
    $updatedMan = Update-ManifestOverlays $updatedMan
    $updatedMan = $updatedMan `
        -replace '(?m)^(\s*)(?:autoharness_version|gsd_version)\s*:\s*["'']?[^\r\n"'']*["'']?\s*$', "`${1}gsd_version: `"$gsdVer`"" `
        -replace '\bCI_AUTOHARNESS_INSTALL_COMMAND\b', 'CI_GSD_INSTALL_COMMAND' `
        -replace '\bAUTOHARNESS_VERSION\b', 'GSD_VERSION' `
        -replace 'local-autoharness-home', 'local-gsd-home' `
        -replace '\bautoharness_home\s*:', 'gsd_home:' `
        -replace 'pip\s+install\s+autoharness==([0-9.]+)', 'gsd update --version $1' `
        -replace '\.autoharness\b', '.gsd' `
        -replace '\bautoharness\b', 'gsd' `
        -replace 'graphtor-docs\.instructions\.md', 'kbdb.instructions.md' `
        -replace '\bgraphtor-docs\b', 'kbdb' `
        -replace '\.graphtor\b', '.kbdb'

    if (Test-Path -LiteralPath $profilePath -PathType Leaf) {
        $profHash = Get-CanonicalLfSha256 $profilePath
        $updatedMan = $updatedMan -replace '(?m)^(\s*profile_hash\s*:\s*)["'']?[0-9a-fA-F]{64}["'']?', "`${1}`"$profHash`""
    }
    if (Test-Path -LiteralPath $configPath -PathType Leaf) {
        $cfgHash = Get-CanonicalLfSha256 $configPath
        $updatedMan = $updatedMan -replace '(?m)^(\s*config_hash\s*:\s*)["'']?[0-9a-fA-F]{64}["'']?', "`${1}`"$cfgHash`""
    }

    $manLines = $updatedMan -split "`n"
    $finalManLines = New-Object System.Collections.Generic.List[string]
    $currentArtifactRel = $null
    $skipCurrentArtifact = $false
    for ($i = 0; $i -lt $manLines.Count; $i++) {
        $line = $manLines[$i]
        if ($line -match '^\s*-\s*path\s*:\s*["'']?([^"'']+?)["'']?\s*$') {
            $currentArtifactRel = $Matches[1].Trim()
            $skipCurrentArtifact = ($currentArtifactRel -eq '.github/instructions/agent-intercom.instructions.md')
        } elseif ($line -match '^[a-z_]+:') {
            $currentArtifactRel = $null
            $skipCurrentArtifact = $false
        }

        if ($skipCurrentArtifact) {
            continue
        }

        if (($currentArtifactRel -eq 'start.ps1' -or $currentArtifactRel -eq 'start.sh') -and $line -match '^(\s*contract_version\s*:\s*)["'']?1\.[012]\.0["'']?(.*)$') {
            $line = "$($Matches[1])`"1.3.0`"$($Matches[2])"
        }

        if ($null -ne $currentArtifactRel -and $line -match '^(\s*checksum\s*:\s*)["'']?[0-9a-fA-F]{64}["'']?(.*)$') {
            $prefix = $Matches[1]
            $suffix = $Matches[2]
            $artFull = Join-Path $workspaceRoot ($currentArtifactRel -replace '/', '\')
            if (Test-Path -LiteralPath $artFull -PathType Leaf) {
                $newSum = Get-CanonicalLfSha256 $artFull
                $line = "$prefix`"$newSum`"$suffix"
            }
        }
        $finalManLines.Add($line)
    }
    return ($finalManLines -join "`n")
}

$manifestPath = Join-Path $newDir 'harness-manifest.yaml'
if (Test-Path -LiteralPath $manifestPath -PathType Leaf) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $manifestPath
    $rawMan = [System.IO.File]::ReadAllText($manifestPath)
    $updatedMan = Refresh-ManifestText $rawMan

    if ($PSCmdlet.ShouldProcess($manifestPath, "Update .gsd/harness-manifest.yaml and refresh SHA-256 checksums")) {
        Write-Utf8NoBomLf -LiteralPath $manifestPath -Content $updatedMan
        Write-Ok "Updated .gsd/harness-manifest.yaml and refreshed artifact SHA-256 checksums"
    }
}

# ── 6b. Sync Core 1.6.0 Escalation/Pipeline Mirrors & Normalize Line Endings ─
if (-not $WhatIfPreference) {
    $wsGsdExe = Join-Path $newDir $exeLeafName
    $installedGsdExists = Test-Path -LiteralPath $wsGsdExe -PathType Leaf
    $verifyExe = if ($installedGsdExists) {
        $wsGsdExe
    } elseif ($null -ne $stagedExe -and (Test-Path -LiteralPath $stagedExe -PathType Leaf)) {
        $stagedExe
    } else {
        $null
    }
    if ($installedGsdExists -and $createdMigrateTmp -and (Test-Path -LiteralPath $migrateTmpDir)) {
        Close-VerifiedStagedReleaseAssets
        Remove-Item -LiteralPath $migrateTmpDir -Recurse -Force -ErrorAction SilentlyContinue
    }

    if ($null -ne $verifyExe -and (Test-Path -LiteralPath $manifestPath -PathType Leaf)) {
        $prevPref = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            & $verifyExe verify-workspace --workspace $workspaceRoot *> $null
        } finally {
            $ErrorActionPreference = $prevPref
        }

        $stagingDir = Join-Path $newDir 'staging'
        $coreSyncRelPaths = @(
            '.github/instructions/escalation-protocol.instructions.md',
            '.github/agents/_orchestrator.agent.md',
            '.github/agents/_stage.agent.md',
            '.github/agents/_ship.agent.md',
            '.github/policies/workflow-policies.md',
            'start.ps1',
            'start.sh'
        )
        $syncedCoreCount = 0
        foreach ($relSync in $coreSyncRelPaths) {
            $stagedFile = Join-Path $stagingDir ($relSync -replace '/', '\')
            $destFile = Join-Path $workspaceRoot ($relSync -replace '/', '\')
            if ((Test-Path -LiteralPath $stagedFile -PathType Leaf) -and (Test-Path -LiteralPath $destFile -PathType Leaf)) {
                Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $destFile
                $stagedContent = [System.IO.File]::ReadAllText($stagedFile)
                if ($relSync -eq '.github/agents/_orchestrator.agent.md') {
                    $stagedContent = $stagedContent -replace '`~/\.gsd/?`', '`<gsd_home>`'
                }
                Write-Utf8NoBomLf -LiteralPath $destFile -Content $stagedContent
                $syncedCoreCount++
            }
        }
        if ($syncedCoreCount -gt 0) {
            Write-Ok "Synchronized $syncedCoreCount core pipeline/escalation/startup artifact(s) from 1.6.0 templates"
        }

        # Normalize any managed-lf files in the workspace reported by 'gsd gate line-endings --json'
        $prevPref = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        $leJsonRaw = $null
        try {
            $leJsonRaw = (& $verifyExe gate line-endings --workspace $workspaceRoot --json 2>$null | Out-String)
        } finally {
            $ErrorActionPreference = $prevPref
        }
        if (-not [string]::IsNullOrWhiteSpace($leJsonRaw)) {
            try {
                $leObj = $leJsonRaw | ConvertFrom-Json
                $pathsToNormalize = New-Object System.Collections.Generic.HashSet[string]
                if ($null -ne $leObj.PSObject.Properties['files'] -and $null -ne $leObj.files) {
                    foreach ($fEntry in $leObj.files) {
                        if ($fEntry.class -eq 'managed-lf' -and -not [string]::IsNullOrWhiteSpace($fEntry.path)) {
                            [void]$pathsToNormalize.Add([string]$fEntry.path)
                        }
                    }
                }
                if ($null -ne $leObj.PSObject.Properties['missing_eof_newline_files'] -and $null -ne $leObj.missing_eof_newline_files) {
                    foreach ($eofRel in $leObj.missing_eof_newline_files) {
                        if (-not [string]::IsNullOrWhiteSpace($eofRel)) {
                            [void]$pathsToNormalize.Add([string]$eofRel)
                        }
                    }
                }
                $normCount = 0
                foreach ($relNorm in $pathsToNormalize) {
                    $fullNorm = Join-Path $workspaceRoot ($relNorm -replace '/', '\')
                    if ((Test-Path -LiteralPath $fullNorm -PathType Leaf) -and (-not (Test-IsReparsePoint $fullNorm))) {
                        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $fullNorm
                        $rawNorm = [System.IO.File]::ReadAllText($fullNorm)
                        Write-Utf8NoBomLf -LiteralPath $fullNorm -Content $rawNorm
                        $normCount++
                    }
                }
                if ($normCount -gt 0) {
                    Write-Ok "Normalized line endings and trailing newlines across $normCount workspace file(s)"
                }
            } catch {
                Write-WarnMsg "Line-ending JSON parse skipped: $_"
            }
        }

        # Re-refresh manifest checksums after syncing core templates and normalizing line endings
        $rawManAfter = [System.IO.File]::ReadAllText($manifestPath)
        $updatedManAfter = Refresh-ManifestText $rawManAfter
        Write-Utf8NoBomLf -LiteralPath $manifestPath -Content $updatedManAfter
    }
}

# ── 7. Run Verification Gates ────────────────────────────────────────────────
if (-not $SkipVerify -and -not $WhatIfPreference) {
    $wsGsdExe = Join-Path $newDir $exeLeafName
    $verifyExe = if (Test-Path -LiteralPath $wsGsdExe -PathType Leaf) {
        $wsGsdExe
    } elseif ($null -ne $stagedExe -and (Test-Path -LiteralPath $stagedExe -PathType Leaf)) {
        $stagedExe
    } else {
        throw "No verified staged or installed GSD executable is available for final verification."
    }

    Write-Step "Running 'gsd gate line-endings' on $workspaceRoot..."
    & $verifyExe gate line-endings --workspace $workspaceRoot
    $leExit = $LASTEXITCODE

    Write-Step "Running 'gsd verify-workspace' on $workspaceRoot..."
    & $verifyExe verify-workspace --workspace $workspaceRoot
    $vwExit = $LASTEXITCODE

    if ($leExit -eq 0 -and $vwExit -eq 0) {
        Write-Ok "Workspace migration to GSD verified cleanly (0 blockers, 0 CRLF)."
    } else {
        Write-WarnMsg "Verification finished with exit codes: line-endings=$leExit, verify-workspace=$vwExit. Review any reported items above."
    }
} else {
    Write-Step "Migration complete (verification skipped or -WhatIf mode)."
}

} finally {
    Close-VerifiedStagedReleaseAssets
    if ($createdMigrateTmp -and -not [string]::IsNullOrWhiteSpace($migrateTmpDir) -and
        (Test-Path -LiteralPath $migrateTmpDir)) {
        Remove-Item -LiteralPath $migrateTmpDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
