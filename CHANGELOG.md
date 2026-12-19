# Changelog

## Alpha 0.9.2
- CustomAV update #2: per-file and aggregate `coverage` with approved `skipped_type` reasons; clear requires full coverage; legacy reports remain readable.
- Streaming byte rules over all bytes with bounded memory (256 KiB overlap + 1 MiB chunk): large data/text/scripts are `full`/`all_bytes`; 16 MiB byte-rule cap and 2 MB/10 MB script/text cut-offs removed.
- Honest structural limits: PE > 16 MiB → `pe_structure_prefix`, nested ZIP/FAW > 16 MiB → `nested_archive_over_limit`, RAR/7z/TAR/gzip/bzip2/xz → `nested_container_unsupported`, large `.class` → `content_prefix_only`.
- Coverage line in report summary and GUI captions; RU/EN strings. Version bump to alpha 0.9.2.

## Alpha 0.9.1
- CustomAV update #1: encrypted reports (FAWSEC1: AES-256-GCM + PBKDF2-HMAC-SHA256, 200,000 iterations), menu items 1015/1016 and CLI `--report-encrypted` / `--decrypt-report`. Ordinary JSON export unchanged.

## Alpha 0.9
- Native context menu, properties and clipboard names.
- Selective staged extraction with whole-archive scanning/integrity, retained paths and empty folders.
- Asynchronous packing summary and unchecked-by-default skip checkbox with separate risk confirmation.
- Byte/stage/time progress, conditional rate/ETA and clearer security reasons.
- Selection persistence, cached report-state lookup, indexed selection matching and throttled indexed progress.
- Reproducible resource measurements with explicit 2-vCPU/soft-memory caveats.

## Alpha 0.8.1
- Pack selected rows (one or multiple) instead of always packing the current directory.
- Native multi-selection and explicit selection painting.
- Per-operation Yes/No/Cancel CustomAV scan choice before saving; No skips only packing analysis.
- Packing-block message no longer claims extraction failed. Structural checks and opening/extraction scanning unchanged.

## Alpha 0.8
- Native resource Settings dialog in the overflow menu, saved CPU/soft Go-memory budgets.
- Persistent RU/EN switch; translated controls/system errors/progress/report headings.
- Resource-aware FAW 3 scheduling; format and security quotas unchanged.
- Source-only distribution and removal of duplicated older reference engines.

## Retained from 0.7.1
CustomAV Faw Edition, explicit archive-bound risk consent, MIT licence/NOTICE, collaboration documents, single-path windows, details table, FAW 1/2/3 and standard ZIP, restricted preview, staging/no-overwrite and owned Temp cleanup.
