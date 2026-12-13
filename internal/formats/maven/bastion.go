package maven

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-MVN-022, bastion.md R-BAS-057).
// Maven prints the status line of a refusal and curl the body, so a Bastion's own refusal (a deploy is 403 read_only) takes the shape
// of one line of text (Q-MVN-22). No route reads with a body: a deploy is a write the Bastion refuses. A file is a Download with the
// core's validators.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
