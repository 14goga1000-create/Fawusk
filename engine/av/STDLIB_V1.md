# E1-1 stdlib isolation inventory (engine/av, engine/archive, engine/cmd/fawarc)

Цель engine v1.0: собственные примитивы вместо stdlib; сейчас stdlib изолируется за временными шимами.

## Целевые внутренние пакеты (agent-2)
- `engine/internal/checksum` (SHA256/MD5/CRC32/CRC64/XXH64) → `crypto/sha256`, `hash/crc32`, `encoding/hex`.
- `engine/internal/encode` (base64/hex/varint/binary/UTF-16/JSON) → `encoding/{json,base64,hex,binary}`, `unicode/utf16`.
- `engine/internal/deflate` (DEFLATE/zlib/gzip/ZIP-reader) → `compress/zlib`, `archive/zip`.
- Далее `internal/pattern` (regexp), `internal/sys` (io/os/path/filepath/context/time/sync/strings/bytes/errors/fmt/math/flag).

## Текущее использование stdlib
- `av`: `crypto/sha256`, `encoding/hex` в `scan.go`/`signatures.go`; `encoding/json`, `base64`, `hex` в `signatures.go`; `regexp` в `rules_internal.go`/`customav_v2_ac.go`; `compress/zlib` в `customav_v2_pdf.go`; `archive/zip` в `customav_v2_office_ooxml.go`; `bytes/strings/path/filepath/time/sync/context/errors/fmt/math/io/os/testing` — вспомогательные.
- `archive`: `crypto/sha256`, `encoding/hex`, `hash/crc32`, `encoding/binary`, `io/fs`, `os`, `path/filepath`, `sync`, `time`, `bytes/context/errors/fmt/io/strings`.
- `cmd/fawarc`: `flag`, `fmt`, `os`, `io`, `strings`, `time`, `engine/archive`.

## Швы E1-1 (сделано)
- `av/internal/compat`: `SHA256Sum`, `CRC32IEEE`, `HexEncode/Decode`, `Base64Decode`, `JSONUnmarshal` — stdlib-реализация сейчас, переключение на `engine/internal/{checksum,encode}` после финальных сигнатур agent-2.
- `archive/internal/compat`: `SHA256Sum`, `CRC32IEEE`, `HexEncode`, LE uint16/32/64 — аналогично.
- Миграция: сначала новые вызовы только через compat; затем замена по файлам (hash/encoding → deflate/zip → regex → sys/CLI) с parity/fuzz-тестами.

## V3-1/V3-2 update (inventory refresh)
- New v3 files: av_v3.go (math, bytes via entropy helper), av_v3_lnk.go (bytes, path/filepath, strings), av_v3_pe.go (strings), pdf_fold.go (bytes), customav_v2_pdf.go, customav_v2_pe.go (debug/pe), customav_v2_office_ooxml.go (archive/zip), customav_v2_office.go (bytes/strings/fmt), customav_v2_script_run.go, tests (testing, archive/zip, encoding/base64, encoding/binary).
- Planned replacement order (E1-2): crypto/sha256 -> engine/internal/checksum; encoding/json,base64,hex,binary -> engine/internal/encode; compress/zlib + archive/zip -> engine/internal/deflate + own ZIP reader; regexp -> internal/pattern; debug/pe and filesystem/IO/CLI -> own internal sys/parsers.
- Compat seams created: engine/av/internal/compat and engine/archive/internal/compat (stdlib-backed now; swap to agent-2 internal APIs when delivered).

- V3-2: compat packages now have stdlib parity vector tests (SHA-256/CRC32/hex/base64/JSON/LE binary) so engine/internal/{checksum,encode,deflate} can be swapped in E1-2 with one-line adapters.

- E1-2 (started): av/internal/compat and archive/internal/compat now call engine/internal/checksum (Sum256/CRC32IEEE) and engine/internal/encode (Hex/Base64/LE binary); JSONUnmarshal still uses encoding/json pending internal JSON codec; compat vector tests pass against internal packages.

- E1-2 progress: av scan/signatures/script_dec (SHA-256/hex/base64/JSON shim) and CFB/MS-OVBA (LE binary -> encode), archive pack/verify/index/parse/wire (SHA-256/CRC32/LE binary -> compat->checksum/encode), fawarc list (hex -> encode) migrated. Remaining: encoding/json only in av compat (waiting internal/json), compress/zlib + archive/zip (waiting internal/deflate), regexp (pattern package TBD), ELF ByteOrder helpers; other stdlib sys/io/strings/os/time/flag remain for later v1.0 stages.

- E1-2/P1: regexp removed from all built-in AV rules/extractions/PDF ObjRe (pattern_rules.go, pattern_extract*.go); only av/signatures.go still imports regexp for custom SignatureDB signatures (P2 engine/internal/pattern); parity tests in pattern_parity_test.go.

- P2 prep: signature regex isolated in sigregex.go (only file importing regexp); signatures.go/stream_sig.go regexp-free. Observed pattern subset + rejection cases documented in PATTERN_V1.md.

