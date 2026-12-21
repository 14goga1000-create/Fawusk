# Lawo 0.3.0 - shared library for Fawusk and CustomAV

**Status:** internal zero-dependency foundation library for Fawusk (archiver) and CustomAV (antivirus). Version **0.3.0**, declared v0.3 scope completed in the working tree (own modules + `lawo/av` + integration phase 1 thin adapter; no release made yet). Module `lawo` (`go.mod`: only `module lawo` + `go 1.25`, **no `require`**, Go standard library only).

**Formation / migration:** Lawo was created by dissolving `faw-engine` 0.2 and moving its entire tree here: the root package is now `lawo` (was `fawengine`), `cmd/lawo` (was `cmd/fawengine`), `archive/` (FAWARC01) and `cmd/fawarc`, tests, golden fixtures and docs. The old `faw-engine/` directory no longer exists. Nothing is integrated into the Fawusk 0.14 release tree yet and **no release was made** for Lawo; it is tested locally only.

**v0.3 scope:** 100% of our own modules + AV engine + Fawusk/CustomAV integration (agreed with the user); from-scratch compatibility decoders for Zstd/XZ/7z/RAR are staged for 0.4+ and tracked in `ROADMAP.md`. The module remains 100% stdlib-only.

**Shared-library plan:** Lawo will be the common base for both our products, so we stay independent of third-party libraries:
- `lawo` root: own codec/container core (FE1, FAWENG01).
- `lawo/archive`: own archive/filesystem layer (FAWARC01).
- `lawo/av`: own library-free antivirus engine (CustomAV v2) — iterations A/B/C complete: `Engine`/`Scan`/`ScanReader`/`InputReader`, `SignatureDB` v1/v2, report v2 JSON compatible with Fawusk, streaming core, stage obfuscation, PE/ELF, PDF ObjStm/XFA, Office CFB/MS-OVBA, `ScanFAWARC`/`ScanFAWENG` via `lawo/archive`, fixtures, ctx/limits/parallel/corrupt tests, benchmark (64 MiB clean text ~226–243 MB/s, ~17.8 MB/op, 32 allocs/op); version `lawo-av/0.3.0`; zero external libraries.
- Fawusk and CustomAV will later import Lawo; we extend Lawo with whatever shared pieces are needed (codecs, archive readers, scanning primitives, etc.). No Fawusk integration is done in this step.

## What is inside Lawo 0.2.0

