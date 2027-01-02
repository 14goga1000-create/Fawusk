# Engine 3.0.0 compatibility

- **Versions:** Engine 3.0.0 / lawo-av/3.0.0 / Fawusk Beta 3 (FAW 5 v1).
- **Go module:** `engine/v2` (root `go.mod`: `require engine/v2 v3.0.0`, `replace engine/v2 => ./engine`). Zero third-party dependencies.
- **Platforms:** Windows amd64, Linux amd64 (Go 1.25+).
- **Archive formats:** FAW 1-3 read; FAW 4 v1 read/write, format frozen at Beta 1 (golden fixtures in `internal/faw4/testdata/`, SHA-256 pinned); legacy PBKDF2 (KDF ids 0/1) readable, new default scrypt + AES-256-GCM.
- **FAW 5 v1 (`engine/v2/faw5`):** read/write container with magic `FAWUSK\r\n` and version 5; FastCDC 64 KiB/256 KiB/1 MiB defaults; SHA-256 content dedup; per-chunk store/FE1/Zstd; optional AES-256-GCM (chunks + metadata) with PBKDF2-HMAC-SHA256 100000 iterations; SHA-256 trailer over header+metadata; streaming `Open(name)`, `Verify`, safe `ExtractTo`; sentinels `ErrPasswordRequired`, `ErrPasswordWrong`, `ErrCorrupt`, `ErrNotFound`. FAW 1-4 behavior is unchanged.
- **Public API:** existing Inspect/Verify APIs remain; Beta 3 adds `faw5.Pack`, `faw5.Open`, `faw5.OpenReaderAt`, `(*faw5.Archive).Entries/Entry/Stats/Open/Verify/ExtractTo/Close`, `faw5.DefaultOptions`, codec/level constants and stats. Beta 2 APIs (`VerifyBatch`, `InspectBatch`, `ScanBatch`, `CodecCapabilities()`, `archive.Plan`) remain.
- **CustomAV v6:** `lawo-av/3.0.0`, report JSON remains compatible with v2+ (`engine`, `version`, `verdict`, `score`, `complete`, `scan_scope`, `findings`, `container_format`).
- **Stability promise:** no breaking FAW 4 v1 format change; Beta 1.x/2.x data remains readable; FAW 5 remains versioned at 5.

## Fawusk Beta 2 / Engine 2.1.0 (working tree)
- Pattern matcher scratch pooling is measured at approximately **1.7-2.0x** for the 64 KiB class benchmark and reduces matcher allocations from 3 to 0 per operation.
- New additive APIs: facade batch operations and result types, mutation-safe codec capability discovery, and limits-checked archive planning.
- Correctness fixes: overflow-safe archive-plan size accounting and panic isolation for batch progress callbacks, each covered by a focused regression test.
- The unverified Base64 hot-path experiment was fully reverted before Beta 2. No new Base64 optimization or speed improvement is included.
- Final capped full-suite, Linux build, fuzz/soak, FP/EICAR, and size checks remain pending.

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

## Fawusk Beta 3 / Engine 3.0.0 (FAW 5 v1)

- Versions: Engine 3.0.0 / lawo-av/3.0.0 / faweng API 3.0.0; module `engine/v2`; root `require engine/v2 v3.0.0` is owned by the main session integration.
- New `engine/v2/faw5` package: `Options`, `OpenOptions`, `Entry`, `Stats`, `DefaultOptions`, `Pack`, `Open`, `OpenReaderAt`, `Archive.Entries/Entry/Stats/Open/Verify/ExtractTo/Close`, codec `CodecAuto/CodecFE1/CodecZstd/CodecStore`, levels `LevelFast/LevelBalanced/LevelBest`; sentinels `ErrPasswordRequired`, `ErrPasswordWrong`, `ErrCorrupt`, `ErrNotFound`.
- Format: 64-byte header (`FAWUSK\r\n`, version 5), unique chunk payloads, manifest + chunk-reference array + 56-byte chunk table, 32-byte SHA-256 trailer over header(+crypto header)+metadata. Encrypted archives add a 64-byte crypto header and AES-256-GCM protected payloads/metadata; wrong/missing password has distinct sentinels.
- Quality: faw5 unit tests and malformed mutation/fuzz-style checks PASS; `FuzzOpenReaderAt` 5s 158773 execs PASS; full engine `go vet ./...` = 0, `go test -p 1 -count=1 -timeout=600s ./...` PASS, `GOOS=linux go build ./...` = 0 (all under 3% CPU cap).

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

