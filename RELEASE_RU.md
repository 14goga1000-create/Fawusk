# Fawusk alpha 0.24 — подготовка Beta 1 и анонс: Beta 1 уже близко

**Beta 1 уже близко — нам нужно ещё немного времени.** В 0.24 закрыты главные блокеры беты: FAW 4 v1 заморожен, memory-hard scrypt, fsync/локи, CLI, большое расширение CustomAV v6, функционал движка и чистка архитектуры. Осталось немного: полировка, длинные fuzz/soak-прогоны, реальные Linux-прогоны и финальные доки. Подробно — `docs/BETA1.md`.

## FAW 4 v1: крипто, durability, надёжность
- **Memory-hard KDF scrypt (RFC 7914)** — своя реализация (Salsa20/8, BlockMix, ROMix/SMix; inner/outer PBKDF2-HMAC-SHA256). По умолчанию для новых архивов: `N=32768, r=8, p=1` → 32 МиБ, **~70 мс** (PBKDF2 600k ~75 мс). Заголовок: байты 48–51 = KDF id/параметры (`0` legacy PBKDF2 для старых архивов, `1` явный PBKDF2, `2` scrypt); жёсткие границы из недоверенного заголовка (logN 10..20, r 1..32, p 1..8, память ≤128 МиБ, работа N·p≤2²⁰), KDF id/параметры входят в AAD GCM; ключ/буферы очищаются. **Старые архивы (0.20–0.23) читаются без изменений**; 3 официальных RFC-вектора + compat/malformed тесты PASS.
- **Durability:** fsync временного архива и каждого тома **по умолчанию** перед публикацией (ошибки Sync/Close/publish → откат, temps удаляются); `NoSync:true` — opt-out для бенчей (задокументировано). Цена: pack 32 МиБ — 36,2 мс без sync (~926 МБ/с) против 60,2 мс с default fsync.
- **Межпроцессный lock ремонта + очистка:** `<archive>.fawusk-repair.lock` (Windows `LockFileEx`, Unix `flock`, ожидание до 2 с → «Архив уже восстанавливается другим процессом»), работает для наборов томов; при pack/walk чистятся stale `.fawusk-unpack-*`/`.fawusk-*.tmp` старше 24 ч (свежие активные операции не трогаются).
- **FAW 4 v1 заморожен:** `docs/FAW4.md` — спецификация, KDF ids/лимиты, fsync/NoSync, lock/cleanup, compatibility promise (будущие версии читают v1; несовместимые изменения → version 5).

## CLI на Windows и Linux
- `fawusk pack [--level 1|6|9] [--codec auto|zstd|lzma2] [--password|env FAWUSK_PASSWORD] [--recovery 0..5] [--volume-mb N] [--format faw4|faw3|faw2|faw1|zip] [--skip-scan] [-o archive.faw] <inputs...>`
- `fawusk unpack [-d dest] [--selected a,b] [--password|env] [--yes] <archive>`; `list [--password] <archive>` (`d/-/l режим размер имя`, симлинки `-> target`); `verify [--password] <archive>`; `repair [--password] <archive>` (FAW 4); `--help`, `--version`; коды выхода 0/1/2.
- Windows-консоль: `AttachConsole(ATTACH_PARENT_PROCESS)`/`AllocConsole`, перенаправленный stdout/stderr сохраняется; в `cmd.exe` код возврата надёжнее через PowerShell/пайп (GUI-подсистема). `cli.go`, `cli_windows.go`, `cli_linux.go`, `cli_test.go`; старые флаги `--no-browser/--port/--scan-customav/--decrypt-report` работают.

## CustomAV v6 — большое расширение (+15 детекторов)
- **Scripts:** `POWERSHELL_ETW_BYPASS` (50), `SCRIPT_HTA_DOWNLOAD_EXEC` (50), `STEALER_WEBHOOK_EXFIL` (50), `SCRIPT_LOLBIN_CHAIN` (45), `SCRIPT_PERSISTENCE_CHAIN` (45).
- **PE:** `PE_PROCESS_INJECTION_CHAIN` (55: OpenProcess+VirtualAllocEx+WriteProcessMemory+CreateRemoteThread), `PE_ANTI_DEBUG_CHAIN` (35, все 3 маркера), `PE_PERSISTENCE_CHAIN` (40), `PE_WIPER_CHAIN` (55), `PE_STEALER_CHAIN` (50), `PE_DOTNET_OBFUSCATOR` (30: ConfuserEx/Reactor/Dotfuscator), `PE_DLL_SIDELOAD_CHAIN` (40).
- **ELF/Office:** `ELF_REVERSE_SHELL_CHAIN` (55), `ELF_DOWNLOAD_EXEC_CHAIN` (40), `OFFICE_URL_AUTOEXEC_CHAIN` (40).
- **FP-аудит на 450 чистых локальных файлах** (System32 150 .exe/.dll, Go src 150, repo 150): было 172 файла с 314 findings → после точечных фиксов (TLS callbacks >0, signed-подавление high-entropy/suspicious imports, benign API исключены, anti-debug все 3, v6 PE только unsigned, HIGH_RISK_TEXT пропускает .md/.go) — **0 findings**. Тесты `v6_*` + `v6_fp_regression_test.go`, опциональный `fp_audit_test.go` (`FAW_FP_AUDIT=1`).

