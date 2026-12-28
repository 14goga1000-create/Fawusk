# Fawusk Beta 2 — API ядра, безопасная проверка и новый прогресс (Engine 2.1.0)

Beta 2 продолжает стабильную ветку FAW 4 v1 без смены формата архивов. Релиз добавляет публичные API для пакетной работы, проверки и предварительной оценки восстановления, ускоряет горячие участки и делает длительные операции понятнее в Windows GUI и Linux/web UI.

## Файлы релиза

- Обложка: `docs/covers/RELEASE_COVER_BETA2.png`, 1600×900 RGB, 314 147 Б, SHA-256 `d5eb6ae2c6f369c817acd98e3381676b9378577643a0c86586c6263431f5d5a1`.
- `Fawusk-beta2.exe` — Windows x64 portable, GUI и CLI в одном файле; 9 779 712 Б; SHA-256 `fcdc9a699d9bc4e1993cb22f2258d4fc2a407588bbd5718b1d3758460efbc0e9`; FileVersion `2.0.0.0`, ProductVersion `beta 2`.
- `Fawusk-beta2-setup.exe` — Windows-установщик NSIS, per-user, RU/EN; 3 336 248 Б; SHA-256 `c3cde4235d8dc2c35ad9cc0afd308f589ff12accd38a521d30c60839e1345cd4`.
- `Fawusk-beta2-linux-x64.tar.gz` — Linux x64 portable с встроенным web UI; 4 161 639 Б; SHA-256 `8a13410d2afd4fdcd89ea852897eb0d976090a19e486049d96377abafd0a8b90`.
- `Fawusk-beta2-linux-x64-installer.run` — self-extracting Linux-установщик; 4 174 167 Б; SHA-256 `69efad1c050ba306a63b5e92f565252eda7efabaa4021a46e319661c7533df2e`.
- `SHA256SUMS.txt` — 371 Б; SHA-256 `f726fd213ef2194abf278f68f285b507476b88645cbc7e21948fcff5aa2e27ea`; ровно четыре строки Beta 2, без self-строки.

## Engine 2.1.0

- `CodecCapabilities()` возвращает независимый снимок возможностей faweng, Deflate, LZMA2, XZ, Zstd, ZIP, RAR и 7z.
- `archive.Plan` выполняет limits-checked preflight. Исправлено переполнение `uint64` общего размера до сравнения с лимитом.
- `VerifyBatch`, `InspectBatch`, `ScanBatch` поддерживают отмену, частичные результаты, ограничение числа файлов и progress callback, паника которого не завершает процесс.
- Class-pattern matcher ускорен примерно в 1,7–2,0 раза; 3 allocation / 192 Б сокращены до 0 / 0 Б.
- Версии: `engine/v2 v2.1.0`, `lawo-av/2.1.0`. Эксперимент Base64 полностью отменён и не входит в релиз.

## FAW 4 v1

- Добавлены `FormatCapabilities`, read-only `Inspect`, однопроходный `Verify` и не изменяющий архив `PreviewRepair`; они доступны также через корневой API Fawusk.
- Verify декодирует каждый блок один раз, проверяет целостность блоков и SHA-256 каждого файла без временной распаковки.
- Inspect, Verify и PreviewRepair перед успехом убеждаются, что тома не заменены и не изменили identity, размер или mtime.
- Короткая запись больше не считается успехом. Recovery проверяет полный layout до выделения памяти и первой записи.
- Архив только с пустыми файлами корректно завершает прогресс на 100%.
- Формат FAW 4 v1, шифрование, recovery, тома и golden-фикстуры Beta 1/1.1 не менялись.

## Измеренная производительность и размер

