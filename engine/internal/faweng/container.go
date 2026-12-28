package faweng

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"runtime"
)

const (
	engineMagic   = "FAWENG01"
	endMagic      = "FAWEND01"
	formatVersion = 1

	HeaderSize      = 32
	FrameHeaderSize = 13
	IndexEntrySize  = 24
	FooterSize      = 84
	sentinelSize    = 13

	DefaultBlockSize = 1 << 20
	MaxBlockSize     = 16 << 20

	maxIndexBytes   = 128 << 20
	maxTrailerBytes = 256 << 20
	maxWorkers      = 16
)

// ErrInvalidOptions reports unsupported block size / level options.
var ErrInvalidOptions = errors.New("lawo: invalid options")

// Options configures the engine writer.
type Options struct {
	// BlockSize is the maximum uncompressed block size (default 1 MiB,
	// allowed 1..16 MiB). Blocks are independent for integrity and seeking.
	BlockSize int
	// Workers is the number of concurrent block encoders (default min(GOMAXPROCS,4),
	// capped to 16). Output is deterministic regardless of Workers.
	Workers int
	// Level selects FE1 match-search effort (default LevelBalanced).
	Level Level
}

func (o Options) normalized() (Options, error) {
	if o.BlockSize == 0 {
		o.BlockSize = DefaultBlockSize
	}
	if o.BlockSize < 1 || o.BlockSize > MaxBlockSize {
		return o, ErrInvalidOptions
	}
	if o.Workers == 0 {
		o.Workers = runtime.GOMAXPROCS(0)
		if o.Workers < 1 {
			o.Workers = 1
		}
		if o.Workers > 4 {
			o.Workers = 4
		}
	}
	if o.Workers < 1 || o.Workers > maxWorkers {
		return o, ErrInvalidOptions
	}
	if !validLevel(o.Level) {
		return o, ErrInvalidOptions
	}
	return o, nil
}

// BlockInfo describes one independently decodable block in the container.
type BlockInfo struct {
	Offset  uint64
	RawLen  uint32
	CompLen uint32
	CRC32   uint32
	Codec   uint8
}

func (b BlockInfo) CodecName() string {
	switch b.Codec {
	case CodecRaw:
		return "raw"
	case CodecFE1:
		return "fe1"
	default:
		return "unknown"
	}
}

func encodeHeader(blockSize int, level Level) [HeaderSize]byte {
	var h [HeaderSize]byte
	copy(h[0:8], engineMagic)
	binary.LittleEndian.PutUint16(h[8:10], formatVersion)
	binary.LittleEndian.PutUint16(h[10:12], 0)
	binary.LittleEndian.PutUint32(h[12:16], uint32(blockSize))
	binary.LittleEndian.PutUint32(h[16:20], fe1Window)
	h[20] = byte(level)
	binary.LittleEndian.PutUint32(h[28:32], crc32.ChecksumIEEE(h[:28]))
	return h
}

func parseHeader(b []byte) (blockSize int, level Level, err error) {
	if len(b) < HeaderSize || string(b[0:8]) != engineMagic {
		return 0, 0, ErrCorrupt
	}
	if binary.LittleEndian.Uint16(b[8:10]) != formatVersion || binary.LittleEndian.Uint16(b[10:12]) != 0 {
		return 0, 0, ErrCorrupt
	}
	if binary.LittleEndian.Uint32(b[28:32]) != crc32.ChecksumIEEE(b[:28]) {
		return 0, 0, ErrCorrupt
	}
	bs := int(binary.LittleEndian.Uint32(b[12:16]))
	if bs < 1 || bs > MaxBlockSize || binary.LittleEndian.Uint32(b[16:20]) != fe1Window {
		return 0, 0, ErrCorrupt
	}
	lv := Level(b[20])
	if !validLevel(lv) {
		return 0, 0, ErrCorrupt
	}
	for _, v := range b[21:28] {
		if v != 0 {
			return 0, 0, ErrCorrupt
		}
	}
	return bs, lv, nil
}

type footerInfo struct {
	DataOffset  uint64
	IndexOffset uint64
	BlockCount  uint64
	TotalRaw    uint64
	RawSHA      [32]byte
	IndexCRC    uint32
}

func encodeFooter(f footerInfo, index []byte) [FooterSize]byte {
	var out [FooterSize]byte
	copy(out[0:8], endMagic)
	binary.LittleEndian.PutUint16(out[8:10], formatVersion)
	binary.LittleEndian.PutUint16(out[10:12], 0)
	binary.LittleEndian.PutUint64(out[12:20], f.DataOffset)
	binary.LittleEndian.PutUint64(out[20:28], f.IndexOffset)
	binary.LittleEndian.PutUint64(out[28:36], f.BlockCount)
	binary.LittleEndian.PutUint64(out[36:44], f.TotalRaw)
	copy(out[44:76], f.RawSHA[:])
	binary.LittleEndian.PutUint32(out[76:80], crc32.ChecksumIEEE(index))
	binary.LittleEndian.PutUint32(out[80:84], crc32.ChecksumIEEE(out[:80]))
	return out
}

