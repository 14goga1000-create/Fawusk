# Fawusk — производительность и как её воспроизвести

Все числа ниже — **замеры из документации/истории проекта** на общей машине, а не гарантия на другом железе. Документ обновлён для **Beta 1 / Engine 2.0.0**: в п.1a — замеры компонентных оптимизаций Beta 1 (pattern/CRC-64/MD5/Base64); скорость упаковки/распаковки FAW 4 последний раз измерялась в alpha 0.26/0.27 (Engine 1.6.x), в Beta 1 код формата/кодеков не менялся. Более ранние компонентные замеры (Engine 1.0.1–1.5.0) не переизмерялись — это отмечено явно.

## 1. Стенд и оговорки

- **Железо:** Intel Core i7-12650H (10 ядер / 16 логических потоков), Windows 11 x64, Go 1.27.5. Общая машина: во время замеров работали другие процессы, Defender с real-time scanning включён.
- **Шум:** разброс на общей машине обычно **±15 %**; сравнивать имеет смысл только замеры, сделанные подряд в одной сессии, и по медиане нескольких прогонов. Один прогон `-benchtime=1x` — ориентир, а не точное число.
- **Defender:** real-time проверка заметно снижает скорость на мелких файлах/записи; все числа уже включают этот шум (специально Defender не отключался). Для чистых замеров можно временно исключить только тестовый каталог, не отключая защиту глобально.
- **NoSync vs fsync:** почти все бенчмарки FAW 4 используют `NoSync: true` (без fsync временных файлов/томов). В реальном CLI/GUI fsync **включён**; `BenchmarkFAW4PackSync` измеряет вариант с fsync. Не сравнивайте `NoSync`-числа с CLI-временем или RAR без поправки на fsync/сканер.
- **CLI vs внутренний benchmark:** `fawusk pack` дополнительно сканирует готовый архив CustomAV; для чистого сравнения кодека используйте внутренние бенчмарки или `--skip-scan`.
- **Корпус FAW 4:** 32 МиБ смешанных данных (~45 % сжимаемого текста, ~55 % случайного бинарного, 200+ мелких файлов). Большой файл — 16 МиБ псевдослучайных данных. Шифрование — пароль `bench-pass`, scrypt по умолчанию (N=32768, r=8, p=1).

## 1a. Beta 1 / Engine 2.0.0 — компонентные оптимизации (GOMAXPROCS=4, бенчи по одному)

| Компонент | До | После | Ускорение |
|---|---|---|---|
| `internal/pattern` MatchLiteral 64 KiB | 620,3 нс (115 559 МБ/с) | 348,7 нс (205 551 МБ/с) | ~1,78× |
| `internal/pattern` MatchClass 64 KiB | 536 845 нс (133,52 МБ/с) | 255 947 нс (280,06 МБ/с) | ~2,1× |
| `internal/checksum` CRC-64 ECMA slicing-by-16 | 29 156 нс (2247,78 МБ/с) | 21 032–21 067 нс (3110–3116 МБ/с) | ~1,38×, 0 allocs |
| `internal/checksum` MD5 branchless (4×16 раундов) | 166 850 нс (392,78 МБ/с) | 139 198 нс (470,81 МБ/с) | ~1,20×, 0 allocs |
| `internal/encode` Base64 (12-битные парные таблицы) | 71 244 нс (919,88 МБ/с) | 54 775–55 147 нс (1188–1196 МБ/с) | ~1,3×, 2 allocs |

Fuzz Engine 2.0.0 (30 с × 7 целей, GOMAXPROCS=2, последовательно): LZMA1 142 786, LZMA2 121 492, xz NewReader 216 328, DecodeBlock 1 037 204, ScanAVInput 980 159, OpenIndexed 397 050, CompileMatch 1 563 873 execs — падений нет. Soak: `go test -count=2 archive/av/zip/zstd/xz/lzma/facade` PASS.

## 2. FAW 4 (последние замеры)

### alpha 0.26 / 0.27 (Engine 1.6.x) — последние опубликованные замеры

