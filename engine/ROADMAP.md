# Engine 3.0.0 Roadmap

## Current milestone: Engine 3.0.0 / lawo-av/3.0.0 (Fawusk Beta 3, FAW 5 v1)

- [x] FAW 5 v1 container package `engine/v2/faw5`: FastCDC chunking, SHA-256 dedup, FE1/zstd/store codecs, optional AES-256-GCM + PBKDF2-HMAC-SHA256 encryption, manifest/trailer, streaming `Open`, `Verify`, safe `ExtractTo`.
- [x] `faw5` tests PASS under 3% CPU cap: roundtrip for all codecs, dedup, deterministic plain pack, encryption (missing/wrong/corrupt), malformed input/fuzz-style mutations, symlink/traversal protection, short-writer errors, path open/close; `FuzzOpenReaderAt` 5s PASS (158,773 execs).
- [x] Final engine-wide validation PASS under 3% CPU cap: `go vet ./...` = 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (including `engine/v2/faw5`); `GOOS=linux go build ./...` = 0.
- Host integration, CLI/UI, release notes and release build are handled outside `engine/**` by the main Fawusk session.

## Historical milestone: Engine 2.1.0 / lawo-av/2.1.0 (Fawusk Beta 2)

- [x] Pattern matcher scratch pooling: measured `MatchClass64KiB` improvement from 1.050-1.097 ms / 65-68 MB/s / 3 allocs to 567-617 us / 116-126 MB/s / 0 allocs, approximately **1.7-2.0x**.
- [x] Batch facade API: `VerifyBatch`, `InspectBatch`, `ScanBatch`, batch options/progress/item/result types, limits, cancellation, partial results, and panic-isolated progress callbacks.
- [x] Mutation-safe `CodecCapabilities()` registry for built-in codec metadata.
- [x] Limits-checked `archive.Plan` / `PlanReport` preflight API.
- [x] Fix archive-plan `uint64` total-size overflow and add boundary/wrap regression tests.
- [x] Fix progress callback panic escaping a batch and add a regression test.
- [x] Revert the unverified Base64 hot-path experiment before Beta 2. No new Base64 optimization or speed claim is included.
- [ ] Final capped gofmt/vet/tests/Linux build, fuzz/soak, FP/EICAR, and binary-size comparison.

## Historical milestone: Engine 2.0.1 (Fawusk Beta 1.1 - bugfix release)

Engine 2.0.1 / lawo-av/2.0.1 shipped the Beta 1.1 bug-hunt fixes and remains the compatibility baseline documented in the release history below.

Two branches are maintained:

- **`main`** — library-based Fawusk Alpha 0.15 (CustomAV v2 iteration 3; external decoder libraries kept, no engine work).
- **`new-engine`** (public/open) — own engine, **zero third-party libraries/modules**.

Delivered in 0.4.0 (working tree):

- [x] Engine moved into `Fawusk/engine/` (`module engine`), Fawusk depends on it via local `replace engine => ./engine`; `Fawusk/go.mod` has no external `require` and `go.sum` is removed.
- [x] Own Zstandard decoder + encoder (`engine/internal/zstd`), cross-validated against real zstd frames; 64 MiB clean text benchmark decoder ~226–243 MB/s in AV path; codec tests ~90% coverage.
- [x] Own LZMA1/LZMA2 + BCJ/Delta + XZ reader and XZ writer (`engine/internal/lzma`, `engine/internal/xz`), golden `.xz` fixtures from liblzma decode byte-exact.
- [x] Own 7z reader (`engine/internal/sevenzip`): Copy, LZMA, LZMA2, BCJ x86, BCJ2, Delta, Deflate, BZip2, Zstd; AES detected as encrypted; PPMd/Brotli/LZ4/unknown coders return explicit `unsupported`; multi-volume `.7z.001`.
- [x] Own RAR decoder (`engine/internal/rar`): RAR 1.5–4.x, RAR 5.x, stored/LZ, solid, multi-volume, Unicode names, links/encryption detection, CRC checks (49 tests; raw archive fixtures stored base64-encoded in testdata and decoded at test time so the source tree stays FP-clean).
- [x] Public root facades (`zstd_engine.go`, `xz_engine.go`, `rar_engine.go`, `sevenzip_engine.go`) so Fawusk imports only `engine` (+ existing `engine/av`/`engine/archive`).
- [x] Fawusk alpha 0.15 version bump and docs; all Fawusk tests green, FP/EICAR checks pass, `go list -deps` shows zero external modules.
- [x] `engine/av` and `engine/archive` remain stdlib-only and unchanged in public API (PackageVersion unchanged at 0.3.0; next functional iteration bumps it).

