# E1-3 design: stdlib-free plan + unified Engine facade

Status: E1-3a design (working tree `new-engine`, no releases/tags/version bumps).
Scope: `engine/av`, `engine/archive`, `engine/cmd/fawarc`, plus the new
`engine/facade` package and docs under `engine/`. Existing codec seams
(`internal/{checksum,encode,deflate,json,pattern,zip}`) are already in place.

## Part A - remaining base stdlib imports and shim plan

Machine inventory of production (non-test) imports in `av/`, `archive/`,
`cmd/fawarc/` is in `E13_STDLIB_INVENTORY.md`. Summary after E1-2/P2:

| Stdlib package | Files | Planned replacement |
|---|---:|---|
| `bytes` | 21 | `engine/internal/bytex` (zero-import byte primitives) |
| `strings` | 19 | `engine/internal/strx` (zero-import string helpers) |
| `fmt` | 15 | `engine/internal/fmtx` (small formatter/builder) |
| `io` | 15 | boundary ABI + `engine/internal/sys` adapter |
| `context` | 9 | boundary ABI (keep `context.Context` in API) |
| `time` | 8 | `engine/internal/timex` helpers; boundary `time.Time` |
| `os` | 8 | `engine/internal/sys` (stdlib-backed first, syscalls later) |
| `path/filepath` | 8 | `engine/internal/pathx` (pure string path logic) |
| `errors` | 5 | `engine/internal/errcore` (New/Is/As/Join) |
| `flag` | 3 | `engine/internal/clix` (tiny flag parser for fawarc) |
| `io/fs` | 3 | boundary `fs.FileMode` (archive public Entry) |
| `debug/pe` | 2 | `engine/internal/pefmt` (own PE parser) |
| `hash` | 2 | `engine/internal/hashx` / checksum interfaces |
| `sync` | 2 | `engine/internal/syncx` (channel/atomic primitives) |
| `math` | 1 | `engine/internal/mathx` (frexp + log2 polynomial) |
| `sort` | 1 | `engine/internal/sortx` (insertion/merge sort) |
| `strconv` | 1 | `engine/internal/strconvx` (Atoi/Parse/Format) |
| `unicode/utf16` | 1 | `engine/internal/unicodepoint` |
| `unicode/utf8` | 1 | `engine/internal/unicodepoint` |

No codec/format stdlib package remains in production (`crypto/sha256`,
`encoding/*`, `hash/crc32`, `compress/zlib`, `archive/zip`, `regexp` are gone
and covered by internal packages).

### Layering rule

1. **Zero-import core**: algorithms and data handling must import nothing.
   Existing codecs/pattern already meet this; new `internal/{bytex,strx,
   strconvx,unicodepoint,sortx,mathx,pathx,fmtx,errcore,pefmt,hashx,syncx}`
   are written with no imports (builtins, channels, slices, maps only).
2. **Stdlib-backed seam only while migrating**: `internal/sys` and `timex`
   start as thin wrappers over `os`/`io`/`time`, one call site per primitive,
   then swap internals to syscalls/civil-calendar math behind the same API.
3. **ABI boundary packages**: `context.Context`, `io.Reader/Writer/ReaderAt`,
   `io/fs.FileMode`, `time.Time`, `os.FileInfo` appear in public Go APIs
   (`av.Options`/`InputReader`/`Report`, `archive.Entry`/`Pack`/`Extract`,
   `fawarc`). Replacing these concrete types would break Fawusk/Go callers and
   report/schema compatibility, so they stay as boundary types; business logic
   moves behind internal zero-import helpers and only adapter files import
   them. Full removal is a separate v2 API decision.

### Phases and acceptance

| Phase | Packages / target imports | Key work | Acceptance |
|---|---|---|---|
| E1-3b | `bytex`, `strx`, `strconvx`, `unicodepoint`, `sortx`, `syncx` | byte/string search + builder, ASCII case fold, Atoi/format, UTF-8/UTF-16, sorting, mutex/wait via channels | replace `bytes`/`strings`/`strconv`/`unicode/*`/`sort`/`sync`; parity/fuzz tests; AV benchmarks unchanged (+/-5%) |
| E1-3c | `errcore`, `fmtx` | sentinel errors, wrapping/Is/As, `%s/%d/%x/%q/%v` subset formatter | golden string parity for errors/findings/details; remove `errors`/`fmt` imports from core files |
| E1-3d | `pathx`, `sys` | Clean/Join/Base/Dir/Abs/Rel/ToSlash windows+unix rules; Open/Stat/ReadDir/MkdirAll/Remove/Rename/Walk | archive extraction/pack/fawarc tests on Windows; path traversal tests stay green; remove `path/filepath`/`os` imports from logic files |
| E1-3e | `timex`, `mathx`, `hashx`, `pefmt` | civil calendar/DOS time/RFC3339, log2 parity, hasher interface, PE DOS/COFF/sections/imports parser | time/math/PE fixture parity tests; `debug/pe`, `time`, `math`, `hash` gone from av/archive logic |
| E1-3f | `clix` + `sys` backend | fawarc own flag parsing; optional build-tagged syscall backend (`sys_windows.go`, `sys_linux.go`) | CLI golden tests; boundary stdlib imports confined to documented adapter files |

