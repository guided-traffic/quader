package pub

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets is pub's one well-known upstream (R-PUB-017, Q-PUB-21, repositories-and-proxy.md R-REPO-062): pub.dev, the hosted URL
// dart pub and flutter pub read without PUB_HOSTED_URL. Its listings name the archives on its own origin (api/archives/) [V-live], so the
// preset carries no further host; its search, api/search, is on the same origin. No terms: pub.dev's policy restricts no mirror and the
// packages carry the licenses their authors chose. The preset is a switched-off repository of the project upstream from the release that
// brings it (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{ID: "pub-dev", DisplayName: "pub.dev", URL: presetURL, Default: true}}
}

// presetURL is the preset's upstream, the hosted URL every client reads by default.
const presetURL = "https://pub.dev/"
