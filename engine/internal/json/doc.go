// Package json implements a self-contained JSON parser and encoder for the
// engine. Implementation files import nothing from the standard library.
//
// The data model is a plain tagged union (Value) with insertion-ordered object
// members ([]Member), so it can be used by archive, AV, configuration and
// report code without reflection or interface{}.
//
// Parsing is strict RFC 8259:
//   - only space, tab, CR and LF are whitespace (a UTF-8 BOM is rejected);
//   - strings must be valid UTF-8, reject raw control characters, and only
//     accept the RFC escapes; \uXXXX surrogate pairs are decoded and lone
//     surrogates are rejected;
//   - numbers must match the RFC grammar exactly and their literal text is
//     preserved in Value.Num;
//   - trailing non-whitespace data is rejected;
//   - nesting is limited to MaxDepth and input to MaxInputSize bytes.
//
// Encoding produces compact JSON with raw UTF-8 for non-ASCII text (no
// \uXXXX escaping of non-ASCII, and no HTML escaping of '<', '>', '&').
// Control characters, quote and backslash are escaped; each invalid UTF-8 byte
// in a Go string is replaced by U+FFFD (raw UTF-8), matching encoding/json's
// replacement character behavior. Float values are formatted with the shortest
// decimal representation that round-trips, using encoding/json's plain versus
// scientific notation thresholds (|x| < 1e-6 or >= 1e21 uses scientific).
//
// Note on names: Go does not allow a constant and a function with the same
// package-level name, so the Kind constants use the names Null, Bool, Number,
// String, Array and Object, and the colliding constructors are named
// StringValue and BoolValue.
package json
