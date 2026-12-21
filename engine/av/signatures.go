package av

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrSignatureDB = errors.New("engine/av: invalid signature database")
	ErrLimit       = errors.New("engine/av: limit exceeded")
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
	re   *regexp.Regexp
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
		return nil, fmt.Errorf("%w: too many signatures", ErrSignatureDB)
	}
	db := &SignatureDB{Version: 2}
	seen := map[string]bool{}
	for _, s := range signatures {
		s.ID = strings.TrimSpace(s.ID)
		s.Type = strings.ToLower(strings.TrimSpace(s.Type))
		if s.ID == "" || len(s.ID) > 128 || seen[s.ID] || len(s.Pattern) == 0 {
			return nil, fmt.Errorf("%w: bad or duplicate signature id", ErrSignatureDB)
		}
		seen[s.ID] = true
		enc := strings.ToLower(strings.TrimSpace(s.Encoding))
		var raw []byte
		var err error
		switch enc {
		case "", "plain", "utf8":
			raw = []byte(s.Pattern)
		case "base64":
			raw, err = base64.StdEncoding.DecodeString(s.Pattern)
		case "hex":
			raw, err = hex.DecodeString(s.Pattern)
		default:
			err = errors.New("unsupported encoding")
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %s encoding: %v", ErrSignatureDB, s.ID, err)
		}
		e := sigEntry{sig: s, pat: raw}
		switch s.Type {
		case "exact", "contains":
			if len(raw) == 0 || len(raw) > 1<<20 {
				return nil, fmt.Errorf("%w: bad pattern length", ErrSignatureDB)
			}
			e.sig.Pattern = string(raw)
			e.norm = !bytes.ContainsAny(raw, "\r\n")
		case "regex":
			if enc != "" && enc != "plain" && enc != "utf8" {
				return nil, fmt.Errorf("%w: regex encoding must be plain", ErrSignatureDB)
			}
			if len(s.Pattern) > 4096 {
				return nil, fmt.Errorf("%w: regex too long", ErrSignatureDB)
			}
			e.re, err = regexp.Compile("(?is)" + s.Pattern)
			if err != nil {
				return nil, fmt.Errorf("%w: regex: %v", ErrSignatureDB, err)
			}
		default:
			return nil, fmt.Errorf("%w: unknown type %q", ErrSignatureDB, s.Type)
		}
		scope := strings.ToLower(strings.TrimSpace(s.Scope))
		switch scope {
		case "", "any":
			scope = ""
		case "top", "top_level":
			scope = "top"
		case "nested", "member":
			scope = "nested"
		default:
			return nil, fmt.Errorf("%w: invalid scope", ErrSignatureDB)
		}
		e.sig.Scope = scope
		db.entries = append(db.entries, e)
	}
	return db, nil
}

func ParseSignatureDB(data []byte) (*SignatureDB, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return BuiltinSignatureDB(), nil
	}
	var doc struct {
		Version    int         `json:"version"`
		Signatures []Signature `json:"signatures"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSignatureDB, err)
	}
	if doc.Version != 1 && doc.Version != 2 {
		return nil, fmt.Errorf("%w: unsupported version %d", ErrSignatureDB, doc.Version)
	}
	db, err := NewSignatureDB(doc.Signatures)
	if err != nil {
		return nil, err
	}
	db.Version = doc.Version
	return db, nil
}

func (e *sigEntry) match(data []byte) bool {
	switch e.sig.Type {
	case "exact":
		if bytes.Equal(data, e.pat) {
			return true
		}
		if e.norm {
			return bytes.Equal(bytes.TrimSpace(data), e.pat)
		}
		norm := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		norm = bytes.ReplaceAll(norm, []byte("\r"), []byte("\n"))
		return bytes.Equal(bytes.TrimSpace(norm), e.pat)
	case "contains":
		return bytes.Contains(data, e.pat)
	case "regex":
		return e.re != nil && e.re.Match(data)
	}
	return false
}
