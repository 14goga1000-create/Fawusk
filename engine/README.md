# Engine 0.4.0 — own zero-dependency engine for Fawusk and CustomAV

This directory is the **engine/** module (`module engine`, Go 1.25 directive) used by Fawusk on the `new-engine` branch. It is a single self-contained Go engine: **no external modules, no third-party libraries, no downloads**. The only build-time dependencies are the Go toolchain and its standard library (stdlib removal is the target for engine v1.0).

## What is inside

- **Own formats and core codec:** FAW (FE1 blocks) and FAWENG01 indexed container, plus the framework for FE2/tuning; public APIs in the root package `engine` (formerly `lawo`).
- **Own compatibility codecs (private implementation packages under `engine/internal/...`):**
  - `internal/zstd` — Zstandard RFC 8878 decoder (raw/RLE/compressed blocks, FSE/Huffman, repeat offsets, multi-frame, skippable frames, XXH64) and own LZ77 encoder (`Fastest`/`Default`/`Best`, windows 1 KiB..8 MiB);
  - `internal/lzma` + `internal/xz` — LZMA1/LZMA2 range decoder, BCJ/Delta filters, XZ stream reader (CRC32/CRC64/SHA-256, Index, concatenated streams) and compliant XZ writer;
  - `internal/sevenzip` — 7z container reader (multi-volume `.7z.001`), Copy, LZMA, LZMA2, BCJ x86, BCJ2, Delta, Deflate, BZip2, Zstd; AES detected as encrypted; PPMd/Brotli/LZ4/unknown coders return explicit `unsupported` errors;
  - `internal/rar` — RAR 1.5–4.x and RAR 5.x decoder (stored/LZ, solid, multi-volume, Unicode names, links/encryption detection, CRC checks).
- **Root public facade (`engine`)** — the engine is consumed as one module:
  - `NewZstdReader`, `NewZstdDecoder`, `NewZstdWriter`, `ZstdDecodeAll`, `ZstdDecodeOptions`, `ZstdEncodeOptions`, `ZstdFastest`/`ZstdDefault`/`ZstdBest`, `ErrZstdSizeExceeded`, `ErrZstdWindowTooLarge`;
  - `NewXZReader`, `NewXZReaderOptions`, `NewXZWriter`;
  - `OpenRARReader`, `NewRARReader`, `RARFileHeader`, `RAROptions`, `RARLink*`, `ErrRAR*`;
  - `OpenSevenZip`, `NewSevenZipReader`, `SevenZipFile`, `SevenZipReader`, `SevenZipReadCloser`, `SevenZipReadError`, `ErrSevenZipUnsupported`;
  - `Version = "0.4.0"`.
- **Subpackages of the same module:** `engine/archive` (FAWARC01 archive layer + context-aware APIs, `cmd/fawarc`), `engine/av` (library-free CustomAV v2 static antivirus engine: streaming `Scan`/`ScanReader`, `SignatureDB` v1/v2, report v2, PE/ELF/PDF/Office/CFB/MS-OVBA detectors, `ScanFAWARC`/`ScanFAWENG`), `engine/cmd/engine` CLI.

## Usage

From the Fawusk repository root, `Fawusk/go.mod` contains only a local module reference — no external `require`, no `go.sum`:

```go
require engine v0.4.0
replace engine => ./engine
```

The `new-engine` branch is public/open; `main` carries the library-based alpha 0.15 (CustomAV v2 iteration 3) without the engine.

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

See `ROADMAP.md`. Current milestone: **engine 0.4.0 / Fawusk Alpha 0.15 (working tree, no release yet)** — 100% own codecs, zero external libraries. Next: encoder/ratio/speed upgrades, own media codecs (including video) on the shared entropy core, and **v1.0 stdlib-free** via private shims (`internal/sys`, `internal/encode`, `internal/hash`, `internal/defscr`, `internal/pattern`) with a unified `engine.Engine` facade.