Источник: `docs/FAW4.md`, раздел 12 (alpha 0.26); в alpha 0.27 скорость не менялась. Для Beta 1 / Engine 2.0.0 замеры не публиковались — используйте эти числа как ориентир и перепроверяйте на своём железе.

| Операция | Время | Скорость | Примечание |
|---|---|---|---|
| scrypt по умолчанию (N=32768, r=8, p=1) | ~57 мс | — | Salsa20/8 core оптимизирован, вывод RFC 7914/векторы прежние; в 0.24 было 70,5 мс |
| PBKDF2-HMAC-SHA256 600k | ~78 мс | — | для сравнения (legacy/PBKDF2-id) |
| Упаковка zstd, 32 МиБ, `NoSync` | 38,9 мс | ~861 МБ/с | fsync не входит |
| Распаковка cached | 68,3 мс | ~492 МБ/с | 32 МиБ |
| Распаковка streaming (cache limit 0) | 73,1 мс | ~459 МБ/с | 32 МиБ |
| Распаковка большого файла | — | ~592 МБ/с | 16 МиБ псевдослучайных данных |
| Recovery pack / unpack | — | ~817 / ~491 МБ/с | с recovery-записями |
| Зашифрованная упаковка (scrypt) | 72–98 мс | 340–465 МБ/с | зависит от нагрузки; KDF перекрыт с планированием/чтением/сжатием |
| Зашифрованная распаковка (scrypt) | 117–136 мс | 246–286 МБ/с | KDF + запись; KDF нельзя перекрыть с расшифровкой |

Дополнительно из soak alpha 0.26 (разово, `FAW_FAW4_SOAK=1`): 128 МиБ sparse logical streaming — pack 176 мс, unpack 316 мс, архив 4819 Б; 65 томов по 2 МиБ (random) pack+scan+unpack — OK; 5 циклов encrypted+recovery+volumes+wrong-password ~1,6 с; утечек/stale temp не найдено. Это проверка корректности, а не рекорд скорости.

### alpha 0.25 / Engine 1.5.0 и alpha 0.24 — для истории/сравнения

| Операция (32 МиБ) | alpha 0.24 | alpha 0.25 |
|---|---|---|
| PBKDF2 600k KDF | 75,5 мс | — |
| scrypt default KDF | 70,5 мс | — |
| pack zstd `NoSync` | 36,2 мс / 926 МБ/с | 36–44 мс / 764–925 МБ/с (медиана ~850) |
| pack zstd с fsync (`PackSync`) | 60,2 мс (fsync ~24 мс) | не переизмерялось в docs |
| cached unpack | 73,2 мс / 458 МБ/с | 75–78 мс / 429–445 МБ/с |
| streaming unpack | 68,8 мс / 488 МБ/с | ~480–490 МБ/с (без изменений) |
| large-file unpack | — | ~540 МБ/с (без изменений) |
| encrypted pack (scrypt) | 112,7 мс / 298 МБ/с | 97,7–104 мс / 323–343 МБ/с |
| encrypted unpack (scrypt) | 140,6 мс / 239 МБ/с | 150–160 мс / 210–217 МБ/с |

Почему encrypted unpack медленнее и почему разброс: KDF (scrypt ~57–70 мс) последователен, ключ нужен до расшифровки; в 0.25/0.26 KDF упаковки перекрыт с чтением/сжатием, а распаковки — нет. При 0.26 улучшение дал более быстрый scrypt (57 мс против 70,5 мс), а не параллелизм KDF при расшифровке.

## 3. Engine: zstd / FE1 / LZMA2 / XZ / hex / CRC

Данные сведены из `engine/README.md` и `CHANGELOG.md`. Engine 1.6.0 (очистка ABI/импортов), 1.6.1 (багфиксы) и **Engine 2.0.0** (версия/брендинг Beta 1) новых чисел производительности не заявляют, поэтому таблица отражает 1.5.0 и более ранние компонентные замеры.

