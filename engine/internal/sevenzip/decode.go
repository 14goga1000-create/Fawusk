package sevenzip

import (
	"bytes"
	"compress/bzip2"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"

	"engine/v2/internal/zstd"
)

// Coder IDs used by 7z. IDs are stored big-endian byte strings in the header.
var (
	coderCopy    = []byte{0x00}
	coderLZMA    = []byte{0x03, 0x01, 0x01}
	coderLZMA2   = []byte{0x21}
	coderBCJX86  = []byte{0x03, 0x03, 0x01, 0x03}
	coderBCJ2    = []byte{0x03, 0x03, 0x01, 0x1B}
	coderDelta   = []byte{0x03}
	coderDeflate = []byte{0x04, 0x01, 0x08}
	coderBZip2   = []byte{0x04, 0x02, 0x02}
	coderPPMd    = []byte{0x03, 0x04, 0x01}
	coderAES     = []byte{0x06, 0xF1, 0x07, 0x01}
	coderLZ4     = []byte{0x04, 0xF7, 0x11, 0x01}
	coderBrotli  = []byte{0x04, 0xF7, 0x11, 0x02}
	coderZstd    = []byte{0x04, 0xF7, 0x11, 0x10}
)

func isAESID(id []byte) bool { return bytes.Equal(id, coderAES) }

func coderName(id []byte) string {
	switch {
	case bytes.Equal(id, coderCopy):
		return "Copy"
	case bytes.Equal(id, coderLZMA):
		return "LZMA"
	case bytes.Equal(id, coderLZMA2):
		return "LZMA2"
	case bytes.Equal(id, coderBCJX86):
		return "BCJ x86"
	case bytes.Equal(id, coderBCJ2):
		return "BCJ2"
	case bytes.Equal(id, coderDelta):
		return "Delta"
	case bytes.Equal(id, coderDeflate):
		return "Deflate"
	case bytes.Equal(id, coderBZip2):
		return "BZip2"
	case bytes.Equal(id, coderPPMd):
		return "PPMd"
	case bytes.Equal(id, coderAES):
		return "AES"
	case bytes.Equal(id, coderLZ4):
		return "LZ4"
	case bytes.Equal(id, coderBrotli):
		return "Brotli"
	case bytes.Equal(id, coderZstd):
		return "Zstandard"
	}
	return fmt.Sprintf("0x%X", id)
}

func unsupportedCoder(id []byte) error {
	if isAESID(id) {
		return &ReadError{Encrypted: true, Err: fmt.Errorf("%w: AES encrypted stream", ErrEncrypted)}
	}
	return fmt.Errorf("%w: unsupported coder %s", ErrUnsupported, coderName(id))
}

// decodeCoder runs a single coder over its input streams producing exactly
// outSize bytes. Every coder supported here has one output stream.
func decodeCoder(id, props []byte, inputs [][]byte, outSize uint64) ([]byte, error) {
	return decodeCoderWithPassword(id, props, inputs, outSize, "")
}

func decodeCoderWithPassword(id, props []byte, inputs [][]byte, outSize uint64, password string) ([]byte, error) {
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: folder output too large", ErrCorrupt)
	}
	switch {
	case bytes.Equal(id, coderAES):
		return decodeSevenZipAES(props, inputs, outSize, password)
	case bytes.Equal(id, coderPPMd), bytes.Equal(id, coderLZ4), bytes.Equal(id, coderBrotli):
		return nil, unsupportedCoder(id)
	case bytes.Equal(id, coderZstd):
		if len(inputs) != 1 || len(props) != 0 {
			return nil, coderShapeErr("Zstandard")
		}
		return decodeZstd(inputs[0], outSize)
	}
	switch {
	case bytes.Equal(id, coderCopy):
		if len(inputs) != 1 || len(props) != 0 {
			return nil, coderShapeErr("Copy")
		}
		return decodeCopy(inputs[0], outSize)
	case bytes.Equal(id, coderLZMA):
		if len(inputs) != 1 {
			return nil, coderShapeErr("LZMA")
		}
		return decodeLZMA(props, inputs[0], outSize)
	case bytes.Equal(id, coderLZMA2):
		if len(inputs) != 1 {
			return nil, coderShapeErr("LZMA2")
		}
		return decodeLZMA2(props, inputs[0], outSize)
	case bytes.Equal(id, coderBCJX86):
		if len(inputs) != 1 {
			return nil, coderShapeErr("BCJ x86")
		}
		return decodeBCJX86(props, inputs[0], outSize)
	case bytes.Equal(id, coderBCJ2):
		if len(inputs) != 4 || len(props) != 0 {
			return nil, coderShapeErr("BCJ2")
		}
		return decodeBCJ2(inputs[0], inputs[1], inputs[2], inputs[3], outSize)
	case bytes.Equal(id, coderDelta):
		if len(inputs) != 1 {
			return nil, coderShapeErr("Delta")
		}
		return decodeDelta(props, inputs[0], outSize)
	case bytes.Equal(id, coderDeflate):
		if len(inputs) != 1 || len(props) != 0 {
			return nil, coderShapeErr("Deflate")
		}
		return decodeDeflate(inputs[0], outSize)
	case bytes.Equal(id, coderBZip2):
		if len(inputs) != 1 || len(props) != 0 {
			return nil, coderShapeErr("BZip2")
		}
		return decodeBZip2(inputs[0], outSize)
	default:
		return nil, unsupportedCoder(id)
	}
}

