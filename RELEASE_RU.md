# Fawusk Beta 1 — первый бета-релиз (Engine 2.0.0)

**Beta 1** — первый бета-релиз Fawusk. Собственный движок **Engine 2.0.0** без сторонних зависимостей, формат **FAW 4 v1** заморожен и закреплён golden-фикстурами совместимости, **CustomAV v6**, CLI и оба интерфейса (Windows GUI + веб-UI Linux). Старые архивы FAW 1–3 и FAW 4 (включая PBKDF2-шифрованные) читаются; новые по умолчанию — scrypt + AES-256-GCM. Подробный дайджест: `docs/WHAT_IS_NEW_BETA1.md`; переезд с альф: `docs/UPGRADING.md`; вопросы: `docs/FAQ.md`.

## Файлы релиза
- `Fawusk-beta1.exe` — Windows x64 portable (GUI + CLI в одном exe), FileVersion 1.0.0.0 / ProductVersion `beta 1`.
- `Fawusk-beta1-setup.exe` — Windows-установщик (NSIS, per-user, RU/EN).
- `Fawusk-beta1-linux-x64.tar.gz` — Linux x64 portable (`fawusk` + встроенный веб-UI).
- `Fawusk-beta1-linux-x64-installer.run` — Linux-установщик (self-extracting `sh`).
- `SHA256SUMS.txt` — SHA-256 только этих четырёх файлов Beta 1.

Обложка: `docs/covers/RELEASE_COVER_BETA1.png` (1600×900, новый современный стиль Fawusk: глубокий синий hero-панель, чистый светлый фон, карточка релиз-ноутов).

## Engine 2.0.0
- Go-модуль переведён на честный путь `engine/v2` (`module engine/v2`, в Fawusk `require engine/v2 v2.0.0` + `replace engine/v2 => ./engine`), всё дерево импортов обновлено; `go vet` чистый в обоих модулях.
- Ноль сторонних зависимостей: архивы, кодеки (deflate/zstd/LZMA/xz/zip/bzip2 и др.), крипто/хеши, финализатор, AV-движок и т.д. — свои.
- **Pattern matcher:** prefilter ведущего байта (`engine/internal/pattern/lead.go`, `pattern.go`): `BenchmarkMatchLiteral64KiB` 620,3 ns → 348,7 ns (~1,78×), `BenchmarkMatchClass64KiB` 536,8 мкс → 255,9 мкс (~2,1×).
- **CRC-64 ECMA slicing-by-16** (`engine/internal/checksum/crc64.go`): 29 156 → 21 032–21 067 нс (~1,38×, 2248 → 3110–3116 МБ/с), 0 allocs.
- **MD5 branchless** (4 цикла по 16 раундов, `engine/internal/checksum/md5.go`): 166 850 → 139 198 нс (~1,20×, 393 → 471 МБ/с), 0 allocs.
- **Base64 12-битные парные таблицы** (`engine/internal/encode/base64.go`, `base64_table.go`): 71 244 → 54 775–55 147 нс (~1,3×, 920 → 1188–1196 МБ/с), 2 allocs.
- **Fuzz Engine 30 с × 7 целей** (GOMAXPROCS=2, последовательно): LZMA1 142 786, LZMA2 121 492, xz NewReader 216 328, DecodeBlock 1 037 204, ScanAVInput 980 159, OpenIndexed 397 050, CompileMatch 1 563 873 execs — падений нет. Soak: `go test -count=2 archive/av/zip/zstd/xz/lzma/facade` PASS.
- Версии: `2.0.0`, `lawo-av/2.0.0`; обновлены engine README/ROADMAP/COMPATIBILITY и av README.

## FAW 4 v1 — формат заморожен
- **12 golden-фикстур** в `internal/faw4/testdata/` (79 347 Б декодированных данных): plain zstd/lzma2/auto/empty, encrypted legacy PBKDF2 / PBKDF2 / scrypt, recovery 2 %, тома (768+768+51 Б), metadata (mode/symlink/mtime). 6 непрозрачных фикстур (шифрованные и тома) хранятся как `.b64`, чтобы исходники чисто проходили CustomAV-скан; SHA-256 закреплены для декодированных байт в `faw4_compat_fixtures_test.go` — это исполняемый контракт совместимости v1.
- Тесты: парсинг заголовков, побайтовое извлечение (cached + streaming), неверный пароль (без создания dest), auto-repair после порчи байта, граница томов, metadata/symlink, детерминизм plain-архивов. `faw4_fixtures_gen_test.go` (`-tags faw4fixtures`) — генератор только для новой версии формата.
- **Fuzz (30 с × 6 целей, GOMAXPROCS=2, последовательно):** catalogue 1 126 374, password 146 197, read-archive 60 719, recovery-record 1 039 543, names/paths 1 255 799, KDF-params 187 193 ≈ **3,82 млн execs**, находок нет.
- **Soak** (`FAW_FAW4_SOAK=1`, GOMAXPROCS=4): 256 MiB streaming — pack 358,2 мс / unpack 405,9 мс (SHA-256 OK, архив 9 236 Б); 2 MiB random → 129 томов по 16 KiB OK; 5 циклов encrypted + recovery 5 % + volumes + неверный пароль OK.