Guardrails for all phases: zero external deps, no file/path allowlists, no
network/telemetry, bounded memory/time, typed errors, report JSON v2 / FAWARC01
/ FAWENG01 compatibility, FP self-tree `clear` score 0, EICAR 100.

## Part B - unified Engine facade

### Package placement and import cycle

The root package `engine` implements the FAWENG01 container core and is
imported by `engine/archive` (`archive.Options.Engine engine.Options`,
`engine.Indexed`, `engine.NewWriter`, block constants) and by `engine/av`
(`engine.OpenIndexedContext` for `ScanFAWENG`). A typed facade in the root
package that calls `av`/`archive` would therefore form
`engine -> av/archive -> engine` import cycles. Breaking that requires moving
the FAWENG container implementation below the root package (for example
`engine/internal/faweng` with root re-exports), which touches agent-2 root
files and is out of scope for E1-3.

Decision: the typed unified facade lives in **`engine/facade`** (`package
facade`). It imports root `engine` (tests/format constants if needed),
`engine/av`, `engine/archive` and never the reverse; `av` and `archive` remain
typed packages with unchanged APIs. Fawusk can talk to one package
(`engine/facade`) for scanning/archive operations and keep root `engine` for
codec/version APIs. If the root container core is later moved below root, the
same API can be promoted/re-exported as `engine.Engine` without changing
callers' method set.

### API

```go
package facade

type Config struct {
    AV      av.Options
    Archive archive.Options
}

type Engine struct{ /* immutable config */ }

func New(cfg Config) *Engine
func Default() *Engine
func (e *Engine) Config() Config

// AV scanning (typed av types)
func (e *Engine) Scan(ctx context.Context, in av.Input) (av.Report, error)
func (e *Engine) ScanReader(ctx context.Context, in av.InputReader) (av.Report, error)
func (e *Engine) ScanFAWARC(ctx context.Context, path string) (av.Report, error)
func (e *Engine) ScanFAWENG(ctx context.Context, path string) (av.Report, error)
func (e *Engine) ScanArchive(ctx context.Context, path string) (av.Report, error)

// FAWARC01 packing/extraction (typed archive types)
func (e *Engine) Pack(w io.Writer, roots []string) error
func (e *Engine) Extract(ctx context.Context, path, dst string, opts archive.ExtractOptions) error

// Format detection
type Kind string // unknown/fawarc01/faweng01/pe/elf/pdf/ole2/zip/gzip/text/binary
type FormatInfo struct { Name string; Kind Kind; Container bool; Archive bool }
func DetectFormat(data []byte) FormatInfo
func (e *Engine) DetectFormat(data []byte) FormatInfo
```

`Engine` is immutable and safe for concurrent use. Zero `Config` selects
`av`/`archive` defaults. Per-call scan/archive options are not duplicated:
callers build a facade with `Config`; `Extract` keeps per-call
`archive.ExtractOptions`.

### Dispatch matrix

| Method | Input | Behavior |
|---|---|---|
| `Scan` | `av.Input` bytes | `av.Scan(ctx, in, cfg.AV)` |
| `ScanReader` | `av.InputReader` stream | `av.ScanReader(ctx, in, cfg.AV)` bounded streaming |
| `ScanFAWARC` | path | `av.ScanFAWARC(ctx, path, cfg.AV)` (FAWARC01 container) |
| `ScanFAWENG` | path | `av.ScanFAWENG(ctx, path, cfg.AV)` (FAWENG01 container) |
| `ScanArchive` | path | magic detect: FAWARC01 -> `ScanFAWARC`; FAWENG01 -> `ScanFAWENG`; else stream regular file via `ScanReader` with base name |
| `Pack` | `io.Writer`, roots | `archive.Pack(w, roots, cfg.Archive)` |
| `Extract` | archive path, dst, opts | open/stat regular file, `archive.OpenReaderAtContext`, `ExtractTo`; ctx checked before open, after validation, after extraction |
| `DetectFormat` | bytes | magic dispatch for engine containers, PE/ELF/PDF/OLE2/ZIP/GZIP; bounded text/binary heuristic; empty -> unknown |

