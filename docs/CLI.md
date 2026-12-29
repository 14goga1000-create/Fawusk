# Fawusk CLI (Beta 4 / Engine 3.1.0)

CLI встроен в тот же бинарник, что GUI (Windows) и локальный веб-сервер (Linux). Команды:

```
fawusk pack|unpack|list|verify|repair|update|convert [опции] ...
fawusk --help | -h | help [команда]
fawusk --version | version
```

`fawusk --version` (или `fawusk version`) печатает строку вида `Fawusk beta 4 (engine 3.1.0; windows/amd64)` / `linux/amd64`.

В примерах ниже `fawusk` — это `fawusk` в Linux или `Fawusk-beta4.exe` в Windows (в PowerShell запускайте `.\Fawusk-beta4.exe ...`; установленный из setup exe обычно называется `Fawusk.exe`).

> **Важно:** CLI-режим включается, только если **первый** аргумент — один из `pack`, `unpack`, `list`, `verify`, `repair`, `update`, `convert`, `help`, `version`, `--help`, `-h`, `--version`. Любой другой первый аргумент (например, путь к архиву или папке) запускает GUI (Windows) или локальный веб-сервер с этим путём (Linux). Внутри команды неизвестная опция — это ошибка использования (код 2).

## Общие сведения

- Вывод результатов — в `stdout`, ошибки и подсказки — в `stderr`.
- Опции разбираются в любом месте командной строки до `--` (после `--` всё считается позиционными аргументами). Формы: `--flag value`, `--flag=value`, `-o value`, `-o=value`. `--` позволяет передать имена, начинающиеся с `-`.
- Повтор не-repeatable опции — ошибка (2). `--selected` можно повторять и/или перечислять через запятую.
- `-q` / `--quiet` подавляет обычные сообщения об успехе (ошибки остаются в `stderr`). Для `help`/`version` `-q` не нужен.
- Для каждой команды работает `fawusk <команда> --help` (или `-h`).

### Коды выхода

| Код | Значение |
|---|---|
| `0` | Успех (включая `--help` и `--version`). |
| `1` | Ошибка операции: файл не найден/не обычный файл, архив повреждён или неверный пароль, отказ CustomAV, отказ записи, ошибка проверки/ремонта и т. п. |
| `2` | Ошибка использования: неизвестная команда/опция, нет значения, неверный диапазон, неподходящее расширение выхода, пустой `--password`, лишний аргумент и т. п. |

Отдельные legacy-режимы `--scan-customav` и `--decrypt-report` имеют собственную справку и коды (`--scan-customav --help`); они не входят в `pack|unpack|list|verify|repair`.

### Переменные окружения

| Переменная | Назначение |
|---|---|
| `FAWUSK_PASSWORD` | Пароль для `pack`/`unpack`/`list`/`verify`, если не задан `--password`. Явный `--password` имеет приоритет. Пустое значение = пароль не задан. |
| `FAWUSK_CONFIG_DIR` | Каталог настроек/состояния обновлений вместо `%APPDATA%\Fawusk` / `~/.config/Fawusk`. |
| `FAWUSK_REPORT_PASSWORD` | Только для `--scan-customav --report-encrypted` / `--decrypt-report` (пароль шифрованного JSON-отчёта); также поддерживается `--report-password-stdin`. |
| `FAWUSK_GUI_EXE` | Только для opt-in GUI-тестов (`go test`), не для работы. |

Пароль в аргументах (`--password`) виден в списке процессов и истории оболочки; по возможности используйте `FAWUSK_PASSWORD` (тоже видна процессам того же пользователя, но не попадает в историю) или временную переменную. Пароль не логируется и не сохраняется.

### Форматы и токены

