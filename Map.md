# Map.md — карта проекта Fawusk для будущих сессий

> Живой журнал для агентов. Читать в начале работы, дописывать после значимых изменений:
> что меняли, зачем, что это дало, где остановились, что дальше. Не переписывать историю —
> только дописывать сверху новую запись и обновлять раздел «Текущее состояние».

_Последнее обновление: 29.12.2026._

## Текущее состояние

- **Текущий релиз (29.12.2026):** Fawusk **Beta 3**, Engine **3.0.0**, `lawo-av/3.0.0`, CLI `beta 3`; добавлен **FAW 5**. Коммит `a29edceb7fb827ca376cff6f23f8393c517afcbf` (`a29edce`), annotated-тег `beta3` (object `83b09206942b6d4ab3d23165a7c144e94bde83ac`), GitHub prerelease id `502292844`; опубликованы `main` и тег `beta3`. Локальные артефакты Beta 3 собраны в `dist/` и проверены.
- **FAW 5 (Engine 3.0.0):** контентные блоки FastCDC (64 КиБ / 256 КиБ / 1 МиБ), дедупликация внутри архива по SHA-256, сжатие каждого блока FE1/Zstd/Store с fallback в Store, опциональное шифрование AES-256-GCM (PBKDF2-HMAC-SHA256, 100 000 итераций); заголовок 64 Б, CryptoHeader 64 Б, манифест, таблица блоков 56 Б, trailer SHA-256 32 Б. API `engine/v2/faw5`: `Pack`, `Open`, `OpenReaderAt`, `Archive.Entries/Entry/Stats/Open/Verify/ExtractTo/Close`, `Options`, `Stats`, sentinel-ошибки. Ограничения: без symlink/hardlink/ACL/xattr, без recovery и томов, дедупликация только внутри одного архива, внешний криптоаудит не проводился.
- **FAW 5 в Fawusk:** `faw5_bridge.go` (упаковка через temp + sync + `beforeArchivePublish` + `publishFile`, распаковка/предпросмотр через `extractionSink` с name guard, лимитами, CustomAV и отменой, проверка `verifyFAW5`); `archive_view.go`, `core.go`, `faw4_bridge.go`, `faw4_ui.go`, `faw_reader.go` (CustomAV читает FAW 5), `cli.go` (`pack --format faw5 --codec auto|fe1|zstd|store`, пароль, статистика дедупликации, list/unpack/verify, без recovery/volume), `uisrv.go` (формат `faw5`, stats в ответе API), `linuxui/index.html` + `app.js` (формат FAW 5 и поле пароля), `gui_windows.go` (пункт FAW 5, пароль), `internal/l10n/l10n.go`, `winres/winres.json` (3.0.0.0 / beta 3).
- **Документация Beta 3:** `docs/FAW5.md`, обновлены `README.md`, `docs/CLI.md`, `docs/ARCHIVE_FORMATS.md`, `build.ps1`, `build.sh`, `installer/build_linux.py`, `installer/windows/fawusk.nsi`, `installer/windows/make_assets.py` (+ перегенерированы `header.bmp`/`welcome.bmp`), engine-доки (agent-1).
- **Проверки Beta 3 (29.12.2026, все через CPU cap 3%):** root `go vet ./...` PASS; root `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk` 44.668 с, `internal/faw4` 29.623 с, `internal/l10n` 0.029 с, `security/fawsecurity` 0.361 с); 5 FAW 5 тестов PASS (roundtrip+dedup, encrypted, corrupt/truncated, CustomAV scan без `--skip-scan`, usage validation); engine `go vet ./...`, полный `go test -p 1 -count=1 -timeout=600s ./...` PASS (включая `engine/faw5` 0.562 с и `FuzzOpenReaderAt` 5 с/158 773 exec), `GOOS=linux GOARCH=amd64 go build ./...` PASS; root Linux build PASS; `node --check linuxui/app.js` PASS; Windows build `build.ps1` PASS (portable + NSIS setup); `Fawusk-beta3.exe version` -> `Fawusk beta 3 (engine 3.0.0; windows/amd64)`; `scripts/windows_gui_smoke.ps1` PASS; смоук собранного exe: FAW 5 `pack --codec zstd --skip-scan` 3 файла / 666 017 Б raw / 444 017 Б unique / 158 Б stored / 222 000 Б dedup saved, list/verify/unpack и SHA-256 файлов совпали. Реальный запуск Linux-бинарника и чистая Windows VM не выполнялись.
- **Артефакты Beta 3 (`dist/` и GitHub prerelease `502292844`):** `Fawusk-beta3.exe` 9 895 424 Б sha256 `76c6426c…`, `Fawusk-beta3-setup.exe` 3 375 185 Б `a9ff2c52…`, `Fawusk-beta3-linux-x64.tar.gz` 4 212 066 Б `1f749089…`, `Fawusk-beta3-linux-x64-installer.run` 4 224 462 Б `6a616894…`, `SHA256SUMS.txt` 371 Б sha256 `f016aac10351ec9c54e16fa2a6778985fffb2d597069b2bfa8a8a7b560322c77` (4 строки). Все 5 загружены; API digest и размеры совпали с локальными. Windows FileVersion `3.0.0.0 (beta 3)`, ProductVersion `beta 3`. Обложка `docs/covers/RELEASE_COVER_BETA3.png`: 1600×900 RGB, 117 009 Б, sha256 `c68ba568b262195390bbb62d0dd2b2506b82ea50eb7df84ce163e6ef986c1a75`; тело релиза начинается ровно с одного HTML `<img>` с raw-URL на тег `beta3`, raw-байты совпали с локальным файлом.
- **Не сделано из плана Beta 3:** редактор архивов/очередь операций, конвертация/перепаковка, лимиты распаковки (сверх существующих 8 ГиБ/файл и 20 ГиБ/архив), расширение CustomAV evidence/FP/FN (~2000 файлов), дифференциальный fuzz, бенчмарки FAW 5; отложено, т.к. пользователь срочно попросил FAW 5. Независимая read-only проверка релиза agent-1: **PASS** (`a2a-my8mrc5m-3loqku`) — refs, commit/tag, release id/flags/body, обложка 1600×900/117 009 Б/sha256, 5 ассетов и `SHA256SUMS.txt` (4 строки) совпали; локальные ветки только `main` и `legacy-library`, `origin/new-engine` отсутствует.
- **Предыдущий опубликованный релиз:** Fawusk **Beta 2**, Engine **2.1.0**, `lawo-av/2.1.0`, CLI `beta 2`, коммит `2e7e9bad`, тег `beta2`, prerelease id `500768908`; 5 ассетов, agent-1 PASS. Артефакты и описание Beta 2 сохранены в `dist/` и docs.
- **Git:** ветка `main`; локально и на GitHub только `main` и архивная `legacy-library`; упразднённая `new-engine` удалена. Релизный коммит `a29edceb` и тег `beta3` отправлены в `origin`; рабочее дерево после релиза чистое (это обновление Map идёт отдельным docs-коммитом без перемещения тега).
- **Beta 2 — Engine/API:** `CodecCapabilities`, `archive.Plan`, batch Verify/Inspect/Scan с отменой и частичными результатами; FAW 4 FormatCapabilities/Inspect/Verify/PreviewRepair без смены формата; исправлены overflow в Plan и паника progress callback.
- **Beta 2 — безопасность/надёжность:** short-write в FAW 4, полный recovery preflight до записи, обнаружение изменения/подмены томов, защищённое CustomAV-хеширование, пустой Verify завершается на 100%.
- **Beta 2 — скорость/размер:** большой каталог FAW 4 примерно +11–17%, память −39%; Engine class matcher примерно 1,7–2,0× и 3→0 allocations; stripped Linux binary одинаковой командой −8 192 Б. Single-volume замер шумный и не используется как claim; Base64 experiment полностью отменён.
- **Beta 2 — UI:** отдельный progress ID/token для конкурентных операций, stage/current/total/speed/ETA/elapsed/stall/cancel; session history до 20 basename-only записей без паролей/токенов/полных путей; server progress map до 64 состояний без вытеснения active.
- **CPU:** любые тесты, vet, build, benchmark, fuzz и executable checks запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; Job Object должен подтвердить CpuRate=300 до resume. Параллельные тяжёлые проверки запрещены.
- **Предыдущий релиз:** Fawusk **Beta 1.1**, Engine **2.0.1**, `lawo-av/2.0.1`; tag `beta1.1`, коммит `db38833c`, release id `500339254`.
- **Что вошло в Beta 1.1:** глубокий баг-хант, **44 реальных бага** с регресс-тестами: 18 engine (короткие записи/ошибки, nil-аргументы/контекст, парсеры), 8 Fawusk/FAW 4 (ELF-overflow паники, CFB циклическая FAT, base64 >2 МиБ, FAW 4 prefetch priority, Close() при распаковке, формат в GUI после смены языка, dot-файлы), 18 web UI/UI-сервер (HTTP-методы, строгий JSON, валидации, FIFO, симлинк-папки, Content-Disposition, inline-видео, конкурентный прогресс; фронт: токен, 403, пароль после unlock, имена распаковки, bold-модалка).
- **Обложка:** `docs/covers/RELEASE_COVER_BETA11.png` — современный стиль Fawusk (без кибер-неона), PIL `make_cover2.py`; 1600×900, 310 606 Б, sha256 `f4873cff…`; текст «Fawusk Beta 1.1 · Engine 2.0.1».
- **Ассеты релиза** (`dist/`, в `SHA256SUMS.txt` только 4 файла Beta 1.1):
  - `Fawusk-beta1.1.exe` — 9 775 616 Б (1.1.0.0 / `beta 1.1`, sha256 `d023902b…`);
  - `Fawusk-beta1.1-setup.exe` — 3 334 841 Б (`8149513e…`);
  - `Fawusk-beta1.1-linux-x64.tar.gz` — 4 152 875 Б (`fd194cfb…`);
  - `Fawusk-beta1.1-linux-x64-installer.run` — 4 165 207 Б (`8de1acc5…`);
  - `SHA256SUMS.txt` — 379 Б, 4 строки, без self-строки (sha256 `36f63e13…`).
