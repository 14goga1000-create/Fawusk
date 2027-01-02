> **Актуально для Fawusk 1.6 (Engine 4.5.0).** Имена файлов релиза 1.5: `Fawusk-1.6.exe`, `Fawusk-1.6-setup.exe`, `Fawusk-1.6-linux-x64.tar.gz`, `Fawusk-1.6-linux-x64-installer.run`, `Fawusk-1.6-linux-x64.rpm`, `Fawusk-cli-1.6.exe`, `Fawusk-cli-1.6-linux-x64`, `SHA256SUMS.txt` (проверяйте SHA-256 перед установкой). Для школы: не запускайте непроверенные setup из интернета; храните пароли FAW5 в менеджере паролей, не в командной строке/скриптах; для обмена используйте FAW5 v5 с recovery/volume или ZIP. CLI: `Fawusk-cli-1.6.exe` и `Fawusk-1.6.exe list|verify|unpack archive.zip --password ...` читают чужие зашифрованные ZIP (ZipCrypto/AES); RAR5/7z AES — read-only через полный `Fawusk-1.6.exe`/Web UI. Интерактивный режим `fawusk-cli>`: `help`, `pack`, `unpack`, `verify`, `cd`, `ls`, `exit`. CustomAV v8 — статическая проверка, не заменяет антивирус; отключение Defender/обхода UAC в скриптах детектируются как malware/evasion. Устаревшие упоминания v1.0 / 4.4.0 ниже — исторический контекст.
# Руководство администратора школы: развёртывание Fawusk

Это практическое руководство для системного администратора школы: как поставить Fawusk на парк ПК с Windows и на Linux-машины (Red OS / Альт / Астра) через офлайн RPM-репозиторий, как проверять целостность и обновлять, какие есть ограничения.

> **Важно, честно о статусе:** RPM-пакет `Fawusk-1.6-linux-x64.rpm` **не подписан** и **не проверялся на реальной Red OS / Альт / Астра VM и в `dnf`**. Проверена только структура RPM (заголовки, теги, cpio). Windows-установщик не подписан Authenticode. Перед массовым развёртыванием обязательно проверьте пакет на тестовой VM и держите резервные копии.

## Что разворачиваем

В релизе v1.0 восемь ассетов; для школ главные:

| Платформа | Файл | Назначение |
|---|---|---|
| Linux x64 | `Fawusk-1.6-linux-x64.rpm` | RPM-пакет для Red OS / Альт / Астра (и других RPM-дистрибутивов с `dnf`). |
| Linux x64 | `Fawusk-1.6-linux-x64.tar.gz` | Портативная распаковка без установки. |
| Linux x64 | `Fawusk-1.6-linux-x64-installer.run` | Самораспаковывающийся установщик (per-user или `--system`). |
| Windows x64 | `Fawusk-1.6-setup.exe` | NSIS-установщик для текущего пользователя (без прав администратора). |
| Windows x64 | `Fawusk-1.6.exe` | Портативный exe (GUI + CLI). |
| Обе ОС | `SHA256SUMS.txt` | Контрольные суммы SHA-256 всех бинарных ассетов релиза (7 строк на 8 файлов; сам файл сумм не входит). |
| Обе ОС | `Fawusk-cli-1.6.exe`, `Fawusk-cli-1.6-linux-x64` | Лёгкий CLI (FAW 5 + ZIP, быстрый режим). |

RPM-пакет содержит:

- `/usr/bin/fawusk` — полная программа (Linux web UI + CLI);
- `/usr/bin/fawusk-cli` — лёгкий CLI;
- `/usr/share/applications/fawusk.desktop` — ярлык в меню приложений;
- `/usr/share/icons/hicolor/256x256/apps/fawusk.png` — иконка;
- `/usr/share/doc/fawusk/README.txt` и `/usr/share/doc/fawusk/LICENSE`.

Пакет называется `fawusk`, архитектура `x86_64`, версия `beta10`. Внешних зависимостей у бинарников нет: это статические pure-Go сборки (`CGO_ENABLED=0`), Go на машинах не нужен.

