package ansible

import (
	"net/url"
	"strings"
	"testing"
)

// TestR_ANS_016_AnAnnouncedPrefixIsSentSegmentBySegment: the API root's prefixes come from the upstream's own answer and admit a
// segment such as "..;" (cleanPrefix refuses only dot segments); every address below the root encodes each segment once (R-REPO-025),
// so such a segment reaches the upstream as a name and never as a dot segment with a path parameter.
func TestR_ANS_016_AnAnnouncedPrefixIsSentSegmentBySegment(t *testing.T) {
	root, _ := url.Parse("https://galaxy.example/api/")
	d := &discovery{v3: "..;/v3/", v1: "v1/"}
	u, err := upstreamURL(root, d, target{kind: kindVersion, ns: "ns", name: "col", version: "1.0.0"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := u.String(); got != "https://galaxy.example/api/..%3B/v3/collections/ns/col/versions/1.0.0/" || strings.Contains(got, ";") {
		t.Errorf("address = %s", got)
	}
	u, err = upstreamURL(root, d, target{kind: kindArchive, file: "ns-col-1.0.0.tar.gz"}, "")
	if err != nil || u.String() != "https://galaxy.example/api/..%3B/v3/artifacts/collections/ns-col-1.0.0.tar.gz" {
		t.Errorf("archive = %v %v", u, err)
	}
}
