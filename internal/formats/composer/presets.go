package composer

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets are Composer's well-known upstreams (R-COMPOSER-018, Q-COMPOSER-22, repositories-and-proxy.md R-REPO-062): Packagist,
// Composer's default repository, and Drupal's repository of Drupal 8 and later. Each preset carries the hosts its archives are on, none of
// which receives the repository's account: Packagist's entries name the archive hosts of the version-control drivers, every GitHub archive
// redirecting to codeload.github.com [V-live]; Drupal's name ftp.drupal.org [V-live]. Packagist's search is on packagist.org, a host of its
// catalogue alone (R-CUR-008), Drupal's on the repository's own host [V-live]. Neither carries terms (Q-COMPOSER-23). Each is a
// switched-off repository of the project upstream from the release that brings the class remote (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "packagist", DisplayName: "Packagist", URL: "https://repo.packagist.org/", Default: true,
			ExtraHosts: []catalog.PresetHost{
				{Pattern: "api.github.com"},
				{Pattern: "codeload.github.com"},
				{Pattern: "gitlab.com"},
				{Pattern: "bitbucket.org"},
				{Pattern: "codeberg.org"},
			},
			CatalogueHosts: []catalog.PresetHost{{Pattern: "packagist.org"}},
			// Packagist's API documentation asks every client for a User-Agent that includes mailto=<address> [V-doc].
			AsksContact: true,
		},
		{
			ID: "drupal", DisplayName: "Drupal", URL: "https://packages.drupal.org/8/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "ftp.drupal.org"}},
		},
	}
}
