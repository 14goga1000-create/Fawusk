package faw4

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sort"
	"sync"
	"time"
)

const (
	faw4RecoverySlice    = 64 << 10
	faw4RecoveryMaxData  = 128
	faw4RecoveryHdrSize  = 64
	faw4RecoveryMetaMax  = 16 << 20
	faw4RecoveryMagicStr = "FAW4REC1"
)

var errFAW4NoRecovery = errors.New("В архиве FAW 4 нет записи восстановления")

// ---- GF(256) arithmetic, primitive polynomial 0x11d ----

var (
	faw4GFExp [512]byte
	faw4GFLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		faw4GFExp[i] = byte(x)
		faw4GFLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		faw4GFExp[i] = faw4GFExp[i-255]
	}
}

func faw4GFMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return faw4GFExp[int(faw4GFLog[a])+int(faw4GFLog[b])]
}

func faw4GFInv(a byte) byte {
	if a == 0 {
		return 0
	}
	return faw4GFExp[255-int(faw4GFLog[a])]
}

// faw4Cauchy is the Cauchy parity matrix coefficient for parity row j and
// data column i. All x_j = j and y_i = m+i are distinct while k+m <= 256,
// so every square submatrix of [I; C] is invertible.
func faw4Cauchy(k, m, j, i int) byte {
	return faw4GFInv(byte(j) ^ byte(m+i))
}

func faw4RSEncodeStripe(data [][]byte, k, m, sliceSize int) [][]byte {
	parity := make([][]byte, m)
	for j := range parity {
		parity[j] = make([]byte, sliceSize)
	}
	var tbl [256]byte
	for i := 0; i < k; i++ {
		di := data[i]
		for j := 0; j < m; j++ {
			c := faw4Cauchy(k, m, j, i)
			if c == 0 {
				continue
			}
			for b := 0; b < 256; b++ {
				tbl[b] = faw4GFMul(c, byte(b))
			}
			pj := parity[j]
			for x := 0; x < sliceSize; x++ {
				pj[x] ^= tbl[di[x]]
			}
		}
	}
	return parity
}

func faw4GFInvert(a [][]byte) ([][]byte, bool) {
	n := len(a)
	if n == 0 {
		return nil, false
	}
	aug := make([][]byte, n)
	for i := 0; i < n; i++ {
		row := make([]byte, 2*n)
		copy(row[:n], a[i])
		row[n+i] = 1
		aug[i] = row
	}
	for col := 0; col < n; col++ {
		pivot := -1
		for r := col; r < n; r++ {
			if aug[r][col] != 0 {
				pivot = r
				break
			}
		}
		if pivot < 0 {
			return nil, false
		}
		if pivot != col {
			aug[pivot], aug[col] = aug[col], aug[pivot]
		}
		if v := aug[col][col]; v != 1 {
			inv := faw4GFInv(v)
			row := aug[col]
			for c := col; c < 2*n; c++ {
				row[c] = faw4GFMul(row[c], inv)
			}
		}
		for r := 0; r < n; r++ {
			if r == col {
				continue
			}
			f := aug[r][col]
			if f == 0 {
				continue
			}
			rowR, rowC := aug[r], aug[col]
			for c := col; c < 2*n; c++ {
				rowR[c] ^= faw4GFMul(f, rowC[c])
			}
		}
	}
	inv := make([][]byte, n)
	for i := range inv {
		inv[i] = make([]byte, n)
		copy(inv[i], aug[i][n:])
	}
	return inv, true
}

