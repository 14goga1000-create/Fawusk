# engine/av — независимый антивирусный движок (lawo-av/3.0.0, CustomAV v6)

`engine/av` (ранее `lawo/av`) — собственный статический антивирусный движок без сторонних библиотек и без импортов из Fawusk: только стандартная библиотека Go и `engine`/`engine/archive`. Проверяемые файлы не исполняются, сеть/телеметрия и файловые allowlist’ы не используются.

## Публичный API

- `Engine = NewEngine(Options)`; `Engine.Scan(ctx, Input) (Report, error)`, `Engine.ScanReader(ctx, InputReader) (Report, error)`; `Scan(ctx, Input, Options)`, `ScanReader(...)`, `ScanFAWARC(ctx, path, opts)`, `ScanFAWENG(ctx, path, opts)`.
- `Input{Name string; Data []byte}`, `InputReader{Name string; Reader io.Reader; Size int64}`; `Options{Signatures *SignatureDB; MaxBytes, SampleLimit, MaxFindings}`; отмена через `ctx`, потоковое чтение чанками по 1 МиБ, полный SHA-256, bounded sample 16 МиБ.
- `SignatureDB`: `BuiltinSignatureDB()` (EICAR exact), `NewSignatureDB([]Signature)`, `ParseSignatureDB(json)` (sidecar `version: 1|2`, `exact`/`contains`/`regex`, base64/hex, `severity/confidence/tags/scope`); находки `KNOWN_SIGNATURE` / `KNOWN_TEST_SIGNATURE`.
- Отчёт v2: `report_version: 2`, `engine_version: "lawo-av/2.1.0"`, `ruleset_version`, `stats`, `findings` (`severity/confidence/stage/tags`), `files` (`path/size/sha256/format/state/entry/container_format/scan_complete/verdict/complete/coverage/analysis`), агрегированный `coverage`; поля совместимы с рендером/декодером Fawusk (`archive_sha256`, `archive_size`, `container_format`, `scan_scope`, `outer_integrity_ok`, `user_override`, `report_truncated`, `verdict`, `score`, сигналы, `complete`, `scan_complete`, `checked_at`, `limitations`).
## Детекторы и эвристики

- **Контекст/скрипты:** построчный разбор текста/скриптов с AC-префильтром (fold-lowercase без копирования строки), high-risk команды (`certutil -urlcache`, `powershell -enc`, `vssadmin delete shadows`, `mshta`, `bitsadmin /transfer`, `reg add ...\Run`, `CreateObject(WScript.Shell...)`, `DownloadString`, shell+URL); находки `SCRIPT_CAPABILITY` (malware 45) и `HIGH_RISK_TEXT` (review 30).
- **Stage-деобфускация (bounded, без исполнения):** PowerShell `-EncodedCommand`/base64/UTF-16LE/`FromBase64String`, JS `atob`/`eval`/`unescape`/`String.fromCharCode`/hex, VBScript `Chr`/`StrReverse`, percent-экраны; до 3 стадий, ≤2 МиБ/стадия, ≤4 МиБ total, 48 blobs, dedup; сильная скрытая стадия → `SCRIPT_OBFUSCATED_STAGE` (malware 55).
- **PE/ELF:** PE через stdlib `debug/pe` (machine/sections/imports/энтропия/RWX/overlay/packer-маркеры) → `PE_RWX_SECTION` 20 и `PE_PACKED_OR_OBFUSCATED` 25; ELF32/64 (LE/BE, PT_LOAD/RWX/overlay) → `ELF_STRUCTURAL_ANOMALY` 25.
- **PDF:** потоки (zlib ≤2 МиБ/поток, ≤4 МиБ decoded), ObjStm/XFA-имена одним проходом без lower-копии, скрытые JS-стадии; `PDF_OBFUSCATED_JAVASCRIPT` (50), `PDF_EMBEDDED_EXECUTABLE` (55), signals `object_stream`/`xfa_script`.
- **Office:** OOXML ZIP (`vbaProject.bin`, `.rels` external targets, embeddings с PE-проверкой, activeX), OLE CFB (FAT/MiniFAT/directory streams) и собственный MS-OVBA decompressor (≤8 МиБ/поток, raw/compressed chunks, copy-tokens) для legacy OLE и OOXML VBA; `OFFICE_MACRO_AUTOEXEC` (50), `OFFICE_MACRO_EXTERNAL` (30), `OFFICE_EMBEDDED_EXECUTABLE` (55).
- **Скоринг/вердикты:** сумма баллов malware/test/review; `clear` (`NO POSITIVE MALWARE INDICATORS`), `test` (`TEST SIGNATURE DETECTED`), `review` (`REVIEW REQUIRED`), `blocked` (`MALWARE DETECTED`); EICAR = test 100, clear = 0. Эвристики статические (не sandbox/не commercial AV), неизвестные угрозы могут обходить; глубокий анализ — по sample до 16 МиБ, потоковые SHA-256/сигнатуры/контекст — по всем байтам.

