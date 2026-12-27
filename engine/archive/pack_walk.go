package archive

import (
	"engine/v2/internal/fmtx"
	"engine/v2/internal/pathx"
	"engine/v2/internal/strx"
	"engine/v2/internal/sys"
)

type packItem struct {
	entry Entry
	src   string
}

func collectPackItems(roots []string, opts Options) ([]packItem, error) {
	var items []packItem
	seen := map[string]string{}
	addEntry := func(path, src string, info sys.FileInfo) error {
		if err := validatePath(path, opts.MaxPathLen); err != nil {
			return err
		}
		if prev, ok := seen[path]; ok {
			return fmtx.Errorf("%w: duplicate %q (%s and %s)", ErrUnsafePath, path, prev, src)
		}
		seen[path] = src
		if len(items) >= opts.MaxEntries {
			return ErrLimit
		}
		mode := info.Mode()
		if mode&sys.ModeSymlink != 0 {
			return fmtx.Errorf("%w: symlink %q", ErrUnsafePath, path)
		}
		isDir := mode.IsDir()
		if !isDir && !mode.IsRegular() {
			return fmtx.Errorf("%w: %q", ErrUnsupported, path)
		}
		e := Entry{
			Path:    path,
			Mode:    mode.Perm(),
			ModTime: info.ModTime().UTC(),
			IsDir:   isDir,
		}
		if !isDir {
			sz := info.Size()
			if sz < 0 {
				return ErrUnsupported
			}
			e.Size = uint64(sz)
			if e.Size > opts.MaxFileSize {
				return ErrLimit
			}
		}
		items = append(items, packItem{entry: e, src: src})
		return nil
	}
	var walk func(full, rel string) error
	walk = func(full, rel string) error {
		info, err := sys.Lstat(full)
		if err != nil {
			return err
		}
		if err := addEntry(rel, full, info); err != nil {
			return err
		}
		if !info.IsDir() {
			return nil
		}
		ents, err := sys.ReadDir(full)
		if err != nil {
			return err
		}
		for _, de := range ents {
			name := de.Name()
			childRel := rel + "/" + name
			if err := walk(pathx.Join(full, name), childRel); err != nil {
				return err
			}
		}
		return nil
	}
	for _, root := range roots {
		if root == "" {
			return nil, ErrUnsafePath
		}
		abs, err := pathx.Abs(root)
		if err != nil {
			return nil, err
		}
		base := pathx.Base(abs)
		if base == "." || base == string(pathx.Separator) || base == "" {
			return nil, ErrUnsafePath
		}
		if err := walk(abs, base); err != nil {
			return nil, err
		}
	}
	_ = strx.TrimSpace
	return items, nil
}