## Часть 1. Linux: офлайн RPM-репозиторий (Red OS / Альт / Астра)

Команды ниже рассчитаны на дистрибутивы с RPM и `dnf` (Red OS, Альт, Астра в конфигурации с `dnf`). Если в конкретной сборке Астры используется `apt/dpkg`, штатные команды `dnf` не применяются — используйте штатный пакетный менеджер или портативный `tar.gz`.

### 1.1. Подготовка и проверка SHA-256

Скопируйте RPM и `SHA256SUMS.txt` в отдельный каталог на административной машине, например `/srv/fawusk-dist/`:

```bash
cd /srv/fawusk-dist
sha256sum Fawusk-1.6-linux-x64.rpm
grep 'Fawusk-1.6-linux-x64.rpm' SHA256SUMS.txt
```

Если в каталоге лежат все файлы релиза, можно проверить сразу все суммы:

```bash
sha256sum -c SHA256SUMS.txt
```

Сумма из `SHA256SUMS.txt` должна совпасть с выводом `sha256sum`. Помните: `SHA256SUMS.txt` не подписан GPG, поэтому он защищает от случайного повреждения и подмены на зеркале, но не заменяет доверенный канал загрузки со страницы релиза GitHub. Подробнее о GPG — в разделе 1.5.

### 1.2. Создание офлайн-репозитория

Нужен инструмент `createrepo_c`. Если он ещё не установлен, поставьте его из штатного репозитория дистрибутива или с установочного ISO:

```bash
sudo dnf install -y createrepo_c
```

Создайте каталог репозитория, положите туда RPM и постройте метаданные:

```bash
sudo mkdir -p /srv/fawusk-repo
sudo cp /srv/fawusk-dist/Fawusk-1.6-linux-x64.rpm /srv/fawusk-repo/
sudo createrepo_c /srv/fawusk-repo
```

В каталоге появится `repodata/` с метаданными. Без `repodata/` `dnf` не увидит пакет как пакет репозитория (останется только установка напрямую из файла `.rpm`).

Если нужно обновить существующий репозиторий новым RPM, снова запустите:

```bash
sudo createrepo_c --update /srv/fawusk-repo
```

### 1.3. Файл `.repo`

Создайте `/etc/yum.repos.d/fawusk-local.repo`:

```ini
[fawusk-local]
name=Fawusk local offline repository
baseurl=file:///srv/fawusk-repo
enabled=1
gpgcheck=0
repo_gpgcheck=0
```

Почему `gpgcheck=0`: текущий RPM не подписан, GPG-ключа пакета нет. Если поставить `gpgcheck=1` без подписи и импортированного ключа, `dnf` откажется устанавливать пакет. Не отключайте проверки глобально для всех репозиториев — отключение относится только к этому локальному репозиторию, доступ к которому должен быть только у администратора.

Для проверки метаданных репозитория можно использовать `repo_gpgcheck=0` (подписанного `repomd.xml` сейчас тоже нет). В будущем при подписанном RPM и репозитории настройки изменятся на `gpgcheck=1`, `repo_gpgcheck=1` и `gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-fawusk`.

### 1.4. Установка, обновление и удаление через dnf

Обновите кэш и проверьте, что пакет виден:

```bash
sudo dnf clean all
sudo dnf makecache
sudo dnf list available fawusk
```

Установка из локального репозитория:

```bash
sudo dnf install -y fawusk
```

Либо установка напрямую из файла RPM (без создания репозитория):

```bash
sudo dnf install -y ./Fawusk-1.6-linux-x64.rpm
```

Если `dnf` требует отключить GPG-проверку для неподписанного локального файла:

```bash
sudo dnf install -y --nogpgcheck ./Fawusk-1.6-linux-x64.rpm
```

Обновление: положите новый RPM в `/srv/fawusk-repo/`, пересоздайте метаданные и обновите пакет:

```bash
sudo cp /srv/fawusk-dist/Fawusk-1.6-linux-x64.rpm /srv/fawusk-repo/   # или новый файл версии
sudo createrepo_c /srv/fawusk-repo
sudo dnf clean all
sudo dnf upgrade -y fawusk
# или: sudo dnf update -y fawusk
```

