package apk

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/apk/openwrtkeys"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// OpenWrtProbePath is the upstream test's probe of the preset openwrt (Q-APK-53): the index of the feed base of the release 25.12.6 for
// x86_64, signed with the key of 25.12 and never changed; OpenWrt's tree has no Alpine branch the format's ProbePath names.
const OpenWrtProbePath = "releases/25.12.6/packages/x86_64/base/" + IndexOpenWrt

// The well-known upstreams of the format (R-APK-017, Q-APK-17; repositories-and-proxy.md R-REPO-062): each preset carries its
// distribution's keys as apk.upstreamKeys, so that a remote created from its URL asks for nothing (Q-APK-8).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{ID: "alpine", DisplayName: "Alpine Linux", URL: "https://cdn.alpinelinux.org/", Default: true, Settings: keySettings(alpinekeys.PEM())},
		{ID: "openwrt", DisplayName: "OpenWrt", URL: "https://downloads.openwrt.org/", Settings: keySettings(openwrtkeys.PEM()), ProbePath: OpenWrtProbePath},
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
