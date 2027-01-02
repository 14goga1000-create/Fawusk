> **Актуально на Fawusk 1.7 / Engine 4.6.0.** Модуль `engine/v2`; версии `lawo-av/4.6.0`, `faweng 4.6.0`; формат **FAW 5 v5 заморожен**. Крипто-слой: FAW5 AES-256-GCM, PBKDF2-HMAC-SHA256 100000, HMAC-SHA256 keyed-dedup; собственные SHA-256/CRC/HMAC/PBKDF2 (golden/parity-тесты). Read-only импорт чужих архивов: **ZIP** ZipCrypto и WinZip AES-128/192/256; **RAR5** AES payload + encrypted headers (`HEAD_CRYPT`, per-header IV, CRC32 MAC); **7z** AES-256-CBC data и `-mhe=on` headers (SHA-256 KDF). CustomAV v8 — многоуровневый статический движок (PE/ELF/скрипты/Office/PDF/архивы, v8-детекторы и evidence). v1.4 security-фикс: отклонение RAR5 crypt header с отсутствующим PswCheck checksum. Упоминания v1.0 / 4.4.0 / RC1 ниже — исторические.
# Архитектура Fawusk

Fawusk — локальный архиватор для Windows x64 и Linux x64. Приложение и движок написаны на Go и не используют сторонние модули: в `go.mod` корня есть только локальная зависимость на `engine`, а у движка нет внешних `require` (`go.sum` отсутствует). Кодеки, контейнеры, парсеры и статический анализатор CustomAV реализованы внутри репозитория.

## Общая схема

```text
Windows GUI / CLI          Linux local web UI / CLI
        \                         /
   cmd/fawusk — оркестрация, CustomAV-интеграция, настройки, обновление
        |                    \
        |                     cmd/fawusk-cli — лёгкий CLI (FAW 5 + ZIP, fast)
        |
   engine (module engine/v2, Engine 4.6.0)
   ├── faw5        FAW 5 v5: FastCDC, дедупликация, шифрование, recovery, тома, update
   ├── archive     архивный слой и лимиты распаковки
   ├── av          CustomAV v8 — статический анализатор
   ├── zipfast     собственный быстрый ZIP (Store/Deflate)
   └── internal/   zstd, lzma, xz, sevenzip, rar, deflate, checksum, zip, pattern, ...

   internal/faw4 (модуль Fawusk) — FAW 4 v1: pack/read, scrypt, recovery, тома
   internal/l10n                 — локализация RU/EN
   installer/, winres/           — NSIS, Linux tar.gz/.run, RPM, ресурсы Windows
```

## Структура репозитория

| Путь | Назначение |
|---|---|
| `cmd/fawusk/` | Полная программа: Windows GUI, CLI, Linux веб-сервер и веб-интерфейс, оркестрация архивов, интеграция CustomAV, настройки, обновления, PE-инспектор. Здесь же `cmd/fawusk/linuxui/` — статические файлы веб-интерфейса. |
| `cmd/fawusk-cli/` | Отдельный лёгкий консольный CLI: только FAW 5 и ZIP, только быстрый режим. Содержит собственный `litefmt/`. |
| `cmd/fawusk-launcher/` | Маленький launcher-стаб `Fawusk.exe`, который запускает версионированный `Fawusk-1.7.exe`. |
| `engine/` | Отдельный Go-модуль `engine/v2` (Engine 4.6.0): фасад `engine`, пакеты `faw5`, `archive`, `av`, `zipfast`, `facade`, внутренние кодеки и парсеры в `engine/internal/`. |
| `internal/faw4/` | Подсистема FAW 4 v1: упаковка, чтение, шифрование, recovery, тома, блокировки, очистка временных файлов; здесь же golden-фикстуры FAW 4. |
| `internal/l10n/` | Строки интерфейса RU/EN. |
| `security/` | Общие типы `fawsecurity` и файл сигнатур CustomAV. |
| `installer/` | `build_linux.py` (Linux tar.gz, `.run`, CLI, RPM), `build_rpm.py` (RPM без `rpmbuild`), `update_sums.py` (SHA256SUMS), `windows/fawusk.nsi` (NSIS). |
| `winres/` | Ресурсы Windows: иконка, манифест, версия 1.5.0.0 / 1.5. |
| `docs/` | Документация форматов, CLI, безопасности, тестирования, релизов и черновик Wiki. |
| `.github/` | CI: обязательные core-тесты Ubuntu + Windows, `-race`, Windows GUI smoke, сборка релизных артефактов. |
| `scripts/` | Smoke-скрипты (Windows GUI smoke, Linux selftest), генератор обложек. |

## FAW 5 v5 (Engine 4.6.0, формат заморожен)

