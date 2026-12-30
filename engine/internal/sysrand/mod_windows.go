//go:build windows

package sysrand

import "syscall"

var (
	modBcrypt = syscall.NewLazyDLL("bcryptprimitives.dll")
	modAdvapi = syscall.NewLazyDLL("advapi32.dll")
)
