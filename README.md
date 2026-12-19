# Fawusk — alpha 0.9.2

**A minimal local Windows archiver being developed as a competitor to WinRAR and 7-Zip.** Early alpha; no demonstrated speed/compression/security superiority. Test on copies of important files.

## English

### New in alpha 0.9.2 — CustomAV update #2: coverage and streaming rules
- CustomAV reports now include additive per-file and aggregate `coverage` metadata: `status` (`full`/`partial`/`none`), `identity`, `content_rules`, `bytes_total`, `bytes_analyzed` and `skipped_type` with approved reasons (`content_prefix_only`, `pe_structure_prefix`, `nested_archive_over_limit`, `nested_container_unsupported`, `script_prefix`/`text_prefix`, `scan_cancelled`, `file_limit`/`byte_limit`/`nested_limit`/`depth_limit`, `parse_error`).
- Invariant: `clear` is possible only when `coverage.status` is `full` and the scan is complete. Partial/none files and archives are never shown as clear or permitted automatically, even if a legacy or aggregate field says otherwise. Legacy reports without `coverage` remain readable and keep their previous state logic.
- Streaming byte rules for large files: signatures (`contains`/regex), script/PE/PDF/ELF/text terms, URLs (64-finding non-blocking cap per file), long base64 and embedded-PE hints run over **every byte** in one reused bounded window (256 KiB overlap + 1 MiB chunk). The 16 MiB content-rule cap and the 2 MB script / 10 MB text cut-offs are removed: large data, text and script files are now `full` / `all_bytes`.
- Structural limits stay honest: PE files over 16 MiB are `partial` with `pe_structure_prefix` (byte rules still cover all bytes; PE structure/imports are parsed from the first 16 MiB only); nested ZIP/FAW members over 16 MiB are not decoded → `partial` / `nested_archive_over_limit`; RAR/7z/TAR/gzip/bzip2/xz → `nested_container_unsupported`; large Java `.class` deep parsing → `content_prefix_only`. Global quotas are unchanged.
- The report summary and GUI show coverage (`Покрытие: …` / `Coverage: …`), translated RU/EN. JSON export remains the default and is unencrypted; encrypted reports (FAWSEC1) from alpha 0.9.1 are retained.
- Known limits: regex signatures over 16 MiB are matched per window (anchored `^`/`$` or matches longer than the overlap at a window boundary can differ from whole-file matching). Nested archives over 16 MiB are still not unpacked (streaming nested extraction is future work).

### Retained from alpha 0.9.1
- CustomAV encrypted reports (FAWSEC1): menu items “Save encrypted CustomAV report…” (id 1015) and “Open encrypted report…” (id 1016) with the `FawuskReportPasswordWindow` password dialog; CLI `--report-encrypted` / `--decrypt-report`. Format: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, key via PBKDF2-HMAC-SHA256 (200,000 iterations); password is never stored. Ordinary JSON report export is unchanged and unencrypted.

### Retained from alpha 0.9
- Native file-table context menu: Pack selected, Extract selected, Open/Preview, Properties and Copy name.
- Selective extraction writes only chosen files/folders while decoding/checking/scanning the whole outer archive. Unselected threats or corruption can still block publication. Empty selected folders are preserved; names and safe archive structure are retained.
- Asynchronous packing summary: selected/current scope, recursive file/folder counts, original data size, format and destination. Packing replans/rechecks sources; summary is not a guarantee against later file changes.
- An unchecked-by-default **Skip CustomAV scan when creating this archive** checkbox, plus a default-No risk confirmation. No global antivirus switch or persisted risk grant.
- Progress displays stage, stage elapsed time, known processed/total bytes and measured average rate/approximate remaining stage time only after adequate recent samples. No guessed ETA for metadata preparation or final saving; stage percentages are not whole-operation completion.
- Selection remains visible across status refreshes and follows names across sorting. Ctrl/Shift and Ctrl+A multi-selection are supported.
- Cached file-state aggregation and indexed selection matching avoid repeated whole-report/whole-selection scans. Indexed byte-progress notifications are throttled.
- Local reproducible timings/memory observations in [performance notes](docs/PERFORMANCE.md). Only 2 vCPU were available; actual four-core/Windows performance remains unmeasured.

