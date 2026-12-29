# FAW 5 v1 (Engine 3.0.0, Fawusk Beta 3)

FAW 5 — новый формат Fawusk для контентно-адресуемого хранения файлов блоками.
Он дополняет замороженный FAW 4 v1: старые архивы FAW 1–4 читаются и создаются
как раньше, а FAW 5 даёт дедупликацию одинаковых и частично совпадающих файлов.

> Статус: первая версия формата (v1). Шифрование использует собственные реализации
> AES-256-GCM и PBKDF2-HMAC-SHA256 из `engine`, без внешних библиотек. Независимый
> криптоаудит ещё не проводился. В v1 нет recovery-записей и многотомности.

## Что уже умеет

- Потоковое создание архива (`pack`), чтение каталога (`list`/`Open`), проверка
  (`verify`) и распаковка (`unpack`/`ExtractTo`).
- Контентное разбиение FastCDC: по умолчанию блоки 64 КиБ / 256 КиБ / 1 МиБ
  (минимум / средний / максимум).
- Дедупликация внутри одного архива: одинаковые блоки хранятся один раз, даже если
  они находятся в разных файлах или в разных местах файла. Хеш блока — SHA-256.
- Сжатие каждого уникального блока кодеками `fe1` (собственный LZ + энтропийное
  кодирование), `zstd` или `store`; если сжатие не уменьшает блок, он сохраняется
  как есть.
- Опциональное шифрование всего архива паролем: AES-256-GCM, ключ через
  PBKDF2-HMAC-SHA256 (100 000 итераций, случайная соль 16 байт). Шифруются и
  данные, и метаданные (имена, размеры, даты).
- Имена путей, тип (файл/каталог), права (`os.FileMode` только permission-биты),
  время изменения (секунды + наносекунды) и размер.
- Ссылки (symlink), специальные файлы, hardlink-и и ACL/xattr в v1 не
  поддерживаются: упаковка симлинков отклоняется.

## Раскладка файла

```
[Header 64][CryptoHeader 64, только если включено шифрование]
[уникальные блоки: payload]
[Metadata: manifest + refs + chunk table]
[Trailer 32]
```

### Header (64 байта, little-endian)

| Смещение | Размер | Поле |
|---|---|---|
| 0 | 8 | сигнатура `FAWUSK\r\n` |
| 8 | 1 | версия формата = 5 |
| 9 | 1 | флаги: бит 0 — архив зашифрован; остальные биты должны быть 0 |
| 10 | 1 | кодек по умолчанию: 0 `auto`, 1 `fe1`, 2 `zstd`, 3 `store` |
| 11 | 1 | уровень: 1 `fast`, 2 `balanced`, 3 `best` |
| 12 | 4 | `chunkMin` |
| 16 | 4 | `chunkAvg` |
| 20 | 4 | `chunkMax` |
| 24 | 4 | число записей каталога (`fileCount`, включая каталоги) |
| 28 | 4 | число уникальных блоков (`chunkCount`) |
| 32 | 8 | `rawBytes` — суммарный размер файлов до дедупликации |
| 40 | 8 | `uniqueBytes` — суммарный размер уникальных блоков |
| 48 | 8 | `storedBytes` — суммарный размер payload блоков после сжатия/шифрования |
| 56 | 8 | `indexOffset` — смещение Metadata от начала файла |

### CryptoHeader (64 байта, если установлен бит 0 флагов)

| Смещение | Размер | Поле |
|---|---|---|
| 0 | 16 | соль PBKDF2 |
| 16 | 12 | базовый nonce для AES-GCM |
| 28 | 32 | verifier: HMAC-SHA256(ключ, `"faw5-verifier"`) |
| 60 | 4 | число итераций PBKDF2 (по умолчанию 100 000, допустимо 1 000…10 000 000) |

Nonce блока — базовый nonce, в последние 4 байта которого big-endian записан
индекс блока; для метаданных используется индекс `0xFFFFFFFF`. AAD не применяется.
Неверный пароль определяется по verifier до расшифровки метаданных.

### Metadata

1. **Manifest**: для каждой записи — длина имени `uint16`, имя, тип (`0` файл,
   `1` каталог), `mode uint32`, `mtimeSec int64`, `mtimeNsec uint32`,
   `size uint64`, `firstChunk uint32`, `chunkCount uint32`.
2. **Refs**: последовательность `uint32` индексов блоков; записи ссылаются на
   непрерывный диапазон refs. Файл из нескольких блоков хранит их подряд.