- Большой каталог FAW 4: примерно на 11–17% быстрее; память около 11,79 → 7,19 МБ за операцию (−39%); на 19 allocations меньше.
- Class-pattern matcher Engine: примерно 1,7–2,0×, 3 → 0 allocations.
- Однопроходный Verify на локальном тесте 16 МиБ: около 537 МБ/с. Это ориентир одной машины, не гарантия.
- Stripped Linux binary одинаковой командой: 9 949 344 → 9 941 152 Б (−8 192 Б), несмотря на новые API.
- Замер single-volume чтения оказался слишком шумным из-за файловой системы и Defender; заявления об ускорении по нему нет.

## Интерфейс и прогресс

- Каждая операция получает отдельный ID; одновременные вкладки не смешивают прогресс и отмену.
- Generation token блокирует поздние обновления старого запуска с повторно использованным ID.
- UI показывает этап, текущее/общее число байт, скорость, ETA, общее и этапное время, зависание и отмену. Неизвестный total и зависание обрабатываются без выдуманного прогресса.
- История текущей браузерной сессии хранит не более 20 записей: тип, статус, basename, время, длительность, байты и скорость.
- Пароли, токены, operation ID и полные пути не сохраняются; используется `sessionStorage`, а не `localStorage`.
- Сервер хранит максимум 64 progress-состояния, удаляя сначала завершённые и не вытесняя активные операции.
- Исправлены prototype-chain bypass allowlist, зависание до первого байта и шумное повторное объявление всей истории screen reader-ом.
- Windows progress не переполняет `int64` и не округляет незавершённую операцию до 100%; имя распаковки правильно снимает суффиксы многотомного FAW.

## Защита

- CustomAV проверяет Lstat, открытый descriptor, identity, размер и mtime архива; симлинки/reparse-подобные входы и подмена во время чтения отклоняются.
- Публичные progress callbacks новых API не могут обрушить процесс паникой.
- Progress map ограничен, но переполнение карты не отменяет пользовательскую операцию.
- FAW 4 recovery отклоняет несогласованный direct layout до записи.

## Финальная проверка релиза

Финальный прогон выполнен последовательно под Windows Job Object с hard cap 3% общего CPU:

- Engine: `go vet ./...` PASS, полный `go test -p 1 -count=1 -timeout=600s ./...` PASS, Linux build PASS.
- Fawusk: `go vet ./...` PASS; полный тест PASS (`fawusk` 49,275 с, `internal/faw4` 22,723 с, `internal/l10n` 0,018 с, `security/fawsecurity` 0,180 с); Linux production build и Linux test-package compile PASS.
- `node --check linuxui/app.js`, UI regression/runtime contract и Windows-only format test — PASS.
- `Fawusk-beta2.exe --version` → `Fawusk beta 2 (engine 2.1.0; windows/amd64)`; Windows GUI smoke — PASS.
- CustomAV release gate: source-only корпус 794 верхнеуровневых файла, 16 215 946 Б; ZIP 9 578 643 Б; отчёт `NO POSITIVE MALWARE INDICATORS`, `score 0`, `findings 0`, `complete=true`, полное покрытие 890/890, non-clean 0.
- EICAR: ожидаемый exit 2, `TEST SIGNATURE DETECTED`, test score 100, один тестовый файл, покрытие 1/1.
- Собраны Windows portable/NSIS и Linux tar.gz/installer.run; `SHA256SUMS.txt` содержит только четыре файла Beta 2.

WSL на машине сборки не установлен, поэтому `scripts/linux_selftest.sh` локально не запускался. Это не заменено фиктивной проверкой: Linux production build и test-package compile выполнены, а реальный distro selftest остаётся отдельным пунктом.

## Честные ограничения

- Внешнего криптоаудита scrypt/AES-GCM/FAW 4 v1 пока нет.
- Сборки не подписаны Authenticode и могут вызвать SmartScreen.
- Не выполнен полный ручной прогон на чистой Windows VM и нескольких реальных Linux-дистрибутивах.
- Локальный `-race` не входит в обязательный Windows-прогон.
- Для последних frontend-изменений нет реального browser E2E; выполнены Node syntax/runtime contract и Go regression checks.
- CustomAV — ограниченный статический анализ, а не замена полноценному антивирусу.
