package av

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"
)

func TestFPAuditLocalCorpus(t *testing.T) {
	if os.Getenv("FAW_FP_AUDIT") == "" {
		t.Skip("set FAW_FP_AUDIT=1")
	}
	roots := []string{
		filepath.Join(os.Getenv("SystemRoot"), "System32"),
		filepath.Join(runtime.GOROOT(), "src"),
		filepath.Join("..", ".."),
	}
	exts := map[string]bool{".exe": true, ".dll": true, ".go": true, ".md": true, ".txt": true, ".json": true}
	counts := map[string]int{}
	samples := map[string][]string{}
	files, badFiles := 0, 0
	for _, root := range roots {
		n := 0
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err == nil && info != nil && info.IsDir() {
				b := filepath.Base(path)
				if b == "dist" || b == ".git" {
					return filepath.SkipDir
				}
			}
			if err != nil || info == nil || info.IsDir() || n >= 400 || files >= 1200 {
				return nil
			}
			if filepath.Base(path) == "dialogue.txt" {
				return nil
			}
			if !exts[filepath.Ext(path)] || info.Size() > 8<<20 {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			r, err := Scan(ctx, Input{Name: path, Data: b}, Options{})
			cancel()
			if err != nil {
				return nil
			}
			n++
			files++
			if len(r.Findings) > 0 {
				badFiles++
				for _, f := range r.Findings {
					counts[f.Rule]++
					if len(samples[f.Rule]) < 3 {
						samples[f.Rule] = append(samples[f.Rule], path)
					}
				}
			}
			return nil
		})
	}
	rules := make([]string, 0, len(counts))
	for r := range counts {
		rules = append(rules, r)
	}
	sort.Strings(rules)
	for _, r := range rules {
		t.Logf("%s: %d samples=%v", r, counts[r], samples[r])
	}
	t.Logf("FPAudit: files=%d files_with_findings=%d", files, badFiles)
}
