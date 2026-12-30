# Fawusk — QA-чеклист Beta 1 (Engine 2.0.0)

Чеклист для ручной и автоматической проверки сборок **Beta 1 (Engine 2.0.0)**. Отмечайте только реально выполненные пункты; для каждого прогона фиксируйте ОС, версию Go, команду/шаг, результат и SHA-256 проверенного артефакта. Пароли и личные архивы в отчёты не прикладывать.

Обозначения: `[ ]` — не проверено, `[x]` — пройдено, `[!]` — найдено отклонение (описать). Состояние на момент обновления документа: **Beta 1 (Engine 2.0.0) в сборке** (версии/брендинг обновлены в рабочем дереве), релизные артефакты `Fawusk-beta1*` по этому чеклисту ещё не проверялись; числа-ориентиры ниже — из **alpha 0.26/0.27 (Engine 1.6.x)**, это baseline, а не результат Beta 1.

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

Ожидание: `go vet` без вывода; все пакеты `ok` (`fawusk`, `internal/faw4`, `internal/l10n`, `security`, пакеты `engine` и `engine/av`). Ориентир alpha 0.25–0.27: root ~17–26 с (`fawusk`), `internal/faw4` ~13–18 с; на общей машине возможны колебания.

- [ ] `go vet ./...` (engine) — exit 0.
- [ ] `go test -count=1 -timeout=300s ./...` (engine) — PASS.
- [ ] `go vet ./...` (корень) — exit 0.
- [ ] `go test -count=1 -timeout=300s ./...` (корень) — PASS.
- [ ] Linux-сборка без CGO: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o /tmp/fawusk-linux .` (в PowerShell: `$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; go build -trimpath -o dist/fawusk-linux .` с последующим сбросом переменных) — OK.
- [ ] `gofmt -l .` (корень и `engine`) — пусто (кроме сгенерированных файлов, если есть).

**Известная среда:** Windows Defender на общей машине может ложно ругаться на EICAR внутри temp-каталогов тестов (`TestFPHardeningRepoArchiveClear`, `TestUIServerThreatBlocked`: «file contains a virus»). Это environmental-эффект, а не провал продукта: зафиксируйте вывод, при необходимости запустите в чистой ВМ или с точечным исключением только тестового temp-каталога (не отключайте Defender глобально) и пометьте в отчёте. В alpha 0.25–0.27 полный `go test` на рабочей машине проходил; для Beta 1 проверить заново.

### 1.2. Гонки (advisory, Linux/gcc)

```sh
cd engine && go test -race -count=1 -timeout=600s ./...
cd .. && go test -race -count=1 -timeout=600s -run 'TestWebWorkProgressSnapshot|TestUIServer|TestUIPack|TestFAW4' .
```

На Windows `-race` требует gcc (cgo); если его нет — запускать в Linux/CI. В CI `race-advisory` пока `continue-on-error: true`, то есть **не блокирует** PR; в Beta 1 это остаётся открытым пунктом (сделать обязательным или разобрать все предупреждения).

- [ ] Engine `-race` PASS (Linux).
- [ ] Fawusk core `-race` PASS (Linux).
- [ ] Решение по `continue-on-error` для race зафиксировано (на Beta 1 — advisory; см. раздел 8).

### 1.3. Синтаксис вспомогательных файлов

```sh
node --check cmd/fawusk/linuxui/app.js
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
powershell -ExecutionPolicy Bypass -File .\scripts\windows_gui_smoke.ps1 -Exe (Resolve-Path .\dist\Fawusk-beta1.exe).Path
```

Ожидание: `PASS windows GUI smoke: main window, settings open/Esc/WM_CLOSE, graceful exit` (скрипт открывает настройки через WM_COMMAND 1014, закрывает их по Esc/IDCANCEL и по WM_CLOSE, затем закрывает главное окно и проверяет код возврата 0 и отсутствие оставшегося процесса). В CI шаг помечен `continue-on-error: true`; для Beta 1 он остаётся advisory (нужен интерактивный рабочий стол Windows runner).

- [ ] Smoke PASS на Windows 11 x64.
- [ ] Smoke PASS в CI (или зафиксировано, почему advisory).

## 2. Fuzz-проверки

Для Beta 1: минимум короткие прогоны всех целей; длинные (часы) кампании хотя бы по FAW 4 и AV остаются открытым пунктом после Beta 1 (см. раздел 8). Команды из корня `Fawusk` (корневые цели) и из `Fawusk/engine` (цели engine; `engine` — отдельный Go-модуль).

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

Baseline: alpha 0.25 (8 с × 5 парсеров, без падений): LZMA2 588 491, LZMA1 214 976, XZ 237 177, FuzzDecodeBlock 623 231, FuzzScanAVInput 225 773 execs; FAW 4 native (20 с): Catalogue ~1,8 млн, Password 153 203, ReadArchive 40 338; 0 находок. Alpha 0.26: 6 native FAW 4 fuzz-целей ~4,4 млн execs, 0 падений; alpha 0.27: короткий fuzz 10 с × 5 (LZMA2 427 987, LZMA1 342 371, FuzzNewReader 152 516, FuzzDecodeBlock 340 303, ScanAVInput 229 163), 0 падений. Числа Beta 1 / Engine 2.0.0 записать в `docs/TESTING.md` после прогонов.

- [ ] Все корневые fuzz-цели: 0 падений за ≥20 с.
- [ ] Все FAW 4 fuzz-цели: 0 падений за ≥20 с.
- [ ] Все engine fuzz-цели: 0 падений за ≥20 с.
- [ ] После Beta 1: длинный прогон (≥1 ч) FAW 4 + AV + LZMA2/XZ на Linux и Windows.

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
.\Fawusk-beta1.exe pack --skip-scan -o .\eicar-test.faw .\eicar.txt
# 2) Отчёт сканера (JSON)
.\Fawusk-beta1.exe --scan-customav .\eicar-test.faw --report .\eicar-report.json
# 3) Обычная распаковка должна быть запрещена (код 1)
.\Fawusk-beta1.exe unpack -d .\eicar-out .\eicar-test.faw
# 4) С --yes после риск-сканирования — разрешена (на свой риск, только в изолированной ВМ/каталоге)
.\Fawusk-beta1.exe unpack --yes -d .\eicar-out .\eicar-test.faw
# 5) Шифрованный отчёт: пароль только через env/stdin
$env:FAWUSK_REPORT_PASSWORD = 'report-pass-123'
try { .\Fawusk-beta1.exe --scan-customav .\eicar-test.faw --report-encrypted --report .\eicar-report.fawsec } finally { Remove-Item Env:FAWUSK_REPORT_PASSWORD }
.\Fawusk-beta1.exe --decrypt-report .\eicar-report.fawsec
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
   .\Fawusk-beta1.exe pack --skip-scan --format zip -o .\fpcheck.zip .\dist\Fawusk-beta1.exe .\README.md .\docs .\engine
   ```