Проверить установленную версию и файлы:

```bash
rpm -q fawusk
rpm -ql fawusk
fawusk --version
fawusk-cli version
```

Удаление:

```bash
sudo dnf remove -y fawusk
```

После удаления пакета файл `/etc/yum.repos.d/fawusk-local.repo` и каталог `/srv/fawusk-repo` не удаляются автоматически — уберите их вручную, если репозиторий больше не нужен. Пользовательские настройки в `~/.config/Fawusk/` и архивы пользователей удаление пакета не затрагивает.

### 1.5. Проверка GPG и SHA-256: как это должно работать

Сейчас в релизе v1.0 есть только SHA-256 (`SHA256SUMS.txt`); GPG/minisign-подпись релиза и подпись RPM заявлены в плане RC1/v1.0 и на момент v1.0 **не выполнены**. Правильная схема на будущее:

1. **SHA-256 (есть сейчас).** Администратор скачивает `SHA256SUMS.txt` с доверенной страницы релиза GitHub и сверяет хеш файла:

   ```bash
   sha256sum -c SHA256SUMS.txt
   # или точечно:
   sha256sum Fawusk-1.6-linux-x64.rpm
   ```

   На Windows:

   ```powershell
   Get-FileHash .\Fawusk-1.6-setup.exe -Algorithm SHA256
   Get-Content .\SHA256SUMS.txt
   ```

   `SHA256SUMS.txt` не подписан: если злоумышленник подменит и файл, и суммы на зеркале, проверка этого не заметит. Поэтому берём суммы с официальной страницы релиза и по возможности собираем сами из исходников.

2. **GPG для checksums (план, пока нет файла подписи).** В будущем релизный менеджер подписывает `SHA256SUMS.txt` своим GPG-ключом (например, `SHA256SUMS.txt.asc`). Администратор заранее получает отпечаток публичного ключа по независимому каналу, импортирует ключ и проверяет подпись:

   ```bash
   gpg --verify SHA256SUMS.txt.asc SHA256SUMS.txt
   sha256sum -c SHA256SUMS.txt
   ```

3. **Подпись RPM (план, пока нет).** Подписанный RPM проверяется через `rpm --checksig` и `gpgcheck=1` в `.repo`:

   ```bash
   sudo rpm --import /etc/pki/rpm-gpg/RPM-GPG-KEY-fawusk
   rpm --checksig Fawusk-1.6-linux-x64.rpm
   ```

   В `.repo` тогда указывают `gpgcheck=1`, `repo_gpgcheck=1` и `gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-fawusk`. **Не включайте `gpgcheck=1` для текущего неподписанного RPM — установка сломается.**

## Часть 2. Windows: тихая установка, обновление, удаление

Установщик `Fawusk-1.6-setup.exe` собран на NSIS 3 (Modern UI 2), работает **для текущего пользователя** (`RequestExecutionLevel user`), без запроса прав администратора. Каталог по умолчанию: `%LOCALAPPDATA%\Programs\Fawusk`.

### 2.1. Тихая установка

Стандартный ключ NSIS: **`/S`** (регистр важен). Своих дополнительных ключей в `fawusk.nsi` нет.

```powershell
# Тихая установка в каталог по умолчанию для текущего пользователя
Start-Process -FilePath .\Fawusk-1.6-setup.exe -ArgumentList '/S' -Wait

# Если нужен другой каталог: /D=... должен быть последним аргументом,
# без кавычек даже при пробелах в пути (правило NSIS)
Start-Process -FilePath .\Fawusk-1.6-setup.exe -ArgumentList '/S', '/D=C:\Apps\Fawusk' -Wait
```

В `cmd.exe`:

```bat
Fawusk-1.6-setup.exe /S
Fawusk-1.6-setup.exe /S /D=C:\Apps\Fawusk
```

Что делает установщик:

