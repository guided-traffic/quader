package s3

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
)

// TestR_HA_023_TheLifecycleRulesThatExpireNoncurrentVersions: every enabled rule comes back with the prefix it is limited to, in
// each of the three places a configuration may name one; a disabled rule and one of another kind do not.
func TestR_HA_023_TheLifecycleRulesThatExpireNoncurrentVersions(t *testing.T) {
	rule := func(status, filter, action string) string {
		return "<Rule><Status>" + status + "</Status>" + filter + action + "</Rule>"
	}
	noncurrent := func(days string) string {
		return "<NoncurrentVersionExpiration><NoncurrentDays>" + days + "</NoncurrentDays></NoncurrentVersionExpiration>"
	}
	status, body := http.StatusOK, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.Query().Has("lifecycle") {
			t.Errorf("asked for %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDENV")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "env-secret")
	c, err := NewFromFactory(t.Context(), config.StorageS3{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", ForcePathStyle: true, AllowInsecureEndpoint: true, Retry: config.StorageS3Retry{MaxAttempts: 1},
	}, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}))
	if err != nil {
		t.Fatal(err)
	}

	body = "<LifecycleConfiguration>" +
		rule("Enabled", "<Filter></Filter>", noncurrent("30")) +
		rule("Enabled", "<Filter><Prefix>logs/</Prefix></Filter>", noncurrent("1")) +
		rule("Enabled", "<Filter><And><Prefix>quader/</Prefix><Tag><Key>a</Key><Value>b</Value></Tag></And></Filter>", noncurrent("2")) +
		rule("Enabled", "<Prefix>old/</Prefix>", noncurrent("3")) +
		rule("Disabled", "<Filter></Filter>", noncurrent("4")) +
		rule("Enabled", "<Filter></Filter>", "<Expiration><Days>5</Days></Expiration>") +
		"</LifecycleConfiguration>"
	got, err := c.NoncurrentExpiries(t.Context())
	want := []NoncurrentExpiry{{Days: 30}, {Prefix: "logs/", Days: 1}, {Prefix: "quader/", Days: 2}, {Prefix: "old/", Days: 3}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("rules %v (%v), want %v", got, err, want)
	}

	status, body = http.StatusNotFound, "<Error><Code>NoSuchLifecycleConfiguration</Code></Error>"
	if got, err := c.NoncurrentExpiries(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("a bucket without rules: %v, %v", got, err)
	}
	status, body = http.StatusForbidden, "<Error><Code>AccessDenied</Code></Error>"
	if _, err := c.NoncurrentExpiries(t.Context()); !errors.Is(err, ErrProtectionUnknown) {
		t.Fatalf("a credential that may not read the rules: %v, want unknown", err)
	}
}
