package archive

import (
	"engine/v2/archive/internal/compat"

	faweng "engine/v2/internal/faweng"
)

func encodeHeader(blockSize uint32, level faweng.Level) [HeaderSize]byte {
	var h [HeaderSize]byte
	copy(h[0:8], FormatName)
	compat.PutUint16LE(h[8:10], FormatVersion)
	compat.PutUint32LE(h[12:16], HeaderSize)
	compat.PutUint32LE(h[16:20], blockSize)
	h[20] = byte(level)
	compat.PutUint32LE(h[28:32], compat.CRC32IEEE(h[:28]))
	return h
}

func parseHeader(h []byte) (uint32, faweng.Level, error) {
	if len(h) != HeaderSize || string(h[0:8]) != FormatName || compat.Uint16LE(h[8:10]) != FormatVersion {
		return 0, 0, ErrCorrupt
	}
	if compat.Uint16LE(h[10:12]) != 0 || compat.Uint32LE(h[12:16]) != HeaderSize {
		return 0, 0, ErrCorrupt
	}
	blockSize := compat.Uint32LE(h[16:20])
	level := faweng.Level(h[20])
	if blockSize == 0 || blockSize > 16<<20 || level > faweng.LevelBest {
		return 0, 0, ErrCorrupt
	}
	for i := 21; i < 28; i++ {
		if h[i] != 0 {
			return 0, 0, ErrCorrupt
		}
	}
	if compat.CRC32IEEE(h[:28]) != compat.Uint32LE(h[28:32]) {
		return 0, 0, ErrCorrupt
	}
	return blockSize, level, nil
}

type footer struct {
	indexOffset   uint64
	indexLength   uint64
	payloadLength uint64
	totalData     uint64
	entryCount    uint32
	indexCRC      uint32
}

func encodeFooter(f footer) [FooterSize]byte {
	var b [FooterSize]byte
	copy(b[0:8], TrailerMagic)
	compat.PutUint16LE(b[8:10], FormatVersion)
	compat.PutUint64LE(b[12:20], f.indexOffset)
	compat.PutUint64LE(b[20:28], f.indexLength)
	compat.PutUint64LE(b[28:36], f.payloadLength)
	compat.PutUint64LE(b[36:44], f.totalData)
	compat.PutUint32LE(b[44:48], f.entryCount)
	compat.PutUint32LE(b[48:52], f.indexCRC)
	compat.PutUint32LE(b[52:56], compat.CRC32IEEE(b[:52]))
	return b
}

func parseFooter(b []byte) (footer, error) {
	var f footer
	if len(b) != FooterSize || string(b[0:8]) != TrailerMagic || compat.Uint16LE(b[8:10]) != FormatVersion {
		return f, ErrCorrupt
	}
	if compat.Uint16LE(b[10:12]) != 0 || compat.CRC32IEEE(b[:52]) != compat.Uint32LE(b[52:56]) {
		return f, ErrCorrupt
	}
	f.indexOffset = compat.Uint64LE(b[12:20])
	f.indexLength = compat.Uint64LE(b[20:28])
	f.payloadLength = compat.Uint64LE(b[28:36])
	f.totalData = compat.Uint64LE(b[36:44])
	f.entryCount = compat.Uint32LE(b[44:48])
	f.indexCRC = compat.Uint32LE(b[48:52])
	return f, nil
}
