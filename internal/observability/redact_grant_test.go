package observability

import (
	"strings"
	"testing"
)

// TestR_EP_021_TheScrubberRedactsAGrantsSignature: a download grant is a credential for its lifetime (endpoints.md R-EP-021), so its
// qdr_sig is redacted in a request log's path, in an absolute URL of free text and by a scrubber whose redaction list an operator
// emptied, while qdr_tid and qdr_exp of a logged path stay readable: a line names the token and the expiry (R-OPS-013).
func TestR_EP_021_TheScrubberRedactsAGrantsSignature(t *testing.T) {
	const (
		sig   = "v1.k1.3q2+7wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		tid   = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
		path  = "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz"
		grant = "qdr_exp=1796904300&qdr_tid=" + tid + "&qdr_sig=" + sig
	)
	for _, s := range []*Scrubber{defaultScrubber, NewScrubber(nil)} {
		for _, in := range []string{
			path + "?" + grant,
			path + "?" + grant + "&archive=1",
			path + "?archive=1&" + grant,
		} {
			got := s.String(in)
			if strings.Contains(got, "3q2+7w") || !strings.Contains(got, "qdr_sig="+RedactedValue) {
				t.Errorf("Scrub(%q) = %q, want qdr_sig redacted", in, got)
			}
			if !strings.Contains(got, "qdr_tid="+tid) || !strings.Contains(got, "qdr_exp=1796904300") {
				t.Errorf("Scrub(%q) = %q, want qdr_tid and qdr_exp kept", in, got)
			}
		}
		got := s.String(`GET "https://quader.example.com` + path + "?" + grant + `": 401`)
		if strings.Contains(got, "3q2+7w") {
			t.Errorf("an absolute URL in text kept the signature: %q", got)
		}
	}
}
