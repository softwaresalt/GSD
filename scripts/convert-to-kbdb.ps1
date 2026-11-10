#Requires -Version 5.1
<#
.SYNOPSIS
    Converts an existing graphtor / graphtor-docs workspace to use .kbdb and kbdb.exe.

.DESCRIPTION
    Converts a workspace from `.graphtor` / `graphtor-docs` to `.kbdb` / `kbdb`:
      1. Renames `.graphtor` to `.kbdb` using `git mv` when tracked by Git,
         falling back to `Move-Item` when `.graphtor` is gitignored or untracked.
      2. Renames any workspace-local `graphtor-docs.exe` (or `graphtor-docs`)
         executable under `.kbdb\bin\` (or the workspace root) to `kbdb.exe`
         (using `git mv` when tracked, or `Rename-Item` otherwise), and optionally
         updates it from a rebuilt `kbdb.exe` binary if available. Both executable
         name pairs (`graphtor-docs.exe` -> `kbdb.exe`, `graphtor-docs` -> `kbdb`) are
         handled in `.kbdb\bin\`, the workspace root, `target\release`, and `target\debug`.
      3. Updates `.gitignore` (including anchored `/.graphtor/` and bare `.graphtor` rules),
         `.mcp.json` (and legacy editor MCP configs; the kbdb server launches `kbdb serve --read-only`
         directly over stdio without any script relay), `.env.local`, and
         `.kbdb\config\*sources.yaml` references from `.graphtor` / `graphtor-docs`
         to `.kbdb` / `kbdb`.

    Every path touched is validated against the workspace root; symlinks or junctions
    on the workspace root or any ancestor segment are refused before any change.

.PARAMETER WorkspacePath
    Root directory of the workspace to convert. Defaults to the current directory.

.PARAMETER BinaryPath
    Optional path to a rebuilt `kbdb.exe` binary to copy into `.kbdb\bin\kbdb.exe`
    when the workspace uses a full (`--with-ingestion`) layout.

.EXAMPLE
    .\scripts\convert-to-kbdb.ps1
    Converts the current workspace from `.graphtor` to `.kbdb`.

.EXAMPLE
    .\scripts\convert-to-kbdb.ps1 -WorkspacePath C:\Projects\MyDocs -WhatIf
    Previews all conversion steps without modifying files.
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [Parameter(Position = 0)]
    [string]$WorkspacePath = (Get-Location).Path,

    [Parameter()]
    [string]$BinaryPath
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Write-Step([string]$Message) {
    Write-Host "[kbdb-convert] $Message" -ForegroundColor Cyan
}

function Write-WarnMsg([string]$Message) {
    Write-Host "[kbdb-convert] WARNING: $Message" -ForegroundColor Yellow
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

# Shared containment guard: every path (and every existing ancestor segment between the
# workspace root and the path) must stay inside the workspace root and must not be a
# symlink or junction, so no read, write, copy, move, delete, or rename can be redirected
# outside the workspace.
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

    # Resolve-Path is intentionally not used to re-verify containment: it expands Windows 8.3 short
    # names (e.g. DEWILL~1) on descendants but not on the root, which breaks prefix comparisons. Rejecting
    # every symlink/junction (ReparsePoint) segment is what prevents redirection outside the root.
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

function Write-Utf8NoBom([string]$LiteralPath, [string]$Content) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $LiteralPath
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($LiteralPath, $Content, $utf8NoBom)
}

function Test-GitTracked([string]$RepoRoot, [string]$RelativePath) {
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
        return $false
    }
    # Windows PowerShell 5.1 turns native stderr into terminating errors under 'Stop'.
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

if (-not (Test-Path -LiteralPath $WorkspacePath -PathType Container)) {
    throw "Workspace directory not found: $WorkspacePath"
}
if (Test-IsReparsePoint $WorkspacePath) {
    throw "Refusing to convert a workspace root that is a symlink or junction: $WorkspacePath"
}

$workspaceRoot = (Resolve-Path -LiteralPath $WorkspacePath).Path
Write-Step "Inspecting workspace: $workspaceRoot"

$oldDir = Join-Path $workspaceRoot '.graphtor'
$newDir = Join-Path $workspaceRoot '.kbdb'

Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $oldDir
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newDir

if ((Test-Path -LiteralPath $oldDir) -and (Test-Path -LiteralPath $newDir)) {
    throw "Both '.graphtor' and '.kbdb' exist in '$workspaceRoot'. Resolve the conflict manually before running this script."
}

# ── 1. Rename .graphtor -> .kbdb ─────────────────────────────────────────────
if (Test-Path -LiteralPath $oldDir -PathType Container) {
    $useGitMv = Test-GitTracked -RepoRoot $workspaceRoot -RelativePath '.graphtor'
    if ($PSCmdlet.ShouldProcess($oldDir, "Rename workspace folder to $newDir")) {
        if ($useGitMv) {
            Write-Step "Renaming tracked .graphtor -> .kbdb via 'git mv'..."
            & git -C $workspaceRoot mv -- '.graphtor' '.kbdb'
            if ($LASTEXITCODE -ne 0) {
                throw "'git mv .graphtor .kbdb' failed with exit code $LASTEXITCODE."
            }
        } else {
            Write-Step "Renaming untracked/ignored .graphtor -> .kbdb..."
            try {
                Move-Item -LiteralPath $oldDir -Destination $newDir -ErrorAction Stop
            } catch {
                $running = @(Get-Process -Name 'graphtor-docs', 'kbdb' -ErrorAction SilentlyContinue)
                if ($running.Count -gt 0) {
                    $pids = ($running | Select-Object -ExpandProperty Id) -join ', '
                    throw "Failed to move '$oldDir' to '$newDir' because an active process (PID: $pids) holds open handles inside .graphtor. Stop the running MCP server / sync process and re-run this script. Underlying error: $($_.Exception.Message)"
                }
                throw
            }
        }
    }
} elseif (Test-Path -LiteralPath $newDir -PathType Container) {
    Write-Step "Workspace directory '.kbdb' already exists; skipping folder rename."
} else {
    Write-WarnMsg "No '.graphtor' or '.kbdb' directory found in '$workspaceRoot'."
}

# ── 2. Rename lock file and executable to kbdb.exe ───────────────────────────
$activeWsDir = if (Test-Path -LiteralPath $newDir -PathType Container) { $newDir } else { $oldDir }
$exePairs = @(
    @{ Old = 'graphtor-docs.exe'; New = 'kbdb.exe' },
    @{ Old = 'graphtor-docs'; New = 'kbdb' }
)

function Rename-ExecutablePair {
    [CmdletBinding(SupportsShouldProcess = $true)]
    param(
        [Parameter(Mandatory = $true)][string]$DirPath,
        [AllowEmptyString()][string]$RelativeDir = '',
        [Parameter(Mandatory = $true)][hashtable]$Pair,
        [switch]$RemoveSuperseded
    )
    $oldExePath = Join-Path $DirPath $Pair.Old
    $newExePath = Join-Path $DirPath $Pair.New
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $oldExePath
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newExePath
    if (-not (Test-Path -LiteralPath $oldExePath -PathType Leaf)) {
        return
    }
    if (Test-Path -LiteralPath $newExePath -PathType Leaf) {
        if ($RemoveSuperseded -and $PSCmdlet.ShouldProcess($oldExePath, "Remove superseded $($Pair.Old) alongside existing $($Pair.New)")) {
            Remove-Item -LiteralPath $oldExePath -Force
            Write-Step "Removed superseded $oldExePath ($($Pair.New) already present)"
        }
        return
    }
    $relPrefix = if ([string]::IsNullOrEmpty($RelativeDir)) { '' } else { ($RelativeDir -replace '\\', '/').TrimEnd('/') + '/' }
    $relOld = $relPrefix + $Pair.Old
    $relNew = $relPrefix + $Pair.New
    if ($PSCmdlet.ShouldProcess($oldExePath, "Rename executable to $($Pair.New)")) {
        if (Test-GitTracked -RepoRoot $workspaceRoot -RelativePath $relOld) {
            & git -C $workspaceRoot mv -- $relOld $relNew
            if ($LASTEXITCODE -ne 0) {
                throw "'git mv $relOld $relNew' failed with exit code $LASTEXITCODE."
            }
        } else {
            Rename-Item -LiteralPath $oldExePath -NewName $Pair.New
        }
        Write-Step "Renamed $oldExePath -> $newExePath"
    }
}

if (Test-Path -LiteralPath $activeWsDir -PathType Container) {
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $activeWsDir
    $oldLock = Join-Path $activeWsDir 'graphtor.lock'
    $newLock = Join-Path $activeWsDir 'kbdb.lock'
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $oldLock
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newLock
    if ((Test-Path -LiteralPath $oldLock -PathType Leaf) -and -not (Test-Path -LiteralPath $newLock)) {
        if ($PSCmdlet.ShouldProcess($oldLock, "Rename lock file to kbdb.lock")) {
            Rename-Item -LiteralPath $oldLock -NewName 'kbdb.lock'
            Write-Step "Renamed graphtor.lock -> kbdb.lock"
        }
    }

    $binDir = Join-Path $activeWsDir 'bin'
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $binDir
    if (Test-Path -LiteralPath $binDir -PathType Container) {
        $relBinDir = '.kbdb/bin'
        foreach ($pair in $exePairs) {
            Rename-ExecutablePair -DirPath $binDir -RelativeDir $relBinDir -Pair $pair -RemoveSuperseded
        }
        $newExe = Join-Path $binDir 'kbdb.exe'
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $newExe

        # If a rebuilt kbdb.exe is provided or built in target\release\kbdb.exe, update .kbdb\bin\kbdb.exe.
        $candidateSourceExe = $null
        if (-not [string]::IsNullOrWhiteSpace($BinaryPath)) {
            if (Test-IsReparsePoint $BinaryPath) {
                throw "Refusing to copy from a symlink or junction binary path: $BinaryPath"
            }
            $candidateSourceExe = $BinaryPath
        } else {
            $releaseExe = Join-Path $workspaceRoot 'target/release/kbdb.exe'
            Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $releaseExe
            if (Test-Path -LiteralPath $releaseExe -PathType Leaf) { $candidateSourceExe = $releaseExe }
        }

        if ($candidateSourceExe -and (Test-Path -LiteralPath $candidateSourceExe -PathType Leaf)) {
            $resolvedSrc = (Resolve-Path -LiteralPath $candidateSourceExe).Path
            if ($resolvedSrc -ne $newExe) {
                if ($PSCmdlet.ShouldProcess($newExe, "Update workspace binary from $resolvedSrc")) {
                    Copy-Item -LiteralPath $resolvedSrc -Destination $newExe -Force
                    Write-Step "Updated $newExe from rebuilt binary $resolvedSrc"
                }
            }
        }
    }
}

# Also check for standalone graphtor-docs(.exe) executables in the workspace root, target\release, and target\debug.
foreach ($relDir in @('', 'target\release', 'target\debug')) {
    $dirPath = if ([string]::IsNullOrEmpty($relDir)) { $workspaceRoot } else { Join-Path $workspaceRoot $relDir }
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $dirPath -AllowRoot
    if (-not (Test-Path -LiteralPath $dirPath -PathType Container)) { continue }
    foreach ($pair in $exePairs) {
        Rename-ExecutablePair -DirPath $dirPath -RelativeDir $relDir -Pair $pair
    }
}

# ── 3. Update .gitignore ─────────────────────────────────────────────────────
$gitignorePath = Join-Path $workspaceRoot '.gitignore'
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $gitignorePath
if (Test-Path -LiteralPath $gitignorePath -PathType Leaf) {
    $rawGitignore = [System.IO.File]::ReadAllText($gitignorePath)
    # Rewrite `.graphtor` rules (optionally negated, optionally anchored with a leading slash,
    # directory or bare form) without touching look-alike names such as `.graphtor-keep`.
    $updatedGitignore = $rawGitignore `
        -replace '(?m)^# graphtor-docs — managed by graphtor-docs install\r?$', '# kbdb — managed by kbdb install' `
        -replace '(?m)^# graphtor workspace runtime \(databases, state, cloned data\)\r?$', '# kbdb workspace runtime (databases, state, cloned data)' `
        -replace '(?m)^([ \t]*!?[ \t]*/?)\.graphtor(?=/|\r?$)', '$1.kbdb'
    if ($updatedGitignore -ne $rawGitignore) {
        if ($PSCmdlet.ShouldProcess($gitignorePath, "Update .graphtor entries to .kbdb")) {
            Write-Utf8NoBom -LiteralPath $gitignorePath -Content $updatedGitignore
            Write-Step "Updated .gitignore (.graphtor/ -> .kbdb/)"
        }
    }
}

