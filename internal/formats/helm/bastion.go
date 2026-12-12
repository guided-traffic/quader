package helm

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-HELM-023, bastion.md R-BAS-057,
// R-BAS-095). The push plugin prints ChartMuseum's {"error": …} (Q-HELM-22), so a Bastion's own refusal (an upload or a delete is
// 403 read_only) takes that shape without the body being read. No route reads with a body, and every header of the index, an archive
// or a provenance file is one of the core's: the index is Computed with its ETag, Last-Modified and 304; an archive and its provenance
// file are Downloads, immutable, with Content-Length and the strong ETag of their content.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeNPM}
}
