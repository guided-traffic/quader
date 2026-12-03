//go:build linux || darwin

package cputime

import (
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// Clock names what Thread measures, for a test's log and its messages.
const Clock = "thread CPU time"

// Thread returns a reading of the CPU time the calling thread has used, and the function that ends the measurement; the goroutine
// stays locked to its thread between the two calls, so that every reading is of the same thread.
func Thread() (now func() time.Duration, done func()) {
	runtime.LockOSThread()
	return func() time.Duration {
		var ts unix.Timespec
		if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts); err != nil {
			panic(err)
		}
		return time.Duration(ts.Nano())
	}, runtime.UnlockOSThread
}
