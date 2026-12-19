package pub

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-PUB-023, bastion.md R-BAS-057,
// R-BAS-095). dart pub prints a reason only from a JSON body and the challenge of a 401 and a 403, so a Bastion's own refusal (a publish
// is 403 read_only) takes the shape pub, as the format's WriteError writes it (R-PUB-005). No route reads with a body: the upload is a
// write, refused without its body being read. Every header of the documents and of an archive is one of the core's: the listing and the
// version's document carry their ETag and 304; an archive is a Download, immutable.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapePub}
}
