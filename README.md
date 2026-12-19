# Fawusk — alpha 0.10

**A minimal local Windows archiver being developed as a competitor to WinRAR and 7-Zip.** Early alpha; no demonstrated speed/compression/security superiority. Test on copies of important files.

## English

### New in alpha 0.10 — native RAR/7z/ISO/TAR readers, CustomAV false-positive hardening (#3), refreshed interface

- **External archives are opened natively inside Fawusk** — no WinRAR, 7-Zip, UnRAR, `tar` or other external program is started or required:
  - **RAR** 1.5–4.x and RAR 5.x (stored and compressed entries, solid archives, multi-volume `.partN.rar` / `.partNN.rar` series).
  - **7z** (Copy, LZMA, LZMA2, BCJ/BCJ2, Delta, PPMd, Deflate, BZip2, Brotli, LZ4, Zstandard; multi-volume `.7z.001`).
  - **ISO 9660** images with Joliet long/Unicode names and Rock Ridge (`NM`) names; multi-extent files.
  - **TAR** and compressed streams: gzip, bzip2, xz and zstd. `.tar.gz`/`.tgz`/`.tar.xz`/`.tar.bz2`/`.tar.zst` are listed as the TAR inside; a compressed non-TAR file (for example `notes.txt.gz`) is exposed as one entry named without the suffix (`notes.txt`).
  - They use the same list, sorting, preview, full and selective extraction, path/limit checks and CustomAV scan as FAW/ZIP. External formats are **read-only** (Fawusk still creates FAW and ZIP only). Password-protected RAR/7z archives, symlinks/special files and unsafe paths are rejected explicitly. Details and limits: [docs/ARCHIVE_FORMATS.md](docs/ARCHIVE_FORMATS.md).
- **CustomAV update #3 — false-positive hardening.** The engine stopped treating bare keyword mentions as malware, without any file-name allowlist and without removing terms from the dictionary:
  - `HIGH_RISK_TEXT` (45, malware) now fires only on a command combination: `powershell`/`pwsh` with `-enc`/`-encodedcommand`/hidden window, `IEX`/`Invoke-Expression` with a downloader/base64/URL, `FromBase64String` plus execution, `certutil -urlcache`/`-decode`, `bitsadmin /transfer`, `mshta` + URL, `reg add … Run`/`schtasks` + script/download, `curl`/`wget` piped to a shell, `cmd /c` + interpreter, `regsvr32 /i:http`, `wmic process call create`, miner command lines, etc. In plain text/docs such a combination counts only at a command position (start of a line or a shell prompt); a mention in the middle of a prose sentence or a comma/semicolon-separated list of indicators is not a finding. Scripts use the same patterns without that restriction.
  - In source-code files (`.go`, `.py`, `.js`-like and similar) comments and string/raw/triple-quoted literals are masked as data, so term tables, test fixtures and documentation strings no longer score as malicious; in scripts string literals are not masked, but comments (line and `<# #>`/`/* */` blocks) are ignored. `SCRIPT_FILE` (a finding for merely being a `.sh`/`.ps1`) was removed; `SCRIPT_CAPABILITY`: 45 malware for command combinations or a download command plus a URL in the script; a long base64 string without execution is review-only (15), not malware; a bare `http(s)://` or NUL byte is not a signal.
  - `UNEXPECTED_URL`/`PDF_EXTERNAL_URL` (review) only flag suspicious hosts: IP literals, numeric hosts, `xn--` punycode, `.onion`/`.i2p`/`.bit`, known shorteners. Ordinary domains such as `github.com`, `example.org`, `apache.org` or `json-schema.org` are not findings. The non-blocking 64-URL-per-file cap is unchanged.
  - `NESTED_EXECUTABLE` inside a nested ZIP applies to PE extensions only; scripts inside nested ZIPs are evaluated by capability rules.
  - Check: scanning Fawusk's own source archive (147 files, ~1.2 MB, including tests, docs, term tables and new readers) gives **clear, score 0, 0 findings, coverage full 147/147**; EICAR and real command patterns (for example `powershell -encodedcommand …`, `curl … | sh`, `certutil -urlcache -f`, `mshta http://…`, `reg add Run` + download) still block. Heuristics remain heuristics: false positives/negatives are possible, and this is not a commercial antivirus.
