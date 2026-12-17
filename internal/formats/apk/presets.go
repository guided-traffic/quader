package apk

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// The well-known upstreams of the format (R-APK-017, Q-APK-17; repositories-and-proxy.md R-REPO-062): each preset carries its
// distribution's keys as apk.upstreamKeys, so that a remote created from its URL asks for nothing (Q-APK-8). OpenWrt joins with its keys
// and its probe path in package APK-9, as a second entry of this list.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{ID: "alpine", DisplayName: "Alpine Linux", URL: "https://cdn.alpinelinux.org/", Default: true, Settings: keySettings(alpinekeys.PEM())},
	}
}

// keySettings is the apk member a preset carries: its keys as apk.upstreamKeys.
func keySettings(pem string) json.RawMessage {
	raw, err := json.Marshal(map[string]string{"upstreamKeys": pem})
	if err != nil {
		panic("apk: the preset's keys do not marshal: " + err.Error())
	}
	return raw
}
