package av

import (
	"context"
	"testing"
)

func FuzzScanAVInput(f *testing.F) {
	f.Add("f.txt", []byte("ordinary text\n"))
	f.Add("f.pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"))
	f.Add("f.docm", []byte("PK\x03\x04"))
	f.Add("f.doc", []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	f.Add("f.exe", []byte("MZ"))
	f.Add("f.elf", []byte("\x7fELF"))
	f.Add("f.ps1", []byte("iex ([Convert]::FromBase64String('"))
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		if len(data) > 64<<10 {
			data = data[:64<<10]
		}
		switch name {
		case "f.pdf", "f.docm", "f.doc", "f.ps1", "f.exe", "f.elf":
		default:
			name = "f.txt"
		}
		r, err := Scan(context.Background(), Input{Name: name, Data: data}, Options{SampleLimit: 4096, MaxBytes: 1 << 20})
		if err != nil {
			t.Fatalf("scan error: %v", err)
		}
		if r.ReportVersion != 2 || !r.Complete || len(r.Files) != 1 || r.Stats == nil {
			t.Fatalf("malformed report: %+v", r)
		}
	})
}
