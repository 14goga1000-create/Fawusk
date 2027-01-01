package rar

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// volReader is a buffered reader over the current archive volume. It keeps
// track of the current block's unread data (blockLeft) so that callers can
// read packed data and skip unused block tails.
type volReader struct {
	r         io.Reader
	seeker    io.Seeker
	size      int64 // volume size if known, -1 otherwise
	buf       []byte
	pos       int
	end       int
	off       int64
	hdrDec    *cbcDecryptReader
	err       error
	ver       int // 0 = RAR 1.5-4.x, 1 = RAR 5.x
	blockLeft int64
}

func newVolReader(r io.Reader, bufSize int, size int64) *volReader {
	sk, _ := r.(io.Seeker)
	return &volReader{r: r, seeker: sk, size: size, buf: make([]byte, bufSize)}
}

// fill loads more bytes from the underlying reader into the buffer. It is only
// called when the buffer is empty.
func (v *volReader) fill() error {
	if v.pos < v.end {
		return nil
	}
	if v.err != nil {
		return v.err
	}
	v.pos, v.end = 0, 0
	for i := 0; i < 100; i++ {
		n, err := v.r.Read(v.buf)
		if n < 0 {
			v.err = ErrCorruptData
			return v.err
		}
		if n > 0 {
			v.end = n
			v.err = err
			return nil
		}
		if err != nil {
			v.err = err
			return err
		}
	}
	v.err = io.ErrNoProgress
	return v.err
}

// attach switches the reader to a new volume stream and scans for the RAR
// signature. It returns the detected format version (0 = RAR3, 1 = RAR5).
func (v *volReader) attach(r io.Reader, size int64) (int, error) {
	v.r = r
	v.seeker, _ = r.(io.Seeker)
	v.size = size
	v.pos, v.end, v.off = 0, 0, 0
	v.err = nil
	v.blockLeft = 0
	ver, err := v.scanSignature()
	if err != nil {
		return 0, err
	}
	v.ver = ver
	return ver, nil
}

// scanSignature searches the stream for a RAR signature, tolerating an SFX
// module prefix of up to 1 MiB.
func (v *volReader) scanSignature() (int, error) {
	const pat = "Rar!\x1a\x07"
	matched := 0
	var scanned int64
	for scanned <= maxSFXSize {
		c, err := v.hdrByte()
		if err != nil {
			if err == io.EOF {
				return 0, ErrNoSignature
			}
			return 0, err
		}
		scanned++
		if c == pat[matched] {
			matched++
			if matched == len(pat) {
				b1, err := v.hdrByte()
				if err != nil {
					if err == io.EOF {
						return 0, ErrNoSignature
					}
					return 0, err
				}
				if b1 == 0 {
					return 0, nil
				}
				if b1 == 1 {
					b2, err := v.hdrByte()
					if err != nil {
						if err == io.EOF {
							return 0, ErrNoSignature
						}
						return 0, err
					}
					if b2 == 0 {
						return 1, nil
					}
				}
				matched = 0
			}
			continue
		}
		if c == pat[0] {
			matched = 1
		} else {
			matched = 0
		}
	}
	return 0, ErrNoSignature
}

// hdrByte reads one byte of header data (not bounded by blockLeft).
func (v *volReader) rawHdrByte() (byte, error) {
	if v.pos == v.end {
		if err := v.fill(); err != nil {
			return 0, err
		}
	}
	c := v.buf[v.pos]
	v.pos++
	v.off++
	return c, nil
}

// hdrFull reads len(p) bytes of header data. It returns io.EOF only when no
// bytes at all could be read, and io.ErrUnexpectedEOF on partial reads.
func (v *volReader) rawHdrFull(p []byte) error {
	total := 0
	for len(p) > 0 {
		if v.pos == v.end {
			if err := v.fill(); err != nil {
				if err == io.EOF {
					if total == 0 {
						return io.EOF
					}
					return io.ErrUnexpectedEOF
				}
				return err
			}
		}
		n := copy(p, v.buf[v.pos:v.end])
		v.pos += n
		v.off += int64(n)
		p = p[n:]
		total += n
	}
	return nil
}

