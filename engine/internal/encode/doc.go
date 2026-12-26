// Package encode provides self-contained text and binary encoding primitives:
// base64 (standard and URL-safe, padded and raw), hexadecimal, fixed-width
// integers, unsigned varints, UTF-8 validation/decoding and UTF-16LE
// conversion.
//
// The implementation files are pure Go and intentionally import nothing from
// the standard library. They are designed to back a stdlib-free engine build.
// Decoders never panic on malformed input: they reject it with a *DecodeError
// (or, for Uvarint, the conventional negative/zero byte count) and keep
// allocations bounded by the input size.
package encode
