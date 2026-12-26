//go:build amd64 && !purego

package checksum

// sha256HasSHANI reports whether the CPU supports the SHA extensions used by
// sha256BlocksSHANI. It is evaluated once during package initialization.
var sha256HasSHANI = sha256DetectSHANI()

// sha256DetectSHANI is implemented in sha256_amd64.s and checks CPUID for
// SSSE3, SSE4.1 and SHA.
//
//go:noescape
func sha256DetectSHANI() bool

// sha256BlocksSHANI compresses len(p)/64 blocks into h using SHA-NI. It is
// implemented in sha256_amd64.s.
//
//go:noescape
func sha256BlocksSHANI(h *[8]uint32, p []byte)
