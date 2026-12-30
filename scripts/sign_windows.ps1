# Sign Fawusk Windows executables with Authenticode (signtool).
#
# Environment variables (all optional; if no certificate is configured the script skips and exits 0):
#   WINDOWS_CERT_PFX_BASE64   Base64-encoded PFX certificate (primary CI secret).
#   WINDOWS_CERT_PFX_PATH     Path to a PFX file (local alternative to the base64 secret).
#   WINDOWS_CERT_PASSWORD     PFX password (may be empty for unprotected PFX).
#   SIGNTOOL_PATH             Explicit path to signtool.exe.
#   SIGNTOOL_TIMESTAMP_URL    RFC 3161 timestamp URL (default http://timestamp.digicert.com; empty disables).
#
# Usage:
#   pwsh ./scripts/sign_windows.ps1 -DistDir dist
param(
    [string]$DistDir = 'dist',
    [string]$PfxBase64 = $env:WINDOWS_CERT_PFX_BASE64,
    [string]$PfxPath = $env:WINDOWS_CERT_PFX_PATH,
    [string]$PfxPassword = $env:WINDOWS_CERT_PASSWORD,
    [string]$SigntoolPath = $env:SIGNTOOL_PATH,
    [string]$TimestampUrl = $env:SIGNTOOL_TIMESTAMP_URL,
    [switch]$RequireCert
)

$ErrorActionPreference = 'Stop'

if (-not $PSBoundParameters.ContainsKey('TimestampUrl') -and $null -eq $env:SIGNTOOL_TIMESTAMP_URL) {
    $TimestampUrl = 'http://timestamp.digicert.com'
}

$hasBase64 = -not [string]::IsNullOrWhiteSpace($PfxBase64)
$hasPath = -not [string]::IsNullOrWhiteSpace($PfxPath)
if (-not $hasBase64 -and -not $hasPath) {
    if ($RequireCert) {
        throw 'No Windows signing certificate configured (WINDOWS_CERT_PFX_BASE64 or WINDOWS_CERT_PFX_PATH).'
    }
    Write-Host '::notice title=Authenticode signing skipped::No Windows signing certificate configured; Windows binaries remain unsigned.'
    exit 0
}

$root = Split-Path -Parent $PSScriptRoot
if (-not [IO.Path]::IsPathRooted($DistDir)) {
    $DistDir = Join-Path $root $DistDir
}
if (-not (Test-Path -LiteralPath $DistDir)) {
    throw "Dist directory not found: $DistDir"
}

function Find-SignTool {
    param([string]$Explicit)
    if ($Explicit) {
        if (-not (Test-Path -LiteralPath $Explicit)) { throw "SIGNTOOL_PATH not found: $Explicit" }
        return (Resolve-Path -LiteralPath $Explicit).Path
    }
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $roots = @()
    if (${env:ProgramFiles(x86)}) { $roots += (Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin') }
    if ($env:ProgramFiles) { $roots += (Join-Path $env:ProgramFiles 'Windows Kits\10\bin') }
    foreach ($r in $roots) {
        if (-not (Test-Path -LiteralPath $r)) { continue }
        $cand = Get-ChildItem -Path (Join-Path $r '*\x64\signtool.exe') -ErrorAction SilentlyContinue |
            Sort-Object FullName -Descending | Select-Object -First 1
        if ($cand) { return $cand.FullName }
    }
    return $null
}

$signtool = Find-SignTool -Explicit $SigntoolPath
if (-not $signtool) {
    throw 'signtool.exe not found; install the Windows SDK or set SIGNTOOL_PATH.'
}

$required = @('Fawusk-beta10.exe', 'Fawusk-beta10-setup.exe', 'Fawusk-cli-beta10.exe')
$optional = @('Fawusk-launcher.exe')
$targets = @()
foreach ($name in $required) {
    $p = Join-Path $DistDir $name
    if (-not (Test-Path -LiteralPath $p)) { throw "Required Windows artifact not found: $p" }
    $targets += $p
}
foreach ($name in $optional) {
    $p = Join-Path $DistDir $name
    if (Test-Path -LiteralPath $p) { $targets += $p }
}

$tempPfx = $null
try {
    if ($hasBase64) {
        $tempPfx = Join-Path ([IO.Path]::GetTempPath()) ('fawusk-sign-' + [Guid]::NewGuid().ToString('N') + '.pfx')
        $bytes = [Convert]::FromBase64String(($PfxBase64 -replace '\s', ''))
        [IO.File]::WriteAllBytes($tempPfx, $bytes)
        $signPfx = $tempPfx
    } else {
        if (-not (Test-Path -LiteralPath $PfxPath)) { throw "PFX file not found: $PfxPath" }
        $signPfx = (Resolve-Path -LiteralPath $PfxPath).Path
    }

    Write-Host "Using signtool: $signtool"
    foreach ($target in $targets) {
        Write-Host "Signing $(Split-Path -Leaf $target)..."
        $signArgs = @('sign', '/fd', 'SHA256', '/f', $signPfx, '/d', 'Fawusk')
        if (-not [string]::IsNullOrEmpty($PfxPassword)) {
            $signArgs += @('/p', $PfxPassword)
        }
        if (-not [string]::IsNullOrWhiteSpace($TimestampUrl)) {
            $signArgs += @('/tr', $TimestampUrl, '/td', 'SHA256')
        }
        $signArgs += $target
        & $signtool @signArgs
        if ($LASTEXITCODE -ne 0) { throw "signtool sign failed for $target (exit $LASTEXITCODE)" }
        & $signtool verify /pa /v $target
        if ($LASTEXITCODE -ne 0) { throw "signtool verify failed for $target (exit $LASTEXITCODE)" }
    }
    Write-Host "Signed Windows artifacts: $($targets.Count)"
} finally {
    if ($tempPfx -and (Test-Path -LiteralPath $tempPfx)) {
        Remove-Item -LiteralPath $tempPfx -Force -ErrorAction SilentlyContinue
    }
}
