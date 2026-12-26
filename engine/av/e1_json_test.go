package av

import (
	"errors"
	"testing"
)

func TestSignatureDBManualJSONMapping(t *testing.T) {
	db, err := ParseSignatureDB([]byte(`{"version":2,"unknown":{"x":[1,2]},"signatures":[{"id":"M","type":"contains","pattern":"MARK","classification":"test","tags":["a","b"],"extra":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if db.Version != 2 || len(db.entries) != 1 || db.entries[0].sig.ID != "M" || len(db.entries[0].sig.Tags) != 2 {
		t.Fatalf("unexpected parsed db: %+v", db)
	}
	if _, err := ParseSignatureDB([]byte(`{"version":1,"signatures":[{"id":"N","type":"contains","pattern":"X","classification":"test","tags":null}]}`)); err != nil {
		t.Fatalf("null tags should be accepted: %v", err)
	}
	if _, err := ParseSignatureDB([]byte(`{"version":1,"signatures":null}`)); err != nil {
		t.Fatalf("null signatures should be accepted: %v", err)
	}
	if db, err := ParseSignatureDB([]byte(`{"version":1}`)); err != nil || len(db.entries) != 0 {
		t.Fatalf("missing signatures with valid version should be accepted: db=%+v err=%v", db, err)
	}
	bad := []string{
		`{"version":"1","signatures":[]}`,
		`{"version":1.5,"signatures":[]}`,
		`{"version":1,"signatures":{}}`,
		`{"version":1,"signatures":[{"id":7}]}`,
		`{"version":1,"signatures":[{"id":"T","tags":[1]}]}`,
		`[1,2]`,
	}
	for _, in := range bad {
		if _, err := ParseSignatureDB([]byte(in)); err == nil {
			t.Fatalf("expected error for %s", in)
		} else if !errors.Is(err, ErrSignatureDB) {
			t.Fatalf("error for %s must wrap ErrSignatureDB: %v", in, err)
		}
	}
}