3. Прогоните сканер:
   ```powershell
   .\Fawusk-beta1.exe --scan-customav .\fpcheck.zip --report .\fpcheck-report.json
   ```
4. В отчёте проверьте: verdict `NO POSITIVE MALWARE INDICATORS` (clean), score 0, все файлы покрыты (non-clean 0), EICAR-тест — 100.

Baseline: alpha 0.25 — 726 файлов, raw 14 335 208 Б, zip 8 096 748 Б, 806/806 non-clean 0, score 0, EICAR 100; alpha 0.27 — 737 файлов, raw 14 759 427 Б, zip 8 393 691 Б, 817/817 non-clean 0, score 0, EICAR 100. Для Beta 1 / Engine 2.0.0 зафиксировать новые числа; рост числа файлов ожидаем.

- [ ] FP-check `Fawusk-beta1.exe` выполнен, 0 находок на чистом наборе, EICAR 100.
- [ ] Отдельно проверено, что Defender не ругается на релизный exe (если ругается — имя детекции и разбор).

## 4. Windows GUI: ручной smoke

Запускать на Windows 10/11 x64 с чистым профилем (или `FAWUSK_CONFIG_DIR` = временный каталог, чтобы не портить настройки). Для каждого пункта фиксируйте результат.

### 4.1. Запуск и окно

