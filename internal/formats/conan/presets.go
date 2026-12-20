package conan

import "github.com/guided-traffic/quader/internal/formats/catalog"

// presetURL is ConanCenter's remote, the one a client starts with.
const presetURL = "https://center2.conan.io/"

// upstreamPresets is Conan's one well-known upstream (R-CONAN-020, Q-CONAN-23, repositories-and-proxy.md R-REPO-062): ConanCenter, which
// serves every file from its own host. It publishes no terms for its remote.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{ID: "conancenter", DisplayName: "ConanCenter", URL: presetURL, Default: true}}
}