- **fpCheck:** PASS — 779 файлов, raw 15 816 720 Б, zip 9 227 972 Б, coverage 875/875, non_clean 0, score 0, findings 0, EICAR 100.
- **Объём кода (28.12.2026):** 58 978 непустых строк кода без комментариев (Engine 31 069, Fawusk Go 23 362, UI 3 622, скрипты 925); ~1 345 582 непробельных символов (1 715 625 с отступами). Тесты и доки не входят. Цель пользователя — 120 000 строк чистого кода; честно добивать обёртками нельзя, только реальные подсистемы.
- **Независимая проверка agent-1:** PASS по Beta 1, Beta 1.1, Beta 2 и Beta 3 (refs, commit/tag, релиз, тело и обложка, 5 ассетов, размеры/API digest и SHA256SUMS, ветки/чистота дерева). По Beta 3 agent-1 подтвердил release id `502292844` (prerelease, draft=false, 5 ассетов), один `<img>` в первой строке, raw-обложку 1600×900/117 009 Б/sha256 `c68ba568…`, все 5 ассетов и 4 строки `SHA256SUMS.txt`; временные файлы аудита удалены.
- **Осталось после Beta 3 (честные пробелы):** внешний криптоаудит (scrypt/AES-GCM FAW 4, PBKDF2/AES-GCM FAW 5), подпись сборок/SmartScreen, реальные прогоны Linux-дистрибутива и чистой Windows VM, `-race` в CI (локально нет gcc), длинные fuzz 60 с+ и soak; 32-битной сборки не было. Для FAW 5 нет recovery/томов/симлинков и бенчмарков.