func coderShapeErr(name string) error {
	return fmt.Errorf("%w: unexpected input count or properties for %s coder", ErrCorrupt, name)
}

func decodeCopy(in []byte, outSize uint64) ([]byte, error) {
	if uint64(len(in)) < outSize {
		return nil, fmt.Errorf("%w: copy stream shorter than declared size", ErrCorrupt)
	}
	if uint64(len(in)) > outSize {
		return nil, fmt.Errorf("%w: copy stream longer than declared size", ErrCorrupt)
	}
	out := make([]byte, len(in))
	copy(out, in)
	return out, nil
}

func decodeDeflate(in []byte, outSize uint64) ([]byte, error) {
	br := bytes.NewReader(in)
	fr := flate.NewReader(br)
	defer fr.Close()
	return readExactLimited(fr, outSize, "deflate")
}

func decodeBZip2(in []byte, outSize uint64) ([]byte, error) {
	br := bytes.NewReader(in)
	return readExactLimited(bzip2.NewReader(br), outSize, "bzip2")
}

func decodeZstd(in []byte, outSize uint64) ([]byte, error) {
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: Zstandard output too large", ErrCorrupt)
	}
	zr, err := zstd.NewReader(bytes.NewReader(in), zstd.DecodeOptions{})
	if err != nil {
		return nil, fmt.Errorf("%w: zstd: %v", ErrCorrupt, err)
	}
	out, err := readExactLimited(zr, outSize, "zstd")
	_ = zr.Close()
	return out, err
}

// readExactLimited reads exactly outSize bytes from r. Reading more than
// outSize is rejected so malformed streams cannot balloon memory.
func readExactLimited(r io.Reader, outSize uint64, what string) ([]byte, error) {
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: %s output too large", ErrCorrupt, what)
	}
	limit := int64(outSize)
	if limit < 1<<62 {
		limit++
	}
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		// The stdlib decompressors may return plain errors; normalise them.
		if isReadError(err) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s: %v", ErrCorrupt, what, err)
	}
	if uint64(len(data)) != outSize {
		return nil, fmt.Errorf("%w: %s stream produced %d bytes, expected %d", ErrCorrupt, what, len(data), outSize)
	}
	return data, nil
}

func isReadError(err error) bool {
	var re *ReadError
	return err != nil && errors.As(err, &re) && re.Encrypted
}

// decodeFolderWith decodes folder idx of si into a freshly allocated byte
// slice. outLimit bounds the allowed final output size.
func decodeFolderWith(ra io.ReaderAt, size int64, si *streamsInfo, idx int, outLimit uint64) ([]byte, error) {
	return decodeFolderWithPassword(ra, size, si, idx, outLimit, "")
}

func decodeFolderWithPassword(ra io.ReaderAt, size int64, si *streamsInfo, idx int, outLimit uint64, password string) ([]byte, error) {
	if idx < 0 || idx >= len(si.folders) {
		return nil, fmt.Errorf("%w: folder index out of range", ErrCorrupt)
	}
	if si.pack == nil {
		return nil, fmt.Errorf("%w: missing pack info", ErrCorrupt)
	}
	f := si.folders[idx]
	if f.encrypted && password == "" {
		return nil, &ReadError{Encrypted: true, Err: fmt.Errorf("%w: folder %d uses AES", ErrEncrypted, idx)}
	}
	if f.unpackSize > outLimit {
		return nil, fmt.Errorf("%w: folder output too large", ErrCorrupt)
	}
	if uint64(size) < 32 {
		return nil, fmt.Errorf("%w: archive too small", ErrCorrupt)
	}
	// Compute the absolute offset of each packed stream belonging to folders
	// up to and including this one.
	var off uint64 = 32
	if si.pack.pos > uint64(size) || !rangeFits(32+si.pack.pos, 0, uint64(size)) {
		return nil, fmt.Errorf("%w: packed data offset outside archive", ErrCorrupt)
	}
	off = 32 + si.pack.pos
	limit := len(si.pack.sizes)
	for i := 0; i < f.packStart; i++ {
		if i >= limit {
			return nil, fmt.Errorf("%w: packed stream count mismatch", ErrCorrupt)
		}
		sz := si.pack.sizes[i]
		if !rangeFits(off, sz, uint64(size)) {
			return nil, fmt.Errorf("%w: packed stream outside archive", ErrCorrupt)
		}
		off += sz
	}
	packOffsets := make([]uint64, f.packedStreams)
	for k := uint64(0); k < f.packedStreams; k++ {
		i := f.packStart + int(k)
		if i >= limit {
			return nil, fmt.Errorf("%w: packed stream count mismatch", ErrCorrupt)
		}
		sz := si.pack.sizes[i]
		if !rangeFits(off, sz, uint64(size)) {
			return nil, fmt.Errorf("%w: packed stream outside archive", ErrCorrupt)
		}
		packOffsets[k] = off
		off += sz
	}

	d := &folderDecoder{
		ra:          ra,
		size:        size,
		si:          si,
		f:           f,
		packOffsets: packOffsets,
		packData:    make([][]byte, f.packedStreams),
		packLoaded:  make([]bool, f.packedStreams),
		memo:        make([][]byte, f.totalOut),
		memoDone:    make([]bool, f.totalOut),
		visiting:    make([]bool, len(f.coders)),
		password:    password,
	}
	out, err := d.decodeOut(f.finalOut)
	if err != nil {
		return nil, err
	}
	if uint64(len(out)) != f.unpackSize {
		return nil, fmt.Errorf("%w: folder output size mismatch", ErrCorrupt)
	}
	if f.crcDefined {
		if crc32.ChecksumIEEE(out) != f.crc {
			return nil, fmt.Errorf("%w: folder CRC mismatch", ErrCorrupt)
		}
	}
	return out, nil
}

