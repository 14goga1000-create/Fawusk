//go:build !windows

package sysrand

import (
	"errors"
	"io"
	"os"
)

func Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	f, err := os.Open("/dev/urandom")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.ReadFull(f, p)
	if err != nil || n != len(p) {
		return n, errors.New("sysrand: short read from /dev/urandom")
	}
	return n, nil
}
