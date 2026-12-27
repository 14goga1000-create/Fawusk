//go:build !windows

package main

import (
	"io"
	"os"
	"time"
)

type faw4StageHandle struct {
	f *os.File
}

func faw4StageCreate(full string) (faw4StageHandle, error) {
	if faw4TestCreateHook != nil {
		if e := faw4TestCreateHook(full); e != nil {
			return faw4StageHandle{}, e
		}
	}
	// The staging directory is private and fresh and catalogue name/symlink
	// validation already rejects duplicates, so O_TRUNC on a non-existent
	// path is equivalent to O_EXCL here while avoiding the slower CREATE_NEW
	// path filter on Windows.
	f, e := os.OpenFile(full, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return faw4StageHandle{}, e
	}
	return faw4StageHandle{f: f}, nil
}

func faw4StageWrite(st faw4StageHandle, segs [][]byte, data []byte) error {
	if faw4TestWriteHook != nil {
		if e := faw4TestWriteHook(); e != nil {
			return e
		}
	}
	write := func(b []byte) error {
		for len(b) > 0 {
			n, e := st.f.Write(b)
			if e != nil {
				return e
			}
			if n == 0 {
				return io.ErrShortWrite
			}
			b = b[n:]
		}
		return nil
	}
	if len(segs) > 0 {
		for _, seg := range segs {
			if len(seg) == 0 {
				continue
			}
			if e := write(seg); e != nil {
				return e
			}
		}
		return nil
	}
	if len(data) > 0 {
		return write(data)
	}
	return nil
}

func faw4StageFinish(st faw4StageHandle, full string, hasTime bool, modTime time.Time, mode os.FileMode, chmod bool) {
	if chmod {
		_ = st.f.Chmod(mode &^ (os.ModeSetuid | os.ModeSetgid))
	}
	if st.f != nil {
		st.f.Close()
	}
	if hasTime {
		_ = os.Chtimes(full, modTime, modTime)
	}
}

func faw4StageClose(st faw4StageHandle) {
	if st.f != nil {
		st.f.Close()
	}
}
