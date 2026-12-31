package main

import (
	"archive/zip"
	"context"
	"io"

	"engine/v2/zipfast"
)

type officeZipEntry struct {
	name string
	size uint64
	open func() (io.ReadCloser, error)
}

func officeZipEntries(ctx context.Context, p string) ([]officeZipEntry, func(), error) {
	pw := faw4OptionsFrom(ctx).Password
	if zf, err := zipfast.OpenWithPassword(p, pw); err == nil {
		metas := zf.Entries()
		out := make([]officeZipEntry, 0, len(metas))
		for _, e := range metas {
			name := e.Name
			out = append(out, officeZipEntry{
				name: name,
				size: e.Size,
				open: func() (io.ReadCloser, error) { return zf.Open(name) },
			})
		}
		return out, func() { zf.Close() }, nil
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, nil, err
	}
	out := make([]officeZipEntry, 0, len(z.File))
	for _, f := range z.File {
		name := f.Name
		out = append(out, officeZipEntry{
			name: name,
			size: f.UncompressedSize64,
			open: f.Open,
		})
	}
	return out, func() { z.Close() }, nil
}
