package archive

import (
	"bytes"
	"errors"
	"testing"

	"engine"
)

func TestPackInvalidEngineOptionsWriteNothing(t *testing.T) {
	root := testTree(t)
	cases := []engine.Options{
		{BlockSize: -1},
		{BlockSize: engine.MaxBlockSize + 1},
		{Level: engine.LevelBest + 1},
		{Workers: -1},
	}
	for _, eo := range cases {
		var buf bytes.Buffer
		err := Pack(&buf, []string{root}, Options{Engine: eo})
		if !errors.Is(err, ErrInvalidOption) {
			t.Fatalf("engine %+v: error = %v, want ErrInvalidOption", eo, err)
		}
		if buf.Len() != 0 {
			t.Fatalf("engine %+v: wrote %d bytes before rejecting options", eo, buf.Len())
		}
	}
}
