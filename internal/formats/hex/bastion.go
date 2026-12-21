package hex

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-HEX-026, bastion.md R-BAS-057,
// R-BAS-095). Mix and rebar3 show a refusal by its status, so a Bastion's own refusal (a publish is 403 read_only, without its body being
// read) takes the shape text, as the format's WriteError writes it for read_only (Q-HEX-36, H-4456). Every header of an answer is one of
// the core's: names, versions and packages/<name> are Metadata with their ETag and 304, public_key and the installs file Computed, a
// tarball a Download, immutable, with Content-Length and the strong ETag of its content, a documentation one a client asks for again,
// since a publish replaces it (Q-HEX-61); every route below api/ is Volatile or a write.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText}
}