## Контейнеры, лимиты и устойчивость

- `ScanFAWARC` читает `FAWARC01` через `engine/archive` (`Open`/`Entries`/`WriteEntryContext`) и агрегирует отчёт; `ScanFAWENG` декодирует `FAWENG01` через `engine.OpenIndexedContext` + `ReadAllContext` с ctx-отменой.
- `ctx` проверяется между чанками и в потоковом контекстном сканере; при отмене возвращается `ctx.Err()`. `Reader` с `(0, nil)` ограничен 100 пустыми чтениями (`io.ErrNoProgress`), бесконечные/битые потоки не зависают.
- Лимиты: `MaxBytes`, `SampleLimit`, `MaxFindings`, bounded-лимиты PDF/Office/CFB/OVBA/стадий; маленькие известные файлы не занимают 16 МиБ sample/1 МиБ буфер, большие используют `sync.Pool`.
- Тесты: EICAR/clear, sidecar v2, стадии/контекст, PE/ELF/PDF ObjStm/XFA/Office CFB/MS-OVBA, FAWARC-скан, отмена/лимиты/битая БД, мутации валидных PDF/OLE/OOXML/PE/ELF, 36 случайных corrupt-входов, parallel/pooled-сканы, seed-fuzz `FuzzScanAVInput`; `BenchmarkScanCleanText64MiB`.

## Fawusk Beta 2 / Engine 2.1.0 / lawo-av 2.1.0 (working tree)

- AV использует оптимизированный `internal/pattern`: подтверждённый 64-КиБ class benchmark ускорился примерно в **1.7-2.0x**, а число аллокаций matcher снизилось с 3 до 0 на операцию.
- В facade добавлены пакетные `ScanBatch`, `InspectBatch`, `VerifyBatch`; progress callback изолирован от panic, поэтому пользовательский callback больше не обрывает весь batch. Добавлен regression-тест.
- Добавлены `CodecCapabilities()` и `archive.Plan`; планирование архива защищено от `uint64` overflow при суммировании размеров и покрыто boundary/wrap тестом.
- Неподтверждённый Base64 hot-path эксперимент полностью отменён до интеграции. В Beta 2 нет новой Base64-оптимизации и заявления об её ускорении.
- Полные capped vet/test/Linux build, fuzz/soak и FP/EICAR ещё не завершены; этот раздел описывает working tree, а не выпущенный релиз.

Исторический статус Engine 2.0.1 / lawo-av 2.0.1 (Fawusk Beta 1.1) сохранён ниже в релизных разделах без изменения результатов тех проверок.
## 1.0.0 (engine 1.0.0 / Fawusk Alpha 0.16)

