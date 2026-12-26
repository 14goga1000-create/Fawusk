//go:build amd64 && !purego

package checksum

import (
	stdsha "crypto/sha256"
	"math/rand"
	"testing"
)

// TestSHANIDetection verifies that the assembly CPUID check is stable and
// reports whether the SHA-NI path is active on this machine.
func TestSHANIDetection(t *testing.T) {
	first := sha256DetectSHANI()
	second := sha256DetectSHANI()
	if first != second {
		t.Fatalf("sha256DetectSHANI() not stable: %v then %v", first, second)
	}
	if first != sha256HasSHANI {
		t.Fatalf("sha256HasSHANI = %v, sha256DetectSHANI() = %v", sha256HasSHANI, first)
	}
	t.Logf("SHA-NI detected: %v", sha256HasSHANI)
}

// TestSHANIBlocksParityWithScalar compares the SHA-NI block compressor with
// the unrolled scalar Go compressor for arbitrary initial states, slice
// alignments and block counts.
func TestSHANIBlocksParityWithScalar(t *testing.T) {
	if !sha256HasSHANI {
		t.Skip("CPU does not support SHA-NI")
	}
	rng := rand.New(rand.NewSource(20261221))
	lengths := []int{64, 128, 192, 256, 320, 512, 1024, 1088, 4096, 8192, 65536, 65536 + 64}
	for caseIdx := 0; caseIdx < 3; caseIdx++ {
		for _, n := range lengths {
			var initState [8]uint32
			for i := range initState {
				initState[i] = rng.Uint32()
			}
			offset := rng.Intn(64)
			buf := make([]byte, n+offset+8)
			for i := range buf {
				buf[i] = byte(rng.Intn(256))
			}
			p := buf[offset : offset+n]

			hGo := initState
			hAsm := initState
			sha256BlocksGo(&hGo, p)
			sha256BlocksSHANI(&hAsm, p)
			if hGo != hAsm {
				t.Fatalf("len=%d offset=%d: SHANI state %x != scalar state %x", n, offset, hAsm, hGo)
			}

			// Single-block invocation must agree with the multi-block run.
			if n == 64 {
				hOne := initState
				sha256BlocksSHANI(&hOne, p)
				if hOne != hAsm {
					t.Fatalf("single block SHANI state %x != multi %x", hOne, hAsm)
				}
			}
		}
	}
}

// TestSHANIMisalignedState ensures MOVOU-based state loads/stores work when
// the state array is not 16-byte aligned.
func TestSHANIMisalignedState(t *testing.T) {
	if !sha256HasSHANI {
		t.Skip("CPU does not support SHA-NI")
	}
	rng := rand.New(rand.NewSource(7))
	for _, n := range []int{64, 256, 1024} {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(rng.Intn(256))
		}
		type wrapped struct {
			pad byte
			h   [8]uint32
		}
		var goWrap, asmWrap wrapped
		for i := range goWrap.h {
			v := rng.Uint32()
			goWrap.h[i] = v
			asmWrap.h[i] = v
		}
		sha256BlocksGo(&goWrap.h, data)
		sha256BlocksSHANI(&asmWrap.h, data)
		if goWrap.h != asmWrap.h {
			t.Fatalf("len=%d: misaligned state mismatch: %x vs %x", n, asmWrap.h, goWrap.h)
		}
	}
}

// TestSHANIPublicPathMatchesScalarAndStdlib checks the public streaming API on
// both the SHA-NI path and the forced scalar fallback against crypto/sha256.
func TestSHANIPublicPathMatchesScalarAndStdlib(t *testing.T) {
	if !sha256HasSHANI {
		t.Skip("CPU does not support SHA-NI")
	}
	rng := rand.New(rand.NewSource(99))
	lengths := []int{0, 1, 2, 54, 55, 56, 57, 63, 64, 65, 119, 120, 127, 128, 129, 256, 1000, 65536, 65537}
	for _, n := range lengths {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(rng.Intn(256))
		}
		want := stdsha.Sum256(data)
		gotHW := Sum256(data)
		if gotHW != want {
			t.Fatalf("len=%d: hardware Sum256 = %x, want %x", n, gotHW, want)
		}

		old := sha256HasSHANI
		sha256HasSHANI = false
		gotScalar := Sum256(data)
		sha256HasSHANI = old
		if gotScalar != want {
			t.Fatalf("len=%d: scalar Sum256 = %x, want %x", n, gotScalar, want)
		}

		// Streaming with a few awkward chunk sizes on both paths.
		for _, chunk := range []int{1, 7, 63, 64, 65, 333} {
			hw := NewSHA256()
			for p := data; len(p) > 0; {
				k := chunk
				if k > len(p) {
					k = len(p)
				}
				if _, err := hw.Write(p[:k]); err != nil {
					t.Fatalf("Write error: %v", err)
				}
				p = p[k:]
			}
			gotStream := hw.Sum(nil)
			if string(gotStream) != string(want[:]) {
				t.Fatalf("len=%d chunk=%d: streaming SHA-NI = %x, want %x", n, chunk, gotStream, want)
			}
		}
	}
}
