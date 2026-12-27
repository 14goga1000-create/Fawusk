# Fawusk alpha 0.23 — производительность, закрытие дыр движка, усовершенствование (Engine 1.3.0)

**Главное:** FAW 4 streaming-extract ускорен ~1,6× (до 438–508 МБ/с), cached ~550 МБ/с и pack ~950 МБ/с; движок ускорил hex (+48%/~7×) и CRC32 (+64%), закрыт edge `DecodeBlock(0,data)`; веб-UI получил реальный прогресс через `/api/progress`. FP 0 (755/755), EICAR 100.

## FAW 4 — производительность
- **Streaming-extract (>64 МиБ / низкая память):** новый `faw4_stream.go` — та же архитектура, что у cached (pre-open пул 4×64, 2 write + 2 finish + 1 hash, interleaved порядок крупных/мелких), плюс небольшой LRU декодированных блоков (~16 МиБ) и последовательный prefetch (приоритет «тяжёлых» блоков только для cached). Бенч 32 МиБ: **~311 → 438–508 МБ/с (~1,6×, медиана ~495)**.
- **Cached extract:** ~550 МБ/с (546–554) — без регресса; **pack:** 850–1011 МБ/с (медиана ~950).
- Адаптивный порог кэша: `(MemoryMiB−128)/8` МиБ с клампом 64–192 (дефолт 112 МиБ); prefetch 4 для encrypted/LZMA2 блоков (Zstd — 2); recovery-encode — 8 воркеров при памяти ≥512 МиБ (вывод побайтно идентичен).
- Новые бенчмарки: `BenchmarkFAW4UnpackStreaming`, `Pack/UnpackLargeFile`, `KDF`. Large-file pack ~335 МБ/с упирается в zstd-энкодер движка; encrypted pack/unpack ~279/223 МБ/с — PBKDF2 600k ~80 мс последовательный.

## Engine 1.3.0 — скорость и закрытие дыр
- Hex-таблицы (`internal/encode/hex.go`): `HexEncode` 623,8 → **922,5 МБ/с (+48%)**, `HexDecode` 155,3 → **1 090,3 МБ/с (~7×)**, 0/1/2 allocs.
- CRC32 slicing-by-16 (`internal/checksum/crc32.go`): CRC32-IEEE 1 737 → **2 851,5 МБ/с (+64%)**, CRC32C **2 884,3 МБ/с**, 0 allocs.
- Закрыт low-edge `faweng.DecodeBlock(0, data)`: канонический пустой блок (`len(data)==0`) принимается, любой непустой `data` → `ErrCorrupt` (обе ветки декода); тесты `codec_zero_edge_test.go` + `codec_regression_test.go` PASS.
- Честные пробелы: deflate/pattern/zip/fawarc/LZMA2/XZ/zstd/MD5/XXH64 не оптимизировались, E2 zero-stdlib бэкенды граничных швов и доп. аудит CustomAV не делались.

## Web UI — реальный прогресс
- Сервер: `work_progress_web.go` — наблюдатель `emitWorkProgress` через ctx (`active/phase/percent/done/total/elapsed_ms/text`), `GET /api/progress` (токен), обёрнуты `apiOpen`/`apiPack`/`apiUnpack`; `work_progress_web_test.go` PASS.
- UI: опрос каждые 450 мс (первый через 400 мс, без наложения; быстрые `/api/fs`/`preview` не опрашивают) — при `active && total>0` детерминированная полоса (`width`, `aria-valuenow`) + серверный текст (фаза/скорость/ETA); фазы скана без `total` — анимированная полоса + текст; `!active`/ошибка — тихий откат на таймер (`elapsedOnly`); остановка в `endRun`/отмене/новом ране (`stopRunProgress` + `AbortController`), защита от stale-ответов, минимум DOM-трэша.
- Проверка: `node --check` + **24/24 headless-Chrome проверок**, UI Go-тесты `ok`.

## Проверки и файлы релиза
- Engine: `go vet ./...` 0, `go test -count=1 -timeout=180s ./...` PASS, `GOOS=linux go build ./...` OK. Fawusk: `go vet .` 0, `go test -count=1 .` PASS, `fawusk.verify(full, linuxBuild)` PASS; `fawusk.fpCheck` на релизном EXE: 675 файлов, raw 12 704 461 Б, zip 6 649 633 Б, **755/755 non-clean 0**, score 0, EICAR 100 — PASS.
- `Fawusk-alpha-0.23.exe` 9 840 640 Б, `Fawusk-alpha-0.23-setup.exe` 3 336 377 Б, `Fawusk-alpha-0.23-linux-x64.tar.gz` 4 130 819 Б, `Fawusk-alpha-0.23-linux-x64-installer.run` 4 143 338 Б, `SHA256SUMS.txt` 3 910 Б.
- Ветки: `main` и `new-engine` синхронизированы; `legacy-library` — архив библиотечной ветки.

## Ограничения
- Шифрованный FAW 4 не ускорен: >50% времени — последовательный PBKDF2 600k (~80 мс, by design формата).
- Large-file pack на случайных данных ограничен zstd-энкодером движка (~335 МБ/с); абсолютные цифры на общей машине с Defender плавают между прогонами.
- Linux-бинарник кросс-компилирован, на реальном Linux не запускался.
