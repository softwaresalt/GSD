# .githooks/pre-push.ps1
# gsd dogfood instance of the unified CI + local-gating primitive (P-019).
# Generated from templates/scripts/pre-push-quality-gates.ps1.tmpl, resolved for
# gsd's real toolchain: the stdlib unittest suite + markdownlint.
#
# Runs the local quality gates before a push and BLOCKS the push (exit 1) on any
# failure. markdownlint is REQUIRED (missing linter blocks the push; see scripts/markdownlint-changed.ps1). Single
# deterministic pass — no retry loop (circuit-breaker compatible).
#
# OPT-IN activation (see .githooks/README.md). This hook is committed but NOT
# active by default; nothing in the repo sets core.hooksPath for you.

$ErrorActionPreference = 'Continue'

$rawTop = (& git rev-parse --show-toplevel).Trim()
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($rawTop)) {
    Write-Error "git rev-parse --show-toplevel failed."
    exit 1
}
$RepoRoot = [IO.Path]::GetFullPath($rawTop)
Set-Location -LiteralPath $RepoRoot

$DefaultAgentTempDir = Join-Path $RepoRoot ".gsd\runtime\tmp"
$repoPrefix = $RepoRoot.TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar
$fullTemp = $DefaultAgentTempDir
if (-not [string]::IsNullOrWhiteSpace($env:AGENT_TEMP_DIR) -and $env:AGENT_TEMP_DIR.IndexOf([IO.Path]::PathSeparator) -lt 0) {
    $rawTemp = $env:AGENT_TEMP_DIR.Trim()
    $candidate = if ([IO.Path]::IsPathRooted($rawTemp)) {
        [IO.Path]::GetFullPath($rawTemp)
    } else {
        [IO.Path]::GetFullPath((Join-Path $RepoRoot $rawTemp))
    }
    $pathCmp = if ([IO.Path]::DirectorySeparatorChar -eq '\') { [StringComparison]::OrdinalIgnoreCase } else { [StringComparison]::Ordinal }
    if ($candidate.StartsWith($repoPrefix, $pathCmp)) {
        $relCand = $candidate.Substring($repoPrefix.Length).TrimEnd('\', '/')
        $relSlash = $relCand.Replace('\', '/')
        if ($relSlash -ne '.git' -and -not $relSlash.StartsWith('.git/', [StringComparison]::OrdinalIgnoreCase)) {
            $safeAncestors = $true
            $cur = $RepoRoot
            foreach ($seg in ($relCand -split '[/\\]')) {
                if ([string]::IsNullOrWhiteSpace($seg)) { continue }
                $cur = Join-Path $cur $seg
                $item = Get-Item -LiteralPath $cur -Force -ErrorAction SilentlyContinue
                if ($null -ne $item -and ((($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) -or -not $item.PSIsContainer)) {
                    $safeAncestors = $false
                    break
                }
            }
            if ($safeAncestors) {
                $fullTemp = $candidate
            }
        }
    }
}
$env:AGENT_TEMP_DIR = $fullTemp

$relFinal = $env:AGENT_TEMP_DIR.Substring($repoPrefix.Length).TrimEnd('\', '/')
$curCheck = $RepoRoot
foreach ($seg in ($relFinal -split '[/\\]')) {
    if ([string]::IsNullOrWhiteSpace($seg)) { continue }
    $curCheck = Join-Path $curCheck $seg
    $item = Get-Item -LiteralPath $curCheck -Force -ErrorAction SilentlyContinue
    if ($null -ne $item -and ((($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) -or -not $item.PSIsContainer)) {
        Write-Error "Refusing symlink, reparse point, or non-directory ancestor in AGENT_TEMP_DIR: $curCheck"
        exit 1
    }
}

New-Item -ItemType Directory -Force -Path $env:AGENT_TEMP_DIR -ErrorAction Stop | Out-Null
$env:TEMP = $env:AGENT_TEMP_DIR
$env:TMP = $env:AGENT_TEMP_DIR
$env:TMPDIR = $env:AGENT_TEMP_DIR
$ceilingSep = [IO.Path]::PathSeparator
if ([string]::IsNullOrWhiteSpace($env:GIT_CEILING_DIRECTORIES)) {
    $env:GIT_CEILING_DIRECTORIES = $env:AGENT_TEMP_DIR
} else {
    $existingCeilings = @($env:GIT_CEILING_DIRECTORIES -split [regex]::Escape($ceilingSep) | Where-Object { $_ })
    if ($existingCeilings -notcontains $env:AGENT_TEMP_DIR) {
        $env:GIT_CEILING_DIRECTORIES = ($existingCeilings + $env:AGENT_TEMP_DIR) -join $ceilingSep
    }
}

$script:Failed = $false

Write-Host "[Build] go build ./..."
go build ./...
if ($LASTEXITCODE -ne 0) {
    Write-Error "go build failed -- push blocked (P-019)."
    $script:Failed = $true
}

Write-Host "[Vet] go vet ./..."
go vet ./...
if ($LASTEXITCODE -ne 0) {
    Write-Error "go vet failed -- push blocked (P-019)."
    $script:Failed = $true
}

Write-Host "[Test] go run ./cmd/gsd test-graph run --base origin/main --no-cumulative"
go run ./cmd/gsd test-graph run --base origin/main --no-cumulative
if ($LASTEXITCODE -ne 0) {
    Write-Error "go test suite failed -- push blocked (P-019)."
    $script:Failed = $true
}

Write-Host "[Docs] scripts/markdownlint-changed.ps1"
& "$PSScriptRoot/../scripts/markdownlint-changed.ps1"
if ($LASTEXITCODE -ne 0) {
    Write-Error "markdownlint failed or is missing (P-008) -- push blocked."
    $script:Failed = $true
}

if ($script:Failed) {
    Write-Error "One or more quality gates failed. Fix them, or push with --no-verify to bypass."
    exit 1
}

Write-Host "All local quality gates passed."
exit 0
