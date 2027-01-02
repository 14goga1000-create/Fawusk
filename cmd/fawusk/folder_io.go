package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"sort"
	"sync"
)

func readDirBounded(dir string, limit int) ([]fs.DirEntry, error) {
	if limit < 0 {
		limit = 0
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	list, rerr := f.ReadDir(limit + 1)
	f.Close()
	if rerr != nil && rerr != io.EOF {
		return nil, rerr
	}
	if len(list) > limit {
		return nil, fmt.Errorf(tr("Лимит отображения — %d элементов"), limit)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
	return list, nil
}

func folderMetaWorkers(n int) int {
	if n < 128 || runtime.GOOS != "windows" {
		return 1
	}
	w := runtime.GOMAXPROCS(0)
	if w > 8 {
		w = 8
	}
	if w < 1 {
		w = 1
	}
	return w
}

func forEachDirEntry(ctx context.Context, list []fs.DirEntry, progress func(i, n int), fn func(i int, d fs.DirEntry)) error {
	n := len(list)
	workers := folderMetaWorkers(n)
	if workers <= 1 {
		for i, d := range list {
			if err := check(ctx); err != nil {
				return err
			}
			if progress != nil && i%128 == 0 {
				progress(i, n)
			}
			fn(i, d)
		}
		return nil
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for i := range jobs {
				fn(i, list[i])
			}
		}()
	}
	var firstErr error
	for i := range list {
		if err := check(ctx); err != nil {
			firstErr = err
			break
		}
		if progress != nil && i%128 == 0 {
			progress(i, n)
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return firstErr
}

func sortStableIndexed(n int, less func(i, j int) bool) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return less(idx[a], idx[b])
	})
	return idx
}