### Retained from alpha 0.8
- **Settings…** in the **…** menu, in a compact native Windows dialog.
- CPU budget: **Auto (up to 4), 1, 2 or 4**. Applied to Go execution and the existing codec scheduler, respecting available CPU budgets and archive group count. At most three codec workers, reserving one CPU slot for I/O/hash.
- Memory budget: **256 / 512 / 1024 / 2048 MiB**, default 512 MiB. Applied to the Go runtime soft memory limit and conservative codec scheduling.
- **RU / EN** switch at the top, with saved language preference. Controls, menus, system progress/errors and report headings are translated; paths/names/content are not.
- Settings persist per user between launches. Source-only package excludes EXE, compiled resources, PDFs, logs, screenshots, cover and demo archives. Duplicate earlier reference engines were removed after byte comparison.

### Resource settings: not hard process limits
Memory is a **soft Go-memory budget**, not an OS working-set/RSS ceiling. Native Windows memory, live allocations, decoder/catalogue buffers and runtime overhead can exceed it. Lower budgets reduce codec concurrency with a conservative estimate (128 MiB reserve + 128 MiB/worker), not exact allocation accounting. CPU is not physical-core affinity or a cap on OS thread count. Each window/process has its own budget; existing other windows retain their loaded preferences. Lower values can reduce speed. No new throughput or peak-RSS benchmark is claimed.

Settings/language are disabled during work. Save applies to this instance and later launches; Defaults resets resource choices without changing language. Preferences normally use `%APPDATA%\Fawusk\settings.json`. Invalid, oversized or unsupported preferences fall back to defaults with a GUI warning; they are not silently overwritten. No passwords, archive content or antivirus consent are saved there. Language switching preserves current path, compression selections and security state/consent. Technical findings already stored can retain their original language; machine JSON identifiers are stable. See [settings details](docs/SETTINGS.md).

### Security scope — please read
Green means **no positive indicators under these static rules**, not virus-free. Red blocks operations by default; an explicit archive-scoped risk exception can enable extraction and permitted previews. Yellow review requires GUI confirmation. EICAR is a harmless test detection, not real malware. Grey/failed/partial scanning never becomes green or grants whole-archive approval. Limited analysis of an otherwise intact fully decoded archive can be overridden explicitly; corrupt/encrypted/unsafe paths, structural quotas and partial-only approval cannot. GUI archive creation scans by default; explicitly checking Skip CustomAV and confirming the risk skips this analysis for that operation. CLI secure packing remains strict. Originals are neither executed nor deleted/uploaded. Scanner is not a sandbox or a replacement for Defender.

**CustomAV byte rules stream over every byte** with bounded memory (window ≤ 256 KiB overlap + 1 MiB chunk, independent of file size), so large data/text/script files are fully byte-scanned. A 16 MiB sample is kept for deep parsing (identity, exact signatures, PE headers/imports, Java constant pool, nested ZIP/FAW decoding). Structural limits remain: PE structure/imports only from the first 16 MiB (`pe_structure_prefix`); nested ZIP/FAW over 16 MiB are not unpacked (`nested_archive_over_limit`); RAR/7z/TAR/gzip/bzip2/xz are unsupported (`nested_container_unsupported`); large `.class` deep parsing is prefix-only (`content_prefix_only`). A large PE or nested archive/container can therefore still make the whole archive incomplete and blocked by default; accepting the risk does not make their scan complete. Additional bounds: 10,000 scanned file records, 20 GiB cumulative data, 1 GiB nested decoded bytes, depth 3 and 10-minute deadline. Nested unsupported containers and unported/unknown threats remain limitations.

The embedded signature database contains **EICAR only**, not a real-malware corpus. Detection otherwise uses explainable heuristics; legitimate scripts/installers/command documentation can produce false positives. A sidecar `customav_signatures.json` supplements the database; invalid rules fail closed. This is an **adapted port**, not byte-identical feature parity with every Python reference rule. See [CustomAV integration and limits](docs/CUSTOMAV.md) for preserved rules and omitted entropy/packer/manifest/reputation features. Full security scanning decodes data and adds latency; earlier speed figures are not benchmarks of this path.