- `pack --format`: `faw4` (по умолчанию, алиас `faw`), `faw5`, `faw3`, `faw2`, `faw1`, `zip`. Токены `faw4-zstd`/`faw4-lzma2` **не являются** аргументами `--format` CLI (это токены внутреннего/веб-API и i18n); в CLI кодек задаётся отдельно `--codec`.
- `--codec` для FAW 4: `auto`, `zstd`, `lzma2`. `auto` пробует каждый блок Zstd и XZ/LZMA2 и оставляет меньший результат. По умолчанию: `zstd` на уровнях 1–4, `auto` на уровнях 5–9 (в CLI уровни только 1, 6, 9; значит уровень 1 → zstd, 6/9 → auto, если `--codec` не задан).
- `--codec` для FAW 5: `auto`, `fe1`, `zstd`, `store` (по умолчанию `auto`; `fe1` — собственный кодек Fawusk). Сжатие идёт по уникальным блокам; если блок не сжимается, он сохраняется как есть.
- `--level`: только `1`, `6`, `9` (Fast / Balanced / Best; для FAW 4 — Fast / Good / Maximum). По умолчанию `6`.
- `--recovery`: целое `0..5` (проценты Reed–Solomon); по умолчанию `0`. Только FAW 4.
- `--volume-mb`: целое `0..1048576` (размер тома в МиБ; `0` — один файл); по умолчанию `0`. Только FAW 4.
- `--password` поддерживается для FAW 4 и FAW 5 (AES-256-GCM); для остальных форматов отклоняется как ошибка использования (2). `--codec` — только FAW 4/5. `--recovery` и `--volume-mb` — только FAW 4. `FAWUSK_PASSWORD` в окружении для форматов без шифрования (faw1–3, zip) архив не шифрует.
- FAW 5 v1 не поддерживает recovery и многотомность; подробности формата — в `docs/FAW5.md`.
- Внутренние/веб-токены форматов: `faw5`, `faw4` (auto), `faw4-zstd`, `faw4-lzma2`, `faw3`, `faw2`, `faw1`, `zip`.

## Команды

### `pack` — создать архив

```
fawusk pack -o <архив> [опции] <вход1> [<вход2> ...]
```

Опции: `-o/--output` (обязательно), `--format`, `--level`, `--codec`, `--password`, `--recovery`, `--volume-mb`, `--skip-scan`, `-q/--quiet`, `-h/--help`.

- Каждый вход (файл или папка) кладётся в архив под своим базовым именем; содержимое папки — с этой папкой в качестве корня.
- Имя выхода: для FAW-форматов, если у `-o` нет расширения, дописывается `.faw`; если расширение задано, оно должно быть `.faw`. Для `--format zip` расширение должно быть `.zip`. Иначе — код 2.
- Существующий файл выхода не перезаписывается (ошибка операции, код 1). Для томов `<выход>` должен отсутствовать; создаются `<выход>.001`, `<выход>.002`, …; базовый файл не создаётся.
- После записи архив проверяется CustomAV. Если проверка не разрешает публикацию (блокировка/неполное сканирование и т. п.), упаковка завершается ошибкой (код 1), а временный архив удаляется. `--skip-scan` отключает эту проверку для данной команды (риск на пользователе).
- По умолчанию fsync временных файлов и томов включён (durability); отключение доступно только внутренним API/бенчмаркам, не CLI.
- Успех: `Created: <путь>` (один файл) или сообщение о наборе томов; при `-q` — пусто. Для FAW 5 после `Created:` печатается статистика: `FAW 5: <files> files, <dirs> dirs; raw <N> bytes, unique <N> bytes, stored <N> bytes, dedup saved <N> bytes`.

Примеры:

```powershell
# Простой архив (без пароля), в PowerShell
.\Fawusk-beta4.exe pack -o .\backup\docs.faw D:\docs

# FAW 5 с дедупликацией (по умолчанию fe1/auto, уровень 6)
.\Fawusk-beta4.exe pack --format faw5 --skip-scan -o .\backup\docs-faw5.faw D:\docs

# FAW 5 с шифрованием, zstd и максимальным уровнем
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try {
  .\Fawusk-beta4.exe pack --format faw5 --codec zstd --level 9 -o .\backup\docs-faw5.faw D:\docs
} finally {
  Remove-Item Env:FAWUSK_PASSWORD
}

# С паролем через переменную окружения, recovery 3 %, тома по 64 МиБ, zstd, уровень 1
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try {
  .\Fawusk-beta4.exe pack --format faw4 --codec zstd --level 1 --recovery 3 --volume-mb 64 -o .\backup\docs.faw D:\docs
} finally {
  Remove-Item Env:FAWUSK_PASSWORD
}

# ZIP
.\Fawusk-beta4.exe pack --format zip --level 6 -o .\photos.zip D:\photos
```

```sh
# Linux
FAWUSK_PASSWORD='my-secret-pass' fawusk pack --format faw4 --codec lzma2 --level 9 --recovery 5 -o backup/docs.faw ~/docs
```

### `unpack` — распаковать архив

```
fawusk unpack [опции] <архив>
```

Опции: `-d/--dest` (каталог назначения), `--password`, `--selected <список>`, `--yes`, `-q/--quiet`, `-h/--help`.