## Engine 1.0.0 (Fawusk Alpha 0.16, branch new-engine)

- [x] AV stability/perf (agent-1): context scanner folds lowercase inline and skips copying lines without AC candidates; PDF single-pass `/ObjStm`/`/FlateDecode` recognition without 16 MiB lower copy. `BenchmarkScanCleanText64MiB`: ~0.227–0.236 s/op (~285–296 MB/s, 17.8 MB/op, 30 allocs/op), up from ~0.278 s / ~241 MB/s / 32 allocs in 0.3.0. Versions: `engine/av` PackageVersion 1.0.0, `engine-av/1.0.0`.
- [x] Closed holes: `Reader` returning `(0, nil)` no longer hangs scans (`io.ErrNoProgress`); exact short-read checks in archive ReaderAt (`readAtFull`); PDF/CFB/OOXML/PE/ELF mutation tests (120 mutations, no panics/hangs), `FuzzScanAVInput` (2s: ~108.7k execs), mid-stream cancel, parallel/pooled scans, archive mutation/truncate/ctx-cancel/symlink-destination tests.
- [x] Engine root version 1.0.0; Fawusk Alpha 0.16 adds the update checker on both branches (`alpha-0.16` new-engine, `alpha-0.16-main` main/library). Tests: engine `go vet ./...` and `go test -count=1 ./...` PASS.

## Next (after 0.4.0 baseline)

1. **Engine upgrades:** own LZMA encoder, stronger Zstd encoder (Huffman literals/custom FSE), RAR/7z coverage expansion (PPMd/Brotli/LZ4), richer benchmarks/profiles/fuzzing, parallel extraction, ratio/speed tuning; new FAW FE2 version built on the engine core.
2. **Media codecs on the shared entropy core:** reuse FSE/Huffman/range coder/LZ/filter primitives for own image/audio/video coding; own container/demux/mux, intra/inter prediction, motion compensation, transforms, rate control — staged and benchmarked as separate codec modules inside `engine/internal/...` with a public `engine` facade.
3. **engine v1.0 — stdlib-free and unified API:** isolate stdlib behind private shims (`internal/sys`, `internal/encode`, `internal/hash`, `internal/defscr`, `internal/pattern`) with parallel parity/fuzz tests, replace encoding/JSON/base64/hex/binary/UTF-8/path/time, SHA-256/CRC32, DEFLATE/zlib/ZIP reader, regex/rule matcher, IO/fs/CLI primitives; collapse public consumption to a unified `engine.Engine` facade while keeping existing typed packages as compatibility wrappers. Rough estimate (agent-1): ~2–3+ months for archive+av after codecs; v1.0 is a direction, not a fixed date. Fawusk itself stays in alpha until the user decides to open beta.

## Notes

- Lawo remains the engine's working name in some internal strings/versions (`lawo-av/0.3.0`, `LAWO_METRICS`, error prefixes) until the next cleanup iteration; module, folder, and imports are `engine`.
- Every new codec must include: conformance fixtures, corrupt/truncated/fuzz tests, memory/time bounds, explicit typed errors outside the supported matrix, and zero external imports.

## E1-3: stdlib-free plan + unified facade (working tree `new-engine`)

- Goal: move the remaining base stdlib imports in `av/archive/fawarc` to
  zero-import internal packages (inventory: `E13_STDLIB_INVENTORY.md`, plan:
  `E13_DESIGN.md`), keeping report v2 / FAWARC01 / FAWENG01 / CLI
  compatibility and FP `clear` score 0 / EICAR 100.
- Phases: (b) `bytex/strx/strconvx/unicodepoint/sortx/syncx`, (c)
  `errcore/fmtx`, (d) `pathx/sys`, (e) `timex/mathx/hashx/pefmt`, (f)
  `clix` + optional build-tagged syscall backend. Boundary ABI packages
  (`context`, `io`, `io/fs`, `os`, `time` types) stay in public APIs pending
  a v2 API decision.
