//go:build windows

package sysrand

import (
	"errors"
	"unsafe"
)

var (
	procProcessPrng    = modBcrypt.NewProc("ProcessPrng")
	procSystemFunction = modAdvapi.NewProc("SystemFunction036")
)

func Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := procProcessPrng.Find(); err == nil {
		if r, _, _ := procProcessPrng.Call(uintptr(unsafe.Pointer(&p[0])), uintptr(len(p))); r != 0 {
			return len(p), nil
		}
	}
	if err := procSystemFunction.Find(); err == nil {
		if r, _, _ := procSystemFunction.Call(uintptr(unsafe.Pointer(&p[0])), uintptr(len(p))); r != 0 {
			return len(p), nil
		}
	}
	return 0, errors.New("sysrand: OS random source failed")
}