## Быстрая навигация по коду

| Путь | Что там |
|---|---|
| `core.go` | `appVersion = "beta 3"`, версия/брендинг |
| `faw5_bridge.go` | Мост к `engine/v2/faw5`: pack/walk/verify/stats, контекст пароля/кодека, ошибки-сентинелы |
| `customav.go`, `customav_*.go` | CustomAV v6: правила, FP-логика, вложенные контейнеры, `avFAWVolumeName` |
| `internal/faw4/` | FAW 4 v1: pack/read/repair/тома/шифрование; `testdata/` — 12 golden-фикстур (6 raw + 6 `.b64`) |
| `engine/faw5/` | FAW 5 (Engine 3.0.0): FastCDC-блоки, SHA-256 дедупликация, FE1/Zstd/Store, AES-256-GCM; API + тесты (зона agent-1) |
| `update.go`, `update_test.go`, `update_beta_test.go` | Проверка обновлений: `alpha`/`beta`-теги, Beta = 1000+n (Beta 3 = 1003) |
| `cli.go` | CLI: pack (FAW 1–5, ZIP), unpack, list, verify, repair |
| `*_windows.go` | Windows GUI, диалоги, настройки (Esc/IDCANCEL, default-кнопки) |
| `linuxui/` | Web UI (RU/EN, баннер Beta 1, ключ `beta1ReleaseNoticeDismissed`, headless-проверки) |
| `engine/` | Собственный движок `module engine/v2` (нулевые сторонние зависимости): кодеки, архивы, `engine/av` |
| `engine/internal/` | Реализации deflate/zip/zstd/xz/lzma/pattern/checksum/encode и др. |
| `engine/av/` | CustomAV-детекторы, FP-аудит (`fp_audit_test.go`) |
| `installer/` | `build_linux.py`, `update_sums.py`, `windows/fawusk.nsi`, `make_assets.py` |
| `build.ps1`, `build.sh` | Сборка Windows/Linux |
| `scripts/windows_gui_smoke.ps1`, `scripts/linux_selftest.sh` | QA-автоматизация |
| `docs/` | USER_GUIDE, CLI, SECURITY, QA_CHECKLIST, PERF, LINUX, ARCHIVE_FORMATS, SETTINGS, FAW5, FAW4, CUSTOMAV, BETA1, TESTING, WHAT_IS_NEW_BETA1, UPGRADING, FAQ, `covers/` |

