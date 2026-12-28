# Fawusk Beta 1.1 — багфикс-релиз после первой беты (Engine 2.0.1)

**Beta 1.1** — исправление багов после первого бета-релиза. Проведён глубокий баг-хант по движку, Fawusk/FAW 4/CLI и веб-интерфейсу: **44 реальных бага исправлено** (18 в engine, 8 в Fawusk/FAW 4, 18 в web UI/UI-сервере), у каждого — регресс-тест. Формат **FAW 4 v1** остаётся замороженным, совместимость чтения FAW 1–3/4, криптография, дефолты и скорость не менялись. Версии: приложение `beta 1.1`, Engine `2.0.1`, `lawo-av/2.0.1`, Windows-ресурсы `1.1.0.0`.

## Файлы релиза
- `Fawusk-beta1.1.exe` — Windows x64 portable (GUI + CLI в одном exe), FileVersion 1.1.0.0 / ProductVersion `beta 1.1`.
- `Fawusk-beta1.1-setup.exe` — Windows-установщик (NSIS, per-user, RU/EN).
- `Fawusk-beta1.1-linux-x64.tar.gz` — Linux x64 portable (`fawusk` + встроенный веб-UI).
- `Fawusk-beta1.1-linux-x64-installer.run` — Linux-установщик (self-extracting `sh`).
- `SHA256SUMS.txt` — SHA-256 только этих четырёх файлов Beta 1.1 (без self-строки).

Обложка: `docs/covers/RELEASE_COVER_BETA11.png` (1600×900, 310 606 Б, sha256 `f4873cff71a5cd0f1f92af15f49c24fda96d28f8e07e4f8513d8f95e30f295d5`) — современный стиль Fawusk, без кибер-неона; текст «Fawusk Beta 1.1 · Engine 2.0.1».

## Engine 2.0.1 — 18 исправлений
- **Короткие записи и ошибки записи:** `internal/faweng` `Indexed.ReadAllContext`/`ExtractContext`/`Writer`/`NewWriter` теперь возвращают `io.ErrShortWrite` вместо тихого успеха; `archive.Pack` проверяет короткие записи header/index/footer; `archive.WriteEntry`/`WriteEntryContext` больше не заворачивают ошибки writer-а в `ErrCorrupt` (короткая запись → `io.ErrShortWrite`, `context.Canceled` сохраняется); `internal/zstd` Encoder проверяет записи; `ZstdEncoder.Write` после `Close` возвращает ошибку, ошибка `Close` sticky.
- **nil-аргументы и nil-контекст:** `faweng.Compress/Decompress` (раньше паника и утечка воркеров), `internal/deflate` reader/writer, `internal/xz` `NewReaderOptions`, `facade.Engine.ScanArchive/Extract` (нормализация в `contextx.Background`).
- **Парсеры:** `internal/rar` `parseR3ExtTimes` — цикл `j < 3` (для n=1/2 съедал лишние байты); `internal/zip` — невалидные DOS-даты (31.02, 31.04 и т.п.) отклоняются; PDF — bare CR после `stream` принимается как EOL; CFB — обрезанный поток отклоняется; `internal/strconvx` — корректный `_` после префикса (`0x_1`, `0b_101`, `0o_7`); `archive` `readAtFull` и `internal/pefmt.readExact` принимают `n == len(p)` вместе с `io.EOF`.

## Fawusk / FAW 4 — 8 исправлений
- **ELF-анализатор CustomAV:** устранены паники при переполнении `phoff + i*phentsize` (большое `e_phoff`) и `poff + pfilesz` в `PT_INTERP`/`PT_LOAD` — проверки границ до вычисления смещений (`endWithin`), тесты `TestZoneBeta11ELFPhdrOverflowNoPanic`, `TestZoneBeta11ELFInterpOverflowNoPanic`.
- **CFB (OLE/Office):** циклическая FAT-цепочка больше не раздувает память: 69 632-байтный вход ранее разворачивался в 50 421 760 Б; лимит шагов и байт ограничен размером входного файла (`TestZoneBeta11CFBChainBounded`).
- **CustomAV v2 base64:** большие base64-блоки (>2 МиБ) больше не отбрасываются молча — обрезка токена кратна 4 и укладывается в лимит stage (`TestZoneBeta11Base64LargeBlobStage`).
- **FAW 4 prefetch:** приоритетная раскладка блоков реально включается при `keep` (список `priority` строился после конструктора и был пуст) — `TestBeta11FAW4PrefetcherPriorityEnabled`.
- **FAW 4 распаковка:** ошибка `Close()` файла назначения теперь пробрасывается в общем и потоковом путях (`TestBeta11FAW4FileCloseErrorPropagated`).
- **Windows GUI + локализация:** после смены языка комбобокс формата заполнялся 4 старыми пунктами против 7 реальных — выбор «FAW 3» создавал FAW 4, «ZIP» создавал FAW 3 и т.д. Теперь единый список `archiveFormatChoices`/`archiveFormatLabels()` (7 форматов, EN-подписи FAW 4) — `TestZoneBeta11FormatChoicesComplete`.
- **Имя архива для dot-файлов:** `.env`/`.gitignore` давали `.faw` вместо `.env.faw`/`.gitignore.faw` — `TestZoneBeta11PackOutputNameDotfile`.

