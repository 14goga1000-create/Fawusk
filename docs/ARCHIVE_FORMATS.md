# Native archive formats (alpha 0.10)

Fawusk opens external archives **inside its own process**. It does not start
WinRAR, 7-Zip, UnRAR, `tar`, `gzip` or any other helper program, and does not
require them to be installed. External formats are read-only: Fawusk creates
FAW and ZIP archives only.

## Detection

The format is detected by content (magic bytes / header checksum) first and by
file extension as a fallback, so a damaged archive still opens as an archive
and shows an honest read error instead of being treated as a plain file.

| Format | Typical extensions | Detection |
|---|---|---|
| FAW 1 / 2 / 3 | `.faw` | `FAWUSK\r\n` signature (unchanged) |
| ZIP | `.zip`, `.jar`, `.apk`, `.xpi`, … | `PK\x03\x04`, `PK\x05\x06`, `PK\x07\x08` |
| RAR 1.5–4.x, RAR 5 | `.rar`, `.part1.rar`, `.part01.rar` | `Rar!\x1a\x07\x00` / `Rar!\x1a\x07\x01\x00` |
| 7z | `.7z`, `.7z.001` | `7z\xbc\xaf\x27\x1c` |
| ISO 9660 | `.iso` | `CD001` at sector 16 (offset 32769) |
| TAR | `.tar` | `ustar` at offset 257 or valid TAR header checksum |
| gzip / bzip2 / xz / zstd | `.gz`, `.tgz`, `.bz2`, `.tbz2`, `.xz`, `.txz`, `.zst`, `.tzst`, `.tar.gz`, … | compression magic bytes |

## What is supported

### RAR (`github.com/nwaples/rardecode/v2`, pure Go)
- RAR 1.5–4.x and RAR 5.x archives, stored and compressed entries (RAR 2.0 /
  2.9 LZ / PPMd / RAR 5 LZ decoders), solid archives.
- Multi-volume archives are followed automatically when the next volume uses
  the usual `.partN.rar` / `.partNN.rar` (or `.rNN`) naming and is present
  next to the opened volume. Opening a later volume directly fails.
- Maximum RAR dictionary size accepted: 1 GiB (`MaxDictionarySize`).
- Entry CRC is verified when the entry stream reaches its end.
- Symlinks / junction / hard-link entries and other reparse entries are
  rejected with an error; they are never extracted as regular files.
- Password-protected archives (encrypted data or encrypted headers) are
  rejected with a clear message; password decryption is not implemented.

### 7z (`github.com/bodgit/sevenzip`, pure Go)
- Copy, LZMA, LZMA2, BCJ/BCJ2, Delta, PPMd, Deflate, BZip2, Brotli, LZ4 and
  Zstandard coders supported by the library.
- Multi-volume archives with the `.7z.001` suffix convention are followed.
- Entry checksums are verified while reading.
- Password-protected archives (encrypted headers or encrypted streams) are
  rejected; password decryption is not implemented.

### ISO 9660 (own reader, `archive_iso.go`)
- ISO 9660:1988 primary volume, including logical block sizes 512–32768.
- Joliet supplementary volume (UCS-2 names, `%/@`, `%/C`, `%/E`) is used when
  Rock Ridge is absent — this keeps long file names from Windows-made images.
- Rock Ridge alternate names (`NM`, including continuation areas `CE`) are
  used when the primary volume carries SUSP `SP` records.
- Multi-extent files are reassembled from their consecutive extents.
- Rock Ridge `SL`/symlink entries are rejected.
- UDF-only images and UDF metadata (an ISO 9660/Joliet part is present in
  ordinary Windows/Linux data ISOs) are not parsed; a pure UDF image fails with
  an unsupported-image error.

### TAR and compressed streams
- TAR (ustar, GNU, PAX; long names via PAX/GNU headers) with the standard
  `archive/tar` reader. Symlinks, hard links and device/FIFO entries are
  rejected.
- `.tar.gz` / `.tgz` / `.tar.xz` / `.tar.bz2` / `.tar.zst` (compression is
  detected from the payload, not from the name) are listed and unpacked as
  the TAR inside.
- gzip, bzip2, xz and zstd as well as their TAR payloads are decoded
  natively (`compress/gzip`, `compress/bzip2`, `github.com/ulikunitz/xz`,
  `github.com/klauspost/compress/zstd`).
- A compressed non-TAR payload (for example `notes.txt.gz`) is exposed as one
  entry named after the archive file without the compression suffix
  (`notes.txt`). Its size is shown as `—` until unpacked because the gzip
  trailer is not trusted as a catalogue size.

## Safety rules shared by all formats

Every entry goes through the same checks as ZIP/FAW before any byte reaches
the destination or the scanner:

- Path normalisation: backslashes become `/`, `.`/empty segments are dropped;
  absolute paths (`/…`), `..` traversal and drive/colon names are rejected by
  `safeName`. Windows reserved names (`CON`, `NUL`, `COM1`, …), trailing dots
  or spaces, control characters and over-long paths are rejected.
- Duplicate or case-conflicting names, a file used as a folder, links and
  special files are rejected.
- Quotas: at most 100,000 entries, 8 GiB per file, 20 GiB uncompressed total,
  bounded directory metadata (64 MiB) and catalogue name budgets.
- Streams whose declared size is unknown are limited to 8 GiB while reading;
  declared sizes are counted against the total before extraction.
- Declared-size formats verify the number of produced bytes against the
  catalogue; a mismatch is an error, not a silently truncated file.
- Extraction is staged in a temporary directory and published only after
  every entry has been decoded and CustomAV has permitted the operation.
- CustomAV scans external archives through the same extraction sink as
  FAW/ZIP, so every entry of a RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd archive is
  analysed by the same rules, quotas and `coverage` accounting. The report's
  `container_format` is `rar`, `7z`, `iso`, `tar`, `gzip`, `bzip2`, `xz` or
  `zstd` accordingly.
- Selective extraction and selected-entry preview work for external
  formats: only the chosen entry is written, while sequential formats
  (RAR/TAR/compressed streams) are still decoded in order so solid archives
  and checksums stay correct.

## Limits and known gaps

- **Read-only**: RAR, 7z and ISO cannot be created or modified by Fawusk.
- **Passwords**: encrypted RAR/7z archives and encrypted ZIP entries are
  rejected. Archive encryption is planned for a later version.
- **Nested archives in CustomAV**: archives *inside* a ZIP/FAW (and inside
  other archives) are still limited by the CustomAV engine: nested RAR/7z/
  TAR/gzip/bzip2/xz are reported as `nested_container_unsupported`, nested
  ZIP/FAW over 16 MiB as `nested_archive_over_limit`. Opening such an archive
  directly (top level) does scan its contents natively.
- **RAR multi-volume** requires the volumes to follow the standard naming
  convention and be present; missing or renamed volumes fail with a read
  error.
- **ISO/UDF**: audio/video ISOs with only a UDF filesystem are not parsed.
- **Preview**: the safe preview list (images, media, text, PDF, Office
  documents) and its restrictions are unchanged; other entries must be
  extracted to the new folder first. Files are never executed automatically.
- **Damaged data** (CRC mismatch, truncated stream, corrupt catalogue)
  produces an explicit error and makes the CustomAV scan incomplete; such an
  archive never becomes green.

## Third-party components

See [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) and `docs/licenses/`
for the licences of the pure-Go readers. They are statically linked into the
EXE; no external executable or DLL from WinRAR/7-Zip is used or redistributed.