- Версии: `PackageVersion = "1.0.0"`, `EngineVersion = "lawo-av/1.0.0"`; API/JSON-семантика отчёта не менялись.
- Оптимизация: контекстный сканер использует AC-префильтр с fold-lowercase прямо по исходной строке и не копирует/не понижает регистр строк без кандидатов; переиспользуемые буферы; PDF-анализ больше не делает полную lower-копию 16 МиБ sample (имена PDF/ObjStm/FlateDecode распознаются одним проходом без аллокаций).
- Бенчмарк `BenchmarkScanCleanText64MiB` (Go 1.27.5, setup вне таймера, `-benchtime=1x -benchmem`): **~0.236 s/op, ~284 MB/s, 17 831 888 B/op, 29 allocs/op** (в 0.3.0: ~0.278 s/op, 241 MB/s, 17 831 952 B/op, 32 allocs/op; baseline 0.3.0 A: 0.335 s, 200.5 MB/s, 306 MB/op, 1.72M allocs).
- Устойчивость: исправлен бесконечный цикл на `Reader` с `(0, nil)` (`io.ErrNoProgress`); добавлены тесты мутаций валидных PDF/CFB/OOXML/PE/ELF, `FuzzScanAVInput`, отмена посреди потока, parallel/pooled сканы; `engine/archive` получил exact-short-read проверки (`readAtFull`) и тесты мутаций/усечений/ctx/симлинков.
- Проверки: `go vet ./av ./archive`, `go test -count=1 ./av ./archive` — PASS; FP/EICAR-совместимость подтверждается Fawusk `fawusk.verify`/`fawusk.fpCheck` (EICAR 100, FP clear 0).

## AV v3 (V3-1, engine 1.0-dev)

- nalysis.v3: max_window_entropy, high_entropy_ratio, lnk (alid, printable_strings, signals).
- PE: suspicious_imports (PE_SUSPICIOUS_IMPORTS review 25 при 2+ опасных API или 1 + RWX/packed) и PE_OVERLAY_HIGH_ENTROPY review 20 (overlay >=4096 Б, entropy >=7.4).
- LNK: разбор Windows shortcut (CLSID), ASCII/UTF-16LE строки и LNK_SUSPICIOUS_COMMAND review 35 (powershell/mshta/certutil/bitsadmin/wscript/cscript/rundll32/regsvr32/cmd/wmic/schtasks).
- Office OOXML: OFFICE_DDE_EXECUTION malware 45 + signal dde при DDE/DDEAUTO/DDELink в document/header/footer/sheet XML.
- E1-1: v/internal/compat, rchive/internal/compat, инвентаризация STDLIB_V1.md; без релизов/тегов.

## AV v3 (V3-1/V3-2, new-engine, no release)
- V3-1: additive analysis.v3 (4 KiB window entropy), PE overlay high entropy, PE suspicious imports, Windows LNK command heuristics, Office DDE/DDEAUTO rule; V3-2: PE entry-point-outside-sections anti-evasion, PDF /Encrypt signal/rule, script multistage obfuscation rule, OOXML entry-limit metadata; E1-1 stdlib inventory and internal/compat seams.

- V3-2 part 2: PE_OVERLAPPING_SECTIONS + PE_ENTRY_OUTSIDE_SECTIONS, PDF_ENCRYPTED_CONTENT, SCRIPT_MULTISTAGE_OBFUSCATION, Office DDE/OOXML entry_limit; analysis.v3.indicators profile; mutation/limit tests; compat vector tests for future stdlib swaps.

- V3-3: ELF_NO_SECTION_HEADERS (review 15, signal no_section_headers), PDF_ACTIVE_CONTENT (review 15 for javascript/open_action/launch/embedded_files/xfa), structural profile updates; V3-3 tests added.

- P1 (E1): built-in command/download/URL rules, script extraction patterns and PDF ObjRe rewritten as bounded regexp-free scanners (pattern_rules.go, pattern_extract*.go); parity tests vs old regexes (pattern_parity_test.go); regexp now only in signatures.go (custom SignatureDB).

- V3-3 part 2: streaming parity/cancel tests for v3 fixtures (PE/ELF/PDF/DDE/LNK vs ScanReader chunk 1/7/64/4096), clean-document FP test (txt/PDF/DOCX clear, no v3 indicators), new benchmarks (StreamCleanText64MiB, SuspiciousLNK, CleanDocx), fuzz seeds active-PDF/ELF-no-shdr + f.lnk name filter fixed. P2 prep: SignatureDB regex isolated in sigregex.go (only regexp import left in av).