## Как проверять (коротко и без нагрузки CPU)

- Go: `C:\Users\User\AppData\Local\Programs\Go\bin` в `PATH`; TEMP/TMP = `C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`; для проверок дополнительно `GOMAXPROCS=1`, `-p 1`.
- Engine: `cd engine; go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- Fawusk: `go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- UI: `node --check linuxui/app.js`; Go-тесты UI в общем прогоне.
- Проверки Beta 3: `go vet ./...`; `go test -p 1 -count=1 -timeout=600s ./...`; `GOOS=linux GOARCH=amd64 go build ./...` (root и engine); `node --check linuxui/app.js`; `scripts/windows_gui_smoke.ps1 -Exe dist/Fawusk-beta3.exe`; `dist/Fawusk-beta3.exe version`. Source-only CustomAV gate, EICAR 100 и fpCheck на Beta 3 не перепрогонялись (только тест CustomAV-сканирования FAW 5 в root-тестах). Для релиза Beta 2 они проходили: 794 файла / 890 объектов, score 0, findings 0, EICAR 100.
- Сборка: `powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1 -NsisDir 'C:\Program Files (x86)\NSIS'`; `python -X utf8 installer/build_linux.py`; `python -X utf8 installer/update_sums.py dist`. В окружении перед запуском: Go bin в PATH, `GOMAXPROCS=1`, `TEMP=TMP=C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`.
- **Правила:** все тесты, vet, build, benchmark, fuzz, check-build, node/gofmt и другие executable-проверки запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; дополнительно `GOMAXPROCS=1`, `-p 1`; никаких фоновых fuzz/soak/бенчмарков; `generate_image` не использовать (обложки только PIL/вектор); коммиты от `14goga1000-create <14goga1000@gmail.com>`; токен GitHub не хранить в `UserInfoOpenCode`; обложка в первой строке тела релиза — ровно один `<img>`; SHA256SUMS только по файлам текущей версии; agent-1 не пинговать без нужды.

