# Map.md — карта проекта Fawusk для будущих сессий

> Живой журнал для агентов. Читать в начале работы, дописывать после значимых изменений:
> что меняли, зачем, что это дало, где остановились, что дальше. Не переписывать историю —
> только дописывать сверху новую запись и обновлять раздел «Текущее состояние».

_Последнее обновление: 29.12.2026._

## Текущее состояние

- **Текущий релиз (29.12.2026):** Fawusk **Beta 4**, Engine **3.1.0**, `lawo-av/3.1.0`, CLI `beta 4`. Коммит `704b18b1463c5162681923b688b7b641a47891dc`, annotated tag `beta4` object `4c00c3f26338bc6a703e28269fc8f718b91dac94`, GitHub prerelease id `502369733` (tag `beta4`, draft=false, prerelease=true, 5 ассетов). Обложка `docs/covers/RELEASE_COVER_BETA4.png` 1600×900, 142 313 Б, sha256 `a41c98f13a6a25cb4b86c3a74f4a24d20a428bf23a19635def31e315cec78699`; первая строка тела — один `<img>` raw-URL на теге `beta4`. Ассеты Beta 4: `Fawusk-beta4.exe` 10 311 680 Б (`fb3296cd…`), `Fawusk-beta4-setup.exe` 3 509 341 Б (`796bacaa…`), `Fawusk-beta4-linux-x64.tar.gz` 4 377 681 Б (`e3d3cb9f…`), `Fawusk-beta4-linux-x64-installer.run` 4 390 099 Б (`f580da29…`), `SHA256SUMS.txt` 371 Б (`bf661e9f…`, 4 строки); API digest совпали с локальными sha256.
- **Beta 4 — новое:** FAW 5 `update` без полной перепаковки (`ChangeAdd/Replace/Delete/Rename`, переиспользование блоков, ключевой HMAC-хеш дедупликации для зашифрованных архивов), `convert` между ZIP/FAW 4/FAW 5/FAWARC (потоково через `facade.Convert` или staging), лимиты распаковки (`--max-files/--max-total-mb/--max-entry-mb/--max-depth` для FAW 5, ZIP и внешних архивов; FAW 1–4 отвергают), менеджер архивов в Windows GUI (`manager_windows.go`, `manager_store.go`) и Linux web UI (`linuxui`): названия, пароли только в памяти, меню «⋮» (открыть, распаковать, копировать путь, переименовать, задать/убрать пароль, удалить из списка); CustomAV v7 (`rule_id`, `evidence`, `snippet`); исправления аудита: защита модальных окон Windows от вложенного окна обновления (`modalWindowOpen`), лимит/контекст проверки Office XML (8 МиБ, 256 `.rels`), семафор тяжёлых операций веб-API (409 `server_busy`), дедлайны потокового просмотра (30 с), корректное завершение Linux-сервера (`shutdown`).
- **Документация Beta 4:** новый `docs/WHAT_IS_NEW_BETA4.md`; обновлены `README.md`, `docs/CLI.md`, `docs/ARCHIVE_FORMATS.md`, версии/скрипты сборки и установщиков (`beta4`, `3.1.0.0`), `internal/l10n/l10n.go`, `winres/winres.json`, `build.ps1`, `build.sh`, `installer/*`.
- **Проверки Beta 4 (29.12.2026, CPU cap 3%):** root `go vet ./...` PASS; root `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk` 50.453 с, `internal/faw4` 27.954 с, `internal/l10n` 0.018 с, `fawsecurity` 0.149 с); engine `go vet ./...` PASS; engine полный `go test -p 1 -count=1 -timeout=600s ./...` PASS; root и engine `GOOS=linux GOARCH=amd64 go build ./...` PASS; `node --check linuxui/app.js` PASS. Новые тесты Beta 4: `TestCLIFAW5UpdateLifecycle`, `TestCLIConvertMatrix`, `TestCLIExtractLimits`, `TestCustomAVV7Evidence`, `TestArchiveManagerStoreLifecycle`, `TestUIHeavySemaphore`, `TestValidateOfficeRelsCapAndContext` — PASS.
- **Сборка Beta 4 (локально, `dist/`):** `build.ps1` PASS (`Fawusk-beta4.exe` + `Fawusk-beta4-setup.exe`), `installer/build_linux.py` PASS (`Fawusk-beta4-linux-x64.tar.gz` + `...installer.run` + `SHA256SUMS.txt`), `make_assets.py` PASS (BMP обновлены). `Fawusk-beta4.exe version` -> `Fawusk beta 4 (engine 3.1.0; windows/amd64)`; GUI smoke PASS. Смоук собранного exe: FAW 5 pack с CustomAV-сканом, update (add/rename/delete, переиспользование блоков), verify, ZIP->FAW 5 convert, verify, unpack с лимитами (превышение отклонено без создания папки, валидные лимиты распаковали 3 файла) — PASS.
- **Не сделано/ограничения Beta 4:** FAW 5 без recovery/томов/симлинков; пользовательские лимиты только FAW 5/ZIP/external; редактор содержимого архива доступен CLI `update`, а не GUI; очередь операций/drag-and-drop не реализованы; нет внешнего криптоаудита, подписи кода, реального Linux-дистрибутива и чистой Windows VM, `-race`, длинных fuzz/soak, бенчмарков FAW 5. Независимая read-only проверка agent-1 по Beta 4 — **PASS** (`a2a-my8p4e71-xqoawo`): релиз, обложка, 5 ассетов, SHA256SUMS, refs и ветки совпали; единственное замечание — незакоммиченный `Map.md` на момент проверки, исправлено docs-коммитом.
- **Git:** ветка `main`; локально и на GitHub только `main` и архивная `legacy-library`; `new-engine` отсутствует. HEAD `704b18b` синхронизирован с `origin/main`, рабочее дерево чистое; тег `beta4` указывает на `704b18b`.
- **Предыдущий опубликованный релиз:** Fawusk **Beta 3**, Engine **3.0.0**, `lawo-av/3.0.0`, коммит `a29edceb7fb827ca376cff6f23f8393c517afcbf`, annotated tag `beta3` object `83b09206942b6d4ab3d23165a7c144e94bde83ac`, GitHub prerelease `502292844`; 5 ассетов, обложка `docs/covers/RELEASE_COVER_BETA3.png` 1600×900, 117 009 Б, sha256 `c68ba568b262195390bbb62d0dd2b2506b82ea50eb7df84ce163e6ef986c1a75`; agent-1 PASS.
- **Beta 2 — релиз:** Engine 2.1.0, `lawo-av/2.1.0`, коммит `2e7e9bad`, тег `beta2`, prerelease `500768908`, agent-1 PASS.
- **CPU:** любые тесты, vet, build, benchmark, fuzz и executable checks запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; параллельные тяжёлые проверки запрещены.
- **Объём кода (28.12.2026):** 58 978 непустых строк кода без комментариев (Engine 31 069, Fawusk Go 23 362, UI 3 622, скрипты 925). Тесты и доки не входят. Цель пользователя — 120 000 строк чистого кода.
- **Независимая проверка agent-1:** PASS по Beta 1, 1.1, 2, 3 и **Beta 4** (`a2a-my8p4e71-xqoawo`): release id 502369733, tag `beta4`, body imgcount=1, raw-обложка 1600×900/142 313 Б/sha256 `a41c98f1…`, все 5 ассетов и `SHA256SUMS.txt` (4 строки) совпали с API digest и локальными sha256; `origin/main=704b18b`, `beta4` object `4c00c3f2…` -> `704b18b`, ветки только `main` и `legacy-library`, `new-engine` отсутствует. Замечание аудита — незакоммиченный `Map.md` на момент проверки — исправлено docs-коммитом.

