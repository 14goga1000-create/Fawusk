> **Fawusk 1.7 / Engine 4.6.0 — актуальные уточнения CLI.** Лёгкий `fawusk-cli` поддерживает FAW 5 и ZIP (включая чтение зашифрованных ZIP), а также интерактивный режим `fawusk-cli>` (команды: `help`, `version`, `cd`, `pwd`, `ls`/`dir`, `pack`, `unpack`/`extract`, `list`, `verify`/`test`, `clear`/`cls`, `exit`/`quit`; `help <команда>` печатает синтаксис). `update` и `convert` есть только в полном `fawusk`. Пароли: `pack` для FAW 5; `unpack`/`list`/`verify` для FAW 5 и **read-only** ZIP (ZipCrypto, WinZip AES-128/192/256); `FAWUSK_PASSWORD` — то же для FAW 5 и ZIP; RAR5/7z AES читаются через `fawusk`/Web UI, в лёгком CLI — только FAW 5/ZIP. Запись зашифрованных ZIP/RAR/7z не поддерживается. Примеры ниже относятся к 1.5 (исторические v1.0 заменены на `Fawusk-1.7.exe`).
# CLI Reference (Fawusk 1.7 / Engine 4.6.0)

У Fawusk два консольных интерфейса:

1. **Полный CLI** встроен в основной бинарник (`Fawusk-1.7.exe` в Windows, `/usr/bin/fawusk` в Linux/RPM). Умеет FAW 1–5, ZIP, внешние форматы, recovery, тома, `update`, `convert`, лимиты, CustomAV и legacy-режимы.
2. **Лёгкий `fawusk-cli`** (`Fawusk-cli-1.7.exe`, `/usr/bin/fawusk-cli` или `Fawusk-cli-1.7-linux-x64`) — только FAW 5 и ZIP в быстром режиме, без CustomAV, recovery, томов, `update` и `convert`.

В примерах ниже `fawusk` — это `fawusk` в Linux или `.\Fawusk-1.7.exe` в Windows PowerShell. Установленная из RPM/NSIS версия может называться просто `fawusk` / `Fawusk.exe` (launcher запускает `Fawusk-1.7.exe`).

## Общие правила полного CLI

```text
fawusk pack|unpack|list|verify|repair|update|convert [опции] ...
fawusk --help | -h | help [команда]
fawusk --version | version
```

- **CLI-режим** включается, только если **первый** аргумент — `pack`, `unpack`, `list`, `verify`, `repair`, `update`, `convert`, `help`, `version`, `--help`, `-h` или `--version`. Любой другой первый аргумент (например, путь к архиву или папке) запускает GUI в Windows или локальный веб-сервер в Linux.
- Внутри команды неизвестная опция — ошибка использования (код `2`).
- Формы опций: `--flag value`, `--flag=value`, `-o value`, `-o=value`. Опции разбираются до `--`; после `--` всё считается позиционными аргументами.
- Повтор не-repeatable опции — ошибка (`2`). `--selected` можно повторять и перечислять через запятую.
- `-q` / `--quiet` подавляет обычные сообщения об успехе; ошибки остаются в `stderr`.
- Для каждой команды доступна справка: `fawusk <команда> --help` (или `-h`).
- Результат — в `stdout`, ошибки и подсказки — в `stderr`.

### Версия

```powershell
.\Fawusk-1.7.exe version
.\Fawusk-1.7.exe --version
```

Строка версии имеет вид `Fawusk 1.7 (engine 4.5.0; windows/amd64)` или `linux/amd64`.

### Коды выхода

| Код | Значение |
|---|---|
| `0` | Успех, включая `--help` и `--version`. |
| `1` | Ошибка операции: файл не найден/не обычный файл, архив повреждён, неверный пароль, отказ CustomAV, отказ записи, ошибка проверки/ремонта и т. п. |
| `2` | Ошибка использования: неизвестная команда/опция, нет значения, неверный диапазон, неподходящее расширение выхода, пустой `--password`, лишний аргумент и т. п. |