FAW 5 — контейнер с блоками переменного размера (content-defined chunks) и дедупликацией внутри одного архива. Версия формата — **5**; магия — `FAWUSK\r\n`. Архивы Beta 3 читаются в v1.0; Beta 4 добавила keyed HMAC-дедупликацию, Beta 5 — recovery и многотомность, не меняя номер версии.

### Заголовок (64 байта)

| Смещение | Размер | Поле |
|---:|---:|---|
| 0 | 8 | `FAWUSK\r\n` |
| 8 | 1 | версия = 5 |
| 9 | 1 | флаги: bit0 — encrypted, bit1 — keyed dedup, bit2 — recovery |
| 10 | 1 | codec: 0 auto / 1 FE1 / 2 Zstd / 3 Store |
| 11 | 1 | level: 1 fast / 2 balanced / 3 best |
| 12 | 4 | `chunkMin` (LE) |
| 16 | 4 | `chunkAvg` |
| 20 | 4 | `chunkMax` |
| 24 | 4 | `fileCount` |
| 28 | 4 | `chunkCount` |
| 32 | 8 | `rawBytes` |
| 40 | 8 | `uniqueBytes` |
| 48 | 8 | `storedBytes` |
| 56 | 8 | `indexOffset` |

### Раскладка архива

```text
[Header 64]
[CryptoHeader 64 — только для encrypted: salt16, nonceBase12, verifier32, iterations u32]
[уникальные chunk payloads — сжатые и/или зашифрованные GCM]
[metadata: manifest + refs u32 + chunk table]
[recovery tail — если установлен флаг recovery]
[SHA-256 trailer 32 — header (+ crypto header) + metadata]
```

- **Chunking:** FastCDC, по умолчанию min/avg/max = 64 КиБ / 256 КиБ / 1 МиБ; максимум 16 МиБ на chunk.
- **Дедупликация:** одинаковые chunk-и внутри архива хранятся один раз. В открытом архиве ключ — SHA-256; в зашифрованном — keyed HMAC-SHA256 (`flagKeyedDedup`), чтобы не раскрывать SHA-256 открытого текста.
- **Сжатие:** для каждого chunk выбирается `FE1` (собственный), `Zstd` (собственный) или `Store`; если сжатие не уменьшает блок, используется `Store`. Режим `auto` использует FE1. `Stats` показывает raw/unique/stored bytes, число уникальных chunk-ов и `DedupSaved`.
- **Метаданные:** manifest-запись содержит имя (POSIX-путь), тип файл/папка, `mode.Perm()`, mtime (сек + наносекунды), размер, `firstChunk`, `chunkCount`; далее массив ссылок `refs` и таблица chunk-ов по 56 байт: `sha256[32]`, `offset u64`, `storedLen u32`, `rawLen u32`, `codec u8`, 7 резервных байт. У каталогов размер принудительно равен 0 (исправление Beta 9 для Linux).
- **Целостность:** 32-байтный SHA-256 trailer покрывает header (+ crypto header) и metadata; целостность payload проверяется при чтении и `verify` по SHA-256 chunk-ов и GCM-тегу.

### Шифрование FAW 5

- **AES-256-GCM** (собственная реализация в движке) для payload и метаданных.
- **PBKDF2-HMAC-SHA256:** 100 000 итераций, 16-байтовая соль, 12-байтовая база nonce.
- Шифруются имена, размеры, режимы и mtime; без пароля метаданные не раскрываются.
- Неверный пароль и отсутствие пароля дают разные явные ошибки (`ErrPasswordWrong`, `ErrPasswordRequired`).
- Ограничение: внешний криптоаудит не проводился; пароль не хранится и не восстанавливается.

### Восстановление (recovery)

При `--recovery 1..5` (процент избыточности) после данных и метаданных записывается:

1. дубликат заголовка (и crypto-заголовка для зашифрованного архива);
2. дубликат метаданных (manifest + refs + chunk table);
3. таблица parity-блоков (24 байта на запись: `firstChunk`, `chunkCount`, `dataOff`, `dataLen`) и XOR parity-блоки;
4. 64-байтный footer с магией `FAW5REC1`.

`repair` (или `faw5.RecoverFile`) восстанавливает **один повреждённый chunk в parity-группе**, а также повреждённые заголовок/метаданные из дубликатов. Если в одной группе повреждено два chunk-а, возвращается `ErrCorrupt`. Для зашифрованного архива нужен пароль. Запись результата атомарная (temp + rename), исходник при ошибке не меняется.

### Многотомные архивы