- [ ] `dist\Fawusk-beta1.exe` запускается без ошибок; заголовок содержит `Fawusk beta 1`.
- [ ] Повторный запуск с тем же путём/без пути не создаёт лишних процессов-сирот; каждый путь — в отдельном окне (проверить два разных пути).
- [ ] Открытие файла через «Открыть с помощью»/перетаскивание/аргумент командной строки (путь к папке или `.faw`) работает.
- [ ] Окно масштабируется, элементы не наезжают (проверить 100 % и 150 % DPI), закрытие главного окна завершает процесс.
- [ ] Справка/«О программе» показывает правильную версию (`beta 1` / Engine 2.0.0), без старых `alpha 0.26/0.27`.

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
- [ ] Разбор версий обновлений (юнит-тесты `update_beta_test.go` + ручная проверка на подменённых ответах): `beta1` и `beta 1` распознаются как `Beta 1` и новее любой `alpha`; `beta 2` новее `beta 1`; `alpha 0.27` не новее `beta 1`; тег `beta1` без `-main` проходит фильтр канала `new-engine`; тег с `-main` игнорируется.
- [ ] После установки новой версии поверх старой настройки/архивы не затронуты (проверить на одноразовой учётке/ВМ).

### 4.7. Установщик/удаление Windows (на одноразовом профиле/ВМ)

- [ ] `Fawusk-beta1-setup.exe`: установка per-user без UAC, в `%LOCALAPPDATA%\Programs\Fawusk`; ярлыки в «Пуск» (и рабочий стол при выборе); пункт «Открыть с помощью» для `.faw` (если выбран).
- [ ] Запуск установленных exe/ярлыка работает; версия в «О программе» beta 1; `Uninstall.exe`/«Удалить Fawusk» удаляет программу и ярлыки, не трогая `%APPDATA%\Fawusk` и пользовательские архивы.
- [ ] Повторная установка поверх (upgrade) не ломает установку; установка при открытом Fawusk просит закрыть окна/не оставляет битых файлов.
- [ ] `setup.exe` и portable exe не подписаны (SmartScreen предупреждает) — зафиксировать поведение и текст для пользователя.

## 5. Linux: веб-интерфейс и реальный дистрибутив

### 5.1. CLI self-test (повторяет CI)

```sh
# Linux x64, из корня репозитория; BIN — собранный linux-бинарник
bash scripts/linux_selftest.sh ./fawusk
```

Ожидание: `PASS linux selftest: CLI roundtrip with password, recovery, volumes and symlink`. Тест проверяет roundtrip с паролем (scrypt), recovery 2 %, томами 1 МиБ и сохранением symlink. В CI этот шаг выполняется на реальном Ubuntu-раннере.

- [ ] `linux_selftest.sh` PASS на Linux-бинарнике Beta 1 (в CI на Ubuntu-раннере и/или вручную на Linux).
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

Автоматические headless-прогоны в alpha 0.21–0.27 давали разные наборы (126/126, 24/24, 17/17, 277, 15/15 проверок по версиям), но их harness не входит в репозиторий; для Beta 1 нужно перепроверить в реальном браузере (Firefox и Chromium) на реальном Linux-дистрибутиве (Ubuntu/Debian/Fedora/Arch в ВМ). Минимум:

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

- [ ] `Fawusk-beta1-linux-x64.tar.gz`: распаковка, `./fawusk --version`, `./fawusk --help`, запуск web UI, наличие `README.txt`, `fawusk.desktop`, `fawusk.png`.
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

Ожидаемые артефакты Beta 1 в `dist/`:

