# Fawusk alpha 0.19 — безопасность, скорость и багфиксы (FAW 4 · Engine 1.0.2 · CustomAV v4.1)

**Главное:** аудит и укрепление FAW 4, параллельная распаковка FAW 4 (~26% быстрее), новые детекторы CustomAV v4.1, mutation/fuzz-тесты парсеров и API.

## Что нового

### Безопасность FAW 4 (найдено и исправлено)
- **High: обход через symlink/junction.** Открытие архива/тома и repair теперь проверяют `Lstat`, запрещают symlink/reparse/не-regular и сверяют `os.SameFile` после открытия — чтение и запись через ссылку невозможны.
- **High: repair писал до полной проверки.** Теперь два прохода: сначала полная реконструкция + проверка CRC каждого восстановленного data/parity-слайса, и только при успехе — запись. При повреждении сверх избыточности или подделанных CRC — ноль записей.
- **High: DoS/аллокации из recovery-метаданных.** Ранние границы на `stripeCount`, `k/m`, `parityBytes % sliceSize`, связь размеров с `metadataLen`; trailer ограничивает offsets/stored размером архива (защита от overflow).
- **High: XZ-бомба по памяти.** `NewXZReader` ограничен `MaxMemory = BlockSize` (≤16 МиБ), вывод ≤ `BlockSize+1`.
- **Строгий разбор заголовка/каталога:** сумма raw-размеров блоков, резервные байты = 0, для незашифрованных KDF/salt/nonce = 0, для зашифрованных — соль 16 Б не all-zero, итерации 1000..5 000 000; длина пароля ≤1024 Б; домены nonce (data ≠ 0xFFFFFFFF, catalogue == 0xFFFFFFFF); очистка ключа и буферов.
- **Извлечение:** setuid/setgid маскируются (sticky и 0777 остаются), короткая запись ловится как `io.ErrShortWrite`, временные файлы 0600/0700 с очисткой; переполнение в разборе суффикса тома; symlink-пути томов/архива отвергаются; исправлена ловушка in-place GCM Open (Go очищает dst при ошибке аутентификации).

### Скорость FAW 4
- **Распаковка:** параллельное декодирование блоков с bounded read-ahead (≤48 МиБ), запись/хеши/порядок последовательные: **159 → ~210–217 МБ/с**; serial против parallel: 207 мс против 152 мс (**~26% быстрее**).
- **Упаковка:** убрана копия raw-блока, in-place GCM Seal, параллельная кодировка recovery (≤4 воркеров, вывод побайтно идентичен): **~264 → ~285–305 МБ/с**; recovery-pack ~291 МБ/с (idle).
- Зашифрованные архивы: ~108 МБ/с pack / ~80–91 МБ/с extract (PBKDF2 600k + GCM — последовательная цепочка формата).

### CustomAV v4.1 (Engine 1.0.2)
- Новые детекторы: `POWERSHELL_AMSI_BYPASS` (malware 50), `CREDENTIAL_ACCESS_LSASS` (50), `CREDENTIAL_ACCESS_NTDS` (50), `RANSOMWARE_BEHAVIOR` (50 — shadow-delete + разрушительный признак), `SCRIPT_DOWNLOAD_EXEC` (review 35).
- Чистые скрипты/доки — FP score 0, EICAR 100; тесты `v4_1_script_test.go`.
- AV pair-фильтр ~507–519 МБ/с на 64 МиБ (21 alloc/op); zstd-matcher подтюнен (fastest ~220–247 МБ/с, decode 450–539; без заявленного крупного выигрыша).

### Устойчивость и тесты
- Engine: mutation/random robustness-тесты zstd/json/zip/rar/sevenzip; фазз LZMA2 248 315 execs, XZ 58 404 execs — 0 падений.
- FAW 4: `faw4_security_test.go` — границы заголовка/trailer, обрезки и побайтовые мутации каталога, crafted блоки/записи, path traversal/имена/дубликаты/симлинки, mutation-loop (plain и encrypted+recovery) на open/scan/unpack/repair/archiveNeedsPassword без паник, тома (missing/zero/лишние/4096-лимит), repair через тома и сверх избыточности, утечки имён/содержимого в зашифрованных томах и recovery, пустой архив, 300 unicode-файлов, длины имён 3000/3001, setuid-stripping.
- UI API (`uisrv019_test.go`): валидация параметров FAW 4 (400 на чужие форматы/recovery>5/огромный том/длинный пароль), end-to-end шифрованный поток через `/api/pack` → `/api/open` (нет пароля / неверный / верный) → `/api/unpack`.

## Проверки
- Engine: `go vet ./...` = 0, `go test -count=1 ./...` PASS, `GOOS=linux go build ./...` OK.
- Fawusk: `go vet .` 0, `go test -count=1 .` PASS (~29 с), `fawusk.verify(full, linuxBuild)` PASS.
- `fawusk.fpCheck` на релизном EXE: 659 файлов, raw 12 521 404 Б, zip 6 603 676 Б, 739/739 non-clean 0, verdict `NO POSITIVE MALWARE INDICATORS` score 0, EICAR score 100 — PASS.
- Ветки: `main` (и синхронизированная `new-engine`) — движок; `legacy-library` — архив библиотечной ветки.

## Файлы релиза
- `Fawusk-alpha-0.19.exe` (portable Windows x64) — 9 742 336 Б
- `Fawusk-alpha-0.19-setup.exe` (NSIS) — 3 306 748 Б
- `Fawusk-alpha-0.19-linux-x64.tar.gz` — 4 069 897 Б
- `Fawusk-alpha-0.19-linux-x64-installer.run` — 4 082 250 Б
- `SHA256SUMS.txt`

## Честные ограничения
- Recovery-заголовок/метаданные/trailer не защищены чётностью (только CRC-32); repair проверяет перед записью, но не crash-atomic при обрыве I/O во втором проходе; декодирование/verify в repair последовательное.
- Очистка памяти best-effort (Go/ОС/исходные файлы хранят копии).
- В 0.19 не делались: оптимизации deflate/checksum/FE1/archive/fawarc, дополнительные оптимизации LZMA2/XZ, часть parser bounds для zip/zstd/rar/7z/json (для них добавлены robustness-тесты); `-race` недоступен (нет gcc/cgo).
- Linux-бинарник кросс-компилирован; запуск на реальном Linux-дистрибутиве не проверялся.
- PBKDF2 не memory-hard (Argon2id/scrypt — возможный следующий шаг); заголовок/трейлер FAW 4 не шифруются.
