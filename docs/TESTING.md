# Alpha 0.9 delivery checks

Go 1.27.2, Linux sandbox with 2 vCPU, Windows x64 cross-build. Native Windows EXE/GUI checks use Wine 10.0/Xvfb, not real Windows 10/11. EXE unsigned. Generated logs/artwork/binaries/fixtures are outside the source archive.

Full Linux race run: 98 main-package tests + 5 SDK tests passed (103 total), 4 opt-in/environment skips. Full Windows/Wine run: 108 main tests + 5 SDK tests passed (113 total), 5 skips. Fuzz seed executions also passed; not counted as normal tests. Linux/Windows vet passed. Test logs are not bundled.

New coverage: selected folders/files and empty folders in FAW 1/2/3/ZIP; missing/unsafe selection; unselected EICAR still blocking until eligible explicit consent; unselected corrupt FAW 3 groups preventing publication; nested readers not inheriting outer selection; indexed large selection; packing scope/counts; telemetry/rate/ETA logic; cached file-state aggregation. Native GUI tests cover multiple/mouse selection, selected-folder packing, new packing summary/default checkbox, default-No risk rejection then explicit acceptance, clipboard/properties commands and selective extraction through its destination dialog. Inherited compatibility, security, source mutation, quotas, cancellation, staging/no-overwrite, Temp, settings and RU/EN tests retained.

Visual QA: native context menu, RU/EN packing summary and release cover inspected. Normal DPI/Wine only; real Windows, high DPI, accessibility/readers and installed external viewers need additional testing.

Resource measurements: 24 trials in 12 isolated processes, synthetic large files and 2,000 small files, requested CPU 1/2/4 and 256/512 MiB budgets. Only 2 vCPU available, so requested 4 clamps to 2. Details, limitations and reproduction in PERFORMANCE.md. No commercial-AV quality, real-four-core or WinRAR/7-Zip superiority claim.
