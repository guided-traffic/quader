package cargo

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CARGO_025_ARangeIsARequirementOfAtMost256Bytes: an exposure rule's range is a version requirement of Cargo's grammar, read by its
// bounds, of at most 256 bytes.
func TestR_CARGO_025_ARangeIsARequirementOfAtMost256Bytes(t *testing.T) {
	x := exposure{}
	long := ">=1.2, <2" + strings.Repeat(" ", 256-len(">=1.2, <2"))
	if len(long) != 256 || x.ValidateRange(long) != nil {
		t.Fatalf("a range of %d bytes was refused: %v", len(long), x.ValidateRange(long))
	}
	if err := x.ValidateRange(long + " "); err == nil {
		t.Error("a range of 257 bytes was accepted")
	}
	for _, c := range []struct {
		rng, v string
		want   bool
	}{
		{">=1.2, <2", "1.2.0", true},
		{">=1.2, <2", "1.99.0", true},
		{">=1.2, <2", "2.0.0", false},
		{">=1.2, <2", "1.1.9", false},
		{"^0.2", "0.2.0", true},
		{"^0.2", "0.2.9", true},
		{"^0.2", "0.3.0", false},
		{"^0.2", "0.1.9", false},
		{long, "1.5.0", true},
	} {
		if got := x.InRange(c.v, c.rng); got != c.want {
			t.Errorf("InRange(%s, %q) = %v, want %v", c.v, c.rng, got, c.want)
		}
	}
}

// TestR_CARGO_025_ARemotesSearchOnAnEndpointWithRulesAnswersFromItsRows: on an endpoint with exposure rules a remote does not pass the
// search to its upstream, whose max_version no rule judged; its rows answer, filtered as every list (rowsSearch, readable).
func TestR_CARGO_025_ARemotesSearchOnAnEndpointWithRulesAnswersFromItsRows(t *testing.T) {
	rq := &formats.Request{Endpoint: formats.EndpointFacts{Rules: true}}
	if out, err := remoteSearch(context.Background(), rq, true, "acme", 10); out != nil || err != nil {
		t.Fatalf("remoteSearch on an endpoint with rules = %+v, %v; want the rows to answer", out, err)
	}
}
