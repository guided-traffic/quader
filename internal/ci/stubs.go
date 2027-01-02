package ci

import (
	"github.com/guided-traffic/quader/internal/errs"
)

// NotImplemented is the answer of a CI service whose collaborator was not wired: 501 ci_not_implemented. Every process of a release
// wires the revoker; `quader migrate` and the journal's replay have no mapping store, and neither deletes an issuer. The task handlers
// treat the answer as "nothing to do".
func NotImplemented() error {
	return errs.E(errs.NotImplemented, errs.CodeCINotImplemented,
		"This process cannot revoke the tokens or delete the mappings that the operation ends. Nothing was changed.")
}
