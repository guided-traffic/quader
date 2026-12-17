package conda

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-CONDA-024, bastion.md R-BAS-057,
// R-BAS-095). The clients print the status and a line of their own, so a Bastion's own refusal (a publish is 403 read_only) is problem
// details, read by curl, without the body being read. No route reads with a body, and every header of the indexes, a shard and a
// package file is one of the core's: the indexes and a shard are Computed with their ETag and 304; a package file is a Download,
// immutable, with Content-Length and the strong ETag of its content.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeProblem}
}
