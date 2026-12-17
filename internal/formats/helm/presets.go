package helm

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets are the well-known chart repositories of R-HELM-014 (Q-HELM-17, repositories-and-proxy.md R-REPO-062): Prometheus
// Community alone, the default, by the owner's decision of 2026-12-17; Helm has no leading registry, and any other chart repository is
// typed. It is a switched-off repository of the project upstream from the release that brings the format (R-REPO-066). Its index names
// the archives as release assets on github.com, which therefore is an extra host of it and never receives the repository's account;
// github.com redirects an asset to its asset host, followed without the credential (R-REPO-039).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "prometheus-community", DisplayName: "Prometheus Community", URL: "https://prometheus-community.github.io/helm-charts/",
		ExtraHosts: []catalog.PresetHost{{Pattern: "github.com"}}, Default: true,
	}}
}