## Web UI / UI-сервер — 18 исправлений
- **Сервер/API:** строгий JSON в `readUIBody` (мусор после объекта отклоняется); проверка HTTP-методов (`GET /api/quit` больше не выключает приложение; `Allow` + 405); `/api/update-snooze` валидирует тело и версию; лимит пароля ≤1024 во всех операциях (pack/open/unpack/preview); пустые пути упаковки отклоняются; unpack/preview требуют обычный файл (FIFO больше не вешает обработчик); симлинк на папку отображается как папка; `Content-Disposition` через `mime.FormatMediaType` (не-ASCII имена); inline-просмотр `.mkv/.avi/.mov/.m4v`; один снимок state в `/api/state`; счётчик `activeN` для одновременных операций (`work_progress_web.go`).
- **Фронтенд:** токен читается из `sessionStorage` (пустой `?t=` его не стирает); 403 показывается локализованно; после разблокировки зашифрованного архива пароль не теряется; правильное следующее имя распаковки для относительных/уже распакованных/многотомных архивов (`archive.faw.001` → `archive-unpacked`); bold-заголовки модалки Beta рендерятся; корректная подсказка для обычного файла.
- **Проверки:** `node --check linuxui/app.js` OK; headless-сценарии FORBID/TOKEN/UNLOCK/UNPACK PASS; UI Go-тесты PASS (кроме известного `TestUIServerThreatBlocked` на Windows с Defender, блокирующем EICAR в temp); RU/EN ключи согласованы.

## Обновления и сборка
- Парсер версий понимает `beta N.M` (`beta1.1` новее `beta1` и всех альф).
- `installer/update_sums.py` выделяет `Fawusk-beta1.1` в отдельную группу; `build_linux.py` обновляет `SHA256SUMS.txt` после сборки Linux-артефактов.
- CI-пути артефактов `Fawusk-beta1.1*`; NSIS `1.1.0` / `beta 1.1`; winres `1.1.0.0`; имена артефактов `Fawusk-beta1.1*`.

## Проверки
- **Engine:** `go vet ./...` 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS; `GOOS=linux go build ./...` OK; fuzz 15 с × 7 целей последовательно (GOMAXPROCS=2): LZMA1 367 434, LZMA2 83 074, xz 105 453, DecodeBlock 557 855, ScanAVInput 426 838, OpenIndexed 91 944, CompileMatch 720 585 execs — падений нет.
- **Fawusk:** `go vet ./...` 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk` 21.165 с, `internal/faw4` 14.605 с, `internal/l10n` 0.024 с, `security/fawsecurity` 0.154 с; GOMAXPROCS=4); `GOOS=linux go build ./...` OK; `node --check linuxui/app.js` OK.
- **Релизный exe:** `Fawusk-beta1.1.exe --version` → `Fawusk beta 1.1 (engine 2.0.1; windows/amd64)`; `scripts/windows_gui_smoke.ps1` → PASS (main window, settings open/Esc/WM_CLOSE, graceful exit).
- **fpCheck:** PASS — verdict NO POSITIVE MALWARE INDICATORS, score 0, findings 0, coverage full, EICAR 100.
- **Артефакты:** exe 9 775 616 Б, setup 3 334 841 Б, tar.gz 4 152 875 Б, installer.run 4 165 207 Б; `SHA256SUMS.txt` 379 Б, 4 строки (sha256 `36f63e136ac48e266c70a12576ee2517cdee3aa2015956c9339d3dfed4bf88b6`).

## Честно: что осталось после Beta 1.1
- Внешний криптоаудит (scrypt/AES-GCM/FAW 4 v1), подпись сборок/SmartScreen, реальные прогоны Linux-дистрибутива и чистой Windows VM, CI `-race` (локально нет gcc/cgo), длинные fuzz 60 с+ (в этот раз 15 с × 7) и soak.
- 32-битной сборки не запускали; concurrency/resource-leak проверены точечно.
- Фикс формата после смены языка подтверждён модульным тестом, без интерактивного клика по GUI; реальные far-future timestamp (>2262) на NTFS не проверялись (ограничение stdlib Go).
- Известные ограничения прежние: encrypted unpack последовательный по KDF; KDF-горутина при отмене pack досчитывается; публикация томов нетранзакционная (rollback best-effort); recovery/repair — verify-before-write, не crash-atomic.