// readData reads packed data of the current block, returning io.EOF once the
// block's data is exhausted.
func (v *volReader) readData(p []byte) (int, error) {
	if v.blockLeft <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > v.blockLeft {
		p = p[:v.blockLeft]
	}
	if len(p) == 0 {
		return 0, nil
	}
	if v.pos == v.end {
		if err := v.fill(); err != nil {
			if err == io.EOF {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, err
		}
	}
	n := copy(p, v.buf[v.pos:v.end])
	v.pos += n
	v.off += int64(n)
	v.blockLeft -= int64(n)
	return n, nil
}

func (v *volReader) readDataByte() (byte, error) {
	if v.blockLeft <= 0 {
		return 0, io.EOF
	}
	if v.pos == v.end {
		if err := v.fill(); err != nil {
			if err == io.EOF {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, err
		}
	}
	c := v.buf[v.pos]
	v.pos++
	v.off++
	v.blockLeft--
	return c, nil
}

// skipBlock discards the unread data of the current block. For file-backed
// volumes it seeks where possible; truncation is reported as an error.
func (v *volReader) skipBlock() error {
	n := v.blockLeft
	v.blockLeft = 0
	if n <= 0 {
		return nil
	}
	avail := int64(v.end - v.pos)
	if avail >= n {
		v.pos += int(n)
		v.off += n
		return nil
	}
	v.pos = v.end
	v.off += avail
	n -= avail
	if n == 0 {
		return nil
	}
	if v.seeker != nil && v.size >= 0 {
		if v.off > v.size || n > v.size-v.off {
			return io.ErrUnexpectedEOF
		}
		if _, err := v.seeker.Seek(n, io.SeekCurrent); err != nil {
			return err
		}
		v.off += n
		v.err = nil
		return nil
	}
	for n > 0 {
		if v.pos == v.end {
			if err := v.fill(); err != nil {
				if err == io.EOF {
					return io.ErrUnexpectedEOF
				}
				return err
			}
		}
		c := int64(v.end - v.pos)
		if c > n {
			c = n
		}
		v.pos += int(c)
		v.off += c
		n -= c
	}
	return nil
}

// volumeSet tracks the file names of a multi-volume archive opened from disk.
type volumeSet struct {
	dir   string
	names []string
	files []*os.File
	old   bool
}

func newVolumeSet(path string) *volumeSet {
	dir, file := filepath.Split(path)
	return &volumeSet{dir: dir, names: []string{file}}
}

// register records an already opened first volume.
func (vs *volumeSet) add(f *os.File) { vs.files = append(vs.files, f) }

// openNext opens the next volume in sequence. Volumes are opened strictly in
// order, following either ".partNN.rar" (new) or ".rNN" (old) naming.
func (vs *volumeSet) openNext() (*os.File, int64, error) {
	volnum := len(vs.files)
	if volnum < len(vs.names) {
		return vs.openName(vs.names[volnum])
	}
	file := vs.names[len(vs.names)-1]
	if len(vs.names) == 1 {
		file = fixVolumeExtension(file)
		if !vs.old && hasDigits(file) {
			f, size, err := vs.tryNewName(file)
			if err == nil {
				return f, size, nil
			}
			if !os.IsNotExist(err) {
				return nil, 0, err
			}
		}
		vs.old = true
	}
	for len(vs.names) <= volnum {
		var next string
		if vs.old {
			next = nextOldVolumeName(file)
		} else {
			next = nextNewVolumeName(file)
		}
		file = next
		vs.names = append(vs.names, file)
	}
	return vs.openName(file)
}

func (vs *volumeSet) openName(name string) (*os.File, int64, error) {
	f, err := os.Open(vs.dir + name)
	if err != nil {
		return nil, 0, err
	}
	size := int64(-1)
	if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() {
		size = fi.Size()
	}
	vs.files = append(vs.files, f)
	return f, size, nil
}

func (vs *volumeSet) tryNewName(file string) (*os.File, int64, error) {
	next := nextNewVolumeName(file)
	f, size, err := vs.openName(next)
	if err == nil {
		vs.names = append(vs.names, next)
		return f, size, nil
	}
	if !os.IsNotExist(err) {
		return nil, 0, err
	}
	old := nextOldVolumeName(fixVolumeExtension(file))
	f, size, err = vs.openName(old)
	if err != nil {
		return nil, 0, err
	}
	vs.old = true
	vs.names = append(vs.names, old)
	return f, size, nil
}

func (vs *volumeSet) closeAll() error {
	var first error
	for _, f := range vs.files {
		if err := f.Close(); err != nil && first == nil {
			first = err
		}
	}
	vs.files = nil
	return first
}

// fixVolumeExtension replaces self-extracting extensions with .rar so that
// volume name generation works for archives like "setup.exe".
func fixVolumeExtension(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return name + ".rar"
	}
	ext := strings.ToLower(name[i+1:])
	if ext == "" || ext == "exe" || ext == "sfx" {
		return name[:i+1] + "rar"
	}
	return name
}

func hasDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

// digitRun describes one contiguous run of decimal digits in a file name.
type digitRun struct{ start, end int }

func digitRuns(s string) []digitRun {
	var runs []digitRun
	for i := 0; i < len(s); {
		if s[i] >= '0' && s[i] <= '9' {
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			runs = append(runs, digitRun{i, j})
			i = j
			continue
		}
		i++
	}
	return runs
}

// nextNewVolumeName increments the volume number in a ".partNN.rar" style
// name, preserving zero padding.
func nextNewVolumeName(name string) string {
	runs := digitRuns(name)
	if len(runs) == 0 {
		return name
	}
	run := runs[len(runs)-1]
	if len(runs) >= 2 {
		a, b := runs[len(runs)-2], runs[len(runs)-1]
		if strings.Contains(name[a.end:b.start], ".") || !strings.Contains(name[:a.start], ".") {
			run = b
		} else {
			run = a
		}
	}
	digits := name[run.start:run.end]
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		n = 0
	}
	n++
	inc := strconv.FormatUint(n, 10)
	if len(inc) < len(digits) {
		inc = strings.Repeat("0", len(digits)-len(inc)) + inc
	}
	return name[:run.start] + inc + name[run.end:]
}

// nextOldVolumeName advances the old-style volume extension: .rar -> .r00,
// .r00 -> .r01, ... .r09 -> .r10, .r99 -> .s00 and so on.
func nextOldVolumeName(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return name
	}
	ext := []byte(name[i+1:])
	if len(ext) < 3 || ext[1] < '0' || ext[1] > '9' || ext[2] < '0' || ext[2] > '9' {
		// Not a numbered extension yet (e.g. ".rar"): the first old-style
		// volume is "<first ext char>00".
		return name[:i+2] + "00"
	}
	for j := 2; j >= 0; j-- {
		if ext[j] != '9' {
			ext[j]++
			break
		}
		if j == 0 {
			ext[j] = 'A'
		} else {
			ext[j] = '0'
		}
	}
	return name[:i+1] + string(ext)
}
