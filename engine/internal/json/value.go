package json

// Kind identifies the JSON type stored in a Value.
type Kind uint8

const (
	// Null is the JSON null value.
	Null Kind = iota
	// Bool is a JSON boolean (true or false).
	Bool
	// Number is a JSON number; Value.Num holds its exact literal text.
	Number
	// String is a JSON string; Value.Str holds the decoded UTF-8 text.
	String
	// Array is a JSON array; Value.Arr holds the elements in order.
	Array
	// Object is a JSON object; Value.Obj holds members in insertion order.
	Object
)

// String returns the lower-case JSON type name of k, or "invalid" for an
// unknown Kind.
func (k Kind) String() string {
	switch k {
	case Null:
		return "null"
	case Bool:
		return "bool"
	case Number:
		return "number"
	case String:
		return "string"
	case Array:
		return "array"
	case Object:
		return "object"
	default:
		return "invalid"
	}
}

// Value is a JSON value represented as a tagged union.
//
// Only the field selected by Kind is meaningful:
//
//	Null:   (no fields)
//	Bool:   Bool
//	Number: Num (exact RFC 8259 number literal, e.g. "-12.50e+3")
//	String: Str (decoded UTF-8 text)
//	Array:  Arr (elements in order)
//	Object: Obj (members in insertion order, duplicates preserved)
type Value struct {
	Kind Kind
	Bool bool
	Num  string
	Str  string
	Arr  []Value
	Obj  []Member
}

// Member is one key/value pair of a JSON object.
type Member struct {
	Key string
	Val Value
}

// StringValue returns a Value of Kind String holding s.
func StringValue(s string) Value {
	return Value{Kind: String, Str: s}
}

// NumberLiteral returns a Value of Kind Number whose literal text is num.
// The literal is validated lazily: Encode, AsInt64, AsUint64 and AsFloat64
// report an error or false if num is not valid JSON number syntax.
func NumberLiteral(num string) Value {
	return Value{Kind: Number, Num: num}
}

// Int returns a Value of Kind Number holding the decimal representation of n.
func Int(n int64) Value {
	if n < 0 {
		return Value{Kind: Number, Num: "-" + uint64String(uint64(-n))}
	}
	return Value{Kind: Number, Num: uint64String(uint64(n))}
}

// Uint returns a Value of Kind Number holding the decimal representation of n.
func Uint(n uint64) Value {
	return Value{Kind: Number, Num: uint64String(n)}
}

// Float returns a Value of Kind Number holding the shortest decimal
// representation of f that parses back to f. Negative zero becomes "-0". For
// NaN and infinities, which JSON cannot represent, it returns a Number whose
// Num is empty so that Encode reports an *EncodeError.
func Float(f float64) Value {
	s, ok := formatFloat(f)
	if !ok {
		return Value{Kind: Number}
	}
	return Value{Kind: Number, Num: s}
}

// BoolValue returns a Value of Kind Bool.
func BoolValue(v bool) Value {
	return Value{Kind: Bool, Bool: v}
}

// NullValue returns the JSON null Value.
func NullValue() Value {
	return Value{Kind: Null}
}

// ArrayOf returns a Value of Kind Array containing a copy of vals in order.
func ArrayOf(vals ...Value) Value {
	if len(vals) == 0 {
		return Value{Kind: Array}
	}
	arr := make([]Value, len(vals))
	copy(arr, vals)
	return Value{Kind: Array, Arr: arr}
}

// ObjectOf returns a Value of Kind Object containing a copy of members in
// insertion order. Duplicate keys are preserved as given.
func ObjectOf(members ...Member) Value {
	if len(members) == 0 {
		return Value{Kind: Object}
	}
	obj := make([]Member, len(members))
	copy(obj, members)
	return Value{Kind: Object, Obj: obj}
}

// Get looks up key in an object and returns the value of the first member
// with that key. It returns (Value{}, false) if v is not an object or the key
// is absent.
func (v Value) Get(key string) (Value, bool) {
	if v.Kind != Object {
		return Value{}, false
	}
	for i := range v.Obj {
		if v.Obj[i].Key == key {
			return v.Obj[i].Val, true
		}
	}
	return Value{}, false
}