### Size and date semantics
Archive Size is the **original/uncompressed file size**, not its individual compressed contribution inside a shared solid group. Folders and unknown values show `—`. Size units use 1024 bytes (`КБ`, `МБ`, `ГБ`); values are rounded for display, and tiny nonzero files are distinguished from zero. Modification dates are displayed in the **computer's local time**, to minute precision; archive records retain their available seconds. Missing dates and implicit ZIP/FAW parent-directory dates are not invented.

The filesystem summary adds known **regular-file sizes directly in the current folder**; it does not recursively scan folders or include directory-allocation bytes. Files and folders are counted separately. Archive data totals add regular-file bytes, not empty-directory metadata. Empty-folder records necessarily occupy some bytes in the archive format: excluding them from payload totals is not a claim of zero archive overhead.

### Download and use
Windows 10/11 **x64**. Download `Fawusk-alpha-0.9.2.exe` from Releases and run it. No installer, .NET/Mono or administrator rights. EXE is unsigned: check its SHA-256 and source; do not disable antivirus globally.

Use **Открыть…** or drag/drop one path. Additional paths open separate windows. Double-click folders to navigate. Choose FAW 3 Recommended / FAW 2 Classic / FAW 1 Compatibility / ZIP and Fast / Good / Maximum, then **Упаковать**. Open an archive and select **Распаковать…** to create a new directory. Source files and existing output files are not overwritten. Ordinary single files retain their path-only view and open through the Windows association.

Click Name/Size/Date to toggle sorting. Open a permitted archived photo, video, audio or document with a double-click: only the selected file is written under its private Temp content directory and then opened by your installed associated application. Executables, scripts, shortcuts, macro documents and recognised disguised executable names/signatures are blocked for archive preview. Unsupported files require normal extraction and your own safety assessment; extraction never automatically launches them. External viewers must be trusted and updated: this is **not antivirus or a sandbox**.

### Compatibility, ZIP limits and safety
Reads FAW 1/2, continuous alpha 0.3 FAW 3, indexed alpha 0.4/0.5 FAW 3 and ZIP. Writes FAW 1/2/3 and ZIP. The indexed FAW 3 flags=1 wire format is unchanged; alpha 0.4/0.5 can read alpha 0.8 archives. Alpha 0.3 cannot read indexed FAW 3.

**Not every ZIP variant is supported.** Password/encrypted ZIP (including AES), multi-volume ZIP, Deflate64, ZIP-LZMA and other unimplemented methods are rejected explicitly. Legacy encodings other than CP437 are not guessed; UTF-8 or Unicode Path metadata is preferred. Zstandard window/memory is bounded to 64 MiB for ZIP. Unknown/corrupt/unsafe archives do not become trusted just because their catalogue opens. File CRC for ZIP and SHA-256/CRC for FAW detect corruption, not malware or authorship. Full extraction uses a staged new directory and checks file contents before publication.

Limits: 100,000 paths, 8 GiB/file, 20 GiB uncompressed total, bounded catalogue/names and decoder memory, 1 GiB/preview. Links/reparse points, device files, ACLs, alternate data streams and hard-link identity are unsupported. RAR, 7z, encryption and archive editing remain unimplemented. This is not a full Windows Explorer or system-backup replacement.

### Temp and resource use
Alpha 0.5's owned Temp cleanup is retained: normal close removes preview roots, a windowless helper retries Windows deletion locks for up to two minutes after owner exit, and a later launch attempts marked-orphan recovery. Other Temp data and live windows' roots are not deleted. Locked files, crashes/permissions/helper failure can leave data; instant or forensic deletion cannot be guaranteed. Old unmarked `Fawusk-view-*` directories require manual cleanup after closing viewers. See [Temp lifecycle](docs/TEMP_CLEANUP.md).

FAW 3 retains capped codec scheduling (up to three workers with a four-core CPU budget) and reused buffers. This release adds workflow/UI improvements without changing the archive format; no physical four-core performance or peak-RSS benchmark is claimed. The archiver has no telemetry/network/update client; an external viewer may have its own network behaviour.

