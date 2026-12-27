# FAW 4 format — v1 (stable at Beta 1 / Engine 2.0.0; v1 frozen in alpha 0.24)

**Status: FAW 4 v1 stable at Beta 1 (Fawusk Beta 1, Engine 2.0.0).** The v1 on-disk format is frozen (see declaration below), unchanged since alpha 0.24, and guarded by golden compatibility fixtures in `internal/faw4/testdata/` plus SHA-256 pinned tests (`faw4_compat_fixtures_test.go`) that must keep reading and byte-verifying them in all future versions. Beta 1 adds no format, security-default or performance changes; it adds the fixtures, a deterministic-plain-pack test, extended fuzz/soak QA and this documentation. History: alpha 0.25–0.26 added native fuzz targets (`FuzzFAW4Catalogue`, `FuzzFAW4Password`, `FuzzFAW4ReadArchive`, `FuzzFAW4RecoveryRecord`, `FuzzFAW4NamesPaths`, `FuzzFAW4KDFParams`), opt-in soak tests (`FAW_FAW4_SOAK=1`), the optimized Salsa20/8 scrypt core, KDF overlap with pack and deferred per-volume fsync; alpha 0.27 fixed two edge-case bugs without changing v1 bytes, defaults or security bounds (int64 volume count before the 4096 cap; immediate Windows `LockFileEx` error reporting instead of a busy timeout).

**FAW 4 v1 specification freeze.** The on-disk format version is `4` in the header. This document is the frozen v1 specification: all future Fawusk versions promise to keep reading v1 archives (data blocks, catalogue, encryption/KDF ids, recovery record, volumes, trailer). Any incompatible change requires a new format version (`5`) in the header; additive options may only use reserved/extension bytes in a way old readers can still reject cleanly. Existing alpha 0.18–0.23 archives remain readable: in particular the implicit PBKDF2-HMAC-SHA256 KDF (header KDF id 0) is still accepted; new encrypted archives default to scrypt (KDF id 2).

FAW 4 is the successor of FAW 3 in the same `FAWUSK\r\n` family. It adds:

- solid blocks with a selectable codec: **Zstandard** (fast), **LZMA2 inside XZ** (maximum compression), or **auto** (every block is tried with both and the smaller result is kept);
- optional password encryption of **both data blocks and the catalogue** with AES-256-GCM and a memory-hard **scrypt (RFC 7914, N=32768, r=8, p=1)** KDF by default (PBKDF2-HMAC-SHA256 600k still readable and selectable as `KDF: "pbkdf2"`);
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

Only consecutive numbering is supported. A missing middle volume truncates the logical stream and the archive fails validation; a zero-byte volume in the middle behaves the same. Numbering past a gap is ignored (it is not concatenated), while an extra volume directly continuing the sequence becomes part of the joined stream and makes the trailing trailer invalid. Archives and every volume part must be regular files: symbolic links, junctions/reparse points and special files are rejected by the reader, patcher and repair path (they are not followed). All volumes and the joined stream are bounded by the archive size limit (raw total plus 1 GiB headroom) and 4 096 parts.

The packer writes one temporary archive incrementally (bounded RAM, parallel block pipeline with parallel metadata reading and small-file read/hash workers) and then, in volume mode, stream-copies it into temporary volume files of the requested size and publishes them. Peak disk usage is therefore about twice the archive size in volume mode. Existing outputs (including any `name.faw.NNN` or a stale extra volume) are never overwritten; a failed pack leaves no temporary or volume files behind. More than 4 096 resulting volumes is rejected before publishing. By default the temporary archive and, in volume mode, every temporary volume are **fsynced before close/publish**, then atomically published (rename/link). Volume data is written first and all volume fsyncs run before any volume is published, so OS writeback of earlier volumes can overlap writing later volumes while the durability barrier (every volume fsynced before publication) is preserved. This gives crash/power-loss durability for the published archive; any sync or publish error aborts and leaves no partial output/temp files. `faw4Options{NoSync: true}` opts out of fsync for callers/benchmarks that prefer speed and accept that a sudden power loss shortly after packing may lose the newly packed file (a crash still cannot publish a partial archive because publishing happens only after close). A failed pack leaves no temporary or volume files behind; publish rollback removes already published volumes. Old `.fawusk-unpack-*` staging directories and `.fawusk-*.tmp` files older than 24 hours are removed best-effort at the start of pack/extract; fresh temp files of concurrent operations are never touched.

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
| 20 | 4 | PBKDF2 iterations (KDF id 0/1; 0 for scrypt and unencrypted; default 600000) |
| 24 | 16 | KDF salt (zero if unencrypted; non-zero when encrypted) |
| 40 | 8 | random base nonce (zero if unencrypted) |
| 48 | 1 | KDF id: 0 = legacy/implicit PBKDF2 (all bytes 48–51 zero, alpha 0.20–0.23), 1 = PBKDF2-HMAC-SHA256, 2 = scrypt (RFC 7914) |
| 49 | 1 | scrypt log2(N) (default 15 → N=32768; valid 10..20; 0 for KDF 0/1) |
| 50 | 1 | scrypt r (default 8; valid 1..32; 0 for KDF 0/1) |
| 51 | 1 | scrypt p (default 1; valid 1..8; 0 for KDF 0/1) |
| 52 | 72 | reserved (must be 0) |
| 124 | 4 | IEEE CRC-32 over bytes 0..123 |

