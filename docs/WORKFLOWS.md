# Alpha 0.9 workflows

## File context menu
Right-click the file table. A right-click on an unselected row selects that row; right-clicking an already selected row preserves a multiple selection. Shift+F10/keyboard context menu uses the existing selection. Open and Properties require exactly one selected row; Copy name accepts multiple rows. Ctrl+A selects visible/current table rows, not recursive descendants. Sorting keeps selected names. Double-click a folder to navigate, a permitted archived media/document to preview; scripts/executables remain blocked for archive preview.

## Packing
Select filesystem rows (Ctrl/Shift supported) and use Pack selected or the Pack button. With no rows selected, the button packs the current path. Choose destination, then review the asynchronously calculated recursive counts and input bytes. Preparation can be cancelled. Summary files/folders include selected roots; directory allocation bytes are excluded. Later source changes may stop packing because the real packing plan/source snapshots are checked again.

Skip CustomAV is unchecked by default and not saved to settings. Enabling it requires a separate default-No warning; cancelling either dialog publishes nothing. Only creation analysis is skipped; path/link/size/cancellation/no-overwrite checks remain. Opening/extraction scan independently later; a skip never creates a green verdict or extraction consent.

## Selected extraction
Open an archive, wait for whole-archive scanning, enter folders and select entries. Right-click > Extract selected. The ordinary Extract button still extracts the whole archive. The destination picker starts in the archive's parent directory; a new non-existing result folder is created. Original relative paths are retained; selected folders include descendants/empty folders. No automatic execution. All outer data are still decoded, checksum-verified and scanned. This does not promise faster decoding, selected-only approval or avoidance of unselected warnings. Existing explicit risk consent may override eligible static findings, but not structural corruption/unsafe paths/quota failures.

## Progress
Known original byte totals are shown for measured read/compression stages, not inferred from percentages. Stage elapsed time continues on a 500-ms timer even when metadata or final flush provides no bytes. Rate is the stage average; approximate remaining stage time appears only after at least 2 seconds and 1 MiB processed, with a recent byte update. Unknown/stale stages show no rate/ETA. It is an estimate, not a completion guarantee; antivirus and final publication add stages. Each progress bar is stage-relative. Successful packing/extraction status also shows total execution time (excluding the user confirmation wait).

## Security
Suspicious indicators do not prove infection. EICAR is a harmless test signature; incomplete/manual-review/structural failure are separate states. Structural failures do not get a risk bypass. Explanatory reports and machine identifiers remain; false positives and unknown threats are possible. Do not disable system antivirus to use this unsigned alpha.