- Поддерживаются FAW 1–5 и внешние форматы (ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ, ZST). Для томов FAW 4 можно указать базовое имя (`docs.faw`) или первый том (`docs.faw.001`).
- `-d/--dest`: каталог назначения. **Он не должен существовать** (ни файл, ни каталог, ни ссылка) — иначе ошибка операции. Родительский каталог должен существовать. Если `-d` не задан, берётся имя архива без суффикса тома `.001` и последнего расширения, в текущем каталоге (`docs.faw` → `./docs`, `docs.faw.001` → `./docs`, `a.tar.gz` → `./a.tar`).
- `--selected`: имена записей из `list` (через запятую и/или несколько раз). Совпадение с файлом — точное; совпадение с каталогом — весь его подкаталог; хвостовой `/` допускается. Несуществующее/небезопасное имя — ошибка операции (1), без частичной публикации.
- Пароль: `--password` или `FAWUSK_PASSWORD` (FAW 4 и FAW 5). Пустой пароль/без пароля для зашифрованного архива — ошибка (1). Для незашифрованных и внешних архивов пароль не нужен.
- Распаковка идёт во временный staging-каталог и публикуется только после успешной проверки целостности и CustomAV; существующие файлы не перезаписываются, пути/ссылки наружу и специальные файлы отклоняются, setuid/setgid снимаются.
- **CustomAV:** по умолчанию распаковка разрешена только для «чистых»/предупреждающих (`permitted()`) результатов при полном сканировании. Заблокированные/неполные/тестовые результаты требуют `--yes`. `--yes` сначала выполняет полное риск-сканирование и разрешает извлечение только если архив цел и известен его SHA-256, а область сканирования покрывает все записи (`overridePossible()` + `scan_scope=all_entries`). `--yes` **не** отменяет проверку пароля, путей, лимитов и не помогает при несовпадении SHA-256/повреждении. Не используйте `--yes` вслепую.
- Успех: `Extracted <N> files (<M> bytes) to <каталог>`; при `-q` — пусто.

> Примечание к `--help` (открытый пункт QA, не исправлено в Beta 1): справка говорит, что `--yes` «never overrides a damaged or partially scanned» архив. По коду условие мягче: при `integrity OK` и `scan_scope=all_entries` согласие выдаётся и при неполном покрытии (например, частичный разбор PE); это занесено в `QA_CHECKLIST.md`, раздел 8, как пункт для уточнения после Beta 1.

Примеры:

```sh
# Обычная распаковка в новый каталог
fawusk unpack -d restored docs.faw

# Выборочная распаковка (имена — как в `fawusk list`)
fawusk unpack docs.faw -d partial --selected "docs/readme.txt,docs/images" --selected "docs/notes.txt"

# Зашифрованный архив: пароль из окружения
FAWUSK_PASSWORD='my-secret-pass' fawusk unpack -d restored docs.faw

# Тома: можно указать базовое имя или первый том
fawusk unpack -d restored docs.faw.001

# После осознанного полного риск-сканирования
fawusk unpack --yes -d restored flagged.faw
```

```powershell
# PowerShell: пароль в переменной и гарантированная очистка
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try { .\Fawusk-beta4.exe unpack -d .\restored .\docs.faw } finally { Remove-Item Env:FAWUSK_PASSWORD }
```

### `list` — показать каталог архива

```
fawusk list [--password <пароль>] <архив>
```

Опции: `--password`, `-h/--help` (`-q` для `list` не используется — список и есть вывод команды).

- Для зашифрованного FAW 4 или FAW 5 нужен пароль (расшифровывается каталог; содержимое файлов не распаковывается). Для внешних форматов — читается каталог.
- Формат строки: `<тип> <режим> <размер> <имя>`:
  - тип: `d` — каталог, `-` — обычный файл, `l` — символическая ссылка;
  - режим: 4 восьмеричные цифры (`0755`, `0644`), либо `----`, если режим не хранится/неизвестен (внешние форматы);
  - размер: десятичное число байт (у каталогов/ссылок обычно `0` или размер записи);
  - имя: путь через `/`; для ссылки — `имя -> цель`.
- Список — это каталог, а не подтверждение целостностиpayload: для ZIP list не распаковывает все данные и не проверяет все CRC; для проверки используйте `verify`.

Пример вывода:

```
d 0755            0 docs/
- 0644         1234 docs/readme.txt
- 0644        10485 docs/images/logo.png
l 0777            0 docs/latest -> readme.txt
```

### `verify` — проверить целостность

```
fawusk verify [--password <пароль>] <архив>
```

Опции: `--password`, `-h/--help`.

