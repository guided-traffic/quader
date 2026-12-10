package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// refuseExternalIssuer is authorization.md Q-AUTHZ-428: an external caller (R-AUTH-044), through its session or any of its tokens,
// issues no credential that reads as internal. A service account's technical token and a CI token are internal whoever issued
// them (Q-AUTHZ-268), so a technical token, a new secret of one, a rotation of a service account's token and a CI mapping's
// create or replace, in every tier, answer it 403 external_cannot_issue. It is asked before anything is looked up, so the answer
// tells nothing about the account, the project or the mapping. Reads, deletes and revocations stay.
func refuseExternalIssuer(ctx context.Context) error {
	if httpcaller.PrincipalFrom(ctx).External {
		return errs.E(errs.Forbidden, errs.CodeExternalCannotIssue,
			"An external user issues no technical token, no new secret of one and no CI mapping. An Owner or an administrator who is not external issues it.")
	}
	return nil
}
