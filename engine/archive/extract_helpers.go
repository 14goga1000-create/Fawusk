package archive

import (
	"engine/v2/internal/errcore"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/pathx"
	"engine/v2/internal/strx"
	"engine/v2/internal/sys"
)

func prepareRoot(root string) error {
	fi, err := sys.Lstat(root)
	if err == nil {
		if fi.Mode()&sys.ModeSymlink != 0 {
			return fmtx.Errorf("%w: destination root is symlink", ErrUnsafePath)
		}
		if !fi.IsDir() {
			return ErrExists
		}
		return nil
	}
	if !errcore.Is(err, sys.ErrNotExist) {
		return err
	}
	return sys.MkdirAll(root, 0o755)
}

func checkNoSymlink(root, rel string) error {
	cur := root
	for _, part := range strx.Split(rel, "/") {
		cur = pathx.Join(cur, part)
		fi, err := sys.Lstat(cur)
		if err != nil {
			if errcore.Is(err, sys.ErrNotExist) {
				return nil
			}
			return err
		}
		if fi.Mode()&sys.ModeSymlink != 0 {
			return fmtx.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
	}
	return nil
}

func makeDir(path string) error {
	fi, err := sys.Lstat(path)
	if err == nil {
		if fi.Mode()&sys.ModeSymlink != 0 {
			return fmtx.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
		if !fi.IsDir() {
			return ErrExists
		}
		return nil
	}
	if !errcore.Is(err, sys.ErrNotExist) {
		return err
	}
	return sys.MkdirAll(path, 0o755)
}

func extractFile(a *Archive, root, target string, e Entry, overwrite bool) error {
	if err := sys.MkdirAll(pathx.Dir(target), 0o755); err != nil {
		return err
	}
	fi, err := sys.Lstat(target)
	if err == nil {
		if fi.Mode()&sys.ModeSymlink != 0 {
			return fmtx.Errorf("%w: symlink in destination", ErrUnsafePath)
		}
		if fi.IsDir() {
			return ErrExists
		}
		if !overwrite {
			return ErrExists
		}
		if err := sys.Remove(target); err != nil {
			return err
		}
	} else if !errcore.Is(err, sys.ErrNotExist) {
		return err
	}
	f, err := sys.OpenFile(target, sys.O_CREATE|sys.O_EXCL|sys.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	werr := a.WriteEntry(f, e.Path)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = sys.Remove(target)
		return werr
	}
	mode := e.Mode.Perm()
	if mode == 0 {
		mode = 0o644
	}
	if err := sys.Chmod(target, mode); err != nil {
		return err
	}
	if !e.ModTime.IsZero() {
		if err := sys.Chtimes(target, e.ModTime, e.ModTime); err != nil {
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
		if err := sys.Chmod(d.path, mode); err != nil {
			return err
		}
		if !d.mt.IsZero() {
			if err := sys.Chtimes(d.path, d.mt, d.mt); err != nil {
				return err
			}
		}
	}
	return nil
}
