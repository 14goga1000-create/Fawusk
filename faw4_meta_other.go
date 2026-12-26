//go:build !windows

package main

import (
	"os"
	"time"
)

func faw4SetFileTimeHandle(f *os.File, t time.Time) (bool, error) {
	return false, nil
}
