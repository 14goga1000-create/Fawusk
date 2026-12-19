# Fawusk for Linux (alpha 0.14)

Fawusk for Linux uses the **same native Go core** as the Windows build: FAW 1/2/3, ZIP, RAR 1.5–5.x, 7z, ISO 9660 (Joliet/Rock Ridge), TAR and gzip/bzip2/xz/zstd readers, staged extraction, selective extraction and the CustomAV scanner. It never starts WinRAR, 7-Zip, UnRAR or other external programs and does not need them.

The user interface is a **local web application** served by the `fawusk` binary itself on `127.0.0.1`. No GTK/Qt/Electron runtime is required: the binary is a pure-Go static executable (no CGO), and the UI is embedded into it (`linuxui/index.html`, `app.js`, `style.css`).

## Release files

| File | Purpose |
|---|---|
| `Fawusk-alpha-0.14-linux-x64.tar.gz` | Portable build: extract and run `./fawusk`. Contains `fawusk`, `fawusk.desktop`, `fawusk.png`, `README.txt`. |
| `Fawusk-alpha-0.14-linux-x64-installer.run` | Self-extracting installer (POSIX `sh`, colored output, RU/EN). |
| `Fawusk-alpha-0.14.exe` | Windows portable build. |
| `Fawusk-alpha-0.14-setup.exe` | Windows installer (per-user, NSIS Modern UI 2, RU/EN). |
| `SHA256SUMS.txt` | SHA-256 of all four artifacts. |

## Portable use

```sh
tar -xzf Fawusk-alpha-0.14-linux-x64.tar.gz
cd Fawusk-alpha-0.14-linux-x64
./fawusk                     # starts the local interface and opens the browser
./fawusk --no-browser        # print the URL only
./fawusk --port 8765 ~/Downloads/archive.rar
./fawusk --help
```

Command-line tools from the Windows build work unchanged:

```sh
./fawusk --scan-customav archive.faw --report report.json
./fawusk --scan-customav archive.faw --report report.fawsec --report-encrypted   # FAWUSK_REPORT_PASSWORD
./fawusk --decrypt-report report.fawsec --report plain.json
```

## Installer

```sh
chmod +x Fawusk-alpha-0.14-linux-x64-installer.run
./Fawusk-alpha-0.14-linux-x64-installer.run                 # per-user install
./Fawusk-alpha-0.14-linux-x64-installer.run --yes           # without questions
sudo ./Fawusk-alpha-0.14-linux-x64-installer.run --system   # all users (/opt/fawusk)
./Fawusk-alpha-0.14-linux-x64-installer.run --prefix ~/apps/fawusk
./Fawusk-alpha-0.14-linux-x64-installer.run --uninstall
```

Default per-user installation:

- program: `~/.local/opt/fawusk/fawusk` (plus `README.txt`, `uninstall.sh`);
- command: `~/.local/bin/fawusk` symlink (add `~/.local/bin` to `PATH` if your distribution does not);
- menu entry: `~/.local/share/applications/fawusk.desktop`;
- desktop shortcut: `~/Desktop/Fawusk.desktop` when a desktop folder exists (resolved via `xdg-user-dir DESKTOP`, falling back to `~/Desktop`);
- icon: `~/.local/share/icons/hicolor/256x256/apps/fawusk.png`.

`--system` installs to `/opt/fawusk`, `/usr/local/bin/fawusk`, `/usr/share/applications/fawusk.desktop` and `/usr/share/icons/hicolor/256x256/apps/fawusk.png`. Uninstall with `~/.local/opt/fawusk/uninstall.sh` (or `/opt/fawusk/uninstall.sh`), which removes the program, symlink, desktop entry, optional desktop shortcut and icon. User archives and settings (`~/.config/Fawusk/settings.json`) are never touched.

## Local web interface

