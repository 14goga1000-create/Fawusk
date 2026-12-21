# Engine Roadmap

## Current milestone: engine 0.4.0 (Fawusk Alpha 0.15 branch `new-engine`)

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

## Engine 0.5.0 (Fawusk Alpha 0.16, branch new-engine)

- [x] AV stability/perf (agent-1): context scanner folds lowercase inline and skips copying lines without AC candidates; PDF single-pass `/ObjStm`/`/FlateDecode` recognition without 16 MiB lower copy. `BenchmarkScanCleanText64MiB`: ~0.227–0.236 s/op (~285–296 MB/s, 17.8 MB/op, 30 allocs/op), up from ~0.278 s / ~241 MB/s / 32 allocs in 0.3.0. Versions: `engine/av` PackageVersion 0.5.0, `engine-av/0.5.0`.
- [x] Closed holes: `Reader` returning `(0, nil)` no longer hangs scans (`io.ErrNoProgress`); exact short-read checks in archive ReaderAt (`readAtFull`); PDF/CFB/OOXML/PE/ELF mutation tests (120 mutations, no panics/hangs), `FuzzScanAVInput` (2s: ~108.7k execs), mid-stream cancel, parallel/pooled scans, archive mutation/truncate/ctx-cancel/symlink-destination tests.
- [x] Engine root version 0.5.0; Fawusk Alpha 0.16 adds the update checker on both branches (`alpha-0.16` new-engine, `alpha-0.16-main` main/library). Tests: engine `go vet ./...` and `go test -count=1 ./...` PASS.

## Next (after 0.4.0 baseline)

1. **Engine upgrades:** own LZMA encoder, stronger Zstd encoder (Huffman literals/custom FSE), RAR/7z coverage expansion (PPMd/Brotli/LZ4), richer benchmarks/profiles/fuzzing, parallel extraction, ratio/speed tuning; new FAW FE2 version built on the engine core.
2. **Media codecs on the shared entropy core:** reuse FSE/Huffman/range coder/LZ/filter primitives for own image/audio/video coding; own container/demux/mux, intra/inter prediction, motion compensation, transforms, rate control — staged and benchmarked as separate codec modules inside `engine/internal/...` with a public `engine` facade.
3. **engine v1.0 — stdlib-free and unified API:** isolate stdlib behind private shims (`internal/sys`, `internal/encode`, `internal/hash`, `internal/defscr`, `internal/pattern`) with parallel parity/fuzz tests, replace encoding/JSON/base64/hex/binary/UTF-8/path/time, SHA-256/CRC32, DEFLATE/zlib/ZIP reader, regex/rule matcher, IO/fs/CLI primitives; collapse public consumption to a unified `engine.Engine` facade while keeping existing typed packages as compatibility wrappers. Rough estimate (agent-1): ~2–3+ months for archive+av after codecs; v1.0 is a direction, not a fixed date. Fawusk itself stays in alpha until the user decides to open beta.

## Notes

- Lawo remains the engine's working name in some internal strings/versions (`lawo-av/0.3.0`, `LAWO_METRICS`, error prefixes) until the next cleanup iteration; module, folder, and imports are `engine`.
- Every new codec must include: conformance fixtures, corrupt/truncated/fuzz tests, memory/time bounds, explicit typed errors outside the supported matrix, and zero external imports.