# ── 4. Update MCP client configuration files ─────────────────────────────────
$mcpCandidates = @(
    '.mcp.json',
    '.vscode/mcp.json',
    '.cursor/mcp.json',
    '.github/copilot/mcp.json'
)

function Update-KbdbServerObject([string]$JsonText) {
    $m = [System.Text.RegularExpressions.Regex]::Match($JsonText, '"kbdb"\s*:\s*\{')
    if (-not $m.Success) {
        return $JsonText
    }
    $openBraceIdx = $m.Index + $m.Length - 1
    $depth = 0
    $inString = $false
    $escaped = $false
    $closeBraceIdx = -1
    for ($i = $openBraceIdx; $i -lt $JsonText.Length; $i++) {
        $ch = $JsonText[$i]
        if ($escaped) {
            $escaped = $false
            continue
        }
        if ($ch -eq '\' -and $inString) {
            $escaped = $true
            continue
        }
        if ($ch -eq '"') {
            $inString = -not $inString
            continue
        }
        if (-not $inString) {
            if ($ch -eq '{') {
                $depth++
            } elseif ($ch -eq '}') {
                $depth--
                if ($depth -eq 0) {
                    $closeBraceIdx = $i
                    break
                }
            }
        }
    }
    if ($closeBraceIdx -lt 0) {
        return $JsonText
    }
    $inner = $JsonText.Substring($openBraceIdx + 1, $closeBraceIdx - $openBraceIdx - 1)
    $argsKeyMatch = [System.Text.RegularExpressions.Regex]::Match($inner, '"args"\s*:\s*\[')
    if ($argsKeyMatch.Success) {
        $openBracketIdx = $argsKeyMatch.Index + $argsKeyMatch.Length - 1
        $bDepth = 0
        $bInString = $false
        $bEscaped = $false
        $closeBracketIdx = -1
        for ($j = $openBracketIdx; $j -lt $inner.Length; $j++) {
            $ch = $inner[$j]
            if ($bEscaped) {
                $bEscaped = $false
                continue
            }
            if ($ch -eq '\' -and $bInString) {
                $bEscaped = $true
                continue
            }
            if ($ch -eq '"') {
                $bInString = -not $bInString
                continue
            }
            if (-not $bInString) {
                if ($ch -eq '[') {
                    $bDepth++
                } elseif ($ch -eq ']') {
                    $bDepth--
                    if ($bDepth -eq 0) {
                        $closeBracketIdx = $j
                        break
                    }
                }
            }
        }
        if ($closeBracketIdx -ge 0) {
            $argsContent = $inner.Substring($openBracketIdx + 1, $closeBracketIdx - $openBracketIdx - 1)
            $tokens = @([System.Text.RegularExpressions.Regex]::Matches($argsContent, '"(?:\\.|[^"\\])*"') | ForEach-Object { $_.Value })
            $shimIdx = -1
            for ($idx = 0; $idx -lt $tokens.Count; $idx++) {
                if ($tokens[$idx] -match 'graphtor-mcp-shim\.cjs') {
                    $shimIdx = $idx
                    break
                }
            }
            if ($shimIdx -ge 0) {
                $wrappedCmdToken = '"kbdb"'
                $remTokens = @()
                if (($shimIdx + 1) -lt $tokens.Count) {
                    $wrappedCmdToken = $tokens[$shimIdx + 1]
                    if (($shimIdx + 2) -lt $tokens.Count) {
                        $remTokens = @($tokens[($shimIdx + 2)..($tokens.Count - 1)])
                    }
                }
                if ($remTokens.Count -eq 0) {
                    $remTokens = @('"serve"')
                }
                $finalTokens = New-Object System.Collections.Generic.List[string]
                $hasReadOnly = ($remTokens -contains '"--read-only"')
                foreach ($tok in $remTokens) {
                    $finalTokens.Add($tok)
                    if ($tok -eq '"serve"' -and -not $hasReadOnly) {
                        $finalTokens.Add('"--read-only"')
                        $hasReadOnly = $true
                    }
                }
                $newArgsLiteral = '"args": [' + ($finalTokens -join ', ') + ']'
                $inner = $inner.Substring(0, $argsKeyMatch.Index) + $newArgsLiteral + $inner.Substring($closeBracketIdx + 1)
                $inner = [System.Text.RegularExpressions.Regex]::Replace(
                    $inner,
                    '"command"\s*:\s*"(?:\\.|[^"\\])*"',
                    { param($cm) '"command": ' + $wrappedCmdToken }
                )
            } else {
                if (($tokens -contains '"serve"') -and -not ($tokens -contains '"--read-only"')) {
                    $newArgsContent = $argsContent -replace '"serve"', '"serve", "--read-only"'
                    $inner = $inner.Substring(0, $openBracketIdx + 1) + $newArgsContent + $inner.Substring($closeBracketIdx)
                }
            }
        }
    }
    return $JsonText.Substring(0, $openBraceIdx + 1) + $inner + $JsonText.Substring($closeBraceIdx)
}

