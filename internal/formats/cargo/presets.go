package cargo

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets is Cargo's one well-known upstream (R-CARGO-018, Q-CARGO-19, repositories-and-proxy.md R-REPO-062): crates.io's sparse
// index, Cargo's default registry. Its config.json names static.crates.io for the .crate files and crates.io for the web API's search
// [V-live], so both are the preset's further hosts, neither of which receives the repository's account. The preset is a switched-off
// repository of the project upstream from the release that brings the format (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "crates-io", DisplayName: "crates.io", URL: "https://index.crates.io/",
		ExtraHosts: []catalog.PresetHost{{Pattern: "static.crates.io"}, {Pattern: "crates.io"}}, Default: true,
	}}
}
