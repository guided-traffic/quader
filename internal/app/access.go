package app

import (
	"context"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// managedAccess is the permission check of the management API: the decision point of the authz area. Without one (inner is nil, the
// shell profile) nobody holds any permission, and an anonymous caller is told to authenticate.
type managedAccess struct {
	inner v1.Access
}

var (
	_ v1.Access        = managedAccess{}
	_ v1.Prober        = managedAccess{}
	_ v1.ActionAccess  = managedAccess{}
	_ v1.Beginner      = managedAccess{}
	_ v1.ProjectAccess = managedAccess{}
)

func newManagedAccess(d authz.Decider) managedAccess {
	if d == nil {
		return managedAccess{}
	}
	return managedAccess{inner: v1.NewAccess(d)}
}

// access returns the permission check of the management API.
func (a *App) access() v1.Access {
	return newManagedAccess(a.decider())
}

// Holds implements [v1.Prober]: Require as a question, without the audit event of
// a refusal. Without a decision point nobody holds a permission.
func (b managedAccess) Holds(ctx context.Context, permission string) (bool, error) {
	if b.inner == nil {
		return false, nil
	}
	return v1.Holds(ctx, b.inner, permission)
}

func (b managedAccess) Require(ctx context.Context, permission string) error {
	if b.inner == nil {
		if httpserver.PrincipalFrom(ctx).Anonymous {
			return authz.Unauthenticated()
		}
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
	}
	return b.inner.Require(ctx, permission)
}

// Begin implements [v1.Beginner]: the index of a request the shared step is about
// to decide, taken by the decision point; without one there is nothing to begin.
func (b managedAccess) Begin(ctx context.Context, permission string, keys ...qname.Repo) (*edge.Access, error) {
	if bg, ok := b.inner.(v1.Beginner); ok {
		return bg.Begin(ctx, permission, keys...)
	}
	return nil, nil
}

func (b managedAccess) RequireAction(ctx context.Context, c authz.Coordinate) error {
	if aa, ok := b.inner.(v1.ActionAccess); ok {
		return aa.RequireAction(ctx, c)
	}
	if httpserver.PrincipalFrom(ctx).Anonymous {
		return authz.Unauthenticated()
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
}

// Memberships implements [v1.ProjectAccess]: the questions about the projects of the caller are
// the engine's. Without a decision point the caller is a member of none.
func (b managedAccess) Memberships(ctx context.Context) ([]authz.Membership, error) {
	if pa, ok := b.inner.(v1.ProjectAccess); ok {
		return pa.Memberships(ctx)
	}
	return nil, nil
}

// Owns implements [v1.ProjectAccess].
func (b managedAccess) Owns(ctx context.Context, project string) (bool, error) {
	if pa, ok := b.inner.(v1.ProjectAccess); ok {
		return pa.Owns(ctx, project)
	}
	return false, nil
}