- **FE1 block codec (`codec.go`, `codec_encode.go`, `range.go`)** - own LZ77 + adaptive binary range coder: 1 MiB window, min match 4, max match 273, 18-bit hash chains; levels fast=8 / balanced=32 / best=96 chains; 11-bit probabilities, context bit-tree literals (16 contexts by previous byte high nibble), adaptive length/distance-slot trees, direct distance low bits; independent deterministic blocks; bounds-checked decoder returning `ErrCorrupt`. Pooled encoder scratch and fixed-size models keep allocations low.
- **FAWENG01 container (`container.go`, `writer.go`, `reader.go`, `indexed.go`)** - 32 B header (CRC32), independent blocks (default 1 MiB, configurable 1 B..16 MiB), 13 B frame headers, sentinel, 24 B index entries, 84 B footer (raw SHA-256, index/footer CRC32, counts/totals). Streaming `Compress`/`Decompress`; pooled parallel writer with deterministic output for any worker count; sequential `Reader` reuses payload/work buffers and FE1 models; high-entropy blocks (>=7.95 bits/byte sampled) stored raw; `OpenIndexed(io.ReaderAt, size)` provides verified random access: `Blocks`, `ReadBlock`, `Extract`, `ReadAll`, `ReadAllParallel(w, workers)`, `Verify`, `VerifyParallel(workers)`. `ErrCorrupt`/`ErrOutOfRange` for corruption and bounds.
- **FAWARC01 v1 archive layer (`archive/`, `cmd/fawarc`)** - own multi-file/directory format on top of FAWENG01: 32 B header + CRC, payload is a full FAWENG01 container, canonical sorted entry index (path, size, DataOffset, mtime, mode, SHA-256, dir flag), 56 B footer with index/footer CRC32 and totals; payload read via `io.SectionReader` + `OpenIndexed` (selective extract does not unpack the whole archive). API: `Pack(w, roots, Options)`, `Open`, `OpenReaderAt`, `Archive.Close/Entries/Entry/WriteEntry/Verify/ExtractTo`, `Selector{Names,Prefixes,Dirs}`, `ExtractOptions{Selector,Overwrite}`, `ValidatePath`, limits `MaxEntries/MaxTotalSize/MaxFileSize/MaxPathLen`. Deterministic byte-identical repack; `Pack` validates engine options before writing anything; `ValidatePath` rejects absolute/`..`/backslash/colon/NUL/control/empty/`.`/trailing spaces-dots and Windows reserved device names including `CONIN$`/`CONOUT$`, superscript-digit variants and `CON .txt`; extraction rejects symlink components, no overwrite without `Overwrite`, preserves mode/mtime, creates empty files/dirs; CRC/SHA/truncation/header-index-footer-payload corruption detected; CLI `fawarc pack [-level|-block-size|-workers] <archive> <path>...`, `unpack [-overwrite]`, `extract [-overwrite] [-name|-prefix|-dir]`, `list`, `verify`, `version`; atomic temp+rename output; docs in `archive/README.md`.
- **Context-aware core APIs (0.3):** additive `OpenIndexedContext`, `ReadBlockContext`, `ExtractContext`, `VerifyContext`, `ReadAllContext`, `ReadAllParallelContext`, `VerifyParallelContext`; existing signatures unchanged; cancellation checks in validation/read/extract/verify/parallel decode and tests for pre-cancelled and mid-read cancellation.
- **CLI `cmd/lawo`** - `version`, `compress [-level fast|balanced|best] [-block N] [-workers N] <in> <out>`, `decompress [-workers N] <in> <out>` (parallel indexed path for regular files), `list <archive>`, `verify <archive>`.

## Fawusk/CustomAV integration (phase 1)

Fawusk working tree now requires `lawo v0.3.0` with local `replace lawo => ../lawo`; `customav_lawo_adapter.go` imports `lawo`, `lawo/av`, `lawo/archive`, wires `avResult.LawoVersion = "0.3.0/0.3.0"` in `newAVRun`, and exposes tested `av.Scan` (EICAR → score 100/`TEST SIGNATURE DETECTED`) and `ScanFAWARC` (FAWARC01 archive → score 100) paths. `TestLawoAdapterPath` passes; Fawusk `fawusk.verify(full, linuxBuild)` PASS (~11 s tests, Linux build), `fawusk.fpCheck` PASS (200 files, FP clear/score 0/full 200/200, EICAR 100). The default CustomAV production scan still uses the existing legacy engine: full switch to `lawo/av` is the next opt-in/parity stage (documented in `ROADMAP.md`), as is packaging/vendoring lawo for future Fawusk releases instead of the workspace-relative replace. No Fawusk release was made with this WIP integration (Fawusk version remains 0.14).

## Compatibility

FAWENG01 v1 format and 0.1 archives remain readable; the 0.2 encoder reproduces the exact 0.1 bitstream for identical options (`testdata/v01_golden.feng` + `TestV01GoldenCompatibility` in the Lawo 0.2 migration). All public 0.1/0.2 APIs remain available under package `lawo`; new APIs are additive.

## Build, test, benchmark

```sh
cd lawo
go test -count=1 ./...
go vet ./...
go test -run TestNothing -bench . -benchmem -benchtime=300ms .
LAWO_METRICS=1 go test -run 'TestEngineMetrics|TestParallelReadMetrics' -v .
go test -count=1 -run=^$ -fuzz=^FuzzDecodeBlock$ -fuzztime=5s -parallel=1 .
go test -count=1 -run=^$ -fuzz=^FuzzOpenIndexed$ -fuzztime=5s -parallel=1 .
go run ./cmd/lawo version
go run ./cmd/fawarc version
go test -count=1 ./av
go test -run TestNothing -bench BenchmarkScanCleanText64MiB -benchmem -benchtime=1x ./av
```

