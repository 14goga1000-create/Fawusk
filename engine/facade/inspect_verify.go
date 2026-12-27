package facade

import (
	"engine/v2/archive"
	"engine/v2/internal/contextx"
	"engine/v2/internal/sys"
)

// VerifyReport summarizes archive integrity verification.
type VerifyReport struct {
	Path      string         `json:"path"`
	Size      int64          `json:"size"`
	Format    FormatInfo     `json:"format"`
	Entries   int            `json:"entries"`
	TotalSize uint64         `json:"total_size"`
	Verified  bool           `json:"verified"`
	Limits    InspectOptions `json:"limits"`
}

// Verify checks archive integrity without extracting files.
func (e *Engine) Verify(ctx contextx.Context, path string) (VerifyReport, error) {
	return e.VerifyWithOptions(ctx, path, InspectOptions{})
}

// VerifyWithOptions checks archive integrity with entry and size limits.
func (e *Engine) VerifyWithOptions(ctx contextx.Context, path string, opts InspectOptions) (VerifyReport, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	opts = opts.normalized()
	rep := VerifyReport{Path: path, Limits: opts}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	f, err := sys.Open(path)
	if err != nil {
		return rep, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return rep, err
	}
	rep.Size = st.Size()
	if !st.Mode().IsRegular() {
		return rep, ErrNotRegularFile
	}
	var hdr [8]byte
	n, _ := f.Read(hdr[:])
	rep.Format = DetectFormat(hdr[:n])
	if !rep.Format.Container && !rep.Format.Archive {
		return rep, ErrNotArchiveContainer
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	a, err := archive.OpenReaderAtContext(ctx, f, st.Size())
	if err != nil {
		return rep, err
	}
	defer a.Close()
	for _, en := range a.Entries() {
		rep.Entries++
		rep.TotalSize += en.Size
		if rep.Entries > opts.MaxEntries || rep.TotalSize > opts.MaxTotalBytes {
			return rep, ErrInspectLimit
		}
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	if err := a.Verify(); err != nil {
		return rep, err
	}
	rep.Verified = true
	return rep, nil
}
