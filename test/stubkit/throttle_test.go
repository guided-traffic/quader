package stubkit

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The throttle of the counting stubs (R-REPO-059) in the answers that the mirror's throttling (R-REPO-054) recognizes, against a
// handler that gates every request with the class of its query and answers 200 behind the gate.

var testRules = ThrottleRules{Modes: []string{"429-own"}, Classes: []string{"index", "blob"}, MaxDelay: 2 * time.Second}

type rig struct {
	t    *testing.T
	th   *Throttler
	now  time.Time
	srv  *httptest.Server
	skip func(Throttle) bool
}

func newRig(t *testing.T) *rig {
	t.Helper()
	g := &rig{t: t, th: &Throttler{}, now: time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := func(w http.ResponseWriter, status int, _ Throttle) { http.Error(w, "rate limit exceeded", status) }
		if g.th.Gate(w, r, r.URL.Query().Get("class"), g.now, g.skip, write) {
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *rig) set(th Throttle) {
	g.t.Helper()
	if err := th.Validate(testRules); err != nil {
		g.t.Fatal(err)
	}
	g.th.Set(th, g.now)
}

// get sends a request of the class and returns its status.
func (g *rig) get(class string) int {
	g.t.Helper()
	res, err := http.Get(g.srv.URL + "/?class=" + class)
	if err != nil {
		g.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func (g *rig) statuses(n int, class string) []int {
	var out []int
	for range n {
		out = append(out, g.get(class))
	}
	return out
}

func TestR_REPO_059_ThrottleModesAnswerWithTheirHeadersAndBodies(t *testing.T) {
	now := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	reset := strconv.FormatInt(now.Add(7*time.Second).Unix(), 10)
	for _, tc := range []struct {
		mode   string
		status int
		header map[string]string
	}{
		{ThrottleTooManyRequests, 429, map[string]string{"Retry-After": "7"}},
		{ThrottleTooManyRequestsDate, 429, map[string]string{"Retry-After": now.Add(7 * time.Second).Format(http.TimeFormat)}},
		{ThrottleUnavailable, 503, map[string]string{"Retry-After": "7"}},
		{ThrottleSlowDown, 503, map[string]string{"Retry-After": "", "Content-Type": "application/xml"}},
		{ThrottleQuota403, 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset, "Retry-After": ""}},
		{ThrottleQuota429, 429, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset, "Retry-After": ""}},
		// a mode of the stub's own: status 429, the headers are the stub's write's
		{"429-own", 429, map[string]string{"Retry-After": "", "X-RateLimit-Remaining": ""}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			rec := httptest.NewRecorder()
			var wrote int
			Answer(rec, Throttle{Mode: tc.mode, RetryAfterSeconds: 7}, now, func(status int) { wrote = status; rec.WriteHeader(status) })
			if rec.Code != tc.status {
				t.Errorf("status %d, want %d", rec.Code, tc.status)
			}
			for k, v := range tc.header {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s %q, want %q", k, got, v)
				}
			}
			if tc.mode == ThrottleSlowDown {
				if rec.Body.String() != SlowDownBody || wrote != 0 {
					t.Errorf("SlowDown: body %q, the stub's write called with %d", rec.Body, wrote)
				}
			} else if wrote != tc.status {
				t.Errorf("the stub's write got %d", wrote)
			}
		})
	}
	// A quota without a wait names no reset.
	rec := httptest.NewRecorder()
	Answer(rec, Throttle{Mode: ThrottleQuota403}, now, rec.WriteHeader)
	if rec.Code != 403 || rec.Header().Get("X-RateLimit-Remaining") != "0" || rec.Header().Get("X-RateLimit-Reset") != "" {
		t.Errorf("a quota without a reset: %d %v", rec.Code, rec.Header())
	}
}

func TestR_REPO_059_TheNthRequestIsThrottledAndTheOthersPass(t *testing.T) {
	g := newRig(t)
	g.set(Throttle{Mode: ThrottleTooManyRequests, RetryAfterSeconds: 1, Nth: 3, Count: 2})
	if got, want := g.statuses(6, ""), []int{200, 200, 429, 429, 200, 200}; !slices.Equal(got, want) {
		t.Fatalf("statuses %v, want %v", got, want)
	}
	if st := g.th.State(); st.Seen != 6 || st.Throttled != 2 {
		t.Errorf("%+v", st)
	}
	// Setting the throttle again restarts the count.
	g.set(Throttle{Mode: ThrottleTooManyRequests, Nth: 1})
	if got := g.statuses(2, ""); !slices.Equal(got, []int{429, 200}) {
		t.Errorf("statuses %v", got)
	}
	// A negative count throttles from the n-th on.
	g.set(Throttle{Mode: ThrottleUnavailable, Nth: 2, Count: -1})
	if got := g.statuses(3, ""); !slices.Equal(got, []int{200, 503, 503}) {
		t.Errorf("statuses %v", got)
	}
}

func TestR_REPO_059_APeriodThrottlesEveryRequestUntilItEnds(t *testing.T) {
	g := newRig(t)
	// Without Nth the period runs from the moment the throttle was set.
	g.set(Throttle{Mode: ThrottleSlowDown, ForMS: 5000})
	g.now = g.now.Add(4999 * time.Millisecond)
	inside := g.get("")
	g.now = g.now.Add(2 * time.Millisecond)
	if after := g.get(""); inside != 503 || after != 200 {
		t.Errorf("statuses %d %d", inside, after)
	}
	// With Nth it runs from the n-th request: the requests before it pass, however long after the throttle was set it comes.
	g.set(Throttle{Mode: ThrottleTooManyRequests, Nth: 2, ForMS: 5000})
	first := g.get("")
	g.now = g.now.Add(time.Hour)
	nth := g.get("")
	g.now = g.now.Add(4999 * time.Millisecond)
	inside = g.get("")
	g.now = g.now.Add(2 * time.Millisecond)
	if after := g.get(""); first != 200 || nth != 429 || inside != 429 || after != 200 {
		t.Errorf("statuses %d %d %d %d", first, nth, inside, after)
	}
}

