package repository

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// The system capabilities that an audit.RefusedChange of a repository names.
const (
	// permissionWriteConfig is what a claim of scope global (R-REPO-023) and a weaker gate need. vulnerabilities:triage weakens a gate too
	// (Q-VULN-69); the refusal names the one that carries the change of the repository.
	permissionWriteConfig = "repositories:write-config"
	// permissionSecuritySettings is what the choice of a restricted level needs (R-AUTHZ-037).
	permissionSecuritySettings = "security-settings:write"
)

// refused is a write of the document whose caller lacks permission.
func (d *Document) refused(permission string) audit.RefusedChange {
	return audit.RefusedChange{Of: []audit.Changed{audit.OfRepository(qname.Repo{Project: d.Project, Key: d.Key})}, Permission: permission}
}

// refusedFor is the cause of the 403 of such a write.
func (d *Document) refusedFor(permission string) errs.Option {
	return errs.WithCause(d.refused(permission))
}

// RecordRefused hands the change that err refuses to Caller.Refused; any other error, and nil, is none. WithShadowing calls it for a write
// that ends with the refusal; a write that asks no shadowing question calls it itself. A batch whose answer holds the refusal of a key calls
// it for each such key once the answer stands.
func (c Caller) RecordRefused(ctx context.Context, err error) {
	if refused, ok := audit.RefusedBy(err); ok && c.Refused != nil {
		c.Refused(ctx, refused)
	}
}
