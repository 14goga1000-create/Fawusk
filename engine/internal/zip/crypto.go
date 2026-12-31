package zip

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"io"

	"engine/v2/internal/deflate"
	"engine/v2/internal/errfmt"
)

func parseAESExtra(extra []byte) (bool, uint8, uint16) {
	for len(extra) >= 4 {
		id := binary.LittleEndian.Uint16(extra[:2])
		sz := int(binary.LittleEndian.Uint16(extra[2:4]))
		if 4+sz > len(extra) {
			return false, 0, 0
		}
		if id == 0x9901 && sz >= 7 {
			body := extra[4 : 4+sz]
			vendor := binary.LittleEndian.Uint16(body[2:4])
			strength := body[4]
			method := binary.LittleEndian.Uint16(body[5:7])
			if vendor == 0x4541 && strength >= 1 && strength <= 3 {
				return true, strength, method
			}
		}
		extra = extra[4+sz:]
	}
	return false, 0, 0
}

var zipCryptoTable [256]uint32

func init() {
	for i := 0; i < 256; i++ {
		c := uint32(i)
		for j := 0; j < 8; j++ {
			if c&1 != 0 {
				c = (c >> 1) ^ 0xedb88320
			} else {
				c >>= 1
			}
		}
		zipCryptoTable[i] = c
	}
}

type zipCryptoState struct{ k0, k1, k2 uint32 }

func newZipCryptoState(password string) zipCryptoState {
	s := zipCryptoState{0x12345678, 0x23456789, 0x34567890}
	for i := 0; i < len(password); i++ {
		s.update(byte(password[i]))
	}
	return s
}

func (s *zipCryptoState) update(b byte) {
	s.k0 = zipCryptoTable[byte(s.k0)^b] ^ (s.k0 >> 8)
	s.k1 = (s.k1+uint32(b))*134775813 + 1
	s.k2 = zipCryptoTable[byte(s.k2)^byte(s.k1>>24)] ^ (s.k2 >> 8)
}

func (s *zipCryptoState) decrypt(b byte) byte {
	t := s.k1 | 2
	p := b ^ byte(((t * (t ^ 1)) >> 8))
	s.update(p)
	return p
}

type zipCryptoReader struct {
	r io.Reader
	s zipCryptoState
}

func (z *zipCryptoReader) Read(p []byte) (int, error) {
	n, err := z.r.Read(p)
	for i := 0; i < n; i++ {
		p[i] = z.s.decrypt(p[i])
	}
	return n, err
}

// IsAES reports whether the entry carries a valid WinZip AES extra field.
func (f *File) IsAES() bool { return f != nil && f.aes }

func (f *File) openEncryptedReader(password string) (io.ReadCloser, error) {
	if password == "" {
		return nil, errfmt.Errorf("%w: %q", ErrEncrypted, f.Name)
	}
	if f.aes {
		return f.openAESReader(password)
	}
	if f.Flags&(flagsStrongEncryption|flagsCentralEncrypted) != 0 {
		return nil, errfmt.Errorf("%w: strong/central encryption for %q", ErrUnsupported, f.Name)
	}
	if f.Method != Store && f.Method != Deflate {
		return nil, errfmt.Errorf("%w: method %d for %q", ErrUnsupported, f.Method, f.Name)
	}
	if f.CompressedSize < 12 {
		return nil, errfmt.Errorf("%w: %q: truncated encryption header", ErrFormat, f.Name)
	}
	dataStart, err := f.dataOffset()
	if err != nil {
		return nil, err
	}
	var hdr [12]byte
	if err := readAtFull(f.zr.r, hdr[:], dataStart); err != nil {
		return nil, wrapFormat(errfmt.Errorf("%q: encryption header: %w", f.Name, err))
	}
	st := newZipCryptoState(password)
	for i := range hdr {
		hdr[i] = st.decrypt(hdr[i])
	}
	check := byte(f.CRC32 >> 24)
	if f.Flags&0x8 != 0 {
		check = byte(f.dosTime >> 8)
	}
	if hdr[11] != check {
		return nil, errfmt.Errorf("%w: %q", ErrPassword, f.Name)
	}
	payload := io.NewSectionReader(f.zr.r, dataStart+12, int64(f.CompressedSize-12))
	src := io.Reader(&zipCryptoReader{r: payload, s: st})
	return f.wrapEntryReader(f.Method, src)
}

