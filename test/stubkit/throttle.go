// Package stubkit holds what the counting test upstreams (test/npmstub, nugetstub, ocistub, debstub, ansiblestub) share: the
// throttle that answers like an upstream that limits the request rate (R-REPO-054, R-REPO-059) and the counter of the requests
// open at once (R-REPO-055). A stub keeps its routes, its classes of request, its error format and its control API; it calls
// Throttler.Gate in front of its routes and InflightCounter.Enter around a counted request.
package stubkit

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A throttle answers requests with a rate-limit response, chosen by Mode, either for the n-th request counted from the moment
// the throttle was set (Nth, with Count of them in a row, or every request for ForMS from the n-th) or for a period from the
// moment it was set (ForMS alone). Class narrows the requests that are counted and throttled to one class of the stub. A delay
// per response applies to every counted request while the throttle is set, throttled or not. A stub's control API is never
// throttled or counted.

// Throttle modes: the answer of a throttled request.
const (
	// ThrottleTooManyRequests answers 429 with Retry-After in seconds (RetryAfterSeconds).
	ThrottleTooManyRequests = "429"
	// ThrottleTooManyRequestsDate answers 429 with Retry-After as an HTTP date, RetryAfterSeconds from now.
	ThrottleTooManyRequestsDate = "429-date"
	// ThrottleUnavailable answers 503 with Retry-After in seconds.
	ThrottleUnavailable = "503"
	// ThrottleSlowDown answers 503 with the body an object store sends, <Error><Code>SlowDown</Code>..., and no Retry-After.
	ThrottleSlowDown = "503-slowdown"
	// ThrottleQuota403 answers 403 with X-RateLimit-Remaining: 0 and X-RateLimit-Reset, the time in seconds since the epoch
	// that is RetryAfterSeconds from now (left out when RetryAfterSeconds is 0).
	ThrottleQuota403 = "403-quota"
	// ThrottleQuota429 answers 429 with X-RateLimit-Remaining: 0, X-RateLimit-Reset as above and no Retry-After.
	ThrottleQuota429 = "429-quota"
	// ThrottleQuotaLow answers the request as the stub always does, with RateLimit-Limit: 100, RateLimit-Remaining: 5 and
	// RateLimit-Reset, RetryAfterSeconds (left out when it is 0): an upstream that says its limit is almost used up.
	ThrottleQuotaLow = "200-quota-low"
)

// SlowDownBody is the body of ThrottleSlowDown: what an S3-compatible store answers when its request rate is exceeded.
const SlowDownBody = `<Error><Code>SlowDown</Code><Message>Please reduce your request rate.</Message></Error>`

// MaxThrottleSeconds bounds RetryAfterSeconds and ForMS, so that a throttle forgotten by a test ends.
const MaxThrottleSeconds = 3600

var throttleModes = []string{ThrottleTooManyRequests, ThrottleTooManyRequestsDate, ThrottleUnavailable, ThrottleSlowDown, ThrottleQuota403, ThrottleQuota429, ThrottleQuotaLow}

// Throttle is the throttling switch. The zero value throttles nothing and delays nothing.
type Throttle struct {
	// Mode is one of the Throttle constants or a mode of the stub's own; empty: no request is throttled (the delay still applies).
	Mode string `json:"mode,omitempty"`
	// Class limits the throttle to the requests of one class of the stub; empty: every request.
	Class string `json:"class,omitempty"`
	// RetryAfterSeconds is the wait the answer names (Retry-After, or the reset header of the quota modes).
	RetryAfterSeconds int `json:"retry_after_seconds,omitempty"`
	// Nth throttles the n-th request counted from the moment the throttle was set (1 is the next one), and Count of them in a
	// row (0 or 1: only that one, a negative Count: every request from there on), or with ForMS every request for ForMS from it.
	Nth   int `json:"nth,omitempty"`
	Count int `json:"count,omitempty"`
	// ForMS throttles every request for this many milliseconds: from the Nth request, or without Nth from the moment the
	// throttle was set. With neither Nth nor ForMS every request is throttled until the throttle is cleared.
	ForMS int `json:"for_ms,omitempty"`
	// DelayMS delays every counted response by this long while the throttle is set.
	DelayMS int `json:"delay_ms,omitempty"`
}

// ThrottleRules are what a stub accepts of a Throttle beyond the common modes.
type ThrottleRules struct {
	// Modes are the stub's own modes beside the Throttle constants; Throttler.Gate answers them with status 429 and leaves
	// the rest to the stub's write.
	Modes []string
	// Classes are the classes Class may name; none: the stub has no classes and a throttle names none.
	Classes []string
	// MaxDelay bounds DelayMS.
	MaxDelay time.Duration
}

