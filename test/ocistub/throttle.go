package ocistub

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/test/stubkit"
)

// Throttling: the stub as an upstream that limits the request rate, in the answers the mirror recognizes (R-REPO-054,
// R-REPO-059) and the one Docker Hub gives (R-OCI-025), with the throttle of test/stubkit: the server calls throttleGate in front
// of its routes and serveControl routes /-/stub/throttle here. Class names one of the stub's classes but ClassAll (ClassManifest
// for Docker Hub's rule that only manifest GET requests count).

// ThrottleHub answers 429 as Docker Hub does when the pull limit is used up: RateLimit-Limit and RateLimit-Remaining with a
// window ("100;w=21600", "0;w=21600"), the TOOMANYREQUESTS error and no Retry-After. Docker Hub counts GET requests, so this mode
// neither counts nor throttles a HEAD.
const ThrottleHub = "429-hub"

// Docker Hub's numbers in the answers of ThrottleHub.
const (
	HubLimit         = 100
	HubWindowSeconds = 21600
)

var throttleRules = stubkit.ThrottleRules{
	Modes:    []string{ThrottleHub},
	Classes:  slices.DeleteFunc(slices.Clone(classes), func(c string) bool { return c == ClassAll }),
	MaxDelay: MaxHang,
}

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
// response in the registry's error format. It reports true when the request goes no further.
func (s *Server) throttleGate(w http.ResponseWriter, r *http.Request, class string) bool {
	hubHead := func(t stubkit.Throttle) bool { return t.Mode == ThrottleHub && r.Method == http.MethodHead }
	return s.throttle.Gate(w, r, class, s.cfg.Now(), hubHead, func(w http.ResponseWriter, status int, t stubkit.Throttle) {
		code, message := "TOOMANYREQUESTS", "rate limit exceeded"
		switch {
		case t.Mode == ThrottleHub:
			hubHeaders(w.Header(), HubLimit, 0, HubWindowSeconds)
			message = "You have reached your pull rate limit."
		case status == http.StatusServiceUnavailable:
			code = "UNAVAILABLE"
		case status == http.StatusForbidden:
			code = "DENIED"
		}
		writeError(w, status, code, message)
	})
}

// hubHeaders sets Docker Hub's quota headers.
func hubHeaders(h http.Header, limit, remaining, window int) {
	h.Set("RateLimit-Limit", fmt.Sprintf("%d;w=%d", limit, window))
	h.Set("RateLimit-Remaining", fmt.Sprintf("%d;w=%d", remaining, window))
}
