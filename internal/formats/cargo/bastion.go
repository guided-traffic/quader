package cargo

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-CARGO-026, bastion.md R-BAS-057,
// R-BAS-095). Cargo prints the detail of its error list, so a Bastion's own refusal (a publish, a yank and an unyank are 403 read_only)
// is in the shape galaxy, without the body being read. No route reads with a body, and every header of config.json, an index file and a
// .crate is one of the core's: the documents are Computed with their ETag and 304; a .crate is a Download, immutable, with
// Content-Length and the strong ETag of its content.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeGalaxy}
}