## CustomAV v6
- 15 новых детекторов; **FP-аудит на 1200 чистых файлах** (System32 / GOROOT src / репозиторий) — **0 находок**, EICAR — 100.
- FP-аудит закреплён в `engine/av/fp_audit_test.go` (опционально `FAW_FP_AUDIT=1`), регрессионные тесты v6.
- Исправлен реальный FP, найденный релизным `fpCheck`: имена томов FAW 4 (`archive.faw.001`, `.faw.NNN`) больше не дают `FORMAT_EXTENSION_MISMATCH`; покрыто тестом `TestCustomAVFAWVolumeExtensionNotMismatch` (реальный mismatch с чужим расширением по-прежнему ловится). Политика «encrypted/split nested = incomplete» не ослаблялась.

## CLI и интерфейсы
- **CLI:** `pack | unpack | list | verify | repair`, `--help`, `--version` (`Fawusk beta 1 (engine 2.0.0; windows/amd64)`), кодеки/уровни (`--codec`, `--level`), пароль/переменные окружения, recovery 1–5 %, тома, `--skip-scan`, `--yes`.
- **Windows GUI:** реальный прогресс, отмена, модалка пароля, доступность, горячие клавиши; исправления Esc/IDCANCEL и default-кнопок из 0.27; расширенный `scripts/windows_gui_smoke.ps1`.
- **Веб-UI Linux:** баннер/модалка **Beta 1 вышла** (RU/EN, новый ключ `beta1ReleaseNoticeDismissed`, старые alpha-ключи удаляются); реальный прогресс `/api/progress`, отмена, ARIA-роли оверлея занятости, тосты ≤3, следующее имя архива; `node --check` и headless-проверки.
- **Обновления:** проверка понимает бета-теги (`beta1`, `beta 1`, `beta-2`; Beta 1 новее любой alpha 0.27); `updateChannel` = `new-engine`; alpha 0.27 бета-теги не видит — перейти на Beta 1 нужно вручную (см. `docs/UPGRADING.md`).

## Документация
- Новые: `docs/UPGRADING.md`, `docs/FAQ.md`, `docs/WHAT_IS_NEW_BETA1.md`.
- Обновлены: `docs/USER_GUIDE.md`, `docs/CLI.md`, `docs/SECURITY.md`, `docs/QA_CHECKLIST.md`, `docs/PERF.md`, `docs/LINUX.md`, `docs/ARCHIVE_FORMATS.md`, `docs/SETTINGS.md`, `docs/FAW4.md`, `docs/CUSTOMAV.md`, `docs/BETA1.md`, `engine/README.md`, `engine/ROADMAP.md`, `engine/COMPATIBILITY.md`, `engine/av/README.md`.
- Версии: `beta 1` в приложении/локализации, `1.0.0.0` в Windows-ресурсах, `engine 2.0.0`, `lawo-av/2.0.0`.

## Сборка и CI
- Артефакты: `dist/Fawusk-beta1.exe`, `dist/Fawusk-beta1-setup.exe`, `dist/Fawusk-beta1-linux-x64.tar.gz`, `dist/Fawusk-beta1-linux-x64-installer.run`, `SHA256SUMS.txt`.
- `.github/workflows/build.yml`: путь артефактов обновлён на `Fawusk-beta1*`; CI matrix (Windows/Linux), advisory race/GUI smoke.
- `installer/update_sums.py` пишет SHA-256 только для группы самой новой версии в `dist` (без накопления старых альф).
- Установщики: NSIS `VERSION 1.0.0`, `VERSION_FULL "beta 1"`; Linux-installer `VERSION='beta1'`, `VERSION_FULL='beta 1'`.

## Проверки
- Engine: `go vet ./...` 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (все пакеты); `GOOS=linux go build ./...` OK.
- Fawusk: `go vet ./...` 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk` 13,3 с, `internal/faw4` 8,6 с, `internal/l10n`, `security`; `GOMAXPROCS=4`); Linux build OK; `node --check linuxui/app.js` OK.
- `windows_gui_smoke.ps1` PASS на `dist/Fawusk-beta1.exe`; `--version` → `Fawusk beta 1 (engine 2.0.0; windows/amd64)`; VersionInfo 1.0.0.0 / `beta 1`.
- `fawusk.fpCheck` на релизном EXE и дереве исходников: **PASS** — 761 файл, raw 15 432 408 Б, zip 8 889 767 Б, **857/857 coverage**, clean score 0, findings 0, EICAR 100.
- Артефакты: `Fawusk-beta1.exe` 9 774 592 Б, `Fawusk-beta1-setup.exe` 3 333 487 Б, `Fawusk-beta1-linux-x64.tar.gz` 4 151 144 Б, `Fawusk-beta1-linux-x64-installer.run` 4 164 058 Б; `SHA256SUMS.txt` 371 Б — ровно 4 строки Beta 1 (без старых альф и без self-строки).

## Честно: что осталось после Beta 1
- Внешний криптоаудит scrypt/AES-GCM/формата FAW 4 v1.
- Подпись сборок и политика SmartScreen (сборки пока неподписанные).
- Реальные прогоны Linux-дистрибутива и чистой Windows VM; CI `-race` (advisory, локально нет gcc/cgo).
- Длинные 60 с+ fuzz/soak кампании; 32-битная сборка/запуск (фикс счётчика томов проверен тестом логики).
- Известные ограничения: encrypted unpack последовательный по KDF; KDF-горутина при отмене pack досчитывается; публикация томов нетранзакционная (rollback best-effort); CustomAV — не антивирус; `--yes` help vs код — открытый пункт QA; fuzz-кампании Beta 1 — 30 с на цель (не 60 с+), soak Engine — `count=2`, `-race` локально не запускался (нет gcc/cgo); FAW 4/скорость упаковки переизмерялись в alpha 0.26/0.27 (Engine 1.6.x), в Beta 1 новые замеры — точечные оптимизации выше.
