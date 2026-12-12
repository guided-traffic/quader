package pypi

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-PYPI-024, bastion.md R-BAS-057,
// R-BAS-095). Twine, uv and Poetry print an index's error as one line of text (Q-PYPI-19), so a Bastion's own refusal (an upload is
// 403 read_only) takes that shape. No route reads with a body, and every header of a page or a file is one of the core's: Vary, ETag
// and Cache-Control of a page, the validators and Content-Length of a file. A Bastion keeps a page's two forms apart by the learned
// Vary: Accept (Q-BAS-86) and serves a file and its core metadata as Downloads.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
