package conan

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint and facts (formats/conan.md R-CONAN-020, Q-CONAN-24): the test asks <url>v1/ping (the probe path), the first
// request of every Conan client, and a Conan 2 remote answers 200 with X-Conan-Server-Capabilities naming revisions. The common mistakes
// are ConanCenter's site where its remote belongs (conan.io/center answers a web page, after a redirect), a server that is no Conan remote
// and answers 200 at any path, and a Conan 1 server without revisions, which Conan 2 refuses. A refusal is the stage Credential's and a
// plain 404 the stage Format's probe_not_found, so neither gets a hint of its own. A hint fails the test's stage Format, and the screen
// says it in its language by the code (connection-test-words.ts).
//
//	a web page with 2xx or 404, or an address on conan.io      ─▶ HintWebPage
//	2xx without X-Conan-Server-Capabilities                    ─▶ HintNoCapabilities
//	capabilities without revisions                             ─▶ HintNoRevisions
//	revisions among the capabilities, a refusal, a 404, a 5xx  ─▶ none
const (
	HintWebPage        = "conan_web_page"
	HintNoCapabilities = "conan_no_capabilities"
	HintNoRevisions    = "conan_no_revisions"
)

// siteHost is the host of Conan's site, whose ConanCenter pages a person copies where the remote's URL belongs.
const siteHost = "conan.io"

// factCapabilities is the fact of the stage Format that names what the remote offers.
const factCapabilities = "capabilities"

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeNamer  = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's ping of a Conan remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (success || absent) && (a.WebPage() || onSite(a.Address)):
		return formats.ProbeHint{Code: HintWebPage, Message: a.Address + " answered with a web page, not as a Conan remote. ConanCenter's " +
			"remote is " + presetURL + "."}, true
	case !success:
		return formats.ProbeHint{}, false
	}
	caps, named := capabilitiesOf(a.Header)
	switch {
	case !named:
		return formats.ProbeHint{Code: HintNoCapabilities, Message: a.Address + " answered, but not as a Conan remote: its ping names no " +
			"capabilities."}, true
	case !slices.Contains(caps, capabilities):
		return formats.ProbeHint{Code: HintNoRevisions, Message: a.Address + " does not support revisions, a requirement of Conan 2. It may " +
			"be a server for Conan 1."}, true
	}
	return formats.ProbeHint{}, false
}

// ProbeFacts names what a ping the hint passed says of the remote: its capabilities, as it lists them.
func (remoteAdapter) ProbeFacts(a formats.ProbeAnswer) []formats.ProbeFact {
	caps, named := capabilitiesOf(a.Header)
	if !named || len(caps) == 0 {
		return nil
	}
	return []formats.ProbeFact{{Name: factCapabilities, Value: strings.Join(caps, ", ")}}
}

// capabilitiesOf reads X-Conan-Server-Capabilities as the client does: a list separated by commas, each trimmed; named is false where the
// answer has no such header.
func capabilitiesOf(h http.Header) (caps []string, named bool) {
	values := h.Values(headerCapabilities)
	for _, v := range values {
		for c := range strings.SplitSeq(v, ",") {
			if c = strings.TrimSpace(c); c != "" && !slices.Contains(caps, c) {
				caps = append(caps, c)
			}
		}
	}
	return caps, len(values) > 0
}

// onSite reports an address on Conan's site: conan.io and www.conan.io, whose remote ConanCenter's is not (center2.conan.io).
func onSite(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return host == siteHost
}
