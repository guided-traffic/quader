package bad

// Fan is a fan-out whose goroutines nothing recovers.
func Fan(work []func()) {
	for _, w := range work {
		go w()
		go func() { w() }()
	}
}

var started = func() bool { go func() {}(); return true }()
