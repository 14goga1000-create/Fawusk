# Fawusk Beta 1 → Beta 1.1 — бета-релизы (Engine 2.0.1)

**Beta 1.1 (Engine 2.0.1)** — багфикс-релиз после первой беты: **44 реальных бага** исправлено в глубоком баг-ханте (18 engine + 8 Fawusk/FAW 4 + 18 web UI/UI-сервер), у каждого регресс-тест. Формат FAW 4 v1, криптография и дефолты не менялись. Версии: `beta 1.1`, Engine `2.0.1`, `lawo-av/2.0.1`, Windows-ресурсы `1.1.0.0`. Подробно — `CHANGELOG.md`, `RELEASE_RU.md`, `docs/TESTING.md`.

## Что исправлено в Beta 1.1
- **Engine 2.0.1 (18):** короткие записи/ошибки записи (faweng Indexed/Writer, archive Pack/WriteEntry, zstd Encoder, ZstdEncoder Write-after-Close); nil-аргументы/контекст (faweng, deflate, xz, facade); парсеры (RAR3 ext times, ZIP DOS-даты, PDF CR, CFB truncated, strconvx `0x_1`, полное чтение + `io.EOF` в archive/pefmt).
- **Fawusk / FAW 4 (8):** паники ELF при переполнении `phoff`/`poff+pfilesz`; CFB циклическая FAT-цепочка (69 КБ → 50 МБ); потеря больших base64-блоков (>2 МиБ); мёртвая приоритетная раскладка FAW 4; потеря ошибки `Close()` при распаковке; порча выбора формата в GUI после смены языка; неправильное имя архива для dot-файлов (`.env`).
- **Web UI / UI-сервер (18):** методы HTTP (`GET /api/quit`), строгий JSON, валидация snooze/пароля/путей, обычный файл вместо FIFO, симлинк-папки, Content-Disposition для не-ASCII, inline-видео, единый state snapshot, счётчик активных операций; фронт: sessionStorage-токен, локализованный 403, пароль после unlock, имя распаковки для многотомных/относительных путей, bold-заголовки модалки.
- **Проверки:** engine/root vet 0, тесты PASS, Linux build OK; fuzz engine 15 с × 7 PASS; GUI smoke PASS; `node --check` и UI-тесты PASS; fpCheck/EICAR — см. `docs/TESTING.md`.

## Beta 1 (Engine 2.0.0) — первый бета-релиз

**Beta 1 (Engine 2.0.0)** — первая бета Fawusk. Движок собственный, без сторонних зависимостей; формат **FAW 4 v1** заморожен и закреплён golden-фикстурами совместимости (SHA-256 в тестах). Старые архивы FAW 1–3 и FAW 4 (включая PBKDF2-шифрованные) читаются; новые по умолчанию — scrypt + AES-256-GCM. Подробный дайджест: `docs/WHAT_IS_NEW_BETA1.md`, обновление с альф: `docs/UPGRADING.md`, вопросы: `docs/FAQ.md`.

## Что вошло в Beta 1
- **Engine 2.0.0:** Go-модуль `engine/v2`, ноль сторонних зависимостей; pattern prefilter ведущего байта (`MatchLiteral` ~1,78×, `MatchClass` ~2,1×), CRC-64 ECMA slicing-by-16 (~1,38×, 3112 МБ/с), MD5 branchless (~1,20×, 471 МБ/с), Base64 12-битные таблицы (~1,3×, 1192 МБ/с); fuzz 7×30 с ≈ 4,5 млн execs без падений; soak `count=2` PASS; версии `2.0.0` / `lawo-av/2.0.0`.
- **FAW 4 v1 (заморожен):** 12 golden-фикстур `internal/faw4/testdata/` (79 347 Б: plain zstd/lzma2/auto/empty, legacy PBKDF2, PBKDF2, scrypt, recovery 2 %, тома, metadata/symlink) с закреплёнными SHA-256; fuzz 6 целей ≈ 3,82 млн execs без находок; soak 256 МиБ / 129 томов / 5 циклов encrypted+recovery+volumes.
- **CustomAV v6:** 15 новых детекторов; FP-аудит на 1200 чистых файлах — 0 находок, EICAR 100.
- **CLI:** `pack|unpack|list|verify|repair`, `--help`, `--version`; кодеки/уровни, пароль/env, recovery, тома, `--skip-scan`, `--yes`.
- **Windows GUI и Linux web UI:** реальный прогресс/отмена, модалка пароля, доступность, горячие клавиши; баннер/модалка Beta 1; обновления понимают теги `beta1`.
- **Документация:** новые `UPGRADING.md`, `FAQ.md`, `WHAT_IS_NEW_BETA1.md`; обновлены USER_GUIDE, CLI, SECURITY, QA_CHECKLIST, PERF, LINUX, ARCHIVE_FORMATS, SETTINGS; engine README/ROADMAP/COMPATIBILITY.
- **QA:** Windows/Linux CI, `scripts/windows_gui_smoke.ps1`, `scripts/linux_selftest.sh`, fuzz/soak, FP/EICAR, Linux build.

## Что осталось после Beta 1
- Внешний криптоаудит scrypt/AES-GCM/формата FAW 4 v1.
- Подпись сборок и политика SmartScreen (сборки пока неподписанные).
- Реальные прогоны на Linux-дистрибутиве и чистой Windows VM; CI `-race` (advisory, локально нет gcc/cgo).
- Длинные 60 с+ fuzz/soak кампании; 32-битная сборка/запуск (фикс счётчика томов проверен тестом логики).
- Известные ограничения: encrypted unpack последовательный по KDF; KDF-горутина при отмене pack досчитывается; публикация томов нетранзакционная (rollback best-effort); CustomAV — не антивирус, а статический анализ с EICAR-базой по умолчанию.