// Validate rejects a throttle the stub does not implement.
func (t Throttle) Validate(r ThrottleRules) error {
	modes := append(slices.Clone(throttleModes), r.Modes...)
	if t.Mode != "" && !slices.Contains(modes, t.Mode) {
		return fmt.Errorf("throttle mode %q: want one of %s", t.Mode, strings.Join(modes, ", "))
	}
	if t.Class != "" && !slices.Contains(r.Classes, t.Class) {
		return fmt.Errorf("throttle class %q: want one of %q", t.Class, r.Classes)
	}
	if t.RetryAfterSeconds < 0 || t.RetryAfterSeconds > MaxThrottleSeconds {
		return fmt.Errorf("retry_after_seconds %d out of range", t.RetryAfterSeconds)
	}
	if t.ForMS < 0 || t.ForMS > MaxThrottleSeconds*1000 || t.DelayMS < 0 || t.DelayMS > int(r.MaxDelay/time.Millisecond) {
		return fmt.Errorf("for_ms %d or delay_ms %d out of range", t.ForMS, t.DelayMS)
	}
	if t.Nth < 0 {
		return fmt.Errorf("nth %d is negative", t.Nth)
	}
	return nil
}

// ThrottleState is the throttle with the requests counted since it was set and the answers it gave (GET /-/stub/throttle).
type ThrottleState struct {
	Throttle  Throttle `json:"throttle"`
	Seen      int      `json:"seen"`
	Throttled int      `json:"throttled"`
}

// Throttler is the throttle of one stub with its own lock, so that the gate does not take the stub's. Its zero value throttles
// nothing.
type Throttler struct {
	mu        sync.Mutex
	set       Throttle
	from      time.Time // the start of ForMS: when the throttle was set, or the Nth request
	seen      int
	throttled int
}

// Set replaces the throttle and restarts its count and period; the zero Throttle clears it. The stub validates t first.
func (st *Throttler) Set(t Throttle, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.set, st.from, st.seen, st.throttled = t, now, 0, 0
}

// Clear removes the throttle and its counts.
func (st *Throttler) Clear() { st.Set(Throttle{}, time.Time{}) }

// State returns the throttle with the requests it counted and throttled.
func (st *Throttler) State() ThrottleState {
	st.mu.Lock()
	defer st.mu.Unlock()
	return ThrottleState{Throttle: st.set, Seen: st.seen, Throttled: st.throttled}
}

// Gate counts a request of the class, delays it and, when the throttle says so, answers it: the headers of the mode (Answer),
// then write for the status line and the body in the stub's error format; ThrottleQuotaLow adds its headers only. skip, when not nil, names a request the throttle
// neither counts nor throttles. Gate reports true when the request goes no further: answered, or its client left during the delay.
func (st *Throttler) Gate(w http.ResponseWriter, r *http.Request, class string, now time.Time, skip func(Throttle) bool, write func(w http.ResponseWriter, status int, t Throttle)) bool {
	st.mu.Lock()
	t := st.set
	if t == (Throttle{}) || t.Class != "" && t.Class != class || skip != nil && skip(t) {
		st.mu.Unlock()
		return false
	}
	st.seen++
	hit := t.Mode != "" && st.applies(now)
	if hit {
		st.throttled++
	}
	st.mu.Unlock()

	if t.DelayMS > 0 {
		select {
		case <-time.After(time.Duration(t.DelayMS) * time.Millisecond):
		case <-r.Context().Done():
			return true
		}
	}
	if !hit {
		return false
	}
	if t.Mode == ThrottleQuotaLow {
		h := w.Header()
		h.Set("RateLimit-Limit", "100")
		h.Set("RateLimit-Remaining", "5")
		if t.RetryAfterSeconds > 0 {
			h.Set("RateLimit-Reset", strconv.Itoa(t.RetryAfterSeconds))
		}
		return false
	}
	Answer(w, t, now, func(status int) { write(w, status, t) })
	return true
}

// applies reports whether the request just counted is throttled; the caller holds st.mu.
func (st *Throttler) applies(now time.Time) bool {
	t, n := st.set, st.seen
	if t.Nth > 0 {
		if n < t.Nth {
			return false
		}
		if t.ForMS == 0 {
			return t.Count < 0 || n < t.Nth+max(t.Count, 1)
		}
		if n == t.Nth {
			st.from = now
		}
	}
	if t.ForMS > 0 {
		return now.Sub(st.from) < time.Duration(t.ForMS)*time.Millisecond
	}
	return true
}

// Answer writes the rate-limit answer of the throttle's mode: its headers, then body(status) for the status line and the body,
// which is the stub's error format. ThrottleSlowDown writes the object store's body itself; a mode of the stub's own gets
// status 429 and no header.
func Answer(w http.ResponseWriter, t Throttle, now time.Time, body func(status int)) {
	h := w.Header()
	wait := time.Duration(t.RetryAfterSeconds) * time.Second
	status := http.StatusTooManyRequests
	switch t.Mode {
	case ThrottleTooManyRequests:
		h.Set("Retry-After", strconv.Itoa(t.RetryAfterSeconds))
	case ThrottleUnavailable:
		h.Set("Retry-After", strconv.Itoa(t.RetryAfterSeconds))
		status = http.StatusServiceUnavailable
	case ThrottleTooManyRequestsDate:
		h.Set("Retry-After", now.Add(wait).UTC().Format(http.TimeFormat))
	case ThrottleSlowDown:
		h.Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(SlowDownBody))
		return
	case ThrottleQuota403, ThrottleQuota429:
		h.Set("X-RateLimit-Remaining", "0")
		if t.RetryAfterSeconds > 0 {
			h.Set("X-RateLimit-Reset", strconv.FormatInt(now.Add(wait).Unix(), 10))
		}
		if t.Mode == ThrottleQuota403 {
			status = http.StatusForbidden
		}
	}
	body(status)
}