- E1-2: ELF parser switched to engine/internal/encode (no encoding/binary); remaining stdlib in av production: archive/zip + compress/zlib (awaiting internal/deflate), regexp in sigregex.go, encoding/json in compat shim.

- E1-2: PDF FlateDecode now uses engine/internal/deflate (NewZlibReader); compress/zlib removed from production.

- E1-2: OOXML ZIP reader isolated in av/internal/compat/zip.go (archive/zip seam, vector test); ready for engine/internal/zip.

- E1-2: sidecar JSON parsing moved to engine/internal/json (manual mapping in ParseSignatureDB); encoding/json removed from av production.

- E1-2/P2: custom SignatureDB regex signatures now use engine/internal/pattern (zero-import linear-time Thompson NFA); regexp removed from av production.

- E1-2: OOXML ZIP now goes through engine/internal/zip via av/internal/compat/zip.go; archive/zip removed from av production. All codec stdlib seams (checksum/encode/deflate/json/pattern/zip) are closed.

- V3-3 final perf: context-stream AC uses dense DFA tables (case-sensitive + folded) with precomputed output masks and early exit; lowercase copy skipped on clean lines in context.go/context_stream.go. Benchmarks: ScanCleanText64MiB 373-389 MB/s (172-180 ms/op, 21 allocs/op), StreamCleanText64MiB 378-379 MB/s (21 allocs/op); FuzzScanAVInput 8s 1,070,110 execs PASS; EICAR/clear, clean-doc FP, streaming parity/cancel/limit tests PASS; full engine vet/test green.

## Alpha 0.18 — Engine 1.0.1 / CustomAV v3.1-v4
- AV context prefilter: 2-byte literal pair-filter fast path (av_pair_build.go, av_pair_scan.go, av_pair_test.go; scanLineMask fold=true) — Scan/StreamCleanText64MiB ~519 MB/s (was ~383), parity vs dense DFA on mixed-case/punctuation/high-byte lines.
- PE v4 detectors (av_v4_pe.go, av_v4_pe_dirs.go, av_v4_pe_sections.go): DataDirs-driven resource entropy >=7.2 (PE_RESOURCE_HIGH_ENTROPY review 20), TLS directory/callbacks (PE_TLS_DIRECTORY review 15), Authenticode certificate table bounds (PE_CERTIFICATE_TABLE_INVALID review 20), section raw out-of-bounds (PE_SECTION_OUT_OF_BOUNDS review 15), virtual-only exec section (PE_VIRTUAL_ONLY_EXEC_SECTION review 15); additive PE fields resource_entropy/tls/signed/dotnet/anomalies; fixed stats bytes JSON tag.
- ELF v4 detector: PT_GNU_STACK executable segment -> signal exec_stack, ELF_EXEC_STACK review 15.
- Tests: v4_pe_test.go, v4_pe_more_test.go, v4_elf_test.go, pefmt datadirs_test; EICAR/clear and clean-doc FP tests stay PASS; report_version remains 2 (additive fields only).

## Alpha 0.19 / Engine 1.0.2 (working tree)
- AV v4.1 script detectors: POWERSHELL_AMSI_BYPASS (malware 50), CREDENTIAL_ACCESS_LSASS (malware 50), CREDENTIAL_ACCESS_NTDS (malware 50), RANSOMWARE_BEHAVIOR (malware 50), SCRIPT_DOWNLOAD_EXEC (review 35). Files: av_v41_script.go, av_v41_script2.go; tests: v4_1_script_test.go (synthetic positives + benign script/docs FP clear).


## Alpha 0.21 / Engine 1.2.0 — CustomAV v5 (working tree)
- Script detectors (av_v5_script.go/av_v5_script2.go): WSCRIPT_SHELL_EXEC (malware 50), CREDENTIAL_ACCESS_BROWSER (45), POWERSHELL_DOWNLOAD_CRADLE (55), SCRIPT_INJECTION_APIS (50); hook in customav_v2_analyze.go.
- PDF_JS_OPENACTION (review 35) in customav_v2_pdf.go; OFFICE_MACRO_EXTERNAL_CHAIN (review 40) in customav_v2_office.go.
- Tests: v5_script_test.go — synthetic positives + clean script FP score 0 PASS; EICAR 100 unchanged; full engine go vet/test/GOOS=linux build green.

