package pefmt

import "engine/v2/internal/encode"

type importDesc struct {
	origThunk  uint32
	nameRVA    uint32
	firstThunk uint32
}

func (f *File) rvaToOffset(rva uint32) (int64, bool) {
	for _, s := range f.Sections {
		span := s.VirtualSize
		if s.Size > span {
			span = s.Size
		}
		if span == 0 {
			continue
		}
		if rva >= s.VirtualAddress && uint64(rva) < uint64(s.VirtualAddress)+uint64(span) {
			off := uint64(s.Offset) + uint64(rva-s.VirtualAddress)
			if off > 1<<40 {
				return 0, false
			}
			return int64(off), true
		}
	}
	return 0, false
}

func (f *File) readCString(off int64, max int) (string, error) {
	if off < 0 || max <= 0 {
		return "", errFormat
	}
	buf := make([]byte, 0, 64)
	var chunk [64]byte
	for len(buf) < max {
		if !readExact(f.r, off+int64(len(buf)), chunk[:]) {
			if len(buf) > 0 {
				return string(buf), nil
			}
			return "", errFormat
		}
		for i, c := range chunk {
			if c == 0 {
				return string(append(buf, chunk[:i]...)), nil
			}
		}
		buf = append(buf, chunk[:]...)
	}
	return string(buf[:max]), nil
}

func (f *File) imports() ([]importDesc, error) {
	if f == nil || f.importRVA == 0 || f.importSize == 0 {
		return nil, nil
	}
	base, ok := f.rvaToOffset(f.importRVA)
	if !ok {
		return nil, nil
	}
	var out []importDesc
	for i := 0; i < 4096 && uint32(i)*20 < f.importSize; i++ {
		var d [20]byte
		if !readExact(f.r, base+int64(i)*20, d[:]) {
			if i == 0 {
				return nil, errFormat
			}
			break
		}
		orig := encode.Uint32LE(d[0:])
		name := encode.Uint32LE(d[12:])
		first := encode.Uint32LE(d[16:])
		if orig == 0 && name == 0 && first == 0 {
			break
		}
		out = append(out, importDesc{origThunk: orig, nameRVA: name, firstThunk: first})
	}
	return out, nil
}

func (f *File) ImportedLibraries() ([]string, error) {
	descs, err := f.imports()
	if err != nil {
		return nil, err
	}
	var libs []string
	seen := make(map[string]bool)
	for _, d := range descs {
		if d.nameRVA == 0 {
			continue
		}
		off, ok := f.rvaToOffset(d.nameRVA)
		if !ok {
			continue
		}
		name, err := f.readCString(off, 4096)
		if err != nil || name == "" || seen[name] {
			continue
		}
		seen[name] = true
		libs = append(libs, name)
	}
	return libs, nil
}

func (f *File) ImportedSymbols() ([]string, error) {
	descs, err := f.imports()
	if err != nil {
		return nil, err
	}
	var syms []string
	total := 0
	thunkSize := uint32(4)
	if f.is64 {
		thunkSize = 8
	}
	for _, d := range descs {
		trva := d.origThunk
		if trva == 0 {
			trva = d.firstThunk
		}
		if trva == 0 {
			continue
		}
		base, ok := f.rvaToOffset(trva)
		if !ok {
			continue
		}
		for i := 0; total < 262144 && i < 65536; i++ {
			var buf [8]byte
			if !readExact(f.r, base+int64(i)*int64(thunkSize), buf[:thunkSize]) {
				break
			}
			var val uint64
			if thunkSize == 4 {
				val = uint64(encode.Uint32LE(buf[:4]))
			} else {
				val = encode.Uint64LE(buf[:8])
			}
			if val == 0 {
				break
			}
			total++
			if thunkSize == 4 && val&0x80000000 != 0 {
				continue
			}
			if thunkSize == 8 && val&(1<<63) != 0 {
				continue
			}
			off, ok := f.rvaToOffset(uint32(val))
			if !ok {
				continue
			}
			name, err := f.readCString(off+2, 4096)
			if err != nil || name == "" {
				continue
			}
			syms = append(syms, name)
		}
	}
	return syms, nil
}