// faw4RSReconstruct repairs data/parity slices in place. badD and badP list
// the erased slice indexes (their current contents are ignored).
func faw4RSReconstruct(k, m, sliceSize int, data, parity [][]byte, badD, badP []int) error {
	if k < 1 || m < 1 || k+m > 256 || sliceSize < 0 || len(data) != k || len(parity) != m {
		return errors.New("недопустимые параметры восстановления")
	}
	for _, d := range data {
		if len(d) < sliceSize {
			return errors.New("недопустимый размер фрагмента данных")
		}
	}
	for _, p := range parity {
		if len(p) < sliceSize {
			return errors.New("недопустимый размер фрагмента чётности")
		}
	}
	badDSet := make(map[int]bool, len(badD))
	for _, i := range badD {
		if i < 0 || i >= k || badDSet[i] {
			return errors.New("недопустимый индекс утраченного фрагмента")
		}
		badDSet[i] = true
	}
	badPSet := make(map[int]bool, len(badP))
	for _, j := range badP {
		if j < 0 || j >= m || badPSet[j] {
			return errors.New("недопустимый индекс утраченного фрагмента")
		}
		badPSet[j] = true
	}
	if len(badD)+len(badP) > m {
		return errors.New("слишком много утраченных фрагментов")
	}
	if len(badD) == 0 {
		if len(badP) > 0 {
			full := faw4RSEncodeStripe(data, k, m, sliceSize)
			for _, j := range badP {
				copy(parity[j], full[j])
			}
		}
		return nil
	}
	type eq struct {
		isData bool
		idx    int
	}
	eqs := make([]eq, 0, k)
	for i := 0; i < k; i++ {
		if !badDSet[i] {
			eqs = append(eqs, eq{true, i})
		}
	}
	availParity := 0
	for j := 0; j < m && availParity < len(badD); j++ {
		if !badPSet[j] {
			eqs = append(eqs, eq{false, j})
			availParity++
		}
	}
	if len(eqs) != k || availParity < len(badD) {
		return errors.New("недостаточно целых фрагментов")
	}
	rows := make([][]byte, k)
	R := make([][]byte, k)
	for r, q := range eqs {
		row := make([]byte, k)
		if q.isData {
			row[q.idx] = 1
			R[r] = data[q.idx]
		} else {
			for c := 0; c < k; c++ {
				row[c] = faw4Cauchy(k, m, q.idx, c)
			}
			R[r] = parity[q.idx]
		}
		rows[r] = row
	}
	inv, ok := faw4GFInvert(rows)
	if !ok {
		return errors.New("вырожденная система уравнений")
	}
	var tbl [256]byte
	for _, i := range badD {
		out := data[i]
		for x := range out {
			out[x] = 0
		}
		for r := 0; r < k; r++ {
			c := inv[i][r]
			if c == 0 {
				continue
			}
			for b := 0; b < 256; b++ {
				tbl[b] = faw4GFMul(c, byte(b))
			}
			src := R[r]
			for x := 0; x < sliceSize; x++ {
				out[x] ^= tbl[src[x]]
			}
		}
	}
	if len(badP) > 0 {
		full := faw4RSEncodeStripe(data, k, m, sliceSize)
		for _, j := range badP {
			copy(parity[j], full[j])
		}
	}
	return nil
}

