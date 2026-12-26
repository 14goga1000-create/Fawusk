# FAW 4 format — alpha 0.18

FAW 4 is the successor of FAW 3 in the same `FAWUSK\r\n` family. It adds:

- solid blocks with a selectable codec: **Zstandard** (fast), **LZMA2 inside XZ** (maximum compression), or **auto** (compress every block with both and keep the smaller result);
- optional password encryption of **both data blocks and the catalogue** with AES-256-GCM and PBKDF2-HMAC-SHA256;
- optional **Reed–Solomon recovery record** (1–5 % redundancy, 64 KiB slices) with in-place repair;
- optional **multi-volume splitting** (`name.faw.001`, `name.faw.002`, …) with transparent joined reading;
- Unix mode bits, mtime and symbolic links stored as entry metadata.

Magic is the same 8 bytes as FAW 1–3 (`46 41 57 55 53 4B 0D 0A`), followed by `uint16 LE = 4` at offset 8. FAW 1/2/3 readers keep working; FAW 4 is the default for format token `faw` and `faw4`, while explicit `faw3` still produces legacy FAW 3 archives.

All fixed-width integers are little-endian. `U` means unsigned LEB128 (uvarint). Times are Unix seconds, zig-zag encoded as `U`. Limits inherited from the app: 100 000 entries, 8 GiB per file, 20 GiB total raw data, 16 MiB total name bytes, 3 000 bytes per name, at most 4 096 volumes.

## 1. Logical stream and volumes

The archive is a byte stream:

```
[Header 128] [Data block 0] ... [Data block N-1] [Catalogue frame] [Recovery record?] [Trailer 128]
```

Without volumes this is one file `name.faw`. With `--volume-size` / `VolumeSize` the stream is cut at exactly that many bytes into `name.faw.001`, `name.faw.002`, …; every volume except the last has exactly `VolumeSize` bytes. The logical stream is the concatenation of the volumes.

Reading resolves:

- `name.faw.001` directly → joins consecutive `.001`, `.002`, … until the first missing number;
- `name.faw` when the file does not exist but `name.faw.001` exists → uses the volume set;
- otherwise the path is treated as a single archive file.

Only consecutive numbering is supported. A missing middle volume truncates the logical stream and the archive fails validation. Volumes are not independent archives; each piece alone is not readable.

The packer writes one temporary archive incrementally (bounded RAM, parallel block pipeline) and then, in volume mode, stream-copies it into temporary volume files of the requested size and publishes them. Peak disk usage is therefore about twice the archive size in volume mode. Existing outputs (including any `name.faw.NNN` or a stale extra volume) are never overwritten.

## 2. Header — 128 bytes

| Offset | Size | Field |
|---|---|---|
| 0 | 8 | magic `FAWUSK\r\n` |
| 8 | 2 | version = 4 |
| 10 | 2 | header length = 128 |
| 12 | 2 | flags: bit 0 = encrypted, bit 1 = recovery record present |
| 14 | 1 | codec hint (0 auto, 1 zstd, 2 lzma2); informational only |
| 15 | 1 | reserved (0) |
| 16 | 4 | solid block raw size: 4 MiB, 8 MiB or 16 MiB |
| 20 | 4 | PBKDF2 iterations (0 if unencrypted; default 600000) |
| 24 | 16 | PBKDF2 salt (zero if unencrypted) |
| 40 | 8 | random base nonce (zero if unencrypted) |
| 48 | 76 | reserved (0) |
| 124 | 4 | IEEE CRC-32 over bytes 0..123 |

The header deliberately does **not** store entry count, file names or total file sizes. In an encrypted archive those live only in the encrypted catalogue. The header still exposes block size, codec hint, encryption/recovery flags and PBKDF2 parameters.

## 3. Data blocks

Raw bytes of all regular files are concatenated in catalogue entry order (directories and symlinks contribute no bytes). The stream is cut into solid blocks of the header block size; the last block may be shorter. Small files share a block and a file may span blocks.

Each stored block is one frame:

1. the raw block is compressed with the selected codec: `0` = stored raw (compression did not shrink it), `1` = Zstandard frame, `2` = XZ stream with LZMA2; compression is chosen per block, so `auto` can mix Zstandard and XZ blocks inside one archive;
2. if the archive is encrypted, the compressed payload is sealed with AES-256-GCM (ciphertext + 16-byte tag);
3. the resulting bytes are written contiguously starting at offset 128.

There is no plaintext block header. Stored size, raw size, codec and the SHA-256 of the raw (decompressed) block live in the catalogue. Block offsets are implicit prefix sums of stored sizes. In encrypted archives the stored size of block `i` is `len(compressed payload) + 16`.

