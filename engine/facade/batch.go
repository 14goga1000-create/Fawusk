package facade

import (
	"engine/v2/av"
	"engine/v2/internal/contextx"
	"engine/v2/internal/sys"
)

func safeBatchProgress(progress func(BatchProgress), p BatchProgress) (panicked bool) {
	if progress == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	progress(p)
	return false
}

// BatchOptions controls Scan/Inspect/Verify batch operations.
type BatchOptions struct {
	Inspect  InspectOptions
	MaxFiles int
	Progress func(BatchProgress)
}

// BatchProgress reports one completed or cancelled batch item.
type BatchProgress struct {
	Index     int    `json:"index"`
	Path      string `json:"path"`
	Completed bool   `json:"completed"`
	Failed    bool   `json:"failed"`
	Cancelled bool   `json:"cancelled"`
}

// BatchItemResult preserves typed per-file outcomes.
type BatchItemResult struct {
	Path    string        `json:"path"`
	Inspect InspectReport `json:"inspect,omitempty"`
	Verify  VerifyReport  `json:"verify,omitempty"`
	Scan    av.Report     `json:"scan,omitempty"`
	Error   string        `json:"error,omitempty"`
}

// BatchResult aggregates batch outcomes while retaining per-file failures.
type BatchResult struct {
	Items     []BatchItemResult `json:"items"`
	Succeeded int               `json:"succeeded"`
	Failed    int               `json:"failed"`
	Cancelled bool              `json:"cancelled,omitempty"`
}

// VerifyBatch verifies multiple FAWARC paths without extracting.
func (e *Engine) VerifyBatch(ctx contextx.Context, paths []string, opts BatchOptions) (BatchResult, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	limit := opts.MaxFiles
	if limit == 0 {
		limit = 10000
	}
	if limit < 0 {
		return BatchResult{}, ErrInspectLimit
	}
	if len(paths) > limit {
		return BatchResult{}, ErrInspectLimit
	}
	out := BatchResult{Items: make([]BatchItemResult, 0, len(paths))}
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			out.Cancelled = true
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Cancelled: true})
			return out, err
		}
		r, err := e.VerifyWithOptions(ctx, path, opts.Inspect)
		item := BatchItemResult{Path: path, Verify: r}
		if err != nil {
			item.Error = err.Error()
			out.Failed++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Failed: true})
		} else {
			out.Succeeded++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Completed: true})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// InspectBatch inspects multiple file paths without extracting.
func (e *Engine) InspectBatch(ctx contextx.Context, paths []string, opts BatchOptions) (BatchResult, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	limit := opts.MaxFiles
	if limit == 0 {
		limit = 10000
	}
	if limit < 0 || len(paths) > limit {
		return BatchResult{}, ErrInspectLimit
	}
	out := BatchResult{Items: make([]BatchItemResult, 0, len(paths))}
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			out.Cancelled = true
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Cancelled: true})
			return out, err
		}
		r, err := e.InspectWithOptions(ctx, path, opts.Inspect)
		item := BatchItemResult{Path: path, Inspect: r}
		if err != nil {
			item.Error = err.Error()
			out.Failed++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Failed: true})
		} else {
			out.Succeeded++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Completed: true})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// ScanBatch scans multiple file paths using automatic archive/container dispatch.
func (e *Engine) ScanBatch(ctx contextx.Context, paths []string, opts BatchOptions) (BatchResult, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	limit := opts.MaxFiles
	if limit == 0 {
		limit = 10000
	}
	if limit < 0 || len(paths) > limit {
		return BatchResult{}, ErrInspectLimit
	}
	out := BatchResult{Items: make([]BatchItemResult, 0, len(paths))}
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			out.Cancelled = true
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Cancelled: true})
			return out, err
		}
		st, err := sys.Stat(path)
		if err == nil && !st.Mode().IsRegular() {
			err = ErrNotRegularFile
		}
		var r av.Report
		if err == nil {
			r, err = e.ScanArchive(ctx, path)
		}
		item := BatchItemResult{Path: path, Scan: r}
		if err != nil {
			item.Error = err.Error()
			out.Failed++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Failed: true})
		} else {
			out.Succeeded++
			safeBatchProgress(opts.Progress, BatchProgress{Index: i, Path: path, Completed: true})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