## Alpha 0.24 / Engine 1.4.0 (working tree)
- CustomAV v6 script detectors in av_v6.go/av_v6b.go: POWERSHELL_ETW_BYPASS (50), SCRIPT_HTA_DOWNLOAD_EXEC (50), STEALER_WEBHOOK_EXFIL (50), SCRIPT_LOLBIN_CHAIN (45), SCRIPT_PERSISTENCE_CHAIN (45); hook in customav_v2_analyze.go; tests v6_script_test.go (positive + clean FP).
- E2 scope: timex.Time = time.Time and sys aliases (*os.File/os.FileInfo/os.FileMode) are fixed public boundary ABI; full zero-stdlib for timex/sys requires ABI change, so they remain stdlib-backed documented seams; sys can later drop io/fs via os aliases. iox/contextx/fmtx remain documented ABI seams; pathx is pure zero-stdlib.
- Full engine go vet/test/Linux build green.

- Alpha 0.25 / Engine 1.5.0 (pre-Beta 1): pre-Beta fuzz campaigns PASS (FuzzScanAVInput 225773 execs; LZMA1/LZMA2/xz/FuzzDecodeBlock PASS); FP audit 450 clean local files = 0 findings; EICAR 100; full green.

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

## Engine 3.0.0 / lawo-av 3.0.0 (FAW 5 v1)

- Versions bumped to `lawo-av/3.0.0` (`version` 3.0.0); AV report JSON schema remains v2-compatible.
- Engine-wide validation under 3% CPU cap: `go vet ./...` = 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (including av); Linux build OK.
- FAW 5 engine package `engine/v2/faw5` added; CustomAV detector behavior unchanged in this round. No new AV FP/EICAR run was claimed in this round.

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


## Engine 4.5.0 / v1.2 notes
- Engine/lawo-av/faweng version 4.5.0; FAW 5 format version stays 5.
- Read-only encrypted foreign archives: ZIP ZipCrypto + WinZip AES-128/192/256 (engine/internal/zip, zipfast additive password API, CLI/Web UI/preview); RAR5 AES payload + encrypted headers (rar.Options.Password, CRC32 MAC, PswCheck, per-header IV); 7z AES data + encrypted headers (7zAES coder, SHA-256 KDF, sevenzip.Options.Password). Tests on real fixtures: rar5_aes.rar, rar5_aes_headers.rar, 7z_aes.7z, 7z_aes_headers.7z, ZIP fixtures.
- CustomAV v8 waves 1-6: script/PE detectors DEFENDER_TAMPER, UAC_BYPASS_CHAIN, TELEGRAM_BOT_EXFIL, BROWSER_MULTI_STEAL, CLIPBOARD_KEYLOG_CHAIN, REVERSE_SHELL_CHAIN, CRYPTOMINER_MARKER, SSH_KEY_STEAL_OR_PERSIST, LINUX_PERSIST_DOWNLOAD, PE_KEYLOGGER_CHAIN, PE_CREDENTIAL_DUMP; env-gated corpus/evidence tests (FAW_V8_CORPUS=1), FP audit 1200 clean files = 0, EICAR 100.
- Leak/soak tests: faw5/mem_stress_test.go, av/mem_stress_test.go (FAW_MEM_STRESS=1); no confirmed leak fixes yet.
- Engine 4.4.0 freeze spec v5 remains unchanged (additive read APIs only).

## Engine 4.6.0 — faster archive open/preview
- Faw5.Open now reads raw metadata and SHA-256 trailer in one ReadAt (combined tail buffer): BenchmarkFaw5OpenPreview adds 30->29 allocs/op and removes one syscall; timing is noisy under 3% cap (no stable speed claim). Benchmark command: go test -run '^$' -bench BenchmarkFaw5OpenPreview -benchmem ./faw5.
- Versions Engine 4.6.0 / lawo-av/4.6.0 / faweng 4.6.0; FAW 5 v5 and public API unchanged.

