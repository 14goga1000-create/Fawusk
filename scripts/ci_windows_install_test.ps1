# Windows CI install/integration test for the Fawusk Beta 10 NSIS installer.
# Expects a clean runner (or -AllowExistingUninstall): installs silently, verifies
# files/registry/icons/shortcuts, runs the installed CLI (pack/list/verify/unpack/repair
# plus corrupt+repair), reinstalls over the existing install, then silently uninstalls
# and verifies cleanup.
#
# Usage: pwsh ./scripts/ci_windows_install_test.ps1 -ArtifactsDir artifacts/release
param(
    [string]$ArtifactsDir = 'artifacts/release',
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\Fawusk'),
    [switch]$AllowExistingUninstall
)

$ErrorActionPreference = 'Stop'

$uninstKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Fawusk'
$appPathsKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\Fawusk.exe'
$progIdKey = 'HKCU:\Software\Classes\Fawusk.FAW'
$dotFawKey = 'HKCU:\Software\Classes\.faw'
$openWithKey = 'HKCU:\Software\Classes\.faw\OpenWithProgids'
$hkcrProgIdKey = 'Registry::HKEY_CLASSES_ROOT\Fawusk.FAW'
$hkcrOpenWithKey = 'Registry::HKEY_CLASSES_ROOT\.faw\OpenWithProgids'
$desktopShortcut = Join-Path ([Environment]::GetFolderPath('Desktop')) 'Fawusk.lnk'
$startMenuDir = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\Fawusk'
$startMenuShortcut = Join-Path $startMenuDir 'Fawusk.lnk'

$mainExe = Join-Path $InstallDir 'Fawusk-beta10.exe'
$launcherExe = Join-Path $InstallDir 'Fawusk.exe'
$uninstaller = Join-Path $InstallDir 'Uninstall.exe'

if (-not [IO.Path]::IsPathRooted($ArtifactsDir)) {
    $cwdCandidate = Join-Path (Get-Location).Path $ArtifactsDir
    if (Test-Path -LiteralPath $cwdCandidate) {
        $ArtifactsDir = $cwdCandidate
    } else {
        $ArtifactsDir = Join-Path (Split-Path -Parent $PSScriptRoot) $ArtifactsDir
    }
}
if (-not (Test-Path -LiteralPath $ArtifactsDir)) {
    throw "Artifacts directory not found: $ArtifactsDir"
}
$setup = Get-ChildItem -LiteralPath $ArtifactsDir -Recurse -File -Filter 'Fawusk-beta10-setup.exe' |
    Select-Object -First 1
if (-not $setup) {
    throw "Fawusk-beta10-setup.exe not found under $ArtifactsDir"
}
$setupPath = $setup.FullName

function Assert-True {
    param([bool]$Condition, [string]$Message)
    if (-not $Condition) { throw "ASSERT FAILED: $Message" }
}

function Quote-Arg {
    param([string]$Value)
    if ($Value -match '[\s"]') {
        return '"' + ($Value -replace '"', '\"') + '"'
    }
    return $Value
}

$script:runId = 0
function Invoke-Captured {
    param(
        [string]$Exe,
        [string[]]$Arguments = @(),
        [int]$TimeoutSec = 180
    )
    $script:runId++
    $outFile = Join-Path $work "run-$($script:runId).out"
    $errFile = Join-Path $work "run-$($script:runId).err"
    $argLine = (($Arguments | ForEach-Object { Quote-Arg ([string]$_) }) -join ' ').Trim()
    if ($argLine) {
        $p = Start-Process -FilePath $Exe -ArgumentList $argLine -PassThru -RedirectStandardOutput $outFile -RedirectStandardError $errFile
    } else {
        $p = Start-Process -FilePath $Exe -PassThru -RedirectStandardOutput $outFile -RedirectStandardError $errFile
    }
    if (-not $p.WaitForExit($TimeoutSec * 1000)) {
        try { $p.Kill() } catch { }
        throw "Process timed out after ${TimeoutSec}s: $Exe $argLine"
    }
    $out = ''
    $err = ''
    if (Test-Path -LiteralPath $outFile) { $out = [IO.File]::ReadAllText($outFile) }
    if (Test-Path -LiteralPath $errFile) { $err = [IO.File]::ReadAllText($errFile) }
    return [pscustomobject]@{
        ExitCode = $p.ExitCode
        StdOut = $out
        StdErr = $err
        Command = "$Exe $argLine"
    }
}

