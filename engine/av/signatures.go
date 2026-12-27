package av

import (
	"engine/v2/av/internal/compat"
	"engine/v2/internal/bytex"
	"engine/v2/internal/errcore"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/json"
	"engine/v2/internal/strx"
)

var (
	ErrSignatureDB = errcore.New("engine/av: invalid signature database")
	ErrLimit       = errcore.New("engine/av: limit exceeded")
)

type Signature struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"`
	Pattern        string   `json:"pattern"`
	Classification string   `json:"classification"`
	Description    string   `json:"description,omitempty"`
	Encoding       string   `json:"encoding,omitempty"`
	Severity       string   `json:"severity,omitempty"`
	Confidence     string   `json:"confidence,omitempty"`
	Scope          string   `json:"scope,omitempty"`
	Tags           []string `json:"tags,omitempty"`
}

type sigEntry struct {
	sig  Signature
	pat  []byte
	re   *avSigRegexp
	norm bool
}

type SignatureDB struct {
	Version int
	entries []sigEntry
}

func BuiltinSignatureDB() *SignatureDB {
	db, _ := NewSignatureDB([]Signature{{
		ID: "EICAR", Type: "exact",
		Pattern:        "X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*",
		Classification: "test", Description: "Standard EICAR anti-malware test file",
	}})
	return db
}

func NewSignatureDB(signatures []Signature) (*SignatureDB, error) {
	if len(signatures) > 256 {
		return nil, fmtx.Errorf("%w: too many signatures", ErrSignatureDB)
	}
	db := &SignatureDB{Version: 2}
	seen := map[string]bool{}
	for _, s := range signatures {
		s.ID = strx.TrimSpace(s.ID)
		s.Type = strx.ToLower(strx.TrimSpace(s.Type))
		if s.ID == "" || len(s.ID) > 128 || seen[s.ID] || len(s.Pattern) == 0 {
			return nil, fmtx.Errorf("%w: bad or duplicate signature id", ErrSignatureDB)
		}
		seen[s.ID] = true
		enc := strx.ToLower(strx.TrimSpace(s.Encoding))
		var raw []byte
		var err error
		switch enc {
		case "", "plain", "utf8":
			raw = []byte(s.Pattern)
		case "base64":
			raw, err = compat.Base64Decode(s.Pattern)
		case "hex":
			raw, err = compat.HexDecode(s.Pattern)
		default:
			err = errcore.New("unsupported encoding")
		}
		if err != nil {
			return nil, fmtx.Errorf("%w: %s encoding: %v", ErrSignatureDB, s.ID, err)
		}
		e := sigEntry{sig: s, pat: raw}
		switch s.Type {
		case "exact", "contains":
			if len(raw) == 0 || len(raw) > 1<<20 {
				return nil, fmtx.Errorf("%w: bad pattern length", ErrSignatureDB)
			}
			e.sig.Pattern = string(raw)
			e.norm = !bytex.ContainsAny(raw, "\r\n")
		case "regex":
			if enc != "" && enc != "plain" && enc != "utf8" {
				return nil, fmtx.Errorf("%w: regex encoding must be plain", ErrSignatureDB)
			}
			if len(s.Pattern) > 4096 {
				return nil, fmtx.Errorf("%w: regex too long", ErrSignatureDB)
			}
			e.re, err = avCompileSigRegexp(s.Pattern)
			if err != nil {
				return nil, fmtx.Errorf("%w: regex: %v", ErrSignatureDB, err)
			}
		default:
			return nil, fmtx.Errorf("%w: unknown type %q", ErrSignatureDB, s.Type)
		}
		scope := strx.ToLower(strx.TrimSpace(s.Scope))
		switch scope {
		case "", "any":
			scope = ""
		case "top", "top_level":
			scope = "top"
		case "nested", "member":
			scope = "nested"
		default:
			return nil, fmtx.Errorf("%w: invalid scope", ErrSignatureDB)
		}
		e.sig.Scope = scope
		db.entries = append(db.entries, e)
	}
	return db, nil
}

