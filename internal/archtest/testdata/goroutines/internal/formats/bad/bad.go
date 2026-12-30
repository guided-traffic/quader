package bad

import "sync"

// Fan is a fan-out whose goroutines nothing recovers.
func Fan(work []func()) {
	for _, w := range work {
		go w()
		go func() { w() }()
	}
}

// Group is a fan-out through a WaitGroup, which recovers nothing either.
func Group(wg *sync.WaitGroup, w func()) { wg.Go(func() { w() }) }

var started = func() bool { go func() {}(); return true }()
