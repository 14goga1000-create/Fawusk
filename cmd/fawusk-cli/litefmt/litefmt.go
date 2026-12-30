package litefmt

import (
	"io"
	"strconv"
)

type stringer interface{ String() string }

type simpleError string

func (e simpleError) Error() string { return string(e) }

type wrapError struct {
	msg string
	err error
}

func (e *wrapError) Error() string { return e.msg }
func (e *wrapError) Unwrap() error { return e.err }

func Fprint(w io.Writer, a ...any) (int, error) {
	var b []byte
	for _, v := range a {
		b = appendValue(b, v)
	}
	n, err := w.Write(b)
	return n, err
}

func Fprintln(w io.Writer, a ...any) (int, error) {
	var b []byte
	for i, v := range a {
		if i > 0 {
			b = append(b, ' ')
		}
		b = appendValue(b, v)
	}
	b = append(b, '\n')
	n, err := w.Write(b)
	return n, err
}

func Fprintf(w io.Writer, format string, a ...any) (int, error) {
	s, _ := formatString(format, a, false)
	n, err := io.WriteString(w, s)
	return n, err
}

func Sprintf(format string, a ...any) string {
	s, _ := formatString(format, a, false)
	return s
}

func Errorf(format string, a ...any) error {
	s, wrapped := formatString(format, a, true)
	if wrapped != nil {
		return &wrapError{msg: s, err: wrapped}
	}
	return simpleError(s)
}

func formatString(format string, args []any, allowWrap bool) (string, error) {
	out := make([]byte, 0, len(format)+16)
	ai := 0
	var wrapped error
	for i := 0; i < len(format); {
		c := format[i]
		if c != '%' {
			out = append(out, c)
			i++
			continue
		}
		i++
		if i >= len(format) {
			out = append(out, '%')
			break
		}
		if format[i] == '%' {
			out = append(out, '%')
			i++
			continue
		}
		width := 0
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			width = width*10 + int(format[i]-'0')
			i++
		}
		if i >= len(format) {
			out = append(out, '%')
			break
		}
		verb := format[i]
		i++
		var arg any
		if ai < len(args) {
			arg = args[ai]
			ai++
		}
		var piece string
		switch verb {
		case 's':
			piece = stringify(arg)
		case 'd':
			piece = formatInt(arg)
		case 'v':
			piece = stringify(arg)
		case 'q':
			piece = strconv.Quote(stringify(arg))
		case 'w':
			err, _ := arg.(error)
			if err != nil {
				piece = err.Error()
				if allowWrap && wrapped == nil {
					wrapped = err
				}
			} else {
				piece = stringify(arg)
			}
		default:
			piece = "%" + string(verb)
		}
		if width > len(piece) {
			pad := width - len(piece)
			for j := 0; j < pad; j++ {
				out = append(out, ' ')
			}
		}
		out = append(out, piece...)
	}
	return string(out), wrapped
}

func appendValue(b []byte, v any) []byte {
	return append(b, stringify(v)...)
}

func stringify(v any) string {
	switch x := v.(type) {
	case nil:
		return "<nil>"
	case string:
		return x
	case []byte:
		return string(x)
	case error:
		return x.Error()
	case stringer:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(x)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	default:
		return "?"
	}
}

func formatInt(v any) string {
	switch x := v.(type) {
	case int:
		return strconv.Itoa(x)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	default:
		return "?"
	}
}
