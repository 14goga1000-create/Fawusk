# E1-3 stdlib inventory (production, non-test)

Updated after E1-3c migration. Scope: `engine/av`, `engine/archive`, `engine/cmd/fawarc`, plus `engine/facade` and internal compat shims (production files; `_test.go` excluded; imports of `engine/...` excluded).

## Remaining direct stdlib imports

| Stdlib package | Files |
|---|---:|
| none | 0 |

`go list -f '{{.Imports}}' ./facade ./av ./archive ./cmd/fawarc ./av/internal/compat ./archive/internal/compat` lists only `engine/...` packages.

## Internal seams (stdlib-backed boundary / future real backends)

- zero-stdlib cores (no stdlib imports): `bytex`, `strx`, `strconvx`, `unicodepoint`, `sortx`, `syncx`, `mathx`, `errcore`, `pefmt` (pefmt imports only internal/encode); `bytex`/`strx` import only sibling `unicodepoint`; `pathx` is a pure lexical path implementation (imports only `errcore` + `sys.Getwd` for Abs, Windows/Unix platform files).
- `iox` is split: `iox.go` is a minimal stdlib-backed ABI boundary (bytes/io type aliases, EOF/ErrClosedPipe sentinels, `NewReader` hot-path `*bytes.Reader`), while `LimitReader`/`ReadAll`/`ReadFull`/`SectionReader`/`Pipe` live in zero-stdlib files (`readall.go`, `section.go`, `pipe*.go`) importing only `syncx`/`errcore` and covered by parity/edge tests (`iox_core_test.go`).
- stdlib-backed ABI seams (intentional boundary: public types stay stdlib aliases for facade/container ABI; real syscall/timer backends are E2): `iox` boundary above, `contextx` (context.Context alias + Background/With*), `timex` (time.Time alias + Now/Since/Unix/RFC3339), `sys` (os/io-fs file ops + aliases + Getwd/Exit), `fmtx` (exact fmt formatting), `clix` (flag subset wrapper).
- public ABI stays identical because seams use type aliases (`contextx.Context = context.Context`, `timex.Time = time.Time`, `sys.FileMode = fs.FileMode = os.FileMode`, `iox.Reader/Writer/... = io.*`).

## Migration history

- E1-3b: strings, bytes (except NewReader), strconv, unicode/utf8|utf16, sort, sync, math, hash -> zero-stdlib internal packages.
- E1-3c: remaining bytes/context/errors/flag/fmt/io/io-fs/os/path/filepath/time/debug-pe migrated to seams; debug/pe replaced by own `pefmt` (PE32/PE32+, sections, entry point, imports libraries/symbols); 0 direct stdlib imports in production av/archive/fawarc/facade/compat.
- Next (E2): replace stdlib-backed seams with real Windows/Linux backends (iox/context/time zero-import, sys syscall-backed, fmtx/clix zero-import) while keeping the same ABI aliases where possible and parity tests green. pathx already completed as pure lexical implementation (E1-3c follow-up).