### Переменные окружения

| Переменная | Назначение |
|---|---|
| `FAWUSK_PASSWORD` | Пароль для `pack`/`unpack`/`list`/`verify` (FAW 4/5, а также чтение существующих зашифрованных ZIP), если не задан `--password`. Явный `--password` имеет приоритет. Пустое значение = пароль не задан. |
| `FAWUSK_CONFIG_DIR` | Каталог настроек/состояния обновлений вместо `%APPDATA%\Fawusk` / `~/.config/Fawusk`. |
| `FAWUSK_REPORT_PASSWORD` | Только для legacy-режима `--scan-customav --report-encrypted` и `--decrypt-report` (пароль шифрованного JSON-отчёта). |
| `FAWUSK_GUI_EXE` | Только для opt-in GUI-тестов (`go test`), не для работы. |

Пароль в `--password` виден в списке процессов и истории оболочки. По возможности используйте `FAWUSK_PASSWORD` (она не попадает в историю, но видна процессам того же пользователя). Пароль не логируется и не сохраняется в настройках.

### Форматы, кодеки и лимиты значений

- `pack --format`: `faw4` (по умолчанию, алиас `faw`), `faw5`, `faw3`, `faw2`, `faw1`, `zip`.
- `--codec` для FAW 4: `auto`, `zstd`, `lzma2`. `auto` пробует Zstd и LZMA2 для каждого блока и оставляет меньший результат. По умолчанию: `zstd` на уровнях 1–4, `auto` на уровнях 5–9; в CLI уровни только 1, 6, 9, поэтому уровень 1 → `zstd`, 6/9 → `auto`, если `--codec` не задан.
- `--codec` для FAW 5: `auto`, `fe1`, `zstd`, `store` (по умолчанию `auto`; `auto` использует FE1). Если блок не сжимается, он сохраняется как есть (`store`).
- `--level`: только `1`, `6`, `9` (Fast / Balanced / Best; для FAW 4 — Fast / Good / Maximum). По умолчанию `6`.
- `--recovery`: целое `0..5`, по умолчанию `0`. Для FAW 4 — проценты Reed–Solomon, для FAW 5 — XOR parity (один повреждённый chunk на parity-группу).
- `--volume-mb`: целое `0..1048576` (размер тома в МиБ; `0` — один файл), по умолчанию `0`. Для FAW 4 и FAW 5 создаёт `<выход>.001`, `<выход>.002`, ….
- `--password` для `pack` поддерживается только для FAW 4 и FAW 5 (AES-256-GCM); для FAW 1–3 и ZIP создание паролем не поддерживается (ошибка использования, `2`). Для `unpack`/`list`/`verify` существующих ZIP-архивов `--password` и `FAWUSK_PASSWORD` поддерживаются в режиме чтения: ZipCrypto и WinZip AES-128/192/256. Для остальных сторонних форматов пароль не поддерживается (`2`). `--codec` — только FAW 4/5. `--recovery` и `--volume-mb` — только FAW 4/5. `FAWUSK_PASSWORD` для FAW 1–3 и ZIP-упаковки архив не шифрует; для чтения зашифрованного ZIP он работает как `--password`.
- Внутренние/веб-токены форматов: `faw5`, `faw4` (auto), `faw4-zstd`, `faw4-lzma2`, `faw3`, `faw2`, `faw1`, `zip` (это не аргументы `--format` CLI).

## Полный CLI: команды

### `pack` — создать архив

```text
fawusk pack -o <архив> [опции] <вход1> [<вход2> ...]
```

Опции: `-o/--output` (обязательно), `--format`, `--level`, `--codec`, `--password`, `--recovery`, `--volume-mb`, `--skip-scan`, `-q/--quiet`, `-h/--help`.

