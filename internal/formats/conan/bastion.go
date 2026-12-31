package conan

import "github.com/guided-traffic/quader/internal/formats/catalog"

// bastionFacts are what a Bastion knows of the format before a response of the main installation (R-CONAN-029, bastion.md R-BAS-057,
// R-BAS-095). Conan prints a text body as it is, so a Bastion's own refusal (an upload or a delete is 403 read_only, without its body being
// read) takes the shape text, as the format's WriteError writes it (R-CONAN-010). No read route has a body, and every header of an answer is
// one of the core's but X-Conan-Server-Capabilities, which the client needs of the ping: it is a replay header.
// The longest wait a client is told is WriteError's.
func bastionFacts() catalog.BastionFacts {
	return catalog.BastionFacts{ErrorShape: catalog.ShapeText, ReplayHeaders: []string{headerCapabilities}, RetryAfterMax: maxRetryAfter}
}