func (f *File) wrapEntryReader(method uint16, src io.Reader) (io.ReadCloser, error) {
	var dec io.Closer
	if method == Deflate {
		d := deflate.NewReaderOptions(src, deflate.ReaderOptions{MaxOutput: int64(f.UncompressedSize) + 1})
		src = d
		dec = d
	} else if method != Store {
		return nil, errfmt.Errorf("%w: method %d for %q", ErrUnsupported, method, f.Name)
	}
	return &fileReader{f: f, src: src, dec: dec}, nil
}

func (f *File) openAESReader(password string) (io.ReadCloser, error) {
	if f.aesStrength < 1 || f.aesStrength > 3 {
		return nil, errfmt.Errorf("%w: bad AES strength for %q", ErrFormat, f.Name)
	}
	keyLen := 8 * (int(f.aesStrength) + 1)
	saltLen := keyLen / 2
	if f.CompressedSize < uint64(saltLen+2+10) {
		return nil, errfmt.Errorf("%w: %q: truncated AES payload", ErrFormat, f.Name)
	}
	limit := f.zr.maxCompressed
	if limit == 0 {
		limit = DefaultMaxEntrySize + compressedOverheadSlack
	}
	if f.CompressedSize > limit {
		return nil, errfmt.Errorf("%w: %q declares %d compressed bytes (limit %d)", ErrEntryTooLarge, f.Name, f.CompressedSize, limit)
	}
	if f.CompressedSize > uint64(1<<62) {
		return nil, errfmt.Errorf("%w: %q: compressed size out of range", ErrFormat, f.Name)
	}
	dataStart, err := f.dataOffset()
	if err != nil {
		return nil, err
	}
	var hdr [18]byte
	if err := readAtFull(f.zr.r, hdr[:saltLen+2], dataStart); err != nil {
		return nil, wrapFormat(errfmt.Errorf("%q: AES payload: %w", f.Name, err))
	}
	salt := hdr[:saltLen]
	verifier := hdr[saltLen : saltLen+2]
	dk, err := pbkdf2.Key(sha1.New, password, salt, 1000, 2*keyLen+2)
	if err != nil {
		return nil, err
	}
	encKey := dk[:keyLen]
	macKey := dk[keyLen : 2*keyLen]
	if subtle.ConstantTimeCompare(dk[2*keyLen:], verifier) != 1 {
		return nil, errfmt.Errorf("%w: %q", ErrPassword, f.Name)
	}
	ctLen := f.CompressedSize - uint64(saltLen+2+10)
	ctStart := dataStart + int64(saltLen+2)
	h := hmac.New(sha1.New, macKey)
	ctReader := io.NewSectionReader(f.zr.r, ctStart, int64(ctLen))
	var buf [32 << 10]byte
	for rem := ctLen; rem > 0; {
		want := uint64(len(buf))
		if want > rem {
			want = rem
		}
		n, rerr := ctReader.Read(buf[:want])
		if n > 0 {
			h.Write(buf[:n])
			rem -= uint64(n)
		}
		if rerr != nil {
			if rerr == io.EOF && rem == 0 {
				break
			}
			return nil, wrapFormat(errfmt.Errorf("%q: AES payload: %w", f.Name, rerr))
		}
		if n == 0 {
			return nil, wrapFormat(errfmt.Errorf("%q: AES payload: %w", f.Name, io.ErrNoProgress))
		}
	}
	var mac [10]byte
	if err := readAtFull(f.zr.r, mac[:], dataStart+int64(f.CompressedSize)-10); err != nil {
		return nil, wrapFormat(errfmt.Errorf("%q: AES payload: %w", f.Name, err))
	}
	if subtle.ConstantTimeCompare(h.Sum(nil)[:10], mac[:]) != 1 {
		return nil, errfmt.Errorf("%w: %q: bad HMAC", ErrChecksum, f.Name)
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, err
	}
	plain := &aesCTRReader{r: io.NewSectionReader(f.zr.r, ctStart, int64(ctLen)), block: block}
	plain.counter[0] = 1
	plain.streamPos = len(plain.stream)
	return f.wrapEntryReader(f.aesMethod, plain)
}

type aesCTRReader struct {
	r         io.Reader
	block     cipher.Block
	counter   [16]byte
	stream    [16]byte
	streamPos int
}

func (a *aesCTRReader) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	for i := 0; i < n; i++ {
		if a.streamPos >= len(a.stream) {
			a.block.Encrypt(a.stream[:], a.counter[:])
			for k := 0; k < len(a.counter); k++ {
				a.counter[k]++
				if a.counter[k] != 0 {
					break
				}
			}
			a.streamPos = 0
		}
		p[i] ^= a.stream[a.streamPos]
		a.streamPos++
	}
	return n, err
}