func TestR_REPO_059_WithoutAScheduleEveryRequestIsThrottledUntilTheSwitchIsCleared(t *testing.T) {
	g := newRig(t)
	g.set(Throttle{Mode: ThrottleTooManyRequests, RetryAfterSeconds: 1})
	if got := g.statuses(3, ""); !slices.Equal(got, []int{429, 429, 429}) {
		t.Fatalf("statuses %v", got)
	}
	g.th.Clear()
	if s := g.get(""); s != 200 {
		t.Errorf("after clearing: %d", s)
	}
	if st := g.th.State(); st != (ThrottleState{}) {
		t.Errorf("after clearing: %+v", st)
	}
}

// A class narrows what is counted and throttled; a request the stub's skip names is neither (Docker Hub's HEAD, ocistub).
func TestR_REPO_059_AClassAndTheStubsSkipNarrowWhatIsCounted(t *testing.T) {
	g := newRig(t)
	g.set(Throttle{Mode: ThrottleTooManyRequests, Class: "index", Nth: 2})
	if got := g.statuses(2, "blob"); !slices.Equal(got, []int{200, 200}) {
		t.Errorf("another class: %v", got)
	}
	if got := g.statuses(3, "index"); !slices.Equal(got, []int{200, 429, 200}) {
		t.Errorf("the class: %v", got)
	}
	if st := g.th.State(); st.Seen != 3 || st.Throttled != 1 {
		t.Errorf("%+v", st)
	}
	g.skip = func(t Throttle) bool { return t.Mode == "429-own" }
	g.set(Throttle{Mode: "429-own"})
	if s := g.get(""); s != 200 || g.th.State().Seen != 0 {
		t.Errorf("skipped: %d, %+v", s, g.th.State())
	}
}

func TestR_REPO_059_ADelayHoldsEveryResponseWhileTheSwitchIsSet(t *testing.T) {
	g := newRig(t)
	g.set(Throttle{DelayMS: 120})
	start := time.Now()
	if s := g.get(""); s != 200 || time.Since(start) < 120*time.Millisecond {
		t.Errorf("status %d after %v", s, time.Since(start))
	}
	if st := g.th.State(); st.Seen != 1 || st.Throttled != 0 {
		t.Errorf("%+v", st)
	}
	// A delay with a mode: the throttled answer is delayed too.
	g.set(Throttle{Mode: ThrottleTooManyRequests, DelayMS: 120})
	start = time.Now()
	if s := g.get(""); s != 429 || time.Since(start) < 120*time.Millisecond {
		t.Errorf("status %d after %v", s, time.Since(start))
	}
}

func TestR_REPO_059_ThrottleValidation(t *testing.T) {
	for name, th := range map[string]Throttle{
		"unknown mode":       {Mode: "418"},
		"unknown class":      {Mode: ThrottleTooManyRequests, Class: "nope"},
		"negative retry":     {Mode: ThrottleTooManyRequests, RetryAfterSeconds: -1},
		"too long a retry":   {Mode: ThrottleTooManyRequests, RetryAfterSeconds: MaxThrottleSeconds + 1},
		"negative delay":     {DelayMS: -1},
		"unbounded delay":    {DelayMS: int(testRules.MaxDelay/time.Millisecond) + 1},
		"unbounded period":   {Mode: ThrottleTooManyRequests, ForMS: MaxThrottleSeconds*1000 + 1},
		"negative nth":       {Mode: ThrottleTooManyRequests, Nth: -1},
		"negative period ms": {Mode: ThrottleTooManyRequests, ForMS: -1},
	} {
		if err := th.Validate(testRules); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, th := range []Throttle{{}, {Mode: "429-own", Class: "blob", Nth: 2, ForMS: 10}, {Mode: ThrottleQuota429, Count: -1}} {
		if err := th.Validate(testRules); err != nil {
			t.Errorf("%+v: %v", th, err)
		}
	}
	if err := (Throttle{Mode: ThrottleTooManyRequests, Class: "index"}).Validate(ThrottleRules{}); err == nil || !strings.Contains(err.Error(), "class") {
		t.Errorf("a class on a stub without classes: %v", err)
	}
}

// TestR_REPO_054_ALowQuotaIsSaidOnTheStubsOwnAnswer: the mode that says the limit is almost used up adds its headers and lets the stub
// answer.
func TestR_REPO_054_ALowQuotaIsSaidOnTheStubsOwnAnswer(t *testing.T) {
	th := Throttle{Mode: ThrottleQuotaLow, Nth: 1, RetryAfterSeconds: 3}
	if err := th.Validate(ThrottleRules{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	var st Throttler
	st.Set(th, now)
	rec := httptest.NewRecorder()
	answered := st.Gate(rec, httptest.NewRequest(http.MethodGet, "/", nil), "", now, nil, func(http.ResponseWriter, int, Throttle) {
		t.Error("the stub's error was written")
	})
	h := rec.Header()
	if answered || h.Get("RateLimit-Limit") != "100" || h.Get("RateLimit-Remaining") != "5" || h.Get("RateLimit-Reset") != "3" {
		t.Errorf("answered %v, headers %v", answered, h)
	}
}