## Engine 1.4.0, UI, архитектура и CI
- **Новый функционал движка (`engine/facade`):** `Inspect(ctx, path)` / `InspectWithOptions{MaxEntries, MaxTotalBytes}` → `InspectReport{format, size, files, dirs, total_size, limits}` (`ErrInspectLimit`, `ErrNotRegularFile`); `Verify(ctx, path)` / `VerifyWithOptions` → `VerifyReport{entries, total_size, verified, limits}` (`ErrNotArchiveContainer`) — проверка целостности без распаковки. Файлы `facade/inspect_*.go`, тесты, docs в `engine/README.md`.
- **E2 scope:** `timex.Time=time.Time` и `sys` алиасы (`*os.File`, `os.FileInfo`, `os.FileMode`) — публичный ABI; полный zero-stdlib без смены ABI невозможен, швы `timex/sys/iox/contextx/fmtx` остаются документированными, `pathx` чистый (`E13_DESIGN.md`/`STDLIB_V1.md`).
- **Web UI:** баннер «Beta 1 уже близко — нам нужно ещё немного времени» (RU/EN, «Подробнее» с модалкой «Готово/В работе», закрытие запоминается в localStorage, пароли не хранятся); **17/17 headless-проверок**. Остальной UI-прогресс из 0.23 сохранён.
- **Чистка архитектуры:** FAW 4 → `fawusk/internal/faw4` (API/хуки, bridge в корне), локализация → `internal/l10n`; обложки → `docs/covers/`, черновики релизов → `docs/releases/`; добавлен `ARCHITECTURE.md`; профильные README/доки обновлены.
- **CI:** `.github/workflows/build.yml` переписан — matrix Ubuntu/Windows: `engine` vet+test, Fawusk vet+test, сборка; добавлена **race-джоба (advisory)** на Ubuntu (движок `-race` + core Fawusk); артефакты с актуальными путями/доками.

## Проверки и файлы релиза
- Engine: `go vet ./...` 0, `go test -count=1 -timeout=300s ./...` PASS, `GOOS=linux go build ./...` OK.
- Fawusk: `go vet ./...` 0, `go test -count=1 -timeout=300s ./...` PASS (`fawusk` 14.0 с, `internal/faw4` 8.7 с, `internal/l10n`, `security/fawsecurity`); Linux build OK; `fawusk.fpCheck` на релизном EXE: 724 файла, raw 14 191 271 Б, zip 7 970 114 Б, **804/804 non-clean 0**, score 0, EICAR 100 — PASS.
- `Fawusk-alpha-0.24.exe` 9 764 864 Б (0.24.0.0), `Fawusk-alpha-0.24-setup.exe` 3 330 458 Б, `Fawusk-alpha-0.24-linux-x64.tar.gz` 4 147 532 Б, `Fawusk-alpha-0.24-linux-x64-installer.run` 4 159 352 Б, `SHA256SUMS.txt` 4 301 Б. Обложка — `docs/covers/RELEASE_COVER_ALPHA024.png`.
- Перф: scrypt ~70,5 мс (PBKDF2 ~75,5); pack 32 МиБ 926 МБ/с (NoSync) / 60,2 мс с default fsync; unpack cached 458 / streaming 488 МБ/с; encrypted scrypt ~298/239 МБ/с.

## Ограничения и что осталось до Beta 1
- Собственный scrypt проверен RFC-векторами, но внешнего криптоаудита не было; старые архивы на PBKDF2 слабее новых при слабых паролях.
- Межпроцессный lock ремонта — advisory sidecar-файл (сторонние инструменты его не соблюдают, sidecar может оставаться рядом с архивом); stale-cleanup — эвристика по возрасту 24 ч; `NoSync:true` снимает durability для только что созданного архива.
- Ещё нужно немного времени: длинные fuzz/soak-кампании, реальный запуск Linux-бинарника на дистрибутивах, проверка `-race` в CI (сейчас advisory, без gcc локально), Windows GUI-автотесты/чеклист, подписи/политика SmartScreen, внешний crypto-аудит и финальные user guide/security-доки.

