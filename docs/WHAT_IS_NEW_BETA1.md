# Fawusk Beta 1 — что нового (Engine 2.0.0)

**Beta 1** — первый бета-релиз Fawusk и итог всей альфа-линейки **alpha 0.16 → 0.27**. Внутри — собственный движок **Engine 2.0.0** без сторонних библиотек, замороженный формат **FAW 4 v1** (Zstd/LZMA2/auto, scrypt + AES-256-GCM, Reed–Solomon, тома, права и symlink), **CustomAV v6** с 15 новыми детекторами и нулевым FP-аудит, полноценный **CLI** (`pack`/`unpack`/`list`/`verify`/`repair`), переработанный **Windows GUI** и **веб-интерфейс Linux** с реальным прогрессом и отменой. Поверх alpha 0.27 в Beta 1 добавлены брендинг/версии (`beta 1`, числовая `1.0.0`, Engine `2.0.0`), распознавание `beta`-тегов в проверке обновлений и обновлённые руководства.

> **Коротко для тех, кто ждал:** это уже не «очередная альфа». Архивы FAW 1–3 и FAW 4 v1, созданные в alpha, открываются в Beta 1; старые PBKDF2-архивы читаются; новые архивы по умолчанию шифруются scrypt + AES-256-GCM. Подробный переход — в `docs/UPGRADING.md`, частые вопросы — в `docs/FAQ.md`.

## Файлы релиза

| Файл | Что это |
|---|---|
| `Fawusk-beta1.exe` | Windows x64, портативный запуск (GUI + CLI в одном exe) |
| `Fawusk-beta1-setup.exe` | Windows-установщик (per-user, без прав администратора, RU/EN) |
| `Fawusk-beta1-linux-x64.tar.gz` | Linux x64, портативный (`fawusk` + встроенный веб-UI) |
| `Fawusk-beta1-linux-x64-installer.run` | Linux-установщик (POSIX `sh`, self-extracting, RU/EN) |
| `SHA256SUMS.txt` | SHA-256 всех четырёх артефактов |

Версия в `--version`: `Fawusk beta 1 (engine 2.0.0; windows/amd64)` / `linux/amd64`. Ресурсы Windows exe: `1.0.0.0`, ProductVersion `beta 1`. Релизный тег — `beta1`.

---

## 1. Собственный движок Engine 2.0.0: ноль сторонних зависимостей

- **Нет внешних Go-модулей.** Go-модуль движка — `module engine/v2`; в `Fawusk/go.mod` только локальный `require engine/v2 v2.0.0` + `replace engine/v2 => ./engine`; `go.sum` отсутствует; у `engine/go.mod` нет `require`. Все импорты в Fawusk и тестах — `engine/v2/...`. `go list -deps` не содержит сторонних пакетов.
- **Собственные кодеки и парсеры** вместо библиотек:
  - `internal/zstd` — декодер Zstandard по RFC 8878 (raw/RLE/compressed blocks, FSE/Huffman, repeat offsets, multi-frame, skippable frames, XXH64) и свой LZ77-энкодер (Fastest/Default/Best);
  - `internal/lzma` + `internal/xz` — LZMA1/LZMA2, BCJ/Delta, XZ reader/writer (CRC32/CRC64/SHA-256, Index, concatenated streams);
  - `internal/sevenzip` — 7z-ридер, в т. ч. многотомные `.7z.001`;
  - `internal/rar` — декодер RAR 1.5–4.x и RAR 5.x (stored/LZ, solid, multi-volume, Unicode-имена, CRC, определение ссылок/шифрования);
  - `internal/deflate`, `internal/checksum` (SHA-256, MD5, CRC32/CRC64, XXH64), `internal/encode` (hex/base64/varint/UTF-16), `internal/pattern` (zero-import Thompson NFA для сигнатурных regex), `internal/json`, `internal/zip`, `internal/faweng` (FE1/FAWENG01).