- Каждый вход (файл или папка) кладётся в архив под своим базовым именем; содержимое папки — с этой папкой в качестве корня.
- Имя выхода: для FAW-форматов, если у `-o` нет расширения, дописывается `.faw`; если расширение задано, оно должно быть `.faw`. Для `--format zip` расширение должно быть `.zip`. Иначе — код `2`.
- Существующий файл выхода не перезаписывается (код `1`). Для томов `<выход>` должен отсутствовать; создаются `<выход>.001`, `<выход>.002`, …; базовый файл не создаётся.
- После записи архив проверяется **CustomAV**. Если проверка не разрешает публикацию (блокировка/неполное сканирование и т. п.), упаковка завершается ошибкой (код `1`), временный архив удаляется. `--skip-scan` отключает эту проверку для данной команды (риск на пользователе).
- fsync временных файлов и томов включён по умолчанию; отключение доступно только внутренним API/бенчмаркам, не CLI.
- Успех: `Created: <путь>` (один файл) или сообщение о наборе томов; при `-q` — пусто. Для FAW 5 после `Created:` печатается статистика: `FAW 5: <files> files, <dirs> dirs; raw <N> bytes, unique <N> bytes, stored <N> bytes, dedup saved <N> bytes`.

Примеры:

```powershell
# Простой архив FAW 4 (формат по умолчанию)
.\Fawusk-1.7.exe pack -o .\backup\docs.faw D:\docs

# FAW 5 с дедупликацией (auto/fe1, уровень 6), без предварительного скана
.\Fawusk-1.7.exe pack --format faw5 --skip-scan -o .\backup\docs-faw5.faw D:\docs

# FAW 5: zstd, максимальный уровень, пароль из окружения
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try {
  .\Fawusk-1.7.exe pack --format faw5 --codec zstd --level 9 -o .\backup\docs-faw5.faw D:\docs
} finally {
  Remove-Item Env:FAWUSK_PASSWORD
}

# FAW 4: пароль, recovery 3 %, тома по 64 МиБ, zstd, уровень 1
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try {
  .\Fawusk-1.7.exe pack --format faw4 --codec zstd --level 1 --recovery 3 --volume-mb 64 -o .\backup\docs.faw D:\docs
} finally {
  Remove-Item Env:FAWUSK_PASSWORD
}

# ZIP
.\Fawusk-1.7.exe pack --format zip --level 6 -o .\photos.zip D:\photos
```

```sh
# Linux
FAWUSK_PASSWORD='my-secret-pass' fawusk pack --format faw4 --codec lzma2 --level 9 --recovery 5 -o backup/docs.faw ~/docs
```

### `unpack` — распаковать архив

```text
fawusk unpack [опции] <архив>
```

Опции: `-d/--dest`, `--password`, `--selected <список>`, `--yes`, `--max-files N`, `--max-total-mb N`, `--max-entry-mb N`, `--max-depth N`, `-q/--quiet`, `-h/--help`.

