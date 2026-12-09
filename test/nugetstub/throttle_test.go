package nugetstub

import (
	"net/http"
	"strings"
	"testing"
)

// The throttle's modes, schedules and delays are test/stubkit's and tested there; this test carries R-REPO-059 for the NuGet
// stub's gate and control API.

func TestR_REPO_059_TheThrottleIsDrivenOverTheControlAPIAndNeverThrottlesIt(t *testing.T) {
	f := newFixture(t, Config{ControlToken: "s3cret"})
	auth := map[string]string{"Authorization": "Bearer s3cret"}
	post := func(path, body string) reply {
		return f.do(http.MethodPost, f.api+path, auth, strings.NewReader(body))
	}
	if r := post("/-/stub/throttle", `{"mode":"429-date","retry_after_seconds":30,"nth":2}`); r.status != 200 {
		t.Fatalf("set: %d %s", r.status, r.body)
	}
	if s := f.get(f.api + "/v3/index.json").status; s != 200 {
		t.Errorf("request 1: %d", s)
	}
	// Reads of the control API are neither counted nor throttled: the second request is the first one to the feed.
	r := f.do(http.MethodGet, f.api+"/-/stub/throttle", auth, nil)
	if r.status != 200 || !strings.Contains(string(r.body), `"seen":1`) || !strings.Contains(string(r.body), `"mode":"429-date"`) {
		t.Errorf("state: %d %s", r.status, r.body)
	}
	r = f.get(f.api + "/v3/index.json")
	if r.status != 429 {
		t.Fatalf("request 2: %d", r.status)
	}
	if _, err := http.ParseTime(r.header.Get("Retry-After")); err != nil {
		t.Errorf("Retry-After %q is no HTTP date", r.header.Get("Retry-After"))
	}
	for _, body := range []string{`{"mode":"418"}`, `{"nope":1}`, `not json`} {
		if r := post("/-/stub/throttle", body); r.status != http.StatusBadRequest {
			t.Errorf("%s: %d", body, r.status)
		}
	}
	if r := post("/-/stub/throttle", `{}`); r.status != 200 {
		t.Fatalf("clear: %d", r.status)
	}
	if s := f.get(f.api + "/v3/index.json").status; s != 200 {
		t.Errorf("after clearing: %d", s)
	}
	if r := f.do(http.MethodPost, f.api+"/-/stub/throttle", nil, strings.NewReader(`{}`)); r.status != http.StatusUnauthorized {
		t.Errorf("without the token: %d", r.status)
	}
}
