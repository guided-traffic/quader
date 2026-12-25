package nuget

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// The upstream presets of the format (R-REPO-062): nuget.org, the default, and the two v2 feeds of R-NUGET-046. Each is a switched-off
// repository of the project upstream (R-REPO-066). The upstream test of every preset asks its URL itself, the service index of nuget.org
// and the service document of a v2 feed, so none names a probe path (R-REPO-024, R-NUGET-045). Each v2 feed's service document answered
// 200 on 2026-12-18 and passed the format's hint (presets_test.go holds the two documents).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "nuget-org", DisplayName: "nuget.org", URL: "https://api.nuget.org/v3/index.json", Default: true,
			// nuget.org serves search and symbols from other hosts of its family (R-NUGET-014), and its symbol server redirects a found
			// file to Azure's blob storage (measured on 2026-12-07), which a remote of nuget.org must be allowed to follow without its
			// credentials (R-NUGET-022, Q-NUGET-178).
			ExtraHosts: []catalog.PresetHost{{Pattern: "*.nuget.org"}, {Pattern: "*.blob.core.windows.net"}},
			// nuget.org's symbol server, on a host of the family above: a remote of nuget.org answers debuggers' symbol requests from
			// it (R-NUGET-022, Q-NUGET-178), and a remote of another upstream asks none until it is set.
			Settings: json.RawMessage(`{"symbolServerUrl":"` + NuGetOrgSymbolServer + `"}`),
		},
		{
			// Every package of the PowerShell Gallery redirects to its CDN [V-live 2026-12-18]. Its Terms of Use (January 2024) restrict
			// neither a proxy nor an organisation, so the preset carries none (Q-NUGET-225).
			ID: "powershell-gallery", DisplayName: "PowerShell Gallery", URL: "https://www.powershellgallery.com/api/v2/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "cdn.powershellgallery.com"}},
		},
		{
			// Every package of Chocolatey's community repository redirects to packages.chocolatey.org [V-live 2026-12-18]. The pace stays
			// below the about 20 package requests a minute its documentation states per address (R-NUGET-046, Q-REPO-8413).
			ID: "chocolatey", DisplayName: "Chocolatey community", URL: "https://community.chocolatey.org/api/v2/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "packages.chocolatey.org"}},
			Terms:      chocolateyTerms(), UpstreamRequestsPerMinute: 15,
		},
	}
}

// chocolateyTerms are Chocolatey's Terms of Use of 3 June 2026 (R-NUGET-046, Q-NUGET-225): from 1 January 2027 an organisation is not to
// use the community repository directly to manage its computers, except through a repository that caches its packages with the
// community repository as its upstream, which a remote is; its rate limits count per address (H-4199). A remote of
// community.chocolatey.org is switched on, created or moved there with the person's confirmation of them (R-REPO-062).
func chocolateyTerms() *catalog.PresetTerms {
	return &catalog.PresetTerms{URL: "https://chocolatey.org/terms", Note: catalog.TermsNoteChocolatey, Version: "2026-06-03"}
}