func parseFooter(b []byte) (footerInfo, error) {
	var f footerInfo
	if len(b) < FooterSize || string(b[0:8]) != endMagic {
		return f, ErrCorrupt
	}
	if binary.LittleEndian.Uint16(b[8:10]) != formatVersion || binary.LittleEndian.Uint16(b[10:12]) != 0 {
		return f, ErrCorrupt
	}
	if binary.LittleEndian.Uint32(b[80:84]) != crc32.ChecksumIEEE(b[:80]) {
		return f, ErrCorrupt
	}
	f.DataOffset = binary.LittleEndian.Uint64(b[12:20])
	f.IndexOffset = binary.LittleEndian.Uint64(b[20:28])
	f.BlockCount = binary.LittleEndian.Uint64(b[28:36])
	f.TotalRaw = binary.LittleEndian.Uint64(b[36:44])
	copy(f.RawSHA[:], b[44:76])
	f.IndexCRC = binary.LittleEndian.Uint32(b[76:80])
	return f, nil
}

func encodeFrameHeader(dst []byte, rawLen, compLen uint32, codec uint8, crc uint32) {
	binary.LittleEndian.PutUint32(dst[0:4], rawLen)
	binary.LittleEndian.PutUint32(dst[4:8], compLen)
	dst[8] = codec
	binary.LittleEndian.PutUint32(dst[9:13], crc)
}

func encodeIndexEntry(dst []byte, b BlockInfo) {
	binary.LittleEndian.PutUint64(dst[0:8], b.Offset)
	binary.LittleEndian.PutUint32(dst[8:12], b.RawLen)
	binary.LittleEndian.PutUint32(dst[12:16], b.CompLen)
	binary.LittleEndian.PutUint32(dst[16:20], b.CRC32)
	dst[20] = b.Codec
	dst[21], dst[22], dst[23] = 0, 0, 0
}

func decodeIndexEntry(src []byte) (BlockInfo, error) {
	var b BlockInfo
	if len(src) < IndexEntrySize || src[21] != 0 || src[22] != 0 || src[23] != 0 {
		return b, ErrCorrupt
	}
	b.Offset = binary.LittleEndian.Uint64(src[0:8])
	b.RawLen = binary.LittleEndian.Uint32(src[8:12])
	b.CompLen = binary.LittleEndian.Uint32(src[12:16])
	b.CRC32 = binary.LittleEndian.Uint32(src[16:20])
	b.Codec = src[20]
	return b, nil
}

func validBlockShape(rawLen, compLen uint32, codec uint8, blockSize int) bool {
	if rawLen == 0 || int(rawLen) > blockSize {
		return false
	}
	switch codec {
	case CodecRaw:
		return compLen == rawLen
	case CodecFE1:
		return compLen > 0 && compLen <= rawLen
	default:
		return false
	}
}

func decodeAndCheck(rawLen, compLen uint32, codec uint8, crc uint32, payload []byte, blockSize int) ([]byte, error) {
	if !validBlockShape(rawLen, compLen, codec, blockSize) || len(payload) != int(compLen) {
		return nil, ErrCorrupt
	}
	var out []byte
	switch codec {
	case CodecRaw:
		// payload is a freshly allocated slice owned by the caller of
		// decodeAndCheck; it can be returned directly after CRC validation.
		if len(payload) != int(rawLen) || crc32.ChecksumIEEE(payload) != crc {
			return nil, ErrCorrupt
		}
		return payload, nil
	case CodecFE1:
		dec, err := DecodeBlock(int(rawLen), payload)
		if err != nil {
			return nil, err
		}
		out = dec
	}
	if len(out) != int(rawLen) || crc32.ChecksumIEEE(out) != crc {
		return nil, ErrCorrupt
	}
	return out, nil
}

// Compress streams src into an engine container written to dst.
func Compress(dst io.Writer, src io.Reader, opts Options) error {
	if src == nil {
		return errors.New("lawo: nil source")
	}
	w, err := NewWriter(dst, opts)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	_, cerr := io.CopyBuffer(w, src, buf)
	if cerr != nil {
		_ = w.Abort()
		return cerr
	}
	return w.Close()
}

// Decompress streams an engine container from src into dst, verifying block
// CRCs, the index/footer and the whole-stream SHA-256 on completion.
func Decompress(dst io.Writer, src io.Reader) error {
	if dst == nil {
		return errors.New("lawo: nil writer")
	}
	r, err := NewReader(src)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	_, cerr := io.CopyBuffer(dst, r, buf)
	r.Close()
	return cerr
}

// sha256Empty is the digest of an empty raw stream (footer for 0-byte input).