- копирует `Fawusk-1.6.exe` (реальная программа) и `Fawusk.exe` (маленький launcher-стаб для совместимости со старыми ярлыками и обновлениями);
- создаёт `Uninstall.exe`, ярлыки в меню «Пуск», запись в `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Fawusk` и `App Paths\Fawusk.exe`;
- секция `SecMain` обязательна; дополнительные секции `SecDesktop` (ярлык на рабочем столе) и `SecAssoc` (добавление Fawusk в «Открыть с помощью» для `.faw`, без смены приложения по умолчанию) можно снять в интерактивном режиме. В тихом режиме `/S` NSIS выполняет выбранные по умолчанию секции; отдельного ключа для их отключения в скрипте нет — после установки проверьте ярлыки/ассоциацию на тестовом ПК.

Установщик проверяет окна Fawusk (`FawuskMainWindow`, диалоги) и не сможет заменить занятый exe. **Перед установкой, обновлением и удалением закройте Fawusk.**

### 2.2. Тихая установка из PowerShell для парка ПК

Если нужно развернуть под конкретным пользователем (например, через вход пользователя или программный запуск от его имени):

```powershell
$setup = '\\fileserver\distr\Fawusk-1.6-setup.exe'
Start-Process -FilePath $setup -ArgumentList '/S' -Wait
$exe = Join-Path $env:LOCALAPPDATA 'Programs\Fawusk\Fawusk-1.6.exe'
if (-not (Test-Path $exe)) { throw 'Fawusk install failed' }
& $exe --version
```

Учтите: это per-user установка, а не machine-wide MSI. Для установки всем пользователям нужно запускать установщик в сеансе каждого пользователя (или использовать портативный exe/свой механизм распространения). Готовых MSI, ADMX/GPO-шаблонов и серверного установщика в v1.0 нет.

### 2.3. Обновление

- **Встроенное обновление (GUI/веб-интерфейс):** приложение проверяет GitHub Releases API, скачивает установщик в кэш, сверяет SHA-256 с `SHA256SUMS.txt`, затем закрывает Fawusk, запускает скачанный установщик с ключом **`/S`** и перезапускает `Fawusk.exe`. Полный цикл на чистой Windows VM пока не проверялся как релизный критерий — проверьте на пилоте.
- **Тихое обновление вручную:** закройте Fawusk и запустите новый установщик поверх:

```powershell
Get-Process -Name 'Fawusk*' -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Process -FilePath .\Fawusk-1.6-setup.exe -ArgumentList '/S' -Wait
& "$env:LOCALAPPDATA\Programs\Fawusk\Fawusk-1.6.exe" --version
```

Установщик кладёт новый версионированный exe и launcher `Fawusk.exe`, удаляет известные старые exe (beta7, beta7.1, beta8, beta8.1, beta9 по списку в `fawusk.nsi`), обновляет ярлыки и записи HKCU. Настройки пользователя в `%APPDATA%\Fawusk\` сохраняются.

Если в школе изолированная сеть без доступа к GitHub, встроенное обновление не сработает (оно просто не найдёт релиз); обновляйте централизованно новым `Fawusk-1.6-setup.exe` или через локальный репозиторий для Linux.

### 2.4. Тихая деинсталляция

В реестре прописан `QuietUninstallString`: `"$INSTDIR\Uninstall.exe" /S`. Команда:

```powershell
# Каталог по умолчанию
& "$env:LOCALAPPDATA\Programs\Fawusk\Uninstall.exe" /S

