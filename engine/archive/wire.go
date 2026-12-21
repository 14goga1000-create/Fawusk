package archive

import (
	"encoding/binary"
	"hash/crc32"

	"engine"
)

func encodeHeader(blockSize uint32, level engine.Level) [HeaderSize]byte {
	var h [HeaderSize]byte
	copy(h[0:8], FormatName)
	binary.LittleEndian.PutUint16(h[8:10], FormatVersion)
	binary.LittleEndian.PutUint32(h[12:16], HeaderSize)
	binary.LittleEndian.PutUint32(h[16:20], blockSize)
	h[20] = byte(level)
	binary.LittleEndian.PutUint32(h[28:32], crc32.ChecksumIEEE(h[:28]))
	return h
}

func parseHeader(h []byte) (uint32, engine.Level, error) {
	if len(h) != HeaderSize || string(h[0:8]) != FormatName || binary.LittleEndian.Uint16(h[8:10]) != FormatVersion {
		return 0, 0, ErrCorrupt
	}
	if binary.LittleEndian.Uint16(h[10:12]) != 0 || binary.LittleEndian.Uint32(h[12:16]) != HeaderSize {
		return 0, 0, ErrCorrupt
	}
	blockSize := binary.LittleEndian.Uint32(h[16:20])
	level := engine.Level(h[20])
	if blockSize == 0 || blockSize > 16<<20 || level > engine.LevelBest {
		return 0, 0, ErrCorrupt
	}
	for i := 21; i < 28; i++ {
		if h[i] != 0 {
			return 0, 0, ErrCorrupt
		}
	}
	if crc32.ChecksumIEEE(h[:28]) != binary.LittleEndian.Uint32(h[28:32]) {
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
	binary.LittleEndian.PutUint16(b[8:10], FormatVersion)
	binary.LittleEndian.PutUint64(b[12:20], f.indexOffset)
	binary.LittleEndian.PutUint64(b[20:28], f.indexLength)
	binary.LittleEndian.PutUint64(b[28:36], f.payloadLength)
	binary.LittleEndian.PutUint64(b[36:44], f.totalData)
	binary.LittleEndian.PutUint32(b[44:48], f.entryCount)
	binary.LittleEndian.PutUint32(b[48:52], f.indexCRC)
	binary.LittleEndian.PutUint32(b[52:56], crc32.ChecksumIEEE(b[:52]))
	return b
}

func parseFooter(b []byte) (footer, error) {
	var f footer
	if len(b) != FooterSize || string(b[0:8]) != TrailerMagic || binary.LittleEndian.Uint16(b[8:10]) != FormatVersion {
		return f, ErrCorrupt
	}
	if binary.LittleEndian.Uint16(b[10:12]) != 0 || crc32.ChecksumIEEE(b[:52]) != binary.LittleEndian.Uint32(b[52:56]) {
		return f, ErrCorrupt
	}
	f.indexOffset = binary.LittleEndian.Uint64(b[12:20])
	f.indexLength = binary.LittleEndian.Uint64(b[20:28])
	f.payloadLength = binary.LittleEndian.Uint64(b[28:36])
	f.totalData = binary.LittleEndian.Uint64(b[36:44])
	f.entryCount = binary.LittleEndian.Uint32(b[44:48])
	f.indexCRC = binary.LittleEndian.Uint32(b[48:52])
	return f, nil
}
