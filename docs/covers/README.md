# Обложки релизов Fawusk

Единый образец — `RELEASE_COVER_BETA11.png` (Beta 1.1 / Engine 2.0.1).
Все обложки релизов начиная с Beta 2 (включая Beta 8) собраны под этот макет: тёмно-синяя панель слева, синий квадрат-логотип `F.` с белой рамкой, белая карточка release notes справа, шесть пунктов с голубыми бейджами, три плашки `Tests green`, `FP clear`, `EICAR 100`.

## Правила

- Обложки и иконки делаются только кодом (Pillow); готовые сгенерированные картинки не используются.
- Текст обложки — только на английском, независимо от языка интерфейса.
- Размер: 1600×900 PNG (RGB).
- Первая строка тела GitHub-релиза — ровно один HTML `<img>` с raw-URL обложки.
- Пример и метаданные всех текущих релизов — в `scripts/make_release_cover.py`.

## Генерация

```powershell
# все обложки Beta 2–8.1 в docs/covers
python -X utf8 scripts/make_release_cover.py

# только выбранные релизы
python -X utf8 scripts/make_release_cover.py --only beta5

# проверка макета на образце Beta 1.1 (во временную папку, не перезаписывая образец)
python -X utf8 scripts/make_release_cover.py --only beta11 --out-dir %TEMP%\cover_check
```

Для нового релиза добавьте запись в `RELEASES` и имя файла в `names` внутри скрипта.
- `RELEASE_COVER_BETA7.png` — Fawusk Beta 7 / Engine 4.2.0: compact CLI, faster engine and EXE viewer (canonical Beta 1.1 template, 1600x900, English only).
- `RELEASE_COVER_BETA7_1.png` — Fawusk Beta 7.1 / Engine 4.2.1: bugfix release — CLI safety, stable 4.2.1 engine, update prompt focus (canonical Beta 1.1 template, 1600x900, English only).
- `RELEASE_COVER_BETA8.png` — Fawusk Beta 8 / Engine 4.3.0: faster startup, What's new, PE as folder, fixes (canonical Beta 1.1 template, 1600x900, English only).
- `RELEASE_COVER_BETA8_1.png` — Fawusk Beta 8.1 / Engine 4.3.0: update dialog fix and clean process name (canonical Beta 1.1 template, 1600x900, English only).

- `RELEASE_COVER_BETA9.png` — Beta 9 / Engine 4.4.0, MegaPatch I (канонический шаблон Beta 1.1, только английский, 1600×900).
