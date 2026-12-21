package sevenzip

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// multiReaderAt presents a sequence of volume files as one contiguous
// io.ReaderAt. Volumes are not loaded into memory; reads are forwarded to the
// underlying files.
type multiReaderAt struct {
	files  []*os.File
	starts []int64
	sizes  []int64
	total  int64
}

func (m *multiReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("sevenzip: negative read offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= m.total {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off < m.total {
		idx := sort.Search(len(m.starts), func(i int) bool { return m.starts[i] > off }) - 1
		if idx < 0 {
			idx = 0
		}
		// Skip zero-length volumes (duplicate start offsets).
		for idx < len(m.files) && off >= m.starts[idx]+m.sizes[idx] {
			idx++
		}
		if idx >= len(m.files) {
			break
		}
		local := off - m.starts[idx]
		rem := m.sizes[idx] - local
		want := int64(len(p) - n)
		if want > rem {
			want = rem
		}
		got, err := m.files[idx].ReadAt(p[n:n+int(want)], local)
		n += got
		off += int64(got)
		if err != nil {
			if err == io.EOF && int64(got) == want {
				continue
			}
			if err == io.EOF {
				return n, io.EOF
			}
			return n, err
		}
		if int64(got) < want {
			return n, io.EOF
		}
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (m *multiReaderAt) Close() error {
	var errs []error
	for _, f := range m.files {
		if f != nil {
			if err := f.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	m.files = nil
	return errors.Join(errs...)
}

func (m *multiReaderAt) Len() int64 { return m.total }

// openVolumeSet opens prefix.001, prefix.002, ... until the next volume is
// missing. A single-volume set is still wrapped in a multiReaderAt so that
// Close has one uniform implementation.
func openVolumeSet(prefix string) (*multiReaderAt, error) {
	m := &multiReaderAt{}
	const maxVolumes = 100000
	var start int64
	for i := 1; i <= maxVolumes; i++ {
		name := fmt.Sprintf("%s.%03d", prefix, i)
		f, err := os.Open(name)
		if err != nil {
			if i == 1 {
				return nil, err
			}
			if os.IsNotExist(err) {
				break
			}
			// An unreadable later volume makes the archive unreadable too.
			_ = m.Close()
			return nil, err
		}
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			_ = m.Close()
			return nil, err
		}
		size := st.Size()
		if size < 0 {
			_ = f.Close()
			_ = m.Close()
			return nil, fmt.Errorf("sevenzip: invalid volume size for %s", name)
		}
		m.files = append(m.files, f)
		m.starts = append(m.starts, start)
		m.sizes = append(m.sizes, size)
		start += size
	}
	m.total = start
	if len(m.files) == 0 {
		return nil, os.ErrNotExist
	}
	return m, nil
}

// openArchivePath resolves path to a random-access source. Multi-volume
// archives named "<base>.7z.001" / "<base>.001" are opened as a volume set,
// both when the caller passes the .001 name and when they pass the unsuffixed
// .7z name that only exists as split volumes.
func openArchivePath(path string) (io.ReaderAt, int64, io.Closer, error) {
	if strings.HasSuffix(path, ".001") {
		prefix := strings.TrimSuffix(path, ".001")
		m, err := openVolumeSet(prefix)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, 0, nil, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
			}
			return nil, 0, nil, err
		}
		return m, m.Len(), m, nil
	}
	f, err := os.Open(path)
	if err == nil {
		st, serr := f.Stat()
		if serr != nil {
			_ = f.Close()
			return nil, 0, nil, serr
		}
		if st.IsDir() {
			_ = f.Close()
			return nil, 0, nil, fmt.Errorf("sevenzip: %s is a directory", path)
		}
		return f, st.Size(), f, nil
	}
	if os.IsNotExist(err) && strings.HasSuffix(strings.ToLower(path), ".7z") {
		if m, verr := openVolumeSet(path); verr == nil {
			return m, m.Len(), m, nil
		}
	}
	return nil, 0, nil, err
}
