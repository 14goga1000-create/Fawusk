package faw5

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"testing"
	"time"
)

func buildZstdBombFrame(blocks int) []byte {
	out := []byte{0x28, 0xb5, 0x2f, 0xfd}
	out = append(out, 0x00, 7<<3)
	const blockSize = 128 << 10
	for i := 0; i < blocks; i++ {
		var last uint32
		if i == blocks-1 {
			last = 1
		}
		v := last | (1 << 1) | (blockSize << 3)
		out = append(out, byte(v), byte(v>>8), byte(v>>16), 0)
	}
	return out
}

func buildZstdBombArchive(t *testing.T, frame []byte, rawLen uint32) []byte {
	t.Helper()
	h := header{
		codec:       CodecZstd,
		level:       LevelBalanced,
		chunkMin:    DefaultChunkMin,
		chunkAvg:    DefaultChunkAvg,
		chunkMax:    DefaultChunkMax,
		fileCount:   1,
		chunkCount:  1,
		rawBytes:    uint64(rawLen),
		uniqueBytes: uint64(rawLen),
		storedBytes: uint64(len(frame)),
		indexOffset: uint64(HeaderSize + len(frame)),
	}
	rec := manifestRec{
		name:       "bomb.bin",
		mode:       0644,
		mtimeSec:   1700000000,
		size:       uint64(rawLen),
		firstChunk: 0,
		chunkCount: 1,
	}
	cm := chunkMeta{
		offset:    0,
		storedLen: uint32(len(frame)),
		rawLen:    rawLen,
		codec:     chunkZstd,
	}
	meta := encodeManifest([]manifestRec{rec})
	meta = append(meta, encodeRefs([]uint32{0})...)
	meta = append(meta, encodeChunks([]chunkMeta{cm})...)
	hdr := make([]byte, HeaderSize)
	putHeader(hdr, h)
	trailer := sha256.Sum256(append(append([]byte(nil), hdr...), meta...))
	blob := make([]byte, 0, HeaderSize+len(frame)+len(meta)+TrailerSize)
	blob = append(blob, hdr...)
	blob = append(blob, frame...)
	blob = append(blob, meta...)
	blob = append(blob, trailer[:TrailerSize]...)
	return blob
}

func TestZstdChunkDecompressionBombRejected(t *testing.T) {
	const rawLen = 1 << 20
	frame := buildZstdBombFrame(1024) // 1024 * 128 KiB = 128 MiB of zeros
	start := time.Now()
	if _, err := decodeChunkData(chunkZstd, rawLen, frame); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("decodeChunkData err=%v, want ErrCorrupt", err)
	}
	blob := buildZstdBombArchive(t, frame, rawLen)
	a, err := OpenReaderAt(bytes.NewReader(blob), int64(len(blob)), OpenOptions{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := a.Verify(); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Verify err=%v, want ErrCorrupt", err)
	}
	rc, err := a.Open("bomb.bin")
	if err == nil {
		_, err = io.ReadAll(rc)
		rc.Close()
	}
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("read bomb entry err=%v, want ErrCorrupt", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("bomb archive rejection took too long: %v", d)
	}
}

func buildIndexOnlyArchive(t *testing.T, n int) []byte {
	t.Helper()
	recs := make([]manifestRec, n)
	for i := range recs {
		recs[i] = manifestRec{
			name:     fmt.Sprintf("f%05d.txt", i),
			mode:     0644,
			mtimeSec: 1700000000,
			size:     0,
		}
	}
	h := header{
		codec:       CodecStore,
		level:       LevelFast,
		chunkMin:    DefaultChunkMin,
		chunkAvg:    DefaultChunkAvg,
		chunkMax:    DefaultChunkMax,
		fileCount:   uint32(n),
		indexOffset: HeaderSize,
	}
	hdr := make([]byte, HeaderSize)
	putHeader(hdr, h)
	meta := encodeManifest(recs)
	trailer := sha256.Sum256(append(append([]byte(nil), hdr...), meta...))
	blob := make([]byte, 0, len(hdr)+len(meta)+TrailerSize)
	blob = append(blob, hdr...)
	blob = append(blob, meta...)
	blob = append(blob, trailer[:TrailerSize]...)
	return blob
}

func TestUpdateLargeTreeValidationLinear(t *testing.T) {
	const n = 20000
	blob := buildIndexOnlyArchive(t, n)
	a, err := OpenReaderAt(bytes.NewReader(blob), int64(len(blob)), OpenOptions{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()
	var out bytes.Buffer
	start := time.Now()
	if _, err := a.Update(&out, []Change{{Kind: ChangeDelete, Path: "f00000.txt"}}, UpdateOptions{}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Fatalf("update of %d entries took too long: %v", n, d)
	}
	upd, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{})
	if err != nil {
		t.Fatalf("open updated: %v", err)
	}
	defer upd.Close()
	if st := upd.Stats(); st.Files != n-1 {
		t.Fatalf("updated files=%d, want %d", st.Files, n-1)
	}
	if err := upd.Verify(); err != nil {
		t.Fatalf("verify updated: %v", err)
	}
}

func TestValidateTreeSemantics(t *testing.T) {
	dir := &updEntry{rec: manifestRec{name: "d", isDir: true}}
	child := &updEntry{rec: manifestRec{name: "d/x"}}
	ok := &updBuilder{entries: map[string]*updEntry{"d": dir, "d/x": child}}
	if err := ok.validateTree(); err != nil {
		t.Fatalf("valid tree rejected: %v", err)
	}
	file := &updEntry{rec: manifestRec{name: "f"}}
	below := &updEntry{rec: manifestRec{name: "f/x"}}
	bad := &updBuilder{entries: map[string]*updEntry{"f": file, "f/x": below}}
	if err := bad.validateTree(); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("file with descendant err=%v, want fs.ErrExist", err)
	}
}

func TestCryptoHeaderIterationLimit(t *testing.T) {
	badIters := []uint32{999, maxPBKDF2Iterations + 1, 10_000_000, ^uint32(0)}
	for _, iter := range badIters {
		b := make([]byte, CryptoHeaderSize)
		binary.LittleEndian.PutUint32(b[60:64], iter)
		if _, err := readCryptoHeader(b, []byte("pw")); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("iterations %d: err=%v, want ErrCorrupt", iter, err)
		}
	}
	b := make([]byte, CryptoHeaderSize)
	binary.LittleEndian.PutUint32(b[60:64], 1000)
	if _, err := readCryptoHeader(b, []byte("pw")); !errors.Is(err, ErrPasswordWrong) {
		t.Fatalf("iterations 1000: err=%v, want ErrPasswordWrong", err)
	}
}

func TestRecoveryFooterRejectsHugeParityBlocks(t *testing.T) {
	root, _ := recoveryTree(t)
	raw := packRecovery(t, root, 5, nil)
	blocks := []uint32{maxRecoveryParityBlocks + 1, 400000, maxCount}
	for _, pb := range blocks {
		bad := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint32(bad[len(bad)-recoveryFooterSize+60:], pb)
		if _, err := OpenReaderAt(bytes.NewReader(bad), int64(len(bad)), OpenOptions{}); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("parityBlocks %d: err=%v, want ErrCorrupt", pb, err)
		}
	}
}