- Поддерживаются FAW 1–5 и внешние форматы (ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ, ZST). Для томов FAW 4/5 можно указать базовое имя (`docs.faw`) или первый том (`docs.faw.001`).
- `-d/--dest`: каталог назначения. **Он не должен существовать** (ни файл, ни каталог, ни ссылка) — иначе ошибка операции. Родительский каталог должен существовать. Если `-d` не задан, берётся имя архива без суффикса тома `.001` и последнего расширения в текущем каталоге (`docs.faw` → `./docs`, `docs.faw.001` → `./docs`, `a.tar.gz` → `./a.tar`).
- `--selected`: имена записей из `list` (через запятую и/или несколько раз). Для файла совпадение точное; для каталога выбирается весь подкаталог; хвостовой `/` допускается. Несуществующее или небезопасное имя — ошибка операции (`1`), без частичной публикации.
- Пароль: `--password` или `FAWUSK_PASSWORD` (FAW 4/5). Пустой пароль/без пароля для зашифрованного архива — ошибка (`1`). Для незашифрованных и внешних архивов пароль не нужен.
- Распаковка идёт во временный staging-каталог и публикуется только после успешной проверки целостности и CustomAV; существующие файлы не перезаписываются, пути/ссылки наружу и специальные файлы отклоняются, setuid/setgid снимаются.
- **CustomAV:** по умолчанию распаковка разрешена только для «чистых»/предупреждающих результатов при полном сканировании. Заблокированные/неполные/тестовые результаты требуют `--yes`. `--yes` сначала выполняет полное риск-сканирование и разрешает извлечение только если архив цел и известен его SHA-256, а область сканирования покрывает все записи. `--yes` **не** отменяет проверку пароля, путей, лимитов и не помогает при несовпадении SHA-256/повреждении. Не используйте `--yes` вслепую.
- Лимиты распаковки: `--max-files N`, `--max-total-mb N`, `--max-entry-mb N`, `--max-depth N`. Действуют для **FAW 5, ZIP и внешних архивов** (TAR/GZ/BZ2/XZ/ZST и т. п.). FAW 1–4 сохраняют встроенные лимиты и отвергают пользовательские флаги лимитов. При превышении лимита распаковка отменяется, папка назначения не создаётся.
- Успех: `Extracted <N> files (<M> bytes) to <каталог>`; при `-q` — пусто.

Примеры:

```sh
fawusk unpack -d restored docs.faw
fawusk unpack docs.faw -d partial --selected "docs/readme.txt,docs/images" --selected "docs/notes.txt"
FAWUSK_PASSWORD='my-secret-pass' fawusk unpack -d restored docs.faw
fawusk unpack -d restored docs.faw.001
fawusk unpack --yes -d restored flagged.faw
fawusk unpack archive.faw -d out --max-files 500 --max-total-mb 256 --max-entry-mb 128 --max-depth 16
```

```powershell
$env:FAWUSK_PASSWORD = 'my-secret-pass'
try {
  .\Fawusk-1.7.exe unpack -d .\restored .\docs.faw
  .\Fawusk-1.7.exe unpack .\archive.faw -d .\out --max-files 500 --max-total-mb 256 --max-entry-mb 128 --max-depth 16
} finally { Remove-Item Env:FAWUSK_PASSWORD }
```

### `list` — показать каталог архива

```text
fawusk list [--password <пароль>] <архив>
```

Опции: `--password`, `-h/--help` (`-q` для `list` не используется).

- Для зашифрованного FAW 4/5 нужен пароль: расшифровывается каталог, содержимое файлов не распаковывается. Для внешних форматов читается каталог.
- Формат строки: `<тип> <режим> <размер> <имя>`:
  - тип: `d` — каталог, `-` — обычный файл, `l` — символическая ссылка;
  - режим: 4 восьмеричные цифры (`0755`, `0644`) либо `----`, если режим не хранится/неизвестен;
  - размер: десятичное число байт (у каталогов/ссылок обычно `0`);
  - имя: путь через `/`; для ссылки — `имя -> цель`.
- Список — это каталог, а не подтверждение целостности payload: для ZIP `list` не распаковывает все данные и не проверяет все CRC. Для проверки используйте `verify`.

```text
d 0755            0 docs/
- 0644         1234 docs/readme.txt
- 0644        10485 docs/images/logo.png
l 0777            0 docs/latest -> readme.txt
```

```sh
fawusk list backup.faw
FAWUSK_PASSWORD='my-secret-pass' fawusk list backup.faw
```

### `verify` — проверить целостность

```text
fawusk verify [--password <пароль>] <архив>
```

Опции: `--password`, `-h/--help`.

