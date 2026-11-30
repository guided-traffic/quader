package drainsample

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The files of testdata are the lines of drained pods' logs that the rule reads, from 2.6 s before the readiness flip to 20 s
// after it, out of the CI artifacts (a request line keeps only time, log, listener and duration_ms, with their values):
// push-37f452012-* of e2e (push) in Test and Release run 46312963994 (TestE14Drain), nightly-1129-drain-e-* of e2e (drain-load-e)
// in the nightly 46251758976, push-d280e0d0b-api of e2e (push) in run 46327905382.

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func read(t *testing.T, log string) (Sample, bool, string) {
	t.Helper()
	s, ok, why, err := Read(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	return s, ok, why
}

// without drops the request lines stamped in [from, to).
func without(t *testing.T, log string, from, to time.Time) string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(log, "\n") {
		var r struct {
			Time time.Time `json:"time"`
			Log  string    `json:"log"`
		}
		if json.Unmarshal([]byte(l), &r) == nil && r.Log == "request" && !r.Time.Before(from) && r.Time.Before(to) {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func TestR_HA_059_ASteadyFlowThatStoppedBeforeTheFlipIsANegativeSample(t *testing.T) {
	for _, c := range []struct {
		file    string
		wantMS  int64
		windows []int
	}{
		// 52 requests a second until 118 ms before the flip; HAProxy disabled the pod 206 ms after its deletion, the kubelet's
		// SIGTERM came 321 ms after it.
		{"push-37f452012-api.log", -118, []int{32, 32, 25, 22}},
		// 225 requests a second until 29 ms before the flip.
		{"nightly-1129-drain-e-packages.log", -29, []int{34, 120, 130, 150}},
	} {
		s, ok, why := read(t, readFile(t, c.file))
		if !ok || !s.StoppedBeforeFlip || s.Requests != 0 || s.LastAfterFlipMS != c.wantMS {
			t.Errorf("%s: ok %v (%s), stopped before %v, %d requests after, %d ms; want a sample of %d ms stopped before the flip",
				c.file, ok, why, s.StoppedBeforeFlip, s.Requests, s.LastAfterFlipMS, c.wantMS)
		}
		if !slices.Equal(s.BeforeFlipWindows, c.windows) {
			t.Errorf("%s: requests per window before the last request %v, want %v", c.file, s.BeforeFlipWindows, c.windows)
		}
		if s.DelayMS != 15000 {
			t.Errorf("%s: delay %d ms, want 15000", c.file, s.DelayMS)
		}
	}
}

func TestR_HA_059_RequestsAfterTheFlipAreThePositiveSample(t *testing.T) {
	// The api pod of the green push of d280e0d0b: its log line was "the last of 14 requests after the readiness flip arrived 197ms".
	s, ok, why := read(t, readFile(t, "push-d280e0d0b-api.log"))
	if !ok || s.StoppedBeforeFlip || s.Requests != 14 || s.LastAfterFlipMS != 197 {
		t.Errorf("ok %v (%s), stopped before %v, %d requests, %d ms; want 14 requests after the flip, the last at 197 ms", ok, why, s.StoppedBeforeFlip, s.Requests, s.LastAfterFlipMS)
	}
}

func TestR_HA_059_APodWithoutASteadyFlowUpToTheFlipYieldsNoSample(t *testing.T) {
	api := readFile(t, "push-37f452012-api.log")
	flipAt := "2026-11-29T21:58:57.161Z"
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		name, log, why string
	}{
		// The packages pod of the same drain: 3, 1, 3 and 0 requests in the half seconds before its last one, 654 ms before the flip.
		{"a flow with a pause of a half second", readFile(t, "push-37f452012-packages.log"), "not steady"},
		// The api pod of drain-load-e: the harness's calls only, the last 590 ms before the flip and the one before 9 s earlier.
		{"a single call", readFile(t, "nightly-1129-drain-e-api.log"), "not steady"},
		// The steady api flow of the push, with its flip 1 s later: the last request 1.118 s before it.
		{"a silence of more than a second before the flip", strings.Replace(api, `"time":"`+flipAt+`","level":"INFO","msg":"shutting down"`,
			`"time":"2026-11-29T21:58:58.161Z","level":"INFO","msg":"shutting down"`, 1), "more than 1s"},
		// The same flow without its requests in the third half second before the last one (55.54 to 56.04).
		{"a half second without a request", without(t, api, at("2026-11-29T21:58:55.540Z"), at("2026-11-29T21:58:56.045Z")), "not steady"},
		{"no flip", without(t, strings.Replace(api, `"msg":"shutting down"`, `"msg":"other"`, 1), time.Time{}, time.Time{}), "no flip in the log"},
		{"no client request", without(t, api, at("2026-11-29T00:00:00Z"), at("2026-11-30T00:00:00Z")), "no client request"},
	} {
		s, ok, why := read(t, c.log)
		if ok || s.StoppedBeforeFlip || !strings.Contains(why, c.why) {
			t.Errorf("%s: ok %v, stopped before %v, %d ms, reason %q; want no sample, the reason naming %q", c.name, ok, s.StoppedBeforeFlip, s.LastAfterFlipMS, why, c.why)
		}
	}
}
