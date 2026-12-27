//go:build windows

package faw4

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	faw4Kernel32       = syscall.NewLazyDLL("kernel32.dll")
	faw4ProcLockFileEx = faw4Kernel32.NewProc("LockFileEx")
	faw4ProcUnlockFile = faw4Kernel32.NewProc("UnlockFileEx")
	faw4RepairLockWait = 10 * time.Millisecond
)

func faw4AcquireFileLock(path string, timeout time.Duration) (func(), error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	ov := &syscall.Overlapped{}
	deadline := time.Now().Add(timeout)
	for {
		r, _, callErr := faw4ProcLockFileEx.Call(
			f.Fd(),
			uintptr(0x1|0x2), // LOCKFILE_FAIL_IMMEDIATELY | LOCKFILE_EXCLUSIVE_LOCK
			0, 1, 0,
			uintptr(unsafe.Pointer(ov)),
		)
		if r != 0 {
			released := false
			return func() {
				if released {
					return
				}
				released = true
				faw4ProcUnlockFile.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(ov)))
				f.Close()
			}, nil
		}
		if callErr != syscall.Errno(0) && callErr != syscall.Errno(33) { // 0 = success, 33 = ERROR_LOCK_VIOLATION
			f.Close()
			return nil, callErr
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errFAW4RepairBusy
		}
		time.Sleep(faw4RepairLockWait)
	}
}