- **Стандартная библиотека** осталась только на границах ABI (`io`/`context`/`time`/`os` и т. п. в публичных сигнатурах); production-пакеты `av`/`archive`/`cmd/fawarc`/`facade` не импортируют stdlib напрямую.
- **Единый фасад `engine.Engine`**: `Scan`, `ScanReader`, `ScanArchive`, `ScanFAWARC`, `ScanFAWENG`, `Pack`, `Extract`, `DetectFormat` + новые `Inspect`/`Verify` (проверка контейнера без распаковки, лимиты `MaxEntries`/`MaxTotalBytes`).
- **Скорость Engine 2.0.0 (Beta 1, GOMAXPROCS=4, бенчи по одному — до → после):**
  - pattern prefilter ведущего байта: `MatchLiteral64KiB` 620,3 → 348,7 нс (~1,78×, 115 559 → 205 551 МБ/с), `MatchClass64KiB` 536,8 → 255,9 мкс (~2,1×, 133,5 → 280,1 МБ/с);
  - CRC-64 ECMA slicing-by-16: 2247,78 → 3110–3116 МБ/с (~1,38×), 0 allocs;
  - MD5 branchless (4×16 раундов): 392,78 → 470,81 МБ/с (~1,20×), 0 allocs;
  - Base64 12-битные парные таблицы: 919,88 → 1188–1196 МБ/с (~1,3×), 2 allocs.
- **Скорость (последние опубликованные замеры кодеков, Engine 1.x; в Beta 1 не переизмерялись):**
  - Zstd-энкодер Fastest — ~278 МБ/с; декодер — 682/1573/592 МБ/с (текст/повтор/случайные данные); pooled `ZstdDecodeAll` — 3,2 ГБ/с (1 поток) и 12,2 ГБ/с на 16 потоках;
  - FE1 — 556 МБ/с encode / 1185 МБ/с decode;
  - LZMA2 — ~301/651 МБ/с, XZ — ~184/300 МБ/с (замеры alpha 0.18, не переизмерялись);
  - hex encode/decode — 922,5/1090,3 МБ/с, CRC32 IEEE — 2851,5 МБ/с, CRC32C — 2884,3 МБ/с (CRC-64/MD5/base64 — см. выше, Beta 1);
  - CustomAV на чистом тексте — ~519 МБ/с (ориентир).
- **QA Engine 2.0.0:** fuzz 30 с × 7 целей (LZMA1, LZMA2, xz NewReader, DecodeBlock, ScanAVInput, OpenIndexed, CompileMatch) — ≈4,5 млн execs, падений нет; soak `go test -count=2 archive/av/zip/zstd/xz/lzma/facade` PASS; FP-аудит 1200 чистых файлов → 0, EICAR 100.

## 2. FAW 4 v1: формат заморожен

- **Кодеки:** Zstd (быстро), LZMA2 в XZ (сильно), `auto` (каждый блок пробуется обоими, сохраняется меньший). Уровни 1 / 6 / 9; блочная структура 4/8/16 МиБ.
- **Шифрование:** scrypt (RFC 7914, `N=32768, r=8, p=1`, 32 МиБ) + AES-256-GCM; шифруются и данные, и каталог (имена, размеры, права, mtime, цели ссылок). **Новые архивы по умолчанию — scrypt**; старые архивы с PBKDF2-HMAC-SHA256 (id 1) и legacy id 0 читаются как раньше.
- **Восстановление:** Reed–Solomon над GF(256), 1–5 %, срезы по 64 КиБ, авторемонт при чтении и явный `repair`; межпроцессный lock `.fawusk-repair.lock` (`LockFileEx`/`flock`), понятная ошибка «занято» вместо тихой порчи; автоочистка устаревших (>24 ч) `.fawusk-unpack-*`/`.fawusk-*.tmp`.
- **Тома:** `<имя>.faw.001`, `.002`, … (базовый `.faw` не создаётся), размер тома 0–1 048 576 МиБ, до 4096 томов (счётчик 64-битный — исправлено переполнение).
- **Метаданные:** права доступа (mode), mtime, каталоги, символические ссылки на Unix; setuid/setgid снимаются; ссылки наружу/абсолютные отклоняются.
- **Надёжность:** fsync временных файлов и томов по умолчанию (durability), staged-публикация, без перезаписи существующих файлов; при отмене — отмена через контекст и очистка.
- **Границы:** 100 000 путей, 8 ГиБ на файл, 20 ГиБ распакованного итога, каталог до 64 МиБ.
- **Скорость (alpha 0.26 / Engine 1.6.x, 32 МиБ; в Beta 1 путь FAW 4/кодеков не менялся, доп. замеры Beta 1 — в п.1a):**
  - scrypt по умолчанию ~57 мс (в alpha 0.24 было 70,5 мс);
  - упаковка zstd `NoSync` — 38,9 мс (~861 МБ/с); с fsync — порядка +24 мс по замерам alpha 0.24;
  - распаковка cached — 68,3 мс (~492 МБ/с), streaming — 73,1 мс (~459 МБ/с), большой файл — ~592 МБ/с;
  - recovery pack/unpack — ~817/~491 МБ/с;
  - зашифрованная упаковка (scrypt) — 72–98 мс (340–465 МБ/с, KDF перекрыт с планированием/чтением/сжатием); распаковка — 117–136 мс (246–286 МБ/с, KDF последователен);
  - soak alpha 0.26: 128 МиБ sparse streaming pack 176 мс/unpack 316 мс; 65 томов по 2 МиБ; 5 циклов encrypted+recovery+volumes+wrong-password ~1,6 с — OK.
