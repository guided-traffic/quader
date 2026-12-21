package cran

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-CRAN-027, bastion.md R-BAS-057,
// R-BAS-095). R prints the status line and curl the body, so a Bastion's own refusal (an upload is 403 read_only, without its body being
// read) takes the shape text, as the format's WriteError writes it (R-CRAN-007). No read route has a body, and every header of an answer
// is one of the core's: an index is Computed with its ETag, a package file a Download, immutable, with Content-Length and the strong ETag
// of its content.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