- E1-2 progress 2: ELF parser migrated off encoding/binary to engine/internal/encode BE/LE helpers (avELFOrder); production stdlib left in av: archive/zip (OOXML, waiting internal/deflate ZIP reader), compress/zlib (PDF, waiting internal/deflate), regexp only in sigregex.go (P2 seam); encoding/json only in internal/compat JSONUnmarshal shim.

- E1-2 progress 3: PDF FlateDecode switched from compress/zlib to engine/internal/deflate.NewZlibReader (bounded io.LimitReader unchanged); compress/zlib gone from av/archive/fawarc production. Remaining av production stdlib: archive/zip (OOXML -> waiting engine/internal/zip), regexp only in sigregex.go (P2 seam), encoding/json only in compat JSONUnmarshal shim (waiting internal/json).

- E1-2 progress 4: OOXML ZIP access isolated behind av/internal/compat/zip.go (OpenZip/ZipReader/ZipEntry wrapping archive/zip, with ZIP roundtrip vector test in compat_test/zip_test). OOXML now calls compat.OpenZip; swapping to engine/internal/zip will touch only compat/zip.go. All remaining stdlib seams in av production live in av/internal/compat (JSONUnmarshal, OpenZip) or av/sigregex.go (regexp).

- E1-2 progress 5: encoding/json removed from av production. ParseSignatureDB (signatures.go) now parses sidecar JSON with engine/internal/json.Parse and maps fields manually (unknown keys ignored, null fields accepted, type errors wrap ErrSignatureDB; e1_json_test.go). compat.JSONUnmarshal and its encoding/json import removed. Remaining stdlib seams: archive/zip only in av/internal/compat/zip.go (waiting engine/internal/zip), regexp only in av/sigregex.go (P2).

- E1-2/P2 done: engine/internal/pattern implemented (zero-import Thompson NFA, O(n*states), byte-oriented ASCII case-fold, subset syntax, limits 4096 pattern/4096 nodes/128 depth/1000 repeat/8192 states, rejects backrefs/lookaround/atomic/conditionals/named groups) with own vectors + 1400 stdlib parity patterns + 6s fuzz (738k execs) PASS. av/sigregex.go switched to pattern.Compile with implicit "(?is)" prefix; regexp removed from av production. Remaining stdlib seam in av production: archive/zip only in av/internal/compat/zip.go (waiting engine/internal/zip).

- E1-2 progress 6 (final stdlib codec seams closed): av/internal/compat/zip.go now wraps engine/internal/zip (NewReader, Files, File.Open); OOXML analyzer reads through it. archive/zip is no longer imported in av production (only kept in zip_test.go as stdlib-fixture oracle). Remaining non-engine imports in av/archive/fawarc production are basic packages: bytes, context, debug/pe, errors, fmt, hash, io, io/fs, math, os, path/filepath, sort, strconv, strings, sync, time, unicode/utf16, unicode/utf8 (future sys shims). regexp/encoding-json/base64/hex/binary/crypto-sha256/crc32/zlib/archive-zip all removed from production.

- E1-3c final: all remaining basic stdlib packages in av/archive/fawarc/facade production were migrated to seams or own packages (errcore, strx, bytex, strconvx, unicodepoint, sortx, syncx, mathx, iox, contextx, timex, sys, pathx, fmtx, clix, pefmt). `go list` production imports for av/archive/cmd/fawarc/facade and compat are engine-only; tests may still use stdlib as reference oracles.
- stdlib-backed boundary seams kept for ABI/identity: iox (io interfaces + EOF identity, bytes.Reader compatibility), timex (Time alias in Entry.ModTime), contextx (context.Context API), sys (os.File/fs.FileMode public boundary), fmtx, clix. Real syscall/timer backends are E2 work; pathx is pure zero-stdlib.

- Alpha 0.18: internal/lzma gained encoder (still stdlib imports bufio/errors/fmt/io; not migrated), internal/xz writer now compresses via lzma.CompressLZMA2Chunk. AV v4 files have no new stdlib imports.

## Alpha 0.24 / Engine 1.4.0 (working tree)
- CustomAV v6 script detectors in av_v6.go/av_v6b.go: POWERSHELL_ETW_BYPASS (50), SCRIPT_HTA_DOWNLOAD_EXEC (50), STEALER_WEBHOOK_EXFIL (50), SCRIPT_LOLBIN_CHAIN (45), SCRIPT_PERSISTENCE_CHAIN (45); hook in customav_v2_analyze.go; tests v6_script_test.go (positive + clean FP).
- E2 scope: timex.Time = time.Time and sys aliases (*os.File/os.FileInfo/os.FileMode) are fixed public boundary ABI; full zero-stdlib for timex/sys requires ABI change, so they remain stdlib-backed documented seams; sys can later drop io/fs via os aliases. iox/contextx/fmtx remain documented ABI seams; pathx is pure zero-stdlib.
- Full engine go vet/test/Linux build green.

## Alpha 0.26 / Engine 1.6.0 (Pre-Beta 2 working tree)
- E2 cleanup: sys/sys.go no longer imports io/fs; aliases FileMode/FileInfo/DirEntry and ModePerm now come directly from os (ABI identical).
- Deflate crc32Update continues via checksum.CRC32IEEEUpdate slicing-by-16.
- FP audit baseline 450 clean files = 0 findings; EICAR 100; robustness mutation/fuzz tests remain green.