// faw4WriteRecovery computes and writes the recovery record for the current
// archive bytes [0, protectedLen) into f. Stripes are encoded in parallel on
// a bounded number of workers; the output bytes are identical to sequential
// encoding. It returns the record size.
func faw4WriteRecovery(ctx context.Context, f *os.File, protectedLen int64, percent int, workers int) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if protectedLen <= 0 {
		return 0, errors.New("Недопустимая длина защищаемых данных FAW 4")
	}
	if percent < 1 || percent > 5 {
		return 0, errors.New("Запись восстановления FAW 4 должна быть от 1 до 5 %")
	}
	sliceSize := int64(faw4RecoverySlice)
	totalSlices := (protectedLen + sliceSize - 1) / sliceSize
	stripeCount := int((totalSlices + faw4RecoveryMaxData - 1) / faw4RecoveryMaxData)
	if stripeCount <= 0 {
		return 0, errors.New("Недопустимая длина защищаемых данных FAW 4")
	}
	type stripePlan struct {
		k, m               int
		sliceStart         int64
		parityIndex        int
		metaOffset, metaSz int
	}
	plans := make([]stripePlan, stripeCount)
	var metadataLen, paritySlices uint64
	maxK := 0
	left := totalSlices
	sliceStart := int64(0)
	parityIndex := 0
	metaOffset := 0
	for s := 0; s < stripeCount; s++ {
		k := int(min(int64(faw4RecoveryMaxData), left))
		m := (percent*k + 99) / 100
		if m < 1 {
			m = 1
		}
		if k+m > 256 {
			return 0, errors.New("Недопустимые параметры восстановления FAW 4")
		}
		metaSz := 8 + 4*(k+m)
		plans[s] = stripePlan{k: k, m: m, sliceStart: sliceStart, parityIndex: parityIndex, metaOffset: metaOffset, metaSz: metaSz}
		if k > maxK {
			maxK = k
		}
		metadataLen += uint64(metaSz)
		paritySlices += uint64(m)
		left -= int64(k)
		sliceStart += int64(k) * sliceSize
		parityIndex += m
		metaOffset += metaSz
		if metadataLen > faw4RecoveryMetaMax {
			return 0, errors.New("Слишком большая запись восстановления FAW 4")
		}
	}
	parityBytes := paritySlices * uint64(sliceSize)
	parityStart := uint64(protectedLen) + uint64(faw4RecoveryHdrSize) + metadataLen
	if workers < 1 {
		workers = 1
	}
	if workers > stripeCount {
		workers = stripeCount
	}
	// Each worker holds at most k slice buffers (≤ 8 MiB); allow 8 workers on
	// normal memory settings (~64 MiB recovery scratch), 4 on low memory.
	maxRecoveryWorkers := 4
	if currentSettings().MemoryMiB >= 512 {
		maxRecoveryWorkers = 8
	}
	if workers > maxRecoveryWorkers {
		workers = maxRecoveryWorkers
	}
	type stripeResult struct {
		meta []byte
		err  error
	}
	results := make([]stripeResult, stripeCount)
	jobs := make(chan int, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dataBuf := make([]byte, maxK*int(sliceSize))
			for idx := range jobs {
				if e := ctx.Err(); e != nil {
					results[idx].err = e
					continue
				}
				pl := plans[idx]
				k, m := pl.k, pl.m
				data := make([][]byte, k)
				bad := false
				for i := 0; i < k; i++ {
					off := pl.sliceStart + int64(i)*sliceSize
					actual := sliceSize
					if off+actual > protectedLen {
						actual = protectedLen - off
					}
					buf := dataBuf[i*int(sliceSize) : (i+1)*int(sliceSize)]
					if actual > 0 {
						if e := faw4ReadFullAt(f, buf[:actual], off); e != nil {
							results[idx].err = e
							bad = true
							break
						}
					}
					if actual < sliceSize {
						clear(buf[actual:])
					}
					data[i] = buf
				}
				if bad {
					continue
				}
				meta := make([]byte, 0, pl.metaSz)
				var u4 [4]byte
				appendU32 := func(v uint32) {
					binary.LittleEndian.PutUint32(u4[:], v)
					meta = append(meta, u4[:]...)
				}
				appendU32(uint32(k))
				appendU32(uint32(m))
				for i := 0; i < k; i++ {
					appendU32(crc32.ChecksumIEEE(data[i]))
				}
				parity := faw4RSEncodeStripe(data, k, m, int(sliceSize))
				for j := 0; j < m; j++ {
					appendU32(crc32.ChecksumIEEE(parity[j]))
				}
				for j := 0; j < m; j++ {
					at := int64(parityStart) + int64(pl.parityIndex+j)*sliceSize
					if e := faw4WriteFullAt(f, parity[j], at); e != nil {
						results[idx].err = e
						bad = true
						break
					}
				}
				if bad {
					continue
				}
				results[idx].meta = meta
			}
			clear(dataBuf)
		}()
	}
	for idx := range plans {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()
	meta := make([]byte, 0, int(metadataLen))
	for idx := range results {
		if results[idx].err != nil {
			return 0, results[idx].err
		}
		meta = append(meta, results[idx].meta...)
	}
	if uint64(len(meta)) != metadataLen {
		return 0, errors.New("Запись восстановления FAW 4 повреждена")
	}
	recHeader := make([]byte, faw4RecoveryHdrSize)
	copy(recHeader[0:8], faw4RecoveryMagicStr)
	binary.LittleEndian.PutUint32(recHeader[8:12], uint32(sliceSize))
	binary.LittleEndian.PutUint32(recHeader[12:16], uint32(percent))
	binary.LittleEndian.PutUint32(recHeader[16:20], uint32(stripeCount))
	binary.LittleEndian.PutUint32(recHeader[20:24], uint32(faw4RecoveryMaxData))
	binary.LittleEndian.PutUint64(recHeader[24:32], uint64(protectedLen))
	binary.LittleEndian.PutUint64(recHeader[32:40], metadataLen)
	binary.LittleEndian.PutUint64(recHeader[40:48], parityBytes)
	binary.LittleEndian.PutUint32(recHeader[48:52], crc32.ChecksumIEEE(meta))
	binary.LittleEndian.PutUint32(recHeader[56:60], crc32.ChecksumIEEE(recHeader[:56]))
	if e := faw4WriteFullAt(f, recHeader, protectedLen); e != nil {
		return 0, e
	}
	if e := faw4WriteFullAt(f, meta, protectedLen+int64(faw4RecoveryHdrSize)); e != nil {
		return 0, e
	}
	stored := int64(faw4RecoveryHdrSize) + int64(metadataLen) + int64(parityBytes)
	if e := f.Truncate(protectedLen + stored); e != nil {
		return 0, e
	}
	return stored, nil
}

