package upstream

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/quota"
)

// TestR_REPO_054_TheQuotaOfAnAnswerIsReadFromItsHeaders reads what is left of an upstream's limit from the three families of headers, and
// none where the answer names no count or no limit. Unit, no data.
func TestR_REPO_054_TheQuotaOfAnAnswerIsReadFromItsHeaders(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, c := range []struct {
		name string
		h    map[string]string
		want quota.Quota
		ok   bool
	}{
		{"no header", nil, quota.Quota{}, false},
		{"X-RateLimit with a count and no renewal", map[string]string{"X-RateLimit-Limit": "10800", "X-RateLimit-Remaining": "10799"}, quota.Quota{Limit: 10800, Remaining: 10799}, true},
		{
			"X-RateLimit with the time of the renewal",
			map[string]string{"X-RateLimit-Limit": "5000", "X-RateLimit-Remaining": "4", "X-RateLimit-Reset": "1800000060"},
			quota.Quota{Limit: 5000, Remaining: 4, Reset: time.Minute},
			true,
		},
		{"RateLimit with its window", map[string]string{"RateLimit-Limit": "100;w=21600", "RateLimit-Remaining": "9;w=21600"}, quota.Quota{Limit: 100, Remaining: 9, Window: 6 * time.Hour}, true},
		{"the window of the remaining count alone", map[string]string{"RateLimit-Remaining": "9;w=60"}, quota.Quota{Remaining: 9, Window: time.Minute}, true},
		{"RateLimit with the seconds to the renewal", map[string]string{"RateLimit-Limit": "600", "RateLimit-Remaining": "60", "RateLimit-Reset": "30"}, quota.Quota{Limit: 600, Remaining: 60, Reset: 30 * time.Second}, true},
		{"RateLimit with the time of the renewal", map[string]string{"RateLimit-Limit": "600", "RateLimit-Remaining": "60", "RateLimit-Reset": "1800000030"}, quota.Quota{Limit: 600, Remaining: 60, Reset: 30 * time.Second}, true},
		{"a renewal that has passed", map[string]string{"RateLimit-Remaining": "0", "RateLimit-Reset": "1700000000"}, quota.Quota{}, true},
		{"the structured field with a policy that names its bucket second", map[string]string{"RateLimit": `"api";r=489;t=27`, "RateLimit-Policy": `"fixed window";"api";q=500;w=300`}, quota.Quota{Limit: 500, Remaining: 489, Reset: 27 * time.Second, Window: 5 * time.Minute}, true},
		{
			"the structured field with its policy",
			map[string]string{"RateLimit": `"api";r=49;t=27`, "RateLimit-Policy": `"api";q=500;w=300`},
			quota.Quota{Limit: 500, Remaining: 49, Reset: 27 * time.Second, Window: 5 * time.Minute},
			true,
		},
		{
			"of two policies the one that is used up",
			map[string]string{"RateLimit": `"day";r=0;t=3600, "second";r=9;t=1`, "RateLimit-Policy": `"day";q=1000, "second";q=10`},
			quota.Quota{Limit: 1000, Reset: time.Hour},
			true,
		},
		{"the structured field before the others", map[string]string{"RateLimit": `"api";r=5;t=1`, "X-RateLimit-Remaining": "0"}, quota.Quota{Remaining: 5, Reset: time.Second}, true},
		{"the structured field without its policy", map[string]string{"RateLimit": `"api";r=489;t=27`, "RateLimit-Policy": `"pages";q=100;w=300`}, quota.Quota{Remaining: 489, Reset: 27 * time.Second}, true},
		{"no count in the structured field", map[string]string{"RateLimit": `"api";t=1`, "RateLimit-Remaining": "7"}, quota.Quota{Remaining: 7}, true},
		{"a count below zero", map[string]string{"X-RateLimit-Limit": "-1", "X-RateLimit-Remaining": "-1"}, quota.Quota{}, false},
		{"a limit of 0, which is none", map[string]string{"X-RateLimit-Limit": "0", "X-RateLimit-Remaining": "0"}, quota.Quota{}, false},
		{"a policy of 0, which is none", map[string]string{"RateLimit": `"api";r=0;t=9`, "RateLimit-Policy": `"api";q=0`}, quota.Quota{}, false},
		{"words", map[string]string{"X-RateLimit-Limit": "many", "X-RateLimit-Remaining": "enough"}, quota.Quota{}, false},
		{"a renewal far ahead", map[string]string{"RateLimit-Remaining": "0", "RateLimit-Reset": "9223372036854775807"}, quota.Quota{Reset: MaxRateLimitWait}, true},
	} {
		h := http.Header{}
		for k, v := range c.h {
			h.Set(k, v)
		}
		if got, ok := QuotaOf(h, now); ok != c.ok || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
