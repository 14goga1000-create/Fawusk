//go:build windows

package faw4

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type faw4StageHandle struct {
	h     syscall.Handle
	valid bool
}

func faw4StageCreate(full string) (faw4StageHandle, error) {
	if faw4TestCreateHook != nil {
		if e := faw4TestCreateHook(full); e != nil {
			return faw4StageHandle{}, e
		}
	}
	pathText := full
	if len(full) >= 200 || !filepath.IsAbs(full) {
		pathText = nativePath(full)
	}
	p, e := syscall.UTF16PtrFromString(pathText)
	if e != nil {
		return faw4StageHandle{}, &os.PathError{Op: "open", Path: full, Err: e}
	}
	h, e := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return faw4StageHandle{}, &os.PathError{Op: "open", Path: full, Err: e}
	}
	return faw4StageHandle{h: h, valid: true}, nil
}

func faw4StageWrite(st faw4StageHandle, segs [][]byte, data []byte) error {
	if faw4TestWriteHook != nil {
		if e := faw4TestWriteHook(); e != nil {
			return e
		}
	}
	write := func(b []byte) error {
		for len(b) > 0 {
			var n uint32
			if e := syscall.WriteFile(st.h, b, &n, nil); e != nil {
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
	timeSet := false
	if hasTime {
		ft := syscall.NsecToFiletime(modTime.UnixNano())
		if e := syscall.SetFileTime(st.h, nil, &ft, &ft); e == nil {
			timeSet = true
		}
	}
	if st.valid {
		syscall.CloseHandle(st.h)
	}
	if hasTime && !timeSet {
		_ = os.Chtimes(full, modTime, modTime)
	}
	if chmod {
		faw4ChmodPath(full, mode)
	}
}

func faw4StageClose(st faw4StageHandle) {
	if st.valid {
		syscall.CloseHandle(st.h)
	}
}
