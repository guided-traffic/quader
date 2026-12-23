package project

import (
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// refuseUpstream answers 409 managed_by_product for a write of the built-in project upstream that the product keeps for itself
// (R-AUTHZ-041, Q-AUTHZ-300): its display name, description and level, its deletion, its members, and a move of a repository from or
// into it (R-REPO-069), and the picture of it or of one of its repositories. The database refuses the same rows (SQLSTATE AI010, migration 00086).
func refuseUpstream(key, what string) error {
	if !wellknown.IsProject(key) {
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeManagedByProduct, "The project upstream is Quader's: "+what)
}

// RefusePictureOfUpstream answers 409 managed_by_product for the picture of the built-in project upstream or of one of its repositories,
// whatever is asked of it but reading (R-API-055): they keep the marks the product gives them.
func RefusePictureOfUpstream(key string) error {
	return refuseUpstream(key, "it and its repositories have no picture of their own.")
}
