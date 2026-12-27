# Engine 2.0.0 compatibility

- **Versions:** Engine 2.0.0 / lawo-av/2.0.0 / Fawusk Beta 1.
- **Go module:** `engine/v2` (root `go.mod`: `require engine/v2 v2.0.0`, `replace engine/v2 => ./engine`). Zero third-party dependencies.
- **Platforms:** Windows amd64, Linux amd64 (Go 1.25+).
- **Archive formats:** FAW 1-3 read; FAW 4 v1 read/write, format frozen at Beta 1 (golden fixtures in `internal/faw4/testdata/`, SHA-256 pinned); legacy PBKDF2 (KDF ids 0/1) readable, new default scrypt + AES-256-GCM.
- **Public API:** `facade.Engine.Inspect/InspectWithOptions`, `Verify/VerifyWithOptions`; codecs/archive/AV packages keep their Beta 1 signatures.
- **CustomAV v6:** `lawo-av/2.0.0`, report JSON compatible with v2+ (`engine`, `version`, `verdict`, `score`, `complete`, `scan_scope`, `findings`, `container_format`).
- **Stability promise:** no breaking format/API changes within Beta 1.x; FAW 4 v1 stays readable forever.

## Fawusk Beta 1 / Engine 2.0.0 - final
- Versions: Engine 2.0.0 / lawo-av/2.0.0 / appVersion beta 1; module path `engine/v2`.
- Pattern leading-byte prefilter (`internal/pattern/lead.go`): `MatchLiteral64KiB` 620.3 -> 348.7 ns/op (115559 -> 205551 MB/s, ~1.78x); `MatchClass64KiB` 536845 -> 255947 ns/op (133.52 -> 280.06 MB/s, ~2.1x); 3 allocs/op.
- CRC-64 ECMA slicing-by-16 (`internal/checksum/crc64.go`): 29,156 -> 21,032-21,067 ns/op (2247.78 -> 3110-3116 MB/s, ~1.38x), 0 allocs.
- MD5 branchless four 16-round loops (`internal/checksum/md5.go`): 166,850 -> 139,198 ns/op (392.78 -> 470.81 MB/s, ~1.20x), 0 allocs.
- Base64 12-bit pair tables (`internal/encode/base64.go`, `base64_table.go`): 71,244 -> 54,775-55,147 ns/op (919.88 -> 1188-1196 MB/s, ~1.3x), 2 allocs.
- Fuzz 30 s each sequential (GOMAXPROCS=2, -parallel=2), 7 targets PASS: LZMA1 142,786 execs, LZMA2 121,492, xz 216,328, DecodeBlock 1,037,204, ScanAVInput 980,159, OpenIndexed 397,050, CompileMatch 1,563,873; no crashes.
- Soak: `go test -count=2 archive/av/zip/zstd/xz/lzma/facade` PASS.
- CustomAV v6: FP audit on 1200 clean local files (System32/GOROOT src/repo) -> 0 findings; EICAR 100 / FP clear 0 PASS.
- Public API: `facade.Engine.Inspect/InspectWithOptions` and `Verify/VerifyWithOptions`; `DecodeBlock(0, data)` canonical-empty fix; CustomAV v6 detectors (wave1 scripts, wave2 PE/ELF/Office).
- Build: `go vet ./...` = 0; `go test -p 1 -count=1 -timeout=600s ./...` PASS; `GOOS=linux go build ./...` = 0; zero-byte `.go` = 0.