- Полностью читает и проверяет архив без записи файлов: заголовки, каталог, контрольные суммы блоков/файлов/метаданных; для внешних форматов декодирует записи и проверяет доступные CRC/размеры.
- Для зашифрованного FAW 4/5 нужен пароль.
- FAW 5 проверяется полностью: заголовок, SHA-256 trailer, структура метаданных, затем каждый уникальный chunk распаковывается/расшифровывается и сверяется по SHA-256; для зашифрованного архива проверяется целостность GCM.
- При повреждении FAW 4 с recovery может сработать авторемонт (если файл доступен для записи). Если авторемонт изменил архив, `verify` возвращает код `1` с сообщением, что архив был повреждён и восстановлен; запустите `verify` ещё раз (или `repair`) — повторная проверка должна вернуть `OK`. На read-only носителе авторемонт невозможен.
- Успех (код `0`): `OK: <путь> (FAW 4, <entries> entries, <files> files, <bytes> bytes verified)` или аналогичная строка для FAW 5/внешнего формата.
- Ошибка (код `1`): сообщение с причиной (неверный пароль, повреждение, неподдерживаемый формат, нет файла).

```sh
fawusk verify docs.faw
FAWUSK_PASSWORD='my-secret-pass' fawusk verify docs.faw
```

### `repair` — восстановить FAW 4 или FAW 5 по recovery

```text
fawusk repair [--password <пароль>] <архив>
```

Опции: `--password` (для FAW 4 не требуется; для зашифрованного FAW 5 обязателен), `-h/--help`.

- **Перед запуском сделайте резервную копию архива и всех томов:** ремонт изменяет файл(ы) на месте. На read-only носителе скопируйте архив на записываемый.
- **FAW 4:** только при наличии recovery-записей Reed–Solomon; для томов укажите базовое имя или `.001`; ремонт обновляет тома с межпроцессным lock-файлом `<база>.fawusk-repair.lock` (при занятости — ошибка через ~2 с).
- **FAW 5:** `faw5.RecoverFile` — одиночный файл или многотомный набор (база, `.001` или любой том). XOR parity восстанавливает один битый chunk в группе, дубликат заголовка/метаданных — повреждённые header/metadata. Зашифрованный архив требует пароль.
- Если архив цел (код `0`): `Archive is intact; no repair needed: <путь>`.
- FAW 4: `Repaired: <путь> (<N> recovery slices restored)`; FAW 5: `Repaired: <путь> (<N> chunks, <B> bytes, <P> parity blocks restored)` — после этого запустите `verify`.
- Ошибка (код `1`): нет recovery-записи (`FAW 5 archive has no recovery records; cannot repair`), повреждение вне избыточности (два chunk-а в одной parity-группе), неверный пароль, ошибка записи.

```sh
cp -a backup/docs.faw* /tmp/damaged/
fawusk repair /tmp/damaged/docs.faw
fawusk verify /tmp/damaged/docs.faw
```

### `update` — изменить FAW 5 без полной перепаковки

```text
fawusk update [опции] <archive.faw>
```

Опции:

| Опция | Назначение |
|---|---|
| `--add <source>` | Добавить файл/папку под базовым именем. |
| `--add <archive-path>=<source>` | Добавить по явному пути в архиве. |
| `--replace <archive-path>=<source>` | Заменить существующий файл. |
| `--delete <archive-path>` | Удалить файл или папку. |
| `--rename <old-path>=<new-path>` | Переименовать/переместить запись. |
| `--codec <auto\|fe1\|zstd\|store>` | Кодек для новых chunk-ов. |
| `--level <1\|6\|9>` | Уровень для новых chunk-ов (по умолчанию сохраняется уровень архива). |
| `--password <pw>` | Пароль FAW 5 (или `FAWUSK_PASSWORD`). |
| `-q`, `--quiet` | Подавить обычный вывод. |
| `-h`, `--help` | Справка. |

