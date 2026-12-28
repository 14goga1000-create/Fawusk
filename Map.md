# Map.md — карта проекта Fawusk для будущих сессий

> Живой журнал для агентов. Читать в начале работы, дописывать после значимых изменений:
> что меняли, зачем, что это дало, где остановились, что дальше. Не переписывать историю —
> только дописывать сверху новую запись и обновлять раздел «Текущее состояние».

_Последнее обновление: 28.12.2026._

## Текущее состояние

- **Текущий релиз:** Fawusk **Beta 2**, Engine **2.1.0**, `lawo-av/2.1.0`, CLI `beta 2`. Код и артефакты интегрированы и прошли финальный прогон под Windows Job Object hard cap 3% CPU.
- **Git:** ветка `main`; базовый HEAD до Beta 2 `79415d0`. Релизная точка фиксируется тегом `beta2`.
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
- **Независимая проверка agent-1:** PASS по Beta 1; проверка Beta 1.1 запрошена после релиза.
- **Осталось после Beta 1.1:** внешний криптоаудит (scrypt/AES-GCM/FAW 4 v1), подпись сборок/SmartScreen, реальные прогоны Linux-дистрибутива и чистой Windows VM, `-race` в CI (локально нет gcc), длинные fuzz 60 с+ и soak; 32-битной сборки не было.

## Быстрая навигация по коду

| Путь | Что там |
|---|---|
| `core.go` | `appVersion = "beta 2"`, версия/брендинг |
| `customav.go`, `customav_*.go` | CustomAV v6: правила, FP-логика, вложенные контейнеры, `avFAWVolumeName` |
| `internal/faw4/` | FAW 4 v1: pack/read/repair/тома/шифрование; `testdata/` — 12 golden-фикстур (6 raw + 6 `.b64`) |
| `update.go`, `update_test.go`, `update_beta_test.go` | Проверка обновлений: `alpha`/`beta`-теги, Beta = 1000+n (Beta 1 выше всех альф) |
| `cli.go` | CLI: pack/unpack/list/verify/repair |
| `*_windows.go` | Windows GUI, диалоги, настройки (Esc/IDCANCEL, default-кнопки) |
| `linuxui/` | Web UI (RU/EN, баннер Beta 1, ключ `beta1ReleaseNoticeDismissed`, headless-проверки) |
| `engine/` | Собственный движок `module engine/v2` (нулевые сторонние зависимости): кодеки, архивы, `engine/av` |
| `engine/internal/` | Реализации deflate/zip/zstd/xz/lzma/pattern/checksum/encode и др. |
| `engine/av/` | CustomAV-детекторы, FP-аудит (`fp_audit_test.go`) |
| `installer/` | `build_linux.py`, `update_sums.py`, `windows/fawusk.nsi`, `make_assets.py` |
| `build.ps1`, `build.sh` | Сборка Windows/Linux |
| `scripts/windows_gui_smoke.ps1`, `scripts/linux_selftest.sh` | QA-автоматизация |
| `docs/` | USER_GUIDE, CLI, SECURITY, QA_CHECKLIST, PERF, LINUX, ARCHIVE_FORMATS, SETTINGS, FAW4, CUSTOMAV, BETA1, TESTING, WHAT_IS_NEW_BETA1, UPGRADING, FAQ, `covers/` |

## Как проверять (коротко и без нагрузки CPU)

- Go: `C:\Users\User\AppData\Local\Programs\Go\bin` в `PATH`; TEMP/TMP = `C:\Users\User\AppData\Local\Temp\opencode\2b_tmp`; для проверок дополнительно `GOMAXPROCS=1`, `-p 1`.
- Engine: `cd engine; go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- Fawusk: `go vet ./...; go test -p 1 -count=1 -timeout=600s ./...; GOOS=linux go build ./...`.
- UI: `node --check linuxui/app.js`; Go-тесты UI в общем прогоне.
- Релиз Beta 2: source-only CustomAV gate сканером `dist/Fawusk-beta2.exe` — 794 верхнеуровневых файла / 890 объектов, полное покрытие, `score 0`, `findings 0`, non-clean 0; EICAR 100. `scripts/windows_gui_smoke.ps1 -Exe dist/Fawusk-beta2.exe` — PASS.
- Сборка: `powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1 -NsisDir 'C:\Program Files (x86)\NSIS'`; `python -X utf8 installer/build_linux.py`; `python -X utf8 installer/update_sums.py dist`.
- **Правила:** все тесты, vet, build, benchmark, fuzz, check-build, node/gofmt и другие executable-проверки запускать только через `C:\Users\User\.config\opencode\run_cpu_limited.ps1 -CpuPercent 3`; дополнительно `GOMAXPROCS=1`, `-p 1`; никаких фоновых fuzz/soak/бенчмарков; `generate_image` не использовать (обложки только PIL/вектор); коммиты от `14goga1000-create <14goga1000@gmail.com>`; токен GitHub не хранить в `UserInfoOpenCode`; обложка в первой строке тела релиза — ровно один `<img>`; SHA256SUMS только по файлам текущей версии; agent-1 не пинговать без нужды.

## Хронология изменений (новое сверху)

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