Compression runs in a bounded worker pool; workers encode blocks in parallel and the writer emits results in block order. Zstd quality is derived from the level: 1–3 fastest, 4–6 default, 7–9 best. XZ writer uses the engine defaults.

## 4. Catalogue

The raw catalogue is serialized, then Zstandard-compressed if that makes it smaller (codec byte 0 = raw, 1 = zstd), then encrypted as one GCM frame if the archive is encrypted, and written right after the last data block.

Raw catalogue layout:

- 8-byte magic `FW4CAT01`
- `U` total raw file bytes
- `U` block count (= `ceil(total / blockSize)`, 0 for an empty payload)
- for each block: `U` stored size, `U` raw size, 1-byte codec, 32-byte SHA-256 of raw block bytes
- `U` entry count
- for each entry:
  - 1-byte kind: 1 = directory, 2 = regular file, 3 = symbolic link
  - `U` name length + UTF-8 name (same path safety rules as FAW 3: no traversal, absolute/device names, ADS, invalid UTF-8, duplicate case-insensitive paths, etc.)
  - `U` zig-zag mtime (Unix seconds)
  - `U` Unix mode bits (permission bits 0..0777 plus setuid/setgid/sticky)
  - kind 2: `U` file size + 32-byte SHA-256 of file bytes
  - kind 3: `U` target length + link target bytes

Regular file positions are implicit prefix sums of file sizes in entry order; entries must sum exactly to total raw bytes, block raw sizes must cover the same total, and block stored sizes must end exactly at the catalogue offset. Catalogue raw/stored size is capped at 64 MiB and decoding is cap-limited.

Directory entries have no content. Regular files are verified against their SHA-256 after extraction. Symlink entries have no content stream.

## 5. Trailer — 128 bytes

The trailer is the last 128 bytes of the logical stream (last volume).

| Offset | Size | Field |
|---|---|---|
| 0 | 8 | magic `FAW4TRL1` |
| 8 | 8 | catalogue offset |
| 16 | 8 | catalogue stored size (includes 16-byte GCM tag if encrypted) |
| 24 | 8 | recovery offset (0 if none) |
| 32 | 8 | recovery stored size (0 if none) |
| 40 | 4 | catalogue codec (0 raw, 1 zstd) |
| 44 | 20 | reserved (0) |
| 64 | 32 | SHA-256 over `header(128) || catalogue stored bytes || trailer[0:64]` |
| 96 | 28 | reserved (0) |
| 124 | 4 | IEEE CRC-32 over bytes 0..123 |

When a recovery record is present, `recoveryOffset + recoveryStored == trailerOffset`; the catalogue ends at `recoveryOffset`. Without recovery the catalogue ends at `trailerOffset`. The trailer is not encrypted and not covered by the recovery record; its CRC and reserved fields are validated.

## 6. Password encryption

Parameters:

- KDF: PBKDF2-HMAC-SHA256, **600000 iterations** default (stored in header, reader accepts 1 000…5 000 000), 32-byte key, 16-byte random salt from `crypto/rand`;
- cipher: AES-256-GCM, 12-byte nonce, 16-byte tag appended to the ciphertext, no nonce reuse;
- nonce for a frame = 8-byte random base nonce from header followed by 4-byte little-endian counter;
- counter = data block index (0…N-1) for block frames; `0xFFFFFFFF` for the catalogue frame;
- AAD = full 128-byte header + 1-byte frame type (1 = data block, 2 = catalogue) + 4-byte little-endian counter.

Both every data block and the whole catalogue are encrypted. Without the password nothing in the archive reveals file names, directory structure, symlink targets, modes, mtimes, per-file sizes or file contents; listing fails with `errArchivePasswordRequired` (`Архив защищён паролем: введите пароль`). A wrong password fails GCM authentication of the catalogue and returns `errWrongArchivePassword` (`Неверный пароль архива`). Both are sentinel errors and work with `errors.Is`; messages are not wrapped with extra detail.

What still leaks in encrypted mode: archive and volume sizes, block size/code, flags, PBKDF2 parameters, catalogue stored size, recovery record size, and approximate number of 64 KiB archive slices. The unencrypted trailer still has a plain SHA-256 over the header and encrypted catalogue bytes (it is an integrity check, not a password oracle).

Open an encrypted archive with a context carrying the password:

```go
ctx := withFAW4Options(ctx, faw4Options{Password: pw})
entries, err := scanArchive(ctx, path, nil)
```