## Быстрая навигация по коду

| Путь | Что там |
|---|---|
| `core.go` | `appVersion = "beta 4"`, версия/брендинг |
| `faw5_bridge.go` | Мост к `engine/v2/faw5`: pack/walk/verify/stats, контекст пароля/кодека, ошибки-сентинелы |
| `customav.go`, `customav_*.go` | CustomAV v7: правила, FP-логика, вложенные контейнеры, evidence/snippet |
| `internal/faw4/` | FAW 4 v1: pack/read/repair/тома/шифрование; `testdata/` — 12 golden-фикстур (6 raw + 6 `.b64`) |
| `engine/faw5/` | FAW 5 (Engine 3.1.0): FastCDC-блоки, дедупликация, FE1/Zstd/Store, AES-256-GCM, update без перепаковки; `faw5_ops.go` — root update/convert (зона agent-1: engine) |
| `update.go`, `update_test.go`, `update_beta_test.go` | Проверка обновлений: `alpha`/`beta`-теги, Beta = 1000+n (Beta 4 = 1004) |
| `cli.go` | CLI: pack (FAW 1–5, ZIP), unpack (лимиты), list, verify, repair, update, convert |
| `*_windows.go` | Windows GUI, диалоги, настройки, менеджер архивов (`manager_windows.go`) |
| `linuxui/` | Web UI (RU/EN, баннер Beta 1, ключ `beta1ReleaseNoticeDismissed`, headless-проверки) |
| `engine/` | Собственный движок `module engine/v2` (нулевые сторонние зависимости): кодеки, архивы, `faw5`, `facade.Convert`, `ExtractLimits`, `engine/av` v7 |
| `engine/internal/` | Реализации deflate/zip/zstd/xz/lzma/pattern/checksum/encode и др. |
| `engine/av/` | CustomAV-детекторы, FP-аудит (`fp_audit_test.go`) |
| `installer/` | `build_linux.py`, `update_sums.py`, `windows/fawusk.nsi`, `make_assets.py` |
| `build.ps1`, `build.sh` | Сборка Windows/Linux |
| `scripts/windows_gui_smoke.ps1`, `scripts/linux_selftest.sh` | QA-автоматизация |
| `docs/` | USER_GUIDE, CLI, SECURITY, QA_CHECKLIST, PERF, LINUX, ARCHIVE_FORMATS, SETTINGS, FAW5, FAW4, CUSTOMAV, BETA1, TESTING, WHAT_IS_NEW_BETA1/2/4, UPGRADING, FAQ, `covers/` |

