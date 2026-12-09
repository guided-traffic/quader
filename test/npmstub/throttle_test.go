package npmstub

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The throttle's modes, schedules and delays are test/stubkit's and tested there; these tests carry R-REPO-059 for what the npm
// stub adds: the throttle in its Mode, its classes and its control API.

func (f *fixture) setThrottle(t stubkit.Throttle) {
	f.t.Helper()
	if err := f.stub.SetMode(Mode{Throttle: &t}); err != nil {
		f.t.Fatal(err)
	}
}

func TestThrottleOfTheReplicationHostOnly(t *testing.T) {
	// R-REPO-059: the replication requests are a class of their own.
	f := newFixture(t, Config{})
	f.setThrottle(stubkit.Throttle{Mode: stubkit.ThrottleTooManyRequests, Class: KindReplication, RetryAfterSeconds: 2, Nth: 1, Count: 5})
	if st := f.status("/-/ping"); st != 200 {
		t.Fatalf("registry host: %d", st)
	}
	r := f.repl("/")
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") != "2" {
		t.Fatalf("replication host: %d", r.status)
	}
	// A throttled request is counted and logged like any other.
	if n := f.stub.Counts().Requests(http.MethodGet, "/"); n != 1 || len(f.stub.Replications()) != 1 {
		t.Fatalf("%d counted, %d logged", n, len(f.stub.Replications()))
	}
	if n := f.stub.Throttled(); n != 1 {
		t.Fatalf("throttled %d", n)
	}
}

func TestThrottleIsSetOverTheControlAPI(t *testing.T) {
	// R-REPO-059: the control API switches it, and refuses what it does not implement.
	f := newFixture(t, Config{ControlToken: "tok"})
	auth := map[string]string{"Authorization": "Bearer tok"}
	set := func(body string) int {
		return f.do(http.MethodPost, "/-/stub/mode", auth, strings.NewReader(body)).status
	}
	if st := set(`{"throttle":{"mode":"429","retry_after_seconds":9,"nth":1}}`); st != 200 {
		t.Fatalf("set: %d", st)
	}
	if r := f.get("/-/ping", "Authorization", ""); r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") != "9" {
		t.Fatalf("throttled: %d", r.status)
	}
	if st := f.status("/-/ping"); st != 200 {
		t.Fatalf("the second request: %d", st)
	}
	for _, bad := range []string{
		`{"throttle":{"mode":"418"}}`, `{"throttle":{"mode":"429","class":"nope"}}`, `{"throttle":{"mode":"429","nth":-1}}`,
		`{"throttle":{"mode":"429","for_ms":99999999}}`, `{"throttle":{"unknown":1}}`,
	} {
		if st := set(bad); st != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, st)
		}
	}
	if st := set(`{}`); st != 200 {
		t.Fatalf("clear: %d", st)
	}
	if st := f.status("/-/ping"); st != 200 {
		t.Fatalf("after clearing: %d", st)
	}
}