- Опции изменений можно повторять; требуется хотя бы одно изменение.
- Поддерживается только FAW 5, включая многотомные наборы (база, `.001` или любой том) и recovery (настройки исходника сохраняются).
- Неизменённые блоки переиспользуются; в выводе печатается `Chunks: reused / new / removed`.
- Архив (или набор томов) заменяется атомарно после проверки временного файла; при ошибке исходник не повреждается. Результат проверяется CustomAV до замены.
- Для зашифрованных архивов используется ключевой HMAC-хеш дедупликации.

```powershell
.\Fawusk-1.7.exe update archive.faw --add docs/note.txt=note.txt --replace src.txt=new-src.txt
.\Fawusk-1.7.exe update archive.faw --rename old.txt=new.txt --delete extra.txt
.\Fawusk-1.7.exe update archive.faw --add big.bin=big.bin --codec zstd --level 9
```

### `convert` — преобразовать архив

```text
fawusk convert [опции] <source> <destination>
```

| Опция | Назначение |
|---|---|
| `--to <fmt>` | Целевой формат: `zip`, `faw4`, `faw5`, `fawarc`. Также работает `--format`. Если не задан, формат выбирается по расширению назначения (`.zip`, `.fawarc`, `.faw5`, `.faw`/`.faw4`). |
| `--password <pw>` | Пароль исходного архива (FAW 4/5). |
| `--output-password <pw>` | Пароль создаваемого архива FAW 5/FAW 4. |
| `--overwrite` | Разрешить замену существующего файла назначения. |
| `--codec <auto\|fe1\|zstd\|store>` | Кодек целевого FAW 5. |
| `--level <1\|6\|9>` | Уровень целевого FAW 5 (по умолчанию `6`). |
| `--recovery <0..5>` | Recovery целевого FAW 5 (по умолчанию `0`). |
| `--volume-mb <N>` | Размер тома целевого FAW 5 в МиБ (`0` — один файл). |
| `--max-files N` | Лимит распаковки: максимум записей. |
| `--max-total-mb N` | Лимит распаковки: суммарный распакованный объём в МиБ. |
| `--max-entry-mb N` | Лимит распаковки: объём одной записи в МиБ. |
| `--max-depth N` | Лимит распаковки: глубина пути (по умолчанию `64`). |
| `-q`, `--quiet` | Подавить обычный вывод. |
| `-h`, `--help` | Справка. |

- `--codec`, `--level`, `--recovery`, `--volume-mb` применяются только к цели `faw5` (для неё поддерживается многотомный выход).
- Для ZIP/FAW5/FAWARC → ZIP/FAW5/FAWARC используется потоковое преобразование движка; для FAW 1–4 и цели `faw4` — временная распаковка и упаковка.
- Сохраняются имена, режимы и mtime (в пределах возможностей целевого формата). Преобразованный архив проверяется CustomAV до публикации.

```powershell
.\Fawusk-1.7.exe convert source.zip out.faw --to faw5
.\Fawusk-1.7.exe convert archive.faw out.zip --to zip
.\Fawusk-1.7.exe convert old.faw out.faw --to faw4 --overwrite
.\Fawusk-1.7.exe convert enc.faw plain.faw --to faw5 --password "старый" --output-password "новый"
.\Fawusk-1.7.exe convert source.zip out.faw --to faw5 --volume-mb 64 --recovery 2
```

### `help` и `--help`

```text
fawusk --help
fawusk -h
fawusk help
fawusk help pack
fawusk pack --help
```

Справка по конкретной команде доступна как `fawusk <команда> --help` или `-h`.

## Windows: особенности консоли

- `Fawusk-1.7.exe` — сборка с **GUI-подсистемой** (`windowsgui`), а не консольный exe. `Fawusk.exe` рядом с ним — маленький launcher, который запускает `Fawusk-1.7.exe` без ожидания и проброса вывода; **для CLI используйте `Fawusk-1.7.exe`**, чтобы получать вывод и код возврата.
- В **PowerShell** процесс ожидается, код выхода доступен в `$LASTEXITCODE`:

