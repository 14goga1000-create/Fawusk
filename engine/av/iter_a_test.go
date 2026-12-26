package av

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"
	"testing/iotest"
)

type cancelReader struct {
	data []byte
	done bool
}

func (r *cancelReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	n := copy(p, r.data)
	return n, nil
}

func TestIterAVersionAndScanReader(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	r, err := Scan(context.Background(), Input{Name: "e.txt", Data: eicar}, Options{})
	if err != nil || r.Version != "1.0.2" || r.EngineVersion != "lawo-av/1.0.2" || r.Verdict != "TEST SIGNATURE DETECTED" {
		t.Fatalf("scan: err=%v version=%q engine=%q verdict=%q", err, r.Version, r.EngineVersion, r.Verdict)
	}
	rr, err := ScanReader(context.Background(), InputReader{Name: "e.txt", Reader: iotest.OneByteReader(bytes.NewReader(eicar)), Size: int64(len(eicar))}, Options{})
	if err != nil || rr.Score != r.Score || rr.Verdict != r.Verdict || len(rr.Findings) != len(r.Findings) || rr.Files[0].SHA256 != r.Files[0].SHA256 {
		t.Fatalf("ScanReader mismatch: err=%v rr=%+v", err, rr)
	}
}
func TestIterAStreamingContainsAcrossReads(t *testing.T) {
	db, err := ParseSignatureDB([]byte(`{"version":2,"signatures":[{"id":"X","type":"contains","pattern":"CROSSMARK","classification":"malware","description":"cross","severity":"medium","confidence":"high","tags":["stream","v2"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("a"), 700)
	copy(data[510:], "CROSSMARK")
	r, err := ScanReader(context.Background(), InputReader{Name: "x.bin", Reader: iotest.OneByteReader(bytes.NewReader(data)), Size: int64(len(data))}, Options{Signatures: db, SampleLimit: 256, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 || r.Findings[0].Rule != "KNOWN_SIGNATURE" || r.Findings[0].Severity != "medium" || r.Findings[0].Confidence != "high" || r.Coverage.BytesAnalyzed != 700 {
		t.Fatalf("streaming signature mismatch: %+v coverage=%+v", r.Findings, r.Coverage)
	}
	sum := sha256.Sum256(data)
	if r.Files[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("streaming sha mismatch")
	}
}
