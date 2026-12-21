# engine/av — независимый антивирусный движок (v0.5.0)

`engine/av` (ранее `lawo/av`) — собственный статический антивирусный движок без сторонних библиотек и без импортов из Fawusk: только стандартная библиотека Go и `engine`/`engine/archive`. Проверяемые файлы не исполняются, сеть/телеметрия и файловые allowlist’ы не используются.

## Публичный API

- `Engine = NewEngine(Options)`; `Engine.Scan(ctx, Input) (Report, error)`, `Engine.ScanReader(ctx, InputReader) (Report, error)`; `Scan(ctx, Input, Options)`, `ScanReader(...)`, `ScanFAWARC(ctx, path, opts)`, `ScanFAWENG(ctx, path, opts)`.
- `Input{Name string; Data []byte}`, `InputReader{Name string; Reader io.Reader; Size int64}`; `Options{Signatures *SignatureDB; MaxBytes, SampleLimit, MaxFindings}`; отмена через `ctx`, потоковое чтение чанками по 1 МиБ, полный SHA-256, bounded sample 16 МиБ.
- `SignatureDB`: `BuiltinSignatureDB()` (EICAR exact), `NewSignatureDB([]Signature)`, `ParseSignatureDB(json)` (sidecar `version: 1|2`, `exact`/`contains`/`regex`, base64/hex, `severity/confidence/tags/scope`); находки `KNOWN_SIGNATURE` / `KNOWN_TEST_SIGNATURE`.
- Отчёт v2: `report_version: 2`, `engine_version: "lawo-av/0.5.0"`, `ruleset_version`, `stats`, `findings` (`severity/confidence/stage/tags`), `files` (`path/size/sha256/format/state/entry/container_format/scan_complete/verdict/complete/coverage/analysis`), агрегированный `coverage`; поля совместимы с рендером/декодером Fawusk (`archive_sha256`, `archive_size`, `container_format`, `scan_scope`, `outer_integrity_ok`, `user_override`, `report_truncated`, `verdict`, `score`, сигналы, `complete`, `scan_complete`, `checked_at`, `limitations`).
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
## 0.5.0 (engine 0.5.0 / Fawusk Alpha 0.16)

- Версии: `PackageVersion = "0.5.0"`, `EngineVersion = "lawo-av/0.5.0"`; API/JSON-семантика отчёта не менялись.
- Оптимизация: контекстный сканер использует AC-префильтр с fold-lowercase прямо по исходной строке и не копирует/не понижает регистр строк без кандидатов; переиспользуемые буферы; PDF-анализ больше не делает полную lower-копию 16 МиБ sample (имена PDF/ObjStm/FlateDecode распознаются одним проходом без аллокаций).
- Бенчмарк `BenchmarkScanCleanText64MiB` (Go 1.27.5, setup вне таймера, `-benchtime=1x -benchmem`): **~0.236 s/op, ~284 MB/s, 17 831 888 B/op, 29 allocs/op** (в 0.3.0: ~0.278 s/op, 241 MB/s, 17 831 952 B/op, 32 allocs/op; baseline 0.3.0 A: 0.335 s, 200.5 MB/s, 306 MB/op, 1.72M allocs).
- Устойчивость: исправлен бесконечный цикл на `Reader` с `(0, nil)` (`io.ErrNoProgress`); добавлены тесты мутаций валидных PDF/CFB/OOXML/PE/ELF, `FuzzScanAVInput`, отмена посреди потока, parallel/pooled сканы; `engine/archive` получил exact-short-read проверки (`readAtFull`) и тесты мутаций/усечений/ctx/симлинков.
- Проверки: `go vet ./av ./archive`, `go test -count=1 ./av ./archive` — PASS; FP/EICAR-совместимость подтверждается Fawusk `fawusk.verify`/`fawusk.fpCheck` (EICAR 100, FP clear 0).
