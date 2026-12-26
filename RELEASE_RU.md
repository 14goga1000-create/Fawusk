### Fawusk alpha 0.17 (ветка `new-engine`) — мега-обновление: Engine 1.0.0 (свои кодеки + единый фасад), CustomAV v3, UI-полировка

Альфа-версия. Тестируйте на копиях важных файлов; EXE и бинарники не подписаны — сверяйте SHA-256 с `SHA256SUMS.txt`.

**Главное в 0.17**

- **Engine 1.0.0 — свои кодеки вместо stdlib и единый фасад.**
  - В production `engine/av`, `engine/archive`, `engine/cmd/fawarc` и `engine/facade` **нет прямых импортов стандартной библиотеки**: всё реализовано внутри модуля `engine/` (`module engine`, без внешних зависимостей).
  - Собственные пакеты: `internal/checksum` (SHA-256 с amd64 SHA-NI ассемблером и скалярным fallback, MD5, CRC-32 IEEE/Castagnoli, CRC-64, XXH64), `internal/encode` (base64/hex/varint/UTF-8/UTF-16LE), `internal/json` (строгий RFC 8259, zero-import), `internal/deflate` (DEFLATE/zlib/gzip, чтение и запись), `internal/pattern` (Thompson NFA O(n·states), без катастрофического бэктрекинга; backrefs/lookaround отклоняются на компиляции), `internal/zip` (store/deflate, Zip64, data descriptors, свой reader/writer, лимиты), а также zero-import `internal/{bytex,strx,strconvx,unicodepoint,sortx,syncx,mathx,pathx,errcore,pefmt}`.
  - `internal/pathx` полностью zero-stdlib (лексические abs/clean/join/rel + `sys.Getwd`), `internal/iox` — zero-stdlib ядро (ReadAll/ReadFull/LimitReader/SectionReader/Pipe) и тонкая ABI-граница; `internal/{contextx,timex,sys,fmtx,clix}` остаются документированными stdlib-backed ABI-швами (типы `io`/`context`/`time`/`os` в публичных сигнатурах Go). Полностью stdlib-free бэкенды границы (этап E2) — следующий шаг, описан в `engine/E13_DESIGN.md`.
  - **Единый фасад `engine.Engine`:** корневой пакет `engine` отдаёт `engine.Default()` / `engine.New(cfg)` с `Scan`, `ScanReader`, `ScanArchive`, `ScanFAWARC`, `ScanFAWENG`, `Pack`, `Extract`, `DetectFormat`; `av.Report` и `archive.Options` остаются типизированными, ошибки/лимиты/отмена пробрасываются. Ядро FAWENG перенесено в `engine/internal/faweng`; старый API корня (`Compress`/`Decompress`/`NewWriter`/`NewReader`/`OpenIndexed` и т.д.) сохранён через алиасы. Адаптер Fawusk использует только `engine.Default()`.
- **CustomAV v3.**
  - Новые детекторы: PE overlay/imports/entry вне секций/пересекающиеся секции; ELF без таблицы секций; разбор команд LNK; Office DDE; PDF `/Encrypt` и активный контент; многостадийная обфускация скриптов; аддитивные `analysis.v3.indicators` в JSON-отчёте (схема v2 сохранена).
  - Плотный DFA Aho-Corasick для контекстного сканера (dense + fold-таблицы, precomputed output mask, early exit): **~372–378 МБ/с** на 64 МиБ чистого текста (~179 мс, ~21 alloc/op), потоковый скан 359–378 МБ/с. SIG regex переведён на `internal/pattern`, OOXML ZIP — на `internal/zip`, разбор sidecar-БД — на `internal/json`.
  - Лимиты/отмена, parity stream==full, mutation/fuzz-тесты (6 с: 484 552 exec); чистый FP score 0, EICAR score 100. Встроенная БД сигнатур по-прежнему только EICAR; проверки на реальном malware-корпусе нет.
- **UI/UX.**
  - Windows: настройки получили настоящие вкладки «Основные» и «Проверить на наличие обновлений» с отдельной кнопкой «Закрыть»; исправлено закрытие окна настроек; ручная проверка обновлений выполняется асинхронно (UI не зависает); стартовый промпт «Хотите обновить Fawusk до …?» с кнопками «Обновить»/«Позже» (отсрочка 3 дня или до новой версии); локализация новых строк.
  - Linux web UI: ARIA-вкладки настроек, состояния проверки обновлений и промпт, клавиатурная навигация/focus trap, адаптивная вёрстка, исправления CPU threads и EN-локализации.
- **Проверки.** `engine`: `gofmt` чисто, `go vet ./...` exit 0, `go test -count=1 ./...` PASS по всем пакетам, `GOOS=linux go build ./...` OK. Fawusk: `go vet .` чисто, `go test -count=1 .` PASS, `fawusk.verify(full, linuxBuild)` PASS. `fawusk.fpCheck` на `dist/Fawusk-alpha-0.17.exe`: дерево исходников 616 файлов (raw 12 204 450 Б, ZIP 6 474 862 Б), `NO POSITIVE MALWARE INDICATORS`, score 0, coverage full 696/696, non-clean 0; EICAR `TEST SIGNATURE DETECTED`, score 100 — PASS.

**Файлы релиза** (4 артефакта + `SHA256SUMS.txt`):
- `Fawusk-alpha-0.17.exe` — Windows portable (9 525 248 Б, FileVersion 0.17.0.0).
- `Fawusk-alpha-0.17-setup.exe` — установщик Windows (3 235 963 Б, NSIS, для текущего пользователя).
- `Fawusk-alpha-0.17-linux-x64.tar.gz` — Linux portable (3 977 004 Б).
- `Fawusk-alpha-0.17-linux-x64-installer.run` — установщик Linux (3 988 499 Б).
- `SHA256SUMS.txt` — SHA-256 всех четырёх файлов.

**Ограничения.** CustomAV v3 — bounded-статические эвристики, не песочница/коммерческий антивирус; проверки на реальном malware-корпусе нет. Граничные ABI-швы (`iox`/`contextx`/`timex`/`sys`/`fmtx`/`clix`) пока используют stdlib внутри (E2); полностью stdlib-free граница — следующий этап. Linux-бинарник и `.run` собраны кросс-компиляцией; ручной запуск на реальном Linux-дистрибутиве в этой альфе не выполнялся. Ветка `main` остаётся библиотечной (без движка); мега-обновление выпущено только для `new-engine`.
