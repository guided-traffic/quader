package composer

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-COMPOSER-028, bastion.md R-BAS-057,
// R-BAS-095). Composer prints the first 200 bytes of a JSON error body, so a Bastion's own refusal (an upload is 403 read_only) is in the
// shape npm, without the body being read. The advisories' POST reads with a body and is forwarded with it. Every header of
// packages.json, a package's document and an archive is one of the core's: the documents are Computed with their ETag, their
// Last-Modified and 304; an archive is a Download, immutable, with Content-Length and the strong ETag of its content.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{
		ErrorShape:   catalog.ShapeNPM,
		ReadWithBody: []catalog.BodyRoute{{Method: http.MethodPost, Template: "/" + pathAdvisories}},
	}
}
