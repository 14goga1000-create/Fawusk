package iox

import "engine/v2/internal/errcore"

type SectionReader struct {
	r     ReaderAt
	base  int64
	off   int64
	limit int64
}

func NewSectionReader(r ReaderAt, off int64, n int64) *SectionReader {
	lim := off + n
	if lim < off {
		lim = 1<<63 - 1
	}
	return &SectionReader{r: r, base: off, off: off, limit: lim}
}

func (s *SectionReader) Size() int64 { return s.limit - s.base }

func (s *SectionReader) Read(p []byte) (int, error) {
	if s.off >= s.limit {
		return 0, EOF
	}
	if max := s.limit - s.off; int64(len(p)) > max {
		p = p[:max]
	}
	n, err := s.r.ReadAt(p, s.off)
	s.off += int64(n)
	return n, err
}

func (s *SectionReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= s.limit-s.base {
		return 0, EOF
	}
	off += s.base
	if max := s.limit - off; int64(len(p)) > max {
		p = p[:max]
	}
	return s.r.ReadAt(p, off)
}

func (s *SectionReader) Seek(offset int64, whence int) (int64, error) {
	var abs int64
	switch whence {
	case 0:
		abs = offset
	case 1:
		abs = s.off + offset
	case 2:
		abs = s.limit + offset
	default:
		return 0, errcore.New("iox: invalid whence")
	}
	if abs < 0 {
		return 0, errcore.New("iox: negative position")
	}
	if abs >= s.limit {
		abs = s.limit
	}
	s.off = abs
	return abs - s.base, nil
}
