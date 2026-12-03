package oci

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// HintRegistryExpected is the code of the upstream test's hint for an address whose /v2/ answers a web page (ADR-329).
const HintRegistryExpected = "oci_registry_expected"

// ProbeHint reads the answer to the upstream test's probe, /v2/ at the root of the upstream's host (R-OCI-021, ADR-329). A registry
// answers it with JSON or an empty body, or with a login challenge; a web page below 500 says the host is a website, not a registry's
// API. The common case is the host of an image name: https://docker.io/ answers /v2/ with a page and 200, hub.docker.com with a page
// and 404, while Docker Hub's API is https://registry-1.docker.io/. A page from 500 on is a proxy's or a server's error, which says
// nothing of the address.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	if a.Status >= http.StatusInternalServerError || !a.WebPage() {
		return formats.ProbeHint{}, false
	}
	return formats.ProbeHint{
		Code: HintRegistryExpected,
		Message: a.Address + " answered with a web page, not with the API of an OCI registry; " +
			"a registry's address is the host of its API, such as https://registry-1.docker.io/ for Docker Hub.",
	}, true
}
