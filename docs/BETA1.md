# Fawusk alpha 0.26 — Pre-Beta 2: всё необходимое для Beta 1

**Alpha 0.26 (Engine 1.6.0) — пре-бета 2.** Закрыты остатки, которых не хватало для настоящей беты: ускорены scrypt и шифрованная упаковка/распаковка, расширены fuzz/soak-кампании, автоматизирован Windows GUI smoke, написана полная документация (руководство, CLI, безопасность/threat model, QA-чеклист, производительность).

## Что добавлено/улучшено в 0.26
- **Ускорение scrypt** (свой Salsa20/8 core с развёрнутыми раундами, `faw4_scrypt.go`; RFC 7914 векторы PASS, формат/параметры прежние): KDF ~57 мс (было ~70–90). Итог: encrypted pack **340–465 МБ/с** (72–98 мс), encrypted unpack **246–286 МБ/с** (117–136 мс); unencrypted pack ~861, cached unpack ~492, streaming ~459–490, large-file ~592 МБ/с.
- **Fuzz/soak QA:** 6 native fuzz-целей `internal/faw4` (Catalogue 703k/30с, Password 73k/30с, ReadArchive 24k/30с, RecoveryRecord 1,31 млн/25с, NamesPaths 1,55 млн/20с, KDFParams 252k/20с — 0 падений/паник/OOM/hang); engine fuzz 25с × 5 парсеров (LZMA2/LZMA1/xz/AV/pattern) PASS; soak (`FAW_FAW4_SOAK=1`): 128 МиБ streaming, 65 томов, 5 циклов encrypted+recovery+volumes+wrong-password — OK.
- **Engine 1.6.0:** `sys` без `io/fs` (FileMode/FileInfo/DirEntry/ModePerm напрямую `os`, ABI сохранён); остальные оптимизации движка и 30–60-секундные fuzz-кампании по парсерам — честно не закрыты.
- **QA:** автоматизированный `scripts/windows_gui_smoke.ps1` (главное окно → диалог настроек по WM_COMMAND 1014 → закрытие → корректный выход) — PASS на Windows; `scripts/linux_selftest.sh` для реального Linux CLI-прогона (пароль+recovery+тома+симлинк) — подключён в CI Ubuntu; Windows GUI smoke — в CI (advisory).
- **Документация:** `docs/USER_GUIDE.md`, `docs/CLI.md`, `docs/SECURITY.md` (threat model + крипто), `docs/QA_CHECKLIST.md`, `docs/PERF.md`; README/CHANGELOG/`docs/TESTING.md`.
- **Веб-UI:** баннер/модалка «alpha 0.26 — пре-бета 2» (6 готово / 2 в работе / 1 осталось; 23/23 headless-проверок).

## Что осталось до Beta 1
- Внешний криптоаудит (свой scrypt проверен RFC-векторами/фуззингом, но без внешнего аудита; старые PBKDF2-архивы слабее новых).
- Подпись сборок и политика SmartScreen.
- Реальные прогоны: Linux-дистрибутив (скрипт/CI), чистая Windows VM, `-race` в CI (advisory, локально нет gcc/cgo), длинные 60с+ fuzz/soak.
- Остальное (формат FAW 4 v1, scrypt/fsync/локи, CLI, CustomAV v6, архитектура, документация) — готово.
