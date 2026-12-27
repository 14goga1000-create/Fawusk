package archive

import (
	"bytes"
	"errors"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func TestPackLimits(t *testing.T) {
	root := testTree(t)
	base := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 1, Level: faweng.LevelFast}}
	cases := []struct {
		name string
		mod  func(*Options)
	}{
		{"entries", func(o *Options) { o.MaxEntries = 2 }},
		{"total", func(o *Options) { o.MaxTotalSize = 1000 }},
		{"file", func(o *Options) { o.MaxFileSize = 50 }},
	}
	for _, tc := range cases {
		o := base
		tc.mod(&o)
		var buf bytes.Buffer
		if err := Pack(&buf, []string{root}, o); !errors.Is(err, ErrLimit) {
			t.Fatalf("%s: Pack error = %v, want ErrLimit", tc.name, err)
		}
	}
}
