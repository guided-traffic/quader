package npm

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// HintRegistryExpected is the code of the upstream test's hint for an address whose ping answers a web page (ADR-329).
const HintRegistryExpected = "npm_registry_expected"

// ProbeHint reads the answer to the upstream test's probe, the registry's ping -/ping below the upstream URL (R-NPM-023, ADR-329). A
// registry answers it with JSON; a web page below 500 says the address is a website, not a registry. The common case is npm's own
// site: https://www.npmjs.com/-/ping answers a page with 403, which alone reads as a login the upstream asks for, while the registry is
// https://registry.npmjs.org/. A page from 500 on is a proxy's or a server's error, which says nothing of the address.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	if a.Status >= http.StatusInternalServerError || !a.WebPage() {
		return formats.ProbeHint{}, false
	}
	return formats.ProbeHint{
		Code: HintRegistryExpected,
		Message: a.Address + " answered with a web page, not with the ping of an npm registry; " +
			"a registry's address is the one its clients' registry setting names, such as https://registry.npmjs.org/, not a website.",
	}, true
}