- **Refreshed interface** (same single-path workflow, control behavior and menu items):
  - vector Fawusk logo in the header, larger title;
  - flat owner-drawn buttons: accent-filled primary actions ("Упаковать"/"Распакуть…") and white outlined secondary buttons with pressed, focused and disabled states;
  - rounded CustomAV status card painted behind the transparent status text with the same clear/review/blocked/incomplete color logic;
  - accent-blue progress bar, soft blue selection tint, muted secondary captions, taller rows;
  - on Windows 11: rounded window corners and title bar color blended with the app background; Windows 10 keeps the standard title bar (unsupported attributes are ignored).
- **Retained from alpha 0.9.2** — CustomAV update #2: per-file and aggregate `coverage` (`status` `full`/`partial`/`none`, `identity`, `content_rules`, `bytes_total`, `bytes_analyzed`, `skipped_type`), `clear` only when `coverage.status = full` and the scan is complete, streaming byte rules over every byte (256 KiB overlap + 1 MiB chunk) with the 16 MiB byte-rule cap and 2 MB/10 MB script/text cut-offs removed, honest structural limits (`pe_structure_prefix`, `nested_archive_over_limit`, `nested_container_unsupported`, `content_prefix_only`), coverage line in the report summary and GUI, RU/EN strings. Ordinary JSON report export remains the default and is unencrypted.

### Retained from alpha 0.9.1
- CustomAV encrypted reports (FAWSEC1): menu items “Save encrypted CustomAV report…” (id 1015) and “Open encrypted report…” (id 1016) with the `FawuskReportPasswordWindow` password dialog; CLI `--report-encrypted` / `--decrypt-report`. Format: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, key via PBKDF2-HMAC-SHA256 (200,000 iterations); password is never stored. Ordinary JSON report export is unchanged and unencrypted.
- Known limit: the password GUI dialog `FawuskReportPasswordWindow` (menu 1015/1016) has not been covered by automated tests and requires manual checking on real Windows.

### Retained from alpha 0.9
- Native file-table context menu: Pack selected, Extract selected, Open/Preview, Properties and Copy name.
- Selective extraction writes only chosen files/folders while decoding/checking/scanning the whole outer archive. Unselected threats or corruption can still block publication. Empty selected folders are preserved; names and safe archive structure are retained.
- Asynchronous packing summary: selected/current scope, recursive file/folder counts, original data size, format and destination. Packing replans/rechecks sources; summary is not a guarantee against later file changes.
- An unchecked-by-default **Skip CustomAV scan when creating this archive** checkbox, plus a default-No risk confirmation. No global antivirus switch or persisted risk grant.
- Progress displays stage, stage elapsed time, known processed/total bytes and measured average rate/approximate remaining stage time only after adequate recent samples. No guessed ETA for metadata preparation or final saving; stage percentages are not whole-operation completion.
- Selection remains visible across status refreshes and follows names across sorting. Ctrl/Shift and Ctrl+A multi-selection are supported.
- Cached file-state aggregation and indexed selection matching avoid repeated whole-report/whole-selection scans. Indexed byte-progress notifications are throttled.
- Local reproducible timings/memory observations: [docs/PERFORMANCE.md](docs/PERFORMANCE.md).

### Retained from alpha 0.8
- **Settings…** in the **…** menu, in a compact native Windows dialog.
- CPU budget: **Auto (up to 4), 1, 2 or 4**. Memory budget: **256 / 512 / 1024 / 2048 MiB**, default 512 MiB. Applied to the Go runtime soft memory limit and conservative codec scheduling.
- **RU / EN** switch at the top, with saved language preference. Controls, menus, system progress/errors and report headings are translated; paths/names/content are not.
- Settings persist per user between launches. Source-only package excludes EXE, compiled resources, PDFs, logs, screenshots, cover and demo archives.

