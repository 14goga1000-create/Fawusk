package faw5

import (
	"engine/v2/internal/errfmt"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"engine/v2/internal/fslimit"
	"engine/v2/internal/safepath"
)

// ExtractOptions controls ExtractTo.
type ExtractOptions struct {
	Overwrite bool
	Limits    ExtractLimits
}

// ExtractLimits bounds resource use during ExtractTo.
type ExtractLimits = fslimit.ExtractLimits

var errUnsafePath = errors.New("faw5: unsafe extraction path")

type dirSnap struct {
	path string
	mode os.FileMode
	mt   time.Time
}

func safeFaw5Target(root, name string) (string, error) {
	if name == "" || safepath.ValidatePath(name) != nil {
		return "", errUnsafePath
	}
	target := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errUnsafePath
	}
	return target, nil
}

func checkNoSymlinkPath(root, name string) error {
	parts := strings.Split(name, "/")
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errUnsafePath
		}
		if i < len(parts)-1 && !info.IsDir() {
			return errUnsafePath
		}
	}
	return nil
}

func ensureSafeDirs(root, relDir string) error {
	if relDir == "." || relDir == "" {
		return nil
	}
	parts := strings.Split(filepath.ToSlash(relDir), "/")
	cur := root
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(cur, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errUnsafePath
		}
		if !info.IsDir() {
			return errUnsafePath
		}
	}
	return nil
}

// ExtractTo safely extracts the archive into dst.
func (a *Archive) ExtractTo(dst string, opts ExtractOptions) error {
	if a == nil || a.closed {
		return fs.ErrClosed
	}
	if dst == "" {
		return errors.New("faw5: empty destination")
	}
	root, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(root); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return errUnsafePath
		}
		if !info.IsDir() {
			return errors.New("faw5: destination is not a directory")
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(root, 0755); err != nil {
			return err
		}
	} else {
		return err
	}

	dirs := make([]dirSnap, 0, 8)
	limits := opts.Limits.Normalize()
	entries := 0
	var total uint64
	for i := range a.entries {
		e := &a.entries[i]
		if e.Name == "" || safepath.ValidatePath(e.Name) != nil {
			return errUnsafePath
		}
		entries++
		if limits.MaxFiles > 0 && entries > limits.MaxFiles {
			return errfmt.Errorf("%w: too many entries", ErrLimit)
		}
		depth := 1
		for j := 0; j < len(e.Name); j++ {
			if e.Name[j] == '/' {
				depth++
			}
		}
		if limits.MaxDepth > 0 && depth > limits.MaxDepth {
			return errfmt.Errorf("%w: path too deep", ErrLimit)
		}
		if !e.IsDir {
			if limits.MaxEntryBytes > 0 && e.Size > limits.MaxEntryBytes {
				return errfmt.Errorf("%w: entry too large", ErrLimit)
			}
			if limits.MaxTotalBytes > 0 {
				if e.Size > limits.MaxTotalBytes-total {
					return errfmt.Errorf("%w: total extracted size exceeded", ErrLimit)
				}
				total += e.Size
			}
		}
		target, err := safeFaw5Target(root, e.Name)
		if err != nil {
			return err
		}
		if err := checkNoSymlinkPath(root, e.Name); err != nil {
			return err
		}
		if e.IsDir {
			if err := ensureSafeDirs(root, e.Name); err != nil {
				return err
			}
			info, err := os.Lstat(target)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return errUnsafePath
			}
			perm := e.Mode.Perm()
			if perm == 0 {
				perm = 0755
			}
			dirs = append(dirs, dirSnap{path: target, mode: perm, mt: e.Modified})
			continue
		}
		parent := filepath.Dir(target)
		relParent, err := filepath.Rel(root, parent)
		if err != nil {
			return errUnsafePath
		}
		if err := ensureSafeDirs(root, relParent); err != nil {
			return err
		}
		if info, err := os.Lstat(target); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
				return errUnsafePath
			}
			if !opts.Overwrite {
				return &os.PathError{Op: "extract", Path: target, Err: fs.ErrExist}
			}
			if err := os.Remove(target); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		rc, err := a.Open(e.Name)
		if err != nil {
			f.Close()
			os.Remove(target)
			return err
		}
		_, cerr := io.Copy(f, rc)
		rerr := rc.Close()
		werr := f.Close()
		if cerr != nil {
			os.Remove(target)
			return cerr
		}
		if rerr != nil {
			os.Remove(target)
			return rerr
		}
		if werr != nil {
			os.Remove(target)
			return werr
		}
		perm := e.Mode.Perm()
		if perm == 0 {
			perm = 0644
		}
		if err := os.Chmod(target, perm); err != nil {
			return err
		}
		if err := os.Chtimes(target, e.Modified, e.Modified); err != nil {
			return err
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		d := dirs[i]
		if d.mode != 0 {
			if err := os.Chmod(d.path, d.mode); err != nil {
				return err
			}
		}
		if err := os.Chtimes(d.path, d.mt, d.mt); err != nil {
			return err
		}
	}
	return nil
}
