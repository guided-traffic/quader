package nuget

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// OSV's ecosystem NuGet names the packages of nuget.org, and OSV has none of the PowerShell Gallery or of Chocolatey's community
// repository (R-NUGET-051, Q-NUGET-230): a module Az.Accounts of the gallery is not nuget.org's Az.Accounts. The format therefore names
// its ecosystem per repository (formats.RepositoryEcosystems, ADR-714): a remote of either gallery is matched in none, every other
// repository in NuGet. A local or virtual repository that holds modules or Chocolatey packages is still matched in NuGet by ID (H-4201).
var _ formats.RepositoryEcosystems = (*Format)(nil)

// Ecosystems implements [formats.RepositoryEcosystems]: NuGet alone. The format names it so that a remote of a gallery is in none.
func (*Format) Ecosystems() []string { return []string{vulnEcosystem} }

// RepositoryEcosystem implements [formats.RepositoryEcosystems]: a remote whose upstream is on www.powershellgallery.com or
// community.chocolatey.org is in none, every other repository in NuGet.
func (*Format) RepositoryEcosystem(class formats.Class, upstreamURL string, _ []byte) (ecosystem string, named bool) {
	if class == formats.Remote && galleryUpstream(upstreamURL) {
		return "", false
	}
	return vulnEcosystem, false
}

// galleryUpstream reports whether a remote's upstream URL is on a host of the two galleries whose packages no OSV ecosystem names.
func galleryUpstream(upstreamURL string) bool {
	u, err := url.Parse(upstreamURL)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "www.powershellgallery.com", "community.chocolatey.org":
		return true
	}
	return false
}
