package contextx

import (
	"context"
	"time"
)

// Stdlib-backed context seam. Context is an alias so public APIs keep the
// exact context.Context ABI.

type (
	Context    = context.Context
	CancelFunc = context.CancelFunc
)

var (
	Canceled         = context.Canceled
	DeadlineExceeded = context.DeadlineExceeded
)

func Background() Context { return context.Background() }

func WithCancel(parent Context) (Context, CancelFunc) { return context.WithCancel(parent) }

func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc) {
	return context.WithTimeout(parent, timeout)
}