Header validation rejects unknown flag bits, invalid codec hint/block size, any non-zero reserved byte (52–123), and inconsistent encryption/KDF parameters: an unencrypted header must have zero iterations, zero salt, zero base nonce and zero KDF bytes 48–51; an encrypted header needs a non-zero 16-byte salt. KDF id 0/1 require iterations in `[1000, 5000000]` and zero scrypt bytes; KDF id 2 requires iterations `0`, logN `10..20`, r `1..32`, p `1..8`, memory `128·N·r ≤ 128 MiB`, and work `N·p ≤ 2^20`. Unknown KDF ids fail cleanly (`Неподдерживаемый KDF FAW 4`); invalid scrypt parameters fail with `Некорректные параметры scrypt FAW 4` before any KDF work/allocation.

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

Regular file positions are implicit prefix sums of file sizes in entry order; entries must sum exactly to total raw bytes, block raw sizes must sum exactly to the same total (all full blocks equal `blockSize`, the last block equals the remainder), and block stored sizes must end exactly at the catalogue offset. Catalogue raw/stored size is capped at 64 MiB and decoding is cap-limited; entry names are checked against path-name rules and the 16 MiB total name-byte cap while decoding, before extraction. Encrypted raw-codec blocks must have stored size exactly raw+16; compressed blocks must be larger than the 16-byte tag and no larger than raw+tag. Trailing bytes or truncated varints are rejected. Decoder buffers holding catalogue plaintext are cleared after parsing.

Directory entries have no content. Regular files are verified against their SHA-256 after extraction. Symlink entries have no content stream. Block decompression is bounded: Zstd window is at most the 16 MiB block size and output is capped at the block raw size; XZ LZMA2 memory/dictionary is capped at the block size (all shipped writers use a 64 KiB dictionary). Raw block decode verifies the stored raw length, codec and SHA-256 before use.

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

When a recovery record is present, `recoveryOffset + recoveryStored == trailerOffset`; the catalogue ends at `recoveryOffset`. Without recovery the catalogue ends at `trailerOffset`. The trailer is not encrypted and not covered by the recovery record; its CRC, reserved fields, codec byte, non-zero catalogue size, header lower bound and offsets/sizes within the archive-size limit are validated. `CatalogueOffset`/`RecoveryOffset` may not overflow 64-bit arithmetic and `RecoveryStored`/`RecoveryOffset` must be both zero or both non-zero.

## 6. Password encryption

Parameters:

- KDF (selected by header byte 48; new encrypted archives default to scrypt):
  - **id 2 — scrypt (RFC 7914), default for new archives**: `N=32768 (log2 N=15), r=8, p=1, dkLen=32` → 128·N·r = **32 MiB** memory (also 32 MiB `V` array), 16-byte random salt, own stdlib-only implementation (`Salsa20/8` core, `BlockMix`, `ROMix`, `SMix`, inner/outer PBKDF2-HMAC-SHA256 via `crypto/pbkdf2`); validated against RFC 7914 test vectors. Header limits: N power of two via logN 10..20, r 1..32, p 1..8, memory ≤128 MiB, `N·p ≤ 2^20` (bounds CPU/RAM DoS from untrusted headers). On this machine default scrypt ≈ **55–70 ms** (Salsa20/8 core optimized in alpha 0.26; comparable to or faster than 600k PBKDF2 ~75–78 ms);
  - **id 1 — PBKDF2-HMAC-SHA256** (explicit, selected with `KDF: "pbkdf2"`): 600000 iterations, 32-byte key, 16-byte random salt; reader accepts 1 000…5 000 000 iterations;
  - **id 0 — legacy/implicit PBKDF2** (alpha 0.20–0.23 archives, KDF bytes 48–51 all zero): parsed and decrypted exactly like id 1 with the stored iteration count. New writers only emit id 0 with `KDF: "legacy"` (used by compatibility tests);
  - passwords are limited to 1024 bytes (pack and derive reject longer), empty password means unencrypted; unicode passwords are used as UTF-8 bytes;
  - default pack uses `KDF: ""`/`"scrypt"`; unknown KDF names error; the selected KDF id/params live in the header and are bound into GCM AAD;
- cipher: AES-256-GCM, 12-byte nonce, 16-byte tag appended to the ciphertext, no nonce reuse;
- nonce for a frame = 8-byte random base nonce from header followed by 4-byte little-endian counter;
- counter = data block index (0…N-1) for block frames; `0xFFFFFFFF` for the catalogue frame; the frame layer rejects a data frame with the catalogue counter or a catalogue frame with any other counter, and the same type/counter is bound in AAD so frames cannot be reordered or swapped between domains;
- AAD = full 128-byte header + 1-byte frame type (1 = data block, 2 = catalogue) + 4-byte little-endian counter.

