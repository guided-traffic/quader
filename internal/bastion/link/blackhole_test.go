package link_test

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/link"
)

// TestR_BAS_027_ACallThatTheMainInstallationNeverAnswersIsCutAtUnreachableAfter: a connection that swallows the
// request holds a call of the link until response_header_timeout; the link caps every call at unreachable_after,
// so a tick returns, and the replica is unreachable, after that time and not after the longer timeout
// (Q-BAS-126, security finding B8). The delay of the main installation stands for the black hole.
func TestR_BAS_027_ACallThatTheMainInstallationNeverAnswersIsCutAtUnreachableAfter(t *testing.T) {
	r := newRig(t, rigOpts{
		realTime: true, timeout: 30 * time.Second,
		mutate: func(c *link.Config) { c.UnreachableAfter = time.Second; c.PollInterval = 200 * time.Millisecond },
	})
	r.connect()
	r.main.SetDelay(20 * time.Second)
	start := time.Now()
	r.tick()
	took := time.Since(start)
	if took > 10*time.Second {
		t.Fatalf("a tick against a black hole took %v, the cap is unreachable_after (1 s)", took)
	}
	if r.l.State().Reachable {
		t.Fatalf("the replica is still reachable after %v of no feed answer:\n%s", took, r.logs.String())
	}
}

// TestR_BAS_027_ASwallowedHandshakeIsJudgedWhereItEnds: a handshake that the main installation never answers has used up
// unreachable_after when it is cut, so the replica is unreachable then and not only after the feed poll of the same tick, which
// is swallowed as long.
func TestR_BAS_027_ASwallowedHandshakeIsJudgedWhereItEnds(t *testing.T) {
	r := newRig(t, rigOpts{
		realTime: true, timeout: 30 * time.Second,
		mutate: func(c *link.Config) {
			c.UnreachableAfter = 300 * time.Millisecond
			c.PollInterval = 100 * time.Millisecond
		},
	})
	// The first connection can take longer than this test's unreachable_after; the next tick uses it.
	for end := time.Now().Add(30 * time.Second); !r.l.State().Reachable; r.tick() {
		if time.Now().After(end) {
			t.Fatalf("not reachable:\n%s", r.logs.String())
		}
	}
	polls := r.main.Calls("feed")
	atOnce := false
	r.l.Watch(func(st link.State) {
		atOnce = !st.Reachable && r.main.Calls("feed") == polls
	})
	r.main.SetDelay(20 * time.Second)
	r.l.RequestHandshake()
	r.tick()
	if r.l.State().Reachable || !atOnce {
		t.Fatalf("reachable %v, judged before the feed poll %v:\n%s", r.l.State().Reachable, atOnce, r.logs.String())
	}
}