# Если ставили в свой /D=... — укажите тот же каталог
& 'C:\Apps\Fawusk\Uninstall.exe' /S
```

В `cmd.exe`:

```bat
"%LOCALAPPDATA%\Programs\Fawusk\Uninstall.exe" /S
```

Удаляются ярлыки, ключи HKCU (`Uninstall\Fawusk`, `App Paths\Fawusk.exe`, `Classes\Fawusk.FAW`, запись в `OpenWithProgids`), `Fawusk-1.6.exe`, `Fawusk.exe` и `Uninstall.exe`; каталог установки удаляется, если пуст. Пользовательские архивы и настройки в `%APPDATA%\Fawusk\` не удаляются. Перед удалением закройте Fawusk.

## Часть 3. Проверка после установки

### Linux

```bash
rpm -q fawusk
rpm -V fawusk
rpm -ql fawusk
fawusk --version
fawusk-cli version
fawusk --help >/dev/null && echo "CLI help OK"
```

Ожидаемо: `rpm -q` показывает `fawusk-1.5-1.x86_64` (или близкий формат версии пакета), `fawusk --version` — `Fawusk 1.6 (engine 4.5.0; linux/amd64)`, `fawusk-cli version` — версию лёгкого CLI 1.5. `fawusk --help` не требует графического окружения и не запускает веб-сервер.

Короткий смоук на временном каталоге (не обязателен, но полезен на пилоте):

```bash
tmp=$(mktemp -d)
printf 'school test\n' > "$tmp/hello.txt"
fawusk-cli pack -o "$tmp/test.faw" "$tmp/hello.txt"
fawusk-cli verify "$tmp/test.faw"
fawusk-cli unpack "$tmp/test.faw" -d "$tmp/out"
cat "$tmp/out/hello.txt"
rm -rf "$tmp"
```

### Windows

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'Programs\Fawusk'
Test-Path (Join-Path $dir 'Fawusk-1.6.exe')
Test-Path (Join-Path $dir 'Fawusk.exe')
Test-Path (Join-Path $dir 'Uninstall.exe')
& (Join-Path $dir 'Fawusk-1.6.exe') --version
Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Fawusk' |
  Select-Object DisplayName, DisplayVersion, InstallLocation, QuietUninstallString
Get-FileHash (Join-Path $dir 'Fawusk-1.6.exe') -Algorithm SHA256
```

Для проверки суммы сверьте `Get-FileHash` с `SHA256SUMS.txt` для `Fawusk-1.6.exe` (портативная версия и установленная версия — один и тот же бинарник). Запустите GUI один раз и убедитесь, что окно открывается; ярлык в меню «Пуск» присутствует.

## Часть 4. Что важно знать и какие ограничения

- **RPM не подписан и не тестировался на реальной Red OS / Альт / Астра VM.** Проверена только структура RPM. Обязателен пилот на тестовой VM вашей школы: `dnf install`, запуск `fawusk`/`fawusk-cli`, обновление, `dnf remove`.
- **Windows-установщик не подписан Authenticode**, возможны предупреждения SmartScreen. Проверяйте SHA-256 и не отключайте защиту Windows глобально.
- **GPG/minisign-подписи и подписанного RPM пока нет** — это план RC1/v1.0. Сейчас доступна только SHA-256-проверка.
- **Нет MSI/MSIX, ADMX/GPO и централизованного управления настройками.** Windows-установка только per-user; для парка используйте сценарии входа/распространения или портативный exe.
- **Нет автоматического обновления из локального RPM-репозитория.** `dnf upgrade fawusk` запускает администратор; встроенное обновление Fawusk в GUI ходит в GitHub и в изолированной сети недоступно.
- **CustomAV — не антивирус.** Он не заменяет штатный антивирус и не гарантирует отсутствие вредоносного ПО; «зелёный» вердикт — только отсутствие срабатываний по текущим правилам.
- **Пароли и данные пользователей.** Fawusk не хранит пароли архивов; забытый пароль восстановить нельзя. Настройки лежат в `%APPDATA%\Fawusk\` (Windows) и `~/.config/Fawusk/` (Linux); деинсталлятор их не удаляет.
- **Fawusk Backup** (снимки/инкрементальные копии) в v1.0 отсутствует. Для резервного копирования используйте отдельные средства; архивы Fawusk можно проверять `verify` и хранить в нескольких копиях.
- **Права и политика школы.** Убедитесь, что использование архиватора и локального веб-интерфейса на `127.0.0.1` не противоречит локальной политике безопасности; при необходимости используйте только CLI.

## Связанные страницы

- [Home](Home)
- [CLI Reference](CLI_Reference)
- [Compatibility Matrix](Compatibility_Matrix)
- [FAQ](FAQ)
