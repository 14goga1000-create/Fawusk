param([string]$NsisDir = $env:NSIS_DIR)
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    New-Item -ItemType Directory -Force dist | Out-Null
    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
    if ($LASTEXITCODE -ne 0) { throw 'Resource generation failed.' }
    $oldOS = $env:GOOS; $oldArch = $env:GOARCH; $oldCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
        go build -trimpath -ldflags='-s -w -H=windowsgui -buildid=' -o dist/Fawusk-beta8.1.exe .
        if ($LASTEXITCODE -ne 0) { throw 'Build failed.' }
        go build -trimpath -ldflags='-s -w -H=windowsgui' -o dist/Fawusk-launcher.exe ./cmd/fawusk-launcher
        if ($LASTEXITCODE -ne 0) { throw 'Launcher build failed.' }
        go build -trimpath -ldflags='-s -w' -o dist/Fawusk-cli-beta8.1.exe ./cmd/fawusk-cli
        if ($LASTEXITCODE -ne 0) { throw 'CLI build failed.' }
    } finally { $env:GOOS = $oldOS; $env:GOARCH = $oldArch; $env:CGO_ENABLED = $oldCGO }
    Write-Host 'Built dist/Fawusk-beta8.1.exe (unsigned beta 8.1) and dist/Fawusk-cli-beta8.1.exe (light console CLI).'

    # Windows installer (NSIS 3, Modern UI 2). Optional: set NSIS_DIR or put makensis.exe in PATH.
    $makensis = $null
    if ($NsisDir) {
        $cand = Join-Path $NsisDir 'makensis.exe'
        if (Test-Path $cand) { $makensis = (Resolve-Path $cand).Path }
    }
    if (-not $makensis) {
        $cmd = Get-Command makensis.exe -ErrorAction SilentlyContinue
        if ($cmd) { $makensis = $cmd.Source }
    }
    if ($makensis) {
        $exePath = (Resolve-Path dist/Fawusk-beta8.1.exe).Path
        $launcherPath = (Resolve-Path dist/Fawusk-launcher.exe).Path
        $outPath = Join-Path (Resolve-Path dist).Path 'Fawusk-beta8.1-setup.exe'
        Push-Location (Join-Path $PSScriptRoot 'installer\windows')
        try {
            & $makensis /V2 "/DEXE_PATH=$exePath" "/DLAUNCHER_PATH=$launcherPath" "/DOUT_PATH=$outPath" 'fawusk.nsi'
            if ($LASTEXITCODE -ne 0) { throw 'NSIS installer build failed.' }
        } finally { Pop-Location }
        if (-not (Test-Path $outPath)) { throw 'NSIS did not produce the installer.' }
        Write-Host 'Built dist/Fawusk-beta8.1-setup.exe (Windows installer).'
    } else {
        Write-Warning 'NSIS (makensis.exe) not found: Windows installer skipped. Set NSIS_DIR to an extracted nsis-3.10 directory.'
    }
    # SHA256SUMS.txt covers this release's Windows and CLI artifacts (full set is refreshed after Linux build).
    $sums = Join-Path $PSScriptRoot 'installer\update_sums.py'
    if (Test-Path $sums) {
        $py = $null
        foreach ($n in 'python', 'python3', 'py') { $c = Get-Command $n -ErrorAction SilentlyContinue; if ($c) { $py = $c.Source; break } }
        if ($py) {
            & $py $sums (Join-Path $PSScriptRoot 'dist') 'Fawusk-beta8.1' | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'Checksum generation failed.' }
        }
    }
} finally { Pop-Location }
