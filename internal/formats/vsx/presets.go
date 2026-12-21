package vsx

import "github.com/guided-traffic/quader/internal/formats/catalog"

// The preset's URL and the host open-vsx.org serves its files from [V-live: a .vsix answers 302 to openvsx.eclipsecontent.org].
const (
	presetURL   = "https://open-vsx.org/"
	contentHost = "openvsx.eclipsecontent.org"
)

// upstreamPresets is the format's one well-known upstream (R-VSX-016, Q-VSX-8, repositories-and-proxy.md R-REPO-062): Open VSX, whose
// files come from its content host, which receives no credential. No preset names a gallery whose terms forbid a proxy (R-VSX-016).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "open-vsx", DisplayName: "Open VSX", URL: presetURL, Default: true,
		ExtraHosts: []catalog.PresetHost{{Pattern: contentHost}},
	}}
}
