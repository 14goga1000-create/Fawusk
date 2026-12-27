package faw4

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const faw4StaleTempAge = 24 * time.Hour

// faw4CleanupStaleTemp removes leftover FAW 4 staging directories and temp
// files in dir that are older than 24 hours. Fresh entries belonging to
// concurrent pack/extract operations are left untouched. Errors are ignored
// (best-effort startup cleanup).
func faw4CleanupStaleTemp(dir string) {
	if dir == "" {
		return
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return
	}
	cutoff := time.Now().Add(-faw4StaleTempAge)
	for _, en := range entries {
		name := en.Name()
		if !strings.HasPrefix(name, ".fawusk-") {
			continue
		}
		isStage := en.IsDir() && strings.HasPrefix(name, ".fawusk-unpack-")
		isTmp := en.Type().IsRegular() && strings.HasSuffix(name, ".tmp")
		if !isStage && !isTmp {
			continue
		}
		info, ie := en.Info()
		if ie != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		full := filepath.Join(dir, name)
		if isStage {
			// Do not delete a stage whose contents were modified recently:
			// an extraction running longer than 24 h may still be writing.
			active := false
			_ = filepath.WalkDir(full, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					active = true
					return filepath.SkipAll
				}
				if info, ie := d.Info(); ie == nil && !info.ModTime().Before(cutoff) {
					active = true
					return filepath.SkipAll
				}
				return nil
			})
			if active {
				continue
			}
			_ = os.RemoveAll(full)
		} else {
			_ = os.Remove(full)
		}
	}
}
