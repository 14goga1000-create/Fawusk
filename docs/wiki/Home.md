# Fawusk Wiki (черновик к v1.0)

Fawusk — архиватор для Windows и Linux на собственном движке Engine, без сторонних библиотек сжатия.

## Разделы
- **Установка**: Windows portable/setup, Linux tar.gz/installer.run, RPM для Red OS / Alt Linux / Astra Linux.
- **Форматы**: FAW 5 v5 (заморожен в Beta 10), FAW 4/3/2/1, ZIP, чтение RAR/7z/ISO/TAR/GZ/BZ2/XZ/ZST.
- **CLI**: лёгкий `fawusk-cli` (FAW 5 + ZIP, быстрый режим) и полный CLI основной программы.
- **Просмотр EXE**: встроенный просмотр структуры PE как папки (разделы, импорт, экспорт, версия, строки).
- **CustomAV**: статическая проверка при открытии/создании архива; не заменяет антивирус.
- **Безопасность**: лимиты распаковки, path safety, пароли FAW 5 (AES-256-GCM + PBKDF2), честные ограничения.
- **Релизы**: Beta 10 — финальная бета; далее RC1/RC2 и v1.0.
- **Разработка**: код в `cmd/fawusk`, движок в `engine/`, тесты и CI.

## Полезные ссылки
- Репозиторий: https://github.com/14goga1000-create/Fawusk
- Релизы: https://github.com/14goga1000-create/Fawusk/releases
- Карта проекта: `Map.md` в корне репозитория.