- Формат **FAW 4 v1 заморожен** (alpha 0.24); обещание совместимости — чтение v1 в будущих версиях, несовместимые изменения только в новом формате.

## 3. CustomAV v6: 15 новых детекторов и FP-аудит

- Добавлено **15 детекторов** (5 для скриптов, 7 для PE, 2 для ELF, 1 для Office) — волна v6 wave2 поверх v4/v5: обходы AMSI/ETW, HTA download-exec, stealer/webhook exfil, PE-упаковщики/подозрительные секции/TLS/ресурсы, ELF-особенности, Office-макросы и т. д. (полный список — `docs/CUSTOMAV.md`).
- **FP-аудит:** 450 чистых локальных файлов на старте v6 (314 срабатываний сведены к **0**), для Beta 1 расширен до **1200 чистых файлов** (System32 / GOROOT src / репозиторий) — **0 находок**; EICAR — **100/100**.
- **Проверка релизного exe (alpha 0.27, внешний `fpCheck`):** 737 файлов, raw 14 759 427 Б, zip 8 393 691 Б, **817/817 non-clean 0**, score 0, EICAR 100. Для Beta 1 число будет перепроверено после сборки (см. `docs/QA_CHECKLIST.md`).
- **Политика:** статический анализ без запуска файлов; вердикты clean/review/block/incomplete; согласие «Всё равно» привязано к SHA-256 и размеру архива и не сохраняется; при упаковке сканирование включено по умолчанию (`--skip-scan`/галочка — осознанный обход); вложенные ZIP/FAW и внешние контейнеры сканируются до глубины 3; отчёты JSON и шифрованные `FAWSEC1` (AES-256-GCM + PBKDF2-HMAC-SHA256 200k).
- **Честно:** это не антивирус, не sandbox и не облачная репутация; база по умолчанию содержит только EICAR; возможны ложные срабатывания и пропуски; `customav_signatures.json` рядом с exe дополняет базу и при ошибке закрывает проверку (fail closed).

## 4. CLI: pack / unpack / list / verify / repair

- В том же бинарнике, что GUI и Linux-сервер. Команды: `pack`, `unpack`, `list`, `verify`, `repair`, `help`, `version`, `--help`, `--version`.
- `pack`: `--format faw4|faw3|faw2|faw1|zip`, `--codec auto|zstd|lzma2`, `--level 1|6|9`, `--password`, `--recovery 0..5`, `--volume-mb 0..1048576`, `--skip-scan`, `-o`.
- `unpack`: `-d`, `--password`, `--selected` (повторяемый/через запятую), `--yes` (только после полного риск-сканирования; не отменяет пароль/целостность/пути/лимиты).
- `list` — каталог в виде `тип режим размер имя` (`d`/`-`/`l`); `verify` — полная проверка без записи (нюанс: если авторемонт изменил архив, `verify` возвращает 1 — запустите повторно); `repair` — только FAW 4 с recovery, меняет файл на месте (сначала копия!).
- Коды выхода: `0` успех, `1` ошибка операции, `2` ошибка использования. Пароль — `--password` или `FAWUSK_PASSWORD` (предпочтительнее). На Windows exe остаётся GUI-подсистемой: PowerShell ждёт процесс и даёт `$LASTEXITCODE`, в cmd используйте `start /wait`/редирект.
- Legacy-режимы `--scan-customav` и `--decrypt-report` сохранены.

