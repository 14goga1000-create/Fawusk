//go:build !amd64 || purego

package checksum

// sha256HasSHANI is always false on platforms without the amd64 SHA-NI path
// (and when built with the purego tag for scalar-only testing).
const sha256HasSHANI = false

// sha256BlocksSHANI exists only so sha256ProcessBlocks compiles on every
// platform; it is never selected when sha256HasSHANI is false.
func sha256BlocksSHANI(h *[8]uint32, p []byte) {
	sha256BlocksGo(h, p)
}