- Имена: `base.faw.001`, `base.faw.002`, …; том — последовательные байты архива.
- Открытие по базовому имени, `.001` или любому тому; `VolumeSize` по умолчанию 64 МиБ, допустимо от 256 Б до 1 ТиБ.
- Поддерживаются plain/encrypted, recovery, `UpdateFile`, `RecoverFile`, `ExtractTo`, `Verify` и `facade.Convert`.

### Обновление без полной перепаковки

`fawusk update` и `faw5.UpdateFile` принимают изменения `ChangeAdd`, `ChangeReplace`, `ChangeDelete`, `ChangeRename`. Неизменённые chunk-и переиспользуются, новые кодируются один раз, удалённые исключаются. Обновление поддерживает одиночные и многотомные архивы, сохраняет recovery и размер томов; для зашифрованных архивов пересобирает с новой nonce-базой и использует keyed HMAC-дедупликацию. Замена выполняется атомарно с backup/rollback; результат проверяется CustomAV до публикации.

### Ограничения FAW 5

- Нет symlink/hardlink/ACL/xattr/sparse; специальные файлы и symlink при упаковке отклоняются.
- Нет Fawusk Backup-снимков; дедупликация работает только внутри одного архива.
- Recovery — XOR parity, а не Reed–Solomon.
- Формат v5 не читается архиваторами Beta 2 и старше.
- Нет внешнего криптоаудита; AES-GCM/PBKDF2 реализованы в движке и проверялись собственными тестами и golden-фикстурами.

## FAW 4 и внешние форматы

- **FAW 4 v1** — замороженный формат (Beta 1): Zstd/LZMA2/auto, scrypt (N=32768, r=8, p=1) + AES-256-GCM, Reed–Solomon recovery 1–5 %, многотомность `.faw.001…`, права/mtime/symlink. Старые PBKDF2-архивы читаются. Это формат по умолчанию для `fawusk pack` без `--format`.
- **FAW 1–3** — legacy-форматы, создание и чтение сохранены.
- **ZIP** — создание (Store/Deflate, UTF-8 имена, без шифрования) и чтение (Store, Deflate, BZip2, Zstandard; ZIP64; Unicode/CP437). Зашифрованные ZIP, Deflate64, ZIP-LZMA, многотомные ZIP и специальные файлы отклоняются.
- **RAR 1.5–4.x и 5.x** — только чтение: stored/LZ, solid, многотомные `.partN.rar`/`.partNN.rar`, Unicode-имена, CRC. RAR3 PPMd и custom filter VM не поддерживаются; зашифрованные RAR отклоняются.
- **7z** — только чтение: Copy, LZMA, LZMA2, BCJ, BCJ2, Delta, Deflate, BZip2, Zstd; `.7z.001`. PPMd/Brotli/LZ4 и неизвестные кодеки — явная ошибка `unsupported`; зашифрованные 7z отклоняются.
- **ISO 9660** — чтение основного тома, Joliet и Rock Ridge; чистый UDF не поддерживается.
- **TAR и сжатые потоки** — TAR (ustar/GNU/PAX), gzip, bzip2, xz, zstd; `.tar.gz`/`.tgz`/`.tar.xz`/`.tar.bz2`/`.tar.zst` показываются как TAR внутри. Сжатый не-TAR поток — одна запись без суффикса сжатия.
- **Только чтение:** RAR, 7z, ISO, TAR, внешние потоки. Fawusk создаёт только FAW и ZIP.

## Engine 4.6.0

`engine/` — отдельный Go-модуль `engine/v2` с нулевыми сторонними зависимостями. Внутри:

- `engine/faw5/` — FAW 5 v5, recovery, тома, update, golden-тесты;
- `engine/archive/` — архивный слой, `ExtractLimits`, планирование;
- `engine/av/` — CustomAV (правила, FP-логика, вложенные контейнеры, evidence/snippet);
- `engine/facade/` — единый фасад `Engine`: `Inspect`, `Verify`, `Scan`, `Extract`, `Convert`, batch-операции;
- `engine/zipfast/` — быстрый ZIP-писатель/читатель без stdlib `archive/zip` и `compress/flate`;
- `engine/internal/` — собственные `zstd`, `lzma`, `xz`, `sevenzip`, `rar`, `deflate`, `zip`, `checksum`, `pattern`, `sysrand`, `safepath`, `fslimit` и другие.

Версия Engine 4.6.0 и `lawo-av/4.6.0` заморожены в Fawusk 1.7: без новых API и изменения поведения. CI прогоняет `go vet`, тесты на Ubuntu и Windows, `-race`, Windows GUI smoke и Linux-сборку.

## CustomAV v8

CustomAV — встроенный **статический эвристический анализатор**, а не антивирус, не песочница и не замена Microsoft Defender.

