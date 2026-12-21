package av

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

func TestBuiltinEICARAndClear(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	r, err := Scan(context.Background(), Input{Name: "eicar.txt", Data: eicar}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ReportVersion != 2 || r.EngineVersion == "" || r.RulesetVersion == "" || r.Verdict != "TEST SIGNATURE DETECTED" || r.State != "test" || r.TestSignal != 100 {
		t.Fatalf("unexpected EICAR report: %+v", r)
	}
	esum := sha256.Sum256(eicar)
	if len(r.Findings) != 1 || r.Findings[0].Rule != "KNOWN_TEST_SIGNATURE" || r.Findings[0].Points != 100 || len(r.Files) != 1 || r.Files[0].SHA256 != hex.EncodeToString(esum[:]) {
		t.Fatalf("unexpected EICAR findings/files: %+v %+v", r.Findings, r.Files)
	}
	if r.Coverage.Status != "full" || r.Coverage.FilesFull != 1 || !r.Complete || r.Stats == nil || r.Files[0].Analysis == nil {
		t.Fatalf("unexpected EICAR coverage/stats: %+v", r)
	}
	clear := []byte("ordinary benign documentation line\n")
	rc, err := Scan(context.Background(), Input{Name: "note.txt", Data: clear}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rc.Verdict != "NO POSITIVE MALWARE INDICATORS" || rc.State != "clear" || rc.Score != 0 || len(rc.Findings) != 0 {
		t.Fatalf("benign scan not clear: %+v", rc)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(canceled, Input{Name: "x.txt", Data: clear}, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error = %v", err)
	}
	if _, err := Scan(context.Background(), Input{Name: "x.txt", Data: clear}, Options{MaxBytes: 4}); !errors.Is(err, ErrLimit) {
		t.Fatalf("limit error = %v", err)
	}
}