### Honest crypto limitations

- PBKDF2-HMAC-SHA256 is used because it is in the Go standard library; it is **not memory-hard** like Argon2id and offers less resistance to GPU/ASIC cracking for weak passwords. 600000 iterations is a work factor, not a strength guarantee.
- There is no separate password verifier; wrong password and a forged/replaced encrypted catalogue can both fail as `errWrongArchivePassword`. The 128-byte header/trailer are not encrypted.
- There is no key commitment or password change without repacking. Losing the password loses the data.
- Unencrypted FAW 4 archives are checksummed (CRC-32, SHA-256) but not authenticated; they can be modified by anyone.

## 7. Recovery record

Enabled with `RecoveryPercent` 1…5. It is written after the catalogue and protects the archive bytes from offset 0 up to `recoveryOffset` — i.e. header, all stored data blocks (ciphertext when encrypted) and the stored catalogue. Parity is computed over stored bytes, so repair works without the password even for encrypted archives.

Layout at `recoveryOffset`:

- 64-byte recovery header:
  - `0:8` magic `FAW4REC1`, `8:12` slice size (65536), `12:16` redundancy percent, `16:20` stripe count, `20:24` max data slices per stripe (128), `24:32` protected length (= recoveryOffset), `32:40` metadata length, `40:48` parity bytes, `48:52` CRC-32 of metadata, `52:56` zero, `56:60` CRC-32 of header bytes 0..55, `60:64` zero;
- metadata: for each stripe: `uint32 k`, `uint32 m`, then `k` CRC-32 values of data slices followed by `m` CRC-32 values of parity slices;
- parity slices, `m` slices of 64 KiB for each stripe, contiguous in stripe order.

Slices are 64 KiB; the protected region is zero-padded to a whole slice for CRC and parity. A stripe holds up to 128 data slices, so up to 8 MiB protected data per stripe. For a stripe with `k` data slices, parity count is `m = max(1, ceil(percent * k / 100))` (at most 7 for 5 % and k=128; `k+m <= 256`).

Parity is a systematic Reed–Solomon erasure code over GF(256) with primitive polynomial `0x11d`. Parity is a Cauchy matrix `C[j][i] = 1 / (j XOR (m+i))`, which is MDS: any `k` of the `k+m` slices are enough to reconstruct the stripe.

`faw4Repair(path)` (and internal `faw4RepairArchive`) reads each stripe, compares CRC-32 of every data and parity slice against metadata, and if a stripe has at most `m` bad slices in total (data + parity), solves the linear system, rewrites the bad data slices (only real bytes for the last partial slice) and recomputes bad parity slices. It works in place on a single archive or across a volume set (each byte patched in the owning volume). It returns the number of repaired slices internally; the public function returns only an error.

Auto-repair while reading (`walkFAW4`/`unpack`/`scanArchive`):

- if the header/catalogue fails validation (CRC, digest, parse, decompression) or a data block fails GCM/decoding/hash, and the archive has a recovery record, the reader calls repair once, reopens the source and retries;
- repair modifies the archive in place, so it needs write permission on the archive/all volumes and intact trailer/recovery metadata;
- a wrong password is never auto-repaired; listing with a wrong password fails cleanly with `errWrongArchivePassword`;
- if repair cannot fix the damage, the original read error is returned.

### Recovery limitations

- Recovery metadata and the trailing 128-byte trailer are **not** protected by parity (only their own CRC-32/checks). Corrupted recovery header/metadata/trailer cannot be repaired automatically or by `faw4Repair`; keep backups if you rely on recovery.
- A stripe tolerates at most `m` erased slices total, counting both corrupted data slices and corrupted parity slices. Damage beyond that fails the stripe.
- CRC-32 locates bad slices by mismatch; a CRC collision could misidentify a slice. Recovery is for accidental corruption/bit rot, not tamper resistance.
- Explicit repair scans the whole protected region. Auto-repair may also scan it once per damaged archive.
- The recovery record adds roughly `percent`% plus metadata/rounding overhead.

## 8. Modes, mtimes and symlinks

Packing uses `Lstat` semantics (`filepath.Walk` + `os.Readlink`), never follows symlinked directories, and rejects special files (device, pipe, socket, Windows junction/reparse points). Each entry stores:

- Unix permission bits plus setuid/setgid/sticky (`os.FileMode` converted to `0..07777`; on Windows Go only exposes the read-only bit/dir bits, so Windows-sourced archives carry simplified modes);
- mtime in Unix seconds;
- for symlinks, the link target string (no data block).

