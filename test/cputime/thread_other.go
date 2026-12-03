//go:build !linux && !darwin

package cputime

import "time"

// Clock names what Thread measures, for a test's log and its messages.
const Clock = "wall clock"

// Thread is the wall clock on a platform without a thread CPU clock.
func Thread() (now func() time.Duration, done func()) {
	start := time.Now()
	return func() time.Duration { return time.Since(start) }, func() {}
}
