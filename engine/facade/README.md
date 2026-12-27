
## Alpha 0.24 facade API: Inspect / Verify (Engine 1.4.0)
- Inspect(ctx, path) / InspectWithOptions(ctx, path, InspectOptions{MaxEntries, MaxTotalBytes}) returns InspectReport (Path, Size, Format, Files, Dirs, TotalSize, Limits) without extraction; defaults MaxEntries=100000, MaxTotalBytes=1<<40; limits return ErrInspectLimit; non-regular -> ErrNotRegularFile.
- Verify(ctx, path) / VerifyWithOptions(...) validates a FAWARC container integrity without extraction (entries count, total size limits, archive.Verify); non-container -> ErrNotArchiveContainer.
- Regression/FP: CustomAV v6 FP audit on 450 clean local files (System32/Go src/repo sample, excludes dist/.git/dialogue.txt) = 0 findings; FP fixes in PE/context detectors.