- The server binds only to `127.0.0.1` on a random free port (override with `--port`).
- Every API call requires a random per-launch token (`X-Fawusk-Token`), and the page URL carries it as `?t=…`. Other local users/websites cannot call the API without the token; the page is protected by a restrictive Content-Security-Policy.
- The page is served from embedded assets; it has no CDN, fonts, analytics or network requests outside `127.0.0.1`.
- What the interface can do: open a file, folder or archive via the built-in path/file browser; list folders and archive entries (sort, navigate nested archive folders); see the CustomAV verdict, coverage and full report (findings, per-file states, JSON download); pack the current folder/file or selected items into FAW 3/2/1 or ZIP with Fast/Good/Maximum compression and an explicit "Skip CustomAV scan when creating this archive" checkbox (unchecked by default, with a risk warning; opening and extraction later still scan); extract everything or only selected entries into a new folder; preview permitted media/text/PDF entries in the browser (extracted to a private temp dir, validated by the safe-preview policy, blocked types and executable signatures refused); switch RU/EN; edit CPU/memory budgets and language in Settings; stop the server with Quit.

UI safety rules mirror the Windows build: an archive whose CustomAV result is not permitted (blocked/test, incomplete, review without confirmation) cannot be unpacked or previewed; destinations must be new folders; no file is ever executed on the machine; preview bytes are handed to the browser for inline viewing or download only after the archive passes CustomAV and the entry passes `validatePreview`.

## Building

From the repository root (Windows or Linux, Go 1.25+):

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/fawusk .
python3 installer/build_linux.py          # builds the Linux binary (if needed) + tar.gz + .run installer
```

`installer/build_linux.py` can also pack an existing binary with `--binary PATH`. `build.sh` runs the Windows cross-build, the Linux artifacts and writes `SHA256SUMS.txt` (requires `python3`).

The Linux installer is a POSIX `sh` script with a `tar.gz` payload appended after the `__FAWUSK_PAYLOAD_BELOW__` marker. Tests in `uisrv_test.go` run the HTTP handlers (authentication, listing, pack, unpack, selective unpack, preview, blocked EICAR archive, settings) on any platform.

## Verification status (alpha 0.14)

- The Linux binary is cross-compiled on Windows with `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` and the same `go test ./...` suite (including `uisrv_test.go`) passes on the Windows host. The embedded web interface was exercised in a real Chromium browser against the UI server in alpha 0.12 (folder view, pack with automatic listing refresh + output reset, open a ZIP with the CustomAV clear card, report modal, Escape closes it; saving inside the source folder rejected with the expected validation toast/HTTP 400 and no uncaught JS errors). In alpha 0.14 the web UI gained optional rendering of CustomAV v2 report/analysis/finding metadata while ignoring unknown fields and preserving v2 fields in downloaded JSON; this is covered by `v2_compat_test.go`, `node --check linuxui/app.js` and the existing handler tests (a full Chromium run was not repeated in 0.14).
- The Linux installer payload/offset (`PAYLOAD_LINE=255`) and embedded ELF binary (10 109 088 bytes, mode 0755) are validated at build time; the generated desktop-shortcut block is present in the script, and `gtk-update-icon-cache` targets the actual installed icon directory (`ICON_DIR`) for both user and `--system`/custom-prefix installs. A manual run on a real Linux distribution (desktop menu integration, `xdg-user-dir`, `xdg-open`, path conventions) has **not** been performed in this alpha and should be checked on your distribution. Report issues and try the portable `tar.gz` if the installer misbehaves.
- The Windows installer and uninstaller (alpha 0.14) were tested silently (`/S`): fresh install, second install as an upgrade, Start menu/desktop shortcuts, uninstall registry entry (DisplayName `Fawusk alpha 0.14`, DisplayVersion `0.14`, EstimatedSize `8659`), removal and cleanup all worked; the MIT license page and updated welcome text are part of the wizard, which was also checked visually. The running-app check now matches the stable window classes (`FawuskMainWindow`, `FawuskSettingsWindow`, `FawuskPackReviewWindow`, `FawuskReportPasswordWindow`) instead of the versioned title; a silent run with a running Fawusk window aborts without installing, and succeeds after the app is closed.
