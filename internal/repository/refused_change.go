package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// RefusedChange is the cause of a 403 for a change whose caller may make changes of the repository, but not this one: a name that the
// caller is not told (403 shadowing_withheld, R-REPO-048), a claim of scope global (R-REPO-023), a weaker gate (Q-VULN-69) or a restricted
// level (R-AUTHZ-037). It is what the audit records of the refusal (Caller.Refused, Q-AUTHZ-15550); the answer does not hold it.
type RefusedChange struct {
	// Repositories are the repositories the change is of: one, which a create names, or those a request switches on together. Never one
	// that holds a name.
	Repositories []qname.Repo
	// Permission is the system capability the change needs and the caller lacks, empty for a name that is not told.
	Permission string
}

// The system capabilities a RefusedChange names.
const (
	// permissionWriteConfig is what a claim of scope global (R-REPO-023) and a weaker gate need. vulnerabilities:triage weakens a gate too
	// (Q-VULN-69); the refusal names the one that carries the change of the repository.
	permissionWriteConfig = "repositories:write-config"
	// permissionSecuritySettings is what the choice of a restricted level needs (R-AUTHZ-037).
	permissionSecuritySettings = "security-settings:write"
)

func (r RefusedChange) Error() string {
	names := make([]string, len(r.Repositories))
	for i, n := range r.Repositories {
		names[i] = n.String()
	}
	return "repository: refused change of " + strings.Join(names, ", ")
}

// refusedFor is the cause of the 403 of a write of the document whose caller lacks permission.
func (d *Document) refusedFor(permission string) errs.Option {
	return errs.WithCause(RefusedChange{Repositories: []qname.Repo{{Project: d.Project, Key: d.Key}}, Permission: permission})
}

// RecordRefused hands the change that err refuses to Caller.Refused; any other error, and nil, is none. WithShadowing calls it for a write
// that ends with the refusal; a write that asks no shadowing question calls it itself. A batch whose answer holds the refusal of a key calls
// it for each such key once the answer stands.
func (c Caller) RecordRefused(ctx context.Context, err error) {
	var refused RefusedChange
	if c.Refused != nil && errors.As(err, &refused) {
		c.Refused(ctx, refused)
	}
}