### Resource settings: not hard process limits
Memory is a **soft Go-memory budget**, not an OS working-set/RSS ceiling. Native Windows memory, live allocations, decoder/catalogue buffers and runtime overhead can exceed it. Lower budgets reduce codec concurrency with a conservative estimate (128 MiB reserve + 128 MiB/worker), not exact allocation accounting. CPU is not physical-core affinity or a cap on OS thread count. Each window/process has its own budget; existing other windows retain their loaded preferences. Lower values can reduce speed. No new throughput or peak-RSS benchmark is claimed.

Settings/language are disabled during work. Save applies to this instance and later launches; Defaults resets resource choices without changing language. Preferences normally use `%APPDATA%\Fawusk\settings.json`. Invalid, oversized or unsupported preferences fall back to defaults with a GUI warning; they are not silently overwritten. No passwords, archive content or antivirus consent are saved there. Language switching preserves current path, compression selections and security state/consent. Technical findings already stored can retain their original language; machine JSON identifiers are stable. See [settings details](docs/SETTINGS.md).

### Security scope — please read
Green means **no positive indicators under these static rules**, not virus-free. Red blocks operations by default; an explicit archive-scoped risk exception can enable extraction and permitted previews. Yellow review requires GUI confirmation. EICAR is a harmless test detection, not real malware. Grey/failed/partial scanning never becomes green or grants whole-archive approval. Limited analysis of an otherwise intact fully decoded archive can be overridden explicitly; corrupt/encrypted/unsafe paths, structural quotas and partial-only approval cannot. GUI archive creation scans by default; explicitly checking Skip CustomAV and confirming the risk skips this analysis for that operation. CLI secure packing remains strict. Originals are neither executed nor deleted/uploaded. Scanner is not a sandbox or a replacement for Defender.

**CustomAV byte rules stream over every byte** with bounded memory (window ≤ 256 KiB overlap + 1 MiB chunk, independent of file size), so large data/text/script files are fully byte-scanned. A 16 MiB sample is kept for deep parsing (identity, exact signatures, PE headers/imports, Java constant pool, nested ZIP/FAW decoding). Structural limits remain: PE structure/imports only from the first 16 MiB (`pe_structure_prefix`); nested ZIP/FAW over 16 MiB are not unpacked (`nested_archive_over_limit`); nested RAR/7z/TAR/gzip/bzip2/xz members are unsupported by the scanner (`nested_container_unsupported`), nested zstd streams (`.zst`) are not recognised as a separate container and are scanned as ordinary data; large `.class` deep parsing is prefix-only (`content_prefix_only`). Top-level RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd archives **are** scanned natively entry by entry. A large PE or nested archive/container can therefore still make the whole archive incomplete and blocked by default; accepting the risk does not make their scan complete. Additional bounds: 10,000 scanned file records, 20 GiB cumulative data, 1 GiB nested decoded bytes, depth 3 and 10-minute deadline. Nested unsupported containers and unknown threats remain limitations.

The embedded signature database contains **EICAR only**, not a real-malware corpus. Detection otherwise uses explainable heuristics; since alpha 0.10 the heuristic rules are context-aware (command combinations, masked comments/string literals in source code, suspicious-host URL criteria), but legitimate scripts/installers/command lines can still produce false positives and obfuscated or novel threats can be missed. A sidecar `customav_signatures.json` supplements the database; invalid rules fail closed. This is an **adapted port**, not byte-identical feature parity with every Python reference rule. See [CustomAV integration and limits](docs/CUSTOMAV.md). Full security scanning decodes data and adds latency.

