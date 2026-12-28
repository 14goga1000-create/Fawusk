package pefmt

import (
	"engine/v2/internal/encode"
	"io"
)

type ReaderAt interface {
	ReadAt(p []byte, off int64) (n int, err error)
}

type errString string

func (e errString) Error() string { return string(e) }

var errFormat error = errString("pe: invalid format")

const (
	IMAGE_FILE_MACHINE_I386  = 0x014c
	IMAGE_FILE_MACHINE_AMD64 = 0x8664
	IMAGE_FILE_MACHINE_ARM   = 0x01c0
	IMAGE_FILE_MACHINE_ARM64 = 0xaa64
)

type OptionalHeader32 struct {
	AddressOfEntryPoint uint32
}

type OptionalHeader64 struct {
	AddressOfEntryPoint uint32
}

type Section struct {
	Name            string
	VirtualSize     uint32
	VirtualAddress  uint32
	Size            uint32
	Offset          uint32
	Characteristics uint32
}

type DataDir struct {
	RVA  uint32
	Size uint32
}

type File struct {
	Machine        uint16
	Sections       []*Section
	OptionalHeader any
	is64           bool
	importRVA      uint32
	importSize     uint32
	DataDirs       []DataDir
	r              ReaderAt
}

func (f *File) Close() error { return nil }

type sliceReader struct{ b []byte }

func (s *sliceReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(s.b)) {
		return 0, errFormat
	}
	n := copy(p, s.b[off:])
	if n < len(p) {
		return n, errFormat
	}
	return n, nil
}

func NewFileBytes(b []byte) (*File, error) { return NewFile(&sliceReader{b: b}) }

func readExact(r ReaderAt, off int64, p []byte) bool {
	if r == nil || off < 0 {
		return false
	}
	n, err := r.ReadAt(p, off)
	return n == len(p) && (err == nil || err == io.EOF)
}

func NewFile(r ReaderAt) (*File, error) {
	var dos [64]byte
	if !readExact(r, 0, dos[:]) || dos[0] != 'M' || dos[1] != 'Z' {
		return nil, errFormat
	}
	peOff := int64(encode.Uint32LE(dos[0x3c:]))
	if peOff < 0x20 || peOff > 4<<20 {
		return nil, errFormat
	}
	var sig [4]byte
	if !readExact(r, peOff, sig[:]) || string(sig[:]) != "PE\x00\x00" {
		return nil, errFormat
	}
	var coff [20]byte
	if !readExact(r, peOff+4, coff[:]) {
		return nil, errFormat
	}
	machine := encode.Uint16LE(coff[0:])
	numSections := int(encode.Uint16LE(coff[2:]))
	sizeOpt := int(encode.Uint16LE(coff[16:]))
	if numSections > 4096 || sizeOpt < 96 {
		return nil, errFormat
	}
	optOff := peOff + 24
	var magicBuf [2]byte
	if !readExact(r, optOff, magicBuf[:]) {
		return nil, errFormat
	}
	magic := encode.Uint16LE(magicBuf[:])
	req := 96
	is64 := false
	if magic == 0x20b {
		req = 112
		is64 = true
	} else if magic != 0x10b {
		return nil, errFormat
	}
	if sizeOpt < req {
		return nil, errFormat
	}
	opt := make([]byte, req)
	if !readExact(r, optOff, opt) {
		return nil, errFormat
	}
	entry := encode.Uint32LE(opt[16:])
	f := &File{Machine: machine, is64: is64, r: r}
	if is64 {
		f.OptionalHeader = &OptionalHeader64{AddressOfEntryPoint: entry}
	} else {
		f.OptionalHeader = &OptionalHeader32{AddressOfEntryPoint: entry}
	}
	dirOff := 96
	if is64 {
		dirOff = 112
	}
	count := encode.Uint32LE(opt[dirOff-4:])
	if count > 16 {
		count = 16
	}
	if count == 0 && sizeOpt >= dirOff+16 {
		count = 16
	}
	dd := make([]byte, 16)
	for i := 0; i < int(count); i++ {
		if int(sizeOpt) < dirOff+(i+1)*8 {
			break
		}
		if !readExact(r, optOff+int64(dirOff+i*8), dd[:8]) {
			break
		}
		e := DataDir{RVA: encode.Uint32LE(dd[0:]), Size: encode.Uint32LE(dd[4:])}
		f.DataDirs = append(f.DataDirs, e)
		if i == 1 {
			f.importRVA = e.RVA
			f.importSize = e.Size
		}
	}
	secOff := optOff + int64(sizeOpt)
	f.Sections = make([]*Section, 0, numSections)
	for i := 0; i < numSections; i++ {
		var sh [40]byte
		if !readExact(r, secOff+int64(i)*40, sh[:]) {
			return nil, errFormat
		}
		name := sh[0:8]
		n := 0
		for n < 8 && name[n] != 0 {
			n++
		}
		sec := &Section{
			Name:            string(name[:n]),
			VirtualSize:     encode.Uint32LE(sh[8:]),
			VirtualAddress:  encode.Uint32LE(sh[12:]),
			Size:            encode.Uint32LE(sh[16:]),
			Offset:          encode.Uint32LE(sh[20:]),
			Characteristics: encode.Uint32LE(sh[36:]),
		}
		f.Sections = append(f.Sections, sec)
	}
	return f, nil
}
