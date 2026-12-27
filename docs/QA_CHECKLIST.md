# Fawusk — QA-чеклист перед Beta 1 (alpha 0.26 / pre-Beta 2)

Чеклист для ручной и автоматической проверки сборок alpha 0.26 (Engine 1.6.0). Отмечайте только реально выполненные пункты; для каждого прогона фиксируйте ОС, версию Go, команду/шаг, результат и SHA-256 проверенного артефакта. Пароли и личные архивы в отчёты не прикладывать.

Обозначения: `[ ]` — не проверено, `[x]` — пройдено, `[!]` — найдено отклонение (описать). Состояние на момент написания документа: **alpha 0.26 в работе**, релизные артефакты 0.26 и обложка `RELEASE_COVER_ALPHA026.png` ещё не собраны/не загружены; результаты ниже для alpha 0.25 — это baseline, а не результат 0.26.

## 1. Быстрые автоматические проверки

Требования: Go 1.25+ (проверено на Go 1.27.5), Windows 10/11 x64 или Linux x64; Python 3 — для Linux-артефактов/сумм; Node.js — для проверки синтаксиса JS; NSIS 3 — для setup.exe.

### 1.1. Ядро и корень

```powershell
# из Fawusk/ (Windows PowerShell)
cd engine
go vet ./...
go test -count=1 -timeout=300s ./...
go build ./...
cd ..
go vet ./...
go test -count=1 -timeout=300s ./...
```

```sh
# Linux/macOS-shell
cd engine && go vet ./... && go test -count=1 -timeout=300s ./... && go build ./...
cd .. && go vet ./... && go test -count=1 -timeout=300s ./...
```

Ожидание: `go vet` без вывода; все пакеты `ok` (`fawusk`, `internal/faw4`, `internal/l10n`, `security`, пакеты `engine` и `engine/av`). Ориентир alpha 0.25: root ~25 с, `internal/faw4` ~18 с; на общей машине возможны колебания.