### Size and date semantics
Archive Size is the **original/uncompressed file size**, not its individual compressed contribution inside a shared solid group. Folders and unknown values show `—`. A single compressed stream (`.gz`/`.bz2`/`.xz`/`.zst` file) also shows `—` until unpacked because its trailer size is not trusted as a catalogue value. Size units use 1024 bytes (`КБ`, `МБ`, `ГБ`); values are rounded for display, and tiny nonzero files are distinguished from zero. Modification dates are displayed in the **computer's local time**, to minute precision; archive records retain their available seconds. Missing dates and implicit parent-directory dates are not invented.

The filesystem summary adds known **regular-file sizes directly in the current folder**; it does not recursively scan folders or include directory-allocation bytes. Files and folders are counted separately. Archive data totals add regular-file bytes, not empty-directory metadata. Empty-folder records necessarily occupy some bytes in the archive format: excluding them from payload totals is not a claim of zero archive overhead.

### Download and use
Windows 10/11 **x64**. Download `Fawusk-alpha-0.10.exe` from Releases and run it. No installer, .NET/Mono or administrator rights. EXE is unsigned: check its SHA-256 and source; do not disable antivirus globally.

Use **Открыть…** or drag/drop one path. Additional paths open separate windows. Double-click folders to navigate. Choose FAW 3 Recommended / FAW 2 Classic / FAW 1 Compatibility / ZIP and Fast / Good / Maximum, then **Упаковать**. Open an archive (FAW, ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ, ZST) and select **Распаковать…** to create a new directory. Source files and existing output files are not overwritten. Ordinary single files retain their path-only view and open through the Windows association.

Click Name/Size/Date to toggle sorting. Open a permitted archived photo, video, audio or document with a double-click: only the selected file is written under its private Temp content directory and then opened by your installed associated application. Executables, scripts, shortcuts, macro documents and recognised disguised executable names/signatures are blocked for archive preview. Unsupported files require normal extraction and your own safety assessment; extraction never automatically launches them. External viewers must be trusted and updated: this is **not antivirus or a sandbox**.

### Compatibility, formats and safety
Reads FAW 1/2/3, ZIP, RAR 1.5–5.x, 7z, ISO 9660 (Joliet/Rock Ridge), TAR and gzip/bzip2/xz/zstd streams. Writes FAW 1/2/3 and ZIP. The indexed FAW 3 flags=1 wire format is unchanged; alpha 0.4/0.5 can read current FAW 3 archives and vice versa. External formats are read-only: creating RAR, 7z, ISO or TAR archives and archive encryption are not implemented.

**Not every ZIP variant is supported.** Password/encrypted ZIP (including AES), multi-volume ZIP, Deflate64, ZIP-LZMA and other unimplemented methods are rejected explicitly. Password-protected RAR/7z archives are rejected (no password decryption). Legacy ZIP encodings other than CP437 are not guessed; UTF-8 or Unicode Path metadata is preferred. Zstandard window/memory is bounded to 64 MiB for ZIP. Unknown/corrupt/unsafe archives do not become trusted just because their catalogue opens. File CRC (ZIP/RAR/7z) and SHA-256/CRC (FAW) detect corruption, not malware or authorship. Full extraction uses a staged new directory and checks file contents before publication.

Limits: 100,000 paths, 8 GiB/file, 20 GiB uncompressed total, bounded catalogue/names and decoder memory, 1 GiB/preview; RAR dictionary up to 1 GiB, xz/zstd stream memory bounded. Links/reparse points, device files, ACLs, alternate data streams and hard-link identity are unsupported and archive entries that are links/special files are rejected. This is not a full Windows Explorer or system-backup replacement. See [docs/ARCHIVE_FORMATS.md](docs/ARCHIVE_FORMATS.md), [ZIP behaviour](docs/ZIP_SUPPORT.md).

### Temp and resource use
Alpha 0.5's owned Temp cleanup is retained: normal close removes preview roots, a windowless helper retries Windows deletion locks for up to two minutes after owner exit, and a later launch attempts marked-orphan recovery. Other Temp data and live windows' roots are not deleted. Locked files, crashes/permissions/helper failure can leave data; instant or forensic deletion cannot be guaranteed. Old unmarked `Fawusk-view-*` directories require manual cleanup after closing viewers. See [Temp lifecycle](docs/TEMP_CLEANUP.md).

