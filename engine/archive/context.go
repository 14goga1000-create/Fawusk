package archive

import (
	"context"
	"io"
)

type contextWriter struct {
	ctx context.Context
	w   io.Writer
}

func (c contextWriter) Write(p []byte) (int, error) {
	if c.ctx != nil {
		if err := c.ctx.Err(); err != nil {
			return 0, err
		}
	}
	return c.w.Write(p)
}

// OpenReaderAtContext validates ctx before opening; existing OpenReaderAt
// semantics are unchanged.
func OpenReaderAtContext(ctx context.Context, ra io.ReaderAt, size int64) (*Archive, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return OpenReaderAt(ra, size)
}

// WriteEntryContext extracts one entry while checking ctx on every write.
func (a *Archive) WriteEntryContext(ctx context.Context, w io.Writer, path string) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return a.WriteEntry(contextWriter{ctx: ctx, w: w}, path)
}