type faw4RecoveryStripe struct {
	K, M int
	CRCs []uint32
}

type faw4RecoveryInfo struct {
	Percent      int
	SliceSize    int
	ProtectedLen uint64
	ParityOffset uint64
	Stripes      []faw4RecoveryStripe
}

func parseFAW4Recovery(r io.ReaderAt, recoveryOffset, recoveryStored, totalSize uint64) (*faw4RecoveryInfo, error) {
	bad := errors.New("Повреждена запись восстановления FAW 4")
	if recoveryStored < faw4RecoveryHdrSize || recoveryOffset < faw4HeaderSize {
		return nil, bad
	}
	if totalSize < faw4TrailerSize || recoveryOffset > totalSize-faw4TrailerSize {
		return nil, bad
	}
	if recoveryStored > totalSize-faw4TrailerSize-recoveryOffset {
		return nil, bad
	}
	if recoveryOffset+recoveryStored != totalSize-faw4TrailerSize {
		return nil, bad
	}
	hdr := make([]byte, faw4RecoveryHdrSize)
	if e := faw4ReadFullAt(r, hdr, int64(recoveryOffset)); e != nil {
		return nil, bad
	}
	if string(hdr[:8]) != faw4RecoveryMagicStr {
		return nil, bad
	}
	if binary.LittleEndian.Uint32(hdr[56:60]) != crc32.ChecksumIEEE(hdr[:56]) {
		return nil, bad
	}
	for _, v := range hdr[52:56] {
		if v != 0 {
			return nil, bad
		}
	}
	for _, v := range hdr[60:64] {
		if v != 0 {
			return nil, bad
		}
	}
	sliceSize := int(binary.LittleEndian.Uint32(hdr[8:12]))
	percent := int(binary.LittleEndian.Uint32(hdr[12:16]))
	stripeCount := binary.LittleEndian.Uint32(hdr[16:20])
	maxData := binary.LittleEndian.Uint32(hdr[20:24])
	protectedLen := binary.LittleEndian.Uint64(hdr[24:32])
	metadataLen := binary.LittleEndian.Uint64(hdr[32:40])
	parityBytes := binary.LittleEndian.Uint64(hdr[40:48])
	metadataCRC := binary.LittleEndian.Uint32(hdr[48:52])
	if sliceSize != faw4RecoverySlice || percent < 1 || percent > 5 || stripeCount == 0 || stripeCount > 1<<20 || maxData != faw4RecoveryMaxData {
		return nil, bad
	}
	if protectedLen != recoveryOffset {
		return nil, bad
	}
	if metadataLen == 0 || metadataLen > faw4RecoveryMetaMax || parityBytes == 0 || parityBytes%uint64(sliceSize) != 0 {
		return nil, bad
	}
	if uint64(faw4RecoveryHdrSize)+metadataLen+parityBytes != recoveryStored {
		return nil, bad
	}
	expectedData := (protectedLen + uint64(sliceSize) - 1) / uint64(sliceSize)
	if expectedData == 0 || uint64(stripeCount) < (expectedData+uint64(faw4RecoveryMaxData)-1)/uint64(faw4RecoveryMaxData) || uint64(stripeCount) > expectedData {
		return nil, bad
	}
	if uint64(stripeCount)*16 > metadataLen {
		return nil, bad
	}
	maxParity := parityBytes / uint64(sliceSize)
	meta := make([]byte, int(metadataLen))
	if e := faw4ReadFullAt(r, meta, int64(recoveryOffset)+faw4RecoveryHdrSize); e != nil {
		return nil, bad
	}
	if crc32.ChecksumIEEE(meta) != metadataCRC {
		return nil, bad
	}
	info := &faw4RecoveryInfo{
		Percent:      percent,
		SliceSize:    sliceSize,
		ProtectedLen: protectedLen,
		ParityOffset: recoveryOffset + faw4RecoveryHdrSize + metadataLen,
		Stripes:      make([]faw4RecoveryStripe, 0, int(stripeCount)),
	}
	var dataSlices, paritySlices uint64
	pos := 0
	readU32 := func() (uint32, bool) {
		if pos+4 > len(meta) {
			return 0, false
		}
		v := binary.LittleEndian.Uint32(meta[pos : pos+4])
		pos += 4
		return v, true
	}
	for s := uint32(0); s < stripeCount; s++ {
		k, ok1 := readU32()
		m, ok2 := readU32()
		if !ok1 || !ok2 || k < 1 || k > faw4RecoveryMaxData || m < 1 || k+m > 256 {
			return nil, bad
		}
		if dataSlices+uint64(k) > expectedData || paritySlices+uint64(m) > maxParity {
			return nil, bad
		}
		wantM := uint32((percent*int(k) + 99) / 100)
		if wantM < 1 {
			wantM = 1
		}
		if m != wantM {
			return nil, bad
		}
		crcs := make([]uint32, int(k+m))
		for i := range crcs {
			v, ok := readU32()
			if !ok {
				return nil, bad
			}
			crcs[i] = v
		}
		info.Stripes = append(info.Stripes, faw4RecoveryStripe{K: int(k), M: int(m), CRCs: crcs})
		dataSlices += uint64(k)
		paritySlices += uint64(m)
	}
	if pos != len(meta) || dataSlices != expectedData || paritySlices*uint64(sliceSize) != parityBytes {
		return nil, bad
	}
	return info, nil
}