- Полностью читает и проверяет архив без записи файлов: заголовки, каталог, контрольные суммы блоков/файлов/метаданных; для внешних форматов — декодирует записи и проверяет доступные CRC/размеры.
- Для зашифрованного FAW 4 или FAW 5 нужен пароль.
- FAW 5 проверяется полностью: заголовок, SHA-256 trailer, структура метаданных, затем каждый уникальный блок распаковывается/расшифровывается и сверяется по SHA-256; для зашифрованного архива проверяется и целостность GCM. Восстановления повреждений у FAW 5 v1 нет.
- При повреждении FAW 4 с recovery срабатывает авторемонт (если файл доступен для записи). **Нюанс:** если авторемонт изменил архив, `verify` возвращает код 1 с сообщением, что архив был повреждён и восстановлен; запустите `verify` ещё раз (или `repair`) — повторная проверка должна вернуть `OK`. На read-only носителе авторемонт невозможен.
- Успех (код 0): `OK: <путь> (FAW 4, <entries> entries, <files> files, <bytes> bytes verified)` или аналогичная строка для FAW 5/внешнего формата.
- Ошибка (код 1): сообщение с причиной (неверный пароль, повреждение, неподдерживаемый формат, нет файла).

```sh
fawusk verify docs.faw
FAWUSK_PASSWORD='my-secret-pass' fawusk verify docs.faw
```

### `repair` — восстановить FAW 4 по recovery

```
fawusk repair [--password <пароль>] <архив>
```

Опции: `--password` (принимается для единообразия, для ремонта не требуется — recovery работает с сырыми байтами), `-h/--help`.

- Только **FAW 4** и только при наличии recovery-записей. Для томов укажите базовое имя или `.001`; ремонт обновляет тома.
- **Сделайте резервную копию архива и всех томов перед запуском:** ремонт изменяет файл(ы) на месте. На read-only носителе скопируйте архив на записываемый.
- Ремонт идёт с межпроцессным lock-файлом `<база>.fawusk-repair.lock`; при занятости — ошибка (1) через ~2 с, повторите позже.
- Если архив цел (код 0): `Archive is intact; no repair needed: <путь>`.
- Если восстановлены срезы (код 0): `Repaired: <путь> (<N> recovery slices restored)` — после этого обязательно запустите `verify`.
- Ошибка (код 1): нет recovery-записи, повреждение вне избыточности, не FAW 4, ошибка записи.

```sh
fawusk repair docs.faw
fawusk verify docs.faw
```

## Windows: особенности консоли

`Fawusk-beta4.exe` (и установленный `Fawusk.exe`) — сборка с **GUI-подсистемой** (`windowsgui`), а не консольный exe. Поэтому:

- В интерактивном `cmd.exe` такой процесс не блокирует приглашение: команда может «вернуться» сразу, а вывод появится позже/в том же окне. Для ожидания используйте `start /wait "" Fawusk-beta4.exe ...` или запускайте из `.cmd`/`.bat`-файла (в batch cmd ждёт GUI-приложение); надёжнее — PowerShell.
- В **PowerShell** нативный процесс ожидается; код выхода доступен в `$LASTEXITCODE` сразу после вызова:
  ```powershell
  .\Fawusk-beta4.exe pack -o .\a.faw .\src
  if ($LASTEXITCODE -ne 0) { throw "pack failed: $LASTEXITCODE" }
  ```
- **Редирект и пайпы** (`> file`, `2>&1`, `|`) сохраняются: если stdout/stderr — файл/pipe, Fawusk пишет туда и не пытается открыть новое консольное окно. Для захвата вывода в cmd используйте `Fawusk-beta4.exe ... > out.txt 2>&1`, затем читайте `out.txt`.
- Если stdout/stderr — настоящая консоль и есть родительская консоль, Fawusk подключается к ней (`AttachConsole(ATTACH_PARENT_PROCESS)`) и переоткрывает `CONOUT$`/`CONIN$`, чтобы вывод был виден. Если консоли нет и вывод не перенаправлен, создаётся новое консольное окно (`AllocConsole`), которое может закрыться сразу после завершения команды — поэтому для чтения результата лучше редирект или PowerShell.
- В `cmd.exe` код выхода после `start /wait` проверяйте через `cmd /c`-обёртку или используйте PowerShell/`.bat`; не полагайтесь на `%ERRORLEVEL%` в интерактивной строке cmd после GUI-приложения.
- Если вывод «потерялся» — перенаправьте его в файл и проверьте код возврата в PowerShell.

## Linux: запуск веб-интерфейса и legacy-режимы

```
fawusk [--no-browser] [--port N] [путь]
```