## 5. Интерфейсы: Windows GUI и веб-интерфейс Linux

**Windows (нативный Win32, без Electron/тулкитов):**
- главное окно со списком/таблицей, открытие архива/папки/файла, перетаскивание, предпросмотр разрешённых типов во временном каталоге;
- упаковка FAW 4 с диалогом параметров (кодек, пароль, recovery, тома), FAW 3/2/1 и ZIP;
- реальный прогресс-бар и **«Отмена»** для долгих операций (упаковка/распаковка/скан);
- модальные диалоги пароля и параметров FAW 4; корректные Enter/Esc: в Beta 1 (alpha 0.27) Esc/IDCANCEL закрывает настройки, pack review, промпт обновления («Позже») и диалоги; Cancel/X больше не default-кнопка;
- настройки с вкладками «Основные» (RU/EN, CPU, память) и «Проверить на наличие обновлений», кнопки «По умолчанию»/«Сохранить»/«Отмена»/«Закрыть»;
- отчёт CustomAV, сохранение JSON и шифрованного отчёта, согласие на риск, блокировка опасных действий.

**Linux (локальный веб-UI в браузере, сервер на 127.0.0.1):**
- случайный токен запуска в URL и заголовке `X-Fawusk-Token`, CSP, без CDN/аналитики/внешних запросов;
- список файлов и архивов, сортировка/поиск/навигация, открытие FAW 1–4 и внешних форматов, предпросмотр;
- упаковка FAW 4/3/2/1 и ZIP, распаковка всего/выбранного, настройки, проверка обновлений;
- **реальный прогресс:** `GET /api/progress` (~450 мс), полоса/процент/фаза/скорость/ETA, отмена через `AbortController`, защита от устаревших ответов;
- следующее имя архива после успешной упаковки (`-2`, `-3`, …), стек тостов ≤3, ARIA-роли (progressbar у полосы занятости), контраст, фокус в модальных окнах, горячие клавиши Ctrl+O/Ctrl+P/F5/Esc;
- информационный баннер Beta 1 (закрывается) вместо прощального баннера alpha 0.27.

## 6. Архитектура и рефакторинг

- Вынесены `internal/faw4` (FAW 4 без UI) и `internal/l10n` (локализация с мостом в GUI) — `ARCHITECTURE.md` описывает раскладку пакетов, тестов и CI.
- `engine/facade` → `engine.Engine`; FAWENG01-core перенесён в `engine/internal/faweng`; цикл импортов `engine → facade → av/archive` устранён.
- FAW 4: параметры через контекст (`faw4Options`/`withFAW4Options`), потоковый pack/extract, переиспользование буферов, параллельный конвейер.
- Каждый кодек/парсер покрыт unit/parity/fuzz/limit/cancel-тестами; `go vet`/`go test` для `engine` и корня.

## 7. QA: fuzz, soak, FP/EICAR, CI, GUI smoke

Что реально прогонялось (детали и числа — в `docs/TESTING.md`, `docs/PERF.md`, `docs/QA_CHECKLIST.md`; для Beta 1 прогоны нужно повторить/дополнить):