- Facade: implemented `engine/facade` (`Engine{Scan, ScanReader, ScanArchive,
  ScanFAWARC, ScanFAWENG, Pack, Extract, DetectFormat}`) over typed
  `av`/`archive`; package placement avoids the root `engine <-> av/archive`
  cycle. Next: optionally switch Fawusk adapter to `engine/facade` and
  continue E1-3b shims, then rerun AV benchmarks after SHA-256 optimization.

- E1-3b done in new-engine: bytex/strx/strconvx/unicodepoint/sortx/syncx/mathx zero stdlib imports, av/archive/fawarc migrated (bytes left only at NewReader sites); remaining inventory in E13_STDLIB_INVENTORY.md; next batch errors/fmt/pathx/sys/timex/clix/pefmt + boundary seams; facade root promotion plan in E13_DESIGN.md.

- E1-3b (new-engine, 21.12.2026, no release bump): zero-stdlib internal packages bytex, strx, strconvx, unicodepoint, sortx, syncx, mathx with parity/bench tests; production av/archive/fawarc migrated off strings/bytes(except NewReader)/strconv/unicode/sort/sync/math/hash. Remaining stdlib imports: bytes(NewReader), context, debug/pe, errors, flag, fmt, io, io/fs, os, path/filepath, time (E13_STDLIB_INVENTORY.md). Full engine vet/test green.

## E1-3c status (working tree, no release bump)

- Added internal packages: iox, contextx, timex, sys, pathx, fmtx, clix, errcore, pefmt.
- errcore and pefmt are zero-stdlib (pefmt uses internal/encode only); iox/contextx/timex/sys/pathx/fmtx/clix are stdlib-backed ABI seams with parity/unit tests.
- Migrated av/archive/fawarc/facade/compat off all remaining 11 stdlib imports. go list Imports for ./facade ./av ./archive ./cmd/fawarc ./av/internal/compat ./archive/internal/compat shows only engine/... packages (0 direct stdlib imports).
- debug/pe replaced by own pefmt (PE32/PE32+, sections, entry, import libraries/symbols, bounded parsing), verified by pefmt fixture tests and all existing AV PE tests.
- Public ABI preserved via aliases: contextx.Context, timex.Time, sys.FileMode/FileInfo, iox.Reader/Writer/Closer/ReaderAt.
- Full engine go vet ./... = 0; go test -count=1 ./... PASS.

## Facade promotion + zero-stdlib pathx (26.12.2026, `new-engine`, no release bump)

- FAWENG01 container core moved to `engine/internal/faweng`; root `engine` now re-exports the container API (`faweng_api.go`) and the unified facade (`facade.go`: `Engine = facade.Engine`, `Config`, `Kind`, `FormatInfo`, `New`, `Default`, `DetectFormat`, `ErrNotRegularFile`, `Kind*`).
- `archive`, `av`, `cmd/fawarc`, `facade` import `engine/internal/faweng`; root `engine` -> `engine/facade` import cycle removed (`go list -deps ./av ./archive ./facade ./cmd/fawarc` contains no root `engine`).
- Fawusk `customav_lawo_adapter.go` switched to `engine.Default()` (`Scan`, `ScanFAWARC`).
- `context_api_test.go` updated for aliasing (mid-read cancel uses public `OpenIndexed(cancelReadAt)` instead of unexported field); root `facade_alias_test.go` added.
- `internal/pathx` rewritten zero-stdlib (`abs.go`, `clean.go`, `join.go`, `rel.go`, `pathx.go`, platform files) with parity tests against `path/filepath`.
- Verification: `go vet ./...` 0; `go test -count=1 ./...` PASS for engine (all packages) and Fawusk; `GOOS=linux` and Windows Fawusk builds OK.
- AV v3 final perf (26.12.2026, working tree): context-stream AC switched to dense DFA tables (dense + fold) with precomputed output mask and no lowercase copy on clean lines; `BenchmarkScanCleanText64MiB` ~380–389 MB/s (~0.172–0.176 s/op, 21–25 allocs/op), `BenchmarkScanStreamCleanText64MiB` ~358–371 MB/s (21 allocs/op); `FuzzScanAVInput` 8s 1 070 110 execs PASS; EICAR/clear, V3 FP/streaming/limits tests PASS; full `go vet ./...` 0 and `go test -count=1 ./...` PASS.
- `internal/iox`: zero-stdlib core (`readall.go`/`section.go`/`pipe*.go`, only syncx/errcore) behind minimal stdlib ABI boundary `iox.go`; parity + edge tests (partial reads, SectionReader Seek/ReadAt, pipe Close/CloseWithError). `facade/facade_ready_test.go`: EICAR, nested FAWARC ScanArchive, 16 concurrent scans PASS.

