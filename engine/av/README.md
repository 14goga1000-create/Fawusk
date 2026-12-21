# lawo/av — независимый антивирусный движок (v0.3.0)

`lawo/av` — собственный статический антивирусный движок без сторонних библиотек и без импортов из Fawusk: только стандартная библиотека Go (и при необходимости `lawo`/`lawo/archive`). Пакет `lawo/av` не исполняет проверяемые файлы, не использует сеть/телеметрию, файловые allowlist’ы или внешние бинарные байткоды.

## Публичный API

- `Engine = NewEngine(Options)`; `Engine.Scan(ctx, Input) (Report, error)` и `Scan(ctx, Input, Options) (Report, error)`.
- `Input{Name string; Data []byte}` — имя важно для расширения (скрипты/Office/PDF), данные сканируются чанками (`MaxSampleBytes=16 MiB` sample + полный SHA-256; `MaxBytes`/`MaxFindings`/`SampleLimit` — bounded-лимиты, отмена через `ctx`).
- `SignatureDB`: `BuiltinSignatureDB()` (EICAR exact), `NewSignatureDB([]Signature)`, `ParseSignatureDB(json)` — совместимый sidecar `version: 1|2`, типы `exact`/`contains`/`regex`, опциональные `severity/confidence/tags/scope`, base64/hex. Находки: `KNOWN_SIGNATURE` / `KNOWN_TEST_SIGNATURE`.
- Модель отчёта v2: `report_version: 2`, `engine_version: "lawo-av/0.3.0"`, `ruleset_version`, `stats`, `findings` (`severity/confidence/stage/tags`), `files` с `sha256/format/state/coverage/analysis` (`entropy_bits`, `scripts`, `pe`, `elf`, `pdf`, `office`), агрегированный `coverage`.

## Детекторы и эвристики

- **Контекст/скрипты:** построчный разбор текста/скриптов с AC-префильтром и high-risk командами (`certutil -urlcache`, `powershell -enc`, `vssadmin delete shadows`, `mshta`, `bitsadmin /transfer`, `reg add ...\Run`, `CreateObject(WScript.Shell...)`, `DownloadString`, shell+URL); для скриптов — download+URL; находки `SCRIPT_CAPABILITY` (malware 45) и `HIGH_RISK_TEXT` (review 30).
- **Stage-деобфускация (bounded, без исполнения):** PowerShell `-EncodedCommand`/base64/UTF-16LE/`FromBase64String`, JS `atob`/`eval`/`unescape`/`String.fromCharCode`/hex, VBScript `Chr`/`StrReverse`, percent-экраны; до 3 стадий, ≤2 MiB/стадия, ≤4 MiB total, 48 blobs, dedup; сильная скрытая стадия → `SCRIPT_OBFUSCATED_STAGE` (malware 55, `confidence: high`, `stage: decoded:N`, tags).
- **PE/ELF:** PE через stdlib `debug/pe` (machine/sections/imports/энтропия секций/RWX/overlay/packer-маркеры) → review-правила `PE_RWX_SECTION` 20 и `PE_PACKED_OR_OBFUSCATED` 25; ELF (32/64, LE/BE, PT_LOAD/RWX/overlay) → `ELF_STRUCTURAL_ANOMALY` 25; метаданные в `analysis.pe/elf`.
- **PDF:** bounded-разбор потоков (zlib ≤2 MiB/поток, ≤4 MiB decoded), ObjStm/XFA-имена, decoded/raw JS-стадии; `PDF_OBFUSCATED_JAVASCRIPT` (malware 50), `PDF_EMBEDDED_EXECUTABLE` (malware 55), signals `object_stream`/`xfa_script`.
- **Office:** OOXML ZIP (`vbaProject.bin`, `.rels` external targets, embeddings с PE-проверкой, activeX), OLE CFB (FAT/MiniFAT/directory streams) + собственный MS-OVBA decompressor (≤8 MiB/поток, raw/compressed chunks, copy-tokens) для legacy OLE и OOXML VBA-модулей; правила `OFFICE_MACRO_AUTOEXEC` 50 (malware), `OFFICE_MACRO_EXTERNAL` 30 (review), `OFFICE_EMBEDDED_EXECUTABLE` 55 (malware); поля `analysis.office` (`kind/macros/auto_exec/external_targets/embedded_objects/activex/suspicious_calls/signals`).

## Скоринг, границы, тесты