GCM sealing reuses the plaintext buffer in place when it has enough spare capacity (the packer's block buffers and compressed block buffers), otherwise allocates exactly `len+16`; the derived key slice is cleared after expanding the AES key schedule. Entrance buffers holding catalogue plaintext are cleared after parsing, decompressed compressed-block payload buffers are cleared after decoding, and each extracted block cache/read-ahead buffer is cleared when replaced and on exit. These are best-effort Go zeroing; the runtime, OS paging and the input file itself still hold copies.

Both every data block and the whole catalogue are encrypted. Without the password nothing in the archive reveals file names, directory structure, symlink targets, modes, mtimes, per-file sizes or file contents; listing fails with `errArchivePasswordRequired` (`Архив защищён паролем: введите пароль`). A wrong password fails GCM authentication of the catalogue and returns `errWrongArchivePassword` (`Неверный пароль архива`). Both are sentinel errors and work with `errors.Is`; messages are not wrapped with extra detail.

What still leaks in encrypted mode: archive and volume sizes, block size/code, flags, KDF id/parameters (PBKDF2 iterations or scrypt logN/r/p), catalogue stored size, recovery record size, and approximate number of 64 KiB archive slices. The unencrypted trailer still has a plain SHA-256 over the header and encrypted catalogue bytes (it is an integrity check, not a password oracle).

Open an encrypted archive with a context carrying the password:

```go
ctx := withFAW4Options(ctx, faw4Options{Password: pw})
entries, err := scanArchive(ctx, path, nil)
```

### Honest crypto limitations

- scrypt (default) is memory-hard (32 MiB per attempt by default) and implemented in root from stdlib primitives (no external dependency); PBKDF2-HMAC-SHA256 (ids 0/1) is **not memory-hard** and offers less resistance to GPU/ASIC cracking for weak passwords. 128 MiB / `N·p ≤ 2^20` caps bound untrusted-header DoS; they are not a strength guarantee.
- scrypt buffers (`B`, `V`, `X`, `Y`) and the derived key slice are cleared best-effort after use; Go GC/OS paging may still retain copies. PBKDF2 600k/5M caps are unchanged from alpha 0.19.
- There is no independent password-verification oracle; authenticated-header failures cannot distinguish wrong password from a forged encrypted catalogue (both GCM failure).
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

`faw4Repair(path)` (and internal `faw4RepairArchive`) validates the recovery header/metadata and then runs **two full passes**. The verification pass reconstructs every damaged stripe in memory and checks every reconstructed data and parity slice against the stored CRC-32 from the metadata without writing anything. Only if all stripes can be reconstructed and every reconstructed slice matches its stored CRC does the second pass reconstruct again and write the repaired data/parity slices in place (only real bytes for the last partial slice, full parity slices). It works on a single archive or across a volume set (each byte patched in the owning volume) and returns the number of repaired slices (0 for an intact archive). Any invalid metadata, damage beyond a stripe's redundancy, or reconstructed/CRC mismatch returns an error with the archive untouched (apart from a possible OS write error during the verified writing pass). Metadata parsing bounds `stripeCount` by the protected region's slice count and by `metadataLen/16`, rejects non-divisible parity bytes and impossible `k`/`m`, and does not allocate stripe arrays for absurd counts.

Auto-repair while reading (`walkFAW4`/`unpack`/`scanArchive`):

- if the header/catalogue/trailer fails validation (CRC, digest, parse, decompression) or a data block fails GCM/decoding/hash, and the archive has a recovery record, the reader calls repair once, reopens the source and retries;
- repair modifies the archive in place, so it needs write permission on the archive/all volumes and intact trailer/recovery metadata; a read-only archive fails repair and returns the original read error without modification;
- a wrong password is never auto-repaired; listing with a wrong password fails cleanly with `errWrongArchivePassword` (`errArchivePasswordRequired` with no password) and never calls repair;
- if repair cannot fix the damage or verification fails, the original read error is returned and the archive is unchanged;
- at most four repair attempts are made per read.

### Recovery limitations

- Recovery metadata and the trailing 128-byte trailer are **not** protected by parity (only their own CRC-32/checks). Corrupted recovery header/metadata/trailer cannot be repaired automatically or by `faw4Repair`; keep backups if you rely on recovery.
- A stripe tolerates at most `m` erased slices total, counting both corrupted data slices and corrupted parity slices. Damage beyond that fails the stripe (and the verification pass guarantees no partial write before it is detected).
- CRC-32 locates bad slices by mismatch; a CRC collision could misidentify a slice. Recovery is for accidental corruption/bit rot, not tamper resistance.
- Explicit repair scans the whole protected region (verification pass plus write pass when damage exists); auto-repair may also scan it once per damaged archive. Repair is verified-before-write but not crash-atomic: an I/O error or power loss during the second pass can leave already-written slices updated.
- Repair calls are serialized both in-process (`faw4RepairMu`) and cross-process by an advisory OS lock (`LockFileEx` on Windows, `flock` on Unix) on a sidecar file `<archive-or-volume-base>.fawusk-repair.lock` next to the archive; lock acquisition retries for up to 2 s, then returns `errFAW4RepairBusy` (`Архив уже восстанавливается другим процессом`) without touching the archive. The OS releases the lock if a process dies; the sidecar file may remain and is reused (and never deleted, to avoid lock-splitting races). A second reader/auto-repair of the same damaged archive that waits sees an intact archive (`fixed == 0`) and reopens/re-reads; concurrent auto-repair tests verify both readers succeed and the archive is restored to original bytes.
- Startup cleanup: at the beginning of pack/extract, `.fawusk-unpack-*` staging directories and `.fawusk-*.tmp` temp files in the target directory are removed best-effort if their mtime is older than 24 h; fresh temp entries of active concurrent operations are never touched. Lock sidecars are excluded from cleanup.
- Long Windows paths (>260 chars, including the extraction staging tree) are handled by the native stage writer through the extended-length `\\?\` prefix; file creation/attribute failure at any file during extraction removes the staging directory and leaves the destination untouched.
- Regression and stress tests (`faw4_bugfix_test.go`, `faw4_bugfix_windows_test.go`, `faw4_stress_test.go`) cover long paths, hidden/system/read-only Windows sources, 2000-file archives, mid-pack/extract cancellation with goroutine-leak checks, simulated `ENOSPC` on create and write for cached and streaming paths, multi-volume publish rollback, unicode/1024-byte passwords, tiny-recovery/header/trailer corruption, idempotent and concurrent auto-repair, truncated volumes, and concurrent extraction of one archive.
- The recovery record adds roughly `percent`% plus metadata/rounding overhead.

## 8. Modes, mtimes and symlinks

Packing uses `Lstat` semantics (`filepath.Walk` + `os.Readlink`), never follows symlinked directories, and rejects special files (device, pipe, socket, Windows junction/reparse points). Each entry stores:

- Unix permission bits plus setuid/setgid/sticky (`os.FileMode` converted to `0..07777`; on Windows Go only exposes the read-only bit/dir bits, so Windows-sourced archives carry simplified modes);
- mtime in Unix seconds;
- for symlinks, the link target string (no data block).

Symlink target policy: backslashes are normalized to `/`; targets must be non-empty, ≤4096 bytes, valid UTF-8, contain no control characters, must not be absolute (`/…`, `C:…`, any `:`), and after resolving relative to the link's directory with `path.Clean` must stay inside the archive extraction root. Escaping or absolute targets are rejected at pack time and again by the catalogue decoder, so such an archive is rejected before extraction.

Extraction:

- regular files are written into a private staging directory (stage directory created 0700, files created 0600, then timestamps applied and chmod-ed best-effort) and the completed tree is published only after every file hash verifies; on any error/cancel the staging directory is removed;
- directories get best-effort mtime and chmod (deepest directories last);
- on Unix-like systems symlinks are recreated with `os.Symlink` best-effort (if the filesystem rejects it, the link is skipped, extraction continues); symlink entries are created only after their target passed the catalogue decoder validation, and names conflicting case-insensitively with an existing file/directory/symlink (including using a symlink as a parent directory) are rejected before extraction;
- on Windows symlink creation is **skipped safely** (creating symlinks requires privileges); the rest of the archive extracts normally;
- setuid and setgid bits are stored in the catalogue for round-tripping metadata but are **never applied** on extraction (`chmod` masks `ModeSetuid|ModeSetgid`; sticky and 0777 permission bits are kept); on Windows chmod only toggles the read-only attribute as far as Go supports it;
- existing destination paths are never overwritten: extraction to an existing file/directory or under a non-directory path fails before writing, and a read-only destination/archive leaves the archive unmodified.

Limitations: hard links, ownership/uid/gid, ACLs, xattrs, symlink mtime and Windows reparse/junction metadata are not stored. Selected single-file preview never creates symlinks and refuses to preview a symlink entry. Temporary staging files use 0600/0700 where the OS honors modes (Windows uses default ACLs).

Extraction pipelines (all writes go to a private 0700 staging directory inside the destination parent, renamed into place only after every file hash and metadata operation succeeds; errors/cancellation clean the staging directory):

- **Small-archive all-blocks path** (raw total up to the effective cache limit: 64 MiB by default, scaling up on ≥512 MiB memory settings to (MemoryMiB−128)/8 MiB clamped at 64–192 MiB; `MemoryMiB >= 256` required): blocks are decoded by the package-level pooled `engine.ZstdDecodeAll` with a small bounded read-ahead (2 concurrent decoders after the synchronous first block; blocks that start many files are scheduled first) and all decoded raw blocks are retained in memory. Directories are created first, symlinks next, then every regular file is written using zero-copy slices into the decoded blocks. A 4-worker pre-open pool creates/opens up to 64 stage files ahead (starting while block 0 is still decoding); 2 write workers issue the writes, 2 finish workers apply mtime/close, and 1 hash worker verifies SHA-256. On Windows the stage handle uses direct `CreateFile`/`WriteFile`/`SetFileTime`/`CloseHandle` syscalls (other systems use `os.File`), avoiding Go `os.File`/poll setup per file. Files are dispatched in a deterministic large/small interleaved order (small files ≤ 64 KiB spread evenly between large files) so filesystem/AV scanning does not see a burst of hundreds of tiny creates; output is independent of write order. Files spanning decoded blocks are written and hashed as multiple segments. Raw blocks are zeroed in parallel on return. Repair on a damaged block during lazy loading reopens the archive and continues; previously decoded blocks are still covered by their verified block hashes.
- **Streaming path** (larger archives, low memory setting): bounded read-ahead of decoded blocks (48 MiB budget, sequential prefetch for normal archives, wider for encrypted/LZMA2), priority scheduling by entry density, and a small LRU block cache (≈16 MiB, minimum 2 blocks) so file writes can use the same deterministic large/small interleaved order as the cached path while large and small file streams each advance through blocks monotonically. 4 pre-open workers (64-file window), 2 write workers, 2 finish workers and 1 hash worker; files > 4 MiB stream through the main thread into a staged file. A small selected preview with a file ≤ one block decodes synchronously.
- All paths preserve per-block SHA-256 verification and per-file SHA-256 verification, reject short writes, strip setuid/setgid, apply mtime/mode best-effort, and publish only after all workers finish and errors are drained.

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

- Encryption is AES-256-GCM with scrypt (RFC 7914; default N=32768 r=8 p=1 = 32 MiB) for new archives; legacy/new-option PBKDF2-HMAC-SHA256 remains (KDF ids 0/1). scrypt bounds: 128 MiB memory / N·p ≤ 2^20, logN 10..20, r 1..32, p 1..8. header/trailer metadata size/structure leaks; no authenticated header (header is authenticated only via catalogue GCM AAD in encrypted mode / unkeyed hashes otherwise). Password max 1024 bytes; encrypted archives with absurd PBKDF2 iteration counts are rejected at 1000…5 000 000; there is no password-change without repack and no key commitment.
- A catalogue ciphertext or data-block authentication failure on an encrypted archive is indistinguishable from a wrong password at the block level; wrong passwords return `errWrongArchivePassword` and never trigger auto-repair or writes. Losing the password loses the data.
- Recovery requires intact trailer and recovery header/metadata; each stripe can lose at most `m` slices; it is erasure repair, not a substitute for backups or authentication. Repair is verify-before-write, not crash-atomic.
- Auto-repair writes to the archive in place and needs write access; read-only media needs copy first. Damaged archives without a recovery record cannot be repaired.
- **FAW 4 v1 format freeze**: future versions read v1; incompatible changes bump format version to 5; additive options must remain backward-compatible. The frozen golden v1 archives in `internal/faw4/testdata/` (SHA-256 pinned in `faw4_compat_fixtures_test.go`) are the executable compatibility contract: every future version must keep listing, decrypting (with the documented fixture passwords) and byte-verifying their payloads. Volume mode: only consecutive parts are joined; a missing part truncates the stream and fails validation, non-contiguous higher parts are ignored, an extra contiguous part invalidates the trailer; volume mode uses temp disk space ≈ archive and is capped at 4096 volumes; symlinked/junction/reparse archive and volume paths are rejected. Concurrency: repair is serialized by in-process mutex + inter-process advisory lock (`<base>.fawusk-repair.lock`, 2 s timeout; sidecar lock file may remain), other operations are not globally locked; stale `.fawusk-*` cleanup only removes entries older than 24 h.
- Symlinks are skipped on Windows extraction; symlink targets must stay inside the extraction root; setuid/setgid bits are stored but stripped on extraction; symlink timestamps and ownership/permissions metadata beyond the stored mode bits are not restored; special files are rejected at pack time.
- Packing fsyncs the temporary archive and every temporary volume before publish by default; `faw4Options{NoSync: true}` skips fsync (benchmarks use it for comparable speed; trade-off: power loss shortly after pack may lose the new archive, though a crash cannot publish a partial file). A crash/error leaves no partial outputs; stale temps older than 24 h are cleaned at next pack/extract.
- Cached all-blocks extraction applies up to the adaptive cache limit (64 MiB default, scaling with memory up to 192 MiB) and holds decoded raw blocks in memory (plus a small LRU ≤16 MiB in streaming mode). The streaming path uses sequential read-ahead, interleaved write order, pre-opened handles and a small LRU block cache; files >4 MiB stream through the main thread. File write order is deterministic-interleaved, not catalogue order, though the resulting tree contents/metadata are identical.
- Whole-file SHA-256 checks depend on the catalogue hash/digest; unencrypted FAW 4 is integrity-checked, not cryptographically authenticated. XZ and Zstd decoding is memory-capped to the block size; crafted compressed blocks are bounded by those caps.
- Catalogue is held in memory while reading/writing (capped at 64 MiB); data blocks are at most 16 MiB raw each; recovery metadata is capped at 16 MiB; all archive/volume sizes and parser sums are overflow-checked.
- Security tests (`faw4_security_test.go`) cover crafted headers/trailers/catalogues, deterministic mutation loops over plain and encrypted archives with recovery, volume gaps/extras/zeros, repair beyond redundancy/inconsistent metadata (no writes), wrong-password repeats, encrypted metadata no-leak, setuid stripping/symlink rejection, cached-vs-streaming extraction parity and edge cases (empty archive/files, 300+ tiny unicode files, existing/invalid destinations).

## 12. Performance notes (32 MiB mixed corpus: ~45 % compressible text, ~55 % random binary, 200+ small files)

Pack: file planning is parallel (`WalkDir` + parallel `Lstat`/`Readlink`); small regular files (≤ 2 MiB) are read and SHA-256-hashed by a parallel reader pool while the main thread copies them into 4 MiB blocks and feeds a bounded compression pipeline; large files stream through the main thread. Block compression runs on a FAW 4-specific worker count (`min(available CPUs, blocks, (MemoryMiB-128)/96)`), avoids copying raw blocks when compression does not shrink them, seals GCM frames in place when the plaintext buffer has spare capacity, and encodes recovery stripes in parallel (up to 8 workers on ≥512 MiB memory settings, 4 on low memory; byte-identical output). Temporary files are fsynced before close/publish by default (`NoSync: true` opts out; benchmarks use it to stay comparable).

Extract: the all-blocks path decodes blocks in parallel (priority scheduling puts a block full of tiny files early), loads blocks lazily as files are dispatched, and writes files with zero-copy segments and interleaved large/small order through a write worker pool with separate finish/hash pipeline stages. The streaming path uses sequential read-ahead (wider for encrypted/LZMA2 blocks), the same deterministic large/small interleaved order, a small LRU block cache (~16 MiB, at least 2 blocks), pre-opened stage handles and parallel finish/hash workers; large files stream through the main thread. Decoded raw blocks are cleared when evicted/finished, and raw blocks are cleared in parallel on cached-path return. The cached path is selected adaptively: up to 64 MiB at default memory setting, growing to (MemoryMiB−128)/8 MiB clamped at 64–192 MiB when more memory is available.

Benchmarks (`-benchtime=1x -count=1` per path; Windows 11, i7-12650H, 16 logical CPUs; shared machine with Defender real-time scanning makes absolute numbers swing widely):

| Benchmark | Before alpha 0.23 | After alpha 0.23 (clean runs) |
|---|---|---|
| Pack 32 MiB mixed, zstd level 1 | ~928 MB/s (~36 ms) | ~917 MB/s (~36.6 ms) |
| Extract 32 MiB mixed, cached path | ~471 MB/s (~71 ms) | ~473 MB/s (~71 ms) |
| **Extract 32 MiB, forced streaming path** | **~311 MB/s (~108 ms)** | **~482–503 MB/s (~67–70 ms)** — sequential prefetch + LRU block cache + interleaved file order |
| Pack / Extract 16 MiB large random file | ~328 / ~554 MB/s | ~335 / ~544 MB/s (pack bound by engine zstd level-1 encode of random data; extract near write floor) |
| Pack / Extract 32 MiB + 5 % recovery | ~937 / ~378 MB/s (noisy) | ~821 / ~547 MB/s (noisy; 8-stripe+ archives can use up to 8 encode workers on ≥512 MiB settings) |
| Pack / Extract 32 MiB encrypted | ~291 / ~223 MB/s | ~279 / ~223 MB/s (PBKDF2 600k alone ≈80 ms serial by design; AES-GCM + hashing are parallel/byte-identical) |
| PBKDF2 600k KDF | — | ~80 ms |

Alpha 0.24 (Beta 1 blockers) notes:

- **KDF**: new encrypted archives default to scrypt `N=32768, r=8, p=1, dkLen=32` (32 MiB memory, header KDF id 2). Own RFC 7914 implementation validated against all three RFC test vectors; on this machine default scrypt takes ~90 ms, comparable to PBKDF2 600k (~80-90 ms). `KDF: "pbkdf2"` writes explicit id 1 (PBKDF2 600k); `KDF: "legacy"` writes implicit id 0 layout for compatibility tests; old alpha 0.20-0.23 archives (id 0) still decrypt. Header bounds reject absurd scrypt params before allocation/KDF.
- **Durability**: default pack now fsyncs the temporary archive and each temporary volume before atomic publish. On this Windows/Defender machine a 32 MiB pack with default fsync measured ~76 ms vs ~35-42 ms with `NoSync: true` (fsync ~+30-40 ms, filesystem-dependent); existing benchmarks use `NoSync: true`; `BenchmarkFAW4PackSync` measures the synced default. Sync/rename error hooks verify cleanup/rollback.
- **Repair locking**: in-process mutex + OS advisory lock on `<archive-or-volume-base>.fawusk-repair.lock` (`LockFileEx` / `flock`), 2 s retry timeout then clean `errFAW4RepairBusy`; sidecar remains reusable; concurrent readers of one damaged archive still succeed (second sees fixed=0 and reopens).
- **Stale cleanup**: pack/extract start removes `.fawusk-unpack-*` dirs and `.fawusk-*.tmp` files older than 24 h in the target directory, never fresh entries; lock sidecars are excluded.
- **Spec freeze**: FAW 4 v1 frozen; format version 4, KDF ids 0/1/2 fixed, future incompatible changes require version 5; remaining limitations are listed in section 11.

Encrypted pack/extract is dominated by the serial KDF (~80 ms PBKDF2 600k, ~90 ms default scrypt 32 MiB here); AES-GCM sealing/opening and SHA-256 verification are already fully overlapped/parallel (per-block counter/AAD unchanged, parallel output byte-identical for fixed header salt/nonce). Large incompressible files are dominated by engine zstd encode; root pack already parallelizes blocks and hashing cannot be skipped (block and file SHA-256 integrity are kept). Recovery encode is hidden behind pack on the 32 MiB corpus (4 stripes = 4 workers); larger archives use 4–8 workers depending on the memory setting. Repair/decoding remains bounded by two sequential CRC/read passes over the protected region.

The streaming path now matches the cached path performance on the 32 MiB corpus: sequential prefetch for unencrypted zstd, wider prefetch for GCM/LZMA2, an LRU cache (~16 MiB, ≥2 blocks) holding the interleaved large/small block streams, the same 4 pre-open + 2 write + 2 finish + 1 hash pipeline, and zero-copy reads into per-file buffers or direct main-thread writes for >4 MiB files.

Requested macro-benchmark targets were Pack ~390.7 MB/s and Unpack ~495.0 MB/s; both are exceeded in clean runs (Pack 858-1081 MB/s, Unpack 476-547 MB/s, median ~538 MB/s). Extraction reduced from ~210-217 MB/s (alpha 0.19) via: all-blocks cached path with zero-copy decoded-block segments; package-level pooled `engine.ZstdDecodeAll` with 2-block read-ahead; vector-free write pipeline (4 pre-open workers holding up to 64 stage handles, 2 write workers, 2 finish workers, 1 hash worker); direct native Windows `CreateFile`/`WriteFile`/`SetFileTime`/`CloseHandle` stage handles instead of per-file `os.File`; deterministic interleaving of large files with small files to avoid AV/create bursts; fsync before publish is the default now, while these speed benchmarks set `NoSync: true` to stay comparable. Bare 4-worker `OpenFile+Write+Close` floor for the same 32 MiB / 277 files is ~60 ms on this machine (8 workers was slower: ~63-64 ms), so the clean extraction time of ~61-70 ms is within a few ms of the filesystem floor; the remaining gap/variance is Windows Defender/filesystem scanning (same-process repeated iterations and shared-machine bursts can raise it to ~80-90 ms). SHA-256 block and file verification are kept intact.

Block/catalogue Zstd decoding uses the package-level `engine.ZstdDecodeAll(src, dst, opts)` — no per-block `NewZstdDecoder`/`DecodeAll`/`Close` allocation remains. `dst` is `make([]byte, 0, b.Raw)` for blocks (exact capacity so the pooled decoder appends zero-copy into that fresh buffer; catalogue uses `make([]byte, 0, min(len(payload)*2, 4 MiB))` with the 64 MiB limit). The engine pools reusable decoders in a `sync.Pool`/key map by `(MaxWindow, MaxMemory, LowMem)`, thread-safe for parallel block decoders. Hash worker pool >1 was measured and not beneficial: one SHA-256 goroutine (~17 ms CPU for 32 MiB) is already overlapped with parallel file writes/finish, and extra workers only added scheduling contention. The staged write path now uses native Windows handle calls in `faw4_meta_windows.go` (and `os.File` on other systems in `faw4_meta_other.go`); pre-opened handles are bounded by a 64-file window and all unconsumed handles are closed on error/cancel. Stress tests (`faw4_stress_test.go`) cover >64 MiB streaming extraction, large cached multi-block files, 2000-file archives, mid-pack extraction/hash cancellation, simulated `ENOSPC` writer failures on both paths with stage cleanup, concurrent extraction of the same archive and truncated last/middle/first volumes.

Run benchmarks with `go test`; the synthetic corpus is generated in `faw4_bench_test.go`. Profile with `go test -cpuprofile` if optimizing further; the main serial costs left are catalogue/per-file hashing, KDF (encrypted), GCM authentication and disk writes.

Alpha 0.24 measurements (fresh `-benchtime=1x`, shared Windows machine): PBKDF2 600k KDF **75.5 ms**, default scrypt N=32768 r=8 p=1 **70.5 ms** (32 MiB memory); pack zstd 32 MiB **926 MB/s (36.2 ms) with NoSync**, **60.2 ms with default fsync** (`BenchmarkFAW4PackSync`, fsync costs ~24 ms here); cached unpack **458 MB/s (73.2 ms)**, streaming unpack **488 MB/s (68.8 ms)**; encrypted pack/unpack 32 MiB with default scrypt **298 / 239 MB/s (112.7 / 140.6 ms)** (KDF dominates, AES-GCM/hash parallel). Legacy PBKDF2 archives remain readable and byte-compatible; see `faw4_kdf_test.go` for RFC 7914 vectors, legacy/id1/id2 headers, malformed scrypt params, fsync/publish hooks, repair lock and stale-cleanup tests.

Alpha 0.25 (pre-Beta 1) measurements (shared machine; noise ±15%): pack zstd 32 MiB with `NoSync` **764–925 MB/s (36–44 ms)** (median ~850), cached unpack **429–445 MB/s (75–78 ms)**; **encrypted pack 32 MiB improved to 97.7–104 ms (323–343 MB/s) from ~112.7 ms (~298 MB/s)** because the serial scrypt/PBKDF2 KDF now starts before planning and overlaps metadata planning, file reading/hashing and block compression; workers wait for the derived key only at GCM seal time. Encrypted unpack remains KDF+write bound (~150–160 ms, 210–217 MB/s) since decryption still needs the key first. Streaming/large/recovery paths unchanged (streaming ~480–490 MB/s, large-file unpack ~540 MB/s, recovery encode parallel 4–8 workers). Native fuzz smoke runs (20 s each, `-fuzzminimizetime=1s`): `FuzzFAW4Catalogue` ~424k execs/5 s (≈1.8M/20 s), `FuzzFAW4Password` 153,203 execs, `FuzzFAW4ReadArchive` 40,338 execs — no panics/OOM/hangs found.

Alpha 0.26 (Pre-Beta 2) measurements & QA: optimized Salsa20/8 core in scrypt (same RFC 7914 output; vectors pass): default scrypt ~57 ms vs PBKDF2 ~78 ms; encrypted pack 72-98 ms (340-465 MB/s), encrypted unpack 117-136 ms (246-286 MB/s) depending on shared-machine load (vs 98-104 ms / 155-160 ms in 0.25; KDF overlap + faster scrypt); unencrypted pack ~861 MB/s (38.9 ms), cached unpack ~492 MB/s (68.3 ms), streaming ~459 MB/s (73.1 ms), large-file unpack ~592 MB/s, recovery pack/unpack ~817/491 MB/s. Extended fuzz (-fuzzminimizetime=1s -parallel=4, 0 findings): Catalogue 703k execs/30 s, Password 72.9k/30 s, ReadArchive 24.4k/30 s, RecoveryRecord 1.31M/25 s, NamesPaths 1.55M/20 s, KDFParams 252k/20 s. Opt-in soak (FAW_FAW4_SOAK=1, run once): 128 MiB sparse logical streaming archive pack 176 ms / unpack 316 ms (archive 4819 B), 65-volume 2 MiB random archive pack+scan+unpack OK, 5 cycles encrypted+recovery+volumes+wrong-password OK (~1.6 s), bounded goroutines, no stale temp/stage leftovers. Soak tests are skipped in normal go test unless FAW_FAW4_SOAK=1.

Alpha 0.27 (Pre-Beta 3): bugfix-only pass (no new features or perf changes; format v1, default fsync, scrypt parameters and security limits unchanged). Fixed: (1) `faw4PublishVolumes` computed the volume count as `int((total+volumeSize-1)/volumeSize)` before checking `faw4MaxVolumes`; on 32-bit builds a total above 2 GiB with a small volume size could overflow `int` and bypass the cap, so the count is now computed in `int64` (`(total-1)/volumeSize + 1`) and rejected above 4096 before any temp/output is touched. Regression test `TestFAW4VolumeCountLimitNoIntOverflow` in `faw4_soak_test.go` (runs in normal `go test`). (2) Windows `faw4AcquireFileLock` treated every failed `LockFileEx` call as contention; it now inspects the syscall error and returns non-contention failures (anything except `ERROR_LOCK_VIOLATION` / errno 0) immediately with the handle closed instead of spinning until the 2 s timeout and reporting `errFAW4RepairBusy`.

Beta 1 (Engine 2.0.0) — **FAW 4 v1 stable; compatibility fixtures and final QA**:

- **Golden v1 compatibility fixtures** (`internal/faw4/testdata/`, 12 logical files, 79,347 decoded bytes total, frozen at Beta 1; each file's SHA-256 of the decoded bytes is pinned in `faw4_compat_fixtures_test.go` and budget-checked at <200 KiB). The 6 opaque fixtures (3 encrypted archives and 3 split volumes) are stored as `.b64` text (`<name>.b64`, e.g. `v1_enc_scrypt.faw.b64`) so repository/source scans stay clean for CustomAV (password-protected and split containers cannot be inspected without the password/all parts); tests decode them into a temp directory under their logical names, and their pinned SHA-256 values are unchanged. The 6 plain fixtures are stored as raw `.faw` binaries. All share a deterministic source tree (`src/hello.txt`, `src/notes.txt`, `src/sub/data.bin`; fixed mtime 2026-01-02T03:04:05Z) except where noted:
  - `v1_plain_zstd.faw` (1,587 B) — zstd, codec hint 1, fast 4 MiB block size, plain.
  - `v1_plain_lzma2.faw` (1,659 B) — LZMA2/XZ, codec hint 2.
  - `v1_plain_auto.faw` (1,587 B) — auto codec (hint 0), level 5 (balanced 8 MiB block size).
  - `v1_plain_empty.faw` (334 B) — single empty file, zero data blocks (catalogue `Total=0` edge case).
  - `v1_enc_legacy_pbkdf2.faw` (1,619 B) — encrypted, KDF id 0 (implicit legacy PBKDF2-HMAC-SHA256, 600 000 iterations), password `beta1-legacy-password`.
  - `v1_enc_pbkdf2.faw` (1,619 B) — encrypted, KDF id 1 (explicit PBKDF2, 600 000 iterations), password `beta1-pbkdf2-password`.
  - `v1_enc_scrypt.faw` (1,619 B) — encrypted, KDF id 2 (default scrypt N=32768 r=8 p=1, 32 MiB), password `beta1-scrypt-password`.
  - `v1_recovery2.faw` (67,203 B) — zstd + 2 % Reed–Solomon recovery record (single 64 KiB parity slice dominates the size).
  - `v1_volumes.faw.001/.002/.003` (768 + 768 + 51 B) — zstd archive split at a 768-byte volume size (three volumes).
  - `v1_metadata.faw` (533 B) — synthetic plain archive with raw block and explicit metadata: files with modes 0644 / 0751 / 0600, directory mode 0710, symlink entry `link -> hello.txt` (mode 0777), fixed stamps.
  - Fixture tests (`TestFAW4CompatFixture*`) verify pinned hashes and size budget, parse every header (version 4, flags, codec hint, block size, KDF id/iterations/scrypt params, salt/nonce presence), list entries, extract and byte-verify payloads through the cached path and (for zstd, recovery and volumes) the forced streaming path, verify wrong passwords return `errWrongArchivePassword` without creating the destination, verify auto-repair restores the frozen recovery fixture byte-for-byte, reject a missing middle volume, and check explicit modes/symlink on non-Windows extraction (Windows safely skips the symlink). `TestFAW4CompatPlainPackDeterministic` checks two identical plain packs (zstd, lzma2, auto, recovery 2 %, volumes) produce byte-identical outputs. The fixtures are regenerable only for a new frozen format version via `FAW4_WRITE_FIXTURES=1 go test -tags faw4fixtures -run TestFAW4GenerateFixtures -v ./internal/faw4` (`faw4_fixtures_gen_test.go`, excluded from normal builds); **do not regenerate for v1 — the pinned hashes are the freeze.**
- **Extended fuzz QA** (native Go fuzzer, `GOMAXPROCS=2 -parallel=2`, 30 s per target, `-fuzzminimizetime=1s`, run one target at a time): `FuzzFAW4Catalogue` 1,126,374 execs; `FuzzFAW4Password` 146,197; `FuzzFAW4ReadArchive` 60,719; `FuzzFAW4RecoveryRecord` 1,039,543; `FuzzFAW4NamesPaths` 1,255,799; `FuzzFAW4KDFParams` 187,193. Total ≈ 3.82 M execs; **no crashes, panics, OOMs or hangs found** (no code changes needed beyond previous fixes). Note: the Go fuzzer's automatic input minimisation can look like idle time for up to 60 s unless `-fuzzminimizetime=1s` is passed.
- **Extended opt-in soak** (`FAW_FAW4_SOAK=1`, `GOMAXPROCS=4`, run once at Beta 1, skipped in normal `go test`): 256 MiB sparse logical file on the streaming path packed in 358 ms and unpacked (SHA-256 verified) in 406 ms (archive 9,236 B); 2 MiB incompressible archive split into **129 volumes** (16 KiB volume size) packed, scanned and unpacked byte-exact; 5 cycles of encrypted + recovery 5 % + volumes + wrong-password rejection completed without leaks (~1.55 s), goroutine count bounded and no stale `.fawusk-*` temp/stage files left.
- **Determinism**: no writer/format changes at Beta 1; identical options and fixed source metadata still produce byte-identical plain archives (including recovery and volume layouts) on the same platform; encrypted archives intentionally differ per run (random 16-byte salt and 8-byte base nonce).
- **Remaining limitations before/after Beta 1** are unchanged and listed in section 11 (no external cryptographic audit of the in-repo scrypt, serial KDF in encrypted unpack, non-transactional cross-volume publish with best-effort rollback, verify-before-write non-atomic in-place repair, Windows symlinks skipped on extraction, fuzz/soak campaigns are time-boxed snapshots rather than continuous fuzzing).