| Компонент | Операция | Результат | Версия замера | Статус |
|---|---|---|---|---|
| Zstd encoder (own), `SpeedFastest` | `EncodeAllText` | **278,4 МБ/с**, 0 allocs | 1.2.0 | не переизмерялось в 1.5.0 |
| Zstd decoder (own) | `DecodeAllText` / `Repeat` / `Random` | **682 / 1573 / 592 МБ/с** | 1.2.0 | не переизмерялось в 1.5.0 |
| Zstd `ZstdDecodeAll` pooled | 4 МиБ mixed, 1 поток / 16 потоков | **3,2 ГБ/с** / **12,1–12,2 ГБ/с @16** | 1.1.0 → 1.5.0 | 1.5.0 подтверждает 12,2 @16 |
| FE1 | encode / decode | **556 МБ/с** (12 allocs) / **1 185 МБ/с** (1 alloc) | 1.1.0–1.2.0 | не менялось к 1.5.0 |
| LZMA2 (64 КиБ) | encode / decode | **~301 / ~651 МБ/с** | 1.0.1 (alpha 0.18) | **не переизмерялось** в 1.2–1.5; в 0.25 явно указано, что оптимизаций LZMA2/XZ не было |
| XZ (128 КиБ) | encode / decode | **~184 / ~300 МБ/с** | 1.0.1 (alpha 0.18) | то же, не переизмерялось |
| Hex | encode / decode | **922,5 МБ/с** (+48 % с 623,8) / **1 090,3 МБ/с** (~7× с 155,3) | 1.3.0 | table-driven; в 1.5.0 не менялось |
| CRC32 IEEE | checksum | **2 851,5 МБ/с** (+64 % с 1 737), 0 allocs | 1.3.0 | slicing-by-16 |
| CRC32C | checksum | **2 884,3 МБ/с**, 0 allocs | 1.3.0 | в 1.5.0 не менялось |
| Deflate/gzip CRC путь | `DecodeStdlibFlate6` | **800 → 879 МБ/с** (+10 %, шумно) | 1.5.0 | `engine/README` честно отмечает: raw flate benchmarks шумные, ясного ускорения не заявляется |
| CustomAV (доп.) | `ScanCleanText64MiB` | ~519 МБ/с (stream ~520) | 1.0.1 | не переизмерялось для v6; ориентир |

Пояснения:

- LZMA2/XZ-числа старые (alpha 0.18): используйте их как порядок величины, а не как точный результат 1.5.0/1.6.x/2.0.0. Для актуальных чисел запустите бенчмарки из раздела 4 и запишите новые значения.
- Zstd-числа decoder'а внутренние (не через `ZstdDecodeAll` pool); pooled-режим на 4 МиБ mixed даёт гигабайты в секунду за счёт переиспользования состояния/буферов.
- «DecodeAllText 682 / Repeat 1573 / Random 592» — разные типы данных: повторяемый текст декодируется быстрее случайного.

## 4. Как воспроизвести

### 4.1. FAW 4

```powershell
# из Fawusk/ (PowerShell); один прогон каждого бенчмарка:
go test ./internal/faw4 -run '^$' -bench '^BenchmarkFAW4(KDF|KDFScrypt|Pack|PackSync|Unpack|UnpackStreaming|PackEncrypted|UnpackEncrypted|PackLargeFile|UnpackLargeFile|PackRecovery|UnpackRecovery)$' -benchtime=1x -count=1 -benchmem

# только ключевые, 5 прогонов для медианы (дольше):
go test ./internal/faw4 -run '^$' -bench '^BenchmarkFAW4(Pack|PackSync|Unpack|PackEncrypted|UnpackEncrypted|KDF|KDFScrypt)$' -benchtime=1x -count=5 -benchmem
```

