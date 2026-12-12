package helm

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets are the well-known chart repositories of R-HELM-014 (Q-HELM-17, repositories-and-proxy.md R-REPO-062): the publishers
// of the most-installed charts whose index answered without a credential on 2026-12-12, Prometheus Community the default. Each is a
// switched-off repository of the project upstream from the release that brings the format (R-REPO-066). Prometheus Community's and
// Grafana's indexes name their archives as release assets on github.com, which therefore is an extra host of theirs and never receives
// the repository's account; github.com redirects an asset to its asset host, followed without the credential (R-REPO-039). Argo's and
// Jetstack's indexes name their archives relative to the index.
func upstreamPresets() []catalog.UpstreamPreset {
	github := func() []catalog.PresetHost { return []catalog.PresetHost{{Pattern: "github.com"}} }
	return []catalog.UpstreamPreset{
		{
			ID: "prometheus-community", DisplayName: "Prometheus Community", URL: "https://prometheus-community.github.io/helm-charts/",
			ExtraHosts: github(), Default: true,
		},
		{ID: "jetstack", DisplayName: "Jetstack (cert-manager)", URL: "https://charts.jetstack.io/"},
		{ID: "argo", DisplayName: "Argo", URL: "https://argoproj.github.io/argo-helm/"},
		{ID: "grafana", DisplayName: "Grafana", URL: "https://grafana.github.io/helm-charts/", ExtraHosts: github()},
	}
}
