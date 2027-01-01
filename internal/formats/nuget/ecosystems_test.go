package nuget

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_NUGET_051_TheEcosystemOfARepository: OSV's NuGet names nuget.org's packages, so a remote of the PowerShell Gallery or of
// Chocolatey's community repository is matched in no ecosystem and every other NuGet repository in NuGet (Q-NUGET-230); the catalog's
// entry says the same for the repository model. Such a remote serves none of Quader's NuGet advisories either: mode local is off on it,
// so its service index lists no VulnerabilityInfo, while a remote of nuget.org lists it (Q-NUGET-245).
func TestR_NUGET_051_TheEcosystemOfARepository(t *testing.T) {
	f := New()
	if r := formats.CapabilitiesOf(f).RepositoryEcosystems; r == nil || !slices.Equal(r.Ecosystems(), []string{"NuGet"}) {
		t.Fatalf("the ecosystems per repository: %v", r)
	}
	entry := formats.CatalogEntry(f)
	for _, c := range []struct {
		name  string
		class formats.Class
		url   string
		want  string
	}{
		{"a remote of the PowerShell Gallery", formats.Remote, "https://www.powershellgallery.com/api/v2/", ""},
		{"a remote of Chocolatey's community repository", formats.Remote, "https://community.chocolatey.org/api/v2/", ""},
		{"a host written in capitals", formats.Remote, "https://Community.Chocolatey.ORG/api/v2", ""},
		{"a remote of nuget.org", formats.Remote, "https://api.nuget.org/v3/index.json", "NuGet"},
		{"a remote of another feed", formats.Remote, "https://feed.example.com/v3/index.json", "NuGet"},
		{"a local repository", formats.Local, "", "NuGet"},
	} {
		if got, _ := f.RepositoryEcosystem(c.class, c.url, nil); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if got, _ := entry.EcosystemOf(c.class, c.url, nil); got != c.want {
			t.Errorf("%s in the catalog: %q, want %q", c.name, got, c.want)
		}
	}

	for url, lists := range map[string]bool{
		"https://www.powershellgallery.com/api/v2/": false, "https://community.chocolatey.org/api/v2/": false,
		"https://api.nuget.org/v3/index.json": true,
	} {
		h := newHost(t, formattest.HostOptions{Class: formats.Remote, RemoteURL: url, Vulnerabilities: newScanning()})
		if got := listsVulnerabilityInfo(t, get(t, h, http.MethodGet, "v3/index.json")); got != lists {
			t.Errorf("a remote of %s lists VulnerabilityInfo: %v", url, got)
		}
	}
}