```powershell
.\Fawusk-1.7.exe pack -o .\a.faw .\src
if ($LASTEXITCODE -ne 0) { throw "pack failed: $LASTEXITCODE" }
```

- В интерактивном `cmd.exe` GUI-процесс может не блокировать приглашение. Используйте `start /wait "" Fawusk-1.7.exe ...` или `.cmd`/`.bat`-файл; в batch cmd ждёт GUI-приложение.
- Редиректы и пайпы (`> file`, `2>&1`, `|`) работают: если `stdout`/`stderr` — файл или pipe, Fawusk пишет туда и не пытается открыть новое консольное окно. Для захвата вывода в `cmd` используйте `> out.txt 2>&1`.
- Если `stdout`/`stderr` — настоящая консоль и есть родительская консоль, Fawusk подключается к ней (`AttachConsole(ATTACH_PARENT_PROCESS)`). Без консоли и без перенаправления может быть создано новое окно, которое закроется после завершения команды.
- Для пароля используйте `FAWUSK_PASSWORD` или временную переменную с очисткой в `finally`, чтобы не светить пароль в истории.

## Linux: локальный веб-интерфейс и legacy-режимы

### Запуск веб-интерфейса

```text
fawusk [--no-browser] [--port N] [путь]
```

- Без CLI-команды запускает локальный веб-сервер на `127.0.0.1` (порт по умолчанию — случайный `:0`), печатает URL с токеном `?t=...` и открывает браузер (`xdg-open`/`gio open`/`sensible-browser`), если не указан `--no-browser`.
- Позиционный `путь` — стартовый каталог или архив в веб-интерфейсе. `--port N` — фиксированный локальный порт (ошибка запуска, если занят).
- Сервер доступен только с loopback; при `Ctrl+C`/SIGTERM завершается.
- Для серверов/SSH используйте CLI или `--no-browser`; URL с токеном — секрет, не публикуйте его.

### Legacy-режимы (Windows и Linux)

```text
fawusk --scan-customav archive.faw [--report report.json [--report-encrypted] [--report-password-stdin]]
fawusk --decrypt-report report.fawsec
```

- Это отдельные режимы, не подкоманды `pack|unpack|list|verify|repair|update|convert`.
- Пароль шифрованного отчёта `FAWSEC1` берётся из `FAWUSK_REPORT_PASSWORD` или из строки `stdin` (`--report-password-stdin`), не из аргументов командной строки. У этих режимов своя справка: `fawusk --scan-customav --help`.

## Лёгкий CLI `fawusk-cli`

Отдельный бинарник без GUI: **только FAW 5 и ZIP, только быстрый режим**. Файлы релиза 1.5:

- `Fawusk-cli-1.7.exe` — Windows x64, консольная подсистема;
- `Fawusk-cli-1.7-linux-x64` — Linux amd64;
- в RPM-пакете — `/usr/bin/fawusk-cli`.

```text
fawusk-cli pack -o <архив.faw|архив.zip> [--format faw5|zip] [--password <пароль>] <входы...>
fawusk-cli unpack <архив> [-d <папка>] [--password <пароль>]
fawusk-cli extract <архив> [-d <папка>] [--password <пароль>]   # алиас unpack
fawusk-cli list <архив> [--password <пароль>]
fawusk-cli verify <архив> [--password <пароль>]
fawusk-cli test <архив> [--password <пароль>]                   # алиас verify
fawusk-cli help [команда] | version
fawusk-cli <команда> --help
```

При запуске **без аргументов в консоли** открывается интерактивный режим с приглашением `fawusk-cli>`: работают команды Fawusk CLI, а также `help` (список команд), `help <команда>`, `version`, `cd <папка>`, `pwd`, `ls`/`dir`, `clear`/`cls`, `exit`/`quit`. Кавычки в путях поддерживаются: `pack -o "my docs.faw" "C:\My Files"`. В обычной командной строке без аргументов выводится краткая справка с подсказкой выполнить `fawusk-cli help`.

