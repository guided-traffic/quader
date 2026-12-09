package ansiblestub

import (
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/test/stubkit"
)

// Throttling: the stub as an upstream that limits the request rate, in the answers the mirror recognizes (R-REPO-054,
// R-REPO-059), with the throttle of test/stubkit: the server calls throttleGate in front of its routes and serveControl routes
// /-/stub/throttle here. Class names one of the stub's classes but ClassAll.
var throttleRules = stubkit.ThrottleRules{Classes: slices.DeleteFunc(slices.Clone(classes), func(c string) bool { return c == ClassAll }), MaxDelay: MaxHang}

// SetThrottle replaces the throttle and restarts its count and period; the zero Throttle clears it.
func (s *Server) SetThrottle(t stubkit.Throttle) error {
	if err := t.Validate(throttleRules); err != nil {
		return err
	}
	s.throttle.Set(t, s.cfg.Now())
	return nil
}

// ThrottleState returns the throttle with the requests it counted and throttled.
func (s *Server) ThrottleState() stubkit.ThrottleState { return s.throttle.State() }

// throttleGate counts a request of the class, delays it and, when the throttle says so, answers it with the rate-limit
// response. It reports true when the request goes no further.
func (s *Server) throttleGate(w http.ResponseWriter, r *http.Request, class string) bool {
	return s.throttle.Gate(w, r, class, s.cfg.Now(), nil, func(w http.ResponseWriter, status int, _ stubkit.Throttle) {
		writeText(w, status, "rate limit exceeded")
	})
}
