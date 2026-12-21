package archive

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func prepareRoot(root string) error {
	fi, err := os.Lstat(root)
	if err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: destination root is symlink", ErrUnsafePath)
		}
		if !fi.IsDir() {
			return ErrExists
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.MkdirAll(root, 0o755)
}

func checkNoSymlink(root, rel string) error {
	cur := root
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
	}
	return nil
}

func makeDir(path string) error {
	fi, err := os.Lstat(path)
	if err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
		if !fi.IsDir() {
			return ErrExists
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.MkdirAll(path, 0o755)
}

func extractFile(a *Archive, root, target string, e Entry, overwrite bool) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	fi, err := os.Lstat(target)
	if err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
		if fi.IsDir() {
			return ErrExists
		}
		if !overwrite {
			return ErrExists
		}
		if err := os.Remove(target); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	werr := a.WriteEntry(f, e.Path)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(target)
		return werr
	}
	mode := e.Mode.Perm()
	if mode == 0 {
		mode = 0o644
	}
	if err := os.Chmod(target, mode); err != nil {
		return err
	}
	if !e.ModTime.IsZero() {
		if err := os.Chtimes(target, e.ModTime, e.ModTime); err != nil {
			return err
		}
	}
	return nil
}

func finishDirs(dirs []dirSnap) error {
	for i := len(dirs) - 1; i >= 0; i-- {
		d := dirs[i]
		mode := d.mode.Perm()
		if mode == 0 {
			mode = 0o755
		}
		if err := os.Chmod(d.path, mode); err != nil {
			return err
		}
		if !d.mt.IsZero() {
			if err := os.Chtimes(d.path, d.mt, d.mt); err != nil {
				return err
			}
		}
	}
	return nil
}
