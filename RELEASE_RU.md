# Fawusk alpha 0.26 — пре-бета 2: всё необходимое для Beta 1 (Engine 1.6.0)

**Alpha 0.26 — пре-бета 2.** Закрыты остатки, которых не хватало для настоящей беты: ускорен scrypt и шифрованный FAW 4, расширены fuzz/soak-кампании, автоматизирован Windows GUI smoke, написана полная документация (user guide, CLI, security/threat model, QA, perf). FP 0 (816/816), EICAR 100.

## Ускорение FAW 4 (формат v1 и безопасность не менялись)
- Свой оптимизированный Salsa20/8 core (`internal/faw4/faw4_scrypt.go`: развёрнутые раунды, `bits.RotateLeft32`), `faw4ScryptBlockMix` использует его; RFC 7914 векторы PASS, параметры/память/вывод байт-в-байт те же. **scrypt KDF ~57 мс** (было ~70–90; PBKDF2 ~78).
- **Encrypted pack 32 МиБ: 72–98 мс / 340–465 МБ/с** (в 0.25 — 98–104 мс / 323–343; в 0.24 — 112,7 мс / 298).
- **Encrypted unpack: 117–136 мс / 246–286 МБ/с** (в 0.25 ~155–160 мс / 210–217).
- Unencrypted pack ~861 МБ/с (NoSync), cached unpack ~492, streaming ~459–490, large-file ~592 МБ/с; fsync по умолчанию сохранён (NoSync — только у бенчей).

## Fuzz/soak QA и Engine 1.6.0
- **6 native fuzz-целей `internal/faw4`** (`faw4_fuzz_test.go`): Catalogue 703 303/30 с, Password 72 867/30 с, ReadArchive 24 443/30 с, RecoveryRecord 1 313 942/25 с, NamesPaths 1 553 530/20 с, KDFParams 251 888/20 с — **0 падений/паник/OOM/hang**. Напоминание: `-fuzzminimizetime=1s` для коротких прогонов.
- **Engine fuzz 25 с × 5:** LZMA2, LZMA1, xz, `FuzzScanAVInput`, `FuzzCompileMatch` — PASS.
- **Soak** (`FAW_FAW4_SOAK=1`, gated): 128 МиБ streaming (pack 176 мс / unpack 316 мс), 65 томов, 5 циклов encrypted+recovery+volumes+wrong-password — OK, горутины/временные файлы в норме; 6 fuzz-целей, soak-тесты и RFC-векторы покрыты тестами.
- **Engine 1.6.0:** `internal/sys` убрал `io/fs` (FileMode/FileInfo/DirEntry/ModePerm напрямую `os`, ABI сохранён); остальные оптимизации движка (pattern/zip/fawarc/LZMA2/XZ/zstd/MD5/XXH64) и 30–60-секундные fuzz-кампании парсеров — честно не закрыты.

## QA-автоматизация и документация
- **`scripts/windows_gui_smoke.ps1`**: запуск GUI, ожидание главного окна (класс `FawuskMainWindow`), `WM_COMMAND 1014` → диалог настроек (`FawuskSettingsWindow`), `WM_CLOSE` → корректный выход; прописан в CI (Windows, advisory). Локально PASS на релизном exe.
- **`scripts/linux_selftest.sh`**: реальный Linux CLI-прогон (pack с паролем+recovery+томами → list → wrong password → verify → unpack → сверка файлов и симлинка); подключён в Ubuntu CI. `-race` джоба в CI остаётся advisory (локально нет gcc/cgo).
- **Доки:** `docs/USER_GUIDE.md`, `docs/CLI.md`, `docs/SECURITY.md` (threat model + крипто FAW 4 v1), `docs/QA_CHECKLIST.md`, `docs/PERF.md`; обновлены `docs/SETTINGS.md` (дефолты 1024 МиБ/Auto=все ядра), `docs/BETA1.md`, `CHANGELOG.md`, README; исправлен `--yes` в справке CLI и примеры URL в QA-доке (127.0.0.1 → localhost, из-за которого FP-аудит сначала дал review-сигнал).
- **Веб-UI:** баннер/модалка «alpha 0.26 — пре-бета 2» (6 готово / 2 в работе / 1 осталось; 282 ключа RU/EN, 23/23 headless-проверок, ключ `alpha026NoticeDismissed`).

## Проверки и файлы релиза
- Engine: `go vet ./...` 0, `go test -p 1 -count=1 -timeout=300s ./...` PASS, `GOOS=linux go build ./...` OK.
- Fawusk: `go vet ./...` 0, `go test -p 1 -count=1 -timeout=300s ./...` PASS (`fawusk` 25,9 с, `internal/faw4` 13,9 с, `internal/l10n`, `security`) — прогон с `GOMAXPROCS=4`/`-p 1`, чтобы не грузить машину; Linux build OK; `windows_gui_smoke.ps1` PASS.
- `fawusk.fpCheck` на релизном EXE: 736 файлов, raw 14 623 375 Б, zip 8 270 899 Б, **816/816 non-clean 0**, score 0, EICAR 100 — PASS.
- Ассеты: `Fawusk-alpha-0.26.exe` 9 771 008 Б (0.26.0.0), `Fawusk-alpha-0.26-setup.exe` 3 333 491 Б, `Fawusk-alpha-0.26-linux-x64.tar.gz` 4 150 429 Б, `Fawusk-alpha-0.26-linux-x64-installer.run` 4 163 052 Б, `SHA256SUMS.txt` 5 083 Б. Обложка — `docs/covers/RELEASE_COVER_ALPHA026.png`.

## Ограничения / что осталось до Beta 1
- Внешний криптоаудит scrypt/AES-GCM/формата FAW 4 v1 (свой scrypt проверен RFC-векторами и фаззингом, но без внешнего аудита; старые PBKDF2-архивы слабее новых).
- Подпись сборок и политика SmartScreen.
- Реальные прогоны Linux-дистрибутива и чистой Windows VM; `-race` в CI (advisory, локально без gcc); более длинные 60с+ fuzz/soak кампании.
- Encrypted unpack всё ещё последовательный по KDF (~57 мс) + запись; KDF-горутина при отмене pack досчитывается (~60 мс) для отсутствия утечек; publication томов нетранзакционная (rollback best-effort); остальные оптимизации движка не закрыты.
- Упоминания старых дефолтов в исторических разделах README/старых alpha-доках оставлены как история — актуальные значения в USER_GUIDE/CLI/SETTINGS.
