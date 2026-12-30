# Fawusk для Linux (Beta 1 / Engine 2.0.0)

Fawusk для Linux использует **то же нативное Go-ядро**, что и Windows-сборка: создание FAW 4 (Zstd/LZMA2/auto, scrypt + AES-256-GCM, recovery, тома), создание FAW 3/2/1 и ZIP, чтение FAW 1–4, ZIP, RAR 1.5–5.x, 7z (`.7z.001`), ISO 9660 (Joliet/Rock Ridge), TAR и потоков gzip/bzip2/xz/zstd, поэтапную распаковку (staging, без перезаписи), выборочную распаковку, CLI и сканер CustomAV. Движок собственный (Engine 2.0.0), без сторонних библиотек; WinRAR, 7-Zip, UnRAR и другие внешние программы не запускаются и не нужны.

Интерфейс — **локальное веб-приложение**, которое поднимает сам бинарник `fawusk` на `127.0.0.1`. GTK/Qt/Electron не требуются: бинарник чистый Go (без CGO), а UI встроен в него (`cmd/fawusk/linuxui/index.html`, `app.js`, `style.css`).

## Файлы релиза Beta 1

| Файл | Назначение |
|---|---|
| `Fawusk-beta1-linux-x64.tar.gz` | Портативная сборка: распакуйте и запустите `./fawusk`. Внутри `fawusk`, `README.txt`, `fawusk.desktop`, `fawusk.png`. |
| `Fawusk-beta1-linux-x64-installer.run` | Самораспаковывающийся установщик (POSIX `sh`, цветной вывод, RU/EN). |
| `Fawusk-beta1.exe` | Портативная сборка Windows x64. |
| `Fawusk-beta1-setup.exe` | Установщик Windows (per-user, NSIS Modern UI 2, RU/EN). |
| `SHA256SUMS.txt` | SHA-256 всех четырёх артефактов (сам файл в список не входит). |

Проверка сумм на Linux:

```sh
sha256sum -c SHA256SUMS.txt
```

## Портативный запуск

```sh
tar -xzf Fawusk-beta1-linux-x64.tar.gz
cd Fawusk-beta1-linux-x64
./fawusk --version            # Fawusk beta 1 (engine 2.0.0; linux/amd64)
./fawusk                      # локальный веб-интерфейс, браузер откроется сам
./fawusk --no-browser         # только напечатать URL с токеном
./fawusk --port 8765 ~/Downloads/archive.rar
./fawusk --help
```

CLI из Windows-сборки работает на Linux без изменений (тот же бинарник):

```sh
./fawusk pack --codec auto --recovery 3 --volume-mb 64 -o backup/docs.faw ~/docs
./fawusk list backup/docs.faw
./fawusk verify backup/docs.faw
./fawusk unpack -d restored backup/docs.faw
./fawusk --scan-customav archive.faw --report report.json
./fawusk --scan-customav archive.faw --report report.fawsec --report-encrypted   # FAWUSK_REPORT_PASSWORD
./fawusk --decrypt-report report.fawsec --report plain.json
```

Подробности по командам, кодам выхода и паролю — в `docs/CLI.md`.

## Установщик

```sh
chmod +x Fawusk-beta1-linux-x64-installer.run
./Fawusk-beta1-linux-x64-installer.run                 # per-user установка
./Fawusk-beta1-linux-x64-installer.run --yes           # без вопросов
sudo ./Fawusk-beta1-linux-x64-installer.run --system   # для всех (/opt/fawusk)
./Fawusk-beta1-linux-x64-installer.run --prefix ~/apps/fawusk
./Fawusk-beta1-linux-x64-installer.run --uninstall
```

Установка по умолчанию (per-user):

- программа: `~/.local/opt/fawusk/fawusk` (плюс `README.txt`, `uninstall.sh`);
- команда: симлинк `~/.local/bin/fawusk` (добавьте `~/.local/bin` в `PATH`, если его там нет);
- пункт меню: `~/.local/share/applications/fawusk.desktop`;
- ярлык на рабочем столе: `~/Desktop/Fawusk.desktop`, если каталог рабочего стола существует (`xdg-user-dir DESKTOP`, иначе `~/Desktop`);
- значок: `~/.local/share/icons/hicolor/256x256/apps/fawusk.png`.

`--system` ставит в `/opt/fawusk`, `/usr/local/bin/fawusk`, `/usr/share/applications/fawusk.desktop` и `/usr/share/icons/hicolor/256x256/apps/fawusk.png`. Удаление — `~/.local/opt/fawusk/uninstall.sh` (или `/opt/fawusk/uninstall.sh`): удаляются программа, симлинк, пункт меню, необязательный ярлык и значок. Пользовательские архивы и настройки (`~/.config/Fawusk/settings.json`, `update-state.json`) не трогаются.

## Локальный веб-интерфейс