- `-benchtime=1x` — один прогон на бенчмарк (так мерили в отчётах); `-count=5` даёт разброс/медиану, но каждый прогон заново создаёт 32 МиБ корпус в temp.
- `BenchmarkFAW4Pack`/`Unpack`/`PackEncrypted`/`UnpackEncrypted` и др. используют `NoSync: true`; `BenchmarkFAW4PackSync` — с fsync. `BenchmarkFAW4UnpackCompare` сравнивает serial/parallel на одном корпусе.
- Бенчмарки шифрования используют встроенный пароль `bench-pass` и scrypt по умолчанию; KDF-бенчмарки крутят только KDF.

CLI-замер (включает fsync и CustomAV-скан; для чистого времени кодека уберите скан через `--skip-scan`, но fsync останется):

```powershell
# 32 МиБ корпус создайте заранее, например corpus\
Measure-Command {
  .\Fawusk-beta1.exe pack --format faw4 --codec zstd --level 1 -o .\bench.faw .\corpus
}
Measure-Command {
  .\Fawusk-beta1.exe unpack -d .\bench-out .\bench.faw
}
```

### 4.2. Engine

```powershell
# из Fawusk\engine
# zstd pooled decode, FE1
go test -run '^$' -bench '^Benchmark(EncodeFE1|DecodeFE1|ZstdDecodeAll4MiBMixed|ZstdDecodeAll4MiBParallel)$' -benchtime=1s -count=1 -benchmem .

# внутренние кодеки zstd (encode/decode text/repeat/random, streaming)
go test ./internal/zstd -run '^$' -bench '^Benchmark(Encode|Decode)(All|Stream)(Text|Repeat|Random)$' -benchtime=1s -count=1 -benchmem

# LZMA2 (64 КиБ) и XZ (128 КиБ)
go test ./internal/lzma -run '^$' -bench '^BenchmarkLZMA2(Encode|Decode)64KiB$' -benchtime=1s -count=1 -benchmem
go test ./internal/xz -run '^$' -bench '^BenchmarkXZ(Encode|Decode)128KiB$' -benchtime=1s -count=1 -benchmem

# hex и CRC
go test ./internal/encode -run '^$' -bench '^BenchmarkHex(Encode|Decode)$' -benchtime=1s -count=1 -benchmem
go test ./internal/checksum -run '^$' -bench '^BenchmarkCRC32(IEEE|C)$' -benchtime=1s -count=1 -benchmem

# gzip/zlib deflate (1.5.0)
go test ./internal/deflate -run '^$' -bench 'DecodeStdlibFlate6' -benchtime=1s -count=1 -benchmem

# CustomAV скан чистого текста (опционально)
go test ./av -run '^$' -bench '^BenchmarkScan(CleanText64MiB|StreamCleanText64MiB)$' -benchtime=1s -count=1 -benchmem
```

Если имя бенчмарка не совпало, посмотрите список: `go test -list '^Benchmark' ./internal/zstd` и т. п. Для быстрых прогонов на Windows можно `-benchtime=200ms`; для публикации чисел используйте `-benchtime=1s` и `-count=3..5` (медиана), закрыв тяжёлые процессы.

### 4.3. Сравнение с другими архиваторами (методика)

На машине проверки **7-Zip не установлен** (`C:\Program Files\7-Zip\7z.exe` и `Program Files (x86)` отсутствуют), поэтому результатов 7-Zip в отчётах нет. **WinRAR `Rar.exe` доступен** по пути `C:\Program Files\WinRAR\Rar.exe` — его можно использовать для сравнения, но результаты такого прогона нужно явно помечать как «замер пользователя», а не как числа Fawusk.

Пример команды для WinRAR (не является опубликованным замером):

```powershell
$rar = 'C:\Program Files\WinRAR\Rar.exe'
Measure-Command { & $rar a -m5 -ma5 -md64m -idq .\bench.rar .\corpus }
Measure-Command { & $rar x -idq .\bench.rar .\bench-rar-out\ }
```

Чтобы сравнение было честным:

