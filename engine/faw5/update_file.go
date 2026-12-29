package faw5

import (
	"os"
	"path/filepath"
)

// UpdateFile applies changes to the archive at path and atomically replaces it
// with the updated image when the update succeeds. The original archive is
// left untouched on any error.
func UpdateFile(path string, changes []Change, openOpts OpenOptions, opts UpdateOptions) (UpdateStats, error) {
	var zero UpdateStats
	a, err := Open(path, openOpts)
	if err != nil {
		return zero, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".faw5-update-*")
	if err != nil {
		a.Close()
		return zero, err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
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
	if info, serr := os.Stat(path); serr == nil {
		if cerr := os.Chmod(tmpName, info.Mode().Perm()); cerr != nil {
			return zero, cerr
		}
	}
	if err := os.Rename(tmpName, path); err != nil {
		return zero, err
	}
	cleanup = false
	return stats, nil
}