- [ ] `go vet ./...` (engine) — exit 0.
- [ ] `go test -count=1 -timeout=300s ./...` (engine) — PASS.
- [ ] `go vet ./...` (корень) — exit 0.
- [ ] `go test -count=1 -timeout=300s ./...` (корень) — PASS.
- [ ] Linux-сборка без CGO: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o /tmp/fawusk-linux .` (в PowerShell: `$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; go build -trimpath -o dist/fawusk-linux .` с последующим сбросом переменных) — OK.
- [ ] `gofmt -l .` (корень и `engine`) — пусто (кроме сгенерированных файлов, если есть).

**Известная среда:** Windows Defender на общей машине может ложно ругаться на EICAR внутри temp-каталогов тестов (`TestFPHardeningRepoArchiveClear`, `TestUIServerThreatBlocked`: «file contains a virus»). Это environmental-эффект, а не провал продукта: зафиксируйте вывод, при необходимости запустите в чистой ВМ или с точечным исключением только тестового temp-каталога (не отключайте Defender глобально) и пометьте в отчёте. Для alpha 0.25 полный `go test` проходил без этого; на 0.26 проверить заново.

### 1.2. Гонки (advisory, Linux/gcc)

```sh
cd engine && go test -race -count=1 -timeout=600s ./...
cd .. && go test -race -count=1 -timeout=600s -run 'TestWebWorkProgressSnapshot|TestUIServer|TestUIPack|TestFAW4' .
```

На Windows `-race` требует gcc (cgo); если его нет — запускать в Linux/CI. В CI `race-advisory` пока `continue-on-error: true`, то есть **не блокирует** PR; до Beta 1 желательно сделать обязательным или хотя бы разобрать все предупреждения.

- [ ] Engine `-race` PASS (Linux).
- [ ] Fawusk core `-race` PASS (Linux).
- [ ] Решение по `continue-on-error` для race зафиксировано в `docs/BETA1.md`.

### 1.3. Синтаксис вспомогательных файлов

```sh
node --check linuxui/app.js
python -m py_compile installer/build_linux.py installer/update_sums.py
bash -n scripts/linux_selftest.sh
sh -n build.sh
```

```powershell
# проверка синтаксиса PowerShell-скриптов (AST)
$null = [System.Management.Automation.Language.Parser]::ParseFile((Resolve-Path scripts\windows_gui_smoke.ps1), [ref]$null, [ref]$errs)
```

- [ ] `node --check` — OK.
- [ ] `py_compile` — OK.
- [ ] `bash -n` / `sh -n` — OK.
- [ ] PowerShell smoke-скрипт парсится без ошибок.

### 1.4. Windows GUI smoke (автоматический, advisory)

Скрипт `scripts/windows_gui_smoke.ps1` запускает собранный exe с временным стартовым путём, ждёт главное окно и окно настроек, открывает/закрывает настройки, завершает приложение и проверяет код возврата 0 и отсутствие оставшегося процесса.

```powershell
# из Fawusk/, собранный exe
powershell -ExecutionPolicy Bypass -File .\scripts\windows_gui_smoke.ps1 -Exe (Resolve-Path .\dist\Fawusk-alpha-0.26.exe).Path
```

Ожидание: `PASS windows GUI smoke: main window, settings dialog open/close, graceful exit`. В CI шаг помечен `continue-on-error: true`; до Beta 1 нужно сделать его обязательным или объяснить, почему оставлен advisory (нужен интерактивный рабочий стол Windows runner).

- [ ] Smoke PASS на Windows 11 x64.
- [ ] Smoke PASS в CI (или зафиксировано, почему advisory).

## 2. Fuzz-проверки

Перед релизом: минимум короткие прогоны всех целей; перед Beta 1 — длинные (часы) хотя бы по FAW 4 и AV. Команды из корня `Fawusk` (корневые цели) и из `Fawusk/engine` (цели engine; `engine` — отдельный Go-модуль).

```sh
# Корневые цели (из Fawusk/)
go test -run '^$' -fuzz '^FuzzZIPCatalogue$' -fuzztime=20s -fuzzminimizetime=1s .
go test -run '^$' -fuzz '^FuzzCustomAVBytes$' -fuzztime=20s -fuzzminimizetime=1s .
go test -run '^$' -fuzz '^FuzzSafeName$' -fuzztime=20s -fuzzminimizetime=1s .
go test -run '^$' -fuzz '^FuzzIndexed' -fuzztime=20s -fuzzminimizetime=1s .
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4Catalogue$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4Password$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4ReadArchive$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4RecoveryRecord$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4NamesPaths$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/faw4 -run '^$' -fuzz '^FuzzFAW4KDFParams$' -fuzztime=20s -fuzzminimizetime=1s
```

```sh
# Цели engine (из Fawusk/engine/)
go test -run '^$' -fuzz '^FuzzDecodeBlock$' -fuzztime=20s -fuzzminimizetime=1s .
go test ./av -run '^$' -fuzz '^FuzzScanAVInput$' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/lzma -run '^$' -fuzz '^FuzzLZMA' -fuzztime=20s -fuzzminimizetime=1s
go test ./internal/xz -run '^$' -fuzz '^FuzzXZ' -fuzztime=20s -fuzzminimizetime=1s
```

> Точные имена целей в `engine/internal/lzma` и `engine/internal/xz` смотрите через `go test -list '^Fuzz' ./internal/lzma ./internal/xz`; в отчётах alpha 0.25 использовались LZMA2/LZMA1 и XZ.

**Советы по `-fuzzminimizetime=1s`:**
- По умолчанию Go тратит до 60 с на минимизацию каждого нового падения; при дымовом прогоне `-fuzztime=8s..20s` это выглядит как зависание. `-fuzzminimizetime=1s` ограничивает минимизацию; для поиска бага этого достаточно, а для аккуратного PoC потом можно прогнать без ограничения/с большим временем.
- Не уменьшайте `-fuzztime` до нуля: seed-corpus прогон без fuzz не заменяет fuzzing. Для долгих кампаний запускайте по одной цели и сохраняйте `GOCACHE`/`GOCACHEPROG`, чтобы корпус накапливался.
- При падении Go создаёт вход в `testdata/fuzz/<FuzzName>/` (в каталоге пакета) и/или в кэше; **не удаляйте** первый упавший вход, пока баг не исправлен и регрессия не добавлена в обычные тесты. Обычный `go test` затем автоматически прогоняет seed-корпус из `testdata/fuzz`.
- `-race` с fuzz одновременно не запускайте; fuzz на Windows работает, но медленнее.

Baseline alpha 0.25 (8 с × 5 парсеров, без падений): LZMA2 588 491, LZMA1 214 976, XZ 237 177, FuzzDecodeBlock 623 231, FuzzScanAVInput 225 773 execs; FAW 4 native (20 с): Catalogue ~1,8 млн, Password 153 203, ReadArchive 40 338; 0 находок. На alpha 0.26 числа перепроверить и записать в `docs/TESTING.md`.

- [ ] Все корневые fuzz-цели: 0 падений за ≥20 с.
- [ ] Все FAW 4 fuzz-цели: 0 падений за ≥20 с.
- [ ] Все engine fuzz-цели: 0 падений за ≥20 с.
- [ ] Перед Beta 1: длинный прогон (≥1 ч) FAW 4 + AV + LZMA2/XZ на Linux и Windows.

## 3. CustomAV: FP и EICAR

### 3.1. Автотесты

```powershell
# из Fawusk/
go test -count=1 -run 'TestFPHardening' -v .
cd engine
go test -count=1 -run 'TestBuiltinEICARAndClear|TestV6|TestFPFixesRegression' ./av -v
cd ..
```

```sh
# опциональный FP-аудит по локальному корпусу (System32 + GOROOT/src + репозиторий, до 450 файлов)
cd engine
FAW_FP_AUDIT=1 go test ./av -count=1 -run 'TestFPAuditLocalCorpus' -v
```

Ожидание: `TestFPHardening*` и AV-тесты PASS; EICAR детектируется со score 100 и verdict не «clean»; `TestFPAuditLocalCorpus` печатает `files=... files_with_findings=0` на эталонном корпусе. На другой машине состав System32/Go может отличаться — если появились findings, сохраните имена файлов/правила (это потенциальный FP, который нужно разобрать, а не «подкрутить» тест).

- [ ] `TestFPHardening*` PASS.
- [ ] AV EICAR/clear PASS (`GOOS`-независимо).
- [ ] `FAW_FP_AUDIT=1` прогон выполнен; результат и отличия от baseline (450 файлов, 0 findings) записаны.

### 3.2. Ручная проверка EICAR и отчёта

EICAR — безвредная тестовая строка; не вставляйте её в публичные issue и не храните в репозитории. Создайте файл во временном каталоге (например, скачав стандартный EICAR-файл с доверенного источника или создав его тестовым скриптом) и не запускайте его.

```powershell
# 1) Упаковать EICAR-файл без сканирования (иначе упаковка будет заблокирована)
.\Fawusk.exe pack --skip-scan -o .\eicar-test.faw .\eicar.txt
# 2) Отчёт сканера (JSON)
.\Fawusk.exe --scan-customav .\eicar-test.faw --report .\eicar-report.json
# 3) Обычная распаковка должна быть запрещена (код 1)
.\Fawusk.exe unpack -d .\eicar-out .\eicar-test.faw
# 4) С --yes после риск-сканирования — разрешена (на свой риск, только в изолированной ВМ/каталоге)
.\Fawusk.exe unpack --yes -d .\eicar-out .\eicar-test.faw
# 5) Шифрованный отчёт: пароль только через env/stdin
$env:FAWUSK_REPORT_PASSWORD = 'report-pass-123'
try { .\Fawusk.exe --scan-customav .\eicar-test.faw --report-encrypted --report .\eicar-report.fawsec } finally { Remove-Item Env:FAWUSK_REPORT_PASSWORD }
.\Fawusk.exe --decrypt-report .\eicar-report.fawsec
```

- [ ] Обычная распаковка EICAR-архива отклонена, staging/выходной каталог не опубликован.
- [ ] `--yes` работает только после риск-сканирования и не срабатывает на повреждённом архиве/неверной SHA-256.
- [ ] JSON-отчёт содержит вердикт, score 100, правило EICAR, покрытие; `--report-encrypted` создаёт `FAWSEC1`, неверный пароль отклоняется, верный расшифровывает.
- [ ] `pack` с EICAR без `--skip-scan` падает и не оставляет архив.
- [ ] `pack --skip-scan` создаёт архив (осознанный обход) — проверить, что предупреждение о риске есть в GUI/README.

### 3.3. FP-check релизного exe (эквивалент `fawusk.fpCheck`)

В отчётах используется внешний помощник `fawusk.fpCheck` (не входит в репозиторий). Воспроизводимо вручную:

1. Соберите релизный exe.
2. Упакуйте проверяемый набор (exe + исходники/документацию релиза, без `dist/.git`, без секретов) в ZIP или FAW без сжатия/с `--skip-scan`:
   ```powershell
   .\Fawusk.exe pack --skip-scan --format zip -o .\fpcheck.zip .\dist\Fawusk-alpha-0.26.exe .\README.md .\docs .\engine
   ```
3. Прогоните сканер:
   ```powershell
   .\Fawusk.exe --scan-customav .\fpcheck.zip --report .\fpcheck-report.json
   ```
4. В отчёте проверьте: verdict `NO POSITIVE MALWARE INDICATORS` (clean), score 0, все файлы покрыты (non-clean 0), EICAR-тест — 100.

Baseline alpha 0.25: 726 файлов, raw 14 335 208 Б, zip 8 096 748 Б, 806/806 non-clean 0, score 0, EICAR 100. Для alpha 0.26 зафиксировать новые числа; рост числа файлов ожидаем.

- [ ] FP-check alpha 0.26 выполнен, 0 находок на чистом наборе, EICAR 100.
- [ ] Отдельно проверено, что Defender не ругается на релизный exe (если ругается — имя детекции и разбор).

## 4. Windows GUI: ручной smoke

Запускать на Windows 10/11 x64 с чистым профилем (или `FAWUSK_CONFIG_DIR` = временный каталог, чтобы не портить настройки). Для каждого пункта фиксируйте результат.

### 4.1. Запуск и окно

- [ ] `dist\Fawusk-alpha-0.26.exe` запускается без ошибок; заголовок содержит `Fawusk alpha 0.26`.
- [ ] Повторный запуск с тем же путём/без пути не создаёт лишних процессов-сирот; каждый путь — в отдельном окне (проверить два разных пути).
- [ ] Открытие файла через «Открыть с помощью»/перетаскивание/аргумент командной строки (путь к папке или `.faw`) работает.
- [ ] Окно масштабируется, элементы не наезжают (проверить 100 % и 150 % DPI), закрытие главного окна завершает процесс.
- [ ] Справка/«О программе» показывает правильную версию (alpha 0.26), без «alpha 0.25».

### 4.2. Открытие архива и просмотр

- [ ] Открыть незашифрованный FAW 4, FAW 3/2/1, ZIP — список отображается, сортировка по имени/размеру/дате переключается.
- [ ] Открыть зашифрованный FAW 4: появляется диалог пароля; неверный пароль → понятная ошибка и возможность повторить; отмена → архив не открыт, приложение не падает; верный пароль → список и содержимое доступны.
- [ ] Кириллица/Unicode/пробелы в именах файлов и пароле (UTF-8) отображаются и работают.
- [ ] Двойной клик по папке входит внутрь; «вверх»/хлебные крошки возвращают; двойной клик по разрешённому файлу (txt/png/pdf) открывает предпросмотр во временном каталоге; после закрытия/выхода temp-каталог `Fawusk-view-*` удалён.
- [ ] Файлы exe/скрипт/lnk/архив не открываются предпросмотром (или блокируются с сообщением).
- [ ] Открыть архив с симлинком/ссылкой наружу: ссылка наружу отклонена/не создана; на Windows symlink-запись не приводит к созданию файла/ссылке вне каталога.

### 4.3. Упаковка FAW 4

- [ ] FAW 4 без пароля (auto/zstd/lzma2; уровни 1/6/9): архив создаётся, `verify` (CLI) проходит, распаковка совпадает по SHA-256 с исходниками.
- [ ] FAW 4 с паролем (обычный и Unicode): после упаковки повторное открытие требует пароль; неверный пароль отклоняется; `settings.json`/`update-state.json`/лог не содержат пароль.
- [ ] FAW 4 с recovery 1 % и 5 %: размер больше, чем без recovery; `fawusk repair`/`verify` проходят; повреждение байта в данных (на копии!) чинится recovery; повреждение без recovery не чинится.
- [ ] FAW 4 с томами (например, 1 МиБ на файле >1 МиБ): создаются `.faw.001`, `.faw.002`, …; базового `.faw` нет; открытие/распаковка по базовому имени и по `.001` работают; отсутствие/порча одного тома даёт понятную ошибку.
- [ ] Комбинация: пароль + recovery + тома — создаётся, открывается, проверяется, распаковывается.
- [ ] Окно параметров FAW 4: отмена не создаёт архив; пустой пароль = без шифрования; значения вне диапазонов (recovery >5, volume <0) не принимаются/зажимаются; подсказки про пароль/recovery понятны.
- [ ] Существующий файл/архив не перезаписывается (выбрать существующее имя выхода → ошибка/запрос другого имени; проверить, что исходный файл не изменён).
- [ ] FAW 3/2/1 и ZIP: упаковка/распаковка работают; параметры FAW 4 (пароль/recovery/тома) не применяются/недоступны для них.
- [ ] Отмена упаковки/распаковки в процессе: приложение возвращается в рабочее состояние, временные файлы не публикуются, процесс не зависает.

### 4.4. CustomAV в GUI

- [ ] Чистый архив: зелёный отчёт, упаковка/распаковка/предпросмотр разрешены.
- [ ] Архив с EICAR (создан `--skip-scan`): при открытии красный отчёт/блокировка; распаковка по умолчанию запрещена; кнопка «Всё равно» появляется только там, где разрешена, и по умолчанию фокус/выбор — «Нет».
- [ ] Согласие «Всё равно» привязано к архиву: после закрытия/повторного открытия или для другого архива запрос появляется снова; согласие не сохраняется в настройках.
- [ ] Упаковка EICAR без галочки «Skip CustomAV» отменяется; при включении галочки показывается подтверждение риска (по умолчанию «Нет»/отмена), только после подтверждения архив создаётся.
- [ ] «Сохранить отчёт»: JSON валиден; шифрованный отчёт (`FAWSEC1`) создаётся с паролем-подтверждением, неверный пароль при расшифровке отклоняется; забытый пароль отчёта не восстанавливается (предупреждение показано).
- [ ] Отчёт не содержит пароль архива; длинные имена/пути в отчёте не ломают UI.

### 4.5. Настройки

- [ ] Открыть настройки: вкладки «Основные» и «Проверить на наличие обновлений» переключаются; окно закрывается крестиком и кнопками, без зависания.
- [ ] CPU: Auto (все ядра), 1, 2, 4; память: 256/512/1024/2048 МиБ (по умолчанию 1024, Auto). «Сохранить» → значения в `%APPDATA%\Fawusk\settings.json` (или `FAWUSK_CONFIG_DIR`), после перезапуска применились.
- [ ] «Отмена»/закрытие без сохранения не меняет файл; «По умолчанию» сбрасывает CPU/память, язык сохраняется.
- [ ] Смена языка RU↔EN: строки главного окна/настроек/диалогов меняются; имена файлов не переводятся; незавершённые изменения не теряются.
- [ ] Во время упаковки/распаковки настройки недоступны/заблокированы; после завершения снова доступны.
- [ ] Битый `settings.json` (невалидный JSON / >4096 байт / symlink) → предупреждение и сброс на значения по умолчанию, приложение стартует.

### 4.6. Обновления

- [ ] При наличии сети стартовая проверка не мешает работе; при найденной новой версии показывается диалог «Обновить»/«Позже».
- [ ] «Позже» создаёт/обновляет `update-state.json` (версия + время); повторный запуск в течение 72 ч не показывает этот же релиз; при появлении более новой версии — показывает снова (проверить подменой версии в state-файле/эмуляцией, если возможно).
- [ ] «Обновить» открывает страницу релиза в браузере; приложение не скачивает и не запускает установщик само.
- [ ] Вкладка «Проверить на наличие обновлений»: показывает текущую версию, ручная проверка работает; при отключённой сети/ошибке GitHub показывает понятную ошибку без падения; во время проверки UI не висит.
- [ ] После установки новой версии поверх старой настройки/архивы не затронуты (проверить на одноразовой учётке/ВМ).

### 4.7. Установщик/удаление Windows (на одноразовом профиле/ВМ)

- [ ] `Fawusk-alpha-0.26-setup.exe`: установка per-user без UAC, в `%LOCALAPPDATA%\Programs\Fawusk`; ярлыки в «Пуск» (и рабочий стол при выборе); пункт «Открыть с помощью» для `.faw` (если выбран).
- [ ] Запуск установленных exe/ярлыка работает; версия в «О программе» alpha 0.26; `Uninstall.exe`/«Удалить Fawusk» удаляет программу и ярлыки, не трогая `%APPDATA%\Fawusk` и пользовательские архивы.
- [ ] Повторная установка поверх (upgrade) не ломает установку; установка при открытом Fawusk просит закрыть окна/не оставляет битых файлов.
- [ ] `setup.exe` и portable exe не подписаны (SmartScreen предупреждает) — зафиксировать поведение и текст для пользователя.

## 5. Linux: веб-интерфейс и реальный дистрибутив

### 5.1. CLI self-test (повторяет CI)

```sh
# Linux x64, из корня репозитория; BIN — собранный linux-бинарник
bash scripts/linux_selftest.sh ./fawusk
```

Ожидание: `PASS linux selftest: CLI roundtrip with password, recovery, volumes and symlink`. Тест проверяет roundtrip с паролем (scrypt), recovery 2 %, томами 1 МиБ и сохранением symlink. В CI этот шаг выполняется на реальном Ubuntu-раннере.

- [ ] `linux_selftest.sh` PASS на Linux-бинарнике alpha 0.26.
- [ ] Проверено, что бинарник собран с `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`.

### 5.2. Веб-интерфейс: запуск, токен, API

```sh
./fawusk --no-browser --port 18765
# в другом терминале: без токена — 403
curl -i http://localhost:18765/api/settings
# с токеном из напечатанного URL (?t=...)
curl -s -H "X-Fawusk-Token: <TOKEN>" http://localhost:18765/api/settings
```

- [ ] Сервер слушает только `127.0.0.1` (проверить `ss -ltnp`/`netstat`), порт из `--port` или случайный.
- [ ] Запрос к `/api/*` без токена/с неверным токеном → 403; с верным `X-Fawusk-Token` → 200 JSON.
- [ ] Статические файлы (`/`, `/app.js`, `/style.css`) отдаются с CSP/`nosniff`/`X-Frame-Options: DENY`/`no-referrer`/`no-store`; сторонних CDN/шрифтов/скриптов нет.
- [ ] Тело JSON >1 МиБ отклоняется; неизвестное поле в JSON отклоняется; `GET`/`POST` не по методу — ошибка без падения.
- [ ] `--no-browser` не открывает браузер; без флага браузер открывается; `--port` с занятым портом даёт понятную ошибку; `Ctrl+C`/SIGTERM завершает сервер.

### 5.3. Реальный браузер (ручной/headless)

Автоматические headless-прогоны в alpha 0.21–0.25 давали 126/126, 24/24, 17/17 проверок, но их harness не входит в репозиторий; для alpha 0.26 нужно перепроверить в реальном браузере (Firefox и Chromium) на реальном Linux-дистрибутиве (Ubuntu/Debian/Fedora/Arch в ВМ). Минимум:

- [ ] Страница загружается по URL с токеном; при неверном/отсутствующем токене API-ошибки показываются понятно, без белого экрана.
- [ ] Навигация по папкам, поиск, сортировка, выбор файлов/папок, хлебные крошки работают.
- [ ] Открытие архива: список, зашифрованный архив (диалог пароля, неверный/верный пароль, показать/скрыть пароль), отмена.
- [ ] Упаковка FAW 4: форматы (faw4 auto/zstd/lzma2, faw3/2/1, zip), уровень, пароль, recovery, тома; прогресс-бар/ETA/фаза через `/api/progress` (клик/опрос ~450 мс), отмена операции, защита от устаревших обновлений прогресса.
- [ ] «Skip CustomAV scan» по умолчанию выключен; при включении — подтверждение риска; упаковка EICAR без обхода блокируется.
- [ ] Распаковка всего/выбранного, назначение, прогресс, ошибка «каталог существует», запрет пути наружу.
- [ ] Предпросмотр: разрешённые типы открываются, запрещённые — нет; временный `fawusk-view-*` удаляется.
- [ ] Настройки: язык RU/EN, CPU (Auto/1/2/4), память (256–2048), сохранение в `~/.config/Fawusk/settings.json`, проверка обновлений, snooze, «Обновить» открывает релиз, выход из приложения.
- [ ] Мобильная/узкая ширина окна: элементы не перекрываются, модальные окна закрываются, фокус/клавиатура (Tab/Escape/Ctrl+O и т. п.) работают.
- [ ] Нет ошибок в консоли браузера и в терминале сервера (кроме ожидаемых 403/401).

### 5.4. Установщик и portable на реальном Linux

- [ ] `Fawusk-alpha-0.26-linux-x64.tar.gz`: распаковка, `./fawusk --version`, `./fawusk --help`, запуск web UI, наличие `README.txt`, `fawusk.desktop`, `fawusk.png`.
- [ ] `installer.run` без флагов: установка в `~/.local/opt/fawusk`, симлинк `~/.local/bin/fawusk`, ярлык меню/иконка; запуск из меню/команды `fawusk`; `uninstall.sh` удаляет установленные файлы, не трогая `~/.config/Fawusk` и архивы пользователя.
- [ ] `installer.run --prefix /tmp/fawusk-test --yes`: установка в указанный префикс, `--no-color`, `--help`.
- [ ] `sudo ./installer.run --system --yes` (в одноразовой ВМ): `/opt/fawusk`, `/usr/local/bin/fawusk`, системный ярлык; удаление через `--uninstall`/`uninstall.sh`.
- [ ] `sha256sum -c SHA256SUMS.txt` для linux-артефактов проходит.
- [ ] Проверка на дистрибутиве с путями/локалью, отличными от Ubuntu (например, Fedora/Arch): запуск, `xdg-open`, пароль с Unicode, симлинки, права файлов.

## 6. Проверка релизных артефактов и обложки

### 6.1. Сборка

```powershell
# Windows: чистый dist (важно: update_sums.py включает ВСЕ подходящие файлы из dist!)
Remove-Item -Recurse -Force .\dist -ErrorAction SilentlyContinue
.\build.ps1          # нужен NSIS 3 (NSIS_DIR), соберёт exe, setup.exe и SHA256SUMS.txt для того, что есть в dist
```

```sh
# Linux/macOS-подобная оболочка с Go и Python: собирает exe, Linux tar.gz/installer.run и суммы
python3 installer/build_linux.py
python3 installer/update_sums.py dist
# либо полностью: ./build.sh (Windows exe + Linux артефакты + суммы)
```

Ожидаемые артефакты alpha 0.26 в `dist/`:

- [ ] `Fawusk-alpha-0.26.exe` (GUI-subsystem, Windows x64, без подписи).
- [ ] `Fawusk-alpha-0.26-setup.exe` (NSIS per-user установщик, версия ресурса 0.26).
- [ ] `Fawusk-alpha-0.26-linux-x64.tar.gz` (top-level каталог с бинарником/README/desktop/png).
- [ ] `Fawusk-alpha-0.26-linux-x64-installer.run` (self-extracting, `chmod +x`, payload tar.gz).
- [ ] `dist/SHA256SUMS.txt` (LF, формат `hash  filename`, только актуальные артефакты, без старых версий и без самого себя).
- [ ] `docs/covers/RELEASE_COVER_ALPHA026.png` создана/загружена (на момент написания в `docs/covers` есть только до `ALPHA025`).

### 6.2. Суммы и содержимое

```powershell
# Windows: проверить каждую строку SHA256SUMS.txt
$bad = 0
Get-Content .\dist\SHA256SUMS.txt | ForEach-Object {
  if ($_ -match '^([0-9a-f]{64})  (.+)$') {
    $h = (Get-FileHash (Join-Path .\dist $Matches[2]) -Algorithm SHA256).Hash.ToLower()
    if ($h -ne $Matches[1]) { Write-Host "BAD $($Matches[2])"; $bad++ }
  }
}
"bad=$bad"
```

```sh
# Linux: из каталога с артефактами и SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt
sha256sum SHA256SUMS.txt   # отдельно записать/сверить в release notes
```

- [ ] `SHA256SUMS.txt` содержит 4 актуальных артефакта, все строки совпадают; старые версии не попали.
- [ ] `fawusk --version`/`Fawusk.exe --version` печатает `Fawusk alpha 0.26 (engine 1.6.0; <os>/amd64)`; ресурс версии exe/setup — 0.26.
- [ ] Размеры артефактов разумны и записаны в `docs/TESTING.md`/release notes; exe/setup не подписаны (ожидаемо).
- [ ] `tar -tzf ...linux-x64.tar.gz` содержит ожидаемые файлы и исполняемые биты; `installer.run --help` работает на Linux.
- [ ] Source-архив (`git archive HEAD`, без `dist/`, `.git`, `dialogue.txt`, временных файлов) проверен сканером/содержит только трекнутые файлы.
- [ ] Cover alpha 0.26: PNG существует, загружен в релиз, URL `raw.githubusercontent.com/.../alpha.26/docs/covers/RELEASE_COVER_ALPHA026.png` (или актуальный тег) отдаёт 200 и картинка вставлена в тело релиза как `<img>` (не просто ссылка).
- [ ] Тело релиза/`RELEASE_RU.md`/`README.md`/`CHANGELOG.md`/`docs/BETA1.md`/`docs/FAW4.md` синхронизированы с alpha 0.26 / Engine 1.6.0 (сейчас часть из них ещё про 0.25 / 1.5.0 — см. раздел 8).

## 7. CI (`.github/workflows/build.yml`)

Что уже настроено:

- `core-tests` (matrix `ubuntu-latest`, `windows-latest`): `go vet`/`go test` для `engine` и корня, `go build`, `scripts/linux_selftest.sh` на Ubuntu, `scripts/windows_gui_smoke.ps1` на Windows (advisory, `continue-on-error: true`).
- `race-advisory` (`ubuntu-latest`, `continue-on-error: true`): `go test -race` для `engine` и core-тестов Fawusk.
- `release-artifacts` (`windows-latest`): установка NSIS 3, `build.ps1 -NsisDir`, кросс-сборка Linux-артефактов, вывод артефактов/сумм, upload-artifact (`Fawusk-alpha-windows-linux-x64`): exe, setup, tar.gz, installer.run, SHA256SUMS, README/LICENSE/доки и т. д.

- [ ] CI зелёный на push/PR для alpha 0.26 (все обязательные джобы).
- [ ] `core-tests` реально выполнили Linux selftest на Ubuntu и GUI smoke на Windows (посмотреть логи; если smoke упал — разобрать, даже при `continue-on-error`).
- [ ] `race-advisory`: просмотреть вывод; предупреждения заведены в задачи/Beta 1 blocker или исправлены.
- [ ] `release-artifacts`: артефакты скачаны из CI и проверены по SHA256SUMS; версия/имена соответствуют alpha 0.26.
- [ ] CI не публикует релиз автоматически; публикация и загрузка обложки — отдельный ручной шаг.
- [ ] Проверить, что GitHub Actions не печатают пароли/токены и не требуют секретов для core-тестов.

## 8. Известные пробелы и несостыковки перед Beta 1

Это не «сделано», а список того, что нужно закрыть/уточнить (часть уже отражена в `docs/BETA1.md`):

- [ ] **Версии/доки:** `README.md` (верх и старые разделы), `CHANGELOG.md`, `docs/TESTING.md`, `docs/BETA1.md`, `engine/README.md`, `RELEASE_RU.md`, UI-баннер — синхронизировать с alpha 0.26 / Engine 1.6.0 / pre-Beta 2 (на момент написания `docs/FAW4.md` и UI-баннер уже обновлены до 0.26, но в README/CHANGELOG/engine/README ещё встречаются 0.25/1.5.0, а также устаревшие абзацы про PBKDF2 по умолчанию, «no telemetry/network/update client» в README:161, default 512 МиБ в README:121/298 и т. п.).
- [ ] **Внешний криптоаудит** FAW 4 v1/recovery не проводился (scrypt, GCM/nonce/AAD, recovery, zeroization); нужен отчёт или явное решение о сроке.
- [ ] **Подпись кода/SmartScreen:** политика для Windows-релизов не финализирована; бинарники и `SHA256SUMS.txt` не подписаны.
- [ ] **Fuzz/soak:** длительные кампании (часы) и Linux-прогоны; текущие 8–20 с — дымовые.
- [ ] **`-race`:** сделать блокирующим в CI (или разобрать и зафиксировать); Windows GUI smoke — тоже.
- [ ] **Реальный Linux:** ручной прогон веб-интерфейса в реальном браузере на реальном дистрибутиве (не только Ubuntu CI CLI), установщик `--system`, uninstall, разные локали/пути.
- [ ] **Windows GUI:** полный ручной smoke по разделу 4 на чистой ВМ (включая установщик/удаление и обновление поверх).
- [ ] **Cover/релиз 0.26:** PNG-обложка, SHA256SUMS и артефакты для alpha 0.26 ещё не собраны/не проверены; `docs/covers` заканчивается на ALPHA025.
- [ ] **CLI `--yes`:** текст `--help` («never overrides ... partially scanned») расходится с кодом, который разрешает `--yes` при `integrityOK && scan_scope=all_entries` даже при неполном покрытии; уточнить поведение или справку и добавить тест.
- [ ] **CustomAV review:** в GUI жёлтые предупреждения требуют подтверждения; в CLI `permitted()` пропускает review без `--yes`; проверить, что это осознанное решение, и синхронизировать справку/`docs/CUSTOMAV.md`.
- [ ] **`docs/CUSTOMAV.md`:** сверить разделы про CLI/consent/обходимые режимы с текущим кодом (`pack --skip-scan`, `unpack --yes`, `permitted()`/review в CLI) — документ исторически описывает более строгую CLI-политику.
- [ ] **Лимиты/доки:** в `docs/` и README встречаются устаревшие числа (память по умолчанию 512 vs 1024 в коде; CPU Auto «до 4» vs все логические ядра; старые лимиты; формат `faw4-zstd`/`faw4-lzma2` только для API/UI); привести к коду.
- [ ] **Зависимости/сборка:** `build.ps1` суммирует всё, что лежит в `dist` — проверять чистый `dist` (иначе в SHA256SUMS попадут старые версии); зафиксировать это в инструкции релиза/скрипте.
- [ ] **Тестовый harness:** headless-проверки web UI (126/24/17) не лежат в репозитории — сохранить скрипт или описать ручной прогон в `docs/TESTING.md`.

## 9. Отчёт о проверке

Приложить: дату/время, ОС и версию Go, SHA-256 проверенных exe/архивов, команды и итоги (`go vet`/`go test`/fuzz execs/FP-check числа), пройденные пункты чеклиста, все `[!]` с шагами воспроизведения и логами без паролей/личных данных. Результаты alpha 0.26 внести в `docs/TESTING.md` после завершения прогонов.
