// Package drainsample is the sample rule of R-HA-059 rule 4 (Q-HA-110, Q-HA-113): the edge's endpoint-removal time of one drained
// pod, read from the pod's own log. It has no build tag so that the rule is unit-tested without a cluster; the drain tests of
// test/e2e apply it to the log streams of the pods they evict.
//
// The line "shutting down" is the readiness flip (the process sets the drain state right after it), the line "draining" carries the
// delay the pod waits, and every "log":"request" line of a client listener (not ops, the kubelet's probes) is a request whose
// arrival is its stamp minus its duration_ms. Every time comes from the pod's clock.
//
// A pod yields a sample in two ways:
//
//   - Requests arrived after the flip: the sample is the arrival of the last of them, counted from the flip.
//   - None arrived after the flip, but the client flow was steady up to the last request before it and that request came at most
//     [Silence] before the flip: the edge had stopped sending before the pod's SIGTERM (HAProxy Ingress takes a pod out on its
//     deletion, the kubelet signals later). The sample is the distance of that request before the flip, negative. "Steady" is
//     at least one request in each of the [Windows] windows of [Window] that end at that request.
//
// Any other pod (no flip, no client request, a flow that was not steady or that ended more than [Silence] before the flip) yields
// none, with the reason.
package drainsample

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// Window and Windows define a steady flow: a request in each of the four half seconds before the last request, at least two
	// requests a second for 2 s without a pause of a second. The half second is the bucket of the samples; 2 s is about ten times
	// the edge's removal times measured on the CI runners (0.15 to 0.25 s for api). At two requests a second, a drain delay of 5 s
	// (the default) without a request has a chance of e^-10 while the edge still sends, so the silence after the flip is the edge's.
	Window  = 500 * time.Millisecond
	Windows = 4
	// Silence is the second of silence the drain delay must leave after the last request (Q-HA-113), and the longest time
	// before the flip the last request of a steady flow may have come for the pod to yield a negative sample: the stops before the
	// flip measured on 2026-11-29 were 30 and 118 ms, and a longer silence cannot be told from a pause of the load. The bound is
	// not derived from the pod's rate: the lead of the edge over the kubelet is hundreds of milliseconds at any rate, and a bound of
	// a few intervals would refuse the fast pods (7 intervals at 1,000 requests a second are 7 ms).
	Silence = time.Second
)

// Sample is the measurement of one evicted pod.
type Sample struct {
	Pod  string `json:"pod"`
	Role string `json:"role"`
	// FlippedAt is the pod's "shutting down" line: the readiness flip.
	FlippedAt time.Time `json:"flipped_at"`
	// DelayMS is the drain delay the pod logged ("draining"); 0 when it logged none.
	DelayMS int64 `json:"delay_ms"`
	// Requests is the number of requests of the client listeners that arrived after the flip.
	Requests int `json:"requests_after_flip"`
	// LastAfterFlipMS is the endpoint-removal time seen from the pod: the arrival of the last request after the flip, counted from
	// the flip, or, for a pod that stopped before the flip, the distance of the last request before it, negative.
	LastAfterFlipMS int64 `json:"last_request_after_flip_ms"`
	// StoppedBeforeFlip says the edge stopped sending before the flip: a steady flow, no request after the flip.
	StoppedBeforeFlip bool `json:"stopped_before_flip"`
	// BeforeFlipWindows counts the requests in each window that ends at the last request before the flip, the nearest first.
	BeforeFlipWindows []int `json:"requests_per_window_before_flip,omitempty"`
	// Buckets counts the arrivals after the flip per half second, "0.0" being the first half second.
	Buckets map[string]int `json:"requests_per_half_second"`
}

// Read reads one pod's log. ok is false when the pod yields no sample, why says the reason then.
func Read(r io.Reader) (s Sample, ok bool, why string, err error) {
	var arrivals []time.Time
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.Contains(line, `"msg":"shutting down"`):
			var l struct {
				Time time.Time `json:"time"`
				Role string    `json:"role"`
				Pod  string    `json:"replica"`
			}
			if json.Unmarshal([]byte(line), &l) == nil && s.FlippedAt.IsZero() {
				s.FlippedAt, s.Role, s.Pod = l.Time, l.Role, l.Pod
			}
		case strings.Contains(line, `"msg":"draining"`):
			var l struct {
				Delay string `json:"delay"`
			}
			if json.Unmarshal([]byte(line), &l) == nil {
				if d, perr := time.ParseDuration(l.Delay); perr == nil {
					s.DelayMS = d.Milliseconds()
				}
			}
		case strings.Contains(line, `"log":"request"`):
			var l struct {
				Time     time.Time `json:"time"`
				Listener string    `json:"listener"`
				Duration float64   `json:"duration_ms"`
			}
			if json.Unmarshal([]byte(line), &l) != nil || l.Listener == "ops" {
				continue
			}
			arrivals = append(arrivals, l.Time.Add(-time.Duration(l.Duration*float64(time.Millisecond))))
		}
	}
	if err := sc.Err(); err != nil {
		return s, false, "", err
	}
	if s.FlippedAt.IsZero() {
		return s, false, "no flip in the log", nil
	}
	if len(arrivals) == 0 {
		return s, false, "no client request", nil
	}
	s.Buckets = map[string]int{}
	var last, lastBefore time.Time
	for _, a := range arrivals {
		d := a.Sub(s.FlippedAt)
		if d < 0 {
			if a.After(lastBefore) {
				lastBefore = a
			}
			continue
		}
		s.Requests++
		s.Buckets[fmt.Sprintf("%.1f", float64(d/(500*time.Millisecond))/2)]++
		if a.After(last) {
			last = a
		}
	}
	if s.Requests > 0 {
		s.LastAfterFlipMS = last.Sub(s.FlippedAt).Milliseconds()
		return s, true, "", nil
	}
	return stoppedBefore(s, arrivals, lastBefore)
}

// stoppedBefore judges a pod without a request after the flip: a steady flow up to lastBefore, at most Silence before the flip,
// is a negative sample.
func stoppedBefore(s Sample, arrivals []time.Time, lastBefore time.Time) (Sample, bool, string, error) {
	gap := s.FlippedAt.Sub(lastBefore)
	s.BeforeFlipWindows = make([]int, Windows)
	for _, a := range arrivals {
		back := lastBefore.Sub(a) // 0 for the last request itself
		if back < 0 || back >= Windows*Window {
			continue
		}
		s.BeforeFlipWindows[back/Window]++
	}
	if gap > Silence {
		return s, false, fmt.Sprintf("no request after the flip; the last came %dms before it, more than %s", gap.Milliseconds(), Silence), nil
	}
	for _, n := range s.BeforeFlipWindows {
		if n == 0 {
			return s, false, fmt.Sprintf("no request after the flip; the last came %dms before it, after a flow that was not steady (requests per %s before it: %v)",
				gap.Milliseconds(), Window, s.BeforeFlipWindows), nil
		}
	}
	s.StoppedBeforeFlip = true
	s.LastAfterFlipMS = -gap.Milliseconds()
	return s, true, "", nil
}