- Сервер слушает **только `127.0.0.1`** на случайном свободном порту (переопределяется `--port`).
- Каждый вызов API требует случайный токен запуска (`X-Fawusk-Token`), который передаётся в URL как `?t=…`. Без токена — 403. Страница отдаётся с ограничивающим CSP; сторонних CDN, шрифтов и сетевых запросов вне `127.0.0.1` нет.
- Что умеет Beta 1: открыть файл/папку/архив через встроенный обозреватель путей; список файлов и записей архива (сортировка, навигация по вложенным папкам); вердикт CustomAV, покрытие и полный отчёт (срабатывания, состояния файлов, скачивание JSON); упаковать текущую папку/файл или выбранное в **FAW 4** (кодек auto/zstd/lzma2, пароль, recovery 0–5 %, размер тома) либо в FAW 3/2/1 или ZIP с уровнями Fast/Good/Maximum; чекбокс «Skip CustomAV scan when creating this archive» снят по умолчанию и требует подтверждения риска; распаковать всё или только выбранные записи в новый каталог; предпросмотр разрешённых медиа/текста/PDF в браузере (во временном каталоге, после проверки безопасного предпросмотра; исполняемые типы и опасные сигнатуры отклоняются); переключение RU/EN; настройки CPU/памяти/языка; проверку обновлений; выход из приложения.
- **Прогресс и отмена:** во время open/pack/unpack WEB UI опрашивает `GET /api/progress` (интерфейс — около 450 мс), показывает полосу прогресса, процент, фазу, скорость/ETA (если есть), поддерживает отмену операции (`AbortController`) и не даёт устаревшим ответам прогресса перезаписать новый запуск.
- **Доступность и клавиатура:** ARIA-роли (включая `progressbar` у полосы занятости), подписи/aria-label, модальные окна с фокусом, видимый контраст, горячие клавиши (в подсказках: Ctrl+O — открыть, Ctrl+P — упаковать, F5 — обновить, Esc — закрыть модальное окно).
- Баннер Beta 1 на странице — информационный (рассказывает, что вошло в Beta 1, и закрывается).
- Правила безопасности зеркалят Windows: архив, результат CustomAV которого не разрешён (блок/тест/неполное сканирование), нельзя распаковать или показать без явного согласия; назначение — всегда новый каталог; файлы никогда не исполняются; байты предпросмотра отдаются браузеру только после проверки архива и записи.

## Сборка

Из корня репозитория (Windows или Linux, Go 1.25+):

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/fawusk .
python3 installer/build_linux.py          # Linux-бинарник (если нужно) + tar.gz + .run установщик
```

`installer/build_linux.py` умеет упаковывать готовый бинарник (`--binary PATH`); `build.sh` делает Windows-кросс-сборку, Linux-артефакты и `SHA256SUMS.txt` (нужны Go и Python 3). Имена артефактов в Beta 1: `Fawusk-beta1.exe`, `Fawusk-beta1-setup.exe`, `Fawusk-beta1-linux-x64.tar.gz`, `Fawusk-beta1-linux-x64-installer.run`.

## Проверка на Linux

### Автотесты и self-test

```sh
# из корня репозитория (Linux x64)
cd engine && go vet ./... && go test -count=1 -timeout=300s ./... && cd ..
go vet ./...
go test -count=1 -timeout=300s ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o fawusk .
bash scripts/linux_selftest.sh ./fawusk
```

`scripts/linux_selftest.sh` — реальный CLI-прогон на Linux: `--version` и `--help`; упаковка `--level 1 --codec auto` с паролем (scrypt), recovery 2 %, томами по 1 MiB; `list` с верным паролем и отказ при неверном; `verify`; `unpack` с побайтовым сравнением файлов и проверкой сохранённой символической ссылки. Ожидаемый вывод: `PASS linux selftest: CLI roundtrip with password, recovery, volumes and symlink`.

CI (`.github/workflows/build.yml`): джоба `core-tests` на `ubuntu-latest` и `windows-latest` выполняет `go vet`/`go test` для `engine` и корня, нативную сборку и `scripts/linux_selftest.sh` на Ubuntu; отдельная `race-advisory` (`continue-on-error: true`) гоняет `go test -race`; `release-artifacts` на Windows собирает Windows- и Linux-артефакты. (!) В текущем workflow имена артефактов/upload-artifact ещё содержат `alpha` — это несостыковка сборки, которую нужно поправить при выпуске Beta 1 (см. `docs/QA_CHECKLIST.md`, раздел 8).

### Что проверено, а что нет (честно)

- CI `core-tests` на реальном Ubuntu-раннере проходит `scripts/linux_selftest.sh` (CLI-раундтрип с паролем/scrypt, recovery, томами и symlink). Локально на Windows Linux-бинарник кросс-компилируется (`CGO_ENABLED=0`), а `go test ./...` (включая `uisrv_test.go` — HTTP-хендлеры, токен, pack/unpack, выборка, предпросмотр, блокировка EICAR, настройки) проходит на Windows-хосте.
- Headless-прогоны веб-интерфейса в alpha 0.21–0.27 давали 126/126, 24/24, 17/17, 277 и 15/15 проверок (разные наборы), но их harness не входит в репозиторий; `node --check cmd/fawusk/linuxui/app.js` и Go-тесты UI-сервера в репозитории есть.
- **Ручной прогон на реальном дистрибутиве** (Firefox и Chromium, установщик без флагов, `--system`/`--uninstall`, разные локали/пути, `xdg-open`) в рамках документированных проверок **не завершён** и остаётся открытым пунктом `docs/QA_CHECKLIST.md`. Если установщик ведёт себя странно — используйте портативный `tar.gz` и сообщите о проблеме.
- Бинарники и установщики **не подписаны**; SHA-256 защищает от случайного повреждения при скачивании с доверенного HTTPS-канала, но `SHA256SUMS.txt` не подписан.

## См. также

`docs/CLI.md`, `docs/USER_GUIDE.md`, `docs/ARCHIVE_FORMATS.md`, `docs/FAQ.md`, `docs/UPGRADING.md`, `docs/QA_CHECKLIST.md`.