type folderDecoder struct {
	ra          io.ReaderAt
	size        int64
	si          *streamsInfo
	f           *folder
	packOffsets []uint64
	packData    [][]byte
	packLoaded  []bool
	memo        [][]byte
	memoDone    []bool
	visiting    []bool
	password    string
}

func (d *folderDecoder) loadPacked(k uint64) ([]byte, error) {
	if k >= uint64(len(d.packLoaded)) {
		return nil, fmt.Errorf("%w: packed stream index out of range", ErrCorrupt)
	}
	if d.packLoaded[k] {
		return d.packData[k], nil
	}
	i := d.f.packStart + int(k)
	sz := d.si.pack.sizes[i]
	if sz > uint64(d.size) {
		return nil, fmt.Errorf("%w: packed stream too large", ErrCorrupt)
	}
	buf := make([]byte, int(sz))
	if sz > 0 {
		n, err := d.ra.ReadAt(buf, int64(d.packOffsets[k]))
		if err != nil && !(err == io.EOF && uint64(n) == sz) {
			return nil, fmt.Errorf("%w: reading packed stream: %v", ErrCorrupt, err)
		}
		if uint64(n) != sz {
			return nil, fmt.Errorf("%w: short read of packed stream", ErrCorrupt)
		}
	}
	if d.si.pack.crcDefined != nil && i < len(d.si.pack.crcDefined) && d.si.pack.crcDefined[i] {
		if crc32.ChecksumIEEE(buf) != d.si.pack.crcs[i] {
			return nil, fmt.Errorf("%w: packed stream CRC mismatch", ErrCorrupt)
		}
	}
	d.packData[k] = buf
	d.packLoaded[k] = true
	return buf, nil
}

func (d *folderDecoder) decodeOut(outIdx uint64) ([]byte, error) {
	if outIdx >= d.f.totalOut {
		return nil, fmt.Errorf("%w: output index out of range", ErrCorrupt)
	}
	if d.memoDone[outIdx] {
		return d.memo[outIdx], nil
	}
	ci := -1
	for i := range d.f.coders {
		cd := &d.f.coders[i]
		if outIdx >= cd.outStart && outIdx < cd.outStart+cd.numOut {
			ci = i
			break
		}
	}
	if ci < 0 {
		return nil, fmt.Errorf("%w: output has no coder", ErrCorrupt)
	}
	cd := &d.f.coders[ci]
	if cd.numOut != 1 {
		return nil, fmt.Errorf("%w: coder %s has %d output streams", ErrUnsupported, coderName(cd.id), cd.numOut)
	}
	if d.visiting[ci] {
		return nil, fmt.Errorf("%w: cyclic coder graph", ErrCorrupt)
	}
	if isAESID(cd.id) && d.password == "" {
		return nil, unsupportedCoder(cd.id)
	}
	d.visiting[ci] = true
	defer func() { d.visiting[ci] = false }()

	if cd.numIn > maxFolderStreams {
		return nil, fmt.Errorf("%w: too many coder inputs", ErrCorrupt)
	}
	inputs := make([][]byte, cd.numIn)
	for k := uint64(0); k < cd.numIn; k++ {
		inIdx := cd.inStart + k
		if out, ok := d.f.boundOut(inIdx); ok {
			data, err := d.decodeOut(out)
			if err != nil {
				return nil, err
			}
			inputs[k] = data
			continue
		}
		found := false
		for p, pin := range d.f.packedIn {
			if pin == inIdx {
				data, err := d.loadPacked(uint64(p))
				if err != nil {
					return nil, err
				}
				inputs[k] = data
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: coder input is not connected", ErrCorrupt)
		}
	}
	outSize := d.f.unpackSizes[outIdx]
	out, err := decodeCoderWithPassword(cd.id, cd.props, inputs, outSize, d.password)
	if err != nil {
		return nil, err
	}
	if uint64(len(out)) != outSize {
		return nil, fmt.Errorf("%w: coder %s produced %d bytes, expected %d", ErrCorrupt, coderName(cd.id), len(out), outSize)
	}
	d.memo[outIdx] = out
	d.memoDone[outIdx] = true
	return out, nil
}
