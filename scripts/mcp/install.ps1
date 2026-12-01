$ErrorActionPreference = "Stop"

$workspaceRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot "..\.."))
$binDirectory = Join-Path $workspaceRoot ".bin"
$runtimeDirectory = Join-Path $binDirectory "mcp"
$bunExe = Join-Path $binDirectory "bun.exe"
if (-not (Test-Path -LiteralPath $bunExe -PathType Leaf)) {
    $bunExe = Join-Path $binDirectory "bun"
}
if (-not (Test-Path -LiteralPath $bunExe -PathType Leaf)) {
    throw "Workspace-local Bun executable is missing under $binDirectory"
}

New-Item -ItemType Directory -Path $runtimeDirectory -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $PSScriptRoot "package.json") -Destination (Join-Path $runtimeDirectory "package.json") -Force
$lockSource = Join-Path $PSScriptRoot "bun.lock"
if (-not (Test-Path -LiteralPath $lockSource -PathType Leaf)) {
    throw "Pinned Bun lockfile is missing: $lockSource"
}
$lockText = [IO.File]::ReadAllText($lockSource)
$registryUrls = [regex]::Matches($lockText, 'https?://[^"\s]+') | ForEach-Object { $_.Value }
$nonPublicRegistries = @($registryUrls | Where-Object {
        ([uri]$_).IsAbsoluteUri -and ([uri]$_).Host -ne 'registry.npmjs.org'
    })
if ($nonPublicRegistries.Count -ne 0) {
    throw "Pinned Bun lockfile contains non-public registry URLs: $($nonPublicRegistries -join ', ')"
}
Copy-Item -LiteralPath $lockSource -Destination (Join-Path $runtimeDirectory "bun.lock") -Force

$env:BUN_INSTALL = Join-Path $binDirectory "bun"
$env:BUN_INSTALL_CACHE_DIR = Join-Path $binDirectory "bun-cache"
$env:BUN_RUNTIME_TRANSPILER_CACHE_PATH = "0"
$env:TEMP = Join-Path $binDirectory "tmp"
$env:TMP = $env:TEMP
$env:TMPDIR = $env:TEMP
New-Item -ItemType Directory -Path $env:BUN_INSTALL_CACHE_DIR, $env:TEMP -Force | Out-Null

$installArgs = @("install", "--cwd", $runtimeDirectory, "--ignore-scripts", "--backend", "copyfile", "--no-progress")
$installArgs += "--frozen-lockfile"
& $bunExe @installArgs
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}
