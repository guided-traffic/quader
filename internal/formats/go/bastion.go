package gomod

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-GO-022, bastion.md R-BAS-057,
// R-BAS-095). The go command prints a proxy's error body as the server's response (Q-GO-8), so a Bastion's own refusal (a publish is 403
// read_only) takes the shape of one line of text. No route reads with a body: the publish is a write the Bastion refuses. Every header
// of a document or a file is one of the core's: the ETag and Cache-Control of a list, @latest and .info, the validators and
// Content-Length of a .mod and a .zip, which a Bastion serves as Downloads.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
