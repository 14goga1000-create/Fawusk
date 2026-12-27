//go:build !windows

package faw4

import (
	"errors"
	"os"
	"syscall"
	"time"
)

func faw4AcquireFileLock(path string, timeout time.Duration) (func(), error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	deadline := time.Now().Add(timeout)
	for {
		e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			released := false
			return func() {
				if released {
					return
				}
				released = true
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				f.Close()
			}, nil
		}
		if !errors.Is(e, syscall.EWOULDBLOCK) && !errors.Is(e, syscall.EAGAIN) {
			f.Close()
			return nil, e
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errFAW4RepairBusy
		}
		time.Sleep(10 * time.Millisecond)
	}
}