## Хронология изменений (новое сверху)

### 29.12.2026 — Beta 3: FAW 5, Engine 3.0.0 — ВЫПУЩЕН
- **FAW 5:** `engine/faw5` (agent-1) — контентные FastCDC-блоки, дедупликация по SHA-256 внутри архива, блочное сжатие FE1/Zstd/Store, опциональное AES-256-GCM (+PBKDF2-HMAC-SHA256); манифест/таблица блоков/trailer; API `Pack/Open/OpenReaderAt/Archive`. Спецификация: `docs/FAW5.md`. FAW 4 v1 не менялся и остаётся читаемым/создаваемым.
- **Root/UI/CLI:** `faw5_bridge.go` + тесты; `archive_view.go`, `core.go`, `faw4_bridge.go`, `faw4_ui.go`, `faw_reader.go` (CustomAV/`NewFawReader` допускает v5); `cli.go` (`--format faw5`, `--codec auto|fe1|zstd|store`, пароль, stats, list/unpack/verify); `uisrv.go`; `linuxui`; `gui_windows.go`; `internal/l10n/l10n.go`; `winres/winres.json` (3.0.0.0/beta 3); версии `beta 3` / Engine 3.0.0 / `lawo-av/3.0.0`.
- **Скрипты/установщики/доки:** `build.ps1`, `build.sh`, `installer/build_linux.py`, `installer/windows/fawusk.nsi`, `make_assets.py` (+ BMP), `README.md`, `docs/CLI.md`, `docs/ARCHIVE_FORMATS.md`, новый `docs/FAW5.md`; engine-доки обновлены agent-1.
- **Проверено (CPU cap 3%):** root vet + полный test PASS (root 44.668 с); 5 FAW 5 тестов PASS; engine vet + полный test PASS (`faw5` 0.562 с, FuzzOpenReaderAt 5 с/158 773 exec) + Linux build PASS; root Linux build PASS; `node --check` PASS; Windows `build.ps1` PASS; GUI smoke PASS; собранный exe `version` -> beta 3/engine 3.0.0; смоук FAW 5 на exe: 222 000 Б dedup saved, list/verify/unpack и SHA-256 совпали.
- **Опубликовано:** коммит `a29edceb7fb827ca376cff6f23f8393c517afcbf`, annotated tag `beta3` object `83b09206942b6d4ab3d23165a7c144e94bde83ac`, GitHub prerelease id `502292844` (tag `beta3`, draft=false, prerelease=true), 5 ассетов и `SHA256SUMS.txt` (4 строки); обложка `docs/covers/RELEASE_COVER_BETA3.png` 1600×900, 117 009 Б, sha256 `c68ba568…`, raw-URL в первой строке тела (ровно один `<img>`); API digests всех ассетов и raw-байты обложки совпали с локальными. Независимый read-only аудит agent-1: **PASS** (refs, tag/commit, релиз/тело/обложка, 5 ассетов и SHA256SUMS; `origin/new-engine` отсутствует).
- **Не сделано/отложено:** редактор архивов и очередь, конвертация, новые лимиты распаковки, CustomAV evidence/FP-корпус, дифференциальный fuzz, бенчмарки FAW 5; реальный Linux/VM прогон; внешний криптоаудит; source-only FP/EICAR gate для Beta 3.

### 28.12.2026 — Beta 2: Engine 2.1.0, релиз и удаление `new-engine`
- Опубликован Beta 2: коммит `2e7e9bad`, annotated tag `beta2`, prerelease id `500768908`, 5 ассетов и SHA256SUMS (4 строки), обложка `RELEASE_COVER_BETA2.png` 314 147 Б; agent-1 независимо подтвердил PASS.
- Упразднённая ветка `new-engine` удалена локально и на GitHub; остались `main` и `legacy-library`.
- Основное: Engine API (`CodecCapabilities`, `archive.Plan`, batch Verify/Inspect/Scan), FAW 4 read-only Inspect/Verify/PreviewRepair, защита от short-write/подмены томов, конкурентный прогресс и приватная история web UI.

