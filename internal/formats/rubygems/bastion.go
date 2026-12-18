package rubygems

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-GEMS-027, bastion.md R-BAS-057,
// R-BAS-095). gem prints the body of every answer, so a Bastion's own refusal (a push and a yank are 403 read_only) is one line of text,
// as the format's WriteError writes it (R-GEMS-007). No route reads with a body: the signin and the owners change nothing, but they are
// POST and DELETE routes of the kind Admin, refused as writes without the body being read. Every header of the documents and of a .gem
// is one of the core's: the documents are Computed with their ETag and 304; a .gem is a Download, immutable.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
