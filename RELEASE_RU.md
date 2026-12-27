# Fawusk alpha 0.25 — пре-версия беты: ускорение и fuzz QA (Engine 1.5.0)

**Alpha 0.25 — это пре-версия беты (pre-Beta 1).** Основные блокеры Beta 1 закрыты в 0.24, здесь — ускорение FAW 4, fuzz-проверки и финальные штрихи; Beta 1 уже близко. FP 0 (806/806), EICAR 100.

## Ускорение (без изменения формата FAW 4 v1)
- **KDF перекрыт с упаковкой:** scrypt/PBKDF2 теперь стартует в отдельной горутине до `planFAW4`; планирование, чтение/хеширование файлов и сжатие блоков идут параллельно, воркеры ждут ключ только на `sealFrame` (`sync.Once`, без утечек; при ошибке/отмене KDF-горутина дожидается).
- Итог: **encrypted pack 32 МиБ 112,7 → 97,7–104 мс (~298 → 323–343 МБ/с, +12–15%)**; параметры шифрования/вывод прежние (те же salt/nonce/счётчики).
- **Отложенный fsync томов:** все тома сначала пишутся, затем все fsync-ятся до публикации (каждый том fsynced до rename; durability-барьер и rollback сохранены; `NoSync:true` по-прежнему отключает fsync для бенчей).
- Обычный pack (NoSync) 764–925 МБ/с, cached unpack ~429–458, streaming ~488, large-file ~540 — без регрессий. Encrypted unpack не ускорен: >50% времени — последовательный KDF (~70–90 мс, by design).

## Fuzz QA и Engine 1.5.0
- **FAW 4 native fuzz (`internal/faw4/faw4_fuzz_test.go`):** `FuzzFAW4Catalogue` ~1,8 млн execs/20 с (423k за 5 с), `FuzzFAW4Password` 153 203, `FuzzFAW4ReadArchive` 40 338 — **без паник/OOM/зависаний**; seed-корпус прогоняется и в обычных тестах (`TestFAW4FuzzSeeds`). Подсказка: для коротких прогонов `-fuzzminimizetime=1s`, иначе Go-фаззер долго минимизирует входы.
- **Engine 1.5.0:** `internal/deflate/crc.go` делегирует `checksum.CRC32IEEEUpdate` (slicing-by-16) для gzip/zlib: `DecodeStdlibFlate6` 800→879 МБ/с (+10%, шумно); остальные оптимизации (pattern/zip/fawarc/LZMA2/XZ/zstd/MD5/XXH64) в 0.25 не делались — честный пробел.
- **Fuzz движка:** 8 с на парсер — LZMA2 588 491, LZMA1 214 976, xz 237 177, `FuzzDecodeBlock` 623 231, `FuzzScanAVInput` 225 773 execs — PASS, находок нет.
- **FP/EICAR:** `FAW_FP_AUDIT=1` на 450 чистых локальных файлах — **0 находок**; EICAR 100, FP clear 0.

## Статус «пре-версия беты» и проверки
- Брендинг — **alpha 0.25 (пре-версия беты)**, не RC: `appVersion = "alpha 0.25"`, артефакты `Fawusk-alpha-0.25*`; README/`docs/BETA1.md` — «пре-версия беты, Beta 1 уже близко»; веб-UI баннер/модалка «alpha 0.25 — пре-версия беты» (8 пунктов готово/в работе/осталось, 24/24 headless), `docs/FAW4.md` — статус v1 pre-Beta 1.
- **Проверки:** Engine `go vet ./...` 0, `go test -count=1 -timeout=300s ./...` PASS, Linux build OK; Fawusk `go vet ./...` 0, `go test -count=1 -timeout=300s ./...` PASS (`fawusk` 25,5 с, `internal/faw4` 18,0 с, `internal/l10n`, `security`), Linux build OK. `fawusk.fpCheck` на релизном EXE: 726 файлов, raw 14 335 208 Б, zip 8 096 748 Б, **806/806 non-clean 0**, score 0, EICAR 100 — PASS.
- **Файлы:** `Fawusk-alpha-0.25.exe` 9 771 520 Б (0.25.0.0), `Fawusk-alpha-0.25-setup.exe` 3 332 689 Б, `Fawusk-alpha-0.25-linux-x64.tar.gz` 4 150 521 Б, `Fawusk-alpha-0.25-linux-x64-installer.run` 4 163 049 Б, `SHA256SUMS.txt` 4 692 Б. Обложка — `docs/covers/RELEASE_COVER_ALPHA025.png`.

## Ограничения
- Ускорение затронуло только encrypted pack (KDF перекрыт); encrypted unpack всё ещё упирается в последовательный KDF (~70–90 мс). KDF-горутина при отмене pack досчитывается (≤~100 мс) перед возвратом, чтобы не течь горутиной.
- Fuzz-прогоны короткие (20 с FAW 4-таргеты, 8 с движковые), не заменяют длинные кампании; perf-цель движка закрыта лишь частично (deflate CRC); внешний crypto-аудит, реальный Linux-прогон, Windows GUI smoke, подписи и финальные доки — впереди до Beta 1.

