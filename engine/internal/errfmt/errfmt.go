package errfmt

import (
	"errors"
	"strconv"
	"strings"
)

type wrapError struct {
	msg  string
	errs []error
}

func (e *wrapError) Error() string   { return e.msg }
func (e *wrapError) Unwrap() []error { return e.errs }

func formatArg(verb byte, spec string, arg any) string {
	width := 0
	zero := false
	left := false
	for i := 0; i < len(spec); i++ {
		switch spec[i] {
		case '0':
			zero = true
		case '-':
			left = true
		}
	}
	if n, err := strconv.Atoi(strings.TrimLeft(spec, "0-+# ")); err == nil {
		width = n
	}
	var out string
	switch verb {
	case 's':
		switch v := arg.(type) {
		case string:
			out = v
		case []byte:
			out = string(v)
		case error:
			if v != nil {
				out = v.Error()
			}
		default:
			out = stringify(arg)
		}
	case 'q':
		switch v := arg.(type) {
		case string:
			out = strconv.Quote(v)
		case []byte:
			out = strconv.Quote(string(v))
		default:
			out = strconv.Quote(stringify(arg))
		}
	case 'd':
		out = formatInt(arg)
	case 'x', 'X':
		out = formatHex(arg, verb == 'X')
	case 'v':
		out = stringify(arg)
	default:
		out = stringify(arg)
	}
	if width > len(out) {
		pad := width - len(out)
		if left {
			out += strings.Repeat(" ", pad)
		} else if zero {
			out = strings.Repeat("0", pad) + out
		} else {
			out = strings.Repeat(" ", pad) + out
		}
	}
	return out
}

func stringify(arg any) string {
	switch v := arg.(type) {
	case nil:
		return "<nil>"
	case string:
		return v
	case []byte:
		return string(v)
	case error:
		if v == nil {
			return "<nil>"
		}
		return v.Error()
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case interface{ String() string }:
		return v.String()
	default:
		return ""
	}
}

func formatInt(arg any) string {
	switch v := arg.(type) {
	case int:
		return strconv.Itoa(v)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint8:
		return strconv.FormatUint(uint64(v), 10)
	case uint16:
		return strconv.FormatUint(uint64(v), 10)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	default:
		return stringify(arg)
	}
}

func formatHex(arg any, upper bool) string {
	var v uint64
	neg := false
	switch x := arg.(type) {
	case int:
		if x < 0 {
			neg = true
			v = uint64(-x)
		} else {
			v = uint64(x)
		}
	case int32:
		if x < 0 {
			neg = true
			v = uint64(-x)
		} else {
			v = uint64(x)
		}
	case int64:
		if x < 0 {
			neg = true
			v = uint64(-x)
		} else {
			v = uint64(x)
		}
	case uint:
		v = uint64(x)
	case uint8:
		v = uint64(x)
	case uint16:
		v = uint64(x)
	case uint32:
		v = uint64(x)
	case uint64:
		v = x
	default:
		return stringify(arg)
	}
	base := 16
	if upper {
		base = 16
	}
	out := strconv.FormatUint(v, base)
	if upper {
		out = strings.ToUpper(out)
	}
	if neg {
		out = "-" + out
	}
	return out
}

func build(format string, args []any) (string, []error) {
	var b strings.Builder
	var causes []error
	ai := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			b.WriteByte(format[i])
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		j := i + 1
		for j < len(format) && strings.ContainsRune("0-+# .123456789", rune(format[j])) {
			j++
		}
		if j >= len(format) {
			b.WriteByte('%')
			break
		}
		verb := format[j]
		spec := format[i+1 : j]
		if verb == 'w' {
			if ai < len(args) {
				if cause, ok := args[ai].(error); ok {
					causes = append(causes, cause)
					if cause != nil {
						b.WriteString(cause.Error())
					}
				}
				ai++
			}
			i = j
			continue
		}
		var arg any
		if ai < len(args) {
			arg = args[ai]
		}
		ai++
		b.WriteString(formatArg(verb, spec, arg))
		i = j
	}
	return b.String(), causes
}

func Sprintf(format string, args ...any) string {
	s, _ := build(format, args)
	return s
}

func Errorf(format string, args ...any) error {
	s, causes := build(format, args)
	if len(causes) > 0 {
		return &wrapError{msg: s, errs: causes}
	}
	return errors.New(s)
}
