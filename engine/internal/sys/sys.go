package sys

import (
	"io/fs"
	"os"
	"time"
)

// Stdlib-backed OS/FS seam (boundary ABI). Future syscall backends can replace
// these wrappers; aliases keep public types identical to os/fs types.

type (
	FileMode = fs.FileMode
	FileInfo = fs.FileInfo
	DirEntry = fs.DirEntry
)

const (
	ModePerm    = fs.ModePerm
	ModeSymlink = os.ModeSymlink
	O_CREATE    = os.O_CREATE
	O_EXCL      = os.O_EXCL
	O_WRONLY    = os.O_WRONLY
)

var ErrNotExist = os.ErrNotExist

func Open(name string) (*os.File, error) { return os.Open(name) }

func OpenFile(name string, flag int, perm FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}

func CreateTemp(dir, pattern string) (*os.File, error) {
	return os.CreateTemp(dir, pattern)
}

func Lstat(name string) (FileInfo, error) { return os.Lstat(name) }

func Stat(name string) (FileInfo, error) { return os.Stat(name) }

func ReadDir(name string) ([]DirEntry, error) { return os.ReadDir(name) }

func MkdirAll(path string, perm FileMode) error { return os.MkdirAll(path, perm) }

func Remove(name string) error { return os.Remove(name) }

func Rename(oldpath, newpath string) error { return os.Rename(oldpath, newpath) }

func Chmod(name string, mode FileMode) error { return os.Chmod(name, mode) }

func Chtimes(name string, atime, mtime time.Time) error {
	return os.Chtimes(name, atime, mtime)
}

var (
	Args   = os.Args
	Stdout = os.Stdout
	Stderr = os.Stderr
)

func Exit(code int) { os.Exit(code) }

func Getwd() (string, error) { return os.Getwd() }
