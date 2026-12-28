package engine

import "testing"

func TestCodecCapabilities(t *testing.T) {
	c := CodecCapabilities()
	if len(c) < 8 {
		t.Fatalf("too few capabilities: %d", len(c))
	}
	seen := map[string]bool{}
	for _, v := range c {
		if v.Name == "" || seen[v.Name] {
			t.Fatalf("invalid capability: %+v", v)
		}
		seen[v.Name] = true
		if v.Name == "rar" || v.Name == "7z" {
			if v.Encode {
				t.Fatalf("decode-only codec marked encode: %+v", v)
			}
		}
	}
	c[0].Name = "changed"
	if CodecCapabilities()[0].Name == "changed" {
		t.Fatal("registry returned mutable shared state")
	}
}
