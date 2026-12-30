package faw5

import (
	"engine/v2/internal/errfmt"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultVolumeSize is used by PackVolumes when Options.VolumeSize is zero.
const DefaultVolumeSize = 64 << 20

// MaxVolumes bounds the number of parts opened or created for one archive.
const MaxVolumes = 100000

type volumeSetReader struct {
	files  []*os.File
	starts []int64
	total  int64
}

func (v *volumeSetReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("faw5: negative volume offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= v.total {
		return 0, io.EOF
	}
	read := 0
	cursor := off
	for i, f := range v.files {
		if read == len(p) {
			return read, nil
		}
		segStart := v.starts[i]
		segEnd := v.total
		if i+1 < len(v.starts) {
			segEnd = v.starts[i+1]
		}
		if cursor >= segEnd {
			continue
		}
		if cursor < segStart {
			break
		}
		local := cursor - segStart
		want := len(p) - read
		if avail := segEnd - segStart - local; int64(want) > avail {
			want = int(avail)
		}
		for want > 0 {
			n, err := f.ReadAt(p[read:read+want], local)
			if n > 0 {
				read += n
				local += int64(n)
				cursor += int64(n)
				want -= n
			}
			if err != nil {
				if err == io.EOF && want == 0 {
					break
				}
				return read, io.EOF
			}
			if n == 0 {
				return read, io.EOF
			}
		}
	}
	if read < len(p) {
		return read, io.EOF
	}
	return read, nil
}

func (v *volumeSetReader) Close() error {
	var first error
	for _, f := range v.files {
		if err := f.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func volumePartName(base string, index int) string {
	return errfmt.Sprintf("%s.%03d", base, index)
}

func parseVolumeFirst(path string) (string, bool) {
	if !strings.HasSuffix(path, ".001") {
		return "", false
	}
	return strings.TrimSuffix(path, ".001"), true
}

func openVolumeSet(path string, opts OpenOptions) (*Archive, error) {
	base, vr, partSize, count, err := openVolumeFiles(path)
	if err != nil {
		return nil, err
	}
	a, err := openArchive(vr, vr.total, opts)
	if err != nil {
		vr.Close()
		return nil, err
	}
	a.closer = vr
	a.volumeBase = base
	a.volumeParts = count
	a.volumeSize = partSize
	return a, nil
}

func openVolumeFiles(path string) (string, *volumeSetReader, int64, int, error) {
	base, ok := parseVolumeFirst(path)
	if !ok {
		return "", nil, 0, 0, errors.New("faw5: not a first volume path")
	}
	var files []*os.File
	var starts []int64
	var total int64
	var partSize int64
	cleanup := func() {
		for _, f := range files {
			f.Close()
		}
	}
	for i := 1; i <= MaxVolumes; i++ {
		name := volumePartName(base, i)
		f, err := os.Open(name)
		if err != nil {
			if i > 1 && errors.Is(err, fs.ErrNotExist) {
				break
			}
			cleanup()
			return "", nil, 0, 0, err
		}
		info, serr := f.Stat()
		if serr != nil {
			f.Close()
			cleanup()
			return "", nil, 0, 0, serr
		}
		if !info.Mode().IsRegular() {
			f.Close()
			cleanup()
			return "", nil, 0, 0, errors.New("faw5: volume is not a regular file")
		}
		if i == 1 {
			partSize = info.Size()
		}
		files = append(files, f)
		starts = append(starts, total)
		total += info.Size()
		if i == MaxVolumes {
			f.Close()
			cleanup()
			return "", nil, 0, 0, errors.New("faw5: too many volumes")
		}
	}
	if len(files) == 0 {
		return "", nil, 0, 0, fs.ErrNotExist
	}
	if len(files) > 1 && partSize <= 0 {
		partSize = total
	}
	vr := &volumeSetReader{files: files, starts: starts, total: total}
	return base, vr, partSize, len(files), nil
}

// PackVolumes packs roots into a multi-volume FAW 5 archive with parts named
// base.001, base.002, ... and returns the written part paths. Existing parts
// for base.001 are never overwritten; the call fails with fs.ErrExist instead.
func PackVolumes(base string, roots []string, opts Options) (Stats, []string, error) {
	var zero Stats
	if base == "" {
		return zero, nil, errors.New("faw5: empty volume base path")
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return zero, nil, err
	}
	absBase = filepath.Clean(absBase)
	if info, serr := os.Stat(absBase); serr == nil && info.IsDir() {
		return zero, nil, errors.New("faw5: volume base is a directory")
	}
	volSize := opts.VolumeSize
	if volSize == 0 {
		volSize = DefaultVolumeSize
	}
	if volSize < 256 || volSize > 1<<40 {
		return zero, nil, errors.New("faw5: invalid volume size")
	}
	first := volumePartName(absBase, 1)
	if _, serr := os.Lstat(first); serr == nil {
		return zero, nil, fs.ErrExist
	} else if !errors.Is(serr, fs.ErrNotExist) {
		return zero, nil, serr
	}
	dir := filepath.Dir(absBase)
	full, err := os.CreateTemp(dir, ".faw5-volsrc-*")
	if err != nil {
		return zero, nil, err
	}
	fullName := full.Name()
	defer os.Remove(fullName)
	stats, err := Pack(full, roots, opts)
	if cerr := full.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return zero, nil, err
	}
	info, err := os.Stat(fullName)
	if err != nil {
		return zero, nil, err
	}
	partCount := int((uint64(info.Size()) + volSize - 1) / volSize)
	if partCount < 1 {
		partCount = 1
	}
	if partCount > MaxVolumes {
		return zero, nil, errors.New("faw5: too many volumes")
	}
	tempParts := make([]string, 0, partCount)
	cleanupTemps := func() {
		for _, p := range tempParts {
			os.Remove(p)
		}
	}
	src, err := os.Open(fullName)
	if err != nil {
		return zero, nil, err
	}
	defer src.Close()
	remaining := info.Size()
	for i := 0; i < partCount; i++ {
		tp, terr := os.CreateTemp(dir, ".faw5-volpart-*")
		if terr != nil {
			cleanupTemps()
			return zero, nil, terr
		}
		tname := tp.Name()
		tempParts = append(tempParts, tname)
		want := int64(volSize)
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
		if cerr != nil {
			cleanupTemps()
			return zero, nil, cerr
		}
		if cerr := os.Chmod(tname, 0o644); cerr != nil {
			cleanupTemps()
			return zero, nil, cerr
		}
		remaining -= want
	}
	for i := 0; i < partCount; i++ {
		if _, serr := os.Lstat(volumePartName(absBase, i+1)); serr == nil {
			cleanupTemps()
			return zero, nil, fs.ErrExist
		} else if !errors.Is(serr, fs.ErrNotExist) {
			cleanupTemps()
			return zero, nil, serr
		}
	}
	paths := make([]string, 0, partCount)
	for i := 0; i < partCount; i++ {
		final := volumePartName(absBase, i+1)
		if err := os.Rename(tempParts[i], final); err != nil {
			for _, done := range paths {
				os.Remove(done)
			}
			cleanupTemps()
			return zero, nil, err
		}
		paths = append(paths, final)
	}
	return stats, paths, nil
}

// VolumePaths returns canonical part paths for base and count volumes.
func VolumePaths(base string, count int) []string {
	if count <= 0 || count > MaxVolumes {
		return nil
	}
	out := make([]string, count)
	for i := 0; i < count; i++ {
		out[i] = volumePartName(base, i+1)
	}
	return out
}

// VolumeCount reports how many consecutive parts exist for base (.001...).
func VolumeCount(base string) int {
	n := 0
	for i := 1; i <= MaxVolumes; i++ {
		if _, err := os.Stat(volumePartName(base, i)); err != nil {
			break
		}
		n = i
	}
	return n
}

// IsVolumePath reports whether path names a first multi-volume part (.001).
func IsVolumePath(path string) bool {
	_, ok := parseVolumeFirst(path)
	return ok
}
