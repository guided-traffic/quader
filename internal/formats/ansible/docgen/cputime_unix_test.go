//go:build linux || darwin

package docgen

import (
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// threadCPU returns a reading of the CPU time the calling thread has used, and the function that ends the measurement; the thread stays
// locked between the two calls. The difference of two readings is the time the code ran on a processor, without the time the scheduler
// gave the processor to other work: on a loaded machine most of a conversion's wall clock is that waiting.
func threadCPU() (now func() time.Duration, done func()) {
	runtime.LockOSThread()
	return func() time.Duration {
		var ts unix.Timespec
		if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts); err != nil {
			panic(err)
		}
		return time.Duration(ts.Nano())
	}, runtime.UnlockOSThread
}
