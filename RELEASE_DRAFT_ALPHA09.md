### Fawusk alpha 0.9 — выборочная распаковка, зашифрованные отчёты CustomAV и удобная работа с файлами

Обновление удобства и стабильности. Сохраняем олдскульный нативный интерфейс, добавляем больше контроля над упаковкой и распаковкой, а также зашифрованный экспорт отчётов антивируса CustomAV.

### Что нового
- Контекстное меню файлов: «Упаковать выбранное», «Распаковать выбранное», «Открыть / Просмотреть», «Свойства» и «Копировать имя».
- Выборочная распаковка отдельных файлов и папок с сохранением структуры и пустых папок.
- Сводка перед упаковкой: выбранные элементы, количество файлов и папок, исходный размер, формат и путь сохранения. Подготовку сводки можно отменить.
- Понятный флажок пропуска CustomAV вместо диалога «Да / Нет». Выключен по умолчанию; включение требует отдельного подтверждения риска.
- Подробный прогресс: текущий этап, время и обработанные байты. Скорость и примерное оставшееся время этапа показываются только при достаточных данных.
- Улучшенное выделение: Ctrl / Shift / Ctrl+A, сохранение выбранных элементов при сортировке и обновлении статуса.
- Отдельные предупреждения для подозрительных признаков, тестовой сигнатуры, неполной проверки и повреждения архива.

### Обновление #1 — CustomAV: зашифрованные отчёты (FAWSEC1)
- В меню (рядом с «Сохранить отчёт CustomAV (JSON)…»): «Сохранить зашифрованный отчёт CustomAV…» (id 1015) и «Открыть зашифрованный отчёт…» (id 1016) с окном ввода пароля `FawuskReportPasswordWindow`.
- CLI: `Fawusk --scan-customav archive.faw --report out.fawsec --report-encrypted` и `Fawusk --decrypt-report out.fawsec [--report-password-stdin]` (пароль через `FAWUSK_REPORT_PASSWORD` или stdin).
- Формат контейнера FAWSEC1: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, ключ через PBKDF2-HMAC-SHA256 (200 000 итераций). Пароль не сохраняется.
- «Открыть зашифрованный отчёт…» расшифровывает только в память и показывает сводку, на диск ничего не пишется, пароль не сохраняется.
- Для новых контейнеров пароль от 8 символов (до 4096 байт); при неверном пароле или повреждённом контейнере — понятная ошибка (CLI код 3). Отчёт до 32 МиБ.
- Обычный JSON-экспорт отчёта и пункт «Сохранить отчёт CustomAV (JSON)…» не изменились.
- Новые строки GUI переведены RU/EN (l10n.go).

### Оптимизация
- Состояния строк CustomAV индексируются и переиспользуются вместо повторного перебора отчёта при отрисовке.
- Оптимизирована обработка большого количества выбранных элементов.
- Ограничена частота уведомлений прогресса при чтении FAW 3.

### Что сохранено
- Переключатель RU / EN.
- Настройки CPU и мягкого бюджета памяти.
- Поддержка FAW 1/2/3 и поддерживаемых вариантов ZIP.
- Очистка собственных временных файлов.
- Нативный интерфейс без эмоджи.
- Формат FAW не изменён.

### Важно
При выборочной распаковке на диск записывается только выбранное, но проверяется весь архив. Угроза или повреждение в невыбранном файле тоже может блокировать результат.

Пропуск CustomAV действует только при создании одного архива. Проверки при открытии и распаковке, а также проверки путей, ссылок, лимитов и целостности остаются включёнными. Статический анализ не гарантирует отсутствие угроз.

GUI-диалог пароля зашифрованного отчёта (`FawuskReportPasswordWindow`, меню 1015/1016) не прошёл автоматическое тестирование — требует ручной проверки на реальной Windows.

Автотесты и сборка — Go 1.27.5 windows/amd64. Windows 10 / 11, x64. EXE не подписан. Тестируйте альфа-версию на копиях важных файлов.

---

### Fawusk alpha 0.9 — selective extraction, encrypted CustomAV reports and easier file handling

Stability and usability update. Keeping the old-school native interface, adding more control over packing and extraction, plus encrypted CustomAV report export.

### What's new
- File context menu: Pack selected, Extract selected, Open/Preview, Properties and Copy name.
- Selective extraction of individual files and folders with structure and empty folders preserved.
- Pre-packing summary: selected elements, file/folder counts, input size, format and destination. Summary preparation can be cancelled.
- Clear Skip CustomAV checkbox replacing the Yes/No dialog. Off by default; enabling requires separate risk confirmation.
- Detailed progress: current stage, time and processed bytes. Rate and approximate remaining stage time shown only after adequate data.
- Improved selection: Ctrl / Shift / Ctrl+A, selection preserved across sorting and status refreshes.
- Separate warnings for suspicious indicators, test signature, incomplete scan and archive damage.

### Update #1 — CustomAV: encrypted reports (FAWSEC1)
- In the menu (next to "Save CustomAV report (JSON)…"): "Save encrypted CustomAV report…" (id 1015) and "Open encrypted report…" (id 1016) with `FawuskReportPasswordWindow` password dialog.
- CLI: `Fawusk --scan-customav archive.faw --report out.fawsec --report-encrypted` and `Fawusk --decrypt-report out.fawsec [--report-password-stdin]` (password via `FAWUSK_REPORT_PASSWORD` env or stdin).
- FAWSEC1 container format: `"FAWSEC1\0" || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag`, key via PBKDF2-HMAC-SHA256 (200,000 iterations). Password is never stored.
- "Open encrypted report…" decrypts only into memory and shows a summary; nothing is written to disk, password is not stored.
- For new containers password is 8+ characters (up to 4096 bytes); wrong password or corrupted container — clear error (CLI code 3). Report up to 32 MiB.
- Ordinary JSON report export and "Save CustomAV report (JSON)…" unchanged.
- New GUI strings translated RU/EN (l10n.go).

### Optimization
- CustomAV row states indexed and reused instead of re-scanning the whole report on redraw.
- Optimized handling of large selections.
- Throttled progress notifications during FAW 3 reads.

### Retained
- RU / EN switch.
- CPU and soft memory budget settings.
- FAW 1/2/3 and supported ZIP variants.
- Own Temp cleanup.
- Native interface without emoji.
- FAW format unchanged.

### Important
On selective extraction only the selected data is written to disk, but the whole archive is still checked. A threat or corruption in an unselected file can also block the result.

Skip CustomAV applies only to creating a single archive. Opening/extraction scans, path/link/quota/integrity checks remain enabled. Static analysis does not guarantee threat absence.

The encrypted report password GUI dialog (`FawuskReportPasswordWindow`, menu items 1015/1016) was not automatically tested — manual testing on real Windows is required.

Autotests and build — Go 1.27.5 windows/amd64. Windows 10 / 11, x64. EXE is unsigned. Test the alpha on copies of important files.
