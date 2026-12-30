# FAW 5 v5 (Engine 4.4.0, Fawusk Beta 10 — формат заморожен)

FAW 5 — контейнер с контентными блоками (content-defined chunks) и дедупликацией внутри архива. Версия формата — **5**; архивы, созданные в Beta 3/4 без recovery и без разбиения на тома, остаются полностью совместимыми. Beta 5 добавляет **многотомные архивы `.faw.001…`** и **recovery-записи**. Beta 9 не меняет формат FAW 5: добавлены публичные типы/алиасы в Engine 4.4.0 и ускорено потоковое чтение store-блоков. Текущий код: `engine/faw5/` (API `engine/v2/faw5`).

## Возможности

- FastCDC-чанкинг: по умолчанию min/avg/max = 64 КиБ / 256 КиБ / 1 МиБ (настраивается `ChunkMin`, `ChunkAvg`, `ChunkMax`, максимум 16 МиБ на chunk).
- Дедупликация: одинаковые chunk-и внутри одного архива хранятся один раз; в открытом виде ключ — SHA-256, в зашифрованном — keyed HMAC-SHA256 (флаг `keyedDedup`, чтобы не раскрывать SHA-256 открытого текста). `Stats` показывает raw/unique/stored bytes, `UniqueChunks`, `DedupSaved`.
- Сжатие каждого chunk: `fe1` (собственный движок), `zstd` (собственный), `store`; при отсутствии выигрыша автоматический fallback в `store`. Режим `auto` использует FE1.
- Шифрование: AES-256-GCM (собственная реализация) для payload и метаданных, PBKDF2-HMAC-SHA256 (100 000 итераций, 16-байтовая соль), 12-байтовая база nonce; имена, размеры, режимы и mtime в зашифрованном архиве тоже зашифрованы.
- Метаданные: имя (POSIX-путь), тип файл/папка, `mode.Perm()`, mtime (сек + наносекунды), размер, диапазон chunk-ссылок; SHA-256 каждого уникального chunk-а; опционально recovery-секция.
- Многотомность: `.faw.001`, `.faw.002`, …; открытие по base, `.001` или любому тому; `Options.VolumeSize` (по умолчанию 64 МиБ, допустимо 256 Б…1 ТиБ).
- Recovery: `Options.RecoveryPercent` 0..5; хвост с дубликатом заголовка/крипто-заголовка, дубликатом метаданных, таблицей parity-блоков и XOR parity; footer `FAW5REC1`.

## Формат (сводка)

### Заголовок (64 байта)

| Смещение | Размер | Поле |
|---:|---:|---|
| 0 | 8 | `FAWUSK\r\n` |
| 8 | 1 | версия = 5 |
| 9 | 1 | флаги: bit0 encrypted, bit1 keyed dedup, bit2 recovery |
| 10 | 1 | codec (0 auto/1 FE1/2 Zstd/3 store) |
| 11 | 1 | level (1 fast/2 balanced/3 best) |
| 12 | 4 | chunkMin (LE) |
| 16 | 4 | chunkAvg |
| 20 | 4 | chunkMax |
| 24 | 4 | fileCount |
| 28 | 4 | chunkCount |
| 32 | 8 | rawBytes |
| 40 | 8 | uniqueBytes |
| 48 | 8 | storedBytes |
| 56 | 8 | indexOffset |

### Раскладка

```
[Header 64]
[CryptoHeader 64, только encrypted: salt16, nonceBase12, verifier32, iterations u32]
[уникальные chunk payloads: сжатые и/или зашифрованные GCM]
[metadata: manifest + refs u32 + chunk table 56*N]
[recovery tail, если flagRecovery: dup header(+crypto), dup metadata, parity table + parity data, footer FAW5REC1 64]
[SHA-256 trailer 32: header [+ crypto] + metadata]
```

Chunk table entry — 56 байт: `sha256[32]`, `offset u64`, `storedLen u32`, `rawLen u32`, `codec u8` (0 store/1 FE1/2 zstd), 7 резервных байт. Manifest-запись: `nameLen u16`, имя, тип u8 (0 файл/1 папка), mode u32, mtimeSec i64, mtimeNsec u32, size u64, firstChunk u32, chunkCount u32; далее refs (u32 на каждый chunk-ссылку) и chunk table. SHA-256 trailer защищает заголовок, crypto-заголовок и метаданные; целостность payload проверяется при чтении/`Verify` по SHA-256 chunk-ов (и GCM-тегу в зашифрованном режиме).

### Recovery-секция (Beta 5)

При `RecoveryPercent > 0` после основных данных и метаданных пишутся:

1. дубликат заголовка (и crypto-заголовка, если архив зашифрован);
2. дубликат метаданных (manifest + refs + chunk table);
3. таблица parity-блоков (записи по 24 байта: `firstChunk`, `chunkCount`, `dataOff`, `dataLen`) и XOR parity-блоки;
4. footer 64 байта с магией `FAW5REC1`, версией 1, процентом, размерами/смещениями секций и числом parity-блоков.

XOR parity позволяет восстановить **один** повреждённый chunk в группе; при двух повреждённых chunk-ах в одной группе восстановление возвращает `ErrCorrupt`. При повреждении заголовка/метаданных используются дубликаты из recovery-секции. Запись восстановленного архива атомарная (temp + rename); при ошибке исходник не меняется. `Verify` и `Open` учитывают `mainSize` без recovery-хвоста.

