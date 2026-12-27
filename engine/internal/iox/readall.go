package iox

import "engine/v2/internal/errcore"

type limitReader struct {
	r Reader
	n int64
}

func LimitReader(r Reader, n int64) Reader { return &limitReader{r: r, n: n} }

func (l *limitReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, EOF
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}

func ReadAll(r Reader) ([]byte, error) {
	if r == nil {
		return nil, errcore.New("iox: nil Reader")
	}
	b := make([]byte, 0, 512)
	tmp := make([]byte, 512)
	empty := 0
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			b = append(b, tmp[:n]...)
			empty = 0
		} else if err == nil {
			empty++
			if empty >= 100 {
				return b, ErrNoProgress
			}
		}
		if err != nil {
			if err == EOF {
				err = nil
			}
			return b, err
		}
	}
}

func ReadFull(r Reader, buf []byte) (int, error) {
	if r == nil {
		return 0, errcore.New("iox: nil Reader")
	}
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		if n < 0 || n > len(buf)-total {
			return total, errcore.New("iox: invalid Read count")
		}
		total += n
		if total == len(buf) {
			return total, nil
		}
		if err == EOF {
			return total, ErrUnexpectedEOF
		}
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, ErrNoProgress
		}
	}
	return total, nil
}
