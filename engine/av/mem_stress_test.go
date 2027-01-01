package av

import (
	"context"
	"os"
	"runtime"
	"testing"
)

func TestAVMemStressNoGoroutineLeak(t *testing.T) {
	if os.Getenv("FAW_MEM_STRESS") != "1" {
		t.Skip("set FAW_MEM_STRESS=1 for leak stress")
	}
	inputs := []Input{
		{Name: "clean.txt", Data: []byte("hello clean world")},
		{Name: "eicar.txt", Data: []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")},
		{Name: "bad.ps1", Data: []byte("Set-MpPreference -DisableRealtimeMonitoring $true")},
	}
	before := runtime.NumGoroutine()
	for i := 0; i < 400; i++ {
		in := inputs[i%len(inputs)]
		if _, err := Scan(context.Background(), in, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Fatalf("goroutine leak: before=%d after=%d", before, after)
	}
}
