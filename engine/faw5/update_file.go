package faw5

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// UpdateFile applies changes to the archive at path and atomically replaces it
// with the updated image when the update succeeds. The original archive is
// left untouched on any error. Multi-volume archives (.001 and following) are
// replaced part by part, preserving their splitting; UpdateOptions.VolumeSize
// overrides the part size when non-zero.
func UpdateFile(path string, changes []Change, openOpts OpenOptions, opts UpdateOptions) (UpdateStats, error) {
	var zero UpdateStats
	isVol := updateFileIsVolume(path)
	a, err := Open(path, openOpts)
	if err != nil {
		return zero, err
	}
	volBase := a.volumeBase
	volSize := a.volumeSize
	volParts := a.volumeParts
	dir := filepath.Dir(path)
	if volBase != "" {
		dir = filepath.Dir(volBase)
	}
	tmp, err := os.CreateTemp(dir, ".faw5-update-*")
	if err != nil {
		a.Close()
		return zero, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	stats, err := a.Update(tmp, changes, opts)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		a.Close()
		return zero, err
	}
	if err := a.Close(); err != nil {
		return zero, err
	}
	if volParts > 0 || isVol || IsVolumePath(path) {
		if volBase == "" {
			volBase, _ = parseVolumeFirst(path)
			if volBase == "" {
				volBase = path
			}
		}
		if opts.VolumeSize > 0 {
			if opts.VolumeSize < 256 || opts.VolumeSize > 1<<40 {
				return zero, errors.New("faw5: invalid volume size")
			}
			volSize = int64(opts.VolumeSize)
		}
		if volSize <= 0 {
			volSize = DefaultVolumeSize
		}
		perm := fs.FileMode(0o644)
		if info, serr := os.Stat(volumePartName(volBase, 1)); serr == nil {
			perm = info.Mode().Perm()
		}
		parts, serr := splitUpdateVolumes(tmpName, dir, volSize)
		if serr != nil {
			return zero, serr
		}
		defer func() {
			for _, p := range parts {
				os.Remove(p)
			}
		}()
		if serr := installVolumeParts(volBase, parts, perm); serr != nil {
			return zero, serr
		}
		return stats, nil
	}
	if info, serr := os.Stat(path); serr == nil {
		if cerr := os.Chmod(tmpName, info.Mode().Perm()); cerr != nil {
			return zero, cerr
		}
	}
	if err := os.Rename(tmpName, path); err != nil {
		return zero, err
	}
	return stats, nil
}

func updateFileIsVolume(path string) bool {
	if IsVolumePath(path) {
		return true
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if _, err2 := os.Stat(path + ".001"); err2 == nil {
			return true
		}
	}
	return false
}

func splitUpdateVolumes(srcName, dir string, volSize int64) ([]string, error) {
	src, err := os.Open(srcName)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	count := int((info.Size() + volSize - 1) / volSize)
	if count < 1 {
		count = 1
	}
	if count > MaxVolumes {
		return nil, errors.New("faw5: too many volumes")
	}
	parts := make([]string, 0, count)
	cleanup := func() {
		for _, p := range parts {
			os.Remove(p)
		}
	}
	remaining := info.Size()
	for i := 0; i < count; i++ {
		tp, terr := os.CreateTemp(dir, ".faw5-updvol-*")
		if terr != nil {
			cleanup()
			return nil, terr
		}
		name := tp.Name()
		parts = append(parts, name)
		want := volSize
		if want > remaining {
			want = remaining
		}
		n, cerr := io.CopyN(tp, src, want)
		if cerr == nil && n != want {
			cerr = io.ErrShortWrite
		}
		if cerr == nil {
			cerr = tp.Sync()
		}
		if closeErr := tp.Close(); cerr == nil {
			cerr = closeErr
		}
		if cerr == nil {
			cerr = os.Chmod(name, 0o644)
		}
		if cerr != nil {
			cleanup()
			return nil, cerr
		}
		remaining -= want
	}
	return parts, nil
}

func installVolumeParts(base string, parts []string, perm fs.FileMode) error {
	dir := filepath.Dir(base)
	oldCount := VolumeCount(base)
	type backup struct{ old, saved string }
	backups := make([]backup, 0, oldCount)
	restore := func() {
		for _, b := range backups {
			os.Rename(b.saved, b.old)
		}
	}
	for i := 1; i <= oldCount; i++ {
		oldPath := volumePartName(base, i)
		bakFile, err := os.CreateTemp(dir, ".faw5-old-*")
		if err != nil {
			restore()
			return err
		}
		bak := bakFile.Name()
		bakFile.Close()
		os.Remove(bak)
		if err := os.Rename(oldPath, bak); err != nil {
			restore()
			return err
		}
		backups = append(backups, backup{old: oldPath, saved: bak})
	}
	installed := make([]string, 0, len(parts))
	for i, p := range parts {
		final := volumePartName(base, i+1)
		if err := os.Chmod(p, perm); err != nil {
			rollbackInstalled(installed)
			restore()
			return err
		}
		if err := os.Rename(p, final); err != nil {
			rollbackInstalled(installed)
			restore()
			return err
		}
		installed = append(installed, final)
	}
	for _, b := range backups {
		os.Remove(b.saved)
	}
	return nil
}

func rollbackInstalled(paths []string) {
	for _, p := range paths {
		os.Remove(p)
	}
}
