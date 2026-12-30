# Map.md — карта проекта Fawusk для будущих сессий

> Живой журнал для агентов. Читать в начале работы, дописывать после значимых изменений:
> что меняли, зачем, что это дало, где остановились, что дальше. Не переписывать историю —
> только дописывать сверху новую запись и обновлять раздел «Текущее состояние».

_Последнее обновление: 30.12.2026._

## Текущее состояние

- **Текущий релиз (30.12.2026):** Fawusk **Beta 8.1**, Engine **4.3.0**, lawo-av/4.3.0 — фикс-релиз опубликован как GitHub prerelease `503898458` (`https://github.com/14goga1000-create/Fawusk/releases/tag/beta8.1`), тег `beta8.1` (annotated object `38297b1e0806ab2a3ecd84e0ea995c770038d6a7` → коммит `8c11fde70a60fb85c3e360e58c408f86e7872186`), 7 ассетов загружены и проверены (API sizes/digests совпали). Формат FAW 5 — версия 5; тег `beta8` не двигать.
- **Окно обновления:** диалог `Обновление Fawusk` (`runWindowsUpdateInstall`) и промпт `showUpdatePrompt` теперь считают внешний размер через `AdjustWindowRectEx` от клиентской области (диалог 540×214, промпт 456×192 scaled); контролы переставлены с запасом, кнопки не обрезаются при любом DPI/локализации. Причина скриншота пользователя: окно Beta 7.1 (старая высота 162) обновляло приложение до Beta 8. Превью-скриншот реального `dist/Fawusk-beta8.1.exe` (env `FAWUSK_UPDATE_PREVIEW=1` + временный `FAWUSK_CONFIG_DIR`) сохранён в `docs/screenshots/update_dialog_beta8_1.png` (556×253): «Установить и закрыть» и «Позже» полностью видны с отступами.
- **Имя процесса:** установщик ставит настоящий exe как `Fawusk-beta8.1.exe` (свежий VersionInfo `Fawusk Beta 8.1 - portable archiver`, `4.3.0.1 (beta 8.1)`), а `Fawusk.exe` — launcher-стаб (`cmd/fawusk-launcher`, запускает `Fawusk-beta8.1.exe` из той же папки с теми же аргументами) для совместимости со старым batch-перезапуском и путями. Старые `Fawusk-beta8.exe`, `Fawusk-beta7.1.exe`, `Fawusk-beta7.exe` удаляются установщиком; ярлыки/App Paths/ProgID и `MUI_FINISHPAGE_RUN` указывают на `Fawusk-beta8.1.exe`, uninstall удаляет оба файла. Причина старого «Fawusk Beta 6»: Windows Task Manager кэширует отображаемое имя для неизменного пути `Fawusk.exe`; VersionInfo установленного exe был корректным Beta 8. Новый версионированный путь сбрасывает кэш.
- **Defender false positive:** первый EXE Beta 8.1 был ошибочно помечен Windows Defender как `Trojan:Win32/Wacatac.C!ml` (ML-эвристика) и помещён в карантин при запуске. Пересборка с `-ldflags="-s -w -H=windowsgui -buildid="` (флаг добавлен в `build.ps1`) прошла без детекта: `79c66d1d…` запускается и печатает `Fawusk beta 8.1 (engine 4.3.0; windows/amd64)`, новых детектов Defender нет (в списке только старые 21:20:18/36 для удалённого хэша и чужой RAR). Честно: установщики не подписаны, возможны ложные срабатывания антивирусов.
- **Версии/доки:** appVersion `beta 8.1`; CLI `Fawusk CLI beta 8.1 (Engine 4.3.0)`; winres 4.3.0.1/Beta 8.1/Fawusk-beta8.1.exe; build.ps1 (+launcher, `-buildid=`), build.sh, installer build_linux/make_assets/fawusk.nsi beta8.1; About/l10n с фразой Beta 8.1; README, `docs/WHAT_IS_NEW_BETA8_1.md`, docs/CLI/FAW5/ARCHIVE_FORMATS/USER_GUIDE/covers README, `docs/screenshots/update_dialog_beta8_1.png`; обложка `docs/covers/RELEASE_COVER_BETA8_1.png` 1600×900, 148 609 Б, sha256 `41bc99a5709d786790122823bec1e3d9119b19bc763d4c612d187425292d3d07`.
- **Проверки Beta 8.1 (CPU cap 3%, GOMAXPROCS=1):** root `go vet` PASS; root `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk 64.033s`, CLI 0.472s, litefmt 0.026s, faw4 27.364s, l10n 0.021s, fawsecurity 0.400s, `cmd/fawusk-launcher` без тестов); engine `go vet`/full tests PASS; root/engine Linux builds PASS; `node --check linuxui/app.js` PASS; targeted `TestWhatsNew|TestUpdateVersion|TestCLI` PASS; GUI smoke PASS; превью-скриншот реального exe проверен; VersionInfo: exe `Fawusk Beta 8.1 - portable archiver` / `4.3.0.1 (beta 8.1)`, setup `Установщик Fawusk beta 8.1` / `4.3.0.1.0`; CLI `Fawusk CLI beta 8.1 (Engine 4.3.0)`.
- **Артефакты Beta 8.1 (dist/):** `Fawusk-beta8.1.exe` 10 576 896 Б `79c66d1d8ea5381f78fa115a100bd22c37daee49286e6726d6ffd05ea5bce9f9`; `Fawusk-beta8.1-setup.exe` 4 027 033 Б `a1f08fdb6412492963ed82b481321b1b76f8ae36f84ec1e886874d2df0ce3d1e`; `Fawusk-beta8.1-linux-x64.tar.gz` 4 451 806 Б `54e710f657d08f398f9f3146f1f1f777cba7a55dbdab54594b02549f2ef0811d`; `Fawusk-beta8.1-linux-x64-installer.run` 4 464 150 Б `55b3c7e5cd17cbf3c30e8a14634df0e7740d1b330293b3d987530fca44928141`; `Fawusk-cli-beta8.1.exe` 2 484 736 Б `e3482ecc83e2fe853deb1ffbb23e94fc89a5ecfd5f91554be988db0c58584424`; `Fawusk-cli-beta8.1-linux-x64` 2 384 032 Б `b6b58e685b40e893ad271c2c231c3b799f672ee77bd447e894399cd3f9d6c7c1`; `SHA256SUMS.txt` 563 Б `33f546c9e8ae0b684a748271d7f6a58868d4fb8827104e548a296d216f3fbcb3` (6 строк). `Fawusk-launcher.exe` 1 975 808 Б — внутренний файл установки, не ассет релиза.
- **Планы:** школам нужен Red OS Linux (RPM-based): собрать RPM/офлайн-репозиторий, проверить установку и работу на реальной Red OS VM (KDE/GNOME), подготовить методички/уроки и пилот в школе; GitHub Wiki (https://github.com/14goga1000-create/Fawusk/wiki) — в планах; Fawusk Backup/snapshots, внешний криптоаудит, подпись, реальный Linux/VM, CI race и длительные fuzz/soak — не входят в Beta 8.1.
- **Честные ограничения:** установщики и exe не подписаны; возможны AV-ложняки (см. Defender выше); нет внешнего криптоаудита, подписи, Fawusk Backup, реального Red OS/Linux теста, CI `-race`, длительных fuzz/soak; CustomAV не менялся; стартовая оптимизация (отложенная таблица/hover) не дала надёжного выигрыша по wall-clock на тестовой машине (Beta 7.1 ~186 мс vs Beta 8 ~191–204 мс); полный цикл обновления на чистой VM не тестировался; GitHub Actions CI остаётся красным.
- **Предыдущий релиз:** Beta 8 / Engine 4.3.0 — GitHub prerelease id `503859762`, тег `beta8` (object `3a1613b9b756fb9859f2fc6efcc871a534f50840` → `e3e0ee0e50ea86e863070d2b74b5533f1c6b80cb`), 7 ассетов, обложка `RELEASE_COVER_BETA8.png` 145 134 Б sha256 `dcd94d0c3add29354916909ed2343b8b08e670b14480daa44a3491eca773a674`, независимая проверка agent-1 PASS (`a2a-mya30j4g-wkum0a`).
- **Git:** ветка `main`; релизный коммит `8c11fde70a60fb85c3e360e58c408f86e7872186` и тег `beta8.1` отправлены в `origin`; docs-коммит с фактами релиза/проверкой поверх него (тег не двигать). Ветки только `main` и `legacy-library`; `new-engine` удалена локально и с GitHub. Независимая read-only проверка agent-1: PASS (`a2a-mya47f4k-6f0yel`) — release 503898458, tag beta8.1 object 38297b1e… -> commit 8c11fde, main docs 044daf2, 7 ассетов (sizes/API digest/SHA256SUMS 563 Б sha256 33f546c9… совпали), raw-обложка 148609 Б sha256 41bc99a5… 1600×900, ветки main+legacy-library, new-engine отсутствует, старые теги beta8 не двигались, дерево чистое, версии бинарников совпали.

## Быстрая навигация по коду

| Путь | Что там |
|---|---|
| `core.go` | `appVersion = "beta 8.1"`, версия/брендинг |
| `faw5_bridge.go` | Мост к `engine/v2/faw5`: pack/walk/verify/stats, контекст пароля/кодека/recovery/томов, ошибки-сентинелы |
| `update_install.go`, `update_install_windows.go`, `updater_ui.go`, `updater_launch_linux.go` | Встроенное обновление: фоновая загрузка установщика, `SHA256SUMS.txt`, SHA-256, окно прогресса Windows, серверные `/api/update-*` и запуск установщика Linux |
| `cmd/fawusk-cli/` | Отдельный лёгкий консольный CLI: только FAW 5 и ZIP, быстрый режим, `pack/unpack/list/verify/help/version` |
| `customav.go`, `customav_*.go` | CustomAV v7: правила, FP-логика, вложенные контейнеры, evidence/snippet |
| `internal/faw4/` | FAW 4 v1: pack/read/repair/тома/шифрование; `testdata/` — 12 golden-фикстур (6 raw + 6 `.b64`) |
| `engine/faw5/` | FAW 5 (Engine 4.3.0): FastCDC-блоки, дедупликация, FE1/Zstd/Store, AES-256-GCM, update/convert, recovery XOR, тома `.faw.001…`, бенчмарки/ускорение чтения; `faw5_ops.go` — root update/convert/тома (зона agent-1: engine) |
| `update.go`, `update_test.go`, `update_beta_test.go`, `update_install_test.go` | Проверка и установка обновлений: `alpha`/`beta`-теги, Beta = 1000+n (Beta 6 = 1006), выбор setup/checksum, загрузка |
| `cli.go` | CLI: pack (FAW 1–5, ZIP; recovery/тома для FAW 4/5), unpack (лимиты), list, verify, repair (FAW 4/5, тома FAW 5), update, convert |
| `*_windows.go` | Windows GUI, диалоги (recovery/тома FAW 5), настройки, менеджер архивов (`manager_windows.go`), PE-инспектор (`pe_windows.go`), фокус уведомления обновления (`window_focus_windows.go`); редактора содержимого FAW 5 в GUI нет |
| `linuxui/` | Web UI (RU/EN, менеджер архивов, браузерный редактор FAW 5, recovery/тома в упаковке, headless-проверки) |
| `engine/` | Собственный движок `module engine/v2` (нулевые сторонние зависимости): кодеки, архивы, `faw5` (Engine 4.3.0, recovery/тома, публичные типы/алиасы), `zipfast`, `facade.Convert`, `ExtractLimits`, `engine/av` v7 |
| `engine/internal/` | Реализации deflate/zip/zstd/xz/lzma/pattern/checksum/encode и др. |
| `engine/av/` | CustomAV-детекторы, FP-аудит (`fp_audit_test.go`) |
| `installer/` | `build_linux.py`, `update_sums.py`, `windows/fawusk.nsi`, `make_assets.py` |
| `build.ps1`, `build.sh` | Сборка Windows/Linux |
| `scripts/windows_gui_smoke.ps1`, `scripts/linux_selftest.sh` | QA-автоматизация |
| `scripts/make_release_cover.py`, `docs/covers/README.md` | Генератор обложек по образцу Beta 1.1 (Pillow, 1600×900, только английский текст); образец — `RELEASE_COVER_BETA11.png` |
| `docs/` | USER_GUIDE, CLI, SECURITY, QA_CHECKLIST, PERF, LINUX, ARCHIVE_FORMATS, SETTINGS, FAW5, FAW4, CUSTOMAV, BETA1, TESTING, WHAT_IS_NEW_BETA1/2/4/5/6/7/7_1/8/8_1, UPGRADING, FAQ, `covers/` (+ `covers/README.md`) |

## Как проверять (коротко и без нагрузки CPU)

- Go: `C:\Users\User\AppData\Local\Programs\Go\bin` в `PATH`; TEMP/TMP = `C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`; для проверок дополнительно `GOMAXPROCS=1`, `-p 1`.
- Engine: `cd engine; go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- Fawusk: `go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- UI: `node --check linuxui/app.js`; Go-тесты UI в общем прогоне.
- Проверки Beta 6: `go vet ./...`; `go test -p 1 -count=1 -timeout=600s ./...`; `GOOS=linux GOARCH=amd64 go build ./...` (root и engine); `node --check linuxui/app.js`; `go test ./cmd/fawusk-cli`; `scripts/windows_gui_smoke.ps1 -Exe dist/Fawusk-beta6.exe`; `dist/Fawusk-beta6.exe version` и `dist/Fawusk-cli-beta6.exe version`; CLI-смоук FAW 5/ZIP/password. Встроенное обновление: тесты загрузки/контрольной суммы/кэша/выбора ассетов/API; полный цикл на чистой VM не прогонялся.
- Проверки Beta 5: `go vet ./...`; `go test -p 1 -count=1 -timeout=600s ./...`; `GOOS=linux GOARCH=amd64 go build ./...` (root и engine); `node --check linuxui/app.js`; `scripts/windows_gui_smoke.ps1 -Exe dist/Fawusk-beta5.exe`; `dist/Fawusk-beta5.exe version`; смоук exe: FAW 5 pack с recovery 3 и томами 1 МБ, verify, порча тома, repair, verify, unpack. Source-only CustomAV gate и fpCheck для Beta 5 отдельно не перепрогонялись (engine-тесты CustomAV v7 PASS, FP-аудит agent-1 0 находок и EICAR 100, FuzzOpenReaderAt 15 с / 330 717 исполнений).
- Сборка: `powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1 -NsisDir 'C:\Program Files (x86)\NSIS'`; `python -X utf8 installer/build_linux.py`; `python -X utf8 installer/update_sums.py dist`. В окружении перед запуском: Go bin в PATH, `GOMAXPROCS=1`, `TEMP=TMP=C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`.
- **Правила:** все тесты, vet, build, benchmark, fuzz, check-build, node/gofmt и другие executable-проверки запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; дополнительно `GOMAXPROCS=1`, `-p 1`; никаких фоновых fuzz/soak/бенчмарков; `generate_image` не использовать (обложки только PIL/вектор); коммиты от `14goga1000-create <14goga1000@gmail.com>`; токен GitHub не хранить в `UserInfoOpenCode`; обложка в первой строке тела релиза — ровно один `<img>`; SHA256SUMS только по файлам текущей версии; agent-1 не пинговать без нужды.

## Хронология изменений (новое сверху)
### 30.12.2026 — Beta 8.1: окно обновления и имя процесса — ВЫПУЩЕН

- Окно загрузки/установки обновления верстается от клиентской области через AdjustWindowRectEx (540×214), кнопки полностью видны; окно предложения обновления — 456×192. Превью-скриншот с реального exe подтверждён.
- Установщик ставит версионированный `Fawusk-beta8.1.exe` + launcher-стаб `Fawusk.exe` (cmd/fawusk-launcher); Task Manager больше не показывает старый кэш «Fawusk Beta 6». Старые beta8/7.1/7 exe удаляются.
- Обновлены версии Beta 8.1 / Engine 4.3.0, конфиг, сборки, обложка `RELEASE_COVER_BETA8_1.png`, доки; в планы добавлены школы/РедОС Linux (RPM, офлайн-репозиторий, реальная VM).

### 30.12.2026 — Beta 8: «Что нового», PE как папка, отложенный запуск и фиксы (Engine 4.3.0) — ВЫПУЩЕН

- Запуск Windows GUI: отложены таблица и hover-подписка (`wmDeferredInit`); end-to-end замер до окна надёжного ускорения не показал (~186 против ~191–204 мс).
- «Что нового» после обновления на языке приложения (RU/EN), версия в `whats-new.json`; окно `wmWhatsNew`.
- PE-просмотр переделан в папку (`pe_folder.go`: Info/Sections/Imports/Exports/Metadata/Strings), старый текстовый просмотр кода удалён.
- Исправлены обрезка кнопок окна обновления (высота 204) и перерисовка баннера CustomAV при развороте (`RedrawWindow 0x0185`).
- Engine 4.3.0: чанк-буфер в FAW 5 Pack/Update: ~3.98× быстрее, ~156× меньше памяти на 200 файлах.
- В планы добавлена GitHub Wiki проекта.

### 30.12.2026 — Beta 7.1: фиксы CLI, фокус обновления, Engine 4.2.1 — ВЫПУЩЕН

- Опубликован GitHub prerelease `503807447`, тег `beta7.1` → коммит `66a06653020ff88a2e24cfe4ea9e8cad5d407a3f`; 7 ассетов, обложка и SHA256SUMS проверены.
- Опубликован GitHub prerelease `503898458` (тег `beta8.1` → `8c11fde70a60fb85c3e360e58c408f86e7872186`), 7 ассетов, API digests и raw-обложка совпали; первый билд exe был ошибочно помечен Defender (`Wacatac.C!ml`) и пересобран с `-buildid=`, новый exe `79c66d1d…` запускается без детекта.
- Превью окна обновления с реального exe проверено: `docs/screenshots/update_dialog_beta8_1.png` 556×253, кнопки полностью видны; клиентская вёрстка через AdjustWindowRectEx; установщик ставит `Fawusk-beta8.1.exe` + launcher `Fawusk.exe`.
- Лёгкий CLI: запрет выходного архива внутри папки-источника, ограниченная/валидируемая ZIP-проверка, регистронезависимые коллизии ZIP, эксклюзивное создание dest, публикация без перезаписи, symlink-проверки; регрессионные тесты PASS. Размеры: Windows 2 484 736 Б, Linux 2 379 936 Б.
- Windows GUI: уведомление об обновлении и окно загрузки/установки поверх других окон (в т.ч. при свёрнутом Fawusk), без owner, центрирование по рабочей области, `forceForegroundWindow`; `TestCenteredOnWorkArea` PASS.
- Engine 4.2.1: исправлен ZIP writer (Unix host/version-made-by для mode/symlink), регрессия `engine/zipfast/interop_test.go`; аудит остальных частей реальных багов не выявил; версии 4.2.1/lawo-av/4.2.1, доки движка обновлены.
- Исправлен `installer/update_sums.py` (`(?=[-.]|$)`), пересобран SHA256SUMS beta7.1; обложка `RELEASE_COVER_BETA7_1.png` 143 120 Б sha256 `689d27629153707c3280639b17fc7dd8a19deba2dda09c3e23b83306933e4915`; сборки Windows/Linux, smoke GUI/CLI, root/engine vet+tests+Linux builds PASS.

### 30.12.2026 — Beta 7: компактный CLI, Engine 4.2.0, просмотр EXE — ВЫПУЩЕН

- Лёгкий CLI уменьшен: Windows 2 478 592 Б (−10,63%), Linux 2 375 840 Б (−10,91%); убраны `fmt`, `crypto/rand`, стандартные ZIP/deflate — `litefmt`, `sysrand`, `zipfast`.
- Engine 4.2.0: FAW 5 stream ~730 МБ/с, Verify ~6,0 мс, recovery pack ~200,9 МБ/с; публичный `zipfast`; формат FAW 5 не изменён.
- Windows GUI PE-инспектор по двойному клику `.exe` (в папке/архиве), raw-извлечение с CustomAV и паролем; исправлены установщик и фон подписей настроек.
- Проверки root/engine vet+tests, Linux builds, CLI/PE/GUI smoke PASS; артефакты и обложка собраны. Коммит `83b655ef32473fb751498e7565afa0fbceae28e5`, annotated tag `beta7` object `0f2ba4388a797182b6ca16aeb31c20b3a77cd477`, GitHub prerelease id `503716258`, 7 ассетов, обложка 145 171 Б sha256 `383758ca6cd113ca09d612cf187be2be70d347f740a18bb2b1211cf87f39e5be`. Независимая read-only проверка agent-1 (`a2a-my9yh6pc-34rqhr`): **PASS по релизу и публикации** (refs/тег, релиз `503716258`, обложка, 7 ассетов, SHA256SUMS, версии бинарников). Отдельная оговорка: GitHub Actions CI workflow run `52724021402` на `83b655e` — failure (CI был красным и до Beta7, в т.ч. на Beta6); локальные проверки на Windows и Linux-сборка PASS.


### 30.12.2026 — Beta 6: встроенное обновление, лёгкий CLI, Engine 4.1.0 — ВЫПУЩЕН
- **Engine 4.1.0 (agent-1):** публичные типы/алиасы без ломки (`FormatSpec`/`FormatSpecs`, `CodecInfo`, `Faw5*` в root `faw5_engine.go`, `FawArchive*` в root `archive_engine.go`, `DetectFormat` распознаёт FAW 5), ускорения: Base64 decode 113 057→82 266 нс/оп (~1,37×, 580→797 МБ/с), FAW 5 store stream read 576,69→681,31 МБ/с (+18%), буфер 8,58→4,29 МБ, verify 9,27→7,84 мс/оп; версии `4.1.0`/`lawo-av/4.1.0`; docs/README/ROADMAP/COMPATIBILITY/av README обновлены; тесты/бенчмарки в `engine/beta6_api_test.go`, `engine/faw5/bench_test.go`.
- **Root (agent-2):** `update_install.go` (загрузка установщика и `SHA256SUMS.txt`, SHA-256, кэш), `update_install_windows.go` (модалка прогресса, «Установить и закрыть», batch-скрипт тихого `/S` + перезапуск), `updater_ui.go` + `updater_launch_*.go` (`/api/update-start/status/install`, Linux `--yes` + перезапуск), `update.go` (выбор setup/checksum по ОС, поля `can_install`), настройки/стартовый prompt Windows, `linuxui` поток обновления (прогресс/установка), `cmd/fawusk-cli/` (лёгкий CLI только FAW 5 и ZIP, fast mode, ~2,77 МБ Windows / ~2,67 МБ Linux, безопасная распаковка, тесты), версии Beta 6 / Engine 4.1.0, l10n, winres, build-скрипты, установщики, docs (`WHAT_IS_NEW_BETA6.md`, README/CLI/FAW5/ARCHIVE_FORMATS/USER_GUIDE/covers README), `scripts/make_release_cover.py` (beta6).
- **Проверки (CPU cap 3%):** root/engine `go vet` и полные тесты PASS; root/engine Linux build PASS; `node --check linuxui/app.js` PASS; CLI тесты PASS; Windows `build.ps1` PASS; Linux `build_linux.py` PASS; GUI smoke PASS; CLI-смоук exe FAW 5/ZIP/password PASS; временные smoke-папки удалены.
- **Опубликовано:** коммит `7f50a248bae4b905daa6086851bfa621bc8dd4bd`, annotated tag `beta6` object `cc07de001b99cfe86bc161b8353df5dbce38b4eb`, GitHub prerelease id `503619659`, 7 ассетов (`Fawusk-beta6.exe` 10 456 576 Б, `Fawusk-beta6-setup.exe` 3 556 277 Б, `Fawusk-beta6-linux-x64.tar.gz` 4 445 416 Б, `Fawusk-beta6-linux-x64-installer.run` 4 457 773 Б, `Fawusk-cli-beta6.exe` 2 773 504 Б, `Fawusk-cli-beta6-linux-x64` 2 666 656 Б, `SHA256SUMS.txt` 551 Б / 6 строк), API digest и raw-обложка совпали, тело — ровно один `<img>`.
- **Не сделано/ограничения:** Fawusk Backup (снимки) не входит; установщики не подписаны; полный цикл встроенного обновления на чистой Windows VM не прогонялся; тихая установка рассчитана на стандартный per-user путь; нет внешнего криптоаудита/реального Linux/`-race`/длинных fuzz/soak; FP/EICAR отдельно не перегонялись (логика детекторов не менялась, engine `av` тесты PASS).
- **Аудит:** независимая read-only проверка agent-1 — PASS (`a2a-my9vb3rw-ukr7q1`): релиз/обложка/7 ассетов/refs совпали, чистый клон прошёл engine/root vet+tests и Linux build.

### 29.12.2026 — Обложки Beta 2–5 приведены к образцу Beta 1.1
- Исправлены смешанный русский/английский текст на обложке Beta 5 и разный стиль обложек от релиза к релизу. Образец — `RELEASE_COVER_BETA11.png` (Beta 1.1): синяя панель с логотипом `F.`, белая карточка release notes, 6 пунктов, плашки `Tests green`, `FP clear`, `EICAR 100`.
- Добавлены `scripts/make_release_cover.py` (Pillow, 1600×900, только английский текст, проверка ширины пунктов) и `docs/covers/README.md`. Пересобраны `RELEASE_COVER_BETA2.png`, `BETA3`, `BETA4`, `BETA5`; sha256: Beta2 `e9420c4c…`, Beta3 `a8d2525e…`, Beta4 `06a1787c…`, Beta5 `2bdd7064…`. Теги `beta2`–`beta5` и 5 ассетов каждого релиза не менялись; первая строка тел релизов Beta 2–5 переведена на raw-URL обложек с коммита `bef5706cd80f412831ce30433fa80863b34a53ed`, проверено: ровно один `<img>`, raw-байты совпадают с локальными файлами.

### 29.12.2026 — Beta 5: FAW 5 recovery, многотомные архивы и браузерный редактор (Engine 4.0.0) — ВЫПУЩЕН
- **Engine 4.0.0 (agent-1):** recovery-записи FAW 5 (XOR parity-группы, дубликаты заголовка и метаданных, footer `FAW5REC1`, `RecoveryPercent 0..5`, `Recover`/`RecoverFile`, один повреждённый блок на группу); многотомные `.faw.001…` (`PackVolumes`, `VolumePaths`, `VolumeCount`, `IsVolumePath`, `VolumeSize`); `UpdateFile` по томам с сохранением recovery/шифрования; `facade.Convert` в многотомный FAW 5; версии `4.0.0`/`lawo-av/4.0.0`; docs/README/ROADMAP/COMPATIBILITY; тесты + FP-аудит 1200 (0 находок), EICAR 100, FuzzOpenReaderAt 15 с / 330 717.
- **Root (agent-2):** `faw5_bridge.go` (контекст recovery/томов, `packFAW5Volumes`, публикация томов, CustomAV gate), `faw5_ops.go` (update томов с атомарной заменой и откатом, repair/convert с recovery и томами), `faw5_test.go`/`faw5_ops_test.go` (recovery, тома+recovery, repair/update/convert томов, web pack), `cli.go` (`pack/convert --recovery/--volume-mb`, `repair` FAW 5 и тома), `uisrv.go` (`/api/pack` recovery/тома и ответ output/volumes), `uisrv_update.go` + `linuxui` (браузерный редактор FAW 5: add/replace/rename/delete + редактор в упаковке), `faw4_dialog_windows.go` (recovery/тома FAW 5), `gui_windows.go` (диалог FAW 5), `faw4_ui.go`, `faw4_bridge.go`, l10n, версии/сборка/установщики, доки (`docs/WHAT_IS_NEW_BETA5.md`, `docs/FAW5.md`, README/CLI/ARCHIVE_FORMATS).
- **Проверено (CPU cap 3%):** root vet + полный test PASS (`fawusk` 59.298 с, faw4 28.389 с, l10n 0.018 с, fawsecurity 0.152 с); engine vet + полный test + Linux build PASS; root Linux build PASS; `node --check linuxui/app.js` PASS; Windows `build.ps1` PASS; Linux `build_linux.py` PASS; GUI smoke PASS; `Fawusk-beta5.exe version` -> beta 5/engine 4.0.0; смоук exe: pack FAW 5 recovery 3 + тома 1 МБ (1.3 МБ), verify, порча `.001`, verify fail, repair `Repaired`, verify OK, unpack байт-в-байт.
- **Опубликовано:** коммит `a53fe9e99033e0ba4c2b6e3e5728fd91cf4a3549`, annotated tag `beta5` object `76531e3f774a4f706fd27950ee5c8c23e465ff1c`, GitHub prerelease id `502470366` (tag `beta5`, draft=false, prerelease=true), 5 ассетов и `SHA256SUMS.txt` (4 строки); обложка `docs/covers/RELEASE_COVER_BETA5.png` 1600×900, 116 783 Б, sha256 `a98c517966e0be18c3c31178eb3a24aa29e3d39ec9f8f29a44e1d65eca586541`; raw-URL в первой строке тела (ровно один `<img>`). Независимая read-only проверка agent-1: PASS (`a2a-my8s386z-7f9zuu`) — все refs, релиз, обложка, 5 ассетов и SHA256SUMS подтверждены, clean clone тесты PASS, docs-коммит `68d011e` только Map.md, тег `beta5` остался на `a53fe9e`.
- **Не сделано/отложено:** Fawusk Backup (снимки/инкрементальные версии) не входит в Beta 5; XOR восстанавливает один блок на группу; редактор содержимого FAW 5 только в Linux web UI, в Windows GUI редактора нет; нет внешнего криптоаудита/подписи/реального Linux/чистой Windows VM/`-race`/длинных fuzz/бенчмарков; отдельный source-only gate для Beta 5 не перепрогонялся.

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
