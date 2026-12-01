package proxy

// Start is a loop of the replica's life, allowed bare.
func Start(loop func()) { go loop() }

// Fetch starts its goroutine through the helper: no go statement here.
func Fetch(start func(func()), f func()) { start(f) }
