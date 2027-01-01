package proxy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-REPO-029, Q-REPO-219730: a circuit that a 429 opened says that the upstream asked for a pause, one that failures opened says that they
// did. Unit tier: a loopback upstream of a few requests, and the state of a circuit set by the test; milliseconds.

func TestR_REPO_029_AfterA429TheUpstreamIsNotCalledOffline(t *testing.T) {
	var asked atomic.Int32
	w := newQueryWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		rw.Header().Set("Retry-After", "30")
		rw.WriteHeader(http.StatusTooManyRequests)
	})
	if code := w.query(t, "one"); code != errs.CodeUpstreamRateLimited {
		t.Fatalf("the 429 itself: %s", code)
	}
	if code := w.query(t, "two"); code != "upstream_pause" || asked.Load() != 1 {
		t.Errorf("another search during the pause: %s, %d requests; want upstream_pause and no second one", code, asked.Load())
	}
}

// The repository's circuit says the same of a file: to a client with the time that is left, to a background request as a wait whose
// failure is no limit of the queue.
func TestR_REPO_029_AFileDuringThePauseIsAnsweredWithItsReason(t *testing.T) {
	for _, tc := range []struct {
		name, code, wait string
		paused           bool
	}{
		{"a 429 opened it", errs.CodeUpstreamPause, WaitUpstreamPause, true},
		{"failures opened it", errs.CodeUpstreamAssumedOffline, WaitCircuitOpen, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newRefusedWorld(t)
			w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, paused: tc.paused, openUntil: w.now.Add(20 * time.Second)})
			res, _ := w.e.collapse(t.Context(), w.artifact("pkg/a.tgz"), &reqState{role: roleLeader, get: true})
			ee, ok := errs.As(res.err)
			if !ok || ee.Kind != errs.Unavailable || ee.Code != tc.code || ee.RetryAfter != 20*time.Second || strings.Contains(ee.Detail, "repeated failures") == tc.paused {
				t.Errorf("a client: %v, retry after %v; want 503 %s for the time that is left", res.err, ee.RetryAfter, tc.code)
			}
			rq := w.artifact("pkg/b.tgz")
			rq.Priority, rq.Ceiling = PriorityBackground, 1
			_, err := w.e.Fill(t.Context(), rq)
			var wait *BackgroundWait
			if !errors.As(err, &wait) || wait.Reason != tc.wait {
				t.Fatalf("a background request: %v, want the wait %s", err, tc.wait)
			}
			if f := Describe(t.Context(), err); f.Class != remotecuration.ClassCircuitOpen || f.Side != remotecuration.SideQuader || f.Code != tc.wait {
				t.Errorf("its failure: %s, side %s, code %s; want circuit_open, quader, %s", f.Class, f.Side, f.Code, tc.wait)
			}
			w.wantGets(t, 0, "an open circuit")
		})
	}
}

// Describe says of an attempt Quader itself held back that it was Quader (R-CUR-034).
func TestR_CUR_034_APreemptionIsQuadersAndNamesNoUpstream(t *testing.T) {
	f := Describe(context.Background(), ErrPreempted)
	if f.Class != remotecuration.ClassInternal || f.Side != remotecuration.SideQuader || f.Step != remotecuration.StepRequest || f.Code != "preempted" {
		t.Errorf("%s, side %s, step %s, code %s; want internal, quader, request, preempted", f.Class, f.Side, f.Step, f.Code)
	}
	if f.Recourse(false) != remotecuration.RetryMayPass || strings.Contains(strings.ToLower(f.Detail+f.What()), "upstream") {
		t.Errorf("recourse %s, %q, %q", f.Recourse(false), f.Detail, f.What())
	}
	if got := Describe(context.Background(), &BackgroundWait{Reason: WaitServerBusy, After: time.Second}).Detail; !strings.Contains(got, "no memory free") {
		t.Errorf("a full memory says %q", got)
	}
}