FAW 3 retains capped codec scheduling (up to three workers with a four-core CPU budget) and reused buffers. This release adds native readers, detector hardening and UI polish without changing the FAW format; no physical four-core performance or peak-RSS benchmark is claimed. The archiver has no telemetry/network/update client; an external viewer may have its own network behaviour.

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
$env:FAWUSK_GUI_EXE = (Resolve-Path .\dist\Fawusk-alpha-0.10.exe).Path
go test -v ./...
```

Tests include independent ZIP fixtures, ZIP64, BZip2/Zstandard, comments/names, metadata dates/sizes, empty items, CRC failure, unsafe paths, native RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd fixtures with round trips and threat blocking (`archive_external_test.go`, `external_fixtures_test.go`), CustomAV false-positive hardening tests (`fp_hardening_test.go`) and native table navigation/saving. Windows executable checks run on real Windows and Wine; interactive GUI tests driven by synthetic mouse messages or legacy save-dialog text injection depend on the Windows/comctl32 build and may be skipped or fail on newer Windows 11 shells without indicating a packing regression. See [testing notes](docs/TESTING.md), [ZIP behaviour](docs/ZIP_SUPPORT.md), [archive formats](docs/ARCHIVE_FORMATS.md). Independent audit and DPI/installed-viewer tests remain necessary.

MIT source; [third-party licences](THIRD_PARTY_NOTICES.md). [Indexed FAW 3 specification](docs/FAW_V3_INDEXED.md).

---

## Русский

**Fawusk — минималистичный архиватор для Windows, который мы развиваем как конкурента WinRAR и 7-Zip.** Пока это альфа; превосходство не заявляем.

### Новое в alpha 0.10 — нативные RAR/7z/ISO/TAR, меньше ложных срабатываний CustomAV (#3), обновлённый интерфейс

- **Внешние архивы открываются нативно внутри Fawusk** — WinRAR, 7-Zip, UnRAR, `tar` и другие внешние программы не запускаются и не нужны:
  - **RAR** 1.5–4.x и RAR 5.x (без сжатия и со сжатием, solid-архивы, многотомные серии `.partN.rar` / `.partNN.rar`).
  - **7z** (Copy, LZMA, LZMA2, BCJ/BCJ2, Delta, PPMd, Deflate, BZip2, Brotli, LZ4, Zstandard; многотомные `.7z.001`).
  - **ISO 9660** с длинными/Unicode-именами Joliet и именами Rock Ridge (`NM`), файлы из нескольких extent'ов.
  - **TAR** и сжатые потоки: gzip, bzip2, xz, zstd. `.tar.gz`/`.tgz`/`.tar.xz`/`.tar.bz2`/`.tar.zst` показываются как TAR внутри; сжатый не-TAR файл (например `notes.txt.gz`) — как одна запись с именем без суффикса (`notes.txt`).
  - Для них работают тот же список, сортировка, просмотр, полная и выборочная распаковка, проверки путей/лимитов и скан CustomAV, что и для FAW/ZIP. Внешние форматы **только для чтения** (Fawusk по-прежнему создаёт только FAW и ZIP). Архивы RAR/7z с паролем, ссылки/специальные файлы и опасные пути отклоняются явно. Подробности и ограничения: [docs/ARCHIVE_FORMATS.md](docs/ARCHIVE_FORMATS.md).
- **Обновление CustomAV #3 — меньше ложных срабатываний.** Движок перестал считать вредоносным простое упоминание ключевого слова — без allowlist по именам файлов и без удаления терминов из словаря:
  - `HIGH_RISK_TEXT` (45, malware) теперь срабатывает только на командную комбинацию: `powershell`/`pwsh` с `-enc`/`-encodedcommand`/скрытым окном, `IEX`/`Invoke-Expression` с загрузчиком/base64/URL, `FromBase64String` + исполнение, `certutil -urlcache`/`-decode`, `bitsadmin /transfer`, `mshta` + URL, `reg add … Run`/`schtasks` + скрипт/загрузка, `curl`/`wget` в конвейере с оболочкой, `cmd /c` + интерпретатор, `regsvr32 /i:http`, `wmic process call create`, командные строки майнеров и т.п. В обычном тексте/документации комбинация учитывается только в командной позиции (начало строки/приглашение); упоминание в середине прозаического предложения или в списке через запятую/`;` — не находка. Скрипты проверяются теми же паттернами без этого ограничения.
  - В файлах исходного кода (`.go`, `.py`, `.js`-подобные и т.п.) комментарии и строковые/raw/triple-литералы маскируются как данные, поэтому таблицы терминов, тестовые фикстуры и строки документации больше не дают malware-баллов; в скриптах строковые литералы не маскируются, но комментарии (строчные и блочные `<# #>`/`/* */`) игнорируются. `SCRIPT_FILE` (находка за сам факт `.sh`/`.ps1`) удалён; `SCRIPT_CAPABILITY`: 45 malware — за командные комбинации или команду загрузки вместе с URL в скрипте; длинный base64 без исполнения — только review (15), не malware; голый `http(s)://` или NUL-байт сигналом не являются.
  - `UNEXPECTED_URL`/`PDF_EXTERNAL_URL` (review) помечают только подозрительные хосты: IP-литералы, числовые хосты, punycode `xn--`, `.onion`/`.i2p`/`.bit`, известные сокращатели. Обычные домены вроде `github.com`, `example.org`, `apache.org`, `json-schema.org` находками не являются. Неблокирующий лимит 64 URL на файл сохранён.
  - `NESTED_EXECUTABLE` во вложенном ZIP применяется только к PE-расширениям; скрипты во вложенных ZIP оцениваются capability-правилами.
  - Проверка: скан собственного архива исходников Fawusk (147 файлов, ~1,2 МБ, включая тесты, документацию, таблицы терминов и новые ридеры) даёт **clear, score 0, 0 находок, покрытие full 147/147**; EICAR и реальные командные паттерны (`powershell -encodedcommand …`, `curl … | sh`, `certutil -urlcache -f`, `mshta http://…`, `reg add Run` + загрузка) по-прежнему блокируются. Эвристики остаются эвристиками: возможны и ложные срабатывания, и пропуски; это не коммерческий антивирус.