// ---- in-place patch access (single file or joined volumes) ----

type faw4Patcher interface {
	io.ReaderAt
	WriteAt([]byte, int64) (int, error)
	Size() int64
	Close() error
}

type faw4SinglePatcher struct {
	f    *os.File
	size int64
}

func (p *faw4SinglePatcher) ReadAt(b []byte, off int64) (int, error)  { return p.f.ReadAt(b, off) }
func (p *faw4SinglePatcher) WriteAt(b []byte, off int64) (int, error) { return p.f.WriteAt(b, off) }
func (p *faw4SinglePatcher) Size() int64                              { return p.size }
func (p *faw4SinglePatcher) Close() error                             { return p.f.Close() }

type faw4MultiPatcher struct {
	files  []*os.File
	starts []int64
	sizes  []int64
	total  int64
}

func (p *faw4MultiPatcher) Size() int64 { return p.total }
func (p *faw4MultiPatcher) Close() error {
	var first error
	for _, f := range p.files {
		if e := f.Close(); e != nil && first == nil {
			first = e
		}
	}
	return first
}

func (p *faw4MultiPatcher) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("отрицательное смещение")
	}
	read := 0
	for len(b) > 0 {
		if off >= p.total {
			return read, io.EOF
		}
		i := sort.Search(len(p.starts), func(j int) bool { return p.starts[j]+p.sizes[j] > off })
		if i >= len(p.starts) {
			return read, io.EOF
		}
		local := off - p.starts[i]
		n := int64(len(b))
		if avail := p.sizes[i] - local; n > avail {
			n = avail
		}
		if n <= 0 {
			return read, io.EOF
		}
		k, e := p.files[i].ReadAt(b[:n], local)
		read += k
		off += int64(k)
		b = b[k:]
		if e != nil {
			if e == io.EOF && int64(k) == n {
				continue
			}
			if e == io.EOF {
				return read, io.EOF
			}
			return read, e
		}
		if int64(k) < n {
			return read, io.EOF
		}
	}
	return read, nil
}