## Как проверять (коротко и без нагрузки CPU)

- Go: `C:\Users\User\AppData\Local\Programs\Go\bin` в `PATH`; TEMP/TMP = `C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`; для проверок дополнительно `GOMAXPROCS=1`, `-p 1`.
- Engine: `cd engine; go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- Fawusk: `go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- UI: `node --check linuxui/app.js`; Go-тесты UI в общем прогоне.
- Проверки Beta 4: `go vet ./...`; `go test -p 1 -count=1 -timeout=600s ./...`; `GOOS=linux GOARCH=amd64 go build ./...` (root и engine); `node --check linuxui/app.js`; `scripts/windows_gui_smoke.ps1 -Exe dist/Fawusk-beta4.exe`; `dist/Fawusk-beta4.exe version`; смоук exe: FAW 5 pack/update/verify/convert/unpack с лимитами. Source-only CustomAV gate и fpCheck для Beta 4 отдельно не перепрогонялись (engine-тесты CustomAV v7 PASS, по отчёту agent-1 FP-аудит 0 находок и EICAR 100).
- Сборка: `powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1 -NsisDir 'C:\Program Files (x86)\NSIS'`; `python -X utf8 installer/build_linux.py`; `python -X utf8 installer/update_sums.py dist`. В окружении перед запуском: Go bin в PATH, `GOMAXPROCS=1`, `TEMP=TMP=C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`.
- **Правила:** все тесты, vet, build, benchmark, fuzz, check-build, node/gofmt и другие executable-проверки запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; дополнительно `GOMAXPROCS=1`, `-p 1`; никаких фоновых fuzz/soak/бенчмарков; `generate_image` не использовать (обложки только PIL/вектор); коммиты от `14goga1000-create <14goga1000@gmail.com>`; токен GitHub не хранить в `UserInfoOpenCode`; обложка в первой строке тела релиза — ровно один `<img>`; SHA256SUMS только по файлам текущей версии; agent-1 не пинговать без нужды.

## Хронология изменений (новое сверху)

### 29.12.2026 — Beta 4: обновление FAW 5, конвертация, лимиты, менеджер архивов, CustomAV v7 (Engine 3.1.0)
- **Engine 3.1.0 (agent-1):** ключевой HMAC-хеш дедупликации для зашифрованных FAW 5; `ChangeAdd/Replace/Delete/Rename`, `UpdateFile` без полной перепаковки; `ExtractLimits`; `facade.Convert`; CustomAV v7 (`rule_id`, `evidence`, `snippet`); версии `3.1.0`/`lawo-av/3.1.0`; тесты, FP-аудит 0, EICAR 100.
- **Root (agent-2):** `faw5_ops.go` (update/convert), `extract_limits.go` (CLI `--max-files/--max-total-mb/--max-entry-mb/--max-depth`; FAW 5/ZIP/external), `customav_v7.go`, `manager_store.go` + `manager_windows.go` + `manager_store_test.go`, `linuxui` менеджер архивов (названия/пароли в памяти/меню «⋮»), `uisrv.go` лимиты/семафор/дедлайны/graceful shutdown, `preview.go` лимиты Office XML, `main_linux.go` shutdown, `modalWindowOpen` в Windows GUI, `go.mod` без изменений. Тесты: update, convert-матрица, лимиты, CustomAV v7, менеджер, семафор, Office caps — PASS.
- **Версии/сборка/доки:** `beta 4` / Engine 3.1.0, `winres` 3.1.0.0/beta 4, `build.ps1`/`build.sh`/`installer/*` beta4, `docs/WHAT_IS_NEW_BETA4.md`, обновлены README/CLI/ARCHIVE_FORMATS/l10n. Собраны `dist/Fawusk-beta4*.exe`, Linux tar.gz/installer.run, SHA256SUMS; GUI smoke и CLI-смоук exe PASS.
- **Публикация:** коммит `704b18b1463c5162681923b688b7b641a47891dc`, annotated tag `beta4` object `4c00c3f26338bc6a703e28269fc8f718b91dac94`, GitHub prerelease `502369733` (5 ассетов, API digest совпали; обложка `RELEASE_COVER_BETA4.png` 142 313 Б, sha256 `a41c98f1…`, raw-URL совпал). Независимый read-only аудит agent-1 — **PASS** (`a2a-my8p4e71-xqoawo`): релиз `502369733`, обложка, 5 ассетов, SHA256SUMS, refs и ветки совпали; его единственное замечание про незакоммиченный `Map.md` устранено docs-коммитом. Ограничения — FAW 5 без recovery/томов/симлинков, GUI-редактор содержимого и очередь операций не реализованы, реальный Linux/VM прогон не проводился.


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
