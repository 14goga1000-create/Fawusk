# Changelog

## Alpha 0.12
- Performance: FAW 2 packing now compresses 1 MiB blocks on a bounded zstd worker pool (up to 3 workers, limited by the CPU/memory budget and block count) while one writer emits metadata and blocks in the original order; the FAW 2 wire format is unchanged. Both FAW 2 and FAW 3 encoders pick the smallest power-of-two zstd window (64 KiB…1 MiB / 64 KiB…8 MiB) covering the input, reducing allocations/initialisation for small archives while staying readable by older decoders. New opt-in `perf_test.go` (`FAWUSK_PERF=1`) and `docs/PERFORMANCE.md` section with FAW 2 vs FAW 3 measurements; release ships `RELEASE_PERF_ALPHA012.png` (comparison chart) alongside `RELEASE_COVER_ALPHA012.png`.
- Archiver bug hunt: new `external_corruption_test.go` (truncation/bit-flip resilience for RAR/7z/ISO/TAR/GZ/XZ/ZST/BZ2); `archiveVersion` rejects files with the FAW magic and an unknown version (0/4/255) instead of treating them as ordinary files; ISO 9660 multi-extent file sizes are summed in 64 bits (`total`) instead of wrapping a 32-bit field, multi-extent records are included in the directory entry limit, and Rock Ridge CE continuation recursion is depth-bounded. New `archive_fixes_test.go` covers these regressions.
- Windows GUI: hover highlighting for owner-drawn buttons (subclassed buttons with `TrackMouseEvent`), status icon (clear/review/blocked) painted in the CustomAV banner card, Ctrl+O opens the file/archive dialog and Backspace goes up in the file list.
- Linux web UI: after a successful pack the current directory listing is refreshed and the output path state reset; Escape closes the modal; CustomAV report header shows the verdict instead of duplicating the state label. Fixed a missing format argument in the UI server archiver-extension error.
- Windows installer: updated 0.12 artwork (versioned welcome banner, header), MIT license page from `LICENSE`, refreshed RU/EN 0.12 texts, per-user install/upgrade/uninstall still silent-capable (`/S`), `VIAddVersionKey` language codes fixed for NSIS 3.10. Linux installer: version 0.12, optional desktop shortcut (`~/Desktop/Fawusk.desktop` via `xdg-user-dir DESKTOP`, removed by `uninstall.sh`), refreshed docs.
- CustomAV update #4 (`bugfix_test.go`, 15 regression tests; details in `docs/CUSTOMAV.md`): 16 bugs/FP-FN cases fixed without file allowlists, dictionary exclusions, JSON schema or `coverage` invariant changes. URL findings: the 64-URL cap counts distinct suspicious hosts only (ordinary URLs never consume it), optional `user:pass@` userinfo is skipped so the real host is classified, and URLs inside backtick inline-code in plain text/docs are quoted mentions. `HIGH_RISK_TEXT`: `powershell/pwsh -e` and `cmd /k` added; `$`/`>`/`%` prompt-prefixed commands in text count as command position while Markdown `#` headings remain mentions; declarative config/manifest extensions (`.yml/.yaml/.json/.toml/.ini/.cfg/.conf/.xml/.csproj/.props/.targets/.plist`) remain byte-scanned for signatures/hashes/URLs/coverage but command-shaped values no longer trigger `HIGH_RISK_TEXT` (scripts `.ps1/.sh` unchanged). `SCRIPT_CAPABILITY` recognises `curl.exe`/`wget.exe`. Large-file text-anchored regexes (`^`/`\A`, `$`/`\z`) match only at true file start/EOF; paired `^…$` across the whole window and `(?m)` line anchors at window edges remain bounded-window limits. Embedded PE MZ→`e_lfanew` candidates are followed across window edges (bounded). `NONASCII_EXECUTABLE_NAME` checks basename only. Rows whose finding was dropped at the 2,000-finding limit keep the worst dropped state and are not rendered clear; dropped duplicates no longer add points repeatedly. Nested FAW over the 1 GiB limit reports `nested_limit`; `ARCHIVE_CATALOGUE_ERROR` maps to `parse_error`; nested zstd (`28 b5 2f fd`) is recognised as `nested_container_unsupported`/partial (top-level zstd unchanged); CLI `--report ""` exits 64. FP reproduction on the current source-tree ZIP: clear, score 0, 0 findings, full coverage; EICAR tests remain blocking.
- Version bump to alpha 0.12; docs (README RU/EN, CHANGELOG, docs/PERFORMANCE.md, docs/LINUX.md, docs/TESTING.md, docs/CUSTOMAV.md) updated. FAW/ZIP/RAR/7z/ISO/TAR/streams compatibility is preserved.