- Проверяет скрипты, PE/ELF, PDF, Office/OOXML/CFB/MS-OVBA, LNK, вложенные контейнеры (ZIP/FAW/RAR/7z/ISO/TAR/сжатые потоки) до глубины 3.
- Встроенная база сигнатур по умолчанию содержит только EICAR; дополнительный `customav_signatures.json` рядом с exe может дополнять базу. Некорректная база приводит к fail-closed.
- В версии V7 каждое срабатывание содержит `rule_id`, ограниченные `evidence` (до 8 пунктов по 160 байт) и короткий `snippet` (до 140 байт).
- Отчёт содержит `verdict`, `score`, `coverage` (`full`/`partial`/`none`) и `scan_scope`. «Зелёный» результат означает отсутствие положительных индикаторов по текущим правилам, а не «файл гарантированно безопасен».
- «Жёлтый» (`review`) требует подтверждения пользователя; «красный»/неполный скан блокируют операции по умолчанию. `pack --skip-scan` отключает проверку при создании архива на риск пользователя; `unpack --yes` после полного риск-сканирования разрешает извлечение, но не отменяет проверку пароля, целостности, путей и лимитов.
- Лимиты: 10 000 записей, 20 ГиБ суммарных байт, 1 ГиБ распакованных вложенных данных, глубина 3, 10 минут, не более 2 000 findings; PE-структура разбирается в первых 16 МиБ.
- Файлы никогда не исполняются; вложенные данные при необходимости размещаются во временном каталоге с ограниченными правами и удаляются после сканирования.
- Проверки политики FP: аудит чистого корпуса (например, 1200 чистых файлов в Beta 1) давал 0 находок, EICAR — 100/100; это выборочные проверки, а не доказательство отсутствия FP/FN.

## Безопасность распаковки и обновления

- **Пути:** `..`, абсолютные пути, диски/двоеточия, зарезервированные имена Windows, управляющие символы, слишком длинные имена и коллизии регистра отклоняются.
- **Ссылки и специальные файлы:** symlink/жёсткие ссылки и специальные файлы отклоняются; setuid/setgid снимаются.
- **Staging:** распаковка идёт во временный каталог и публикуется только после успешной проверки целостности и CustomAV; существующие файлы не перезаписываются.
- **Лимиты:** по умолчанию для FAW 5/ZIP/внешних архивов: 100 000 файлов, 64 ГиБ всего, 16 ГиБ на файл, глубина 64; для FAW 1–4 действуют встроенные лимиты (100 000 путей, 8 ГиБ на файл, 20 ГиБ итого, каталог до 64 МиБ, до 4096 томов).
- **Временные файлы:** временные каталоги предпросмотра/распаковки получают случайные имена и маркеры владения; осиротевшие каталоги чистятся при следующем запуске/операции. Ремонт FAW 4 использует межпроцессный lock `<база>.fawusk-repair.lock`, а ремонт FAW 5 пишет результат атомарно через temp + rename.
- **Встроенное обновление:** GUI/веб-интерфейс проверяет GitHub Releases API, скачивает установщик в кэш, сверяет SHA-256 с `SHA256SUMS.txt`, затем запускает установщик тихо (`/S` на Windows, `--yes` на Linux) и перезапускает Fawusk. Внешний трафик — только проверка обновлений; телеметрии нет.

## CLI, интерфейсы и RPM

- **`cmd/fawusk`** — один бинарник: на Windows это GUI-подсистема с CLI-режимом (CLI включается, только если первый аргумент — команда), на Linux — локальный веб-сервер на `127.0.0.1` с токеном и CLI.
- **`cmd/fawusk-cli`** — отдельный лёгкий консольный бинарник только для FAW 5 и ZIP в быстром режиме; без GUI, CustomAV-сканирования, recovery, томов, `update` и `convert`.
- **RPM** собирается собственным Python-генератором `installer/build_rpm.py` без `rpmbuild` и WSL: RPM lead + signature header + main header + gzip cpio newc. Содержит `/usr/bin/fawusk`, `/usr/bin/fawusk-cli`, desktop-файл, иконку, `README.txt` и `LICENSE`. Пакет не подписан и на реальной Red OS VM пока не проверялся.
- **Windows installer** (`installer/windows/fawusk.nsi`, NSIS 3 Modern UI 2) — per-user установка в `%LOCALAPPDATA%\Programs\Fawusk` без прав администратора; ставит версионированный exe и launcher `Fawusk.exe`, ярлыки, `Uninstall.exe`, записи HKCU и опциональную интеграцию `.faw`. Поддерживает тихий режим `/S`.

## Связанные страницы

- [CLI Reference](CLI_Reference)
- [Compatibility Matrix](Compatibility_Matrix)
- [School Admin Guide](School_Admin_Guide)
- [FAQ](FAQ)
- [Home](Home)