1. **Один корпус и один диск.** Тот же 32 МиБ mixed/16 МиБ large file/реальные данные; corpus и архивы на одном носителе; temp Fawusk (`%TEMP%`) и выход RAR — на том же типе диска. Не использовать RAM-диск для одной стороны.
2. **Сравнивать одинаковые вещи.** Fawusk `NoSync`-бенчмарк нельзя ставить рядом с RAR, который сбрасывает файл на диск; для CLI-сравнения берите CLI Fawusk (fsync + CustomAV) и отдельно прогон с `--skip-scan` / `BenchmarkFAW4PackSync`. Указывайте, входит ли сканирование, шифрование, recovery, проверка целостности.
3. **Одинаковые параметры.** Уровень/словарь/потоки: Fawusk уровень 1/6/9 и кодек zstd/lzma2/auto; WinRAR `-m1/-m5/-m0`, `-md...`; по возможности ограничьте потоки одинаково (RAR многопоточный). Записывайте версию архиватора.
4. **Метрики:** время упаковки и распаковки (медиана ≥3 прогонов, желательно 5), размер архива и степень сжатия, пиковый RSS/WorkingSet (PowerShell: `(Get-Process -Name ...).PeakWorkingSet64` или `Start-Process -PassThru` + замер; на Linux `/usr/bin/time -v`), корректность распаковки (SHA-256 дерева).
5. **Условия:** холодный/тёплый кэш (первый прогон после перезагрузки vs повторный), фоновые процессы, Defender, питание/троттлинг. Замеры на общей машине ±15 % — сравнивайте только в одной сессии и фиксируйте разброс.
6. **Не подгонять:** если Fawusk на каком-то сценарии медленнее (например, encrypted unpack из-за последовательного KDF или LZMA2 на старом замере), так и писать; это ожидаемые ограничения, а не повод менять корпус.

### 4.4. Где узкие места (честно)

- **Зашифрованная распаковка** упирается в последовательный KDF (scrypt ~57–70 мс) + запись; упаковка KDF перекрывает, распаковка — нет.
- **Большой файл:** `BenchmarkFAW4PackLargeFile` использует 16 МиБ псевдослучайных данных — zstd на них не сжимает, время определяется хэшированием/записью/попыткой сжатия; большой файл в одном блоке ограничен одним потоком декодера/кодера. Число ~592 МБ/с — это распаковка большого файла в 0.26, а не обещание для любых данных/дисков.
- **Мелкие файлы:** планирование/метаданные и Defender на общей машине могут доминировать над кодеком; сравнение «архив из 200 мелких файлов» с «одним большим» бессмысленно.
- **LZMA2/XZ:** ~301/651 и ~184/300 МБ/с — старые замеры (1.0.1) на 64/128 КиБ блоках; на 1.5.0/1.6.0 актуальные числа не публиковались.
- **Encrypted + recovery + volumes:** комбинация складывает накладные расходы (KDF + parity + запись/fsync томов); ориентируйтесь на soak-тест, а не на сумму отдельных пиков.
- **CLI на Windows** включает запуск GUI-subsystem процесса, fsync и CustomAV-скан; для сравнения «чистого» кодека используйте `go test -bench`.

## 5. Что перепроверить для Beta 1 / Engine 2.0.0

- Перепроверить таблицу FAW 4 на релизном `Fawusk-beta1.exe` (не только `go test`): `PackSync`, CLI с `--skip-scan` и без, encrypted pack/unpack, recovery, тома; отдельно — Linux-бинарник (кросс-сборка `CGO_ENABLED=0`).
- Запустить engine-бенчмарки LZMA2/XZ/hex/CRC/FE1/zstd на текущем тулчейне и заменить старые числа 1.0.1/1.2/1.3 либо явно оставить пометку «не переизмерялось».
- Если появится 7-Zip или пользователь прогонит WinRAR — добавить отдельную таблицу с версией, командами, корпусом и условиями (fsync/scan), не смешивая с внутренними бенчмарками.
- Зафиксировать все числа и дату/коммит в `docs/TESTING.md`/`CHANGELOG.md`; помнить, что `NoSync`-числа нельзя сравнивать с CLI-временем без поправки на fsync и CustomAV.