- **Fuzz:** 6 native FAW 4 fuzz-целей (~4,4 млн execs за alpha 0.26, 0 падений); engine-цели LZMA2/LZMA1/XZ/DecodeBlock/ScanAVInput (alpha 0.26 — 25 с × 5, alpha 0.27 — 10 с × 5 с сотнями тысяч execs); мутационные/limit/cancel/streaming-parity тесты.
- **Soak:** 128 МиБ sparse streaming, 65 томов по 2 МиБ, 5 циклов encrypted+recovery+volumes+wrong-password — OK, без утечек и stale temp.
- **FP/EICAR:** FP-аудит 450 → 0 срабатываний; EICAR 100; `fpCheck` релизного exe alpha 0.27 — 817/817 файлов чисто, score 0, EICAR 100.
- **CI (`.github/workflows/build.yml`):** `core-tests` на `ubuntu-latest` и `windows-latest` (`go vet`/`go test` для `engine` и корня, нативная сборка, `scripts/linux_selftest.sh` на Ubuntu, `scripts/windows_gui_smoke.ps1` на Windows — advisory); `race-advisory` (`go test -race`, `continue-on-error: true`); `release-artifacts` (Windows NSIS + кросс-сборка Linux). Внимание: в workflow ещё остались `alpha`-маски/имя артефакта — см. «Что осталось».
- **Windows GUI smoke** (`scripts/windows_gui_smoke.ps1`): запуск главного окна, открытие настроек через WM_COMMAND, закрытие по Esc/IDCANCEL, повторное открытие и закрытие по WM_CLOSE, закрытие главного окна, код возврата 0, отсутствие зависшего процесса.
- **Linux self-test** (`scripts/linux_selftest.sh`): `--version`/`--help`, `pack` с паролем (scrypt), recovery 2 %, томами по 1 МиБ, symlink; `list`, отказ неверному паролю, `verify`, `unpack`, побайтовое сравнение, сохранность symlink.
- **Тесты:** `go vet ./...` и `go test -count=1 ./...` для `engine` и корня; ориентир alpha 0.25–0.27 — root ~17–26 с, `internal/faw4` ~13–18 с.

## 8. Честно: что осталось

Beta 1 — это **бета**, не финальный релиз, и вот что ещё не закрыто:

1. **Внешний криптоаудит** FAW 4 v1 (scrypt/AES-GCM/nonce/AAD, recovery, zeroization) не проводился.
2. **Подпись кода и SmartScreen:** бинарники и `SHA256SUMS.txt` не подписаны; политика подписи не финализирована.
3. **Реальный Linux и чистая Windows VM:** CI проверяет CLI self-test на Ubuntu; ручной прогон веб-интерфейса в браузерах на реальных дистрибутивах, установщика `--system`/`--uninstall` и полный ручной Windows GUI smoke на чистой ВМ ещё не завершены.
4. **`-race` в CI** пока advisory (`continue-on-error`) — на Windows-хосте локально нет gcc/cgo.
5. **Fuzz/soak** — короткие (8–25 с и разовый soak); длинные кампании (часы) на Linux/Windows впереди.
6. **Известные ограничения кода:** расшифровка зашифрованного FAW 4 последовательна по KDF; горутина KDF при отмене упаковки досчитывается; публикация томов нетранзакционная (rollback best-effort); нет Argon2id и key commitment; recovery не покрывает трейлер; забытый пароль восстановить нельзя; CustomAV — не AV; нет создания RAR/7z/ISO/TAR и шифрования ZIP; вложенные `RAR3 PPMd`/custom filter VM и 7z PPMd/Brotli/LZ4 — `unsupported`.
7. **Документация/сборка:** CI-артефакты обновлены на `Fawusk-beta1*`; корневые и engine-доки синхронизированы под Beta 1 / Engine 2.0.0. Числа скорости Beta 1 / Engine 2.0.0 переизмерены частично (pattern prefilter 1,78×/2,1×; остальные ориентиры — alpha 0.26/0.27, в `docs/PERF.md` это помечено).
8. **CLI `--yes`:** справка обещает «never overrides a damaged or partially scanned», а код при `integrity OK` и `scan_scope=all_entries` разрешает согласие и при неполном покрытии — открытый пункт QA.

## 9. История: alpha 0.16 → 0.27 за одной обложкой

