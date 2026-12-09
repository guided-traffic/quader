package npmstub

import (
	"net/http"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The throttling of the counting npm upstream (R-REPO-059, R-REPO-054), with the throttle of test/stubkit. A throttle is set with
// the rest of the Mode (SetMode, POST /-/stub/mode with {"throttle": {...}}); setting a mode starts its counters afresh. Examples
// as the control API takes them:
//
//	{"throttle": {"mode": "429", "class": "tarball", "nth": 11, "retry_after_seconds": 7}}
//	    the eleventh tarball request, and only it, answers 429 with Retry-After: 7
//	{"throttle": {"mode": "503-slowdown", "nth": 1, "count": 3}}
//	    the next three requests answer 503 with the S3 SlowDown body and no Retry-After
//	{"throttle": {"mode": "403-quota", "nth": 1, "for_ms": 4000, "retry_after_seconds": 4}}
//	    every request for 4 s from the first answers 403 with X-RateLimit-Remaining: 0 and X-RateLimit-Reset 4 s ahead
//	{"throttle": {"class": "replication", "delay_ms": 300}}
//	    every response to the replication host is held 300 ms, none is refused
var throttleRules = stubkit.ThrottleRules{
	Classes:  []string{KindDocument, KindTarball, KindReplication, KindAudit, KindPing, KindOther},
	MaxDelay: MaxHang,
}

// Throttled is the number of requests answered with a throttled answer since the mode was set.
func (s *Server) Throttled() int { return s.throttle.State().Throttled }

// throttleGate holds the response of a request of the kind and, when the throttle says so, answers it; it reports whether the
// request goes no further.
func (s *Server) throttleGate(w http.ResponseWriter, r *http.Request, kind string) bool {
	return s.throttle.Gate(w, r, kind, s.cfg.Now(), nil, func(w http.ResponseWriter, status int, _ stubkit.Throttle) {
		writeError(w, status, "throttled by the test upstream")
	})
}
