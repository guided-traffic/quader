// Package quota says what is left of an upstream's rate limit: the proxy engine notes what an answer named, and the mirror pass that sent the
// request reads it (repositories-and-proxy.md R-REPO-054, Q-REPO-38640). It is no part of the format contract, which discover is.
package quota

import (
	"context"
	"sync"
	"time"
)

// Quota is what an answer of the upstream says is left of its rate limit (repositories-and-proxy.md R-REPO-054, Q-REPO-38640).
type Quota struct {
	// Limit is how many requests the upstream allows in its window, 0 where the answer does not say; Remaining how many of them are left.
	Limit, Remaining int64
	// Reset is the time until the limit is renewed and Window the length of its window, each 0 where the answer does not say.
	Reset, Window time.Duration
}

// clientShare is the part of an upstream's limit a pass leaves to the clients of the repository: a tenth.
const clientShare = 10

// Low reports that no more is left than the pass leaves to the clients: a tenth of the limit, nothing where the limit is not named.
func (q Quota) Low() bool { return q.Remaining <= q.Limit/clientShare }

// Wait is how long the pass sends nothing after an answer whose quota is low: until the limit is renewed, else a tenth of its window, in
// which a limit that moves with the time gives back what the pass leaves; ok is false where the answer names neither.
func (q Quota) Wait() (d time.Duration, ok bool) {
	if q.Reset > 0 {
		return q.Reset, true
	}
	return q.Window / clientShare, q.Window > 0
}

// Tighter is the quota of the two that asks for more patience: a low one before one that is not, of two low ones the one with the longer
// wait, else b, the later one.
func (q Quota) Tighter(b Quota) Quota {
	if q.Low() != b.Low() {
		if q.Low() {
			return q
		}
		return b
	}
	qw, _ := q.Wait()
	if bw, _ := b.Wait(); q.Low() && qw > bw {
		return q
	}
	return b
}

// Notes is what the answers to one request of a pass said of the upstream's limits. The engine that sends the request notes them
// ([Note]); the pass reads them when the request has ended.
type Notes struct {
	mu   sync.Mutex
	q    Quota
	said bool
}

// Tightest is the quota that asks for the most patience ([Quota.Tighter]); ok is false when no answer named one.
func (s *Notes) Tightest() (q Quota, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.q, s.said
}

type notesKey struct{}

// With returns ctx whose requests note into s what their answers say of the upstream's limit.
func With(ctx context.Context, s *Notes) context.Context {
	return context.WithValue(ctx, notesKey{}, s)
}

// Noted reports whether someone reads the quotas of the requests of ctx, so that nothing parses a header for nobody.
func Noted(ctx context.Context) bool {
	_, ok := ctx.Value(notesKey{}).(*Notes)
	return ok
}

// Note notes what an answer to a request of ctx said of the upstream's limit, where someone reads it.
func Note(ctx context.Context, q Quota) {
	s, ok := ctx.Value(notesKey{}).(*Notes)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.said {
		q = s.q.Tighter(q)
	}
	s.q, s.said = q, true
}
