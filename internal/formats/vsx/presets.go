package vsx

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx/openvsxkeys"
)

// The preset's URL and the host open-vsx.org serves its files from [V-live: a .vsix answers 302 to openvsx.eclipsecontent.org].
const (
	presetURL   = "https://open-vsx.org/"
	contentHost = "openvsx.eclipsecontent.org"
)

// upstreamPresets is the format's one well-known upstream (R-VSX-016, Q-VSX-8, repositories-and-proxy.md R-REPO-062): Open VSX, whose
// files come from its content host, which receives no credential, and whose key is the remote's vsx.upstreamKeys (Q-VSX-9660). No preset names a gallery whose terms forbid a proxy (R-VSX-016).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "open-vsx", DisplayName: "Open VSX", URL: presetURL, Default: true,
		ExtraHosts: []catalog.PresetHost{{Pattern: contentHost}}, Settings: keySettings(openvsxkeys.PEM()),
	}}
}

// keySettings is the vsx member the preset carries: its key as vsx.upstreamKeys.
func keySettings(pem string) json.RawMessage {
	raw, err := json.Marshal(map[string]string{"upstreamKeys": pem})
	if err != nil {
		panic("vsx: the preset's key does not marshal: " + err.Error())
	}
	return raw
}