### Build and checks
Go 1.25+; release built with Go 1.27.5. Initial dependency/resource-tool downloads need internet.
```sh
go test ./...
go test -race ./...    # supported host with C toolchain
go vet ./...
sh build.sh            # cross-build Windows x64 EXE
```
Windows:
```powershell
.\build.ps1
$env:FAWUSK_GUI_EXE = (Resolve-Path .\dist\Fawusk-alpha-0.9.2.exe).Path
go test -v ./...
```

Tests include independent Python-produced ZIP fixtures, ZIP64, BZip2/Zstandard, comments/names, metadata dates/sizes, empty items, CRC failure, unsafe paths and native table navigation/saving. Windows executable checks run on real Windows and Wine. See [testing notes](docs/TESTING.md),  [ZIP behaviour](docs/ZIP_SUPPORT.md). Independent audit and DPI/installed-viewer tests remain necessary.

MIT source; [third-party licences](THIRD_PARTY_NOTICES.md). [Indexed FAW 3 specification](docs/FAW_V3_INDEXED.md).

---

## Русский

**Fawusk — минималистичный архиватор для Windows, который мы развиваем как конкурента WinRAR и 7-Zip.** Пока это альфа; превосходство не заявляем.

### Новое в alpha 0.9.2 — обновление CustomAV #2: покрытие и потоковые правила
- В отчётах CustomAV появились аддитивные поля `coverage` для каждого файла и агрегат по архиву: `status` (`full`/`partial`/`none`), `identity`, `content_rules`, `bytes_total`, `bytes_analyzed` и `skipped_type` с утверждёнными причинами (`content_prefix_only`, `pe_structure_prefix`, `nested_archive_over_limit`, `nested_container_unsupported`, `script_prefix`/`text_prefix`, `scan_cancelled`, `file_limit`/`byte_limit`/`nested_limit`/`depth_limit`, `parse_error`).
- Инвариант: `clear` возможен только когда `coverage.status = full` и проверка завершена. Частично или не проверенные файлы и архивы никогда не показываются зелёными и не разрешаются автоматически. Старые отчёты без `coverage` по-прежнему читаются и работают по прежней логике.
- Потоковые byte-правила для больших файлов: сигнатуры (`contains`/regex), термины скриптов/PE/PDF/ELF/текста, URL (лимит 64 находки на файл, неблокирующий), длинный base64 и подсказки встроенного PE проверяют **каждый байт** в одном переиспользуемом окне (перекрытие 256 КиБ + чанк 1 МиБ). Лимит правил 16 МиБ и отсечки 2 МБ для скриптов / 10 МБ для текста сняты: большие data-, текстовые и скриптовые файлы теперь `full` / `all_bytes`.
- Структурные ограничения остаются честными: PE больше 16 МиБ — `partial` с `pe_structure_prefix` (byte-правила покрывают все байты, но структура/импорты PE разбираются только из первых 16 МиБ); вложенные ZIP/FAW больше 16 МиБ не распаковываются → `partial` / `nested_archive_over_limit`; RAR/7z/TAR/gzip/bzip2/xz → `nested_container_unsupported`; глубокий разбор крупного Java `.class` → `content_prefix_only`. Глобальные квоты не изменились.
- Сводка отчёта и GUI показывают покрытие (`Покрытие: …` / `Coverage: …`), переведено RU/EN. Обычный JSON-экспорт остаётся по умолчанию и не шифруется; зашифрованные отчёты (FAWSEC1) из alpha 0.9.1 сохранены.
- Известные границы: regex-сигнатуры для файлов больше 16 МиБ проверяются по окнам (якоря `^`/`$` или совпадения длиннее перекрытия на границе окна могут отличаться от проверки по всему файлу). Вложенные архивы больше 16 МиБ по-прежнему не распаковываются — потоковая распаковка вложенных архивов в планах.

### Сохранено из alpha 0.9.1
- Зашифрованные отчёты CustomAV (FAWSEC1): пункты меню «Сохранить зашифрованный отчёт CustomAV…» (id 1015) и «Открыть зашифрованный отчёт…» (id 1016) с окном ввода пароля `FawuskReportPasswordWindow`; CLI `--report-encrypted` / `--decrypt-report`. Формат: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, ключ через PBKDF2-HMAC-SHA256 (200 000 итераций); пароль не сохраняется. Обычный JSON-экспорт не изменился и не шифруется.

