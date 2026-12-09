package stubkit

import "sync"

// Inflight is what a stub says of the requests it is serving at this moment, for the tests of the mirror's client-first rule
// (R-REPO-055): how many requests are open now and the most that were open at once since the last reset. A request is open from
// the moment the stub has counted it, which includes the delays of its mode and its throttle, until its handler returns. A stub's
// control API is not counted. Requests are counted, not TCP connections: a client that multiplexes on one connection (HTTP/2) or
// keeps idle connections alive would make a connection count say nothing about concurrent fetches.
type Inflight struct {
	Open int `json:"open"`
	Max  int `json:"max"`
	// Requests is the number of requests counted since the last reset.
	Requests int `json:"requests"`
}

// InflightCounter counts the open requests of one stub with a lock of its own, so a request is counted while it waits. Its zero
// value counts from zero.
type InflightCounter struct {
	mu sync.Mutex
	v  Inflight
}

// Enter counts one open request and returns the function that ends it.
func (f *InflightCounter) Enter() func() {
	f.mu.Lock()
	f.v.Open++
	f.v.Requests++
	f.v.Max = max(f.v.Max, f.v.Open)
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		f.v.Open--
		f.mu.Unlock()
	}
}

// Reset starts the maximum afresh from the requests open now and the number of requests from zero.
func (f *InflightCounter) Reset() {
	f.mu.Lock()
	f.v.Max, f.v.Requests = f.v.Open, 0
	f.mu.Unlock()
}

// Read returns the current values.
func (f *InflightCounter) Read() Inflight {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.v
}
