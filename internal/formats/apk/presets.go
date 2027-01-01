package apk

import (
	"encoding/json"
	"path"
	"sync"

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
		{
			ID: "openwrt", DisplayName: "OpenWrt", URL: "https://downloads.openwrt.org/", Settings: keySettings(openwrtkeys.PEM()), ProbePath: OpenWrtProbePath,
			SettingDefaults: member(map[string][]string{settingDirectories: openwrtDirs()}),
		},
	}
}

// settingDirectories is the member of the apk settings that names the directories of the upstream's tree (Q-APK-108070).
const settingDirectories = "directories"

// openwrtDirs are the directories in effect for a remote of the preset openwrt that names none, in the order a lookup reads their indexes:
// the directory of the preset's probe first, then the feeds of the same release and architecture, each measured on 2026-12-19 to answer
// its index. The preset alpine has none of its own: the default of the settings schema is Alpine's.
func openwrtDirs() []string {
	return []string{
		path.Dir(OpenWrtProbePath),
		"releases/25.12.6/packages/x86_64/luci", "releases/25.12.6/packages/x86_64/packages", "releases/25.12.6/packages/x86_64/routing",
		"releases/25.12.6/packages/x86_64/telephony", "releases/25.12.6/packages/x86_64/video", "releases/25.12.6/targets/x86/64/packages",
	}
}

// presetFacts are the facts the directories in effect are read from (catalog.Facts.DefaultList), the same the catalog holds.
var presetFacts = sync.OnceValue(func() catalog.Facts {
	return catalog.Facts{SettingsSchema: settingsSchema, UpstreamPresets: upstreamPresets()}
})

// keySettings is the apk member a preset carries: its keys as apk.upstreamKeys.
func keySettings(pem string) json.RawMessage { return member(map[string]string{"upstreamKeys": pem}) }

// member is a part of the apk member of a repository document.
func member[T string | []string](values map[string]T) json.RawMessage {
	raw, err := json.Marshal(values)
	if err != nil {
		panic("apk: a preset's settings do not marshal: " + err.Error())
	}
	return raw
}