- **Обновлённый интерфейс** (прежний однооконный сценарий, поведение элементов и пункты меню сохранены):
  - векторный логотип Fawusk в шапке, более крупный заголовок;
  - плоские owner-draw кнопки: акцентные основные («Упаковать»/«Распаковать…») и белые с тонкой рамкой второстепенные, с состояниями нажатия, фокуса и отключения;
  - скруглённая карточка статуса CustomAV, рисуемая под прозрачным текстом, с прежней логикой цветов clear/review/blocked/incomplete;
  - синяя акцентная полоса прогресса, мягкая синяя подсветка выделения, приглушённые подписи, строки таблицы повыше;
  - в Windows 11 — скруглённые углы окна и цвет заголовка в тон фону приложения; в Windows 10 заголовок остаётся стандартным (неподдерживаемые атрибуты игнорируются).
- **Сохранено из alpha 0.9.2** — CustomAV #2: `coverage` по каждому файлу и агрегат по архиву (`status` `full`/`partial`/`none`, `identity`, `content_rules`, `bytes_total`, `bytes_analyzed`, `skipped_type`), `clear` только когда `coverage.status = full` и проверка завершена, потоковые byte-правила по каждому байту (перекрытие 256 КиБ + чанк 1 МиБ), снятые лимиты byte-правил 16 МиБ и отсечки 2 МБ/10 МБ для скриптов/текста, честные структурные ограничения (`pe_structure_prefix`, `nested_archive_over_limit`, `nested_container_unsupported`, `content_prefix_only`), строка покрытия в сводке отчёта и GUI, переводы RU/EN. Обычный JSON-экспорт по умолчанию не шифруется.

