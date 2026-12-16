package testenv

import (
	"slices"
	"testing"
)

// TestFallbackRefusalsNamesWhatRefusedOnTheShare: the guard of Q-ARCH-1321 reads a replica's metrics text. A cluster limiter's
// refusal of mode fallback is named, one of mode cluster or replica or an admission is not; a refusal of the download limits is named
// as well, since on a stack without Valkey it is always the share's.
func TestFallbackRefusalsNamesWhatRefusedOnTheShare(t *testing.T) {
	text := `# HELP quader_ratelimit_decisions_total Rate-limit checks.
# TYPE quader_ratelimit_decisions_total counter
quader_ratelimit_decisions_total{limiter="api_read",mode="cluster",outcome="refused"} 4
quader_ratelimit_decisions_total{limiter="api_package_write",mode="fallback",outcome="admitted"} 3
quader_ratelimit_decisions_total{limiter="api_package_write",mode="fallback",outcome="refused"} 1
quader_ratelimit_decisions_total{limiter="auth.flow_starts",mode="fallback",outcome="refused"} 0
quader_ratelimit_decisions_total{limiter="endpoint_external",mode="replica",outcome="refused"} 2
quader_limits_decisions_total{figure="cachedBytesPerHour",mode="enforce",outcome="limited"} 2
quader_limits_decisions_total{figure="requestsPerHour",mode="audit",outcome="would_limit"} 5
quader_ratelimit_fallback{limiter="api_read"} 1
`
	if got, want := FallbackRefusals(text), []string{"api_package_write", "limits.cachedBytesPerHour"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := FallbackRefusals(""); len(got) != 0 {
		t.Errorf("an empty text: %v", got)
	}
}