function Invoke-Cli {
    param(
        [string]$Exe,
        [string[]]$CliArgs,
        [string]$Label,
        [int]$ExpectExit = 0
    )
    $r = Invoke-Captured -Exe $Exe -Arguments $CliArgs
    if ($r.ExitCode -ne $ExpectExit) {
        throw "$Label failed (exit $($r.ExitCode), expected $ExpectExit): $($r.Command)`nSTDOUT:`n$($r.StdOut)`nSTDERR:`n$($r.StdErr)"
    }
    return $r
}

function Get-RegValue {
    param([string]$Path, [string]$Name = '')
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    $key = Get-Item -LiteralPath $Path
    return $key.GetValue($Name)
}

function Test-RegValueName {
    param([string]$Path, [string]$Name)
    if (-not (Test-Path -LiteralPath $Path)) { return $false }
    $key = Get-Item -LiteralPath $Path
    return ($key.GetValueNames() -contains $Name)
}

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class FawuskIconCheck {
    [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
    public static extern uint ExtractIconEx(string lpszFile, int nIconIndex, IntPtr[] phiconLarge, IntPtr[] phiconSmall, uint nIcons);
    [DllImport("user32.dll")]
    public static extern bool DestroyIcon(IntPtr hIcon);
}
'@

function Test-ExeHasIcon {
    param([string]$Path)
    $large = [IntPtr[]]@([IntPtr]::Zero)
    $small = [IntPtr[]]@([IntPtr]::Zero)
    $count = [FawuskIconCheck]::ExtractIconEx($Path, 0, $large, $small, 1)
    if ($large[0] -ne [IntPtr]::Zero) { [void][FawuskIconCheck]::DestroyIcon($large[0]) }
    if ($small[0] -ne [IntPtr]::Zero) { [void][FawuskIconCheck]::DestroyIcon($small[0]) }
    return ($count -gt 0)
}

function Wait-Until {
    param([scriptblock]$Condition, [int]$TimeoutSec, [string]$Description)
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ((Get-Date) -lt $deadline) {
        if (& $Condition) { return $true }
        Start-Sleep -Milliseconds 500
    }
    return (& $Condition)
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('fawusk-ci-win-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $work | Out-Null
$script:runId = 0

try {
    if ((Test-Path -LiteralPath $InstallDir) -or (Test-Path -LiteralPath $uninstKey)) {
        if (-not $AllowExistingUninstall) {
            throw "Pre-existing Fawusk install detected at $InstallDir; use a clean runner or pass -AllowExistingUninstall."
        }
        if (Test-Path -LiteralPath $uninstaller) {
            Start-Process -FilePath $uninstaller -ArgumentList '/S' -Wait | Out-Null
        }
        $gone = Wait-Until -TimeoutSec 60 -Description 'pre-existing uninstall' -Condition {
            (-not (Test-Path -LiteralPath $InstallDir)) -and (-not (Test-Path -LiteralPath $uninstKey))
        }
        if (-not $gone) { throw 'Could not remove pre-existing Fawusk install.' }
    }

    Write-Host "== Setup artifact: $setupPath =="
    Assert-True (Test-Path -LiteralPath $setupPath) 'setup exists'
    Assert-True (Test-ExeHasIcon $setupPath) 'setup has embedded icon resource'
    $setupVi = (Get-Item -LiteralPath $setupPath).VersionInfo
    Assert-True ($setupVi.FileVersion -like '4.4.0*') "setup FileVersion is $($setupVi.FileVersion)"

    Write-Host '== Silent install (setup.exe /S) =='
    $install = Invoke-Captured -Exe $setupPath -Arguments @('/S') -TimeoutSec 300
    Assert-True ($install.ExitCode -eq 0) "silent install exit code $($install.ExitCode): $($install.StdOut) $($install.StdErr)"
    $installed = Wait-Until -TimeoutSec 30 -Description 'installed files' -Condition {
        (Test-Path -LiteralPath $mainExe) -and (Test-Path -LiteralPath $launcherExe) -and (Test-Path -LiteralPath $uninstaller)
    }
    Assert-True $installed 'installed files exist'
    Assert-True (Test-Path -LiteralPath $InstallDir) 'install directory exists'
    Assert-True (Test-Path -LiteralPath $mainExe) 'Fawusk-beta10.exe exists'
    Assert-True (Test-Path -LiteralPath $launcherExe) 'Fawusk.exe launcher exists'
    Assert-True (Test-Path -LiteralPath $uninstaller) 'Uninstall.exe exists'
    Assert-True (Test-ExeHasIcon $mainExe) 'Fawusk-beta10.exe has embedded icon resource'

    $mainVi = (Get-Item -LiteralPath $mainExe).VersionInfo
    Assert-True ($mainVi.FileVersion -like '4.4.0*') "Fawusk-beta10.exe FileVersion is $($mainVi.FileVersion)"
    Assert-True ($mainVi.FileDescription -match 'Fawusk') "Fawusk-beta10.exe FileDescription is $($mainVi.FileDescription)"

    Write-Host '== Registry and shortcuts =='
    Assert-True (Test-Path -LiteralPath $dotFawKey) 'HKCU .faw key exists'
    Assert-True (Test-RegValueName -Path $openWithKey -Name 'Fawusk.FAW') 'HKCU .faw\OpenWithProgids has Fawusk.FAW'
    Assert-True (Test-Path -LiteralPath $progIdKey) 'HKCU Fawusk.FAW ProgID exists'
    Assert-True ((Get-RegValue -Path $progIdKey -Name '') -eq 'Fawusk archive') 'Fawusk.FAW default value'
    Assert-True ((Get-RegValue -Path (Join-Path $progIdKey 'DefaultIcon') -Name '') -eq "$mainExe,0") 'Fawusk.FAW DefaultIcon'
    $expectedOpen = '"' + $mainExe + '" "%1"'
    Assert-True ((Get-RegValue -Path (Join-Path $progIdKey 'shell\open\command') -Name '') -eq $expectedOpen) 'Fawusk.FAW open command'
    Assert-True (Test-Path -LiteralPath $hkcrProgIdKey) 'HKCR Fawusk.FAW exists'
    Assert-True (Test-RegValueName -Path $hkcrOpenWithKey -Name 'Fawusk.FAW') 'HKCR .faw\OpenWithProgids has Fawusk.FAW'
    Assert-True ((Get-RegValue -Path $hkcrProgIdKey -Name '') -eq 'Fawusk archive') 'HKCR Fawusk.FAW default value'

    Assert-True (Test-Path -LiteralPath $uninstKey) 'Uninstall key exists'
    Assert-True ((Get-RegValue -Path $uninstKey -Name 'DisplayName') -eq 'Fawusk beta 10') 'Uninstall DisplayName'
    Assert-True ((Get-RegValue -Path $uninstKey -Name 'DisplayVersion') -eq '4.4.0') 'Uninstall DisplayVersion'
    Assert-True ((Get-RegValue -Path $uninstKey -Name 'InstallLocation') -eq $InstallDir) 'Uninstall InstallLocation'
    Assert-True (Test-Path -LiteralPath $appPathsKey) 'App Paths key exists'
    Assert-True ((Get-RegValue -Path $appPathsKey -Name '') -eq $mainExe) 'App Paths default'
    Assert-True ((Get-RegValue -Path $appPathsKey -Name 'Path') -eq $InstallDir) 'App Paths Path'
    Assert-True (Test-Path -LiteralPath $desktopShortcut) 'desktop shortcut exists'
    Assert-True (Test-Path -LiteralPath $startMenuShortcut) 'start menu shortcut exists'

    Write-Host '== Installed CLI smoke: version, pack, list, verify, unpack, repair =='
    $ver = Invoke-Cli -Exe $mainExe -CliArgs @('version') -Label 'version'
    Assert-True ($ver.StdOut -match 'Fawusk beta 10') "version output: $($ver.StdOut)"
    Assert-True ($ver.StdOut -match 'engine 4\.4\.0') "version engine: $($ver.StdOut)"

    $srcDir = Join-Path $work 'src'
    New-Item -ItemType Directory -Force -Path (Join-Path $srcDir 'sub') | Out-Null
    [IO.File]::WriteAllText((Join-Path $srcDir 'a.txt'), "fawusk windows install test`n")
    $bytes = New-Object byte[] 65536
    for ($i = 0; $i -lt $bytes.Length; $i++) { $bytes[$i] = [byte](($i * 37 + 11) % 256) }
    [IO.File]::WriteAllBytes((Join-Path $srcDir 'b.bin'), $bytes)
    [IO.File]::WriteAllText((Join-Path $srcDir 'sub\c.txt'), "nested file`n")

    $archive = Join-Path $work 'test.faw'
    $pack = Invoke-Cli -Exe $mainExe -CliArgs @('pack', '--format', 'faw5', '--level', '1', '--codec', 'store', '--recovery', '2', '-o', $archive, $srcDir) -Label 'pack'
    Assert-True (Test-Path -LiteralPath $archive) 'pack created archive'

    $list = Invoke-Cli -Exe $mainExe -CliArgs @('list', $archive) -Label 'list'
    Assert-True ($list.StdOut -match 'a\.txt') 'list shows a.txt'
    Assert-True ($list.StdOut -match 'b\.bin') 'list shows b.bin'
    Assert-True ($list.StdOut -match 'c\.txt') 'list shows c.txt'

    $verify = Invoke-Cli -Exe $mainExe -CliArgs @('verify', $archive) -Label 'verify'
    Assert-True ($verify.StdOut -match 'OK:') "verify output: $($verify.StdOut)"

    $outDir = Join-Path $work 'out'
    $unpack = Invoke-Cli -Exe $mainExe -CliArgs @('unpack', '-d', $outDir, $archive) -Label 'unpack'
    $extracted = Get-ChildItem -LiteralPath $outDir -Recurse -File
    foreach ($name in @('a.txt', 'b.bin', 'c.txt')) {
        $srcFile = Get-ChildItem -LiteralPath $srcDir -Recurse -File -Filter $name | Select-Object -First 1
        $dstFile = $extracted | Where-Object { $_.Name -eq $name } | Select-Object -First 1
        Assert-True ($null -ne $dstFile) "unpacked $name exists"
        $srcHash = (Get-FileHash -LiteralPath $srcFile.FullName -Algorithm SHA256).Hash
        $dstHash = (Get-FileHash -LiteralPath $dstFile.FullName -Algorithm SHA256).Hash
        Assert-True ($srcHash -eq $dstHash) "unpacked $name matches source"
    }

    $repairIntact = Invoke-Cli -Exe $mainExe -CliArgs @('repair', $archive) -Label 'repair (intact)'
    Assert-True ($repairIntact.StdOut -match 'intact') "repair intact output: $($repairIntact.StdOut)"

    $corrupt = Join-Path $work 'corrupt.faw'
    Copy-Item -LiteralPath $archive -Destination $corrupt
    $fs = [IO.File]::Open($corrupt, [IO.FileMode]::Open, [IO.FileAccess]::ReadWrite)
    try {
        [void]$fs.Seek(4096, [IO.SeekOrigin]::Begin)
        $b = $fs.ReadByte()
        [void]$fs.Seek(4096, [IO.SeekOrigin]::Begin)
        $fs.WriteByte([byte]($b -bxor 0x33))
    } finally {
        $fs.Dispose()
    }
    $verifyBad = Invoke-Captured -Exe $mainExe -Arguments @('verify', $corrupt)
    Assert-True ($verifyBad.ExitCode -ne 0) 'verify fails on corrupted archive'
    $repair = Invoke-Cli -Exe $mainExe -CliArgs @('repair', $corrupt) -Label 'repair (corrupted)'
    Assert-True ($repair.StdOut -match 'Repaired:') "repair output: $($repair.StdOut)"
    $verifyFixed = Invoke-Cli -Exe $mainExe -CliArgs @('verify', $corrupt) -Label 'verify (repaired)'
    Assert-True ($verifyFixed.StdOut -match 'OK:') "verify repaired output: $($verifyFixed.StdOut)"

    Write-Host '== CustomAV scan mode (--scan-customav) =='
    $avReport = Join-Path $work 'av-report.json'
    $av = Invoke-Cli -Exe $mainExe -CliArgs @('--scan-customav', $archive, '--report', $avReport) -Label '--scan-customav'
    Assert-True (Test-Path -LiteralPath $avReport) 'scan report exists'
    Assert-True ((Get-Item -LiteralPath $avReport).Length -gt 0) 'scan report is not empty'

    Write-Host '== Reinstall/update over existing install =='
    $hashBefore = (Get-FileHash -LiteralPath $mainExe -Algorithm SHA256).Hash
    $reinstall = Invoke-Captured -Exe $setupPath -Arguments @('/S') -TimeoutSec 300
    Assert-True ($reinstall.ExitCode -eq 0) "reinstall exit code $($reinstall.ExitCode): $($reinstall.StdOut) $($reinstall.StdErr)"
    $stillThere = Wait-Until -TimeoutSec 30 -Description 'reinstalled files' -Condition {
        (Test-Path -LiteralPath $mainExe) -and (Test-Path -LiteralPath $launcherExe) -and (Test-Path -LiteralPath $uninstaller)
    }
    Assert-True $stillThere 'files exist after reinstall'
    Assert-True ((Get-FileHash -LiteralPath $mainExe -Algorithm SHA256).Hash -eq $hashBefore) 'installed exe hash unchanged after reinstall'
    $ver2 = Invoke-Cli -Exe $mainExe -CliArgs @('version') -Label 'version after reinstall'
    Assert-True ($ver2.StdOut -match 'Fawusk beta 10') "version after reinstall: $($ver2.StdOut)"
    Assert-True (Test-Path -LiteralPath $progIdKey) 'ProgID still exists after reinstall'

    Write-Host '== Silent uninstall (Uninstall.exe /S) =='
    $uninstallProc = Start-Process -FilePath $uninstaller -ArgumentList '/S' -PassThru -Wait
    Assert-True ($uninstallProc.ExitCode -eq 0) "uninstaller exit code $($uninstallProc.ExitCode)"
    $removed = Wait-Until -TimeoutSec 60 -Description 'uninstall cleanup' -Condition {
        (-not (Test-Path -LiteralPath $InstallDir)) -and
        (-not (Test-Path -LiteralPath $uninstKey)) -and
        (-not (Test-Path -LiteralPath $appPathsKey)) -and
        (-not (Test-Path -LiteralPath $progIdKey))
    }
    Assert-True $removed 'install dir and registry keys removed'
    Assert-True (-not (Test-Path -LiteralPath $mainExe)) 'Fawusk-beta10.exe removed'
    Assert-True (-not (Test-Path -LiteralPath $launcherExe)) 'Fawusk.exe removed'
    Assert-True (-not (Test-Path -LiteralPath $uninstaller)) 'Uninstall.exe removed'
    Assert-True (-not (Test-Path -LiteralPath $desktopShortcut)) 'desktop shortcut removed'
    Assert-True (-not (Test-Path -LiteralPath $startMenuShortcut)) 'start menu shortcut removed'
    Assert-True (-not (Test-Path -LiteralPath $startMenuDir)) 'start menu folder removed'
    Assert-True (-not (Test-Path -LiteralPath $uninstKey)) 'Uninstall registry key removed'
    Assert-True (-not (Test-Path -LiteralPath $appPathsKey)) 'App Paths registry key removed'
    Assert-True (-not (Test-Path -LiteralPath $progIdKey)) 'Fawusk.FAW ProgID removed'
    if (Test-Path -LiteralPath $openWithKey) {
        Assert-True (-not (Test-RegValueName -Path $openWithKey -Name 'Fawusk.FAW')) 'HKCU Fawusk.FAW OpenWithProgids value removed'
    }
    Assert-True (-not (Test-Path -LiteralPath $hkcrProgIdKey)) 'HKCR Fawusk.FAW removed'
    if (Test-Path -LiteralPath $hkcrOpenWithKey) {
        Assert-True (-not (Test-RegValueName -Path $hkcrOpenWithKey -Name 'Fawusk.FAW')) 'HKCR Fawusk.FAW OpenWithProgids value removed'
    }

    Write-Host 'PASS ci_windows_install_test: install, files/icons/registry, CLI pack/list/verify/unpack/repair, reinstall, uninstall'
} finally {
    if (Test-Path -LiteralPath $work) {
        Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}
