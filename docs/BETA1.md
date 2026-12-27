# Fawusk alpha 0.25 — пре-версия беты и путь к Beta 1

**Alpha 0.25 (Engine 1.5.0) — пре-версия беты.** Основные блокеры Beta 1 закрыты, формат FAW 4 v1 заморожен, функциональность зафиксирована; идёт финальная полировка, тестирование и документация. Beta 1 уже близко.

## Готово в alpha 0.25
- **FAW 4 v1:** Zstd/LZMA2/auto, scrypt KDF (RFC 7914, 32 МиБ) по умолчанию + чтение старых PBKDF2-архивов, AES-256-GCM, Reed–Solomon 1–5%, тома, fsync по умолчанию, межпроцессный lock ремонта и очистка stale temp, права/симлинки/mtime.
- **Скорость:** pack ~950 МБ/с, cached extract ~550 МБ/с, streaming ~500 МБ/с; движок 1.5.0 (zstd/xz/LZMA2/FE1/hex/CRC32 и др.).
- **CustomAV v6:** 15 новых детекторов (scripts/PE/ELF/Office), FP-аудит на 450 чистых файлах — 0 findings, EICAR 100, fuzz 8 с × 5 парсеров без падений.
- **CLI (Windows/Linux):** `pack|unpack|list|verify|repair`, `--help/--version`.
- **Engine 1.5.0 facade:** `Inspect`/`Verify` API без распаковки; рефакторинг в `internal/faw4`, `internal/l10n`, `ARCHITECTURE.md`, CI-матрица.
- **UI:** реальный прогресс (`/api/progress` + полоса/скорость/ETA), баннер «alpha 0.25 — пре-версия беты» (RU/EN).

## Что осталось до Beta 1
- Длинные fuzz/soak-кампании; реальный запуск Linux-бинарника на дистрибутивах; `-race` в CI (пока advisory/локально без gcc); Windows GUI smoke/чеклист; подписи/политика SmartScreen; внешний crypto-аудит; финальные user guide/threat model.
## Обратная связь по alpha 0.25
Alpha 0.25 — пре-бета для проверки на копиях важных данных: тестируйте архивы (включая шифрованные с recovery и томами), CLI, обновления и интерфейс. Найденные баги фиксируются до Beta 1.