### Сохранено из alpha 0.9.1
- Зашифрованные отчёты CustomAV (FAWSEC1): пункты меню «Сохранить зашифрованный отчёт CustomAV…» (id 1015) и «Открыть зашифрованный отчёт…» (id 1016) с окном ввода пароля `FawuskReportPasswordWindow`; CLI `--report-encrypted` / `--decrypt-report`. Формат: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, ключ через PBKDF2-HMAC-SHA256 (200 000 итераций); пароль не сохраняется. Обычный JSON-экспорт не изменился и не шифруется.
- Известное ограничение: GUI-диалог пароля `FawuskReportPasswordWindow` (меню 1015/1016) не покрыт автотестами и требует ручной проверки на реальной Windows.

### Сохранено из alpha 0.9
- Контекстное меню таблицы: упаковка/распаковка выбранного, открытие/просмотр, свойства и копирование имён.
- Выборочная распаковка файлов и папок. На диск попадает только выбранное, но весь архив всё равно читается, проверяется на повреждения и сканируется. Угроза в невыбранном файле тоже может блокировать результат.
- Сводка упаковки: источник, рекурсивное количество файлов/папок, исходный размер, формат и путь сохранения. Подготовка сводки выполняется в фоне с отменой.
- Флажок пропуска CustomAV при создании выключен по умолчанию; включение требует отдельного подтверждения. Глобального отключения антивируса нет.
- Прогресс: этап, время этапа, известные байты, средняя скорость и приблизительное оставшееся время этапа при достаточных свежих данных. Для подготовки и сохранения время окончания не выдумывается.
- Выделение сохраняется при обновлении статуса и сортировке; Ctrl/Shift и Ctrl+A.
- Убраны повторные переборы отчёта при рисовании строк; обработка большого выделения индексирована; частота уведомлений ограничена.
- Замеры и ограничения — [docs/PERFORMANCE.md](docs/PERFORMANCE.md).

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

**Потоковые byte-правила CustomAV проверяют каждый байт** с ограниченной памятью (окно ≤ 256 КиБ перекрытия + чанк 1 МиБ, независимо от размера файла), поэтому большие data-, текстовые и скриптовые файлы проверяются полностью. 16 МиБ sample сохраняются для глубокого разбора (идентификация формата, точные сигнатуры, заголовки/импорты PE, constant pool Java, распаковка вложенных ZIP/FAW). Структурные ограничения остаются: структура/импорты PE — только из первых 16 МиБ (`pe_structure_prefix`); вложенные ZIP/FAW больше 16 МиБ не распаковываются (`nested_archive_over_limit`); вложенные RAR/7z/TAR/gzip/bzip2/xz сканером не поддерживаются (`nested_container_unsupported`), вложенные zstd-потоки (`.zst`) не распознаются как контейнер и проверяются как обычные данные; глубокий разбор крупного `.class` — только префикс (`content_prefix_only`). Верхнеуровневые RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd архивы **сканируются нативно** по записям. Поэтому большой PE или вложенный архив/контейнер всё ещё могут сделать архив неполностью проверенным и заблокировать операцию по умолчанию; принятие риска не делает их проверку полной. Лимиты: 10 000 файлов, 20 ГиБ суммарных данных, 1 ГиБ вложенных данных, глубина 3 и 10 минут. Некоторые контейнеры и разновидности ZIP не поддерживаются.

В базе по умолчанию только EICAR; прочие находки — эвристики либо добавленные сигнатуры. С alpha 0.10 эвристики контекстные (командные комбинации, маскирование комментариев/строк в исходниках, критерии подозрительных хостов), но законные скрипты, установщики и командные строки всё ещё могут давать ложные срабатывания, а обфусцированные или новые угрозы — пропускаться. Неподдерживаемая база правил не выдаёт безопасный результат. Отличия от Python-оригинала и политика описаны в `docs/CUSTOMAV.md`.

