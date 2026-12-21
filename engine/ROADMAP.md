# Lawo Roadmap and Coverage Matrix

## v0.3 scope and status

The user asked for lawo **v0.3 to cover 100% of our own needs**. After reviewing the size/risk of from-scratch compatibility decoders, the agreed scope is:

- **v0.3 = 100% of our own modules + AV engine + Fawusk/CustomAV integration (phase 1 thin adapter)** — completed in the working tree at version **0.3.0** (stdlib-only, zero external dependencies, no release yet).
- **Compatibility decoders for existing external formats are staged for 0.4+** (the remaining 30 weight points): own Zstd, XZ/LZMA2, 7z and RAR decoders from scratch. Until 0.4+ Fawusk keeps its existing legacy decoder modules outside lawo; lawo itself never imports third-party packages.
- **Integration honesty:** Fawusk now imports `lawo`, `lawo/av`, `lawo/archive` through a thin adapter (`customav_lawo_adapter.go` + Fawusk `go.mod` local require/replace), records `LawoVersion`, and exposes tested `av.Scan`/`ScanFAWARC` path + archive format API. The default CustomAV production scan still uses the existing legacy engine; a full switch to `lawo/av` is deliberately deferred until a separate opt-in/parity stage (changing it now would duplicate work or alter scoring/coverage/JSON covered by existing tests/UI).

### Coverage matrix (weights from the v0.2 assessment)

| Direction | Weight | v0.2 | v0.3 status |
|---|---:|---:|---|
| Own codec + container (FE1, FAWENG01) | 15% | 75% | **100% of v0.3 scope**: FE1/FAWENG01 stable in working tree, golden 0.2→0.1 bitstream compatibility, pooled/parallel core, context-aware APIs (`OpenIndexedContext`, `ReadBlockContext`, `ExtractContext`, `VerifyContext`, `ReadAllContext`, `ReadAllParallelContext`, `VerifyParallelContext`), fuzz/bench/tests; format remains experimental for future extensions |
| Own archive layer (FAWARC01, `fawarc`) | 15% | 60% | **100% of v0.3 scope**: pack/unpack/extract/selective/list/verify/path-safety/limits/metadata/determinism/atomic CLI/tests + context wrappers (`OpenReaderAtContext`, `WriteEntryContext`) and CH-agnostic FAWARC scanning support; ACL/xattr/special files intentionally excluded |
| AV engine in `lawo/av` (CustomAV v2) | 25% | ~5% | **100% of v0.3 scope**: iterations A/B/C complete — Engine/Scan/ScanReader/InputReader, SignatureDB v1/v2, report v2 JSON compatible with Fawusk, streaming core, stage scripts, PE/ELF, PDF ObjStm/XFA, Office CFB/MS-OVBA, `ScanFAWARC`/`ScanFAWENG`, fixtures, benchmarks, fuzz/corrupt/limits/parallel tests; only stdlib; version `lawo-av/0.3.0` |
| Fawusk / CustomAV integration (phase 1) | 15% | ~5% | **100% of declared phase 1**: Fawusk `go.mod` `require lawo v0.3.0` + `replace lawo => ../lawo`; `customav_lawo_adapter.go` imports `lawo`/`lawo/av`/`lawo/archive`, wires `avResult.LawoVersion = 0.3.0/0.3.0` in `newAVRun`, exposes `customAVLawoProbe`/`customAVLawoScanFAWARC`/archive format; `TestLawoAdapterPath` covers EICAR `av.Scan` → 100 and FAWARC `ScanFAWARC` → 100; Fawusk `go test`, Linux build, FP/EICAR 200/200 clear verified. Full production CustomAV→lawo/av switch: next parity/opt-in stage |
| Compatibility decoders (Zstd, XZ, RAR 3/5, 7z and their codecs) | 30% | ~5% | **Deferred to 0.4+ by explicit scope decision.** Lawo never adds third-party dependencies; Fawusk legacy decoder deps stay outside lawo until replaced by own decoders |

### v0.3 completion checklist

- [x] Migrate all of faw-engine 0.2 into `lawo`; module `lawo`, root package `lawo`, `cmd/lawo`, golden 0.1 fixture; zero external deps.
- [x] Version `0.3.0`; README + ROADMAP updated; `lawo version` prints 0.3.0; archive/migrated APIs and docs imported as `lawo`.
- [x] Additive context-aware core APIs with pre-cancelled and mid-read cancellation tests.
- [x] `lawo/av` iterations A/B/C complete: streaming `ScanReader`/`InputReader`, report JSON v2 fields compatible with Fawusk, PE/ELF/PDF ObjStm/XFA/Office CFB+OVBA fixtures, ctx checks per stream/entry, benchmarks/allocation tuning (64 MiB clean text ~0.276–0.297 s/op, ~226–243 MB/s, ~17.8 MB/op, 32 allocs/op; ~+19% speed and ~306 MB→17.8 MB allocations vs iteration A), fuzz/corrupt/limits/parallel tests, `ScanFAWARC`/`ScanFAWENG` via `lawo/archive`, final README.
- [x] Archive/FAWENG/FAWARC context wrappers (`OpenReaderAtContext`, `WriteEntryContext`) and scanning hooks (agent-1).
- [x] Thin adapter in Fawusk/CustomAV integrated: base/delivery hashes verified, backup/archived delivery, Fawusk `go.mod` `require lawo v0.3.0` + `replace lawo => ../lawo`, `TestLawoAdapterPath` PASS; `fawusk.verify(full, linuxBuild)` PASS (go test ~11.0 s, Linux build 1.96 s), `fawusk.fpCheck` PASS (200 files, FP clear/score 0/full 200/200, EICAR 100). Fawusk version remains 0.14 working-tree WIP, no Fawusk release.
- [x] Final lawo checks: gofmt clean, `go vet ./...` 0, `go test -count=1 ./...` PASS (`lawo` 0.360 s, `lawo/archive` 0.080 s, `lawo/av` 0.175 s, `lawo/cmd/fawarc` 0.042 s), fuzz `FuzzDecodeBlock` 3 s (~97.6k execs) / `FuzzOpenIndexed` 3 s (~18.1k execs) PASS, zero external dependencies (`go list -deps ./...`), CLI smoke OK.

### Next steps (post-0.3)

1. Optional opt-in CustomAV engine selection (`ScanEngine=lawo-av`) for standalone files/FAWARC with old engine default, parity/FP/UI tests, then full CustomAV→lawo/av switch.
2. 0.4+ own compatibility decoders: **Zstd decoder** ~3–6 weeks; **XZ/LZMA2** ~2–4 weeks; **7z** ~6–12+ weeks; **RAR5/RAR4** ~6–12+ weeks (one experienced developer with conformance corpus + fuzzing). Each gets its own conformance/fuzz/differential suite and typed unsupported errors outside the supported matrix; only then flip Fawusk imports and drop external `go.mod` modules.
3. Release/packaging: Fawusk release currently must vendor/copy lawo (or publish a module path) instead of relative `../lawo`; no Fawusk release was made with the 0.3 integration.
