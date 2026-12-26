# E1 / AV pattern plan (stdlib-free regexp replacement) — DONE

`regexp` is no longer imported anywhere in `engine/av` production code.
`stdlib` parity/security tests may still use `regexp` as a reference oracle.

## What was replaced
- Built-in command rules (`rules_internal.go`): hand-written bounded matchers in `pattern_rules.go` (line-scoped windows, word boundaries); same prefilter AC and case folding.
- Script download + URL detection: `avScriptDownloadMatch` / `avURLMatch` replace the old regexps in `context.go`, `context_stream.go`, `customav_v2_script_stage.go`.
- Script extraction (`customav_v2_script.go`, `script_dec.go`): `pattern_extract*.go` scan PowerShell `-EncodedCommand`, `FromBase64String`, base64 blobs, `String.fromCharCode`, `\xNN`, `%XX`/`%uXXXX`, `Chr(...)` sequences, `StrReverse`, decimal tokens; parity-tested against the old regexes (`pattern_parity_test.go`).
- PDF object count: `avV2CountPDFObjects` replaces `avV2PDFObjRe`.
- Custom `SignatureDB` regex signatures: `engine/internal/pattern` — zero-import bounded Thompson NFA (`Compile`/`MustCompile`/`Match`/`MatchString`), O(n*states), no backtracking; subset: literals, classes, `\d\s\w` + negations, `.`, groups/alternation, quantifiers `* + ? {m,n}` + lazy, anchors `^ $ \A \z \b \B` + `(?m)`, inline flags `i/s/m`; rejects backrefs, lookaround, atomic/conditional groups, named groups; limits pattern 4096, AST 4096, depth 128, repeat 1000, states 8192. `av/sigregex.go` calls `pattern.Compile("(?is)"+expr)`.

## Verification
- `pattern` package: own vectors/limits/errors, generated parity vs `regexp`, fuzz 738k execs PASS.
- `av`: `TestPatternBuiltinsParity`, `TestPatternExtractParity`, existing signature/streaming/bugfix tests green; full engine vet/test green.
- Working tree `new-engine`, no release/tag; changes uncommitted.