### 28.12.2026 — Beta 1.1: глубокий баг-хант (44 фикса), Engine 2.0.1, релиз
- **44 реальных бага** найдено и исправлено (каждый с регресс-тестом): **18 engine** (short-write/ошибки в faweng/archive/zstd; nil-аргументы/ctx в faweng/deflate/xz/facade; RAR3 ext times, ZIP DOS-даты, PDF CR, CFB truncated, strconvx prefix underscore, полное чтение + io.EOF в archive/pefmt); **8 Fawusk/FAW 4** (переполнения/phdr/PT_INTERP → паника ELF; CFB циклическая FAT 69 КБ → 50 МБ; потеря base64 >2 МиБ; мёртвый FAW 4 priority prefetch; потеря ошибки Close() при распаковке; путаница форматов в GUI после смены языка; `.env` → `.faw`); **18 web UI/UI-сервер** (HTTP-методы включая GET /api/quit; строгий JSON; валидации snooze/пароль/путь; FIFO; симлинк-папки; Content-Disposition; inline-видео; state snapshot; concurrent activeN; фронт: sessionStorage-токен, локализованный 403, пароль после unlock, имена распаковки, bold-модалка, подсказка).
- **Версии/сборка:** `beta 1.1`, Engine `2.0.1`, `lawo-av/2.0.1`, Windows-ресурсы `1.1.0.0`; артефакты `Fawusk-beta1.1*`; `update.go` понимает `beta N.M` (`beta1.1` > `beta1`); `update_sums.py` выделяет beta1.1; `build_linux.py` сам обновляет SHA256SUMS.
- **Обложка:** `docs/covers/RELEASE_COVER_BETA11.png` 310 606 Б sha `f4873cff…` (современный стиль Fawusk).
- **Проверки:** engine/root `go vet` 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (root `fawusk` 21.165 с, `faw4` 14.605 с, `l10n` 0.024 с, `security` 0.154 с); Linux build OK; engine fuzz 15 с × 7 PASS; GUI smoke PASS; fpCheck PASS 779 файлов / raw 15 816 720 / zip 9 227 972 / 875/875 clean / score 0 / EICAR 100.
- **Релиз:** коммит `db38833c`, tag `beta1.1`, release `500339254` (prerelease); 4 ассета + SHA256SUMS 379 Б; agent-1 проверка запрошена.

### 28.12.2026 — Beta 1: финальная обложка, FP-фиксы, релиз
- **Обложка** переведена на современный стиль Fawusk (`make_cover2.py`): hero-панель, карточка, буллеты; по замечанию пользователя убрано «Fawusk 1.0» → «Fawusk Beta 1 · Engine 2.0.0». Файл 321 059 Б, sha `790b0950…`.
- **CustomAV FP:** тома FAW (`*.faw.001`) больше не дают `FORMAT_EXTENSION_MISMATCH` — `avFAWVolumeName` + тест `TestCustomAVFAWVolumeExtensionNotMismatch`; политика incomplete для зашифрованных/разрезных не ослаблена.
- **Golden-фикстуры FAW 4 v1:** 12 файлов (79 347 Б decoded), 6 непрозрачных (шифрованные + тома) в `.b64`; тесты materialize во временную папку, SHA-256 декодированных закреплены.
- **`installer/update_sums.py`:** исправлена группировка beta-файлов (раньше `Fawusk-beta1-setup` и `Fawusk-beta1-linux-x64` считались разными версиями); теперь ровно 4 строки Beta 1.
- **Engine 2.0.0:** оптимизации pattern (1,78×/2,1×), CRC64ECMA (~1,38×), MD5 (~1,20×), Base64 (~1,3×); fuzz 7×30 с ≈4,5 млн execs; FP 1200→0; EICAR 100.
- **FAW 4 QA:** fuzz 6×30 с ≈3,82 млн execs; soak 256 МиБ / 129 томов / 5 циклов.
- **Релиз:** коммит `b6ed2538`, tag `beta1` (tag object `9b1bdec5`), release `499582253`; raw-обложка 321 059 Б совпала; agent-1 подтвердил PASS.
- **Этот файл:** добавлен `Map.md`.