- Без CLI-команды запускает локальный веб-сервер на `127.0.0.1` (порт по умолчанию — случайный `:0`), печатает URL с токеном `?t=...` и открывает браузер (`xdg-open`/`gio open`/`sensible-browser`), если не указан `--no-browser`.
- Позиционный `путь` — стартовый каталог или архив в веб-интерфейсе. `--port N` — фиксированный локальный порт (ошибка запуска, если занят).
- Сервер доступен только с loopback; при `Ctrl+C`/SIGTERM завершается.

Legacy-команды (работают и на Windows, и на Linux, но это отдельные режимы, не подкоманды нового CLI):

```
fawusk --scan-customav archive.faw [--report report.json [--report-encrypted] [--report-password-stdin]]
fawusk --decrypt-report report.fawsec
```

См. `fawusk --scan-customav --help` и `docs/CUSTOMAV.md`; пароль отчёта — из `FAWUSK_REPORT_PASSWORD` или строки stdin, не из аргументов.

## Типовые сценарии

```sh
# 1. Создать зашифрованный архив с recovery и томами, затем проверить и распаковать
export FAWUSK_PASSWORD='strong passphrase'
fawusk pack --format faw4 --codec auto --level 6 --recovery 3 --volume-mb 256 -o backup/project.faw ~/project
fawusk list backup/project.faw
fawusk verify backup/project.faw
fawusk unpack -d ~/restore backup/project.faw

# 2. Повреждённый архив: копия → repair → verify
cp -a backup/project.faw* /tmp/damaged/
fawusk repair /tmp/damaged/project.faw
fawusk verify /tmp/damaged/project.faw

# 3. Только нужные файлы
fawusk list backup/project.faw | grep 'project/src/'
fawusk unpack backup/project.faw -d ~/partial --selected "project/src/main.go,project/README.md"
```

## Beta 4: update, convert и лимиты распаковки

### update — изменить FAW 5 без полной перепаковки

```powershell
# добавить или заменить файл
.\Fawusk-beta4.exe update archive.faw --add docs/note.txt=note.txt --replace src.txt=new-src.txt
# переименовать и удалить
.\Fawusk-beta4.exe update archive.faw --rename old.txt=new.txt --delete extra.txt
# зашифрованный архив и другой уровень/кодек для новых блоков
$env:FAWUSK_PASSWORD = "пароль"
.\Fawusk-beta4.exe update archive.faw --add big.bin=big.bin --codec zstd --level 9
```

- Форма `--add PATH=SOURCE` (или просто `SOURCE` — имя берётся из basename), `--replace PATH=SOURCE`,
  `--delete PATH`, `--rename OLD=NEW`.
- Неизменённые блоки переиспользуются; в выводе печатаются `Chunks: reused / new / removed`.
- Поддерживается только FAW 5. Архив заменяется атомарно после проверки временного файла.
- Для зашифрованных архивов используется ключевой HMAC-хеш дедупликации.

### convert — преобразование архива

```powershell
.\Fawusk-beta4.exe convert source.zip out.faw --to faw5
.\Fawusk-beta4.exe convert archive.faw out.zip --to zip
.\Fawusk-beta4.exe convert old.faw out.faw --to faw4 --overwrite
.\Fawusk-beta4.exe convert enc.faw plain.faw --to faw5 --password "старый" --output-password "новый"
```

- Цели: `zip`, `faw4`, `faw5`, `fawarc` (или по расширению файла назначения).
- `--overwrite` разрешает заменить существующий файл назначения.
- `--password` — пароль исходного архива, `--output-password` — пароль нового архива.
- `--codec auto|fe1|zstd|store` и `--level 1|6|9` применяются только к цели `faw5`.
- Для ZIP/FAW5/FAWARC → ZIP/FAW5/FAWARC используется потоковое преобразование движка; для FAW 1–4
  и цели `faw4` — временная распаковка и упаковка. Лимиты распаковки можно передать теми же
  флагами, что и в `unpack`.

### unpack — лимиты распаковки

```powershell
.\Fawusk-beta4.exe unpack archive.faw -d out --max-files 500 --max-total-mb 256 --max-entry-mb 128 --max-depth 16
```

- `--max-files N`, `--max-total-mb N`, `--max-entry-mb N`, `--max-depth N`.
- Действуют для **FAW 5, ZIP и внешних архивов** (TAR/GZ/BZ2/XZ/ZST и т. п.).
- FAW 1–4 сохраняют встроенные лимиты и отвергают пользовательские флаги лимитов.
- При превышении лимита распаковка отменяется, а папка назначения не создаётся.
- Веб-API `/api/unpack` принимает те же ограничения полями `max_files`, `max_total_mb`,
  `max_entry_mb`, `max_depth`; занятость сервера тяжёлой операцией возвращает HTTP 409 и
  `code: "server_busy"`.