- [ ] `Fawusk-beta1.exe` (GUI-subsystem, Windows x64, без подписи; VersionInfo `1.0.0.0`, ProductVersion `beta 1`).
- [ ] `Fawusk-beta1-setup.exe` (NSIS per-user установщик; `VERSION "1.0.0"`, `VERSION_FULL "beta 1"`).
- [ ] `Fawusk-beta1-linux-x64.tar.gz` (top-level каталог `Fawusk-beta1-linux-x64` с бинарником/README/desktop/png).
- [ ] `Fawusk-beta1-linux-x64-installer.run` (self-extracting, `chmod +x`, payload tar.gz, `VERSION_FULL = 'beta 1'`).
- [ ] `dist/SHA256SUMS.txt` (LF, формат `hash  filename`, только актуальные артефакты, без старых версий и без самого себя).
- [ ] Обложка/баннер Beta 1 созданы и приложены к релизу (на момент обновления в `docs/covers/` последняя — `RELEASE_COVER_ALPHA027.png`; имя файла Beta 1 определить релизным планом).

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
- [ ] `fawusk --version`/`Fawusk-beta1.exe --version` печатает `Fawusk beta 1 (engine 2.0.0; <os>/amd64)`; ресурс версии exe/setup — `1.0.0.0` / `1.0.0` (ProductVersion `beta 1`).
- [ ] Размеры артефактов разумны и записаны в `docs/TESTING.md`/release notes; exe/setup не подписаны (ожидаемо).
- [ ] `tar -tzf ...linux-x64.tar.gz` содержит ожидаемые файлы и исполняемые биты; `installer.run --help` работает на Linux.
- [ ] Source-архив (`git archive HEAD`, без `dist/`, `.git`, `dialogue.txt`, временных файлов) проверен сканером/содержит только трекнутые файлы.
- [ ] Cover Beta 1: PNG существует, загружен в релиз, URL `raw.githubusercontent.com/.../<тег>/docs/covers/<имя файла>` отдаёт 200 и картинка вставлена в тело релиза как `<img>` (не просто ссылка).
- [ ] Тело релиза/`RELEASE_RU.md`/`README.md`/`CHANGELOG.md`/`docs/BETA1.md`/`docs/TESTING.md`/`docs/FAW4.md` синхронизированы с Beta 1 / Engine 2.0.0 (на момент обновления этого чеклиста часть корневых и engine-доков ещё про alpha 0.27 / Engine 1.6.1 — см. раздел 8; они обновляются отдельно).

## 7. CI (`.github/workflows/build.yml`)

Что уже настроено:

- `core-tests` (matrix `ubuntu-latest`, `windows-latest`): `go vet`/`go test` для `engine` и корня, `go build`, `scripts/linux_selftest.sh` на Ubuntu, `scripts/windows_gui_smoke.ps1` на Windows (advisory, `continue-on-error: true`).
- `race-advisory` (`ubuntu-latest`, `continue-on-error: true`): `go test -race` для `engine` и core-тестов Fawusk.
- `release-artifacts` (`windows-latest`): установка NSIS 3, `build.ps1 -NsisDir`, кросс-сборка Linux-артефактов, вывод артефактов/сумм, upload-artifact (`Fawusk-alpha-windows-linux-x64`): exe, setup, tar.gz, installer.run, SHA256SUMS, README/LICENSE/доки и т. д.

- [ ] CI зелёный на push/PR для Beta 1 (все обязательные джобы).
- [ ] `core-tests` реально выполнили Linux selftest на Ubuntu и GUI smoke на Windows (посмотреть логи; если smoke упал — разобрать, даже при `continue-on-error`).
- [ ] `race-advisory`: просмотреть вывод; предупреждения заведены в задачи или исправлены (в Beta 1 джоба всё ещё advisory).
- [ ] `release-artifacts`: артефакты скачаны из CI и проверены по SHA256SUMS; версия/имена соответствуют Beta 1 (см. несостыковку с `alpha`-масками в разделе 8).
- [ ] CI не публикует релиз автоматически; публикация и загрузка обложки — отдельный ручной шаг.
- [ ] Проверить, что GitHub Actions не печатают пароли/токены и не требуют секретов для core-тестов.

## 8. Известные пробелы и несостыковки на момент Beta 1

Это не «сделано», а список того, что нужно закрыть/уточнить после Beta 1 (часть отражена в `docs/BETA1.md` и `docs/WHAT_IS_NEW_BETA1.md`):

