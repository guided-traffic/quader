package conda

import "github.com/guided-traffic/quader/internal/formats/catalog"

// anacondaTerms are Anaconda's terms of service of 15 July 2025 (formats/conda.md Q-CONDA-13): a paid plan for an organisation of more
// than 200 employees or contractors (§1(b)), and no mirror or proxy of its channels without Anaconda's authorization (§3(d)(iv)). Every
// remote of repo.anaconda.com is switched on, created or moved there with the person's confirmation of them (R-REPO-062).
func anacondaTerms() *catalog.PresetTerms {
	return &catalog.PresetTerms{
		URL: "https://www.anaconda.com/legal/terms/terms-of-service", Note: catalog.TermsNoteAnaconda, Version: "2025-07-15",
	}
}

// upstreamPresets are the well-known channels of R-CONDA-016 (Q-CONDA-13, repositories-and-proxy.md R-REPO-062): conda-forge, the
// default, and bioconda, community channels on conda.anaconda.org; Anaconda's three channels on repo.anaconda.com, conda's
// default_channels, each with Anaconda's terms. Each host serves its package files itself, so no preset names an extra host [V-live]. Each
// is a switched-off repository of the project upstream (R-REPO-066); the setup sends the channel conda-forge and bioconda to the
// preset of that key while it is on (R-CONDA-021, Q-CONDA-73). Every preset's noarch/repodata.json, the format's probe, answered 200 on 2026-12-17.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{ID: "conda-forge", DisplayName: "conda-forge", URL: "https://conda.anaconda.org/conda-forge/", Default: true},
		{ID: "bioconda", DisplayName: "bioconda", URL: "https://conda.anaconda.org/bioconda/"},
		{ID: "anaconda-main", DisplayName: "Anaconda main", URL: "https://repo.anaconda.com/pkgs/main/", Terms: anacondaTerms()},
		{ID: "anaconda-r", DisplayName: "Anaconda R", URL: "https://repo.anaconda.com/pkgs/r/", Terms: anacondaTerms()},
		{ID: "anaconda-msys2", DisplayName: "Anaconda MSYS2", URL: "https://repo.anaconda.com/pkgs/msys2/", Terms: anacondaTerms()},
	}
}