3. **Chunk table**: по 56 байт на уникальный блок — SHA-256 сырого блока (32),
   смещение от начала payload `uint64`, длина сохранённых данных `uint32`,
   исходная длина `uint32`, кодек блока `uint8` (0 `store`, 1 `fe1`, 2 `zstd`),
   7 зарезервированных байт.

В зашифрованном архиве Metadata шифруется целиком одним AEAD-блоком (nonce
`0xFFFFFFFF`), поэтому имена файлов не видны без пароля. В незашифрованном архиве
Metadata и хеши блоков открыты.

### Trailer

Последние 32 байта — SHA-256 всех байтов файла до trailer
(Header + [CryptoHeader] + payload + Metadata в сохранённом виде). Он защищает
структуру и шифротекст от случайного повреждения; для зашифрованных данных
подлинность обеспечивает AES-GCM.

## Ограничения и проверки

- Имена проходят ту же проверку путей, что и остальные форматы: без абсолютных
  путей, `..`, обратных слэшей, управляющих символов и зарезервированных имён.
- `ExtractTo` не перезаписывает существующие файлы без `Overwrite`, не следует по
  symlink-ам и отклоняет опасные пути.
- Размер блока ограничен 16 МиБ; число записей и ссылок ограничено (10 млн / 50 млн).
- `Open` проверяет заголовок, crypto header, trailer и структуру метаданных; полная
  проверка содержимого (`Verify`) читает блоки, сверяет SHA-256, размеры и
  распаковывает их. `Open(name)` проверяет хеши блоков при потоковом чтении.
- Дедупликация работает только внутри одного архива. Глобального хранилища
  блоков и инкрементальных снапшотов в v1 нет (это направление развития FAW 5).

## API (`engine/v2/faw5`)

```go
import "engine/v2/faw5"

// Упаковка:
st, err := faw5.Pack(dst, roots, faw5.DefaultOptions())

// Открытие и чтение:
arc, err := faw5.Open("archive.faw", faw5.OpenOptions{Password: []byte("...")})
entries := arc.Entries()
st = arc.Stats()
rc, err := arc.Open("folder/file.txt")
err = arc.Verify()
err = arc.ExtractTo("dest", faw5.ExtractOptions{Overwrite: false})
```

- `Options{ChunkMin, ChunkAvg, ChunkMax int; Codec Codec; Level Level; Password []byte}`.
- Кодеки: `CodecAuto`, `CodecFE1`, `CodecZstd`, `CodecStore`.
  Уровни: `LevelFast`, `LevelBalanced`, `LevelBest`.
- `Stats{Files, Dirs int; RawBytes, UniqueBytes, StoredBytes, DedupSaved uint64; UniqueChunks int}`,
  где `DedupSaved = RawBytes - UniqueBytes`.
- Ошибки-сентинелы: `ErrPasswordRequired`, `ErrPasswordWrong`, `ErrCorrupt`, `ErrNotFound`.
- `OpenReaderAt(ra, size, opts)` позволяет читать архив из произвольного `io.ReaderAt`.

## CLI и интерфейсы

```sh
# Создать FAW 5 (по умолчанию fe1/auto, уровень 6)
fawusk pack --format faw5 --skip-scan -o backup.faw ./docs

# С шифрованием и выбором кодека/уровня
FAWUSK_PASSWORD='secret' fawusk pack --format faw5 --codec zstd --level 9 -o backup.faw ./docs

fawusk list backup.faw
fawusk verify backup.faw
fawusk unpack -d restored backup.faw
```

CLI выводит после упаковки строку статистики:

```
FAW 5: <files> files, <dirs> dirs; raw <N> bytes, unique <N> bytes, stored <N> bytes, dedup saved <N> bytes
```

- `--codec` для FAW 5: `auto`, `fe1`, `zstd`, `store` (по умолчанию `auto`).
- `--level`: `1`, `6`, `9` (fast / balanced / best).
- `--password` или `FAWUSK_PASSWORD` включает шифрование; без пароля архив открытый.
- `--recovery` и `--volume-mb` для FAW 5 не поддерживаются (только FAW 4).
- В веб-интерфейсе Linux и Windows GUI формат называется `FAW 5 · дедупликация`
  (в API — `faw5`); поле пароля доступно, recovery/тома скрыты.
- CustomAV сканирует FAW 5 так же, как FAW 4: читает каталог и потоково проверяет
  содержимое через `NewFawReader`; `pack` без `--skip-scan` и `unpack` проходят
  проверку.

## Совместимость

- FAW 1–4 читаются как прежде; FAW 4 v1 не изменился.
- FAW 5 v1 — новый формат; Fawusk Beta 2 и более ранние версии его не читают.
- Внешние архиваторы (7-Zip/WinRAR) FAW 5 не поддерживают.