- Сумма баллов по категориям malware/test/review; состояния `clear` (`NO POSITIVE MALWARE INDICATORS`), `test` (`TEST SIGNATURE DETECTED`), `review` (`REVIEW REQUIRED`), `blocked` (`MALWARE DETECTED`); EICAR = test 100, clear = 0.
- Глубокий анализ — по sample до 16 MiB; SHA-256/сигнатуры/контекст идут по всем байтам; `MaxBytes/MaxFindings/SampleLimit` и `ctx` — bounded; эвристики статические (не sandbox/не commercial AV), неизвестные угрозы могут обходить. Нет внешних зависимостей/импортов Fawusk/сети/allowlist’ов.
- Тесты: `go test -count=1 ./av` (EICAR/clear, SignatureDB v2, стадийные скрипты, контекст, отмена/лимиты); бенчмарк `go test -run '^$' -bench BenchmarkScanCleanText64MiB -benchmem ./av`. Версия движка 0.1.0, отчёт v2; интеграция в Fawusk/CustomAV — отдельным адаптером позже.


## v0.3 additions (iteration A)

- Streaming input: InputReader{Name string; Reader io.Reader; Size int64}, ScanReader(ctx, InputReader, Options) and Engine.ScanReader; Scan wraps ytes.Reader over the same streaming core (1 MiB chunks, context checks, full SHA-256, bounded sample, streaming contains/regex overlap).
- Report v2 is compatible with Fawusk JSON fields: eport_version, engine_version (0.3.0), uleset_version, stats, indings (severity/confidence/stage/tags), iles (path/size/sha256/format/state/entry/container_format/scan_complete/verdict/complete/coverage/analysis), coverage (status/bytes_total/bytes_analyzed/files_total/files_full/files_partial/files_none/skipped_types), rchive_sha256/archive_size/container_format/scan_scope/outer_integrity_ok/user_override/report_truncated, erdict/score/malware_signal_score/test_signal_score/review_signal_score. Test: TestIterAReportJSONCompatibility.
- Context cancellation/limits checked on streaming chunks, context scanner, PDF stream loop, Office OOXML/CFB loops and at PE/ELF/PDF/Office analyzer entry; tests TestCancelAndLimits, TestIterAStreamingContainsAcrossReads, TestIterAVersionAndScanReader; benchmark BenchmarkScanCleanText64MiB.

## Iteration B (0.3.0-tune)

- Allocation tuning: sync.Pool for 1 MiB read buffers and 16 MiB samples; reusable lowercase line buffer in the streaming context scanner (no per-line ytes.ToLower); contains/regex streaming overlap state is disabled when no streaming signatures exist and reuses its window/carry buffers otherwise; exact normalized matching avoids copies for CRLF-free patterns.
- Benchmark (BenchmarkScanCleanText64MiB, Go 1.27.5, setup excluded from timer): ~0.281 s/op, ~238.5 MB/s, 17.8 MB/op, 34 allocs/op (previous baseline with setup included: 0.335 s, 200.5 MB/s, 306 MB/op, 1.72M allocs; scan-only allocation reduction is >99% in alloc count and the cold per-scan footprint is bounded by sample 16 MiB + 1 MiB read buffer + small analysis state).
- Fixture tests added: PE (debug/pe RWX/packer), ELF64 RWX/packed, PDF Flate ObjStm + JS + XFA signals, Office OOXML docm with CFB/MS-OVBA VBA module, legacy OLE CFB, direct MS-OVBA compressed/raw chunk decoding; context checks cover streaming chunks, context scanner, PDF stream loop, Office OOXML/CFB loops and analyzer entry points.

## Iteration C (0.3.0-integration)

- lawo/av container scanning: ScanFAWARC(ctx, path, opts) / Engine.ScanFAWARC iterates FAWARC01 file entries via lawo/archive.Open + WriteEntryContext (ctx-aware pipe) and aggregates report/coverage/findings; ScanFAWENG(ctx, path, opts) / Engine.ScanFAWENG streams FAWENG01 raw data via lawo.OpenIndexedContext + ReadAllContext. Archive context wrappers: lawo/archive.OpenReaderAtContext, (*Archive).WriteEntryContext.
- Pool/concurrency: small known-size inputs avoid borrowing the 16 MiB sample and 1 MiB read buffer; large inputs use sync.Pool; tests TestIterCParallelAndPooledSamples, TestCorruptParsersBoundedNoPanic (deterministic corrupt PDF/OOXML/OLE/PE/ELF/script inputs with timeout), TestIterCFAWARCScan (packed archive EICAR + corrupt archive).
- Fawusk adapter delivery: Fawusk/antivirus/7_av_v2_iter3_lawo/ adds customav_lawo_adapter.go, customav_lawo_adapter_test.go, and report metadata lawo_version in customav.go; Fawusk/go.mod gets local equire lawo v0.3.0 + eplace lawo => ../lawo (applied by integrator).
