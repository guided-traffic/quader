package upstream

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// A rate limit keeps the headers that say the limit and no other (remote-curation.md R-CUR-011, Q-CUR-174): the standard ones and the
// X-RateLimit family, each cut to 200 bytes; a registry's own header, which can name the caller's address, is dropped.
func TestR_CUR_011_ARateLimitKeepsOnlyTheHeadersOfTheLimit(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "21600")
	h.Set("RateLimit-Limit", "100;w=3600")
	h.Set("RateLimit-Remaining", "0;w=3600")
	h.Set("X-RateLimit-Reset", strings.Repeat("9", 300))
	h.Set("Docker-RateLimit-Source", "203.0.113.7")
	h.Set("Content-Type", "application/json")
	rl, ok := RateLimitOf(http.StatusTooManyRequests, h, nil, time.Unix(1_793_786_400, 0))
	if !ok {
		t.Fatal("a 429 is a rate limit")
	}
	if len(rl.Headers) != 4 || rl.Headers["Retry-After"] != "21600" || rl.Headers["RateLimit-Remaining"] != "0;w=3600" ||
		len(rl.Headers["X-RateLimit-Reset"]) != 200 || rl.ContentType != "application/json" {
		t.Fatalf("headers %v, type %q", rl.Headers, rl.ContentType)
	}
	if _, kept := rl.Headers["Docker-RateLimit-Source"]; kept {
		t.Fatal("a registry's own header that names an address is kept")
	}
	if LimitHeaders(http.Header{"Content-Type": {"text/plain"}}) != nil {
		t.Fatal("an answer without a header of the limit keeps some")
	}
}

// The wait of a rate limit is read from the parameter t of the structured field RateLimit too, as huggingface.co sends it, and
// Retry-After wins where both are present (R-REPO-078 rule 4, Q-REPO-513). Unit tier, microseconds, no data.
func TestR_REPO_078_TheWaitOfARateLimitIsReadFromTheFieldRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		retry, rl string
		wait      time.Duration
		hinted    bool
	}{
		{"the Hub's field alone", "", `"resolvers";r=0;t=135`, 135 * time.Second, true},
		{"Retry-After beside it wins", "10", `"resolvers";r=0;t=135`, 10 * time.Second, true},
		{"the spent policy's t of two", "", `"api";r=12;t=30, "resolvers";r=0;t=135`, 135 * time.Second, true},
		{"the longest t when no policy is spent", "", `"a";r=3;t=20, "b";r=1;t=40`, 40 * time.Second, true},
		{"a comma inside the policy's name", "", `"a,b";r=0;t=5`, 5 * time.Second, true},
		{"a wait beyond six hours is capped", "", `"x";r=0;t=99999999`, MaxRateLimitWait, true},
		{"a t that is no integer names no wait", "", `"x";r=0;t=soon`, 0, false},
		{"a field without t names no wait", "", `"x";r=0`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			if tc.retry != "" {
				h.Set("Retry-After", tc.retry)
			}
			h.Set("RateLimit", tc.rl)
			rl, ok := RateLimitOf(http.StatusTooManyRequests, h, nil, now)
			if !ok || rl.Wait != tc.wait || rl.Hinted != tc.hinted {
				t.Fatalf("RateLimitOf = %+v, %v; want wait %v, hinted %v", rl, ok, tc.wait, tc.hinted)
			}
		})
	}
}

// Contract test of R-REPO-054 (the mirror mode, not built yet): the IDs stay out of the test names, so the
// coverage evidence does not count a requirement whose engine is missing (Q-ROAD-5).
func TestRateLimitOf(t *testing.T) {
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	hdr := func(kv ...string) http.Header {
		h := http.Header{}
		for i := 0; i+1 < len(kv); i += 2 {
			h.Set(kv[i], kv[i+1])
		}
		return h
	}
	slow := []byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>SlowDown</Code><Message>Please reduce your request rate.</Message></Error>`)
	for _, tc := range []struct {
		name   string
		status int
		h      http.Header
		body   []byte
		ok     bool
		reason string
		wait   time.Duration
		hinted bool
	}{
		{"429 with Retry-After seconds", 429, hdr("Retry-After", "7"), nil, true, ReasonTooManyRequests, 7 * time.Second, true},
		{"429 with Retry-After as an HTTP date", 429, hdr("Retry-After", now.Add(5*time.Second).Format(http.TimeFormat)), nil, true, ReasonTooManyRequests, 5 * time.Second, true},
		{"429 without a hint", 429, hdr(), nil, true, ReasonTooManyRequests, 0, false},
		{"429 with a date in the past is no hint", 429, hdr("Retry-After", now.Add(-time.Minute).Format(http.TimeFormat)), nil, true, ReasonTooManyRequests, 0, false},
		{"503 SlowDown without Retry-After", 503, hdr(), slow, true, ReasonSlowDown, 0, false},
		{"503 SlowDown with Retry-After", 503, hdr("Retry-After", "2"), slow, true, ReasonSlowDown, 2 * time.Second, true},
		{"503 with Retry-After", 503, hdr("Retry-After", "30"), nil, true, ReasonRetryAfter, 30 * time.Second, true},
		{"503 with an unreadable Retry-After is a rate limit with no hint (R-REPO-054)", 503, hdr("Retry-After", "soon"), nil, true, ReasonRetryAfter, 0, false},
		{"503 with a Retry-After date in the past is a rate limit with no hint (R-REPO-054)", 503, hdr("Retry-After", now.Add(-time.Minute).Format(http.TimeFormat)), nil, true, ReasonRetryAfter, 0, false},
		{"a plain 503 is a failure, not a rate limit", 503, hdr(), []byte("<html>busy</html>"), false, "", 0, false},
		{"403 with X-RateLimit-Remaining 0 and a reset", 403, hdr("X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "1793786404"), nil, true, ReasonQuotaHeader, 4 * time.Second, true},
		{"429 with RateLimit-Remaining 0 and RateLimit-Reset", 429, hdr("RateLimit-Remaining", "0", "RateLimit-Reset", "12"), nil, true, ReasonQuotaHeader, 12 * time.Second, true},
		{"a RateLimit-Reset that would overflow a duration is capped", 429, hdr("RateLimit-Remaining", "0", "RateLimit-Reset", "9223372037"), nil, true, ReasonQuotaHeader, MaxRateLimitWait, true},
		{"403 with remaining requests is no rate limit", 403, hdr("X-RateLimit-Remaining", "10"), nil, false, "", 0, false},
		{"a plain 403 is no rate limit", 403, hdr(), nil, false, "", 0, false},
		{"a wait above six hours is capped", 429, hdr("Retry-After", "999999"), nil, true, ReasonTooManyRequests, MaxRateLimitWait, true},
		{"500 is no rate limit", 500, hdr("Retry-After", "5"), nil, false, "", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rl, ok := RateLimitOf(tc.status, tc.h, tc.body, now)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (%+v)", ok, tc.ok, rl)
			}
			if !ok {
				return
			}
			if rl.Status != tc.status || rl.Reason != tc.reason || rl.Wait != tc.wait || rl.Hinted != tc.hinted {
				t.Fatalf("RateLimitOf = %+v, want reason %s wait %v hinted %v", rl, tc.reason, tc.wait, tc.hinted)
			}
			e := &RateLimitError{RateLimit: rl, Repo: "npm-remote"}
			if d, h := e.RetryAfter(); d != tc.wait || h != tc.hinted || e.RateLimitReason() != tc.reason || e.Error() == "" {
				t.Fatalf("the error does not carry the outcome: %v %v %q", d, h, e.Error())
			}
		})
	}
}
