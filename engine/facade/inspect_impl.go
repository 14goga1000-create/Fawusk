package facade

import (
	"engine/v2/archive"
	"engine/v2/internal/contextx"
	"engine/v2/internal/sys"
)

func (e *Engine) Inspect(ctx contextx.Context, path string) (InspectReport, error) {
	return e.InspectWithOptions(ctx, path, InspectOptions{})
}

func (e *Engine) InspectWithOptions(ctx contextx.Context, path string, opts InspectOptions) (InspectReport, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	opts = opts.normalized()
	rep := InspectReport{Path: path, Limits: opts}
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
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	rep.Format = DetectFormat(buf[:n])
	if !rep.Format.Container && !rep.Format.Archive {
		return rep, nil
	}
	a, err := archive.OpenReaderAtContext(ctx, f, st.Size())
	if err != nil {
		return rep, err
	}
	defer a.Close()
	ents := a.Entries()
	var files, dirs int
	var total uint64
	for _, en := range ents {
		if en.IsDir {
			dirs++
		} else {
			files++
		}
		total += en.Size
		if files+dirs > opts.MaxEntries || total > opts.MaxTotalBytes {
			return rep, ErrInspectLimit
		}
	}
	rep.Files, rep.Dirs, rep.TotalSize = files, dirs, total
	return rep, nil
}
