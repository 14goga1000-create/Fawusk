package sortx

// Slice sorts x in place using the provided less function. It uses an
// in-place heapsort (O(n log n) worst case, zero allocations) and calls less
// with indices into x exactly like sort.Slice.
func Slice[T any](x []T, less func(i, j int) bool) {
	n := len(x)
	for i := n/2 - 1; i >= 0; i-- {
		siftDown(x, i, n, less)
	}
	for i := n - 1; i > 0; i-- {
		x[0], x[i] = x[i], x[0]
		siftDown(x, 0, i, less)
	}
}

func siftDown[T any](x []T, root, n int, less func(i, j int) bool) {
	for {
		child := 2*root + 1
		if child >= n {
			return
		}
		if child+1 < n && less(child, child+1) {
			child++
		}
		if !less(root, child) {
			return
		}
		x[root], x[child] = x[child], x[root]
		root = child
	}
}