func (p *faw4MultiPatcher) WriteAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("отрицательное смещение")
	}
	written := 0
	for len(b) > 0 {
		if off >= p.total {
			return written, io.ErrShortWrite
		}
		i := sort.Search(len(p.starts), func(j int) bool { return p.starts[j]+p.sizes[j] > off })
		if i >= len(p.starts) {
			return written, io.ErrShortWrite
		}
		local := off - p.starts[i]
		n := int64(len(b))
		if avail := p.sizes[i] - local; n > avail {
			n = avail
		}
		if n <= 0 {
			return written, io.ErrShortWrite
		}
		k, e := p.files[i].WriteAt(b[:n], local)
		written += k
		off += int64(k)
		b = b[k:]
		if e != nil {
			return written, e
		}
		if int64(k) < n {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}

func openFAW4Patcher(path string) (faw4Patcher, error) {
	paths := faw4InputFiles(path)
	if len(paths) == 0 {
		return nil, os.ErrNotExist
	}
	if len(paths) > faw4MaxVolumes {
		return nil, errors.New("Слишком много томов FAW 4")
	}
	if len(paths) == 1 {
		f, st, e := faw4OpenRegular(paths[0], os.O_RDWR)
		if e != nil {
			return nil, e
		}
		if st.Size() < 0 {
			f.Close()
			return nil, errors.New("Неподдерживаемый файл FAW 4")
		}
		return &faw4SinglePatcher{f: f, size: st.Size()}, nil
	}
	mp := &faw4MultiPatcher{}
	var total int64
	for _, p := range paths {
		f, st, e := faw4OpenRegular(p, os.O_RDWR)
		if e != nil {
			mp.Close()
			return nil, e
		}
		if st.Size() < 0 || total > int64(maxTotal)+(1<<30)-st.Size() {
			f.Close()
			mp.Close()
			return nil, errors.New("Слишком большой файл FAW 4")
		}
		mp.files = append(mp.files, f)
		mp.starts = append(mp.starts, total)
		mp.sizes = append(mp.sizes, st.Size())
		total += st.Size()
	}
	mp.total = total
	return mp, nil
}

// faw4RepairPass verifies every stripe and reconstructs damaged slices. With
// write=false nothing is written and the returned count is the number of
// slices that would be repaired; every reconstructed slice is CRC-verified
// against the stored recovery metadata. With write=true verified repairs are
// written to the archive or its volumes.
func faw4RepairPass(ctx context.Context, p faw4Patcher, info *faw4RecoveryInfo, write bool) (int, error) {
	bad := errors.New("Повреждена запись восстановления FAW 4")
	if p == nil || info == nil || info.SliceSize != faw4RecoverySlice || info.ProtectedLen == 0 || info.ParityOffset < info.ProtectedLen {
		return 0, bad
	}
	sliceSize := info.SliceSize
	fileSize := p.Size()
	if fileSize < 0 || info.ProtectedLen > uint64(fileSize) || info.ParityOffset > uint64(fileSize) {
		return 0, bad
	}
	// Validate the complete recovery layout before allocating stripe buffers or
	// writing anything. Parsed archives already satisfy these invariants, but
	// repair is also an internal API and must reject malformed direct inputs.
	expectedData := (info.ProtectedLen + uint64(sliceSize) - 1) / uint64(sliceSize)
	var dataSlices, paritySlices uint64
	for _, st := range info.Stripes {
		if st.K < 1 || st.K > faw4RecoveryMaxData || st.M < 1 || st.K+st.M > 256 || len(st.CRCs) != st.K+st.M {
			return 0, bad
		}
		if dataSlices > ^uint64(0)-uint64(st.K) || paritySlices > ^uint64(0)-uint64(st.M) {
			return 0, bad
		}
		dataSlices += uint64(st.K)
		paritySlices += uint64(st.M)
	}
	if dataSlices != expectedData || paritySlices > (^uint64(0)-info.ParityOffset)/uint64(sliceSize) {
		return 0, bad
	}
	if parityEnd := info.ParityOffset + paritySlices*uint64(sliceSize); parityEnd > uint64(fileSize) {
		return 0, bad
	}
	fixed := 0
	sliceCursor := uint64(0)
	parityCursor := uint64(0)
	for si, st := range info.Stripes {
		if e := check(ctx); e != nil {
			return 0, e
		}
		k, m := st.K, st.M
		if k < 1 || k > faw4RecoveryMaxData || m < 1 || k+m > 256 || len(st.CRCs) != k+m {
			return 0, bad
		}
		data := make([][]byte, k)
		for i := 0; i < k; i++ {
			buf := make([]byte, sliceSize)
			off := int64((sliceCursor + uint64(i)) * uint64(sliceSize))
			if off < 0 || uint64(off) >= info.ProtectedLen {
				return 0, bad
			}
			actual := int64(sliceSize)
			if uint64(off)+uint64(actual) > info.ProtectedLen {
				actual = int64(info.ProtectedLen - uint64(off))
			}
			if actual > 0 {
				if e := faw4ReadFullAt(p, buf[:actual], off); e != nil {
					return 0, e
				}
			}
			data[i] = buf
		}
		parity := make([][]byte, m)
		for j := 0; j < m; j++ {
			buf := make([]byte, sliceSize)
			off := int64(info.ParityOffset + (parityCursor+uint64(j))*uint64(sliceSize))
			if e := faw4ReadFullAt(p, buf, off); e != nil {
				return 0, e
			}
			parity[j] = buf
		}
		var badD, badP []int
		for i := 0; i < k; i++ {
			if crc32.ChecksumIEEE(data[i]) != st.CRCs[i] {
				badD = append(badD, i)
			}
		}
		for j := 0; j < m; j++ {
			if crc32.ChecksumIEEE(parity[j]) != st.CRCs[k+j] {
				badP = append(badP, j)
			}
		}
		if len(badD) == 0 && len(badP) == 0 {
			sliceCursor += uint64(k)
			parityCursor += uint64(m)
			continue
		}
		if len(badD)+len(badP) > m {
			return 0, fmt.Errorf("Слишком много повреждённых фрагментов в полосе %d", si+1)
		}
		if e := faw4RSReconstruct(k, m, sliceSize, data, parity, badD, badP); e != nil {
			return 0, fmt.Errorf("Не удалось восстановить полосу %d: %w", si+1, e)
		}
		for _, i := range badD {
			if crc32.ChecksumIEEE(data[i]) != st.CRCs[i] {
				return 0, fmt.Errorf("Восстановленный фрагмент данных не совпадает с CRC в полосе %d", si+1)
			}
		}
		for _, j := range badP {
			if crc32.ChecksumIEEE(parity[j]) != st.CRCs[k+j] {
				return 0, fmt.Errorf("Восстановленный фрагмент чётности не совпадает с CRC в полосе %d", si+1)
			}
		}
		if write {
			for _, i := range badD {
				off := int64((sliceCursor + uint64(i)) * uint64(sliceSize))
				actual := int64(sliceSize)
				if uint64(off)+uint64(actual) > info.ProtectedLen {
					actual = int64(info.ProtectedLen - uint64(off))
				}
				if actual > 0 {
					if e := faw4WriteFullAt(p, data[i][:actual], off); e != nil {
						return fixed, e
					}
				}
				fixed++
			}
			for _, j := range badP {
				off := int64(info.ParityOffset + (parityCursor+uint64(j))*uint64(sliceSize))
				if e := faw4WriteFullAt(p, parity[j], off); e != nil {
					return fixed, e
				}
				fixed++
			}
		} else {
			fixed += len(badD) + len(badP)
		}
		sliceCursor += uint64(k)
		parityCursor += uint64(m)
	}
	return fixed, nil
}

// faw4RepairArchive repairs corrupted bytes in place. It returns the number
// of repaired data/parity slices; 0 with nil error means the archive was
// already intact. A verification pass reconstructs and CRC-checks every
// damaged stripe before anything is written, so invalid recovery metadata or
// damage beyond the redundancy never modifies the archive.
// faw4RepairMu serializes in-process repairs of the same or different
// archives: repair mutates the archive in place, and concurrent auto-repairs
// of one damaged archive must not read half-written slices. A second waiter
// then sees an intact archive (fixed == 0) and the readers reopen it.
// Serializes in-process repairs and cross-process repair via an advisory
// lock on a sidecar lock file next to the archive/volume set. The lock is
// released by the OS if the process dies (the sidecar file may remain and is
// reused by the next repair). A busy lock times out with errFAW4RepairBusy.
var faw4RepairMu sync.Mutex

const faw4RepairLockTimeout = 2 * time.Second

var errFAW4RepairBusy = errors.New("Архив уже восстанавливается другим процессом")

func faw4RepairLockPath(path string) string {
	paths := faw4InputFiles(path)
	if len(paths) == 0 {
		return path + ".fawusk-repair.lock"
	}
	first := paths[0]
	if base, idx, ok := faw4VolumeSuffix(first); ok && idx == 1 {
		return base + ".fawusk-repair.lock"
	}
	return first + ".fawusk-repair.lock"
}

func faw4RepairArchive(ctx context.Context, path string) (int, error) {
	faw4RepairMu.Lock()
	defer faw4RepairMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	p, e := openFAW4Patcher(path)
	if e != nil {
		return 0, e
	}
	defer p.Close()
	unlock, e := faw4AcquireFileLock(faw4RepairLockPath(path), faw4RepairLockTimeout)
	if e != nil {
		return 0, e
	}
	defer unlock()
	size := p.Size()
	if size < faw4HeaderSize+faw4TrailerSize {
		return 0, errors.New("Повреждён архив FAW 4")
	}
	trRaw := make([]byte, faw4TrailerSize)
	if e := faw4ReadFullAt(p, trRaw, size-faw4TrailerSize); e != nil {
		return 0, errors.New("Повреждён конец архива FAW 4")
	}
	var tr faw4Trailer
	if e := tr.parse(trRaw); e != nil {
		return 0, e
	}
	trailerOff := uint64(size - faw4TrailerSize)
	if tr.RecoveryStored == 0 || tr.RecoveryOffset == 0 {
		return 0, errFAW4NoRecovery
	}
	if tr.RecoveryOffset > trailerOff || tr.RecoveryStored > trailerOff-tr.RecoveryOffset || tr.RecoveryOffset+tr.RecoveryStored != trailerOff {
		return 0, errors.New("Повреждена запись восстановления FAW 4")
	}
	info, e := parseFAW4Recovery(p, tr.RecoveryOffset, tr.RecoveryStored, uint64(size))
	if e != nil {
		return 0, e
	}
	planned, e := faw4RepairPass(ctx, p, info, false)
	if e != nil {
		return 0, e
	}
	if planned == 0 {
		return 0, nil
	}
	written, e := faw4RepairPass(ctx, p, info, true)
	if e != nil {
		return written, e
	}
	if written != planned {
		return written, errors.New("Архив изменился во время восстановления FAW 4")
	}
	return written, nil
}

// faw4Repair explicitly repairs a FAW 4 archive (or volume set) in place using
// its recovery record. It returns an error when the archive has no recovery
// record or damage is beyond the redundancy.
func faw4Repair(path string) error {
	_, e := faw4RepairArchive(context.Background(), path)
	return e
}