// AsString returns the string held by a Kind String value.
func (v Value) AsString() (string, bool) {
	if v.Kind != String {
		return "", false
	}
	return v.Str, true
}

// AsBool returns the boolean held by a Kind Bool value.
func (v Value) AsBool() (bool, bool) {
	if v.Kind != Bool {
		return false, false
	}
	return v.Bool, true
}

// AsInt64 returns the value of a Kind Number value as an int64. The literal
// must be a plain JSON integer ("-?0|[1-9][0-9]*") that fits in int64; any
// fraction or exponent part makes it return false, even if mathematically
// integral.
func (v Value) AsInt64() (int64, bool) {
	if v.Kind != Number {
		return 0, false
	}
	return parseInt64Literal(v.Num)
}

// AsUint64 returns the value of a Kind Number value as a uint64. The literal
// must be a plain non-negative JSON integer that fits in uint64; a leading
// minus sign (including "-0"), fraction or exponent makes it return false.
func (v Value) AsUint64() (uint64, bool) {
	if v.Kind != Number {
		return 0, false
	}
	return parseUint64Literal(v.Num)
}

// AsFloat64 converts a Kind Number value to the nearest float64. It returns
// false if v is not a Number, if the literal is not valid JSON number syntax,
// or if the value overflows float64 (becomes an infinity). Values that
// underflow to zero return (0, true).
func (v Value) AsFloat64() (float64, bool) {
	if v.Kind != Number {
		return 0, false
	}
	return parseFloat(v.Num)
}

// parseInt64Literal parses a plain JSON integer literal into int64.
func parseInt64Literal(s string) (int64, bool) {
	if len(s) == 0 {
		return 0, false
	}
	i := 0
	neg := false
	if s[0] == '-' {
		neg = true
		i = 1
		if len(s) == 1 {
			return 0, false
		}
	}
	if s[i] == '0' && len(s) != i+1 {
		return 0, false
	}
	var mag uint64
	limit := uint64(1) << 63 // magnitude limit for negative values
	if !neg {
		limit = (uint64(1) << 63) - 1
	}
	for ; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		d := uint64(c - '0')
		if mag > (limit-d)/10 {
			return 0, false
		}
		mag = mag*10 + d
	}
	if neg {
		if mag == uint64(1)<<63 {
			return -0x8000000000000000, true
		}
		return -int64(mag), true
	}
	return int64(mag), true
}

// parseUint64Literal parses a plain non-negative JSON integer literal into
// uint64.
func parseUint64Literal(s string) (uint64, bool) {
	if len(s) == 0 || s[0] == '-' {
		return 0, false
	}
	if s[0] == '0' && len(s) != 1 {
		return 0, false
	}
	var mag uint64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		d := uint64(c - '0')
		if mag > (^uint64(0)-d)/10 {
			return 0, false
		}
		mag = mag*10 + d
	}
	return mag, true
}

// Equal reports whether a and b have the same structure and contents.
// Numbers are compared by literal text, objects are compared in order
// (key order and member count matter), and arrays element by element. Values
// nested deeper than MaxDepth are treated as unequal.
func Equal(a, b Value) bool {
	return equalAt(a, b, 0)
}

// Equal reports whether v and other are equal; see the package-level Equal.
func (v Value) Equal(other Value) bool {
	return Equal(v, other)
}

func equalAt(a, b Value, depth int) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Null:
		return true
	case Bool:
		return a.Bool == b.Bool
	case Number:
		return a.Num == b.Num
	case String:
		return a.Str == b.Str
	case Array:
		if len(a.Arr) != len(b.Arr) {
			return false
		}
		if len(a.Arr) > 0 && depth >= MaxDepth {
			return false
		}
		for i := range a.Arr {
			if !equalAt(a.Arr[i], b.Arr[i], depth+1) {
				return false
			}
		}
		return true
	case Object:
		if len(a.Obj) != len(b.Obj) {
			return false
		}
		if len(a.Obj) > 0 && depth >= MaxDepth {
			return false
		}
		for i := range a.Obj {
			if a.Obj[i].Key != b.Obj[i].Key || !equalAt(a.Obj[i].Val, b.Obj[i].Val, depth+1) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
