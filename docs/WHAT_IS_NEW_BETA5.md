# Fawusk Beta 5 — Engine 4.0.0

Beta 5 — релиз надёжности FAW 5 и редактирования архивов в браузере. Формат FAW 5 остаётся версией 5; архивы Beta 3–4 читаются и обновляются без конвертации. Новые возможности включаются только когда создаётся архив с многотомностью или recovery-записями, поэтому обычный одиночный FAW 5 полностью совместим с Beta 4.

## Что нового

### 1. Многотомные FAW 5 архивы (`.faw.001…`)
- `fawusk pack --format faw5 --volume-mb N archive.faw ...` создаёт набор `archive.faw.001`, `archive.faw.002`, … с атомарной публикацией томов.
- `list`, `verify`, `unpack`, `update`, `repair` и `convert` принимают базовое имя или первый том `.001`. Открытие прозрачно собирает тома; пароль и CustomAV работают как с одиночным архивом.
- `update` пересобирает многотомный набор, сохраняя исходный размер томов и recovery-настройки; при ошибке исходные тома не повреждаются.
- Многотомный вывод поддерживается и в `convert --to faw5 --volume-mb N` (в том числе с `--recovery`).
- В API движка: `faw5.PackVolumes`, `VolumePaths`, `VolumeCount`, `IsVolumePath`, `Options.VolumeSize`; `Open` понимает base, `.001` и любой том.

### 2. Recovery-записи FAW 5 (`--recovery 0..5`)
- В хвост архива добавляются: дубликат заголовка (и крипто-заголовка), дубликат метаданных, таблица чанков и XOR parity-блоки; завершает секцию 64-байтовый footer `FAW5REC1`. В заголовке поднят флаг recovery.
- `fawusk repair archive.faw` (и `.001` для многотомного набора) запускает `faw5.RecoverFile`: один повреждённый chunk в группе восстанавливается по parity, повреждённые заголовок/метаданные берутся из дубликата. Запись атомарная (временный файл + переименование), при ошибке оригинал не меняется. Для зашифрованного архива нужен пароль.
- Ограничение честно: схема — XOR parity, а не Reed–Solomon. Если в одной parity-группе повреждено два chunk-а, восстановление вернёт ошибку (`ErrCorrupt`). Архив без recovery-секции получает понятное сообщение «recovery records отсутствуют».
- API движка: `Options.RecoveryPercent`, `Archive.HasRecovery`, `Archive.RecoveryPercent`, `Archive.Recover`, `RecoverFile`, `RecoveryStats`, `ErrNoRecovery`.
- В Windows GUI параметры FAW 5/FAW 4 открывают общий диалог восстановления и размера томов; в Linux web UI поля recovery и volume доступны для FAW 5.

### 3. Редактор FAW 5 в браузере (Linux web UI)
- Кнопка «Редактировать» у открытого FAW 5 открывает модальное окно: добавить файл/папку, заменить, переименовать, удалить помеченные элементы, выбрать codec (`auto`, `fe1`, `zstd`, `store`) и уровень сжатия.
- Изменения применяются через `POST /api/update` (`uisrv_update.go`): проверка пароля и типа архива, `updateFAW5Archive` с повторным использованием chunk-ов, прогресс, отмена, история операции. Пароль хранится только в памяти вкладки.
- Ошибки (неверный пароль, не-FAW5, неверные имена) возвращаются с кодом и не меняют архив.

### 4. CLI и конвертация
- `pack --format faw5` принимает `--recovery` и `--volume-mb`; `repair` поддерживает FAW 4 и FAW 5 (включая многотомные наборы); `update` работает с многотомными наборами и сохраняет recovery.
- `convert` поддерживает многотомный выход FAW 5 и recovery, сохраняет пароли/имена/mtime; при перезаписи старые тома заменяются атомарно.
- `repair` для FAW 4 остался прежним Reed–Solomon; для FAW 5 используется новая recovery-секция.

## Проверки Beta 5

Все проверки запускались через `run_cpu_limited.ps1 -CpuPercent 3` с `GOMAXPROCS=1` и отдельным TEMP.

- Engine 4.0.0: `go vet ./...` — 0; `go test -p 1 -count=1 -timeout=600s ./...` — PASS; `GOOS=linux go build ./...` — PASS; локальный FP-аудит 1200 чистых файлов — 0 находок, EICAR — 100; `FuzzOpenReaderAt` 15 с — без падений.
- Root: `go vet ./...` — 0; полный `go test -p 1 -count=1 -timeout=600s ./...` — PASS; Linux build — PASS; `node --check linuxui/app.js` — PASS.
- Новые тесты: многотомные FAW 5 + CustomAV + шифрование, recovery (payload/header/encrypted/update), многотомный repair/update, UI pack с recovery/томами, `/api/update` add/replace/delete/rename и ошибки пароля.
- Windows: `build.ps1` (portable exe + NSIS setup), GUI smoke, CLI smoke на собранном exe.
- Linux: `installer/build_linux.py` (tar.gz + installer.run).

## Честные ограничения

- Recovery FAW 5 исправляет один повреждённый chunk на parity-группу; два и более в одной группе не восстановить.
- Fawusk Backup (инкрементальные снимки/retention) в Beta 5 не входит.
- Редактирование содержимого архива есть в браузерном UI и CLI; в Windows GUI — просмотр/упаковка/распаковка/менеджер архивов, без редактора содержимого.
- Нет внешнего криптоаудита, подписи кода, реального запуска на Linux-дистрибутиве/чистой Windows VM, CI `-race`, длительных fuzz/soak и бенчмарков FAW 5.
- XOR parity и собственные реализации криптографии — не замена аудированной криптографии; храните резервные копии важных данных.

## Файлы релиза

- `Fawusk-beta5.exe` — portable Windows GUI + CLI
- `Fawusk-beta5-setup.exe` — установщик Windows
- `Fawusk-beta5-linux-x64.tar.gz` — Linux tar.gz
- `Fawusk-beta5-linux-x64-installer.run` — Linux установщик
- `SHA256SUMS.txt` — SHA-256 четырёх файлов выше

Обложка: `docs/covers/RELEASE_COVER_BETA5.png`. Предыдущие релизы: `beta4`, `beta3`, `beta2`, `beta1.1`, `beta1`.
