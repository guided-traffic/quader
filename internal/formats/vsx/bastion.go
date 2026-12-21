package vsx

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-VSX-011, bastion.md R-BAS-057,
// R-BAS-095): a refusal is {"error": …}, the npm shape Open VSX's ResultJson and ovsx share, and the gallery's query is a read whose
// answer depends on its body (Q-VSX-18). No answer carries a header of the format's own.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{
		ErrorShape:   catalog.ShapeNPM,
		ReadWithBody: []catalog.BodyRoute{{Method: http.MethodPost, Template: "/vscode/gallery/extensionquery"}},
	}
}