Tests cover roundtrip boundaries/levels, parallel encode/decode determinism and writer errors, chunked I/O, multi-block indexed access/extract/file-backed open, archive roundtrip/determinism/metadata/SHA/empty files+dirs/multi-block/selective/overwrite/path traversal+reserved names/symlink/limits/truncation+flip corruption/invalid options/CLI, 0.1 golden compatibility + exact bitstream re-encode, codec corruption/truncation/flip no-panic and `FuzzDecodeBlock`/`FuzzOpenIndexed`. `go list -deps ./...` contains stdlib only.

## Local 0.2/0.3 core measurements (synthetic, Go 1.27.5, shared Windows host)

| Benchmark | 0.1 | 0.2 | Change |
|---|---|---|---|
| `BenchmarkEncodeFE1` (1 MiB text) | 220 MB/s, 5.27 MB/op, 33 allocs | **426 MB/s, 48.8 KB/op, 12 allocs** | ~1.94x faster, ~-99% bytes |
| `BenchmarkDecodeFE1` (1 MiB text) | 414 MB/s, 1.058 MB/op, 20 allocs | **811 MB/s, 1.049 MB/op, 1 alloc** | ~1.96x faster, 1 alloc |
| `BenchmarkCompressContainer` (4 MiB text, 1 MiB blocks, 4 workers) | 237 MB/s, 25.5 MB/op, 174 allocs | **637 MB/s, 8.94 MB/op, 93 allocs** | ~2.69x faster, ~-65% bytes |
| `BenchmarkDecompressContainer` (sequential stream) | 221 MB/s, 4.52 MB/op, 99 allocs | **648 MB/s, 1.33 MB/op, 16 allocs** | ~2.93x faster, ~-70% bytes |
| Parallel indexed decode (16 MiB text, 1 MiB blocks) | - | **579 MB/s (1) -> 984 MB/s (4) -> 1079 MB/s (8)** | ~1.7-1.9x over 1 worker |
| Parallel indexed decode (16 MiB raw/random) | - | 1134 MB/s (1) -> **1485 MB/s (4)** | ~1.3x; raw path |
| `lawo/av` `BenchmarkScanCleanText64MiB` (iteration B/C) | - | **~0.276–0.297 s/op, ~226–243 MB/s, ~17.8 MB/op, 32 allocs/op** (vs A ~306 MB/op, 1.72M allocs) | pooled sample/read buffers; +13–19% speed, huge allocation drop |

One-shot 16 MiB container metrics (1 MiB blocks, 4 compress workers): repetitive text ratio 0.36 %, compress 451 MB/s, sequential decompress 488 MB/s (parallel above); random data stored raw (100 %), compress 785 MB/s, sequential decompress 1178 MB/s. Text benchmark input is highly repetitive by construction; local synthetic smoke numbers only, not a comparison against zstd/xz/7z or a production benchmark. Direct `EncodeBlock` on random bytes is intentionally slow in this prototype; the container bypasses it with the entropy precheck.

## Known limitations / roadmap

- Formats `FE1`/`FAWENG01`/`FAWARC01` remain experimental; Fawusk/CustomAV integration is phase 1 thin adapter (legacy CustomAV engine still default; full switch next); no release of Lawo 0.3.0 or Fawusk release made yet.
- From-scratch compatibility decoders for existing formats (Zstd/XZ/7z/RAR) are future Lawo work (0.4+ roadmap); 0.3 does not yet remove third-party dependencies from Fawusk itself. `lawo/av` library-free antivirus engine is in place (iterations A/B/C complete).
- Parallel decode uses batch parallelism (in-order writes, bounded `workers x blockSize` memory); sequential streaming `Reader` is single-threaded. Compression ratio tuning (lazy matching/larger windows/new FE2) is future work.
- Fuzz targets cover `DecodeBlock` and `OpenIndexed`; deeper container corruption fuzzing can be expanded later.
