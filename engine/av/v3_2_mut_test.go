package av

import (
	"archive/zip"
	"bytes"
	"context"
	"math/rand"
	"testing"
	"time"
)

func TestV3MutatedLNKAndDDE(t *testing.T) {
	lnk := make([]byte, 0x4c)
	copy(lnk[4:20], avLNKCLSID[:])
	lnk = append(lnk, []byte("C:\\Windows\\System32\\powershell.exe -enc AAAA")...)
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte("<w:instrText>DDEAUTO c:\\\\windows\\\\system32\\\\cmd.exe \"/k calc\"</w:instrText>"))
	_ = zw.Close()
	dde := z.Bytes()
	fixtures := []struct {
		name string
		data []byte
	}{{"f.lnk", lnk}, {"f.docm", dde}}
	rng := rand.New(rand.NewSource(20261221))
	for _, fx := range fixtures {
		for i := 0; i < 16; i++ {
			mut := append([]byte(nil), fx.data...)
			if i%2 == 0 && len(mut) > 0 {
				mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(255))
			} else if len(mut) > 4 {
				mut = mut[:rng.Intn(len(mut))]
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			r, err := Scan(ctx, Input{Name: fx.name, Data: mut}, Options{})
			cancel()
			if err != nil || r.ReportVersion != 2 || !r.Complete || len(r.Files) != 1 {
				t.Fatalf("%s mutation %d: err=%v report=%+v", fx.name, i, err, r)
			}
		}
	}
}
