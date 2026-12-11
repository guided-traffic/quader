package hfstub

import (
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The classes of request a throttle names (stubkit.Throttle.Class): the Hub's two rate-limit buckets and the CDN.
const (
	ClassAPI       = "api"       // the routes below /api/ but resolve-cache
	ClassResolvers = "resolvers" // resolve and resolve-cache
	ClassCDN       = "cdn"
)

// ThrottleRateLimit is the stub's own mode: 429 with the Hub's RateLimit field, r=0 and the throttle's RetryAfterSeconds as t, and no
// Retry-After [NV: whether the Hub sends one] (R-REPO-078 rule 4 reads t).
const ThrottleRateLimit = "ratelimit"

// MaxDelay bounds a throttle's delay per response.
const MaxDelay = 2 * time.Minute

var throttleRules = stubkit.ThrottleRules{Modes: []string{ThrottleRateLimit}, Classes: []string{ClassAPI, ClassResolvers, ClassCDN}, MaxDelay: MaxDelay}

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
