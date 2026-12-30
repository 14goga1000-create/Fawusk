# Fawusk Beta 7 / Engine 4.2.0 — что нового

Дата: 30.12.2026.

Beta 7 уменьшает вес лёгкого консольного CLI, ускоряет Engine 4.2.0 и добавляет встроенный просмотр содержимого `.exe` в Windows GUI. Формат FAW 5 не менялся (версия 5), архивы Beta 3–6 читаются без конвертации.

## Лёгкий консольный CLI

| Файл | Beta 6 | Beta 7 | Экономия |
|---|---:|---:|---:|
| `Fawusk-cli-beta7.exe` (Windows x64, stripped) | 2 773 504 Б | **2 478 592 Б** | −294 912 Б (−10,63%) |
| `Fawusk-cli-beta7-linux-x64` (Linux amd64, stripped) | 2 666 656 Б | **2 375 840 Б** | −290 816 Б (−10,91%) |

Что убрано из зависимостей CLI:
- стандартный `fmt` заменён минимальным `cmd/fawusk-cli/litefmt` (без `reflect`), вывод и коды ошибок прежние;
- `crypto/rand` заменён `engine/v2/internal/sysrand` (Windows ProcessPrng / Unix urandom);
- стандартные `archive/zip` и `compress/flate` заменены публичным `engine/v2/zipfast` (Store + быстрый Deflate, права и UTC-время DOS);
- лёгкий CLI по-прежнему поддерживает только **FAW 5 и ZIP**, только быстрый режим, команды `pack`, `unpack`, `list`, `verify`, `help`, `version`; пароль — только FAW 5. Полный GUI-exe сохраняет полный CLI.

## Engine 4.2.0

Замеры (3% CPU cap, GOMAXPROCS=1, `benchtime=300ms`):

| Операция | Beta 6 | Beta 7 |
|---|---:|---:|
| Чтение FAW 5 stream (store) | 681,31 МБ/с | ~730 МБ/с (~1,07×), 51 → 36 allocs/op |
| FAW 5 Verify | 7,84 мс/op | ~6,0 мс/op (~1,3×), 50 → 36 allocs/op |
| Упаковка с recovery 5% (Store) | 122,62 МБ/с | ~200,93 МБ/с (~1,64×), 113 → 69 allocs/op |

- В FAW 5 переиспользуются буферы чтения и проверки, XOR-чётность считается напрямую через `ReadAt` без временного файла и `SectionReader` на каждый блок.
- Добавлен публичный пакет `engine/v2/zipfast` для лёгкого чтения/записи ZIP.
- Внутренние пакеты `sysrand`, `errfmt`, `safepath`, `fslimit`; FAW 5 избавлен от `fmt` и лишних зависимостей.
- Версии: Engine `4.2.0`, `lawo-av/4.2.0`; протокол/формат FAW 5 остался версии 5.

## Встроенный просмотр EXE (Windows GUI)

Двойной клик по `.exe`:
- **в открытой папке:** выбор «Посмотреть содержимое» / «Запустить» / «Отмена»;
- **внутри архива:** выбор «Посмотреть содержимое» / «Извлечь всё и запустить» / «Отмена».

Отчёт PE-инспектора: заголовки PE32/PE32+ (машина, подсистема, характеристики, timestamp, entry point и первые 32 байта кода, image base, выравнивания, контрольная сумма, DLL-характеристики), секции с флагами R/W/X/CODE/DATA/BSS и энтропией, data directories, импорты по DLL, экспорты, наличие Authenticode-подписи, версия .NET CLR, overlay после последней секции, эвристики упаковщиков (UPX, ASPack, MPRESS, Themida, VMProtect и др.), UTF-16 версия файла, фрагмент манифеста (`requestedExecutionLevel`), ASCII/UTF-16LE строки (включая кириллицу) и общий счётчик. Отчёт можно скопировать в буфер.

Это статический инспектор, а не декомпилятор: он не восстанавливает исходный код и не дизассемблирует функции. Просмотр из архива идёт через безопасное сырое извлечение с проверкой CustomAV и пароля; запуск из архива сначала распаковывает весь архив во временную папку.

## Исправления UI

- **NSIS-установщик:** тексты приветствия и финиша сокращены (RU/EN), последние строки больше не обрезаются.
- **Окно настроек:** статические подписи получили `WM_CTLCOLORSTATIC` с фоном окна и цветом текста — тёмно-серые прямоугольники под текстом убраны.

## Проверка

Под жёстким лимитом CPU 3% (`run_cpu_limited.ps1`), `GOMAXPROCS=1`, `-p 1`:
- root: `go vet ./...` PASS, полный `go test -p 1 -count=1 -timeout=600s ./...` PASS (`fawusk 62.156s`, CLI 0.527s, litefmt 0.021s, internal/faw4 28.524s, l10n 0.027s, fawsecurity 0.361s);
- engine: `go vet ./...` PASS, полный `go test` PASS; Linux-сборки root и engine PASS; `node --check linuxui/app.js` PASS; `gofmt -l` пусто;
- `go test ./cmd/fawusk-cli/...` PASS; `TestInspectPEFile`, `TestPEHelpers`, `TestInspectPEFileRejectsBadInput` PASS;
- установщик Windows и Linux-артефакты + лёгкий CLI собраны; GUI smoke PASS; CLI smoke (FAW 5 с паролем, ZIP, list/verify/unpack) PASS; версии exe: `Fawusk beta 7 (engine 4.2.0; windows/amd64)`, `Fawusk CLI beta 7 (Engine 4.2.0)`.

## Честные ограничения

- PE-просмотр есть только в Windows GUI; в лёгком CLI и веб-интерфейсе Linux его нет.
- Это инспектор PE, а не полноценный декомпилятор.
- Внешний криптоаудит, подпись установщиков, реальный запуск Linux-дистрибутива, CI `-race`, длительные fuzz/soak и Fawusk Backup-снимки не входят в Beta 7.
- Логика CustomAV не менялась; отдельный FP/EICAR/fuzz-прогон в этой итерации не запускался.
