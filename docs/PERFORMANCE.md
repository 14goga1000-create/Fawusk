# Alpha 0.9 local measurements

Go 1.27.2, Linux sandbox limited to 2 vCPU. These are exploratory local measurements, not WinRAR/7-Zip comparisons or actual Windows/four-physical-core benchmarks. Filesystem cache not flushed; ordered runs, two trials per configuration. Values are means of those two trials. Requested CPU 4 clamps to effective 2 in this sandbox; differences between those rows do not demonstrate four-core scaling.

FAW 3 Fast; pack timing excludes AV. Catalogue timing reads metadata only; Scan is full CustomAV; Extract is full secure extraction including scanning/integrity and staging. Data: large = 32 deterministic random binary files x 2 MiB (64 MiB); small = 2,000 plain-text files x 256 bytes. No malicious data. Peak RSS is process VmHWM sampled every 10 ms across both trials and all stages, not a separate per-stage peak, a hard cap or a guaranteed maximum on other systems.

| Dataset | CPU requested / effective | Memory budget MiB | Pack s | Catalogue s | Scan s | Secure extract s | Process peak RSS MiB |
| --- | --- | --- | --- | --- | --- | --- | --- |
| large | 1 / 1 | 256 | 0.331 | 0.0003 | 0.623 | 0.717 | 87.5 |
| large | 1 / 1 | 512 | 0.246 | 0.0002 | 0.605 | 0.629 | 94.6 |
| large | 2 / 2 | 256 | 0.175 | 0.0003 | 0.612 | 0.683 | 79.1 |
| large | 2 / 2 | 512 | 0.205 | 0.0003 | 0.689 | 0.694 | 84.6 |
| large | 4 / 2 | 256 | 0.178 | 0.0002 | 0.603 | 0.663 | 85.0 |
| large | 4 / 2 | 512 | 0.168 | 0.0002 | 0.592 | 0.690 | 80.2 |
| small | 1 / 1 | 256 | 0.030 | 0.0028 | 0.042 | 0.090 | 47.6 |
| small | 1 / 1 | 512 | 0.025 | 0.0027 | 0.041 | 0.080 | 45.6 |
| small | 2 / 2 | 256 | 0.024 | 0.0027 | 0.034 | 0.081 | 34.6 |
| small | 2 / 2 | 512 | 0.023 | 0.0026 | 0.035 | 0.080 | 37.2 |
| small | 4 / 2 | 256 | 0.023 | 0.0026 | 0.037 | 0.084 | 42.7 |
| small | 4 / 2 | 512 | 0.022 | 0.0026 | 0.037 | 0.081 | 36.1 |

## Measured algorithmic optimization
On a synthetic 10,000-file report, median linear reference-model lookup: 199626 ns; cached lookup: 79.91 ns (3 runs). This isolates one row-state lookup, excludes one-time index construction and GDI/UI rendering, and does not imply comparable whole-application acceleration.

Entry status aggregation is now built once per report and reused, rather than rescanning all file states for each row paint. Indexed decode progress notifications are throttled to about 120 ms plus final byte completion. This reduces notification work, not decoding complexity. Source/detection limits and archive format are unchanged.

Reproduce: build a Linux test binary; generate fixtures described above; set FAWUSK_BENCH_ROOT, FAWUSK_BENCH_CPU, FAWUSK_BENCH_MEMORY, FAWUSK_BENCH_DATASET and FAWUSK_BENCH_OUTPUT; run TestResourceMeasurements09. Microbenchmarks: go test -run ^$ -bench BenchmarkEntryColor -benchmem -count 3. Generated datasets/logs/output JSON are not bundled.