foreach ($relMcp in $mcpCandidates) {
    $mcpPath = Join-Path $workspaceRoot $relMcp
    Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $mcpPath
    if (-not (Test-Path -LiteralPath $mcpPath -PathType Leaf)) {
        continue
    }
    $rawMcp = [System.IO.File]::ReadAllText($mcpPath)
    $updatedMcp = $rawMcp `
        -replace '"graphtor-docs"\s*:', '"kbdb":' `
        -replace '"x-graphtor-managed"\s*:', '"x-kbdb-managed":' `
        -replace '\.graphtor([/\\]+)', '.kbdb$1' `
        -replace 'graphtor-docs(\.exe)?', 'kbdb$1'
    $updatedMcp = Update-KbdbServerObject $updatedMcp
    if ($updatedMcp -ne $rawMcp) {
        if ($PSCmdlet.ShouldProcess($mcpPath, "Update MCP server configuration to kbdb")) {
            Write-Utf8NoBom -LiteralPath $mcpPath -Content $updatedMcp
            Write-Step "Updated MCP config: $relMcp"
        }
    }
}

# ── 5. Update .env.local ─────────────────────────────────────────────────────
$envLocalPath = Join-Path $workspaceRoot '.env.local'
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $envLocalPath
if (Test-Path -LiteralPath $envLocalPath -PathType Leaf) {
    $rawEnv = [System.IO.File]::ReadAllText($envLocalPath)
    $updatedEnv = $rawEnv `
        -replace '(?m)^GRAPHTOR_EMBED_MODEL_DIR=', 'KBDB_EMBED_MODEL_DIR=' `
        -replace '(?m)^GRAPHTOR_SOURCES=', 'KBDB_SOURCES=' `
        -replace '(?m)^GRAPHTOR_DB_PATH=', 'KBDB_DB_PATH=' `
        -replace '\.graphtor([/\\]+)', '.kbdb$1'
    if ($updatedEnv -ne $rawEnv) {
        if ($PSCmdlet.ShouldProcess($envLocalPath, "Update GRAPHTOR_* environment variables and .kbdb paths")) {
            Write-Utf8NoBom -LiteralPath $envLocalPath -Content $updatedEnv
            Write-Step "Updated .env.local"
        }
    }
}

# ── 6. Update .kbdb\config\*sources.yaml ─────────────────────────────────────
$configDir = Join-Path $activeWsDir 'config'
Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $configDir
if (Test-Path -LiteralPath $configDir -PathType Container) {
    $yamlFiles = @(Get-ChildItem -LiteralPath $configDir -Filter '*.yaml' -File -ErrorAction SilentlyContinue)
    foreach ($yamlFile in $yamlFiles) {
        Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $yamlFile.FullName
        $rawYaml = [System.IO.File]::ReadAllText($yamlFile.FullName)
        $updatedYaml = $rawYaml `
            -replace '# graphtor-docs sources\.yaml', '# kbdb sources.yaml' `
            -replace '`graphtor-docs sync`', '`kbdb sync`' `
            -replace '\.graphtor([/\\]+)', '.kbdb$1'
        if ($updatedYaml -ne $rawYaml) {
            if ($PSCmdlet.ShouldProcess($yamlFile.FullName, "Update .graphtor references in $($yamlFile.Name)")) {
                Write-Utf8NoBom -LiteralPath $yamlFile.FullName -Content $updatedYaml
                Write-Step "Updated source config: $($yamlFile.FullName)"
            }
        }
    }
}

Write-Step "Workspace conversion complete."