### Сохранено из alpha 0.9
- Контекстное меню таблицы: упаковка/распаковка выбранного, открытие/просмотр, свойства и копирование имён.
- Выборочная распаковка файлов и папок. На диск попадает только выбранное, но весь архив всё равно читается, проверяется на повреждения и сканируется. Угроза в невыбранном файле тоже может блокировать результат.
- Сводка упаковки: источник, рекурсивное количество файлов/папок, исходный размер, формат и путь сохранения. Подготовка сводки выполняется в фоне с отменой.
- Флажок пропуска CustomAV при создании выключен по умолчанию; включение требует отдельного подтверждения. Глобального отключения антивируса нет.
- Прогресс: этап, время этапа, известные байты, средняя скорость и приблизительное оставшееся время этапа при достаточных свежих данных. Для подготовки и сохранения время окончания не выдумывается.
- Выделение сохраняется при обновлении статуса и сортировке; Ctrl/Shift и Ctrl+A.
- Убраны повторные переборы отчёта при рисовании строк; обработка большого выделения индексирована; частота уведомлений ограничена.
- Замеры и ограничения — [docs/PERFORMANCE.md](docs/PERFORMANCE.md). Среда имеет 2 vCPU; испытания на реальных четырёх ядрах и Windows ещё нужны.

### Сохранено из alpha 0.8
- **«…» → «Настройки…»**: компактное нативное окно в прежнем стиле.
- CPU: **Авто (до 4), 1, 2 или 4 потока**; настройка подключена к Go и планировщику кодеков, а не просто нарисована.
- Память: **256, 512, 1024 или 2048 МиБ**, по умолчанию 512. Используются мягкий лимит Go и снижение параллельности при меньшем бюджете.
- Сверху **RU / EN**, с сохранением выбора между запусками. Пути, имена и содержимое файлов не переводятся; текущий путь и сжатие не сбрасываются.
- Исходники очищены от EXE, PDF, логов, демонстрационных архивов и картинок релиза. README обновлён, copyright/лицензии сохранены.

### Важно про ограничения ресурсов
Это **не жёсткий предел всей ОЗУ процесса**: память Windows, декодеров и живых объектов может превышать бюджет. CPU — не привязка к физическим ядрам и не предел потоков ОС. Настройки действуют на каждое окно отдельно; низкие значения могут снизить скорость. Во время работы настройки и язык недоступны. «По умолчанию» сбрасывает ресурсы, сохраняя язык. Повреждённый файл настроек даёт предупреждение и безопасные значения по умолчанию. CustomAV, проверки целостности, квоты и очистка Temp не отключаются.

### Обязательно учитывайте
Зелёный статус — «Угрозы не обнаружены», не гарантия отсутствия вирусов. Красный блокирует операции по умолчанию; «Всё равно» позволяет явно принять риск для структурно целого архива. Жёлтые предупреждения требуют подтверждения пользователя. EICAR — отдельная тестовая сигнатура, не настоящий вирус. Неполная проверка не становится зелёной. Ограниченность анализа целого архива можно принять на свой риск; повреждение, шифрование, опасные пути, превышение структурных лимитов и проверку только одного файла обойти нельзя. При упаковке сводка содержит выключенный по умолчанию флажок «Пропустить проверку CustomAV при создании». Пропуск требует отдельного подтверждения риска и действует только на эту операцию. При последующем открытии и распаковке проверка включена; пропуск не означает отсутствие угроз. Проверки путей, ссылок, лимитов и целостности не отключаются.

