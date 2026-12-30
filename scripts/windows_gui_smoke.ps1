param([Parameter(Mandatory=$true)][string]$Exe)
$ErrorActionPreference = 'Stop'
Add-Type @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public static class W {
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc f, IntPtr l);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool IsWindow(IntPtr h);
  public static IntPtr FindByClass(uint pid, string cls) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((h, l) => {
      uint p; GetWindowThreadProcessId(h, out p);
      if (p == pid) {
        var c = new StringBuilder(128); GetClassName(h, c, 128);
        if (c.ToString() == cls) { found = h; return false; }
      }
      return true;
    }, IntPtr.Zero);
    return found;
  }
}
"@
function Wait-Window([uint32]$procId, [string]$cls, [int]$ms) {
  $sw = [Diagnostics.Stopwatch]::StartNew()
  while ($sw.ElapsedMilliseconds -lt $ms) {
    $h = [W]::FindByClass($procId, $cls)
    if ($h -ne [IntPtr]::Zero) { return $h }
    Start-Sleep -Milliseconds 100
  }
  return [IntPtr]::Zero
}
function Wait-Main($proc, [int]$ms) {
  $sw = [Diagnostics.Stopwatch]::StartNew()
  while ($sw.ElapsedMilliseconds -lt $ms) {
    try { $proc.Refresh(); if ($proc.MainWindowHandle -ne [IntPtr]::Zero) { return $proc.MainWindowHandle } } catch {}
    Start-Sleep -Milliseconds 100
  }
  return [IntPtr]::Zero
}
$tmpDir = Join-Path ([IO.Path]::GetTempPath()) ('fawusk-gui-smoke-' + [Guid]::NewGuid().ToString('N'))
$cfgDir = Join-Path $tmpDir 'cfg'
New-Item -ItemType Directory -Force $cfgDir | Out-Null
Set-Content -LiteralPath (Join-Path $cfgDir 'whats-new.json') -Value '{"version":"beta 8.1"}' -Encoding UTF8
$oldCfg = $env:FAWUSK_CONFIG_DIR
$env:FAWUSK_CONFIG_DIR = $cfgDir
$p = Start-Process -FilePath $Exe -ArgumentList @($tmpDir) -PassThru
try {
  $main = Wait-Main $p 15000
  if ($main -eq [IntPtr]::Zero) { throw 'main window did not appear' }
  Start-Sleep -Milliseconds 1500
  $title = (Get-Process -Id $p.Id).MainWindowTitle
  if ($title -notmatch 'Fawusk') { throw "unexpected main window title: $title" }
  # open Settings via WM_COMMAND 1014
  [void][W]::PostMessage($main, 0x111, [IntPtr]1014, [IntPtr]::Zero)
  $cfg = Wait-Window ([uint32]$p.Id) 'FawuskSettingsWindow' 6000
  if ($cfg -eq [IntPtr]::Zero) { throw 'settings window did not appear on WM_COMMAND 1014' }
  Start-Sleep -Milliseconds 400
  # Esc / IDCANCEL path: IsDialogMessageW sends WM_COMMAND 2
  [void][W]::PostMessage($cfg, 0x111, [IntPtr]2, [IntPtr]::Zero)
  Start-Sleep -Milliseconds 500
  if ([W]::IsWindow($cfg)) { throw 'settings window did not close on IDCANCEL (Esc)' }
  # reopen and close via window X (WM_CLOSE)
  [void][W]::PostMessage($main, 0x111, [IntPtr]1014, [IntPtr]::Zero)
  $cfg = Wait-Window ([uint32]$p.Id) 'FawuskSettingsWindow' 6000
  if ($cfg -eq [IntPtr]::Zero) { throw 'settings window did not reopen' }
  Start-Sleep -Milliseconds 300
  [void][W]::PostMessage($cfg, 0x10, [IntPtr]::Zero, [IntPtr]::Zero)  # WM_CLOSE
  Start-Sleep -Milliseconds 500
  if ([W]::IsWindow($cfg)) { throw 'settings window did not close on WM_CLOSE' }
  [void][W]::PostMessage($main, 0x10, [IntPtr]::Zero, [IntPtr]::Zero)  # WM_CLOSE main
  if (-not $p.WaitForExit(6000)) { throw 'main process did not exit after WM_CLOSE' }
  if ($p.ExitCode -ne 0) { throw "unexpected exit code $($p.ExitCode)" }
  Write-Host 'PASS windows GUI smoke: main window, settings open/Esc/WM_CLOSE, graceful exit'
} finally {
  if (-not $p.HasExited) { try { $p.Kill() } catch {} }
  $env:FAWUSK_CONFIG_DIR = $oldCfg
  Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue
}