- [ ] **Версии/доки:** на момент обновления этого чеклиста `README.md`, `CHANGELOG.md`, `docs/TESTING.md`, `docs/BETA1.md`, `docs/FAW4.md`, `docs/CUSTOMAV.md`, `docs/PERFORMANCE.md`, `engine/README.md`, `RELEASE_RU.md` ещё содержали alpha 0.27 / alpha 0.24 / Engine 1.6.1 / 1.4.0; синхронизировать их с Beta 1 / Engine 2.0.0 (документы `docs/USER_GUIDE.md`, `CLI.md`, `SECURITY.md`, `PERF.md`, `LINUX.md`, `ARCHIVE_FORMATS.md`, `SETTINGS.md` и новые `UPGRADING.md`/`FAQ.md`/`WHAT_IS_NEW_BETA1.md` уже обновлены).
- [ ] **CI-имена артефактов:** `.github/workflows/build.yml` в `release-artifacts` всё ещё использует маски `dist/Fawusk-alpha-*.exe`, `dist/Fawusk-alpha-*-linux-x64.tar.gz`, `dist/Fawusk-alpha-*-linux-x64-installer.run` и имя артефакта `Fawusk-alpha-windows-linux-x64` — при сборке Beta 1 upload не найдёт `Fawusk-beta1-*`; обновить workflow (вне зоны документации).
- [ ] **Внешний криптоаудит** FAW 4 v1/recovery не проводился (scrypt, GCM/nonce/AAD, recovery, zeroization); нужен отчёт или явное решение о сроке.
- [ ] **Подпись кода/SmartScreen:** политика для Windows-релизов не финализирована; бинарники и `SHA256SUMS.txt` не подписаны.
- [ ] **Fuzz/soak:** длительные кампании (часы) и Linux-прогоны; текущие 8–20 с и разовый soak alpha 0.26 — дымовые; свежих прогонов Beta 1 / Engine 2.0.0 в документации нет.
- [ ] **`-race`:** сделать блокирующим в CI (или разобрать и зафиксировать); Windows GUI smoke — тоже.
- [ ] **Реальный Linux:** ручной прогон веб-интерфейса в реальном браузере на реальном дистрибутиве (CI на Ubuntu проверяет CLI self-test, но не браузер/установщик), установщик `--system`, uninstall, разные локали/пути.
- [ ] **Windows GUI:** полный ручной smoke по разделу 4 на чистой ВМ (включая установщик/удаление и обновление поверх); автоматический `windows_gui_smoke.ps1` проверяет только запуск, открытие/Esc/WM_CLOSE настроек и корректный выход.
- [ ] **Cover/релиз Beta 1:** обложка, SHA256SUMS и артефакты `Fawusk-beta1*` ещё не собраны/не проверены; `docs/covers` заканчивается на `ALPHA027`.
- [ ] **PERF:** числа Beta 1 / Engine 2.0.0 не переизмерялись; в `docs/PERF.md` стоят значения alpha 0.26/0.27 (Engine 1.6.x) с явной пометкой; LZMA2/XZ-числа — ещё alpha 0.18.
- [ ] **CLI `--yes`:** текст `--help` («never overrides ... partially scanned») расходится с кодом, который разрешает `--yes` при `integrityOK && scan_scope=all_entries` даже при неполном покрытии; уточнить поведение или справку и добавить тест (в Beta 1 не исправлено).
- [ ] **CustomAV review:** в GUI жёлтые предупреждения требуют подтверждения; в CLI `permitted()` пропускает review без `--yes`; проверить, что это осознанное решение, и синхронизировать справку/`docs/CUSTOMAV.md`.
- [ ] **`docs/CUSTOMAV.md`:** сверить разделы про CLI/consent/обходимые режимы с текущим кодом (`pack --skip-scan`, `unpack --yes`, `permitted()`/review в CLI) — документ исторически описывает более строгую CLI-политику; шапка всё ещё «alpha 0.24».
- [ ] **Лимиты/доки:** в `docs/PERFORMANCE.md` и старых разделах README встречаются устаревшие числа/подписи (память по умолчанию 512 vs 1024 в коде; CPU Auto «до 4» vs все логические ядра; старые лимиты; формат `faw4-zstd`/`faw4-lzma2` только для API/UI); привести к коду.
- [ ] **Зависимости/сборка:** `build.ps1` суммирует всё, что лежит в `dist` — проверять чистый `dist` (иначе в SHA256SUMS попадут старые версии); зафиксировать это в инструкции релиза/скрипте.
- [ ] **Тестовый harness:** headless-проверки web UI (126/24/17/277/15) не лежат в репозитории — сохранить скрипт или описать ручной прогон в `docs/TESTING.md`.

## 9. Отчёт о проверке

Приложить: дату/время, ОС и версию Go, SHA-256 проверенных exe/архивов, команды и итоги (`go vet`/`go test`/fuzz execs/FP-check числа), пройденные пункты чеклиста, все `[!]` с шагами воспроизведения и логами без паролей/личных данных. Результаты Beta 1 внести в `docs/TESTING.md` после завершения прогонов.
