package hex

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// PresetHexPM is the preset of hex.pm (R-HEX-018, Q-HEX-25; repositories-and-proxy.md R-REPO-062): it carries hex.pm's root keys as
// hex.upstreamRootKeys, so that a remote created from its URL asks for nothing.
const PresetHexPM = "hex-pm"

func upstreamPresets() []catalog.UpstreamPreset {
	raw, err := json.Marshal(map[string]string{"upstreamRootKeys": registry.HexPMRootKeysPEM()})
	if err != nil {
		panic("hex: the preset's keys do not marshal: " + err.Error())
	}
	return []catalog.UpstreamPreset{{ID: PresetHexPM, DisplayName: "hex.pm", URL: "https://repo.hex.pm/", Default: true, Settings: raw}}
}
