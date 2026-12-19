package rubygems

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets is RubyGems' one well-known upstream (R-GEMS-018, Q-GEMS-22, repositories-and-proxy.md R-REPO-062): rubygems.org, the
// source of Bundler and gem. Its compact index is on index.rubygems.org (Q-GEMS-17), the preset's further host, which receives no
// credential. No terms. The preset is a switched-off repository of the project upstream from the release that brings the class remote
// (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "rubygems", DisplayName: "rubygems.org", URL: presetURL,
		ExtraHosts: []catalog.PresetHost{{Pattern: indexHost}}, Default: true,
	}}
}

// presetURL is the preset's upstream, the source URL every Gemfile names.
const presetURL = "https://" + rubygemsHost + "/"