| Команда | Опции | Поведение |
|---|---|---|
| `pack` | `-o/--output` (обязательно), `--format faw5\|zip`, `--password` | FAW 5 всегда `LevelFast` с авто-кодеком; поддерживается `--password`. ZIP — `Deflate` `BestSpeed`; `--password` для ZIP — ошибка использования (`2`). Формат определяется по расширению `.faw`/`.zip` или `--format`; несовпадение формата и расширения — ошибка. Выходной архив не может лежать внутри входной папки или совпадать с входным файлом; существующий файл не перезаписывается. |
| `unpack` / `extract` | `-d/--dest`, `--password` | Формат определяется по сигнатуре (FAW 5 magic/version или ZIP). По умолчанию создаётся папка по имени архива без расширения; существующая папка не перезаписывается. ZIP распаковывается безопасно: отклоняются `..`, абсолютные пути, диски, symlink/специальные записи, дубликаты и превышение лимитов. |
| `list` | `--password` | Показывает каталог FAW 5 или ZIP. |
| `verify` / `test` | `--password` | Проверяет FAW 5 или ZIP (с ограниченной проверкой ZIP). |
| `help [команда]`, `version` | — | Общая справка, подробная справка по команде, версия. Для каждой команды также работает `--help`/`-h`. |

- Пароль для FAW 5 и для чтения зашифрованных ZIP передаётся через `FAWUSK_PASSWORD` (предпочтительно) или `--password`. Создание ZIP с паролем в лёгком CLI не поддерживается.
- Нет уровней, выбора кодека, recovery, томов, `update`, `convert` и CustomAV-сканирования — для этого нужен полный `fawusk`.
- Других команд и флагов (включая `-q`) у лёгкого CLI нет; неизвестный параметр — ошибка использования (`2`).
- Коды выхода: `0` — успех, `1` — ошибка операции, `2` — ошибка использования.

Примеры:

```powershell
# Скачать Windows CLI (пример для 1.5)
curl.exe -L -o Fawusk-cli-1.7.exe https://github.com/14goga1000-create/Fawusk/releases/download/v1.7/Fawusk-cli-1.7.exe
.\Fawusk-cli-1.7.exe help
.\Fawusk-cli-1.7.exe version
.\Fawusk-cli-1.7.exe pack -o backup.faw C:\docs
.\Fawusk-cli-1.7.exe unpack backup.faw -d C:\restore
.\Fawusk-cli-1.7.exe verify backup.faw
```

```sh
# Linux
curl -L -o fawusk-cli https://github.com/14goga1000-create/Fawusk/releases/download/v1.7/Fawusk-cli-1.7-linux-x64
chmod +x fawusk-cli
./fawusk-cli help
./fawusk-cli version
./fawusk-cli pack -o backup.faw ~/docs
./fawusk-cli unpack backup.faw -d ~/restore
```

## Типовые сценарии полного CLI

```sh
# 1. Зашифрованный FAW 4 с recovery и томами → список → проверка → распаковка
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

# 4. FAW 5: многотомный архив с recovery, проверка, ремонт, обновление
fawusk pack --format faw5 --level 6 --codec auto --recovery 3 --volume-mb 64 -o backup/data.faw ~/data
fawusk list backup/data.faw
fawusk verify backup/data.faw.001
fawusk unpack backup/data.faw -d ~/restore
fawusk repair backup/data.faw
fawusk update backup/data.faw --add docs/new.txt --delete old.txt
fawusk convert source.zip out.faw --to faw5 --volume-mb 64 --recovery 2
```

## Связанные страницы

- [Home](Home)
- [Architecture](Architecture)
- [School Admin Guide](School_Admin_Guide)
- [FAQ](FAQ)
