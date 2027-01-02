# Engine 3.0.0 - own zero-dependency engine for Fawusk and CustomAV

This directory is the **engine/** module (`module engine/v2`, Go 1.25 directive) used by Fawusk on the `main` branch. It is a single self-contained Go engine: **no external modules, no third-party libraries, no downloads**. The Go standard library is used only behind documented ABI boundary seams (`internal/iox`, `contextx`, `timex`, `sys`, `fmtx`) to keep `io`/`context`/`time`/`os` types in public Go signatures; production `av`, `archive`, `cmd/fawarc` and `facade` contain no direct stdlib imports and every codec/parser is implemented inside the module.

## What is inside

- **Own formats and core codec:** FAW (FE1 blocks) and FAWENG01 indexed container, plus the framework for FE2/tuning; public APIs in the root package `engine` (formerly `lawo`).
- **Own compatibility codecs (private implementation packages under `engine/internal/...`):**
  - `internal/zstd` — Zstandard RFC 8878 decoder (raw/RLE/compressed blocks, FSE/Huffman, repeat offsets, multi-frame, skippable frames, XXH64) and own LZ77 encoder (`Fastest`/`Default`/`Best`, windows 1 KiB..8 MiB);
  - `internal/lzma` + `internal/xz` — LZMA1/LZMA2 range decoder, BCJ/Delta filters, XZ stream reader (CRC32/CRC64/SHA-256, Index, concatenated streams) and compliant XZ writer;
  - `internal/sevenzip` — 7z container reader (multi-volume `.7z.001`), Copy, LZMA, LZMA2, BCJ x86, BCJ2, Delta, Deflate, BZip2, Zstd; AES detected as encrypted; PPMd/Brotli/LZ4/unknown coders return explicit `unsupported` errors;
  - `internal/rar` — RAR 1.5–4.x and RAR 5.x decoder (stored/LZ, solid, multi-volume, Unicode names, links/encryption detection, CRC checks).
- **Root public facade (`engine`)** — the engine is consumed as one module:
  - unified `Engine` facade (`New`, `Default`, `Engine`, `Config`, `Kind`, `FormatInfo`, `DetectFormat`, `ErrNotRegularFile`), aliases of `engine/facade.Engine`, implemented over `av`/`archive`;
  - `NewZstdReader`, `NewZstdDecoder`, `NewZstdWriter`, `ZstdDecodeAll`, `ZstdDecodeOptions`, `ZstdEncodeOptions`, `ZstdFastest`/`ZstdDefault`/`ZstdBest`, `ErrZstdSizeExceeded`, `ErrZstdWindowTooLarge`;
  - `NewXZReader`, `NewXZReaderOptions`, `NewXZWriter`;
  - `OpenRARReader`, `NewRARReader`, `RARFileHeader`, `RAROptions`, `RARLink*`, `ErrRAR*`;
  - `OpenSevenZip`, `NewSevenZipReader`, `SevenZipFile`, `SevenZipReader`, `SevenZipReadCloser`, `SevenZipReadError`, `ErrSevenZipUnsupported`;
  - **FAW 5 v1 (`engine/faw5`):** content-defined FastCDC chunks (defaults 64 KiB / 256 KiB / 1 MiB), SHA-256 dedup, per-chunk FE1/Zstandard/store with automatic store fallback, optional AES-256-GCM encryption of chunks and metadata with PBKDF2-HMAC-SHA256 (100000 iterations), manifest, SHA-256 trailer, streaming `Open(name)`, `Verify`, safe `ExtractTo` (symlink/traversal protection), `Pack`/`Open`/`OpenReaderAt` (this package uses Go standard library directly: crypto, os, io, path/filepath; still zero external modules);
  - `Version = "3.0.0"`.
- **Subpackages of the same module:** `engine/archive` (FAWARC01 archive layer + context-aware APIs, `cmd/fawarc`), `engine/av` (library-free CustomAV v2 static antivirus engine: streaming `Scan`/`ScanReader`, `SignatureDB` v1/v2, report v2, PE/ELF/PDF/Office/CFB/MS-OVBA detectors, `ScanFAWARC`/`ScanFAWENG`), `engine/cmd/engine` CLI.

## Usage

From the Fawusk repository root, `Fawusk/go.mod` contains only a local module reference — no external `require`, no `go.sum`:

```go
require engine/v2 v3.0.0
replace engine/v2 => ./engine
```

`main` is the primary branch and carries the engine build (it fully replaced `new-engine` on 26.12.2026). The old library-based branch is archived as `legacy-library` (last library release `alpha0.16-main`).

## Verification

```powershell
# engine module (from Fawusk/engine)
go vet ./...
go test -count=1 ./...

# Fawusk (from Fawusk)
go test -count=1 ./...
```

All external imports are forbidden in engine and Fawusk; `go list -deps ./...` contains only stdlib and engine packages. `lawo/av`/`lawo/archive` naming was renamed mechanically to `engine/av`/`engine/archive`.

## Roadmap

See `ROADMAP.md`. Current milestone: **Engine 2.1.0 / lawo-av/2.1.0 / Fawusk Beta 2**. It adds batch operations, a codec capability registry, archive planning, and a measured pattern matcher optimization. Engine 2.0.1 / Fawusk Beta 1.1 remains documented below as a historical bugfix milestone.

## Fawusk Beta 2 / Engine 2.1.0 (working tree)

- **Measured pattern optimization:** `internal/pattern.Regexp.Match` reuses matcher scratch through a pool. `BenchmarkMatchClass64KiB` improved from 1.050-1.097 ms (65-68 MB/s, 3 allocs/op) to 567-617 us (116-126 MB/s, 0 allocs/op), approximately **1.7-2.0x**. Literal matching also moved from 3 to 0 allocs/op; its timing was too noisy for a reliable speed ratio.
- **Batch facade API:** `VerifyBatch`, `InspectBatch`, and `ScanBatch`, with `BatchOptions`, `BatchProgress`, `BatchItemResult`, and `BatchResult`. Operations support limits, cancellation, per-item errors, partial results, and panic-isolated progress callbacks.
- **Codec registry:** `CodecCapabilities()` returns a mutation-safe snapshot describing encode/decode, streaming, integrity, and version capabilities for the built-in codecs.
- **Archive planning:** `archive.Plan` and `PlanReport` provide a limits-checked preview of entries, files, directories, and total input size before packing.
- **Bug fixes:** archive planning now detects `uint64` total-size overflow before addition; a panic in a user progress callback no longer escapes and aborts a batch. Both fixes have focused regression tests.
- **Base64 status:** the unverified hot-path experiment was fully reverted before integration. Beta 2 contains no new Base64 optimization and makes no Base64 speed claim.
- **Validation status:** the final full vet/test/Linux build, fuzz/soak, FP/EICAR, binary-size comparison, and documentation verification are still pending. This working tree must not be described as release-ready until those capped checks pass.

## E1-3 design (AV v3 / engine 1.0-dev, working tree, no release bump)

- Stdlib inventory of remaining production imports in `av/`, `archive/`,
  `cmd/fawarc/`: `E13_STDLIB_INVENTORY.md`; full plan: `E13_DESIGN.md`.
- Remaining stdlib after E1-2/P2 is base-only: `bytes` (21 files), `strings`
  (19), `fmt` (15), `io` (15), `context` (9), `time` (8), `os` (8),
  `path/filepath` (8), `errors` (5), `flag` (3), `io/fs` (3), `debug/pe` (2),
  `hash` (2), `sync` (2), `math`/`sort`/`strconv`/`unicode/utf16`/`utf8` (1
  each). Codec/format stdlib is fully replaced by
  `internal/{checksum,encode,deflate,json,pattern,zip}`.
- Shim plan: zero-import `internal/{bytex,strx,strconvx,unicodepoint,sortx,
  mathx,pathx,fmtx,errcore,pefmt,hashx,syncx}`, stdlib-backed seams
  `internal/{sys,timex}` (then syscall backends), and boundary ABI-only
  imports (`context`, `io`, `io/fs`, `os`, `time`) that remain in public Go
  APIs for compatibility.

## Unified Engine facade (`engine.Engine`)

- Root package `engine` re-exports the unified facade via type aliases and
  wrappers (`engine/facade.go`, `engine/faweng_api.go`): `Engine` (= `facade.Engine`),
  `Config`, `Kind`, `FormatInfo`, `ErrNotRegularFile`, `Kind*` constants,
  `New`, `Default`, `DetectFormat`; `*Engine` methods: `Scan`, `ScanReader`,
  `ScanArchive`, `ScanFAWARC`, `ScanFAWENG`, `Pack`, `Extract`, `DetectFormat`.
- The FAWENG01 container core moved from root `engine` to
  `engine/internal/faweng` (Options, Level, Writer, Reader, Indexed, BlockInfo,
  EncodeBlock/DecodeBlock, Compress/Decompress, constants/errors); root keeps
  the original public API through aliases/wrappers in `faweng_api.go`.
  `archive`, `av`, `cmd/fawarc` and the facade now import
  `engine/internal/faweng`, so root `engine` -> `engine/facade` ->
  `engine/av|archive` no longer forms an import cycle.
- `engine/facade` still exists and remains directly importable; `engine.Engine`
  is an alias so both spellings are the same type. `ScanArchive`
  auto-dispatches FAWARC01/FAWENG01 by magic and streams other regular files via
  `ScanReader`; `Extract` checks context before open, after validation and after
  extraction. Fawusk's `customav_lawo_adapter.go` uses `engine.Default()`.
- Tests: `engine/facade/facade_test.go` and root `engine/facade_alias_test.go`
  (root aliases, EICAR score 100 via facade, limits, ErrNotRegularFile).

- E1-3b (working tree): zero-stdlib internal/{unicodepoint,strconvx,strx,bytex,sortx,syncx,mathx} with parity/bench tests; production imports reduced from 19 to 11 packages (ytes only for NewReader boundary). Root-promotion checklist for engine/facade -> engine.Engine appended to E13_DESIGN.md (requires moving FAWENG core to internal/faweng first; root engine/*.go untouched by agent-1).

- E1-3b (new-engine, 21.12.2026, no release bump): zero-stdlib internal packages bytex, strx, strconvx, unicodepoint, sortx, syncx, mathx with parity/bench tests; production av/archive/fawarc migrated off strings/bytes(except NewReader)/strconv/unicode/sort/sync/math/hash. Remaining stdlib imports: bytes(NewReader), context, debug/pe, errors, flag, fmt, io, io/fs, os, path/filepath, time (E13_STDLIB_INVENTORY.md). Full engine vet/test green.

## E1-3c status (working tree, no release bump)

- Added internal packages: iox, contextx, timex, sys, pathx, fmtx, clix, errcore, pefmt.
- errcore, pefmt and pathx are zero-stdlib (pefmt uses internal/encode only; pathx is a pure lexical implementation in abs/clean/join/rel/pathx + platform files using sys.Getwd/errcore, with parity tests on Windows and `GOOS=linux` cross-compile check); iox/contextx/timex/sys/fmtx/clix are stdlib-backed ABI seams with parity/unit tests.
- Migrated av/archive/fawarc/facade/compat off all remaining 11 stdlib imports. go list Imports for ./facade ./av ./archive ./cmd/fawarc ./av/internal/compat ./archive/internal/compat shows only engine/... packages (0 direct stdlib imports).
- debug/pe replaced by own pefmt (PE32/PE32+, sections, entry, import libraries/symbols, bounded parsing), verified by pefmt fixture tests and all existing AV PE tests.
- Public ABI preserved via aliases: contextx.Context, timex.Time, sys.FileMode/FileInfo, iox.Reader/Writer/Closer/ReaderAt.
- Full engine go vet ./... = 0; go test -count=1 ./... PASS.
- Follow-up: `internal/iox` split into a minimal stdlib ABI boundary (`iox.go`: aliases/sentinels/NewReader) and zero-stdlib `ReadAll`/`ReadFull`/`LimitReader`/`SectionReader`/`Pipe` implementations (imports only `syncx`/`errcore`; `iox_core_test.go` edge tests); `facade/facade_ready_test.go` covers EICAR, nested FAWARC ScanArchive and concurrent scans.

## Alpha 0.18 / Engine 1.0.1 (working tree)
- AV context prefilter: 2-byte literal pair filter fast path (av_pair_build.go, av_pair_scan.go, parity tests) -> ScanCleanText64MiB ~519 MB/s, Stream ~520 MB/s (was ~383).
- LZMA2 encoder in internal/lzma (enc_range/enc_model/enc_lzma/enc_dist/enc_sym/enc_find/enc_run) + XZ writer now emits real compressed LZMA2 chunks (64 KiB dict prop 0x08, uncompressed fallback); LZMA2 enc ~301 MB/s dec ~651 MB/s, XZ enc ~184 dec ~300 MB/s.
- pefmt: DataDirs []DataDir (8-byte directory entries) + tests. CustomAV v4: PE resource entropy/TLS dir/cert table/section bounds/virtual-only exec + ELF_EXEC_STACK, additive v2 fields; EICAR 100/FP clear 0 PASS.

## Alpha 0.19 / Engine 1.0.2 (working tree)
- AV v4.1 script detectors: POWERSHELL_AMSI_BYPASS (malware 50), CREDENTIAL_ACCESS_LSASS (malware 50), CREDENTIAL_ACCESS_NTDS (malware 50), RANSOMWARE_BEHAVIOR (malware 50), SCRIPT_DOWNLOAD_EXEC (review 35). Files: av_v41_script.go, av_v41_script2.go; tests: v4_1_script_test.go (synthetic positives + benign script/docs FP clear).


## Alpha 0.24 facade API: Inspect / Verify (Engine 1.4.0)
- Inspect(ctx, path) / InspectWithOptions(ctx, path, InspectOptions{MaxEntries, MaxTotalBytes}) returns InspectReport (Path, Size, Format, Files, Dirs, TotalSize, Limits) without extraction; defaults MaxEntries=100000, MaxTotalBytes=1<<40; limits return ErrInspectLimit; non-regular -> ErrNotRegularFile.
- Verify(ctx, path) / VerifyWithOptions(...) validates a FAWARC container integrity without extraction (entries count, total size limits, archive.Verify); non-container -> ErrNotArchiveContainer.
- Regression/FP: CustomAV v6 FP audit on 450 clean local files (System32/Go src/repo sample, excludes dist/.git/dialogue.txt) = 0 findings; FP fixes in PE/context detectors.

## Alpha 0.25 / Engine 1.5.0 (pre-Beta 1 working tree)
- deflate/crc.go: crc32Update delegates to checksum.CRC32IEEEUpdate (slicing-by-16; gzip/zlib path); deflate unit tests PASS; raw flate benchmarks noisy/no clear speedup claimed.
- pre-Beta fuzz campaign 8s each all PASS: FuzzLZMA2 588491, FuzzLZMA1 214976, FuzzNewReader(xz) 237177, FuzzDecodeBlock 623231, FuzzScanAVInput 225773 execs.
- FP audit 450 local clean files: 0 findings; EICAR 100; full engine go vet/test/GOOS=linux build green.

## Alpha 0.26 / Engine 1.6.0 (Pre-Beta 2 working tree)
- E2 cleanup: sys/sys.go no longer imports io/fs; aliases FileMode/FileInfo/DirEntry and ModePerm now come directly from os (ABI identical).
- Deflate crc32Update continues via checksum.CRC32IEEEUpdate slicing-by-16.
- FP audit baseline 450 clean files = 0 findings; EICAR 100; robustness mutation/fuzz tests remain green.

## Alpha 0.27 / Engine 1.6.1 (Pre-Beta 3, bugfix-only working tree)
- Corrupted/accidental testdata deletions restored via git checkout; no code feature changes.
- Edge regression checks: faweng DecodeBlock canonical empty/nonempty validation, sys/pathx parity, CustomAV v6 FP audit 450 clean = 0 findings, EICAR 100.
- Short fuzz GOMAXPROCS=4 -parallel=2 -fuzzminimizetime=1s (10s each): FuzzLZMA2 427,987; FuzzLZMA1 342,371; FuzzNewReader 152,516; FuzzDecodeBlock 340,303; FuzzScanAVInput 229,163 execs — all PASS.

## Fawusk Beta 1 / Engine 2.0.0 - final
- Versions: Engine 2.0.0 / lawo-av/2.0.0 / appVersion beta 1; module path `engine/v2`.
- Pattern leading-byte prefilter (`internal/pattern/lead.go`): `MatchLiteral64KiB` 620.3 -> 348.7 ns/op (115559 -> 205551 MB/s, ~1.78x); `MatchClass64KiB` 536845 -> 255947 ns/op (133.52 -> 280.06 MB/s, ~2.1x); 3 allocs/op.
- CRC-64 ECMA slicing-by-16 (`internal/checksum/crc64.go`): 29,156 -> 21,032-21,067 ns/op (2247.78 -> 3110-3116 MB/s, ~1.38x), 0 allocs.
- MD5 branchless four 16-round loops (`internal/checksum/md5.go`): 166,850 -> 139,198 ns/op (392.78 -> 470.81 MB/s, ~1.20x), 0 allocs.
- Base64 12-bit pair tables (`internal/encode/base64.go`, `base64_table.go`): 71,244 -> 54,775-55,147 ns/op (919.88 -> 1188-1196 MB/s, ~1.3x), 2 allocs.
- Fuzz 30 s each sequential (GOMAXPROCS=2, -parallel=2), 7 targets PASS: LZMA1 142,786 execs, LZMA2 121,492, xz 216,328, DecodeBlock 1,037,204, ScanAVInput 980,159, OpenIndexed 397,050, CompileMatch 1,563,873; no crashes.
- Soak: `go test -count=2 archive/av/zip/zstd/xz/lzma/facade` PASS.
- CustomAV v6: FP audit on 1200 clean local files (System32/GOROOT src/repo) -> 0 findings; EICAR 100 / FP clear 0 PASS.
- Public API: `facade.Engine.Inspect/InspectWithOptions` and `Verify/VerifyWithOptions`; `DecodeBlock(0, data)` canonical-empty fix; CustomAV v6 detectors (wave1 scripts, wave2 PE/ELF/Office).
- Build: `go vet ./...` = 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS; `GOOS=linux go build ./...` = 0; zero-byte `.go` = 0.

## Fawusk Beta 1.1 / Engine 2.0.1 - bug-hunt pass (working tree)
- Versions Engine 2.0.1 / lawo-av/2.0.1, module engine/v2.
- 18 real fixes with regression tests: short-write/error propagation in internal/faweng (ReadAll/Extract/Writer/NewWriter), archive Pack/WriteEntry, internal/zstd Encoder and zstd writer Write-after-Close; nil args/nil ctx validation (faweng Compress/Decompress, deflate reader/writer, xz NewReaderOptions, facade ScanArchive/Extract); parser correctness (RAR3 ext times n=1/2, ZIP DOS invalid-date rejection, PDF CR EOL, CFB truncated stream rejection, strconvx prefix underscore parity); full-read+EOF acceptance in archive ReaderAt and pefmt readExact.
- Fuzz 15s/target sequential GOMAXPROCS=2 -p 1 PASS, no crashes: FuzzLZMA1 367434, FuzzLZMA2 83074, FuzzNewReader(xz) 105453, FuzzDecodeBlock 557855, FuzzScanAVInput 426838, FuzzOpenIndexed 91944, FuzzCompileMatch 720585 execs.
- Build: go vet ./... = 0; go test -p 1 -count=1 -timeout=600s ./... PASS; GOOS=linux go build ./... = 0; zero-byte .go = 0.

## Engine 3.0.0 / FAW 5 v1 (Fawusk Beta 3)

- Versions: Engine 3.0.0 / lawo-av/3.0.0 / faweng API 3.0.0; module engine/v2. Root go.mod and app version are handled by the main Fawusk session.
- New package `engine/v2/faw5`: FAW 5 v1 container with magic `FAWUSK\r\n`, version byte 5; FastCDC chunking (default 64 KiB / 256 KiB / 1 MiB), SHA-256 dedup, per-chunk store/FE1/Zstd, optional AES-256-GCM encryption for chunks and metadata with PBKDF2-HMAC-SHA256 (100000 iterations), SHA-256 trailer, streaming `Open(name)`, `Verify`, and safe `ExtractTo`.
- Verified under 3% CPU hard cap: `go test ./faw5` PASS (roundtrip all codecs, dedup stats, deterministic plain pack, encrypted missing/wrong/corrupt, malformed/fuzz-style mutations, symlink/traversal safety, short writers, path open/close); `FuzzOpenReaderAt` 5s PASS, 158773 execs.
- Engine-wide validation under 3% CPU cap: `go vet ./...` = 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (all packages, including faw5); `GOOS=linux go build ./...` = 0.
- No performance claims for FAW 5 were measured in this round; no changes to FAW 1-4 formats.

## Beta 4 / Engine 3.1.0 (working tree)
- Versions: Engine 3.1.0 / lawo-av/3.1.0 / faweng 3.1.0.
- FAW 5 update without full repack: `faw5.Change` (`ChangeAdd`, `ChangeReplace`, `ChangeDelete`, `ChangeRename`), `UpdateOptions`, `UpdateStats`, `(*faw5.Archive).Update` and `faw5.UpdateFile`; unchanged payload chunks are reused, removed chunks are dropped, new chunks are encoded once, and UpdateFile replaces the archive atomically via a temp file.
- Encrypted FAW 5 archives use a keyed HMAC-SHA256 dedup chunk hash (`flagKeyedDedup`); plain archives keep SHA-256 chunk hashes. Encrypted update re-seals retained chunks with a fresh nonce base.
- Extraction limits: `archive.ExtractLimits{MaxFiles, MaxTotalBytes, MaxEntryBytes, MaxDepth}`, `archive.DefaultExtractLimits()`, `ExtractOptions.Limits`; `faw5.ExtractOptions.Limits` uses the same type and `faw5.ErrLimit`. Limits are enforced before writing entries; `archive.ErrLimit` / `faw5.ErrLimit` wrap limit failures.
- Convert/repack API: `facade.Convert(ctx, src, dst, facade.ConvertOptions{Format, Overwrite, Password, OutputPassword, Limits, Faw5}) (facade.ConvertStats, error)` (also re-exported from the root engine package). Detects FAW 5, FAWARC and ZIP sources, targets `.zip`, `.fawarc` or `.faw5`, enforces extraction limits, preserves modes/mtimes and writes atomically.
- CustomAV v7 evidence: `av.Finding` adds `RuleID` (`rule_id`), `Evidence []string` (`evidence`) and `Snippet` (`snippet`); snippets are sanitized, bounded to 140 bytes, evidence to 8 items x 160 bytes; script/text findings list concrete matched terms, known signatures list the signature id, and every finding carries its rule id.
- Tests added for FAW 5 update/encrypted update, extraction limits, convert, v7 evidence/snippet/JSON and clean corpus.

## Beta 5 / Engine 4.0.0 - FAW 5 recovery and multi-volume

- Versions: Engine 4.0.0 / lawo-av/4.0.0; FAW 5 format version stays 5 (backward compatible with Beta 3-4 archives). Module engine/v2.
- Multi-volume (.faw.001, .faw.002, ...): Options.VolumeSize (default 64 MiB, 256 B..1 TiB); PackVolumes(base, roots, opts) returns Stats and part paths; VolumePaths/VolumeCount/IsVolumePath helpers; Open(path) transparently opens base, .001 or any volume part; Verify/Open(name)/ExtractTo/UpdateFile/RecoverFile and facade.Convert work over volume sets.
- Recovery records: Options.RecoveryPercent 0..5 (0 keeps classic byte-compatible layout); header flag bit 2; appended recovery section with duplicate header(+crypto header), duplicate raw metadata, XOR parity blocks per chunk group (group size 100/percent) and 64-byte footer; optional metadata/header recovery from duplicates. API: RecoveryStats{RepairedChunks, RepairedBytes, ParityBlocksUsed, MetadataRecovered, OutputBytes}, ErrNoRecovery, (*Archive).HasRecovery(), RecoveryPercent(), Recover(dst), RecoverFile(path, opts...). Repairs one damaged chunk per parity group; >1 bad chunk in a group -> ErrCorrupt; RecoverFile is atomic temp+rename and handles single files and multi-volume sets.
- Update: UpdateFile now supports single files and multi-volume sets atomically (path base/.001/any part), preserves source volume size/recovery, with UpdateOptions.VolumeSize override and RecoveryPercent override/toggle; Update API still reuses unchanged chunks. Encrypted archives use keyed HMAC-SHA256 chunk hashes (flagKeyedDedup); recovery parity covers stored (sealed) chunk bytes.
- Convert: facade.Convert supports multi-volume FAW 5 output when ConvertOptions.Faw5.VolumeSize > 0 (dst base or .001; .faw/.faw5/.faw.001 inference), preserves recovery via Faw5.RecoveryPercent/OutputPassword; ConvertStats.OutputPaths lists actual output files and OutputBytes is their total; overwrite swaps volume parts with backup/rollback; source base or .001 accepted.
- Docs/tests: all changes in engine/**; no speed claims for Beta 5 (no new benchmarks). Validation via 3% CPU-limited runs: gofmt clean; package faw5/facade tests PASS including volume/recovery/update/convert regression tests.

## Fawusk Beta 6 / Engine 4.1.0
- Versions: Engine 4.1.0 / lawo-av/4.1.0 / faweng 4.1.0; module engine/v2; existing API preserved.
- Speed 1: Base64 decode 4-table unrolled fast path (internal/encode/base64.go, base64_table.go): 113057 -> 82266 ns/op (579.67 -> 796.63 MB/s, ~1.37x), same 1 alloc/op.
- Speed 2: FAW5 unencrypted store chunk fast path (faw5/read.go loadChunk): stream read 576.69 -> 681.31 MB/s (+18%), 8.58 MB -> 4.29 MB buf/op, 70 -> 51 allocs; Verify 9.27 -> 7.84 ms/op, 69 -> 50 allocs.
- Public types/API: engine.FormatSpec + FormatSpecs(), CodecInfo alias; DetectFormat/KindFAW5 for FAWUSK magic; root Faw5Codec/Faw5Level/Faw5Options/Faw5OpenOptions/Faw5Entry/Faw5Stats/Faw5ExtractOptions/Faw5ExtractLimits/Faw5ChangeKind/Faw5Change/Faw5UpdateOptions/Faw5UpdateStats/Faw5RecoveryStats/Faw5Archive + Faw5Pack/Open/PackVolumes/RecoverFile/Volume* helpers; root FawArchive/FawArchiveEntry/FawArchiveOptions/FawArchiveExtractOptions/FawArchiveExtractLimits/FawArchiveSelector/FawArchivePlan + OpenFawArchive/OpenFawArchiveReaderAt/PackFawArchive/PlanFawArchive/DefaultFawArchiveExtractLimits/ValidateFawArchivePath.
- Tests: gofmt, go vet ./...=0, go test -p 1 -count=1 -timeout=600s ./... PASS, GOOS=linux go build ./...=0 under 3% CPU cap GOMAXPROCS=1. Benchmarks in internal/encode and faw5/bench_test.go.


## Fawusk Beta 7 / Engine 4.2.0
- Versions: Engine 4.2.0 / lawo-av/4.2.0 / faweng 4.2.0; module engine/v2; FAW 5 format version stays 5; existing API preserved.
- Engine weight: crypto/rand in faw5 replaced by internal/sysrand (Windows ProcessPrng with SystemFunction036 fallback, Unix /dev/urandom); HMAC/PBKDF2/SHA256 in faw5 use internal/checksum (parity test against stdlib); internal/faweng sha256 also uses checksum; fmt removed from faw5/zstd/deflate/zip via internal/errfmt; faw5 no longer imports archive (internal/safepath, internal/fslimit type aliases). Probe with full faw5 API (stripped -s -w): 2,525,696 -> 2,359,296 bytes (-166,400, -6.6%).
- New public package engine/v2/zipfast (own internal/zip + internal/deflate, no stdlib archive/zip or compress/flate, no fmt): Open/OpenReaderAt, Reader.Entries/Open/Close, Entry{Name,Modified,Method,Mode,Size,CompressedSize,IsDir}; Create/CreateWithOptions/CreateLevel/CreateFast, Writer.Add/AddMode/Create/CreateMode/Close, MethodStore/MethodDeflate, LevelFastest. Entry.Mode mirrors archive/zip FileHeader.Mode (default 0666 / ModeDir|0777, Unix external attrs incl symlink/device/pipe/socket/setuid/setgid/sticky).
- Speed (3% CPU cap, GOMAXPROCS=1, benchtime=300ms): FAW5 stream read 681.31 -> 728.53-731.97 MB/s (~1.07x), 4.29 MB -> 1.60 MB/op, 51 -> 36 allocs; Verify 7.84 -> 5.95-6.05 ms/op (~1.3x), 50 -> 36 allocs (reusable chunk buffer in entryReader/Verify). Recovery pack 122.62 -> 200.93 MB/s (~1.64x), 6.07 MB -> 3.32 MB/op, 113 -> 69 allocs (parity XOR directly to destination via ReaderAt, no temp parity file/SectionReader).
- Tests: faw5 (incl crypto parity, recovery/volume/update), archive, internal/zip, zipfast, internal/errfmt, internal/sysrand PASS; engine go vet/test and Linux build verified under CPU cap.


## Engine 4.2.1 / Beta 7.1 - bugfix notes
- Fixed ZIP central-directory creator version: entries written with explicit Unix external attributes (zipfast CreateMode/AddMode, internal/zip CreateAttrs) now set version-made-by host Unix, so stdlib archive/zip and other tools read mode/symlink instead of MS-DOS defaults. zipfast Entry.Mode now follows stdlib creator rules (Unix/macOS attrs, FAT/NTFS DOS attrs, trailing-slash dirs). Regression: zipfast/interop_test.go.

## Engine 4.3.0 / Beta 8 - notes
- FAW 5 Pack/Update chunk buffer reuse: Pack and UpdateFile now reuse one chunking buffer per archive instead of allocating ChunkMax (1 MiB default) per file. BenchmarkFaw5PackManyFiles (200x4 KiB files, Store): 62,785,443 -> 15,775,614 ns/op (~3.98x faster), 210,085,923 -> 1,343,287 B/op (~156x less), 2571 -> 2266 allocs/op. Chunk buffer reuse test/bench saved in faw5/bench_test.go; existing faw5 tests PASS.
- No new confirmed engine bugs found in this pass; Beta 7.1 ZIP creator-version fix remains.
- Versions Engine 4.3.0 / lawo-av/4.3.0 / faweng 4.3.0; FAW 5 format version stays 5.


## Engine 4.4.0 / Beta 9 - notes
- Fixed FAW 5 directory round-trip: statToRec now forces size=0 for directories (actual directory st_size is filesystem-dependent, e.g. 4096 on Linux) so parseMetadata accepts archives packed on Linux. Test faw5/dir_size_test.go covers fake dir size=4096, nested/empty dirs, encrypted, volume, recovery and UpdateFile; facade/beta9_dir_test.go covers Convert.
- RAR3 DOS MTime now parsed in UTC (was time.Local: same archive gave different Unix time on different host timezones, +9h failure on UTC hosts). Test internal/rar/timezone_test.go; TestRAR3Subdirs expected constants updated to UTC wall time.
- Added pinned FAW 5 v5 golden fixtures faw5/testdata/golden_plain.faw5 (602 B, sha256 965baa6f557b92286c793f864821349b3fe346434129d4d0297141a41b82af44) and golden_encrypted.faw5 (1455 B, sha256 d7d6b8c8e82e7f6222bbfeb9ee3e88d3f4d1c31fd17a80cc271d2ef39e5fbe2d, encrypted + recovery). Test faw5/golden_test.go opens/verifies/reads/extracts both, checks dirs size=0, wrong/missing password errors, recovery flags.
- Versions Engine 4.4.0 / lawo-av/4.4.0 / faweng 4.4.0; FAW 5 format version stays 5.


## Freeze: Engine 4.4.0 / FAW 5 v5 (Beta 10)
- **Status: FROZEN.** Engine version remains 4.4.0 / lawo-av/4.4.0 / faweng 4.4.0; FAW 5 header version remains 5. No format or public API changes in Beta 10.
- **FAW 5 v5 read matrix (frozen generation):**
  - Beta 3 (Engine 3.0.0): v5 plain + AES-256-GCM metadata/chunks, SHA-256 dedup hash - readable (no new header flag required).
  - Beta 4 (Engine 3.1.0): adds flagKeyedDedup=1<<1 for encrypted archives - readable (keyed HMAC dedup when flag set, plain SHA-256 otherwise).
  - Beta 5 (Engine 4.0.0): adds flagRecovery=1<<2 and multi-volume suffix .faw.001... - readable (recovery/volumes; single-file v5 still readable).
  - Beta 6, Beta 7, Beta 7.1 (Engine 4.1.0-4.2.1): same v5 - readable.
  - Beta 8, Beta 8.1 (Engine 4.3.0): same v5 - readable; directory entries force size=0 on pack (filesystem st_size independent).
  - Beta 9 (Engine 4.4.0): same v5 - readable; RAR3 DOS times parsed UTC, zipfast Unix creator version fix (ZIP only).
- **Pinned golden fixtures:** faw5/testdata/golden_plain.faw5 (602 B, sha256 965baa6f557b92286c793f864821349b3fe346434129d4d0297141a41b82af44) and faw5/testdata/golden_encrypted.faw5 (1455 B, sha256 d7d6b8c8e82e7f6222bbfeb9ee3e88d3f4d1c31fd17a80cc271d2ef39e5fbe2d, encrypted + recovery). faw5/golden_test.go opens/verifies/reads/extracts both and pins wrong/missing-password errors and recovery flags.
- Any future FAW 5 change requires a new format version and new golden fixtures; v5 is closed for 1.0/RC.


## v1 preparation - encrypted foreign ZIP read (additive, freeze format unchanged)
- internal/zip: parsing WinZip AES extra 0x9901, read-only decryption of traditional ZipCrypto and WinZip AES-128/192/256 (PBKDF2-HMAC-SHA1 1000, AES-CTR little-endian, HMAC-SHA1-10, password verifier); new File.OpenPassword(password). File.Open() still returns ErrEncrypted for encrypted entries. ErrPassword added.
- zipfast: additive OpenWithPassword(path,password), OpenReaderAtPassword, Reader.OpenPassword(name,password), Entry.Encrypted, ErrPassword; existing API unchanged.
- Tests: internal/zip crypto_read_test.go + zipenc_test.go (ZipCrypto, AES-128/192/256, wrong/missing password, binary payloads). 7z/RAR encrypted read not yet implemented.


## Engine 4.5.0 / v1.2 notes
- Engine/lawo-av/faweng version 4.5.0; FAW 5 format version stays 5.
- Read-only encrypted foreign archives: ZIP ZipCrypto + WinZip AES-128/192/256 (engine/internal/zip, zipfast additive password API, CLI/Web UI/preview); RAR5 AES payload + encrypted headers (rar.Options.Password, CRC32 MAC, PswCheck, per-header IV); 7z AES data + encrypted headers (7zAES coder, SHA-256 KDF, sevenzip.Options.Password). Tests on real fixtures: rar5_aes.rar, rar5_aes_headers.rar, 7z_aes.7z, 7z_aes_headers.7z, ZIP fixtures.
- CustomAV v8 waves 1-6: script/PE detectors DEFENDER_TAMPER, UAC_BYPASS_CHAIN, TELEGRAM_BOT_EXFIL, BROWSER_MULTI_STEAL, CLIPBOARD_KEYLOG_CHAIN, REVERSE_SHELL_CHAIN, CRYPTOMINER_MARKER, SSH_KEY_STEAL_OR_PERSIST, LINUX_PERSIST_DOWNLOAD, PE_KEYLOGGER_CHAIN, PE_CREDENTIAL_DUMP; env-gated corpus/evidence tests (FAW_V8_CORPUS=1), FP audit 1200 clean files = 0, EICAR 100.
- Leak/soak tests: faw5/mem_stress_test.go, av/mem_stress_test.go (FAW_MEM_STRESS=1); no confirmed leak fixes yet.
- Engine 4.4.0 freeze spec v5 remains unchanged (additive read APIs only).

## Engine 4.6.0 — faster archive open/preview
- Faw5.Open now reads raw metadata and SHA-256 trailer in one ReadAt (combined tail buffer): BenchmarkFaw5OpenPreview adds 30->29 allocs/op and removes one syscall; timing is noisy under 3% cap (no stable speed claim). Benchmark command: go test -run '^$' -bench BenchmarkFaw5OpenPreview -benchmem ./faw5.
- Versions Engine 4.6.0 / lawo-av/4.6.0 / faweng 4.6.0; FAW 5 v5 and public API unchanged.

