# scripts/markdownlint-changed.ps1
# PowerShell carrier of the shared markdownlint scope (see markdownlint-changed.sh).
#   selector: Markdown files changed vs the merge-base with the default branch
#   config:   .markdownlint.json (no overrides)
#   version:  one pinned markdownlint-cli
# Usage: scripts/markdownlint-changed.ps1 [-List]
# Env: BASE_REF overrides the default branch ref (default origin/main).
param([switch]$List)

$MarkdownlintVersion = '0.49.1'
$MarkdownlintConfig = '.markdownlint.json'
$BaseRef = if ($env:BASE_REF) { $env:BASE_REF } else { 'origin/main' }

Set-Location (& git rev-parse --show-toplevel)

$base = & git merge-base $BaseRef HEAD 2>$null
if ($LASTEXITCODE -ne 0 -or -not $base) {
    [Console]::Error.WriteLine("ERROR: cannot compute merge-base with $BaseRef (shallow clone? use fetch-depth 0).")
    exit 1
}

$changedRaw = (& git diff --name-only -z --diff-filter=ACMR $base HEAD -- '*.md' ':(exclude).backlogit') -join ''
$changed = @($changedRaw -split "`0" | Where-Object { $_ })

if ($List) {
    $changed
    exit 0
}

if (-not (Get-Command markdownlint -ErrorAction SilentlyContinue)) {
    [Console]::Error.WriteLine("ERROR: markdownlint not found -- Markdown lint gate cannot run (P-008).")
    [Console]::Error.WriteLine("       Install with: npm install -g markdownlint-cli@$MarkdownlintVersion")
    [Console]::Error.WriteLine("       Or bypass this gate with: git push --no-verify")
    exit 1
}

$rc = 0
if ($changed.Count -gt 0) {
    Write-Host "[Docs] markdownlint (changed vs $BaseRef)"
    $global:LASTEXITCODE = 0
    try {
        & markdownlint --config $MarkdownlintConfig -- @changed
        if (-not $? -or $LASTEXITCODE -ne 0) { $rc = 1 }
    } catch {
        [Console]::Error.WriteLine("ERROR: markdownlint invocation failed: $_")
        $rc = 1
    }
}

Write-Host "[Docs] markdownlint (repository-wide, baseline zero)"
$global:LASTEXITCODE = 0
try {
    & markdownlint --config $MarkdownlintConfig --ignore node_modules '**/*.md'
    if (-not $? -or $LASTEXITCODE -ne 0) { $rc = 1 }
} catch {
    [Console]::Error.WriteLine("ERROR: markdownlint invocation failed: $_")
    $rc = 1
}

exit $rc
