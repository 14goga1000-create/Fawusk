package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWeakPCRecommendation(t *testing.T) {
	cases := []struct {
		cores int
		ram   int
		want  bool
	}{
		{2, 4096, true},
		{4, 2048, true},
		{4, 4096, false},
		{8, 8192, false},
		{0, 0, false},
		{1, 0, true},
	}
	for _, tc := range cases {
		if got := weakPCRecommendation(tc.cores, tc.ram); got != tc.want {
			t.Fatalf("weakPCRecommendation(%d,%d)=%v want %v", tc.cores, tc.ram, got, tc.want)
		}
	}
}

func TestWeakSettingsRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	want := appSettings{Version: 1, Language: "RU", CPU: 2, MemoryMiB: 512, WeakPC: true, WeakPrompted: true}
	if err := writeSettings(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := readSettings(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("settings round trip: %+v != %+v", got, want)
	}
	var raw map[string]any
	b, _ := os.ReadFile(p)
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["weak_pc"] != true || raw["weak_pc_prompted"] != true {
		t.Fatalf("weak fields missing in json: %s", string(b))
	}
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"version":1,"language":"EN","cpu_threads":4,"memory_mib":1024}`), 0600); err != nil {
		t.Fatal(err)
	}
	oldGot, err := readSettings(old)
	if err != nil {
		t.Fatal(err)
	}
	if oldGot.WeakPC || oldGot.WeakPrompted {
		t.Fatalf("old settings should default weak flags to false: %+v", oldGot)
	}
}

func TestWeakSettingsResourceCaps(t *testing.T) {
	s := appSettings{Version: 1, Language: "RU", CPU: 4, MemoryMiB: 2048, WeakPC: true}
	if got := effectiveCPU(s, 8); got != 2 {
		t.Fatalf("effectiveCPU weak = %d want 2", got)
	}
	if got := resourceWorkers(8, 4, s); got > 2 {
		t.Fatalf("resourceWorkers weak = %d want <= 2", got)
	}
	s.WeakPC = false
	if got := effectiveCPU(s, 8); got != 4 {
		t.Fatalf("effectiveCPU normal = %d want 4", got)
	}
}
