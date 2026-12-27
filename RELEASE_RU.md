# Fawusk alpha 0.22 — только исправление багов (Engine 1.2.1)

**Главное:** без новых фич — исправлены реальные баги FAW 4, веб-интерфейса и движка. Чистый FP 0 (751/751 файлов), EICAR 100, скорость распаковки без регресса (504,5 МБ/с).

## FAW 4 — исправленные баги
- **High:** Windows длинные пути >260 в native-stage (прямой `CreateFile` без `\\?\`) → `nativePath(full)` для путей ≥200 символов/относительных; тест `TestFAW4BugfixLongPaths` (дерево >300 символов, pack/unpack).
- **High:** конкурентный auto-repair одного архива — глобальный `faw4RepairMu`, `walkFAW4` переоткрывает источник после ремонта даже при `fixed == 0`; тест `TestFAW4BugfixConcurrentAutoRepair` (2 горутины, обе успешны, повторный repair `fixed=0`).
- **Medium:** multi-volume publish rollback (целевой том удаляется только если `SameFile(tmp, final)`) и переполнение `(total+volumeSize-1)` → безопасный `nVol`; тест `TestFAW4BugfixVolumePublishRollback` (сбой на 3-м томе, повторная упаковка ок).
- Доп. регресс-тесты: ENOSPC на `WriteFile` (cached+streaming), отмена extract ×12 без утечек/остатков, unicode/1024/1025-байтные пароли, крошечный recovery-архив, Windows hidden/system/read-only.

## Web UI — исправленные баги
- Шорткаты больше не срабатывают при вводе в поля (`Ctrl+L` осознанно переводит в поле пути); `Esc`: модалка → отмена busy; guard после «Выход»/фатальной страницы.
- `End` в таблице на 100k строк больше не рендерит весь список (прыжок на последнюю отрисованную строку, догрузка чанками); `Ctrl+A` по `e.code`.
- Предпросмотр из зашифрованного архива теперь передаёт пароль в `/api/preview` (сервер принимает `password`); пустой пароль → подсказка без лишнего запроса.
- Обработаны промисы в парольных модалках; `doUnpack` проверяет `av.permitted`; файловый браузер: `cur.path` только после успешной загрузки, сброс выделения при ошибке/загрузке, Esc закрывает модалку при неизменном фильтре.
- Гонки: язык в шапке и сохранение настроек защищены счётчиками запросов; ошибки UI после `endRun` показываются тостом.
- Проверка: `node --check` + **45/45 headless-Chrome проверок**, 0 ошибок консоли/CSP.

## Engine 1.2.1 — проверка и фиксы
- Подтверждённых багов в `engine/**` не найдено; добавлен `engine/internal/faweng/codec_regression_test.go` (negative/oversized `dstLen`, FE1 roundtrip всех уровней, truncated/random без паник); `FuzzDecodeBlock` 2 с — 301 272 execs, без падений.
- Известный low-severity edge (не менялся): `faweng.DecodeBlock(0, data)` возвращает пустой результат без валидации `data` — старое поведение.
- `-race` недоступен (нет gcc/cgo); `go vet ./...` 0, `go test -count=1 ./...` PASS, `GOOS=linux go build ./...` OK.

## Проверки и файлы релиза
- Fawusk: `go vet .` 0, `go test -count=1 .` PASS (~35 с), `fawusk.verify(full, linuxBuild)` PASS; `fawusk.fpCheck` на релизном EXE: 671 файл, raw 12 686 879 Б, zip 6 644 745 Б, **751/751 non-clean 0**, score 0, EICAR 100 — PASS.
- Регресс скорости: `BenchmarkFAW4Unpack` 66.5 мс / **504,5 МБ/с**.
- `Fawusk-alpha-0.22.exe` 9 832 960 Б, `Fawusk-alpha-0.22-setup.exe` 3 334 833 Б, `Fawusk-alpha-0.22-linux-x64.tar.gz` 4 122 637 Б, `Fawusk-alpha-0.22-linux-x64-installer.run` 4 134 826 Б, `SHA256SUMS.txt` 3 519 Б.
- Ветки: `main` и `new-engine` синхронизированы; `legacy-library` — архив библиотечной ветки.

## Ограничения
- Межпроцессной блокировки repair нет (только in-process mutex); stale `.fawusk-unpack-*` после жёсткого kill не подчищаются; TOCTOU pack проверен аудитом, без детерминированного теста гонки.
- Linux-бинарник кросс-компилирован, на реальном Linux не запускался.