func avSigField(v json.Value, key string) (json.Value, bool) {
	if v.Kind != json.Object {
		return json.Value{}, false
	}
	for i := len(v.Obj) - 1; i >= 0; i-- {
		if v.Obj[i].Key == key {
			return v.Obj[i].Val, true
		}
	}
	return json.Value{}, false
}

func avSigString(v json.Value, key string) (string, error) {
	f, ok := avSigField(v, key)
	if !ok || f.Kind == json.Null {
		return "", nil
	}
	if f.Kind != json.String {
		return "", fmtx.Errorf("field %s must be a string", key)
	}
	return f.Str, nil
}

func avSigDecodeOne(v json.Value) (Signature, error) {
	var s Signature
	if v.Kind == json.Null {
		return s, nil
	}
	if v.Kind != json.Object {
		return s, errcore.New("signature must be an object")
	}
	var err error
	for key, dst := range map[string]*string{
		"id": &s.ID, "type": &s.Type, "pattern": &s.Pattern,
		"classification": &s.Classification, "description": &s.Description,
		"encoding": &s.Encoding, "severity": &s.Severity,
		"confidence": &s.Confidence, "scope": &s.Scope,
	} {
		if *dst, err = avSigString(v, key); err != nil {
			return s, err
		}
	}
	if tags, ok := avSigField(v, "tags"); ok && tags.Kind != json.Null {
		if tags.Kind != json.Array {
			return s, errcore.New("field tags must be an array")
		}
		s.Tags = make([]string, 0, len(tags.Arr))
		for _, t := range tags.Arr {
			switch t.Kind {
			case json.String:
				s.Tags = append(s.Tags, t.Str)
			case json.Null:
				s.Tags = append(s.Tags, "")
			default:
				return s, errcore.New("tag must be a string")
			}
		}
	}
	return s, nil
}

func ParseSignatureDB(data []byte) (*SignatureDB, error) {
	if len(bytex.TrimSpace(data)) == 0 {
		return BuiltinSignatureDB(), nil
	}
	root, err := json.Parse(data)
	if err != nil {
		return nil, fmtx.Errorf("%w: %v", ErrSignatureDB, err)
	}
	version := 0
	if root.Kind != json.Null && root.Kind != json.Object {
		return nil, fmtx.Errorf("%w: signature database must be a JSON object", ErrSignatureDB)
	}
	if root.Kind == json.Object {
		if f, ok := avSigField(root, "version"); ok && f.Kind != json.Null {
			if f.Kind != json.Number {
				return nil, fmtx.Errorf("%w: version must be a number", ErrSignatureDB)
			}
			n, ok := f.AsInt64()
			if !ok || int64(int(n)) != n {
				return nil, fmtx.Errorf("%w: invalid version", ErrSignatureDB)
			}
			version = int(n)
		}
	}
	if version != 1 && version != 2 {
		return nil, fmtx.Errorf("%w: unsupported version %d", ErrSignatureDB, version)
	}
	var sigs []Signature
	if root.Kind == json.Object {
		if f, ok := avSigField(root, "signatures"); ok && f.Kind != json.Null {
			if f.Kind != json.Array {
				return nil, fmtx.Errorf("%w: signatures must be an array", ErrSignatureDB)
			}
			sigs = make([]Signature, 0, len(f.Arr))
			for _, item := range f.Arr {
				s, e := avSigDecodeOne(item)
				if e != nil {
					return nil, fmtx.Errorf("%w: %v", ErrSignatureDB, e)
				}
				sigs = append(sigs, s)
			}
		}
	}
	db, err := NewSignatureDB(sigs)
	if err != nil {
		return nil, err
	}
	db.Version = version
	return db, nil
}

func (e *sigEntry) match(data []byte) bool {
	switch e.sig.Type {
	case "exact":
		if bytex.Equal(data, e.pat) {
			return true
		}
		if e.norm {
			return bytex.Equal(bytex.TrimSpace(data), e.pat)
		}
		norm := bytex.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		norm = bytex.ReplaceAll(norm, []byte("\r"), []byte("\n"))
		return bytex.Equal(bytex.TrimSpace(norm), e.pat)
	case "contains":
		return bytex.Contains(data, e.pat)
	case "regex":
		return e.re != nil && e.re.match(data)
	}
	return false
}
