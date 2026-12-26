//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
)

func faw4SetFileTimeHandle(f *os.File, t time.Time) (bool, error) {
	rc, e := f.SyscallConn()
	if e != nil {
		return true, e
	}
	var serr error
	ft := syscall.NsecToFiletime(t.UnixNano())
	if e := rc.Control(func(fd uintptr) {
		serr = syscall.SetFileTime(syscall.Handle(fd), nil, &ft, &ft)
	}); e != nil {
		return true, e
	}
	return true, serr
}
