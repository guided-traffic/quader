package cran

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets are the well-known repository roots of R-CRAN-019 (Q-CRAN-23, repositories-and-proxy.md R-REPO-062): CRAN's cloud
// mirror, the default, and Bioconductor's software, annotation and experiment repositories of release 3.24, the release for R 4.6, which
// the Quader release after Bioconductor's next one raises (R-CRAN-019). Each host serves its files itself, so no preset names an extra host,
// and none carries terms: CRAN's mirror HOWTO sets no rule of use, and each package carries its authors' licence [V-live]. Each is a
// switched-off repository of the project upstream (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{ID: "cran", DisplayName: "CRAN", URL: "https://cloud.r-project.org/", Default: true},
		{ID: "bioconductor", DisplayName: "Bioconductor", URL: "https://bioconductor.org/packages/3.24/bioc/"},
		{ID: "bioconductor-annotation", DisplayName: "Bioconductor annotation", URL: "https://bioconductor.org/packages/3.24/data/annotation/"},
		{ID: "bioconductor-experiment", DisplayName: "Bioconductor experiment", URL: "https://bioconductor.org/packages/3.24/data/experiment/"},
	}
}
