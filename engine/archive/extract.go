package archive

import (
	"engine/v2/internal/pathx"
	"engine/v2/internal/sys"
	"engine/v2/internal/timex"
)

type dirSnap struct {
	path string
	mode sys.FileMode
	mt   timex.Time
}

// ExtractTo writes selected entries below dst, creating safe parents and
// preserving file mode/mtimex. It never follows symlinks in the destination.
func (a *Archive) ExtractTo(dst string, opts ExtractOptions) error {
	if dst == "" {
		return ErrInvalidOption
	}
	root, err := pathx.Abs(dst)
	if err != nil {
		return err
	}
	if err := prepareRoot(root); err != nil {
		return err
	}
	matched := 0
	budget := newExtractBudget(opts.Limits)
	var dirs []dirSnap
	for i := range a.entries {
		e := a.entries[i]
		if !opts.Selector.match(e) {
			continue
		}
		matched++
		if err := budget.allow(e.Path, e.IsDir, e.Size); err != nil {
			return err
		}
		target, err := safeJoin(root, e.Path)
		if err != nil {
			return err
		}
		if err := checkNoSymlink(root, e.Path); err != nil {
			return err
		}
		if e.IsDir {
			if err := makeDir(target); err != nil {
				return err
			}
			dirs = append(dirs, dirSnap{target, e.Mode, e.ModTime})
			continue
		}
		if err := extractFile(a, root, target, e, opts.Overwrite); err != nil {
			return err
		}
	}
	if matched == 0 {
		return ErrNotFound
	}
	return finishDirs(dirs)
}

// EX2