## Release (26.12.2026, agent-2)

- Fawusk Alpha 0.17 mega update shipped from `new-engine`: Engine 1.0.0 (own codecs, zero direct stdlib imports in production `av/archive/fawarc/facade`, root `engine.Engine` facade, FAWENG core in `internal/faweng`), CustomAV v3 (~372-378 MB/s clean 64 MiB, EICAR 100, FP score 0), Windows/Linux UI polish.
- Verification: `go vet ./...` 0, `go test -count=1 ./...` PASS, `GOOS=linux go build ./...` OK; Fawusk `fawusk.verify(full, linuxBuild)` PASS; `fawusk.fpCheck` on `dist/Fawusk-alpha-0.17.exe`: 696/696 non-clean 0, score 0, EICAR 100.
- Follow-up: E2 real zero-stdlib backends for boundary seams (`iox/contextx/timex/sys/fmtx/clix`) with public ABI aliases preserved.

## Alpha 0.18 / Engine 1.0.1 (working tree)
- AV context prefilter pair fast path (~519 MB/s Scan/Stream); CustomAV v4 PE detectors: PE_RESOURCE_HIGH_ENTROPY, PE_TLS_DIRECTORY, PE_CERTIFICATE_TABLE_INVALID, PE_SECTION_OUT_OF_BOUNDS, PE_VIRTUAL_ONLY_EXEC_SECTION; ELF_EXEC_STACK; additive report v2.
- Real LZMA2 encoder (internal/lzma enc_*.go) + XZ writer compressed LZMA2 chunks (64 KiB dict prop 0x08, uncompressed fallback). Benchmarks: LZMA2 encode 301 MB/s / decode 651 MB/s; XZ encode 184 MB/s / decode 300 MB/s.
- pefmt exposes DataDirs (8-byte entries, count clamped 16). EICAR 100, clean FP score 0, full engine vet/test/linux build PASS.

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


## Engine 4.5.0 / v1.2 notes
- Engine/lawo-av/faweng version 4.5.0; FAW 5 format version stays 5.
- Read-only encrypted foreign archives: ZIP ZipCrypto + WinZip AES-128/192/256 (engine/internal/zip, zipfast additive password API, CLI/Web UI/preview); RAR5 AES payload + encrypted headers (rar.Options.Password, CRC32 MAC, PswCheck, per-header IV); 7z AES data + encrypted headers (7zAES coder, SHA-256 KDF, sevenzip.Options.Password). Tests on real fixtures: rar5_aes.rar, rar5_aes_headers.rar, 7z_aes.7z, 7z_aes_headers.7z, ZIP fixtures.
- CustomAV v8 waves 1-6: script/PE detectors DEFENDER_TAMPER, UAC_BYPASS_CHAIN, TELEGRAM_BOT_EXFIL, BROWSER_MULTI_STEAL, CLIPBOARD_KEYLOG_CHAIN, REVERSE_SHELL_CHAIN, CRYPTOMINER_MARKER, SSH_KEY_STEAL_OR_PERSIST, LINUX_PERSIST_DOWNLOAD, PE_KEYLOGGER_CHAIN, PE_CREDENTIAL_DUMP; env-gated corpus/evidence tests (FAW_V8_CORPUS=1), FP audit 1200 clean files = 0, EICAR 100.
- Leak/soak tests: faw5/mem_stress_test.go, av/mem_stress_test.go (FAW_MEM_STRESS=1); no confirmed leak fixes yet.
- Engine 4.4.0 freeze spec v5 remains unchanged (additive read APIs only).

## Engine 4.6.0 — faster archive open/preview
- Faw5.Open now reads raw metadata and SHA-256 trailer in one ReadAt (combined tail buffer): BenchmarkFaw5OpenPreview adds 30->29 allocs/op and removes one syscall; timing is noisy under 3% cap (no stable speed claim). Benchmark command: go test -run '^$' -bench BenchmarkFaw5OpenPreview -benchmem ./faw5.
- Versions Engine 4.6.0 / lawo-av/4.6.0 / faweng 4.6.0; FAW 5 v5 and public API unchanged.