## Alpha 0.11
- Windows installer (NSIS 3 / Modern UI 2, RU+EN, per-user): branded welcome/header artwork, Start menu folder, optional desktop shortcut, optional `.faw` "Open with" registration, uninstall entry in Apps & features, uninstaller; silent `/S` install/uninstall verified. Release now ships four artifacts: Windows portable EXE, Windows setup, Linux portable tar.gz, Linux installer `.run`, plus `SHA256SUMS.txt`.
- Fawusk for Linux: the same native Go core compiled as a static pure-Go x86_64 binary (no CGO, no GTK/Qt/Electron) with an embedded local web interface served on `127.0.0.1` with a random per-launch token (`--no-browser`, `--port`, `--help`; `--scan-customav` and `--decrypt-report` unchanged). The UI provides file/folder/archive browsing, CustomAV status card and full report with JSON download, packing (FAW 3/2/1, ZIP, levels, explicit skip-scan checkbox), full and selective extraction, safe in-browser preview, RU/EN, CPU/memory settings and Quit. New cross-platform HTTP handler tests (`uisrv_test.go`).
- Linux installer: self-extracting POSIX `sh` installer with colored RU/EN output; per-user install to `~/.local/opt/fawusk` + `~/.local/bin/fawusk` + desktop entry + icon + uninstaller; options `--system`, `--prefix`, `--yes`, `--uninstall`, `--no-color`. Portable `tar.gz` contains `fawusk`, `fawusk.desktop`, `fawusk.png`, `README.txt`.
- Build tooling: `installer/windows/fawusk.nsi` + generated artwork, `installer/build_linux.py` (cross-compiles Linux binary and packages both Linux artifacts), `installer/update_sums.py`; `build.ps1` builds the setup when NSIS is found; CI workflow builds and uploads all four artifacts. New `docs/LINUX.md`.
- Version bump to alpha 0.11. Core archiver formats and CustomAV rules from alpha 0.10 are unchanged.

## Alpha 0.10
- Native in-process readers (no WinRAR/7-Zip/external tools): RAR 1.5–4.x and RAR 5 (solid, multi-volume), 7z (LZMA/LZMA2/BCJ/BCJ2/PPMd/Deflate/BZip2/Brotli/LZ4/Zstd, `.7z.001`), ISO 9660 (Joliet + Rock Ridge names), TAR, gzip/bzip2/xz/zstd streams. Listed, previewed, selectively/full extracted and scanned through the same sink and safety rules as FAW/ZIP; read-only.
- CustomAV update #3 — false-positive hardening (no file allowlist, dictionary kept): `HIGH_RISK_TEXT` only for command combinations; comments and string literals in source files masked; `SCRIPT_FILE` removed; `SCRIPT_CAPABILITY` only for real command/download patterns; long base64 alone = review; `UNEXPECTED_URL` only for suspicious hosts (IP literals, punycode, .onion, shorteners); `NESTED_EXECUTABLE` only for PE in nested ZIP. Scanning Fawusk's own source archive is clear with score 0 and full coverage.
- Interface refresh: vector logo, owner-drawn flat accent/outlined buttons, rounded CustomAV status card, accent progress bar, soft selection tint, muted captions, Windows 11 rounded corners and blended title bar.
- Container format in CustomAV reports reflects the actual archive (`rar`, `7z`, `iso`, `tar`, `gzip`, `bzip2`, `xz`, `zstd`). Version bump to alpha 0.10.
- Docs: new `docs/ARCHIVE_FORMATS.md`; third-party notices and licences for the pure-Go readers.

## Alpha 0.9.2
- CustomAV update #2: per-file and aggregate `coverage` with approved `skipped_type` reasons; clear requires full coverage; legacy reports remain readable.
- Streaming byte rules over all bytes with bounded memory (256 KiB overlap + 1 MiB chunk): large data/text/scripts are `full`/`all_bytes`; 16 MiB byte-rule cap and 2 MB/10 MB script/text cut-offs removed.
- Honest structural limits: PE > 16 MiB → `pe_structure_prefix`, nested ZIP/FAW > 16 MiB → `nested_archive_over_limit`, RAR/7z/TAR/gzip/bzip2/xz → `nested_container_unsupported`, large `.class` → `content_prefix_only`.
- Coverage line in report summary and GUI captions; RU/EN strings. Version bump to alpha 0.9.2.

## Alpha 0.9.1
- CustomAV update #1: encrypted reports (FAWSEC1: AES-256-GCM + PBKDF2-HMAC-SHA256, 200,000 iterations), menu items 1015/1016 and CLI `--report-encrypted` / `--decrypt-report`. Ordinary JSON export unchanged.

## Alpha 0.9
- Native context menu, properties and clipboard names.
- Selective staged extraction with whole-archive scanning/integrity, retained paths and empty folders.
- Asynchronous packing summary and unchecked-by-default skip checkbox with separate risk confirmation.
- Byte/stage/time progress, conditional rate/ETA and clearer security reasons.
- Selection persistence, cached report-state lookup, indexed selection matching and throttled indexed progress.
- Reproducible resource measurements with explicit 2-vCPU/soft-memory caveats.

## Alpha 0.8.1
- Pack selected rows (one or multiple) instead of always packing the current directory.
- Native multi-selection and explicit selection painting.
- Per-operation Yes/No/Cancel CustomAV scan choice before saving; No skips only packing analysis.
- Packing-block message no longer claims extraction failed. Structural checks and opening/extraction scanning unchanged.

## Alpha 0.8
- Native resource Settings dialog in the overflow menu, saved CPU/soft Go-memory budgets.
- Persistent RU/EN switch; translated controls/system errors/progress/report headings.
- Resource-aware FAW 3 scheduling; format and security quotas unchanged.
- Source-only distribution and removal of duplicated older reference engines.

## Retained from 0.7.1
CustomAV Faw Edition, explicit archive-bound risk consent, MIT licence/NOTICE, collaboration documents, single-path windows, details table, FAW 1/2/3 and standard ZIP, restricted preview, staging/no-overwrite and owned Temp cleanup.
