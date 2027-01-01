package proxy

import (
	"slices"
	"sync"
	"time"
)

// queryCircuits are the circuits of the pass-through queries (R-ARCH-013 step 6, Q-REPO-498): a forwarded search, a tag page, a
// referrers list. A query neither counts toward the repository's circuit of R-REPO-029 nor resets or probes it, so a search host
// that fails or rate-limits on its own degrades the search, which falls back to the cache, and leaves the downloads alone. Its own
// circuit follows the same rules with the repository's failureThreshold and circuitOpenSeconds: distinct upstream URLs count, a
// URL that failed counts again only after a success, a 429 opens it at once for its Retry-After, and after the period one query
// probes. It is held per replica in memory: a search is answered from the cache while it is open, so the replicas need not agree,
// and an outage of the search host costs each replica at most failureThreshold failed queries per period.
//
// Memory: an entry exists only for a remote whose queries failed since their last success, and it holds at most
// min(failureThreshold, 100) keys of 8 bytes, 800 bytes per remote.
type queryCircuits struct {
	mu sync.Mutex
	m  map[int64]*queryCircuit
}

// queryCircuit is the circuit of one remote's queries on this replica.
type queryCircuit struct {
	failures int
	// failed are the keys of the URLs whose failure counted since the last success.
	failed []int64
	// openUntil is the end of the open period; zero while the circuit was never opened since the last success.
	openUntil time.Time
	// paused: a 429 opened it, whose Retry-After is the pause the upstream asked for.
	paused bool
	// probing: a query of the half-open circuit is out; the others answer as while open.
	probing bool
}

// maxFailedKeys bounds the keys a circuit remembers, at the largest failureThreshold.
const maxFailedKeys = 100

// admit decides a query: an open hold refuses it; otherwise release must be called when the query ends. A half-open circuit admits one
// query as its probe and refuses the others until that one ends.
func (c *queryCircuits) admit(rem Remote, now time.Time) (hold circuitHold, release func()) {
	none := func() {}
	if rem.Settings.Availability.CircuitOpenSeconds == 0 {
		return circuitHold{}, none
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	qc := c.m[rem.id]
	switch {
	case qc == nil || qc.openUntil.IsZero():
		return circuitHold{}, none
	case now.Before(qc.openUntil):
		return circuitHold{open: true, retryAfter: qc.openUntil.Sub(now), paused: qc.paused}, none
	case qc.probing:
		return circuitHold{open: true, retryAfter: time.Second, paused: qc.paused}, none
	}
	qc.probing = true
	return circuitHold{}, func() {
		c.mu.Lock()
		qc.probing = false
		c.mu.Unlock()
	}
}

// failure records a counted failure of the query whose upstream URL has the key key; retryAfter is the Retry-After of a 429, which
// opens the circuit at once for that long, capped at the period. It reports how long the circuit opened for, 0 when it did not.
func (c *queryCircuits) failure(rem Remote, key int64, retryAfter time.Duration, now time.Time) time.Duration {
	a := rem.Settings.Availability
	if a.CircuitOpenSeconds == 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[int64]*queryCircuit{}
	}
	qc := c.m[rem.id]
	if qc == nil {
		qc = &queryCircuit{}
		c.m[rem.id] = qc
	}
	if now.Before(qc.openUntil) {
		return 0 // a query admitted before another one opened the circuit
	}
	force, halfOpen, known := retryAfter > 0, !qc.openUntil.IsZero(), slices.Contains(qc.failed, key)
	if !known && len(qc.failed) < min(a.FailureThreshold, maxFailedKeys) {
		qc.failed = append(qc.failed, key)
	}
	if !force && !halfOpen && known {
		return 0
	}
	qc.failures++
	if !force && qc.failures < a.FailureThreshold {
		return 0
	}
	openFor := time.Duration(a.CircuitOpenSeconds) * time.Second
	if force {
		openFor = min(openFor, max(time.Second, retryAfter))
	}
	qc.openUntil, qc.paused = now.Add(openFor), force
	return openFor
}

// success closes the circuit of a remote's queries and forgets its failures.
func (c *queryCircuits) success(rem Remote) {
	c.mu.Lock()
	delete(c.m, rem.id)
	c.mu.Unlock()
}

// forget drops the circuit of a repository that left the snapshot.
func (c *queryCircuits) forget(repoID int64) {
	c.mu.Lock()
	delete(c.m, repoID)
	c.mu.Unlock()
}
