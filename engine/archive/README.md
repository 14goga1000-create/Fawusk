# engine/archive — FAWARC01 archive layer (v1.0.0)

Independent, stdlib-only archive layer on top of `engine` (FAWENG01/FE1). Own format `FAWARC01` v1; no external dependencies, no Fawusk integration, no network/execution.

## Format (little-endian)
- **Header** 32 B: magic `FAWARC01` (8), version u16=1, flags u16=0, headerSize u32=32, engineBlockSize u32, engineLevel u8, reserved[7], CRC32(header[:28]) at [28:32].
- **Payload**: one FAWENG01 container (offset 32, length from footer) holding concatenated raw bytes of file entries in canonical order; directories/empty files consume zero bytes.
- **Index** immediately after payload: entryCount u32; per entry: flags u8 (bit0 = directory), pathLen u16, path UTF-8 bytes, size u64, dataOffset u64, mtime UnixNano i64, mode u32 (perm), SHA-256 [32] (files; zero for dirs). Entries are strictly sorted by path; offsets are canonical contiguous; duplicates and file/dir path conflicts are rejected.
- **Footer** 56 B at EOF: magic `FAWEND01` (8), version u16=1, flags u16=0, indexOffset u64, indexLength u64, payloadLength u64, totalData u64, entryCount u32, indexCRC32 u32, CRC32(footer[:52]) u32.
All metadata is checksummed; payload blocks are protected by FAWENG01 CRCs and whole-stream SHA-256; `Archive.Verify` additionally checks every entry SHA-256/size.

## API (`package archive`, import `engine/archive`)
- `Pack(w io.Writer, roots []string, opts Options) error` — deterministic sorted streaming pack of files/directories; entry paths are root base names plus relative clean slash paths. `Options{Engine lawo.Options, MaxEntries, MaxTotalSize, MaxFileSize, MaxPathLen}` with defaults `DefaultMaxEntries=100000` (hard `1000000`), `DefaultMaxTotalSize=1 TiB`, `MaxPathLen=4096`, `MaxFileSize=MaxTotalSize`.
- `Open(path string) (*Archive, error)` / `OpenReaderAt(io.ReaderAt, size int64) (*Archive, error)` — validates header/index/footer CRCs, canonical order/offsets, bounds and path safety without decompressing payload.
- `Archive.Close`, `Entries() []Entry`, `Entry(path)`, `WriteEntry(w io.Writer, path) error`, `Verify() error`, `ExtractTo(dst string, ExtractOptions) error`.
- `Entry{Path, Size, DataOffset, Mode, ModTime, IsDir, SHA256}`.
- `Selector{Names, Prefixes, Dirs []string}` (empty selector = all; exact names, raw path prefixes, directory path + children) and `ExtractOptions{Selector, Overwrite bool}`. `ExtractTo` returns `ErrNotFound` if nothing matches and `ErrExists` when a target exists unless `Overwrite`.
- Sentinels: `ErrCorrupt`, `ErrUnsafePath`, `ErrUnsupported`, `ErrLimit`, `ErrExists`, `ErrNotFound`, `ErrInvalidOption`.

## Security / limits
- Archive paths must be relative slash-separated, no leading/trailing slash, backslash, colon, NUL/control characters, empty/`.`/`..` components, trailing space/dot components, or Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1..9`, `LPT1..9`, including with extension). Paths are sorted and unique; parent/child file conflicts are rejected.
- Pack refuses symlinks and non-regular/non-directory files (no follow), enforces entry/size/path limits and detects source size changes while streaming.
- Extraction joins below the destination root, rejects destination roots/components/final targets that are symlinks (never follows them), refuses file/dir type collisions, creates parents, writes files cleanly (removes partial on error), preserves perm/mtime; directory times are applied last.
- Bounded reader hard limits on entry count, path length, index size, and file size/offets vs declared total; truncations and CRC/index/footer/payload corruptions return `ErrCorrupt` (or `ErrLimit`/`ErrUnsafePath`).
- The payload offset/range reading uses `lawo.OpenIndexed` so selective extraction and verify operate through FAWENG01 blocks/API; no target entries go through temp files.

## CLI `fawarc` (`go run ./cmd/fawarc ...`)
```
fawarc pack [-level fast|balanced|best] [-block-size N] [-workers N] <archive> <path>...
fawarc unpack [-overwrite] <archive> <dir>
fawarc extract [-overwrite] [-name P]... [-prefix P]... [-dir D]... <archive> <dir>
fawarc list <archive>
fawarc verify <archive>
fawarc version   # fawarc 0.2.0 (FAWARC01 v1)
```
Flags precede positional args. `pack` writes atomically via a temp file and refuses an output inside a packed directory. Exit codes: 0 ok, 1 error, 2 usage. `list` prints tab-separated `type mode size mtime sha256 path` and summary; `verify` prints `OK entries=N total_data=B`.

## Tests
`go test ./archive ./cmd/fawarc` covers roundtrip/determinism, metadata/SHA-256, empty files/dirs and empty-only archives, multi-block/large files, selective extraction by name/prefix/dir, overwrite/conflict, limits, path validation/reserved names, unsafe index rejection, symlinks when supported, truncation/corruption at header/index/footer/payload, CLI pack/list/verify/extract/unpack/version; `go test ./...` runs the full module.


## 1.0.0 (engine 1.0.0 / Fawusk Alpha 0.16)

- Version/README updated to 1.0.0; FAWARC01 v1 and public API unchanged.
- Context wrappers OpenReaderAtContext / (*Archive).WriteEntryContext.
- OpenReaderAt now requires exact ReadAt lengths (readAtFull helper); corrupt/short-read, mutation, truncation, context-cancel and symlink-destination tests added.

## E1-1 (engine 1.0-dev)

- Добавлен временный stdlib-шов rchive/internal/compat (SHA256/CRC32/hex/LE uint) для последующей замены на engine/internal/{checksum,encode}; инвентаризация — v/STDLIB_V1.md. Публичный API FAWARC01 v1 без изменений.
