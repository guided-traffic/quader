package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
)

// TokenExplained reads a token by its ID for an explanation, a revoked one included ([token.Service.Explained]).
type TokenExplained interface {
	Explained(ctx context.Context, id string) (token.Info, bool, error)
}

// GroupReader reads a group by its name, with its switch that marks its members external ([principal.Manager.GetGroup]).
type GroupReader interface {
	GetGroup(ctx context.Context, name string) (principal.Group, error)
}

// ExplainResolver resolves who a decision explanation is about (authz R-AUTHZ-024): a principal by its reference, or a token by its ID
// with its owner as the principal is now. It reads what a request's authentication reads, without a secret: the principal, its groups
// and its external status from the principal cache (R-AUTH-023), a group's switch that marks its members external, and the token's row
// from PostgreSQL. It decides nothing; the decision point builds the subject from the answer and decides on it. *ExplainResolver
// implements [authz.WhoResolver].
type ExplainResolver struct {
	principals principal.Store
	groups     GroupReader
	tokens     TokenExplained
}

// NewExplainResolver creates the resolver.
func NewExplainResolver(principals principal.Store, groups GroupReader, tokens TokenExplained) *ExplainResolver {
	return &ExplainResolver{principals: principals, groups: groups, tokens: tokens}
}

// Principal implements [authz.WhoResolver]: a reference that names no principal is 422 unknown_principal at /principal.
func (r *ExplainResolver) Principal(ctx context.Context, ref authz.Ref) (authz.Who, error) {
	p, err := r.principals.ByName(ctx, ref.Kind, ref.Name)
	switch {
	case errors.Is(err, principal.ErrNotFound):
		return authz.Who{}, errs.E(errs.Invalid, errs.CodeValidation, "The principal does not exist.",
			errs.WithFields(errs.FieldError{Pointer: "/principal", Code: errs.CodeUnknownPrincipal, Detail: fmt.Sprintf("no principal %s exists", ref)}))
	case err != nil:
		return authz.Who{}, unavailable(err)
	}
	return r.who(ctx, p)
}

// Token implements [authz.WhoResolver]: a token that does not exist is 404; a revoked one resolves with its owner and its state.
func (r *ExplainResolver) Token(ctx context.Context, id string) (authz.Who, error) {
	info, revoked, err := r.tokens.Explained(ctx, id)
	switch {
	case errors.Is(err, token.ErrUnknown):
		return authz.Who{}, authz.NotFound()
	case err != nil:
		return authz.Who{}, unavailable(err)
	}
	t := &authz.WhoToken{ID: info.ID, Type: string(info.Type), ExpiresAt: info.ExpiresAt, Revoked: revoked, Scope: info.Scope, CI: info.CI}
	// The triggering users and service accounts of a CI token's bundle as a request of it would read them now (Q-AUTH-666).
	if t.CIPrincipals, err = ciPrincipals(ctx, r.principals, info.CI); err != nil {
		return authz.Who{}, err
	}
	p, err := r.principals.ByID(ctx, info.Owner.ID)
	switch {
	case errors.Is(err, principal.ErrNotFound):
		// The owner is gone: the token authenticates nothing, and the explanation names it as the row recorded it.
		return authz.Who{Kind: info.Owner.Kind, ID: info.Owner.ID, Name: info.Owner.Name, Token: t}, nil
	case err != nil:
		return authz.Who{}, unavailable(err)
	}
	w, err := r.who(ctx, p)
	if err != nil {
		return authz.Who{}, err
	}
	w.Token = t
	// A technical token reads as external while the user who issued it is, as a request of it would read it now (Q-AUTHZ-430).
	if w.External, err = tokenExternal(ctx, r.principals, w.External, info); err != nil {
		return authz.Who{}, err
	}
	return w, nil
}

// who is the principal with its groups now; a CI mapping is no group's member. A group is external where its switch marks its
// members external (R-AUTH-044, authz Q-AUTHZ-451), so that its explanation answers for a member as the member's own does.
func (r *ExplainResolver) who(ctx context.Context, p principal.Principal) (authz.Who, error) {
	w := authz.Who{Kind: p.Kind, ID: p.ID, Name: p.Name, Active: p.Status == principal.StatusActive, External: p.External}
	switch p.Kind {
	case principal.KindCI:
		return w, nil
	case principal.KindGroup:
		if r.groups == nil {
			return authz.Who{}, unavailable(errors.New("auth: the explanation of a group needs the group reader"))
		}
		g, err := r.groups.GetGroup(ctx, p.Name)
		if err != nil {
			return authz.Who{}, unavailable(err)
		}
		w.External = g.MembersExternal
		return w, nil
	}
	groups, err := r.principals.Groups(ctx, p.ID)
	if err != nil && !errors.Is(err, principal.ErrNotFound) {
		return authz.Who{}, unavailable(err)
	}
	w.Groups = groups
	return w, nil
}