Errors/limits: `ErrNotRegularFile` for directory/non-regular inputs; AV
errors (`av.ErrLimit`, `av.ErrSignatureDB`, `context.Canceled`, ...) and
archive errors (`archive.ErrCorrupt`, `archive.ErrLimit`, ...) pass through
unchanged so callers keep `errors.Is` semantics. Nil writer returns a typed
error from `Pack`.

### Test plan / current verification

`engine/facade/facade_test.go` covers: format detection table; Scan/ScanReader
parity; `MaxBytes` limit/canceled context propagation; FAWARC pack ->
`DetectFormat` -> `ScanFAWARC`/`ScanArchive` -> `Extract` roundtrip; FAWENG
container dispatch/`ScanFAWENG` parity; plain-file fallback; directory
`ErrNotRegularFile`; nil writer; nil `*Engine` config safety.

## Facade promotion plan: `engine/facade` -> `engine.Engine` (agent-2, root files)

Current state prepared for zero-API-change promotion:
- `engine/facade` does NOT import root `engine`; it imports only `engine/av`, `engine/archive` plus boundary stdlib (`context/errors/io/os/path/filepath`).
- Root package `engine` cannot import `engine/facade` today because `av` and `archive` import root `engine` (FAWENG container core), forming `engine -> facade -> archive/av -> engine`. Do not add that import until the FAWENG core move below is done.

Refactor steps (root engine/*.go owned by agent-2):
1. Extract FAWENG container core from root `engine` into `engine/internal/faweng` (Options, Level constants, Indexed, Writer, Reader, container/wire/codec helper code). Root keeps API via type aliases and tiny wrappers (`type Options = faweng.Options`, `type Level = faweng.Level`, `type Indexed = faweng.Indexed`, `type Writer = faweng.Writer`, const vars, `NewWriter`, `OpenIndexed*` wrappers). Root tests/codecs keep compiling unchanged.
2. Switch imports in `engine/archive` and `engine/av` from `"engine"` to `"engine/internal/faweng"` where they use the container core (`archive`: Options/Level/Indexed/NewWriter/OpenIndexed*/block constants; `av`: `OpenIndexedContext`). Public APIs of av/archive and all tests stay exactly the same.
3. In root `engine`, add `facade.go` importing `engine/facade`: re-export `type Engine = facade.Engine`, `type Config = facade.Config`, `type Kind = facade.Kind`, `type FormatInfo = facade.FormatInfo`, wrapper `New`/`Default`/`DetectFormat`, aliases for `ErrNotRegularFile` and format Kind constants; optionally re-export NewReader/Scan helpers if desired. Methods on `Engine` come through the type alias automatically.
4. Verify cycle gone (`go list -deps ./engine | grep facade`), run `go vet ./...` and `go test ./...`; facade tests already cover the behavior.
5. Agent-2 switches `customav_lawo_adapter.go` and Fawusk to `engine.Engine` facade; `engine/facade` path remains valid for direct users if kept.

Checklist before step 3: no import of root `"engine"` anywhere under `engine/av`, `engine/archive`, `engine/facade` (verify with `go list -f '{{join .Imports " "}}' ./av ./archive ./facade`).

Migration in production av/archive/fawarc: removed strings, sort, sync, math, strconv, unicode/utf8, unicode/utf16, hash; bytes remains only at bytes.NewReader sites (5 files). pool.go uses syncx bounded pools (readbuf cap 16, sample cap 1); archive mutex is *syncx.Mutex initialized in OpenReaderAt; hash fields use local archiveHash interface. Remaining stdlib packages: bytes(NewReader), context, debug/pe, errors, flag, fmt, io, io/fs, os, path/filepath, time (11 vs 19 before). See E13_STDLIB_INVENTORY.md.

## E1-3b status (working tree, no release bump)

