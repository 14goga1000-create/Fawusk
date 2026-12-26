# Fawusk alpha 0.21 — CustomAV v5, быстрый FAW 4, новый UI, Engine 1.2.0

**Главное:** FAW 4 стал ещё быстрее и стабильнее (pack **858–1081 МБ/с**, unpack **476–547 МБ/с**, чистая медиана 538), вышел **CustomAV v5** с новыми детекторами, Linux web UI переработан (отмена, модалка пароля, поиск, горячие клавиши), Engine 1.2.0 с быстрым путём zstd encode (+13%). Чистый FP 0, EICAR 100, 748/748 файлов покрыты FP-проверкой.

## FAW 4: скорость и стабильность
- Бенч 32 МиБ mixed, zstd-1: **pack 858–1081 МБ/с** (было 485–527), **unpack 476–547 МБ/с** (медиана 538, лучший 547; 2 из 3 ≥495); на шумной машине с Defender возможны 400–472. «Голый» пол create/write/close для 277 файлов ~60 мс.
- Windows-стадия: прямые `CreateFile`/`WriteFile`/`SetFileTime`/`CloseHandle` вместо `os.File`/poll на каждый файл; на других ОС — `os.File` с той же семантикой.
- Извлечение (кэш ≤64 МиБ): pre-open пул (4 воркера заранее открывают до 64 файлов в interleaved-порядке), 2 write + 2 finish (mtime+close) + 1 hash, prefetch 2 с исправленным приоритетом блоков с мелкими файлами, пуловый `ZstdDecodeAll`; все хэндлы закрываются на ошибках/отмене.
- Новый `faw4_stress_test.go`: >64 МиБ (streaming), крупный файл через блоки, 2000 файлов/20 папок, отмена посреди pack/extract, ENOSPC-хук без остатков `.fawusk-*`, конкурентная распаковка 4 горутинами, усечение томов.

## CustomAV v5 (Engine 1.2.0)
- Новые детекторы: `WSCRIPT_SHELL_EXEC` (malware 50, WScript.Shell/.Run + URL/exec), `CREDENTIAL_ACCESS_BROWSER` (45, Login Data/cookies + copy/sqlite), `POWERSHELL_DOWNLOAD_CRADLE` (55, download + IWR/certutil/WebClient + `-enc`/`iex`/FromBase64String), `SCRIPT_INJECTION_APIS` (50, VirtualAlloc/CreateRemoteThread + декодирование), `PDF_JS_OPENACTION` (review 35), `OFFICE_MACRO_EXTERNAL_CHAIN` (review 40).
- Файлы: `av_v5_script.go`, `av_v5_script2.go`, хуки в `customav_v2_analyze.go`, `customav_v2_pdf.go`, `customav_v2_office.go`, `v5_script_test.go`.
- Чистые скрипты/доки — FP score 0; EICAR 100 — PASS.

## Engine 1.2.0: скорость
- zstd `SpeedFastest`: новый быстрый путь `internal/zstd/encode_fast.go` (`lz77Fast`: одиночная hash-таблица без цепочек, inline hash/compare/insert, пропуск вставок внутри матча) + ветка в `encode.go`.
- Бенчи zstd: EncodeAllText/fastest **278,4 МБ/с** (было 220–247, ~+13%, 0 allocs), DecodeAllText 682, DecodeAllRepeat 1573, DecodeAllRandom 592; пуловый `ZstdDecodeAll` 4 МиБ mixed — 3,2 ГБ/с (parallel-16 12,1 ГБ/с); FE1 556 МБ/с encode / 1,18 ГБ/с decode.
- Честно: checksum/deflate/LZMA2/XZ/pattern в 0.21 дополнительно не оптимизировались; `-race` недоступен (нет gcc/cgo).

## Linux web UI (переработан)
- Оверлей занятости: анимированная полоса, фаза, детали операции, таймер `мм:сс`, кнопка «Отменить операцию» и `Esc`; отмена через `AbortController`; токены запусков убирают гонки устаревших ответов; фокус возвращается на инициатора, фон `inert`.
- Пароли: стилизованная модалка ввода с показом/скрытием, ошибкой и повтором (вместо `window.prompt`), кнопка «Ввести пароль» для закрытого архива, поля очищаются после операции, пароли не пишутся в `localStorage` (там только формат/уровень/recovery/тома).
- FAW 4-панель: чипы (кодек, AES-256-GCM/без пароля, восстановление, тома), поля в сетке, индикатор надёжности пароля (4 сегмента), подсказки.
- Список: поиск/фильтр с очисткой, копирование пути, `F5`, лимит рендера 400 строк с «Показать ещё», короткие имена внутри папок архива при полном пути в API.
- Файловый браузер переписан: без полной перерисовки (фильтр не теряет фокус), навигация с клавиатуры, fallback на домашнюю/родительскую папку, `dblclick` для сохранения.
- Горячие клавиши: `Ctrl+O`, `Ctrl+P`, `Ctrl+F`, `Ctrl+L`, `F5`, `Alt+↑`, `Esc` + справка в футере; сохранение настроек с индикацией; тосты с иконками/закрытием; адаптив и `prefers-reduced-motion`.
- Исправлено 10 багов (отсутствующий обработчик отмены, гонки модалок/ответов, парольные сценарии, дефолтный уровень, сетевые/JSON ошибки, проверка URL обновлений и др.). Проверка: `node --check` + **126 headless-Chrome проверок, 0 провалов**.

## Проверки
- Engine: `go vet ./...` 0, `go test -count=1 ./...` PASS, `GOOS=linux go build ./...` OK.
- Fawusk: `go vet .` 0, `go test -count=1 .` PASS (~31 с), `fawusk.verify(full, linuxBuild)` PASS; `fawusk.fpCheck` на релизном EXE: 668 файлов, raw 12 661 477 Б, zip 6 636 000 Б, **748/748 non-clean 0**, verdict `NO POSITIVE MALWARE INDICATORS` score 0, EICAR score 100 — PASS.
- Ветки: `main` и `new-engine` синхронизированы (движок); `legacy-library` — архив библиотечной ветки.

## Файлы релиза
- `Fawusk-alpha-0.21.exe` (portable Windows x64) — 9 831 424 Б
- `Fawusk-alpha-0.21-setup.exe` (NSIS) — 3 333 546 Б
- `Fawusk-alpha-0.21-linux-x64.tar.gz` — 4 121 439 Б
- `Fawusk-alpha-0.21-linux-x64-installer.run` — 4 133 905 Б
- `SHA256SUMS.txt`

## Честные ограничения
- На шумной машине с Defender распаковка FAW 4 может проседать до ~400–472 МБ/с (пол записи ~60 мс); чистые прогоны — 476–547 МБ/с.
- Веб-UI не имеет потокового прогресса от сервера (таймер + анимация); `/api/preview` пока без пароля — предпросмотр файлов из зашифрованных архивов недоступен; чипы метаданных архива строятся по расширению/AV-отчёту.
- Убранный fsync temp/томов (с 0.20) — осознанный trade-off; кэшированный путь распаковки держит ≤64 МиБ сырых блоков в памяти.
- Linux-бинарник кросс-компилирован, на реальном Linux не запускался.