| Версия | Движок | Главное |
|---|---|---|
| alpha 0.16 | Engine 0.5.0 | Переход на `new-engine`: CustomAV v2, собственные Zstd/XZ/LZMA2/7z/RAR, вкладка «Проверить на обновления»; последняя альфа со старой библиотечной веткой (`legacy-library`). |
| alpha 0.17 | Engine 1.0.0 | Полностью собственный движок без сторонних модулей (zero-stdlib ядро), CustomAV v3 (PE/ELF/PDF/Office/LNK/DDE, streaming, dense-DFA AC ~372–378 МБ/с), полировка UI; Linux web UI ARIA/focus. |
| alpha 0.18 | Engine 1.0.1 | **FAW 4**: свои Zstd/LZMA2, PBKDF2 600k + AES-256-GCM, Reed–Solomon 1–5 %, тома, mode/mtime/symlink; рекурсивный LZMA2/XZ-writer; CustomAV v4 (PE-ресурсы/TLS/секции, ELF exec-stack). |
| alpha 0.19 | Engine 1.0.2 | CustomAV v4.1: PowerShell AMSI-bypass, LSASS/NTDS, ransomware-behavior, script download-exec. |
| alpha 0.20 | Engine 1.1.0 | FAW 4 speed sprint: pack ~519 МБ/с, extract до 508 МБ/с; Linux-web UI переработка. |
| alpha 0.21 | Engine 1.2.0 | FAW 4 pack 858–1081 МБ/с, extract до 547 МБ/с; CustomAV v5; UI. |
| alpha 0.22 | Engine 1.2.1 | Только багфиксы: длинные пути Windows >260, конкурентный auto-repair, multi-volume rollback, правки web UI/движка. |
| alpha 0.23 | Engine 1.3.0 | FAW 4 streaming extract 311→438–508 МБ/с (cached ~550, pack ~950); hex +48 %, CRC32 +64 %; web-UI реальный прогресс `/api/progress`. |
| alpha 0.24 | Engine 1.4.0 | **Подготовка Beta 1:** FAW 4 v1 заморожен; scrypt по умолчанию; fsync; lock ремонта; **CLI** pack/unpack/list/verify/repair; **CustomAV v6** (+15 детекторов, FP-аудит 314→0); `Inspect`/`Verify`; рефакторинг `internal/faw4`/`internal/l10n`; CI `build.yml`; `docs/covers`. |
| alpha 0.25 | Engine 1.5.0 | Pre-Beta 1: KDF-перекрытие упаковки (298→323–343 МБ/с); fsync томов; native FAW 4 fuzz (3 цели, ~2 млн execs); deflate CRC slicing; CustomAV FP 0/EICAR 100. |
| alpha 0.26 | Engine 1.6.0 | Pre-Beta 2: scrypt ~57 мс; 6 native FAW 4 fuzz-целей (~4,4 млн execs), soak 128 МиБ/65 томов; `windows_gui_smoke.ps1`, `linux_selftest.sh`, CI; обновлены USER_GUIDE/CLI/SECURITY/QA/PERF. |
| alpha 0.27 | Engine 1.6.1 | Pre-Beta 3, прощальная альфа: только багфиксы/UI — переполнение счётчика томов (int64), Windows `LockFileEx` (busy только при реальной занятости), Esc/IDCANCEL/default-кнопки в GUI, следующее имя архива/тосты/контраст в web UI, короткий fuzz 10 с × 5, FP 0/EICAR 100. |
| **Beta 1** | **Engine 2.0.0** | **Первый бета-релиз:** брендинг Beta 1, версия `1.0.0`, Engine `2.0.0`, распознавание `beta`-тегов в проверке обновлений (beta старше любой alpha), баннер Beta 1 в web UI, обновлённые руководства (`UPGRADING`, `FAQ`, этот файл). |

## 10. Как перейти и что почитать

- Переход с alpha 0.27 и старше: `docs/UPGRADING.md` (совместимость архивов, настройки, CLI, обновления, резервные копии).
- Частые вопросы (безопасность данных, забытый пароль, шифрование, CustomAV, телеметрия, SmartScreen, Linux, баги): `docs/FAQ.md`.
- Руководство пользователя: `docs/USER_GUIDE.md`; CLI: `docs/CLI.md`; безопасность: `docs/SECURITY.md`; формат: `docs/FAW4.md`; форматы внешних архивов: `docs/ARCHIVE_FORMATS.md`; Linux: `docs/LINUX.md`; настройки: `docs/SETTINGS.md`; производительность: `docs/PERF.md`; QA: `docs/QA_CHECKLIST.md`.

**Спасибо, что были с Fawusk на всех альфах. Beta 1 — начало стабильной линии.**