### 27.12.2026 — Alpha 0.27 (прощальная альфа, Pre-Beta 3, Engine 1.6.1)
- Только багфиксы и UI: Esc/IDCANCEL в диалогах Windows, default-кнопки, Web UI (имя следующего архива, тосты ≤3, ARIA, контраст, прощальный баннер), FAW 4 (переполнение счётчика томов → int64, Windows LockFileEx), Engine short fuzz/FP.
- Релиз `499512800`, коммит `01761c01`, тег `alpha0.27`.

### Ранее — Alpha 0.16 … 0.26
- 0.24–0.26: Beta-подготовка (scrypt, durability, CLI, CustomAV v6, рефакторинг, доки, fuzz/soak, GUI smoke).
- До 0.22: переход с чужих библиотек на собственный движок (Engine 1.x), FAW 4 v1, тома, восстановление.
- Историю подробно см. в `CHANGELOG.md` и `UserInfoOpenCode/FAWUSK.md`.

## Планы и задачи

### Сразу после Beta 1 (стабилизация)
- [ ] Внешний криптоаудит scrypt/AES-GCM/FAW 4 v1 (найти специалиста/инструмент; подготовить краткое описание формата).
- [ ] Подпись сборок (Authenticode/сертификат) и политика SmartScreen; инструкция для пользователей.
- [ ] Реальный прогон Linux-дистрибутива (не только CI ubuntu-latest) и чистой Windows VM.
- [ ] CI `-race` (advisory, нужен gcc/cgo) и, при возможности, длинные fuzz/soak ночные (60 с+/цель).
- [ ] Закрыть открытый пункт QA: `--yes` в CLI (help обещает не переопределять неполное покрытие — сверить с кодом).
- [ ] Обновить `docs/PERF.md` замерами именно Beta 1 / Engine 2.0.0 (сейчас часть цифр из alpha 0.26/0.27).

### Программа роста реального кода (цель 120k непустых строк)
- [ ] Собственный крипто-стек в engine (AES-GCM/ChaCha20/Argon2id/HMAC/PBKDF2) — замена/усиление scrypt-аудита, десятки тысяч строк реального кода с тестами.
- [ ] Собственные медиа/архивные кодеки и форматы, расширение `engine/*` без сторонних зависимостей.
- [ ] Больше AV-детекторов/правил (CustomAV v7), эвристики упаковщиков/скриптов.
- [ ] Расширение UI (Windows + Linux web): мастер восстановления, история операций, профили.
- [ ] CLI/интеграции: больше сценариев, документация, примеры.
- Правило: только реальные функции и тесты; обёртки, геттеры, копипаста и комментарии ради счётчика строк запрещены.

### Память вне репозитория
- После значимых вех обновлять `C:\Users\User\Desktop\UserInfoOpenCode\FAWUSK.md`, `PROJECTS.md`, `README.md` и дописывать запись в этот `Map.md`.

## Известные ограничения (честно)

- Fuzz-кампании конечные (30 с/цель), soak ограничен; не непрерывный фаззинг.
- Скорость FAW 4 в доках Beta 1 частично унаследована из alpha 0.26/0.27.
- 32-битный фикс счётчика томов проверен тестом логики, отдельной 32-битной сборки не было.
- Windows-путь ошибок `LockFileEx` покрыт ревью, без отдельного теста с невалидным хендлом.
- Encrypted unpack: KDF последовательный; KDF-горутина при отмене pack досчитывается; публикация томов нетранзакционная (rollback best-effort).
- Сборки без подписи; реальных Linux/VM-прогонов пока нет.