### Многотомность

Архив пишется целиком, затем режется на части `base.001`, `base.002`, …; том — просто последовательные байты архива, каждый со своим размером (последний может быть меньше). Открытие собирает тома по порядку; base без файла, но с существующим `base.001`, тоже распознаётся. Многотомные наборы поддерживаются для plain/encrypted, recovery, `UpdateFile`, `RecoverFile`, `ExtractTo`, `Verify` и `facade.Convert`.

## Go API (`engine/v2/faw5`)

```go
type Options struct {
    ChunkMin, ChunkAvg, ChunkMax int
    Codec Codec          // CodecAuto, CodecFE1, CodecZstd, CodecStore
    Level Level          // LevelFast, LevelBalanced, LevelBest
    Password []byte
    VolumeSize uint64    // 0 — один файл; иначе размер тома в байтах
    RecoveryPercent int  // 0..5
}
type OpenOptions struct { Password []byte }
type Entry struct { Name string; IsDir bool; Size uint64; Modified time.Time; Mode os.FileMode }
type Stats struct { Files, Dirs int; RawBytes, UniqueBytes uint64; UniqueChunks int; StoredBytes, DedupSaved uint64 }
type RecoveryStats struct { RepairedChunks int; RepairedBytes uint64; ParityBlocksUsed int; MetadataRecovered bool; OutputBytes uint64 }

func DefaultOptions() Options
func Pack(dst io.Writer, roots []string, opts Options) (Stats, error)
func PackVolumes(base string, roots []string, opts Options) (Stats, []string, error)
func VolumePaths(base string, count int) []string
func VolumeCount(base string) int
func IsVolumePath(path string) bool

func Open(path string, opts OpenOptions) (*Archive, error)
func OpenReaderAt(ra io.ReaderAt, size int64, opts OpenOptions) (*Archive, error)
func (a *Archive) Entries() []Entry
func (a *Archive) Entry(name string) (Entry, bool)
func (a *Archive) Stats() Stats
func (a *Archive) Open(name string) (io.ReadCloser, error)
func (a *Archive) Verify() error
func (a *Archive) ExtractTo(dst string, opts ExtractOptions) error
func (a *Archive) Close() error

func (a *Archive) HasRecovery() bool
func (a *Archive) RecoveryPercent() int
func (a *Archive) Recover(dst io.Writer) (RecoveryStats, error)
func RecoverFile(path string, opts ...OpenOptions) (RecoveryStats, error)
func (a *Archive) Update(dst io.Writer, changes []Change, opts UpdateOptions) (UpdateStats, error)
func UpdateFile(path string, changes []Change, openOpts OpenOptions, opts UpdateOptions) (UpdateStats, error)
```

`ChangeKind`: `ChangeAdd`, `ChangeReplace`, `ChangeDelete`, `ChangeRename`; `Change{Kind, Path, Source, NewName}`. `UpdateOptions{ChunkMin, ChunkAvg, ChunkMax, Codec, Level, RecoveryPercent, VolumeSize}`; `RecoveryPercent=0` — сохранить исходный, `1..5` — задать, `<0` — отключить; `VolumeSize=0` — сохранить исходный размер томов. `UpdateFile` возвращает `UpdateStats{Stats, ReusedChunks, NewChunks, RemovedChunks}` и атомарно пересобирает одиночный файл или набор томов с backup/rollback.

`ExtractOptions{Limits archive.ExtractLimits, Overwrite bool}`, лимиты по умолчанию: 100 000 файлов, 64 ГиБ всего, 16 ГиБ на файл, глубина 64. Ошибки-сентинелы: `ErrPasswordRequired`, `ErrPasswordWrong`, `ErrCorrupt`, `ErrNotFound`, `ErrNoRecovery`, `ErrLimit`.

## CLI

```powershell
# многотомный архив с recovery
fawusk.exe pack --format faw5 --level 6 --volume-mb 64 --recovery 3 -o backup.faw .\data

# список/проверка/распаковка по базе или .001
fawusk.exe list backup.faw
fawusk.exe verify backup.faw
fawusk.exe unpack backup.faw -d .\restore

# исправление повреждённого архива или томов
fawusk.exe repair backup.faw

# обновление многотомного набора
fawusk.exe update backup.faw --add docs\new.txt --delete old.txt

# конвертация в многотомный FAW 5 с recovery
fawusk.exe convert source.zip out.faw --to faw5 --volume-mb 64 --recovery 2
```

Для зашифрованного FAW 5 используется `--password` или `FAWUSK_PASSWORD` (в `list`, `verify`, `unpack`, `update`, `repair`, `convert`). Web UI: `pack` передаёт `format=faw5` с `recovery`, `volume_mb`, `password`; `POST /api/update` редактирует FAW 5 (add/replace/delete/rename); `POST /api/open`, `/api/unpack` понимают `.001` и многотомные наборы.

## Ограничения

- Нет symlink/hardlink/ACL/xattr/sparse; специальные файлы и symlink при упаковке отклоняются.
- Нет Fawusk Backup-снимков; дедупликация работает внутри одного архива.
- Recovery — XOR parity, а не Reed–Solomon: один битый chunk на группу.
- Нет внешнего криптоаудита; AES-GCM/PBKDF2 реализованы в движке и тестировались собственными тестами.
- Формат FAW 5 не читается архиваторами Beta 2 и старше; FAW 4 v1 заморожен и совместим с Beta 1–5.