Delivered zero-stdlib internal packages (parity/bench tests in each):
- unicodepoint: UTF-8 DecodeRune/EncodeRune/RuneLen/AppendRune/Valid/RuneCount + UTF-16 Decode/Encode.
- strconvx: ParseUint/ParseInt/Atoi/Quote (bases, signs, ranges, prefixes).
- strx: Contains/Index/Join/Repeat/Split/Map/ToLower/ToUpper/EqualFold/Trim/Builder.
- bytex: Contains/ContainsAny/Count/Equal/HasPrefix/Index/IndexByte/ReplaceAll/ToLower/Trim/Buffer.
- sortx: generic in-place heapsort Slice (zero allocs, sort.Slice-compatible).
- syncx: channel Mutex (NewMutex), bounded Pool (NewPool/NewPoolN).
- mathx: Log2 (range reduction + atanh series), Round.

## E1-3c status (working tree, no release bump)

- Added internal packages: iox, contextx, timex, sys, pathx, fmtx, clix, errcore, pefmt.
- errcore and pefmt are zero-stdlib (pefmt uses internal/encode only); pathx now has a pure zero-stdlib lexical implementation (Clean/Base/Dir/Ext/IsAbs/FromSlash/Join/Rel/Abs, Windows + Unix platform files, parity tests vs path/filepath, Linux test cross-compiled), depending only on internal/errcore and sys.Getwd. iox is split: stdlib ABI boundary in iox.go (type aliases/sentinels/NewReader) plus zero-stdlib implementations of ReadAll/ReadFull/LimitReader/SectionReader/Pipe (syncx/errcore only, parity+edge tests). contextx/timex/sys/fmtx/clix remain stdlib-backed ABI seams (public types are stdlib aliases required by the facade/container API; a real syscall/timer backend is E2 scope, documented in E13_STDLIB_INVENTORY.md).
- Facade readiness test `engine/facade/facade_ready_test.go`: EICAR Scan/ScanArchive, nested FAWARC detection via Pack+ScanArchive, 16 concurrent EICAR scans; PASS.
- Migrated av/archive/fawarc/facade/compat off all remaining 11 stdlib imports. go list Imports for ./facade ./av ./archive ./cmd/fawarc ./av/internal/compat ./archive/internal/compat shows only engine/... packages (0 direct stdlib imports).
- debug/pe replaced by own pefmt (PE32/PE32+, sections, entry, import libraries/symbols, bounded parsing), verified by pefmt fixture tests and all existing AV PE tests.
- Public ABI preserved via aliases: contextx.Context, timex.Time, sys.FileMode/FileInfo, iox.Reader/Writer/Closer/ReaderAt.
- Full engine go vet ./... = 0; go test -count=1 ./... PASS.

## Facade promotion DONE (26.12.2026, agent-2)

Steps 1-5 of the promotion plan below are implemented: FAWENG core is in
`engine/internal/faweng`; root `engine/faweng_api.go` keeps the container API
(aliases/wrappers); root `engine/facade.go` re-exports `Engine = facade.Engine`
plus Config/Kind/FormatInfo/New/Default/DetectFormat/ErrNotRegularFile/Kind*;
`archive`/`av`/`cmd/fawarc`/`facade_test` import `engine/internal/faweng`;
Fawusk `customav_lawo_adapter.go` uses `engine.Default()`. Root
`context_api_test.go` lost its direct access to unexported `Indexed.ra` and now
tests mid-read cancellation through public `OpenIndexed` with an
`armed`-later `ReaderAt`. Added root `facade_alias_test.go` (aliases, EICAR
score 100, MaxBytes limit, ErrNotRegularFile). Full `go vet ./...` 0 and
`go test -count=1 ./...` PASS in engine and Fawusk; Windows and Linux Fawusk
builds OK. `internal/pathx` is now zero-stdlib (agent-1).

## Alpha 0.24 / Engine 1.4.0 (working tree)
- CustomAV v6 script detectors in av_v6.go/av_v6b.go: POWERSHELL_ETW_BYPASS (50), SCRIPT_HTA_DOWNLOAD_EXEC (50), STEALER_WEBHOOK_EXFIL (50), SCRIPT_LOLBIN_CHAIN (45), SCRIPT_PERSISTENCE_CHAIN (45); hook in customav_v2_analyze.go; tests v6_script_test.go (positive + clean FP).
- E2 scope: timex.Time = time.Time and sys aliases (*os.File/os.FileInfo/os.FileMode) are fixed public boundary ABI; full zero-stdlib for timex/sys requires ABI change, so they remain stdlib-backed documented seams; sys can later drop io/fs via os aliases. iox/contextx/fmtx remain documented ABI seams; pathx is pure zero-stdlib.
- Full engine go vet/test/Linux build green.
