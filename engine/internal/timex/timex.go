package timex

import "time"

// Stdlib-backed time seam. Time is an alias so public structs such as
// archive.Entry.ModTime keep the exact time.Time ABI.

type Time = time.Time

const RFC3339 = time.RFC3339

func Now() Time { return time.Now() }

func Since(t Time) time.Duration { return time.Since(t) }

func Unix(sec, nsec int64) Time { return time.Unix(sec, nsec) }