**Потоковые byte-правила CustomAV проверяют каждый байт** с ограниченной памятью (окно ≤ 256 КиБ перекрытия + чанк 1 МиБ, независимо от размера файла), поэтому большие data-, текстовые и скриптовые файлы проверяются полностью. 16 МиБ sample сохраняются для глубокого разбора (идентификация формата, точные сигнатуры, заголовки/импорты PE, constant pool Java, распаковка вложенных ZIP/FAW). Структурные ограничения остаются: структура/импорты PE — только из первых 16 МиБ (`pe_structure_prefix`); вложенные ZIP/FAW больше 16 МиБ не распаковываются (`nested_archive_over_limit`); RAR/7z/TAR/gzip/bzip2/xz не поддерживаются (`nested_container_unsupported`); глубокий разбор крупного `.class` — только префикс (`content_prefix_only`). Поэтому большой PE или вложенный архив/контейнер всё ещё могут сделать архив неполностью проверенным и заблокировать операцию по умолчанию; принятие риска не делает их проверку полной. Лимиты: 10 000 файлов, 20 ГиБ суммарных данных, 1 ГиБ вложенных данных, глубина 3 и 10 минут. Некоторые контейнеры и разновидности ZIP не поддерживаются.

В базе по умолчанию только EICAR; прочие находки — эвристики либо добавленные сигнатуры. Возможны ложные срабатывания на законные программы, скрипты и тексты. Неподдерживаемая база правил не выдаёт безопасный результат. Отличия от Python-оригинала, неперенесённые функции и политика описаны в `docs/CUSTOMAV.md`; оригинал сохранён в `reference/customav/`.

Проверка декодирует данные и добавляет время открытия/упаковки. Старые показатели скорости к новому полному пути проверки не относятся. Это не Defender, не песочница и не средство гарантированного выявления неизвестных вирусов. Оригиналы не удаляются, файлы никуда не отправляются и сканером не запускаются.

### Запуск
Windows 10/11 x64. EXE без установки, .NET/Mono, Python и администратора; не подписан — сверяйте SHA-256. «Открыть…» → дождаться CustomAV → просмотреть отчёт → распаковать в новую папку. Источники и существующие назначения не перезаписываются. Просмотр разрешённых документов/медиа использует выбранное извлечение в свой Temp и установленное приложение Windows, которое не изолируется.

Размер в архиве — исходные байты файла; для папок/неизвестных значений «—». Даты — локальное время компьютера. Пустые файлы и папки сохраняются; папки не добавляются к сумме файловых данных. Стандартные ZIP Store/Deflate/BZip2/Zstandard и ZIP64 читаются; пароль/AES, многотомные ZIP, Deflate64/ZIP-LZMA, RAR/7z, шифрование и редактирование не реализованы.

FAW-формат не менялся: читаются старые FAW 1/2/3; индексированный FAW 3 совместим с alpha 0.4–0.6. Очистка своего Temp сохранена и остаётся ограниченной/best-effort при блокировках или сбоях. Ссылки/junction/ACL/альтернативные потоки не сохраняются.

Сборка: Go 1.25+; `sh build.sh` или `./build.ps1`. Тесты: `go test ./...`, `go test -race ./...`, `go vet ./...`. Windows EXE проверяется через Wine, не настоящую Windows; независимый аудит и реальные аппаратные тесты ещё нужны. Подробности в `docs/TESTING.md`. Тестируйте на копиях.

MIT includes warranty/liability disclaimers, not universal legal immunity. CustomAV Faw Edition is included under its supplied MIT licence (Copyright 2026 CustomAV Project); the full licence and upstream notice are preserved in docs/licenses/ and reference/customav_faw_edition/. See THIRD_PARTY_NOTICES.md.

MIT содержит отказ от гарантий, но не даёт безусловного юридического иммунитета. CustomAV Faw Edition включён по переданной лицензии MIT (Copyright 2026 CustomAV Project). Полный текст и NOTICE сохранены в docs/licenses/ и reference/customav_faw_edition/; см. THIRD_PARTY_NOTICES.md.

## Source-only distribution / Архив только исходников
This archive contains code, tests, build resources, licences and text documentation only. No EXE, compiled resources, release cover/screenshots, PDF, logs or demo archives. Original independent ZIP fixture bytes are preserved as Base64 test source literals in archive_fixtures_test.go and materialised only in test-owned temporary directories. winres/icon*.png are required build assets, not release artwork.

В архиве только код, тесты, ресурсы сборки, лицензии и текстовая документация. EXE, скомпилированные ресурсы, обложки, скриншоты, PDF, логи и демонстрационные архивы исключены. Тестовые ZIP хранятся как строковые данные в исходнике теста; иконки winres нужны для сборки приложения.