Symlink target policy: backslashes are normalized to `/`; targets must be non-empty, ≤4096 bytes, valid UTF-8, contain no control characters, must not be absolute (`/…`, `C:…`, any `:`), and after resolving relative to the link's directory with `path.Clean` must stay inside the archive extraction root. Escaping or absolute targets are rejected at pack time and again by the catalogue decoder, so such an archive is rejected before extraction.

Extraction:

- regular files are written, timestamped and then chmod-ed best-effort;
- directories get best-effort mtime and chmod (deepest directories last);
- on Unix-like systems symlinks are recreated with `os.Symlink` best-effort (if the filesystem rejects it, the link is skipped, extraction continues);
- on Windows symlink creation is **skipped safely** (creating symlinks requires privileges); the rest of the archive extracts normally;
- chmod on Windows only toggles the read-only attribute as far as Go supports it.

Limitations: hard links, ownership/uid/gid, ACLs, xattrs, symlink mtime and Windows reparse/junction metadata are not stored. Selected single-file preview never creates symlinks and refuses to preview a symlink entry.

## 9. Defaults by compression level

| Level | Block raw size | Default codec (when option is empty) | Zstd quality |
|---|---|---|---|
| 1–4 | 4 MiB | `zstd` | 1–3 fastest, 4 default |
| 5–7 | 8 MiB | `auto` | 5–6 default, 7 best |
| 8–9 | 16 MiB | `auto` | 8–9 best |

Explicit `Codec` (`zstd`, `lzma2`/`xz`, `auto`) overrides the codec choice but keeps the level's block size. `auto` compresses each block with both Zstandard and XZ and stores the smaller; if neither shrinks the block, raw STORE (codec 0) is kept. Levels outside 1…9 are clamped. The codec hint in the header is informational; decoding always uses per-block codec metadata.

## 10. API and integration

Options travel through context so existing entry signatures stay unchanged:

```go
type faw4Options struct {
    Codec           string // "zstd" | "lzma2" | "auto" (empty = level default)
    RecoveryPercent int    // 0..5
    VolumeSize      int64  // bytes, 0 = single file
    Password        string // empty = no encryption
}
func withFAW4Options(ctx context.Context, o faw4Options) context.Context
func faw4OptionsFrom(ctx context.Context) faw4Options
var errArchivePasswordRequired, errWrongArchivePassword error
func packFAW4(ctx context.Context, inputs []string, output string, level int, progress report) error
func walkFAW4(ctx context.Context, p, dest string, progress report, visit entryVisitor) error
func faw4Repair(path string) error
func archiveNeedsPassword(p string) bool
```

- `pack(ctx, inputs, output, format, level, progress)` accepts `faw`, `faw4`, `faw4-zstd`, `faw4-lzma2` as FAW 4; `faw3` keeps legacy FAW 3; `faw1`/`faw2` are legacy too.
- `archiveVersion`, `scanArchive`, `unpack`, `extractSelected`/preview, `FawReader` (`List`, `ReadAll`, `OpenEntry`, `Entries`) and `hashArchive` understand version 4, including joined volumes. Encrypted archives without password return `errArchivePasswordRequired`; wrong password returns `errWrongArchivePassword`.
- CustomAV FAW-edition hook reads the FAW 4 catalogue for SHA-256 hashes and marks entries encrypted; nested FAW 4 archives inside other containers work through the same readers (password comes from context).
- `archiveNeedsPassword` checks only the header flag (and `.001` fallback) without erroring or prompting.

## 11. Known limitations summary

- Encryption is AES-256-GCM + PBKDF2-HMAC-SHA256 (not Argon2id); header/trailer metadata size/structure leaks; no authenticated header (header is authenticated only via catalogue GCM AAD in encrypted mode / unkeyed hashes otherwise).
- Recovery requires intact trailer and recovery header/metadata; each stripe can lose at most `m` slices; it is erasure repair, not a substitute for backups or authentication.
- Auto-repair writes to the archive in place and needs write access; read-only media needs copy first.
- Volume mode uses temporary disk space roughly equal to the archive (single temp stream + volume files) and is limited to 4 096 volumes; opening starts from base or `.001` only.
- Symlinks are skipped on Windows extraction; symlink timestamps and ownership/permissions metadata beyond the stored mode bits are not restored; special files are rejected at pack time.
- Whole-file SHA-256 checks depend on the catalogue hash/digest; unencrypted FAW 4 is integrity-checked, not cryptographically authenticated.
- Catalogue is held in memory while reading/writing (capped at 64 MiB); data blocks are at most 16 MiB raw each.