Проверка декодирует данные и добавляет время открытия/упаковки. Это не Defender, не песочница и не средство гарантированного выявления неизвестных вирусов. Оригиналы не удаляются, файлы никуда не отправляются и сканером не запускаются.

### Запуск
Windows 10/11 x64. EXE без установки, .NET/Mono, Python и администратора; не подписан — сверяйте SHA-256. «Открыть…» → дождаться CustomAV → просмотреть отчёт → распаковать в новую папку. Источники и существующие назначения не перезаписываются. Просмотр разрешённых документов/медиа использует выбранное извлечение в свой Temp и установленное приложение Windows, которое не изолируется.

Размер в архиве — исходные байты файла; для папок/неизвестных значений «—» (в том числе для одиночного сжатого потока `.gz`/`.bz2`/`.xz`/`.zst` до распаковки). Даты — локальное время компьютера. Пустые файлы и папки сохраняются; папки не добавляются к сумме файловых данных. Читаются FAW 1/2/3, ZIP (Store/Deflate/BZip2/Zstandard, ZIP64), RAR 1.5–5.x, 7z, ISO 9660 (Joliet/Rock Ridge), TAR, gzip/bzip2/xz/zstd. Создаются только FAW и ZIP; шифрование архивов и создание RAR/7z/ISO не реализованы; архивы с паролем отклоняются. Подробности: `docs/ARCHIVE_FORMATS.md`.

FAW-формат не менялся: читаются старые FAW 1/2/3; индексированный FAW 3 совместим с alpha 0.4–0.6. Очистка своего Temp сохранена и остаётся ограниченной/best-effort при блокировках или сбоях. Ссылки/junction/ACL/альтернативные потоки не сохраняются; ссылки и специальные файлы внутри архивов отклоняются.

Сборка: Go 1.25+; `sh build.sh` или `./build.ps1`. Тесты: `go test ./...`, `go test -race ./...`, `go vet ./...`. Набор включает внешние ZIP-фикстуры, RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd фикстуры, FP-тесты CustomAV #3 и оконные проверки. Интерактивные GUI-тесты, использующие синтетические мышиные сообщения или подмену текста в современном диалоге сохранения, зависят от сборки Windows/comctl32 и на новых оболочках Windows 11 могут падать без регрессии самой упаковки. Независимый аудит и тесты на реальном DPI ещё нужны. Подробности в `docs/TESTING.md`. Тестируйте на копиях.

MIT includes warranty/liability disclaimers, not universal legal immunity. CustomAV Faw Edition is included under its supplied MIT licence (Copyright 2026 CustomAV Project); the full licence and upstream notice are preserved in docs/licenses/ and reference/customav_faw_edition/. See THIRD_PARTY_NOTICES.md.

MIT содержит отказ от гарантий, но не даёт безусловного юридического иммунитета. CustomAV Faw Edition включён по переданной лицензии MIT (Copyright 2026 CustomAV Project). Полный текст и NOTICE сохранены в docs/licenses/ и reference/customav_faw_edition/; см. THIRD_PARTY_NOTICES.md.

## Source-only distribution / Архив только исходников
This archive contains code, tests, build resources, licences and text documentation only. No EXE, compiled resources, release cover/screenshots, PDF, logs or demo archives. Original independent ZIP/RAR/7z fixture bytes are preserved as Base64 test source literals in `archive_fixtures_test.go`/`external_fixtures_test.go` and materialised only in test-owned temporary directories. winres/icon*.png are required build assets, not release artwork.

В архиве только код, тесты, ресурсы сборки, лицензии и текстовая документация. EXE, скомпилированные ресурсы, обложки, скриншоты, PDF, логи и демонстрационные архивы исключены. Тестовые ZIP/RAR/7z хранятся как строковые данные в исходниках тестов; иконки winres нужны для сборки приложения.
