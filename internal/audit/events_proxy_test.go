package audit

import (
	"strings"
	"testing"
)

// TestR_REPO_041_ReplacedEventsNameAReleaseOrAFile: proxy.upstream_replaced takes a release's package, version and announced digest and a
// file's validators, needs the path and the removed digest, and nothing else. Unit tier, no I/O.
func TestR_REPO_041_ReplacedEventsNameAReleaseOrAFile(t *testing.T) {
	et, ok := Lookup(EventProxyUpstreamReplaced)
	if !ok {
		t.Fatal("the event is not registered")
	}
	validate := compileSchema(t, et.Schema)
	sum := strings.Repeat("a", 64)
	for what, c := range map[string]struct {
		doc string
		ok  bool
	}{
		"a release": {`{"path":"t/a-1.0.0.tar","package":"a","version":"1.0.0","cachedSha256":"` + sum + `","announcedSha256":"` + sum + `"}`, true},
		"a file": {`{"path":"x","cachedSha256":"` + sum + `","cachedSize":4,"upstreamSize":5,"cachedEtag":"\"a\"","upstreamEtag":"\"b\"",` +
			`"cachedLastModified":"2026-12-01T12:00:00Z","upstreamLastModified":"2026-12-02T12:00:00Z","target":"v2/x"}`, true},
		"no removed digest": {`{"path":"x"}`, false},
		"another member":    {`{"path":"x","cachedSha256":"` + sum + `","url":"https://up.example"}`, false},
	} {
		if err := validate([]byte(c.doc)); (err == nil) != c.ok {
			t.Errorf("%s: %v, want valid %v", what, err, c.ok)
		}
	}
}
